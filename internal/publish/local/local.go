// Package local implements the "local" publisher: it copies the built tree to a
// directory on disk.
package local

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmylchreest/colophon/internal/publish/compat"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
)

func init() { publish.Register("local", New) }

// New builds a local publisher. "path" (relative to root) is the destination dir.
// "delete_orphaned" (default true) removes dest files no longer in the build tree.
func New(root string, cfg config.PublisherConfig) (core.Publisher, error) {
	path, _ := cfg.Settings["path"].(string)
	if path == "" {
		return nil, fmt.Errorf("local publisher %q: missing 'path'", cfg.ID)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	deleteOrphaned := true
	if v, ok := cfg.Settings["delete_orphaned"].(bool); ok {
		deleteOrphaned = v
	}
	return &Publisher{id: cfg.ID, dest: filepath.Clean(path), deleteOrphaned: deleteOrphaned}, nil
}

type Publisher struct {
	id             string
	dest           string
	deleteOrphaned bool
}

func (p *Publisher) ID() string     { return p.id }
func (p *Publisher) Driver() string { return "local" }

// Deployed walks the destination directory into a path → MD5 manifest. A missing dir (first
// deploy) yields an empty state, not an error.
func (p *Publisher) Deployed(ctx context.Context) (core.State, bool, error) {
	state := core.State{}
	root, err := os.OpenRoot(p.dest)
	if os.IsNotExist(err) {
		return state, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// Even a link within the destination can send a sidecar repair
		// to the recording itself. Refuse aliases before planning writes.
		if !d.Type().IsRegular() {
			return fmt.Errorf("local publish target %q is not a regular file", name)
		}
		f, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		// Stream media files so memory use does not grow with the largest asset.
		h := md5.New() // Same change-detection fingerprint as publish.MD5Hex.
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		state[name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	return state, true, err
}

func (p *Publisher) Hash(name string, b []byte) string { return publish.MD5Hex(b) }

// Protected exempts the content-addressed search index (_search/) from orphan-deletion, so
// several environments publishing to one directory don't prune each other's shards (the shards
// are immutable and deduped; only each env's own manifest differs).
func (p *Publisher) Protected(name string) bool {
	return name == compat.Path || name == publish.HeaderSidecar || strings.HasPrefix(name, "_search/")
}

// Put writes a file under dest, creating parent directories.
func (p *Publisher) Put(ctx context.Context, name string, b []byte) error {
	if err := os.MkdirAll(p.dest, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(p.dest)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	out := filepath.FromSlash(name)
	if err := root.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return root.WriteFile(out, b, 0o644)
}

// Delete removes a file from dest and prunes directories it leaves empty (up to dest).
func (p *Publisher) Delete(ctx context.Context, name string) error {
	out := filepath.Join(p.dest, filepath.FromSlash(name))
	if err := os.Remove(out); err != nil && !os.IsNotExist(err) {
		return err
	}
	for dir := filepath.Dir(out); len(dir) > len(p.dest); dir = filepath.Dir(dir) {
		if err := os.Remove(dir); err != nil {
			break // not empty (or already gone) — stop climbing
		}
	}
	return nil
}

func (p *Publisher) Commit(ctx context.Context, tree fs.FS, plan *core.Plan) (core.Result, error) {
	applyHeaders, err := publish.PrepareHeaderSidecar(p.dest, tree)
	if err != nil {
		return core.Result{}, err
	}
	res, err := publish.CommitFiles(ctx, tree, p, plan, p.deleteOrphaned)
	if err != nil {
		return res, err
	}
	return res, applyHeaders()
}

func (p *Publisher) Invalidate(ctx context.Context, paths []string) error { return nil }

func (p *Publisher) ReadManifest(context.Context) ([]byte, error) {
	f, err := os.OpenInRoot(p.dest, compat.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return compat.Read(f)
}

func (p *Publisher) WriteManifest(_ context.Context, data []byte) error {
	return publish.ReplaceMetadata(filepath.Join(p.dest, compat.Path), data)
}
