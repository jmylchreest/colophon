package build

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strings"
	"time"

	assets "github.com/jmylchreest/indicis/embed/go"
	"github.com/jmylchreest/indicis/embed/go/engines"
	"github.com/jmylchreest/indicis/go/search"

	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

// searchUIJS is the engine-provided search-box glue (toggle, panel, keyboarding, highlighted
// results). It's emitted at the site root so ANY theme can add a search box with just the markup
// + CSS — it reads the index location from the markup's data-search-* attributes and lazy-imports
// the reader. Themes re-skin the box purely through CSS on the .search-* classes.
//
//go:embed assets/search-ui.js
var searchUIJS []byte

// searchBase is the output directory (and URL path) the static index + reader live under.
const searchBase = "_search"

// searchEnabled reports whether a site opts into visitor-facing search.
func searchEnabled(site core.Site) bool { return site.Search.Enabled() }

// writeSearchDocuments emits the static search index and the browser reader under _search/ when the
// site enables search. Index files are content-addressed, so the incremental publisher only
// uploads what changed; the reader is a fixed filename.
func writeSearchDocuments(write func(string, []byte) error, pages []page, manual []search.Doc, site core.Site, basePath, env string, log *clog.Logger) error {
	if !searchEnabled(site) {
		return nil
	}
	docs := append(pagesToSearchDocs(pages, basePath), manual...)
	manifestName := searchManifestName(site.ID, env)
	indexWriter := manifestLastWriter{write: write, manifest: manifestName}
	man, err := buildSnapshot(docs, &indexWriter, publicSearchOptions(manifestName, site.Search.FuzzyEnabled()))
	if err != nil {
		return err
	}
	modules, err := assets.FromManifests(engines.All, man)
	if err != nil {
		return err
	}
	for name, data := range modules {
		if err := write(searchBase+"/"+name, []byte(data)); err != nil {
			return err
		}
	}
	// Engine modules import reader.js themselves. Keep the public entry point
	// as a re-export so they use the same module instance as the widget.
	if err := write(searchBase+"/search.js", []byte("export * from './reader.js';\n")); err != nil {
		return err
	}
	if err := indexWriter.publishManifest(); err != nil {
		return err
	}
	log.Step("BUILD", "", "search", len(docs), "format", fmt.Sprintf("v%d", man.Version))
	return nil
}

type manifestLastWriter struct {
	write    func(string, []byte) error
	manifest string
	data     []byte
}

func (w *manifestLastWriter) Put(name string, data []byte) error {
	if name == w.manifest {
		w.data = append(w.data[:0], data...)
		return nil
	}
	return w.write(searchBase+"/"+name, data)
}

func (w *manifestLastWriter) publishManifest() error {
	if w.data == nil {
		return fmt.Errorf("search build did not emit manifest %q", w.manifest)
	}
	return w.write(searchBase+"/"+w.manifest, w.data)
}

// Keep the CLI and every published release on the same static scoring plan.
func buildSnapshot(docs []search.Doc, dst search.Writer, opts search.BuildOptions) (*search.Manifest, error) {
	collection, params := snapshotPlan(docs)
	opts.BM25 = params
	return search.BuildCompact(docs, dst, opts, collection, search.CompactOptions{})
}

// Page titles are short, while bodies often repeat important terms. The
// section plan below instead favours matches in short, specific headings.
func snapshotPlan(docs []search.Doc) (search.Collection, search.Params) {
	if !slices.ContainsFunc(docs, func(d search.Doc) bool { return strings.HasPrefix(d.ID, "manual:") }) {
		return search.Collection{
			Engines: map[string]search.Engine{
				"fields": {Type: search.Fields, Fields: []search.Field{
					{Name: "title", Weight: 2, Source: "title"},
					{Name: "body", Weight: 1, Source: "body"},
				}},
				"bm25": {Type: search.BM25},
			},
			Plans: map[string]search.Plan{"default": {Engines: []string{"fields", "bm25"}, Fusion: search.Sum, Weights: []float64{1, 1}}},
		}, search.Params{K1: 2.4, B: 0.75}
	}
	titles := make(map[string]string, len(docs))
	headings := make(map[string]string, len(docs))
	for _, doc := range docs {
		titles[doc.ID] = doc.Title
		headings[doc.ID] = ""
		if strings.HasPrefix(doc.ID, "manual:") {
			titles[doc.ID] = pageTitleFromSearchTitle(doc.Title)
			headings[doc.ID] = headingFromSearchTitle(doc.Title)
		}
	}
	// Both engines share physical projections. The full title catches queries
	// spanning the page and heading, while each part can win independently.
	fields := func(title, heading float64) search.Engine {
		return search.Engine{Type: search.Fields, Fields: []search.Field{
			{Name: "title", Weight: title, Source: "custom", Text: titles},
			{Name: "heading", Weight: heading, Source: "custom", Text: headings},
			{Name: "body", Weight: 1, Source: "body"},
			{Name: "full", Weight: 4, Source: "title"},
		}}
	}
	return search.Collection{
		Engines: map[string]search.Engine{"page": fields(5, 4), "section": fields(3, 5)},
		Plans:   map[string]search.Plan{"default": {Engines: []string{"page", "section"}, Fusion: search.RRF}},
	}, search.Params{K1: 0.4, B: 0.25}
}

func pageTitleFromSearchTitle(title string) string {
	if i := strings.LastIndex(title, " · "); i >= 0 {
		return title[:i]
	}
	return title
}

func headingFromSearchTitle(title string) string {
	if i := strings.LastIndex(title, " · "); i >= 0 {
		return title[i+len(" · "):]
	}
	return ""
}

func publicSearchOptions(manifest string, fuzzy bool) search.BuildOptions {
	return search.BuildOptions{ManifestName: manifest, Fuzzy: fuzzy, Passages: true, SkipOversizedPassages: true}
}

func standaloneSearchJS() []byte { return []byte(assets.Standalone()["search.js"]) }

// writeSearchUI publishes the discoverable descriptor and configures the visitor UI. The
// manifest name also identifies the unscoped index on pages that share the same UI module.
func writeSearchUI(write func(string, []byte) error, site core.Site, indexBase, manifestName string) error {
	if !searchEnabled(site) {
		return nil
	}
	// An explicit hosting prefix can differ from the canonical site's path. Resolve
	// the descriptor exactly as a visitor resolves the search box's manifest.
	siteURL, err := url.Parse(site.BaseURL)
	if err != nil {
		return fmt.Errorf("invalid base_url for search descriptor: %w", err)
	}
	manifest, err := siteURL.Parse(indexBase + manifestName)
	if err != nil {
		return fmt.Errorf("invalid index URL for search descriptor: %w", err)
	}
	discovery, err := json.Marshal(core.SearchSource{Name: site.SearchLabel(), URL: manifest.String(), SiteURL: site.BaseURL})
	if err != nil {
		return err
	}
	if err := write("search-index.json", discovery); err != nil {
		return err
	}
	configJSON := []byte("null")
	if len(site.Search.Sources) > 0 {
		// The reader belongs to this application. Federation never imports a script from a source's index host.
		if err := write("search-reader.js", standaloneSearchJS()); err != nil {
			return err
		}
		configJSON, err = json.Marshal(struct {
			Name     string              `json:"name"`
			Manifest string              `json:"manifest"`
			Sources  []core.SearchSource `json:"sources"`
		}{site.SearchLabel(), manifestName, site.Search.Sources})
		if err != nil {
			return err
		}
	}
	ui := fmt.Appendf(nil, "%s\nattachSearch(%s);\n", searchUIJS, configJSON)
	if err := write("search-ui.js", ui); err != nil {
		return err
	}
	return nil
}

// searchManifestName is the per-deployment manifest filename. Several builds can publish to one
// object store; only the manifest (the mutable root) is per-deployment, so their roots don't
// collide — the content-addressed shards/fragments are safely shared. The name is a short,
// deterministic hash of (siteID, env) — both, so two sites that share a bucket and happen to use
// the same env name don't collide — and of the hash, not the names themselves, which would leak
// into the bucket/URLs. The fully-default case (no site, no env) keeps the bare "manifest.json".
func searchManifestName(siteID, env string) string {
	if siteID == "" && env == "" {
		return "manifest.json"
	}
	sum := sha256.Sum256([]byte(siteID + "\x00" + env)) // NUL-separated so (a,bc) != (ab,c)
	return "manifest-" + hex.EncodeToString(sum[:4]) + ".json"
}

// searchBaseURL is where the browser reader loads the index from. When _search/ is routed to an
// object store (so the index stays off a Pages-style file budget), it's that store's absolute URL;
// otherwise it's the local base_path. Because the reader fetches the manifest/shards/fragments
// *and* imports search.js from here, a routed (cross-origin) base requires the store to allow CORS
// GET from the site's origin — unlike routed <img> tags, fetch() and import() are not CORS-exempt.
func searchBaseURL(router *core.Router, basePath string) string {
	if routed := router.AssetURL(searchBase + "/manifest.json"); routed != "" {
		return strings.TrimSuffix(routed, "manifest.json")
	}
	return basePath + searchBase + "/"
}

// searchWriter adapts the build's write closure to search.Writer, rooting every file under
// _search/.
type searchWriter struct {
	write func(string, []byte) error
}

func (w searchWriter) Put(name string, data []byte) error {
	return w.write(searchBase+"/"+name, data)
}

// pagesToSearchDocs maps built pages to engine documents. ID is the base_path-independent page
// URL (stable across hosting prefixes); the result link is base_path-prefixed and absolute.
func pagesToSearchDocs(pages []page, basePath string) []search.Doc {
	docs := make([]search.Doc, 0, len(pages))
	for _, p := range pages {
		link := "/" + strings.TrimPrefix(strings.TrimSuffix(basePath, "/")+"/"+p.URL, "/")
		var meta map[string]string
		if p.Type != "" {
			meta = map[string]string{"type": p.Type}
		}
		docs = append(docs, search.Doc{
			ID:    p.URL,
			URL:   link,
			Title: p.Title,
			Body:  htmlToText(p.HTML),
			Meta:  meta,
		})
	}
	return docs
}

// SearchIndex builds the in-memory search index for the CLI surface (colophon search). It runs
// the content pipeline but emits nothing, and ignores Site.Search — CLI search is always
// available (PLAN §8), independent of whether the public site exposes a search box.
func SearchIndex(cfg *config.Config, opts Options) (*search.Reader, error) {
	return SearchIndexForVersion(cfg, opts, "")
}

// SearchIndexForVersion restricts ranking to one manual release when version is set.
func SearchIndexForVersion(cfg *config.Config, opts Options, version string) (*search.Reader, error) {
	if len(cfg.Sites) == 0 {
		return nil, fmt.Errorf("no sites configured")
	}
	site := cfg.Sites[0]
	basePath := resolveBasePath(opts.BasePath, site.BaseURL)
	router := core.NewRouter(resolveRoutesFromConfig(site.Routing, cfg), opts.Publishers)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	docs, err := gatherDocuments(cfg, opts.Log)
	if err != nil {
		return nil, err
	}
	manuals, err := loadManual(cfg, site, basePath, "", router, manualCollectionLinks(docs, basePath, opts.IncludeDrafts, now))
	if err != nil {
		return nil, err
	}
	var current []search.Doc
	if manuals != nil {
		for _, r := range manuals.releases {
			if r.version == version {
				return newCLIIndex(r.searchDocs)
			}
		}
		current = manuals.latest().searchDocs
	}
	if version != "" {
		return nil, fmt.Errorf("unknown documentation version %q", version)
	}
	pages, _, _, err := buildPages(docs, opts.IncludeDrafts, now, basePath, site.BaseURL, site.Slides, site.Languages, defaultLang(site.Lang), router, nil, nil, false, nil, nil)
	if err != nil {
		return nil, err
	}
	return newCLIIndex(append(pagesToSearchDocs(pages, basePath), current...))
}

// CLI queries tolerate typos independently of the site's public search settings.
func newCLIIndex(docs []search.Doc) (*search.Reader, error) {
	files := snapshotFiles{}
	if _, err := buildSnapshot(docs, files, search.BuildOptions{Fuzzy: true}); err != nil {
		return nil, err
	}
	// Each invocation runs one query. Only decode the objects it needs.
	return search.OpenBudgetedSource(files.load, "manifest.json", 0)
}

type snapshotFiles map[string][]byte

func (f snapshotFiles) Put(name string, data []byte) error { f[name] = data; return nil }
func (f snapshotFiles) load(name string) ([]byte, error) {
	data, ok := f[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}
