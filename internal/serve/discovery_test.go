package serve

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

func TestDiscoveryLifecycle(t *testing.T) {
	dir := t.TempDir()
	const origin = "https://docs.example"
	const local = "127.0.0.1:40000"
	server := func(base, addr string) *Server {
		cfg := &config.Config{Sites: []core.Site{{ID: "docs", BaseURL: base}}}
		s, err := New(cfg, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		s.addr, s.registry = addr, dir
		return s
	}
	web := server("https://www.example", "127.0.0.1:8474")
	docs := server(origin+"/", "127.0.0.1:8479")
	want := func(remote, env, base string) {
		t.Helper()
		if got := web.previewLinks(remote, env)[origin]; got != base {
			t.Fatalf("got %q, want %q", got, base)
		}
	}
	want(local, "preview", "")
	stop := docs.register()
	const dest = "http://127.0.0.1:8479/docs/preview/"
	want(local, "preview", dest)
	want(local, "production", "")
	want("192.0.2.1:8000", "preview", "")
	if len(docs.previewLinks(local, "preview")) != 0 {
		t.Fatal("linked to self")
	}
	duplicate := server(origin, "127.0.0.1:8480").register()
	want(local, "preview", "")
	web.cfg.LinkedSites = []config.LinkedSite{{Origin: origin, Serve: "https://explicit.example/{environment}"}}
	want(local, "preview", "https://explicit.example/preview")
	web.cfg.LinkedSites = nil
	duplicate()
	want(local, "preview", dest)
	stop()
	want(local, "preview", "")
	// A crashed process cannot unregister. Its heartbeat should expire.
	stale := filepath.Join(dir, "preview-old.json")
	if err := os.WriteFile(stale, []byte(`{"Public":"https://docs.example","Address":"127.0.0.1:8479","Paths":{"preview":"/docs/preview/"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	want(local, "preview", "")
}
