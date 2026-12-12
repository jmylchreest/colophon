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
	var failObject int
	var failDelete bool
	var heads int
	var beforeDelete func()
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
			if beforeDelete != nil {
				beforeDelete()
			}
			delete(hashes, key)
			return
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if key == name && failObject != 0 {
			w.WriteHeader(failObject)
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
	check(1)
	check(0)
	if served.Get("Content-Disposition") != "inline" {
		t.Fatal(served)
	}
	delete(tree.Headers, name)
	var key string
	for k := range hashes {
		if strings.HasPrefix(k, markerKey(name)+"/") {
			key = k
		}
	}
	if key == "" {
		t.Fatal("expected an attachment marker")
	}
	failObject = http.StatusServiceUnavailable
	if _, err := deploy(); err == nil || hashes[key] == "" {
		t.Fatal("failed reset must retain its tracking marker")
	}
	failObject = 0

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

	// The new publish restores overrides after the reset PUT, while the older
	// publish is about to delete the marker from its original listing.
	tree.Headers[name] = h
	check(1)
	delete(tree.Headers, name)
	beforeDelete = func() {
		beforeDelete = nil
		newer := tree
		newer.Headers = map[string]core.AttachmentHeaders{name: h}
		plan := &core.Plan{Desired: core.State{name: hashes[name]}, Existing: maps.Clone(hashes)}
		res, err := client.CommitAttachments(context.Background(), newer, plan, true)
		if err != nil || res.Uploaded != 1 {
			t.Errorf("overlapping publish: got %+v, error %v", res, err)
		}
	}
	check(1)
	if got := served.Get("Content-Disposition"); got != h.ContentDisposition {
		t.Fatalf("overlapping write published disposition %q", got)
	}
	check(1)
	if got := served.Get("Content-Disposition"); got != "" {
		t.Fatalf("later reset skipped disposition %q", got)
	}

	// A failed override write can be ambiguous. Keep its pending marker
	// available to a later reset even if a publish runs cleanup.
	tree.Headers[name] = h
	failObject = http.StatusForbidden
	if _, err := deploy(); err == nil || len(hashes) != 1 {
		t.Fatalf("rejected write left a marker: %v, %v", err, hashes)
	}
	failObject = http.StatusServiceUnavailable
	if _, err := deploy(); err == nil {
		t.Fatal("expected interrupted override publish")
	}
	failObject = 0
	delete(tree.Headers, name)
	check(0)
	for k, etag := range hashes {
		if strings.HasPrefix(k, markerKey(name)+"/") && etag == publish.MD5Hex([]byte("pending")) {
			return
		}
	}
	t.Fatal("cleanup deleted an unfinished write's marker")
}
