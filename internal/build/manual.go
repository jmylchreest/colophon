package build

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/docref"
	"github.com/jmylchreest/colophon/internal/manual"
	"github.com/jmylchreest/colophon/internal/render"
	"github.com/jmylchreest/colophon/markdown"
	"github.com/jmylchreest/colophon/search"
)

//go:embed assets/manual.css
var manualCSS []byte

type manualCollection struct {
	releases []manualRelease
	objects  map[string][]byte
}

type manualRelease struct {
	version    string
	pages      []manualPage
	slugs      map[string]bool
	searchDocs []search.Doc
}

type manualPage struct {
	manual.Page
	route, content string
	sections       []manualSection
}

// The hash identifies the exact UTF-8 input for a section embedding. URLs, release labels,
// and build prefixes live in the manifest and never change the vector's input.
type manualSection struct {
	Anchor   string `json:"anchor,omitempty"`
	TextHash string `json:"text_sha256"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func manualRoute(version, slug string) string { return path.Join("docs/v", version, slug) + "/" }

// Resolve the existing prefix before checking ancestry. A configured directory itself
// might not have been created yet, while one of its parents is a symlink.
func canonicalDirectory(directory string) (string, error) {
	dir, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	for existing := dir; ; existing = filepath.Dir(existing) {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			tail, err := filepath.Rel(existing, dir)
			if err != nil {
				return "", err
			}
			return filepath.Join(resolved, tail), nil
		}
		if !os.IsNotExist(err) || existing == filepath.Dir(existing) {
			return "", err
		}
	}
}

func loadManual(cfg *config.Config, site core.Site, base, outDir string) (*manualCollection, error) {
	if site.Documentation == nil {
		return nil, nil
	}
	root, err := cfg.DocumentationRoot(site)
	if err != nil {
		return nil, err
	}
	sources, err := resolveSources(cfg)
	if err != nil {
		return nil, err
	}
	for _, src := range sources {
		local, ok := src.(interface{ ScanDirectories() []string })
		if !ok {
			continue
		}
		for _, dir := range local.ScanDirectories() {
			real, err := canonicalDirectory(dir)
			if err != nil {
				return nil, err
			}
			if config.OverlappingDirectories(root, real) {
				return nil, fmt.Errorf("documentation.directory overlaps blog source %q in %s", src.ID(), dir)
			}
		}
	}
	if outDir != "" {
		dest, err := canonicalDirectory(outDir)
		if err != nil {
			return nil, err
		}
		if config.OverlappingDirectories(root, dest) {
			return nil, fmt.Errorf("output directory overlaps documentation source")
		}
	}
	releases, err := manual.Load(root, site.Documentation.Versions)
	if err != nil {
		return nil, fmt.Errorf("documentation: %w", err)
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("documentation requires at least one release")
	}
	files, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = files.Close() }()
	m := &manualCollection{objects: make(map[string][]byte)}
	fileSlugs := make(map[string]string)
	for _, r := range releases {
		for _, p := range r.Pages {
			fileSlugs[p.File] = p.Slug
		}
	}
	// Expand a shared revision once. Dependency bytes are re-read on each build.
	expanded := make(map[string]string)
	for _, r := range releases {
		v := manualRelease{version: r.Version, slugs: make(map[string]bool)}
		for _, p := range r.Pages {
			v.slugs[p.Slug] = true
		}
		if !v.slugs[""] {
			r.Pages = append([]manual.Page{{Title: "Documentation", Hash: digest(nil)}}, r.Pages...)
			v.slugs[""] = true
		}
		for _, p := range r.Pages {
			body, ok := expanded[p.File]
			if !ok {
				body, err = docref.Expand(root, p.File, p.Body)
				if err != nil {
					return nil, fmt.Errorf("documentation %s, %s: %w", r.Version, p.File, err)
				}
				expanded[p.File] = body
			}
			src := []byte(preprocessCallouts(body))
			node := sharedMarkdown.Parser().Parse(text.NewReader(src))
			// The template supplies the page title. A leading Markdown H1 serves the same role.
			if h, ok := node.FirstChild().(*ast.Heading); ok && h.Level == 1 {
				node.RemoveChild(node, h)
			}
			err = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
				if !entering {
					return ast.WalkContinue, nil
				}
				var dest *[]byte
				switch a := n.(type) {
				case *ast.Link:
					dest = &a.Destination
				case *ast.Image:
					dest = &a.Destination
				default:
					return ast.WalkContinue, nil
				}
				target, e := m.resolveLink(files, base, v, fileSlugs, p.File, string(*dest))
				if e != nil {
					return ast.WalkStop, e
				}
				*dest = []byte(target)
				return ast.WalkContinue, nil
			})
			if err != nil {
				return nil, fmt.Errorf("documentation %s, %s: %w", r.Version, p.File, err)
			}
			var buf bytes.Buffer
			if err := sharedMarkdown.Renderer().Render(&buf, src, node); err != nil {
				return nil, err
			}
			page := manualPage{Page: p, route: manualRoute(r.Version, p.Slug), content: buf.String()}
			m.indexPage(&v, &page, base)
			m.objects["docs/objects/"+p.Hash+".md"] = []byte(p.Body)
			v.pages = append(v.pages, page)
		}
		m.releases = append(m.releases, v)
	}
	return m, nil
}

func (m *manualCollection) resolveLink(root *os.Root, base string, r manualRelease, slugs map[string]string, file, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.IsAbs() || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return raw, nil
	}
	rel := path.Join(path.Dir(file), u.Path)
	ext := strings.ToLower(path.Ext(rel))
	if ext == ".md" {
		slug, ok := slugs[rel]
		if !ok || !r.slugs[slug] {
			return "", fmt.Errorf("documentation link %q is unavailable in %s", raw, r.version)
		}
		u.Path = base + manualRoute(r.version, slug)
	} else if isManualAsset(ext) {
		if !filepath.IsLocal(rel) || strings.Contains(rel, "\\") {
			return "", fmt.Errorf("asset %q leaves the manual", raw)
		}
		var prefix string
		for _, part := range strings.Split(rel, "/") {
			prefix = path.Join(prefix, part)
			info, err := root.Lstat(prefix)
			if err != nil {
				return "", err
			}
			if info.Mode()&os.ModeSymlink != 0 || (prefix == rel && !info.Mode().IsRegular()) {
				return "", fmt.Errorf("invalid documentation asset %q", raw)
			}
			if strings.HasPrefix(part, ".") {
				return "", fmt.Errorf("hidden asset %q", raw)
			}
		}
		f, err := root.Open(rel)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		stat, err := f.Stat()
		if err != nil {
			return "", err
		}
		if !stat.Mode().IsRegular() || stat.Size() > 32<<20 {
			return "", fmt.Errorf("asset %q must be a regular file up to 32 MiB", raw)
		}
		data, err := io.ReadAll(io.LimitReader(f, (32<<20)+1))
		if err != nil {
			return "", err
		}
		if len(data) > 32<<20 {
			return "", fmt.Errorf("asset %q exceeds 32 MiB", raw)
		}
		key := "docs/objects/" + digest(data) + ext
		m.objects[key] = data
		u.Path = base + key
	} else {
		return raw, nil
	}
	u.RawPath = ""
	return u.String(), nil
}

func isManualAsset(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".avif", ".gif", ".pdf":
		return true
	}
	return false
}

func (m *manualCollection) indexPage(r *manualRelease, p *manualPage, base string) {
	add := func(anchor, title, article string) {
		body := htmlToText(article)
		id := "manual:" + p.Slug
		link := base + p.route
		if anchor != "" {
			id += "#" + anchor
			link += "#" + url.PathEscape(anchor)
		}
		input := []byte(title + "\n" + body)
		hash := digest(input)
		m.objects["docs/objects/"+hash+".txt"] = input
		p.sections = append(p.sections, manualSection{Anchor: anchor, TextHash: hash})
		r.searchDocs = append(r.searchDocs, search.Doc{ID: id, URL: link, Title: title, Body: body, Meta: map[string]string{"type": "documentation", "version": r.version}})
	}
	matches := hHeadingRE.FindAllStringSubmatchIndex(p.content, -1)
	intro := len(p.content)
	if len(matches) > 0 {
		intro = matches[0][0]
	}
	add("", p.Title, html.EscapeString(p.Description)+" "+p.content[:intro])
	for i, h := range matches {
		end := len(p.content)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		add(html.UnescapeString(p.content[h[4]:h[5]]), p.Title+" · "+htmlToText(p.content[h[6]:h[7]]), p.content[h[1]:end])
	}
}

func (m *manualCollection) latest() *manualRelease { return &m.releases[len(m.releases)-1] }
func (m *manualCollection) sitePages() []page {
	var pages []page
	for _, r := range m.releases {
		for _, p := range r.pages {
			pages = append(pages, page{URL: p.route, Static: true})
		}
	}
	return pages
}

type manualManifestPage struct {
	Slug     string          `json:"slug"`
	Title    string          `json:"title"`
	BodyHash string          `json:"body_sha256"`
	Sections []manualSection `json:"sections"`
}

func (m *manualCollection) emit(write func(string, []byte) error, eng render.Engine, c listingChrome, env string) error {
	// Each immutable object has one path across all releases. The ordinary build sweep
	// collects objects only once no currently published release references them.
	for name, data := range m.objects {
		if err := write(name, data); err != nil {
			return err
		}
	}
	if err := write("docs/manual.css", manualCSS); err != nil {
		return err
	}
	if err := write("docs/client.js", docref.Script); err != nil {
		return err
	}
	versions := make([]string, 0, len(m.releases))
	for _, r := range m.releases {
		versions = append(versions, r.version)
		searchName := "manual-" + r.version + "-" + searchManifestName(c.site.ID, env)
		if c.search {
			if _, err := search.Build(r.searchDocs, searchWriter{write}, search.BuildOptions{ManifestName: searchName, Fuzzy: c.site.Search.FuzzyEnabled()}); err != nil {
				return err
			}
		}
		manifest := make([]manualManifestPage, 0, len(r.pages))
		tree := manualTree(r.pages)
		for _, p := range r.pages {
			card := page{Title: p.Title, Description: p.Description, URL: p.route, SEO: &markdown.SEO{Type: "TechArticle"}}
			ctx := map[string]any{
				"site_title":      c.siteTitle,
				"nav_pages":       c.navPages,
				"base_path":       c.basePath,
				"base_url":        c.baseURL,
				"lang":            c.lang,
				"feed_head":       c.feedHead,
				"analytics_head":  c.analyticsHead,
				"favicon":         c.favicon,
				"title":           p.Title,
				"meta_title":      p.Title + " · " + r.version,
				"description":     p.Description,
				"content":         p.content,
				"seo_head":        seoHead(c.site, card, core.Author{}),
				"permalink":       absURL(c.baseURL, p.route),
				"page_type":       "documentation",
				"search":          c.search,
				"search_base":     c.searchBase,
				"search_manifest": searchName,
				"toc":             tableOfContents(p.content),
				"manual_version":  r.version,
				"manual_tree":     tree.html(c.basePath+manualRoute(r.version, ""), p.Slug),
				"manual_versions": m.versionsFor(c.basePath, p.Slug, r.version),
				"has_code":        codeBlockRE.MatchString(p.content),
				"has_mermaid":     strings.Contains(p.content, `class="mermaid"`),
				"has_math":        strings.Contains(p.content, `class="math`),
			}
			out, err := eng.Render("layouts/manual.html", ctx)
			if err != nil {
				return err
			}
			if err = write(p.route+"index.html", []byte(out)); err != nil {
				return err
			}
			manifest = append(manifest, manualManifestPage{p.Slug, p.Title, p.Hash, p.sections})
		}
		data, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if err = write(manualRoute(r.version, "")+"manifest.json", data); err != nil {
			return err
		}
	}
	data, err := json.Marshal(struct {
		Versions []string `json:"versions"`
		Latest   string   `json:"latest"`
	}{versions, m.latest().version})
	if err != nil {
		return err
	}
	if err = write("docs/manifest.json", data); err != nil {
		return err
	}
	dest := manualRoute(m.latest().version, "")
	return write("docs/index.html", redirectStub(absURL(c.baseURL, dest), c.basePath+dest))
}

func (m *manualCollection) versionsFor(base, slug, current string) []map[string]any {
	var versions []map[string]any
	for i := len(m.releases) - 1; i >= 0; i-- {
		r := m.releases[i]
		dest := slug
		if !r.slugs[slug] {
			dest = ""
		}
		versions = append(versions, map[string]any{"label": r.version, "url": base + manualRoute(r.version, dest), "current": current == r.version, "overview": dest != slug})
	}
	return versions
}
