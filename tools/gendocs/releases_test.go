package main

import (
	"strings"
	"testing"
)

func TestReleaseSections(t *testing.T) {
	src := "# Notes\n## Unreleased\nDraft\n## v1.2.0\nPublished\n~~~md\n## v9.9.9\n~~~\n### Details\nText\n## v1.1.0\nOld\n"
	notes, err := releaseSections(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 || !strings.Contains(notes["v1.2.0"], "### Details\nText") || strings.TrimSpace(notes["v1.1.0"]) != "Old" {
		t.Fatalf("incorrect sections: %#v", notes)
	}
	if _, err := releaseSections(src + "## v1.2.0\nDuplicate"); err == nil {
		t.Fatal("duplicate version accepted")
	}
}

func TestTaggedNotes(t *testing.T) {
	tags := "v0.0.1 2026-01-01\nv0.0.9 2026-02-01\nv0.0.9-dev.1 2026-02-02\nsearch/v0.0.10 2026-02-03\nv0.0.10 2026-02-04\n"
	notes := map[string]string{"v0.0.9": "See [themes](themes.md).", "v0.0.11": "Future"}
	r := taggedNotes(tags, notes)
	if len(r) != 2 || r[0].tag != "v0.0.9" || r[1].date != "2026-02-04" || !strings.Contains(r[1].notes, "v0.0.9...v0.0.10") {
		t.Fatalf("unexpected history: %+v", r)
	}
	p := releasePage(r[0], -9, linkTargets())
	if p.out != "releases/v0-0-9.md" {
		t.Fatal(p.out)
	}
	body := render(p, "2001-12-31")
	for _, want := range []string{"type: changelog", "date: 2026-02-01", "position: -9", "[[start/themes|themes]]", "[[group:changelog|All releases]]"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %s", want, body)
		}
	}
}
