// Package wav reads 16-bit PCM for generated readings and waveform previews.
package wav

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// PCM16 locates interleaved little-endian samples, skipping optional RIFF chunks.
func PCM16(b []byte) (samples []byte, rate, channels int, ok bool) {
	samples, rate, channels, _, ok = parsePCM16(b)
	if !ok {
		return nil, 0, 0, false
	}
	return
}

// eSpeak includes 36 bytes of header in its placeholder RIFF length.
const espeakDataSize = 0x7ffff000

// FinalizePCM16 replaces pipe placeholders once the entire recording is
// buffered. Keep the original samples, channels and optional chunks intact.
func FinalizePCM16(b []byte) ([]byte, error) {
	samples, _, _, sizeOffset, ok := parsePCM16(b)
	if !ok {
		return nil, fmt.Errorf("invalid PCM WAV")
	}
	le := binary.LittleEndian
	riffSize := le.Uint32(b[4:])
	if !streamSize(le.Uint32(b[sizeOffset:])) && !streamRIFFSize(riffSize) {
		return b, nil
	}
	if uint64(len(b)-8) > math.MaxUint32 {
		return nil, fmt.Errorf("recording exceeds the RIFF size limit")
	}
	out := bytes.Clone(b)
	le.PutUint32(out[4:], uint32(len(b)-8))
	le.PutUint32(out[sizeOffset:], uint32(len(samples)))
	return out, nil
}

// FFmpeg and eSpeak cannot patch the data length on a pipe.
func streamSize(size uint32) bool {
	return size == math.MaxUint32 || size == espeakDataSize
}

func streamRIFFSize(size uint32) bool {
	return size == math.MaxUint32 || size == espeakDataSize+36
}

func parsePCM16(b []byte) (samples []byte, rate, channels, sizeOffset int, ok bool) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return
	}
	total := len(b)
	le := binary.LittleEndian
	// A reader stops at the declared end of RIFF, even when samples follow it.
	if size := le.Uint32(b[4:]); !streamRIFFSize(size) && uint64(size) != uint64(total-8) {
		return
	}
	// Validate the whole RIFF before exposing samples. An undersized data
	// chunk can otherwise turn a long recording into a valid short clip.
	for b = b[12:]; len(b) > 0; {
		if len(b) < 8 {
			return
		}
		for _, c := range b[:4] {
			if c < ' ' || c > '~' {
				return
			}
		}
		id := string(b[:4])
		size := le.Uint32(b[4:])
		b = b[8:]
		n := int(size)
		if id == "data" && streamSize(size) {
			n = len(b)
		}
		if n < 0 || n > len(b) {
			return
		}
		switch id {
		case "fmt ":
			if rate != 0 || n < 16 || le.Uint16(b[14:]) != 16 {
				return
			}
			// WAVE_FORMAT_EXTENSIBLE identifies PCM by its subformat GUID.
			const pcmGUID = "\x01\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
			if tag := le.Uint16(b); tag != 1 && (tag != 0xfffe || n < 40 || !bytes.Equal(b[24:40], []byte(pcmGUID))) {
				return
			}
			channels = int(le.Uint16(b[2:]))
			rate = int(le.Uint32(b[4:]))
			if channels == 0 || rate <= 0 || int(le.Uint16(b[12:])) != channels*2 ||
				uint64(le.Uint32(b[8:])) != uint64(rate)*uint64(channels)*2 {
				return
			}
		case "data":
			if samples != nil || rate <= 0 || n == 0 || n%(channels*2) != 0 {
				return
			}
			samples, sizeOffset = b[:n], total-len(b)-4
		}
		b = b[n:]
		if n%2 == 1 {
			if len(b) == 0 {
				return
			}
			b = b[1:]
		}
	}
	ok = samples != nil
	return
}
