package publish

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"io/fs"
	"sort"
	"sync"

	"github.com/jmylchreest/colophon/internal/core"
)

// Object stores may list a stale ETag. A publisher that lists objects
// without reading them can confirm small public sidecars before skipping.
type objectChecker interface {
	ObjectMatches(context.Context, string, []byte) (bool, error)
}

type sidecarCheck struct {
	name  string
	want  []byte
	match bool
}

// Only the storage reads run concurrently. Finish them before constructing
// the final upload list so errors never cause a partial repair.
func checkSidecars(ctx context.Context, checker objectChecker, checks []sidecarCheck) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan *sidecarCheck)
	var workers sync.WaitGroup
	for range min(4, len(checks)) {
		workers.Go(func() {
			for job := range jobs {
				match, err := checker.ObjectMatches(ctx, job.name, job.want)
				if err != nil {
					cancel(err)
					return
				}
				job.match = match
			}
		})
	}
send:
	for i := range checks {
		select {
		case <-ctx.Done():
			break send
		case jobs <- &checks[i]:
		}
	}
	close(jobs)
	workers.Wait()
	return context.Cause(ctx)
}

// Run is the generic incremental planner shared by every publisher. It reads the target's
// current state (p.Deployed), walks the build tree hashing each file (p.Hash) into a Plan —
// uploading new or changed files and deleting orphaned managed paths (those the publisher does
// not Protect) — then hands the Plan to p.Commit. A driver implements only its destination
// specifics; the diff lives here once.
func Run(ctx context.Context, tree fs.FS, p core.Publisher) (core.Result, error) {
	have, enumerable, err := p.Deployed(ctx)
	if err != nil {
		return core.Result{}, err
	}
	checker, _ := p.(objectChecker)
	var checks []sidecarCheck
	plan := &core.Plan{Existing: have, Desired: core.State{}}
	if err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		h := p.Hash(name, b)
		plan.Desired[name] = h
		unchanged := enumerable && have[name] == h
		if unchanged && checker != nil && core.AudioSidecarPath(name) {
			checks = append(checks, sidecarCheck{name: name, want: b})
		}
		if !unchanged {
			plan.Upload = append(plan.Upload, core.Change{Path: name, Op: core.OpUpload, Hash: h})
		}
		return nil
	}); err != nil {
		return core.Result{}, err
	}
	if len(checks) > 0 {
		if err := checkSidecars(ctx, checker, checks); err != nil {
			return core.Result{}, err
		}
		before := len(plan.Upload)
		for _, c := range checks {
			if !c.match {
				plan.Upload = append(plan.Upload, core.Change{Path: c.name, Op: core.OpUpload, Hash: plan.Desired[c.name]})
			}
		}
		if len(plan.Upload) > before {
			sort.Slice(plan.Upload, func(i, j int) bool { return plan.Upload[i].Path < plan.Upload[j].Path })
		}
	}
	if enumerable {
		var orphans []string
		scope := core.Delivery(tree).Scope
		for name := range have {
			if scope != nil && !scope(name) {
				continue
			}
			if _, kept := plan.Desired[name]; !kept && !p.Protected(name) {
				orphans = append(orphans, name)
			}
		}
		sort.Strings(orphans) // deterministic delete order for stable logs/tests
		for _, name := range orphans {
			plan.Delete = append(plan.Delete, core.Change{Path: name, Op: core.OpDelete})
		}
	}
	return p.Commit(ctx, tree, plan)
}

// FileWriter is the per-file apply surface implemented by object/directory backends (local,
// r2). Put writes or overwrites a file's bytes; Delete removes one.
type FileWriter interface {
	Put(ctx context.Context, name string, b []byte) error
	Delete(ctx context.Context, name string) error
}

// CommitFiles applies a Plan to a per-file backend: it uploads every plan.Upload (reading
// bytes from tree) and, when deleteOrphaned, removes every plan.Delete. Total is the size of
// the deployed tree. It is the shared Commit body for per-file publishers.
func CommitFiles(ctx context.Context, tree fs.FS, w FileWriter, plan *core.Plan, deleteOrphaned bool) (core.Result, error) {
	res := core.Result{Total: len(plan.Desired)}
	for _, c := range plan.Upload {
		b, err := fs.ReadFile(tree, c.Path)
		if err != nil {
			return res, err
		}
		if err := w.Put(ctx, c.Path, b); err != nil {
			return res, err
		}
		res.Uploaded++
		res.Bytes += int64(len(b))
	}
	if deleteOrphaned {
		for _, c := range plan.Delete {
			if err := w.Delete(ctx, c.Path); err != nil {
				return res, err
			}
			res.Deleted++
		}
	}
	return res, nil
}

// MD5Hex is the content hash for backends that compare against an object store's ETag (the
// MD5 of a non-multipart object) or a local file: lower-case hex MD5.
//
// MD5 is intentional and not a security choice: S3/R2 expose the ETag of a non-multipart
// PUT as the MD5 of the payload, so hashing with anything else would force a re-upload of
// every object on every run. This is a content fingerprint for change detection only — it
// never authenticates anything. (Static analyzers flag MD5 here; this is a false positive.)
func MD5Hex(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}
