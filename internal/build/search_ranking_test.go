package build

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jmylchreest/indicis/go/search"
)

func TestIndicisRanking(t *testing.T) {
	for _, name := range []string{"fixture", "casing", "unicode"} {
		t.Run(name, func(t *testing.T) {
			base := filepath.Join("testdata/search-v1", name)
			read := func(path string, dst any) {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(base, path))
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(data, dst); err != nil {
					t.Fatal(err)
				}
			}
			// These short fixtures retain their entire body in the preview.
			var original search.Manifest
			read("manifest.json", &original)
			var docs []search.Doc
			for id, entry := range original.Docs {
				var card struct{ Title, Text, URL string }
				read(entry.Frag, &card)
				docs = append(docs, search.Doc{ID: id, Title: card.Title, Body: card.Text, URL: card.URL})
			}
			idx, err := search.NewIndex(docs, search.BuildOptions{Fuzzy: true})
			if err != nil {
				t.Fatal(err)
			}
			defer idx.Close()
			var expected map[string][]search.Result
			read("expected.json", &expected)
			for q, want := range expected {
				got := idx.Search(q, 20)
				if len(got) != len(want) {
					t.Errorf("%q: got %d hits, want %d", q, len(got), len(want))
					continue
				}
				for i, hit := range got {
					if hit.ID != want[i].ID || math.Abs(hit.Score-want[i].Score) > 1e-9 {
						t.Errorf("%q rank %d: got %s %g, want %s %g", q, i+1, hit.ID, hit.Score, want[i].ID, want[i].Score)
					}
				}
			}

			t.Run("browser", func(t *testing.T) {
				node, err := exec.LookPath("node")
				if err != nil {
					t.Skip("browser ranking requires Node")
				}
				dir := t.TempDir()
				writer := searchWriter{write: func(path string, data []byte) error {
					path = filepath.Join(dir, path)
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						return err
					}
					return os.WriteFile(path, data, 0600)
				}}
				if _, err := search.Build(docs, writer, publicSearchOptions("manifest.json", len(original.Trigrams) > 0)); err != nil {
					t.Fatal(err)
				}
				if err := writer.Put("reader.mjs", standaloneSearchJS()); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(node, "testdata/search-v1/rank.mjs", filepath.Join(dir, searchBase), base)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			})
		})
	}
}
