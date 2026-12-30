package build

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jmylchreest/indicis/go/search"
)

type benchmarkSearchWriter func(string, []byte) error

func (w benchmarkSearchWriter) Put(name string, data []byte) error { return w(name, data) }

// Keep the corpus and queries fixed across Indicis releases.
func BenchmarkIndicis(b *testing.B) {
	docs := make([]search.Doc, 100)
	for i := range docs {
		id := fmt.Sprintf("page%04d", i)
		docs[i] = search.Doc{
			ID: id, URL: "/" + id, Title: "Deploy " + id,
			Body: strings.Repeat("Public release notes for café 東京 monitoring. ", 40) + " rollback " + id,
		}
	}
	for _, fuzzy := range []bool{false, true} {
		b.Run(fmt.Sprintf("publish/fuzzy=%t", fuzzy), func(b *testing.B) {
			opts := publicSearchOptions("manifest.json", fuzzy)
			var size int
			writer := searchWriter{write: func(_ string, data []byte) error {
				size += len(data)
				return nil
			}}
			for b.Loop() {
				size = 0
				m, err := search.Build(docs, writer, opts)
				if err != nil {
					b.Fatal(err)
				}
				if m.DocCount != len(docs) || size == 0 {
					b.Fatal("incomplete index")
				}
			}
			b.ReportMetric(float64(size), "output-B/op")
		})
	}
	// The CLI builds a fresh index for each invocation, even for a single hit.
	b.Run("buildAndQuery", func(b *testing.B) {
		for b.Loop() {
			hits, err := queryCLI(docs, "rollback page0042", 20)
			if err != nil || len(hits) != 20 || hits[0].ID != docs[42].ID {
				b.Fatal("expected the matching page to rank first")
			}
		}
	})
	b.Run("previousBuildAndQuery", func(b *testing.B) {
		for b.Loop() {
			idx, err := openMemorySnapshot(docs)
			if err != nil {
				b.Fatal(err)
			}
			hits, err := idx.Search("rollback page0042", 20)
			idx.Close()
			if err != nil || len(hits) != 20 || hits[0].ID != docs[42].ID {
				b.Fatal("expected the matching page to rank first")
			}
		}
	})
	b.Run("reusedReader", func(b *testing.B) {
		idx, err := openMemorySnapshot(docs)
		if err != nil {
			b.Fatal(err)
		}
		defer idx.Close()
		for _, query := range []string{"release", "releaze"} {
			b.Run(query, func(b *testing.B) {
				for b.Loop() {
					if hits, err := idx.Search(query, 5); err != nil || len(hits) != 5 {
						b.Fatalf("got %d hits for %q", len(hits), query)
					}
				}
			})
		}
	})
}

func BenchmarkIndicisV3(b *testing.B) {
	docs := make([]search.Doc, 100)
	for i := range docs {
		id := fmt.Sprintf("page%04d", i)
		docs[i] = search.Doc{ID: id, URL: "/" + id, Title: "Deploy " + id + " · Rollback", Body: strings.Repeat("Public release notes for café 東京 monitoring. ", 40) + " rollback " + id}
	}
	for _, strategy := range append(compactStrategies(), compactStrategy{name: "production-sections"}, compactStrategy{name: "production-pages"}) {
		docs := docs
		if strategy.name == "production-sections" {
			docs = slices.Clone(docs)
			for i := range docs {
				docs[i].ID = "manual:" + docs[i].ID
			}
		}
		publish := func(dst search.Writer, opts search.BuildOptions) (*search.Manifest, error) {
			if strings.HasPrefix(strategy.name, "production-") {
				return buildSnapshot(docs, dst, opts)
			}
			return search.BuildCompact(docs, dst, opts, compactCollection(docs, strategy), search.CompactOptions{})
		}
		b.Run("publish/"+strategy.name, func(b *testing.B) {
			opts := publicSearchOptions("manifest.json", true)
			var size int
			writer := benchmarkSearchWriter(func(_ string, data []byte) error { size += len(data); return nil })
			for b.Loop() {
				size = 0
				manifest, err := publish(writer, opts)
				if err != nil {
					b.Fatal(err)
				}
				if manifest.Version != 3 || size == 0 {
					b.Fatal("incomplete compact index")
				}
			}
			b.ReportMetric(float64(size), "output-B/op")
		})
		b.Run("warmQuery/"+strategy.name, func(b *testing.B) {
			dir := b.TempDir()
			if _, err := publish(search.DirWriter(dir), publicSearchOptions("manifest.json", true)); err != nil {
				b.Fatal(err)
			}
			index, err := search.OpenLazy(os.DirFS(dir))
			if err != nil {
				b.Fatal(err)
			}
			defer index.Close()
			b.ResetTimer()
			for b.Loop() {
				hits, err := index.Query("rollback page0042", 5, "default")
				if err != nil || len(hits) != 5 || hits[0].ID != docs[42].ID {
					b.Fatalf("query results: %d hits, %v", len(hits), err)
				}
			}
		})
	}
}

// The CLI pays both open and query costs on every invocation. Hold the
// encoded snapshot fixed so publication time does not hide the difference.
func BenchmarkIndicisOpen(b *testing.B) {
	docs := make([]search.Doc, 100)
	for i := range docs {
		id := fmt.Sprintf("page%04d", i)
		docs[i] = search.Doc{ID: id, Title: "Deploy " + id, Body: strings.Repeat("Public release notes for café 東京 monitoring. ", 40) + " rollback " + id}
	}
	files := snapshotFiles{}
	if _, err := buildSnapshot(docs, files, search.BuildOptions{Fuzzy: true}); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"lazy", "budgeted", "auto"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				var reader *search.Reader
				var err error
				switch mode {
				case "lazy":
					reader, err = search.OpenBudgetedSource(files.load, "manifest.json", 0)
				case "budgeted":
					reader, err = search.OpenBudgetedSource(files.load, "manifest.json", 4<<20)
				case "auto":
					reader, err = search.OpenAutoSource(files.load, "manifest.json", 4<<20)
				}
				if err != nil {
					b.Fatal(err)
				}
				hits, err := reader.Search("rollback page0042", 20)
				reader.Close()
				if err != nil || len(hits) != 20 || hits[0].ID != docs[42].ID {
					b.Fatalf("unexpected results: %v, %v", hits, err)
				}
			}
		})
	}
}

// Retain the previous path to benchmark repeated queries on a single snapshot.
func openMemorySnapshot(docs []search.Doc) (*search.Reader, error) {
	files := snapshotFiles{}
	if _, err := buildSnapshot(docs, files, search.BuildOptions{Fuzzy: true}); err != nil {
		return nil, err
	}
	return search.OpenBudgetedSource(files.load, "manifest.json", 0)
}

type snapshotFiles map[string][]byte

func (f snapshotFiles) Put(name string, data []byte) error { f[name] = data; return nil }
func (f snapshotFiles) load(name string) ([]byte, error) {
	data, ok := f[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}
