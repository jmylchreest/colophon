package main

import (
	"fmt"
	"math"
	"os"

	opus "github.com/darui3018823/opus"
)

func main48k_16k() {
	path := os.Args[2]
	w, err := parseWav(path)
	if err != nil { fmt.Println("err:", err); return }
	frameSize := w.Rate / 50
	for _, spec := range []struct{ application opus.Application; bitrate int; label string }{
		{opus.ApplicationVOIP, 96000, "voip-96kbps"},
		{opus.ApplicationVOIP, 48000, "voip-48kbps"},
		{opus.ApplicationAudio, 96000, "audio-96kbps"},
	} {
		// 16k directly
		enc, err := opus.NewEncoder(w.Rate, 1, spec.application)
		if err != nil { fmt.Println(spec.label, "err:", err); continue }
		_ = enc.SetBitrate(spec.bitrate)
		var packets [][]byte
		total := 0
		for off := 0; off < len(w.Samples); off += frameSize {
			end := off + frameSize
			if end > len(w.Samples) { end = len(w.Samples) }
			chunk := w.Samples[off:end]
			padded := make([]int16, frameSize)
			copy(padded, chunk)
			pkt, err := enc.Encode(padded, frameSize)
			if err != nil { fmt.Println(spec.label, "encode err:", err); continue }
			packets = append(packets, pkt)
			total += len(pkt)
		}
		dec, err := opus.NewDecoder(w.Rate, 1)
		if err != nil { fmt.Println(spec.label, "dec err:", err); continue }
		out := make([]int16, 0, len(w.Samples)+frameSize)
		for _, pkt := range packets {
			buf := make([]int16, frameSize)
			n, err := dec.Decode(pkt, buf)
			if err != nil { fmt.Println(spec.label, "decode err:", err); continue }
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
		fmt.Printf("%s: PSNR=%.1f dB kbps=%.1f decoded=%d lag=%d\n", spec.label, best, float64(total*8)/float64(float64(len(w.Samples))/float64(w.Rate))/1000, len(out), bestLag)
	}
}
