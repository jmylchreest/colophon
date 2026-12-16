package main

import (
	"testing"

	"github.com/jmylchreest/colophon/internal/publish/compat"
)

func TestAssessment(t *testing.T) {
	initial := compat.History()[:1]
	addition := append(compat.History()[:1:1], compat.Entry{Compatibility: compat.Compatibility{Format: 2, MinimumWriter: 1}})
	breaking := append(compat.History()[:1:1], compat.Entry{Compatibility: compat.Compatibility{Format: 2, MinimumWriter: 2}})
	for _, test := range []struct {
		next       []compat.Entry
		assessment string
		ok         bool
	}{
		{initial, "", false}, {initial, "unchanged", true}, {nil, "unchanged", false},
		{initial, "breaking", false}, {addition, "backward-compatible", true}, {addition, "breaking", false},
		{breaking, "Summary\n\nPublish-Compatibility: breaking\r\n", true}, {breaking, "unchanged", false},
	} {
		if err := validate(initial, test.next, test.assessment); (err == nil) != test.ok {
			t.Errorf("%q: %v", test.assessment, err)
		}
	}
}
