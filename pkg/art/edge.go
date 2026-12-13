package art

import (
	"image"
	"math"
)

// Compressed edges can look like a third ink, especially in a narrow
// gap between strokes. For a large background inversion, reconstruct
// those transitions from the two local inks before blending strength.
type edgePair struct{ ground, stroke *plane }

func luminance(c [3]float64) float64 { return .299*c[0] + .587*c[1] + .114*c[2] }

func edgeInks(planes []plane) *edgePair {
	var pair edgePair
	for i := range planes {
		p := &planes[i]
		if !p.populated {
			continue
		}
		if luminance(p.shift) < -120 && luminance(p.origin) > 195 && (pair.ground == nil || luminance(p.shift) < luminance(pair.ground.shift)) {
			pair.ground = p
		}
		if luminance(p.origin) < 75 && luminance(p.target) < 135 && (pair.stroke == nil || luminance(p.origin) < luminance(pair.stroke.origin)) {
			pair.stroke = p
		}
	}
	if pair.ground == nil || pair.stroke == nil {
		return nil
	}
	return &pair
}

// Only use the two-ink model where both inks are nearby. A strong
// neighbouring patch of a third colour protects real light details.
func (p *edgePair) correct(src *image.NRGBA, i int, coverage float64, delta *[3]float64) {
	a, b := p.ground, p.stroke
	if a.mask.Pix[i] == 255 || b.mask.Pix[i] == 255 {
		return
	}
	c := src.Pix[i*4:]
	v := [3]float64{float64(c[0]), float64(c[1]), float64(c[2])}
	t := min(1, max(0, (luminance(v)-luminance(b.origin))/(luminance(a.origin)-luminance(b.origin))))
	diff := 0.0
	for k, x := range v {
		diff = max(diff, math.Abs(x-(b.origin[k]+t*(a.origin[k]-b.origin[k]))))
	}
	if diff >= 79 {
		return
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	x, y := i%w, i/w
	var bg, ink, other float64
	const radius = 6
	for yy := max(0, y-radius); yy <= min(h-1, y+radius); yy++ {
		for xx := max(0, x-radius); xx <= min(w-1, x+radius); xx++ {
			j := yy*w + xx
			if src.Pix[4*j+3] == 0 {
				continue
			}
			dx, dy := xx-x, yy-y
			weight := 1 / float64(4+dx*dx+dy*dy)
			switch {
			case a.mask.Pix[j] >= 224:
				bg += weight
			case b.mask.Pix[j] >= 200:
				ink += weight
			case int(a.mask.Pix[j])+int(b.mask.Pix[j]) < 30:
				other += weight
			}
		}
	}
	if bg == 0 || ink == 0 {
		return
	}
	mix := min(1, bg/.2, ink/.2, (79-diff)/18) * max(0, min(1, 1.45-2*other/(bg+ink)))
	for k, x := range v {
		shift := b.target[k] + t*(a.target[k]-b.target[k]) - x
		delta[k] += mix * (coverage*shift - delta[k])
	}
}
