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
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/jmylchreest/indicis/go/search"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/docref"
	"github.com/jmylchreest/colophon/internal/manual"
	"github.com/jmylchreest/colophon/internal/render"
	"github.com/jmylchreest/colophon/markdown"
)

//go:embed assets/manual.css
var manualCSS []byte

type manualCollection struct {
	router   *core.Router
	releases []manualRelease
	objects  map[string][]byte
}

type manualRelease struct {
	pinned                       bool
	importedFrom                 *manual.ImportSource
	version, branch, ref, commit string
	pages                        []manualPage
	slugs                        map[string]bool
	searchDocs                   []search.Doc
}

type manualPage struct {
	manual.Page
	route, content, bodyURL string
	sections                []manualSection
}

// The hash identifies the exact UTF-8 input for a section embedding. URLs, release labels,
// and build prefixes live in the manifest and never change the vector's input.
type manualSection struct {
	Anchor   string `json:"anchor,omitempty"`
	TextHash string `json:"text_sha256"`
	TextURL  string `json:"text_url"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func manualRoute(version, slug string) string { return path.Join("docs/v", version, slug) + "/" }

func (r manualRelease) route(slug string) string {
	if r.branch != "" {
		return path.Join("docs/branches", r.version, slug) + "/"
	}
	return manualRoute(r.version, slug)
}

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
		// A dangling symlink could start resolving when the other tree is created.
		if info, statErr := os.Lstat(existing); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", err
		}
	}
}

func loadManual(cfg *config.Config, site core.Site, base, outDir string, router *core.Router, links linkResolver) (*manualCollection, error) {
	if site.Documentation == nil {
		return nil, nil
	}
	releases, cleanup, err := manualSources(cfg, site, outDir)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	m := &manualCollection{router: router, objects: make(map[string][]byte)}
	// Sparse editions share a directory and may link to an earlier revision's filename.
	// A Git edition can only resolve files from its own committed tree.
	slugs := make(map[string]map[string]string)
	for _, r := range releases {
		if slugs[r.Root] == nil {
			slugs[r.Root] = make(map[string]string)
		}
		for _, p := range r.Pages {
			slugs[r.Root][p.File] = p.Slug
		}
	}
	expanded := make(map[string]string)
	for _, r := range releases {
		if err := m.compileRelease(r, base, slugs[r.Root], expanded, links); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func manualSources(cfg *config.Config, site core.Site, outDir string) ([]manual.Release, func(), error) {
	root, err := cfg.DocumentationRoot(site)
	if err != nil {
		return nil, nil, err
	}
	sources, err := resolveSources(cfg)
	if err != nil {
		return nil, nil, err
	}
	for _, src := range sources {
		local, ok := src.(interface{ ScanDirectories() []string })
		if !ok {
			continue
		}
		for _, dir := range local.ScanDirectories() {
			real, err := canonicalDirectory(dir)
			if err != nil {
				return nil, nil, err
			}
			if config.OverlappingDirectories(root, real) {
				return nil, nil, fmt.Errorf("documentation.directory overlaps blog source %q in %s", src.ID(), dir)
			}
		}
	}
	if outDir != "" {
		dest, err := canonicalDirectory(outDir)
		if err != nil {
			return nil, nil, err
		}
		if config.OverlappingDirectories(root, dest) {
			return nil, nil, fmt.Errorf("output directory overlaps documentation source")
		}
	}
	docs := site.Documentation
	if git := docs.Git; git != nil {
		if len(docs.Versions) != 0 {
			return nil, nil, fmt.Errorf("documentation.git and documentation.versions cannot both be set")
		}
		return manual.LoadGit(root, *git)
	}
	releases, err := manual.Load(root, docs.Versions)
	if err != nil {
		return nil, nil, fmt.Errorf("documentation: %w", err)
	}
	for i := range releases {
		releases[i].Root = root
	}
	return releases, func() {}, nil
}

func (m *manualCollection) compileRelease(r manual.Release, base string, fileSlugs, expanded map[string]string, links linkResolver) error {
	files, err := os.OpenRoot(r.Root)
	if err != nil {
		return err
	}
	defer func() { _ = files.Close() }()
	v := edition(r)
	v.slugs = make(map[string]bool)
	for _, p := range r.Pages {
		v.slugs[p.Slug] = true
	}
	if !v.slugs[""] {
		r.Pages = append([]manual.Page{{Title: "Documentation", Hash: digest(nil)}}, r.Pages...)
		v.slugs[""] = true
	}
	for _, p := range r.Pages {
		file := filepath.Join(r.Root, p.File)
		body, ok := expanded[file]
		if !ok {
			body, err = docref.Expand(r.Root, p.File, p.Body)
			if err != nil {
				return fmt.Errorf("documentation %s, %s: %w", r.Version, p.File, err)
			}
			expanded[file] = body
		}
		src := []byte(preprocessCallouts(body))
		ctx := parser.NewContext()
		ctx.Set(groupLinksKey, links)
		node := sharedMarkdown.Parser().Parse(text.NewReader(src), parser.WithContext(ctx))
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
			return fmt.Errorf("documentation %s, %s: %w", r.Version, p.File, err)
		}
		var buf bytes.Buffer
		if err := sharedMarkdown.Renderer().Render(&buf, src, node); err != nil {
			return err
		}
		page := manualPage{Page: p, route: v.route(p.Slug), content: buf.String()}
		m.indexPage(&v, &page, base)
		page.bodyURL = m.putObject(base, p.Hash+".md", []byte(p.Body))
		v.pages = append(v.pages, page)
	}
	m.releases = append(m.releases, v)
	return nil
}

// putObject records the deploy key once across editions and advertises the URL
// on the publisher that will actually receive it.
func (m *manualCollection) putObject(base, name string, data []byte) string {
	key := "docs/objects/" + name
	m.objects[key] = data
	if routed := m.router.AssetURL(key); routed != "" {
		return routed
	}
	return base + key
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
		u.Path = base + r.route(slug)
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
		target := m.putObject(base, digest(data)+ext, data)
		u.Path, u.RawPath = "", ""
		return target + u.String(), nil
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
		textURL := m.putObject(base, hash+".txt", input)
		p.sections = append(p.sections, manualSection{Anchor: anchor, TextHash: hash, TextURL: textURL})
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

func (m *manualCollection) latest() *manualRelease {
	for i := range m.releases {
		if m.releases[i].pinned {
			return &m.releases[i]
		}
	}
	for i := len(m.releases) - 1; i >= 0; i-- {
		if m.releases[i].branch == "" {
			return &m.releases[i]
		}
	}
	return &m.releases[0]
}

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
	BodyURL  string          `json:"body_url"`
	Since    string          `json:"since,omitempty"`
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
	cssVersion := digest(manualCSS)[:16]
	clientVersion := digest(docref.Script)[:16]
	editions := make([]editionInfo, 0, len(m.releases))
	versions := make([]string, 0, len(m.releases))
	for _, r := range m.releases {
		if r.branch == "" {
			versions = append(versions, r.version)
		}
		searchName := "manual-" + r.version + "-" + searchManifestName(c.site.ID, env)
		ed := r.info()
		if c.search {
			ed.SearchManifest = c.searchBase + searchName
			if _, err := publishSnapshot(r.searchDocs, searchWriter{write}, searchName, c.site.Search); err != nil {
				return err
			}
		}
		editions = append(editions, ed)
		manifest := make([]manualManifestPage, 0, len(r.pages))
		tree := manualTree(r.pages)
		for _, p := range r.pages {
			card := page{edition: r.version, ThemeHints: p.ThemeHints, Title: p.Title, Description: p.Description, URL: p.route, SEO: &markdown.SEO{Type: "TechArticle"}}
			ctx := map[string]any{
				"site_title": c.siteTitle,
				"site_nav":   c.siteNav, "groups": c.collections,
				"nav_pages": c.customPages["nav_pages"], "nav_bar": c.customPages["navbar"], "top_bar": c.customPages["topbar"], "custom_pages": c.customPages, "collections": c.collections,
				"href": c.basePath + p.route, "path": p.route,
				"base_path":             c.basePath,
				"base_url":              c.baseURL,
				"lang":                  c.lang,
				"feed_head":             c.feedHead,
				"analytics_head":        c.analyticsHead,
				"favicon":               c.favicon,
				"title":                 p.Title,
				"meta_title":            metaTitle(card),
				"description":           p.Description,
				"content":               p.content,
				"seo_head":              seoHead(c.site, card, core.Author{}),
				"permalink":             absURL(c.baseURL, p.route),
				"page_type":             "documentation",
				"search":                c.search,
				"search_base":           c.searchBase,
				"search_manifest":       searchName,
				"toc":                   tableOfContents(p.content),
				"manual_version":        r.version,
				"manual_css_version":    cssVersion,
				"manual_client_version": clientVersion,
				"manual_branch":         r.branch,
				"has_api_tester":        strings.Contains(p.content, "data-docref-try"),
				"manual_tree":           tree.html(c.basePath+r.route(""), p.Slug),
				"manual_versions":       m.versionsFor(c.basePath, p.Slug, r.version),
				"has_code":              codeBlockRE.MatchString(p.content),
				"has_mermaid":           strings.Contains(p.content, `class="mermaid"`),
				"has_math":              strings.Contains(p.content, `class="math`),
			}
			card.addThemeHints(ctx)
			out, err := eng.Render("layouts/manual.html", ctx)
			if err != nil {
				return err
			}
			if err = write(p.route+"index.html", []byte(out)); err != nil {
				return err
			}
			manifest = append(manifest, manualManifestPage{Slug: p.Slug, Title: p.Title, BodyHash: p.Hash, BodyURL: p.bodyURL, Since: p.Since, Sections: p.sections})
		}
		data, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if err = write(r.route("")+"manifest.json", data); err != nil {
			return err
		}
	}
	data, err := json.Marshal(struct {
		Versions []string      `json:"versions"`
		Latest   string        `json:"latest"`
		Editions []editionInfo `json:"editions"`
	}{versions, m.latest().version, editions})
	if err != nil {
		return err
	}
	if err = write("docs/manifest.json", data); err != nil {
		return err
	}
	dest := m.latest().route("")
	return write("docs/index.html", redirectStub(absURL(c.baseURL, dest), c.basePath+dest))
}

func (m *manualCollection) versionsFor(base, slug, current string) []map[string]any {
	versions := make([]map[string]any, 0, len(m.releases))
	add := func(r manualRelease) {
		dest := slug
		if !r.slugs[slug] {
			dest = ""
		}
		versions = append(versions, map[string]any{"label": r.version, "branch": r.branch, "url": base + r.route(dest), "current": current == r.version, "overview": dest != slug})
	}
	// Keep development branches in configured order, then show the newest release first.
	for _, r := range m.releases {
		if r.branch != "" {
			add(r)
		}
	}
	for i := len(m.releases) - 1; i >= 0; i-- {
		if m.releases[i].branch == "" {
			add(m.releases[i])
		}
	}
	return versions
}
