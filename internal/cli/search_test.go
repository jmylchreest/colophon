package cli

import (
	"testing"

	"github.com/alecthomas/kong"
)

func TestSearchParsing(t *testing.T) {
	for _, args := range [][]string{
		{"search", "some words", "--limit", "4"},
		{"search", "--json", "words"},
		{"search", "benchmark", "--queries", "queries.tsv", "--profiles", "configured,rrf", "--runs", "2", "--json"},
		{"search", "query", "benchmark"},
	} {
		var cli CLI
		parser, err := kong.New(&cli, kong.Vars{"version": "test"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parser.Parse(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
}
