package compat

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMatrix(t *testing.T) {
	for _, site := range History() {
		for _, writer := range History() {
			t.Run(fmt.Sprintf("site%d/writer%d", site.Format, writer.Format), func(t *testing.T) {
				if site.Allows(writer.Format) != (writer.Format >= site.MinimumWriter) {
					t.Fatal("incorrect compatibility result")
				}
			})
		}
		if site.Allows(site.MinimumWriter-1) || !site.Allows(site.MinimumWriter) {
			t.Fatal("incorrect minimum", site)
		}
	}
}

// Format 1 can prune native Opus files or publish the private WAV in their place.
// Check the manifest an older publisher reads on both new and upgraded sites.
func TestOpusManifestRejectsWAVOnlyWriter(t *testing.T) {
	for _, previous := range []Compatibility{{}, {Format: 1, MinimumWriter: 1}, {Format: 2, MinimumWriter: 1}} {
		site := SiteManifest{Compatibility: previous}
		data, err := site.Next("dev").Encode()
		if err != nil {
			t.Fatal(err)
		}
		deployed, err := Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if deployed.Allows(1) || !deployed.Allows(Current().Format) {
			t.Errorf("unsafe writer minimum after upgrading %+v to %+v", previous, deployed.Compatibility)
		}
	}
}

func TestHistoryValidation(t *testing.T) {
	const first = "formats:\n  - {format: 1, minimum_writer: 1, introduced: v0.0.50, reason: Initial}\n"
	const next = "  - {format: 2, minimum_writer: 2, introduced: v0.0.51, reason: Change}\n"
	if _, err := Parse([]byte(first + next)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", first + first, first + strings.Replace(next, "51", "50", 1), first + next + next, first + "---\n{}", first + strings.Replace(next, "2", "3", 1), first + strings.Replace(next, "51", "49", 1), first + next + "  - {format: 3, minimum_writer: 1, introduced: v0.0.52, reason: Wrong}", strings.Replace(first, "writer", "writers", 1)} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestManifest(t *testing.T) {
	for _, bad := range []string{"", "null", "{}", `{"generator":"colophon","format":1}`, `{"generator":"colophon","minimum_writer":null}`, `{"generator":"colophon","version":"v1","format":1,"minimum_writer":2}`} {
		if _, err := Decode([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, data := range [][]byte{nil, []byte(`{"generator":"colophon","site":"https://example.com"}`)} {
		if p, err := Decode(data); err != nil || !p.Allows(1) {
			t.Fatal(p, err)
		}
	}
}

func TestManifestTree(t *testing.T) {
	for _, base := range []fstest.MapFS{{}, {".well-known/other": {Data: []byte("keep")}}} {
		tree, err := WithManifest(base, []byte("metadata"))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			count++
			b, err := fs.ReadFile(tree, path)
			if err != nil {
				return err
			}
			if path == Path && string(b) != "metadata" {
				t.Fatal("missing manifest")
			}
			return nil
		})
		if err != nil || count != len(base)+1 {
			t.Fatal(count, err)
		}
		if _, err := WithManifest(tree, nil); err == nil {
			t.Fatal("masked existing manifest")
		}
	}
}

func TestNewerRelease(t *testing.T) {
	if !NewerRelease("v0.0.100", "v0.0.99") || NewerRelease("v0.0.99", "v0.0.100") || NewerRelease("v0.0.99", "dev") || NewerRelease("v0.0.99-dev.1", "v0.0.90") {
		t.Fatal("unexpected release ordering")
	}
}
