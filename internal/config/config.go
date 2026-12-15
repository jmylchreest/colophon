// Package config loads colophon.yaml (sites + publishers) and the personas/*.yaml
// files, applying {env:VAR} interpolation and basic validation. Publisher credentials remain
// environment references until a publisher opens.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/rawbytes"
	"github.com/knadh/koanf/v2"
	yamlv3 "go.yaml.in/yaml/v3"

	"github.com/jmylchreest/colophon/internal/core"
)

// unmarshalConf decodes using the existing `yaml` struct tags.
var unmarshalConf = koanf.UnmarshalConf{Tag: "yaml"}

// ConfigFile is the canonical config filename at a project root.
const ConfigFile = "colophon.yaml"

// SourceConfig is a named content origin. Driver selects the implementation (md-dir,
// obsidian, webdav, ...); Settings carries driver-specific fields (path, publish flag).
type SourceConfig struct {
	ID       string         `yaml:"id"`
	Driver   string         `yaml:"driver"`
	Settings map[string]any `yaml:",remain"`
}

// PublisherConfig is a named deploy backend: pure mechanism. Driver selects the
// implementation; Settings carries the driver-specific fields (bucket, project,
// path, ...). What/where/whether to deploy is decided by an Environment.
type PublisherConfig struct {
	ID       string         `yaml:"id"`
	Driver   string         `yaml:"driver"`
	Settings map[string]any `yaml:",remain"`
}

// Merged returns a copy of the publisher with overrides layered over its Settings,
// for per-environment publisher tweaks (e.g. a different Cloudflare branch). The id
// and driver are typed fields and cannot be overridden this way.
func (p PublisherConfig) Merged(overrides map[string]any) PublisherConfig {
	if len(overrides) == 0 {
		return p
	}
	s := make(map[string]any, len(p.Settings)+len(overrides))
	for k, v := range p.Settings {
		s[k] = v
	}
	for k, v := range overrides {
		s[k] = v
	}
	p.Settings = s
	return p
}

// Environment is a named build+deploy profile. No name is privileged; an environment
// chooses which publishers to deploy to, whether drafts are included, optional site
// overrides, and per-publisher setting overrides.
type Environment struct {
	Primary     string   `yaml:"primary,omitempty"`
	IndexNowKey string   `yaml:"indexnow_key,omitempty"`
	Name        string   `yaml:"name"`
	Publish     []string `yaml:"publish"`
	// Syndicate lists the syndicator ids this environment may POSSE to. Empty = never syndicate,
	// so preview/draft envs that omit it never post to a silo.
	Syndicate     []string `yaml:"syndicate,omitempty"`
	IncludeDrafts bool     `yaml:"include_drafts"`
	// AllowPublish gates deploys for this environment. Nil/true: deploy normally.
	// False: require the --allow-publish flag (a safety latch for production).
	AllowPublish *bool `yaml:"allow_publish"`
	// Title, BaseURL and Theme override the site's values for this environment when set
	// (Theme lets you preview a theme in one env before promoting it to production).
	Title   string `yaml:"title,omitempty"`
	BaseURL string `yaml:"base_url,omitempty"`
	Theme   string `yaml:"theme,omitempty"`
	// ImageProfile and SpeechProfile select a named generation profile for this environment
	// (generation.<image|speech>.profiles.<name>) — e.g. a cheap image model for previews. A
	// post's own image_profile/speech_profile overrides these; empty → the default block.
	ImageProfile  string `yaml:"image_profile,omitempty"`
	SpeechProfile string `yaml:"speech_profile,omitempty"`
	// Slides overrides the site's `slides:` defaults for this environment (e.g. decks on in
	// preview, off in production). Shallow/by-key; nil keys inherit the site value.
	Slides *core.SlidesOverride `yaml:"slides,omitempty"`
	// Overrides layers per-publisher Settings, keyed by publisher id.
	Overrides map[string]map[string]any `yaml:"overrides,omitempty"`
}

// Gated reports whether deploying this environment requires the --allow-publish flag.
func (e Environment) Gated() bool { return e.AllowPublish != nil && !*e.AllowPublish }

// LinkedSite maps a public origin to its counterparts in other environments.
type LinkedSite struct {
	// Origin is the public HTTP(S) scheme and host, including any port.
	Origin string `yaml:"origin"`
	// Serve overrides local discovery. Each {environment} expands to the
	// active environment name. Empty leaves discovery enabled.
	Serve string `yaml:"serve,omitempty"`
	// Environments maps build and publish environment names to base URLs.
	// Unset or empty destinations keep the public URL.
	Environments map[string]string `yaml:"environments,omitempty"`
}

// Config is the parsed colophon.yaml plus personas loaded from personas/*.yaml.
type Config struct {
	// LinkedSites optionally redirects HTML links to other projects.
	LinkedSites  []LinkedSite      `yaml:"linked_sites,omitempty"`
	Sites        []core.Site       `yaml:"sites"`
	Sources      []SourceConfig    `yaml:"sources"`
	Publishers   []PublisherConfig `yaml:"publishers"`
	Environments []Environment     `yaml:"environments"`

	// Telemetry is colophon's own usage reporting plus the master switch over all telemetry
	// (the tool's events and every site's reader analytics).
	Telemetry core.Telemetry `yaml:"telemetry,omitempty"`

	// Generation configures optional AI media generation — currently images that satisfy
	// `gen:` references in frontmatter and content. Empty means the feature is off.
	Generation core.Generation `yaml:"generation,omitempty"`

	// Personas (the hidden writing voices) and Authors (the shown bylines) are populated
	// from personas/*.yaml and authors/*.yaml, not from colophon.yaml.
	Personas []core.Persona `yaml:"-"`
	Authors  []core.Author  `yaml:"-"`

	// Glossary maps a term/acronym to its definition (and optional reference links), loaded from
	// glossary.yaml. It is never rendered as a page; the build publishes it as glossary.json for a
	// theme's decorator.
	Glossary map[string]core.GlossaryEntry `yaml:"-"`

	// Root is the project directory the config was loaded from.
	Root string `yaml:"-"`

	// EnvRefs are the {env:VAR} variable names the config references (set or not), for
	// `colophon env`. Deploy-secret env vars (read by publishers, not in the config) are
	// added on top of these by the command.
	EnvRefs                 []string `yaml:"-"`
	LegacyPublisherSettings []string `yaml:"-"`
}

// Environment returns the named environment, or nil if not configured.
func (c *Config) Environment(name string) *Environment {
	for i := range c.Environments {
		if c.Environments[i].Name == name {
			return &c.Environments[i]
		}
	}
	return nil
}

// Publisher returns the publisher with the given id, or nil.
func (c *Config) Publisher(id string) *PublisherConfig {
	for i := range c.Publishers {
		if c.Publishers[i].ID == id {
			return &c.Publishers[i]
		}
	}
	return nil
}

// EnvironmentNames lists the configured environment names, in declaration order.
func (c *Config) EnvironmentNames() []string {
	names := make([]string, len(c.Environments))
	for i, e := range c.Environments {
		names[i] = e.Name
	}
	return names
}

// Load reads colophon.yaml and personas/*.yaml from root, interpolates environment
// placeholders, and validates the result.
func Load(root string) (*Config, error) {
	path := filepath.Join(root, ConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	// Populate the environment from the project's dot-env files before interpolation, so
	// {env:VAR} placeholders resolve against them. Real environment variables (e.g. CI
	// secrets) are never overridden — they win over both files.
	loadDotEnv(root)

	expanded, err := publisherEnv(raw)
	if err != nil {
		return nil, err
	}
	k := koanf.New(".")
	if err := k.Load(rawbytes.Provider(expanded), yaml.Parser()); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var cfg Config
	if err := k.UnmarshalWithConf("", &cfg, unmarshalConf); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	cfg.Root = root
	cfg.EnvRefs = envRefs(raw)
	if err := cfg.normalisePublishers(); err != nil {
		return nil, err
	}

	personas, err := loadPersonas(filepath.Join(root, "personas"))
	if err != nil {
		return nil, err
	}
	cfg.Personas = personas

	authors, err := loadAuthors(filepath.Join(root, "authors"))
	if err != nil {
		return nil, err
	}
	cfg.Authors = authors

	glossary, err := loadGlossary(filepath.Join(root, "glossary.yaml"))
	if err != nil {
		return nil, err
	}
	cfg.Glossary = glossary

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// parseYAML interpolates {env:VAR} in raw and parses it as YAML into a koanf instance. noun/p
// name the kind and file in the error so callers don't each rebuild the same message.
func parseYAML(raw []byte, noun, p string) (*koanf.Koanf, error) {
	k := koanf.New(".")
	if err := k.Load(rawbytes.Provider(interpolateEnv(raw)), yaml.Parser()); err != nil {
		return nil, fmt.Errorf("parse %s %s: %w", noun, p, err)
	}
	return k, nil
}

// loadYAMLDir decodes every *.yaml file in dir into a T (with {env:VAR} interpolation), applies
// fixup to each (e.g. default an id from the filename), and sorts the result by keyOf. A missing
// dir yields nil, so the directory is optional; noun names the kind in error messages.
func loadYAMLDir[T any](dir, noun string, fixup func(*T, string), keyOf func(*T) string) ([]T, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s dir %s: %w", noun, dir, err)
	}
	var out []T
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read %s %s: %w", noun, p, err)
		}
		k, err := parseYAML(raw, noun, p)
		if err != nil {
			return nil, err
		}
		var v T
		if err := k.UnmarshalWithConf("", &v, unmarshalConf); err != nil {
			return nil, fmt.Errorf("decode %s %s: %w", noun, p, err)
		}
		if fixup != nil {
			fixup(&v, e.Name())
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return keyOf(&out[i]) < keyOf(&out[j]) })
	return out, nil
}

func loadPersonas(dir string) ([]core.Persona, error) {
	return loadYAMLDir(dir, "persona", nil, func(p *core.Persona) string { return p.ID })
}

func loadAuthors(dir string) ([]core.Author, error) {
	return loadYAMLDir(dir, "author",
		// Default the id to the file stem (so authors/john.yaml → id "john"), and resolve a
		// `gravatar`/`gravatar:<email>` avatar to its Gravatar URL so the rest of the pipeline
		// treats it as an ordinary hosted avatar.
		func(a *core.Author, name string) {
			if a.ID == "" {
				a.ID = strings.TrimSuffix(name, ".yaml")
			}
			if u, ok := core.GravatarURL(a.Avatar, a.Email); ok {
				a.Avatar = u
			}
		},
		func(a *core.Author) string { return a.ID })
}

// loadGlossary reads a flat term→entry map from glossary.yaml (with {env:VAR} interpolation). An
// entry is either a bare definition string or a {definition, links} mapping (core.GlossaryEntry
// handles both). A missing file yields nil, so the glossary is purely optional.
func loadGlossary(path string) (map[string]core.GlossaryEntry, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read glossary %s: %w", path, err)
	}
	out := map[string]core.GlossaryEntry{}
	if err := yamlv3.Unmarshal(interpolateEnv(raw), &out); err != nil {
		return nil, fmt.Errorf("parse glossary %s: %w", path, err)
	}
	return out, nil
}

// Author returns the author with the given id, or nil.
func (c *Config) Author(id string) *core.Author {
	for i := range c.Authors {
		if c.Authors[i].ID == id {
			return &c.Authors[i]
		}
	}
	return nil
}

// Validate checks cross-references between sites, publishers, and personas.
func (c *Config) Validate() error {
	origins := map[string]bool{}
	for i, link := range c.LinkedSites {
		field := fmt.Sprintf("linked_sites[%d]", i)
		origin := strings.TrimSuffix(link.Origin, "/")
		u, err := url.Parse(origin)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || origin != u.Scheme+"://"+u.Host || origins[origin] {
			return &core.ValidationError{Field: field + ".origin", Msg: "expected a unique HTTP(S) origin without a path"}
		}
		origins[origin] = true
		check := func(key, base string) error {
			if base == "" {
				return nil
			}
			v, err := url.Parse(base)
			if err != nil || v.Hostname() == "" || (v.Scheme != "http" && v.Scheme != "https") || v.User != nil || strings.ContainsAny(base, "?#") {
				return &core.ValidationError{Field: field + "." + key, Msg: "expected an HTTP(S) base URL without credentials, query or fragment"}
			}
			return nil
		}
		if err := check("serve", strings.ReplaceAll(link.Serve, "{environment}", "preview")); err != nil {
			return err
		}
		for name, base := range link.Environments {
			if err := check("environments."+name, base); err != nil {
				return err
			}
		}
	}
	pubIDs := make(map[string]bool, len(c.Publishers))
	for _, p := range c.Publishers {
		if p.ID == "" {
			return &core.ValidationError{Field: "publishers", Msg: "publisher missing id"}
		}
		if p.Driver == "" {
			return &core.ValidationError{Field: "publishers." + p.ID, Msg: "missing driver"}
		}
		pubIDs[p.ID] = true
	}

	srcIDs := make(map[string]bool, len(c.Sources))
	for _, s := range c.Sources {
		if s.ID == "" {
			return &core.ValidationError{Field: "sources", Msg: "source missing id"}
		}
		if s.Driver == "" {
			return &core.ValidationError{Field: "sources." + s.ID, Msg: "missing driver"}
		}
		if srcIDs[s.ID] {
			return &core.ValidationError{Field: "sources", Msg: "duplicate source: " + s.ID}
		}
		srcIDs[s.ID] = true
	}

	personaIDs := make(map[string]bool, len(c.Personas))
	for _, p := range c.Personas {
		if err := p.Validate(); err != nil {
			return err
		}
		personaIDs[p.ID] = true
	}

	authorIDs := make(map[string]bool, len(c.Authors))
	for _, a := range c.Authors {
		if err := a.Validate(); err != nil {
			return err
		}
		if authorIDs[a.ID] {
			return &core.ValidationError{Field: "authors", Msg: "duplicate author: " + a.ID}
		}
		authorIDs[a.ID] = true
	}

	for _, s := range c.Sites {
		if err := ValidateSearchSources(s); err != nil {
			return err
		}
		if s.ID == "" {
			return &core.ValidationError{Field: "sites", Msg: "site missing id"}
		}
		for _, ref := range s.Publishers {
			if !pubIDs[ref] {
				return &core.ValidationError{Field: "sites." + s.ID + ".publishers", Msg: "unknown publisher: " + ref}
			}
		}
		for _, ref := range s.Personas {
			if !personaIDs[ref] {
				return &core.ValidationError{Field: "sites." + s.ID + ".personas", Msg: "unknown persona: " + ref}
			}
		}
		for _, r := range s.Routing {
			if !pubIDs[r.Publisher] {
				return &core.ValidationError{Field: "sites." + s.ID + ".routing", Msg: "unknown publisher: " + r.Publisher}
			}
		}
	}

	envNames := make(map[string]bool, len(c.Environments))
	for _, e := range c.Environments {
		if e.Name == "" {
			return &core.ValidationError{Field: "environments", Msg: "environment missing name"}
		}
		if envNames[e.Name] {
			return &core.ValidationError{Field: "environments", Msg: "duplicate environment: " + e.Name}
		}
		envNames[e.Name] = true
		if e.Primary != "" {
			if !slices.Contains(e.Publish, e.Primary) {
				return fmt.Errorf("environment %q: primary must be a deployed publisher", e.Name)
			}
			if len(c.Sites) > 0 {
				for _, r := range c.Sites[0].Routing {
					if r.Publisher == e.Primary {
						return fmt.Errorf("environment %q: primary cannot be an asset route target", e.Name)
					}
				}
			}
		}
		for _, ref := range e.Publish {
			if !pubIDs[ref] {
				return &core.ValidationError{Field: "environments." + e.Name + ".publish", Msg: "unknown publisher: " + ref}
			}
		}
		for ref := range e.Overrides {
			if !pubIDs[ref] {
				return &core.ValidationError{Field: "environments." + e.Name + ".overrides", Msg: "unknown publisher: " + ref}
			}
		}
	}
	return nil
}
