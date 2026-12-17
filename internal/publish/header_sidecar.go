package publish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jmylchreest/colophon/internal/core"
)

const HeaderSidecar = ".well-known/colophon-attachment-headers.json"

// WriteHeaderSidecar describes the response headers a static file host must apply.
func WriteHeaderSidecar(dir string, tree fs.FS) error {
	apply, err := PrepareHeaderSidecar(dir, tree)
	if err != nil {
		return err
	}
	return apply()
}

// PrepareHeaderSidecar checks for conflicts and prepares an update without modifying the destination.
func PrepareHeaderSidecar(dir string, tree fs.FS) (func() error, error) {
	unchanged := func() error { return nil }
	delivery := core.Delivery(tree)
	if delivery.Scope != nil {
		return unchanged, nil
	} // A partial refresh does not own the full-site manifest.
	headers := delivery.Headers
	path := filepath.Join(dir, filepath.FromSlash(HeaderSidecar))
	if _, err := fs.Stat(tree, HeaderSidecar); err == nil {
		if len(headers) > 0 {
			return nil, fmt.Errorf("attachment headers conflict with %s", HeaderSidecar)
		}
		return unchanged, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if len(headers) > 0 {
		parent := filepath.ToSlash(filepath.Dir(HeaderSidecar))
		if info, err := fs.Stat(tree, parent); err == nil && !info.IsDir() {
			return nil, fmt.Errorf("output %q blocks attachment header sidecar", parent)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	previous, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	const format = "colophon-attachment-headers-v1"
	var prior struct {
		Format string `json:"format"`
	}
	managed := json.Unmarshal(previous, &prior) == nil && prior.Format == format
	if len(headers) == 0 {
		if managed {
			return func() error { return os.Remove(path) }, nil
		}
		return unchanged, nil
	}
	if previous != nil && !managed {
		return nil, fmt.Errorf("destination already contains an unmanaged %s", HeaderSidecar)
	}
	byURL := map[string]core.AttachmentHeaders{}
	for key, h := range headers {
		p := delivery.PublicPaths[key]
		if p == "" {
			p = "/" + key
		}
		byURL[p] = h
	}
	data, err := json.MarshalIndent(struct {
		Format string                            `json:"format"`
		Paths  map[string]core.AttachmentHeaders `json:"paths"`
	}{format, byURL}, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if bytes.Equal(data, previous) {
		return unchanged, nil
	}
	return func() error { return ReplaceMetadata(path, data) }, nil
}

// ReplaceMetadata uses a sibling file so a failed write leaves the old record intact.
func ReplaceMetadata(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".colophon-metadata-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(0644)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
