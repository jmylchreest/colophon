package build

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jmylchreest/indicis/go/search"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

type SearchJudgment struct {
	Query   string
	Targets []string
}

type SearchMeasurement struct {
	Profile   string                `json:"profile"`
	Documents int                   `json:"documents"`
	Version   int                   `json:"snapshot_version"`
	Bytes     int64                 `json:"bytes"`
	BuildMS   float64               `json:"build_ms"`
	OpenMS    float64               `json:"open_ms"`
	MedianMS  float64               `json:"p50_ms"`
	P95MS     float64               `json:"p95_ms"`
	Runs      int                   `json:"runs"`
	Judged    int                   `json:"judged"`
	Accuracy  *SearchAccuracy       `json:"accuracy,omitempty"`
	Results   []SearchRankingResult `json:"results"`
}

type SearchAccuracy struct {
	MRR    float64 `json:"mrr_at_10"`
	NDCG   float64 `json:"ndcg_at_10"`
	Recall float64 `json:"recall_at_5"`
}

type SearchRankingResult struct {
	Query string   `json:"query"`
	IDs   []string `json:"ids"`
}

// BenchmarkSearch gathers the corpus once. Named profiles replace only the
// ranking block, keeping storage, passages and fuzzy matching comparable.
func BenchmarkSearch(cfg *config.Config, opts Options, version string, queries []SearchJudgment, profiles []string, runs int) ([]SearchMeasurement, error) {
	if runs < 1 || len(queries) == 0 || len(profiles) == 0 {
		return nil, fmt.Errorf("provide at least one query, profile and run")
	}
	docs, err := searchDocumentsForVersion(cfg, opts, version)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no searchable documents")
	}
	judgments, err := resolveJudgments(docs, queries)
	if err != nil {
		return nil, err
	}
	// Load the native library outside the first profile's build time.
	if _, err := search.AnalyseChecked("benchmark"); err != nil {
		return nil, err
	}
	var results []SearchMeasurement
	for i, name := range profiles {
		if name == "" || slices.Contains(profiles[:i], name) {
			return nil, fmt.Errorf("empty or duplicate profile %q", name)
		}
		settings := cfg.Sites[0].Search
		if name != "configured" {
			settings.Ranking = core.SearchRanking{Profile: name}
		}
		result, err := measureSearch(docs, settings, judgments, runs)
		if err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		result.Profile = name
		results = append(results, result)
	}
	return results, nil
}

func resolveJudgments(docs []search.Doc, queries []SearchJudgment) ([]SearchJudgment, error) {
	ids := map[string]string{}
	for _, d := range docs {
		for _, key := range []string{d.ID, d.URL} {
			if old, ok := ids[key]; ok && old != d.ID {
				ids[key] = ""
			} else {
				ids[key] = d.ID
			}
		}
	}
	seen := map[string]bool{}
	resolved := make([]SearchJudgment, len(queries))
	for i, q := range queries {
		query := strings.TrimSpace(q.Query)
		if query == "" || seen[query] {
			return nil, fmt.Errorf("empty or duplicate query %q", query)
		}
		seen[query] = true
		resolved[i].Query = query
		for _, target := range q.Targets {
			key := strings.TrimSpace(target)
			id, exists := ids[key]
			if !exists {
				id = ids["manual:"+key]
			}
			if key == "" || id == "" || slices.Contains(resolved[i].Targets, id) {
				return nil, fmt.Errorf("query %q: unknown, ambiguous or duplicate target %q", query, target)
			}
			resolved[i].Targets = append(resolved[i].Targets, id)
		}
	}
	return resolved, nil
}

func measureSearch(docs []search.Doc, cfg core.SearchConfig, queries []SearchJudgment, runs int) (SearchMeasurement, error) {
	m := SearchMeasurement{Documents: len(docs), Runs: runs}
	dir, err := os.MkdirTemp("", "colophon-benchmark-*")
	if err != nil {
		return m, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	start := time.Now()
	manifest, err := publishSnapshot(docs, search.DirWriter(dir), "manifest.json", cfg)
	if err != nil {
		return m, err
	}
	m.BuildMS = time.Since(start).Seconds() * 1000
	m.Version = manifest.Version
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			m.Bytes += info.Size()
		}
		return err
	})
	if err != nil {
		return m, err
	}
	start = time.Now()
	reader, err := search.OpenLazy(os.DirFS(dir))
	if err != nil {
		return m, err
	}
	m.OpenMS = time.Since(start).Seconds() * 1000
	defer reader.Close()
	var times []float64
	var scores SearchAccuracy
	for run := range runs {
		for _, q := range queries {
			start = time.Now()
			hits, err := reader.Search(q.Query, 10)
			elapsed := time.Since(start)
			if err != nil {
				return m, fmt.Errorf("query %q: %w", q.Query, err)
			}
			times = append(times, elapsed.Seconds()*1000)
			if run > 0 {
				continue
			}
			ids := make([]string, len(hits))
			for i, h := range hits {
				ids[i] = h.ID
			}
			m.Results = append(m.Results, SearchRankingResult{Query: q.Query, IDs: ids})
			if len(q.Targets) > 0 {
				r, n, c := relevanceScores(q.Targets, ids)
				scores.MRR += r
				scores.NDCG += n
				scores.Recall += c
				m.Judged++
			}
		}
	}
	if m.Judged > 0 {
		scores.MRR /= float64(m.Judged)
		scores.NDCG /= float64(m.Judged)
		scores.Recall /= float64(m.Judged)
		m.Accuracy = &scores
	}
	slices.Sort(times)
	m.MedianMS = times[(len(times)-1)/2]
	m.P95MS = times[int(math.Ceil(0.95*float64(len(times))))-1]
	return m, nil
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
