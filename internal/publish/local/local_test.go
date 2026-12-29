package local

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
)

func BenchmarkDeployedMedia(b *testing.B) {
	dir := b.TempDir()
	data := bytes.Repeat([]byte("media"), (16<<20)/5)
	if err := os.WriteFile(filepath.Join(dir, "recording.mp4"), data, 0o644); err != nil {
		b.Fatal(err)
	}
	p := &Publisher{dest: dir}
	want := publish.MD5Hex(data)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		state, _, err := p.Deployed(context.Background())
		if err != nil || state["recording.mp4"] != want {
			b.Fatalf("hash mismatch or error: %v", err)
		}
	}
}

func newLocal(t *testing.T, deleteOrphaned bool) (*Publisher, string) {
	t.Helper()
	dest := t.TempDir()
	pub, err := New("", config.PublisherConfig{ID: "local", Driver: "local",
		Settings: map[string]any{"path": dest, "delete_orphaned": deleteOrphaned}})
	if err != nil {
		t.Fatal(err)
	}
	return pub.(*Publisher), dest
}

func TestLocalIncrementalAndDelete(t *testing.T) {
	p, dest := newLocal(t, true)
	tree := fstest.MapFS{
		"index.html":         {Data: []byte("home")},
		"posts/a/index.html": {Data: []byte("post a")},
	}
	res, err := publish.Run(context.Background(), tree, p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Uploaded != 2 || res.Total != 2 {
		t.Errorf("first run: uploaded=%d total=%d, want 2/2", res.Uploaded, res.Total)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "posts/a/index.html")); string(b) != "post a" {
		t.Errorf("file not written, got %q", b)
	}

	// Unchanged re-run transfers nothing.
	if res, _ = publish.Run(context.Background(), tree, p); res.Uploaded != 0 || res.Deleted != 0 {
		t.Errorf("re-run: uploaded=%d deleted=%d, want 0/0", res.Uploaded, res.Deleted)
	}

	// Edit one file → only it uploads.
	tree["index.html"] = &fstest.MapFile{Data: []byte("home v2")}
	if res, _ = publish.Run(context.Background(), tree, p); res.Uploaded != 1 || res.Deleted != 0 {
		t.Errorf("after edit: uploaded=%d deleted=%d, want 1/0", res.Uploaded, res.Deleted)
	}

	// Remove a file → orphan deleted and its now-empty dir pruned.
	delete(tree, "posts/a/index.html")
	if res, _ = publish.Run(context.Background(), tree, p); res.Deleted != 1 {
		t.Errorf("after removal: deleted=%d, want 1", res.Deleted)
	}
	if _, err := os.Stat(filepath.Join(dest, "posts/a/index.html")); !os.IsNotExist(err) {
		t.Error("orphaned file was not deleted")
	}
	if _, err := os.Stat(filepath.Join(dest, "posts")); !os.IsNotExist(err) {
		t.Error("emptied directory was not pruned")
	}
}

func TestLocalDeleteOrphanedFalse(t *testing.T) {
	p, dest := newLocal(t, false)
	tree := fstest.MapFS{"a.html": {Data: []byte("a")}, "b.html": {Data: []byte("b")}}
	_, _ = publish.Run(context.Background(), tree, p)
	delete(tree, "b.html")
	res, _ := publish.Run(context.Background(), tree, p)
	if res.Deleted != 0 {
		t.Errorf("delete_orphaned=false should delete nothing, got %d", res.Deleted)
	}
	if _, err := os.Stat(filepath.Join(dest, "b.html")); err != nil {
		t.Error("b.html should be preserved when delete_orphaned=false")
	}
}

func TestLocalHeaderConflictLeavesDestinationIntact(t *testing.T) {
	p, dest := newLocal(t, true)
	ctx := context.Background()
	initial := map[string]string{
		"index.html":          "old site",
		"old.txt":             "previous deploy",
		publish.HeaderSidecar: "operator-owned",
	}
	for path, body := range initial {
		if err := p.Put(ctx, path, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	tree := core.DeliveryTree{
		FS: fstest.MapFS{
			"index.html":     {Data: []byte("new site")},
			"attachment.txt": {Data: []byte("download")},
		},
		Headers: map[string]core.AttachmentHeaders{"attachment.txt": {ContentType: "text/plain"}},
	}
	if _, err := publish.Run(ctx, tree, p); err == nil {
		t.Fatal("expected an operator sidecar conflict")
	}
	for path, want := range initial {
		got, err := os.ReadFile(filepath.Join(dest, path))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, want %q, error=%v", path, got, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "attachment.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected no attachment upload, got %v", err)
	}
}

func TestRepublishAudioSidecar(t *testing.T) {
	p, dest := newLocal(t, true)
	const name = "reading.ogg.json"
	const want = `{"sha256":"digest"}`
	tree := fstest.MapFS{"reading.ogg": {Data: []byte("recording")}, name: {Data: []byte(want)}}
	file := filepath.Join(dest, name)
	check := func(uploads int) {
		t.Helper()
		res, err := publish.Run(t.Context(), tree, p)
		b, readErr := os.ReadFile(file)
		if err != nil || res.Uploaded != uploads || readErr != nil || string(b) != want {
			t.Fatalf("uploaded=%d want=%d, error=%v read=%v correct=%t", res.Uploaded, uploads, err, readErr, string(b) == want)
		}
	}
	check(2)
	check(0)
	if err := os.WriteFile(file, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	check(1)
}
