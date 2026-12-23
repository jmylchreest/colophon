package build

import (
	"encoding/binary"
	"strings"

	"github.com/jmylchreest/colophon/internal/generate"
)

// ttsOutputExt and ttsOutputMIME describe the delivery format for generated speech.
// The default is Ogg Opus (audio/ogg, lossless-ish, ~6.6 KB/s, browser-playable); WAV remains
// selectable via generation.speech.output=wav for debugging or hosts that prefer it.
func ttsOutputExt(settings generate.SpeechSettings) string {
	if settings.Output == "ogg" {
		return ".ogg"
	}
	return ".wav"
}

func ttsOutputMIME(settings generate.SpeechSettings) string {
	if settings.Output == "ogg" {
		return "audio/ogg"
	}
	return "audio/wav"
}

// pcmToSamples interprets b as a stream of mono 16-bit little-endian signed PCM samples.
func pcmToSamples(b []byte) []int16 {
	s := make([]int16, len(b)/2)
	for i := range s {
		s[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return s
}

// encodePCM encodes mono 16-bit PCM samples into the delivery format for this speech profile.
// `output: source` never reaches here for a wav source (handled as passthrough in produce);
// `output: source` with a raw source is rejected at ResolveSpeech time.
// The source samples may be 16 kHz (MiniMax/ElevenLabs/Piper) or 48 kHz; only the WAV and Ogg
// encodings are supported. Raw PCM passed from a provider is never kept on disk.
func encodePCM(settings generate.SpeechSettings, samples []int16, sampleRate int) ([]byte, error) {
	if settings.Output == "ogg" {
		return encodeOpus(samples, sampleRate)
	}
	return encodeWAV(samples, sampleRate), nil
}

// encodeWAV wraps mono 16-bit PCM samples in a minimal RIFF/WAV container.
func encodeWAV(samples []int16, sampleRate int) []byte {
	dataBytes := len(samples) * 2
	buf := make([]byte, 44+dataBytes)
	put32 := func(off int, v uint32) { binary.LittleEndian.PutUint32(buf[off:], v) }
	put16 := func(off int, v uint16) { binary.LittleEndian.PutUint16(buf[off:], v) }
	copy(buf[0:], "RIFF")
	put32(4, uint32(36+dataBytes))
	copy(buf[8:], "WAVEfmt ")
	put32(16, 16)
	put16(20, 1)
	put16(22, 1)
	put32(24, uint32(sampleRate))
	put32(28, uint32(sampleRate*2))
	put16(32, 2)
	put16(34, 16)
	copy(buf[36:], "data")
	put32(40, uint32(dataBytes))
	for i, s := range samples {
		put16(44+i*2, uint16(s))
	}
	return buf
}

// ttsDeliverExt and ttsDeliverMIME describe the delivery format for a generated reading:
// the configured `output` format when the provider can return a parseable source (wav/raw),
// or the provider's native format when the source is something we pass through (e.g. mp3).
// `output: source` delivers the source format unchanged (e.g. a WAV source delivered as WAV).
func ttsDeliverExt(settings generate.SpeechSettings) string {
	src := strings.ToLower(strings.TrimSpace(settings.Source))
	if src == "" {
		src = "wav" // defensive default (ResolveSpeech already normalises empty to wav)
	}
	if src != "wav" && src != "raw" {
		return "." + src
	}
	if settings.Output == "source" {
		return "." + src
	}
	if settings.Output == "ogg" {
		return ".ogg"
	}
	return ".wav"
}

func ttsDeliverMIME(settings generate.SpeechSettings) string {
	src := strings.ToLower(strings.TrimSpace(settings.Source))
	if src == "" {
		src = "wav"
	}
	if src != "wav" && src != "raw" {
		return generate.SourceMIME(src)
	}
	if settings.Output == "source" {
		return generate.SourceMIME(src)
	}
	if settings.Output == "ogg" {
		return "audio/ogg"
	}
	return "audio/wav"
}
