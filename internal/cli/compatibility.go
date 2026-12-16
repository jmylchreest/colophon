package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish/compat"
)

type VersionCmd struct{}

func (*VersionCmd) Run() error {
	c := compat.Current()
	fmt.Printf("Colophon %s\nPublishing format: %d\nMinimum compatible publisher: %s (format %d)\n", resolveVersion(), c.Format, c.MinimumRelease(), c.MinimumWriter)
	return nil
}

func printCompatibility() error {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "FORMAT\tINTRODUCED\tMINIMUM_WRITER\tMINIMUM RELEASE\tREASON")
	for _, e := range compat.History() {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%d\t%s\t%s\n", e.Format, e.Introduced, e.MinimumWriter, e.MinimumRelease(), e.Reason)
	}
	return w.Flush()
}

// Preflight every requested environment before provisioning or deploying the first.
func (c *PublishCmd) preflight(ctx context.Context, root string, cfg *config.Config, log *clog.Logger) ([][]deployTarget, error) {
	groups := make([][]deployTarget, 0, len(c.Env))
	for _, name := range c.Env {
		env := cfg.Environment(name)
		if env == nil {
			return nil, unknownEnvErr(cfg, name)
		}
		targets, err := openTargets(root, cfg, env, name, log)
		if err != nil {
			return nil, err
		}
		if !env.Gated() || c.AllowPublish {
			for i := range targets {
				t := &targets[i]
				if err := c.checkTarget(ctx, t, log); err != nil {
					return nil, fmt.Errorf("environment %s publisher %s: %w", name, t.id, err)
				}
			}
		}
		groups = append(groups, targets)
	}
	return groups, nil
}

func (c *PublishCmd) checkTarget(ctx context.Context, t *deployTarget, log *clog.Logger) error {
	if c.mentionsOnly {
		_, whole := t.pub.(core.TreePublisher)
		if whole || t.driver == "cloudflare-pages" {
			return fmt.Errorf("partial publish would replace the whole deployment, use a full publish")
		}
	}
	var data []byte
	var err error
	if reader, ok := t.pub.(compat.Reader); ok {
		data, err = reader.ReadManifest(ctx)
	} else if t.driver == "command" {
		base, e := t.pub.(core.CanonicalURLer).CanonicalURL(ctx)
		if e != nil {
			return e
		}
		if base == "" {
			log.Step("PUBLISH", t.id, "warning", "command has no public_url, cannot check publishing compatibility")
		} else {
			data, err = compat.ReadURL(ctx, base)
		}
	} else {
		return fmt.Errorf("publisher cannot check compatibility")
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", compat.Path, err)
	}
	remote, err := compat.Decode(data)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", compat.Path, err)
	}
	current := compat.Current()
	running := resolveVersion()
	if !remote.Allows(current.Format) {
		msg := fmt.Sprintf("published by Colophon %s (format %d), requires minimum_writer %d, running %s (format %d)", remote.Version, remote.Format, remote.MinimumWriter, running, current.Format)
		if !c.ForceDowngrade {
			return fmt.Errorf("%s. Upgrade Colophon or use --force-downgrade only if you accept possible data loss", msg)
		}
		log.Step("PUBLISH", t.id, "warning", "forcing incompatible downgrade: "+msg)
	} else if remote.Format > current.Format || compat.NewerRelease(remote.Version, running) {
		log.Step("PUBLISH", t.id, "warning", "site published by a newer compatible writer", "version", remote.Version, "format", remote.Format)
	}
	if !c.mentionsOnly {
		t.manifest = remote.Next(running)
		if d, ok := t.pub.(compat.Describer); ok {
			d.DescribeManifest(t.manifest)
		}
	}
	return nil
}

func setProvenance(targets []deployTarget, cfg *config.Config, siteURL string) {
	if siteURL == "" || len(cfg.Sites) == 0 {
		return
	}
	for _, t := range targets {
		if m := t.manifest; m != nil {
			m.Site = siteURL
			m.Sitemap = strings.TrimRight(siteURL, "/") + "/sitemap.xml"
			m.Feeds = build.FeedURLs(cfg.Sites[0], siteURL)
		}
	}
}
