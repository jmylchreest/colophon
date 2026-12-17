package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
	"github.com/jmylchreest/colophon/internal/publish/compat"
	"github.com/jmylchreest/colophon/internal/publish/local"
	"github.com/jmylchreest/colophon/internal/telemetry"
)

func TestPublicAssetFailureStopsPageDeployment(t *testing.T) {
	t.Setenv("COLOPHON_TELEMETRY", "off")
	root := t.TempDir()
	out := filepath.Join(root, "out")
	if err := os.Mkdir(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"index.html", "basil.webp"} {
		if err := os.WriteFile(filepath.Join(out, file), []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	future := `{"generator":"colophon","version":"future","format":999,"minimum_writer":999}`
	target := func(id, driver string) deployTarget {
		pub, err := local.New(root, config.PublisherConfig{ID: id, Settings: map[string]any{"path": id}})
		if err != nil {
			t.Fatal(err)
		}
		if id == "assets" {
			if err := os.MkdirAll("assets/.well-known", 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("assets/"+compat.Path, []byte(future), 0644); err != nil {
				t.Fatal(err)
			}
		}
		deployment, err := publish.Preflight(t.Context(), pub, "test", true, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return deployTarget{id: id, driver: driver, pub: pub, deployment: deployment}
	}
	pages, assets := target("pages", "local"), target("assets", "cloudflare-r2")
	env := &config.Environment{Publish: []string{"pages", "assets"}}
	tel := telemetry.New(core.Telemetry{}, "production", "test", root)
	run := func(code int) error {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/media/basil.webp" || r.Method != "GET" || r.Header.Get("Range") != "bytes=0-511" || r.Header.Get("Authorization") != "" {
				t.Errorf("unexpected request %v", r)
			}
			w.WriteHeader(code)
			_, _ = w.Write([]byte("data"))
		}))
		defer server.Close()
		rules := []core.RouteRule{{Publisher: "assets", Match: "*.webp", BaseURL: server.URL + "/media"}}
		var summary []summaryRow
		return deployAll(t.Context(), env, "production", []deployTarget{pages, assets}, rules, out, "https://example.org", newLogger(false), &summary, tel, nil, nil)
	}
	// The second attempt has no new uploads, but readers still cannot reach the object.
	for range 2 {
		err := run(403)
		if data, e := os.ReadFile("assets/" + compat.Path); e != nil || string(data) != future {
			t.Fatal("failed asset verification lowered minimum", e)
		}
		if err == nil || !strings.Contains(err.Error(), "basil.webp returned HTTP 403") {
			t.Fatalf("expected a public delivery error, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, "assets", "basil.webp")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "pages", "index.html")); !os.IsNotExist(err) {
			t.Fatalf("page deployed despite broken asset: %v", err)
		}
	}
	if err := run(206); err != nil {
		t.Fatal(err)
	}
	if data, e := os.ReadFile("assets/" + compat.Path); e != nil || string(data) == future {
		t.Fatal("successful verification did not finalise downgrade", e)
	}
	if _, err := os.Stat(filepath.Join(root, "pages", "index.html")); err != nil {
		t.Fatal(err)
	}
}
