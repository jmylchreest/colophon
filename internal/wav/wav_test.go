package wav

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFinalizePCM16(t *testing.T) {
	// A padded chunk moves the stereo sample data away from the usual offset.
	want := []byte("RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00" +
		"\x22\x56\x00\x00\x88\x58\x01\x00\x04\x00\x10\x00" +
		"JUNK\x01\x00\x00\x00X\x00data\x04\x00\x00\x00\x42\x00\x24\x00")
	le := binary.LittleEndian
	le.PutUint32(want[4:], uint32(len(want)-8))
	for _, tc := range []struct {
		name       string
		riff, data uint32
	}{
		{"ffmpeg", 0xffffffff, 0xffffffff},
		{"espeak", 0x7ffff024, 0x7ffff000},
		{"riff only", 0xffffffff, 4},
		{"complete", uint32(len(want) - 8), 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := bytes.Clone(want)
			le.PutUint32(in[4:], tc.riff)
			le.PutUint32(in[len(in)-8:], tc.data)
			got, err := FinalizePCM16(in)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("got %x, %v, want %x", got, err, want)
			}
			if le.Uint32(in[4:]) != tc.riff || le.Uint32(in[len(in)-8:]) != tc.data {
				t.Fatal("input WAV changed")
			}
		})
	}
}

func TestPCM16StreamLengths(t *testing.T) {
	for _, tc := range []struct {
		size  uint32
		valid bool
	}{
		{2, true}, {0xffffffff, true}, {0x7ffff000, true}, {4, false}, {0, false}, {1, false},
	} {
		b := []byte("RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
			"\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data....\x42\x00")
		binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
		binary.LittleEndian.PutUint32(b[40:], tc.size)
		samples, rate, ch, ok := PCM16(b)
		if ok != tc.valid || ok && (len(samples) != 2 || samples[0] != 66 || rate != 22050 || ch != 1) {
			t.Errorf("size %#x: got %x at %d Hz, channels %d, valid %t", tc.size, samples, rate, ch, ok)
		}
	}
}

func TestExtensiblePCM(t *testing.T) {
	// Stereo recordings can use the extensible header even with 16-bit samples.
	b := []byte("RIFF....WAVEfmt \x28\x00\x00\x00\xfe\xff\x02\x00" +
		"\x22\x56\x00\x00\x88\x58\x01\x00\x04\x00\x10\x00" +
		"\x16\x00\x10\x00\x03\x00\x00\x00" +
		"\x01\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71" +
		"data\x04\x00\x00\x00\x42\x00\x24\x00")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	if samples, _, ch, ok := PCM16(b); !ok || ch != 2 || len(samples) != 4 {
		t.Fatal("rejected extensible stereo PCM")
	}
	b[44] = 3
	if _, _, _, ok := PCM16(b); ok {
		t.Fatal("accepted floating-point subformat")
	}
}

func TestPCM16RejectsInvalidRIFFBounds(t *testing.T) {
	b := []byte("RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x42\x00")
	for _, size := range []uint32{0, 4, uint32(len(b) - 10), uint32(len(b) - 6)} {
		binary.LittleEndian.PutUint32(b[4:], size)
		if _, _, _, ok := PCM16(b); ok {
			t.Errorf("accepted incorrect RIFF size %d", size)
		}
		if _, err := FinalizePCM16(b); err == nil {
			t.Errorf("passed through incorrect RIFF size %d", size)
		}
	}
}

func TestPCM16ChecksEveryChunk(t *testing.T) {
	header := []byte("RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00")
	data := []byte("data\x02\x00\x00\x00\x42\x00")
	for _, tc := range []struct {
		name  string
		tail  []byte
		valid bool
	}{
		{"short data length", make([]byte, 638), false},
		{"extra zeros", make([]byte, 8), false},
		{"second data", data, false},
		{"second format", header[12:], false},
		{"truncated header", []byte("LIST"), false},
		{"truncated payload", []byte("JUNK\x04\x00\x00\x00XX"), false},
		{"missing padding", []byte("JUNK\x01\x00\x00\x00x"), false},
		{"padded metadata", []byte("JUNK\x01\x00\x00\x00x\x00LIST\x04\x00\x00\x00INFO"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := bytes.Join([][]byte{header, data, tc.tail}, nil)
			binary.LittleEndian.PutUint32(in[4:], uint32(len(in)-8))
			samples, _, _, ok := PCM16(in)
			if ok != tc.valid || ok && !bytes.Equal(samples, data[8:]) || !ok && samples != nil {
				t.Errorf("valid=%v samples=%x", ok, samples)
			}
			if _, err := FinalizePCM16(in); (err == nil) != tc.valid {
				t.Errorf("finalized with error %v", err)
			}
		})
	}
}

func TestPCM16RejectsInconsistentFormat(t *testing.T) {
	good := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x42\x00")
	for _, off := range []int{28, 32} {
		b := bytes.Clone(good)
		b[off]++
		if _, _, _, ok := PCM16(b); ok {
			t.Errorf("accepted inconsistent PCM byte rate or block alignment at offset %d", off)
		}
	}
}
