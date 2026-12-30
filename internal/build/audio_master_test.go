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

	"github.com/jmylchreest/colophon/internal/generate"
)

func TestLosslessReadingMaster(t *testing.T) {
	for _, source := range []string{"wav", "raw"} {
		t.Run(source, func(t *testing.T) {
			ar, j := speechJob(t, source, "ogg")
			wav := wavBytes()
			input := wav
			if source == "raw" {
				input = wav[44:]
			}
			gen := &nativeSpeech{result: generate.SpeechResult{Source: source, Bytes: input, SampleRate: 16000}}
			withSpeechGen(j.rs, gen)
			ar.speechGen.APIKey = "private-key"
			writes := map[string][]byte{}
			if err := ar.run(func(name string, data []byte) error { writes[name] = data; return nil }, time.Now()); err != nil {
				t.Fatal(err)
			}
			got := writes[j.outPath]
			name := wavPath(j.cache)
			if len(writes) != 2 || len(decodeOpus(got)) == 0 || read(t, name) != string(wav) {
				t.Fatal("expected a private lossless master and a playable published Ogg")
			}
			if m, ok := readAudioMetadata(name); !ok || m.SHA256 != audioDigest(wav) || m.Source != source {
				t.Fatal("incomplete WAV metadata")
			}
			if !matchesDerivedAudio([]byte(read(t, j.cache+".json")), wav, got) {
				t.Fatal("missing Ogg source, codec or integrity metadata")
			}
			var public map[string]any
			if err := json.Unmarshal(writes[j.outPath+".json"], &public); err != nil || len(public) != 2 || public["sha256"] != audioDigest(got) || public["peaks"] == nil {
				t.Fatalf("unexpected public metadata %v", public)
			}
			for _, clip := range []string{name, j.cache} {
				meta := read(t, clip+".json")
				if strings.Contains(meta, "private-key") || strings.Contains(meta, j.req.Text) {
					t.Fatal("credentials or script in local sidecar")
				}
			}
			// A manually replaced, valid WAV is authoritative even when its
			// original sidecar still describes the previous bytes.
			changed := encodeWAV(make([]int16, 2100), 16000)
			mustWrite(t, name, string(changed))
			refreshed := ar.produce(j, time.Now())
			if refreshed.fatal != nil || bytes.Equal(refreshed.bytes, got) || gen.calls != 1 || len(j.peaks) != 0 ||
				!matchesDerivedAudio([]byte(read(t, j.cache+".json")), changed, refreshed.bytes) {
				t.Fatalf("stale Ogg not rebuilt from changed master: %v %v", refreshed.fatal, refreshed.logArgs)
			}
			if again := ar.produce(j, time.Now()); !bytes.Equal(again.bytes, refreshed.bytes) || gen.calls != 1 || again.logArgs[0] != "cached" {
				t.Fatalf("fresh derivative was not reused: %v", again.logArgs)
			}
		})
	}
}

func TestStaleOpusCanBeRebuiltOffline(t *testing.T) {
	for _, change := range []string{"codec", "bitrate", "encoder_version", "sha256", "source_sha256", "other valid audio", "broken audio", "old transcode", "legacy WAV", "missing metadata", "malformed metadata"} {
		t.Run(change, func(t *testing.T) {
			ar, j := speechJob(t, "wav", "ogg")
			ar.generateAI = false
			master := wavPath(j.cache)
			if change == "legacy WAV" {
				master = j.legacy
			}
			wav := wavBytes()
			mustWrite(t, master, string(wav))
			mustWrite(t, master+".json", `{"provider":"command","model":"local","voice":"","extra":"private"}`)
			initial := ar.produce(j, time.Now())
			if initial.fatal != nil || len(initial.bytes) == 0 {
				t.Fatal(initial.fatal)
			}
			path := j.cache + ".json"
			var fields map[string]any
			if err := json.Unmarshal([]byte(read(t, path)), &fields); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "legacy WAV":
				wav = encodeWAV(make([]int16, 3600), 16000)
				mustWrite(t, master, string(wav))
			case "other valid audio":
				other, err := encodeOpus(make([]int16, 3000), 16000)
				if err != nil {
					t.Fatal(err)
				}
				mustWrite(t, j.cache, string(other))
			case "broken audio":
				mustWrite(t, j.cache, "OggS")
			case "old transcode":
				mustWrite(t, path, `{"source":"raw","provider":"command","model":"local","voice":""}`)
			case "missing metadata", "malformed metadata":
				if change == "missing metadata" {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				} else {
					mustWrite(t, path, "{")
				}
				wav = encodeWAV(make([]int16, 4500), 16000)
				mustWrite(t, master, string(wav))
			default:
				fields[change] = "stale"
				if change == "bitrate" {
					fields[change] = 32000
				}
				meta, err := json.Marshal(fields)
				if err != nil {
					t.Fatal(err)
				}
				mustWrite(t, path, string(meta))
			}
			got := ar.produce(j, time.Now())
			if got.fatal != nil || len(decodeOpus(got.bytes)) == 0 || got.logArgs[0] == "cached" || read(t, master) != string(wav) {
				t.Fatalf("expected a fresh conversion: %v %v", got.fatal, got.logArgs)
			}
			if change == "missing metadata" || change == "malformed metadata" {
				if bytes.Equal(got.bytes, initial.bytes) {
					t.Fatal("served outdated Ogg with unverifiable source")
				}
				return
			}
			if read(t, j.cache) != string(got.bytes) || !matchesDerivedAudio([]byte(read(t, path)), wav, got.bytes) {
				t.Fatal("did not repair derivative cache")
			}
			if change == "legacy WAV" {
				ar.jobs = map[string]*audioJob{j.outPath: j}
				if !slices.Contains(referencedStems(nil, ar), strings.TrimSuffix(filepath.Base(j.legacy), ".wav")) {
					t.Fatal("pruning would delete the live master")
				}
			}
			if next := ar.produce(j, time.Now()); next.logArgs[0] != "cached" {
				t.Fatal(next.logArgs)
			}
		})
	}
}

func TestNativeAudioRemainsIndependentOfMaster(t *testing.T) {
	ogg, err := encodeOpus(make([]int16, 1600), 16000)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"ogg", "mp3"} {
		t.Run(source, func(t *testing.T) {
			ar, j := speechJob(t, source, "source")
			data := ogg
			if source == "mp3" {
				data = append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)
			}
			withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: source, Bytes: data}})
			got := ar.produce(j, time.Now())
			name := strings.TrimSuffix(j.cache, "."+source) + ".wav"
			if got.fatal != nil || !bytes.Equal(got.bytes, data) || fileExists(name) {
				t.Fatal("transcoded native provider output")
			}
			mustWrite(t, name, string(wavBytes()))
			ar.generateAI = false
			if next := ar.produce(j, time.Now()); !bytes.Equal(next.bytes, data) {
				t.Fatal("overrode native audio with unrelated WAV")
			}
			if m, ok := readAudioMetadata(j.cache); !ok || m.SHA256 != audioDigest(data) || m.derived() {
				t.Fatal("missing native checksum")
			}
			if source == "ogg" {
				other, err := encodeOpus(make([]int16, 1000), 16000)
				if err != nil {
					t.Fatal(err)
				}
				mustWrite(t, j.cache, string(other))
			} else {
				other := bytes.Clone(data)
				other[len(other)-1] = 2
				mustWrite(t, j.cache, string(other))
			}
			if next := ar.produce(j, time.Now()); next.bytes != nil {
				t.Fatal("native checksum mismatch ignored")
			}
		})
	}
}

func TestMasterAndOggRefreshRollback(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	gen := &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}}
	withSpeechGen(j.rs, gen)
	if first := ar.produce(j, time.Now()); first.fatal != nil {
		t.Fatal(first.fatal)
	}
	name := wavPath(j.cache)
	saved := map[string]string{}
	for _, p := range []string{name, name + ".json", j.cache, j.cache + ".json"} {
		saved[p] = read(t, p)
	}
	if err := os.Chmod(j.cache+".json", 0444); err != nil {
		t.Fatal(err)
	}
	j.force = true
	gen.result.Bytes = encodeWAV(make([]int16, 2500), 16000)
	if out := ar.produce(j, time.Now()); out.fatal == nil {
		t.Fatal("failed to preserve read-only output")
	}
	for path, data := range saved {
		if read(t, path) != data {
			t.Fatal("failed refresh changed", path)
		}
	}
	if err := os.Chmod(j.cache+".json", 0644); err != nil {
		t.Fatal(err)
	}
	if got := ar.produce(j, time.Now()); got.fatal != nil || read(t, name) != string(gen.result.Bytes) || !matchesDerivedAudio([]byte(read(t, j.cache+".json")), gen.result.Bytes, got.bytes) {
		t.Fatal("retry left inconsistent master and delivery")
	}
}

func TestNewMasterPreservesSharedWAV(t *testing.T) {
	ar, j := speechJob(t, "wav", "ogg")
	path := wavPath(j.cache)
	other := encodeWAV(make([]int16, 2100), 16000)
	mustWrite(t, path, string(other))
	const meta = `{"provider":"command","model":"local","voice":"someone else"}`
	mustWrite(t, path+".json", meta)
	gen := &nativeSpeech{result: generate.SpeechResult{Source: "wav", Bytes: wavBytes()}}
	withSpeechGen(j.rs, gen)
	got := ar.produce(j, time.Now())
	if got.fatal != nil || read(t, path) != string(other) || read(t, path+".json") != meta || read(t, j.legacy) != string(wavBytes()) {
		t.Fatal("shared voice lost")
	}
	if hit := ar.produce(j, time.Now()); hit.logArgs[0] != "cached" || gen.calls != 1 {
		t.Fatal("missing fallback master")
	}
	// Changing the encoding should re-use the original voice even when
	// the current profile would permit either recording.
	j.rs.reuseContent = true
	metaPath := j.cache + ".json"
	mustWrite(t, metaPath, strings.Replace(read(t, metaPath), opusEncoderVersion, "old-encoder", 1))
	if next := ar.produce(j, time.Now()); !bytes.Equal(next.bytes, got.bytes) || next.logArgs[0] == "cached" || gen.calls != 1 {
		t.Fatal("re-encoded an unrelated voice instead of the tracked master")
	}
	if err := os.Remove(j.legacy); err != nil {
		t.Fatal(err)
	}
	if hit := ar.produce(j, time.Now()); !bytes.Equal(hit.bytes, got.bytes) || gen.calls != 1 {
		t.Fatal("standalone derivative triggered synthesis")
	}
}

func TestWaveformBelongsToPublishedAudio(t *testing.T) {
	data := wavBytes()
	meta := []byte(`{"sha256":"` + audioDigest(data) + `","peaks":[0.3]}`)
	if matchingPeaks(meta, data) == nil || matchingPeaks(meta, stereoReading(true)) != nil {
		t.Fatal("a changed recording must invalidate peaks tied to its old digest")
	}
}
