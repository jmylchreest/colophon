package art

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestRouteTuning(t *testing.T) {
	for _, tc := range []struct {
		light, shift float64
		clear        bool
		want         Tuning
	}{
		{160, 0, false, Adaptive}, {96, 75, true, Selective}, {135, 70, true, Adaptive},
		{135, 70, false, Selective}, {135, 5, true, Selective},
	} {
		d := evidence{clear: tc.clear, shift: tc.shift}
		got, why := d.route(Auto, tc.light)
		if got != tc.want || why == "" {
			t.Fatal(tc, got, why)
		}
		for _, fixed := range []Tuning{Adaptive, Selective, Manual} {
			if got, _ := d.route(fixed, tc.light); got != fixed {
				t.Fatal(got)
			}
		}
	}
}
func TestTuneFeatures(t *testing.T) {
	d := evidence{flat: true, clear: true, shift: -90, shadowArea: .04, shadowBright: .7, interiorArea: .05, interiorGap: .1}
	if d.tuneShadow() == nil || *d.tuneShadow() != .5 || d.tuneInterior() != .25 || d.tuneContrast() != .5 || d.tuneExterior() != 1 {
		t.Fatal(d)
	}
	d.interiorGap = .9
	d.shadowChroma = .9
	if d.tuneShadow() != nil || d.tuneInterior() != 0 {
		t.Fatal("holes and coloured objects must be protected")
	}
	d.shift = 90
	d.shadowArea = 0
	if d.tuneStrength() != .8 {
		t.Fatal("large lift")
	}
	d.clear = false
	if d.tuneStrength() != .55 || d.tuneContrast() != 0 || d.tuneExterior() != 0 {
		t.Fatal("mixed background")
	}
}
func TestTunerReuse(t *testing.T) {
	master := sample(t, color.NRGBA{10, 20, 25, 255}, color.NRGBA{100, 30, 5, 255})
	p := Palette{"ground": "#111111", "accent": "#FFAA11"}
	m, e := Masks(master, p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := SceneMasks(master)
	if e != nil {
		t.Fatal(e)
	}
	tuner, e := NewTuner(master, m, s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tuner.FindTunedDefaults(Auto, p, ""); e == nil {
		t.Fatal("missing ground")
	}
	for i, ground := range []string{"#111111", "#FFFFFF", "#111111"} {
		p["ground"] = ground
		choice, err := tuner.FindTunedDefaults(Auto, p, "ground")
		if err != nil {
			t.Fatal(err)
		}
		if (choice.Strategy == Adaptive) != (i == 1) {
			t.Fatal(choice)
		}
		if _, err = tuner.Render(p, "ground", choice.Defaults); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAutoForeground(t *testing.T) {
	rect := image.Rect(0, 0, 8, 1)
	src, dst := image.NewNRGBA(rect), image.NewNRGBA(rect)
	plane := func() *image.Gray { return image.NewGray(rect) }
	mask := plane()
	tnr := Tuner{src: src, scene: Scene{Exterior: plane(), Shadow: plane()}, masks: map[string]*image.Gray{"ground": mask}, facts: evidence{ground: []byte{255, 218, 95}, clear: true, flat: true}}
	for i := 0; i < 8; i++ {
		src.SetNRGBA(i, 0, color.NRGBA{224, 163, 119, 255})
		dst.SetNRGBA(i, 0, color.NRGBA{27, 21, 42, 255})
		mask.Pix[i] = 120
	}
	tnr.scene.Exterior.Pix[1] = 255
	tnr.scene.Shadow.Pix[2] = 255
	src.SetNRGBA(3, 0, color.NRGBA{255, 218, 95, 255})
	src.SetNRGBA(7, 0, color.NRGBA{15, 16, 17, 255})
	dst.SetNRGBA(7, 0, color.NRGBA{55, 60, 65, 255})
	tnr.scene.Exterior.Pix[4] = 255
	tnr.scene.Exterior.Pix[5] = 255
	tnr.scene.Exterior.Pix[6] = 255
	before := append([]byte(nil), dst.Pix...)
	tnr.restoreForeground(dst, "ground", 25, .83)
	if dst.Pix[0] < 165 || dst.Pix[0] <= dst.Pix[1] || !bytes.Equal(dst.Pix[4:], before[4:]) {
		t.Fatal(dst.Pix)
	}
	for _, mode := range []Tuning{Auto, Selective, Adaptive} {
		d, err := tnr.FindTunedDefaults(mode, Palette{"ground": "#1B152A"}, "ground")
		if err != nil || d.Defaults.RestoreForeground != (mode == Auto) {
			t.Fatal(mode, d, err)
		}
	}
}
