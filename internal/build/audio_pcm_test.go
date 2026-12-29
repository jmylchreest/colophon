package build

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/jmylchreest/colophon/internal/generate"
)

func TestPrepareSpeechPCMFromPipe(t *testing.T) {
	// The first samples spell "ID3". Once extracted from a valid WAV,
	// they should be treated as samples even if they resemble a file header.
	want := encodeWAV([]int16{0x4449, 0x0033, 10, 20}, 24000)
	pipe := bytes.Clone(want)
	binary.LittleEndian.PutUint32(pipe[4:], 0xffffffff)
	binary.LittleEndian.PutUint32(pipe[40:], 0xffffffff)
	for _, tc := range []struct {
		source, output string
		data           []byte
	}{
		{"wav", "wav", pipe},
		{"wav", "source", pipe},
		{"raw", "wav", pipe[44:]},
	} {
		s := generate.SpeechSettings{Source: tc.source, Output: tc.output}
		res := generate.SpeechResult{Source: tc.source, SampleRate: 24000, Bytes: tc.data}
		got, _, err := prepareSpeech(s, res)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s to %s: got %x, %v, want %x", tc.source, tc.output, got, err, want)
		}
	}
}
