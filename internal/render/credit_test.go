package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceCreditOptIn(t *testing.T) {
	const label = "source-example.md"
	ctx := map[string]any{"title": "Example", "content": "Article body", "source_credit": map[string]string{"label": label, "url": "https://example.org/file"}}
	render := func(root, theme, name string) string {
		t.Helper()
		engine, err := New(root, theme)
		if err != nil {
			t.Fatal(err)
		}
		html, err := engine.Render(name, ctx)
		if err != nil {
			t.Fatalf("%s: %v", theme, err)
		}
		return html
	}
	root := t.TempDir()
	checkDefault := func(theme, html string) {
		t.Helper()
		if !strings.Contains(html, "Article body") || strings.Contains(html, label) {
			t.Errorf("%s should render the article without a source credit", theme)
		}
	}
	for _, theme := range BuiltinThemes() {
		checkDefault(theme, render(root, theme, "page.html"))
	}
	checkDefault("docs", render(filepath.Join("..", "..", "site"), "docs", "components/article.html"))

	dir := filepath.Join(root, "themes", "optin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte(`{% include "layouts/source-credit.html" %}`), 0644); err != nil {
		t.Fatal(err)
	}
	if html := render(root, "optin", "page.html"); !strings.Contains(html, `<a href="https://example.org/file">source-example.md</a>`) {
		t.Errorf("expected linked source credit, got %q", html)
	}
	delete(ctx, "source_credit")
	if html := render(root, "optin", "page.html"); strings.TrimSpace(html) != "" {
		t.Errorf("unexpected output without metadata: %q", html)
	}
}
