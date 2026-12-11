package s3common

import (
	"context"
	"crypto/sha256"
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

func markerKey(name string) string {
	return fmt.Sprintf("%s%x", headerMarkerPrefix, sha256.Sum256([]byte(name)))
}

// CommitAttachments reconciles object bytes and response headers. The marker records
// membership only. The fingerprint travels with the object's PUT, so overlapping
// deploys cannot leave a separate state record claiming the wrong headers.
func (c *Client) CommitAttachments(ctx context.Context, tree fs.FS, plan *core.Plan, deleteOrphaned bool) (core.Result, error) {
	headers := core.Delivery(tree).Headers
	markers := map[string]string{}
	for key, hash := range plan.Existing {
		if strings.HasPrefix(key, headerMarkerPrefix) {
			markers[key] = hash
		}
	}
	for name := range plan.Desired {
		if strings.HasPrefix(name, headerMarkerPrefix) {
			return core.Result{}, fmt.Errorf("output %q uses reserved attachment state path", name)
		}
	}
	if len(headers) == 0 && len(markers) == 0 {
		return publish.CommitFiles(ctx, tree, c, plan, deleteOrphaned)
	}
	changed := map[string]bool{}
	for _, upload := range plan.Upload {
		changed[upload.Path] = true
	}
	res := core.Result{Total: len(plan.Desired)}
	for _, name := range slices.Sorted(maps.Keys(plan.Desired)) {
		key := markerKey(name)
		_, tracked := markers[key]
		delete(markers, key)
		h, explicit := headers[name]
		// The newline separator cannot occur in either validated HTTP field.
		stamp := ""
		if explicit {
			stamp = fmt.Sprintf("%x", sha256.Sum256([]byte(h.ContentType+"\n"+h.ContentDisposition)))
		}
		if !changed[name] {
			if !tracked && !explicit {
				continue
			}
			if tracked {
				resp, err := c.do(ctx, http.MethodHead, c.objectPath(name), nil)
				if err != nil {
					return res, err
				}
				actual := resp.Header.Get("X-Amz-Meta-Colophon-Headers")
				status := resp.StatusCode
				drain(resp)
				if status/100 == 2 && actual == stamp {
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
		if explicit && !tracked {
			if err := c.Put(ctx, key, []byte("managed")); err != nil {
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
			return res, err
		}
		res.Uploaded++
		res.Bytes += int64(len(data))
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
		if core.Delivery(tree).Scope != nil {
			return res, nil
		}
		for _, key := range slices.Sorted(maps.Keys(markers)) {
			if err := c.Delete(ctx, key); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}
