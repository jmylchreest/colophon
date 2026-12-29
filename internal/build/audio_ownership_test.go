package build

import (
	"bytes"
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

func sharedReadingSite(t *testing.T) (*config.Config, string, string, string) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "content"), 0755); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}}}
	cfg.Generation.Speech = core.SpeechGen{Provider: "command", Model: "local", Voice: "one", OutputDir: cache, Reuse: "content", Output: "ogg"}
	mustWrite(t, filepath.Join(root, "content/clip.md"), "---\ntitle: Clip\naudio: true\n---\nHello\n")
	legacy := filepath.Join(cache, generate.SpeechStem("command", "local", "one", "clip", "Hello", nil)+".wav")
	ogg := filepath.Join(cache, generate.SpeechContentStem("clip", "Hello", nil)+".ogg")
	return cfg, legacy, ogg, t.TempDir()
}

const legacyRendererMeta = `{"provider":"command","voice":"one","model":"local"}`

func TestContentReuseKeepsOriginalMaster(t *testing.T) {
	cfg, legacy, ogg, out := sharedReadingSite(t)
	mustWrite(t, legacy, string(wavBytes()))
	mustWrite(t, legacy+".json", legacyRendererMeta)
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	old := read(t, ogg)
	if !strings.Contains(read(t, ogg+".json"), "legacy_master") {
		t.Fatal("setup failed")
	}
	cfg.Generation.Speech.Voice = "two"
	orphans, err := OrphanedGenerated(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(orphans, legacy) {
		t.Errorf("live legacy master offered for deletion: %v", orphans)
	}
	changed := encodeWAV(make([]int16, 1900), 16000)
	mustWrite(t, legacy, string(changed))
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, genOutDir, filepath.Base(ogg))) == old {
		t.Error("stale reading after editing the actual master")
	}
	if n, err := PruneGeneratedWithOptions(orphans, true); err != nil {
		t.Fatal(err)
	} else if n != 0 {
		t.Errorf("deleted the actual WAV master: count=%d", n)
	}
}

func TestPruneKeepsPlayableFallback(t *testing.T) {
	cfg, legacy, ogg, out := sharedReadingSite(t)
	cfg.Generation.Speech.Reuse = "exact"
	mustWrite(t, wavPath(ogg), string(stereoReading(false)))
	mustWrite(t, wavPath(ogg)+".json", legacyRendererMeta)
	oldOgg := strings.TrimSuffix(legacy, ".wav") + ".ogg"
	audio, err := encodeOpus(make([]int16, 3000), 16000)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, oldOgg, string(audio))
	mustWrite(t, oldOgg+".json", legacyRendererMeta)
	mustWrite(t, ogg, string(audio))
	mustWrite(t, ogg+".json", strings.Replace(legacyRendererMeta, "one", "two", 1))
	if _, err = Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, genOutDir, filepath.Base(ogg))) != string(audio) {
		t.Fatal("setup failed")
	}
	orphans, err := OrphanedGenerated(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(orphans, oldOgg) {
		t.Errorf("playable Ogg reported as orphan: %v", orphans)
	}
	if err := PruneGenerated(orphans); err != nil {
		t.Fatal(err)
	}
	if _, err = Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(out, genOutDir, filepath.Base(ogg))) {
		t.Errorf("doctor removed the Ogg used by the real build. Orphans %v", orphans)
	}
}

func TestWaveformBackfillKeepsUnknownOwnership(t *testing.T) {
	cfg, _, ogg, out := sharedReadingSite(t)
	wav := wavPath(ogg)
	mustWrite(t, wav, string(wavBytes()))
	cfg.Generation.Speech.Output = "wav"
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if meta, ok := readAudioMetadata(wav); !ok || meta.Provider != "" || meta.Model != "" || meta.SHA256 != audioDigest(wavBytes()) {
		t.Fatal("backfill claimed ownership of an author recording")
	}
	cfg.Generation.Speech.Output = "ogg"
	lines, err := MigrateAudio(cfg, AudioMigrationOptions{RemoveWAV: true})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := PruneGeneratedWithOptions([]string{wav}, true); err != nil || n != 0 || !fileExists(wav) {
		t.Fatalf("cleanup removed an unowned WAV: %v %v", lines, err)
	}
}

func TestDamagedRecordingHasSynthesisPriority(t *testing.T) {
	dir := t.TempDir()
	ar := newAudioResolver(core.SpeechGen{Provider: "minimax", OutputDir: dir, Concurrency: 1}, "", dir, "/", "", nil, true, false, func(string, string, string) string { return "" }, "en", nil, true, nil)
	gr := newGenResolver(core.ImageGen{Provider: "minimax", OutputDir: dir, Concurrency: 1}, "", dir, "", false, nil)
	var calls []string
	withSpeechGen(ar.resolved(""), orderedSpeech{&calls})
	var docs []sourceDoc
	for _, name := range []string{"released", "draft"} {
		c := doc(name, name == "draft", nil)
		c.Body = name
		docs = append(docs, sourceDoc{doc: c})
	}
	ogg := filepath.Join(dir, generate.SpeechContentStem("posts/released", "released", nil)+".ogg")
	mustWrite(t, ogg, "OggS")
	schedule := mediaSchedule{published: map[string]bool{}, write: func(string, []byte) error { return nil }}
	_, _, _, err := buildPages(docs, true, time.Now(), "/", "", core.SlidesConfig{}, nil, "en", nil, gr, ar, true, nil, &schedule)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"speech released", "speech draft"}) {
		t.Errorf("ran synthesis for draft before release with unusable cached Ogg: %v", calls)
	}
}

// Register a second environment with the same post, transcript and local cache.
func alternateReading(t *testing.T, ar *audioResolver, profile core.SpeechGen) *audioJob {
	t.Helper()
	ar.speechGen.Profiles = map[string]core.SpeechGen{"preview": profile}
	ar.jobs = map[string]*audioJob{}
	_, _, _, out, ok := ar.registerTTS("clip", "<p>Hello</p>", "en", "", "", "", "preview")
	if !ok {
		t.Fatal("registering alternate reading")
	}
	return ar.jobs[out]
}

func TestSharedReadingProfiles(t *testing.T) {
	native, err := encodeOpus(make([]int16, 2100), 16000)
	if err != nil {
		t.Fatal(err)
	}
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)
	secondMP3 := bytes.Clone(mp3)
	secondMP3[len(mp3)-1] = 1
	for _, tc := range []struct {
		name, source, output string
		original             []byte
		preview              core.SpeechGen
		replacement          []byte
	}{
		{"WAV delivery and Opus master", "wav", "ogg", wavBytes(), core.SpeechGen{Source: "wav", Output: "wav", Voice: "two"}, encodeWAV(make([]int16, 700), 16000)},
		{"forced content refresh", "wav", "ogg", wavBytes(), core.SpeechGen{Source: "wav", Output: "ogg", Voice: "two", Reuse: "content"}, encodeWAV(make([]int16, 1100), 16000)},
		{"native and derived", "ogg", "source", native, core.SpeechGen{Source: "wav", Output: "ogg", Voice: "two"}, wavBytes()},
		{"native and derived same voice", "ogg", "source", native, core.SpeechGen{Source: "wav", Output: "ogg"}, wavBytes()},
		{"derived and native same voice", "wav", "ogg", wavBytes(), core.SpeechGen{Source: "ogg", Output: "source"}, native},
		{"different MP3 voices", "mp3", "source", mp3, core.SpeechGen{Source: "mp3", Output: "source", Voice: "two"}, secondMP3},
		{"different native voices", "ogg", "source", native, core.SpeechGen{Source: "ogg", Output: "source", Voice: "two"}, native},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, original := speechJob(t, tc.source, tc.output)
			withSpeechGen(original.rs, &nativeSpeech{result: generate.SpeechResult{Source: tc.source, Bytes: tc.original}})
			first := ar.produce(original, time.Now())
			if first.fatal != nil || len(first.bytes) == 0 {
				t.Fatalf("original: %v %v", first.fatal, first.logArgs)
			}
			before := map[string]string{}
			for _, p := range []string{original.cache, original.cache + ".json", wavPath(original.cache), wavPath(original.cache) + ".json"} {
				if fileExists(p) {
					before[p] = read(t, p)
				}
			}
			preview := alternateReading(t, ar, tc.preview)
			preview.force = true
			withSpeechGen(preview.rs, &nativeSpeech{result: generate.SpeechResult{Source: tc.preview.Source, Bytes: tc.replacement}})
			second := ar.produce(preview, time.Now())
			if second.fatal != nil || len(second.bytes) == 0 || read(t, preview.rendererOutput()) != string(second.bytes) {
				t.Fatalf("preview: %v %v", second.fatal, second.logArgs)
			}
			for p, data := range before {
				if read(t, p) != data {
					t.Errorf("preview changed %s", p)
				}
			}
			ar.generateAI, preview.force = false, false
			for job, want := range map[*audioJob][]byte{original: first.bytes, preview: second.bytes} {
				if got := ar.produce(job, time.Now()); !bytes.Equal(got.bytes, want) || job.publishedPath != "" {
					t.Errorf("offline playback selected wrong clip or URL: %s %v", job.publishedPath, got.logArgs)
				}
			}
			stem := strings.TrimSuffix(filepath.Base(preview.legacy), ".wav")
			if !slices.Contains(referencedStems(nil, ar), stem) {
				t.Fatalf("pruning would delete refreshed preview %s", stem)
			}
		})
	}
}

func TestUnsafeMetadataNeverUsed(t *testing.T) {
	for _, tc := range []struct{ source, output string }{{"ogg", "source"}, {"wav", "wav"}, {"wav", "ogg"}} {
		t.Run(tc.source+"-"+tc.output, func(t *testing.T) {
			ar, j := speechJob(t, tc.source, tc.output)
			ar.generateAI = false
			data := wavBytes()
			if tc.output != "wav" {
				var err error
				data, err = encodeOpus(pcmToSamples(data[44:]), 16000)
				if err != nil {
					t.Fatal(err)
				}
			}
			mustWrite(t, j.cache, string(data))
			target := filepath.Join(t.TempDir(), "external.json")
			const saved = `{"provider":"command","model":"local","voice":"","source":"ogg"}`
			mustWrite(t, target, saved)
			if err := os.Symlink(target, j.cache+".json"); err != nil {
				t.Skip(err)
			}
			for _, reuse := range []bool{false, true} {
				j.rs.reuseContent = reuse
				if got := ar.produce(j, time.Now()); got.bytes != nil || read(t, target) != saved {
					t.Fatal("followed a linked sidecar")
				}
				j.backfillPeaks(nil, []byte("{}"))
				if _, err := os.Readlink(j.cache + ".json"); err != nil || read(t, target) != saved {
					t.Fatal("changed linked metadata")
				}
			}
		})
	}
}

func TestSameVoiceRebuildPrefersEditedMaster(t *testing.T) {
	for _, pcmFirst := range []bool{false, true} {
		ar, pcm := speechJob(t, "wav", "ogg")
		native := alternateReading(t, ar, core.SpeechGen{Source: "ogg", Output: "source"})
		clip, err := encodeOpus(make([]int16, 3200), 16000)
		if err != nil {
			t.Fatal(err)
		}
		withSpeechGen(native.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: clip}})
		withSpeechGen(pcm.rs, &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}})
		jobs := []*audioJob{native, pcm}
		master := pcm.legacy
		if pcmFirst {
			slices.Reverse(jobs)
			master = wavPath(pcm.cache)
		}
		for _, j := range jobs {
			j.force = true
			if out := ar.produce(j, time.Now()); out.fatal != nil || len(out.bytes) == 0 {
				t.Fatalf("failed to prepare profile: %v", out.fatal)
			}
			j.force = false
		}
		ar.generateAI = false
		updated := encodeWAV(make([]int16, 1900), 16000)
		mustWrite(t, master, string(updated))
		got := ar.produce(pcm, time.Now())
		if len(decodeOpus(got.bytes)) != 5700 {
			t.Fatalf("PCM first %v, edited WAV lost to alternate cache: %v", pcmFirst, got.logArgs)
		}
		if out := ar.produce(native, time.Now()); !bytes.Equal(out.bytes, clip) {
			t.Fatal("re-encoding erased native clip")
		}
	}
}

func TestFailedRefreshKeepsMasterPrivate(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	name := wavPath(j.cache)
	mustWrite(t, name, string(wavBytes()))
	j.force = true
	withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: []byte("broken")}})
	writes := map[string][]byte{}
	if err := ar.run(func(name string, b []byte) error { writes[name] = b; return nil }, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 2 || len(decodeOpus(writes[j.outPath])) == 0 || len(writes[j.outPath+".json"]) == 0 || read(t, name) != string(wavBytes()) {
		t.Fatal("a provider failure should publish only Ogg and public metadata")
	}
}

func TestEarlierTimingKeepsOriginalMaster(t *testing.T) {
	cfg, _, _, out := sharedReadingSite(t)
	cache := cfg.Generation.Speech.OutputDir
	cfg.Generation.Speech.Provider = "minimax"
	cfg.Generation.Speech.Model = "speech-2.8-hd"
	cfg.Generation.Speech.Voice = "two"
	mustWrite(t, filepath.Join(cfg.Root, "content/clip.md"), "---\ntitle: Clip\naudio: true\n---\nBefore.\n\n## Title\n")
	text := "Before." + generate.PauseToken(700) + "Title."
	src := filepath.Join(cache, generate.SpeechStem("minimax", "speech-2.8-hd", "one", "clip", text, nil)+".wav")
	name := generate.SpeechContentStem("clip", text, nil) + ".ogg"
	wav := wavBytes()
	meta := strings.Replace(strings.Replace(migratedProvenance, "m1", "speech-2.8-hd", 1), "v1", "one", 1)
	mustWrite(t, src, string(wav))
	mustWrite(t, src+".json", meta)
	clip, err := encodeOpus(pcmToSamples(wav[44:]), 16000)
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := derivedAudioMetadata([]byte(meta), wav, clip, nil)
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err = markLegacyMaster(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(cache, name), string(clip))
	mustWrite(t, filepath.Join(cache, name)+".json", string(sidecar))
	if orphans, err := OrphanedGenerated(cfg); err != nil || len(orphans) != 0 {
		t.Fatalf("earlier timing lost a live file: %v %v", orphans, err)
	}
	mustWrite(t, src, string(encodeWAV(make([]int16, 1900), 16000)))
	if _, err := Run(cfg, Options{OutDir: out}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, genOutDir, name)); len(decodeOpus([]byte(got))) != 5700 {
		t.Fatal("timing fallback reused an outdated reading")
	}
}

// A v0.0.53 master may occupy the content name while the second voice
// needs both its provider's original Opus and a local conversion.
func TestSharedCacheKeepsThreeReadings(t *testing.T) {
	opus, err := encodeOpus(make([]int16, 2100), 16000)
	if err != nil {
		t.Fatal(err)
	}
	for _, first := range []string{"native", "derived"} {
		t.Run(first+" first", func(t *testing.T) {
			cfg, _, original, out := sharedReadingSite(t)
			s := &cfg.Generation.Speech
			s.Reuse = "exact"
			s.Profiles = map[string]core.SpeechGen{
				"native":  {Voice: "two", Source: "ogg", Output: "source"},
				"derived": {Voice: "two", Source: "wav", Output: "ogg"},
			}
			cfg.Environments = []config.Environment{{Name: "prod", SpeechProfile: "native"}, {Name: "preview", SpeechProfile: "derived"}}
			mustWrite(t, wavPath(original), string(wavBytes()))
			mustWrite(t, wavPath(original)+".json", legacyRendererMeta)
			if _, err := Run(cfg, Options{OutDir: out}); err != nil {
				t.Fatal(err)
			}
			before := read(t, original)
			gen := map[string]*nativeSpeech{
				"native":  {result: generate.SpeechResult{Source: "ogg", Bytes: opus}},
				"derived": {result: generate.SpeechResult{Source: "wav", Bytes: encodeWAV(make([]int16, 1200), 16000)}},
			}
			order := []string{"derived", "native"}
			if first == "native" {
				slices.Reverse(order)
			}
			want := map[string][]byte{}
			var master string
			for i, profile := range order {
				ar := newAudioResolver(*s, profile, cfg.Root, "/", "", nil, true, i == 1 && profile == "derived", func(string, string, string) string { return "" }, "en", nil, true, nil)
				withSpeechGen(ar.resolved(""), gen[profile])
				_, _, _, name, ok := ar.registerTTS("clip", "<p>Hello</p>", "en", "", "", "", "")
				if !ok || filepath.Base(name) != filepath.Base(original) {
					t.Fatalf("unexpected public name %q", name)
				}
				j := ar.jobs[name]
				got := ar.produce(j, time.Now())
				if got.fatal != nil || len(got.bytes) == 0 || gen[profile].calls != 1 {
					t.Fatalf("%s: %v %v", profile, got.fatal, got.logArgs)
				}
				if profile == "derived" {
					master = wavPath(j.selectedCache)
				}
				want[profile] = got.bytes
			}
			if !bytes.Equal(want["native"], opus) || bytes.Equal(want["derived"], opus) || read(t, master) != string(gen["derived"].result.Bytes) {
				t.Fatal("expected independent native, derived and master recordings")
			}
			check := func() {
				t.Helper()
				for profile, data := range want {
					if _, err := Run(cfg, Options{OutDir: out, SpeechProfile: profile}); err != nil {
						t.Fatal(err)
					}
					if read(t, filepath.Join(out, genOutDir, filepath.Base(original))) != string(data) {
						t.Fatalf("wrong recording for %s", profile)
					}
				}
				if read(t, original) != before || read(t, wavPath(original)) != string(wavBytes()) {
					t.Fatal("changed the first voice")
				}
				if orphans, err := OrphanedGenerated(cfg); err != nil || len(orphans) > 0 {
					t.Fatalf("pruning would remove active audio: %v %v", orphans, err)
				}
			}
			check()
			edited := encodeWAV(make([]int16, 1800), 16000)
			mustWrite(t, master, string(edited))
			if _, err := Run(cfg, Options{OutDir: out, SpeechProfile: "derived"}); err != nil {
				t.Fatal(err)
			}
			encoded := strings.TrimSuffix(master, ".wav") + ".ogg"
			want["derived"] = []byte(read(t, encoded))
			if !matchesDerivedAudio([]byte(read(t, encoded+".json")), edited, want["derived"]) {
				t.Fatal("edited master did not refresh the matching Ogg")
			}
			check()
		})
	}
}

func TestRefreshAfterPruneReplacesSurvivingMaster(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	// The Ogg was pruned while this profile was inactive. Its master
	// survived, and both shared names have since become available.
	master := wavPath(j.derivedOgg)
	mustWrite(t, master, string(wavBytes()))
	mustWrite(t, master+".json", `{"provider":"command","model":"local","voice":"","source":"wav"}`)
	replacement := encodeWAV(make([]int16, 2200), 16000)
	gen := &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: replacement}}
	withSpeechGen(j.rs, gen)
	j.force = true
	first := ar.produce(j, time.Now())
	j.force = false
	next := ar.produce(j, time.Now())
	if first.fatal != nil || len(first.bytes) == 0 || !bytes.Equal(first.bytes, next.bytes) || gen.calls != 1 || read(t, master) != string(replacement) {
		t.Fatalf("refresh lost after pruning: %v %v", first.fatal, next.logArgs)
	}
}

func TestSpeechCacheConflictBeforeSynthesis(t *testing.T) {
	ar, j := speechJob(t, "ogg", "source")
	for _, p := range []string{j.cache, j.legacyOgg, j.nativeOgg} {
		mustWrite(t, p, "unowned")
	}
	gen := &nativeSpeech{}
	withSpeechGen(j.rs, gen)
	if got := ar.produce(j, time.Now()); got.fatal == nil || gen.calls != 0 {
		t.Fatalf("expected conflict before synthesis, got %v and %d calls", got.fatal, gen.calls)
	}
}
