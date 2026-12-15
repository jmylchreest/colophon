package serve

import (
	"context"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	_ "github.com/jmylchreest/colophon/internal/source/mddir"
)

// TestShutdownReleasesReloadStreams reproduces the goroutine-shutdown bug: a live-reload SSE
// handler parks in its event loop, and http.Server.Shutdown waits for in-flight handlers to
// return but never cancels their request context. Without beginShutdown signalling the stream,
// Shutdown blocks until its deadline and then returns an error — turning Ctrl-C into a multi-second
// hang. With the fix, the stream returns promptly and Shutdown drains in milliseconds.
func TestShutdownReleasesReloadStreams(t *testing.T) {
	s := &Server{
		clients:  map[chan struct{}]bool{},
		shutdown: make(chan struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc(reloadPath, s.handleReload)
	srv := &http.Server{Handler: mux}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = srv.Serve(ln) }()

	// Open the stream and read the initial ": connected" comment so the handler is parked in its
	// select loop (registered as an active connection) before we shut down.
	resp, err := http.Get("http://" + ln.Addr().String() + reloadPath)
	if err != nil {
		t.Fatalf("open reload stream: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := resp.Body.Read(make([]byte, 16)); err != nil {
		t.Fatalf("read connected frame: %v", err)
	}

	// Mirror ListenAndServe's shutdown branch: signal streams, then drain with a generous timeout.
	s.beginShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown returned error: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("shutdown took %v with an open reload stream; the stream was not released", d)
	}
}

// TestBeginShutdownIdempotent guards the sync.Once: signalling shutdown more than once (e.g. a
// second Ctrl-C) must not panic on a double close.
func TestBeginShutdownIdempotent(t *testing.T) {
	s := &Server{shutdown: make(chan struct{})}
	s.beginShutdown()
	s.beginShutdown()
	select {
	case <-s.shutdown:
	default:
		t.Fatal("shutdown channel was not closed")
	}
}

// TestPickTargetPrefersDrafts covers the --open environment choice. A config listing
// production first meant `serve --open=latest` opened production, where drafts are excluded
// and the post being written 404s; the default now follows drafts, and --env overrides it.
func TestPickTargetPrefersDrafts(t *testing.T) {
	targets := []target{
		{name: "production"},
		{name: "preview", drafts: true},
		{name: "dist", drafts: true},
	}
	for _, tc := range []struct {
		env  string
		want string
	}{
		{"", "preview"},
		{"production", "production"},
		{"dist", "dist"},
	} {
		got, err := pickTarget(targets, tc.env)
		if err != nil {
			t.Fatalf("pickTarget(%q): %v", tc.env, err)
		}
		if got.name != tc.want {
			t.Errorf("pickTarget(%q) = %q, want %q", tc.env, got.name, tc.want)
		}
	}

	if _, err := pickTarget(targets, "prevue"); err == nil {
		t.Error("pickTarget with an unknown env: want error, got nil")
	}
	// No env includes drafts: fall back to the first rather than opening nothing.
	got, err := pickTarget([]target{{name: "production"}, {name: "staging"}}, "")
	if err != nil || got == nil || got.name != "production" {
		t.Errorf("pickTarget(no drafts) = %v, %v; want production", got, err)
	}
	if got, err := pickTarget(nil, ""); got != nil || err != nil {
		t.Errorf("pickTarget(nil) = %v, %v; want nil, nil", got, err)
	}
}

func TestAttachmentResponseOverrides(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// HTML exercises the preview's live-reload bypass as well as the raw download.
	const payload = "<p>exact bytes</p>"
	write("sample.html", payload)
	post := func(fields string) {
		write("note.md", "---\ntitle: Note\ndate: 2025-01-01\nattachments:\n  - path: sample.html\n    feed: true\n"+fields+"---\nBody.\n")
	}
	post("    filename: résumé.txt\n    content_type: text/plain\n")
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}, Sites: []core.Site{{ID: "demo", Title: "Demo", BaseURL: "https://example.test/"}}}
	srv, err := New(cfg, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	target := srv.targets[0]
	if err := srv.forceBuild(target); err != nil {
		t.Fatal(err)
	}
	request := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		srv.route(w, httptest.NewRequest(method, target.prefix+path, nil))
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	for _, method := range []string{"GET", "HEAD"} {
		w := request(method, "note/sample.html")
		disp, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
		if err != nil || disp != "attachment" || params["filename"] != "résumé.txt" || w.Header().Get("Content-Type") != "text/plain" {
			t.Fatalf("%s headers: %v", method, w.Header())
		}
		if method == "GET" && w.Body.String() != payload || method == "HEAD" && w.Body.Len() != 0 {
			t.Fatalf("%s body: %q", method, w.Body.String())
		}
	}
	if !strings.Contains(request("GET", "note/").Body.String(), `download="résumé.txt"`) {
		t.Fatal("missing suggested filename")
	}
	for _, feed := range []string{"rss.xml", "atom.xml", "feed.json"} {
		if !strings.Contains(request("GET", feed).Body.String(), "text/plain") {
			t.Errorf("missing overridden type in %s", feed)
		}
	}
	post("    disposition: inline\n")
	srv.markAllDirty()
	w := request("GET", "note/sample.html")
	if w.Header().Get("Content-Disposition") != "inline" || w.Body.String() != payload {
		t.Fatal("stale attachment metadata")
	}
	if strings.Contains(request("GET", "note/").Body.String(), `sample.html" download`) {
		t.Fatal("inline attachment has download attribute")
	}
	post("")
	srv.markAllDirty()
	if got := request("GET", "note/sample.html").Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("stale disposition %q", got)
	}
}

func TestPreviewCacheInvalidation(t *testing.T) {
	root := t.TempDir()
	post := filepath.Join(root, "note.md")
	if err := os.WriteFile(post, []byte("---\ntitle: Note\ndate: 2025-01-01\n---\nHello."), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}, Sites: []core.Site{{ID: "demo", Title: "Demo", BaseURL: "https://example.test/"}}}
	srv, err := New(cfg, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	target := srv.targets[0]
	if err := srv.forceBuild(target); err != nil {
		t.Fatal(err)
	}
	bs := srv.buildStateFor(target.name)
	// Simulate a long render without relying on filesystem timing. Neither
	// a page nor a static file should queue behind the renderer.
	t.Run("concurrent readers", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(target.opts.OutDir, "test.css"), []byte("body{}"), 0600); err != nil {
			t.Fatal(err)
		}
		bs.mu.Lock()
		defer bs.mu.Unlock()
		for path, want := range map[string]string{"note/": "Hello.", "test.css": "body{}"} {
			ch := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				w := httptest.NewRecorder()
				srv.route(w, httptest.NewRequest(http.MethodGet, target.prefix+path, nil))
				ch <- w
			}()
			select {
			case w := <-ch:
				if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
					t.Fatalf("%s returned %d without %q", path, w.Code, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("%s waited for active rebuild", path)
			}
		}
	})
	past := time.Now().Add(-time.Second)
	future := time.Now().Add(time.Hour)
	for _, tc := range []struct {
		name            string
		watching, dirty bool
		age             time.Duration
		embargo         *time.Time
		rebuild         bool
	}{
		{"idle navigation", true, false, 3 * time.Second, &future, false},
		{"watcher unavailable", false, false, 3 * time.Second, nil, true},
		{"edit", true, true, 0, nil, true},
		{"embargo expired", true, false, 0, &past, true},
		{"safety refresh", true, false, watchedTTL, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv.watching.Store(tc.watching)
			bs.dirty.Store(tc.dirty)
			before := time.Now().Add(-tc.age)
			bs.lastBuilt, bs.nextEmbargo = before, tc.embargo
			if err := srv.ensureBuilt(target); err != nil {
				t.Fatal(err)
			}
			if got := !bs.lastBuilt.Equal(before); got != tc.rebuild {
				t.Fatalf("rebuilt = %t, want %t", got, tc.rebuild)
			}
		})
	}
	// A failed rebuild must leave this target dirty so a retry won't serve stale output.
	srv.markAllDirty()
	bad := target
	bad.opts.OutDir = ""
	if err := srv.ensureBuilt(bad); err == nil || !bs.dirty.Load() {
		t.Fatal("failed build did not stay dirty")
	}
	if b, err := os.ReadFile(filepath.Join(target.opts.OutDir, "note", "index.html")); err != nil || !strings.Contains(string(b), "Hello.") {
		t.Fatal("failed build damaged the published tree")
	}
	if err := srv.ensureBuilt(target); err != nil || bs.dirty.Load() {
		t.Fatalf("retry failed: %v", err)
	}
}
