package manual

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sources(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for file, body := range files {
		name := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLoadVersions(t *testing.T) {
	body := "\r\nFirst version.\r\n"
	root := sources(t, map[string]string{
		"README.md":                 "# Overview\n",
		"guide/README.md":           "---\r\ntitle: First steps\r\ndocs: {order: -1}\r\n---\r\n" + body,
		"guide/new.md":              "---\ntitle: Start here\ndocs: {since: '0.10', slug: guide, order: -1}\n---\n" + body,
		"guide/sunset.md":           "---\ndocs: {since: current, slug: guide, removed: true}\n---",
		"guide/extras/API Calls.md": "---\ndocs: {since: '0.10'}\n---\n\u0060\u0060\u0060sh\n# Fake\n\u0060\u0060\u0060\n\n# Using the API\n",
		"private.md":                "---\npublish: false\n---\nsecret",
		"draft.md":                  "---\ndraft: true\n---\nsecret",
		".private/note.md":          "secret",
	})
	versions := []string{"0.9", "0.10", "current"}
	releases, err := Load(root, versions)
	if err != nil {
		t.Fatal(err)
	}
	if len(releases) != 3 {
		t.Fatal(releases)
	}
	for i, want := range [][]string{{"guide", ""}, {"guide", "", "guide/extras/api-calls"}, {"", "guide/extras/api-calls"}} {
		var got []string
		for _, p := range releases[i].Pages {
			got = append(got, p.Slug)
		}
		if releases[i].Version != versions[i] || !slices.Equal(want, got) {
			t.Fatalf("release %d = %+v", i, releases[i])
		}
	}
	first, revised := releases[0].Pages[0], releases[1].Pages[0]
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	if first.Body != body || first.Hash != hash || revised.Hash != hash || first.Title != "First steps" || revised.Title != "Start here" || revised.File != "guide/new.md" {
		t.Fatalf("first %+v revised %+v", first, revised)
	}
	if p := releases[2].Pages[1]; p.Title != "Using the API" || p.File != "guide/extras/API Calls.md" {
		t.Fatal(p)
	}
}

func TestRootRevisionAndRestore(t *testing.T) {
	root := sources(t, map[string]string{
		"index.md": "---\ndocs: {slug: '', order: 2}\n---\n# Welcome",
		"gone.md":  "---\ndocs: {slug: '', since: b, removed: true}\n---",
		"back.md":  "---\ntitle: Back\ndocs: {slug: '', since: c}\n---\nWelcome back",
	})
	r, err := Load(root, []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r[1].Pages) != 0 || r[2].Pages[0].File != "back.md" || r[2].Pages[0].Slug != "" {
		t.Fatal(r)
	}
}

func TestRejectInvalidSource(t *testing.T) {
	for _, tc := range []struct {
		name     string
		files    map[string]string
		versions []string
		contains string
	}{
		{"no release", nil, nil, "version"},
		{"unsafe version", nil, []string{"../1"}, "../1"},
		{"duplicate version", nil, []string{"Beta", "beta"}, "beta"},
		{"unknown since", map[string]string{"a.md": "---\ndocs: {since: v2}\n---\n"}, []string{"v1"}, "v2"},
		{"unsafe slug", map[string]string{"a.md": "---\ndocs: {slug: ../a}\n---\n"}, []string{"v1"}, "../a"},
		{"collision", map[string]string{"a.md": "a", "a/index.md": "b"}, []string{"v1"}, "a/index.md"},
		{"detached removal", map[string]string{"a.md": "---\ndocs: {removed: true}\n---\n"}, []string{"v1"}, "a.md"},
		{"unclosed", map[string]string{"bad.md": "---\ndocs:\n"}, []string{"v1"}, "bad.md"},
		{"embargo", map[string]string{"a.md": "---\npublish_after: 2200-01-01\n---\n"}, []string{"v1"}, "publish_after"},
		{"wrong collection", map[string]string{"a.md": "---\ntype: post\n---\n"}, []string{"v1"}, "post"},
		{"ambiguous slug", map[string]string{"a.md": "---\nslug: a\ndocs: {slug: b}\n---\n"}, []string{"v1"}, "slug"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(sources(t, tc.files), tc.versions)
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("expected error containing %q, got %v", tc.contains, err)
			}
		})
	}
}

func TestRejectSymlink(t *testing.T) {
	root := sources(t, nil)
	outside := sources(t, map[string]string{"private.md": "private"})
	if err := os.Symlink(filepath.Join(outside, "private.md"), filepath.Join(root, "alias.md")); err != nil {
		t.Skip(err)
	}
	_, err := Load(root, []string{"v1"})
	if err == nil || !strings.Contains(err.Error(), "alias.md") {
		t.Fatalf("expected symlink error, got %v", err)
	}
}

func TestManualFrontmatterDiagnostic(t *testing.T) {
	const page = "architecture/flows.md"
	for _, newline := range []string{"\n", "\r\n"} {
		src := strings.Join([]string{"\ufeff---", "type: documentation", "title: Flows", "description: Sequences: adding a transfer", "---", "# Flows"}, newline)
		root := sources(t, map[string]string{page: src})
		_, err := Load(root, []string{"1"})
		if err == nil || !strings.Contains(err.Error(), page+": yaml: line 4:") || !strings.Contains(err.Error(), "quote") {
			t.Errorf("unexpected diagnostic: %v", err)
		}
		corrected := strings.Replace(src, "Sequences: adding a transfer", `"Sequences: adding a transfer"`, 1)
		rev, err := parsePage(page, []byte(corrected))
		if err != nil || rev.page.Description != "Sequences: adding a transfer" || rev.page.Body != "# Flows" {
			t.Fatalf("quoted description: %+v, %v", rev, err)
		}
	}
}
