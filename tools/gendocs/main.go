// Command gendocs regenerates the docs.colophon.blog content tree (site/content/)
// from the repository's hand-written guides in docs/ and the colophon CLI's own --help
// output. Run it from the repo root:
//
//	go run ./tools/gendocs [-bin <colophon>] [-site docs] [-colophon ../colophon]
//
// The content/ tree is deleted and rewritten wholesale on every run; everything
// hand-written in the docs site (colophon.yaml, README.md, themes/) lives outside it, so
// regeneration is always safe. Output is deterministic — stable ordering, no timestamps —
// so a regen with no upstream change is a no-op in git.
//
// Ordering: the docs index is a colophon post list, which sorts by date (newest first).
// Every guide page therefore carries a synthetic, monotonically **decreasing** date
// (starting at 2001-12-31, one day per page) so the index reads in the deliberate
// section order below — Start here, Guides, CLI, Reference, Internals — not in any
// real chronology. The site's theme override hides the dates and shows the section
// instead (see site/themes/docs/).
package main

import (
	"bytes"
	"cmp"
	"flag"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/jmylchreest/colophon/markdown"
)

const repoURL = "https://github.com/jmylchreest/colophon"

// Section display names. They double as the page's tag, so /tags/<section>/ becomes a
// per-section listing and the index override can show the section in place of the date.
const (
	secStart     = "Start here"
	secGuides    = "Guides"
	secCLI       = "CLI"
	secReference = "Reference"
	secInternals = "Internals"
)

// guide maps one hand-written file under docs/ to its place in the generated site.
// out is relative to content/; a "<dir>/index.md" collapses to the /<dir>/ URL.
type guide struct {
	src     string // path under docs/
	out     string // path under content/
	section string
}

// guides is the deliberate reading order. New files under docs/ that aren't listed here
// are reported at the end of a run so they get placed on purpose, not by accident.
var guides = []guide{
	{"quickstart.md", "start/quickstart.md", secStart},
	{"automation.md", "start/automation.md", secStart},
	{"README.md", "start/index.md", secStart},
	{"writing.md", "guides/writing.md", secGuides},
	{"content.md", "start/content.md", secStart},
	{"build.md", "guides/build.md", secGuides},
	{"publishing.md", "start/publishing.md", secStart},
	{"providers/index.md", "providers/index.md", secGuides},
	{"providers/local.md", "providers/local.md", secGuides},
	{"providers/cloudflare-pages.md", "providers/cloudflare-pages.md", secGuides},
	{"providers/github-pages.md", "providers/github-pages.md", secGuides},
	{"providers/git.md", "providers/git.md", secGuides},
	{"providers/command.md", "providers/command.md", secGuides},
	{"providers/cloudflare-r2.md", "providers/cloudflare-r2.md", secGuides},
	{"providers/s3.md", "providers/s3.md", secGuides},
	{"providers/tigris.md", "providers/tigris.md", secGuides},
	{"themes.md", "start/themes.md", secStart},

	{"groups.md", "guides/groups.md", secGuides},
	{"manual-authoring.md", "guides/manual-authoring.md", secGuides},
	{"manual-references.md", "guides/manual-references.md", secGuides},
	{"seo.md", "guides/seo.md", secGuides},
	{"image-generation.md", "guides/image-generation.md", secGuides},
	{"text-to-speech.md", "guides/text-to-speech.md", secGuides},
	{"site-search.md", "guides/site-search.md", secGuides},
	{"personas.md", "guides/personas.md", secGuides},
	{"syndication.md", "guides/syndication.md", secGuides},
	{"analytics.md", "guides/analytics.md", secGuides},
	{"skills.md", "guides/skills.md", secGuides},
	{"howto/README.md", "guides/howto.md", secGuides},
	{"howto/bridgy-fed.md", "guides/bridgy-fed.md", secGuides},
	{"howto/webmentions.md", "guides/webmentions.md", secGuides},
	{"howto/syndicate-command.md", "guides/syndicate-command.md", secGuides},
	{"howto/syndicate-mastodon.md", "guides/syndicate-mastodon.md", secGuides},
	{"howto/syndicate-bluesky.md", "guides/syndicate-bluesky.md", secGuides},

	{"design/federation.md", "internals/federation.md", secInternals},
	{"design/obsidian.md", "internals/obsidian.md", secInternals},
	{"design/search.md", "internals/search.md", secInternals},
	{"design/webmention.md", "internals/webmention.md", secInternals},
}

// skipped are docs/ files knowingly excluded (internal roadmap, or embedded elsewhere).
var skipped = map[string]bool{
	"design/attachment-source-downloads.md": true, // Implementation notes for the attachment guide.
	"design/little-internet.md":             true, // Theme maintenance notes.
	"design/agent-skills.md":                true, // Historical proposal. The current guide lives in skills.md.
	"PLAN.md":                               true, // internal roadmap
	"colophon.reference.yaml":               true, // embedded by the reference/config page
}

// page is one generated content file, ready to write.
func sidebarEntry(pos int, section, label string) string {
	return fmt.Sprintf("group: sidebar\nposition: %d\ntheme:\n  hints:\n    section: %s\n    label: %s\n", pos, yamlString(section), yamlString(label))
}

func commandNav(cmd string) string {
	if cmd == "" {
		return sidebarEntry(500, "CLI commands", "Command reference")
	}
	return sidebarEntry(510, "CLI commands", "colophon "+cmd)
}

type page struct {
	metadata string

	out         string // path under content/
	section     string // tag + index label; empty for nav pages
	title       string
	desc        string
	body        string
	command     string // CLI help invocation for generated command pages
	src         string // docs path or a description of the release history
	releaseDate string
	position    int
	navPage     bool // type: page (nav menu) instead of type: doc (listed)
}

// docsDir is the hand-written docs tree inside a colophon checkout (-colophon flag).
var docsDir string

func main() {
	bin := flag.String("bin", "", "colophon binary to interrogate (default: ./colophon, then $PATH)")
	site := flag.String("site", "site", "docs site project directory")
	colo := flag.String("colophon", ".", "path to a colophon repo checkout (source of docs/)")
	notes := flag.String("release-notes", "", "print Markdown for a stable release tag and exit")
	flag.Parse()

	docsDir = filepath.Join(*colo, "docs")
	var err error
	if *notes != "" {
		err = printReleaseNotes(*notes)
	} else {
		err = run(*bin, *site)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gendocs:", err)
		os.Exit(1)
	}
}

func run(bin, site string) error {
	if _, err := os.Stat("go.mod"); err != nil {
		return fmt.Errorf("run from the repo root (go.mod not found): %w", err)
	}
	if _, err := os.Stat(docsDir); err != nil {
		return fmt.Errorf("colophon docs tree not found (pass -colophon <checkout>): %w", err)
	}
	colophon, err := resolveBinary(bin)
	if err != nil {
		return err
	}

	var pages []page
	pages = append(pages, aboutPage())

	links := linkTargets()
	for _, g := range guides {
		p, err := guidePage(g, links)
		if err != nil {
			return err
		}
		if g.src == "writing.md" {
			if strings.Count(p.body, "<!-- example:first-leaves -->") != 1 {
				return fmt.Errorf("expected one first-leaves example in %s", g.src)
			}
			example, err := draftExample(colophon)
			if err != nil {
				return fmt.Errorf("generate writing example: %w", err)
			}
			p.body = strings.Replace(p.body, "<!-- example:first-leaves -->", example, 1)
		}
		// Everything after the Guides block sits below the CLI/Reference sections, so
		// collect internals separately and append them last.
		if g.section == secInternals {
			continue
		}
		pages = append(pages, p)
	}

	cliPages, err := cliReference(colophon)
	if err != nil {
		return err
	}
	pages = append(pages, cliPages...)

	refCfg, err := configReferencePage()
	if err != nil {
		return err
	}
	pages = append(pages, refCfg, compatibilityPage())
	history, err := releases(docsDir)
	if err != nil {
		return err
	}
	pages = append(pages, changelogPage(history, links))

	pages = append(pages, internalsIndexPage())
	for _, g := range guides {
		if g.section != secInternals {
			continue
		}
		p, err := guidePage(g, links)
		if err != nil {
			return err
		}
		pages = append(pages, p)
	}

	// Append releases after the guides to preserve their synthetic dates.
	for i, r := range history {
		pages = append(pages, releasePage(r, -i, links))
	}
	contentDir := filepath.Join(site, "content")
	if err := os.RemoveAll(contentDir); err != nil {
		return err
	}
	// Synthetic dates: position i gets 2001-12-31 minus i days, so the date-desc index
	// renders pages in exactly the order assembled above.
	epoch := time.Date(2001, 12, 31, 0, 0, 0, 0, time.UTC)
	for i, p := range pages {
		date := ""
		if !p.navPage {
			date = epoch.AddDate(0, 0, -i).Format("2006-01-02")
		}
		full := filepath.Join(contentDir, filepath.FromSlash(p.out))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(render(p, date)), 0o644); err != nil {
			return err
		}
	}
	// Keep relative image links working when guides move from docs/ to guides/.
	images := filepath.Join("assets", "examples", "first-leaves", "images")
	if err := os.CopyFS(filepath.Join(contentDir, "guides", images), os.DirFS(filepath.Join(docsDir, images))); err != nil {
		return err
	}
	if err := os.CopyFS(filepath.Join(contentDir, "guides", "assets", "kettle"), os.DirFS(filepath.Join(docsDir, "assets", "kettle"))); err != nil {
		return err
	}
	// The writing tutorial deliberately uses the shorter path in the reader's project.
	hero, err := os.ReadFile(filepath.Join(docsDir, images, "hero.webp"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contentDir, "guides", "assets", "first-leaves.webp"), hero, 0644); err != nil {
		return err
	}
	// Publish the same showcase content and media used by local theme previews.
	showcase := filepath.Join(filepath.Dir(docsDir), "internal", "showcase")
	raw, err := os.ReadFile(filepath.Join(showcase, "showcase.md"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contentDir, "showcase.md"), raw, 0644); err != nil {
		return err
	}
	if err := os.CopyFS(filepath.Join(contentDir, "assets"), os.DirFS(filepath.Join(showcase, "assets"))); err != nil {
		return err
	}
	fmt.Printf("gendocs: wrote %d pages under %s\n", len(pages)+1, contentDir)

	warnUnmapped()
	return nil
}

// resolveBinary picks the colophon binary: an explicit -bin, else ./colophon (a `just
// build` artifact), else whatever is on PATH.
func resolveBinary(bin string) (string, error) {
	if bin != "" {
		return bin, nil
	}
	if fi, err := os.Stat("colophon"); err == nil && !fi.IsDir() {
		return "./colophon", nil
	}
	p, err := exec.LookPath("colophon")
	if err != nil {
		return "", fmt.Errorf("no colophon binary found (build one with `just build` or pass -bin): %w", err)
	}
	return p, nil
}

// warnUnmapped lists docs/ files that are neither mapped nor knowingly skipped, so a new
// guide shows up loudly until it's placed in the ordering above.
func warnUnmapped() {
	known := map[string]bool{}
	for _, g := range guides {
		known[g.src] = true
	}
	var stray []string
	_ = filepath.WalkDir(docsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(filepath.ToSlash(p), filepath.ToSlash(docsDir)+"/")
		if !strings.HasPrefix(rel, "assets/") && !known[rel] && !skipped[rel] {
			stray = append(stray, rel)
		}
		return nil
	})
	sort.Strings(stray)
	for _, s := range stray {
		fmt.Printf("gendocs: WARNING: docs/%s is not mapped in tools/gendocs — add it to the ordering (or skip it explicitly)\n", s)
	}
}

// render assembles the final file: frontmatter, provenance comment, body.
func render(p page, date string) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", yamlString(p.title))
	if p.desc != "" {
		fmt.Fprintf(&b, "description: %s\n", yamlString(p.desc))
	}
	if p.releaseDate != "" {
		fmt.Fprintf(&b, "type: changelog\ndate: %s\nposition: %d\n", p.releaseDate, p.position)
	} else if p.navPage {
		b.WriteString("type: page\n")
	} else {
		b.WriteString("type: doc\nseo:\n  type: TechArticle\n  omit_dates: true\n")
		b.WriteString(p.metadata)
		fmt.Fprintf(&b, "tags: [%s]\n", yamlString(p.section))
		// Synthetic: encodes index order (the list sorts date-desc), not a publication date.
		fmt.Fprintf(&b, "date: %s\n", date)
	}
	// Release pages name a Git tag or history rather than a source file.
	if label := cmp.Or(p.src, p.command); label != "" {
		fmt.Fprintf(&b, "source_credit:\n  label: %s\n", yamlString(label))
		if strings.HasPrefix(p.src, "docs/") {
			fmt.Fprintf(&b, "  url: %s\n", yamlString(repoURL+"/blob/main/"+p.src))
		}
	}
	b.WriteString("---\n")
	src := "the colophon CLI"
	if p.src != "" {
		src = p.src
	}
	fmt.Fprintf(&b, "<!-- Generated by tools/gendocs from %s. Edit the source file. -->\n\n", src)
	b.WriteString(strings.TrimRight(p.body, "\n"))
	b.WriteString("\n")
	return b.String()
}

func yamlString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + strings.Join(strings.Fields(s), " ") + `"`
}

// ---------------------------------------------------------------------------
// Guides: copy docs/*.md, lift the H1 into frontmatter, rewrite links.
// ---------------------------------------------------------------------------

func guidePage(g guide, links map[string]string) (page, error) {
	src := filepath.Join(docsDir, filepath.FromSlash(g.src))
	raw, err := os.ReadFile(src)
	if err != nil {
		return page{}, err
	}
	fm, article, err := markdown.ParseFrontmatter(raw)
	if err != nil {
		return page{}, err
	}
	metadata, err := yaml.Marshal(struct {
		Group    string                `yaml:"group,omitempty"`
		Position *int                  `yaml:"position,omitempty"`
		Theme    markdown.ThemeOptions `yaml:"theme,omitempty"`
	}{Group: fm.Group, Position: fm.Position, Theme: fm.Theme})
	if err != nil {
		return page{}, err
	}
	if fm.Group == "" && fm.Position == nil && len(fm.Theme.Hints) == 0 {
		metadata = nil
	}
	title, body := splitTitle(string(article))
	if title == "" {
		title = strings.TrimSuffix(path.Base(g.src), ".md")
	}
	body, err = expandReference(g.src, body)
	if err != nil {
		return page{}, fmt.Errorf("%s: %w", g.src, err)
	}
	body = rewriteBody(body, path.Dir(g.src), links)
	if g.section == secInternals {
		body = "> [!note] Internal design note\n" +
			"> This document describes the design. Check the guides for behaviour in the current release.\n\n" + body
	}
	return page{
		out: g.out, metadata: string(metadata),
		section: g.section,
		title:   title,
		desc:    firstParagraph(body),
		body:    body,
		src:     "docs/" + g.src,
	}, nil
}

// splitTitle takes the leading "# Title" as the page title and strips it from the body,
// so the theme's own <h1> doesn't double it.
func splitTitle(s string) (title, body string) {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "# ") {
			return strings.TrimSpace(t[2:]), strings.Join(lines[i+1:], "\n")
		}
		break
	}
	return "", s
}

// firstParagraph extracts a plain-text description from the first prose paragraph,
// truncated at a word boundary.
func firstParagraph(body string) string {
	var para []string
	for _, l := range strings.Split(body, "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if len(para) == 0 {
			switch t[0] {
			case '#', '>', '|', '-', '*', '!', '`', '<':
				continue // headings, quotes, tables, lists, embeds, fences, comments
			}
		}
		para = append(para, t)
	}
	text := plainText(strings.Join(para, " "))
	return truncate(text, 180)
}

var (
	mdLinkRE  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	wikiRefRE = regexp.MustCompile(`\[\[([^\]|]*)(?:\|([^\]]*))?\]\]`)
)

// plainText strips the markdown inline syntax that would look wrong in a meta description.
func plainText(s string) string {
	s = wikiRefRE.ReplaceAllString(s, "$1")
	s = mdLinkRE.ReplaceAllString(s, "$1")
	for _, m := range []string{"**", "*", "`", "_"} {
		s = strings.ReplaceAll(s, m, "")
	}
	return strings.Join(strings.Fields(s), " ")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := strings.LastIndexByte(s[:n], ' ')
	if cut <= 0 {
		cut = n
	}
	return s[:cut] + "…"
}

// linkTargets maps a docs/-relative link target (lower-cased, cleaned) to the generated
// page's slug, for rewriting inter-doc links into colophon [[wikilinks]], which the
// build resolves with the correct base path everywhere (serve, subpath hosting, prod).
func linkTargets() map[string]string {
	m := map[string]string{
		"colophon.reference.yaml": "reference/config",
		"howto":                   "guides/howto",
		"design":                  "internals",
	}
	for _, g := range guides {
		slug := strings.TrimSuffix(g.out, ".md")
		slug = strings.TrimSuffix(slug, "/index")
		m[strings.ToLower(g.src)] = slug
	}
	return m
}

// rewriteBody rewrites a guide body for the docs site, fence- and code-span-aware:
//   - inter-doc links ([x](themes.md#anchor)) become [[wikilinks]];
//   - links into the repo tree (../internal/…) become GitHub URLs;
//   - literal wikilink syntax inside code (`[[note]]`, JSON [[7,3]]) is converted to raw
//     HTML with the brackets entity-escaped, because the build's wikilink pass would
//     otherwise rewrite it even inside code and mangle the example.
func rewriteBody(body, srcDir string, links map[string]string) string {
	var out []string
	var fence []string
	fenceMark := ""
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if fenceMark == "" {
			if m := fenceOpen(t); m != "" {
				fenceMark = m
				fence = []string{line}
				continue
			}
			out = append(out, line)
			continue
		}
		fence = append(fence, line)
		if strings.HasPrefix(t, fenceMark) && t == strings.Repeat(string(fenceMark[0]), len(t)) {
			out = append(out, protectFence(fence)...)
			fence, fenceMark = nil, ""
		}
	}
	out = append(out, fence...) // unterminated fence: pass through
	return rewriteProse(strings.Join(out, "\n"), srcDir, links)
}

func fenceOpen(t string) string {
	for _, c := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, c) {
			return c
		}
	}
	return ""
}

// bareWikiRE matches non-embed wikilink syntax (the build leaves ![[embeds]] in code alone,
// but rewrites bare [[links]] anywhere in the body — including code).
var bareWikiRE = regexp.MustCompile(`(^|[^!\\])\[\[[^\]\n]+\]\]`)

// protectFence returns the fence unchanged unless it contains bare wikilink syntax, in
// which case it becomes an entity-escaped raw HTML <pre><code> block the build can't touch.
func protectFence(fence []string) []string {
	inner := strings.Join(fence[1:len(fence)-1], "\n")
	if !bareWikiRE.MatchString(inner) {
		return fence
	}
	lang := strings.TrimLeft(strings.TrimSpace(fence[0]), "`~")
	class := ""
	if lang != "" {
		class = ` class="language-` + lang + `"`
	}
	return []string{"<pre><code" + class + ">" + escapeWiki(inner) + "\n</code></pre>"}
}

// escapeWiki HTML-escapes text and breaks the [[ token so the wikilink pass can't match,
// while the browser still renders a literal "[[".
func escapeWiki(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "[[", "&#91;[")
}

var (
	codeSpanRE = regexp.MustCompile("`[^`\n]+`")
	linkRE     = regexp.MustCompile(`(?s)(!?)\[([^\]]*)\]\(([^)\s]+)\)`)
)

// rewriteProse rewrites links in non-fence text. Inline code spans are shelved behind
// placeholders first (protecting literal `[x](y)` and `[[x]]` examples), then markdown
// links are resolved against the docs tree.
func rewriteProse(body, srcDir string, links map[string]string) string {
	var spans []string
	body = codeSpanRE.ReplaceAllStringFunc(body, func(m string) string {
		if bareWikiRE.MatchString(m) {
			m = "<code>" + escapeWiki(m[1:len(m)-1]) + "</code>"
		}
		spans = append(spans, m)
		return fmt.Sprintf("\x00%d\x00", len(spans)-1)
	})

	body = linkRE.ReplaceAllStringFunc(body, func(m string) string {
		sub := linkRE.FindStringSubmatch(m)
		bang, text, target := sub[1], sub[2], sub[3]
		if bang == "!" {
			return m // media embeds: never inter-doc links
		}
		return rewriteLink(text, target, srcDir, links, m)
	})

	for i, s := range spans {
		body = strings.Replace(body, fmt.Sprintf("\x00%d\x00", i), s, 1)
	}
	return body
}

func rewriteLink(text, target, srcDir string, links map[string]string, orig string) string {
	for _, p := range []string{"http://", "https://", "mailto:", "#", "<"} {
		if strings.HasPrefix(target, p) {
			return orig
		}
	}
	frag := ""
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target, frag = target[:i], target[i:]
	}
	isDir := strings.HasSuffix(target, "/")
	rel := path.Clean(path.Join(srcDir, target))

	if strings.HasPrefix(rel, "assets/") {
		return orig
	}
	if slug, ok := links[strings.ToLower(rel)]; ok {
		alias := strings.Join(strings.Fields(text), " ")
		if alias == "" {
			alias = slug
		}
		return "[[" + slug + frag + "|" + alias + "]]"
	}

	// A path that resolves inside the repo links to GitHub (docs/foo → docs prefix kept;
	// ../internal/foo → internal/foo).
	repoRel := path.Clean(path.Join("docs", srcDir, target))
	if strings.HasPrefix(repoRel, "..") {
		return orig
	}
	if _, err := os.Stat(filepath.FromSlash(repoRel)); err != nil {
		return orig // an illustrative path (demo.mp4, relative.png) — leave as written
	}
	kind := "blob"
	if isDir {
		kind = "tree"
	}
	return "[" + text + "](" + repoURL + "/" + kind + "/main/" + repoRel + frag + ")"
}

// ---------------------------------------------------------------------------
// CLI reference: discovered from the binary's own --help output.
// ---------------------------------------------------------------------------

type cliCmd struct {
	path []string // e.g. ["new", "post"]
	desc string
}

func cliReference(bin string) ([]page, error) {
	rootHelp, err := runHelp(bin)
	if err != nil {
		return nil, err
	}
	cmds := parseCommands(rootHelp)
	if len(cmds) == 0 {
		return nil, fmt.Errorf("parsed no commands from %s --help", bin)
	}

	// Group subcommands under their top-level command, preserving help order.
	var order []string
	groups := map[string][]cliCmd{}
	for _, c := range cmds {
		top := c.path[0]
		if _, seen := groups[top]; !seen {
			order = append(order, top)
		}
		groups[top] = append(groups[top], c)
	}

	pages := []page{{
		out: "cli/index.md", metadata: commandNav(""),
		section: secCLI,
		title:   "CLI reference",
		desc:    "Every colophon command, generated from the binary's --help output.",
		body:    cliIndexBody(rootHelp, order, groups),
	}}

	for _, top := range order {
		p, err := cliCommandPage(bin, top, groups[top])
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	return pages, nil
}

func runHelp(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, append(args, "--help")...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s --help: %w\n%s", bin, strings.Join(args, " "), err, errb.String())
	}
	return strings.TrimRight(out.String(), "\n") + "\n", nil
}

// parseCommands reads the "Commands:" section of kong's help: a signature line at 2-space
// indent ("new post <title> [flags]"), its description at 4-space indent below.
func parseCommands(help string) []cliCmd {
	var cmds []cliCmd
	in := false
	for _, line := range strings.Split(help, "\n") {
		if strings.HasPrefix(line, "Commands:") {
			in = true
			continue
		}
		if !in || strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "  ") {
			break // "Run "colophon <command> --help" …" trailer
		}
		if strings.HasPrefix(line, "    ") {
			if len(cmds) > 0 {
				d := &cmds[len(cmds)-1].desc
				if *d != "" {
					*d += " "
				}
				*d += strings.TrimSpace(line)
			}
			continue
		}
		if p := commandPath(line); len(p) > 0 {
			cmds = append(cmds, cliCmd{path: p})
		}
	}
	return cmds
}

// commandPath extracts the command tokens from a signature line, skipping "(alias)"
// groups and stopping at the first argument/flag placeholder.
func commandPath(line string) []string {
	var out []string
	for _, f := range strings.Fields(line) {
		switch f[0] {
		case '(':
			continue
		case '<', '[', '-':
			return out
		}
		out = append(out, f)
	}
	return out
}

// helpDescription returns the description paragraph of a help screen (the block between
// the "Usage:" header and the next blank line).
func helpDescription(help string) string {
	blocks := strings.Split(help, "\n\n")
	if len(blocks) < 2 {
		return ""
	}
	return strings.Join(strings.Fields(blocks[1]), " ")
}

func cliIndexBody(rootHelp string, order []string, groups map[string][]cliCmd) string {
	var b strings.Builder
	b.WriteString("Choose a command to see its arguments, flags and defaults. Run `colophon --help` to check the commands in your installed version.\n\n| Command | Purpose |\n| --- | --- |\n")
	for _, top := range order {
		g := groups[top]
		desc := g[0].desc
		if len(g) > 1 || len(g[0].path) > 1 {
			// A command group: summarise as "post, page" style subcommand list.
			var subs []string
			for _, c := range g {
				subs = append(subs, strings.Join(c.path[1:], " "))
			}
			desc = g[0].desc + " (subcommands: " + strings.Join(subs, ", ") + ")"
		}
		fmt.Fprintf(&b, "| [[cli/%s|colophon %s]] | %s |\n", top, top, strings.ReplaceAll(desc, "|", "\\|"))
	}
	b.WriteString("\n## colophon --help\n\n```text\n" + rootHelp + "```\n")
	return b.String()
}

func cliCommandPage(bin, top string, cmds []cliCmd) (page, error) {
	parentHelp, err := runHelp(bin, top)
	if err != nil {
		return page{}, err
	}
	desc := helpDescription(parentHelp)

	var b strings.Builder
	if desc != "" {
		b.WriteString(desc + "\n\n")
	}
	fmt.Fprintf(&b, "```text\n%s```\n", parentHelp)
	for _, c := range cmds {
		if len(c.path) < 2 {
			continue
		}
		sub, err := runHelp(bin, c.path...)
		if err != nil {
			return page{}, err
		}
		fmt.Fprintf(&b, "\n## colophon %s\n\n```text\n%s```\n", strings.Join(c.path, " "), sub)
	}

	return page{
		out: "cli/" + top + ".md", metadata: commandNav(top),
		command: "colophon " + top + " --help",
		section: secCLI,
		title:   "colophon " + top,
		desc:    desc,
		body:    b.String(),
	}, nil
}

// ---------------------------------------------------------------------------
// Reference + synthetic pages.
// ---------------------------------------------------------------------------

func configReferencePage() (page, error) {
	raw, err := os.ReadFile(filepath.Join(docsDir, "colophon.reference.yaml"))
	if err != nil {
		return page{}, err
	}
	body := "Run `colophon init` to create a working configuration. Look up a setting below and copy the fields you need into the corresponding block in `colophon.yaml`.\n\n" +
		"Use `{env:VAR}` for a value supplied by the environment or `{env:VAR:-fallback}` to provide a default. Keep deployment credentials outside the file.\n\n" +
		configIndex() + "```yaml\n" + strings.TrimRight(string(raw), "\n") + "\n```\n"
	return page{
		out:     "reference/config.md",
		section: secReference,
		title:   "Configuration reference",
		desc:    "Find a key in colophon.yaml and see how to use it in an annotated example.",
		body:    body,
		src:     "docs/colophon.reference.yaml",
	}, nil
}

func internalsIndexPage() page {
	return page{
		out:     "internals/index.md",
		section: secInternals,
		title:   "Internals & design notes",
		desc:    "Engineering design documents for colophon's subsystems, including how search, federation, webmentions and the Obsidian source work inside.",
		body: "These notes explain how Colophon works. They include proposals, so check the guides before configuring your site.\n\n" +
			"- [[internals/search|Static search]] covers the fully static lexical engine, index shards and the browser reader.\n" +
			"- [[internals/federation|Federation]] covers IndieWeb, POSSE and syndication architecture.\n" +
			"- [[internals/webmention|Webmention]] covers sending, receiving, caching and displaying mentions.\n" +
			"- [[internals/obsidian|Obsidian]] covers publishing straight from a vault.\n\n" +
			fmt.Sprintf("The roadmap itself lives in the repository: [docs/PLAN.md](%s/blob/main/docs/PLAN.md).\n", repoURL),
	}
}

func aboutPage() page {
	return page{
		out:     "about.md",
		title:   "About these docs",
		desc:    "How this documentation site is generated and where to fix things.",
		navPage: true,
		body: "We build and publish this manual with [Colophon](" + repoURL + ").\n\n" +
			"We write the guides in [Markdown](" + repoURL + "/tree/main/docs). The [manual builder](" + repoURL + "/tree/main/tools/gendocs) fills in the provider and skill tables, lists configuration keys and template variables, and checks the frontmatter guide against the fields Colophon reads.\n\n" +
			"The builder runs the CLI to collect command help and publish the First leaves example in a temporary folder. It checks that the post appears on the home page, its tag page and the JSON feed.\n\n" +
			"When several versions have been published, use the menu beside the colour selector to open a previous publication. It includes the guides, command reference and search from that build.\n\n" +
			"To suggest a correction, [open an issue](" + repoURL + "/issues) with the page URL.\n",
	}
}
