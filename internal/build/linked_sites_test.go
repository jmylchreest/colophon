package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
)

func TestLinkedSitesBuild(t *testing.T) {
	root := t.TempDir()
	manualFixture(t, filepath.Join(root, "colophon.yaml"), `sites:
  - id: web
    title: Website
    base_url: https://web.example
linked_sites:
  - origin: https://docs.example
    serve: "http://127.0.0.1:9000/docs/{environment}/"
    environments:
      preview: https://preview.example/book/
`)
	manualFixture(t, filepath.Join(root, "content", "note.md"), "---\ntitle: Update\ndate: 2025-01-01\n---\n[Install](https://docs.example/start/#install)\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for env, base := range map[string]string{"preview": "https://preview.example/book", "production": "https://docs.example", "": "https://docs.example"} {
		out := t.TempDir()
		if _, err := Run(cfg, Options{Env: env, OutDir: out}); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(filepath.Join(out, "note", "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), `href="`+base+`/start/#install"`) {
			t.Errorf("env %q: missing %s link", env, base)
		}
	}
}
