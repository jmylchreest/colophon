package main

import (
	"fmt"
	"math"
	"os"

	opus "github.com/darui3018823/opus"
)

func psnr(a, b []int16) float64 {
	n := len(a)
	if len(b) < n { n = len(b) }
	var sum float64
	for i := 0; i < n; i++ {
		d := float64(a[i]) - float64(b[i])
		sum += d * d
	}
	psnr := 0.0
	var max = float64(math.MaxInt16)
	psnr = 10 * math.Log10(max*max / (sum/float64(n)))
	return psnr
}

func main() {
	if os.Args[1] == "opus48k" { main48k(); return }
	if os.Args[1] == "selawe" { mainSelawe(); return }
	if os.Args[1] == "16k" { main48k_16k(); return }
	if os.Args[1] == "pion" { mainPion(); return }
	if os.Args[1] == "shine" { mainShine(); return }
	if os.Args[1] == "flame" { mainFlame(); return }
	if os.Args[1] == "build" { mainBuild(); return }
	if os.Args[1] == "psnr" {
		p, lag, err := psnrWav(os.Args[2], os.Args[3])
		if err != nil { fmt.Println("err:", err); return }
		fmt.Printf("PSNR: %.1f dB (lag %d)\n", p, lag)
		return
	}

	w, err := parseWav(os.Args[1])
	if err != nil { fmt.Println("wav error:", err); return }
	fmt.Printf("WAV: rate=%d samples=%d duration=%.2fs\n", w.Rate, len(w.Samples), float64(len(w.Samples))/float64(w.Rate))

	sampleRate := w.Rate
	frameSize := sampleRate / 50

	// Use audio (music-ish?) or VoIP? For speech use VoIP
	enc, err := opus.NewEncoder(sampleRate, 1, opus.ApplicationAudio)
	if err != nil { fmt.Println("encoder:", err); return }
	_ = enc.SetBitrate(96000)

	// encode
	var packets [][]byte
	total := 0
	for off := 0; off < len(w.Samples); off += frameSize {
		end := off + frameSize
		if end > len(w.Samples) { end = len(w.Samples) }
		chunk := w.Samples[off:end]
		// pad
		padded := make([]int16, frameSize)
		copy(padded, chunk)
		pkt, err := enc.Encode(padded, frameSize)
		if err != nil { fmt.Println("encode err:", err); continue }
		packets = append(packets, pkt)
		total += len(pkt)
	}
	fmt.Printf("encoded: %d packets, %d bytes (%.1f kbps)\n", len(packets), total, float64(total*8)/float64(float64(len(w.Samples))/float64(sampleRate))/1000)

	// decode
	dec, err := opus.NewDecoder(sampleRate, 1)
	if err != nil { fmt.Println("decoder:", err); return }
	out := make([]int16, 0, len(w.Samples))
	for _, pkt := range packets {
		buf := make([]int16, frameSize)
		n, err := dec.Decode(pkt, buf)
		if err != nil { fmt.Println("decode err:", err); break }
		out = append(out, buf[:n]...)
	}
	fmt.Printf("decoded: %d samples\n", len(out))
	best := 0.0
	bestLag := 0
	for lag := -50; lag < 50; lag++ {
		// out[i] sampled corresponds to w[i+lag]? try: out[j] vs w[j-lag]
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
		psnr := 10 * math.Log10(math.MaxInt16 * math.MaxInt16 / (sum / float64(count)))
		if psnr > best { best = psnr; bestLag = lag }
	}
	fmt.Printf("PSNR (best lag %d): %.1f dB\n", bestLag, best)
}
