package build

import (
	"encoding/binary"
	"fmt"

	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/wav"
)

// prepareSpeech keeps compressed recordings intact. The path is chosen before
// synthesis, so a different container must never be written under that URL.
func prepareSpeech(settings generate.SpeechSettings, res generate.SpeechResult) ([]byte, []float64, error) {
	// Decoding verifies Ogg while collecting samples for the waveform.
	// Raw samples have already been identified by the provider.
	if res.Source != "ogg" && res.Source != "raw" {
		if err := generate.ValidateSpeechAudio(res.Source, res.Bytes); err != nil {
			return nil, nil, err
		}
	}
	target := settings.DeliveryFormat()
	if res.Source == "ogg" || res.Source == "mp3" {
		if res.Source != target {
			return nil, nil, fmt.Errorf("received %s for %s output", res.Source, target)
		}
		if res.Source == "ogg" {
			samples := decodeOpus(res.Bytes)
			if samples == nil {
				return nil, nil, fmt.Errorf("expected a complete Ogg Opus stream")
			}
			peaks, _ := peaksFromSamples(samples)
			return res.Bytes, peaks, nil
		}
		return res.Bytes, nil, nil
	}
	if settings.Source == "mp3" || (settings.Source == "ogg" && settings.Output == "source") {
		return nil, nil, fmt.Errorf("expected original %s, received %s", settings.Source, res.Source)
	}
	var samples []int16
	rate := res.SampleRate
	if res.Source == "wav" {
		if target == "wav" {
			audio, err := wav.FinalizePCM16(res.Bytes)
			if err != nil {
				return nil, nil, err
			}
			peaks, _ := peaksFromWAV(audio)
			return audio, peaks, nil
		}
		data, hz, channels, _ := wav.PCM16(res.Bytes)
		rate = hz
		var err error
		samples, err = wavSamples(data, channels)
		if err != nil {
			return nil, nil, err
		}
	} else {
		if len(res.Bytes)%2 != 0 {
			return nil, nil, fmt.Errorf("incomplete 16-bit PCM sample")
		}
		samples = pcmToSamples(res.Bytes)
	}
	peaks, _ := peaksFromSamples(samples)
	audio, err := encodePCM(settings, samples, rate)
	return audio, peaks, err
}

// pcmToSamples interprets b as a stream of mono 16-bit little-endian signed PCM samples.
func pcmToSamples(b []byte) []int16 {
	s := make([]int16, len(b)/2)
	for i := range s {
		s[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return s
}

func encodePCM(settings generate.SpeechSettings, samples []int16, sampleRate int) ([]byte, error) {
	if len(samples) == 0 || sampleRate < 8000 || sampleRate > 192000 {
		return nil, fmt.Errorf("invalid PCM input (%d samples at %d Hz)", len(samples), sampleRate)
	}
	switch settings.DeliveryFormat() {
	case "ogg":
		ogg, err := encodeOpus(samples, sampleRate)
		if err != nil {
			return nil, err
		}
		return ogg, generate.ValidateSpeechAudio("ogg", ogg)
	case "wav":
		return encodeWAV(samples, sampleRate), nil
	default:
		return nil, fmt.Errorf("cannot encode PCM as %q", settings.DeliveryFormat())
	}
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
