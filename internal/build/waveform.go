package build

import (
	"encoding/binary"
	"math"

	"github.com/jmylchreest/colophon/internal/wav"
)

// waveformBuckets is how many amplitude bars a precomputed waveform carries — enough detail
// for a header-width visual without bloating the sidecar. The peaks are spaced uniformly
// across the whole clip, so bar i maps linearly to time (i/N)·duration for accurate scrubbing.
const waveformBuckets = 120

// peaksFromWAV reads 16-bit PCM from a RIFF/WAVE file (for recorded .wav attachments),
// averaging channels to mono. Other recorded formats return ok=false → live visualiser.
func peaksFromWAV(b []byte) ([]float64, bool) {
	data, _, channels, ok := wav.PCM16(b)
	if !ok {
		return nil, false
	}
	return peaksFromSamples(wavSamples(data, channels))
}

func peaksFromSamples(samples []int16) ([]float64, bool) {
	if len(samples) < waveformBuckets {
		return nil, false
	}
	peaks := make([]float64, waveformBuckets)
	per := float64(len(samples)) / float64(waveformBuckets)
	var maxPeak float64
	for i := range peaks {
		lo, hi := int(float64(i)*per), int(float64(i+1)*per)
		var m int
		for _, s := range samples[lo:hi] {
			v := int(s)
			if v < 0 {
				v = -v
			}
			if v > m {
				m = v
			}
		}
		peaks[i] = float64(m)
		if peaks[i] > maxPeak {
			maxPeak = peaks[i]
		}
	}
	if maxPeak == 0 {
		return nil, false
	}
	for i := range peaks {
		peaks[i] = math.Round(peaks[i]/maxPeak*1000) / 1000 // normalise + trim precision for a small sidecar
	}
	return peaks, true
}

func wavSamples(data []byte, channels int) []int16 {
	frame := 2 * channels
	out := make([]int16, 0, len(data)/frame)
	for i := 0; i+frame <= len(data); i += frame {
		sum := 0
		for c := 0; c < channels; c++ {
			sum += int(int16(binary.LittleEndian.Uint16(data[i+c*2:])))
		}
		out = append(out, int16(sum/channels))
	}
	return out
}
