package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/publish"
)

// Instantiate the documented publishers without provisioning or contacting a host.
func TestPublisherGuides(t *testing.T) {
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "example")
	t.Setenv("CLOUDFLARE_API_TOKEN", "example")
	for _, driver := range publish.Drivers() {
		t.Run(driver, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "docs", "providers", driver+".md"))
			if err != nil {
				t.Fatal(err)
			}
			_, tail, ok := strings.Cut(string(data), "```yaml\n")
			block, _, end := strings.Cut(tail, "\n```")
			if !ok || !end {
				t.Fatal("missing publisher example")
			}
			// Storage guides show one list entry to append to the page publisher.
			if strings.HasPrefix(block, "- id:") {
				block = "publishers:\n" + block
			}
			root := t.TempDir()
			body := "sites:\n  - id: example\n    title: Example\n    base_url: https://example.org\n" + block + "\n"
			if err := os.WriteFile(filepath.Join(root, "colophon.yaml"), []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(cfg.Publishers) != 1 || cfg.Publishers[0].Driver != driver {
				t.Fatalf("expected a %s publisher", driver)
			}
			if _, err := publish.Open(root, cfg.Publishers[0]); err != nil {
				t.Fatal(err)
			}
		})
	}
}
