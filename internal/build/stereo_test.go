package build

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/generate"
)

func stereoReading(silent bool) []byte {
	samples := make([]int16, 3200)
	if !silent {
		// Reversed polarity makes each pair add to zero.
		for i := 0; i < len(samples); i += 2 {
			samples[i] = int16((i%32 - 16) * 1000)
			samples[i+1] = -samples[i]
		}
	}
	b := encodeWAV(samples, 16000)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[28:], 64000)
	binary.LittleEndian.PutUint16(b[32:], 4)
	return b
}

func TestStereoCancellation(t *testing.T) {
	res := generate.SpeechResult{Source: "wav", Bytes: stereoReading(false)}
	s := generate.SpeechSettings{Source: "wav", Output: "ogg"}
	if audio, _, err := prepareSpeech(s, res); err == nil || audio != nil {
		t.Fatalf("published a cancelled mix with %d bytes, error %v", len(audio), err)
	}
	for _, output := range []string{"wav", "source"} {
		s.Output = output
		if audio, _, err := prepareSpeech(s, res); err != nil || !bytes.Equal(audio, res.Bytes) {
			t.Fatalf("stereo WAV changed for output %q, error %v", output, err)
		}
	}

	speech, stem := migrationFixture(t)
	mustWrite(t, stem+".wav", string(res.Bytes))
	for _, dryRun := range []bool{true, false} {
		lines := runMigrationCleanup(t, speech, dryRun)
		if len(lines) != 1 || !strings.Contains(lines[0], "skipped") || !strings.Contains(lines[0], "cancel") {
			t.Fatalf("expected a skipped conversion, got %v", lines)
		}
		if fileExists(stem+".ogg") || fileExists(stem+".ogg.json") ||
			read(t, stem+".wav") != string(res.Bytes) || read(t, stem+".wav.json") != migratedProvenance {
			t.Fatal("migration changed the recording or its metadata")
		}
	}
}

func TestSilentStereoReading(t *testing.T) {
	res := generate.SpeechResult{Source: "wav", Bytes: stereoReading(true)}
	s := generate.SpeechSettings{Source: "wav", Output: "ogg"}
	audio, _, err := prepareSpeech(s, res)
	if err != nil || len(decodeOpus(audio)) != 4800 {
		t.Fatalf("expected 100 ms of silence, error %v", err)
	}
	speech, stem := migrationFixture(t)
	mustWrite(t, stem+".wav", string(res.Bytes))
	runMigration(t, speech, false)
	if len(decodeOpus([]byte(read(t, stem+".ogg")))) != 4800 || read(t, stem+".wav") != string(res.Bytes) {
		t.Fatal("expected the converted silence and original stereo WAV")
	}
	runMigrationCleanup(t, speech, false)
	if fileExists(stem+".wav") || fileExists(stem+".wav.json") {
		t.Fatal("a silent recording without waveform peaks should still verify")
	}
}
