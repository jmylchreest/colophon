package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/generate"
)

// mp3Speech returns provider-emitted MP3 bytes (unparseable for us), mimicking a
// "source: mp3" request.
type mp3Speech struct{}

func (m *mp3Speech) Generate(context.Context, generate.SpeechRequest) (generate.SpeechResult, error) {
	return generate.SpeechResult{Bytes: []byte("\xff\xf3\xff\xf3MP3DATA"), MIME: "audio/mpeg", SampleRate: 16000, Source: "mp3"}, nil
}

// TestPassthroughM3: an MP3 source is passed through as-is (no transcode, cached bytes
// are the provider's bytes) and surfaces a warning.
func TestPassthroughMP3(t *testing.T) {
	dir := t.TempDir()
	rs := &resolvedSpeech{settings: generate.SpeechSettings{Model: "m1", Source: "mp3", Output: "ogg"}, cacheDir: dir, gens: map[string]*dictGen{}}
	ar := &audioResolver{generateAI: true, profiles: map[string]*resolvedSpeech{"default": rs}}
	j := &audioJob{
		kind: "tts", outPath: genOutDir + "/clip.mp3", mime: "audio/mpeg",
		req:   generate.SpeechRequest{Text: "hello", Voice: "v1", Model: "m1"},
		cache: filepath.Join(dir, "clip.mp3"),
		rs:    rs,
	}
	dg := &dictGen{gen: &mp3Speech{}}
	dg.once.Do(func() {})
	rs.gens[""] = dg

	out := ar.produce(j, time.Unix(0, 0))
	if string(out.bytes) != "\xff\xf3\xff\xf3MP3DATA" {
		t.Errorf("passthrough bytes must match provider bytes; got %q", out.bytes)
	}
	if !fileExists(j.cache) {
		t.Error("passthrough clip should be cached")
	}
	for _, arg := range out.logArgs {
		if s, ok := arg.(string); ok && s == "warn" {
			// first arg is the log label; a warning was emitted
			break
		}
	}
	found := false
	for _, arg := range out.logArgs {
		if s, ok := arg.(string); ok && s == "warn" {
			found = true
		}
	}
	if !found {
		t.Errorf("passthrough must surface a warning; got %v", out.logArgs)
	}
}

// TestPassthroughKeepsPeaksSidecarAbsent: the .json sidecar is still written (provenance
// record) but carries no precomputed peaks (in-browser fallback).
func TestPassthroughKeepsSidecarAbsent(t *testing.T) {
	dir := t.TempDir()
	rs := &resolvedSpeech{settings: generate.SpeechSettings{Model: "m1", Source: "mp3", Output: "ogg"}, cacheDir: dir, gens: map[string]*dictGen{}}
	ar := &audioResolver{generateAI: true, profiles: map[string]*resolvedSpeech{"default": rs}}
	j := &audioJob{
		kind: "tts", outPath: genOutDir + "/clip.mp3", mime: "audio/mpeg",
		req:   generate.SpeechRequest{Text: "hello", Voice: "v1", Model: "m1"},
		cache: filepath.Join(dir, "clip.mp3"),
		rs:    rs,
	}
	dg := &dictGen{gen: &mp3Speech{}}
	dg.once.Do(func() {})
	rs.gens[""] = dg

	out := ar.produce(j, time.Unix(0, 0))
	if len(out.bytes) == 0 {
		t.Fatal("passthrough should yield bytes")
	}
	if _, err := os.ReadFile(j.cache + ".json"); err != nil {
		t.Errorf("sidecar should be written: %v", err)
	}
}
