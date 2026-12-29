package build

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/retry"
)

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSidecarRenderMatches(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.wav")
	mustWrite(t, p, "x")
	mustWrite(t, p+".json", `{"provider":"minimax","model":"m1","voice":"v1"}`)
	if !sidecarRenderMatches(p, "minimax", "m1", "v1") {
		t.Error("exact render should match")
	}
	if sidecarRenderMatches(p, "elevenlabs", "m1", "v1") {
		t.Error("provider change should not match")
	}
	if sidecarRenderMatches(p, "minimax", "m1", "v2") {
		t.Error("voice change should not match")
	}
	// Missing sidecar, and a legacy sidecar without a provider, both reuse (no churn).
	if !sidecarRenderMatches(filepath.Join(dir, "absent.wav"), "x", "y", "z") {
		t.Error("missing sidecar should reuse")
	}
	mustWrite(t, p+".json", `{"voice":"v1","model":"m1"}`)
	if !sidecarRenderMatches(p, "minimax", "m1", "v1") {
		t.Error("pre-provider sidecar should reuse")
	}
}

func TestProduceReusePolicy(t *testing.T) {
	// reuse:exact (default) — a recorded renderer change re-renders the content file.
	ar, j := newTTSResolver(t, true)
	j.rs.provider = "minimax"
	mustWrite(t, j.cache, "OLD")
	mustWrite(t, j.cache+".json", `{"provider":"minimax","model":"m1","voice":"OTHER"}`)
	fake := &fakeSpeech{audio: []byte("\x01\x02\x03\x04")}
	withSpeechGen(j.rs, fake)
	out := ar.produce(j, time.Unix(0, 0))
	if fake.calls != 1 {
		t.Errorf("exact + renderer change: want re-render, calls=%d", fake.calls)
	}
	if len(out.bytes) < 4 || string(out.bytes[:4]) != "RIFF" {
		t.Error("want a fresh WAV")
	}

	// reuse:content — reuse regardless of the recorded renderer.
	ar2, j2 := newTTSResolver(t, true)
	j2.rs.reuseContent = true
	mustWrite(t, j2.cache, string(wavBytes()))
	mustWrite(t, j2.cache+".json", `{"provider":"x","model":"y","voice":"z"}`)
	fake2 := &fakeSpeech{audio: []byte("x")}
	withSpeechGen(j2.rs, fake2)
	out2 := ar2.produce(j2, time.Unix(0, 0))
	if fake2.calls != 0 {
		t.Errorf("content: want reuse, calls=%d", fake2.calls)
	}
	if string(out2.bytes) != string(wavBytes()) {
		t.Errorf("want cached bytes, got %q", out2.bytes)
	}
}

func TestProduceMigration(t *testing.T) {
	ar, j := newTTSResolver(t, true)
	j.rs.provider = "minimax"
	j.legacy = filepath.Join(j.rs.cacheDir, "legacy.wav") // pre-content-naming clip
	mustWrite(t, j.legacy, string(wavBytes()))
	fake := &fakeSpeech{audio: []byte("x")}
	withSpeechGen(j.rs, fake)
	out := ar.produce(j, time.Unix(0, 0))
	if fake.calls != 0 {
		t.Errorf("migration: want adopt without re-render, calls=%d", fake.calls)
	}
	if string(out.bytes) != string(wavBytes()) {
		t.Errorf("want legacy bytes, got %q", out.bytes)
	}
	if !fileExists(j.cache) {
		t.Error("adopted clip should be written under the content name")
	}
	if !sidecarRenderMatches(j.cache, "minimax", j.req.Model, j.req.Voice) {
		t.Error("adopted clip's sidecar should record the current renderer")
	}
}

func TestSpeechContentStem_Identity(t *testing.T) {
	a := generate.SpeechContentStem("post", "hello", nil)
	if a != generate.SpeechContentStem("post", "hello", nil) {
		t.Error("same text+label must be stable")
	}
	if a == generate.SpeechContentStem("post", "different", nil) {
		t.Error("different text must change the content stem")
	}
}

type throttledSpeech struct{}

func (throttledSpeech) Generate(context.Context, generate.SpeechRequest) (generate.SpeechResult, error) {
	return generate.SpeechResult{}, retry.RateLimited(0, errors.New("limited"))
}

func TestThrottledSpeechKeepsUntimedReading(t *testing.T) {
	ar, j := newTTSResolver(t, true)
	j.untimedCache = filepath.Join(j.rs.cacheDir, "untimed.wav")
	mustWrite(t, j.untimedCache, string(wavBytes()))
	withSpeechGen(j.rs, throttledSpeech{})
	out := ar.produce(j, time.Now())
	if string(out.bytes) != string(wavBytes()) || j.publishedPath != genOutDir+"/untimed.wav" || j.size != int64(len(wavBytes())) || fileExists(j.cache) {
		t.Fatalf("fallback: %+v, job: %+v", out, j)
	}
	ar.jobs = map[string]*audioJob{j.outPath: j}
	if !slices.Contains(referencedStems(nil, ar), "untimed") {
		t.Fatal("doctor would prune the fallback recording")
	}
	mustWrite(t, j.untimedCache+".json", `{"provider":"other"}`)
	if out := ar.produce(j, time.Now()); out.bytes != nil {
		t.Fatal("used incompatible recording under exact reuse")
	}
}

func TestCachedStreamingWAV(t *testing.T) {
	ar, j := speechJob(t, "wav", "wav")
	ar.generateAI = false
	stream := wavBytes()
	binary.LittleEndian.PutUint32(stream[4:], 0xffffffff)
	binary.LittleEndian.PutUint32(stream[40:], 0xffffffff)
	mustWrite(t, j.cache, string(stream))
	out := ar.produce(j, time.Now())
	if string(out.bytes) != string(wavBytes()) || read(t, j.cache) != string(stream) {
		t.Fatal("expected finalised WAV lengths in published audio without rewriting the original")
	}
}

func TestRefreshPreservesNativePairOnSidecarFailure(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	native, err := encodeOpus(make([]int16, 4000), 16000)
	if err != nil {
		t.Fatal(err)
	}
	const meta = `{"source":"ogg","provider":"command","model":"local","voice":""}`
	mustWrite(t, j.cache, string(native))
	mustWrite(t, j.cache+".json", meta)
	if err := os.Chmod(j.cache+".json", 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(j.cache+".json", 0o644)
	j.force = true
	withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}})
	if got := ar.produce(j, time.Now()); got.fatal == nil {
		t.Fatal("replaced a read-only sidecar")
	}
	if read(t, j.cache) != string(native) || read(t, j.cache+".json") != meta {
		t.Fatal("failed refresh changed the original cache pair")
	}
	ar.generateAI, j.force = false, false
	j.rs.settings.Source, j.rs.settings.Output = "ogg", "source"
	if got := ar.produce(j, time.Now()); string(got.bytes) != string(native) {
		t.Fatal("strict native playback lost the original recording")
	}
	// A failed attempt must release the staging directory for a later retry.
	if err := os.Chmod(j.cache+".json", 0o600); err != nil {
		t.Fatal(err)
	}
	ar.generateAI, j.force = true, true
	j.rs.settings.Source, j.rs.settings.Output = "wav", "ogg"
	if got := ar.produce(j, time.Now()); got.fatal != nil || len(decodeOpus(got.bytes)) == 0 ||
		string(got.bytes) == string(native) || string(got.bytes) != read(t, j.cache) || read(t, j.cache+".json") == meta {
		t.Fatalf("refresh retry did not replace both files: %v", got.fatal)
	}
	ar.generateAI, j.force = false, false
	j.rs.settings.Source, j.rs.settings.Output = "ogg", "source"
	if got := ar.produce(j, time.Now()); got.bytes != nil {
		t.Fatal("native-only playback mistook the new transcode for a provider recording")
	}
}

func TestFailedRefreshUsesMigratedLegacyOgg(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	mustWrite(t, j.legacy, string(wavBytes()))
	mustWrite(t, j.legacy+".json", `{"provider":"command","model":"local","voice":""}`)
	runMigration(t, ar.speechGen, false)
	original := read(t, j.legacyOgg)
	j.force = true
	withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: []byte("broken")}})
	got := ar.produce(j, time.Now())
	if string(got.bytes) != original || filepath.Base(j.publishedPath) != filepath.Base(j.legacyOgg) ||
		j.size != int64(len(original)) || len(j.peaks) == 0 || fileExists(j.cache) {
		t.Fatalf("expected a temporary fallback to the migrated recording: %v", got.logArgs)
	}
	j.rs.settings.Source, j.rs.settings.Output = "ogg", "source"
	if got := ar.produce(j, time.Now()); len(got.bytes) != 0 {
		t.Fatal("native-only refresh used transcoded audio")
	}
	j.rs.settings.Source, j.rs.settings.Output = "wav", "ogg"
	j.req.Voice = "other"
	if got := ar.produce(j, time.Now()); len(got.bytes) != 0 {
		t.Fatal("exact reuse ignored the recorded voice")
	}
}
