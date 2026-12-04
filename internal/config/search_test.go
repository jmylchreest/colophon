package config

import (
	"strings"
	"testing"
)

func TestRemoteSearchSources(t *testing.T) {
	const prefix = "sites:\n  - id: journal\n    title: Journal\n    search:\n      mode: lexical\n      sources:\n"
	cfg, err := Load(writeProject(t, prefix+"        - name: Handbook\n          url: https://indexes.example/handbook/root.json\n          site_url: https://docs.example/handbook/\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Sites[0].Search.Sources
	if len(s) != 1 || s[0].Name != "Handbook" || s[0].SiteURL != "https://docs.example/handbook/" {
		t.Fatalf("sources: %+v", s)
	}
	for _, tc := range []struct{ fragment, expect string }{
		{"{name: '', url: 'https://index.example/root'}", ".name"},
		{"{name: journal, url: 'https://index.example/root'}", "duplicate"},
		{"{name: Guide, url: 'https://index.example/root'}\n        - {name: GUIDE, url: 'https://other.example/root'}", "duplicate"},
		{"{name: Guide, url: ./_search/manifest.json}", ".url"},
		{"{name: Guide, url: 'https://index.example:99999/root'}", ".url"},
		{"{name: Guide, url: 'https://user:token@index.example/root'}", ".url"},
		{"{name: Guide, url: 'https://index.example/root', site_url: 'file:///docs'}", ".site_url"},
		{"{name: Guide, url: 'https://index.example/root', site_ur: 'https://docs.example'}", "unknown"},
	} {
		_, err := Load(writeProject(t, prefix+"        - "+tc.fragment+"\n", ""))
		if err == nil || !strings.Contains(err.Error(), tc.expect) {
			t.Errorf("%s: got %v, want %s", tc.fragment, err, tc.expect)
		}
	}
}
