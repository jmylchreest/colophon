package art

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
)

// TrimEdges crops the same number of pixels from all sides without resampling.
func TrimEdges(im image.Image, pixels int) (*image.NRGBA, error) {
	if im == nil || pixels < 0 || pixels > (im.Bounds().Dx()-1)/2 || pixels > (im.Bounds().Dy()-1)/2 {
		return nil, fmt.Errorf("invalid edge trim %d: must leave a nonempty image", pixels)
	}
	b := im.Bounds().Inset(pixels)
	if b.Empty() || b.Dx() > 16_777_216/b.Dy() {
		return nil, fmt.Errorf("unsupported image bounds")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, im, b.Min, draw.Src)
	return dst, nil
}

// CleanEdges suppresses fine paper marks without changing the canvas size.
// exterior is the original scene mask, registered to the rendered image.
func CleanEdges(im image.Image, exterior *image.Gray, bg color.RGBA) (*image.NRGBA, error) {
	dst, err := copyImage(im)
	if err != nil {
		return nil, err
	}
	if exterior == nil || exterior.Rect.Size() != dst.Rect.Size() || bg.A != 255 {
		return nil, fmt.Errorf("edge cleanup needs a matching exterior mask and opaque background")
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	size := min(w, h)
	if size < 64 || max(w, h) > size*8 {
		return dst, nil
	}
	// Search only from the canvas edge. A clean pixel ends a run even
	// when a second line (such as a decorative border) lies just beyond it.
	limit := min(16, max(6, size/64))
	ground := []byte{bg.R, bg.G, bg.B}
	at := func(i int) []byte { return dst.Pix[4*i : 4*i+4] }
	paper := func(i int) bool {
		p := at(i)
		return p[3] == 255 && exterior.Pix[i/w*exterior.Stride+i%w] >= 240 && distanceRGB(p, ground) < 24
	}
	cleanSide := func(start, along, inward, length int) {
		depths := make([]int, length)
		clear := 0
		for j := range depths {
			edge := start + j*along
			depth := 0
			for depth <= limit {
				i := edge + depth*inward
				if at(i)[3] != 255 || distanceRGB(at(i), ground) < 24 {
					break
				}
				depth++
			}
			if depth > limit {
				continue
			}
			next := edge + depth*inward
			if paper(next) && paper(next+inward) && paper(next+2*inward) {
				clear++
				depths[j] = depth
			}
		}
		// A busy or full-bleed side is not a reliable paper margin.
		if clear*100 < length*94 {
			return
		}
		for j, depth := range depths {
			for d := 0; d < depth; d++ {
				copy(at(start+j*along+d*inward), ground)
			}
		}
	}
	cleanSide(0, 1, w, w)
	cleanSide((h-1)*w, 1, -w, w)
	cleanSide(0, w, 1, h)
	cleanSide(w-1, w, -1, h)
	return dst, nil
}

// TrimPNG crops a rendered image after all registered mask operations.
func TrimPNG(data []byte, pixels int) ([]byte, error) {
	im, err := decode(data)
	if err != nil {
		return nil, err
	}
	im, err = TrimEdges(im, pixels)
	if err != nil {
		return nil, err
	}
	return encode(im)
}

// CleanEdgesPNG applies CleanEdges to an encoded print and exterior mask.
func CleanEdgesPNG(data, exterior []byte, bg color.RGBA) ([]byte, error) {
	im, err := decode(data)
	if err != nil {
		return nil, err
	}
	masks, err := decodeMasks(map[string][]byte{"exterior": exterior}, []string{"exterior"}, im.Rect)
	if err != nil {
		return nil, err
	}
	im, err = CleanEdges(im, masks["exterior"], bg)
	if err != nil {
		return nil, err
	}
	return encode(im)
}
