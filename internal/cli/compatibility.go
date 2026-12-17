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
	"github.com/jmylchreest/colophon/internal/publish"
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
				t.deployment, err = publish.Preflight(ctx, t.pub, resolveVersion(), c.ForceDowngrade, c.mentionsOnly, log)
				if err != nil {
					return nil, fmt.Errorf("environment %s publisher %s: %w", name, t.id, err)
				}
			}
		}
		groups = append(groups, targets)
	}
	return groups, nil
}

func setProvenance(targets []deployTarget, cfg *config.Config, siteURL string) {
	if siteURL == "" || len(cfg.Sites) == 0 {
		return
	}
	for _, t := range targets {
		if m := t.deployment.Manifest; m != nil {
			m.Site = siteURL
			m.Sitemap = strings.TrimRight(siteURL, "/") + "/sitemap.xml"
			m.Feeds = build.FeedURLs(cfg.Sites[0], siteURL)
		}
	}
}
