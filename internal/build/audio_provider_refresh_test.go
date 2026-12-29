package build

import (
	"bytes"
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

// Only the reply changes. Reopen the cache with an independent job to
// ensure the selected recording survives a restart and same-second refreshes.
func TestRefreshKeepsActualProviderFormat(t *testing.T) {
	opus, err := encodeOpus(make([]int16, 4800), 16000)
	if err != nil {
		t.Fatal(err)
	}
	for _, requested := range []string{"wav", "raw"} {
		lossless := generate.SpeechResult{Source: requested, Bytes: wavBytes(), SampleRate: 16000}
		if requested == "raw" {
			lossless.Bytes = lossless.Bytes[44:]
		}
		native := generate.SpeechResult{Source: "ogg", Bytes: opus}
		for _, order := range [][]generate.SpeechResult{{lossless, native, lossless, native}, {native, lossless, native, lossless}} {
			t.Run(requested+"/first-"+order[0].Source, func(t *testing.T) {
				ar, j := speechJob(t, requested, "ogg")
				now := time.Unix(100, 0)
				gen := &nativeSpeech{}
				withSpeechGen(j.rs, gen)
				for i, reply := range order {
					gen.result = reply
					j.force = i > 0
					refreshed := ar.produce(j, now)
					if refreshed.fatal != nil || len(refreshed.bytes) == 0 || gen.calls != i+1 {
						t.Fatalf("refresh %d: %v %v", i, refreshed.fatal, refreshed.logArgs)
					}
					if bytes.Equal(refreshed.bytes, opus) != (reply.Source == "ogg") {
						t.Fatalf("wrong source on refresh %d", i)
					}
					path := j.selectedCache
					ar.jobs = map[string]*audioJob{}
					_, _, _, name, ok := ar.registerTTS("clip", "<p>Hello</p>", "en", "", "", "", "")
					if !ok || name != j.outPath {
						t.Fatal("public URL changed")
					}
					j = ar.jobs[name]
					normal := ar.produce(j, now)
					if !bytes.Equal(normal.bytes, refreshed.bytes) || gen.calls != i+1 {
						t.Fatalf("republish lost %s at step %d, provider calls=%d", reply.Source, i, gen.calls)
					}
					if fallback, ok := j.cachedFallback(); !ok || !bytes.Equal(fallback.bytes, refreshed.bytes) {
						t.Fatal("offline fallback lost latest recording")
					}
					ar.inspectAudio = true
					ar.produce(j, now)
					ar.inspectAudio = false
					stem := strings.TrimSuffix(filepath.Base(path), ".ogg")
					if !slices.Contains(referencedStems(nil, ar), stem) {
						t.Errorf("prune misses the refreshed clip %s", stem)
					}
					if i > 0 && reply.Source == "ogg" && read(t, wavPath(j.cache)) != string(wavBytes()) {
						t.Fatal("lost WAV master")
					}
				}
			})
		}
	}
}

func TestUnexpectedOpusIsIndependentOfNativeProfile(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	strict := alternateReading(t, ar, core.SpeechGen{Source: "ogg", Output: "source"})
	generateClip := func(frames int) []byte {
		t.Helper()
		clip, err := encodeOpus(make([]int16, frames), 16000)
		if err != nil {
			t.Fatal(err)
		}
		return clip
	}
	intentional, unexpected := generateClip(500), generateClip(2400)
	withSpeechGen(strict.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: intentional}})
	now := time.Unix(1, 0)
	if got := ar.produce(strict, now); !bytes.Equal(got.bytes, intentional) {
		t.Fatal("strict setup failed")
	}
	gen := &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}}
	withSpeechGen(j.rs, gen)
	j.force = true
	if got := ar.produce(j, now); got.fatal != nil || len(got.bytes) == 0 {
		t.Fatal("WAV setup failed", got.fatal)
	}
	master := wavPath(j.selectedCache)
	gen.result = generate.SpeechResult{Source: "ogg", Bytes: unexpected}
	if got := ar.produce(j, now); !bytes.Equal(got.bytes, unexpected) {
		t.Fatal("unexpected reply rejected", got.fatal)
	}
	// A failed switch back to lossless must not invalidate the native reply.
	if err := os.Chmod(master+".json", 0444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(master+".json", 0644)
	gen.result = generate.SpeechResult{Source: "wav", Bytes: wavBytes()}
	if got := ar.produce(j, now); got.fatal == nil {
		t.Fatal("overwrote a read-only pair")
	}
	j.force = false
	ar.generateAI = false
	if got := ar.produce(strict, now); !bytes.Equal(got.bytes, intentional) {
		t.Fatal("strict recording overwritten")
	}
	ar.jobs = map[string]*audioJob{j.outPath: j}
	writes := map[string][]byte{}
	if err := ar.run(func(name string, b []byte) error { writes[name] = b; return nil }, now); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(writes[j.outPath], unexpected) {
		t.Fatal("failed refresh changed the active recording")
	}
	var public map[string]any
	if json.Unmarshal(writes[j.outPath+".json"], &public) != nil || public["sha256"] != audioDigest(unexpected) {
		t.Fatal("incorrect public sidecar")
	}
	for key := range public {
		if key != "sha256" && key != "peaks" {
			t.Fatal("private field published", key)
		}
	}
}

func TestUnexpectedOpusContentReuse(t *testing.T) {
	t.Run("initial Opus", func(t *testing.T) { checkOpusContentReuse(t, false) })
	t.Run("Opus after WAV", func(t *testing.T) { checkOpusContentReuse(t, true) })
}

func checkOpusContentReuse(t *testing.T, initialWAV bool) {
	t.Helper()
	ar, first := speechJob(t, "wav", "ogg")
	clip, err := encodeOpus(make([]int16, 1200), 16000)
	if err != nil {
		t.Fatal(err)
	}
	gen := &nativeSpeech{}
	withSpeechGen(first.rs, gen)
	now := time.Unix(1, 0)
	if initialWAV {
		gen.result = generate.SpeechResult{Source: "wav", Bytes: wavBytes()}
		if got := ar.produce(first, now); got.fatal != nil || len(got.bytes) == 0 {
			t.Fatal("WAV setup failed", got.fatal)
		}
		first.force = true
	}
	gen.result = generate.SpeechResult{Source: "ogg", Bytes: clip}
	if got := ar.produce(first, now); !bytes.Equal(got.bytes, clip) {
		t.Fatal("setup failed", got.fatal)
	}
	first.force = false
	original := first.selectedCache
	other := alternateReading(t, ar, core.SpeechGen{Voice: "second", Reuse: "content"})
	ar.generateAI = false
	if got := ar.produce(other, now); !bytes.Equal(got.bytes, clip) {
		t.Fatal("voice change lost the only cached recording")
	}
	ar.inspectAudio = true
	ar.produce(other, now)
	ar.inspectAudio = false
	if !slices.Contains(referencedStems(nil, ar), strings.TrimSuffix(filepath.Base(original), ".ogg")) {
		t.Fatal("prune would remove a reused recording")
	}
	other.rs.reuseContent = false
	if got := ar.produce(other, now); got.bytes != nil {
		t.Fatal("exact reuse crossed voices")
	}
	other.rs.reuseContent = true
	other.force = true
	ar.generateAI = true
	replacement, err := encodeOpus(make([]int16, 2400), 16000)
	if err != nil {
		t.Fatal(err)
	}
	withSpeechGen(other.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: replacement}})
	if got := ar.produce(other, now); !bytes.Equal(got.bytes, replacement) {
		t.Fatal("refresh failed", got.fatal)
	}
	other.force = false
	ar.generateAI = false
	for job, want := range map[*audioJob][]byte{first: clip, other: replacement} {
		if got := ar.produce(job, now); !bytes.Equal(got.bytes, want) {
			t.Fatal("voice collision changed a recording")
		}
	}
}

func TestDamagedOpusResponseFallsBackToMaster(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	gen := &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}}
	withSpeechGen(j.rs, gen)
	now := time.Unix(1, 0)
	first := ar.produce(j, now)
	clip, err := encodeOpus(make([]int16, 2000), 16000)
	if err != nil {
		t.Fatal(err)
	}
	j.force = true
	gen.result = generate.SpeechResult{Source: "ogg", Bytes: clip}
	if got := ar.produce(j, now); !bytes.Equal(got.bytes, clip) {
		t.Fatal("setup failed", got.fatal)
	}
	mustWrite(t, j.selectedCache, string(first.bytes))
	j.force = false
	ar.generateAI = false
	edited := encodeWAV(make([]int16, 3100), 16000)
	mustWrite(t, wavPath(j.cache), string(edited))
	if got := ar.produce(j, now); len(decodeOpus(got.bytes)) != 9300 || gen.calls != 2 {
		t.Fatal("corrupt response hid the edited master")
	}
}
