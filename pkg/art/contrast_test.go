package art

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestSelectiveContrast(t *testing.T) {
	var row []color.NRGBA
	for i := 0; i < 72; i++ {
		c := color.NRGBA{255, 218, 98, 255}
		if i >= 36 {
			c = color.NRGBA{240, 232, 210, 255}
		}
		if i == 15 || i == 55 {
			c = color.NRGBA{43, 16, 48, 255}
		}
		row = append(row, c)
	}
	master := sample(t, row...)
	masks, err := Masks(master, Palette{"sky": "#FFDA62", "ink": "#2B1030", "paper": "#F0E8D2"})
	if err != nil {
		t.Fatal(err)
	}
	target := Palette{"sky": "#1b152a", "ink": "#4d445d", "paper": "#fff7e1"}
	plain, err := Render(master, masks, target, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, amount := range []float64{0, .5, 1} {
		b, e := RenderWithContrast(master, masks, target, 1, amount)
		if e != nil {
			t.Fatal(e)
		}
		if amount == 0 && !bytes.Equal(plain, b) {
			t.Error("zero changed baseline")
		}
		m, e := png.Decode(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		at := func(x int) color.NRGBA { return color.NRGBAModel.Convert(m.At(x, 0)).(color.NRGBA) }
		if at(15).R != 77 || at(55).R != uint8(77-34*amount) || at(54).G != 247 {
			t.Fatal(amount, at(15), at(55), at(54))
		}
	}
	for _, x := range []float64{-.1, 1.1, math.NaN()} {
		if _, e := RenderWithContrast(master, masks, target, 1, x); e == nil {
			t.Fatal(x)
		}
	}
}
