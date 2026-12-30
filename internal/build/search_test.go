package build

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	assets "github.com/jmylchreest/indicis/embed/go"
	"github.com/jmylchreest/indicis/go/search"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestSearchManifestName(t *testing.T) {
	if got := searchManifestName("", ""); got != "manifest.json" {
		t.Errorf("no site/env = %q, want manifest.json", got)
	}
	prod := searchManifestName("blog", "production")
	if prod != searchManifestName("blog", "production") {
		t.Error("not deterministic")
	}
	if prod == searchManifestName("blog", "preview") {
		t.Error("different envs on one site must differ")
	}
	// The site ID is in the hash: same env name on two sites must not collide.
	if searchManifestName("blog", "production") == searchManifestName("docs", "production") {
		t.Error("same env name on different sites must differ")
	}
	if !strings.HasPrefix(prod, "manifest-") || !strings.HasSuffix(prod, ".json") ||
		strings.Contains(prod, "production") || strings.Contains(prod, "blog") {
		t.Errorf("name = %q, want manifest-<hash>.json with no site/env name", prod)
	}
}

func TestSearchBaseURL(t *testing.T) {
	// Unrouted: the reader loads the index from the local base_path.
	if got := searchBaseURL(core.NewRouter(nil, nil), "/"); got != "/_search/" {
		t.Errorf("unrouted = %q, want /_search/", got)
	}
	// Routed to an object store: the reader loads it cross-origin from the store's URL.
	r := core.NewRouter(
		[]core.RouteRule{{Match: "_search/**", Publisher: "r2", BaseURL: "https://cdn.example.com"}},
		[]string{"r2"},
	)
	if got := searchBaseURL(r, "/"); got != "https://cdn.example.com/_search/" {
		t.Errorf("routed = %q, want https://cdn.example.com/_search/", got)
	}
}

func TestPublicSearchPassages(t *testing.T) {
	docs := []search.Doc{
		{ID: "large", Body: strings.Repeat("prefix ", 150000) + "oversizedneedle"},
		{ID: "normal", Body: strings.Repeat("normal ", 300) + "normalneedle"},
	}
	files := map[string][]byte{}
	writer := searchWriter{write: func(name string, data []byte) error { files[name] = data; return nil }}
	m, err := search.Build(docs, writer, publicSearchOptions("manifest.json", false))
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		var card struct{ Passages, Text string }
		if err := json.Unmarshal(files["_search/"+m.Docs[doc.ID].Frag], &card); err != nil {
			t.Fatal(err)
		}
		if card.Text == "" || (card.Passages != "") != (doc.ID == "normal") {
			t.Errorf("unexpected preview or passages for %s", doc.ID)
		}
	}
}

func TestHTMLToText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"<p>Read <a href='/'>this</a>, then use <code>go</code>.</p>", "Read this, then use go."},
		{"<pre><span>co</span><span>lophon</span> <span>build</span></pre>", "colophon build"},
		{"<p>one<br>two</p><table><tr><td>three</td><td>four</td></tr></table>", "one two three four"},
		{"<span title='x > y'>yes</span><!-- > comment --><i hidden>no</i>", "yes"},
		{"<template><p>ignore</p></template><span aria-hidden='true'>#</span>Heading", "Heading"},
		{"<p>See <img alt='diagram'>.</p>", "See diagram."},
		{"<img alt='one'><img alt='two'>three", "one two three"},
		{"<fieldset>alpha</fieldset><fieldset>beta</fieldset>", "alpha beta"},
		{"<p>Before</p>" + strings.Repeat("<div>", 520) + "middle<script>ignore</script>" + strings.Repeat("</div>", 520) + "<p>After</p>", "Before middle After"},
		{"<div hidden><div>ignore</div>also ignored</div><img hidden alt='no'>visible", "visible"},
		{"<img alt='A &amp; B'><img alt=''><p>Details</p>", "A & B Details"},
		{"<code>&amp;lt;x&amp;gt;</code>", "&lt;x&gt;"},
		{"<p>Hello <b>world</b></p>", "Hello world"},
		{"<h1>Title</h1>\n<p>Body text.</p>", "Title Body text."},
		{`<script>var x=1;</script><p>visible</p>`, "visible"},
		{"a &amp; b &lt;tag&gt;", "a & b <tag>"},
		{"  spaced   out  ", "spaced out"},
	}
	for _, c := range cases {
		if got := htmlToText(c.in); got != c.want {
			t.Errorf("htmlToText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPagesToSearchDocs(t *testing.T) {
	pages := []page{
		{Title: "Hello", URL: "posts/hello/", HTML: "<p>first post body</p>", Type: "post"},
		{Title: "About", URL: "about/", HTML: "<p>about page</p>", Type: "page"},
	}
	docs := pagesToSearchDocs(pages, "/repo/")
	if len(docs) != 2 {
		t.Fatalf("got %d docs", len(docs))
	}
	if docs[0].ID != "posts/hello/" || docs[0].URL != "/repo/posts/hello/" {
		t.Errorf("doc0 id/url = %q/%q", docs[0].ID, docs[0].URL)
	}
	if docs[0].Body != "first post body" || docs[0].Meta["type"] != "post" {
		t.Errorf("doc0 body/meta = %q/%v", docs[0].Body, docs[0].Meta)
	}

	// Empty base path → absolute root-relative link.
	docs = pagesToSearchDocs(pages, "")
	if docs[1].URL != "/about/" {
		t.Errorf("empty base_path link = %q, want /about/", docs[1].URL)
	}
}

func TestPublishSearchDiscovery(t *testing.T) {
	site := core.Site{ID: "journal", Title: "Journal", BaseURL: "https://journal.example/blog/", Search: core.SearchConfig{Mode: "lexical"}}
	remote := core.SearchSource{Name: `Reference & <guides>`, URL: "https://indexes.example/store/manifest-123.json", SiteURL: "https://docs.example/"}
	for _, tc := range []struct {
		description, base, expected string
		federation                  bool
	}{
		{"mapped prefix", "/example/_search/", "https://journal.example/example/_search/", false},
		{"routed index", "https://objects.example/bucket/_search/", "https://objects.example/bucket/_search/", true},
	} {
		t.Run(tc.description, func(t *testing.T) {
			files := map[string][]byte{}
			write := func(name string, data []byte) error { files[name] = data; return nil }
			site.Search.Sources = nil
			if tc.federation {
				site.Search.Sources = []core.SearchSource{remote, {Name: "Discovered", Discover: "https://manual.example/app/"}}
			}
			if err := writeSearchUI(write, site, tc.base, searchManifestName(site.ID, "production")); err != nil {
				t.Fatal(err)
			}
			var entry core.SearchSource
			if err := json.Unmarshal(files["search-index.json"], &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Name != "Journal" || entry.URL != tc.expected+searchManifestName("journal", "production") || entry.SiteURL != site.BaseURL {
				t.Errorf("descriptor: %+v", entry)
			}
			js := string(files["search-ui.js"])
			if tc.federation {
				if !bytes.Equal(files["search-reader.js"], []byte(assets.Standalone()["search.js"])) || !strings.Contains(js, `"discover":"https://manual.example/app/"`) || !strings.Contains(js, remote.URL) || strings.Contains(js, "<guides>") {
					t.Error("unexpected federation bootstrap or missing local reader")
				}
			} else if files["search-reader.js"] != nil || !strings.Contains(js, "attachSearch(null)") {
				t.Error("unexpected single-site assets")
			}
		})
	}
}

func TestSnapshotPlans(t *testing.T) {
	pageDoc := search.Doc{ID: "post", Title: "Build · Notes", Body: "preview"}
	section := search.Doc{ID: "manual:guide#publish", Title: "Guide · Publish", Body: "preview"}
	for _, tc := range []struct {
		name   string
		docs   []search.Doc
		fusion string
	}{
		{"pages", []search.Doc{pageDoc}, ""},
		{"manual", []search.Doc{section}, search.RRF},
		{"mixed", []search.Doc{pageDoc, section}, search.RRF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			collection, _ := snapshotPlan(tc.docs)
			plan := collection.Plans["default"]
			if tc.fusion == "" {
				if plan.Fusion != "" || len(plan.Engines) != 1 || collection.Engines[plan.Engines[0]].Type != search.BM25F {
					t.Fatalf("whole-page plan = %+v", collection)
				}
			} else if plan.Fusion != tc.fusion || len(plan.Engines) != 2 {
				t.Fatalf("plan = %+v", plan)
			}
			if tc.name == "mixed" && collection.Engines["page"].Fields[0].Text["post"] != pageDoc.Title {
				t.Fatal("ordinary title was split")
			}
			hits, err := queryCLI(tc.docs, "previow", 10)
			if err != nil || len(hits) != len(tc.docs) {
				t.Fatalf("typo results: %v, %v", hits, err)
			}
			reader, err := openMemorySnapshot(tc.docs)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			want, err := reader.Search("previow", 10)
			if err != nil || !reflect.DeepEqual(hits, want) {
				t.Fatalf("CLI results %+v differ from snapshot %+v, err %v", hits, want, err)
			}
			if _, err := queryCLI(tc.docs, strings.Repeat("a", 4097), 10); !errors.Is(err, search.ErrLimit) {
				t.Fatalf("oversized query: %v", err)
			}
		})
	}
}

func buildSnapshot(docs []search.Doc, dst search.Writer, opts search.BuildOptions) (*search.Manifest, error) {
	return configuredSnapshot(docs, dst, opts, core.SearchConfig{})
}
func snapshotPlan(docs []search.Doc) (search.Collection, search.Params) {
	collection, params, err := configuredPlan(docs, core.SearchRanking{})
	if err != nil {
		panic(err)
	}
	return collection, params
}
func queryCLI(docs []search.Doc, query string, limit int) ([]search.Result, error) {
	return configuredQuery(docs, query, limit, core.SearchRanking{})
}

func TestSearchBenchmark(t *testing.T) {
	docs := []search.Doc{{ID: "manual:guide#setup", URL: "/guide/#setup", Title: "Guide · Setup", Body: "installation"}, {ID: "other", URL: "/other", Title: "Other", Body: "hosting"}}
	for _, targets := range [][]string{{"unknown"}, {"other", "/other"}, {""}} {
		if _, err := resolveJudgments(docs, []SearchJudgment{{"setup", targets}}); err == nil {
			t.Fatalf("accepted %v", targets)
		}
	}
	qs, err := resolveJudgments(docs, []SearchJudgment{{"setup", []string{"guide#setup"}}, {"hosting", []string{"/other"}}, {"absent", nil}})
	if err != nil {
		t.Fatal(err)
	}
	for format, version := range map[string]int{"compact": 3, "paged": 5} {
		for _, fusion := range []string{"rrf", "weighted-rrf", "sum", "max"} {
			t.Run(format+"/"+fusion, func(t *testing.T) {
				scope := core.SearchScope{Fusion: fusion, Engines: []core.SearchEngine{{Engine: "fields"}, {Engine: "bm25f"}}}
				if fusion == "weighted-rrf" {
					scope.FusionWeights = []float64{2, 1}
				}
				cfg := core.SearchConfig{Mode: "lexical", Storage: core.SearchStorage{Format: format}, Ranking: core.SearchRanking{Manual: scope}}
				result, err := measureSearch(docs, cfg, qs, 2)
				if err != nil {
					t.Fatal(err)
				}
				if result.Judged != 2 || result.Accuracy == nil || *result.Accuracy != (SearchAccuracy{1, 1, 1}) || len(result.Results) != 3 || result.Version != version || result.Bytes <= 0 || result.P95MS < result.MedianMS {
					t.Fatalf("%+v", result)
				}
			})
		}
	}
}

func TestSearchSnippetStrategy(t *testing.T) {
	site := core.Site{ID: "test", BaseURL: "https://site.example/", Search: core.SearchConfig{Mode: "lexical", Snippets: core.SearchSnippets{Strategy: "coverage"}}}
	files := snapshotFiles{}
	if err := writeSearchUI(files.Put, site, "/_search/", "manifest.json"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(files["search-ui.js"], []byte(`attachSearch(null, "coverage")`)) {
		t.Fatal("missing snippet strategy")
	}
}

func TestPageRRFPreset(t *testing.T) {
	ranking := core.SearchRanking{Profile: "rrf"}
	c, params, err := configuredPlan([]search.Doc{{ID: "post"}}, ranking)
	if err != nil {
		t.Fatal(err)
	}
	plan := c.Plans["default"]
	if plan.Fusion != "rrf" || len(plan.Engines) != 2 || params.K1 != 4 || params.B != 0.75 {
		t.Fatal(plan, params)
	}
	first, second := c.Engines[plan.Engines[0]], c.Engines[plan.Engines[1]]
	if first.Type != search.BM25F || first.Fields[0].Weight != 8 || second.Type != search.BM25 {
		t.Fatal(first, second)
	}
}
