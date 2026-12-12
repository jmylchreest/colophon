package s3common

import (
	"context"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
)

func TestHeaderOnlyPublishAndRecovery(t *testing.T) {
	const name = "note.txt"
	const payload = "unchanged attachment"
	hashes := core.State{name: publish.MD5Hex([]byte(payload))}
	var served http.Header
	var failObject, failDelete bool
	var heads int
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/b/")
		if r.Method == "HEAD" {
			heads++
			w.Header().Set("X-Amz-Meta-Colophon-Headers", served.Get("X-Amz-Meta-Colophon-Headers"))
			return
		}
		if r.Method == "DELETE" {
			if failDelete {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			delete(hashes, key)
			return
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if key == name && failObject {
			w.WriteHeader(503)
			return
		}
		hashes[key] = publish.MD5Hex(b)
		if key == name {
			if string(b) != payload {
				t.Error("changed download bytes")
			}
			served = r.Header.Clone()
			if served.Get("Content-Disposition") != "" && !strings.Contains(served.Get("Authorization"), "content-disposition;content-type;") {
				t.Error("overrides missing from signature")
			}
		}
	})
	tree := core.DeliveryTree{FS: fstest.MapFS{name: {Data: []byte(payload)}}, Headers: map[string]core.AttachmentHeaders{}}
	deploy := func() (core.Result, error) {
		return client.CommitAttachments(context.Background(), tree, &core.Plan{Desired: core.State{name: hashes[name]}, Existing: maps.Clone(hashes)}, true)
	}
	check := func(want int) {
		t.Helper()
		res, err := deploy()
		if err != nil || res.Uploaded != want {
			t.Fatalf("uploaded=%d want=%d error=%v", res.Uploaded, want, err)
		}
	}
	h := core.AttachmentHeaders{ContentType: "text/csv", ContentDisposition: "attachment; filename=first.csv"}
	tree.Headers[name] = h
	check(1)
	check(0)
	if served.Get("Content-Type") != h.ContentType || served.Get("Content-Disposition") != h.ContentDisposition {
		t.Fatal(served)
	}
	h.ContentDisposition = "inline"
	tree.Headers[name] = h
	failObject = true
	if _, err := deploy(); err == nil {
		t.Fatal("expected interrupted publish")
	}
	failObject = false
	check(1)
	check(0)
	if served.Get("Content-Disposition") != "inline" {
		t.Fatal(served)
	}
	delete(tree.Headers, name)
	key := markerKey(name)
	failObject = true
	if _, err := deploy(); err == nil || hashes[key] == "" {
		t.Fatal("failed reset must retain its tracking marker")
	}
	failObject = false

	failDelete = true
	if res, err := deploy(); err == nil || res.Uploaded != 1 || hashes[key] == "" {
		t.Fatalf("expected reset to succeed before marker cleanup fails, got %+v, %v", res, err)
	}
	failDelete = false
	check(0)
	if _, ok := hashes[key]; ok {
		t.Fatal("retry did not retire the marker")
	}
	before := heads
	check(0)
	if heads != before {
		t.Fatal("unchanged object triggered HEAD after marker retirement")
	}
	if served.Get("Content-Disposition") != "" || served.Get("Content-Type") == "text/csv" {
		t.Fatal(served)
	}
}
