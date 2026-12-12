// Command docversions writes an optional theme fragment for a production
// deployment. Git tags alone are not evidence that a manual was published.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"os"
	"regexp"
	"strings"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/publish/cloudflare"
)

//go:embed menu.html
var menu string

const marker = "colophon-docs/"

var (
	release = regexp.MustCompile(`^refs/tags/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	branch  = regexp.MustCompile(`^refs/heads/[a-zA-Z0-9][a-zA-Z0-9._/-]*$`)
	commit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func label(ref string) string {
	switch {
	case release.MatchString(ref):
		return strings.TrimPrefix(ref, "refs/tags/")
	case branch.MatchString(ref):
		return strings.TrimPrefix(ref, "refs/heads/")
	default:
		return ""
	}
}

type link struct{ Label, URL string }

func render(ref, project string, history []cloudflare.Publication) ([]byte, error) {
	current := label(ref)
	if current == "" {
		return nil, fmt.Errorf("unexpected publication ref %q", ref)
	}
	// Restrict links to deployment hosts in this project. Never emit a moving
	// alias, arbitrary API text or a template directive into the theme.
	host := regexp.MustCompile(`^https://[a-f0-9]+\.` + regexp.QuoteMeta(project) + `\.pages\.dev/?$`)
	seen := map[string]bool{ref: true}
	var links []link
	for _, item := range history {
		source, ok := strings.CutPrefix(item.CommitMessage, marker)
		name := label(source)
		if !ok || seen[source] || name == "" || !commit.MatchString(item.CommitHash) || !host.MatchString(item.URL) {
			continue
		}
		seen[source] = true
		links = append(links, link{name, strings.TrimRight(item.URL, "/") + "/"})
	}
	if len(links) == 0 {
		return nil, nil
	}
	t, err := template.New("menu").Parse(menu)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, struct {
		Current string
		Links   []link
	}{current, links})
	return buf.Bytes(), err
}

func run() error {
	cfg, err := config.Load("site")
	if err != nil {
		return err
	}
	cf, prod := cfg.Publisher("cf"), cfg.Environment("production")
	if cf == nil || prod == nil || cf.Driver != "cloudflare-pages" {
		return fmt.Errorf("missing documentation Pages target")
	}
	target := cf.Merged(prod.Overrides["cf"])
	p, err := cloudflare.New(cfg.Root, target)
	if err != nil {
		return err
	}
	history, err := p.(*cloudflare.Publisher).Publications(context.Background())
	if err != nil {
		return err
	}
	project, _ := target.Settings["project"].(string)
	body, err := render(os.Getenv("GITHUB_REF"), project, history)
	if err != nil {
		return err
	}
	return os.WriteFile("site/themes/docs/components/publications.html", body, 0644)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
