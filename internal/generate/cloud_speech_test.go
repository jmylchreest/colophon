package generate

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

// This fixture contains 20 ms of silence, encoded by FFmpeg/libopus independently
// of the build package so it also exercises the provider container checks.
func cloudOpus(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("T2dnUwACAAAAAAAAAAAuZ5AcAAAAAOOvOAABE09wdXNIZWFkAQE4AYC7AAAAAABPZ2dTAAAAAAAAAAAAAC5nkBwBAAAAhbF2dQEuT3B1c1RhZ3MGAAAAZmZtcGVnAQAAABQAAABlbmNvZGVyPUxhdmMgbGlib3B1c09nZ1MABPgEAAAAAAAALmeQHAIAAABpomQXAgMD+P/++P/+")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCloudSpeechFormats(t *testing.T) {
	wav := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x42\x00")
	opus := cloudOpus(t)
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)
	pcm := []byte{1, 2, 3, 4}
	for _, tc := range []struct {
		name, source, wantSource, mime, mini, eleven string
		data                                         []byte
	}{
		{"wav", "wav", "raw", "audio/pcm", "pcm", "pcm_16000", pcm},
		{"raw", "raw", "raw", "audio/pcm", "pcm", "pcm_16000", pcm},
		{"mp3", "mp3", "mp3", "audio/mpeg", "mp3", "mp3_44100_128", mp3},
		{"ogg", "ogg", "ogg", "audio/ogg", "opus", "opus_48000_128", opus},
		{"native-wav", "wav", "wav", "audio/wav", "pcm", "pcm_16000", wav},
		{"native-ogg", "wav", "ogg", "audio/ogg", "pcm", "pcm_16000", opus},
	} {
		for _, provider := range []string{driverMiniMax, driverElevenLabs} {
			t.Run(provider+"/"+tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if provider == driverMiniMax {
						var body struct {
							Audio struct{ Format string } `json:"audio_setting"`
						}
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Audio.Format != tc.mini {
							t.Errorf("requested %q, want %q (%v)", body.Audio.Format, tc.mini, err)
						}
						format := tc.mini
						if tc.wantSource == "wav" {
							format = "wav"
						}
						if tc.wantSource == "ogg" {
							format = "opus"
						}
						fmt.Fprintf(w, `{"data":{"audio":"%x"},"extra_info":{"audio_format":"%s"}}`, tc.data, format)
						return
					}
					if got := r.URL.Query().Get("output_format"); got != tc.eleven {
						t.Errorf("requested %q, want %q", got, tc.eleven)
					}
					w.Write(tc.data)
				}))
				defer srv.Close()
				settings, err := ResolveSpeech(core.SpeechGen{Provider: provider, BaseURL: srv.URL, Source: tc.source, APIKey: "test"})
				if err != nil {
					t.Fatal(err)
				}
				gen, err := NewSpeech(settings)
				if err != nil {
					t.Fatal(err)
				}
				got, err := gen.Generate(t.Context(), SpeechRequest{Text: "hello", Voice: "reader"})
				if err != nil || !bytes.Equal(got.Bytes, tc.data) || got.Source != tc.wantSource || got.MIME != tc.mime {
					t.Errorf("got %q %q, %d bytes, %v", got.Source, got.MIME, len(got.Bytes), err)
				}
			})
		}
	}
}

func TestCloudSpeechChunkBoundaries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.URL.Query().Get("output_format"); got != "pcm_16000" {
			t.Errorf("requested %q while joining chunks", got)
		}
		w.Write([]byte{1, 2})
	}))
	defer server.Close()
	req := SpeechRequest{Text: strings.Repeat("x", elevenLabsTextLimit) + PauseToken(350) + "end", Model: elevenLabsDefaultModel}
	for _, source := range []string{"mp3", "ogg"} {
		gen, err := NewSpeech(SpeechSettings{Driver: driverElevenLabs, BaseURL: server.URL, Source: source, Output: "source", APIKey: "test"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := gen.Generate(t.Context(), req); err == nil || !strings.Contains(err.Error(), "source: wav and output: ogg") || calls.Load() != 0 {
			t.Errorf("expected early refusal for %s, got %v, %d calls", source, err, calls.Load())
		}
	}
	gen, err := NewSpeech(SpeechSettings{Driver: driverElevenLabs, BaseURL: server.URL, Source: "ogg", Output: "ogg", APIKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := gen.Generate(t.Context(), req)
	want := append([]byte{1, 2}, make([]byte, 11200)...)
	want = append(want, 1, 2)
	if err != nil || calls.Load() != 2 || got.Source != "raw" || got.SampleRate != 16000 || !bytes.Equal(got.Bytes, want) {
		t.Errorf("expected two PCM chunks with silence, got %q at %d Hz, %d bytes, %v", got.Source, got.SampleRate, len(got.Bytes), err)
	}
}

func TestCloudSpeechRejectsBadChunks(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		data         []byte
		multiple     bool
	}{
		{"empty", "wav", nil, false},
		{"json", "wav", []byte(`{"error":"oops"}`), false},
		{"text", "wav", []byte("Invalid API key!"), false},
		{"wav-container", "raw", []byte("RIFF....WAVE"), false},
		{"unexpected codec", "raw", []byte{1, 2, 3, 4}, false},
		{"wrong-container", "ogg", []byte{1, 2}, false},
		{"wrong-codec", "mp3", cloudOpus(t), false},
		{"truncated", "wav", []byte{1, 2}, false},
		{"odd-chunks", "raw", []byte{1}, true},
		{"multiple-ogg", "raw", cloudOpus(t), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.name == "unexpected codec" {
					w.Header().Set("Content-Type", "audio/aac")
				}
				if tc.name == "truncated" {
					w.Header().Set("Content-Length", "4")
				}
				w.Write(tc.data)
			}))
			defer srv.Close()
			gen := elevenLabsSpeech{endpoint: srv.URL, source: tc.source}
			req := SpeechRequest{Text: "test"}
			if tc.multiple {
				req.Text = strings.Repeat("x", elevenLabsTextLimit+1)
			}
			if res, err := gen.Generate(t.Context(), req); err == nil || len(res.Bytes) != 0 || calls.Load() != 1 {
				t.Errorf("expected first chunk to fail, got %d bytes, %v, %d calls", len(res.Bytes), err, calls.Load())
			}
		})
	}
}

func TestMiniMaxRejectsInconsistentAudioMetadata(t *testing.T) {
	for _, extra := range []string{`"audio_format":"flac"`, `"audio_sample_rate":22050`, `"audio_channel":2`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"data":{"audio":"0102"},"extra_info":{%s}}`, extra)
		}))
		gen := minimaxSpeech{endpoint: srv.URL, source: "raw"}
		if _, err := gen.Generate(t.Context(), SpeechRequest{Text: "test"}); err == nil {
			t.Errorf("accepted incompatible PCM metadata %s", extra)
		}
		srv.Close()
	}
}

func TestElevenLabsPCMParameters(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   []byte
	}{
		{"audio/pcm; rate=24000; channels=2", nil},
		{"audio/pcm; rate=24000", nil},
		{"audio/L16; rate=16000; channels=2", nil},
		{"audio/pcm; sample_rate=8000", nil},
		{"audio/x-pcm; format=f32le", nil},
		{"audio/x-pcm; sample_format=f32le", nil},
		{"audio/raw; bits=24", nil},
		{"audio/pcm; encoding=mulaw", nil},
		{"audio/pcm; endian=big", nil},
		{"audio/L16; rate=16000; format=s16le", nil},
		{"audio/pcm; rate=16000; rate=24000", nil},
		{"audio/pcm; format=s16le; rate=16000; channels=1", []byte{1, 2, 3, 4}},
		{"audio/L16; Rate=\"16000\"; channels=1", []byte{2, 1, 4, 3}},
	} {
		t.Run(tc.header, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.header)
				w.Write([]byte{1, 2, 3, 4})
			}))
			defer server.Close()
			gen := elevenLabsSpeech{endpoint: server.URL, source: "wav"}
			res, err := gen.Generate(t.Context(), SpeechRequest{Text: "hello"})
			if tc.want == nil {
				if err == nil {
					t.Fatal("accepted incompatible PCM")
				}
				return
			}
			if err != nil || res.MIME != "audio/pcm" || res.SampleRate != 16000 || !bytes.Equal(res.Bytes, tc.want) {
				t.Fatalf("got %+v, %v, want little-endian %x", res, err, tc.want)
			}
		})
	}
}

func TestCloudSpeechRejectsPartialResponses(t *testing.T) {
	for _, driver := range []string{driverElevenLabs, driverMiniMax} {
		for _, tc := range []struct {
			code         int
			contentRange string
		}{
			{http.StatusPartialContent, "bytes 0-3/32000"},
			{http.StatusPartialContent, ""},
			{http.StatusOK, "bytes 0-3/32000"},
			{http.StatusOK, "bytes */32000"},
		} {
			t.Run(fmt.Sprintf("%s/%d/%s", driver, tc.code, tc.contentRange), func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tc.contentRange != "" {
						w.Header().Set("Content-Range", tc.contentRange)
					}
					w.Header().Set("Content-Type", "application/octet-stream")
					w.WriteHeader(tc.code)
					if driver == driverMiniMax {
						fmt.Fprint(w, `{"data":{"audio":"01020304"}}`)
					} else {
						w.Write([]byte{1, 2, 3, 4})
					}
				}))
				defer srv.Close()
				settings := SpeechSettings{Driver: driver, BaseURL: srv.URL, APIKey: "test", Source: "raw"}
				gen, err := NewSpeech(settings)
				if err != nil {
					t.Fatal(err)
				}
				res, err := gen.Generate(t.Context(), SpeechRequest{Text: "hello"})
				if err == nil || len(res.Bytes) != 0 {
					t.Errorf("accepted a partial response: got %d bytes, %v", len(res.Bytes), err)
				}
			})
		}
	}
}
