package build

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestRoutedAssetLinks(t *testing.T) {
	root := t.TempDir()
	const download = `<a href="../assets/map.svg">Map</a>`
	for name, content := range map[string]string{
		"colophon.yaml": "sites:\n  - id: main\n    title: Charts\n    base_url: https://example.org/blog/\n    theme: charts\n",
		"content/posts/guide.md": `---
title: Guide
attachments:
  - path: sample.html
    show_source: true
  - plain.html
---
![Map](../assets/map.svg)
![Photo](../assets/photo.jpg)
![Local](../local/icon.svg)`,
		"content/posts/sample.html": download,
		"content/posts/plain.html":  download,
		"content/assets/photo.jpg":  "photo",
		"content/local/icon.svg":    "<svg/>",
		"content/posts/train.md":    "---\ntitle: Train\n---\n[Map](../assets/map.svg)",
		"content/assets/map.svg":    "<svg/>",
		"themes/charts/index.html":  "Index",
		"themes/charts/page.html": `<nav><a href="../assets/map.svg?v=2&amp;x=3#key">Chart</a></nav>{{ content|safe }}
<a href="/blog/posts/assets/map.svg">Root</a>
<a href="../assets/photo.jpg">Photo</a>
<a href="../local/icon.svg">Icon</a>
<a href="/assets/map.svg">Outside</a>
<a href="../assets/other.svg">Unknown</a>
<a href="//elsewhere.example/blog/posts/assets/map.svg">External</a>
<script>const s = '<a href="../assets/map.svg">';</script>`,
	} {
		manualFixture(t, filepath.Join(root, name), content)
	}
	opts := Options{Routes: []core.RouteRule{
		{Match: "**/assets/*.jpg", Publisher: "photos", BaseURL: "https://photos.example"},
		{Match: "**/assets/**", Publisher: "r2", BaseURL: "https://cdn.example/store"}}}
	check := func(want ...string) {
		t.Helper()
		out := buildTo(t, root, opts)
		for _, name := range []string{"sample.html", "plain.html"} {
			if got := read(t, filepath.Join(out, "posts/guide", name)); got != download {
				t.Errorf("rewrote %s: %q", name, got)
			}
		}
		page := read(t, filepath.Join(out, "posts/train/index.html"))
		for _, part := range want {
			if !strings.Contains(page, part) {
				t.Fatalf("missing %s in %s", part, page)
			}
		}
	}
	check(`href="../assets/map.svg?v=2&amp;x=3#key"`,
		`href="/blog/posts/assets/map.svg"`)
	opts.Publishers = []string{"cf", "r2", "photos"}
	check(
		`href="https://cdn.example/store/posts/assets/map.svg?v=2&amp;x=3#key"`,
		`href="https://cdn.example/store/posts/assets/map.svg">Root`,
		`href="https://cdn.example/store/posts/assets/map.svg">Map`,
		`href="https://photos.example/posts/assets/photo.jpg">Photo`,
		`href="../local/icon.svg">Icon`,
		`href="/assets/map.svg"`,
		`href="../assets/other.svg"`,
		`href="//elsewhere.example/blog/posts/assets/map.svg"`,
		`const s = '<a href="../assets/map.svg">';`)
}
