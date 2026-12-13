package art

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestSceneBlend(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 4, 8, 5))
	dst := image.NewNRGBA(src.Rect)
	s := Scene{image.NewGray(src.Rect), image.NewGray(src.Rect), image.NewGray(src.Rect)}
	for i, m := range []*image.Gray{s.Exterior, s.Shadow, s.Interior} {
		src.SetNRGBA(5+i, 4, color.NRGBA{200, 100, 150, 255})
		dst.SetNRGBA(5+i, 4, color.NRGBA{120, 160, 180, 255})
		m.SetGray(5+i, 4, color.Gray{255})
	}
	s.Shadow.SetGray(6, 4, color.Gray{128})
	for _, v := range []float64{0, .5, 1} {
		out, err := Composite(src, dst, s, Effects{Background: color.RGBA{40, 60, 80, 255}, Cleanup: v, Shadow: &v, Interior: v})
		if err != nil {
			t.Fatal(err)
		}
		if out.Pix[0] != byte(120-80*v) || out.Pix[4] != byte(40-20*v) || out.Pix[8] != byte(120+80*v) {
			t.Fatal(v, out.Pix)
		}
	}
	if src.Pix[0] != 200 || dst.Pix[0] != 120 {
		t.Fatal("input modified")
	}
	if _, err := Composite(src, dst, s, Effects{Cleanup: 1.5}); err == nil {
		t.Fatal("invalid cleanup accepted")
	}
}
func TestSceneEnclosure(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			c := color.NRGBA{170, 200, 240, 255}
			if (x == 44 || x == 76) && y >= 20 && y <= 60 || (y == 20 || y == 60) && x >= 44 && x <= 76 {
				c = color.NRGBA{0, 0, 0, 255}
			}
			if x >= 6 && x < 35 && y > 44 && y < 65 {
				c = color.NRGBA{85, 100, 120, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	s, e := DetectScene(im)
	if e != nil {
		t.Fatal(e)
	}
	if s.Exterior.GrayAt(0, 0).Y != 255 || s.Exterior.GrayAt(60, 40).Y != 0 || s.Interior.GrayAt(60, 40).Y != 255 || s.Shadow.GrayAt(13, 54).Y == 0 {
		t.Fatal("unexpected scene segmentation")
	}
	p := Palette{"sky": "#AAC8F0", "ink": "#000000"}
	m, e := MasksImage(im, p)
	if e != nil {
		t.Fatal(e)
	}
	data, e := encode(im)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Masks(data, p)
	if e != nil {
		t.Fatal(e)
	}
	p["sky"] = "#241034"
	raw, e := RenderWithContrast(data, b, p, 1, .5)
	if e != nil {
		t.Fatal(e)
	}
	got, e := RenderImage(im, m, p, 1, .5)
	if e != nil {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, got); err != nil || !bytes.Equal(buf.Bytes(), raw) {
		t.Fatal("byte and image APIs differ", err)
	}
}

func TestNoisyExterior(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 140, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 140; x++ {
			v := byte(140 + (x*37+y*43)%60)
			if x == 55 || x == 56 {
				v = 10
			}
			im.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	s, err := DetectScene(im)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 96; y++ {
		for x := 0; x < 140; x++ {
			if (s.Exterior.GrayAt(x, y).Y != 0) != (x != 55 && x != 56) {
				t.Fatalf("incorrect exterior at %d,%d", x, y)
			}
		}
	}
}
