package core

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// defaultProfile is the implicit name of the unnamed (default) generation block, so
// `speech_profile: default` / `image_profile: default` explicitly select it.
const defaultProfile = "default"

// Generation configures colophon's optional AI media generation, one block per modality
// (image, speech). Each block names a provider profile; credentials are shared across
// modalities through the per-provider env var, or set per block via api_key.
type Generation struct {
	// Enabled is the master switch for all AI generation (images + speech). Nil or true → on;
	// false → no new generation happens (no provider/API calls) even with --generate-ai, while
	// any already-generated, committed assets are still served. The quick "turn it all off" button.
	Enabled *bool     `yaml:"enabled,omitempty"`
	Image   ImageGen  `yaml:"image,omitempty"`
	Speech  SpeechGen `yaml:"speech,omitempty"`
}

// Active reports whether AI generation is switched on (default true).
func (g Generation) Active() bool { return g.Enabled == nil || *g.Enabled }

// SpeechGen configures readings for posts. A post, author or persona can override Voice.
//
// The piper provider requires Model to identify a voice pack. It sends one
// line of narration to piper-tts or piper on stdin and reads a temporary WAV.
// Voice, when set, is the numeric speaker ID. The command provider runs
// colophon-speech with the narration on stdin, Model in COLOPHON_MODEL and
// Voice in COLOPHON_VOICE. It expects a mono 16-bit PCM WAV on stdout.
type SpeechGen struct {
	Enabled   *bool  `yaml:"enabled,omitempty"`    // per-modality guard + per-post audio default; nil/true → on
	Provider  string `yaml:"provider,omitempty"`   // minimax | elevenlabs | piper | command
	Model     string `yaml:"model,omitempty"`      // overrides the profile default
	Voice     string `yaml:"voice,omitempty"`      // default voice id
	Source    string `yaml:"source,omitempty"`     // "wav" (default) | "raw" | "mp3"; what the provider is asked to emit
	Output    string `yaml:"output,omitempty"`     // "ogg" (default) | "wav"; the delivery format for generated readings
	OutputDir string `yaml:"output_dir,omitempty"` // cache dir; default content/assets/generated
	// PronunciationDict applies pronunciation dictionaries to generated readings, per language.
	// Each ref is either a built-in name shipped under contrib (e.g. "en_GB", "es_ES") or a path
	// (relative to site root) to a YAML dict ({pronunciations: [{word, ipa|say}]}); legacy JSON
	// tone/map files also load. A naked scalar (`pronunciation_dict: en_GB`) is sugar for the
	// site's default language; a map (`pronunciation_dict: {en: en_GB, es: es_ES}`) keys dicts by
	// BCP-47 tag, matched exact-then-base (es-MX → es). A post whose language has no entry gets
	// no dictionary — an English dict never rewrites a Spanish reading.
	PronunciationDict PronunciationDicts `yaml:"pronunciation_dict,omitempty"`
	// Reuse controls cache reuse when the renderer changes (provider/model/voice). "exact"
	// (default) re-renders on any change; "content" reuses an existing reading of the same text
	// (any prior voice) instead of re-rendering, so swapping providers doesn't regenerate.
	Reuse       string `yaml:"reuse,omitempty"`
	BaseURL     string `yaml:"base_url,omitempty"`    // overrides the profile endpoint
	APIPath     string `yaml:"api_path,omitempty"`    // overrides the profile request path
	APIKey      string `yaml:"api_key,omitempty"`     // inline key, usually "{env:VAR}"; else profile env var
	Concurrency int    `yaml:"concurrency,omitempty"` // max clips generated in parallel; <=0 → default
	// Transcript controls how a post's content is turned into spoken text — what to do with
	// blocks that don't read well aloud (code, math, tables, diagrams).
	Transcript SpeechTranscript `yaml:"transcript,omitempty"`
	// Profiles are named alternate speech configurations, selectable per environment or per
	// post via `speech_profile:`. Each inherits this (default) block and overrides only the
	// fields it sets; voice/model ids are provider-specific, so a profile that switches provider
	// should set its own. The unnamed block above is the implicit profile "default".
	Profiles map[string]SpeechGen `yaml:"profiles,omitempty"`
}

// ResolveProfile returns the speech config for a named profile: the default block with the
// named profile's overrides layered on (scalars replace, maps deep-merge). An empty name (or
// "default") returns the default block. An unknown name is an error listing what's configured.
func (g SpeechGen) ResolveProfile(name string) (SpeechGen, error) {
	if name = strings.TrimSpace(name); name == "" || name == defaultProfile {
		out := g
		out.Profiles = nil
		return out, nil
	}
	p, ok := g.Profiles[name]
	if !ok {
		return SpeechGen{}, fmt.Errorf("unknown speech profile %q (have: %s)", name, profileNames(g.Profiles))
	}
	return mergeSpeechGen(g, p), nil
}

// SpeechTranscript configures the prose extraction that feeds text-to-speech. Blocks maps a
// block type to a handling: "cue" (replace with a spoken cue), "drop" (remove silently),
// "keep" (read its text aloud), or — for inline_code only — "spell" (read symbols as words,
// so a path like /etc/foo is voiced "slash etc slash foo" instead of "divided by"). WrapUp
// appends a closing note when any block was cued. Recognised types: code, math_display,
// math_inline, table, diagram, inline_code. Callouts and blockquotes are always read.
type SpeechTranscript struct {
	Pauses           SpeechPauses      `yaml:"pauses,omitempty"`
	StructuralPauses *bool             `yaml:"structural_pauses,omitempty"`
	Blocks           map[string]string `yaml:"blocks,omitempty"`
	WrapUp           *bool             `yaml:"wrap_up,omitempty"`
	// ExpandAcronyms reads acronym glossary terms as their expansion in speech (SSH → "Secure
	// Shell") so they're spoken as words, not letters. Nil/true → on. Only glossary entries that
	// look like acronym expansions are affected (an all-caps term with a short Title-Case
	// definition whose letters spell the acronym); ordinary terms like "Rust" are left alone.
	ExpandAcronyms *bool `yaml:"expand_acronyms,omitempty"`
}

// SpeechPauses holds optional overrides so profiles can inherit individual timings.
type SpeechPauses struct {
	TitleBefore     *PauseDuration `yaml:"title_before,omitempty"`
	TitleAfter      *PauseDuration `yaml:"title_after,omitempty"`
	ParagraphBefore *PauseDuration `yaml:"paragraph_before,omitempty"`
	ParagraphAfter  *PauseDuration `yaml:"paragraph_after,omitempty"`
	ListItemBefore  *PauseDuration `yaml:"list_item_before,omitempty"`
	ListItemAfter   *PauseDuration `yaml:"list_item_after,omitempty"`
	// Older snapshots exposed these names. The last two apply only between siblings.
	BeforeTitle  *PauseDuration `yaml:"before_title,omitempty"`
	Title        *PauseDuration `yaml:"title,omitempty"`
	ParagraphEnd *PauseDuration `yaml:"paragraph_end,omitempty"`
	ListItem     *PauseDuration `yaml:"list_item,omitempty"`
}

// PauseDuration stores milliseconds at the precision supported by speech providers.
type PauseDuration int

func (d *PauseDuration) UnmarshalText(text []byte) error {
	value, err := ParsePauseDuration(string(text))
	if err == nil {
		*d = value
	}
	return err
}

// ParsePauseDuration accepts unitless milliseconds and rounds once for all providers.
func ParsePauseDuration(text string) (PauseDuration, error) {
	raw := strings.TrimSpace(text)
	if strings.Trim(raw, "0123456789.") == "" {
		raw += "ms"
	}
	v, err := time.ParseDuration(raw)
	if err != nil || v < 0 || v > 3*time.Second {
		return 0, fmt.Errorf("invalid narration pause %q: use milliseconds or a duration from 0 to 3s", text)
	}
	if v == 0 {
		return 0, nil
	}
	return PauseDuration(max(10, v.Round(10*time.Millisecond).Milliseconds())), nil
}

func (d PauseDuration) MarshalText() ([]byte, error) { return []byte(fmt.Sprintf("%dms", d)), nil }

// Milliseconds returns the override or the caller's default.
func (d *PauseDuration) Milliseconds(fallback int) int {
	if d == nil {
		return fallback
	}
	return int(*d)
}

// defaultSpeechBlocks: the visual blocks default to a spoken cue; inline math is dropped
// (it sits mid-sentence); inline code is spelled out (paths/flags read intelligibly).
// Anything unlisted is kept (read aloud).
var defaultSpeechBlocks = map[string]string{
	"code": "cue", "math_display": "cue", "math_inline": "drop", "table": "cue", "diagram": "cue",
	"inline_code": "spell",
}

// Block returns the handling for a block type, applying the defaults for omitted keys.
func (t SpeechTranscript) Block(typ string) string {
	if t.Blocks != nil {
		if b, ok := t.Blocks[typ]; ok {
			switch b = strings.ToLower(strings.TrimSpace(b)); b {
			case "cue", "drop", "keep", "spell":
				return b
			}
		}
	}
	if d, ok := defaultSpeechBlocks[typ]; ok {
		return d
	}
	return "keep"
}

// WrapsUp reports whether to append the closing "visit the post" note (default true).
func (t SpeechTranscript) WrapsUp() bool { return t.WrapUp == nil || *t.WrapUp }

// ExpandsAcronyms reports whether acronym glossary terms are read as their expansion (default true).
func (t SpeechTranscript) ExpandsAcronyms() bool { return t.ExpandAcronyms == nil || *t.ExpandAcronyms }

// Configured reports whether a speech provider has been selected.
func (g SpeechGen) Configured() bool { return strings.TrimSpace(g.Provider) != "" }

// On reports whether speech generation is switched on (default true). It also serves as the
// per-post `audio:` default: with a provider configured and this on, posts read aloud by
// default unless they set `audio: false`.
func (g SpeechGen) On() bool { return g.Enabled == nil || *g.Enabled }

// ImageGen configures the image generator that satisfies `gen:` references in
// frontmatter (hero:/image:) and content (![alt](<gen:…>)). Provider selects a
// built-in profile that supplies the driver, endpoint and default model; the
// remaining fields override the profile. The API key is taken from APIKey when set
// (typically a {env:VAR} reference) else from the profile's default env var, so the
// secret stays in the environment and is never required in the config file.
//
// The command provider runs colophon-image with the prompt and optional
// house style separated by a blank line on stdin. COLOPHON_MODEL carries the
// required model name. COLOPHON_PARAMS contains the merged parameters as JSON.
// The command must write one PNG or JPEG to stdout.
type ImageGen struct {
	Variants *ImageVariants `yaml:"variants,omitempty"` // optional local recolouring, also supplied by theme.yaml

	Enabled      *bool             `yaml:"enabled,omitempty"`       // per-modality guard; nil/true → on
	Provider     string            `yaml:"provider,omitempty"`      // google | minimax | openai | together | deepinfra | custom | command
	Model        string            `yaml:"model,omitempty"`         // overrides the profile's default model
	OutputDir    string            `yaml:"output_dir,omitempty"`    // cache dir for images + sidecars; default content/assets/generated
	BaseURL      string            `yaml:"base_url,omitempty"`      // overrides the profile endpoint (required for `custom`)
	APIPath      string            `yaml:"api_path,omitempty"`      // overrides the profile request path (OpenAI-compatible hosts)
	APIKey       string            `yaml:"api_key,omitempty"`       // inline key, usually "{env:VAR}"; empty → profile's default env var
	Defaults     map[string]string `yaml:"defaults,omitempty"`      // default tuning params (e.g. aspect: "16:9") applied to every request
	Concurrency  int               `yaml:"concurrency,omitempty"`   // max images generated in parallel; <=0 → default
	SystemPrompt string            `yaml:"system_prompt,omitempty"` // house style, overrides the theme's; per-ref ?systemprompt= overrides this
	Postprocess  ImagePostprocess  `yaml:"postprocess,omitempty"`   // deterministic fixes applied to generated bytes
	// Reuse controls cache reuse when the renderer changes (provider/model). "exact" (default)
	// re-generates when the provider/model differs from the cached image's sidecar; "content"
	// reuses any existing image for the same prompt/style/params instead of regenerating.
	Reuse string `yaml:"reuse,omitempty"`
	// Profiles are named alternate image configurations, selectable per environment or per post
	// via `image_profile:` (or per `gen:` ref via ?profile=). Each inherits this (default) block
	// and overrides only what it sets. The unnamed block above is the implicit profile "default".
	Profiles map[string]ImageGen `yaml:"profiles,omitempty"`
}

// ResolveProfile returns the image config for a named profile: the default block with the named
// profile's overrides layered on (scalars replace, maps deep-merge). An empty name (or "default")
// returns the default block. An unknown name is an error listing what's configured.
func (g ImageGen) ResolveProfile(name string) (ImageGen, error) {
	if name = strings.TrimSpace(name); name == "" || name == defaultProfile {
		out := g
		out.Profiles = nil
		return out, nil
	}
	p, ok := g.Profiles[name]
	if !ok {
		return ImageGen{}, fmt.Errorf("unknown image profile %q (have: %s)", name, profileNames(g.Profiles))
	}
	return mergeImageGen(g, p), nil
}

// ImageVariants declares the reference inks and named local recolourings.
// Controls can be inherited independently of the palette definition.
type ImageVariants struct {
	Enabled     *bool                  `yaml:"enabled,omitempty"` // opt in to variants on plain gen: references
	EdgeTrim    string                 `yaml:"edge_trim,omitempty" json:"edge_trim,omitempty"`
	Tuning      string                 `yaml:"tuning,omitempty"`
	Roles       map[string]string      `yaml:"roles,omitempty"` // shared palette bindings, overridden per recipe
	Default     string                 `yaml:"default"`
	Recipes     map[string]ImageRecipe `yaml:"recipes"`
	Appearances map[string]string      `yaml:"appearances,omitempty"`
}

// MergeImageVariants layers controls independently from the recipe set.
// A replacement palette definition must not inherit unrelated theme inks.
// The returned settings never mutate the shared theme or another site.
func MergeImageVariants(base, override *ImageVariants) *ImageVariants {
	if override == nil {
		return base
	}
	if base == nil {
		return override
	}
	v := *base
	if override.Recipes != nil || override.Roles != nil || override.Default != "" || override.Appearances != nil {
		v.Default, v.Recipes, v.Roles, v.Appearances = override.Default, override.Recipes, override.Roles, override.Appearances
	}
	if override.Enabled != nil {
		v.Enabled = override.Enabled
	}
	if override.Tuning != "" {
		v.Tuning = override.Tuning
	}
	if override.EdgeTrim != "" {
		v.EdgeTrim = override.EdgeTrim
	}
	return &v
}

type ImageRecipe struct {
	EdgeTrim          string            `yaml:"edge_trim,omitempty" json:"edge_trim,omitempty"`
	Tuning            string            `yaml:"tuning,omitempty" json:"tuning,omitempty"`
	ShadowOff         bool              `yaml:"shadow_off,omitempty" json:"shadow_off,omitempty"`
	BackgroundRole    string            `yaml:"background_role,omitempty" json:"background_role,omitempty"`
	BackgroundCleanup *float64          `yaml:"background_cleanup,omitempty" json:"background_cleanup,omitempty"`
	Shadow            *float64          `yaml:"shadow,omitempty" json:"shadow,omitempty"`
	Interior          *float64          `yaml:"interior,omitempty" json:"interior,omitempty"`
	Contrast          *float64          `yaml:"contrast,omitempty" json:"contrast,omitempty"`
	Scheme            string            `yaml:"scheme,omitempty" json:"scheme,omitempty"`
	Appearance        string            `yaml:"appearance,omitempty" json:"appearance,omitempty"`
	Palette           map[string]string `yaml:"palette" json:"palette"`
	Prompt            string            `yaml:"prompt,omitempty" json:"prompt,omitempty"`
	Strength          *float64          `yaml:"strength,omitempty" json:"strength,omitempty"`
}

// ImagePostprocess configures deterministic fixes applied to a freshly generated image
// before it is cached (a namespace so future steps can be added).
type ImagePostprocess struct {
	// TrimLetterbox removes solid black letterbox/pillarbox bars some providers bake in, then
	// re-frames to the requested aspect. Nil/true → on (a no-op when there are no bars).
	TrimLetterbox *bool `yaml:"trim_letterbox,omitempty"`
}

// TrimsLetterbox reports whether letterbox trimming is enabled (default true).
func (p ImagePostprocess) TrimsLetterbox() bool { return p.TrimLetterbox == nil || *p.TrimLetterbox }

// Configured reports whether an image generator provider has been selected.
func (g ImageGen) Configured() bool { return strings.TrimSpace(g.Provider) != "" }

// On reports whether image generation is switched on (default true).
func (g ImageGen) On() bool { return g.Enabled == nil || *g.Enabled }

// pick returns a when it is non-blank, else b — so a profile's blank field inherits the default.
func pick(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// mergeStrMap layers ov over base (ov wins per key); nil only when both are empty.
func mergeStrMap(base, ov map[string]string) map[string]string {
	if base == nil && ov == nil {
		return nil
	}
	out := make(map[string]string, len(base)+len(ov))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range ov {
		out[k] = v
	}
	return out
}

// profileNames lists a profiles map's keys (sorted) for diagnostics.
func profileNames[T any](m map[string]T) string {
	if len(m) == 0 {
		return "(none)"
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// mergeSpeechGen layers a profile (ov) over the default speech block (base): scalars replace when
// set, maps deep-merge, *bool/int override when present. The result carries no sub-profiles.
func mergeSpeechGen(base, ov SpeechGen) SpeechGen {
	out := base
	if ov.Enabled != nil {
		out.Enabled = ov.Enabled
	}
	out.Provider = pick(ov.Provider, base.Provider)
	out.Model = pick(ov.Model, base.Model)
	out.Voice = pick(ov.Voice, base.Voice)
	out.Source = pick(ov.Source, base.Source)
	out.Output = pick(ov.Output, base.Output)
	out.OutputDir = pick(ov.OutputDir, base.OutputDir)
	out.PronunciationDict = PronunciationDicts(mergeStrMap(base.PronunciationDict, ov.PronunciationDict))
	out.Reuse = pick(ov.Reuse, base.Reuse)
	out.BaseURL = pick(ov.BaseURL, base.BaseURL)
	out.APIPath = pick(ov.APIPath, base.APIPath)
	out.APIKey = pick(ov.APIKey, base.APIKey)
	if ov.Concurrency > 0 {
		out.Concurrency = ov.Concurrency
	}
	out.Transcript = mergeTranscript(base.Transcript, ov.Transcript)
	out.Profiles = nil
	return out
}

// mergeTranscript deep-merges block handlings and lets a profile flip the boolean toggles.
func mergeTranscript(base, ov SpeechTranscript) SpeechTranscript {
	out := base
	if ov.StructuralPauses != nil {
		out.StructuralPauses = ov.StructuralPauses
	}
	out.Blocks = mergeStrMap(base.Blocks, ov.Blocks)
	out.Pauses = mergeSpeechPauses(base.Pauses, ov.Pauses)
	if ov.WrapUp != nil {
		out.WrapUp = ov.WrapUp
	}
	if ov.ExpandAcronyms != nil {
		out.ExpandAcronyms = ov.ExpandAcronyms
	}
	return out
}

// mergeSpeechPauses resolves aliases within each profile so a child can override
// a parent regardless of which spelling the parent used.
func mergeSpeechPauses(base, ov SpeechPauses) SpeechPauses {
	if ov.TitleBefore != nil || ov.BeforeTitle != nil {
		base.TitleBefore, base.BeforeTitle = ov.TitleBefore, ov.BeforeTitle
	}
	if ov.TitleAfter != nil || ov.Title != nil {
		base.TitleAfter, base.Title = ov.TitleAfter, ov.Title
	}
	if ov.ParagraphAfter != nil || ov.ParagraphEnd != nil {
		base.ParagraphAfter, base.ParagraphEnd = ov.ParagraphAfter, ov.ParagraphEnd
	}
	if ov.ListItemAfter != nil || ov.ListItem != nil {
		base.ListItemAfter, base.ListItem = ov.ListItemAfter, ov.ListItem
	}
	if ov.ParagraphBefore != nil {
		base.ParagraphBefore = ov.ParagraphBefore
	}
	if ov.ListItemBefore != nil {
		base.ListItemBefore = ov.ListItemBefore
	}
	return base
}

// mergeImageGen layers a profile (ov) over the default image block (base), mirroring
// mergeSpeechGen. The result carries no sub-profiles.
func mergeImageGen(base, ov ImageGen) ImageGen {
	out := base
	if ov.Enabled != nil {
		out.Enabled = ov.Enabled
	}
	out.Provider = pick(ov.Provider, base.Provider)
	out.Model = pick(ov.Model, base.Model)
	out.OutputDir = pick(ov.OutputDir, base.OutputDir)
	out.BaseURL = pick(ov.BaseURL, base.BaseURL)
	out.APIPath = pick(ov.APIPath, base.APIPath)
	out.APIKey = pick(ov.APIKey, base.APIKey)
	out.SystemPrompt = pick(ov.SystemPrompt, base.SystemPrompt)
	out.Variants = MergeImageVariants(base.Variants, ov.Variants)
	out.Reuse = pick(ov.Reuse, base.Reuse)
	out.Defaults = mergeStrMap(base.Defaults, ov.Defaults)
	if ov.Concurrency > 0 {
		out.Concurrency = ov.Concurrency
	}
	if ov.Postprocess.TrimLetterbox != nil {
		out.Postprocess.TrimLetterbox = ov.Postprocess.TrimLetterbox
	}
	out.Profiles = nil
	return out
}
