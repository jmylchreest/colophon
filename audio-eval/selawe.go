package main

import (
	"fmt"
	"math"
	"os"

	"github.com/selawe/go-opus-codec/opus"
)

func encodeDecodeSelawe(path string, bitrate int, application int) (float64, int, error) {
	w, err := parseWav(path)
	if err != nil { return 0, 0, err }
	frameSize := w.Rate / 50
	enc, err := opus.NewEncoder(w.Rate, 1, application)
	if err != nil { return 0, 0, err }
	_ = enc.SetBitrate(bitrate)
	_ = enc.SetComplexity(10)
	dec, err := opus.NewDecoder(w.Rate, 1)
	if err != nil { return 0, 0, err }
	var packets [][]byte
	total := 0
	for off := 0; off < len(w.Samples); off += frameSize {
		end := off + frameSize
		if end > len(w.Samples) { end = len(w.Samples) }
		chunk := w.Samples[off:end]
		padded := make([]int16, frameSize)
		copy(padded, chunk)
		buf := make([]byte, 1275)
		n, err := enc.Encode(padded, frameSize, buf)
		if err != nil { return 0, 0, fmt.Errorf("encode err: %w", err) }
		packets = append(packets, buf[:n])
		total += n
	}
	out := make([]int16, 0, len(w.Samples)+frameSize)
	for _, pkt := range packets {
		buf := make([]int16, frameSize)
		n, err := dec.Decode(pkt, buf, frameSize, false)
		if err != nil { return 0, 0, fmt.Errorf("decode err: %w", err) }
		out = append(out, buf[:n]...)
	}
	best := 0.0
	bestLag := 0
	for lag := -500; lag < 500; lag++ {
		var sum float64
		count := 0
		for j := 0; j < len(out); j++ {
			i := j + lag
			if i < 0 || i >= len(w.Samples) { continue }
			d := float64(w.Samples[i]) - float64(out[j])
			sum += d * d
			count++
		}
		if count == 0 { continue }
		p := 10 * math.Log10(float64(math.MaxInt16*math.MaxInt16) / (sum / float64(count)))
		if p > best { best = p; bestLag = lag }
	}
	fmt.Printf("  packets=%d bytes=%d kbps=%.1f decoded=%d samples lag=%d\n",
		len(packets), total, float64(total*8)/float64(float64(len(w.Samples))/float64(w.Rate))/1000, len(out), bestLag)
	return best, total, nil
}

func mainSelawe() {
	path := os.Args[2]
	for _, spec := range []struct{ application int; bitrate int; label string }{
		{opus.ApplicationVoIP, 48000, "voip-48kbps"},
		{opus.ApplicationAudio, 96000, "audio-96kbps"},
		{opus.ApplicationAudio, 64000, "audio-64kbps"},
	} {
		p, total, err := encodeDecodeSelawe(path, spec.bitrate, spec.application)
		if err != nil { fmt.Println(spec.label, "err:", err); continue }
		fmt.Printf("%s: PSNR=%.1f dB total=%d bytes\n", spec.label, p, total)
	}
}
