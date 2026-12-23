package main

import (
	"fmt"
	"math"
)

func psnrBest(a, b []int16) (float64, int) {
	best := 0.0
	bestLag := 0
	for lag := -500; lag < 500; lag++ {
		var sum float64
		count := 0
		maxI := len(a)
		for j := 0; j < len(b); j++ {
			i := j + lag
			if i < 0 || i >= maxI { continue }
			d := float64(a[i]) - float64(b[j])
			sum += d * d
			count++
		}
		if count == 0 { continue }
		p := 10 * math.Log10(float64(math.MaxInt16*math.MaxInt16) / (sum / float64(count)))
		if p > best { best = p; bestLag = lag }
	}
	return best, bestLag
}

func psnrWav(aPath, bPath string) (float64, int, error) {
	a, err := parseWav(aPath); if err != nil { return 0, 0, err }
	b, err := parseWav(bPath); if err != nil { return 0, 0, err }
	if a.Rate != b.Rate { return 0, 0, fmt.Errorf("rate mismatch %d vs %d", a.Rate, b.Rate) }
	p, lag := psnrBest(a.Samples, b.Samples)
	return p, lag, nil
}
