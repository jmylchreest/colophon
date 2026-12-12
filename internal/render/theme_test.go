package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractTheme(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "themes", "minimal")
	written, err := ExtractTheme("minimal", dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 {
		t.Fatal("ExtractTheme wrote nothing")
	}
	if _, err := os.Stat(filepath.Join(dest, "page.html")); err != nil {
		t.Errorf("page.html should be on disk: %v", err)
	}
	if _, err := ExtractTheme("nope", filepath.Join(dir, "x")); err == nil {
		t.Error("unknown theme should error")
	}
}

func TestThemeSelection(t *testing.T) {
	// The minimal theme ships no vendored JS; the default theme does.
	minimal, err := newThemeSource("", "minimal")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := minimal.read("page.html"); err != nil {
		t.Fatalf("minimal page.html: %v", err)
	}
	assets, err := minimal.staticAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets {
		if strings.HasPrefix(a, "vendor/") {
			t.Errorf("minimal theme should ship no vendored assets, got %q", a)
		}
		if strings.HasSuffix(a, ".html") {
			t.Errorf("staticAssets must exclude templates, got %q", a)
		}
	}
}

func TestThemeDefaultHasVendor(t *testing.T) {
	def, err := newThemeSource("", "default")
	if err != nil {
		t.Fatal(err)
	}
	assets, err := def.staticAssets()
	if err != nil {
		t.Fatal(err)
	}
	var hasVendor, hasCSS bool
	for _, a := range assets {
		hasVendor = hasVendor || strings.HasPrefix(a, "vendor/")
		hasCSS = hasCSS || a == "style.css"
	}
	if !hasVendor {
		t.Error("default theme should ship vendored assets")
	}
	if !hasCSS {
		t.Error("default theme should ship style.css")
	}
}

func TestBaseThemeInheritsAssets(t *testing.T) {
	// press is an overlay built-in: it declares `base: default`, so it must inherit the
	// default theme's vendored assets (fonts/JS) while serving its own templates + CSS.
	press, err := newThemeSource("", "press")
	if err != nil {
		t.Fatal(err)
	}
	// Its own page template renders, not a fallback.
	eng, err := New("", "press")
	if err != nil {
		t.Fatal(err)
	}
	body, err := eng.Render("page.html", nil)
	if err != nil {
		t.Fatalf("press page.html: %v", err)
	}
	if !strings.Contains(body, "topbar") {
		t.Error("press should serve its own page.html (expected its topbar markup)")
	}
	assets, err := press.staticAssets()
	if err != nil {
		t.Fatal(err)
	}
	var hasFonts, hasCSS, leakedBase bool
	for _, a := range assets {
		hasFonts = hasFonts || a == "vendor/fonts.css"
		hasCSS = hasCSS || a == "style.css"
		leakedBase = leakedBase || a == baseMarker
	}
	if !hasFonts {
		t.Error("press should inherit the default theme's vendored fonts")
	}
	if !hasCSS {
		t.Error("press should ship its own style.css")
	}
	if leakedBase {
		t.Errorf("the %q marker must not be emitted as a static asset", baseMarker)
	}
}

func TestUnknownThemeFallsBackToDefault(t *testing.T) {
	// A name with no built-in and no on-disk dir inherits the default's templates.
	ts, err := newThemeSource("", "does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.read("page.html"); err != nil {
		t.Errorf("unknown theme should fall back to default's page.html: %v", err)
	}
}

func TestStockThemesLoadRequestClientOnInteractiveManualPages(t *testing.T) {
	for _, name := range []string{"default", "press", "press-broadsheet", "press-gazette", "minimal"} {
		t.Run(name, func(t *testing.T) {
			eng, err := New("", name)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				layout       string
				tester, want bool
			}{{"layouts/manual.html", true, true}, {"layouts/manual.html", false, false}, {"page.html", true, false}} {
				html, err := eng.Render(tc.layout, map[string]any{"base_path": "/test/", "has_api_tester": tc.tester})
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(html, "data-docref-client") != tc.want || (name == "minimal" && strings.Contains(html, "<script ") != tc.want) {
					t.Errorf("%s, tester %v: unexpected script inclusion", tc.layout, tc.tester)
				}
			}
		})
	}
}

func TestThemeSelectorInRenderedLayouts(t *testing.T) {
	for _, tc := range []struct{ root, theme string }{
		{"", "default"}, {"", "press-broadsheet"}, {"", "press-gazette"},
		{"", "little-internet"}, {"../../site", "docs"}, {"../../contrib", "signal"}, {"../../contrib", "obsidian"},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			engine, err := New(tc.root, tc.theme)
			if err != nil {
				t.Fatal(err)
			}
			for _, layout := range []string{"index.html", "page.html", "layouts/manual.html"} {
				page, err := engine.Render(layout, map[string]any{"base_path": "/project/"})
				if err != nil {
					t.Fatal(err)
				}
				folded := tc.theme == "little-internet" || tc.theme == "docs"
				for _, marker := range []string{`class="paper-menu"`, `class="paper-system"`, `/project/paper-menu.js`} {
					if strings.Contains(page, marker) != folded || strings.Count(page, marker) > 1 {
						t.Errorf("%s: unexpected selector markup for %s", layout, marker)
					}
				}
				for _, want := range []string{`role="radiogroup"`, `value="light"`, `value="dark"`, `value="system"`, `/project/appearance.js`, `/project/appearance.css`} {
					if strings.Count(page, want) != 1 {
						t.Errorf("%s should include %s once", layout, want)
					}
				}
			}
		})
	}
}

func TestProjectThemeBase(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "themes", "custom")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(dir, "theme.yaml")
	if err := os.WriteFile(meta, []byte("base: little-internet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := newThemeSource(root, "custom")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"little-internet.css", "components/header.html", "type/newsreader-LICENSE.txt", "vendor/fonts/LICENSE.txt"} {
		if _, err := src.read(file); err != nil {
			t.Error(err)
		}
	}
	if _, err := ExtractTheme("little-internet", filepath.Join(root, "export")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(meta, []byte("base: custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := newThemeSource(root, "custom"); err == nil {
		t.Error("expected unknown embedded base error")
	}
}

func TestSearchFieldPlacement(t *testing.T) {
	engine, err := New("", "little-internet")
	if err != nil {
		t.Fatal(err)
	}
	for _, inline := range []bool{true, false} {
		page, err := engine.Render("components/search.html", map[string]any{
			"search": true, "inline_search": inline, "search_prompt": "Find a page",
		})
		if err != nil {
			t.Fatal(err)
		}
		before, after, found := strings.Cut(page, `class="search-panel"`)
		if !found || strings.Count(page, "<input") != 1 || strings.Contains(before, "<input") != inline ||
			strings.Contains(before, "search-toggle") == inline || !strings.Contains(after, "search-results") ||
			!strings.Contains(page, `placeholder="Find a page"`) {
			t.Errorf("incorrect search markup for inline=%t: %s", inline, page)
		}
	}
}
