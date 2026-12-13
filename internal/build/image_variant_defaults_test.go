package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

func TestInactiveVariantRecipesAreInert(t *testing.T) {
	cfg := variantConfig(t.TempDir())
	theme := cfg.Variants
	theme.Roles = map[string]string{"sky": "var(--missing)"}
	theme.Recipes["paper"] = core.ImageRecipe{}
	cfg.Variants = siteImageVariants(theme, nil, nil)
	gr := newGenResolver(cfg, "", "", "House", false, nil)
	reads := 0
	gr.themeAsset = func(string) ([]byte, error) { reads++; return nil, fmt.Errorf("unexpected stylesheet read") }
	plain := gr.note("gen:Clock", "")
	off := gr.note("gen:Clock?variants=off", "")
	cfg.Variants = nil
	original := newGenResolver(cfg, "", "", "House", false, nil).note("gen:Clock", "")
	if plain == nil || plain != off || plain.stem != original.stem || plain.req.System != "House" || len(plain.plans) != 0 || reads != 0 || gr.variantErr != nil {
		t.Fatalf("dormant variants changed plain image: %v", gr.variantErr)
	}
	inline := gr.note("gen:Clock?palette=ink:113355", "")
	if inline == nil || reads != 0 || len(inline.plans) != 1 {
		t.Fatal("inline palette used theme", gr.variantErr)
	}
	if gr.note("gen:Clock?variants=all", "") != nil || reads != 1 || gr.variantErr == nil {
		t.Fatal("explicit request skipped CSS validation")
	}
}

func TestSiteVariantDefaults(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, config.ConfigFile), `
sites:
  - id: plain
    title: Plain
    base_url: https://plain.invalid/
    image_variants:
      enabled: false
  - id: prints
    title: Prints
    base_url: https://prints.invalid/
    image_variants:
      enabled: true
      tuning: manual
      edge_trim: off
generation:
  image:
    provider: minimax
    variants:
      enabled: true
      default: day
      recipes:
        day: {palette: {sky: "#ffeeaa"}}
        night: {palette: {sky: "#121212"}}
    profiles:
      draft:
        variants: {enabled: false}
`)
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, site := range cfg.Sites {
		g := cfg.Generation.Image
		g.Variants = siteImageVariants(nil, g.Variants, site.ImageVariants)
		gr := newGenResolver(g, "", root, "", false, nil)
		for _, tc := range []struct {
			query  string
			count  int
			tuning string
		}{
			{"", i * 2, "manual"}, {"?variants=off", 0, ""}, {"?profile=draft", 0, ""},
			{"?variants=all", 2, []string{"auto", "manual"}[i]},
			{"?variants=night&tuning=manual", 2, "manual"},
			{"?variants=day&tuning=auto", 1, "auto"},
			{"?profile=draft&variants=all&tuning=adaptive", 2, "adaptive"},
		} {
			j := gr.note("gen:Print"+tc.query, "")
			if j == nil || len(j.req.Params) > 0 {
				t.Fatalf("%s %s: %v", site.ID, tc.query, gr.variantErr)
			}
			ref, _ := parseGenRef("gen:Print" + tc.query)
			_, p := gr.register(ref, "", false)
			if tc.count == 0 {
				if p != nil {
					t.Fatalf("%s %s: unexpected plan", site.ID, tc.query)
				}
				continue
			}
			if p == nil || len(p.recipes) != tc.count {
				t.Fatalf("%s %s: missing editions", site.ID, tc.query)
			}
			for _, r := range p.recipes {
				if r.Tuning != tc.tuning || i == 1 && r.EdgeTrim != "off" {
					t.Fatalf("%s %s: %+v", site.ID, tc.query, r)
				}
			}
		}
	}
	if cfg.Generation.Image.Variants.Tuning != "" || !*cfg.Generation.Image.Variants.Enabled {
		t.Fatal("site changed shared settings")
	}
}

func TestBuildSiteVariantOptIn(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}}
	cache := t.TempDir()
	g := variantConfig(cache)
	g.Variants.Enabled = nil
	g.SystemPrompt = "House"
	cfg.Generation.Image = g
	mustWrite(t, filepath.Join(root, "post.md"), "---\ntitle: Frame\n---\n![A](<gen:Frame>)\n\n![B](<gen:Frame?variants=blue-hour>)\n\n![C](<gen:Frame?variants=off>)\n")
	gr := newGenResolver(g, "", "", "House", false, nil)
	for _, ref := range []string{"gen:Frame", "gen:Frame?variants=blue-hour"} {
		j := gr.note(ref, "")
		mustWrite(t, filepath.Join(cache, j.stem+".png"), string(testPrint(t)))
	}
	for _, enabled := range []bool{false, true, false} {
		site := core.Site{Title: "Demo", BaseURL: "https://example.invalid/"}
		want := 1
		if enabled {
			site.ImageVariants = &core.ImageVariants{Enabled: new(true)}
			want = 2
		}
		cfg.Sites = []core.Site{site}
		out := t.TempDir()
		if _, err := Run(cfg, Options{OutDir: out}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(out, "post/index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(string(data), "<picture data-image-variants>"); got != want {
			t.Fatalf("enabled %v got %d pictures want %d", enabled, got, want)
		}
	}
}
