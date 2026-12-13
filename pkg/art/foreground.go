package art

import "image"

// restoreForeground limits the loss of foreground tones when a light
// background becomes dark. The background ink can also cover part of a
// differently coloured subject. Keep the new hue on deliberate accent fills.
func (t *Tuner) restoreForeground(dst *image.NRGBA, role string, light, amount float64) {
	if role == "" {
		role = "sky"
	}
	ground := t.masks[role]
	if ground == nil {
		return
	}
	unit := func(x float64) float64 { return max(0, min(1, x)) }
	for i, coverage := range ground.Pix {
		if t.scene.Exterior.Pix[i] != 0 || t.scene.Shadow.Pix[i] != 0 {
			continue
		}
		p, q := t.src.Pix[4*i:], dst.Pix[4*i:]
		if p[3] == 0 {
			continue
		}
		y, z := brightness(p), brightness(q)
		// Preserve background through openings, including a second backdrop
		// inside a decorative frame. Avoid lifting ground-coloured highlights.
		fg := unit((distanceRGB(p, t.facts.ground) - 26) / 30)
		fg *= 1 - unit((float64(coverage)-180)/65)*unit((y-158)/35)
		// Re-darkening a stroke already close to the ground can hide it.
		if y < z {
			// Hatching next to light fills still needs deep ink. Look at
			// the unmodified source so scan order cannot affect the result.
			support := unit((z - light - 40) / 55)
			if support < 1 && fg > 0 {
				w, h := dst.Rect.Dx(), dst.Rect.Dy()
				x, y0 := i%w, i/w
				for _, step := range [][2]int{{-3, 0}, {3, 0}, {0, 3}, {0, -3}} {
					xx, yy := x+step[0], y0+step[1]
					if xx < 0 || xx >= w || yy < 0 || yy >= h {
						continue
					}
					j := yy*w + xx
					if t.scene.Exterior.Pix[j] == 0 && ground.Pix[j] < 160 {
						support = max(support, unit((brightness(t.src.Pix[4*j:])-80)/65))
					}
				}
			}
			fg *= support
		}
		if fg == 0 {
			continue
		}
		// If a bright detail has collapsed into the dark ground, recover
		// some original colour as well as brightness. Taper into the transition.
		blend := unit((y-z-55)/80) * unit(float64(coverage)/70) * unit((y-90)/55)
		for k := 0; k < 3; k++ {
			v := float64(q[k])
			delta := (y-z)*(1-blend) + (float64(p[k])-v)*blend
			q[k] = byte(min(255., max(0., v+amount*fg*delta)) + .5)
		}
	}
}
