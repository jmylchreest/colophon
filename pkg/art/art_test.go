package art

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func sample(t *testing.T, colors ...color.NRGBA) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, len(colors), 1))
	for i, c := range colors {
		im.SetNRGBA(i, 0, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestReplay(t *testing.T) {
	master := sample(t, color.NRGBA{255, 204, 10, 255}, color.NRGBA{253, 202, 8, 255}, color.NRGBA{255, 206, 12, 255}, color.NRGBA{60, 38, 99, 128}, color.NRGBA{40, 60, 80, 0})
	source := Palette{"sky": "#FFDA62", "cover": "#452882"}
	m, e := Masks(master, source)
	if e != nil {
		t.Fatal(e)
	}
	if len(m) != 2 {
		t.Fatal(len(m))
	}
	for _, strength := range []float64{0, .5, 1} {
		b, e := Render(master, m, Palette{"sky": "#21334B"}, strength)
		if e != nil {
			t.Fatal(e)
		}
		im, e := png.Decode(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		at := func(x int) color.NRGBA { return color.NRGBAModel.Convert(im.At(x, 0)).(color.NRGBA) }
		if at(3) != (color.NRGBA{60, 38, 99, 128}) || at(4).A != 0 {
			t.Fatal("unselected role or alpha changed", at(3), at(4))
		}
		if at(0).R != uint8(255-222*strength) || at(1).G >= at(0).G || at(2).G <= at(0).G {
			t.Fatal(strength, at(0), at(1), at(2))
		}
	}
}
func TestInvalid(t *testing.T) {
	for _, p := range []Palette{nil, {"../": "#010101"}, {"one": "#123"}, {"one": "#ffz010"}} {
		if Validate(p) == nil {
			t.Fatal(p)
		}
	}
	master := sample(t, color.NRGBA{0, 0, 0, 255})
	p := Palette{"one": "#112233"}
	m, e := Masks(master, p)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []float64{-1, 1.1, math.NaN()} {
		if _, e = Render(master, m, p, s); e == nil {
			t.Fatal(s)
		}
	}
	if _, e = Render(master, m, Palette{"other": "#123456"}, 1); e == nil {
		t.Fatal("unknown role")
	}
	m["one"] = master
	if _, e = Render(master, m, p, 1); e == nil {
		t.Fatal("non-gray mask")
	}
}

func TestSavedMasks(t *testing.T) {
	master := sample(t, color.NRGBA{250, 211, 84, 255}, color.NRGBA{94, 46, 140, 255})
	source := Palette{"sky": "#FFDA62", "ink": "#512097"}
	m, e := Masks(master, source)
	if e != nil {
		t.Fatal(e)
	}
	for key, data := range m {
		im, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		g := im.(*image.Gray)
		if (key == "sky" && g.Pix[0] != 255) || (key == "ink" && g.Pix[1] != 255) {
			t.Fatalf("%s: %v", key, g.Pix)
		}
	}
	target := Palette{"sky": "#102030", "ink": "#FFAABB"}
	b, e := Render(master, m, target, 1)
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	for i, want := range []color.NRGBA{{16, 32, 48, 255}, {255, 170, 187, 255}} {
		if got := color.NRGBAModel.Convert(im.At(i, 0)); got != want {
			t.Errorf("pixel %d got %v, want %v", i, got, want)
		}
	}
	m["ink"] = m["sky"]
	if _, err := Render(master, m, target, 1); err == nil {
		t.Fatal("accepted overlapping masks")
	}
}
func TestSingleRoleAndUnrelatedColour(t *testing.T) {
	master := sample(t, color.NRGBA{250, 211, 84, 255}, color.NRGBA{0, 0, 255, 255})
	p := Palette{"sky": "#FFDA62"}
	m, e := Masks(master, p)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Render(master, m, p, 1)
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	if got := color.NRGBAModel.Convert(im.At(1, 0)); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatal(got)
	}
	if _, err := Render(sample(t, color.NRGBA{}), m, p, 1); err == nil {
		t.Fatal("wrong dimensions")
	}
	if _, err := Masks([]byte("bad"), p); err == nil {
		t.Fatal("bad image")
	}
}
