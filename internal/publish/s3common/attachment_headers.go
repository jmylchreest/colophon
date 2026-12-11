package s3common

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
)

const headerMarkerPrefix = ".well-known/colophon-attachment-state/"

func markerKey(name string) string {
	return fmt.Sprintf("%s%x", headerMarkerPrefix, sha256.Sum256([]byte(name)))
}

// S3 ETags describe the bytes alone. A companion object's ETag identifies the
// last completed header update. A pending marker makes interrupted updates
// detectable even when the next deploy rolls back to the earlier headers.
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
		previous, tracked := markers[key]
		delete(markers, key)
		h, explicit := headers[name]
		// The newline separator cannot occur in either validated HTTP field.
		stamp := []byte(h.ContentType + "\n" + h.ContentDisposition)
		if !changed[name] && explicit == tracked && (!explicit || previous == publish.MD5Hex(stamp)) {
			continue
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			return res, err
		}
		if explicit || tracked {
			if err := c.Put(ctx, key, []byte("pending")); err != nil {
				return res, err
			}
		}
		extra := map[string]string{}
		if h.ContentType != "" {
			extra["content-type"] = h.ContentType
		}
		if h.ContentDisposition != "" {
			extra["content-disposition"] = h.ContentDisposition
		}
		if err := c.putObject(ctx, name, data, extra); err != nil {
			return res, err
		}
		if explicit {
			if err := c.Put(ctx, key, stamp); err != nil {
				return res, err
			}
		} else if tracked {
			if err := c.Delete(ctx, key); err != nil {
				return res, err
			}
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
		for _, key := range slices.Sorted(maps.Keys(markers)) {
			if err := c.Delete(ctx, key); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}
