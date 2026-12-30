package build

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	assets "github.com/jmylchreest/indicis/embed/go"
	"github.com/jmylchreest/indicis/embed/go/engines"
	"github.com/jmylchreest/indicis/go/search"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/jmylchreest/colophon/markdown"
)

// Use the manual section boundaries and rendered text that visitors search.
// The generated site tree is optional and may be stale.
func relevanceDocs(t *testing.T) []search.Doc {
	root := "../../docs"
	m := manualCollection{objects: map[string][]byte{}}
	var release manualRelease
	for _, pattern := range []string{"*.md", "providers/*.md", "howto/*.md"} {
		files, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if filepath.Base(file) == "PLAN.md" {
				continue
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			_, body, err := markdown.ParseFrontmatter(raw)
			if err != nil {
				t.Fatal(err)
			}
			node := sharedMarkdown.Parser().Parse(text.NewReader(body))
			h, ok := node.FirstChild().(*ast.Heading)
			if !ok || h.Level != 1 {
				t.Fatalf("missing title in %s", file)
			}
			var p manualPage
			p.Title = string(h.Lines().Value(body))
			node.RemoveChild(node, h)
			var buf bytes.Buffer
			if err := sharedMarkdown.Renderer().Render(&buf, body, node); err != nil {
				t.Fatal(err)
			}
			p.content = buf.String()
			rel, err := filepath.Rel(root, file)
			if err != nil {
				t.Fatal(err)
			}
			p.Slug = strings.TrimSuffix(filepath.ToSlash(rel), ".md")
			p.route = p.Slug + "/"
			if os.Getenv("COLOPHON_PAGES") != "" {
				release.searchDocs = append(release.searchDocs, search.Doc{ID: p.Slug, Title: p.Title, URL: p.route, Body: htmlToText(p.content)})
			} else {
				m.indexPage(&release, &p, "/")
			}
		}
	}
	for i := range release.searchDocs {
		d := &release.searchDocs[i]
		d.ID = strings.TrimPrefix(d.ID, "manual:")
	}
	return release.searchDocs
}

type relevanceCase struct {
	query string
	want  []string
}

func judgments(t *testing.T, docs []search.Doc) []relevanceCase {
	ids := map[string]bool{}
	for _, d := range docs {
		if ids[d.ID] {
			t.Fatalf("duplicate section %s", d.ID)
		}
		ids[d.ID] = true
	}
	name := "queries.tsv"
	if os.Getenv("COLOPHON_CHECK") != "" {
		name = "check.tsv"
	}
	raw, err := os.ReadFile("../../benchmarks/indicis/relevance/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var cases []relevanceCase
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 || seen[fields[0]] {
			t.Fatalf("invalid judgment %q", line)
		}
		seen[fields[0]] = true
		if os.Getenv("COLOPHON_PAGES") != "" {
			ids := []string{}
			for _, target := range fields[1:] {
				slug, _, _ := strings.Cut(target, "#")
				if !slices.Contains(ids, slug) {
					ids = append(ids, slug)
				}
			}
			fields = append(fields[:1], ids...)
		}
		for i, id := range fields[1:] {
			if slices.Contains(fields[1:i+1], id) {
				t.Fatalf("duplicate target %s", id)
			}
			if !ids[id] {
				t.Errorf("unknown section %s", id)
			}
		}
		cases = append(cases, relevanceCase{fields[0], fields[1:]})
	}
	if t.Failed() {
		t.FailNow()
	}
	return cases
}

// The first judgment is the preferred answer. Other relevant sections
// receive partial credit, including when the preferred answer is missing.
func relevanceScores(want, got []string) (rr, ndcg, recall float64) {
	var ideal float64
	gain := func(i int) float64 {
		if i == 0 {
			return 3
		}
		return 1
	}
	for i := 0; i < min(10, len(want)); i++ {
		ideal += gain(i) / math.Log2(float64(i+2))
	}
	for i, id := range got[:min(10, len(got))] {
		j := slices.Index(want, id)
		if j < 0 {
			continue
		}
		if rr == 0 {
			rr = 1 / float64(i+1)
		}
		ndcg += gain(j) / math.Log2(float64(i+2))
		if i < 5 {
			recall += 1 / float64(len(want))
		}
	}
	return rr, ndcg / ideal, recall
}

func TestRelevanceScores(t *testing.T) {
	want := []string{"a", "b"}
	r, n, c := relevanceScores(want, []string{"x", "b", "y", "z", "v", "a"})
	if r != 0.5 || c != 0.5 || math.Abs(n-(1/math.Log2(3)+3/math.Log2(7))/(3+1/math.Log2(3))) > 1e-10 {
		t.Fatal(r, n, c)
	}
	r, n, c = relevanceScores(want, want)
	if r != 1 || n != 1 || c != 1 {
		t.Fatal(r, n, c)
	}
	r, n, c = relevanceScores(want, nil)
	if r != 0 || n != 0 || c != 0 {
		t.Fatal(r, n, c)
	}
}

type rankings map[string][]string

func staticRankings(t *testing.T, docs []search.Doc, cases []relevanceCase, baseline bool, inline uint32) rankings {
	opts := publicSearchOptions("manifest.json", true)
	docs = slices.Clone(docs)
	if os.Getenv("COLOPHON_PAGES") == "" {
		for i := range docs {
			docs[i].ID = "manual:" + docs[i].ID
		}
	}
	dir := t.TempDir()
	start := time.Now()
	var manifest *search.Manifest
	var err error
	if baseline {
		manifest, err = search.BuildCompact(docs, search.DirWriter(dir), opts, compactCollection(docs, compactStrategy{fieldWeight: []float64{4, 3, 1}}), search.CompactOptions{})
	} else {
		collection, params := snapshotPlan(docs)
		opts.BM25 = params
		manifest, err = search.BuildCompact(docs, search.DirWriter(dir), opts, collection, search.CompactOptions{InlineBytes: inline})
	}
	if err != nil {
		t.Fatal(err)
	}
	buildTime := time.Since(start)
	var size int64
	if err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			size += info.Size()
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	idx, err := search.OpenLazy(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	openTime := time.Since(start)
	type hit struct {
		ID    string  `json:"id"`
		Score float64 `json:"score"`
	}
	expected := map[string][]hit{}
	rows := rankings{}
	start = time.Now()
	for _, q := range cases {
		hits, err := idx.Search(q.query, 10)
		if err != nil {
			t.Fatal(err)
		}
		expected[q.query] = []hit{}
		for _, h := range hits {
			rows[q.query] = append(rows[q.query], strings.TrimPrefix(h.ID, "manual:"))
			expected[q.query] = append(expected[q.query], hit{h.ID, h.Score})
		}
	}
	queryTime := time.Since(start)
	// Keep the cost of rebuilding the CLI snapshot out of the warm reader timing.
	if !baseline && inline == 0 {
		for _, q := range cases {
			hits := expected[q.query]
			cli, err := queryCLI(docs, q.query, 10)
			if err != nil || len(hits) != len(cli) {
				t.Fatalf("CLI %q: got %d results, expected %d: %v", q.query, len(cli), len(hits), err)
			}
			for i, h := range hits {
				if cli[i].ID != h.ID || math.Abs(cli[i].Score-h.Score) > 1e-9 {
					t.Fatalf("CLI %q rank %d differs from the published snapshot", q.query, i+1)
				}
			}
		}
	}
	data, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	modules, err := assets.FromManifests(engines.All, manifest)
	if err != nil {
		t.Fatal(err)
	}
	modules["expected.json"] = string(data)
	modules["reader.mjs"] = "export * from './reader.js';"
	for name, source := range modules {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("node", "testdata/search-v1/rank.mjs", dir, dir, "10")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Logf("baseline=%t inline=%d index_bytes=%d publish=%s open=%s queries=%s %s", baseline, inline, size, buildTime, openTime, queryTime, out)
	return rows
}

func TestSearchRelevance(t *testing.T) {
	if os.Getenv("COLOPHON_RELEVANCE") == "" {
		t.Skip("run just relevance for the docs comparison")
	}
	docs := relevanceDocs(t)
	cases := judgments(t, docs)
	raw, err := json.Marshal(docs)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d sections, %d queries, corpus %s", len(docs), len(cases), digest(raw))
	fmt.Println("kind\tengine\tquery\tMRR@10\tnDCG@10\tRecall@5\tIDs")
	report := func(name string, rows rankings) {
		var mrr, ndcg, recall float64
		for _, q := range cases {
			hits := rows[q.query]
			r, n, c := relevanceScores(q.want, hits)
			mrr += r
			ndcg += n
			recall += c
			fmt.Printf("query\t%s\t%s\t%.4f\t%.4f\t%.4f\t%s\n", name, q.query, r, n, c, strings.Join(hits, ","))
		}
		total := float64(len(cases))
		fmt.Printf("mean\t%s\tall\t%.4f\t%.4f\t%.4f\n", name, mrr/total, ndcg/total, recall/total)
	}
	report("previous", staticRankings(t, docs, cases, true, 0))
	report("production", staticRankings(t, docs, cases, false, 0))
	if os.Getenv("COLOPHON_STORAGE") != "" {
		for _, threshold := range []uint32{1, 8192, 16384, 262144} {
			staticRankings(t, docs, cases, false, threshold)
		}
	}
}
