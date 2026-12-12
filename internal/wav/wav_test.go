package wav

import (
	"encoding/binary"
	"testing"
)

func TestPCM16StreamLengths(t *testing.T) {
	for _, tc := range []struct {
		size  uint32
		valid bool
	}{
		{2, true}, {0xffffffff, true}, {0x7ffff000, true}, {4, false}, {0, false}, {1, false},
	} {
		b := []byte("RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
			"\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data....\x42\x00")
		binary.LittleEndian.PutUint32(b[40:], tc.size)
		samples, rate, ch, ok := PCM16(b)
		if ok != tc.valid || ok && (len(samples) != 2 || samples[0] != 66 || rate != 22050 || ch != 1) {
			t.Errorf("size %#x: got %x at %d Hz, channels %d, valid %t", tc.size, samples, rate, ch, ok)
		}
	}
}
