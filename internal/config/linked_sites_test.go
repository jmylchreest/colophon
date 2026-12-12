package config

import "testing"

func TestInvalidLinkedSites(t *testing.T) {
	const origin = "https://docs.example"
	for _, links := range [][]LinkedSite{
		{{Origin: "/relative"}},
		{{Origin: origin + "/bad"}},
		{{Origin: origin}, {Origin: origin + "/"}},
		{{Origin: origin, Serve: "file:///tmp"}},
		{{Origin: origin, Environments: map[string]string{"stage": "https://example.com/?bad"}}},
	} {
		if err := (&Config{LinkedSites: links}).Validate(); err == nil {
			t.Errorf("accepted %+v", links)
		}
	}
}
