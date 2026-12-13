package render

import (
	yaml "go.yaml.in/yaml/v3"

	"github.com/jmylchreest/colophon/internal/core"
)

// themeMetaFile is the optional per-theme manifest, read with the same override/base
// layering as any other theme file.
const themeMetaFile = "theme.yaml"

// ThemeMeta is a theme's optional metadata (theme.yaml). Unknown keys are ignored.
type ThemeMeta struct {
	Base       string `yaml:"base"`
	TrimVendor bool   `yaml:"trim_vendor"`

	Description string     `yaml:"description"`
	Image       ThemeImage `yaml:"image"`
}

// ThemeImage groups image-related theme settings. GenAI namespaces the
// generation-time hints (system prompt today; attention/negative prompt/etc. later).
type ThemeImage struct {
	Variants *core.ImageVariants `yaml:"variants"`
	GenAI    ThemeGenAI          `yaml:"genai"`
}

// ThemeGenAI holds defaults applied to AI image generation for posts using this theme.
type ThemeGenAI struct {
	// SystemPrompt is the house style folded into every generated image's prompt unless
	// a post overrides or suppresses it. Empty falls back to the theme Description.
	SystemPrompt string `yaml:"system_prompt"`
}

// readMeta parses the theme's theme.yaml (across override/base layers), or the zero
// value when absent. A malformed file is treated as absent so it never breaks a build.
func (t *themeSource) readMeta() ThemeMeta {
	b, err := t.read(themeMetaFile)
	if err != nil {
		return ThemeMeta{}
	}
	var m ThemeMeta
	if err := yaml.Unmarshal(b, &m); err != nil {
		return ThemeMeta{}
	}
	// A project manifest can select an embedded parent without repeating its
	// recipes. Keep prompts local so adding variants never changes plain jobs.
	if t.diskDir != "" && len(t.layers) > 0 && m.Base != "" {
		parent := (&themeSource{layers: t.layers}).readMeta()
		m.Image.Variants = core.MergeImageVariants(parent.Image.Variants, m.Image.Variants)
	}
	return m
}
