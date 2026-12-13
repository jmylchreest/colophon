package build

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestTenImageAppearances(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	cfg.Variants = &core.ImageVariants{Enabled: new(true), Default: "light", Roles: map[string]string{"sky": "var(--cover)", "ink": "var(--text)"}, Recipes: map[string]core.ImageRecipe{}}
	css := ":root { --text: #512097; --cover: #ffda62; }"
	for i, mode := range strings.Fields("light dark dawn dusk forest sea clay slate berry sand") {
		cfg.Variants.Recipes[mode] = core.ImageRecipe{Contrast: new(0.7)}
		if i > 0 {
			css += fmt.Sprintf(`[data-theme="%s"] { --cover: #%02x3355; }`, mode, 12*i)
		}
	}
	gr := newGenResolver(cfg, "", "", "House", false, nil)
	gr.themeAsset = func(string) ([]byte, error) { return []byte(css), nil }
	fake := &fakeImageGen{bytes: testPrint(t)}
	withImageGen(gr.resolve(""), fake)
	const ref = "gen:Books"
	const subset = "gen:Books?variants=forest,sea&contrast=0.25"
	j := gr.note(ref, "")
	gr.note(subset, "")
	if err := gr.ensure(true, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	links := gr.variantURLs(ref, "", "/", "https://test.invalid/", nil)
	sub := gr.variantURLs(subset, "", "/", "https://test.invalid/", nil)
	if len(links.Relative) != 10 || strings.Count(links.Picture, "<source ") != 9 || !strings.Contains(links.Picture, `data-appearance="forest"`) || len(sub.Relative) != 3 || links.Relative["light"] == sub.Relative["light"] || links.Relative["forest"] != sub.Relative["forest"] {
		t.Fatal(links, sub)
	}
	if fake.calls != 1 || len(j.masks) != 5 || j.req.Params["contrast"] != "" {
		t.Fatal(fake.calls, j)
	}
	for _, v := range []string{"-1", "NaN", "1.1", "no"} {
		if _, err := planVariants(variantConfig("").Variants, map[string]string{"contrast": v}); err == nil {
			t.Fatal(v)
		}
	}
}
