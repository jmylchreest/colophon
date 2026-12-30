// Package build is the content pipeline: it reads markdown from content/, renders
// it through the theme engine, and writes the canonical static tree to public/.
//
// This is the M1 thin slice. Deliberately deferred (tracked for later M1+ work):
// incremental/content-hash skipping, feeds, publish_after embargo filtering, and
// multi-persona publications. Draft posts are already excluded from production builds.
package build

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jmylchreest/indicis/go/search"

	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/feed"
	"github.com/jmylchreest/colophon/internal/linked"
	"github.com/jmylchreest/colophon/internal/render"
	"github.com/jmylchreest/colophon/internal/showcase"
	"github.com/jmylchreest/colophon/internal/source"
	"github.com/jmylchreest/colophon/internal/syndicate"
	"github.com/jmylchreest/colophon/internal/telemetry"
	"github.com/jmylchreest/colophon/internal/webmention"
	"github.com/jmylchreest/colophon/markdown"
)

// Result summarises a build.
type Result struct {
	AttachmentHeaders map[string]AttachmentHeaders // explicit overrides by site-relative output path
	EligibleRoutes    []string                     // included content routes eligible for public release
	Pages             int
	OutDir            string
	// NextEmbargo is the soonest future publish_after across non-draft content (the
	// next time a production build would reveal a new post), or nil if none pending.
	NextEmbargo *time.Time
	// Generated lists the extension-less stems of every generated asset (AI images, TTS
	// audio) this build referenced — the set a cache prune treats as live.
	Generated []string
}

// Options control a single build. They come from an Environment (or defaults).
type Options struct {
	// Edition labels metadata when building a whole documentation site for one release or branch.
	Edition         string
	inspectAudio    bool // Collect live speech files without changing the cache.
	PruneLog        *clog.Logger
	PruneImages     bool            // Remove obsolete generated images after a complete preview.
	PublishedRoutes map[string]bool // last successful full publish of this environment
	// OutDir is where the canonical tree is written. Required.
	OutDir string
	// IncludeDrafts builds not-yet-public posts — drafts and embargoed (publish_after
	// in the future). Production builds leave both out; preview/serve include them.
	IncludeDrafts bool
	// Now is the build instant for embargo evaluation; zero means time.Now().
	Now time.Time
	// Title, BaseURL and Theme override the site's values when non-empty.
	Title   string
	BaseURL string
	Theme   string
	// Slides overrides the site's slides defaults for this environment (nil → site value).
	Slides *core.SlidesOverride
	// BasePath prefixes every internal link (so output can be hosted under a subpath,
	// e.g. /<site>/<env>/ for serve, or /repo/ for project pages). Empty means derive
	// it from BaseURL's path; the result always starts and ends with "/".
	BasePath string
	// Publishers is the environment's deploy targets. It activates asset routing only for
	// routes whose target publisher is deploying (so a build/serve with no targets keeps
	// assets co-located). Empty means no routing.
	Publishers []string
	// Routes overrides the site's routing rules when non-nil — used by publish to supply
	// rules whose base_url has been resolved from the target publisher (e.g. a discovered
	// R2 public URL). Nil uses the site's rules as written.
	Routes []core.RouteRule
	// Log receives SOURCE/BUILD progress lines; nil silences them.
	Log *clog.Logger
	// GenerateAI enables producing images for `gen:` references that aren't already cached.
	// When false, missing generated images are warned and skipped (cached ones still ship).
	GenerateAI bool
	// Regenerate forces a fresh render of generated media even when a cached rendition exists
	// (re-voice audio / re-roll images); requires GenerateAI to actually produce.
	Regenerate      bool
	RegenerateAudio bool // refresh cached readings while retaining the image cache
	// NoBackoff disables the provider rate-limit retry/backoff (it is on by default), so a
	// rate-limited generation fails fast and warns instead of retrying.
	NoBackoff bool
	// Env is the environment name, used only as a telemetry label (may be "").
	Env string
	// ImageProfile and SpeechProfile name the environment's selected generation profiles
	// (generation.<image|speech>.profiles.<name>). Empty → the default block. A post's own
	// image_profile/speech_profile frontmatter overrides these per post.
	ImageProfile  string
	SpeechProfile string
	// Showcase injects the built-in markdown feature reference (embedded in the binary, never on
	// disk) as a synthetic /showcase/ document, for previewing every content feature in the
	// active theme. Set by `colophon serve --showcase`.
	Showcase bool
	// Telemetry receives build/source/persona events. Nil (e.g. from serve) sends nothing,
	// so preview rebuilds never emit telemetry.
	Telemetry *telemetry.Client
}

// resolveBasePath picks the base path: an explicit value wins, else the path component
// of baseURL, else "/". It is normalised to start and end with a single "/".
func resolveBasePath(explicit, baseURL string) string {
	p := explicit
	if p == "" {
		if u, err := url.Parse(baseURL); err == nil {
			p = u.Path
		}
	}
	p = strings.Trim(p, "/")
	if p == "" {
		return "/"
	}
	return "/" + p + "/"
}

type page struct {
	edition      string
	Title        string
	Date         string
	Published    time.Time // raw frontmatter date, for feeds/sitemap
	Description  string    // frontmatter description or derived excerpt
	URL          string    // base_path-relative, e.g. posts/hello/
	Slug         string    // resolved slug (URL without the trailing slash), the series/wikilink key
	Aliases      []string  // extra URL paths (normalised, base_path-relative) that redirect here
	Out          string    // path under public/, e.g. posts/hello/index.html
	SourceCredit markdown.SourceCredit
	SourcePath   string // origin file (for diagnostics, e.g. slug-collision warnings)
	HTML         string
	Draft        bool   // included only because this is a preview build
	Embargoed    bool   // included only because this is a preview build
	EmbargoUntil string // formatted publish_after, when Embargoed
	Position     *int
	Group        string
	NavHidden    bool
	ThemeHints   map[string]any
	Static       bool   // standing page (e.g. About): kept out of the chronological list + feeds, surfaced in nav
	Type         string // page type (post|page|custom): selects the template and placement
	Lang         string // per-post language override (BCP-47); empty → the site language
	GlossaryOff  bool   // post opted out of glossary decoration (frontmatter glossary: false)

	HeroVariants, ImageVariants variantLinks

	Hero     string // hero banner URL: page-relative when co-located, absolute when routed
	HeroAbs  string // absolute hero URL, used as the og:image fallback when no image: is set
	HeroAlt  string // accessible alt text for the hero; empty → decorative (alt="")
	HeroFit  string // CSS object-fit for the hero (cover|contain|…); empty → theme default
	HeroPos  string // CSS object-position for the hero (e.g. "top"); empty → theme default
	Image    string // preview image href for the index card (rooted path or absolute), or ""
	ImageAlt string // accessible alt text for the card image; empty → decorative (alt="")
	ImageFit string // CSS object-fit for the card/preview image; empty → theme default
	ImagePos string // CSS object-position for the card/preview image; empty → theme default
	ImageAbs string // absolute preview image URL for og:image, or ""

	Audio      string // audio attachment URL (recorded or generated), root-relative or routed
	AudioAbs   string // absolute audio URL, for the feed enclosure
	AudioType  string // audio MIME, e.g. audio/mpeg
	AudioBytes int64  // audio byte length for the enclosure, filled after production; 0 if unknown
	AudioOut   string // output path key for the clip, used to back-fill AudioBytes
	HasAudio   bool   // post has an audio attachment (theme player + filtering)

	Attachments    []pageAttachment // downloadable files shipped with the post (Downloads block + feeds)
	HasAttachments bool             // post ships at least one attachment (theme marker + filtering)

	Slides       string   // URL of the derived slide deck (…/<slug>/slides/), or "" when disabled
	SlidesOut    string   // output path for the deck HTML (relative to OutDir)
	SlidesSource string   // the post's rendered body (markers intact) the deck is built from
	SlidesSplit  []string // resolved slide-boundary list for this post
	HasSlides    bool     // post has a published slide deck (downloads entry + post-list marker)

	Syndication    []string // URLs this post also lives at (manual POSSE / ledger) — u-syndication links
	WebmentionsOff bool     // post opted out of the responses display (frontmatter webmentions: false)

	TransKey     string        // language-neutral slug grouping a post's translations (empty = monolingual)
	Translations []translation // the languages this post is available in (≥2 → selector + hreflang)

	Tags       []string
	Categories []string
	Author     string        // author id from frontmatter (the byline)
	Persona    string        // persona id from frontmatter (the hidden writing voice)
	SEO        *markdown.SEO // optional search/social overrides

	HasMath    bool // page uses math — theme loads KaTeX only when true
	HasMermaid bool // page has a mermaid diagram — theme loads Mermaid only when true
	HasCode    bool // page has a code block — theme loads the highlighter only when true

	// Predecessor is the raw frontmatter `predecessor:` (a slug/filename of the immediately
	// preceding post); SeriesTitle is this post's own `series:` title (latest-wins across the
	// chain). Series, below, is the computed series state, set only for posts in a series of ≥2.
	Predecessor string
	SeriesTitle string
	Series      *seriesInfo
}

// Run builds the first configured site into opts.OutDir, applying any environment
// overrides carried by opts.
func Run(cfg *config.Config, opts Options) (Result, error) {
	started := time.Now()
	if len(cfg.Sites) == 0 {
		return Result{}, fmt.Errorf("no sites configured")
	}
	if opts.OutDir == "" {
		return Result{}, fmt.Errorf("build: OutDir is required")
	}
	if err := CheckAudioPrivacy(cfg, opts.OutDir); err != nil {
		return Result{}, err
	}
	site := cfg.Sites[0]
	if opts.Title != "" {
		site.Title = opts.Title
	}
	if opts.BaseURL != "" {
		site.BaseURL = opts.BaseURL
	}
	if opts.Theme != "" {
		site.Theme = opts.Theme
	}
	if err := config.ValidateSearchSources(site); err != nil {
		return Result{}, err
	}
	site.Slides = opts.Slides.Apply(site.Slides)
	outDir := opts.OutDir
	basePath := resolveBasePath(opts.BasePath, site.BaseURL)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	// Routes: publish supplies fully-resolved rules via opts.Routes; a plain build resolves
	// an empty route base_url from the target publisher's configured public_url (no network).
	routes := opts.Routes
	if routes == nil {
		routes = resolveRoutesFromConfig(site.Routing, cfg)
	}
	router := core.NewRouter(routes, opts.Publishers)
	docs, err := gatherDocuments(cfg, opts.Log)
	if err != nil {
		return Result{}, err
	}
	if opts.Showcase {
		manualPath := ""
		if site.Documentation != nil {
			manualPath = basePath + "docs/"
		}
		if c, s, err := showcase.Document(manualPath); err != nil {
			opts.Log.Step("BUILD", "", "warn", "showcase: "+err.Error())
		} else {
			docs = append(docs, sourceDoc{doc: c, src: s})
		}
	}
	manualLinks := manualCollectionLinks(docs, basePath, opts.IncludeDrafts, now)
	manuals, err := loadManual(cfg, site, basePath, outDir, router, manualLinks)
	if err != nil {
		return Result{}, err
	}
	var manualVersions []map[string]any
	if manuals != nil {
		manualVersions = manuals.versionsFor(basePath, "", "")
	}
	// Where the browser reader loads the search index from: the routed object-store URL when
	// _search/ is routed, else the local base_path. The manifest name is environment-specific so
	// several environments can share one bucket without their roots colliding. Both are
	// site-global and threaded into every template.
	searchURL := searchBaseURL(router, basePath)
	searchManifest := searchManifestName(site.ID, opts.Env)
	// The theme is resolved before pages are built so its metadata (the house-style image
	// system prompt) is available while gen: references are generated.
	eng, err := render.New(cfg.Root, site.Theme)
	if err != nil {
		return Result{}, err
	}

	// Image generation: resolve the provider once (a config error degrades to off with a
	// warning) plus the house-style system prompt, then collect every gen: reference while
	// rendering so they can be produced or served from cache after the pages are built.
	// New generation is gated by the build flag AND the config switches: the master
	// generation.enabled plus the per-modality image/speech enabled. When a switch is off no
	// provider is called (even with --generate-ai), but already-cached assets are still served.
	genActive := cfg.Generation.Active()
	imageGen := opts.GenerateAI && genActive && cfg.Generation.Image.On()
	speechGen := opts.GenerateAI && genActive && cfg.Generation.Speech.On()
	if opts.GenerateAI && !genActive {
		opts.Log.Step("BUILD", "", "warn", "generation disabled by config (generation.enabled: false); serving cached assets only")
	}
	// audioDefaultOn is the per-post `audio:` default: a post with no explicit audio reads aloud
	// when speech is configured and enabled, and is silent otherwise (e.g. no provider).
	audioDefaultOn := genActive && cfg.Generation.Speech.On() && cfg.Generation.Speech.Configured()
	// The showcase ships its own glossary terms, merged in only under --showcase, so its
	// auto-decoration renders without the project shipping a glossary.yaml. cfg is left untouched.
	glossary := cfg.Glossary
	if opts.Showcase {
		glossary = mergeGlossary(cfg.Glossary, showcase.Glossary())
	}
	imageSettings := cfg.Generation.Image
	imageSettings.Variants = siteImageVariants(eng.Meta().Image.Variants, imageSettings.Variants, site.ImageVariants)
	gr := newGenResolver(imageSettings, opts.ImageProfile, cfg.Root, resolveSystemDefault(cfg, eng.Meta()), opts.Regenerate, opts.Log)
	gr.themeAsset = eng.Asset
	ar := newAudioResolver(cfg.Generation.Speech, opts.SpeechProfile, cfg.Root, basePath, site.BaseURL, router, speechGen, opts.Regenerate || opts.RegenerateAudio, audioVoiceFor(cfg), defaultLang(site.Lang), newAcronymReplacer(glossary), audioDefaultOn, opts.Log)
	ar.inspectAudio = opts.inspectAudio
	if opts.inspectAudio && ar.configured {
		if err := ar.inspectEnvironmentProfiles(cfg.Environments); err != nil {
			return Result{}, err
		}
	}
	// Rate-limit backoff for provider calls: retry by default (a TPM blip self-heals), disabled
	// by --no-backoff so a rate limit then fails fast and warns. Set before any profile resolves.
	if !opts.NoBackoff {
		gr.retry = retryPolicyFor("IMAGE", opts.Log)
		ar.retry = retryPolicyFor("AUDIO", opts.Log)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, err
	}

	// written records every output path so a post-build sweep can remove stale files
	// (deleted posts, renamed slugs) that no longer belong in the tree.
	written := make(map[string]struct{})
	// A stale link in the output tree must not redirect a write into the
	// private cache, including builds without a documentation collection.
	outputRoot, err := os.OpenRoot(outDir)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = outputRoot.Close() }()
	// Track actual HTML references, including slide decks. A versioned
	// manual renders later and can use any of the three browser libraries.
	trimVendor := eng.Meta().TrimVendor && manuals == nil
	bundles := map[string]bool{"vendor/mermaid/": false, "vendor/highlight/": false, "vendor/katex/": false}
	attachmentOutputs := map[string]bool{}
	audioOutputs := map[string]bool{}
	outputDirs := map[string]bool{".": true}
	links := linked.Bases{}
	if opts.Env != "" {
		for _, site := range cfg.LinkedSites {
			if base := site.Environments[opts.Env]; base != "" {
				links[strings.TrimSuffix(site.Origin, "/")] = base
			}
		}
	}
	writeRaw := func(rel string, b []byte) error {
		full := filepath.Join(outDir, rel)
		if attachmentOutputs[full] {
			return fmt.Errorf("output %q conflicts with an attachment", rel)
		}
		if audioOutputs[full] {
			// A post can embed its attached reading inline as well.
			if existing, err := outputRoot.ReadFile(rel); err == nil && bytes.Equal(existing, b) {
				return nil
			}
			return fmt.Errorf("output %q conflicts with a published audio recording or its sidecar", rel)
		}
		// A link that stays inside the root can still redirect a different
		// asset onto a recording whose checksum we have already emitted.
		if dir := filepath.Dir(rel); !outputDirs[dir] {
			if err := outputRoot.MkdirAll(dir, 0755); err != nil {
				return err
			}
			for !outputDirs[dir] {
				info, err := outputRoot.Lstat(dir)
				if err != nil {
					return err
				}
				if !info.IsDir() {
					return fmt.Errorf("expected a directory at output path %q", dir)
				}
				outputDirs[dir] = true
				dir = filepath.Dir(dir)
			}
		}
		if info, err := outputRoot.Lstat(rel); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write output through symbolic link %q", rel)
		}
		if err := outputRoot.WriteFile(rel, b, 0644); err != nil {
			return err
		}
		written[full] = struct{}{}
		return nil
	}

	var routedLinks map[string]string
	writeOutput := func(rel string, b []byte) error {
		if (len(links) > 0 || len(routedLinks) > 0) && strings.HasSuffix(rel, ".html") {
			pageURL := &url.URL{Path: basePath + filepath.ToSlash(rel)}
			b = linked.RewriteAnchors(b, func(href string) string {
				if len(routedLinks) > 0 {
					if dest := routedAssetLink(pageURL, href, routedLinks); dest != "" {
						return dest
					}
				}
				return links.Resolve(href)
			})
		}
		if trimVendor && strings.HasSuffix(rel, ".html") {
			for prefix, used := range bundles {
				if !used && bytes.Contains(b, []byte(prefix)) {
					bundles[prefix] = true
				}
			}
		}
		return writeRaw(rel, b)
	}
	// Preserve copied files byte for byte, including downloadable HTML. Both
	// paths must still respect the reserved documentation mount.
	type writer = func(string, []byte) error
	outsideManual := func(next writer) writer {
		if manuals == nil {
			return next
		}
		return func(rel string, data []byte) error {
			name := filepath.ToSlash(filepath.Clean(rel))
			if name == "docs" || strings.HasPrefix(name, "docs/") {
				return fmt.Errorf("output %q conflicts with the documentation mount", rel)
			}
			return next(rel, data)
		}
	}
	write := outsideManual(writeOutput)
	copyAsset := outsideManual(writeRaw)
	// Reserve both files as they are emitted. A later theme or asset write
	// would invalidate the checksum even if the recording still played.
	writeAudio := func(rel string, data []byte) error {
		if err := copyAsset(rel, data); err != nil {
			return err
		}
		audioOutputs[filepath.Join(outDir, rel)] = true
		return nil
	}
	pages, assets, nextEmbargo, err := buildPages(docs, opts.IncludeDrafts, now, basePath, site.BaseURL, site.Slides, site.Languages, defaultLang(site.Lang), router, gr, ar, imageGen, opts.Log, &mediaSchedule{published: opts.PublishedRoutes, write: writeAudio})
	if err != nil {
		return Result{}, err
	}
	opts.Log.Step("BUILD", "", "pages", len(pages), "assets", len(assets), "drafts", opts.IncludeDrafts)

	for i := range pages {
		if pages[i].AudioOut == "" {
			continue // external/passthrough recording, or no audio
		}
		if sz := ar.size(pages[i].AudioOut); sz > 0 {
			pages[i].AudioBytes = sz
			if selected := ar.jobs[pages[i].AudioOut].publishedPath; selected != "" {
				pages[i].AudioOut = selected
				pages[i].AudioType = audioMIMEByExt(selected)
				pages[i].Audio, pages[i].AudioAbs = ar.urlFor(selected)
			}
		} else {
			pages[i].Audio, pages[i].AudioAbs, pages[i].AudioType, pages[i].HasAudio = "", "", "", false
		}
	}
	// Emit the shared player script once (site root) when any page has audio, so every theme
	// can use it with just markup — no per-theme JS copy.
	if err := emitPlayerAsset(write, pages); err != nil {
		return Result{}, err
	}

	formats := feedFormats(site)
	// feedHead carries the site-wide <head> discovery links, emitted on every page via the
	// themes' {{ feed_head }}: feed autodiscovery + the webmention endpoint. Author rel="me"
	// identity links are appended per-page (to posts and author feed pages) from that page's
	// author, so they stay per-author rather than site-wide.
	feedHead := feedDiscoveryLinks(site, formats) + webmentionHead(site)
	siteLang := defaultLang(site.Lang)

	// Webmention responses display: resolve the mode once, plus where the browser fetches
	// _mentions/ from and where the fetched cache lives. Per-post wiring happens in the loop.
	wmMode := webmentionMode(site)
	mentionsURL := mentionsBaseURL(router, basePath)
	mentionsDir := webmention.CacheDir(cfg.Root)
	anyMentions := false
	anySyndication := false // any post renders an "Also posted on…" block
	// The syndication ledger feeds u-syndication: a post's recorded silo URLs render as
	// "Also posted on…" alongside any manual syndication: frontmatter. Missing ledger → nil.
	synLedger, _, synErr := syndicate.LoadLedger(cfg.Root)
	if synErr != nil {
		synLedger = nil
	}
	// In live mode the browser fetches the receiver's read API directly; resolve it once.
	var wmReadEndpoint string
	if wmMode == "live" {
		if iw := site.Federation.IndieWeb; iw != nil && iw.Webmention != nil {
			wmReadEndpoint = webmention.ReadEndpoint(iw.Webmention.Source, iw.Webmention.Receiver)
		}
	}
	// The committed blocklist gates display too: a defensive filter on the asset-mode cache (so
	// editing it takes effect on the next build, not only the next fetch), and the glob patterns
	// shipped to the browser for client-side filtering in live mode.
	wmBlock := &webmention.Blocklist{}
	wmBlockJSON := ""
	if wmMode != "disabled" {
		if bl, err := webmention.LoadBlocklist(cfg.Root); err == nil {
			wmBlock = bl
			if wmMode == "live" {
				if pats := bl.ClientPatterns(); len(pats) > 0 {
					if b, err := json.Marshal(pats); err == nil {
						wmBlockJSON = string(b)
					}
				}
			}
		}
	}

	favicon, err := writeFavicon(write, eng, cfg.Root, site)
	if err != nil {
		return Result{}, err
	}

	// analyticsListing is the per-page analytics markup for listing pages (index/tag/author —
	// no post dimensions), computed once and threaded through like feedHead. Site analytics is
	// independent of the app's telemetry switch; it is gated by each provider's own config.
	analyticsListing := analyticsHead(site.Analytics, basePath, nil)

	// Bundle each enabled analytics provider's client asset to the site root — and only the
	// enabled one(s).
	if err := emitAnalyticsAssets(write, site.Analytics); err != nil {
		return Result{}, err
	}

	// The glossary ships only where it's used: each page is scanned for terms below, and the
	// data + decorator are emitted after the loop only if some page actually references one.
	glossRE := glossaryMatcher(glossary)
	anyGlossary := false

	// Reconstruct post series from backward predecessor links, attaching each member's computed
	// series state to its page (in place, so the posts copies + list maps below carry it). Only
	// chronological posts participate; standing pages are skipped.
	seriesPosts := make([]*page, 0, len(pages))
	for i := range pages {
		if !pages[i].Static {
			seriesPosts = append(seriesPosts, &pages[i])
		}
	}
	computeSeries(seriesPosts, opts.Log)

	// Dateless pages (About, Now, …) are standing chrome, not dated posts: they surface in
	// the nav menu rather than the chronological list/feeds. Posts drive the list, tags,
	// authors and feeds; every page (post or static) still renders its own document.
	menuPages := pages
	if manuals != nil {
		menuPages = append(append([]page{}, pages...), page{Title: "Documentation", URL: "docs/", Type: "page", Static: true})
	}
	customPages := navigationGroups(menuPages, basePath)
	indexes, err := collectionIndexes(customPages, pages)
	if err != nil {
		return Result{}, err
	}
	collections := make(map[string]map[string]any, len(indexes))
	directory := make([]map[string]any, 0, len(indexes))
	for _, index := range indexes {
		members := customPages[index.name]
		for _, m := range members {
			href := m["url"].(string)
			path := strings.TrimPrefix(href, basePath)
			m["path"], m["href"], m["permalink"] = path, href, absURL(site.BaseURL, path)
		}
		settings := site.Groups[index.name]
		title := settings.Title
		if title == "" {
			title = strings.NewReplacer("_", " ", "-", " ").Replace(index.name)
			r := []rune(title)
			r[0] = unicode.ToUpper(r[0])
			title = string(r)
		}
		listed := index.name != "nav_pages"
		if settings.Listed != nil {
			listed = *settings.Listed
		}
		collections[index.name] = map[string]any{"listed": listed, "count": len(members), "url": index.path, "name": index.name, "title": title, "path": index.path, "href": basePath + index.path, "permalink": absURL(site.BaseURL, index.path), "items": members, "feeds": feedLinks(formats, basePath+index.path)}
		if listed {
			directory = append(directory, collections[index.name])
		}
	}
	navPages := customPages["nav_pages"]
	siteNav := navPages
	if len(directory) > 0 {
		siteNav = append(append([]map[string]any{}, navPages...), map[string]any{"title": "Groups", "url": basePath + "groups/"})
	}
	navIndex := make(map[string]int, len(navPages))
	for i, link := range navPages {
		navIndex[link["url"].(string)] = i
	}

	posts := make([]page, 0, len(pages))
	for _, p := range pages {
		if !p.Static {
			posts = append(posts, p)
		}
	}

	// Index-item maps for posts and the author strip (one avatar per persona that wrote a
	// post, most-recent-first) are built up front so every page's header can show the strip.
	// A translated post appears ONCE — as its default-language version carrying a `langs`
	// selector (each entry links straight to that language's URL) — not as one row per
	// language. A group with no default-language member keeps a row per version. listPosts
	// stays in lockstep with list: the author strip and tag pages pair posts[i]↔list[i]
	// positionally, so they must see the same filtered set.
	list := make([]map[string]any, 0, len(posts))
	listPosts := make([]page, 0, len(posts))
	for _, p := range posts {
		hasDefault, isDefault := defaultTranslation(p.Translations)
		if hasDefault && !isDefault {
			continue
		}
		list = append(list, listingItem(&p, basePath, site.BaseURL))
		listPosts = append(listPosts, p)
	}
	// Publish file-path author avatars through the same asset pipeline as markdown embeds,
	// emitting a depth-independent src (the topbar strip is built once for every page depth).
	// This mutates cfg.Authors, so collectAuthors and authorVars below both read the resolved
	// value. Dedup against the markdown refs already collected (keyed by output path).
	seenAssets := make(map[string]bool, len(assets))
	for _, a := range assets {
		seenAssets[a.outPath] = true
	}
	assets = append(assets, resolveAuthorAvatars(cfg, uniqueSources(docs), router, basePath, seenAssets, opts.Log)...)
	// A theme can link to an image included by a different post. Only rewrite
	// known asset outputs, never arbitrary links that happen to match a glob.
	if router.Active() {
		routedLinks = make(map[string]string)
		for _, a := range assets {
			if dest := router.AssetURL(a.outPath); dest != "" {
				routedLinks[basePath+a.outPath] = dest
			}
		}
	}

	authorGroups := collectAuthors(cfg, listPosts, list, basePath)
	authors := authorStrip(authorGroups)
	// The silo icon font is also used by author profile links (their recognised silos), which
	// render independently of webmentions/syndication — so the font must ship whenever any of the
	// three consumers is present.
	anyAuthorSilo := authorsUseSilos(cfg.Authors)

	// slugSeen guards against two entries resolving to the same slug (URL/output path). A
	// collision would silently overwrite one post, so it is warned with both source files.
	slugSeen := map[string]string{}
	for _, p := range pages {
		if isEmptyContent(p.HTML) {
			opts.Log.Step("BUILD", "", "warn", fmt.Sprintf("post %q has no content", strings.TrimSuffix(p.URL, "/")))
		}
		if first, dup := slugSeen[p.URL]; dup {
			opts.Log.Step("BUILD", "", "warn", fmt.Sprintf("slug %q is produced by both %q and %q — only one survives; set a distinct slug:",
				strings.TrimSuffix(p.URL, "/"), first, p.SourcePath))
		} else {
			slugSeen[p.URL] = p.SourcePath
		}
		p.edition = opts.Edition
		author := resolveAuthor(cfg, p.Author)
		// Build the slide deck now that the byline author (for the cover) is resolved, write it, and
		// add it to this page's Downloads box (a local copy of the attachments — it must not count
		// toward HasAttachments, which drives the separate post-list paperclip marker).
		atts := p.Attachments
		if p.HasSlides {
			deckHTML := buildDeckHTML(p.SlidesSource, p.SlidesSplit, deckMeta{
				Title: p.Title, Description: p.Description, Author: author.Name,
				Avatar: author.Avatar, Date: p.Date, PostURL: basePath + p.URL, BasePath: basePath,
			})
			if err := write(p.SlidesOut, []byte(deckHTML)); err != nil {
				return Result{}, err
			}
			atts = append(append([]pageAttachment{}, p.Attachments...), slidesAttachment(p.Slides, len(deckHTML)))
		}
		pageLang := p.Lang
		if pageLang == "" {
			pageLang = siteLang
		}
		pageGlossary := ""
		if pageNeedsGlossary(p.HTML, p.GlossaryOff, glossRE) {
			anyGlossary = true
			// glossary: false → still load the decorator (so <dfn> can force a term) but
			// with auto-matching off.
			pageGlossary = glossaryHeadTag(basePath, !p.GlossaryOff)
		}
		ctx := map[string]any{
			"lang":     pageLang,
			"site_nav": siteNav, "groups": collections,
			"nav_pages":    navPages,
			"custom_pages": customPages,
			"collections":  collections,
			"path":         p.URL, "href": basePath + p.URL,
			"nav_bar":          customPages["navbar"],
			"top_bar":          customPages["topbar"],
			"is_static":        p.Static,
			"authors":          authors,
			"site_title":       site.Title,
			"base_url":         site.BaseURL,
			"base_path":        basePath,
			"permalink":        absURL(site.BaseURL, p.URL),
			"feed_head":        feedHead + relMeLinks(author.URLs), // + this post author's rel="me"
			"analytics_head":   analyticsHead(site.Analytics, basePath, &p),
			"glossary_head":    pageGlossary,
			"seo_head":         seoHead(site, p, author),
			"meta_title":       metaTitle(p),
			"favicon":          favicon,
			"title":            p.Title,
			"date":             p.Date,
			"description":      p.Description,
			"content":          p.HTML,
			"source_credit":    map[string]string{"label": p.SourceCredit.Label, "url": webmention.SafeURL(p.SourceCredit.URL)},
			"draft":            p.Draft,
			"embargoed":        p.Embargoed,
			"embargo_until":    p.EmbargoUntil,
			"hero":             p.Hero,
			"hero_alt":         p.HeroAlt,
			"hero_style":       imageStyle(p.HeroFit, p.HeroPos),
			"image":            p.Image,
			"image_alt":        p.ImageAlt,
			"image_style":      imageStyle(p.ImageFit, p.ImagePos),
			"image_abs":        p.ImageAbs,
			"audio":            p.Audio,
			"audio_type":       p.AudioType,
			"has_audio":        p.HasAudio,
			"slides":           p.Slides,
			"has_slides":       p.HasSlides,
			"attachments":      attachmentVars(atts),
			"attachments_html": attachmentsHTML(atts),
			"has_attachments":  p.HasAttachments,
			"syndication":      pageSyndication(p, synLedger),
			"syndication_html": syndicationHTML(pageSyndication(p, synLedger)),
			"has_syndication":  len(pageSyndication(p, synLedger)) > 0,
			"translations":     transVars(p.Translations),
			"has_translations": len(p.Translations) > 1,
			"tags":             tagLinks(p.Tags, basePath),
			"category":         pageCategory(p),
			"read_time":        readingTime(p.HTML),
			"toc":              tableOfContents(p.HTML),
			"has_math":         p.HasMath,
			"has_mermaid":      p.HasMermaid,
			"has_code":         p.HasCode,
			"page_type":        p.Type,
			"search":           searchEnabled(site),
			"manual_versions":  manualVersions,
			"search_base":      searchURL,
			"search_manifest":  searchManifest,

			"hero_variants":      p.HeroVariants.Relative,
			"hero_variants_abs":  p.HeroVariants.Absolute,
			"hero_picture":       p.HeroVariants.Picture,
			"image_variants":     p.ImageVariants.Relative,
			"image_variants_abs": p.ImageVariants.Absolute,
			"image_picture":      p.ImageVariants.Picture,
		}
		if p.HasAudio {
			// Localised player UI labels (figcaption + play/pause aria-labels), by page language.
			ctx["audio_listen"], ctx["audio_play"], ctx["audio_pause"] = ar.uiLabels(pageLang)
		}
		for k, v := range authorVars(author) {
			ctx[k] = v
		}
		// Series nav (set only when this post is in a series of ≥2). Left unset otherwise, so a
		// theme's {% if series_parts %} stays false.
		for k, v := range seriesVars(&p, basePath) {
			ctx[k] = v
		}
		// Webmention responses (per post). Defaults are the "nothing" state; when the site mode is
		// active and the post hasn't opted out, expose the data the theme renders. In asset mode the
		// synced cache is read at build (so a theme may bake it) and emitted as a _mentions/ asset for
		// the JS path; live mode ships only the receiver descriptor (no build-time data).
		if has, _ := ctx["has_syndication"].(bool); has {
			anySyndication = true
		}
		wmEnabled := wmMode != "disabled" && !p.WebmentionsOff
		ctx["mentions_enabled"] = wmEnabled
		ctx["has_mentions"] = false
		ctx["mentions"] = []map[string]any{}
		ctx["mentions_html"] = ""
		ctx["mentions_src"] = ""
		ctx["mentions_attrs"] = ""
		if wmEnabled {
			anyMentions = true
			key := webmention.KeyForURL(p.URL)
			switch wmMode {
			case "asset":
				m, err := webmention.LoadCached(mentionsDir, key)
				if err != nil {
					return Result{}, err
				}
				m.Mentions = wmBlock.Filter(m.Mentions)
				if len(m.Mentions) > 0 {
					ctx["has_mentions"] = true
					ctx["mentions"] = mentionVars(m.Mentions)
					ctx["mentions_html"] = mentionsHTML(m)
					data, err := mentionsAssetJSON(m)
					if err != nil {
						return Result{}, err
					}
					if err := write(mentionsAssetName(key), data); err != nil {
						return Result{}, err
					}
				}
				src := mentionsURL + mentionsAssetKey(key) + ".json"
				ctx["mentions_src"] = src
				ctx["mentions_attrs"] = mentionsAttrs(src, "", "")
			case "live":
				// No build-time data: the browser fetches the receiver directly per page load.
				ctx["mentions_src"] = wmReadEndpoint
				ctx["mentions_attrs"] = mentionsAttrs(wmReadEndpoint, absURL(site.BaseURL, p.URL), wmBlockJSON)
			}
		}
		if i, ok := navIndex[basePath+p.URL]; p.Static && ok {
			if i > 0 {
				ctx["previous_page"] = navPages[i-1]
			}
			if i+1 < len(navPages) {
				ctx["next_page"] = navPages[i+1]
			}
		}
		p.addThemeHints(ctx)
		html, err := eng.Render(templateFor(eng, p.Type, p.Static), ctx)
		if err != nil {
			return Result{}, err
		}
		if err := write(p.Out, []byte(html)); err != nil {
			return Result{}, err
		}
	}

	// Ship the shared responses renderer once when any page enables webmentions in a JS mode,
	// mirroring the player/search assets — themes get responses with just the placeholder markup.
	// Responses renderer: only needed when a page actually populates mentions client-side.
	if anyMentions && wmMode != "disabled" {
		if err := write("mentions.js", mentionsJS); err != nil {
			return Result{}, err
		}
	}
	// Engine-provided federation styling (theme-token aware, like glossary.css) — shipped when any
	// page renders responses or an "Also posted on…" syndication block.
	if (anyMentions && wmMode != "disabled") || anySyndication {
		if err := write("mentions.css", mentionsCSS); err != nil {
			return Result{}, err
		}
	}
	// The curated silo icon font is used by responses, syndication and author profile links; ship
	// it whenever any of those would render a glyph.
	if (anyMentions && wmMode != "disabled") || anySyndication || anyAuthorSilo {
		if err := write("silos.woff2", silosWoff2); err != nil {
			return Result{}, err
		}
	}

	// Emit the glossary data + decorator only if some page actually referenced a term, so a
	// glossary.yaml with no matching content (or no glossary at all) ships nothing.
	if anyGlossary {
		if _, err := emitGlossary(write, glossary); err != nil {
			return Result{}, err
		}
	}

	chrome := listingChrome{
		edition:        opts.Edition,
		manualVersions: manualVersions,
		site:           site,
		lang:           siteLang, siteTitle: site.Title, baseURL: site.BaseURL, basePath: basePath,
		description: site.Description, shareImage: siteShareImage(site),
		feedHead: feedHead, analyticsHead: analyticsListing, favicon: favicon,
		search: searchEnabled(site), searchBase: searchURL, searchManifest: searchManifest,
		siteNav: siteNav, authors: authors, customPages: customPages, collections: collections,
	}

	homeTitle := firstNonEmpty(site.HomeSEO.Title, site.Title)
	index, err := chrome.render(eng, site.Title, list, map[string]any{
		"meta_title":      homeTitle,
		"feeds":           feedLinks(formats, basePath),
		"has_collections": len(indexes) > 0,
		"seo_head":        chrome.seoHead("", homeTitle, true),
	})
	if err != nil {
		return Result{}, err
	}
	if manuals != nil && len(pages) == 0 {
		index = redirectStub(absURL(site.BaseURL, "docs/"), basePath+"docs/")
	}
	if err := write("index.html", index); err != nil {
		return Result{}, err
	}

	// A root error document lets static hosts serve missing paths without
	// falling back to the homepage. Keep it out of feeds, search and sitemaps.
	if eng.HasTemplate("404.html") {
		body, err := eng.Render("404.html", map[string]any{
			"lang": siteLang, "site_title": site.Title, "base_path": basePath, "base_url": site.BaseURL,
		})
		if err != nil {
			return Result{}, fmt.Errorf("render 404.html: %w", err)
		}
		if err := write("404.html", []byte(body)); err != nil {
			return Result{}, err
		}
	}

	if len(indexes) > 0 {
		byHref := make(map[string]*page, len(pages))
		for i := range menuPages {
			byHref[basePath+menuPages[i].URL] = &menuPages[i]
		}
		for _, index := range indexes {
			links := customPages[index.name]
			members := make([]map[string]any, 0, len(links))
			items := make([]feed.Item, 0, len(links))
			for _, link := range links {
				p := byHref[link["url"].(string)]
				members = append(members, listingItem(p, basePath, site.BaseURL))
				items = append(items, pageFeedItem(p, absURL(site.BaseURL, p.URL)))
			}
			sort.SliceStable(items, func(i, j int) bool { return items[i].Published.After(items[j].Published) })
			title := collections[index.name]["title"].(string)
			fs := feed.Site{Title: site.Title + " · " + title, BaseURL: absURL(site.BaseURL, index.path), Author: feedByline(cfg)}
			if err := writeFeedFiles(write, fs, formats, index.path, items); err != nil {
				return Result{}, err
			}
			if err := chrome.writeCollection(write, eng, index.path, title, members); err != nil {
				return Result{}, err
			}
		}
		if err := chrome.writeCollection(write, eng, "groups/", "Groups", directory); err != nil {
			return Result{}, err
		}
	}

	// Tag pages: one post listing per tag, reusing the index template with a heading. Tag
	// chips on each post (page.html) link here, so tags become cross-entry navigation.
	if err := writeTagPages(write, eng, chrome, listPosts, list, feedByline(cfg)); err != nil {
		return Result{}, err
	}

	// Author pages: one post listing per persona at authors/<id>/, reached from the avatar
	// widget. Same index template + heading, mirroring tag pages.
	if err := writeAuthorPages(write, eng, chrome, authorGroups); err != nil {
		return Result{}, err
	}

	// Copy the theme's static files (style.css, vendored JS/fonts, etc.) verbatim.
	themeAssets, err := eng.Assets()
	if err != nil {
		return Result{}, err
	}
assetsLoop:
	for _, name := range themeAssets {
		// A configured favicon may have the same output name as the base icon.
		if name == favicon {
			continue
		}
		if trimVendor {
			for prefix, used := range bundles {
				if !used && strings.HasPrefix(name, prefix) {
					continue assetsLoop
				}
			}
		}
		if err := checkAudioSidecarCopy(nil, name); err != nil {
			return Result{}, err
		}
		b, err := eng.Asset(name)
		if err != nil {
			return Result{}, err
		}
		if err := copyAsset(name, b); err != nil {
			return Result{}, err
		}
	}

	feedPages := pages
	if manuals != nil {
		feedPages = append(append([]page{}, pages...), manuals.sitePages()...)
	}
	if err := writeFeeds(write, site, cfg, formats, feedPages); err != nil {
		return Result{}, err
	}
	opts.Log.Detail("BUILD", "", "feeds", strings.Join(formats, " "), "sitemap", true, "robots", true)

	if err := writeSearchUI(write, site, searchURL, searchManifest); err != nil {
		return Result{}, err
	}

	// Alias redirects (meta-refresh stubs + _redirects) and .nojekyll.
	if err := emitRedirects(write, pages, basePath, site.BaseURL, opts.Log); err != nil {
		return Result{}, err
	}

	headers := make(map[string]AttachmentHeaders)
	for _, p := range pages {
		for _, a := range p.Attachments {
			if a.outputPath == "" {
				continue
			}
			if prev, ok := headers[a.outputPath]; ok && prev != a.headers {
				return Result{}, fmt.Errorf("%s: conflicting attachment headers for %q", p.SourcePath, a.outputPath)
			}
			headers[a.outputPath] = a.headers
		}
	}
	attachmentSources, err := indexAttachmentSources(pages, assets)
	if err != nil {
		return Result{}, err
	}
	// Copy referenced assets through their owning source. A missing asset warns (a likely
	// broken link) rather than failing the whole build.
	ctx := context.Background()
	for _, a := range assets {
		if core.AudioSidecarPath(a.outPath) {
			return Result{}, fmt.Errorf("asset conflicts with public audio sidecar %q", a.outPath)
		}
		if err := checkAudioSidecarCopy(a.src, a.srcPath); err != nil {
			return Result{}, err
		}
		source := attachmentSources[a.outPath]
		h, isAttachment := headers[a.outPath]
		full := filepath.Join(outDir, a.outPath)
		if _, exists := written[full]; exists && isAttachment {
			return Result{}, fmt.Errorf("attachment %q conflicts with another output at %q", a.srcPath, a.outPath)
		}
		if source != nil {
			if err := copyAsset(a.outPath, source.data); err != nil {
				return Result{}, err
			}
			attachmentOutputs[full] = true
			continue
		}
		rc, err := a.src.Open(ctx, a.srcPath)
		if err != nil {
			if h != (AttachmentHeaders{}) {
				return Result{}, fmt.Errorf("read attachment %q for response headers: %w", a.srcPath, err)
			}
			opts.Log.Step("ASSET", a.src.ID(), "missing", a.srcPath)
			continue
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return Result{}, err
		}
		if err := copyAsset(a.outPath, b); err != nil {
			return Result{}, err
		}
		if isAttachment {
			attachmentOutputs[full] = true
		}
		opts.Log.Detail("ASSET", a.src.ID(), "file", a.outPath, "bytes", len(b))
	}

	// Publish AI-generated images (already produced during buildPages) into the tree.
	if err := publishGeneratedImages(write, gr, opts.Log); err != nil {
		return Result{}, err
	}

	var currentManual []search.Doc
	if manuals != nil {
		currentManual = manuals.latest().searchDocs
	}
	if err := writeSearchDocuments(write, pages, currentManual, site, basePath, opts.Env, opts.Log); err != nil {
		return Result{}, err
	}

	manualCount := 0
	if manuals != nil {
		if err := manuals.emit(writeOutput, eng, chrome, opts.Env); err != nil {
			return Result{}, err
		}
		manualCount = len(feedPages) - len(pages)
	}
	if err := emitAttachmentSources(write, pages, basePath, site.BaseURL, router, func(name string) bool {
		_, exists := written[filepath.Join(outDir, name)]
		return exists
	}); err != nil {
		return Result{}, err
	}
	if err := sweep(outDir, written); err != nil {
		return Result{}, err
	}
	emitBuildTelemetry(opts.Telemetry, site, docs, pages)
	var eligible []string
	for _, p := range pages {
		if !p.Draft && !p.Embargoed {
			eligible = append(eligible, p.Slug)
		}
	}
	for k, h := range headers {
		if h == (AttachmentHeaders{}) {
			delete(headers, k)
		}
	}
	generated := referencedStems(gr, ar)
	if opts.inspectAudio {
		// Select the inputs other environments would play, including legacy
		// and earlier timing keys, without rebuilding pages or writing audio.
		for _, other := range ar.inspectProfiles {
			for _, job := range other.jobs {
				job.cachedFallback()
			}
			generated = append(generated, referencedStems(nil, other)...)
		}
		attached, err := attachedAudioFiles(docs)
		if err != nil {
			return Result{}, err
		}
		for name := range attached {
			generated = append(generated, strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
		}
	}
	if opts.PruneImages && gr.active() {
		if err := prunePreviewImages(cfg, opts, gr, generated, assets, docs, started); err != nil {
			opts.PruneLog.Step("IMAGE", "", "prune_warning", err.Error())
		}
	}
	return Result{AttachmentHeaders: headers, EligibleRoutes: eligible, Pages: len(pages) + manualCount, OutDir: outDir, NextEmbargo: nextEmbargo, Generated: generated}, nil
}

// referencedStems is the set of generated-cache stems this build pointed at — AI image
// jobs plus generated (not recorded) audio jobs — for the orphan/prune check.
func referencedStems(gr *genResolver, ar *audioResolver) []string {
	var out []string
	if gr.active() {
		for stem, j := range gr.jobs {
			out = append(out, stem)
			for _, name := range append(j.publicFiles(), j.masks...) {
				if name != "" && name != j.filename {
					out = append(out, strings.TrimSuffix(name, path.Ext(name)))
				}
			}
		}
	}
	if ar.active() {
		for _, j := range ar.jobs {
			if j.kind == "tts" {
				out = append(out, strings.TrimSuffix(path.Base(j.outPath), path.Ext(j.outPath)))
				out = append(out, j.referencedAudioStems()...)
				if j.publishedPath != "" && j.publishedPath != j.outPath {
					out = append(out, strings.TrimSuffix(path.Base(j.publishedPath), path.Ext(j.publishedPath)))
				}
			}
		}
	}
	return out
}

// sourceDoc pairs a document with the source it came from, so the build can resolve the
// document's assets (relative image refs) back through that source.
type sourceDoc struct {
	doc core.Content
	src core.Source
}

// gatherDocuments collects the content documents from every configured source (or the
// default md-dir at content/ when none is configured), logging each.
func gatherDocuments(cfg *config.Config, log *clog.Logger) ([]sourceDoc, error) {
	srcs, err := resolveSources(cfg)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	var docs []sourceDoc
	for _, s := range srcs {
		got, err := s.Documents(ctx)
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", s.ID(), err)
		}
		log.Step("SOURCE", s.ID(), "driver", s.Driver(), "docs", len(got))
		if w, ok := s.(core.Warner); ok {
			for _, m := range w.Warnings() {
				log.Step("SOURCE", s.ID(), "warn", m)
			}
		}
		for _, d := range got {
			log.Detail("SOURCE", s.ID(), "file", d.SourcePath)
			docs = append(docs, sourceDoc{doc: d, src: s})
		}
	}
	return docs, nil
}

func resolveSources(cfg *config.Config) ([]core.Source, error) {
	if len(cfg.Sources) == 0 {
		s, err := source.Open(cfg.Root, config.SourceConfig{ID: "content", Driver: "md-dir"})
		if err != nil {
			return nil, err
		}
		return []core.Source{s}, nil
	}
	out := make([]core.Source, 0, len(cfg.Sources))
	for _, sc := range cfg.Sources {
		s, err := source.Open(cfg.Root, sc)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// included is a document that survived the draft/embargo filter, with its resolved slug.
type included struct {
	position  int
	c         core.Content
	src       core.Source
	slug      string // routed slug (lang-prefixed for non-default languages)
	lang      string // resolved BCP-47 language
	transKey  string // language-neutral slug, for grouping translations
	embargoed bool
}

// assetRef is a file an output page references and must carry along: read srcPath from
// src, write it to outPath (relative to the output dir).
type assetRef struct {
	src     core.Source
	srcPath string
	outPath string
}

// buildPages renders the gathered documents to pages sorted newest-first, the assets
// they reference, and the soonest pending embargo. A document is skipped from production
// (includeDrafts false) when it is a draft or its publish_after is still in the future;
// preview builds include both, marking embargoed ones. Two passes so wikilinks resolve
// against every other document's URL.
func buildPages(docs []sourceDoc, includeDrafts bool, now time.Time, basePath, baseURL string, siteSlides core.SlidesConfig, langs []string, defLang string, router *core.Router, gr *genResolver, ar *audioResolver, imageGen bool, log *clog.Logger, schedule *mediaSchedule) ([]page, []assetRef, *time.Time, error) {
	var items []included
	var next *time.Time
	links := linkResolver{}
	for _, sd := range docs {
		c := sd.doc
		fm := c.Frontmatter
		next = considerEmbargo(next, fm, now)

		embargoed := fm.PublishAfter != nil && now.Before(*fm.PublishAfter)
		if !includeDrafts && (fm.Draft || embargoed) {
			continue
		}
		// A `<slug>.<lang>.md` filename (lang ∈ site Languages) is a translation: strip the infix to
		// the language-neutral base slug, set the language, and route non-default languages under
		// `/<lang>/…`. An explicit frontmatter `lang:` still applies when there's no filename infix.
		slug, transKey, lang := resolveLangSlug(c.SourcePath, fm, langs, defLang)
		links.add(c.SourcePath, slug, basePath)
		if !fm.NavHidden {
			typ := resolvePageType(fm)
			for group := range groupMembership(typ, fm.Static || standingType(typ), strings.ToLower(strings.TrimSpace(fm.Group))) {
				links["group:"+group] = basePath + collectionPath(group)
			}
		}
		items = append(items, included{position: len(items), c: c, src: sd.src, slug: slug, lang: lang, transKey: transKey, embargoed: embargoed})
	}

	// Collect referenced assets, co-located beside their page so the relative ref still
	// resolves: a ref in posts/hello.md becomes a file under the posts/hello/ output dir.
	var assets []assetRef
	seen := map[string]assetRef{}
	differentSource := map[string]bool{}
	addAsset := func(it included, ref string) {
		if !localRef(ref) {
			return
		}
		a := assetRef{src: it.src, srcPath: path.Join(path.Dir(it.c.SourcePath), ref), outPath: path.Join(it.slug, ref)}
		if prior, ok := seen[a.outPath]; ok {
			if prior.src.ID() != a.src.ID() || prior.srcPath != a.srcPath {
				differentSource[a.outPath] = true
			}
			return
		}
		seen[a.outPath] = a
		assets = append(assets, a)
	}
	// Validate variant requests across all batches before spending quota. The
	// scheduling pass may stop at the first missing image in each document.
	if gr.active() && schedule != nil && (imageGen || ar.generateAI) {
		for _, it := range items {
			for _, ref := range docRefs(it.c) {
				gr.note(ref.Ref, it.c.Frontmatter.ImageProfile)
			}
			if gr.variantErr != nil {
				return nil, nil, nil, gr.variantErr
			}
		}
	}
	groups := [][]included{items}
	if schedule != nil && (imageGen || ar.generateAI) {
		var err error
		groups, err = mediaGroups(items, links, basePath, baseURL, router, gr, ar, imageGen, schedule.published)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	pages := make([]page, len(items))
	for _, batch := range groups {
		for _, it := range batch {
			for _, r := range docRefs(it.c) {
				addAsset(it, r.Ref)
				gr.note(r.Ref, it.c.Frontmatter.ImageProfile) // register gen: refs (frontmatter hero/image + body embeds)
			}
		}
		// Produce generated images before rendering, so refs resolve to the real cached
		// file (with the extension chosen from the bytes) rather than a guessed one.
		if err := gr.ensure(imageGen, log, now); err != nil {
			return nil, nil, nil, err
		}

		if err := renderMediaBatch(batch, pages, links, siteSlides, basePath, baseURL, router, gr, ar); err != nil {
			return nil, nil, nil, err
		}

		if schedule != nil {
			if err := ar.run(schedule.write, now); err != nil {
				return nil, nil, nil, err
			}
		}
	}

	if len(differentSource) > 0 {
		for _, p := range pages {
			for _, a := range p.Attachments {
				if differentSource[a.outputPath] && (a.headers != (AttachmentHeaders{}) || a.source != nil) {
					return nil, nil, nil, fmt.Errorf("%s: attachment %q shares its output path with a different source file", p.SourcePath, a.outputPath)
				}
			}
		}
	}
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Date > pages[j].Date })
	groupTranslations(pages, defLang, basePath, baseURL)
	return pages, assets, next, nil
}

func renderMediaBatch(batch []included, pages []page, links linkResolver, siteSlides core.SlidesConfig, basePath, baseURL string, router *core.Router, gr *genResolver, ar *audioResolver) error {
	for _, it := range batch {
		fm := it.c.Frontmatter
		html, err := renderPostBody(it, links, basePath, baseURL, router, gr)
		if err != nil {
			return err
		}

		title := fm.Title
		if title == "" {
			title = it.slug
		}
		// Keep the rendered body (with <slide>/<splitslide>/<noslide> markers and resolved gen:
		// images/glossary) as the deck source; the deck itself is built later, in the render loop,
		// where the byline author is resolved for the cover. Strip the markers from the post HTML so
		// they never show as text.
		slidesEnabled, slidesSplit := resolveSlides(siteSlides, fm.Slides)
		// A site-wide default deck applies to listed content (posts/custom), not standing pages
		// (About, etc.) — those opt in explicitly with `slides: true`.
		pageType := resolvePageType(fm)
		static := fm.Static || standingType(pageType)
		if slidesEnabled && static && (fm.Slides == nil || fm.Slides.Enabled == nil) {
			slidesEnabled = false
		}
		deckSource := ""
		if slidesEnabled {
			deckSource = html
		}
		html = StripDeckMarkers(html)
		desc := fm.Description
		if desc == "" {
			desc = excerpt(html, 200)
		}
		p := page{
			Title:     title,
			Date:      formatDate(fm.Date),
			Published: fm.Date, Position: fm.Position, NavHidden: fm.NavHidden, ThemeHints: fm.Theme.Hints,
			Group:        strings.ToLower(strings.TrimSpace(fm.Group)),
			Description:  desc,
			URL:          it.slug + "/", // base_path-relative; templates prepend base_path
			Slug:         it.slug,
			Out:          filepath.Join(filepath.FromSlash(it.slug), "index.html"),
			SourcePath:   it.c.SourcePath,
			SourceCredit: fm.SourceCredit,
			HTML:         html,
			Draft:        fm.Draft,
			Embargoed:    it.embargoed,
			Type:         pageType,
			Static:       static,
		}
		if it.embargoed {
			p.EmbargoUntil = fm.PublishAfter.Format("2006-01-02 15:04 MST")
		}
		if rel, abs, ok := gr.resolveURL(fm.Hero, fm.ImageProfile, basePath, baseURL, router); ok {
			p.HeroVariants = gr.variantURLs(fm.Hero, fm.ImageProfile, basePath, baseURL, router)
			p.Hero, p.HeroAbs = rel, abs // generated image, published site-root-relative
		} else if localRef(fm.Hero) {
			out := path.Clean(path.Join(it.slug, fm.Hero))
			if url := router.AssetURL(out); url != "" {
				p.Hero, p.HeroAbs = url, url // served from the object store (already absolute)
			} else {
				p.Hero = fm.Hero // co-located beside the page, page-relative
				p.HeroAbs = absURL(baseURL, out)
			}
		}
		if rel, abs, ok := gr.resolveURL(fm.Image, fm.ImageProfile, basePath, baseURL, router); ok {
			p.ImageVariants = gr.variantURLs(fm.Image, fm.ImageProfile, basePath, baseURL, router)
			p.Image, p.ImageAbs = rel, abs
		} else if localRef(fm.Image) {
			out := path.Clean(path.Join(it.slug, fm.Image))
			if url := router.AssetURL(out); url != "" {
				p.Image, p.ImageAbs = url, url
			} else {
				p.Image, p.ImageAbs = basePath+out, absURL(baseURL, out)
			}
		}
		if ar.active() {
			if fm.AudioFile != "" {
				if rel, abs, mime, out, ok := ar.registerFile(it, fm.AudioFile); ok {
					p.Audio, p.AudioAbs, p.AudioType, p.AudioOut, p.HasAudio = rel, abs, mime, out, true
				}
			} else if ar.wantsAudio(fm.Audio) {
				// it.lang, not fm.Lang: a translation's language usually comes from the filename infix
				// (foo.es.md), which resolveLangSlug folds into it.lang; fm.Lang alone would voice the
				// Spanish reading's cues in the site default language.
				register := func(r *audioResolver) (string, string, string, string, bool) {
					return r.registerTTS(it.slug, html, it.lang, fm.AudioVoice, fm.Author, resolvePersona(fm), fm.SpeechProfile)
				}
				if rel, abs, mime, out, ok := register(ar); ok {
					p.Audio, p.AudioAbs, p.AudioType, p.AudioOut, p.HasAudio = rel, abs, mime, out, true
				}
				if strings.TrimSpace(fm.SpeechProfile) == "" {
					for _, other := range ar.inspectProfiles {
						register(other)
					}
				}
			}
		}
		if deckSource != "" {
			p.SlidesSource = deckSource
			p.SlidesSplit = slidesSplit
			p.SlidesOut = filepath.Join(filepath.FromSlash(it.slug), "slides", "index.html")
			p.Slides = basePath + it.slug + "/slides/"
			p.HasSlides = true
		}
		p.Attachments, err = resolveAttachments(context.Background(), it, basePath, baseURL, router)
		if err != nil {
			return err
		}
		p.HasAttachments = len(p.Attachments) > 0 // real files only → post-list paperclip marker
		p.Aliases = normalizeAliases(fm.Aliases)
		p.Lang = it.lang
		p.TransKey = it.transKey
		p.GlossaryOff = fm.Glossary != nil && !*fm.Glossary
		p.HeroAlt, p.ImageAlt = fm.HeroAlt, fm.ImageAlt
		p.HeroFit, p.HeroPos = fm.HeroFit, fm.HeroPosition
		p.ImageFit, p.ImagePos = fm.ImageFit, fm.ImagePosition
		p.HasMermaid = strings.Contains(html, `class="mermaid"`)
		p.HasMath = strings.Contains(html, `class="math`)
		p.HasCode = codeBlockRE.MatchString(html)
		p.Tags = fm.Tags
		p.Syndication = normalizeSyndication(fm.Syndication)
		p.WebmentionsOff = fm.Webmentions != nil && !*fm.Webmentions
		p.Categories = fm.Categories
		p.Author = fm.Author
		p.Persona = fm.Persona
		p.SEO = fm.SEO
		p.Predecessor = fm.Predecessor
		p.SeriesTitle = fm.Series
		pages[it.position] = p
	}
	return nil
}

// resolvePersona returns the persona a document is written as: an explicit `persona:` wins, else
// the persona of its first publication (the write-as target), else "".
func resolvePersona(fm markdown.Frontmatter) string {
	if fm.Persona != "" {
		return fm.Persona
	}
	if len(fm.Publications) > 0 {
		return fm.Publications[0].Persona
	}
	return ""
}

// resolvePageType returns a page's type: an explicit frontmatter `type:` wins, else it is
// derived from the presence of a date — dated → "post", dateless → "page". The date heuristic
// stays the default and `type:` overrides it.
func resolvePageType(fm markdown.Frontmatter) string {
	if t := strings.ToLower(strings.TrimSpace(fm.Type)); t != "" {
		return t
	}
	if fm.Static || fm.Date.IsZero() {
		return "page"
	}
	return "post"
}

// standingType reports whether a page type is standing chrome (the nav menu) rather than a
// chronological post (list, feeds, tags). The built-in "page" is standing; "post" and any
// custom type are listed.
func standingType(t string) bool { return t == "page" }

// resolveSlides applies a post's `slides:` frontmatter over the site default. The override is
// shallow/by-key (not a deep-merge): a key the post sets replaces the site value, omitted keys
// inherit. Returns whether a deck is built and the slide-boundary list (nil → engine default).
func resolveSlides(site core.SlidesConfig, fm *markdown.SlidesConfig) (bool, []string) {
	enabled, split := site.Enabled, site.Split
	if fm != nil {
		if fm.Enabled != nil {
			enabled = *fm.Enabled
		}
		if fm.Split != nil {
			split = fm.Split
		}
	}
	return enabled, split
}

// templateFor picks the per-page-type template: the theme's "<type>.html" if it provides one,
// else the default single-entry template "page.html".
func templateFor(eng render.Engine, pageType string, static bool) string {
	if name := pageType + ".html"; pageType != "page" && eng.HasTemplate(name) {
		return name
	}
	if static && eng.HasTemplate("layouts/standing.html") {
		return "layouts/standing.html"
	}
	return "page.html"
}

var imageRE = regexp.MustCompile(`!\[[^\]]*\]\(\s*(?:<([^>]+)>|([^)\s]+))`)

// imageRefs returns the link destinations of markdown image syntax (![alt](dest)). The
// <…> destination form is recognised so refs with spaces survive. Obsidian ![[embed]] is
// rewritten to this form by the obsidian source before the build sees it.
func imageRefs(body string) []string {
	matches := imageRE.FindAllStringSubmatch(body, -1)
	refs := make([]string, 0, len(matches))
	for _, m := range matches {
		ref := m[1]
		if ref == "" {
			ref = m[2]
		}
		refs = append(refs, ref)
	}
	return refs
}

// docRef is one local file a document points at, tagged with what role it plays (for
// diagnostics). Ref is the reference exactly as written — callers apply localRef themselves.
type docRef struct{ Kind, Ref string }

// docRefs returns every file a document references — its markdown image embeds and its
// hero/image frontmatter. It is the single source of truth for "what does this post point
// at", shared by asset publishing (buildPages) and doctor's preflight (MissingAssets) so the
// two can't drift as new reference-bearing fields are added.
func docRefs(doc core.Content) []docRef {
	fm := doc.Frontmatter
	embeds := imageRefs(doc.Body)
	refs := make([]docRef, 0, len(embeds)+2+len(fm.Attachments))
	refs = append(refs, docRef{Kind: "hero", Ref: fm.Hero}, docRef{Kind: "image", Ref: fm.Image})
	for _, r := range embeds {
		refs = append(refs, docRef{Kind: "embed", Ref: r})
	}
	for _, a := range fm.Attachments {
		refs = append(refs, docRef{Kind: "attachment", Ref: a.Path})
	}
	return refs
}

// routedAssetLink resolves local anchors against the rendered page, including
// its deployment prefix. Preserve the link's query and fragment on the CDN.
func routedAssetLink(pageURL *url.URL, href string, assets map[string]string) string {
	ref, err := url.Parse(href)
	if err != nil || ref.IsAbs() || ref.Host != "" || ref.Path == "" || strings.HasPrefix(href, "//") {
		return ""
	}
	dest := assets[pageURL.ResolveReference(ref).Path]
	if dest == "" {
		return ""
	}
	u, err := url.Parse(dest)
	if err != nil {
		return ""
	}
	u.RawQuery, u.ForceQuery = ref.RawQuery, ref.ForceQuery
	u.Fragment, u.RawFragment = ref.Fragment, ref.RawFragment
	return u.String()
}

var imageRewriteRE = regexp.MustCompile(`(!\[[^\]]*\]\()\s*(?:<([^>]+)>|([^)\s]+))`)

// rewriteAssetURLs rewrites local image destinations that a route binds to an object store
// so they point at the store's absolute public URL (e.g. https://assets.example.com/…)
// instead of the co-located relative path. Unrouted and external refs are left untouched.
func rewriteAssetURLs(body, slug string, router *core.Router) string {
	if !router.Active() {
		return body
	}
	return imageRewriteRE.ReplaceAllStringFunc(body, func(m string) string {
		sub := imageRewriteRE.FindStringSubmatch(m)
		dest := sub[2]
		if dest == "" {
			dest = sub[3]
		}
		if !localRef(dest) {
			return m
		}
		if url := router.AssetURL(path.Clean(path.Join(slug, dest))); url != "" {
			return sub[1] + "<" + url + ">"
		}
		return m
	})
}

// localRef reports whether a ref is a relative path to copy (not external, root-absolute,
// or a fragment).
func localRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "#") {
		return false
	}
	if i := strings.IndexByte(ref, ':'); i >= 0 && i < strings.IndexByte(ref+"/", '/') {
		return false // has a scheme (http:, data:, mailto:)
	}
	return true
}

// considerEmbargo returns the sooner of next and fm's publish_after, considering only
// non-draft posts whose embargo is still in the future. Drafts are ignored because
// they stay gated regardless of time, so they never trigger an automatic build.
func considerEmbargo(next *time.Time, fm markdown.Frontmatter, now time.Time) *time.Time {
	if fm.Draft || fm.PublishAfter == nil {
		return next
	}
	pa := *fm.PublishAfter
	if !pa.After(now) {
		return next
	}
	if next == nil || pa.Before(*next) {
		return &pa
	}
	return next
}

// NextEmbargo returns the soonest future publish_after across non-draft documents from
// every configured source — the next instant a production build would publish something
// new — or nil if nothing is pending.
func NextEmbargo(cfg *config.Config, now time.Time) (*time.Time, error) {
	docs, err := gatherDocuments(cfg, nil)
	if err != nil {
		return nil, err
	}
	var next *time.Time
	for _, sd := range docs {
		next = considerEmbargo(next, sd.doc.Frontmatter, now)
	}
	return next, nil
}

// slugFor derives a clean site path from a content-relative file path, honouring an
// explicit frontmatter slug for the final segment. The .md extension is dropped, a
// trailing /index is collapsed (foo/index.md -> foo), folder structure is preserved,
// and every segment is normalised (lower-case, spaces/punctuation -> single hyphens)
// so "Archive/My Post.md" -> "archive/my-post".
func slugFor(rel, override string) string {
	s := filepath.ToSlash(rel)
	s = strings.TrimSuffix(s, filepath.Ext(s))
	s = strings.TrimSuffix(s, "/index")
	if override != "" {
		if dir := pathDir(s); dir != "" {
			s = dir + "/" + override
		} else {
			s = override
		}
	}
	return normalizeSlug(s)
}

// normalizeSlug slugifies each path segment and drops empties.
func normalizeSlug(s string) string {
	var out []string
	for _, seg := range strings.Split(s, "/") {
		if seg = slugifySegment(seg); seg != "" {
			out = append(out, seg)
		}
	}
	return strings.Join(out, "/")
}

// slugifySegment lower-cases a single segment, keeping [a-z0-9] and collapsing any run
// of other characters to a single hyphen, with hyphens trimmed from the ends.
func slugifySegment(s string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			hyphen = false
		} else if !hyphen && b.Len() > 0 {
			b.WriteByte('-')
			hyphen = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func pathDir(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[:i]
	}
	return ""
}

// tagLinks maps a page's tags to {name, url} entries pointing at their tag pages.
func tagLinks(tags []string, basePath string) []map[string]any {
	out := make([]map[string]any, 0, len(tags))
	for _, t := range tags {
		if s := normalizeSlug(t); s != "" {
			out = append(out, map[string]any{"name": t, "url": basePath + "tags/" + s + "/"})
		}
	}
	return out
}

// writeTagPages renders a listing page per tag at tags/<slug>/, reusing the index template
// (with a heading and the tag's posts). list[i] is the index-item map for pages[i].
// listingChrome is the site-wide context every listing page (home, per-tag, per-author) renders
// the index template with. Only the heading and the post list vary between them, so bundling the
// shared chrome here keeps that 13-key map in one place and spares the writers a long, position-
// sensitive parameter list.
type listingChrome struct {
	edition                            string
	manualVersions                     []map[string]any
	siteNav                            []map[string]any
	site                               core.Site
	lang, siteTitle, baseURL, basePath string
	description, shareImage            string // site tagline + absolute default share image (og:)
	feedHead, analyticsHead, favicon   string
	search                             bool
	searchBase, searchManifest         string
	authors                            []map[string]any
	customPages                        map[string][]map[string]any
	collections                        map[string]map[string]any
}

// seoHead builds the SEO <head> block for one listing page. urlPath is the page's site-root-
// relative path ("" for the home page, "tags/go/" for a tag index); title is its og:title
// (the site title for home, the listing heading otherwise); home selects the Blog vs
// CollectionPage JSON-LD. The canonical URL is the site base joined with urlPath.
func (c listingChrome) seoHead(urlPath, title string, home bool) string {
	canonical := strings.TrimRight(c.baseURL, "/") + "/" + strings.TrimLeft(urlPath, "/")
	return listingSEOHead(c.site, canonical, title, c.description, c.shareImage, home, c.edition)
}

// render renders the index template for one listing page: the shared chrome plus this page's
// heading and posts, overlaid with any extra keys (the home page's feed links).
func (c listingChrome) render(eng render.Engine, heading string, pages []map[string]any, extra map[string]any) ([]byte, error) {
	ctx := map[string]any{
		"lang":           c.lang,
		"site_title":     c.siteTitle,
		"base_url":       c.baseURL,
		"base_path":      c.basePath,
		"feed_head":      c.feedHead,
		"analytics_head": c.analyticsHead,
		"favicon":        c.favicon,
		"heading":        heading,
		"tagline":        c.site.Tagline,
		"authors":        c.authors,
		"site_nav":       c.siteNav, "groups": c.collections,
		"nav_pages":       c.customPages["nav_pages"],
		"custom_pages":    c.customPages,
		"collections":     c.collections,
		"nav_bar":         c.customPages["navbar"],
		"top_bar":         c.customPages["topbar"],
		"pages":           pages,
		"search":          c.search,
		"manual_versions": c.manualVersions,
		"search_base":     c.searchBase,
		"search_manifest": c.searchManifest,
	}
	for k, v := range extra {
		ctx[k] = v
	}
	if c.edition != "" {
		title, _ := ctx["meta_title"].(string)
		ctx["meta_title"] = editionTitle(firstNonEmpty(title, heading), c.edition)
	}
	html, err := eng.Render("index.html", ctx)
	if err != nil {
		return nil, err
	}
	return []byte(html), nil
}

// Expose only the explicit hints namespace. Other frontmatter can be private.
func (p *page) addThemeHints(dst map[string]any) {
	if len(p.ThemeHints) > 0 {
		dst["theme"] = map[string]any{"hints": p.ThemeHints}
	}
}

func listingItem(p *page, basePath, baseURL string) map[string]any {
	m := map[string]any{"path": p.URL, "href": basePath + p.URL, "permalink": absURL(baseURL, p.URL), "title": p.Title, "url": p.URL, "date": p.Date, "type": p.Type, "draft": p.Draft, "embargoed": p.Embargoed, "embargo_until": p.EmbargoUntil, "image": p.Image, "image_variants": p.ImageVariants.Relative, "image_variants_abs": p.ImageVariants.Absolute, "image_picture": p.ImageVariants.Picture, "image_alt": p.ImageAlt, "image_style": imageStyle(p.ImageFit, p.ImagePos), "audio": p.Audio, "has_audio": p.HasAudio, "has_attachments": p.HasAttachments, "has_slides": p.HasSlides, "slides": p.Slides, "tags": tagLinks(p.Tags, basePath), "series": seriesListName(p)}
	p.addThemeHints(m)
	if len(p.Translations) > 1 {
		m["langs"] = transVars(p.Translations)
	}
	return m
}

func writeTagPages(write func(string, []byte) error, eng render.Engine, chrome listingChrome, pages []page, list []map[string]any, author string) error {
	type group struct {
		name    string
		items   []map[string]any
		entries []feed.Item
	}
	groups := map[string]*group{}
	var slugs []string
	for i, p := range pages {
		seen := make(map[string]bool, len(p.Tags))
		for _, t := range p.Tags {
			s := normalizeSlug(t)
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			g := groups[s]
			if g == nil {
				g = &group{name: t}
				groups[s] = g
				slugs = append(slugs, s)
			}
			g.items = append(g.items, list[i])
			g.entries = append(g.entries, pageFeedItem(&p, absURL(chrome.baseURL, p.URL)))
		}
	}
	sort.Strings(slugs)
	for _, s := range slugs {
		g := groups[s]
		heading := "Tagged “" + g.name + "”"
		route := "tags/" + s + "/"
		site := chrome.site
		site.BaseURL = absURL(chrome.baseURL, route)
		site.Title += " · " + heading
		formats := feedFormats(site)
		if err := writeFeedFiles(write, feed.Site{Title: site.Title, BaseURL: site.BaseURL, Author: author}, formats, route, g.entries); err != nil {
			return err
		}
		html, err := chrome.render(eng, heading, g.items, map[string]any{
			"seo_head":  chrome.seoHead(route, heading, false),
			"feed_head": feedDiscoveryLinks(site, formats) + webmentionHead(chrome.site),
			"tag_feeds": feedLinks(formats, chrome.basePath+route), "blog_feeds": feedLinks(formats, chrome.basePath),
		})
		if err != nil {
			return err
		}
		if err := write(route+"index.html", html); err != nil {
			return err
		}
	}
	return nil
}

// A recording's source JSON is private even when an ordinary asset reference
// or a symlink names it. Only audioResolver may create its public counterpart.
func checkAudioSidecarCopy(src core.Source, ref string) error {
	name := ref
	if src != nil && !core.AudioSidecarPath(ref) {
		resolved, ok := src.Resolve(context.Background(), ref)
		if !ok || !filepath.IsAbs(resolved) {
			return nil
		}
		info, err := os.Lstat(resolved)
		if err != nil {
			return err
		}
		name = resolved
		if info.Mode()&os.ModeSymlink != 0 {
			name, err = filepath.EvalSymlinks(resolved)
			if err != nil {
				return err
			}
			if strings.EqualFold(filepath.Ext(name), ".wav") && !strings.EqualFold(filepath.Ext(ref), ".wav") {
				return fmt.Errorf("cannot copy a WAV audio file through alias %q", ref)
			}
		}
	}
	if core.AudioSidecarPath(name) {
		return fmt.Errorf("cannot copy private audio sidecar %q, reference the recording instead", ref)
	}
	return nil
}

// writeFavicon copies the site icon into the output and returns its filename for the theme
// to link, or "" if none is available. A project-root favicon (site.Favicon) wins; else the
// theme's favicon.svg is used. The output keeps the source extension so the browser can
// infer the type.
func writeFavicon(write func(string, []byte) error, eng render.Engine, root string, site core.Site) (string, error) {
	if site.Favicon != "" {
		if err := checkAudioSidecarCopy(rootSource{root}, site.Favicon); err != nil {
			return "", err
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(site.Favicon)))
		if err != nil {
			return "", fmt.Errorf("favicon %s: %w", site.Favicon, err)
		}
		name := "favicon" + strings.ToLower(path.Ext(site.Favicon))
		return name, write(name, b)
	}
	b, err := eng.Asset("favicon.svg")
	if err != nil {
		return "", nil // theme ships no default favicon; skip the link
	}
	return "favicon.svg", write("favicon.svg", b)
}

// resolveRoutesFromConfig fills an empty route base_url from its target publisher's
// configured public_url, so a route can omit base_url and inherit the store's URL. Publish
// resolves further (provider discovery); this is the config-only fallback a plain build uses.
func resolveRoutesFromConfig(routes []core.RouteRule, cfg *config.Config) []core.RouteRule {
	if len(routes) == 0 {
		return routes
	}
	out := make([]core.RouteRule, len(routes))
	for i, r := range routes {
		out[i] = r
		if r.BaseURL != "" {
			continue
		}
		if pc := cfg.Publisher(r.Publisher); pc != nil {
			if u, _ := pc.Settings["public_url"].(string); u != "" {
				out[i].BaseURL = u
			}
		}
	}
	return out
}

// absURL joins a base_url root and a base_path-relative page path into an absolute URL
// (for og:image and similar), returning "" when there is no path.
func absURL(base, p string) string {
	if p == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(p, "/")
}

// siteShareImage returns the absolute default social-share image for listing pages: site.Image
// unchanged when it is already absolute, else resolved against base_url, else "".
func siteShareImage(site core.Site) string {
	if isAbsURL(site.Image) {
		return site.Image
	}
	return absURL(site.BaseURL, site.Image)
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

// sweep deletes every file under root that this build did not write, then removes any
// directories left empty. It reconciles the output tree to exactly match the inputs,
// so deleting a post or renaming a slug never leaves an orphan behind. root is always a
// colophon-owned output dir (public/ or .colophon/...), so this only removes our files.
func sweep(root string, keep map[string]struct{}) error {
	var stale []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if _, ok := keep[p]; !ok {
			stale = append(stale, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := removeFiles(stale); err != nil {
		return err
	}
	return removeEmptyDirs(root)
}

// removeFiles unlinks paths with bounded parallelism. A cold rebuild that renamed a slug on
// a large site can orphan thousands of files; overlapping the unlinks hides per-call I/O
// latency. A small batch stays sequential to avoid goroutine overhead. The first error wins.
func removeFiles(paths []string) error {
	const workers = 8
	if len(paths) < 2*workers {
		for _, p := range paths {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
		return nil
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for _, p := range paths {
		sem <- struct{}{}
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := os.Remove(p); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	return firstErr
}

// ReconcileDirs removes any immediate subdirectory of base whose name is not in keep.
// It is how an orchestrator drops the build-output trees of deleted targets (e.g. a
// removed environment). A missing base is not an error. It only ever touches dirs that
// are purely build output — never durable scratch like cache/ or corpus/.
func ReconcileDirs(base string, keep map[string]bool) error {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && !keep[e.Name()] {
			if err := os.RemoveAll(filepath.Join(base, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeEmptyDirs(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != root {
			dirs = append(dirs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Deepest first, so a dir is removed only after its (now-empty) children.
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		if entries, _ := os.ReadDir(d); len(entries) == 0 {
			_ = os.Remove(d)
		}
	}
	return nil
}
