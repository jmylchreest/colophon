package publish

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish/compat"
)

// ManifestWriter replaces the compatibility record separately on incremental
// stores. Snapshot publishers instead include it in the immutable tree.
type ManifestWriter interface {
	WriteManifest(context.Context, []byte) error
}

type Deployment struct {
	Manifest  *compat.SiteManifest
	publisher core.Publisher
	previous  []byte
	raise     bool
}

// Preflight performs only reads so callers can check all targets before
// provisioning or modifying any of them.
func Preflight(ctx context.Context, p core.Publisher, running string, force, partial bool, log *clog.Logger) (*Deployment, error) {
	if partial {
		_, whole := p.(core.TreePublisher)
		if whole || p.Driver() == "cloudflare-pages" {
			return nil, fmt.Errorf("partial publish would replace the whole deployment, use a full publish")
		}
	}
	var data []byte
	var err error
	if reader, ok := p.(compat.Reader); ok {
		data, err = reader.ReadManifest(ctx)
	} else if p.Driver() == "command" {
		base, e := p.(core.CanonicalURLer).CanonicalURL(ctx)
		if e != nil {
			return nil, e
		}
		if base == "" {
			log.Step("PUBLISH", p.ID(), "warning", "command has no public_url, cannot check publishing compatibility")
		} else {
			data, err = compat.ReadURL(ctx, base)
		}
	} else {
		return nil, fmt.Errorf("publisher cannot check compatibility")
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", compat.Path, err)
	}
	remote, err := compat.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %w", compat.Path, err)
	}
	current := compat.Current()

	if !remote.Allows(current.Format) {
		msg := fmt.Sprintf("published by Colophon %s (format %d), requires minimum_writer %d, running %s (format %d)", remote.Version, remote.Format, remote.MinimumWriter, running, current.Format)
		if !force {
			return nil, fmt.Errorf("%s. Upgrade Colophon or use --force-downgrade only if you accept possible data loss", msg)
		}
		log.Step("PUBLISH", p.ID(), "warning", "forcing incompatible downgrade: "+msg)
	} else if remote.Format > current.Format || compat.NewerRelease(remote.Version, running) {
		log.Step("PUBLISH", p.ID(), "warning", "site published by a newer compatible writer", "version", remote.Version, "format", remote.Format)
	}

	d := &Deployment{publisher: p, previous: data, raise: current.MinimumWriter > remote.MinimumWriter}
	if !partial {
		d.Manifest = remote.Next(running)
		if desc, ok := p.(compat.Describer); ok {
			desc.DescribeManifest(d.Manifest)
		}
	}
	return d, nil
}

// Deploy keeps the stricter minimum in effect while an incremental deployment
// is incomplete, including during orphan removal and public asset verification.
func (d *Deployment) Deploy(ctx context.Context, tree core.DeliveryTree, verify func() error) (core.Result, error) {
	var result core.Result
	var pending []byte
	writer, incremental := d.publisher.(ManifestWriter)
	if d.Manifest != nil {
		data, err := d.Manifest.Encode()
		if err != nil {
			return result, err
		}
		staged, err := compat.WithManifest(tree.FS, data)
		if err != nil {
			return result, err
		}
		if !incremental {
			tree.FS = staged
		} else if !bytes.Equal(data, d.previous) {
			if d.raise {
				if err := writer.WriteManifest(ctx, data); err != nil {
					return result, err
				}
			} else {
				pending = data
			}
		}
	}
	var err error
	if gp, ok := d.publisher.(core.TreePublisher); ok {
		result, err = gp.Push(ctx, tree)
	} else {
		result, err = Run(ctx, tree, d.publisher)
	}
	if err == nil && verify != nil {
		err = verify()
	}
	if err == nil && pending != nil {
		err = writer.WriteManifest(ctx, pending)
	}
	return result, err
}
