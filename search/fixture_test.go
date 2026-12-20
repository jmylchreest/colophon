package search

import (
	"encoding/json"
	"testing"
)

func fixtureDocs() []Doc {
	return []Doc{
		{ID: "/go/", URL: "/go/", Title: "Go", Body: "the go programming language is great for go services"},
		{ID: "/rust/", URL: "/rust/", Title: "Rust", Body: "rust is a systems programming language with great performance"},
		{ID: "/bread/", URL: "/bread/", Title: "Bread", Body: "a recipe for fresh sourdough bread at home", Meta: map[string]string{"type": "recipe"}},
		{ID: "/search/", URL: "/search/", Title: "Search", Body: "building a static search index with bm25 ranking in go"},
		{ID: "/tigris/", URL: "/tigris/", Title: "Tigris", Body: "publishing assets to tigris object storage from go"},
		{ID: "/wiki/", URL: "/wiki/", Title: "Wiki", Body: "resolving wikilinks and aliased text in obsidian"},
	}
}

var fixtureQueries = []string{
	"go", "programming language", "go search", "bread recipe", "object storage", "nomatchxyz",
	// prefix matching: "program" → "programming", "obj" → "object", "stor" → "storage".
	"program", "obj", "stor",
	// fuzzy fallback (the fixture is built with Fuzzy): "tigirs" → "tigris", "objet" → "object".
	"tigirs", "objet",
	// fuzzy-prefix: a short typo reaches a longer term via its start — "wiik" → "wikilinks",
	// "progrm" → "programming".
	"wiik", "progrm",
}

// TestGenerateJSFixture (re)generates the deterministic fixture and expected results that the JS
// parity test (search.test.mjs) consumes, so the browser reader is checked against the Go engine
// on real emitted bytes. Output is deterministic, so the committed fixture stays stable across runs.
func TestGenerateJSFixture(t *testing.T) {
	writeFixture(t, "testdata/fixture", fixtureDocs(), fixtureQueries, BuildOptions{Fuzzy: true})
	// Equal scores expose UTF-16 ordering differences between fullwidth and Deseret IDs.
	writeFixture(t, "testdata/unicode", []Doc{
		{ID: "/２/", URL: "/２/", Body: "𐐨２𐐨２𐐨"},
		{ID: "/𐐨/", URL: "/𐐨/", Body: "𐐨２𐐨２𐐨"},
	}, []string{"𐐀２", "𐐨２x２", "𐐨２xx", "𐐨２xx𐐨", "x２𐐨２"}, BuildOptions{Fuzzy: true})
	// Disable fuzzy fallback so it cannot hide a mismatched query token.
	writeFixture(t, "testdata/casing", []Doc{
		{ID: "a", URL: "/a/", Body: "ΟΣ İstanbul"},
		{ID: "b", URL: "/b/", Body: "ΟΣΑ istanbul istanbul"},
		{ID: "c", URL: "/c/", Body: "ice island"},
	}, []string{"ΟΣ", "ΟΣΑ", "ος", "İstanbul", "istanbul"}, BuildOptions{})
}

func writeFixture(t *testing.T, dir string, docs []Doc, queries []string, opts BuildOptions) {
	t.Helper()
	ix, err := NewIndex(docs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ix.Emit(DirWriter(dir)); err != nil {
		t.Fatal(err)
	}

	expected := map[string][]map[string]any{}
	for _, q := range queries {
		rows := []map[string]any{}
		for _, r := range ix.Search(q, 0) {
			rows = append(rows, map[string]any{"id": r.ID, "url": r.URL, "title": r.Title, "score": r.Score})
		}
		expected[q] = rows
	}
	b, err := json.MarshalIndent(expected, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := (DirWriter(dir)).Put("expected.json", append(b, '\n')); err != nil {
		t.Fatal(err)
	}
}
