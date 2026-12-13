package art

import (
	"image"
	"math"
)

// restoreInk takes back some of the lightening applied to originally
// dark strokes. Use the corrected neighbourhood, so the same ink stays
// visible on dark ground and gains definition against light paper.
// The sliding box costs O(pixels) regardless of stroke scale.
func restoreInk(im *image.NRGBA, original []byte, amount float64) {
	width, height := im.Rect.Dx(), im.Rect.Dy()
	radius := min(24, max(4, min(width, height)/80))
	bright := make([]uint8, width*height)
	for i := range bright {
		p := im.Pix[4*i:]
		y := (77*int(p[0]) + 150*int(p[1]) + 29*int(p[2])) >> 8
		bright[i] = uint8(min(255, max(0, (y-104)*3)) * int(p[3]) / 255)
	}
	columns := make([]int, width)
	update := func(y, sign int) {
		if y >= 0 && y < height {
			for x, v := range bright[width*y : width*(y+1)] {
				columns[x] += sign * int(v)
			}
		}
	}
	for y := 0; y < radius; y++ {
		update(y, 1)
	}
	for y := 0; y < height; y++ {
		update(y+radius, 1)
		update(y-radius-1, -1)
		countY := min(height, y+radius+1) - max(0, y-radius)
		sum := 0
		for _, v := range columns[:min(radius, width)] {
			sum += v
		}
		for x := 0; x < width; x++ {
			if x+radius < width {
				sum += columns[x+radius]
			}
			if x > radius {
				sum -= columns[x-radius-1]
			}
			i := 4 * (y*width + x)
			a, b := original[i:], im.Pix[i:]
			if b[3] == 0 || sum == 0 {
				continue
			}
			countX := min(width, x+radius+1) - max(0, x-radius)
			// Ramp from 3% to 28% local light coverage. Keep isolated
			// highlights from darkening a whole patch of hatching.
			coverage := float64(sum) / float64(255*countY*countX)
			context := min(1, max(0, (coverage-.03)/.25))
			luma := (77*int(a[0]) + 150*int(a[1]) + 29*int(a[2])) >> 8
			ink := min(1, max(0, float64(125-luma)/60))
			w := amount * context * ink
			for k := 0; k < 3; k++ {
				if b[k] > a[k] {
					b[k] -= uint8(math.Round(w * float64(b[k]-a[k])))
				}
			}
		}
	}
}
