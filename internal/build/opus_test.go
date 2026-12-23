package build

import (
	"math"
	"testing"

	"github.com/jmylchreest/colophon/internal/generate"
)

// TestEncodeOpusWrapsAndRoundTrips: a 48 kHz-ish payload from a 16 kHz source must encode to a
// valid Ogg Opus stream that decodes back (via pion/opus) to mono 48 kHz samples.
func TestEncodeOpusWrapsAndRoundTrips(t *testing.T) {
	// 16000-sample source, 16 kHz (a little more than a second).
	src := make([]int16, 16000)
	for i := range src {
		src[i] = int16(math.Sin(float64(i)*0.02) * 12000)
	}
	out, err := encodeOpus(src, 16000)
	if err != nil {
		t.Fatalf("encodeOpus: %v", err)
	}
	if string(out[:4]) != "OggS" {
		t.Fatalf("must start with OggS magic; got %q", out[:4])
	}
	decoded := decodeOpus(out)
	if len(decoded) == 0 {
		t.Fatal("decodeOpus returned no samples")
	}
	pcm48 := upsampleTo48k(src, 16000)
	// encoder lookahead: try lags around the expected offset
	best := 0.0
	for lag := -500; lag < 500; lag++ {
		var sum float64
		count := 0
		for j := 0; j < len(decoded); j++ {
			i := j + lag
			if i < 0 || i >= len(pcm48) { continue }
			diff := float64(decoded[j]) - float64(pcm48[i])
			sum += diff * diff
			count++
		}
		if count == 0 { continue }
		p := 10 * math.Log10(float64(32768*32768) / (sum / float64(count)))
		if p > best { best = p }
	}
	t.Logf("PSNR (best lag): %.2f dB", best)
	if best < 35 {
		t.Errorf("decoded PSNR too low (%.1f dB) — regression in Ogg Opus path", best)
	}
}

// TestEncodePCMPicksByOutput: wav default and ogg delivery.
func TestEncodePCMPicksByOutput(t *testing.T) {
	// 16 kHz, enough samples to derive peaks ( >= waveformBuckets).
	src := make([]int16, 512)
	for i := range src {
		src[i] = int16((i % 32 - 16) * 200)
	}
	settings := generate.SpeechSettings{Output: "ogg"}
	out, err := encodePCM(settings, src, 16000)
	if err != nil {
		t.Fatalf("encodePCM ogg: %v", err)
	}
	if string(out[:4]) != "OggS" {
		t.Fatalf("ogg must start with OggS; got %q", out[:4])
	}
	settings.Output = "wav"
	out, err = encodePCM(settings, src, 16000)
	if err != nil {
		t.Fatalf("encodePCM wav: %v", err)
	}
	if string(out[:4]) != "RIFF" {
		t.Fatalf("wav must start with RIFF; got %q", out[:4])
	}
}
