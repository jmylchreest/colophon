package core

import "strings"

// GroupDisplay controls how an existing group appears in the public directory.
type GroupDisplay struct {
	Title  string `yaml:"title,omitempty"`
	Listed *bool  `yaml:"listed,omitempty"`
}

// HomeSEO separates the homepage search title and schema type from the site name.
type HomeSEO struct {
	Title string `yaml:"title,omitempty"`
	Type  string `yaml:"type,omitempty"`
}

// Site is a published blog target: a theme, a set of personas allowed to publish
// to it, and the publishers its output deploys to.
type Site struct {
	HomeSEO       HomeSEO                 `yaml:"home_seo,omitempty"`
	ImageVariants *ImageVariants          `yaml:"image_variants,omitempty"`
	Groups        map[string]GroupDisplay `yaml:"groups,omitempty"`
	ID            string                  `yaml:"id"`
	Title         string                  `yaml:"title"`
	BaseURL       string                  `yaml:"base_url"`
	Theme         string                  `yaml:"theme"`
	// Description is the site's one-line summary for search and social: the home/listing pages'
	// meta description, Open Graph/Twitter description, and WebSite/Blog JSON-LD. Empty omits those.
	Description string `yaml:"description,omitempty"`
	// Tagline is the short hero line a theme may show under the site title on the home page (the
	// press theme's lede). Purely presentational, distinct from the SEO Description. Empty: a
	// theme renders no lede.
	Tagline string `yaml:"tagline,omitempty"`
	// Image is the default social-share image for listing pages (og:image/twitter:image): an
	// absolute URL, or a site-root-relative path resolved against base_url. Empty omits it.
	Image string `yaml:"image,omitempty"`
	// Lang is the site's BCP-47 language tag (e.g. "en", "en-GB", "fr"), emitted as
	// <html lang>. A post may override it per-page. Empty defaults to "en".
	Lang string `yaml:"lang,omitempty"`
	// Languages lists the BCP-47 codes the site publishes in (besides the default Lang), enabling
	// multi-language posts: a file `<slug>.<lang>.md` (e.g. post.es.md) is the <lang> translation of
	// `<slug>.md`, published under `/<lang>/…` and linked by hreflang + a theme language selector.
	Languages []string `yaml:"languages,omitempty"`
	// Favicon is a project-root-relative image used as the site icon. Empty falls back
	// to the theme's favicon.svg.
	Favicon string `yaml:"favicon,omitempty"`

	// Personas are the persona IDs allowed to publish here. A persona also declares
	// its sites; a publication must satisfy both sides.
	Personas []string `yaml:"personas"`
	// Publishers are the default deploy targets for this site's output.
	Publishers []string `yaml:"publishers"`
	// Routing optionally maps output path globs to specific publishers with URL
	// rewriting (e.g. assets to S3, HTML to Cloudflare). Empty means the whole tree
	// mirrors to every publisher above.
	Routing []RouteRule `yaml:"routing,omitempty"`

	Federation Federation `yaml:"federation,omitempty"`
	// Search configures the visitor-facing on-site search.
	Search        SearchConfig         `yaml:"search,omitempty"`
	Documentation *DocumentationConfig `yaml:"documentation,omitempty"`
	// Analytics configures privacy-respecting telemetry (statsfactory). Inert until keyed.
	Analytics Analytics `yaml:"analytics,omitempty"`
	// Slides is the site default for derived slide decks: whether posts get one, and the slide
	// boundaries. A post overrides either key in its `slides:` frontmatter (shallow, by key).
	Slides SlidesConfig `yaml:"slides,omitempty"`
}

// DocumentationConfig identifies a manual and its releases in publication order.
type DocumentationConfig struct {
	Directory string            `yaml:"directory"`
	Versions  []string          `yaml:"versions,omitempty"`
	Git       *DocumentationGit `yaml:"git,omitempty"`
}

type DocumentationTagSelector struct {
	Glob    string         `yaml:"glob,omitempty"`
	Regex   string         `yaml:"regex,omitempty"`
	Unknown map[string]any `yaml:",remain" json:"-"`
}

// DocumentationGit selects local release tags and named development branches.
type DocumentationGit struct {
	Tags        []DocumentationTagSelector `yaml:"tags,omitempty"`
	Exclude     []DocumentationTagSelector `yaml:"exclude,omitempty"`
	Sort        string                     `yaml:"sort,omitempty"`
	Latest      string                     `yaml:"latest,omitempty"`
	Unknown     map[string]any             `yaml:",remain" json:"-"`
	ImportsFrom string                     `yaml:"imports_from,omitempty"`
	TagPrefix   string                     `yaml:"tag_prefix,omitempty"`
	Branches    []DocumentationBranch      `yaml:"branches,omitempty"`
}

type DocumentationBranch struct {
	Name string `yaml:"name"`
	Ref  string `yaml:"ref"`
}

// SlidesConfig is the `slides:` stanza — the deck defaults at the site scope. Enabled gates deck
// generation; Split lists the slide boundaries (empty → the engine default of every heading). A
// post's frontmatter overrides each key it sets.
type SlidesConfig struct {
	Enabled bool     `yaml:"enabled,omitempty"`
	Split   []string `yaml:"split,omitempty"`
}

// SlidesOverride layers over a site's SlidesConfig per environment (e.g. decks on in preview, off in
// production). Enabled is tri-state via a pointer (nil → inherit); Split, when set, replaces the list.
type SlidesOverride struct {
	Enabled *bool    `yaml:"enabled,omitempty"`
	Split   []string `yaml:"split,omitempty"`
}

// Apply returns base with this override layered on (shallow, by key): a set key replaces the base
// value, an unset key inherits. A nil override returns base unchanged.
func (o *SlidesOverride) Apply(base SlidesConfig) SlidesConfig {
	if o == nil {
		return base
	}
	if o.Enabled != nil {
		base.Enabled = *o.Enabled
	}
	if o.Split != nil {
		base.Split = o.Split
	}
	return base
}

// SearchConfig is the site's `search:` stanza. It accepts a string shorthand
// (`search: lexical`, equivalent to `search: { mode: lexical }`) or the full map form:
//
//	search:
//	  mode: lexical     # off (default) | lexical    [semantic reserved]
//	  fuzzy: true       # typo-tolerant matching (trigram + Levenshtein); larger index
type SearchConfig struct {
	Ranking  SearchRanking  `yaml:"ranking,omitempty"`
	Storage  SearchStorage  `yaml:"storage,omitempty"`
	Snippets SearchSnippets `yaml:"snippets,omitempty"`
	Unknown  map[string]any `yaml:",remain" json:"-"`
	Mode     string         `yaml:"mode,omitempty"`
	Fuzzy    bool           `yaml:"fuzzy,omitempty"`
	Sources  []SearchSource `yaml:"sources,omitempty"`
}

// SearchSource identifies a separately published visitor index and the site that owns its hits.
type SearchSource struct {
	Name     string         `yaml:"name" json:"name"`
	URL      string         `yaml:"url,omitempty" json:"url,omitempty"`
	Discover string         `yaml:"discover,omitempty" json:"discover,omitempty"`
	SiteURL  string         `yaml:"site_url,omitempty" json:"site_url,omitempty"`
	Unknown  map[string]any `yaml:",remain" json:"-"`
}

// SearchLabel names the local index alongside explicitly configured remote sources.
func (s Site) SearchLabel() string {
	if title := strings.TrimSpace(s.Title); title != "" {
		return title
	}
	if s.ID != "" {
		return s.ID
	}
	return "This site"
}

// UnmarshalText decodes the string shorthand into Mode, so `search: lexical` keeps working
// alongside the map form. (koanf's default decode hook applies this for a scalar value; a map
// value decodes into the struct fields normally.)
func (s *SearchConfig) UnmarshalText(b []byte) error {
	s.Mode = string(b)
	return nil
}

// Enabled reports whether visitor-facing search is on.
func (s SearchConfig) Enabled() bool { return s.Mode == "lexical" || s.Mode == "semantic" }

// FuzzyEnabled reports whether typo-tolerant matching is on (only meaningful when Enabled).
func (s SearchConfig) FuzzyEnabled() bool { return s.Enabled() && s.Fuzzy }

// RouteRule sends output matching Match to Publisher, rewriting matched URLs to
// BaseURL when set.
type RouteRule struct {
	Match     string `yaml:"match"`
	Publisher string `yaml:"publisher"`
	BaseURL   string `yaml:"base_url,omitempty"`
}

// Federation toggles feeds and IndieWeb/fediverse features. Deferred to M4; carried
// here so config validates and round-trips today.
type Federation struct {
	Feeds       []string         `yaml:"feeds,omitempty"`
	IndieWeb    *IndieWeb        `yaml:"indieweb,omitempty"`
	Fediverse   *Fediverse       `yaml:"fediverse,omitempty"`
	WebSub      *WebSub          `yaml:"websub,omitempty"`
	Syndication []SyndicatorConf `yaml:"syndication,omitempty"`
}

// SyndicatorConf configures one POSSE syndicator (driver instance). Like sources/publishers it
// is {id, driver, settings}: the driver picks the mechanic (command|mastodon|bluesky|bridgy) and
// Settings carries its options (e.g. command, instance, handle). Tokens come via {env:VAR}.
type SyndicatorConf struct {
	ID     string `yaml:"id"`
	Driver string `yaml:"driver"`
	// Lang is the post language(s) this target accepts — a tag, a list, or "*" for all. Unset
	// means the site's default language only, so translations don't go to every account.
	Lang     []string       `yaml:"lang,omitempty"`
	Settings map[string]any `yaml:",remain"`
}

// AcceptsLang reports whether a post in lang should be syndicated to this target, given the site's
// default language.
func (c SyndicatorConf) AcceptsLang(lang, defLang string) bool {
	want := c.Lang
	if len(want) == 0 {
		want = []string{DefaultLang(defLang)}
	}
	for _, w := range want {
		if strings.TrimSpace(w) == "*" || LangMatches(w, DefaultLang(lang)) {
			return true
		}
	}
	return false
}

// WebSub advertises one or more WebSub hubs in the feeds (rel="hub") so subscribers
// get real-time push, and is pinged after publish to announce new content. Hubs are
// public URLs (e.g. https://pubsubhubbub.appspot.com/), not secrets.
type WebSub struct {
	Hubs []string `yaml:"hubs,omitempty"`
}

type IndieWeb struct {
	// Microformats2 markup (h-entry/h-card/h-feed) is always emitted by the themes — it is
	// invisible, beneficial, and the foundation other IndieWeb features parse — so there is no
	// toggle for it. Webmention stays opt-in below.
	Webmention *WebmentionConf `yaml:"webmention,omitempty"`
}

type WebmentionConf struct {
	Receiver       string             `yaml:"receiver,omitempty"` // advertised <link rel="webmention">
	Driver         string             `yaml:"driver,omitempty"`   // reader driver for received mentions; default jf2
	Source         string             `yaml:"source,omitempty"`   // reader read-API URL; derived from receiver when empty
	Token          string             `yaml:"token,omitempty"`    // read-API token, via {env:VAR}; never a literal
	Display        *WebmentionDisplay `yaml:"display,omitempty"`
	BridgyBackfeed bool               `yaml:"bridgy_backfeed,omitempty"`
}

// WebmentionDisplay selects how received mentions reach the page: live (browser → receiver
// directly), asset (browser → our published _mentions/, also bakeable at build), or disabled
// (nothing shipped). Default disabled. See docs/design/webmention.md.
type WebmentionDisplay struct {
	Mode string `yaml:"mode,omitempty"`
}

type Fediverse struct {
	BridgyFed bool `yaml:"bridgy_fed,omitempty"`
}
