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

	"github.com/jmylchreest/colophon/internal/config"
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
	if len(lines) != 1 || read(t, stem+".wav") != string(migrationWAV()) || read(t, stem+".wav.json") != migratedProvenance {
		t.Fatalf("expected conversion with original WAV and metadata intact: %v", lines)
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
	if !matchesDerivedAudio([]byte(sidecar), migrationWAV(), []byte(ogg)) {
		t.Fatalf("migration omitted the source or encoder identity: %s", sidecar)
	}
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
	runMigrationCleanup(t, speech, false)
	runMigrationCleanup(t, speech, false)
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
	runMigrationCleanup(t, speech, false)
	if read(t, stem+".wav") != string(wav) {
		t.Fatal("missing renderer identity should prevent destructive cleanup")
	}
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
	cfg := &config.Config{Root: t.TempDir()}
	cfg.Generation.Speech = speech
	lines, err := MigrateAudioLegacy(cfg, dryRun)
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestMigrateAudioLegacyWriteFailure(t *testing.T) {
	_, stem := migrationFixture(t)
	// Simulate another writer claiming the destination between checking and writing.
	mustWrite(t, stem+".ogg", "another writer")
	if err := writeNewCachePair(stem+".ogg", []byte("new audio"), []byte("{}")); err == nil {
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

func TestMigrateAudioLegacyProtectsAttachedReadings(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	cache := filepath.Join(root, "notes", "assets")
	for _, dir := range []string{cache, filepath.Join(root, "notes", "posts")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{
		Root:    root,
		Sources: []config.SourceConfig{{ID: "notes", Driver: "md-dir", Settings: map[string]any{"path": "notes"}}},
		Sites:   []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}},
	}
	cfg.Generation.Speech = core.SpeechGen{Provider: "minimax", Model: "m1", OutputDir: "notes/assets"}
	wav := string(migrationWAV())
	var names []string
	for _, post := range []struct{ slug, gate string }{
		{"live", ""}, {"draft", "draft: true\n"}, {"scheduled", "publish_after: 2099-01-01T00:00:00Z\n"},
	} {
		name := generate.SpeechContentStem(post.slug, "Hello!", nil) + ".wav"
		names = append(names, name)
		mustWrite(t, filepath.Join(cache, name), wav)
		mustWrite(t, filepath.Join(cache, name+".json"), migratedProvenance)
		mustWrite(t, filepath.Join(root, "notes", "posts", post.slug+".md"),
			"---\ntitle: "+post.slug+"\ndate: 2026-06-14\n"+post.gate+"audio_file: ../assets/"+name+"\n---\nHello!\n")
	}
	if orphans, err := OrphanedGenerated(cfg); err != nil || len(orphans) != 0 {
		t.Errorf("doctor should keep attached audio: %v, %v", orphans, err)
	}
	for _, dryRun := range []bool{true, false} {
		lines, err := MigrateAudio(cfg, AudioMigrationOptions{DryRun: dryRun, RemoveWAV: true})
		if err != nil || len(lines) != len(names) {
			t.Fatalf("dry run %t: %v, %v", dryRun, lines, err)
		}
		for _, line := range lines {
			if !strings.Contains(line, "audio_file") {
				t.Errorf("expected a skipped attachment: %s", line)
			}
		}
		for _, name := range names {
			p := filepath.Join(cache, name)
			if fileExists(strings.TrimSuffix(p, ".wav")+".ogg") || read(t, p) != wav || read(t, p+".json") != migratedProvenance {
				t.Errorf("changed attached reading %s", name)
			}
		}
	}
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(out, "posts/live/index.html")), names[0]) ||
		!strings.Contains(read(t, filepath.Join(out, "feed.json")), names[0]) ||
		read(t, filepath.Join(out, "posts/assets", names[0])) != wav {
		t.Fatal("migration broke the published recording or feed enclosure")
	}
}

func TestMigrateAudioLegacyChecksSourcesBeforeWriting(t *testing.T) {
	speech, stem := migrationFixture(t)
	cfg := &config.Config{Root: t.TempDir()}
	cfg.Generation.Speech = speech
	dir := filepath.Join(cfg.Root, "content")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(dir, "post.md")
	mustWrite(t, page, "---\ntitle: [\n---\n")
	if _, err := MigrateAudioLegacy(cfg, false); err == nil || fileExists(stem+".ogg") || !fileExists(stem+".wav") {
		t.Fatal("migration proceeded despite invalid frontmatter")
	}
	mustWrite(t, page, "---\naudio_file: clip.wav\n---\n")
	if err := os.Symlink(stem+".wav", filepath.Join(dir, "clip.wav")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := MigrateAudioLegacy(cfg, false); err != nil || fileExists(stem+".ogg") || !fileExists(stem+".wav") {
		t.Fatalf("migration should preserve the symlink target: %v", err)
	}
}

func TestMigrateAudioLegacyProtectsDownloadsAndEmbeds(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	cache := filepath.Join(root, "content", "assets")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}}}
	cfg.Generation.Speech = core.SpeechGen{Provider: "minimax", Model: "m1", OutputDir: cache}
	download := generate.SpeechContentStem("download", "Hello", nil) + ".wav"
	embed := generate.SpeechContentStem("inline", "Hello", nil) + ".wav"
	remote := generate.SpeechContentStem("remote", "Hello", nil) + ".wav"
	for _, name := range []string{download, embed, remote} {
		mustWrite(t, filepath.Join(cache, name), string(migrationWAV()))
		mustWrite(t, filepath.Join(cache, name+".json"), migratedProvenance)
	}
	mustWrite(t, filepath.Join(root, "content", "post.md"), "---\ntitle: Post\ndate: 2026-06-01\naudio: false\n"+
		"attachments:\n  - path: assets/"+download+"\n    feed: true\n  - https://test.invalid/"+remote+"\n---\n"+
		"![Recording](assets/"+embed+")\n")
	orphans, err := OrphanedGenerated(cfg)
	if err != nil || !slices.Equal(orphans, []string{filepath.Join(cache, remote)}) {
		t.Fatalf("expected only the unreferenced local copy: %v, %v", orphans, err)
	}
	lines, err := MigrateAudio(cfg, AudioMigrationOptions{RemoveWAV: true})
	if err != nil || fileExists(filepath.Join(cache, remote)) {
		t.Fatalf("migration failed to convert the unreferenced copy: %v, %v", lines, err)
	}
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{download, embed} {
		if read(t, filepath.Join(cache, name+".json")) != migratedProvenance ||
			read(t, filepath.Join(out, "post", "assets", name)) != string(migrationWAV()) ||
			!strings.Contains(read(t, filepath.Join(out, "post/index.html")), name) {
			t.Errorf("migration broke %s", name)
		}
	}
	if !strings.Contains(read(t, filepath.Join(out, "feed.json")), download) {
		t.Fatal("missing download in feed")
	}
}

func TestOrphanedGeneratedKeepsEnvironmentReadings(t *testing.T) {
	cache := t.TempDir()
	cfg := &config.Config{
		Root:         t.TempDir(),
		Sites:        []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}},
		Environments: []config.Environment{{Name: "archive", SpeechProfile: "wav"}},
	}
	cfg.Generation.Speech = core.SpeechGen{
		Provider: "minimax", Model: "speech-2.8-hd", Voice: "v1", OutputDir: cache,
		Profiles: map[string]core.SpeechGen{"wav": {Output: "wav"}},
	}
	content := filepath.Join(cfg.Root, "content")
	if err := os.Mkdir(content, 0o755); err != nil {
		t.Fatal(err)
	}
	current := "Before." + generate.PauseToken(850) + "Title."
	prior := "Before." + generate.PauseToken(700) + "Title."
	legacy := generate.SpeechStem("minimax", "speech-2.8-hd", "v1", "legacy", current, nil)
	previous := generate.SpeechContentStem("previous", prior, nil)
	pinned := generate.SpeechContentStem("pinned", prior, nil)
	for _, slug := range []string{"legacy", "previous", "pinned"} {
		profile := ""
		if slug == "pinned" {
			profile = "speech_profile: default\n"
		}
		mustWrite(t, filepath.Join(content, slug+".md"), "---\ntitle: "+slug+"\ndate: 2026-06-01\n"+profile+"---\nBefore.\n\n## Title\n")
	}
	meta := strings.Replace(migratedProvenance, "m1", "speech-2.8-hd", 1)
	for _, stem := range []string{legacy, previous, pinned} {
		mustWrite(t, filepath.Join(cache, stem+".wav"), string(migrationWAV()))
		mustWrite(t, filepath.Join(cache, stem+".wav.json"), meta)
	}
	if _, err := MigrateAudioLegacy(cfg, false); err != nil {
		t.Fatal(err)
	}
	// The default build has current Ogg readings. Only the WAV environment
	// still needs the old timing and the renderer-specific WAV.
	for _, slug := range []string{"previous", "pinned"} {
		name := generate.SpeechContentStem(slug, current, nil) + ".ogg"
		mustWrite(t, filepath.Join(cache, name), read(t, filepath.Join(cache, previous+".ogg")))
	}
	if _, err := Run(cfg, Options{OutDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	orphans, err := OrphanedGenerated(cfg)
	if err != nil || !slices.Equal(orphans, []string{filepath.Join(cache, pinned+".ogg"), filepath.Join(cache, pinned+".wav")}) {
		t.Fatalf("expected only the overridden profile's obsolete clips: %v, %v", orphans, err)
	}
	if n, err := PruneGeneratedWithOptions(orphans, true); err != nil || n != 2 {
		t.Fatalf("pruned %d obsolete clips: %v", n, err)
	}
	if fileExists(filepath.Join(cache, generate.SpeechContentStem("legacy", current, nil)+".wav")) {
		t.Fatal("doctor adopted the legacy WAV during inspection")
	}
	out := t.TempDir()
	if _, err := Run(cfg, Options{OutDir: out, SpeechProfile: "wav"}); err != nil {
		t.Fatal(err)
	}
	feed := read(t, filepath.Join(out, "feed.json"))
	for _, name := range []string{generate.SpeechContentStem("legacy", current, nil) + ".wav", previous + ".wav"} {
		if !strings.Contains(feed, name) || read(t, filepath.Join(out, genOutDir, name)) != string(migrationWAV()) {
			t.Errorf("pruning broke offline delivery of %s", name)
		}
	}
}

func runMigrationCleanup(t *testing.T, speech core.SpeechGen, dryRun bool) []string {
	t.Helper()
	cfg := &config.Config{Root: t.TempDir()}
	cfg.Generation.Speech = speech
	lines, err := MigrateAudio(cfg, AudioMigrationOptions{DryRun: dryRun, RemoveWAV: true})
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestRemoveWAVRequiresVerifiedConversion(t *testing.T) {
	for _, tc := range []string{"new", "existing"} {
		t.Run(tc, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			if tc == "existing" {
				runMigration(t, speech, false)
			}
			if lines := runMigrationCleanup(t, speech, true); len(lines) != 1 || !strings.Contains(lines[0], "remove WAV") || !fileExists(stem+".wav") || fileExists(stem+".ogg") != (tc == "existing") {
				t.Fatalf("incorrect cleanup preview: %v", lines)
			}
			if lines := runMigrationCleanup(t, speech, false); len(lines) != 1 || !strings.Contains(lines[0], "removed WAV") || fileExists(stem+".wav") || fileExists(stem+".wav.json") {
				t.Fatalf("failed to remove verified source: %v", lines)
			}
			ogg := []byte(read(t, stem+".ogg"))
			if !matchesDerivedAudio([]byte(read(t, stem+".ogg.json")), migrationWAV(), ogg) || generate.ValidateSpeechAudio("ogg", ogg) != nil {
				t.Fatal("missing verified recording after cleanup")
			}
		})
	}
}

func TestRemoveWAVPreservesUnverifiedMasters(t *testing.T) {
	for _, tc := range []string{
		"changed WAV", "different voice", "stale encoder", "wrong WAV digest", "wrong Ogg digest",
		"linked cache", "linked Ogg", "linked metadata", "native", "damaged", "missing Ogg",
		"missing metadata", "legacy master",
	} {
		t.Run(tc, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			runMigration(t, speech, false)
			ogg, sidecar := stem+".ogg", stem+".ogg.json"
			meta := read(t, sidecar)
			switch tc {
			case "changed WAV":
				mustWrite(t, stem+".wav", string(wavBytes()))
			case "different voice":
				mustWrite(t, sidecar, strings.Replace(meta, `"v1"`, `"v2"`, 1))
			case "stale encoder":
				mustWrite(t, sidecar, strings.Replace(meta, opusEncoderVersion, "old", 1))
			case "wrong WAV digest":
				mustWrite(t, stem+".wav.json", strings.Replace(migratedProvenance, "{", `{"sha256":"bad",`, 1))
			case "wrong Ogg digest":
				mustWrite(t, sidecar, strings.Replace(meta, audioDigest([]byte(read(t, ogg))), "wrong", 1))
			case "linked cache":
				link := filepath.Join(t.TempDir(), "cache")
				if err := os.Symlink(speech.OutputDir, link); err != nil {
					t.Skip(err)
				}
				speech.OutputDir = link
			case "linked Ogg", "linked metadata":
				p := ogg
				if tc == "linked metadata" {
					p = sidecar
				}
				if err := os.Rename(p, p+".backup"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(p+".backup", p); err != nil {
					t.Skip(err)
				}
			case "native":
				mustWrite(t, sidecar, strings.Replace(meta, `"wav"`, `"ogg"`, 1))
			case "damaged":
				// A checksum alone cannot establish that the recording plays.
				mustWrite(t, ogg, "broken")
				bad, err := derivedAudioMetadata([]byte(migratedProvenance), migrationWAV(), []byte("broken"), nil)
				if err != nil {
					t.Fatal(err)
				}
				mustWrite(t, sidecar, string(bad))
			case "missing Ogg", "missing metadata":
				p := ogg
				if tc == "missing metadata" {
					p = sidecar
				}
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
			case "legacy master":
				mustWrite(t, sidecar, strings.Replace(meta, "{", `{"legacy_master":true,`, 1))
			}
			wav, original := read(t, stem+".wav"), read(t, stem+".wav.json")
			lines := runMigrationCleanup(t, speech, false)
			if read(t, stem+".wav") != wav || read(t, stem+".wav.json") != original {
				t.Fatalf("unexpected loss of master or metadata: %v", lines)
			}
		})
	}
}

func TestPruneKeepsLosslessMastersByDefault(t *testing.T) {
	speech, stem := migrationFixture(t)
	runMigration(t, speech, false)
	old := filepath.Join(speech.OutputDir, generate.SpeechStem("minimax", "m1", "v1", "Old", "Old text", nil)+".wav")
	author := filepath.Join(speech.OutputDir, "author.wav")
	damaged := filepath.Join(speech.OutputDir, generate.SpeechContentStem("damaged", "text", nil)+".wav")
	for _, p := range []string{old, author, damaged} {
		mustWrite(t, p, string(migrationWAV()))
		mustWrite(t, p+".json", migratedProvenance)
	}
	mustWrite(t, damaged, "broken")
	masters := []string{stem + ".wav", old, author, damaged}
	if err := PruneGenerated(append(masters, stem+".ogg")); err != nil {
		t.Fatal(err)
	}
	if fileExists(stem+".ogg") || fileExists(stem+".ogg.json") {
		t.Fatal("ordinary prune retained orphaned Ogg")
	}
	for _, p := range masters {
		if !fileExists(p) || !fileExists(p+".json") {
			t.Fatalf("ordinary prune removed %s", p)
		}
	}
	if n, err := PruneGeneratedWithOptions(masters, true); err != nil || n != 2 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	for i, p := range masters {
		if fileExists(p) != (i >= 2) || fileExists(p+".json") != (i >= 2) {
			t.Fatalf("unexpected removal status for %s", p)
		}
	}
}

func TestMigrationRequiresCompleteDuration(t *testing.T) {
	for _, tc := range []string{"short WAV data", "short Ogg"} {
		t.Run(tc, func(t *testing.T) {
			speech, stem := migrationFixture(t)
			original := migrationWAV()
			if tc == "short WAV data" {
				binary.LittleEndian.PutUint32(original[40:], 2)
				mustWrite(t, stem+".wav", string(original))
			} else {
				short, err := encodeOpus([]int16{1}, 16000)
				if err != nil {
					t.Fatal(err)
				}
				meta, err := derivedAudioMetadata([]byte(migratedProvenance), original, short, nil)
				if err != nil {
					t.Fatal(err)
				}
				mustWrite(t, stem+".ogg", string(short))
				mustWrite(t, stem+".ogg.json", string(meta))
			}
			for _, dryRun := range []bool{true, false} {
				lines := runMigrationCleanup(t, speech, dryRun)
				if len(lines) != 1 || !strings.Contains(lines[0], "skipped") || read(t, stem+".wav") != string(original) || read(t, stem+".wav.json") != migratedProvenance {
					t.Fatalf("cleanup did not preserve original: %v", lines)
				}
			}
		})
	}
}
