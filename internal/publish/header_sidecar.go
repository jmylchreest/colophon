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
	delivery := core.Delivery(tree)
	if delivery.Scope != nil {
		return nil
	} // A partial refresh does not own the full-site manifest.
	headers := delivery.Headers
	path := filepath.Join(dir, filepath.FromSlash(HeaderSidecar))
	if _, err := fs.Stat(tree, HeaderSidecar); err == nil {
		if len(headers) > 0 {
			return fmt.Errorf("attachment headers conflict with %s", HeaderSidecar)
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	previous, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	const format = "colophon-attachment-headers-v1"
	var prior struct {
		Format string `json:"format"`
	}
	managed := json.Unmarshal(previous, &prior) == nil && prior.Format == format
	if len(headers) == 0 {
		if managed {
			return os.Remove(path)
		}
		return nil
	}
	if previous != nil && !managed {
		return fmt.Errorf("destination already contains an unmanaged %s", HeaderSidecar)
	}
	byURL := map[string]core.AttachmentHeaders{}
	for key, h := range headers {
		p := core.Delivery(tree).PublicPaths[key]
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
		return err
	}
	data = append(data, '\n')
	if bytes.Equal(data, previous) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".attachment-headers-*")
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
