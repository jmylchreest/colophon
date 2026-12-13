// Package art separates palette roles on an original print and recolours
// them from saved grayscale PNG masks without another model request.
package art

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"regexp"
	"sort"
)

// Palette associates a stable ink name with an sRGB hex colour.
type Palette map[string]string

var validRole = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

// Validate checks the palette before generation or file creation.
func Validate(p Palette) error {
	if len(p) == 0 || len(p) > 16 {
		return fmt.Errorf("expected 1 to 16 palette roles")
	}
	for role, v := range p {
		if !validRole.MatchString(role) {
			return fmt.Errorf("invalid palette role %q", role)
		}
		if len(v) != 7 || v[0] != '#' {
			return fmt.Errorf("expected #RRGGBB for %s", role)
		}
		if _, err := hex.DecodeString(v[1:]); err != nil {
			return fmt.Errorf("invalid colour for %s: %w", role, err)
		}
	}
	return nil
}
func roles(p Palette) []string {
	names := make([]string, 0, len(p))
	for name := range p {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func decode(data []byte) (*image.NRGBA, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16_777_216/cfg.Height {
		return nil, fmt.Errorf("unsupported master dimensions %dx%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if n, ok := src.(*image.NRGBA); ok {
		return n, nil
	}
	out := image.NewNRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out, nil
}
func encode(im image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, im)
	return b.Bytes(), err
}

// Compare chromatic pixels mainly by hue. This lets a pale mauve
// swatch match a dark violet ink without also selecting white paper.
type swatch struct{ l, x, y, ch float64 }

func describe(rgb []byte) swatch {
	r, g, b := float64(rgb[0]), float64(rgb[1]), float64(rgb[2])
	x, y := r-(g+b)/2, (g-b)*0.8660254
	return swatch{.299*r + .587*g + .114*b, x, y, math.Sqrt(x*x + y*y)}
}
func distance(a, b swatch) float64 {
	dl, dc := a.l-b.l, a.ch-b.ch
	hue := a.ch*b.ch - a.x*b.x - a.y*b.y
	return dl*dl + dc*dc*.55 + 4*hue
}

// Masks creates reusable soft ink separations. Names absent from the
// destination palette remain protected during rendering.
func Masks(master []byte, source Palette) (map[string][]byte, error) {
	if err := Validate(source); err != nil {
		return nil, err
	}
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	return encodeMasks(separate(src, source))
}

// MasksImage separates an image into tightly packed, zero-origin grayscale masks.
func MasksImage(master image.Image, source Palette) (map[string]*image.Gray, error) {
	if err := Validate(source); err != nil {
		return nil, err
	}
	src, err := copyImage(master)
	if err != nil {
		return nil, err
	}
	return separate(src, source), nil
}
func copyImage(im image.Image) (*image.NRGBA, error) {
	if im == nil {
		return nil, fmt.Errorf("missing image")
	}
	b := im.Bounds()
	if b.Empty() || b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 16_777_216/b.Dy() {
		return nil, fmt.Errorf("unsupported image bounds")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, im, b.Min, draw.Src)
	return dst, nil
}
func encodeMasks(m map[string]*image.Gray) (map[string][]byte, error) {
	out := make(map[string][]byte, len(m))
	for k, v := range m {
		b, e := encode(v)
		if e != nil {
			return nil, e
		}
		out[k] = b
	}
	return out, nil
}
func separate(src *image.NRGBA, source Palette) map[string]*image.Gray {
	names := roles(source)
	ink := make([]swatch, len(names))
	planes := make([]*image.Gray, len(names))
	for i, n := range names {
		rgb, _ := hex.DecodeString(source[n][1:])
		ink[i] = describe(rgb)
		planes[i] = image.NewGray(src.Bounds())
	}
	for i := range planes[0].Pix {
		px := src.Pix[i*4:]
		if px[3] == 0 {
			continue
		}
		c := describe(px)
		first, next := 0, 0
		low, high := math.Inf(1), math.Inf(1)
		for j, k := range ink {
			d := distance(c, k)
			if d < low {
				low, high = d, low
				first, next = j, first
			} else if d < high {
				high = d
				next = j
			}
		}
		// Fade to zero outside the supplied gamut to protect unrelated colours.
		coverage := math.Min(1, math.Max(0, (30000-low)/16000))
		if coverage == 0 {
			continue
		}
		ratio := low / (high + 1)
		mix := math.Max(0, (ratio-.25)/1.5)
		total := uint8(math.Round(255 * coverage))
		other := uint8(math.Round(float64(total) * mix))
		planes[next].Pix[i] = other
		planes[first].Pix[i] = total - other
	}
	out := make(map[string]*image.Gray, len(names))
	for i, n := range names {
		out[n] = planes[i]
	}
	return out
}

type plane struct {
	populated             bool
	mask                  *image.Gray
	origin, target, shift [3]float64
}

// Measure the actual ink from the master. Shifting its median to the
// target retains local differences in shading and printing texture.
func calibration(src *image.NRGBA, mask *image.Gray, target string) plane {
	var hist [3][256]uint64
	var total uint64
	for i, a := range mask.Pix {
		weight := uint64(a) * uint64(a) * uint64(src.Pix[4*i+3])
		if weight == 0 {
			continue
		}
		total += weight
		for k := range hist {
			hist[k][src.Pix[4*i+k]] += weight
		}
	}
	p := plane{mask: mask}
	if total == 0 {
		return p
	}
	p.populated = true
	rgb, _ := hex.DecodeString(target[1:])
	for k := range hist {
		var s uint64
		for v, w := range hist[k] {
			s += w
			if s*2 >= total {
				p.origin[k], p.target[k] = float64(v), float64(rgb[k])
				p.shift[k] = float64(rgb[k]) - float64(v)
				break
			}
		}
	}
	return p
}

// Render applies the selected roles to the original. Strength is a blend
// from 0 (unchanged) to 1 (full correction). Output is lossless PNG.
func Render(master []byte, masks map[string][]byte, target Palette, strength float64) ([]byte, error) {
	return RenderWithContrast(master, masks, target, strength, 0)
}

// RenderWithContrast optionally restores the original dark ink in light
// neighbourhoods after recolouring. Both controls range from zero to one.
func RenderWithContrast(master []byte, masks map[string][]byte, target Palette, strength, contrast float64) ([]byte, error) {
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	if err := Validate(target); err != nil {
		return nil, err
	}
	decoded, err := decodeMasks(masks, roles(target), src.Rect)
	if err != nil {
		return nil, err
	}
	if err = render(src, decoded, target, strength, contrast, len(masks)); err != nil {
		return nil, err
	}
	return encode(src)
}

func decodeMasks(masks map[string][]byte, names []string, b image.Rectangle) (map[string]*image.Gray, error) {
	out := make(map[string]*image.Gray, len(names))
	for _, role := range names {
		data, ok := masks[role]
		if !ok {
			return nil, fmt.Errorf("missing mask for %s", role)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != b.Dx() || cfg.Height != b.Dy() || cfg.ColorModel != color.GrayModel {
			return nil, fmt.Errorf("invalid grayscale mask for %s", role)
		}
		im, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		mask, ok := im.(*image.Gray)
		if !ok {
			return nil, fmt.Errorf("invalid mask for %s", role)
		}
		out[role] = mask
	}
	return out, nil
}

// RenderImage recolours a fresh zero-origin copy. Masks may be subimages.
// Both strength and contrast are in [0,1]. Neither input is modified.
func RenderImage(master image.Image, masks map[string]*image.Gray, target Palette, strength, contrast float64) (*image.NRGBA, error) {
	src, err := copyImage(master)
	if err != nil {
		return nil, err
	}
	if err = render(src, masks, target, strength, contrast, len(masks)); err != nil {
		return nil, err
	}
	return src, nil
}
func render(src *image.NRGBA, masks map[string]*image.Gray, target Palette, strength, contrast float64, count int) error {
	if !(contrast >= 0 && contrast <= 1) {
		return fmt.Errorf("contrast must be between 0 and 1")
	}
	if err := Validate(target); err != nil {
		return err
	}
	if !(strength >= 0 && strength <= 1) {
		return fmt.Errorf("palette strength must be between 0 and 1")
	}
	planes := make([]plane, 0, len(target))
	for _, role := range roles(target) {
		mask := masks[role]
		if mask == nil || mask.Rect.Size() != src.Rect.Size() {
			return fmt.Errorf("invalid mask for %s", role)
		}
		if mask.Rect != src.Rect || mask.Stride != src.Rect.Dx() || len(mask.Pix) != len(src.Pix)/4 {
			packed := image.NewGray(src.Rect)
			draw.Draw(packed, packed.Rect, mask, mask.Rect.Min, draw.Src)
			mask = packed
		}
		planes = append(planes, calibration(src, mask, target[role]))
	}
	var original []byte
	if contrast > 0 {
		original = bytes.Clone(src.Pix)
	}
	edges := edgeInks(planes)
	for i := range planes[0].mask.Pix {
		px := src.Pix[4*i:]
		if px[3] == 0 {
			continue
		}
		var delta [3]float64
		sum := 0
		for _, p := range planes {
			v := p.mask.Pix[i]
			if v == 0 {
				continue
			}
			sum += int(v)
			for k, d := range p.shift {
				delta[k] += float64(v) * d
			}
		}
		if sum > 255 {
			return fmt.Errorf("mask coverage exceeds 100 percent")
		}
		if sum > 0 && edges != nil && len(planes) == count {
			edges.correct(src, i, float64(sum), &delta)
		}
		for k, d := range delta {
			px[k] = uint8(math.Round(min(255, max(0, float64(px[k])+d*strength/255))))
		}
	}
	if contrast > 0 {
		restoreInk(src, original, contrast)
	}
	return nil
}
