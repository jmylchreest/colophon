package manual

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func localGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Author", "GIT_AUTHOR_EMAIL=a@example.org", "GIT_COMMITTER_NAME=Author", "GIT_COMMITTER_EMAIL=a@example.org", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func putSource(t *testing.T, root, path, body string) {
	t.Helper()
	name := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func commitSources(t *testing.T, repo, message string) string {
	t.Helper()
	localGit(t, repo, "add", "-A")
	localGit(t, repo, "commit", "--allow-empty", "-qm", message)
	return localGit(t, repo, "rev-parse", "HEAD")
}

func TestLoadGitHistory(t *testing.T) {
	repo := t.TempDir()
	localGit(t, repo, "init", "-qb", "main")
	root := filepath.Join(repo, "sources", "manual")
	commitSources(t, repo, "initial commit without a manual")
	localGit(t, repo, "tag", "v0.0.1")
	putSource(t, root, "intro.md", "# Intro\n")
	putSource(t, root, "api/spec.yaml", "openapi: 3.0.0\n")
	putSource(t, root, "change.md", "initial\n")
	base := commitSources(t, repo, "release 1.9")
	localGit(t, repo, "tag", "-a", "v1.9.0", "-m", "release")
	localGit(t, repo, "branch", "support/1", base)
	putSource(t, root, "intro.md", "---\ntitle: New title\n---\n# Intro\n")
	putSource(t, root, "api/spec.yaml", "openapi: 3.1.0\n")
	if err := os.Remove(filepath.Join(root, "change.md")); err != nil {
		t.Fatal(err)
	}
	commitSources(t, repo, "release 1.10")
	localGit(t, repo, "tag", "v1.10.0")
	localGit(t, repo, "tag", "v1.10.1")
	localGit(t, repo, "tag", "v1.11.0-alpha.1")
	localGit(t, repo, "tag", "v01.11.0")
	putSource(t, root, "change.md", "initial\n")
	commitSources(t, repo, "restore a page")
	localGit(t, repo, "tag", "v2.0.0")
	putSource(t, root, "change.md", "unreleased\n")
	latest := commitSources(t, repo, "main development")
	localGit(t, repo, "switch", "-q", "support/1")
	putSource(t, root, "branch.md", "on support branch\n")
	support := commitSources(t, repo, "support development")
	localGit(t, repo, "update-ref", "refs/remotes/origin/support/1", support)
	localGit(t, repo, "switch", "-q", "main")
	localGit(t, repo, "branch", "-D", "support/1")
	putSource(t, root, "intro.md", "dirty worktree")
	branches := []Branch{{Name: "next", Ref: "main"}, {Name: "support", Ref: "support/1"}}
	r, cleanup, err := LoadGit(root, "", branches)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	var labels []string
	for _, release := range r {
		labels = append(labels, release.Version)
	}
	if !slices.Equal(labels, []string{"next", "support", "1.9.0", "1.10.0", "1.10.1", "2.0.0"}) {
		t.Fatal(labels)
	}
	if r[0].Ref != "refs/heads/main" || r[0].Commit != latest || r[0].Branch != "main" || r[1].Ref != "refs/remotes/origin/support/1" || r[2].Commit != base || r[2].Ref != "refs/tags/v1.9.0" || r[2].Branch != "" {
		t.Fatalf("unexpected refs: %+v", r)
	}
	pick := func(i int, slug string) Page {
		t.Helper()
		for _, p := range r[i].Pages {
			if p.Slug == slug {
				return p
			}
		}
		t.Fatalf("missing %q in %q", slug, r[i].Version)
		return Page{}
	}
	for i, release := range r {
		if p := pick(i, "intro"); p.Since != "1.9.0" || p.Body != "# Intro\n" {
			t.Fatalf("%s intro %+v", release.Version, p)
		}
	}
	if pick(0, "change").Since != "next" || pick(5, "change").Since != "2.0.0" || pick(1, "branch").Since != "support" || pick(1, "change").Since != "1.9.0" || pick(4, "intro").Title != "New title" {
		t.Fatal(r)
	}
	if r[3].Root != r[4].Root {
		t.Fatal("identical trees materialised twice")
	}
	for i, want := range map[int]string{2: "openapi: 3.0.0\n", 5: "openapi: 3.1.0\n"} {
		b, err := os.ReadFile(filepath.Join(r[i].Root, "api", "spec.yaml"))
		if err != nil || string(b) != want {
			t.Fatalf("spec %d: %q %v", i, b, err)
		}
	}
	if localGit(t, repo, "rev-parse", "HEAD") != latest || localGit(t, repo, "status", "--porcelain") == "" {
		t.Fatal("working tree changed")
	}
	cleanup()
	if _, err := os.Stat(r[0].Root); !os.IsNotExist(err) {
		t.Fatal("snapshot not removed", err)
	}
	again, done, err := LoadGit(root, "", branches)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if again[0].Commit != r[0].Commit || again[0].Pages[0] != r[0].Pages[0] {
		t.Fatal("retry produced different snapshot")
	}
}

func TestLoadGitErrorsAndBranchOnly(t *testing.T) {
	repo := t.TempDir()
	localGit(t, repo, "init", "-qb", "main")
	root := filepath.Join(repo, "docs")
	putSource(t, root, "entry.md", "# Entry")
	commitSources(t, repo, "development")
	branch := Branch{Name: "next", Ref: "main"}
	r, cleanup, err := LoadGit(root, "", []Branch{branch})
	if err != nil {
		t.Fatal(err)
	}
	if len(r) != 1 || r[0].Pages[0].Since != "next" {
		t.Fatal(r)
	}
	cleanup()
	for _, tc := range []struct {
		name, prefix string
		branches     []Branch
		want         string
	}{
		{"missing", "", []Branch{{Name: "next", Ref: "gone"}}, "gone"},
		{"duplicate", "", []Branch{branch, {Name: "Next", Ref: "main"}}, "Next"},
		{"bad label", "", []Branch{{Name: "../next", Ref: "main"}}, "../next"},
		{"bad ref", "", []Branch{{Name: "next", Ref: "../main"}}, "../main"},
		{"bad prefix", "../", []Branch{branch}, "prefix"},
		{"no refs", "", nil, "stable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, done, err := LoadGit(root, tc.prefix, tc.branches)
			if done != nil {
				done()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
	localGit(t, repo, "tag", "v1.0.0")
	_, _, err = LoadGit(root, "", []Branch{{Name: "1.0.0", Ref: "main"}})
	if err == nil || !strings.Contains(err.Error(), "1.0.0") {
		t.Fatal(err)
	}
	putSource(t, root, "entry.md", "---\ndocs: {since: next}\n---\n# Entry")
	commitSources(t, repo, "forbidden sparse metadata")
	_, _, err = LoadGit(root, "", []Branch{branch})
	if err == nil || !strings.Contains(err.Error(), "docs.since") {
		t.Fatal(err)
	}
}

func TestLoadGitNestedWorktreeAndShallow(t *testing.T) {
	outer := t.TempDir()
	localGit(t, outer, "init", "-qb", "main")
	commitSources(t, outer, "site")
	localGit(t, outer, "tag", "v0.0.1")
	app := filepath.Join(outer, "app")
	if err := os.Mkdir(app, 0700); err != nil {
		t.Fatal(err)
	}
	localGit(t, app, "init", "-qb", "main")
	putSource(t, app, "docs/index.md", "# Application")
	commitSources(t, app, "nested application")
	localGit(t, app, "tag", "release/v1.0.0")
	wt := filepath.Join(t.TempDir(), "linked")
	localGit(t, app, "worktree", "add", "--detach", wt, "HEAD")
	for _, checkout := range []string{app, wt} {
		r, done, err := LoadGit(filepath.Join(checkout, "docs"), "release/v", nil)
		if err != nil {
			t.Fatal(err)
		}
		done()
		if len(r) != 1 || r[0].Version != "1.0.0" || r[0].Pages[0].Title != "Application" {
			t.Fatal(r)
		}
	}
	shallow := filepath.Join(t.TempDir(), "shallow")
	localGit(t, outer, "clone", "--depth=1", "file://"+app, shallow)
	_, _, err := LoadGit(filepath.Join(shallow, "docs"), "release/v", nil)
	if err == nil || !strings.Contains(err.Error(), "shallow") {
		t.Fatal(err)
	}
}

func TestLoadGitRejectSnapshotSymlink(t *testing.T) {
	repo := t.TempDir()
	localGit(t, repo, "init", "-qb", "main")
	putSource(t, repo, "docs/index.md", "# Intro")
	if err := os.Symlink("index.md", filepath.Join(repo, "docs", "symbolic")); err != nil {
		t.Skip(err)
	}
	commitSources(t, repo, "add symlink")
	localGit(t, repo, "tag", "v1.0.0")
	_, _, err := LoadGit(filepath.Join(repo, "docs"), "", nil)
	if err == nil || !strings.Contains(err.Error(), "symbolic") {
		t.Fatal(err)
	}
}
