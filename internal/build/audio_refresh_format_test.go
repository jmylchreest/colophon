package build

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func TestInvalidNativeAudioRefreshKeepsRecording(t *testing.T) {
	wav := wavBytes()
	shortRIFF := bytes.Clone(wav)
	binary.LittleEndian.PutUint32(shortRIFF[4:], 4)
	frame := append([]byte{0xff, 0xfb, 0x90, 0xc4}, make([]byte, 413)...)
	info := bytes.Clone(frame)
	copy(info[21:], "Info")

	for _, tc := range []struct {
		source    string
		good, bad []byte
	}{
		{"mp3", frame, info},
		{"wav", wav, shortRIFF},
	} {
		t.Run(tc.source, func(t *testing.T) {
			ar, job := speechJob(t, tc.source, "source")
			gen := &nativeSpeech{}
			gen.result.Source, gen.result.Bytes = tc.source, tc.good
			withSpeechGen(job.rs, gen)
			if first := ar.produce(job, time.Unix(1, 0)); !bytes.Equal(first.bytes, tc.good) {
				t.Fatalf("initial recording failed: %v", first.logArgs)
			}
			meta := read(t, job.cache+".json")
			job.force = true
			gen.result.Bytes = tc.bad
			got := ar.produce(job, time.Unix(2, 0))
			if gen.calls != 2 || !bytes.Equal(got.bytes, tc.good) || read(t, job.cache) != string(tc.good) || read(t, job.cache+".json") != meta {
				t.Fatalf("refresh lost the previous clip or metadata: %v", got.logArgs)
			}
		})
	}
}
