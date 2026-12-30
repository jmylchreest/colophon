package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/clog"
)

type SearchCmd struct {
	Query     SearchQueryCmd     `cmd:"" default:"withargs" help:"Search local content"`
	Benchmark SearchBenchmarkCmd `cmd:"" help:"Measure static search profiles against local content"`
}

type SearchQueryCmd struct {
	Query       string `arg:"" optional:"" help:"Search query"`
	DocsVersion string `help:"Search only this documentation release"`
	Limit       int    `help:"Maximum results" default:"20"`
	JSON        bool   `help:"Output JSON"`
}

func (c *SearchQueryCmd) Run() error {
	if strings.TrimSpace(c.Query) == "" {
		return fmt.Errorf(`provide a query, e.g. colophon search "tigris"`)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	// A discard logger: indexing is a query-time means, not a build — its progress/warnings
	// shouldn't print (and must never pollute --json on stdout).
	quiet := clog.Discard()
	limit := c.Limit
	if limit <= 0 {
		limit = 20
	}
	results, err := build.SearchForVersion(cfg, build.Options{Log: quiet}, c.DocsVersion, c.Query, limit)
	if err != nil {
		return err
	}
	if c.JSON {
		return writeJSON(results)
	}
	if len(results) == 0 {
		fmt.Println("No results.")
		return nil
	}
	for _, r := range results {
		title := r.Title
		if title == "" {
			title = "(untitled)"
		}
		fmt.Printf("%-40s %s\n", r.URL, title)
	}
	return nil
}

type SearchBenchmarkCmd struct {
	Query       []string `sep:"none" help:"Query to time (repeatable)"`
	Queries     string   `help:"TSV with queries and optional relevant document IDs or URLs"`
	Profiles    []string `default:"configured" sep:"," help:"Comma-separated configured, auto, bm25, fields, bm25f, rrf"`
	Runs        int      `default:"3" help:"Number of passes through the queries"`
	DocsVersion string   `help:"Search only this documentation release"`
	JSON        bool     `help:"Output JSON including top ten IDs per query"`
}

func (c *SearchBenchmarkCmd) Run() error {
	var queries []build.SearchJudgment
	for _, q := range c.Query {
		queries = append(queries, build.SearchJudgment{Query: q})
	}
	if c.Queries != "" {
		data, err := os.ReadFile(c.Queries)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			fields := strings.Split(line, "\t")
			queries = append(queries, build.SearchJudgment{Query: fields[0], Targets: fields[1:]})
		}
	}
	if len(queries) == 0 {
		return fmt.Errorf("supply --query or a nonempty --queries file")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	results, err := build.BenchmarkSearch(cfg, build.Options{Log: clog.Discard()}, c.DocsVersion, queries, c.Profiles, c.Runs)
	if err != nil {
		return err
	}
	if c.JSON {
		return writeJSON(results)
	}
	fmt.Printf("%d documents, %d queries (%d judged), %d runs per profile\n", results[0].Documents, len(queries), results[0].Judged, c.Runs)
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "Profile\tMRR@10\tnDCG@10\tRecall@5\tp50 ms\tp95 ms\tBuild ms\tOpen ms\tBytes"); err != nil {
		return err
	}
	for _, r := range results {
		scores := "-\t-\t-"
		if a := r.Accuracy; a != nil {
			scores = fmt.Sprintf("%.4f\t%.4f\t%.4f", a.MRR, a.NDCG, a.Recall)
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\t%.3f\t%.3f\t%.2f\t%.2f\t%d\n", r.Profile, scores, r.MedianMS, r.P95MS, r.BuildMS, r.OpenMS, r.Bytes); err != nil {
			return err
		}
	}
	return w.Flush()
}
