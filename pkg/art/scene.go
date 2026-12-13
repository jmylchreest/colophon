package art

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Scene holds reusable grayscale estimates, independent of the destination
// palette. Shadow measures lost brightness. The other channels are coverage.
type Scene struct {
	Exterior, Shadow, Interior *image.Gray
}

// Effects controls local compositing. Nil Shadow leaves shadows alone.
// A non-nil zero flattens them. One retains the measured loss of light.
type Effects struct {
	Background color.RGBA
	Cleanup    float64
	Shadow     *float64
	Interior   float64
}

// DetectScene estimates a flat exterior, cast shadows and enclosed areas
// similar to the ground. It assumes a clear margin and cannot distinguish
// objects with the same colour. Inspect the masks before enabling effects.
func DetectScene(master image.Image) (Scene, error) {
	im, err := copyImage(master)
	if err != nil {
		return Scene{}, err
	}
	return detect(im), nil
}

func distanceRGB(a, b []byte) float64 {
	var sum int
	for k := 0; k < 3; k++ {
		d := int(a[k]) - int(b[k])
		sum += d * d
	}
	return math.Sqrt(float64(sum))
}
func brightness(p []byte) float64 {
	return .299*float64(p[0]) + .587*float64(p[1]) + .114*float64(p[2])
}

func detect(im *image.NRGBA) Scene {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	n := w * h
	at := func(i int) []byte { return im.Pix[4*i : 4*i+4] }
	s := Scene{image.NewGray(im.Rect), image.NewGray(im.Rect), image.NewGray(im.Rect)}
	out, shadow, inside := s.Exterior.Pix, s.Shadow.Pix, s.Interior.Pix
	var hist [3][256]int
	border := func(visit func(int)) {
		for x := 0; x < w; x++ {
			visit(x)
			visit(n - w + x)
		}
		for y := 0; y < h; y++ {
			visit(y * w)
			visit(y*w + w - 1)
		}
	}
	border(func(i int) {
		for k := range hist {
			hist[k][at(i)[k]]++
		}
	})
	ground := make([]byte, 3)
	for k, channel := range hist {
		total := 0
		for value, count := range channel {
			total += count
			if total > w+h {
				ground[k] = byte(value)
				break
			}
		}
	}
	// Estimate high-frequency noise from adjacent border samples. A
	// median resists isolated transitions into foreground objects. Cap
	// the radius and require broad agreement with the border colour.
	var differences [256]int
	border(func(i int) {
		j := i + 1
		if i%w == 0 || i%w == w-1 {
			j = i + w
			if j >= n {
				j = i - w
			}
		}
		if j >= 0 && j < n {
			differences[min(255, int(distanceRGB(at(i), at(j))))]++
		}
	})
	radius := 21.
	total := 0
	for d, count := range differences {
		total += count
		if total > w+h {
			radius = min(105., max(21., 3.25*float64(d)))
			break
		}
	}
	neighbours := func(i int, visit func(int)) {
		if i >= w {
			visit(i - w)
		}
		if i < n-w {
			visit(i + w)
		}
		if i%w > 0 {
			visit(i - 1)
		}
		if i%w < w-1 {
			visit(i + 1)
		}
	}
	// Flood from the margin. A disconnected clock face must not become sky.
	queue := make([]int32, 0, min(n, 65536))
	visit := func(i int) {
		if out[i] == 0 && at(i)[3] == 255 && distanceRGB(at(i), ground) < radius {
			out[i] = 255
			queue = append(queue, int32(i))
		}
	}
	border(visit)
	if len(queue) < w+h {
		return s
	}
	for j := 0; j < len(queue); j++ {
		neighbours(int(queue[j]), visit)
	}
	// Find broad, smooth, darker regions near either side of the print.
	// Reject thin strokes and highly saturated objects. Leave a small gap
	// for antialiasing and grow back into it after connected-component tests.
	level := max(1, brightness(ground))
	seen := make([]bool, n)
	for i := range seen {
		p := at(i)
		v := brightness(p) / level
		seen[i] = out[i] != 0 || p[3] != 255 || v < .15 || v > .96 || max(p[0], p[1], p[2])-min(p[0], p[1], p[2]) > 115
		if seen[i] {
			continue
		}
		for _, d := range []int{-2, 2, -2 * w, 2 * w} {
			j := i + d
			if j >= 0 && j < n && (d == 2*w || d == -2*w || i/w == j/w) && distanceRGB(p, at(j)) > 23 {
				seen[i] = true
				break
			}
		}
	}
	loss := func(i int) byte { return byte(255 * min(.72, max(0., 1-brightness(at(i))/level))) }
	for i := range seen {
		if seen[i] {
			continue
		}
		queue = append(queue[:0], int32(i))
		seen[i] = true
		near := false
		for j := 0; j < len(queue); j++ {
			z := int(queue[j])
			x := z % w
			if x <= w/7 || w-1-x <= w/7 {
				near = true
			}
			neighbours(z, func(k int) {
				if !seen[k] && distanceRGB(at(k), at(z)) < 19 {
					seen[k] = true
					queue = append(queue, int32(k))
				}
			})
		}
		if near && len(queue) >= max(16, n/350) {
			for _, z := range queue {
				shadow[z] = loss(int(z))
			}
		}
	}
	frontier := queue[:0]
	for i, v := range shadow {
		if v > 0 {
			frontier = append(frontier, int32(i))
		}
	}
	start := 0
	for step := 0; step < 4; step++ {
		end := len(frontier)
		for _, z := range frontier[start:end] {
			neighbours(int(z), func(k int) {
				if out[k] == 0 && shadow[k] == 0 && at(k)[3] == 255 && distanceRGB(at(k), at(int(z))) < 48 {
					if value := loss(k); value > 0 {
						shadow[k] = value
						frontier = append(frontier, int32(k))
					}
				}
			})
		}
		start = end
	}
	for i := range inside {
		if out[i] == 0 && shadow[i] == 0 {
			inside[i] = byte(255 * min(1., max(0., (76-distanceRGB(at(i), ground))/50)))
		}
	}
	return s
}

// Composite applies selected scene effects to a new copy of the recoloured
// image. Only enabled masks are needed. Source alpha is never adjusted.
func Composite(master, corrected image.Image, s Scene, e Effects) (*image.NRGBA, error) {
	src, err := copyImage(master)
	if err != nil {
		return nil, err
	}
	dst, err := copyImage(corrected)
	if err != nil {
		return nil, err
	}
	if src.Rect != dst.Rect {
		return nil, fmt.Errorf("different image dimensions")
	}
	if err := applyScene(src, dst, s, e); err != nil {
		return nil, err
	}
	return dst, nil
}
func applyScene(src, dst *image.NRGBA, s Scene, e Effects) error {
	if !(e.Cleanup >= 0 && e.Cleanup <= 1) || !(e.Interior >= 0 && e.Interior <= 1) || e.Shadow != nil && !(*e.Shadow >= 0 && *e.Shadow <= 1) {
		return fmt.Errorf("scene strength must be between 0 and 1")
	}
	valid := func(m *image.Gray) bool { return m != nil && m.Rect.Size() == src.Rect.Size() }
	if e.Cleanup > 0 && !valid(s.Exterior) || e.Shadow != nil && !valid(s.Shadow) || e.Interior > 0 && !valid(s.Interior) {
		return fmt.Errorf("missing or invalid scene mask")
	}
	bg := [3]byte{e.Background.R, e.Background.G, e.Background.B}
	for y := 0; y < src.Rect.Dy(); y++ {
		for x := 0; x < src.Rect.Dx(); x++ {
			i := src.PixOffset(x, y)
			a, b := src.Pix[i:], dst.Pix[i:]
			if b[3] == 0 {
				continue
			}
			weight := func(m *image.Gray) float64 { return float64(m.GrayAt(x+m.Rect.Min.X, y+m.Rect.Min.Y).Y) / 255 }
			if e.Interior > 0 {
				w := e.Interior * weight(s.Interior)
				for k := range bg {
					b[k] = byte(math.Round(float64(b[k])*(1-w) + float64(a[k])*w))
				}
			}
			if e.Cleanup > 0 {
				w := e.Cleanup * weight(s.Exterior)
				for k, v := range bg {
					b[k] = byte(math.Round(float64(b[k])*(1-w) + float64(v)*w))
				}
			}
			if e.Shadow != nil {
				if d := weight(s.Shadow); d > 0 {
					for k, v := range bg {
						b[k] = byte(math.Round(float64(v) * (1 - d*(*e.Shadow))))
					}
				}
			}
		}
	}
	return nil
}

// SceneMasks returns exterior, shadow and interior PNGs from one master.
func SceneMasks(master []byte) (map[string][]byte, error) {
	im, err := decode(master)
	if err != nil {
		return nil, err
	}
	s := detect(im)
	return encodeMasks(map[string]*image.Gray{"exterior": s.Exterior, "shadow": s.Shadow, "interior": s.Interior})
}

// RenderScene combines palette rendering and local effects in a single PNG pass.
func RenderScene(master []byte, masks, scene map[string][]byte, target Palette, strength, contrast float64, e Effects) ([]byte, error) {
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	if err := Validate(target); err != nil {
		return nil, err
	}
	m, err := decodeMasks(masks, roles(target), src.Rect)
	if err != nil {
		return nil, err
	}
	planes, err := decodeMasks(scene, []string{"exterior", "shadow", "interior"}, src.Rect)
	if err != nil {
		return nil, err
	}
	dst, err := copyImage(src)
	if err != nil {
		return nil, err
	}
	if err := render(dst, m, target, strength, contrast, len(masks)); err != nil {
		return nil, err
	}
	if strength > 0 {
		if err := applyScene(src, dst, Scene{planes["exterior"], planes["shadow"], planes["interior"]}, e); err != nil {
			return nil, err
		}
	}
	return encode(dst)
}
