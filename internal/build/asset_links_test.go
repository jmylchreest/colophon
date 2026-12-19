package build

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestRoutedAssetLinks(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"colophon.yaml":            "sites:\n  - id: main\n    title: Charts\n    base_url: https://example.org/blog/\n    theme: charts\n",
		"content/posts/guide.md":   "---\ntitle: Guide\n---\n![Map](../assets/map.svg)",
		"content/posts/train.md":   "---\ntitle: Train\n---\n[Map](../assets/map.svg)",
		"content/assets/map.svg":   "<svg/>",
		"themes/charts/index.html": "Index",
		"themes/charts/page.html": `<nav><a href="../assets/map.svg?v=2&amp;x=3#key">Chart</a></nav>{{ content|safe }}
<a href="/blog/posts/assets/map.svg">Root</a>
<a href="/assets/map.svg">Outside</a>
<a href="../assets/other.svg">Unknown</a>
<a href="//elsewhere.example/blog/posts/assets/map.svg">External</a>
<script>const s = '<a href="../assets/map.svg">';</script>`,
	} {
		manualFixture(t, filepath.Join(root, name), content)
	}
	opts := Options{Routes: []core.RouteRule{{Match: "**/assets/**", Publisher: "r2", BaseURL: "https://cdn.example/store"}}}
	check := func(want ...string) {
		t.Helper()
		out := buildTo(t, root, opts)
		page := read(t, filepath.Join(out, "posts/train/index.html"))
		for _, part := range want {
			if !strings.Contains(page, part) {
				t.Fatalf("missing %s in %s", part, page)
			}
		}
	}
	check(`href="../assets/map.svg?v=2&amp;x=3#key"`,
		`href="/blog/posts/assets/map.svg"`)
	opts.Publishers = []string{"cf", "r2"}
	check(
		`href="https://cdn.example/store/posts/assets/map.svg?v=2&amp;x=3#key"`,
		`href="https://cdn.example/store/posts/assets/map.svg">Root`,
		`href="https://cdn.example/store/posts/assets/map.svg">Map`,
		`href="/assets/map.svg"`,
		`href="../assets/other.svg"`,
		`href="//elsewhere.example/blog/posts/assets/map.svg"`,
		`const s = '<a href="../assets/map.svg">';`)
}
