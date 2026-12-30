package manual

import (
	"slices"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestTagSelectors(t *testing.T) {
	rules, err := compileTagRules(core.DocumentationGit{
		Tags:    []core.DocumentationTagSelector{{Regex: `app-v(?P<version>.+)`}, {Glob: "app-*"}, {Glob: "release/**"}, {Glob: "v*"}},
		Exclude: []core.DocumentationTagSelector{{Regex: `app-v.*-dev[.].*`}, {Glob: "release/private/**"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]string{
		"app-v1.2": "1.2", "app-v1.2-dev.1": "", "app-nightly": "app-nightly", "another-app-v1.2": "",
		"release/cli/2026-12": "2026-12", "release/private/1.0": "", "v1": "v1", "v1/extra": "",
	} {
		got, excluded, err := rules.match(tag)
		if excluded {
			got = ""
		}
		if err != nil || got != want {
			t.Errorf("tag %s: got %q, %v, want %q", tag, got, err, want)
		}
	}
	for _, tag := range []string{"app-vfoo/bar", "app-v_bad", "app-v+build"} {
		if _, _, err := rules.match(tag); err == nil {
			t.Errorf("accepted unsafe label from %q", tag)
		}
	}
}

func TestFullTagAlternatives(t *testing.T) {
	match, err := compileMatcher(core.DocumentationTagSelector{Regex: "v1|v10"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"v1": true, "v10": true, "app-v1": false, "v100": false} {
		if _, ok := match(name); ok != want {
			t.Errorf("match %q = %v", name, ok)
		}
	}
}

func TestInvalidTagSelectors(t *testing.T) {
	type selectors = []core.DocumentationTagSelector
	for _, o := range []core.DocumentationGit{
		{Tags: selectors{{Regex: "v)|(unmatched"}}},
		{Tags: selectors{}}, {TagPrefix: "v", Tags: selectors{{Glob: "*"}}}, {Sort: "lexical"},
		{Tags: selectors{{}}}, {Tags: selectors{{Glob: "*", Regex: ".*"}}}, {Tags: selectors{{Regex: "("}}},
		{Exclude: selectors{{Glob: "["}}}, {Tags: selectors{{Regex: "(?P<version>a)(?P<version>b)"}}},
		{Tags: selectors{{Glob: "*", Unknown: map[string]any{"typo": true}}}},
	} {
		if _, err := compileTagRules(o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestSelectedTagOrdering(t *testing.T) {
	repo := t.TempDir()
	localGit(t, repo, "init", "-qb", "main")
	root := repo + "/manual"
	putSource(t, root, "index.md", "# First")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-01T00:00:00Z")
	commitSources(t, repo, "first")
	localGit(t, repo, "tag", "api/1.10.0")
	localGit(t, repo, "tag", "api/1.10.0-rc.2")
	localGit(t, repo, "tag", "api/1.10.0-rc.10")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-02T00:00:00Z")
	commitSources(t, repo, "second")
	localGit(t, repo, "tag", "api/1.2.0")
	localGit(t, repo, "tag", "-a", "other/1.2.0", "-m", "alias")
	options := core.DocumentationGit{Tags: []core.DocumentationTagSelector{{Glob: "api/*"}}}
	for sort, want := range map[string][]string{
		"":       {"1.2.0", "1.10.0", "1.10.0-rc.2", "1.10.0-rc.10"},
		"semver": {"1.2.0", "1.10.0-rc.2", "1.10.0-rc.10", "1.10.0"},
		"date":   {"1.10.0", "1.10.0-rc.2", "1.10.0-rc.10", "1.2.0"},
	} {
		options.Sort = sort
		releases, done, err := LoadGit(root, options)
		if err != nil {
			t.Fatal(err)
		}
		done()
		var got []string
		for _, r := range releases {
			got = append(got, r.Version)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", sort, got, want)
		}
	}
	check := func(o core.DocumentationGit, text string) {
		t.Helper()
		_, done, err := LoadGit(root, o)
		if done != nil {
			done()
		}
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Fatalf("want error containing %q, got %v", text, err)
		}
	}
	options.Latest = "absent"
	check(options, "latest")
	options.Latest = ""
	options.Branches = []core.DocumentationBranch{{Name: "1.2.0", Ref: "main"}}
	check(options, "duplicate")
	options.Branches = nil
	options.Tags[0].Glob = "**"
	check(options, "duplicate")
	localGit(t, repo, "tag", "api/nightly")
	options.Tags[0].Glob = "api/*"
	options.Sort = "semver"
	check(options, "non-semver")
}
