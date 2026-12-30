package build

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jmylchreest/indicis/go/search"
)

// Page and section IDs are disjoint. Each result gets exactly one RRF
// contribution, 1/(60+rank), so only equal ranks need a tie-break.
func mixedRRF(pages, sections []string, tie string) []string {
	var ids []string
	for i := 0; i < max(len(pages), len(sections)) && len(ids) < 10; i++ {
		switch {
		case i >= len(pages):
			ids = append(ids, sections[i])
		case i >= len(sections):
			ids = append(ids, pages[i])
		case tie == "pages" || (tie == "id" && pages[i] < sections[i]):
			ids = append(ids, pages[i], sections[i])
		default:
			ids = append(ids, sections[i], pages[i])
		}
	}
	return ids
}

func TestMixedRRF(t *testing.T) {
	pages := []string{"z", "a", "b"}
	manual := []string{"manual:x", "manual:y"}
	if got := mixedRRF(pages, manual, "id"); !slices.Equal(got, []string{"manual:x", "z", "a", "manual:y", "b"}) {
		t.Fatal(got)
	}
	if got := mixedRRF(nil, manual, "id"); !slices.Equal(got, manual) {
		t.Fatal(got)
	}
}

// A source is either a whole page or a set of sections, never both.
// Reverse each partition so every preferred answer is tested in both roles.
func mixedCorpus(pages, sections []search.Doc, cases []relevanceCase, seed, side int) ([]search.Doc, []search.Doc, []relevanceCase) {
	pages = slices.Clone(pages)
	slices.SortFunc(pages, func(a, b search.Doc) int {
		key := func(id string) string { return digest([]byte(fmt.Sprintf("%d:%s", seed, id))) }
		return strings.Compare(key(a.ID), key(b.ID))
	})
	whole := map[string]string{}
	var posts, manual []search.Doc
	for i, d := range pages {
		if i%2 == side {
			whole[d.ID] = d.URL
			d.ID = d.URL
			posts = append(posts, d)
		}
	}
	for _, d := range sections {
		slug, _, _ := strings.Cut(d.ID, "#")
		if whole[slug] == "" {
			d.ID = "manual:" + d.ID
			manual = append(manual, d)
		}
	}
	var queries []relevanceCase
	for _, q := range cases {
		var want []string
		for _, id := range q.want {
			slug, _, _ := strings.Cut(id, "#")
			target := "manual:" + id
			if whole[slug] != "" {
				target = whole[slug]
			}
			if !slices.Contains(want, target) {
				want = append(want, target)
			}
		}
		queries = append(queries, relevanceCase{q.query, want})
	}
	return posts, manual, queries
}

type mixedScores struct {
	n, first          int
	mrr, ndcg, recall float64
}

func (s *mixedScores) add(want, got []string) {
	r, n, c := relevanceScores(want, got)
	s.n++
	if r == 1 {
		s.first++
	}
	s.mrr += r
	s.ndcg += n
	s.recall += c
}

func TestMixedSearchRelevance(t *testing.T) {
	if os.Getenv("COLOPHON_MIXED") == "" {
		t.Skip("set COLOPHON_MIXED=1 to run mixed snapshot comparisons")
	}
	t.Setenv("COLOPHON_PAGES", "")
	sections := relevanceDocs(t)
	t.Setenv("COLOPHON_CHECK", "")
	cases := judgments(t, sections)
	additional := len(cases)
	t.Setenv("COLOPHON_CHECK", "1")
	cases = append(cases, judgments(t, sections)...)
	t.Setenv("COLOPHON_PAGES", "1")
	pages := relevanceDocs(t)
	methods := []string{"mixed", "id", "pages", "sections"}
	totals := make([][5]mixedScores, len(methods))
	for seed := range 20 {
		for side := range 2 {
			posts, manual, queries := mixedCorpus(pages, sections, cases, seed, side)
			verifyCLI := seed == 0 && side == 0
			mixed, mixedBytes := rankStaticSnapshot(t, slices.Concat(posts, manual), queries, false, 0, verifyCLI)
			a, pageBytes := rankStaticSnapshot(t, posts, queries, false, 0, verifyCLI)
			b, manualBytes := rankStaticSnapshot(t, manual, queries, false, 0, verifyCLI)
			scores := make([]mixedScores, len(methods))
			for index, q := range queries {
				list := 3
				if index >= additional {
					list = 4
				}
				group := 1
				if strings.HasPrefix(q.want[0], "manual:") {
					group = 2
				}
				for i, method := range methods {
					got := mixed[q.query]
					if i != 0 {
						got = mixedRRF(a[q.query], b[q.query], method)
					}
					scores[i].add(q.want, got)
					totals[i][0].add(q.want, got)
					totals[i][group].add(q.want, got)
					totals[i][list].add(q.want, got)
				}
			}
			fmt.Printf("split\t%d\t%d\t%d\t%d\t%d\t%d", seed, side, len(posts), len(manual), mixedBytes, pageBytes+manualBytes)
			for _, s := range scores {
				fmt.Printf("\t%.4f", s.ndcg/float64(s.n))
			}
			fmt.Println()
		}
	}
	for i, method := range methods {
		for j, group := range []string{"all", "pages", "sections", "queries.tsv", "check.tsv"} {
			s := totals[i][j]
			n := float64(s.n)
			fmt.Printf("score\t%s\t%s\t%d\t%d\t%.4f\t%.4f\t%.4f\n", method, group, s.n, s.first, s.mrr/n, s.ndcg/n, s.recall/n)
		}
	}
}
