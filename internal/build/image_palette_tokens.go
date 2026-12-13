package build

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
)

// Resolve bindings once per profile, before constructing either the provider
// request or local cache keys. Never write a resolved colour back to the config.
func resolvePaletteTokens(cfg *core.ImageVariants, asset func(string) ([]byte, error)) (*core.ImageVariants, error) {
	if cfg == nil {
		return nil, nil
	}
	out := *cfg
	out.Recipes = maps.Clone(cfg.Recipes)
	var tokens themeTokens
	for name, r := range out.Recipes {
		appearance := r.Appearance
		if appearance == "" {
			appearance = name
		}
		if !variantName.MatchString(appearance) {
			return nil, fmt.Errorf("recipe %s: invalid appearance %q", name, appearance)
		}
		scheme := r.Scheme
		if scheme == "" && (appearance == "light" || appearance == "dark") {
			scheme = appearance
		}
		if scheme != "" && scheme != "light" && scheme != "dark" {
			return nil, fmt.Errorf("recipe %s: invalid scheme %q (expected light or dark)", name, scheme)
		}
		palette := map[string]string{}
		maps.Copy(palette, cfg.Roles)
		maps.Copy(palette, r.Palette)
		for role, value := range palette {
			if !strings.HasPrefix(value, "var(") {
				continue
			}
			if tokens == nil {
				tokens = themeTokens{}
				if asset == nil {
					return nil, fmt.Errorf("image palette requires a theme stylesheet")
				}
				if err := tokens.load(asset, "style.css"); err != nil {
					return nil, fmt.Errorf("image palette: %w", err)
				}
			}
			colour, err := tokens.colour(value, appearance, scheme)
			if err != nil {
				return nil, fmt.Errorf("recipe %s role %s (%s): %w", name, role, value, err)
			}
			palette[role] = colour
		}
		r.Palette = palette
		out.Recipes[name] = r
	}
	return &out, nil
}

// Only the theme token contract is supported, not the general CSS cascade.
// The empty key holds :root declarations. An appearance overrides those.
type themeTokens map[string]map[string]string

var (
	tokenRef      = regexp.MustCompile(`^var\(\s*(--[a-zA-Z0-9_-]+)\s*\)$`)
	tokenHex      = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)
	tokenPair     = regexp.MustCompile(`^light-dark\(\s*([^,]+),\s*([^,]+)\)$`)
	tokenSelector = regexp.MustCompile(`^(?:html|:root)?\[data-theme\s*=\s*["']?([a-z][a-z0-9_-]*)["']?\]$`)
	tokenSupports = regexp.MustCompile(`^@supports\s*\(\s*color\s*:\s*light-dark\([^()]*\)\s*\)$`)
	tokenImport   = regexp.MustCompile(`^@import\s+(?:url\(\s*)?["']?([a-zA-Z0-9_./-]+\.css)["']?\s*\)?$`)
	// Preserve quoted strings as units so braces or semicolons inside content
	// declarations cannot introduce fake blocks or assignments.
	cssParts = regexp.MustCompile(`(?s)/\*.*?\*/|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[{};]`)
)

func (t themeTokens) colour(value, appearance, scheme string) (string, error) {
	seen := map[string]bool{}
	for {
		if tokenHex.MatchString(value) {
			return strings.ToUpper(value), nil
		}
		if pair := tokenPair.FindStringSubmatch(value); pair != nil {
			switch scheme {
			case "light":
				value = strings.TrimSpace(pair[1])
			case "dark":
				value = strings.TrimSpace(pair[2])
			default:
				return "", fmt.Errorf("set scheme to light or dark for %s", value)
			}
			continue
		}
		ref := tokenRef.FindStringSubmatch(value)
		if ref == nil {
			return "", fmt.Errorf("unsupported theme colour %q (expected #RRGGBB, var() or light-dark())", value)
		}
		key := ref[1]
		if seen[key] {
			return "", fmt.Errorf("cyclic theme token %s", key)
		}
		seen[key] = true
		next, ok := t[appearance][key]
		if !ok {
			next, ok = t[""][key]
		}
		if !ok {
			return "", fmt.Errorf("missing theme token %s for %s", key, appearance)
		}
		value = next
	}
}

// Walk local theme CSS imports in source order through the engine's inherited
// asset lookup. Never fetch URLs or follow imports outside the theme.
func (t themeTokens) load(asset func(string) ([]byte, error), entry string) error {
	active := map[string]bool{}
	count := 0
	var read func(string) error
	read = func(name string) error {
		count++
		if count > 128 || active[name] {
			return fmt.Errorf("cyclic or excessive theme imports at %q", name)
		}
		active[name] = true
		defer delete(active, name)
		data, err := asset(name)
		if err != nil {
			return fmt.Errorf("reading theme asset %q: %w", name, err)
		}
		return t.scan(string(data), func(rel string) error {
			file := path.Join(path.Dir(name), rel)
			if path.IsAbs(rel) || !fs.ValidPath(file) {
				return fmt.Errorf("invalid theme import %q", rel)
			}
			return read(file)
		})
	}
	return read(entry)
}

func (t themeTokens) scan(css string, include func(string) error) error {
	var stack []string
	var buf strings.Builder
	start := 0
	for _, loc := range cssParts.FindAllStringIndex(css, -1) {
		buf.WriteString(css[start:loc[0]])
		part := css[loc[0]:loc[1]]
		start = loc[1]
		switch part[0] {
		case '/':
			buf.WriteByte(' ')
			continue
		case '"', '\'':
			buf.WriteString(part)
			continue
		}
		stmt := strings.TrimSpace(buf.String())
		buf.Reset()
		if part == "{" {
			stack = append(stack, stmt)
			continue
		}
		if len(stack) == 0 {
			if part == "}" {
				return fmt.Errorf("unexpected closing brace in theme stylesheet")
			}
			if imp := tokenImport.FindStringSubmatch(stmt); imp != nil {
				if err := include(imp[1]); err != nil {
					return err
				}
			}
			continue
		}
		sel := stack[len(stack)-1]
		if len(stack) == 1 || (len(stack) == 2 && tokenSupports.MatchString(stack[0])) {
			if key, val, ok := strings.Cut(stmt, ":"); ok && strings.HasPrefix(key, "--") {
				m := tokenSelector.FindStringSubmatch(sel)
				if sel == ":root" || m != nil {
					mode := ""
					if m != nil {
						mode = m[1]
					}
					if t[mode] == nil {
						t[mode] = map[string]string{}
					}
					t[mode][strings.TrimSpace(key)] = strings.TrimSpace(val)
				}
			}
		}
		if part == "}" {
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) != 0 {
		return fmt.Errorf("unclosed block in theme stylesheet")
	}
	return nil
}
