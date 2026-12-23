package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func wavFileFixture(t *testing.T, dir, name string) {
	samples := make([]int16, 400)
	for i := 0; i < 400; i++ {
		samples[i] = int16(3000 * (i % 10))
	}
	b := encodeWAV(samples, 16000)
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(`{"provider":"minimax","voice":"v1","model":"m1","peaks":[1,1,1]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMigrateAudioLegacy: a legacy WAV is re-encoded to Ogg, the sidecar's peaks are
// re-derived from the Ogg bytes, and the legacy WAV is removed.
func TestMigrateAudioLegacy(t *testing.T) {
	dir := t.TempDir()
	wavFileFixture(t, dir, "post-abc123.wav")
	speech := core.SpeechGen{Provider: "minimax", Model: "m1", Voice: "v1", Source: "wav", Output: "ogg", OutputDir: dir}
	log := MigrateAudioLegacy(t.TempDir(), speech, false)
	if len(log) == 0 {
		t.Fatal("expected one migration log line")
	}
	for _, line := range log {
		if line == "" {
			t.Error("empty log line")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "post-abc123.wav")); !os.IsNotExist(err) {
		t.Error("legacy WAV should be deleted")
	}
	b, err := os.ReadFile(filepath.Join(dir, "post-abc123.ogg"))
	if err != nil {
		t.Fatalf("migrated .ogg missing: %v", err)
	}
	if len(b) < 48 {
		t.Errorf("migrated Ogg should be substantial, got %d bytes", len(b))
	}
	pk, ok := peaksFromOgg(b)
	if !ok || len(pk) == 0 {
		t.Errorf("peaks should be derivable from Ogg: %v", pk)
	}
	sidecar, err := os.ReadFile(filepath.Join(dir, "post-abc123.ogg.json"))
	if err != nil {
		t.Fatalf("migrated sidecar missing: %v", err)
	}
	if !contains(string(sidecar), `"peaks"`) {
		t.Errorf("migrated sidecar should carry peaks: %s", sidecar)
	}
	if !contains(string(sidecar), `"minimax"`) {
		t.Errorf("migrated sidecar should preserve provenance: %s", sidecar)
	}
}

// TestMigrateAudioLegacyDryRun: nothing is written or deleted.
func TestMigrateAudioLegacyDryRun(t *testing.T) {
	dir := t.TempDir()
	wavFileFixture(t, dir, "post-abc123.wav")
	speech := core.SpeechGen{Provider: "minimax", Model: "m1", Voice: "v1", Source: "wav", Output: "ogg", OutputDir: dir}
	log := MigrateAudioLegacy(t.TempDir(), speech, true)
	if len(log) == 0 {
		t.Fatal("expected a dry-run log line")
	}
	if _, err := os.Stat(filepath.Join(dir, "post-abc123.wav")); err != nil {
		t.Error("dry-run must keep the legacy WAV")
	}
	if _, err := os.Stat(filepath.Join(dir, "post-abc123.ogg")); err == nil {
		t.Error("dry-run must not write the .ogg")
	}
}

// TestMigrateAudioLegacyKeepsOgg: a legacy Ogg is left in place, never re-converted.
func TestMigrateAudioLegacyKeepsOgg(t *testing.T) {
	dir := t.TempDir()
	wavFileFixture(t, dir, "post-abc123.wav")
	speech := core.SpeechGen{Provider: "minimax", Model: "m1", Voice: "v1", Source: "wav", Output: "ogg", OutputDir: dir}
	MigrateAudioLegacy(t.TempDir(), speech, false)
	// re-run: an existing .ogg is never re-converted
	log := MigrateAudioLegacy(t.TempDir(), speech, false)
	if len(log) != 0 {
		t.Errorf("idempotent: expected no migration logs, got %v", log)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && stringContains(haystack, needle)
}

func stringContains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
