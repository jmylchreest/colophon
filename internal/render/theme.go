package render

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
)

//go:embed themes
var builtinThemes embed.FS

// DefaultTheme is used when a site/environment names no theme (and the "default" alias maps to
// it). press is the canonical default; the bare "default" theme remains as press's vendor/asset
// parent (press inherits it via the base marker), not as a user-facing theme.
const DefaultTheme = "press"

// baseMarker is an optional one-line file in a built-in theme naming another built-in
// it inherits from (templates + static assets). It lets a brand theme (e.g. press) reuse
// the default theme's vendored fonts/JS without duplicating ~5MB of embedded bytes.
const baseMarker = "base"

// BuiltinThemes lists the embedded theme names, sorted.
func BuiltinThemes() []string {
	entries, _ := fs.ReadDir(builtinThemes, "themes")
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// ExtractTheme copies a built-in theme's own files to destDir (e.g. themes/<name>/ in a
// project) so the author can edit them; the on-disk copy then overrides the built-in.
// Inherited base-theme files (e.g. the vendored assets) are left in the binary and still
// resolve at build, so the eject stays small. It returns the slash-relative paths written.
func ExtractTheme(name, destDir string) ([]string, error) {
	sub, err := fs.Sub(builtinThemes, "themes/"+name)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(BuiltinThemes(), name) {
		return nil, fmt.Errorf("unknown built-in theme %q (have: %s)", name, strings.Join(BuiltinThemes(), ", "))
	}
	var written []string
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == baseMarker {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		out := filepath.Join(destDir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return err
		}
		written = append(written, p)
		return nil
	})
	return written, err
}

// themeSource reads theme files, preferring an on-disk override over the built-in theme(s).
// Built-in themes live under internal/render/themes/<name>/ (embedded); a built-in may
// inherit a base via the `base` marker (base-first in layers). A project may override any
// file by placing it at themes/<name>/ in the project root (diskDir, highest precedence).
type themeSource struct {
	diskDir string  // optional on-disk override dir (symlinks resolved when listing assets)
	layers  []fs.FS // base-first, overlay-last: reads check overlay→base, assets union all
}

func newThemeSource(root, theme string) (*themeSource, error) {
	// A site naming no theme, or "default" explicitly, gets press. The alias is applied here (the
	// site's chosen theme) and not in embeddedLayers, so press's own `base: default` marker still
	// resolves to the literal default theme it inherits its vendored assets from.
	if theme == "" || theme == "default" {
		theme = DefaultTheme
	}
	layers, err := embeddedLayers(theme)
	if err != nil {
		return nil, err
	}
	ts := &themeSource{layers: layers}
	// A project theme dir overrides the built-in per-file (and may add files). It is used
	// for both a named built-in's overrides and an entirely custom (on-disk) theme.
	dir := filepath.Join(root, "themes", theme)
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		ts.diskDir = dir
		// Only project themes may select an embedded parent. Keeping this
		// one-way prevents recursive lookups across project directories.
		if base := (&themeSource{diskDir: dir}).readMeta().Base; base != "" {
			if !slices.Contains(BuiltinThemes(), base) {
				return nil, fmt.Errorf("theme %q: unknown built-in base %q", theme, base)
			}
			ts.layers, err = embeddedLayers(base)
			if err != nil {
				return nil, err
			}
		}
	}
	return ts, nil
}

// embeddedLayers returns the base→overlay FS layers for a theme name. A known built-in
// resolves to its own FS, prefixed by its base theme's layers if it declares one. An
// unknown name falls back to the default theme as a single base layer, so a project-only
// (on-disk) theme still inherits the default's templates and vendored assets.
func embeddedLayers(name string) ([]fs.FS, error) {
	if sub, err := fs.Sub(builtinThemes, "themes/"+name); err == nil {
		_, tmplErr := fs.Stat(sub, "page.html")
		hasTemplate := tmplErr == nil
		// A `base` marker lets a theme inherit another theme's templates, app.js and CSS;
		// the theme's own files still override per name. This lets a theme ship only a
		// style.css (tokens) and reuse the base theme's chrome — even without its own
		// templates, which then resolve from the base layer.
		if b, err := fs.ReadFile(sub, baseMarker); err == nil {
			if base := strings.TrimSpace(string(b)); base != "" && base != name {
				baseLayers, err := embeddedLayers(base)
				if err != nil {
					return nil, err
				}
				return append(baseLayers, sub), nil
			}
		}
		if hasTemplate {
			return []fs.FS{sub}, nil
		}
	}
	// Unknown name (or a base-only theme with no templates) inherits the default theme's full
	// layer chain — so a project-only on-disk theme still gets its chrome and vendored assets.
	// Guard against self-recursion if the default is itself missing.
	if name == DefaultTheme {
		return nil, fmt.Errorf("default theme %q is not a valid built-in", DefaultTheme)
	}
	return embeddedLayers(DefaultTheme)
}

// has reports whether the theme provides a file by this name, checking the on-disk override
// then each embedded layer (overlay → base). Used to resolve optional per-page-type templates.
func (t *themeSource) has(name string) bool {
	if t.diskDir != "" {
		if _, err := os.Stat(filepath.Join(t.diskDir, filepath.FromSlash(name))); err == nil {
			return true
		}
	}
	for _, layer := range t.layers {
		if _, err := fs.Stat(layer, name); err == nil {
			return true
		}
	}
	return false
}

//go:embed manual-content.html
var manualContent []byte

func (t *themeSource) read(name string) ([]byte, error) {
	if t.diskDir != "" {
		filename := filepath.Join(t.diskDir, filepath.FromSlash(name))
		// Theme overrides can be aliases. Check the target before reading it
		// as a template, favicon or ordinary asset under another name.
		if info, err := os.Lstat(filename); err == nil && info.Mode()&os.ModeSymlink != 0 {
			target, err := filepath.EvalSymlinks(filename)
			if err != nil {
				return nil, err
			}
			if core.AudioSidecarPath(target) || strings.EqualFold(filepath.Ext(target), ".wav") {
				return nil, fmt.Errorf("theme file %q links to private audio or its sidecar", name)
			}
		}
		if b, err := os.ReadFile(filename); err == nil {
			return b, nil
		}
	}
	var lastErr error
	for i := len(t.layers) - 1; i >= 0; i-- { // overlay → base
		if b, err := fs.ReadFile(t.layers[i], name); err == nil {
			return b, nil
		} else {
			lastErr = err
		}
	}
	if name == "manual-content.html" {
		return manualContent, nil
	}
	if lastErr == nil {
		lastErr = fs.ErrNotExist
	}
	return nil, lastErr
}

// staticAssets lists the theme's non-template files (everything but *.html and the base
// marker), slash-paths relative to the theme root, unioning every layer (base→overlay)
// with any on-disk override so a project can add assets (fonts, extra CSS). On-disk
// override dirs may be symlinks (e.g. a fixture pointing at contrib/themes/<name>); they
// are resolved before walking so the real files are found. The build copies each verbatim.
func (t *themeSource) staticAssets() ([]string, error) {
	seen := map[string]struct{}{}
	add := func(p string) {
		if !strings.HasSuffix(p, ".html") && p != baseMarker && p != themeMetaFile {
			seen[p] = struct{}{}
		}
	}
	for _, layer := range t.layers {
		if err := fs.WalkDir(layer, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			add(p)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if t.diskDir != "" {
		base := t.diskDir
		if resolved, err := filepath.EvalSymlinks(t.diskDir); err == nil {
			base = resolved
		}
		_ = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if rel, err := filepath.Rel(base, p); err == nil {
				add(filepath.ToSlash(rel))
			}
			return nil
		})
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
