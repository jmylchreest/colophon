package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

type nativeSpeech struct {
	result generate.SpeechResult
	calls  int
}

func (g *nativeSpeech) Generate(context.Context, generate.SpeechRequest) (generate.SpeechResult, error) {
	g.calls++
	return g.result, nil
}

func wavBytes() []byte {
	samples := make([]int16, 300)
	for i := range samples {
		samples[i] = int16(1000 * (i % 2))
	}
	return encodeWAV(samples, 16000)
}

func speechJob(t *testing.T, source, output string) (*audioResolver, *audioJob) {
	t.Helper()
	dir := t.TempDir()
	ar := newAudioResolver(core.SpeechGen{Provider: "command", Model: "local", OutputDir: dir, Source: source, Output: output}, "", dir, "/", "https://example.org", nil, true, false, func(string, string, string) string { return "" }, "en", nil, true, nil)
	_, _, _, out, ok := ar.registerTTS("clip", "<p>Hello</p>", "en", "", "", "", "")
	if !ok {
		t.Fatal("could not register reading")
	}
	return ar, ar.jobs[out]
}

func TestProviderDelivery(t *testing.T) {
	wav := wavBytes()
	ogg, err := encodeOpus(pcmToSamples(wav[44:]), 16000)
	if err != nil {
		t.Fatal(err)
	}
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)
	for _, tc := range []struct {
		name, source, output, actual, ext, mime string
		data                                    []byte
		passthrough                             bool
	}{
		{"default", "", "", "wav", ".ogg", "audio/ogg", wav, false},
		{"native Opus", "ogg", "", "ogg", ".ogg", "audio/ogg", ogg, true},
		{"unexpected Opus", "wav", "ogg", "ogg", ".ogg", "audio/ogg", ogg, true},
		{"Opus source", "opus", "source", "ogg", ".ogg", "audio/ogg", ogg, true},
		{"MP3", "mp3", "", "mp3", ".mp3", "audio/mpeg", mp3, true},
		{"WAV", "wav", "wav", "wav", ".wav", "audio/wav", wav, true},
		{"WAV source", "wav", "source", "wav", ".wav", "audio/wav", wav, true},
		{"PCM to WAV", "raw", "wav", "raw", ".wav", "audio/wav", wav[44:], false},
		{"PCM to Opus", "raw", "ogg", "raw", ".ogg", "audio/ogg", wav[44:], false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, j := speechJob(t, tc.source, tc.output)
			gen := &nativeSpeech{result: generate.SpeechResult{Source: tc.actual, MIME: generate.SourceMIME(tc.actual), Bytes: tc.data, SampleRate: 16000}}
			withSpeechGen(j.rs, gen)
			if filepath.Ext(j.outPath) != tc.ext || filepath.Ext(j.cache) != tc.ext || j.mime != tc.mime {
				t.Fatalf("bad delivery: %s %s %s", j.outPath, j.cache, j.mime)
			}
			writes := map[string][]byte{}
			if err := ar.run(func(name string, b []byte) error { writes[name] = b; return nil }, time.Now()); err != nil {
				t.Fatal(err)
			}
			b := writes[j.outPath]
			if len(b) == 0 || j.size != int64(len(b)) || !bytes.Equal(b, []byte(read(t, j.cache))) {
				t.Fatal("published bytes, cache or feed size differ")
			}
			if tc.passthrough && !bytes.Equal(b, tc.data) {
				t.Fatal("provider bytes changed")
			}
			if tc.ext == ".ogg" && len(decodeOpus(b)) == 0 {
				t.Fatal("invalid Opus")
			}
			if tc.ext == ".wav" && !bytes.Equal(b, wav) {
				t.Fatal("invalid WAV")
			}
			meta := read(t, j.cache+".json")
			if !strings.Contains(meta, `"provider": "command"`) {
				t.Fatal("missing provenance")
			}
			if tc.actual == "mp3" && strings.Contains(meta, "peaks") {
				t.Error("fabricated waveform")
			}
			if !tc.passthrough && len(writes[j.outPath+".json"]) == 0 {
				t.Error("missing PCM waveform")
			}
			if again := ar.produce(j, time.Now()); !bytes.Equal(again.bytes, b) || gen.calls != 1 {
				t.Fatalf("cache miss: %+v", again.logArgs)
			}
		})
	}
}

func TestRejectInvalidProviderAudio(t *testing.T) {
	for _, tc := range []struct {
		source, actual string
		data           []byte
		rate           int
	}{
		{"wav", "raw", []byte{1}, 16000},
		{"wav", "raw", []byte{1, 2}, 0},
		{"wav", "wav", []byte("RIFF"), 16000},
		{"ogg", "ogg", []byte("OggS"), 0},
		{"mp3", "mp3", wavBytes(), 0},
		{"wav", "flac", []byte("fLaC"), 0},
		{"wav", "mp3", append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...), 0},
	} {
		ar, j := speechJob(t, tc.source, "")
		withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: tc.actual, Bytes: tc.data, SampleRate: tc.rate}})
		out := ar.produce(j, time.Now())
		if len(out.bytes) != 0 || fileExists(j.cache) || fileExists(j.cache+".json") || len(out.logArgs) == 0 || out.logArgs[0] != "warn" {
			t.Errorf("%s accepted bad %s response", tc.source, tc.actual)
		}
	}
}

func TestAdoptCachedSpeech(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		ar, j := speechJob(t, "wav", "ogg")
		ar.generateAI = false
		old := strings.TrimSuffix(j.cache, ".ogg") + ".wav"
		if legacy {
			old = j.legacy
		}
		mustWrite(t, old, string(wavBytes()))
		out := ar.produce(j, time.Now())
		if len(decodeOpus(out.bytes)) == 0 || len(j.peaks) == 0 || !fileExists(j.cache+".json") {
			t.Fatalf("failed to convert cache: %+v", out.logArgs)
		}
		if !bytes.Equal([]byte(read(t, old)), wavBytes()) {
			t.Fatal("build changed source WAV")
		}
	}
	ar, j := speechJob(t, "wav", "wav")
	ar.generateAI = false
	ogg, err := encodeOpus(pcmToSamples(wavBytes()[44:]), 16000)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, j.legacyOgg, string(ogg))
	if out := ar.produce(j, time.Now()); out.bytes != nil || fileExists(j.cache) {
		t.Fatal("adopted Ogg as WAV")
	}
	ar, j = speechJob(t, "wav", "ogg")
	ar.generateAI = false
	mustWrite(t, j.legacyOgg, string(ogg))
	if out := ar.produce(j, time.Now()); !bytes.Equal(out.bytes, ogg) || !fileExists(j.legacyOgg) {
		t.Fatal("did not preserve migrated Ogg")
	}
}

func TestCorruptAudioNeverPublished(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	ar.generateAI = false
	for _, p := range []string{j.cache, j.legacyOgg, j.legacy} {
		mustWrite(t, p, "OggS")
	}
	if out := ar.produce(j, time.Now()); out.bytes != nil || !fileExists(j.legacy) {
		t.Fatal("bad cache reused or deleted")
	}
	j.untimedCache = filepath.Join(j.rs.cacheDir, "earlier.ogg")
	earlier := filepath.Join(j.rs.cacheDir, "earlier.wav")
	mustWrite(t, earlier, string(wavBytes()))
	if out := ar.produce(j, time.Now()); !bytes.Equal(out.bytes, wavBytes()) || filepath.Base(j.publishedPath) != "earlier.wav" {
		t.Fatal("failed to select earlier WAV")
	}
	if b, err := os.ReadFile(j.cache); err != nil || string(b) != "OggS" {
		t.Fatal("fallback overwrote pending clip")
	}
}

func TestAdoptionPreservesOriginalRenderer(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	ar.generateAI = false
	old := strings.TrimSuffix(j.cache, ".ogg") + ".wav"
	mustWrite(t, old, string(wavBytes()))
	mustWrite(t, old+".json", `{"provider":"minimax","model":"previous","voice":"reader"}`)
	if out := ar.produce(j, time.Now()); out.bytes != nil {
		t.Fatal("adopted another renderer under exact reuse")
	}
	j.rs.reuseContent = true
	if out := ar.produce(j, time.Now()); len(decodeOpus(out.bytes)) == 0 || !sidecarRenderMatches(j.cache, "minimax", "previous", "reader") || !fileExists(old) {
		t.Fatal("lost WAV or original renderer under content reuse")
	}
}

func TestStrictOpusDoesNotReuseTranscode(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}})
	out := ar.produce(j, time.Now())
	if len(out.bytes) == 0 {
		t.Fatal("no locally encoded clip")
	}
	j.rs.settings.Source, j.rs.settings.Output = "ogg", "source"
	ar.generateAI = false
	if hit := ar.produce(j, time.Now()); hit.bytes != nil {
		t.Fatal("mistook local transcode for provider bytes")
	}
	ar.generateAI = true
	withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: out.bytes}})
	if native := ar.produce(j, time.Now()); !bytes.Equal(native.bytes, out.bytes) {
		t.Fatal("native response lost")
	}
	ar.generateAI = false
	if hit := ar.produce(j, time.Now()); !bytes.Equal(hit.bytes, out.bytes) {
		t.Fatal("native response not cached")
	}
}

func TestRefreshWithoutCredentialsKeepsRecording(t *testing.T) {
	ar, j := speechJob(t, "wav", "wav")
	mustWrite(t, j.cache, string(wavBytes()))
	j.force = true
	j.rs.settings.Driver = "minimax"
	j.rs.settings.APIKey = ""
	if got := ar.produce(j, time.Now()); !bytes.Equal(got.bytes, wavBytes()) {
		t.Fatalf("missing generator lost fallback: %v", got.logArgs)
	}
}

func TestCannotPruneWithInvalidSpeechFormat(t *testing.T) {
	cfg := &config.Config{Root: t.TempDir()}
	cfg.Generation.Speech = core.SpeechGen{Provider: "minimax", OutputDir: t.TempDir(), Profiles: map[string]core.SpeechGen{"bad": {Source: "ogg", Output: "wav"}}}
	mustWrite(t, filepath.Join(cfg.Generation.Speech.OutputDir, "reading.wav"), string(wavBytes()))
	if orphans, err := OrphanedGenerated(cfg); err == nil || len(orphans) > 0 || !strings.Contains(err.Error(), "bad") {
		t.Fatalf("got %v, %v", orphans, err)
	}
}
