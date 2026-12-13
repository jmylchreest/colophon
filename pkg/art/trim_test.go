package art

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestTrimEdges(t *testing.T) {
	src := image.NewNRGBA(image.Rect(10, 11, 17, 16))
	src.SetNRGBA(12, 13, color.NRGBA{1, 2, 3, 255})
	dst, err := TrimEdges(src, 2)
	if err != nil || dst.Rect != image.Rect(0, 0, 3, 1) || dst.NRGBAAt(0, 0) != src.NRGBAAt(12, 13) {
		t.Fatal("unexpected crop", err)
	}
	for _, n := range []int{-1, 3, 1000} {
		if _, err := TrimEdges(src, n); err == nil {
			t.Fatal(n)
		}
	}
}
func TestCleanEdges(t *testing.T) {
	bg := color.RGBA{20, 15, 40, 255}
	im := image.NewRGBA(image.Rect(0, 0, 256, 256))
	mask := image.NewGray(im.Rect)
	draw.Draw(im, im.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(mask, im.Rect, image.White, image.Point{}, draw.Src)
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			d := min(x, y, 255-x, 255-y)
			if d >= 10 {
				mask.SetGray(x, y, color.Gray{})
			}
			if d == 10 || x > 100 && x < 155 && y > 100 && d >= 10 {
				im.Set(x, y, color.White)
			}
		}
	}
	// The four sides have different depths. The frame starts at 10.
	for _, r := range []image.Rectangle{
		image.Rect(60, 0, 130, 2), image.Rect(0, 45, 6, 110),
		image.Rect(252, 45, 256, 110), image.Rect(60, 249, 65, 256),
	} {
		draw.Draw(im, r, image.White, image.Point{}, draw.Src)
	}
	// Preserve an inset line only one pixel from the edge and a deep bleed.
	draw.Draw(im, image.Rect(150, 1, 155, 2), image.White, image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(205, 0, 210, 25), image.White, image.Point{}, draw.Src)
	dst, err := CleanEdges(im, mask, bg)
	if err != nil || dst.Rect != im.Rect {
		t.Fatal(err)
	}
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			want := color.NRGBAModel.Convert(im.At(x, y))
			if (x >= 60 && x < 130 && y < 2) || (y >= 45 && y < 110 && (x < 6 || x >= 252)) {
				want = color.NRGBAModel.Convert(bg)
			}
			if dst.At(x, y) != want {
				t.Fatalf("unexpected pixel %d,%d: got %v want %v", x, y, dst.At(x, y), want)
			}
		}
	}
	if im.RGBAAt(100, 0).R != 255 {
		t.Fatal("modified input")
	}
}
