package build

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestImagePaletteTokens(t *testing.T) {
	files := map[string]string{
		"style.css": `@import url("theme/colours.css");
			/* :root { --cover: #123456; } */
			p::before { content: "} :root { --cover: invalid; }"; }
			html[data-theme="sunset"] { --link: #DEFA01; }
			:root[data-theme='winter'] { --cover: #112233 }
			[data-theme="fern"] { --cover: #009966 }`,
		"theme/colours.css": `@import "../base.css";
			:root { --cover: #ffdb69; --accent: var(--link); }
			@supports (color: light-dark(black, white)) {
			  :root { --cover: light-dark(#ffdb69, #1b152a);
			    --link: light-dark(var(--primary), #ffda62) }
			}
			.example { --cover: #000000; }`,
		"base.css": `:root { --primary: #512097; --cover: #999999; }`,
	}
	cfg := &core.ImageVariants{
		Default: "paper",
		Roles:   map[string]string{"paper": "var(--cover)", "ink": "var(--accent)"},
		Recipes: map[string]core.ImageRecipe{
			"paper": {Scheme: "light"}, "dark": {},
			"inkprint": {Appearance: "sunset", Scheme: "dark"},
			"winter":   {Palette: map[string]string{"ink": "#334455"}},
			"fern":     {Scheme: "light"},
		},
	}
	resolved, err := resolvePaletteTokens(cfg, func(name string) ([]byte, error) {
		if content, ok := files[name]; ok {
			return []byte(content), nil
		}
		return nil, fmt.Errorf("unexpected read %s", name)
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, expected := range map[string]map[string]string{
		"paper":    {"paper": "#FFDB69", "ink": "#512097"},
		"dark":     {"paper": "#1B152A", "ink": "#FFDA62"},
		"inkprint": {"paper": "#1B152A", "ink": "#DEFA01"},
		"winter":   {"paper": "#112233", "ink": "#334455"},
		"fern":     {"paper": "#009966", "ink": "#512097"},
	} {
		if got := resolved.Recipes[name].Palette; !maps.Equal(got, expected) {
			t.Errorf("%s got %v, want %v", name, got, expected)
		}
	}
	if cfg.Recipes["paper"].Palette != nil || cfg.Roles["ink"] != "var(--accent)" {
		t.Fatal("resolution mutated the source configuration")
	}
}

func TestImagePaletteTokenErrors(t *testing.T) {
	for _, tc := range []struct{ css, want string }{
		{`:root {--ink: var(--other)}`, "missing theme token --other"},
		{`:root {--ink: var(--other); --other: var(--ink)}`, "cyclic theme token"},
		{`:root {--ink: light-dark(#ffffff,#000000)}`, "set scheme"},
		{`:root {--ink: rgb(0,0,0)}`, "unsupported theme colour"},
		{`@import url("../other.css");`, "invalid theme import"},
		{`@import "style.css";`, "cyclic or excessive"},
		{`@import "https://example.test/theme.css";`, "missing theme token"},
	} {
		cfg := variantConfig(t.TempDir())
		cfg.Variants.Recipes["paper"] = core.ImageRecipe{Palette: map[string]string{"ink": "var(--ink)"}}
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		gr.themeAsset = func(name string) ([]byte, error) {
			if name != "style.css" {
				t.Fatalf("unsafe read %q", name)
			}
			return []byte(tc.css), nil
		}
		if gr.note("gen:Books", "") != nil || gr.variantErr == nil || !strings.Contains(gr.variantErr.Error(), tc.want) {
			t.Errorf("CSS %s, got %v, want %s", tc.css, gr.variantErr, tc.want)
		}
	}
}

func TestImagePaletteTokenCacheIdentity(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	cfg.Variants.Roles = map[string]string{"sky": "var(--cover)"}
	cfg.Variants.Recipes = map[string]core.ImageRecipe{"paper": {Scheme: "light"}, "blue-hour": {Scheme: "dark"}}
	job := func(light, dark string) *genJob {
		gr := newGenResolver(cfg, "", "", "House", false, nil)
		gr.themeAsset = func(string) ([]byte, error) {
			return []byte(fmt.Sprintf(":root { --cover: light-dark(%s, %s); }", light, dark)), nil
		}
		j := gr.note("gen:Books?strength=0.8&contrast=0.4", "")
		if j == nil || !strings.Contains(j.req.System, light) || strings.Contains(j.req.System, dark) || len(j.req.Params) != 0 {
			t.Fatalf("unexpected master request %+v (%v)", j, gr.variantErr)
		}
		return j
	}
	first := job("#FFDB69", "#1B152A")
	next := job("#FFDB69", "#123456")
	if first.stem != next.stem || first.stem == job("#112233", "#123456").stem {
		t.Fatal("only the source CSS token should affect master identity")
	}
	for key := range first.plans {
		if _, ok := next.plans[key]; ok {
			t.Fatal("target change did not update the local plan")
		}
	}
}
