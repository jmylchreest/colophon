package main

import (
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/markdown"
)

func TestGeneratedCredit(t *testing.T) {
	for _, tc := range []struct{ source, command, link string }{
		{"docs/content.md", "", repoURL + "/blob/main/docs/content.md"},
		{"", "colophon build --help", ""},
		{"Git release history", "", ""},
		{"Git tag v0.0.48", "", ""},
		{"", "", ""},
	} {
		doc := render(page{title: "Example", body: "Body", src: tc.source, command: tc.command}, "2026-01-01")
		fm, body, err := markdown.ParseFrontmatter([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if fm.SourceCredit.Label != tc.source+tc.command || fm.SourceCredit.URL != tc.link {
			t.Fatalf("unexpected credit %+v", fm.SourceCredit)
		}
		if !strings.HasSuffix(string(body), "Body\n") || strings.Contains(string(body), "source_credit:") {
			t.Error("credit should be metadata")
		}
	}
}
