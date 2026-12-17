package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
	"github.com/jmylchreest/colophon/internal/publish/compat"
)

func TestVersions(t *testing.T) {
	latest, old := strings.Repeat("a", 40), strings.Repeat("b", 40)
	manifest := "v1.0.10 " + latest + "\nv1.0.9 " + old + "\n"
	for _, tc := range []struct {
		head, label string
		count       int
	}{
		{latest, "v1.0.10", 2}, {strings.Repeat("c", 40), "main", 3}, {old, "main", 3},
	} {
		root, links, err := versions(tc.head, manifest)
		if err != nil {
			t.Fatal(err)
		}
		if root.Label != tc.label || root.URL != "/" || len(links) != tc.count || links[0].Label != tc.label {
			t.Fatalf("root %+v, editions %+v", root, links)
		}
		for _, current := range links {
			body, err := render(current.Label, links)
			if err != nil {
				t.Fatal(err)
			}
			html := string(body)
			if strings.Count(html, `aria-current="page"`) != 1 || !strings.Contains(html, `href="`+current.URL+`" aria-current="page"`) ||
				!strings.Contains(html, `href="/v/1.0.10/"`) || !strings.Contains(html, `href="/v/1.0.9/"`) ||
				strings.Contains(html, "pages.dev") || strings.Contains(html, `href="/"`) != (tc.label == "main") {
				t.Fatal(html)
			}
		}
	}
}

func TestInvalidSnapshot(t *testing.T) {
	for _, line := range []string{"v1.2.3 ../content", "v1.2.3-dev " + strings.Repeat("a", 40), "../../unsafe " + strings.Repeat("a", 40)} {
		if _, _, err := versions("", line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestNoArchives(t *testing.T) {
	root, links, err := versions("head", "")
	if err != nil {
		t.Fatal(err)
	}
	body, err := render(root.Label, links)
	if err != nil || len(body) != 0 {
		t.Fatalf("menu %s, error %v", body, err)
	}
}

type manualSnapshot struct {
	core.Publisher
	previous []byte
	deployed []byte
}

func (p *manualSnapshot) ReadManifest(context.Context) ([]byte, error)       { return p.previous, nil }
func (p *manualSnapshot) Deployed(context.Context) (core.State, bool, error) { return nil, false, nil }
func (p *manualSnapshot) Hash(name string, b []byte) string                  { return publish.MD5Hex(b) }
func (p *manualSnapshot) Commit(_ context.Context, tree fs.FS, plan *core.Plan) (core.Result, error) {
	if plan.Desired["versions.json"] == "" || plan.Desired[compat.Path] == "" {
		return core.Result{}, fmt.Errorf("missing manual or manifest")
	}
	b, err := fs.ReadFile(tree, compat.Path)
	p.deployed = b
	return core.Result{}, err
}

func TestManualDeploymentChecksAndIncludesManifest(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(output, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output+"/versions.json", []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	p := &manualSnapshot{previous: []byte(`{"generator":"colophon","version":"future","format":999,"minimum_writer":999}`)}
	cfg := &config.Config{Sites: []core.Site{{BaseURL: "https://docs.example"}}}
	if err := publishManual(t.Context(), cfg, p); err == nil || !strings.Contains(err.Error(), "minimum_writer") || p.deployed != nil {
		t.Fatal("expected refusal", err)
	}
	p.previous = nil
	if err := publishManual(t.Context(), cfg, p); err != nil {
		t.Fatal(err)
	}
	m, err := compat.Decode(p.deployed)
	if err != nil || m.Compatibility != compat.Current() || m.Site != cfg.Sites[0].BaseURL {
		t.Fatal(m, err)
	}
}
