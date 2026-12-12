package main

import (
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	latest, old := strings.Repeat("a", 40), strings.Repeat("b", 40)
	manifest := "v1.0.10 " + latest + "\nv1.0.9 " + old + "\n"
	for _, tc := range []struct {
		head, label string
		count       int
	}{
		{latest, "v1.0.10", 2}, {strings.Repeat("c", 40), "main", 3}, {old, "main", 3},
	} {
		root, links, err := versions(tc.head, manifest)
		if err != nil {
			t.Fatal(err)
		}
		if root.Label != tc.label || root.URL != "/" || len(links) != tc.count || links[0].Label != tc.label {
			t.Fatalf("root %+v, editions %+v", root, links)
		}
		for _, current := range links {
			body, err := render(current.Label, links)
			if err != nil {
				t.Fatal(err)
			}
			html := string(body)
			if strings.Count(html, `aria-current="page"`) != 1 || !strings.Contains(html, `href="`+current.URL+`" aria-current="page"`) ||
				!strings.Contains(html, `href="/v/1.0.10/"`) || !strings.Contains(html, `href="/v/1.0.9/"`) ||
				strings.Contains(html, "pages.dev") || strings.Contains(html, `href="/"`) != (tc.label == "main") {
				t.Fatal(html)
			}
		}
	}
}

func TestInvalidSnapshot(t *testing.T) {
	for _, line := range []string{"v1.2.3 ../content", "v1.2.3-dev " + strings.Repeat("a", 40), "../../unsafe " + strings.Repeat("a", 40)} {
		if _, _, err := versions("", line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestNoArchives(t *testing.T) {
	root, links, err := versions("head", "")
	if err != nil {
		t.Fatal(err)
	}
	body, err := render(root.Label, links)
	if err != nil || len(body) != 0 {
		t.Fatalf("menu %s, error %v", body, err)
	}
}
