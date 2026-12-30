// Package manual resolves sparse Markdown revisions into a manual for each release.
package manual

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/jmylchreest/colophon/internal/frontmatter"
	"github.com/jmylchreest/colophon/markdown"
)

// Release contains every visible page at a configured release boundary.
type Release struct {
	Pinned  bool
	Version string
	// Root contains the files and assets used to render this release. Git snapshots
	// also record the full ref name, its peeled commit, and the configured branch.
	Root, Ref, Commit, Branch string
	ImportedFrom              *ImportSource
	Pages                     []Page
}

// Page contains a resolved revision. File is relative to the manual source
// directory; Hash addresses the exact body bytes, including line endings.
type Page struct {
	Slug, Title, Description string
	Body, Hash, File, Since  string
	Order                    int
	ThemeHints               map[string]any
}

type revision struct {
	page    Page
	since   string
	removed bool
}

var (
	versionID  = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)
	pageSlug   = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)*(/[a-z0-9]+([_-][a-z0-9]+)*)*$`)
	separators = regexp.MustCompile(`[^a-z0-9]+`)
)

// Load reads a manual directory and resolves releases in the supplied order,
// oldest first. Multiple releases can share a page's immutable body string.
func Load(root string, versions []string) ([]Release, error) {
	return load(root, versions, false)
}

func load(root string, versions []string, fromGit bool) ([]Release, error) {
	if len(versions) == 0 {
		return nil, fmt.Errorf("documentation requires at least one version")
	}
	indices := make(map[string]int, len(versions))
	folded := make(map[string]bool, len(versions))
	changes := make([]map[string]revision, len(versions))
	for i, version := range versions {
		if !versionID.MatchString(version) {
			return nil, fmt.Errorf("invalid documentation version %q", version)
		}
		if folded[strings.ToLower(version)] {
			return nil, fmt.Errorf("duplicate documentation version %q", version)
		}
		folded[strings.ToLower(version)] = true
		indices[version] = i
		changes[i] = make(map[string]revision)
	}

	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	err = fs.WalkDir(dir.FS(), ".", func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if file != "." && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !strings.EqualFold(path.Ext(file), ".md") {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular Markdown file", file)
		}
		data, err := fs.ReadFile(dir.FS(), file)
		if err != nil {
			return err
		}
		rev, err := parsePage(file, data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if rev == nil {
			return nil
		}
		if fromGit && (rev.since != "" || rev.removed) {
			return fmt.Errorf("%s: Git snapshots derive release boundaries from commits. Remove docs.since and docs.removed", file)
		}
		i := 0
		if rev.since != "" {
			var ok bool
			if i, ok = indices[rev.since]; !ok {
				return fmt.Errorf("%s: unknown docs.since %q", file, rev.since)
			}
		}
		rev.page.Since = versions[i]
		slug := rev.page.Slug
		if prev, ok := changes[i][slug]; ok {
			return fmt.Errorf("duplicate documentation slug %q in %s and %s for %s", slug, prev.page.File, file, versions[i])
		}
		changes[i][slug] = *rev
		return nil
	})
	if err != nil {
		return nil, err
	}

	pages := make(map[string]Page)
	releases := make([]Release, 0, len(versions))
	for i, delta := range changes {
		for slug, rev := range delta {
			if rev.removed {
				if _, exists := pages[slug]; !exists {
					return nil, fmt.Errorf("%s: cannot remove missing page %q in %s", rev.page.File, slug, versions[i])
				}
				delete(pages, slug)
			} else {
				pages[slug] = rev.page
			}
		}
		snapshot := slices.SortedFunc(maps.Values(pages), func(a, b Page) int {
			return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Slug, b.Slug))
		})
		releases = append(releases, Release{Version: versions[i], Root: root, Pages: snapshot})
	}
	return releases, nil
}

// splitFrontmatter keeps the opening line for YAML diagnostics and preserves
// the exact body after the closing delimiter line.
// The blog codec drops a conventional blank line when round-tripping articles.
func splitFrontmatter(raw []byte) ([]byte, []byte, error) {
	trimBOM := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	line, rest, newline := bytes.Cut(trimBOM, []byte("\n"))
	if !bytes.Equal(bytes.TrimRight(line, " \t\r"), []byte("---")) {
		return nil, raw, nil
	}
	if newline {
		for tail := rest; len(tail) > 0; {
			line, after, _ := bytes.Cut(tail, []byte("\n"))
			if bytes.Equal(bytes.TrimRight(line, " \t\r"), []byte("---")) {
				return trimBOM[:len(trimBOM)-len(tail)], after, nil
			}
			tail = after
		}
	}
	return nil, nil, fmt.Errorf("missing closing frontmatter delimiter")
}

func parsePage(file string, data []byte) (*revision, error) {
	header, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, err
	}
	var fm markdown.Frontmatter
	start := bytes.IndexByte(header, '\n') + 1
	if err := frontmatter.Unmarshal(header, start, &fm); err != nil {
		return nil, err
	}
	if fm.Draft || (fm.Publish != nil && !*fm.Publish) {
		return nil, nil
	}
	if len(fm.Publications) != 0 {
		return nil, fmt.Errorf("manual pages do not use per-persona publications")
	}
	if fm.PublishAfter != nil {
		return nil, fmt.Errorf("manuals use docs.since for release boundaries. Remove publish_after or mark the page as a draft")
	}
	if fm.Type != "" && fm.Type != "documentation" {
		return nil, fmt.Errorf("expected type documentation, found %q", fm.Type)
	}

	docs := fm.Docs
	if docs == nil {
		docs = &markdown.DocsConfig{}
	}
	slug, err := route(file, fm.Slug, docs.Slug)
	if err != nil {
		return nil, err
	}
	p := Page{ThemeHints: fm.Theme.Hints, Slug: slug, File: file, Order: docs.Order, Title: fm.Title, Description: fm.Description}
	if !docs.Removed {
		sum := sha256.Sum256(body)
		p.Hash = hex.EncodeToString(sum[:])
		p.Body = string(body)
		if p.Title == "" {
			p.Title = firstHeading(body)
			if p.Title == "" {
				p.Title = "Overview"
				if slug != "" {
					p.Title = strings.ReplaceAll(path.Base(slug), "-", " ")
				}
			}
		}
	}
	return &revision{page: p, since: docs.Since, removed: docs.Removed}, nil
}

func route(file, slug string, override *string) (string, error) {
	if override != nil {
		if slug != "" && slug != *override {
			return "", fmt.Errorf("slug and docs.slug disagree")
		}
		slug = *override
	} else if slug == "" {
		stem := strings.TrimSuffix(file, path.Ext(file))
		parts := strings.Split(stem, "/")
		switch strings.ToLower(parts[len(parts)-1]) {
		case "readme", "index":
			parts = parts[:len(parts)-1]
		}
		for i, part := range parts {
			parts[i] = strings.Trim(separators.ReplaceAllString(strings.ToLower(part), "-"), "-")
			if parts[i] == "" {
				return "", fmt.Errorf("set docs.slug to a URL path for %q", file)
			}
		}
		slug = strings.Join(parts, "/")
	}
	if slug != "" && !pageSlug.MatchString(slug) {
		return "", fmt.Errorf("invalid documentation slug %q", slug)
	}
	return slug, nil
}

func firstHeading(body []byte) string {
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 1 {
			continue
		}
		var title strings.Builder
		_ = ast.Walk(h, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				switch t := node.(type) {
				case *ast.Text:
					title.Write(t.Value(body))
					if t.SoftLineBreak() || t.HardLineBreak() {
						title.WriteByte(' ')
					}
				case *ast.String:
					title.Write(t.Value)
				case *ast.AutoLink:
					title.Write(t.Label(body))
				}
			}
			return ast.WalkContinue, nil
		})
		return strings.TrimSpace(title.String())
	}
	return ""
}
