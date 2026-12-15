package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

// The just-completed build already collected every job, including shared
// masters, masks and multiple recipes per illustration. Never infer that a
// file is unused from a filtered view or a different environment's palette.
func prunePreviewImages(cfg *config.Config, opts Options, gr *genResolver, generated []string, assets []assetRef, docs []sourceDoc, started time.Time) error {
	if !opts.IncludeDrafts || len(cfg.Sites) != 1 || opts.ImageProfile != "" || (opts.Theme != "" && opts.Theme != cfg.Sites[0].Theme) {
		return fmt.Errorf("requires a single site, drafts included and the default theme and image profile")
	}
	for _, env := range cfg.Environments {
		if env.ImageProfile != "" || (env.Theme != "" && env.Theme != cfg.Sites[0].Theme) {
			return fmt.Errorf("cannot safely prune across different themes or image profiles")
		}
	}
	// The optional embedded showcase includes example prompts without
	// cached images. Only missing author references should delay cleanup.
	authored := false
	for _, doc := range docs {
		if doc.src.Driver() == "embedded" {
			continue
		}
		authored = true
		if w, ok := doc.src.(core.Warner); ok && len(w.Warnings()) > 0 {
			return fmt.Errorf("source warnings for %s", doc.src.ID())
		}
		for _, ref := range docRefs(doc.doc) {
			if g, ok := parseGenRef(ref.Ref); ok {
				j, _ := gr.register(g, doc.doc.Frontmatter.ImageProfile, false)
				if j == nil || j.filename == "" {
					return fmt.Errorf("unresolved image in %s, keeping previous generations", doc.doc.SourcePath)
				}
			}
		}
	}
	if !authored {
		return fmt.Errorf("no source documents")
	}
	for _, ri := range gr.profiles {
		if ri.resolveErr != nil {
			return fmt.Errorf("incomplete image profile: %w", ri.resolveErr)
		}
	}
	live := map[string]bool{}
	for _, s := range generated {
		live[s] = true
	}
	for _, a := range assets {
		name := filepath.Base(a.srcPath)
		live[strings.TrimSuffix(name, filepath.Ext(name))] = true
	}
	dir := cfg.Generation.Image.OutputDir
	if dir == "" {
		dir = generate.DefaultOutputDir
	}
	dir = gr.dirFor(dir)
	// A shared cache may serve other projects. Never sweep outside this project.
	resolved, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, resolved); err != nil || rel == "." || !filepath.IsLocal(rel) {
		return fmt.Errorf("requires a project-local cache directory")
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var stale []string
	for _, e := range entries {
		name := e.Name()
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if live[stem] || !e.Type().IsRegular() || !imageExtension(ext) {
			continue
		}
		file := filepath.Join(dir, name)
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(started) {
			continue
		}
		if ownedImage(file, stem, started) && !mentionedImage(name, docs) {
			stale = append(stale, file)
		}
	}
	if len(stale) > 0 {
		opts.PruneLog.Step("IMAGE", "", "pruning", len(stale))
	}
	return PruneGenerated(stale)
}

func imageExtension(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif":
		return true
	}
	return false
}

// The cache can contain speech, hand-authored files and incomplete writes.
// Only remove regular image pairs whose sidecar reproduces the filename.
func ownedImage(file, stem string, started time.Time) bool {
	side := generate.SidecarPath(file)
	info, err := os.Lstat(side)
	if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(started) {
		return false
	}
	data, err := os.ReadFile(side)
	if err != nil {
		return false
	}
	var sc generate.Sidecar
	if json.Unmarshal(data, &sc) == nil && sc.Prompt != "" && sc.Provider != "" && strings.HasPrefix(sc.MIME, "image/") {
		return stem == generate.Stem("", "", sc.Prompt, sc.System, sc.Params)
	}
	var meta variantMetadata
	if json.Unmarshal(data, &meta) != nil || len(meta.Master) != 64 || len(meta.SHA256) != 64 || (meta.MaskRole == "" && meta.Variant == "") {
		return false
	}
	meta.SHA256 = ""
	meta.Tuning = nil
	key, err := json.Marshal(meta)
	return err == nil && strings.HasSuffix(file, meta.fileSuffix(key))
}

// A literal URL in hand-authored HTML or a hero can bypass asset collection.
func mentionedImage(name string, docs []sourceDoc) bool {
	for _, d := range docs {
		if strings.Contains(d.doc.Body, name) || strings.Contains(d.doc.Frontmatter.Hero, name) {
			return true
		}
	}
	return false
}
