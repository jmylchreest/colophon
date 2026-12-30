package config

import (
	"strings"
	"testing"
)

func TestRemoteSearchSources(t *testing.T) {
	const prefix = "sites:\n  - id: journal\n    title: Journal\n    search:\n      mode: lexical\n      sources:\n"
	cfg, err := Load(writeProject(t, prefix+"        - name: Handbook\n          url: https://indexes.example/handbook/root.json\n          site_url: https://docs.example/handbook/\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sites[0].Search.Sources
	if len(s) != 1 || s[0].Name != "Handbook" || s[0].SiteURL != "https://docs.example/handbook/" {
		t.Fatalf("sources: %+v", s)
	}
	if _, err := Load(writeProject(t, prefix+"        - {name: Manual, discover: 'https://docs.example/manual/'}\n", "")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ fragment, expect string }{
		{"{name: '', url: 'https://index.example/root'}", ".name"},
		{"{name: journal, url: 'https://index.example/root'}", "duplicate"},
		{"{name: Guide, url: 'https://index.example/root'}\n        - {name: GUIDE, url: 'https://other.example/root'}", "duplicate"},
		{"{name: Guide, discover: ./manual}", ".discover"},
		{"{name: Guide, discover: 'https://docs.example', url: 'https://docs.example/index'}", "exactly one"},
		{"{name: Guide, discover: 'https://docs.example/manual?query'}", ".discover"},
		{"{name: Guide, url: ./_search/manifest.json}", ".url"},
		{"{name: Guide, url: 'https://index.example:99999/root'}", ".url"},
		{"{name: Guide, url: 'https://user:token@index.example/root'}", ".url"},
		{"{name: Guide, url: 'https://index.example/root', site_url: 'file:///docs'}", ".site_url"},
		{"{name: Guide, url: 'https://index.example/root', site_ur: 'https://docs.example'}", "unknown"},
	} {
		_, err := Load(writeProject(t, prefix+"        - "+tc.fragment+"\n", ""))
		if err == nil || !strings.Contains(err.Error(), tc.expect) {
			t.Errorf("%s: got %v, want %s", tc.fragment, err, tc.expect)
		}
	}
}

func TestRejectInvalidSearchTuning(t *testing.T) {
	for _, bad := range []string{
		"ranking: {profile: bogus}",
		"ranking: {pages: {engine: bogus}}",
		"ranking: {pages: {k1: -1}}",
		"ranking: {manual: {b: 1.2}}",
		"ranking: {pages: {weights: {heading: 2}}}",
		"ranking: {manual: {weights: {title: 0}}}",
		"ranking: {pages: {engine: bm25, weights: {title: 2}}}",
		"ranking: {manual: {fusion: sum, engines: [{engine: fields}]}}",
		"ranking: {manual: {fusion: weighted-rrf, fusion_weights: [1]}}",
		"ranking: {pages: {engine: fields, engines: [{engine: bm25}]}}",
		"ranking: {pages: {wieghts: {title: 4}}}",
		"storage: {format: unknown}",
		"storage: {inline_bytes: -1}",
		"storage: {format: paged, inline_bytes: 100}",
		"snippets: {strategy: bogus}",
	} {
		_, err := Load(writeProject(t, "sites:\n  - id: test\n    search:\n      mode: lexical\n      "+bad+"\n", ""))
		if err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestLoadSearchTuning(t *testing.T) {
	cfg, err := Load(writeProject(t, `sites:
  - id: journal
    search:
      mode: lexical
      ranking:
        profile: auto
        pages: {engine: fields, weights: {title: 7}, k1: 1.7, b: 0}
        manual:
          fusion: weighted-rrf
          fusion_weights: [2, 1]
          engines:
            - weights: {title: 6}
            - engine: bm25f
              weights: {heading: 8}
      storage: {format: compact, inline_bytes: 4096, passages: false}
      snippets: {strategy: coverage}
`, ""))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sites[0].Search
	pages, err := s.Ranking.Resolve(false)
	if err != nil || pages.B != 0 || pages.K1 != 1.7 || pages.Engines[0].Engine != "fields" || pages.Engines[0].Weights["title"] != 7 || pages.Engines[0].Weights["body"] != 1 {
		t.Fatal(pages, err)
	}
	manual, err := s.Ranking.Resolve(true)
	if err != nil || manual.Fusion != "weighted-rrf" || manual.FusionWeights[0] != 2 || manual.Engines[0].Weights["title"] != 6 || manual.Engines[1].Weights["heading"] != 8 || manual.Engines[1].Engine != "bm25f" {
		t.Fatal(manual, err)
	}
	if s.Storage.InlineBytes != 4096 || s.Storage.Passages == nil || *s.Storage.Passages || s.Snippets.Strategy != "coverage" {
		t.Fatalf("%+v", s)
	}
}
