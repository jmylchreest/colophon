package publish

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestExportAttachmentSidecar(t *testing.T) {
	dir := t.TempDir()
	tree := core.DeliveryTree{FS: fstest.MapFS{"a.dat": {Data: []byte("abc")}}, Headers: map[string]core.AttachmentHeaders{"a.dat": {ContentType: "text/csv"}}, PublicPaths: map[string]string{"a.dat": "/site/a.dat"}}
	if err := WriteHeaderSidecar(dir, tree); err != nil {
		t.Fatal(err)
	}
	b, err := fs.ReadFile(os.DirFS(dir), HeaderSidecar)
	if err != nil || !strings.Contains(string(b), "/site/a.dat") || !strings.Contains(string(b), "text/csv") {
		t.Fatalf("sidecar %s: %v", b, err)
	}
	tree.Headers = nil
	tree.Scope = func(p string) bool { return strings.HasPrefix(p, "_mentions/") }
	if err := WriteHeaderSidecar(dir, tree); err != nil {
		t.Fatal(err)
	}
	preserved, err := fs.ReadFile(os.DirFS(dir), HeaderSidecar)
	if err != nil || string(preserved) != string(b) {
		t.Fatalf("partial publish changed site manifest: %v", err)
	}
	tree.Scope = nil
	if err := WriteHeaderSidecar(dir, tree); err != nil {
		t.Fatal(err)
	}
	if _, err = fs.Stat(os.DirFS(dir), HeaderSidecar); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("stale sidecar", err)
	}
}
