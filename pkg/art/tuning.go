package art

import (
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
)

// Tuning selects the local settings policy. Manual preserves the original
// rendering defaults. No policy changes the provider request.
type Tuning string

const (
	Manual    Tuning = "manual"
	Auto      Tuning = "auto"
	Adaptive  Tuning = "adaptive"
	Selective Tuning = "selective"
)

// Validate rejects unknown policies before any generation work.
func (mode Tuning) Validate() error {
	switch mode {
	case "", Manual, Auto, Adaptive, Selective:
		return nil
	}
	return fmt.Errorf("unknown tuning %q (use manual, auto, selective or adaptive)", mode)
}

// Settings contains resolved controls. A nil Shadow disables shadow correction.
type Settings struct {
	RestoreForeground bool     `json:"restore_foreground,omitempty"`
	Strength          float64  `json:"strength"`
	Contrast          float64  `json:"contrast"`
	Exterior          float64  `json:"background_cleanup"`
	Shadow            *float64 `json:"shadow"`
	Interior          float64  `json:"interior"`
}

// Decision describes the route and settings before user overrides.
type Decision struct {
	Strategy Tuning   `json:"strategy"`
	Reason   string   `json:"reason"`
	Defaults Settings `json:"defaults"`
}

// Tuner holds one decoded master and its saved masks for repeated local renders.
type Tuner struct {
	src   *image.NRGBA
	masks map[string]*image.Gray
	scene Scene
	facts evidence
}

type evidence struct {
	ground                                                                                  []byte
	flat, clear                                                                             bool
	shift, shadowArea, interiorArea, shadowScatter, shadowChroma, shadowBright, interiorGap float64
}

// NewTuner loads the colour and scene masks and measures the original once.
// Reuse it for every destination palette of the same master.
func NewTuner(master []byte, masks, scene map[string][]byte) (*Tuner, error) {
	src, err := decode(master)
	if err != nil {
		return nil, err
	}
	if len(masks) == 0 || len(masks) > 16 {
		return nil, fmt.Errorf("expected 1 to 16 colour masks")
	}
	names := make([]string, 0, len(masks))
	for name := range masks {
		names = append(names, name)
	}
	sort.Strings(names)
	inks, err := decodeMasks(masks, names, src.Rect)
	if err != nil {
		return nil, err
	}
	planes, err := decodeMasks(scene, []string{"exterior", "shadow", "interior"}, src.Rect)
	if err != nil {
		return nil, err
	}
	s := Scene{planes["exterior"], planes["shadow"], planes["interior"]}
	return &Tuner{src: src, masks: inks, scene: s, facts: measureScene(src, s)}, nil
}

// measureScene uses the same sampling and thresholds as Print Room 20.
// Geometry and colour consistency are independent signals. A clear border
// alone can also be a frame around a busy painting.
func measureScene(src *image.NRGBA, s Scene) evidence {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	ground := make([]byte, 3)
	var hist [3][256]int
	samples := 0
	for x := 0; x < w; x += 3 {
		for _, i := range []int{x, (h-1)*w + x} {
			samples++
			for k := range hist {
				hist[k][src.Pix[i*4+k]]++
			}
		}
	}
	for k, channel := range hist {
		sum := 0
		for v, count := range channel {
			sum += count
			if sum > samples/2 {
				ground[k] = byte(v)
				break
			}
		}
	}
	var border, covered, outer, similar, area, shadows, inside float64
	var n, loss, square, spread, enclosed, match float64
	for i, v := range s.Exterior.Pix {
		x, y := i%w, i/w
		if x < w/40 || x >= w-w/40 || y < h/40 || y >= h-h/40 {
			border++
			if v > 0 {
				covered++
			}
		}
		if v > 0 {
			area++
		}
		if s.Shadow.Pix[i] > 0 {
			shadows++
		}
		inside += float64(s.Interior.Pix[i]) / 255
		if i%3 != 0 {
			continue
		}
		p := src.Pix[4*i:]
		if v > 0 {
			outer++
			if distanceRGB(p, ground) < 32 {
				similar++
			}
		}
		if s.Shadow.Pix[i] > 0 {
			n++
			v := float64(s.Shadow.Pix[i]) / 255
			loss += v
			square += v * v
			var diff float64
			for k := 0; k < 3; k++ {
				a := float64(p[k]) / max(30, brightness(p))
				b := float64(ground[k]) / max(30, brightness(ground))
				diff += (a - b) * (a - b)
			}
			spread += math.Sqrt(diff)
		}
		if s.Interior.Pix[i] > 96 {
			enclosed++
			if distanceRGB(p, ground) < 22 {
				match++
			}
		}
	}
	size := float64(w * h)
	coverage := area / size
	flat := covered/max(1, border) >= .85 && coverage >= .12 && coverage < .95
	n = max(n, 1)
	meanLoss := loss / n
	return evidence{
		ground:        ground,
		flat:          flat,
		clear:         flat && similar/max(1, outer) > .85,
		shadowArea:    shadows / size,
		interiorArea:  inside / size,
		shadowScatter: math.Sqrt(max(0, square/n-meanLoss*meanLoss)),
		shadowChroma:  spread / n,
		interiorGap:   match / max(1, enclosed),
	}
}

func (d evidence) route(mode Tuning, light float64) (Tuning, string) {
	if mode == "" {
		mode = Manual
	}
	if mode != Auto {
		return mode, "Explicit policy"
	}
	if light >= 160 {
		return Adaptive, "Light destination favours adaptive detail preservation"
	}
	if light <= 96 {
		return Selective, "Dark destination favours conservative treatment of enclosed areas"
	}
	if d.clear && d.shift > 65 {
		return Adaptive, "Consistent margin with a large brightness increase"
	}
	return Selective, "Uncertain midtone destination, using conservative settings"
}

func (d evidence) selective() Settings {
	if d.flat {
		return Settings{Strength: 1, Contrast: .5, Exterior: 1}
	}
	return Settings{Strength: .55, Contrast: .5}
}
func (d evidence) tuneStrength() float64 {
	if !d.clear {
		return .55
	}
	if d.shift > 65 && d.shadowArea < .01 {
		return .8
	}
	return 1
}
func (d evidence) tuneContrast() float64 {
	if d.clear && d.shift < -45 {
		return .5
	}
	return 0
}
func (d evidence) tuneExterior() float64 {
	if d.clear {
		return 1
	}
	return 0
}
func (d evidence) tuneInterior() float64 {
	if d.clear && d.interiorArea > .003 && d.interiorArea < .09 && d.interiorGap < .35 && d.shift < -45 {
		return .25
	}
	return 0
}
func (d evidence) shadowCandidate() bool {
	return d.clear && d.shadowArea > .002 && d.shadowArea < .09 && d.shadowScatter < .14 && d.shadowChroma < .45
}
func (d evidence) tuneShadow() *float64 {
	if d.shadowCandidate() && d.shadowBright > .2 {
		v := .5
		return &v
	}
	return nil
}

func background(target Palette, role string) (color.RGBA, error) {
	if role == "" {
		role = "sky"
	}
	if err := Validate(target); err != nil {
		return color.RGBA{}, err
	}
	value, ok := target[role]
	if !ok {
		return color.RGBA{}, fmt.Errorf("missing background role %q", role)
	}
	c, err := hex.DecodeString(value[1:])
	if err != nil {
		return color.RGBA{}, err
	}
	return color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}, nil
}

// FindTunedDefaults chooses one policy before rendering the final edition.
// The router uses destination brightness and source evidence, never theme names.
func (t *Tuner) FindTunedDefaults(mode Tuning, target Palette, role string) (Decision, error) {
	if err := mode.Validate(); err != nil {
		return Decision{}, err
	}
	if mode == Manual || mode == "" {
		return Decision{Manual, "Manual settings", Settings{Strength: 1}}, nil
	}
	bg, err := background(target, role)
	if err != nil {
		return Decision{}, err
	}
	light := brightness([]byte{bg.R, bg.G, bg.B})
	d := t.facts
	d.shift = light - brightness(d.ground)
	strategy, reason := d.route(mode, light)
	choice := Decision{Strategy: strategy, Reason: reason}
	switch strategy {
	case Selective:
		choice.Defaults = d.selective()
	case Adaptive:
		// Only plausible shadows need a local colour-only probe. Never render
		// both strategies to choose one.
		if d.shadowCandidate() {
			probe, err := RenderImage(t.src, t.masks, target, 1, 0)
			if err != nil {
				return Decision{}, err
			}
			var n, lift float64
			for i := 0; i < len(t.scene.Shadow.Pix); i += 3 {
				if t.scene.Shadow.Pix[i] > 0 {
					n++
					if brightness(probe.Pix[i*4:]) > light+4 {
						lift++
					}
				}
			}
			d.shadowBright = lift / max(1, n)
		}
		choice.Defaults = Settings{Strength: d.tuneStrength(), Contrast: d.tuneContrast(), Exterior: d.tuneExterior(), Interior: d.tuneInterior(), Shadow: d.tuneShadow()}
	}
	if mode == Auto && d.clear && d.shift < -90 && light <= 96 {
		choice.Defaults.RestoreForeground = true
		choice.Reason += ". Restore foreground contrast on the darker background"
	}
	return choice, nil
}

// Render applies resolved settings, including any caller overrides.
func (t *Tuner) Render(target Palette, role string, settings Settings) ([]byte, error) {
	dst, err := RenderImage(t.src, t.masks, target, settings.Strength, settings.Contrast)
	if err != nil {
		return nil, err
	}
	e := Effects{Cleanup: settings.Exterior, Shadow: settings.Shadow, Interior: settings.Interior}
	if e.Cleanup != 0 || e.Shadow != nil || settings.RestoreForeground {
		e.Background, err = background(target, role)
		if err != nil {
			return nil, err
		}
	}
	if settings.Strength > 0 {
		if err := applyScene(t.src, dst, t.scene, e); err != nil {
			return nil, err
		}
	}
	if settings.RestoreForeground && settings.Contrast > 0 && settings.Strength > 0 {
		bg := e.Background
		// At the normal 50% contrast setting restore at most 83% of the lost tone.
		t.restoreForeground(dst, role, brightness([]byte{bg.R, bg.G, bg.B}), min(1, settings.Contrast*1.66)*settings.Strength)
	}
	return encode(dst)
}
