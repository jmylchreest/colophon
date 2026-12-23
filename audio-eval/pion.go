package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/pion/opus"
)

func encodeDecodePion(path string, bitrate int) (float64, int, error) {
	w, err := parseWav(path)
	if err != nil { return 0, 0, err }
	frameSamples := w.Rate / 50 // 20ms
	frameBytes := frameSamples * 2
	enc, err := opus.NewEncoder(opus.WithSampleRate(w.Rate), opus.WithChannels(1), opus.WithBitrate(bitrate), opus.WithApplication(opus.ApplicationAudio))
	if err != nil { return 0, 0, err }
	var packets [][]byte
	total := 0
	for off := 0; off < len(w.Samples); off += frameSamples {
		end := off + frameSamples
		if end > len(w.Samples) { end = len(w.Samples) }
		chunk := w.Samples[off:end]
		padded := make([]int16, frameSamples)
		copy(padded, chunk)
		frame := make([]byte, frameBytes)
		for i := 0; i < frameSamples; i++ {
			binary.LittleEndian.PutUint16(frame[i*2:], uint16(padded[i]))
		}
		out := make([]byte, 1275)
		n, err := enc.Encode(frame, out)
		if err != nil { return 0, 0, fmt.Errorf("encode err: %w", err) }
		packets = append(packets, out[:n])
		total += n
	}
	dec, err := opus.NewDecoderWithOutput(w.Rate, 1)
	if err != nil { return 0, 0, err }
	outBuf := make([]int16, frameSamples)
	samples := make([]int16, 0, len(w.Samples)+frameSamples)
	for _, pkt := range packets {
		n, err := dec.DecodeToInt16(pkt, outBuf)
		if err != nil { return 0, 0, fmt.Errorf("decode err: %w", err) }
		samples = append(samples, outBuf[:n]...)
	}
	best := 0.0
	bestLag := 0
	for lag := -500; lag < 500; lag++ {
		var sum float64
		count := 0
		for j := 0; j < len(samples); j++ {
			i := j + lag
			if i < 0 || i >= len(w.Samples) { continue }
			d := float64(w.Samples[i]) - float64(samples[j])
			sum += d * d
			count++
		}
		if count == 0 { continue }
		p := 10 * math.Log10(float64(math.MaxInt16*math.MaxInt16) / (sum / float64(count)))
		if p > best { best = p; bestLag = lag }
	}
	fmt.Printf("  packets=%d bytes=%d kbps=%.1f decoded=%d samples lag=%d\n",
		len(packets), total, float64(total*8)/float64(float64(len(w.Samples))/float64(w.Rate))/1000, len(samples), bestLag)
	return best, total, nil
}

func mainPion() {
	path := os.Args[2]
	for _, spec := range []struct{ bitrate int; label string }{
		{96000, "audio-96kbps"},
		{48000, "audio-48kbps"},
	} {
		p, total, err := encodeDecodePion(path, spec.bitrate)
		if err != nil { fmt.Println(spec.label, "err:", err); continue }
		fmt.Printf("%s: PSNR=%.1f dB total=%d bytes\n", spec.label, p, total)
	}
}
