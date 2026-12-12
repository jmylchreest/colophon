// Package wav reads 16-bit PCM for generated readings and waveform previews.
package wav

import (
	"bytes"
	"encoding/binary"
)

// PCM16 locates interleaved little-endian samples, skipping optional RIFF chunks.
func PCM16(b []byte) (samples []byte, rate, channels int, ok bool) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return
	}
	le := binary.LittleEndian
	for b = b[12:]; len(b) >= 8; {
		id := string(b[:4])
		size := le.Uint32(b[4:])
		b = b[8:]
		// FFmpeg and eSpeak cannot patch the data length on a pipe.
		n := int(size)
		if id == "data" && (size == 0xffffffff || size == 0x7ffff000) {
			n = len(b)
		}
		if n < 0 || n > len(b) {
			return
		}
		switch id {
		case "fmt ":
			if n < 16 || le.Uint16(b[14:]) != 16 {
				return
			}
			// WAVE_FORMAT_EXTENSIBLE identifies PCM by its subformat GUID.
			const pcmGUID = "\x01\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
			if tag := le.Uint16(b); tag != 1 && (tag != 0xfffe || n < 40 || !bytes.Equal(b[24:40], []byte(pcmGUID))) {
				return
			}
			channels = int(le.Uint16(b[2:]))
			rate = int(le.Uint32(b[4:]))
		case "data":
			if rate <= 0 || channels == 0 || n == 0 || n%(channels*2) != 0 {
				return
			}
			return b[:n], rate, channels, true
		}
		b = b[n:]
		if n%2 == 1 && len(b) > 0 {
			b = b[1:]
		}
	}
	return
}
