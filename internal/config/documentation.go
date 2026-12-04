package config

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
)

// DocumentationRoot resolves the explicitly published directory. A separate collection
// prevents the blog pipeline from treating historical revisions as posts.
func (c *Config) DocumentationRoot(site core.Site) (string, error) {
	dir := site.Documentation.Directory
	if !fs.ValidPath(dir) || dir == "." || strings.ContainsAny(dir, "\\:") {
		return "", fmt.Errorf("documentation.directory must name a site-relative directory")
	}
	for _, part := range strings.Split(dir, "/") {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("documentation.directory contains a hidden directory")
		}
	}
	base, err := filepath.Abs(c.Root)
	if err != nil {
		return "", err
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	root := filepath.Join(base, filepath.FromSlash(dir))
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("documentation.directory: %w", err)
	}
	if root != resolved {
		return "", fmt.Errorf("documentation.directory must not cross a symbolic link")
	}
	sources := c.Sources
	if len(sources) == 0 {
		sources = []SourceConfig{{Driver: "md-dir"}}
	}
	for _, s := range sources {
		var src string
		switch s.Driver {
		case "md-dir":
			src, _ = s.Settings["path"].(string)
			if src == "" {
				src = "content"
			}
		case "obsidian":
			src, _ = s.Settings["vault"].(string)
			if src == "" {
				continue
			}
		default:
			continue
		}
		if !filepath.IsAbs(src) {
			src = filepath.Join(base, src)
		}
		if real, err := filepath.EvalSymlinks(src); err == nil {
			src = real
		}
		if OverlappingDirectories(root, src) {
			return "", fmt.Errorf("documentation.directory %q overlaps blog source %q", dir, src)
		}
	}
	return root, nil
}

// OverlappingDirectories tests equality and ancestry at directory boundaries.
func OverlappingDirectories(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	if err == nil && (rel == "." || filepath.IsLocal(rel)) {
		return true
	}
	rel, err = filepath.Rel(b, a)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}
