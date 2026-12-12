package s3common

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
)

const headerMarkerPrefix = ".well-known/colophon-attachment-state/"

var completedMarker = []byte("managed")
var completedMarkerETag = publish.MD5Hex(completedMarker)

func markerKey(name string) string {
	return fmt.Sprintf("%s%x", headerMarkerPrefix, sha256.Sum256([]byte(name)))
}

// CommitAttachments reconciles object bytes and response headers. Each override
// write creates its own marker before uploading and marks it complete afterwards.
// Cleanup retires completed markers from the original listing only. A pending
// marker must survive cleanup because its object PUT can still be in progress.
func (c *Client) CommitAttachments(ctx context.Context, tree fs.FS, plan *core.Plan, deleteOrphaned bool) (core.Result, error) {
	delivery := core.Delivery(tree)
	headers := delivery.Headers
	retireMarkers := deleteOrphaned && delivery.Scope == nil
	tracked := map[string]bool{}
	completed := map[string]string{}
	for key, etag := range plan.Existing {
		if !strings.HasPrefix(key, headerMarkerPrefix) {
			continue
		}
		id, _, versioned := strings.Cut(strings.TrimPrefix(key, headerMarkerPrefix), "/")
		root := headerMarkerPrefix + id
		tracked[root] = true
		if !versioned || etag == completedMarkerETag {
			completed[key] = root
		}
	}
	for name := range plan.Desired {
		if strings.HasPrefix(name, headerMarkerPrefix) {
			return core.Result{}, fmt.Errorf("output %q uses reserved attachment state path", name)
		}
	}
	if len(headers) == 0 && len(tracked) == 0 {
		return publish.CommitFiles(ctx, tree, c, plan, deleteOrphaned)
	}
	changed := map[string]bool{}
	for _, upload := range plan.Upload {
		changed[upload.Path] = true
	}
	res := core.Result{Total: len(plan.Desired)}
	keepCompleted := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(plan.Desired)) {
		key := markerKey(name)
		h, explicit := headers[name]
		// The newline separator cannot occur in either validated HTTP field.
		stamp := ""
		if explicit {
			stamp = fmt.Sprintf("%x", sha256.Sum256([]byte(h.ContentType+"\n"+h.ContentDisposition)))
		}
		if !changed[name] {
			if !tracked[key] && !explicit {
				continue
			}
			if tracked[key] {
				resp, err := c.do(ctx, http.MethodHead, c.objectPath(name), nil)
				if err != nil {
					return res, err
				}
				actual := resp.Header.Get("X-Amz-Meta-Colophon-Headers")
				status := resp.StatusCode
				drain(resp)
				if status/100 == 2 && actual == stamp {
					keepCompleted[key] = explicit
					continue
				}
				if status/100 != 2 && status != http.StatusNotFound {
					return res, fmt.Errorf("head attachment %q: %s", name, resp.Status)
				}
			}
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			return res, err
		}
		var marker string
		if explicit {
			marker = key + "/" + rand.Text()
			if err := c.Put(ctx, marker, []byte("pending")); err != nil {
				return res, err
			}
		}
		extra := map[string]string{}
		if explicit {
			extra["x-amz-meta-colophon-headers"] = stamp
		}
		if h.ContentType != "" {
			extra["content-type"] = h.ContentType
		}
		if h.ContentDisposition != "" {
			extra["content-disposition"] = h.ContentDisposition
		}
		if err := c.putObject(ctx, name, data, extra); err != nil {
			var rejected *objectPutError
			if explicit && retireMarkers && errors.As(err, &rejected) {
				switch rejected.statusCode {
				case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusRequestEntityTooLarge:
					// The store rejected this write. This publish owns the
					// unique marker and can remove it without racing another PUT.
					return res, errors.Join(err, c.Delete(ctx, marker))
				}
			}
			return res, err
		}
		res.Uploaded++
		res.Bytes += int64(len(data))
		if explicit {
			if err := c.Put(ctx, marker, completedMarker); err != nil {
				return res, err
			}
		}
	}
	if deleteOrphaned {
		for _, del := range plan.Delete {
			if strings.HasPrefix(del.Path, headerMarkerPrefix) {
				continue
			}
			if err := c.Delete(ctx, del.Path); err != nil {
				return res, err
			}
			res.Deleted++
		}
		if !retireMarkers {
			return res, nil
		}
		for _, key := range slices.Sorted(maps.Keys(completed)) {
			if keepCompleted[completed[key]] {
				continue
			}
			if err := c.Delete(ctx, key); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}
