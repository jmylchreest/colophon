package build

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/render"
)

func testPrint(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	im.Set(0, 0, color.NRGBA{255, 211, 34, 255})
	im.Set(1, 0, color.NRGBA{82, 35, 134, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func variantConfig(dir string) core.ImageGen {
	return core.ImageGen{Provider: "minimax", OutputDir: dir, Variants: &core.ImageVariants{Enabled: new(true),
		Default: "paper", Appearances: map[string]string{"light": "paper", "dark": "blue-hour"},
		Recipes: map[string]core.ImageRecipe{
			"paper":     {Palette: map[string]string{"sky": "#ffda62", "accent": "#512097"}, Prompt: "Tiny prints"},
			"blue-hour": {Palette: map[string]string{"sky": "#334466"}},
			"jade":      {Tuning: "manual", Palette: map[string]string{"accent": "#143250"}},
		}}}
}

func TestImageVariantsOfflineReplay(t *testing.T) {
	dir := t.TempDir()
	cfg := variantConfig(dir)
	fake := &fakeImageGen{bytes: testPrint(t)}
	const ref = "gen:Books?variants=blue-hour,blue-hour&aspect=1:1"
	run := func(ai bool) (*genResolver, *genJob, map[string]string) {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		withImageGen(gr.resolve(""), fake)
		j := gr.note(ref, "")
		if err := gr.ensure(ai, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		if j == nil || j.req.Params["variants"] != "" || !strings.Contains(j.req.System, "#FFDA62") || !strings.Contains(j.req.System, "Tiny prints") {
			t.Fatalf("master %+v", j)
		}
		urls := gr.variantURLs(ref, "", "/blog/", "https://test.invalid/blog/", nil)
		if len(urls.Relative) != 2 || !strings.HasPrefix(urls.Relative["blue-hour"], "/blog/assets/generated/") {
			t.Fatalf("bad URLs: %+v", urls)
		}
		return gr, j, urls.Relative
	}
	gr, j, urls := run(true)
	if fake.calls != 1 {
		t.Fatal(fake.calls)
	}
	if len(j.masks) != 5 {
		t.Fatal("masks missing")
	}
	masks := slices.Clone(j.masks)
	live := referencedStems(gr, nil)
	for _, name := range masks {
		if !slices.Contains(live, strings.TrimSuffix(name, ".png")) {
			t.Fatal("pruning active mask", name)
		}
	}
	emitted := map[string]bool{}
	if err := publishGeneratedImages(func(p string, _ []byte) error { emitted[p] = true; return nil }, gr, nil); err != nil {
		t.Fatal(err)
	}
	if len(emitted) != 2 {
		t.Fatal(emitted)
	}
	for _, name := range masks {
		if emitted[genOutDir+"/"+name] {
			t.Fatal("mask published")
		}
	}
	cfg.Variants.Recipes["blue-hour"].Palette["sky"] = "#003322"
	gr2, j2, next := run(false)
	if fake.calls != 1 || urls["paper"] != next["paper"] || urls["blue-hour"] == next["blue-hour"] || !slices.Equal(masks, j2.masks) {
		t.Fatal("offline result", urls, next)
	}
	if got := rewriteGenRefs("![boat](<"+ref+">)", "", "/blog/", "", nil, gr2); !strings.Contains(got, "<picture") || !strings.Contains(got, next["blue-hour"]) {
		t.Fatal(got)
	}
	if err := os.WriteFile(filepath.Join(dir, masks[0]), []byte("bad"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := gr2.ensure(false, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, _, replayed := run(false)
	if replayed["blue-hour"] != next["blue-hour"] {
		t.Fatal("wrong regenerated mask")
	}
}

func TestVariantValidationBeforeGeneration(t *testing.T) {
	for _, bad := range []string{"variants=paper,missing", "variants=../page", "variants=paper&strength=NaN", "variants=paper&strength=-1", "palette=paper:fff", "palette=sky:aaaaaa,sky:bbbbbb"} {
		gr := newGenResolver(variantConfig(t.TempDir()), "", "", "", false, nil)
		fake := &fakeImageGen{bytes: testPrint(t)}
		withImageGen(gr.resolve(""), fake)
		gr.note("gen:Paper?"+bad, "")
		if err := gr.ensure(true, nil, time.Now()); err == nil || fake.calls > 0 {
			t.Fatal(bad, err, fake.calls)
		}
	}
}

func TestInlinePaletteAndStrength(t *testing.T) {
	dir := t.TempDir()
	cfg := core.ImageGen{Provider: "minimax", OutputDir: dir}
	gr := newGenResolver(cfg, "", "", "", false, nil)
	fake := &fakeImageGen{bytes: testPrint(t)}
	withImageGen(gr.resolve(""), fake)
	const ref = "gen:Books?palette=sky:FFDA62,accent:512097"
	j := gr.note(ref, "")
	raw := gr.note(ref+"&strength=0", "")
	if err := gr.ensure(true, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if j != raw || fake.calls != 1 || len(j.req.Params) != 0 || !strings.Contains(j.req.System, "#FFDA62") {
		t.Fatalf("not shared: %+v %+v", j, raw)
	}
	a, _, _ := gr.resolveURL(ref, "", "/", "", nil)
	b, _, _ := gr.resolveURL(ref+"&strength=0", "", "/", "", nil)
	if a == b || !strings.HasSuffix(b, raw.filename) {
		t.Fatal(a, b)
	}
}

func TestBuildVariantPictures(t *testing.T) {
	root, out, cache := t.TempDir(), t.TempDir(), t.TempDir()
	const hero = "gen:Books?variants=paper,blue-hour&strength=0"
	const inline = "gen:Books?variants=jade,blue-hour"
	mustWrite(t, filepath.Join(root, "page.md"), "---\ntitle: Boats\nhero: \""+hero+"\"\nhero_alt: A boat\n---\n![Sea](<"+inline+">)\n")
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/preview/"}}}
	cfg.Generation.Image = variantConfig(cache)
	cfg.Generation.Image.SystemPrompt = "House"
	gr := newGenResolver(cfg.Generation.Image, "", "", "House", false, nil)
	j := gr.note(hero, "")
	mustWrite(t, filepath.Join(cache, j.stem+".png"), string(testPrint(t)))
	for _, theme := range render.BuiltinThemes() {
		if _, err := Run(cfg, Options{OutDir: out, Theme: theme}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "page/index.html"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{`media="(prefers-color-scheme: dark)"`, `alt="A boat"`, `alt="Sea"`, j.stem + "-variant-paper-", j.stem + ".png"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: missing %s", theme, want)
			}
		}
		if strings.Count(s, "<picture data-image-variants>") != 2 {
			t.Fatalf("%s: generated pictures: %s", theme, s)
		}
	}
	orphans, err := OrphanedGenerated(cfg)
	if err != nil || len(orphans) != 0 {
		t.Fatalf("prune: %v %v", orphans, err)
	}
}

func TestPromptOrder(t *testing.T) {
	p := map[string]string{"sky": "#ffda62", "ink": "#2b1030"}
	const want = "Match these colour roles: ink #2B1030, sky #FFDA62. Do not print the colour codes or labels."
	if got := palettePrompt(p); got != want {
		t.Fatal(got)
	}
	if palettePrompt(nil) != "" {
		t.Fatal("empty palette changed prompt")
	}
}

func TestSceneSettingsReuseMaster(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	fake := &fakeImageGen{bytes: testPrint(t)}
	run := func(ref string, generate bool) (*genJob, map[string]string) {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		withImageGen(gr.resolve(""), fake)
		j := gr.note(ref, "")
		if err := gr.ensure(generate, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		return j, gr.variantURLs(ref, "", "/", "", nil).Relative
	}
	const ref = "gen:Clock"
	a, old := run(ref, true)
	r := cfg.Variants.Recipes["blue-hour"]
	half := .5
	r.Shadow = &half
	r.Interior = &half
	r.BackgroundCleanup = &half
	cfg.Variants.Recipes["blue-hour"] = r
	b, next := run(ref, false)
	if len(a.masks) != 5 || !slices.Equal(a.masks, b.masks) || a.stem != b.stem || old["paper"] != next["paper"] || old["blue-hour"] == next["blue-hour"] {
		t.Fatal(old, next)
	}
	if err := os.Remove(filepath.Join(cfg.OutputDir, b.masks[3])); err != nil {
		t.Fatal(err)
	}
	c, over := run(ref+"?shadow=0.5&interior=0.5&background_cleanup=0.5", false)
	if c.stem != a.stem || len(c.req.Params) != 0 || over["paper"] == next["paper"] || over["blue-hour"] != next["blue-hour"] || fake.calls != 1 {
		t.Fatal(c.req, over)
	}
	if _, err := os.Stat(filepath.Join(cfg.OutputDir, b.masks[3])); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"shadow=1.2", "shadow=NaN", "interior=-1", "background_cleanup=maybe", "background_cleanup=2", "shadow=0.5&background_role=missing"} {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		gr.note(ref+"?"+raw, "")
		if err := gr.ensure(false, nil, time.Now()); err == nil {
			t.Error(raw)
		}
	}
}

func TestTuningOffline(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	delete(cfg.Variants.Recipes, "jade")
	fake := &fakeImageGen{bytes: testPrint(t)}
	run := func(ref string, ai bool) (*genJob, variantMetadata) {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		withImageGen(gr.resolve(""), fake)
		j := gr.note(ref, "")
		if err := gr.ensure(ai, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		if j == nil || len(j.req.Params) != 0 || len(j.masks) != 5 {
			t.Fatalf("provider inputs: %+v", j)
		}
		for _, plan := range j.plans {
			var meta variantMetadata
			b, e := os.ReadFile(filepath.Join(cfg.OutputDir, plan.files["paper"]+".json"))
			if e != nil {
				t.Fatal(e)
			}
			if err := json.Unmarshal(b, &meta); err != nil {
				t.Fatal(err)
			}
			return j, meta
		}
		t.Fatal("missing plan")
		return nil, variantMetadata{}
	}
	cfg.Variants.Tuning = "manual"
	a, plain := run("gen:Books", true)
	if plain.Tuning != nil {
		t.Fatal("manual opt-out")
	}
	cfg.Variants.Tuning = ""
	b, auto := run("gen:Books", false)
	if auto.Tuning == nil || auto.Tuning.Strategy != "adaptive" || auto.Tuning.Applied.Strength != .55 {
		t.Fatal(auto)
	}
	r := cfg.Variants.Recipes["paper"]
	r.Tuning = "selective"
	r.Contrast = new(0.0)
	cfg.Variants.Recipes["paper"] = r
	_, fixed := run("gen:Books", false)
	if fixed.Tuning.Strategy != "selective" || fixed.Tuning.Defaults.Contrast != .5 || fixed.Tuning.Applied.Contrast != 0 {
		t.Fatal(fixed.Tuning)
	}
	const ref = "gen:Books?tuning=adaptive&shadow=off&background_cleanup=0&interior=0.25&strength=0.8"
	c, over := run(ref, false)
	_, again := run(ref, false)
	if over.Tuning.Strategy != "adaptive" || over.Tuning.Applied.Interior != .25 || over.Tuning.Applied.Strength != .8 || again.SHA256 != over.SHA256 || fake.calls != 1 || a.stem != b.stem || b.stem != c.stem || !slices.Equal(a.masks, c.masks) {
		t.Fatal(over, again)
	}
	if _, err := planVariants(cfg.Variants, map[string]string{"tuning": "typo"}); err == nil {
		t.Fatal("invalid mode")
	}
}

func TestLoadTuningControls(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, config.ConfigFile), `
sites:
  - id: main
    title: Test
    base_url: https://test.invalid/
generation:
  image:
    variants:
      enabled: true
      default: paper
      tuning: auto
      edge_trim: auto
      recipes:
        paper:
          palette: {ground: "#ffffff"}
          background_role: ground
          edge_trim: 3
          contrast: 0
          background_cleanup: 0
          shadow_off: true
        midnight:
          tuning: manual
          edge_trim: off
          palette: {ground: "#112233"}
`)
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planVariants(cfg.Generation.Image.Variants, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := p.recipes["paper"]
	if r.EdgeTrim != "3" || p.recipes["midnight"].EdgeTrim != "off" || r.Tuning != "auto" || !r.ShadowOff || r.Contrast == nil || *r.Contrast != 0 || r.BackgroundCleanup == nil || *r.BackgroundCleanup != 0 || p.recipes["midnight"].Tuning != "manual" {
		t.Fatal(p.recipes)
	}
}

func TestVariantTuningDefaults(t *testing.T) {
	cfg := variantConfig("").Variants
	for _, params := range []map[string]string{nil, {"variants": "blue-hour"}, {"palette": "sky:112233"}} {
		p, err := planVariants(cfg, params)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"paper", "blue-hour"} {
			if p.recipes[name].Tuning != "auto" || cfg.Recipes[name].Tuning != "" {
				t.Fatalf("unexpected policy for %s with %v", name, params)
			}
		}
	}
	p, err := planVariants(nil, map[string]string{"palette": "ink:112233"})
	if err != nil || tuned(p.recipes["master"]) {
		t.Fatalf("standalone palette should stay manual: %v", err)
	}
	p, err = planVariants(nil, nil)
	if err != nil || p != nil {
		t.Fatal("plain image should bypass tuning")
	}
	p, err = planVariants(cfg, map[string]string{"tuning": "manual"})
	if err != nil || tuned(p.recipes["paper"]) || tuned(p.recipes["blue-hour"]) || tuned(p.recipes["jade"]) {
		t.Fatalf("manual override: %v", err)
	}
}

func TestEdgeTrimOffline(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	cfg.Postprocess.TrimLetterbox = new(false)
	delete(cfg.Variants.Recipes, "jade")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 16))); err != nil {
		t.Fatal(err)
	}
	fake := &fakeImageGen{bytes: b.Bytes()}
	run := func(ref string, generate bool, want image.Point) *genJob {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		withImageGen(gr.resolve(""), fake)
		j := gr.note(ref, "")
		if err := gr.ensure(generate, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		if j == nil || len(j.req.Params) != 0 {
			t.Fatal("provider parameters", j)
		}
		for _, plan := range j.plans {
			data, err := os.ReadFile(filepath.Join(cfg.OutputDir, plan.files["paper"]))
			if err != nil {
				t.Fatal(err)
			}
			im, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if im.Bounds().Size() != want {
				t.Fatalf("%s got %v want %v err %v recipe %+v", ref, im.Bounds(), want, err, plan.recipes["paper"])
			}
		}
		return j
	}
	a := run("gen:Frame", true, image.Pt(20, 16))
	cfg.Variants.EdgeTrim = "off"
	bjob := run("gen:Frame", false, image.Pt(20, 16))
	c := run("gen:Frame?edge_trim=2", false, image.Pt(16, 12))
	if fake.calls != 1 || a.stem != bjob.stem || a.stem != c.stem || !slices.Equal(a.masks, c.masks) {
		t.Fatal("unexpected regeneration")
	}
	for _, v := range []string{"-1", "1.3", "yes"} {
		if _, err := planVariants(cfg.Variants, map[string]string{"edge_trim": v}); err == nil {
			t.Fatal(v)
		}
	}
}

func TestImageScopeOffline(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	delete(cfg.Variants.Recipes, "jade")
	cfg.Postprocess.TrimLetterbox = new(false)
	src := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			c := color.RGBA{255, 218, 98, 255}
			if min(x, y, 95-x, 95-y) == 12 {
				c = color.RGBA{81, 32, 151, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	fake := &fakeImageGen{bytes: b.Bytes()}
	run := func(ai bool, refs ...string) *genJob {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		withImageGen(gr.resolve(""), fake)
		var job *genJob
		for _, ref := range refs {
			j := gr.note("gen:Frame"+ref, "")
			if j == nil || len(j.req.Params) != 0 || job != nil && job != j {
				t.Fatalf("scope leaked to provider %v", gr.variantErr)
			}
			job = j
		}
		if err := gr.ensure(ai, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		return job
	}
	first := run(true, "")
	j := run(false, "", "?scope=all", "?scope=none", "?scope=interior", "?scope=exterior")
	if len(j.plans) != 4 || fake.calls != 1 || j.stem != first.stem || !slices.Equal(j.masks, first.masks) {
		t.Fatal("scope changed the master or cache")
	}
	for _, plan := range j.plans {
		if len(plan.files) != 2 {
			t.Fatal(plan.files)
		}
		for name, file := range plan.files {
			if plan.scope == "none" && file != j.filename {
				t.Fatal("original was replaced")
			}
			data, err := os.ReadFile(filepath.Join(cfg.OutputDir, file))
			if err != nil {
				t.Fatal(err)
			}
			im, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if plan.scope == "exterior" {
				want := src.RGBAAt(0, 0)
				if name == "blue-hour" {
					want = color.RGBA{51, 68, 102, 255}
				}
				if im.At(0, 0) != want || im.At(48, 48) != src.At(48, 48) || im.At(12, 45) != src.At(12, 45) {
					t.Fatal("scope crossed the frame", name)
				}
			}
			if plan.scope == "interior" && im.At(0, 0) != src.At(0, 0) {
				t.Fatal("exterior changed")
			}
		}
	}
	if _, err := planVariants(cfg.Variants, map[string]string{"scope": "unknown"}); err == nil {
		t.Fatal("accepted invalid scope")
	}
}

func TestDefaultEdgeTrim(t *testing.T) {
	cfg := variantConfig("").Variants
	for _, tc := range []struct {
		params       map[string]string
		paper, other string
	}{
		{nil, "auto", "auto"},
		{map[string]string{"scope": "exterior", "variants": "blue-hour"}, "auto", "auto"},
		{map[string]string{"scope": "interior"}, "", ""},
		{map[string]string{"scope": "none"}, "", ""},
		{map[string]string{"edge_trim": "off"}, "off", "auto"},
		{map[string]string{"edge_trim": "6"}, "6", "auto"},
	} {
		p, err := planVariants(cfg, tc.params)
		if err != nil {
			t.Fatal(err)
		}
		if p.recipes["paper"].EdgeTrim != tc.paper || p.recipes["blue-hour"].EdgeTrim != tc.other || p.recipes["jade"].EdgeTrim != "" {
			t.Fatalf("%v: %+v", tc.params, p.recipes)
		}
	}
	p, err := planVariants(nil, map[string]string{"palette": "sky:112233"})
	if err != nil || p.recipes["master"].EdgeTrim != "" {
		t.Fatal("standalone palette changed", err)
	}
}

func TestBundledImageRecipes(t *testing.T) {
	for _, theme := range render.BuiltinThemes() {
		t.Run(theme, func(t *testing.T) {
			root, cache, out := t.TempDir(), t.TempDir(), t.TempDir()
			eng, err := render.New(root, theme)
			if err != nil {
				t.Fatal(err)
			}
			v := eng.Meta().Image.Variants
			if v == nil || variantsRequested(v, nil) {
				t.Fatal("expected opt-in theme recipes")
			}
			resolved, err := resolvePaletteTokens(v, eng.Asset)
			if err != nil {
				t.Fatal(err)
			}
			day, night := resolved.Recipes["light"].Palette, resolved.Recipes["dark"].Palette
			for _, role := range []string{"sky", "accent", "ink"} {
				if day[role] == "" || night[role] == "" || day[role] == night[role] {
					t.Fatalf("invalid %s: %v %v", role, day, night)
				}
			}
			if theme == "little-internet" && (day["sky"] != "#FFDB69" || night["sky"] != "#1B152A" || night["accent"] != "#D4B8FF" || night["paper"] != "#FFF7E1") {
				t.Fatalf("cover inks: %v %v", day, night)
			}
			const ref = "gen:Kettle?variants=all"
			mustWrite(t, filepath.Join(root, "page.md"), "---\ntitle: Kettle\nhero: "+ref+"\n---\n![Tea](<"+ref+">)\n")
			g := variantConfig(cache)
			g.SystemPrompt = "House"
			g.Variants = v
			gr := newGenResolver(g, "", "", "House", false, nil)
			gr.themeAsset = eng.Asset
			j := gr.note(ref, "")
			if j == nil || gr.variantErr != nil {
				t.Fatal(gr.variantErr)
			}
			mustWrite(t, filepath.Join(cache, j.stem+".png"), string(testPrint(t)))
			cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}, Sites: []core.Site{{Title: "Demo", Theme: theme, BaseURL: "https://example.invalid/"}}}
			g.Variants = nil
			cfg.Generation.Image = g
			if _, err := Run(cfg, Options{OutDir: out}); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(out, "page/index.html"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(b), `data-appearance="dark"`) != 2 || strings.Count(string(b), "-variant-light-") < 2 {
				t.Error("missing inline or hero variant")
			}
		})
	}
}

func TestProjectThemeInheritsImageRecipes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "themes", "project")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "theme.yaml"), "base: little-internet\nimage:\n  variants:\n    tuning: manual\n")
	mustWrite(t, filepath.Join(dir, "style.css"), `@import url("little-internet.css"); :root { --print-dark-ink: #473653; }`)
	eng, err := render.New(root, "project")
	if err != nil {
		t.Fatal(err)
	}
	meta := eng.Meta()
	v, err := resolvePaletteTokens(meta.Image.Variants, eng.Asset)
	if err != nil {
		t.Fatal(err)
	}
	if v == nil || v.Tuning != "manual" || v.Recipes["dark"].Palette["ink"] != "#473653" || v.Recipes["light"].Palette["sky"] != "#FFDB69" || variantsRequested(v, nil) || meta.Description != "" || meta.Image.GenAI.SystemPrompt != "" {
		t.Fatalf("unexpected inherited defaults: %+v", v)
	}
}
