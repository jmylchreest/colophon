package build

import (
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
)

type compactStrategy struct {
	name        string
	fieldWeight []float64
	withBM25    bool
	fusion      string
	fusionW     []float64
	params      search.Params
	combined    float64
	analyzer    string
	inline      uint32
	second      []float64
	bm25f       bool
}

func compactStrategies() []compactStrategy {
	return []compactStrategy{
		{name: "bm25", withBM25: true},
		{name: "fields-4-3-1", fieldWeight: []float64{4, 3, 1}},
		{name: "fields-3-2-1", fieldWeight: []float64{3, 2, 1}},
		{name: "fields-5-3-1", fieldWeight: []float64{5, 3, 1}},
		{name: "fields-8-3-1", fieldWeight: []float64{8, 3, 1}},
		{name: "fields-4-1", fieldWeight: []float64{4, 1}},
		{name: "rrf-fields-bm25", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.RRF},
		{name: "weighted-rrf-fields-2-bm25-1", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.WeightedRRF, fusionW: []float64{2, 1}},
		{name: "weighted-rrf-fields-1-bm25-1", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.WeightedRRF, fusionW: []float64{1, 1}},
		{name: "weighted-rrf-fields-1-bm25-2", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.WeightedRRF, fusionW: []float64{1, 2}},
		{name: "sum-fields-bm25", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.Sum, fusionW: []float64{1, 1}},
		{name: "max-fields-bm25", fieldWeight: []float64{4, 3, 1}, withBM25: true, fusion: search.Max, fusionW: []float64{1, 1}},
	}
}

func compactCollection(docs []search.Doc, strategy compactStrategy) search.Collection {
	collection := search.Collection{Engines: map[string]search.Engine{}, Plans: map[string]search.Plan{}}
	fieldName := "fields"
	if len(strategy.fieldWeight) != 0 {
		titles := make(map[string]string, len(docs))
		headings := make(map[string]string, len(docs))
		for _, doc := range docs {
			titles[doc.ID] = pageTitleFromSearchTitle(doc.Title)
			headings[doc.ID] = headingFromSearchTitle(doc.Title)
		}
		fields := []search.Field{{Name: "title", Weight: strategy.fieldWeight[0], Source: "custom", Text: titles}}
		if len(strategy.fieldWeight) == 3 {
			fields = append(fields, search.Field{Name: "heading", Weight: strategy.fieldWeight[1], Source: "custom", Text: headings})
			fields = append(fields, search.Field{Name: "body", Weight: strategy.fieldWeight[2], Source: "body"})
		} else {
			fields = append(fields, search.Field{Name: "body", Weight: strategy.fieldWeight[1], Source: "body"})
		}
		if strategy.combined > 0 {
			fields = append(fields, search.Field{Name: "full", Source: "title", Weight: strategy.combined})
		}
		kind := search.Fields
		if strategy.bm25f {
			kind = search.BM25F
		}
		collection.Engines[fieldName] = search.Engine{Type: kind, Fields: fields}
	}
	if strategy.withBM25 {
		collection.Engines["bm25"] = search.Engine{Type: search.BM25}
	}
	plan := search.Plan{}
	switch {
	case strategy.withBM25 && len(strategy.fieldWeight) != 0:
		plan.Engines = []string{fieldName, "bm25"}
		plan.Fusion = strategy.fusion
		plan.Weights = strategy.fusionW
	case strategy.withBM25:
		plan.Engines = []string{"bm25"}
	default:
		plan.Engines = []string{fieldName}
	}
	if len(strategy.second) > 0 {
		other := collection.Engines[fieldName]
		other.Fields = slices.Clone(other.Fields)
		for i, w := range strategy.second {
			other.Fields[i].Weight = w
		}
		collection.Engines["other"] = other
		plan = search.Plan{Engines: []string{fieldName, "other"}, Fusion: strategy.fusion, Weights: strategy.fusionW}
	}
	collection.Plans["default"] = plan
	return collection
}

// Compare per-term field scoring with rank fusion, including their combination.
func fieldStrategies(pages bool) []compactStrategy {
	weights := [][]float64{{2, 3, 1}, {5, 4, 1}, {3, 5, 1}, {4, 4, 1}, {8, 6, 1}, {10, 12, 1}}
	if pages {
		weights = [][]float64{{1, 1}, {2, 1}, {4, 1}, {8, 1}, {12, 1}}
	}
	var plans []compactStrategy
	for _, k := range []float64{0.4, 1.2, 2.4, 4} {
		for _, b := range []float64{0.25, 0.75, 1} {
			params := search.Params{K1: k, B: b}
			for _, w := range weights {
				label := fmt.Sprintf("bm25f-%g-%g-k%g-b%g", w[0], w[1], k, b)
				p := compactStrategy{name: label, fieldWeight: w, params: params, bm25f: true}
				plans = append(plans, p)
				if pages {
					p.withBM25 = true
					p.fusion = search.RRF
					p.name = label + "-rrf"
					plans = append(plans, p)
					p.fusion = search.Sum
					p.fusionW = []float64{1, 1}
					p.name = label + "-sum"
					plans = append(plans, p)
					plans = append(plans, compactStrategy{
						name:        fmt.Sprintf("fields-%g-rrf-k%g-b%g", w[0], k, b),
						fieldWeight: w, params: params, withBM25: true, fusion: search.RRF,
					})
				} else {
					p.combined = 4
					p.name = label + "-full"
					plans = append(plans, p)
				}
			}
			if !pages {
				for _, engine := range []string{search.Fields, search.BM25F} {
					plans = append(plans, compactStrategy{
						name:        fmt.Sprintf("fusion-%s-rrf-k%g-b%g", engine, k, b),
						fieldWeight: []float64{5, 4, 1}, combined: 4, second: []float64{3, 5, 1, 4},
						params: params, fusion: search.RRF, bm25f: engine == search.BM25F,
					})
				}
			}
		}
	}
	if pages {
		plans = append(plans, compactStrategy{name: "pages-previous-sum", fieldWeight: []float64{2, 1}, withBM25: true, fusion: search.Sum, fusionW: []float64{1, 1}, params: search.Params{K1: 2.4, B: 0.75}})
	}
	return plans
}

func relevanceStrategies() []compactStrategy {
	if os.Getenv("COLOPHON_BM25F") != "" {
		return fieldStrategies(os.Getenv("COLOPHON_PAGES") != "")
	}
	plans := compactStrategies()
	if os.Getenv("COLOPHON_PAGES") != "" {
		plans = plans[:1]
		for _, k := range []float64{2.4, 4, 8} {
			for _, w := range []float64{0.1, 0.25, 0.5, 1, 2} {
				for _, f := range []string{search.Sum, search.WeightedRRF, search.Max} {
					plans = append(plans, compactStrategy{name: fmt.Sprintf("pages-%s-%g-k%g", f, w, k), fieldWeight: []float64{2, 1}, params: search.Params{K1: k, B: 0.75}, withBM25: true, fusion: f, fusionW: []float64{1, w}})
				}
			}
		}
		for _, k := range []float64{0.4, 1.2, 2.4, 4, 8} {
			for _, b := range []float64{0.25, 0.75, 1} {
				for _, w := range []float64{1, 2, 3, 4, 5, 8} {
					plans = append(plans, compactStrategy{name: fmt.Sprintf("pages-%g-k%g-b%g", w, k, b), fieldWeight: []float64{w, 1}, params: search.Params{K1: k, B: b}})
				}
			}
		}
		return plans
	}
	if os.Getenv("COLOPHON_GRID") != "" {
		for _, k := range []float64{0.4, 1.2, 2.4} {
			for _, b := range []float64{0, 0.4, 0.75, 1} {
				for _, w := range [][]float64{{2, 3, 1}, {3, 3, 1}, {4, 3, 1}, {4, 4, 1}, {5, 4, 1}, {6, 5, 1}, {3, 4, 1}, {4, 5, 1}} {
					for _, full := range []float64{0, 3} {
						plans = append(plans, compactStrategy{name: fmt.Sprintf("fields-%g-%g-full%g-k%g-b%g", w[0], w[1], full, k, b), fieldWeight: w, params: search.Params{K1: k, B: b}, combined: full})
					}
				}
			}
		}
		for _, w := range [][]float64{{4, 3, 1}, {3, 3, 1}, {2, 3, 1}, {5, 4, 1}, {6, 5, 1}} {
			for _, full := range []float64{2, 2.5, 3, 3.5, 4, 5} {
				for _, b := range []float64{0.25, 0.5, 0.75} {
					plans = append(plans, compactStrategy{name: fmt.Sprintf("fields-%g-%g-full%g-k0.4-b%g", w[0], w[1], full, b), fieldWeight: w, params: search.Params{K1: 0.4, B: b}, combined: full})
				}
			}
		}
	}
	tuned := compactStrategy{name: "fields-tuned", fieldWeight: []float64{5, 4, 1}, combined: 4, params: search.Params{K1: 0.4, B: 0.25}}
	plans = append(plans, tuned)
	for _, n := range []uint32{1, 1024, 8192, 16384, 262144} {
		p := tuned
		p.name = fmt.Sprintf("fields-inline-%d", n)
		p.inline = n
		plans = append(plans, p)
	}
	for _, a := range []string{"identifier", "unicode", "unicode-full"} {
		p := tuned
		p.name = "fields-" + a
		p.analyzer = a
		plans = append(plans, p)
	}
	for _, f := range []string{search.Max, search.Sum, search.WeightedRRF} {
		for _, w := range []float64{0.05, 0.1, 0.15, 0.25, 0.5, 1, 2, 4} {
			p := tuned
			p.name = fmt.Sprintf("fusion-%s-%g", f, w)
			p.withBM25 = true
			p.fusion = f
			p.fusionW = []float64{1, w}
			plans = append(plans, p)
		}
	}
	for _, other := range [][]float64{{2, 3, 1, 3}, {4, 3, 1, 3}, {1, 1, 1, 1}, {3, 5, 1, 4}} {
		for _, f := range []string{search.Sum, search.WeightedRRF} {
			for _, w := range []float64{0.1, 0.25, 0.5, 1} {
				p := tuned
				p.name = fmt.Sprintf("dual-%g-%g-%s-%g", other[0], other[1], f, w)
				p.second = other
				p.fusion = f
				p.fusionW = []float64{1, w}
				plans = append(plans, p)
			}
		}
	}
	return plans
}
func TestSearchV3Strategies(t *testing.T) {
	if os.Getenv("COLOPHON_RELEVANCE") == "" {
		t.Skip("run just relevance for the Colophon corpus comparison")
	}
	docs := relevanceDocs(t)
	cases := judgments(t, docs)
	type row struct {
		name                     string
		mrr, ndcg, recall, bytes float64
		build, open, query       time.Duration
	}
	rows := make([]row, 0, len(compactStrategies()))
	for _, strategy := range relevanceStrategies() {
		dir := t.TempDir()
		start := time.Now()
		opts := publicSearchOptions("manifest.json", true)
		opts.BM25 = strategy.params
		opts.AnalyserID = strategy.analyzer
		manifest, err := search.BuildCompact(docs, search.DirWriter(dir), opts, compactCollection(docs, strategy), search.CompactOptions{InlineBytes: strategy.inline})
		if err != nil {
			t.Fatalf("%s: build: %v", strategy.name, err)
		}
		buildTime := time.Since(start)
		if manifest.Version != 3 {
			t.Fatalf("%s: got manifest v%d", strategy.name, manifest.Version)
		}
		if _, err := assets.FromManifests(engines.All, manifest); err != nil {
			t.Fatalf("%s: resolve browser assets: %v", strategy.name, err)
		}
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
		index, err := search.OpenLazy(os.DirFS(dir))
		if err != nil {
			t.Fatalf("%s: open: %v", strategy.name, err)
		}
		openTime := time.Since(start)
		var mrr, ndcg, recall float64
		start = time.Now()
		for _, q := range cases {
			hits, err := index.Query(q.query, 10, "default")
			if err != nil {
				index.Close()
				t.Fatalf("%s: query %q: %v", strategy.name, q.query, err)
			}
			ids := make([]string, len(hits))
			for i := range hits {
				ids[i] = hits[i].ID
			}
			r, n, c := relevanceScores(q.want, ids)
			mrr += r
			ndcg += n
			recall += c
		}
		queryTime := time.Since(start)
		index.Close()
		denom := float64(len(cases))
		rows = append(rows, row{strategy.name, mrr / denom, ndcg / denom, recall / denom, float64(size), buildTime, openTime, queryTime})
	}
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.name, b.name) })
	fmt.Printf("strategy\tMRR@10\tnDCG@10\tRecall@5\tbytes\tbuild\topen\tqueries\n")
	for _, r := range rows {
		fmt.Printf("%s\t%.4f\t%.4f\t%.4f\t%.0f\t%s\t%s\t%s\n", r.name, r.mrr, r.ndcg, r.recall, r.bytes, r.build, r.open, r.query)
	}
	if len(rows) != len(relevanceStrategies()) || math.IsNaN(rows[0].mrr) {
		t.Fatal("incomplete relevance matrix")
	}
}

func TestSearchV3ManifestContract(t *testing.T) {
	docs := []search.Doc{{ID: "manual:a", Title: "Guide · Deploy", Body: "release"}, {ID: "manual:b", Title: "Guide · Install", Body: "deploy"}}
	dir := t.TempDir()
	manifest, err := buildSnapshot(docs, search.DirWriter(dir), publicSearchOptions("manifest.json", false))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Version != 3 {
		t.Fatalf("manifest version = %d", manifest.Version)
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Version int             `json:"v"`
		Docs    json.RawMessage `json:"documents"`
		Engines json.RawMessage `json:"engines"`
		Plans   json.RawMessage `json:"plans"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Version != 3 || len(envelope.Docs) == 0 || len(envelope.Engines) == 0 || len(envelope.Plans) == 0 {
		t.Fatalf("invalid v3 manifest: %s", data)
	}
	reader, err := search.OpenLazy(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	hits, err := reader.Query("deploy", 2, "default")
	if err != nil || len(hits) != 2 || hits[0].ID != "manual:a" {
		t.Fatalf("v3 query: %+v, %v", hits, err)
	}
	files, err := assets.FromManifests(engines.All, manifest)
	if err != nil || files["reader.js"] == "" || files["fields.js"] == "" || files["bm25.js"] != "" {
		t.Fatalf("v3 asset selection: files=%v err=%v", keys(files), err)
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("browser ranking requires Node")
	}
	if out, err := exec.Command("node", "testdata/search-v3/query.mjs", dir).CombinedOutput(); err != nil {
		t.Fatalf("browser v3 query: %v: %s", err, out)
	}
}

func keys(files assets.Bundle) []string {
	keys := make([]string, 0, len(files))
	for name := range files {
		keys = append(keys, name)
	}
	slices.Sort(keys)
	return keys
}
