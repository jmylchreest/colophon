package build

import (
	"encoding/json"
	"os"
	"os/exec"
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
	put("content/news.md", "---\ntitle: Release news\ndate: 2025-01-20\ngroup: releases\n---\nNewsroom.\n"+strings.Repeat("release ", 220)+"newsneedle")
	put("manual/index.md", "# Handbook\n\nSee [build](guides/build.md#run) and [[group:releases|Release collection]]. Example: `[[group:releases]]`.\n")
	put("manual/guides/build.md", "---\ntitle: Build the project\n---\n## Run\n\nOldfeature.\n"+strings.Repeat("handbook ", 200)+"manualneedle")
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
	// A term beyond the initial preview must be reachable from each manifest,
	// including an older manual release absent from the current site index.
	manifest := searchManifestName("demo", "")
	for _, asset := range []string{"reader.js", "scorer.js", "fields.js", "search.js"} {
		if read("_search/"+asset) == "" {
			t.Errorf("missing search reader asset %q", asset)
		}
	}
	for name, needle := range map[string]string{manifest: "newsneedle", "manual-1-" + manifest: "manualneedle"} {
		var index struct {
			Version   int      `json:"v"`
			Fragments []string `json:"fragments"`
		}
		if err := json.Unmarshal([]byte(read("_search/"+name)), &index); err != nil || index.Version != 3 {
			t.Fatalf("%s version = %d, err = %v", name, index.Version, err)
		}
		var passages strings.Builder
		for _, fragment := range index.Fragments {
			var card struct{ Passages string }
			if err := json.Unmarshal([]byte(read("_search/"+fragment)), &card); err != nil {
				t.Fatal(err)
			}
			if card.Passages == "" {
				continue
			}
			var directory []struct{ File string }
			if err := json.Unmarshal([]byte(read("_search/"+card.Passages)), &directory); err != nil {
				t.Fatal(err)
			}
			for _, entry := range directory {
				passages.WriteString(read("_search/" + entry.File))
			}
		}
		contains(passages.String(), needle)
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
	// Editions 2 and 3 share the same chapter body but have distinct identities.
	for _, version := range []string{"1", "2", "3"} {
		path := "docs/v/" + version + "/guides/build/"
		url := "https://example.org/site/" + path
		title := "Build the project · " + version
		contains(read(path+"index.html"),
			`<link rel="canonical" href="`+url+`">`,
			`<title>`+title+` · Demo</title>`,
			`property="og:title" content="`+title+`"`,
			`name="twitter:title" content="`+title+`"`,
			`name="description" content="Demo (`+version+`) · Build the project"`,
			`"headline":"`+title+`"`, `"version":"`+version+`"`)
		contains(read("sitemap.xml"), "<loc>"+url+"</loc>")
	}
	for _, name := range []string{"feed.json", "atom.xml", "rss.xml"} {
		contains(read(name), "Release news")
		lacks(read(name), "Handbook", "Newfeature")
	}
	for _, version := range []string{"1", "2", "3"} {
		contains(read("docs/v/"+version+"/index.html"), `href="/site/groups/releases/">Release collection</a>`, `<code>[[group:releases]]</code>`)
	}
	for _, format := range []string{"rss.xml", "atom.xml", "feed.json"} {
		body := read("groups/releases/" + format)
		contains(body, "https://example.org/site/groups/releases/"+format, "https://example.org/site/news/")
		lacks(body, "https://example.org/site/docs/v/")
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
		got, searchErr := SearchForVersion(cfg, opts, tc.version, tc.query, 5)
		if searchErr != nil {
			t.Fatal(searchErr)
		}
		if tc.url == "" {
			if len(got) != 0 {
				t.Errorf("%+v: %+v", tc, got)
			}
		} else if len(got) != 1 || got[0].URL != tc.url {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if _, err := SearchForVersion(cfg, opts, "4", "oldfeature", 5); err == nil {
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
		hits, searchErr := SearchForVersion(cfg, Options{BasePath: prefix}, version, "getFeed", 1)
		if searchErr != nil {
			t.Fatal(searchErr)
		}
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

func manualGit(t *testing.T, app string) func(...string) {
	return func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = app
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Author", "GIT_AUTHOR_EMAIL=author@example.org", "GIT_COMMITTER_NAME=CI", "GIT_COMMITTER_EMAIL=ci@example.org", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, output, err)
		}
	}
}

func TestGitManualPlanMatchesPublishedPagesAndSearch(t *testing.T) {
	root := t.TempDir()
	// The publishing site owns the theme and config. Application refs live in a nested repository.
	app := filepath.Join(root, "app")
	manualFixture(t, filepath.Join(app, "manual/index.md"), "# Guide\n\nSee [reference](reference.md).\n")
	manualFixture(t, filepath.Join(app, "manual/reference.md"), "# Reference\n\nShipped command.\n")
	git := manualGit(t, app)
	git("init", "-qb", "main")
	git("add", "manual")
	git("commit", "-qm", "Document first release")
	git("tag", "v1.0.0")
	git("tag", "v1.1.0")
	manualFixture(t, filepath.Join(app, "manual/reference.md"), "# Reference\n\nUnreleased command.\n")
	git("commit", "-qam", "Document development command")
	git("branch", "maintenance")
	manualFixture(t, filepath.Join(app, "manual/reference.md"), "# Uncommitted\n")
	doc := &core.DocumentationConfig{Directory: "app/manual", Git: &core.DocumentationGit{Branches: []core.DocumentationBranch{{Name: "dev", Ref: "main"}, {Name: "lts-next", Ref: "maintenance"}}}}
	cfg := &config.Config{Root: root, Sites: []core.Site{{ID: "site", Title: "Manual", BaseURL: "https://example.org/prefix", Search: core.SearchConfig{Mode: "lexical"}, Documentation: doc}}}
	opts := Options{OutDir: filepath.Join(root, "public")}
	plan, err := PlanDocumentation(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Default != "1.1.0" || len(plan.Editions) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err = Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(opts.OutDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	var discovery struct {
		Editions []editionInfo `json:"editions"`
	}
	if err = json.Unmarshal([]byte(read("docs/manifest.json")), &discovery); err != nil {
		t.Fatal(err)
	}
	if len(discovery.Editions) != len(plan.Editions) {
		t.Fatalf("discovery editions = %+v", discovery.Editions)
	}
	for _, ed := range discovery.Editions {
		if !strings.HasPrefix(ed.SearchManifest, "/prefix/_search/manual-"+ed.Version+"-") {
			t.Fatalf("wrong document search URL: %+v", ed)
		}
		if len(read(strings.TrimPrefix(ed.SearchManifest, "/prefix/"))) == 0 {
			t.Fatalf("empty search index for %s", ed.Version)
		}
	}
	for _, ed := range plan.Editions {
		if len(ed.Commit) != 40 || ed.Ref == "" {
			t.Fatalf("missing Git provenance in %+v", ed)
		}
		body := read(ed.Path + "reference/index.html")
		picker := body
		for _, label := range []string{">Next (dev)</a>", ">Next (lts-next)</a>", ">1.1.0</a>", ">1.0.0</a>"} {
			var found bool
			_, picker, found = strings.Cut(picker, label)
			if !found {
				t.Fatalf("%s: missing or out-of-order edition %s", ed.Version, label)
			}
		}
		var published []manualManifestPage
		if err = json.Unmarshal([]byte(read(ed.Path+"manifest.json")), &published); err != nil {
			t.Fatal(err)
		}
		for i, p := range ed.Pages {
			if p.Slug != published[i].Slug || p.Since != published[i].Since || p.BodyHash != published[i].BodyHash {
				t.Fatalf("plan and manifest disagree: %+v, %+v", p, published[i])
			}
			want := "1.0.0"
			if p.Slug == "reference" && ed.Kind == "branch" {
				want = ed.Version
			}
			if p.Since != want {
				t.Errorf("%s %q since %s, want %s", ed.Version, p.Slug, p.Since, want)
			}
		}
		want := "Shipped command."
		if ed.Kind == "branch" {
			want = "Unreleased command."
		}
		if strings.Contains(body, "Uncommitted") || !strings.Contains(body, want) || !strings.Contains(read(ed.Path+"index.html"), `href="/prefix/`+ed.Path+`reference/"`) {
			t.Errorf("wrong snapshot or link for %s", ed.Version)
		}
	}
	for _, tc := range []struct{ version, want string }{{"", ""}, {"1.0.0", ""}, {"dev", "/prefix/docs/branches/dev/reference/"}} {
		got, searchErr := SearchForVersion(cfg, opts, tc.version, "unreleased", 10)
		if searchErr != nil {
			t.Fatal(searchErr)
		}
		if (tc.want == "" && len(got) != 0) || (tc.want != "" && (len(got) != 1 || got[0].URL != tc.want)) {
			t.Errorf("search %s = %v", tc.version, got)
		}
	}
	if !strings.Contains(read("docs/index.html"), "/prefix/docs/v/1.1.0/") {
		t.Error("wrong stable redirect")
	}
	doc.Git.TagPrefix = "app-v"
	plan, err = PlanDocumentation(cfg)
	if err != nil || plan.Default != "dev" {
		t.Fatalf("branch-only plan = %+v, %v", plan, err)
	}
	doc.Versions = []string{"1"}
	if _, err = PlanDocumentation(cfg); err == nil {
		t.Fatal("accepted both version sources")
	}
}

func TestBuildReleaseImportedAfterSoftwareTag(t *testing.T) {
	root := t.TempDir()
	git := manualGit(t, root)
	git("init", "-qb", "main")
	manualFixture(t, filepath.Join(root, "docs/docs/intro.md"), "# Old Docusaurus site")
	git("add", ".")
	git("commit", "-qm", "Release software")
	git("tag", "v1.0.0")
	manualFixture(t, filepath.Join(root, "doc/index.md"), "# Dev manual\n\nDevelopmentonly.")
	manualFixture(t, filepath.Join(root, "doc/.releases/1.0.0/index.md"), "# Historical manual\n\n## Import\n\nHistoricalonly.")
	git("add", "doc")
	git("commit", "-qm", "Convert the old manual in the same software repository")
	cfg := &config.Config{Root: root, Sites: []core.Site{{ID: "app", BaseURL: "https://example.org/app", Search: core.SearchConfig{Mode: "lexical"}, Documentation: &core.DocumentationConfig{Directory: "doc", Git: &core.DocumentationGit{ImportsFrom: "main", Branches: []core.DocumentationBranch{{Name: "dev", Ref: "main"}}}}}}}
	opts := Options{OutDir: filepath.Join(root, "public")}
	if _, err := Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(opts.OutDir, "docs/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var disc struct {
		Editions []editionInfo `json:"editions"`
	}
	if err := json.Unmarshal(data, &disc); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanDocumentation(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(disc.Editions) != 2 || len(plan.Editions) != 2 || plan.Default != "1.0.0" {
		t.Fatalf("unexpected manifest %s or plan %+v", data, plan)
	}
	release := disc.Editions[1]
	source := release.ImportedFrom
	if source == nil || plan.Editions[1].ImportedFrom == nil || *source != *plan.Editions[1].ImportedFrom || source.Commit == release.Commit || source.Directory != "doc/.releases/1.0.0" || release.Ref != "refs/tags/v1.0.0" {
		t.Fatalf("wrong provenance: %+v", release)
	}
	for _, version := range []string{"", "1.0.0", "dev"} {
		rows, searchErr := SearchForVersion(cfg, opts, version, "historicalonly", 10)
		if searchErr != nil {
			t.Fatal(searchErr)
		}
		if version == "dev" {
			if len(rows) != 0 {
				t.Errorf("dev includes the archived page: %+v", rows)
			}
		} else if len(rows) != 1 || rows[0].URL != "/app/docs/v/1.0.0/#import" {
			t.Errorf("%q historical hits: %+v", version, rows)
		}
	}
}

func TestThemeHintsInTemplates(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{ID: "demo", Title: "Demo", BaseURL: "https://example.org/site", Theme: "sample", Documentation: &core.DocumentationConfig{Directory: "manual", Versions: []string{"1"}}}}}
	put := func(name, body string) { manualFixture(t, filepath.Join(root, name), body) }
	put("themes/sample/theme.yaml", "base: press\n")
	put("themes/sample/post.html", "{{ theme.hints.label }}|{{ theme.private }}|{{ title }}")
	put("themes/sample/layouts/manual.html", "{{ theme.hints.label }}")
	put("themes/sample/index.html", `{% for item in pages %}{{ item.theme.hints.label }}{% endfor %}|{% for item in groups.reading.items %}{% if item.theme.hints.nav.open %}{{ item.theme.hints.label }}{% endif %}{% endfor %}`)
	put("content/story.md", "---\ntitle: Story\ndate: 2025-02-01\ngroup: reading\ntheme: {private: hidden, hints: {label: '<Guide>', nav: {open: true}}}\n---\nText")
	put("content/plain.md", "---\ntitle: Plain\ndate: 2025-02-02\n---\nText")
	put("manual/index.md", "---\ntitle: Manual\ntheme: {hints: {label: Intro}}\n---\nText")
	out := filepath.Join(root, "public")
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"story/": "&lt;Guide&gt;||Story", "plain/": "||Plain", "": "&lt;Guide&gt;|&lt;Guide&gt;", "groups/reading/": "&lt;Guide&gt;|&lt;Guide&gt;", "docs/v/1/": "Intro"} {
		data, err := os.ReadFile(filepath.Join(out, name, "index.html"))
		if err != nil || strings.TrimSpace(string(data)) != want {
			t.Errorf("%s: got %.150s, want %s, err %v", name, data, want, err)
		}
	}
}

func TestGitManualTagSelectors(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	manualFixture(t, filepath.Join(app, "manual/index.md"), "# Guide\n\nPinnedcontent.\n")
	git := manualGit(t, app)
	git("init", "-qb", "main")
	git("add", "manual")
	git("commit", "-qm", "Pinned edition")
	git("tag", "-a", "app-v1.2.3-rc.1", "-m", "Candidate")
	manualFixture(t, filepath.Join(app, "manual/index.md"), "# Guide\n\nNewercontent.\n")
	git("commit", "-qam", "New edition")
	git("tag", "release/api/2.0.0")
	git("tag", "release/api/3.0.0-dev.1")
	git("tag", "v9.0.0")
	manualFixture(t, filepath.Join(root, "colophon.yaml"), `sites:
  - id: docs
    title: Guide
    base_url: https://example.org/
    search: lexical
    documentation:
      directory: app/manual
      git:
        tags:
          - regex: '^app-v(?P<version>.+)$'
          - glob: 'release/**'
        exclude:
          - glob: '**/*-dev.*'
        sort: semver
        latest: 1.2.3-rc.1
`)
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanDocumentation(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Editions) != 2 || plan.Editions[0].Ref != "refs/tags/app-v1.2.3-rc.1" || plan.Editions[1].Version != "2.0.0" || plan.Default != "1.2.3-rc.1" {
		t.Fatalf("%+v", plan)
	}
	opts := Options{OutDir: filepath.Join(root, "public")}
	if _, err = Run(cfg, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(opts.OutDir, "docs/index.html")), "/docs/v/1.2.3-rc.1/") {
		t.Fatal("wrong landing page")
	}
	var manifest struct {
		Latest string `json:"latest"`
	}
	if err = json.Unmarshal([]byte(read(t, filepath.Join(opts.OutDir, "docs/manifest.json"))), &manifest); err != nil || manifest.Latest != plan.Default {
		t.Fatal(manifest, err)
	}
	hits, err := SearchForVersion(cfg, opts, "", "pinnedcontent", 5)
	if err != nil || len(hits) != 1 || hits[0].URL != "/docs/v/1.2.3-rc.1/" {
		t.Fatal(hits, err)
	}
}
