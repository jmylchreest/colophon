package generate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmylchreest/colophon/internal/wav"
)

func speechFormat(value string) string {
	s := strings.ToLower(strings.TrimSpace(value))
	switch s {
	case "opus", "ogg-opus":
		return "ogg"
	case "pcm", "raw-pcm":
		return "raw"
	}
	return s
}

func (s *SpeechSettings) resolveFormats() error {
	switch s.Source {
	case "":
		s.Source = "wav"
	case "wav", "raw":
	case "ogg", "mp3":
		if s.Driver == driverPiper {
			return fmt.Errorf("piper produces WAV, use source: wav with output: ogg or wav")
		}
	default:
		return fmt.Errorf("unknown speech source %q (want wav, raw, ogg or mp3)", s.Source)
	}
	if s.Output == "" {
		s.Output = "ogg"
		if s.Source == "mp3" {
			s.Output = "source"
		}
	}
	switch s.Output {
	case "ogg", "wav":
		if (s.Source == "ogg" || s.Source == "mp3") && s.Output != s.Source {
			return fmt.Errorf("cannot convert speech source %q to %q, use output: source or request PCM", s.Source, s.Output)
		}
	case "source":
		if s.Source == "raw" {
			return fmt.Errorf("raw speech has no playable container, use output: wav or ogg")
		}
	default:
		return fmt.Errorf("unknown speech output %q (want ogg, wav or source)", s.Output)
	}
	return nil
}

// DeliveryFormat determines both the published URL and its media type before
// synthesis. A compressed source must already be in the delivery format.
func (s SpeechSettings) DeliveryFormat() string {
	if s.Output == "source" {
		return s.Source
	}
	return s.Output
}

// SourceMIME describes the bytes, including the container for encoded audio.
func SourceMIME(source string) string {
	switch source {
	case "raw":
		return "audio/L16"
	case "wav":
		return "audio/wav"
	case "mp3":
		return "audio/mpeg"
	case "ogg":
		return "audio/ogg"
	}
	return ""
}

// ValidateSpeechAudio checks framing before a provider response can enter a
// shared cache. Raw PCM has no signature, so reject known non-PCM responses.
func ValidateSpeechAudio(source string, b []byte) error {
	if len(b) == 0 {
		return fmt.Errorf("empty speech response")
	}
	switch source {
	case "raw":
		if len(b)%2 != 0 || bytes.HasPrefix(b, []byte("RIFF")) || bytes.HasPrefix(b, []byte("OggS")) ||
			bytes.HasPrefix(b, []byte("ID3")) || bytes.HasPrefix(b, []byte("fLaC")) || bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) ||
			(len(b) >= 8 && string(b[4:8]) == "ftyp") || validADTS(b) ||
			(len(b) > 3 && b[0] == 0xff && validMP3(b)) {
			return fmt.Errorf("expected mono 16-bit PCM, got an incomplete sample or encoded audio")
		}
		body := bytes.TrimSpace(b)
		if len(body) > 0 && ((bytes.ContainsAny(body[:1], "{[\"") && json.Valid(body)) ||
			(body[0] == '<' && bytes.HasSuffix(body, []byte(">")))) {
			return fmt.Errorf("expected PCM, received a text response")
		}
	case "wav":
		if _, rate, ch, ok := wav.PCM16(b); !ok || ch > 2 || rate < 8000 || rate > 192000 {
			return fmt.Errorf("expected a complete mono or stereo 16-bit PCM WAV (8–192 kHz)")
		}
	case "mp3":
		if !validMP3(b) {
			return fmt.Errorf("expected complete MP3 audio frames")
		}
	case "ogg":
		if _, _, ok := ReadOggOpus(b, nil); !ok {
			return fmt.Errorf("expected a complete Ogg Opus stream")
		}
	default:
		return fmt.Errorf("unsupported speech format %q", source)
	}
	return nil
}

// PCM samples can resemble an AAC header. Require the declared ADTS frame
// lengths to account for the entire response before rejecting it.
func validADTS(b []byte) bool {
	for {
		if len(b) < 7 || b[0] != 0xff || b[1]&0xf6 != 0xf0 || (b[2]>>2)&15 >= 13 {
			return false
		}
		header := 7
		if b[1]&1 == 0 {
			header += 2 // CRC
		}
		size := int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5)
		if size <= header || size > len(b) {
			return false
		}
		if size == len(b) {
			return true
		}
		b = b[size:]
	}
}

// Walk MPEG Layer III frames so an ID3 tag or a truncated last frame cannot
// pass as an entire recording. The bitrate can change between frames.
func validMP3(b []byte) bool {
	if bytes.HasPrefix(b, []byte("ID3")) {
		if len(b) < 10 {
			return false
		}
		size := 10
		for i, v := range b[6:10] {
			if v >= 128 {
				return false
			}
			size += int(v) << (7 * (3 - i))
		}
		if b[3] == 4 && b[5]&16 != 0 {
			size += 10
		}
		if size > len(b) {
			return false
		}
		b = b[size:]
	}
	if len(b) == 0 {
		return false
	}
	for len(b) > 0 {
		if len(b) < 4 || b[0] != 0xff || b[1]&0xe6 != 0xe2 {
			return false
		}
		version, idx, rate := b[1]>>3&3, b[2]>>4, b[2]>>2&3
		if version == 1 || idx == 0 || idx == 15 || rate == 3 {
			return false
		}
		hz := [...]int{44100, 48000, 32000}[rate]
		kbps := [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[idx]
		if version != 3 {
			kbps = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[idx]
			// MPEG-2 halves both the sample rate and the samples per frame.
			if version == 0 {
				hz /= 2
			}
		}
		n := 144000*kbps/hz + int(b[2]>>1&1)
		if n > len(b) {
			return false
		}
		b = b[n:]
		if len(b) == 128 && string(b[:3]) == "TAG" {
			return true
		}
	}
	return true
}
