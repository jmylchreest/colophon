package generate

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func installGenerator(t *testing.T, name, script string, data []byte) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test helper requires sh")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE", filepath.Join(dir, "fixture"))
	if err := os.WriteFile(os.Getenv("FIXTURE"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestLocalSpeech(t *testing.T) {
	wav := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x42\x00")
	for _, tc := range []struct{ provider, name, script string }{
		{"piper", "piper-tts", `[ "$1 $3 $5 $6" = "-m -f -s 2" ]
[ "$2" = "a model" ]
cat "$FIXTURE" > "$4"`},
		{"command", "colophon-speech", `[ "$COLOPHON_MODEL" = "a model" ]
[ "$COLOPHON_VOICE" = 2 ]
cat "$FIXTURE"`},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			installGenerator(t, tc.name, `[ "$(cat)" = 'Say engine x $(false)' ]
`+tc.script, wav)
			s, err := ResolveSpeech(core.SpeechGen{Provider: tc.provider, Model: "a model", Voice: "2"})
			if err != nil || s.Concurrency != 1 {
				t.Fatalf("settings %+v: %v", s, err)
			}
			g, err := NewSpeech(s)
			if err != nil {
				t.Fatal(err)
			}
			req := SpeechRequest{Model: s.Model, Voice: s.Voice, Text: "Say" + PauseToken(300) + "nginx $(false)", Pronunciation: []Pronunciation{{Word: "nginx", Say: "engine x"}}}
			res, err := g.Generate(t.Context(), req)
			if err != nil || res.SampleRate != 22050 || !bytes.Equal(res.Bytes, []byte{66, 0}) {
				t.Fatalf("result %+v: %v", res, err)
			}
			broken := bytes.Clone(wav)
			binary.LittleEndian.PutUint16(broken[20:], 3)
			if err := os.WriteFile(os.Getenv("FIXTURE"), broken, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := g.Generate(t.Context(), req); err == nil {
				t.Fatal("accepted non-PCM WAV")
			}
		})
	}
}

func TestLocalImage(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	installGenerator(t, "colophon-image", `[ "$(cat)" = 'sea

in ink' ]
[ "$COLOPHON_MODEL" = "art" ]
[ "$COLOPHON_PARAMS" = '{"aspect":"4:3"}' ]
cat "$FIXTURE"`, data.Bytes())
	s, err := Resolve(core.ImageGen{Provider: "command", Model: "art", Defaults: map[string]string{"aspect": "1:1"}})
	if err != nil || s.Concurrency != 1 {
		t.Fatalf("settings %+v: %v", s, err)
	}
	g, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	req := s.Request("sea", "in ink", map[string]string{"aspect": "4:3"})
	res, err := g.Generate(t.Context(), req)
	if err != nil || res.MIME != "image/png" || !bytes.Equal(res.Bytes, data.Bytes()) {
		t.Fatalf("result %+v: %v", res, err)
	}
	if err := os.WriteFile(os.Getenv("FIXTURE"), []byte("oops"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Generate(t.Context(), req); err == nil {
		t.Fatal("accepted invalid image")
	}
	installGenerator(t, "colophon-image", "echo 'model missing' >&2; exit 2", nil)
	if _, err := g.Generate(t.Context(), req); err == nil || !strings.Contains(err.Error(), "model missing") {
		t.Fatalf("error = %v", err)
	}
}
