package build

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/pion/opus/pkg/oggreader"

	"github.com/jmylchreest/colophon/internal/generate"
)

// Use a non-integral number of frames so incorrect resampling and end padding
// are both audible in the comparison, even for the native 48 kHz path.
func TestEncodeOpusWrapsAndRoundTrips(t *testing.T) {
	for _, rate := range []int{8000, 16000, 22050, 24000, 32000, 44100, 48000, 96000, 192000} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			const amplitude = 12000
			tone := func(i, rate int) float64 { return amplitude * math.Sin(2*math.Pi*423*float64(i)/float64(rate)) }
			src := make([]int16, rate/4+17)
			for i := range src {
				src[i] = int16(tone(i, rate))
			}
			out, err := encodeOpus(src, rate)
			if err != nil {
				t.Fatal(err)
			}
			_, head, err := oggreader.NewWith(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if head.OutputGain != 0 || head.Channels != 1 || head.ChannelMap != 0 || head.SampleRate != uint32(rate) {
				t.Fatalf("incorrect Opus header: %+v", head)
			}
			decoded := decodeOpus(out)
			want := int(math.Round(float64(len(src)) * 48000 / float64(rate)))
			if len(decoded) != want {
				t.Fatalf("decoded %d samples, want %d", len(decoded), want)
			}
			// Do not search for the best lag. The container must compensate for
			// the codec delay so playback stays in step with transcripts.
			var sum float64
			for i, v := range decoded {
				diff := float64(v) - tone(i, 48000)
				sum += diff * diff
			}
			if rms := math.Sqrt(sum / float64(want)); rms > 1000 {
				t.Errorf("RMS error %.1f against 423 Hz source", rms)
			}
		})
	}
}

func TestOpusRejectsInvalidPCM(t *testing.T) {
	for _, rate := range []int{0, -1, 1, 999999} {
		if _, err := encodeOpus([]int16{123}, rate); err == nil {
			t.Errorf("accepted invalid rate %d", rate)
		}
	}
	if _, err := encodeOpus(nil, 16000); err == nil {
		t.Error("accepted empty audio")
	}
}

func TestOpusFinalFrame(t *testing.T) {
	for _, n := range []int{1, 840, 841, 960, 48000, 48001} {
		encoded, err := encodeOpus(make([]int16, n), 48000)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(decodeOpus(encoded)); got != n {
			t.Errorf("decoded %d samples for %d inputs", got, n)
		}
	}
}

func TestOggPeaksRejectDamagedPages(t *testing.T) {
	pcm := make([]int16, 320)
	pcm[160] = 12000
	b, err := encodeOpus(pcm, 16000)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := peaksFromOgg(b); !ok {
		t.Fatal("valid clip has no peaks")
	}
	for _, n := range []int{0, 10, 27, 28, 47, 50, len(b) - 1} {
		if _, ok := peaksFromOgg(b[:n]); ok {
			t.Errorf("accepted clip truncated at %d", n)
		}
	}
	b[len(b)-1] ^= 1
	if _, ok := peaksFromOgg(b); ok {
		t.Error("accepted corrupt checksum")
	}
}

// A 36 kHz input would otherwise alias to 12 kHz in the output.
func TestResampleAttenuatesAboveNyquist(t *testing.T) {
	pcm := make([]int16, 1920)
	for i := range pcm {
		pcm[i] = int16(12000 * math.Sin(2*math.Pi*36000*float64(i)/96000))
	}
	out := resampleTo48k(pcm, 96000)
	// Ignore the ramp at the first and last half window.
	for _, v := range out[16 : len(out)-16] {
		if v > 10 || v < -10 {
			t.Fatalf("aliased sample %d", v)
		}
	}
}

func TestEncodePCMPicksByOutput(t *testing.T) {
	// 16 kHz, enough samples to derive peaks ( >= waveformBuckets).
	src := make([]int16, 512)
	for i := range src {
		src[i] = int16((i%32 - 16) * 200)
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
