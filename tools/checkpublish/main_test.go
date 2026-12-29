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

func TestReleasedFormat(t *testing.T) {
	added := []compat.Entry{{Introduced: "v0.0.50"}}
	for _, tag := range []string{"v0.0.50", "v0.0.100"} {
		if checkReleases(added, []string{tag}) == nil {
			t.Fatal(tag)
		}
	}
	if err := checkReleases(added, []string{"v0.0.49", "v0.0.50-dev.1"}); err != nil {
		t.Fatal(err)
	}
}

func TestAudioContractFilesRequireAssessment(t *testing.T) {
	for _, name := range []string{"audio.go", "audio_cache.go", "audio_master.go", "audio_encode.go", "migrate.go", "orphan.go", "opus.go", "waveform.go"} {
		if !sensitive("internal/build/" + name) {
			t.Errorf("a change to %s bypasses the publishing compatibility assessment", name)
		}
	}
	if sensitive("internal/build/audio_public_test.go") {
		t.Fatal("a test-only change requires an assessment")
	}
}
