package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/pkg/art"
)

// A job describes a single provider call. References sharing its master can
// request different subsets or strengths without changing that call's identity.
type variantPlan struct {
	scope   string
	cfg     *core.ImageVariants
	key     string
	recipes map[string]core.ImageRecipe
	files   map[string]string
}

var variantName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

func validStrength(s float64) bool { return s >= 0 && s <= 1 }

var sceneParams = []string{"scope", "edge_trim", "tuning", "shadow", "interior", "background_cleanup", "background_role"}

func tuned(r core.ImageRecipe) bool { return r.Tuning != "" && r.Tuning != string(art.Manual) }

// Explicit zero differs from an omitted control when a tuner is active.
func applyOverrides(s art.Settings, r core.ImageRecipe) art.Settings {
	if r.Strength != nil {
		s.Strength = *r.Strength
	}
	if r.Contrast != nil {
		s.Contrast = *r.Contrast
	}
	if r.BackgroundCleanup != nil {
		s.Exterior = *r.BackgroundCleanup
	}
	if r.Interior != nil {
		s.Interior = *r.Interior
	}
	if r.Shadow != nil {
		s.Shadow = r.Shadow
	}
	if r.ShadowOff {
		s.Shadow = nil
	}
	return s
}

func edgeTrimPixels(raw string) (int, error) {
	switch raw {
	case "", "off", "auto":
		return 0, nil
	}
	pixels, err := strconv.Atoi(raw)
	if err != nil || pixels < 0 {
		return 0, fmt.Errorf("edge_trim must be auto, off or a non-negative pixel count")
	}
	return pixels, nil
}

func effects(r core.ImageRecipe) (art.Effects, error) {
	s := applyOverrides(art.Settings{Strength: 1}, r)
	e := art.Effects{Cleanup: s.Exterior, Shadow: s.Shadow, Interior: s.Interior}
	if err := art.Tuning(r.Tuning).Validate(); err != nil {
		return e, err
	}
	if _, err := edgeTrimPixels(r.EdgeTrim); err != nil {
		return e, err
	}
	if r.ShadowOff && r.Shadow != nil {
		return e, fmt.Errorf("set either shadow or shadow_off")
	}
	if !validStrength(s.Exterior) || !validStrength(s.Interior) || s.Shadow != nil && !validStrength(*s.Shadow) {
		return e, fmt.Errorf("background_cleanup, interior and shadow must be within 0..1")
	}
	if e.Cleanup > 0 || e.Shadow != nil || tuned(r) || r.EdgeTrim == "auto" {
		bg, err := recipeBackground(r)
		if err != nil {
			return e, err
		}
		e.Background = bg
	}
	return e, nil
}

func recipeBackground(r core.ImageRecipe) (color.RGBA, error) {
	role := r.BackgroundRole
	if role == "" {
		role = "sky"
	}
	rgb, err := hex.DecodeString(strings.TrimPrefix(r.Palette[role], "#"))
	if err != nil || len(rgb) != 3 {
		return color.RGBA{}, fmt.Errorf("missing background colour for role %q", role)
	}
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}, nil
}

// A theme supplies recipes but cannot opt a site into generation.
func siteImageVariants(theme, project, site *core.ImageVariants) *core.ImageVariants {
	if theme != nil {
		v := *theme
		v.Enabled = nil
		theme = &v
	}
	return core.MergeImageVariants(core.MergeImageVariants(theme, project), site)
}

func variantsRequested(cfg *core.ImageVariants, params map[string]string) bool {
	if raw, ok := params["variants"]; ok {
		return raw != "off"
	}
	return cfg != nil && cfg.Enabled != nil && *cfg.Enabled
}

func planVariants(cfg *core.ImageVariants, params map[string]string) (*variantPlan, error) {
	// A standalone palette creates a synthetic recipe below, but keeps manual defaults.
	list, explicit := params["variants"]
	if !variantsRequested(cfg, params) {
		cfg = nil
		explicit = false
	} else if cfg == nil || len(cfg.Recipes) == 0 {
		return nil, fmt.Errorf("no image variants configured: define recipes in the theme, project or site")
	}
	configured := cfg != nil
	if raw, ok := params["palette"]; ok {
		// A palette alone opts into a single corrected image. On a theme with
		// variants, override individual master inks without mutating the config.
		if cfg == nil {
			cfg = &core.ImageVariants{Default: "master", Recipes: map[string]core.ImageRecipe{"master": {}}}
		}
		overrides := *cfg
		overrides.Recipes = maps.Clone(cfg.Recipes)
		source, ok := cfg.Recipes[cfg.Default]
		if !ok {
			return nil, fmt.Errorf("missing default recipe %q", cfg.Default)
		}
		inks := map[string]string{}
		for _, entry := range strings.Split(raw, ",") {
			role, value, found := strings.Cut(entry, ":")
			role = strings.TrimSpace(role)
			if !found || inks[role] != "" {
				return nil, fmt.Errorf("invalid or duplicate palette entry %q", entry)
			}
			inks[role] = "#" + strings.TrimPrefix(strings.TrimSpace(value), "#")
		}
		if err := art.Validate(inks); err != nil {
			return nil, err
		}
		for k, v := range source.Palette {
			if _, exists := inks[k]; !exists {
				inks[k] = v
			}
		}
		source.Palette = inks
		overrides.Recipes[cfg.Default] = source
		cfg = &overrides
	}
	if cfg == nil {
		for _, key := range sceneParams {
			if _, ok := params[key]; ok {
				return nil, fmt.Errorf("%s requires a palette or variants", key)
			}
		}

		return nil, nil
	}
	source, ok := cfg.Recipes[cfg.Default]
	if !ok {
		return nil, fmt.Errorf("missing default recipe %q", cfg.Default)
	}
	if err := art.Tuning(cfg.Tuning).Validate(); err != nil {
		return nil, err
	}
	if _, err := edgeTrimPixels(cfg.EdgeTrim); err != nil {
		return nil, err
	}
	if configured {
		policy := cfg.Tuning
		if policy == "" {
			policy = string(art.Auto)
		}
		inherited := *cfg
		inherited.Recipes = maps.Clone(cfg.Recipes)
		for name, r := range inherited.Recipes {
			if r.Tuning == "" {
				r.Tuning = policy
			}
			if r.EdgeTrim == "" {
				r.EdgeTrim = cfg.EdgeTrim
			}
			inherited.Recipes[name] = r
		}
		cfg = &inherited
		source = cfg.Recipes[cfg.Default]
	}
	automatic := map[string]string{}
	for name, recipe := range cfg.Recipes {
		if recipe.Contrast != nil && !validStrength(*recipe.Contrast) {
			return nil, fmt.Errorf("%s: contrast must be within 0..1", name)
		}
		if len(cfg.Appearances) == 0 {
			mode := recipe.Appearance
			if mode == "" {
				mode = name
			}
			if !variantName.MatchString(mode) || automatic[mode] != "" {
				return nil, fmt.Errorf("invalid or duplicate appearance %q", mode)
			}
			automatic[mode] = name
		}
		if !variantName.MatchString(name) {
			return nil, fmt.Errorf("invalid name %q", name)
		}
		if err := art.Validate(recipe.Palette); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for role := range recipe.Palette {
			if len(role) > 64 || source.Palette[role] == "" {
				return nil, fmt.Errorf("%s: invalid or missing master role %q", name, role)
			}
		}
		if recipe.Strength != nil && !validStrength(*recipe.Strength) {
			return nil, fmt.Errorf("%s: strength must be within 0..1", name)
		}
	}
	for mode, name := range cfg.Appearances {
		if _, ok := cfg.Recipes[name]; !ok || !variantName.MatchString(mode) {
			return nil, fmt.Errorf("invalid appearance mapping %q to %q", mode, name)
		}
	}
	recipes := maps.Clone(cfg.Recipes)
	if explicit && list != "all" {
		recipes = map[string]core.ImageRecipe{cfg.Default: source}
		for _, v := range strings.Split(list, ",") {
			name := strings.TrimSpace(v)
			recipe, ok := cfg.Recipes[name]
			if !ok {
				return nil, fmt.Errorf("unknown recipe %q", name)
			}
			recipes[name] = recipe
		}
	}
	if raw, ok := params["strength"]; ok {
		s, err := strconv.ParseFloat(raw, 64)
		if err != nil || !validStrength(s) {
			return nil, fmt.Errorf("strength must be within 0..1")
		}
		source.Strength = &s
		recipes[cfg.Default] = source
	}
	if raw, ok := params["contrast"]; ok {
		s, err := strconv.ParseFloat(raw, 64)
		if err != nil || !validStrength(s) {
			return nil, fmt.Errorf("contrast must be within 0..1")
		}
		source.Contrast = &s
		recipes[cfg.Default] = source
	}
	for _, key := range sceneParams {
		raw, ok := params[key]
		if !ok {
			continue
		}
		switch key {
		case "edge_trim":
			source.EdgeTrim = raw
		case "tuning":
			if raw == "" {
				return nil, fmt.Errorf("tuning requires a strategy")
			}
			for name, r := range recipes {
				r.Tuning = raw
				recipes[name] = r
			}
			source.Tuning = raw
		case "background_role":
			source.BackgroundRole = raw
		case "background_cleanup":
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return nil, fmt.Errorf("background_cleanup must be within 0..1")
			}
			source.BackgroundCleanup = &v
		case "shadow", "interior":
			if key == "shadow" && raw == "off" {
				source.Shadow = nil
				source.ShadowOff = true
				continue
			}
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || !validStrength(v) {
				return nil, fmt.Errorf("%s must be within 0..1", key)
			}
			if key == "shadow" {
				source.Shadow = &v
				source.ShadowOff = false
			} else {
				source.Interior = &v
			}
		}
	}
	recipes[cfg.Default] = source
	for name, r := range recipes {
		if _, err := effects(r); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(automatic) > 0 {
		resolved := *cfg
		resolved.Appearances = automatic
		cfg = &resolved
	}
	scope := params["scope"]
	switch scope {
	case "all", "":
		scope = ""
	case "interior", "none":
	case "exterior":
		for name, r := range recipes {
			if r.Strength != nil && *r.Strength == 0 {
				continue
			}
			if _, err := recipeBackground(r); err != nil {
				return nil, fmt.Errorf("%s: scope=exterior: %w", name, err)
			}
		}
	default:
		return nil, fmt.Errorf("unknown scope %q (use all, exterior, interior or none)", scope)
	}
	// Resolve the implicit default after reference overrides. Accent-only
	// recipes lack a ground colour, and interior/none preserve the margin.
	if configured && scope != "interior" && scope != "none" {
		for name, r := range recipes {
			if r.EdgeTrim != "" {
				continue
			}
			if _, err := recipeBackground(r); err == nil {
				r.EdgeTrim = "auto"
				recipes[name] = r
			}
		}
	}
	key, _ := json.Marshal([]any{cfg.Default, cfg.Appearances, recipes, scope})
	return &variantPlan{scope: scope, cfg: cfg, key: string(key), recipes: recipes}, nil
}

func (p *variantPlan) system(base string) string {
	r := p.recipes[p.cfg.Default]
	return strings.TrimSpace(strings.TrimSpace(base+"\n"+r.Prompt) + "\n" + palettePrompt(r.Palette))
}

func (j *genJob) publicFiles() []string {
	if len(j.plans) == 0 {
		return []string{j.filename}
	}
	set := map[string]bool{}
	for _, plan := range j.plans {
		for _, name := range plan.files {
			set[name] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// Variant assets never share the master stem's dot-extension prefix. The
// master is the immutable input to every render, including colour correction.
const variantVersion = 1

func imageDigest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

type tuningRecord struct {
	art.Decision
	Applied art.Settings `json:"applied"`
}
type variantMetadata struct {
	Scope    string            `json:"scope,omitempty"`
	Tuning   *tuningRecord     `json:"tuning,omitempty"`
	Version  int               `json:"version"`
	Master   string            `json:"master_sha256"`
	Source   art.Palette       `json:"source"`
	MaskRole string            `json:"mask_role,omitempty"`
	Masks    map[string]string `json:"mask_sha256,omitempty"`
	Variant  string            `json:"variant,omitempty"`
	Recipe   *core.ImageRecipe `json:"recipe,omitempty"`
	SHA256   string            `json:"sha256,omitempty"`
}

func (meta variantMetadata) fileSuffix(key []byte) string {
	label := "variant-" + meta.Variant
	if meta.MaskRole != "" {
		label = "mask-" + meta.MaskRole
	}
	return "-" + label + "-" + imageDigest(key)[:20] + ".png"
}

// Sidecars are the commit point. A partial write or a changed file is a
// cache miss, never a reason to trust a mask from another master.
func (j *genJob) variantAsset(meta variantMetadata, create func(*variantMetadata) ([]byte, error)) (string, []byte, error) {
	key, err := json.Marshal(meta)
	if err != nil {
		return "", nil, err
	}
	name := j.stem + meta.fileSuffix(key)
	dst := filepath.Join(j.ri.cacheDir, name)
	if err := checkImageCachePaths(dst); err != nil {
		return "", nil, err
	}
	var saved variantMetadata
	if b, err := os.ReadFile(dst + ".json"); err == nil && json.Unmarshal(b, &saved) == nil {
		hash := saved.SHA256
		saved.SHA256 = ""
		saved.Tuning = nil // derived on a cache miss, not part of the input key
		if k, _ := json.Marshal(saved); string(k) == string(key) {
			if data, err := os.ReadFile(dst); err == nil && imageDigest(data) == hash {
				return name, data, nil
			}
		}
	}
	data, err := create(&meta)
	if err != nil {
		return "", nil, err
	}
	meta.SHA256 = imageDigest(data)
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", nil, err
	}
	if err := os.WriteFile(dst, data, 0644); err != nil {
		return "", nil, err
	}
	if err := os.WriteFile(dst+".json", append(b, '\n'), 0644); err != nil {
		return "", nil, err
	}
	return name, data, nil
}

func (j *genJob) deriveVariants() error {
	var master []byte
	for _, key := range slices.Sorted(maps.Keys(j.plans)) {
		plan := j.plans[key]
		if plan.files != nil {
			continue
		}
		if master == nil {
			data, err := os.ReadFile(filepath.Join(j.ri.cacheDir, j.filename))
			if err != nil {
				return err
			}
			master = data
		}
		source := art.Palette(plan.recipes[plan.cfg.Default].Palette)
		base := variantMetadata{Version: variantVersion, Master: imageDigest(master), Source: source}
		var generated map[string][]byte
		masks := map[string][]byte{}
		hashes := map[string]string{}
		for _, role := range slices.Sorted(maps.Keys(source)) {
			meta := base
			meta.MaskRole = role
			name, mask, err := j.variantAsset(meta, func(_ *variantMetadata) ([]byte, error) {
				if generated == nil {
					var err error
					generated, err = art.Masks(master, source)
					if err != nil {
						return nil, err
					}
				}
				return generated[role], nil
			})
			if err != nil {
				return err
			}
			masks[role] = mask
			hashes[role] = imageDigest(mask)
			if !slices.Contains(j.masks, name) {
				j.masks = append(j.masks, name)
			}
		}
		// A separate namespace keeps a user ink named "shadow" distinct.
		scene := map[string][]byte{}
		sceneHashes := maps.Clone(hashes)
		var detected map[string][]byte
		for _, role := range []string{"exterior", "shadow", "interior"} {
			meta := base
			meta.MaskRole = "_" + role
			name, mask, err := j.variantAsset(meta, func(_ *variantMetadata) ([]byte, error) {
				if detected == nil {
					var err error
					detected, err = art.SceneMasks(master)
					if err != nil {
						return nil, err
					}
				}
				return detected[role], nil
			})
			if err != nil {
				return err
			}
			scene[role] = mask
			sceneHashes[meta.MaskRole] = imageDigest(mask)
			if !slices.Contains(j.masks, name) {
				j.masks = append(j.masks, name)
			}
		}
		var tuner *art.Tuner
		files := map[string]string{}
		for _, name := range slices.Sorted(maps.Keys(plan.recipes)) {
			recipe := plan.recipes[name]
			manual := applyOverrides(art.Settings{Strength: 1}, recipe)
			if manual.Strength == 0 || plan.scope == "none" {
				files[name] = j.filename
				continue
			}
			meta := base
			meta.Version = 2 // Edge-aware rendering. Keep version 1 masks reusable.
			meta.Masks = hashes
			meta.Variant = name
			meta.Scope = plan.scope
			meta.Recipe = &recipe
			enabled := manual.Exterior > 0 || manual.Shadow != nil || manual.Interior > 0
			if plan.scope != "" || enabled || tuned(recipe) || recipe.EdgeTrim == "auto" {
				meta.Masks = sceneHashes
			}
			if tuned(recipe) {
				meta.Version = 3 // Bump when tuning rules change.
			}
			if recipe.EdgeTrim == "auto" {
				meta.Version = 4 // Preserve inset borders in automatic edge cleanup.
			}
			if recipe.Tuning == string(art.Auto) && plan.scope != "exterior" {
				meta.Version = 5 // Auto restores foreground tones after a large drop in background brightness.
			}
			render := func(saved *variantMetadata) ([]byte, error) {
				if plan.scope == "exterior" {
					bg, err := recipeBackground(recipe)
					if err != nil {
						return nil, err
					}
					return art.RenderExterior(master, scene["exterior"], bg)
				}
				if tuned(recipe) {
					if tuner == nil {
						var err error
						tuner, err = art.NewTuner(master, masks, scene)
						if err != nil {
							return nil, err
						}
					}
					decision, err := tuner.FindTunedDefaults(art.Tuning(recipe.Tuning), recipe.Palette, recipe.BackgroundRole)
					if err != nil {
						return nil, err
					}
					applied := applyOverrides(decision.Defaults, recipe)
					saved.Tuning = &tuningRecord{decision, applied}
					return tuner.Render(recipe.Palette, recipe.BackgroundRole, applied)
				}
				if enabled {
					e, err := effects(recipe)
					if err != nil {
						return nil, err
					}
					return art.RenderScene(master, masks, scene, recipe.Palette, manual.Strength, manual.Contrast, e)
				}
				return art.RenderWithContrast(master, masks, recipe.Palette, manual.Strength, manual.Contrast)
			}
			file, _, err := j.variantAsset(meta, func(saved *variantMetadata) ([]byte, error) {
				data, err := render(saved)
				if err != nil {
					return nil, err
				}
				if plan.scope == "interior" {
					data, err = art.RenderInterior(master, data, scene["exterior"])
					if err != nil {
						return nil, err
					}
				}
				pixels, err := edgeTrimPixels(recipe.EdgeTrim)
				if err != nil {
					return nil, err
				}
				if recipe.EdgeTrim == "auto" && plan.scope != "interior" {
					e, err := effects(recipe)
					if err != nil {
						return nil, err
					}
					return art.CleanEdgesPNG(data, scene["exterior"], e.Background)
				}
				if pixels > 0 {
					return art.TrimPNG(data, pixels)
				}
				return data, nil
			})
			if err != nil {
				return err
			}
			files[name] = file
		}
		plan.files = files
	}
	return nil
}

// Picture uses native media queries without JS. Press updates the media
// attributes in response to the reader's explicit appearance choice.
type variantLinks struct {
	Relative, Absolute map[string]string
	Picture            string
}

func (gr *genResolver) variantURLs(ref, profile, basePath, baseURL string, router *core.Router) variantLinks {
	var links variantLinks
	g, ok := parseGenRef(ref)
	if !ok || !gr.active() {
		return links
	}
	_, plan := gr.register(g, profile, false)
	if plan == nil || plan.files == nil {
		return links
	}
	links.Relative = map[string]string{}
	links.Absolute = map[string]string{}
	for key, file := range plan.files {
		links.Relative[key], links.Absolute[key], _ = generatedURL(file, basePath, baseURL, router)
	}
	modes := plan.cfg.Appearances
	var sources strings.Builder
	for _, mode := range slices.Sorted(maps.Keys(modes)) {
		name := modes[mode]
		if name == plan.cfg.Default || links.Relative[name] == "" {
			continue
		}
		media := "not all"
		if mode == "light" || mode == "dark" {
			media = "(prefers-color-scheme: " + mode + ")"
		}
		fmt.Fprintf(&sources, `<source data-appearance="%s" media="%s" srcset="%s">`, mode, media, html.EscapeString(links.Relative[name]))
	}
	if sources.Len() > 0 {
		links.Picture = "<picture data-image-variants>" + sources.String()
	}
	return links
}

// palettePrompt describes the master inks in stable order.
func palettePrompt(p art.Palette) string {
	if len(p) == 0 {
		return ""
	}
	pieces := make([]string, 0, len(p))
	for _, r := range slices.Sorted(maps.Keys(p)) {
		pieces = append(pieces, r+" "+strings.ToUpper(p[r]))
	}
	return "Match these colour roles: " + strings.Join(pieces, ", ") + ". Do not print the colour codes or labels."
}
