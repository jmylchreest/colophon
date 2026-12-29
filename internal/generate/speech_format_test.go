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
	for format, want := range map[string]string{"ogg": "audio/ogg", "wav": "audio/wav", "mp3": "audio/mpeg", "raw": "audio/pcm", "unknown": ""} {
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
	aac := bytes.Repeat(adts, 2)
	for _, b := range [][]byte{aac, aac[:len(aac)-2]} {
		if err := ValidateSpeechAudio("raw", b); err == nil {
			t.Fatalf("accepted %d bytes of AAC as PCM", len(b))
		}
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

func TestMP3StreamCounts(t *testing.T) {
	for _, tc := range []struct {
		name, tag    string
		header       []byte
		size, offset int
	}{
		{"mpeg1-stereo", "Xing", []byte{0xff, 0xfb, 0x90, 0}, 417, 36},
		{"mpeg1-mono", "Info", []byte{0xff, 0xfb, 0x90, 0xc4}, 417, 21},
		{"mpeg2-stereo", "Info", []byte{0xff, 0xf3, 0x80, 0}, 208, 21},
		{"mpeg2-mono", "Xing", []byte{0xff, 0xf3, 0x80, 0xc4}, 208, 13},
		{"vbri", "VBRI", []byte{0xff, 0xfb, 0x90, 0}, 417, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := make([]byte, tc.size)
			copy(frame, tc.header)
			clip := bytes.Repeat(frame, 3)
			tag := clip[tc.offset:]
			copy(tag, tc.tag)
			if err := ValidateSpeechAudio("mp3", clip[:tc.size]); err == nil {
				t.Fatal("accepted a metadata frame without audio")
			}
			be := binary.BigEndian
			if tc.tag == "VBRI" {
				be.PutUint16(tag[4:], 1)
				be.PutUint32(tag[10:], uint32(len(clip)))
				be.PutUint32(tag[14:], 2)
			} else {
				be.PutUint32(tag[4:], 3)
				be.PutUint32(tag[8:], 2)
				be.PutUint32(tag[12:], uint32(len(clip)))
			}
			withTags := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), clip...)
			withTags = append(withTags, append([]byte("TAG"), make([]byte, 125)...)...)
			if err := ValidateSpeechAudio("mp3", withTags); err != nil {
				t.Fatalf("complete file with ID3 tags rejected: %v", err)
			}
			truncated := clip[:tc.size*2]
			if err := ValidateSpeechAudio("mp3", truncated); err == nil {
				t.Fatal("accepted a missing final frame")
			}
			if err := ValidateSpeechAudio("raw", truncated); err == nil {
				t.Fatal("accepted a truncated recording as PCM")
			}
			if tc.tag != "VBRI" {
				be.PutUint32(tag[4:], 1)
				if err := ValidateSpeechAudio("mp3", truncated); err == nil {
					t.Fatal("ignored the declared frame count")
				}
				be.PutUint32(tag[4:], 2)
				be.PutUint32(tag[8:], uint32(len(clip)))
				if err := ValidateSpeechAudio("mp3", truncated); err == nil {
					t.Fatal("ignored the declared byte count")
				}
			}
		})
	}
}

func TestTaglessMP3Validation(t *testing.T) {
	// Even-length MPEG-1 silence frames also look like complete PCM samples.
	frame := make([]byte, 384)
	copy(frame, []byte{0xff, 0xfb, 0x94, 0})
	clip := bytes.Repeat(frame, 3)
	if err := ValidateSpeechAudio("mp3", clip); err != nil {
		t.Fatal(err)
	}
	for _, cut := range []int{2, 384 - 2} {
		for _, format := range []string{"raw", "mp3"} {
			if err := ValidateSpeechAudio(format, clip[:len(clip)-cut]); err == nil {
				t.Errorf("treated a tagless MP3 missing %d bytes as %s", cut, format)
			}
		}
	}
	// A PCM sample can resemble an MP3 header. Rejecting it requires a
	// second header at the expected offset or a complete single frame.
	pcm := make([]byte, 16000)
	copy(pcm, frame[:4])
	if err := ValidateSpeechAudio("raw", pcm); err != nil {
		t.Fatalf("rejected valid PCM: %v", err)
	}
	for i := range 3 {
		damaged := bytes.Clone(clip)
		body := damaged[i*len(frame)+4 : (i+1)*len(frame)]
		copy(body, bytes.Repeat([]byte{0xff}, len(body)))
		if err := ValidateSpeechAudio("mp3", damaged); err == nil {
			t.Errorf("accepted malformed MPEG payload in frame %d", i)
		}
	}
}
