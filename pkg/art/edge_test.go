package art

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestInkAgainstReversedBackground(t *testing.T) {
	// A compressed edge between golden paper and dark ink. The cream
	// patch farther away must remain bright.
	yellow := color.NRGBA{254, 224, 116, 255}
	ink := color.NRGBA{17, 16, 0, 255}
	fringe := color.NRGBA{246, 225, 156, 255}
	cream := color.NRGBA{255, 244, 218, 255}
	master := sample(t, yellow, yellow, yellow, yellow, yellow, ink, fringe, ink, yellow, yellow, yellow, yellow, yellow, cream, cream, cream, cream)
	masks, err := Masks(master, Palette{"ink": "#2B1030", "paper": "#F0E8D2", "sky": "#FFDA62", "violet": "#694484"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(master, masks, Palette{"ink": "#514362", "paper": "#FFF7E1", "sky": "#1B152A", "violet": "#D4B8FF"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	at := func(x int) color.NRGBA { return color.NRGBAModel.Convert(out.At(x, 0)).(color.NRGBA) }
	if at(6).R > 60 || at(6).B > 85 || at(5).R < 60 || at(15).G < 220 {
		t.Fatal("bright fringe or lost contrast", at(5), at(6), at(15))
	}
}
