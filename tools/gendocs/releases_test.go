package main

import (
	"os"
	"path/filepath"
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

func TestReleasePage(t *testing.T) {
	r := release{"v0.0.9", "2026-02-01", "See [themes](themes.md)."}
	p := releasePage(r, -9, linkTargets())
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

func TestCommitNotes(t *testing.T) {
	log := strings.Join([]string{
		"feat(reader): Add bookmarks", "fix: Keep page numbers", "chore!: Remove old API",
		"refactor: Rename key\n\nBREAKING CHANGE: Set new_key", "perf: Cache files",
		"ci: Hide", "docs(site): Hide", "test: Hide", "chore: Hide", "deps: Hide",
		"Keep ordinary subjects", "fix: <img> [[group:navbar]] [test](link)",
	}, "\x00")
	got := commitNotes(log)
	for _, want := range []string{"### Breaking changes\n\n- Remove old API", "Rename key. Set new", "### Features\n\n- Add bookmarks", "### Fixes\n\n- Keep page numbers", "### Performance\n\n- Cache files", "### Other changes\n\n- Keep ordinary subjects"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "Hide") || strings.ContainsAny(got, "<[]") {
		t.Fatal(got)
	}
	if got := commitNotes("ci: update builds"); got != "Maintenance release." {
		t.Fatal(got)
	}
}

func TestGitReleases(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs")
	git := func(args ...string) {
		t.Helper()
		if _, err := gitOutput(root, args...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	git("config", "user.email", "test@example.org")
	git("config", "user.name", "Release test")
	git("config", "commit.gpgsign", "false")
	git("config", "tag.gpgsign", "false")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "changelog.md"), []byte("## v0.0.42\nHistorical summary\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "docs")
	git("commit", "-m", "Old subject")
	git("tag", "v0.0.41")
	git("commit", "--allow-empty", "-m", "Old version")
	git("tag", "-a", "v0.0.42", "-m", "Release")
	git("checkout", "-b", "side")
	git("commit", "--allow-empty", "-m", "Unrelated")
	git("tag", "v0.0.43")
	git("checkout", "main")
	git("rm", "docs/changelog.md")
	git("commit", "-m", "feat: Publish automatically")
	git("tag", "v0.0.44-dev.1")
	git("tag", "search/v0.0.44")
	git("commit", "--allow-empty", "-m", "fix: Respect tags")
	git("tag", "v0.0.44")
	git("commit", "--allow-empty", "-m", "Unreleased")
	history, err := releases(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].notes != "Historical summary" || history[1].tag != "v0.0.44" || history[1].notes != "### Features\n\n- Publish automatically\n\n### Fixes\n\n- Respect tags" {
		t.Fatalf("%+v", history)
	}
	ref := changelogPage(history, linkTargets())
	if !strings.Contains(ref.body, "## v0.0.44\n\n### Features") || !strings.HasSuffix(ref.body, "## v0.0.42\n\nHistorical summary\n") {
		t.Fatal(ref.body)
	}
}
