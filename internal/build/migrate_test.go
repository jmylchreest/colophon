package build

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

const migratedProvenance = `{"provider":"minimax","voice":"v1","model":"m1","text_chars":5,"generated":"2026-06-23T00:00:00Z","peaks":[1,1,1],"extra":9007199254740993}`

func migrationWAV() []byte {
	samples := make([]int16, 320)
	for i := range samples {
		samples[i] = int16(3000 * (i % 10))
	}
	return encodeWAV(samples, 16000)
}

func migrationFixture(t *testing.T) (core.SpeechGen, string) {
	t.Helper()
	dir := t.TempDir()
	stem := filepath.Join(dir, generate.SpeechContentStem("Post", "hello", nil))
	speech := core.SpeechGen{Provider: "minimax", Model: "m1", Voice: "v1", Source: "wav", Output: "ogg", OutputDir: dir}
	mustWrite(t, stem+".wav", string(migrationWAV()))
	mustWrite(t, stem+".wav.json", migratedProvenance)
	return speech, stem
}

func TestMigrateAudioLegacy(t *testing.T) {
	speech, stem := migrationFixture(t)
	lines := runMigration(t, speech, true)
	if len(lines) != 1 || !strings.Contains(lines[0], "would") || fileExists(stem+".ogg") || fileExists(stem+".ogg.json") {
		t.Fatalf("unexpected dry run: %v", lines)
	}
	lines = runMigration(t, speech, false)
	if len(lines) != 1 || fileExists(stem+".wav") || fileExists(stem+".wav.json") {
		t.Fatalf("expected one conversion with WAV cleanup: %v", lines)
	}
	ogg := read(t, stem+".ogg")
	peaks, ok := peaksFromOgg([]byte(ogg))
	if !ok || len(peaks) == 0 {
		t.Fatal("converted clip is not playable")
	}
	var metadata struct {
		Provider string
		Model    string
		Voice    string
		Peaks    []float64
		Extra    int64
	}
	sidecar := read(t, stem+".ogg.json")
	if err := json.Unmarshal([]byte(sidecar), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Provider != "minimax" || metadata.Voice != "v1" || metadata.Model != "m1" || metadata.Extra != 9007199254740993 || !slices.Equal(metadata.Peaks, peaks) {
		t.Errorf("lost metadata or incorrect waveform: %s", sidecar)
	}
	lines = runMigration(t, speech, false)
	if len(lines) != 0 || read(t, stem+".ogg") != ogg || read(t, stem+".ogg.json") != sidecar {
		t.Fatalf("second run must be a no-op: %v", lines)
	}
}

func TestMigrateAudioLegacyRejectsUnownedFiles(t *testing.T) {
	for _, sc := range []string{"", "{", "null", `{"peaks":[1]}`, `{"provider":"other","model":"m1","voice":"v1"}`, `{"provider":"minimax","model":"other","voice":"v1"}`} {
		t.Run(sc, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			if sc == "" {
				if err := os.Remove(stem + ".wav.json"); err != nil {
					t.Fatal(err)
				}
			} else {
				mustWrite(t, stem+".wav.json", sc)
			}
			other := filepath.Join(speech.OutputDir, "author")
			mustWrite(t, other+".wav", string(migrationWAV()))
			mustWrite(t, other+".wav.json", migratedProvenance)
			runMigration(t, speech, false)
			for _, p := range []string{stem, other} {
				if fileExists(p+".ogg") || fileExists(p+".ogg.json") || read(t, p+".wav") != string(migrationWAV()) {
					t.Errorf("changed unowned file: %s", p)
				}
			}
		})
	}
}

func TestMigrateAudioLegacyKeepsSharedWAV(t *testing.T) {
	speech, stem := migrationFixture(t)
	speech.Profiles = map[string]core.SpeechGen{"other": {Output: "wav"}, "duplicate": {Output: "ogg"}}
	lines := runMigration(t, speech, true)
	if len(lines) != 1 {
		t.Fatalf("expected one conversion despite duplicate profiles, got %v", lines)
	}
	runMigration(t, speech, false)
	if !fileExists(stem+".ogg") || !fileExists(stem+".wav") || !fileExists(stem+".wav.json") {
		t.Fatal("a shared WAV profile must retain the original")
	}
}

func TestMigrateAudioLegacyDestinationCollision(t *testing.T) {
	for _, ext := range []string{".ogg", ".ogg.json"} {
		t.Run(ext, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			mustWrite(t, stem+ext, "existing")
			runMigration(t, speech, false)
			if read(t, stem+ext) != "existing" || !fileExists(stem+".wav") || !fileExists(stem+".wav.json") {
				t.Fatal("migration overwrote a destination or deleted source data")
			}
		})
	}
}

func TestMigrateAudioLegacyStereo(t *testing.T) {
	dir := t.TempDir()
	speech := core.SpeechGen{Provider: "minimax", Model: "m1", Voice: "v1", OutputDir: dir}
	stem := filepath.Join(dir, generate.SpeechStem("minimax", "m1", "v1", "Post", "hello", nil))
	// The old renderer did not include the provider in its sidecar.
	mustWrite(t, stem+".wav.json", `{"model":"m1","voice":"v1","text_chars":5,"generated":"2026-06-23T00:00:00Z"}`)
	stereo := make([]int16, 3200)
	for i := 0; i < len(stereo); i += 2 {
		stereo[i] = int16(3000 * (i % 10))
	}
	wav := encodeWAV(stereo, 16000)
	binary.LittleEndian.PutUint16(wav[22:], 2)
	binary.LittleEndian.PutUint32(wav[28:], 64000)
	binary.LittleEndian.PutUint16(wav[32:], 4)
	mustWrite(t, stem+".wav", string(wav))
	runMigration(t, speech, false)
	converted := []byte(read(t, stem+".ogg"))
	got := decodeOpus(converted)
	if len(got) != 4800 {
		t.Fatalf("stereo recording should last 100 ms at 48 kHz, got %d samples", len(got))
	}
	// The first build after migration must use the converted audio even offline.
	settings, err := generate.ResolveSpeech(speech)
	if err != nil {
		t.Fatal(err)
	}
	content := filepath.Join(dir, generate.SpeechContentStem("Post", "hello", nil)+".ogg")
	j := &audioJob{
		kind: "tts", cache: content, outPath: filepath.Base(content), legacyOgg: stem + ".ogg",
		rs:  &resolvedSpeech{settings: settings, provider: settings.Provider, cacheDir: dir},
		req: generate.SpeechRequest{Text: "hello", Voice: "v1", Model: "m1"},
	}
	out := (&audioResolver{}).produce(j, time.Unix(0, 0))
	if out.fatal != nil || !bytes.Equal(out.bytes, converted) || read(t, content) != string(converted) {
		t.Fatalf("offline adoption failed: %v (%v)", out.fatal, out.logArgs)
	}
}

func runMigration(t *testing.T, speech core.SpeechGen, dryRun bool) []string {
	t.Helper()
	lines, err := MigrateAudioLegacy(".", speech, dryRun)
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestMigrateAudioLegacyWriteFailure(t *testing.T) {
	_, stem := migrationFixture(t)
	// Simulate another writer claiming the destination between checking and writing.
	mustWrite(t, stem+".ogg", "another writer")
	if err := writeMigratedPair(stem+".ogg", []byte("new audio"), []byte("{}")); err == nil {
		t.Fatal("expected exclusive creation failure")
	}
	if fileExists(stem+".ogg.json") || read(t, stem+".ogg") != "another writer" || read(t, stem+".wav.json") != migratedProvenance || read(t, stem+".wav") != string(migrationWAV()) {
		t.Fatal("failed migration should roll back its own writes only")
	}
}

func TestMigrateAudioLegacySkipsInvalidWAV(t *testing.T) {
	speech, stem := migrationFixture(t)
	mustWrite(t, stem+".wav", "OggS")
	lines := runMigration(t, speech, false)
	if len(lines) != 1 || !strings.Contains(lines[0], "skipped") || fileExists(stem+".ogg") || read(t, stem+".wav") != "OggS" || read(t, stem+".wav.json") != migratedProvenance {
		t.Fatalf("unexpected result for invalid WAV: %v", lines)
	}
}

func TestMigrateAudioLegacyNativeSources(t *testing.T) {
	for _, source := range []string{"mp3", "ogg"} {
		t.Run(source, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			speech.Provider = "command"
			speech.Source = source
			speech.Output = "source"
			mustWrite(t, stem+".wav.json", strings.Replace(migratedProvenance, "minimax", "command", 1))
			lines := runMigration(t, speech, false)
			if len(lines) != 0 || fileExists(stem+".ogg") || !fileExists(stem+".wav") {
				t.Fatalf("unexpected migration for native %s: %v", source, lines)
			}
		})
	}
}

func TestMigrateAudioLegacySkipsLinks(t *testing.T) {
	for _, ext := range []string{".wav", ".wav.json"} {
		t.Run(ext, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			original := stem + ext
			target := original + ".backup"
			if err := os.Rename(original, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, original); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			runMigration(t, speech, false)
			if fileExists(stem+".ogg") || !fileExists(original) {
				t.Fatal("followed a symlink during migration")
			}
		})
	}
}

func TestMigrateAudioLegacySkipsInvalidRate(t *testing.T) {
	speech, stem := migrationFixture(t)
	wav := encodeWAV([]int16{1, 2}, 1)
	mustWrite(t, stem+".wav", string(wav))
	lines := runMigration(t, speech, false)
	if len(lines) != 1 || !strings.Contains(lines[0], "skipped") || fileExists(stem+".ogg") || read(t, stem+".wav") != string(wav) {
		t.Fatalf("invalid sample rate should leave the source intact: %v", lines)
	}
}
