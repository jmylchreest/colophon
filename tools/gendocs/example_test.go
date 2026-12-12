package main

import (
	"strings"
	"testing"
)

func TestDraftFrontmatter(t *testing.T) {
	got, err := draftFrontmatter("---\ntitle: First leaves\ndate: 2026-10-01\ndraft: true\ntags: [garden]\n---\n<!-- optional fields -->")
	if err != nil || got != "```markdown\n---\ntitle: First leaves\ndate: 2026-06-15\ndraft: true\ntags: [garden]\n---\n```" {
		t.Fatalf("%q, %v", got, err)
	}
	if _, err := draftFrontmatter("no frontmatter"); err == nil {
		t.Fatal("accepted a missing example")
	}
}

func TestCommandNavigation(t *testing.T) {
	for _, cmd := range []string{"init", "serve", "build", "new", "publish"} {
		nav := commandNav(cmd)
		if !strings.Contains(nav, `section: "CLI commands"`) || !strings.Contains(nav, `label: "colophon `+cmd+`"`) {
			t.Errorf("unexpected navigation: %s", nav)
		}
	}
}
