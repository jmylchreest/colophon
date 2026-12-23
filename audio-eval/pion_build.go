package main

import (
	"encoding/binary"
	"fmt"
	"os"

	"github.com/pion/opus"
)

const (
	frameSamples = 960  // 20 ms @ 48 kHz mono
	frameBytes   = 1920
)

func buildOpusFromWav(path, outPath string) ([]byte, error) {
	w, err := parseWav(path)
	if err != nil { return nil, err }
	enc, err := opus.NewEncoder(
		opus.WithSampleRate(48000),
		opus.WithChannels(1),
		opus.WithBitrate(96000),
		opus.WithApplication(opus.ApplicationAudio),
	)
	if err != nil { return nil, err }
	var packets [][]byte
	total := 0
	for off := 0; off < len(w.Samples); off += frameSamples {
		end := off + frameSamples
		if end > len(w.Samples) { end = len(w.Samples) }
		frame := make([]byte, frameBytes)
		for i := 0; i < frameSamples; i++ {
			src := int16(0)
			if off+i < len(w.Samples) { src = w.Samples[off+i] }
			if off+i >= len(w.Samples) { src = 0 }
			binary.LittleEndian.PutUint16(frame[i*2:], uint16(src))
		}
		out := make([]byte, 1275)
		n, err := enc.Encode(frame, out)
		if err != nil { return nil, fmt.Errorf("encode err: %w", err) }
		pkt := make([]byte, n)
		copy(pkt, out[:n])
		packets = append(packets, pkt)
		total += n
	}
	_ = total
	data := muxOggOpus(packets)
	if err := os.WriteFile(outPath, data, 0644); err != nil { return nil, err }
	return data, nil
}
