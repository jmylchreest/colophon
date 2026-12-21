// Command docversions assembles the current manual and release guides into one static site.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/publish"
	"github.com/jmylchreest/colophon/internal/publish/cloudflare"
	"github.com/jmylchreest/colophon/internal/publish/compat"
	_ "github.com/jmylchreest/colophon/internal/source/mddir"
)

//go:embed menu.html
var menu string

type edition struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	Commit string `json:"commit"`
}

var entry = regexp.MustCompile(`^(v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)) ([0-9a-f]{40})$`)

// snapshots.sh lists reachable stable tags in descending version order.
func versions(head, manifest string) (edition, []edition, error) {
	root := edition{"main", "/", head}
	var links []edition
	for line := range strings.Lines(manifest) {
		m := entry.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if m == nil {
			return edition{}, nil, fmt.Errorf("invalid manual snapshot %q", line)
		}
		links = append(links, edition{m[1], "/v/" + m[1][1:] + "/", m[5]})
	}
	if len(links) > 0 && links[0].Commit == head {
		root.Label = links[0].Label
	} else {
		links = append([]edition{root}, links...)
	}
	return root, links, nil
}

func render(current string, links []edition) ([]byte, error) {
	if len(links) < 2 {
		return nil, nil
	}
	t, err := template.New("menu").Parse(menu)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, struct {
		Current string
		Links   []edition
	}{current, links})
	return buf.Bytes(), err
}

const output = "site/public"
const fragment = "site/themes/docs/components/publications.html"

func buildEdition(e edition, links []edition) error {
	cfg, err := config.Load("site")
	if err != nil {
		return err
	}
	if e.URL != "/" {
		// The Git-backed example has its own version tree at /docs/. Avoid
		// indexing every version of that example inside every release.
		cfg.Sites[0].Documentation = nil
		cfg.Sources = []config.SourceConfig{{ID: "content", Driver: "md-dir", Settings: map[string]any{"path": filepath.Join(".editions", e.Commit, "content")}}}
	}
	body, err := render(e.Label, links)
	if err != nil {
		return err
	}
	if err = os.WriteFile(fragment, body, 0644); err != nil {
		return err
	}
	dir := filepath.Join(output, e.URL)
	_, err = build.Run(cfg, build.Options{Edition: e.Label, Env: "production", OutDir: dir, BaseURL: strings.TrimRight(cfg.Sites[0].BaseURL, "/") + e.URL})
	if err != nil {
		return err
	}
	for _, p := range []string{"index.html", "cli/index.html", "start/index.html"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			return err
		}
	}
	return nil
}

func assemble() (err error) {
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	manifest, err := os.ReadFile("site/.editions/editions")
	if err != nil {
		return err
	}
	root, links, err := versions(strings.TrimSpace(string(head)), string(manifest))
	if err != nil {
		return err
	}
	defer func() {
		if cleanup := os.Remove(fragment); err == nil {
			err = cleanup
		}
	}()
	// Build the root first because each build cleans its output directory.
	if err := buildEdition(root, links); err != nil {
		return err
	}
	for _, e := range links {
		if e.URL == "/" {
			continue
		}
		fmt.Println("Rendering", e.Label)
		if err := buildEdition(e, links); err != nil {
			return fmt.Errorf("%s: %w", e.Label, err)
		}
	}
	index, err := json.MarshalIndent(links, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(output+"/versions.json", index, 0644)
}

// Deploy the assembled tree once. A fresh single-site build would drop the archives.
func deploy() error {
	cfg, err := config.Load("site")
	if err != nil {
		return err
	}
	cf, prod := cfg.Publisher("cf"), cfg.Environment("production")
	if cf == nil || prod == nil || cf.Driver != "cloudflare-pages" {
		return fmt.Errorf("missing documentation Pages target")
	}
	p, err := cloudflare.New(cfg.Root, cf.Merged(prod.Overrides["cf"]))
	if err != nil {
		return err
	}
	if _, err := os.Stat(output + "/versions.json"); err != nil {
		return err
	}
	return publishManual(context.Background(), cfg, p)
}

func publishManual(ctx context.Context, cfg *config.Config, p core.Publisher) error {
	deployment, err := publish.Preflight(ctx, p, compat.BuildVersion(), false, false, clog.New(clog.Options{}))
	if err != nil {
		return err
	}
	if len(cfg.Sites) > 0 {
		deployment.Manifest.Site = cfg.Sites[0].BaseURL
	}
	result, err := deployment.Deploy(ctx, core.DeliveryTree{FS: os.DirFS(output)}, nil)
	if err == nil {
		fmt.Println(result.URL)
	}
	return err
}

func main() {
	allow := flag.Bool("allow-publish", false, "deploy the previously assembled production tree")
	flag.Parse()
	run := assemble
	if *allow {
		run = deploy
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
