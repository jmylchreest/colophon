package generate

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestSpeechFormatContract(t *testing.T) {
	for _, tc := range []struct{ provider, source, output, want string }{
		{"minimax", "", "", "ogg"},
		{"elevenlabs", " OPUS ", " Ogg ", "ogg"},
		{"command", "ogg", "source", "ogg"},
		{"command", "mp3", "", "mp3"},
		{"piper", "wav", "source", "wav"},
		{"minimax", "raw", "wav", "wav"},
		{"command", "../../clip", "", ""},
		{"command", "flac", "", ""},
		{"piper", "ogg", "", ""},
		{"piper", "mp3", "", ""},
		{"command", "raw", "source", ""},
		{"minimax", "mp3", "wav", ""},
		{"elevenlabs", "ogg", "wav", ""},
		{"minimax", "wav", "opuss", ""},
	} {
		t.Run(tc.provider+"/"+tc.source+"/"+tc.output, func(t *testing.T) {
			s, err := ResolveSpeech(core.SpeechGen{Provider: tc.provider, Model: "model", Source: tc.source, Output: tc.output})
			if tc.want == "" {
				if err == nil {
					t.Error("unsupported speech format accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := s.DeliveryFormat(); got != tc.want {
				t.Errorf("delivery %q, want %q", got, tc.want)
			}
		})
	}
	for format, want := range map[string]string{"ogg": "audio/ogg", "wav": "audio/wav", "mp3": "audio/mpeg", "raw": "audio/L16", "unknown": ""} {
		if got := SourceMIME(format); got != want {
			t.Errorf("%q: got %q, want %q", format, got, want)
		}
	}
}

func TestCommandNativeMP3(t *testing.T) {
	clip := make([]byte, 417)
	copy(clip, []byte{0xff, 0xfb, 0x90, 0})
	installGenerator(t, "colophon-speech", `[ "$COLOPHON_SOURCE" = mp3 ]
cat "$FIXTURE"`, clip)
	s, err := ResolveSpeech(core.SpeechGen{Provider: "command", Model: "model", Source: "mp3"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewSpeech(s)
	if err != nil {
		t.Fatal(err)
	}
	result, err := g.Generate(t.Context(), SpeechRequest{Text: "hello", Model: s.Model})
	if err != nil || result.Source != "mp3" || result.MIME != "audio/mpeg" || !bytes.Equal(clip, result.Bytes) {
		t.Fatalf("native MP3 was not preserved: %v", err)
	}
}

func TestRawPCMWithADTSLikePrefix(t *testing.T) {
	// The first samples resemble an ADTS header with a plausible frame length.
	pcm := make([]byte, 16000*2)
	for i := range len(pcm) / 2 {
		sample := int16(-1537 * math.Cos(2*math.Pi*423*float64(i)/16000))
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(sample))
	}
	if err := ValidateSpeechAudio("raw", pcm); err != nil {
		t.Fatalf("rejected 423 Hz PCM: %v", err)
	}

	// Two 16 kHz AAC silence frames have an even byte count like PCM.
	adts := []byte{0xff, 0xf1, 0x60, 0x40, 0x01, 0x7f, 0xfc, 0x00, 0x00, 0x20, 0x07}
	if err := ValidateSpeechAudio("raw", bytes.Repeat(adts, 2)); err == nil {
		t.Fatal("accepted ADTS as PCM")
	}
}

func TestSpeechFraming(t *testing.T) {
	frame := append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)
	tagged := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x03abc"), frame...)
	for _, data := range [][]byte{frame, tagged, append(bytes.Clone(frame), frame...)} {
		if err := ValidateSpeechAudio("mp3", data); err != nil {
			t.Error(err)
		}
		if err := ValidateSpeechAudio("mp3", data[:len(data)-1]); err == nil {
			t.Error("accepted truncated MP3")
		}
	}
	for _, data := range [][]byte{[]byte("ID3"), tagged[:13], []byte("ID3\x03\x00\x00\xff\xff\xff\xff")} {
		if err := ValidateSpeechAudio("mp3", data); err == nil {
			t.Error("accepted metadata without audio")
		}
	}
	for _, data := range [][]byte{[]byte("fLaC"), []byte("OggS"), []byte("RIFF"), []byte("ID3."), tagged, []byte("{\"error\":true}"), []byte("<html></html> "), {0xff, 0xf1, 0x50, 0x80, 1, 0, 0, 0}} {
		if err := ValidateSpeechAudio("raw", data); err == nil {
			t.Errorf("accepted non-PCM %x", data[:4])
		}
	}
	if err := ValidateSpeechAudio("raw", []byte{0xff, 0xf0, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Errorf("rejected legitimate PCM sample: %v", err)
	}
}
