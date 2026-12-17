package compat

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// WithManifest adds per-destination metadata after routing, without changing
// the shared build directory or masking another file at the reserved path.
func WithManifest(tree fs.FS, data []byte) (fs.FS, error) {
	if _, err := fs.Stat(tree, Path); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New(Path + " is reserved for publishing")
	}
	return manifestTree{tree, data}, nil
}

type manifestTree struct {
	fs.FS
	data []byte
}

func (m manifestTree) Open(name string) (fs.File, error) {
	if name == Path {
		return &manifestFile{bytes.NewReader(m.data), entry{size: int64(len(m.data))}}, nil
	}
	return m.FS.Open(name)
}

func (m manifestTree) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(m.FS, name)
	switch name {
	case ".":
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Name() == ".well-known" {
				return entries, nil
			}
		}
		entries = append(entries, entry{dir: true})
	case ".well-known":
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		entries = append(entries, entry{size: int64(len(m.data))})
	default:
		return entries, err
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

type entry struct {
	dir  bool
	size int64
}

func (e entry) Name() string {
	if e.dir {
		return ".well-known"
	}
	return "colophon.json"
}
func (e entry) IsDir() bool       { return e.dir }
func (e entry) Type() fs.FileMode { return e.Mode().Type() }
func (e entry) Mode() fs.FileMode {
	if e.dir {
		return fs.ModeDir | 0755
	}
	return 0644
}
func (e entry) Info() (fs.FileInfo, error) { return e, nil }
func (e entry) Size() int64                { return e.size }
func (e entry) ModTime() time.Time         { return time.Time{} }
func (e entry) Sys() any                   { return nil }

type manifestFile struct {
	*bytes.Reader
	info entry
}

func (f *manifestFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *manifestFile) Close() error               { return nil }
