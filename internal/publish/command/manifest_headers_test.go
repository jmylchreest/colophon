package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmylchreest/colophon/internal/core"
)

func TestManifestDelivery(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	h := core.AttachmentHeaders{ContentType: "text/csv", ContentDisposition: "inline"}
	if err := writeManifest(p, map[string]int64{"a.dat": 3}, map[string]core.AttachmentHeaders{"a.dat": h}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]fileInfo
	if err = json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc["a.dat"]
	if got.Bytes != 3 || got.ContentType != h.ContentType || got.ContentDisposition != h.ContentDisposition {
		t.Fatalf("entry %+v", got)
	}
}
