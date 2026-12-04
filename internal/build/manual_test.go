package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	_ "github.com/jmylchreest/colophon/internal/source/obsidian"
)

func manualFixture(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestMixedManualBuildAndSearch(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{ID: "demo", Title: "Demo", BaseURL: "https://example.org/site", Theme: "press", Search: core.SearchConfig{Mode: "lexical"}, Documentation: &core.DocumentationConfig{Directory: "manual", Versions: []string{"1", "2", "3"}}}}}
	put := func(name, content string) { manualFixture(t, filepath.Join(root, name), content) }
	put("content/news.md", "---\ntitle: Release news\ndate: 2025-01-20\n---\nNewsroom.\n")
	put("manual/index.md", "# Handbook\n\nSee [build](guides/build.md#run).\n")
	put("manual/guides/build.md", "---\ntitle: Build the project\n---\n## Run\n\nOldfeature.\n")
	put("manual/new.md", "---\ntitle: Build the project\ndocs: {slug: guides/build, since: '2'}\n---\n## Run\n\nNewfeature.\n")
	put("manual/three.md", "---\ntitle: Third release\ndocs: {since: '3'}\n---\nThird release.\n")
	out := filepath.Join(root, "public")
	opts := Options{OutDir: out}
	if _, err := Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(out, name))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	contains := func(s string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("missing %q", w)
			}
		}
	}
	lacks := func(s string, want ...string) {
		t.Helper()
		for _, w := range want {
			if strings.Contains(s, w) {
				t.Errorf("unexpected %q", w)
			}
		}
	}
	contains(read("index.html"), "Release news", `href="/site/docs/"`)
	lacks(read("index.html"), "Build the project")
	contains(read("news/index.html"), "Anonymous")
	has := read("docs/v/2/guides/build/index.html")
	contains(has, "Newfeature", "Manual contents", "On this page", "TechArticle", `href="/site/docs/v/1/guides/build/"`, "manual-2-manifest")
	lacks(has, "Anonymous", "author-card", "Oldfeature", "Third release")
	contains(read("docs/v/3/three/index.html"), "1 (overview)")
	contains(read("docs/v/2/index.html"), `href="/site/docs/v/2/guides/build/#run"`)
	contains(read("docs/index.html"), "/site/docs/v/3/")
	contains(read("sitemap.xml"), "https://example.org/site/docs/v/1/guides/build/")
	for _, name := range []string{"feed.json", "atom.xml", "rss.xml"} {
		contains(read(name), "Release news")
		lacks(read(name), "Handbook", "Newfeature")
	}
	var hashes []string
	for _, version := range []string{"1", "2", "3"} {
		var entries []manualManifestPage
		if err := json.Unmarshal([]byte(read("docs/v/"+version+"/manifest.json")), &entries); err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.Slug != "guides/build" {
				continue
			}
			if content := read("docs/objects/" + entry.BodyHash + ".md"); digest([]byte(content)) != entry.BodyHash {
				t.Fatal("wrong public Markdown digest")
			}
			if len(entry.Sections) != 2 {
				t.Fatalf("sections = %v", entry.Sections)
			}
			section := entry.Sections[1]
			contains(read("docs/objects/"+section.TextHash+".txt"), "Run")
			hashes = append(hashes, section.TextHash)
		}
	}
	if len(hashes) != 3 || hashes[0] == hashes[1] || hashes[1] != hashes[2] {
		t.Fatalf("section reuse = %v", hashes)
	}
	for _, tc := range []struct{ version, query, url string }{{"1", "oldfeature", "/site/docs/v/1/guides/build/#run"}, {"2", "oldfeature", ""}, {"", "oldfeature", ""}, {"", "newfeature", "/site/docs/v/3/guides/build/#run"}, {"", "newsroom", "/site/news/"}, {"3", "newsroom", ""}} {
		ix, e := SearchIndexForVersion(cfg, opts, tc.version)
		if e != nil {
			t.Fatal(e)
		}
		got := ix.Search(tc.query, 5)
		if tc.url == "" {
			if len(got) != 0 {
				t.Errorf("%+v: %+v", tc, got)
			}
		} else if len(got) != 1 || got[0].URL != tc.url {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if _, err := SearchIndexForVersion(cfg, opts, "4"); err == nil {
		t.Fatal("missing release accepted")
	}
	cfg.Sites[0].Documentation.Versions = []string{"2", "3"}
	// A rebuild sweeps both the retired release and unreferenced objects.
	put("manual/index.md", "# Handbook\n\nSee [build](new.md#run).\n")
	put("manual/guides/build.md", "---\ndraft: true\n---\n")
	if _, err := Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"docs/v/1/index.html", "docs/objects/" + hashes[0] + ".txt"} {
		if _, err := os.Stat(filepath.Join(out, name)); !os.IsNotExist(err) {
			t.Errorf("retired output %s: %v", name, err)
		}
	}
}

func TestManualMountAndSourceIsolation(t *testing.T) {
	root := t.TempDir()
	manualFixture(t, filepath.Join(root, "manual/index.md"), "# Guide")
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Test", Documentation: &core.DocumentationConfig{Directory: "manual", Versions: []string{"1"}}}}}
	for _, theme := range []string{"minimal", "press-gazette", "press-broadsheet", "custom"} {
		cfg.Sites[0].Theme = theme
		manualFixture(t, filepath.Join(root, "themes/custom/page.html"), "local blog markup")
		out := filepath.Join(root, "public")
		if _, err := Run(cfg, Options{OutDir: out}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "docs/v/1/index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "Manual contents") {
			t.Errorf("theme %s lacks manual navigation", theme)
		}
	}
	opts := Options{OutDir: filepath.Join(root, "public")}
	manualFixture(t, filepath.Join(root, "content/docs.md"), "# Conflicting post")
	if _, err := Run(cfg, opts); err == nil || !strings.Contains(err.Error(), "documentation mount") {
		t.Fatalf("overlapping output: %v", err)
	}
	cfg.Sites[0].Documentation.Directory = "content"
	if _, err := Run(cfg, opts); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("overlapping input: %v", err)
	}
	cfg.Sites[0].Documentation.Directory = "../manual"
	if _, err := Run(cfg, opts); err == nil {
		t.Fatal("accepted parent input")
	}
}

func TestManualFilesystemBoundaries(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Test", Documentation: &core.DocumentationConfig{Directory: "manual", Versions: []string{"1"}}}}}
	manualFixture(t, filepath.Join(root, "manual/index.md"), "![Diagram](diagram.png)\n")
	manualFixture(t, filepath.Join(root, "manual/.private"), "unpublished")
	if err := os.Symlink(".private", filepath.Join(root, "manual/diagram.png")); err != nil {
		t.Skip(err)
	}
	opts := Options{OutDir: filepath.Join(root, "public")}
	if _, err := Run(cfg, opts); err == nil {
		t.Fatal("accepted symlinked asset")
	}
	manualFixture(t, filepath.Join(root, "manual/index.md"), "# Manual\n")
	if err := os.Mkdir(opts.OutDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(opts.OutDir, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(cfg, opts); err == nil {
		t.Fatal("accepted escaping output symlink")
	}
	files, err := os.ReadDir(outside)
	if err != nil || len(files) != 0 {
		t.Fatalf("external directory changed: %v %v", files, err)
	}
	if err := os.Symlink(filepath.Join(root, "manual"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	opts.OutDir = filepath.Join(root, "linked/new")
	if _, err := Run(cfg, opts); err == nil || !strings.Contains(err.Error(), "overlaps documentation") {
		t.Fatalf("output through symlink parent: %v", err)
	}
}

func TestColophonManualExample(t *testing.T) {
	cfg, err := config.Load(filepath.Join("..", "..", "examples", "colophon-manual"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	prefix := "/preview/"
	if _, err := Run(cfg, Options{OutDir: out, BasePath: prefix}); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"0.0.34", "0.0.35", "0.0.36"} {
		ix, err := SearchIndexForVersion(cfg, Options{BasePath: prefix}, version)
		if err != nil {
			t.Fatal(err)
		}
		hits := ix.Search("getFeed", 1)
		expected := prefix + manualRoute(version, "reference/feed") + "#"
		if len(hits) != 1 || !strings.HasPrefix(hits[0].URL, expected) {
			t.Fatalf("%s search: %+v", version, hits)
		}
		anchor := strings.TrimPrefix(hits[0].URL, expected)
		b, err := os.ReadFile(filepath.Join(out, manualRoute(version, "reference/feed"), "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`id="` + anchor + `"`, `data-docref-form`, `href="#` + anchor + `"`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s missing %q", version, want)
			}
		}
	}
	toc := tableOfContents(`<h3 id="api">Routes &amp; responses</h3>`)
	if len(toc) != 1 || toc[0]["text"] != "Routes & responses" {
		t.Errorf("outline = %v", toc)
	}
}

func TestManualAlongsideObsidianBlog(t *testing.T) {
	root := t.TempDir()
	manualFixture(t, filepath.Join(root, "manual/index.md"), "# Guide")
	src := config.SourceConfig{ID: "blog", Driver: "obsidian", Settings: map[string]any{"vault": ".", "path": "Blog"}}
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{src}, Sites: []core.Site{{Title: "Test", Documentation: &core.DocumentationConfig{Directory: "manual", Versions: []string{"1"}}}}}
	opts := Options{OutDir: filepath.Join(root, "public")}
	if _, err := Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	src.Settings["path"] = []string{"Blog", "manual"}
	if _, err := Run(cfg, opts); err == nil || !strings.Contains(err.Error(), "overlaps blog source") {
		t.Fatalf("overlap in second folder: %v", err)
	}
}
