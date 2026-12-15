package cli

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

type testDestination struct {
	core.Publisher
	exists  bool
	creates int
	err     error
}

func (p *testDestination) InspectDestination(context.Context) (core.Destination, error) {
	return core.Destination{Name: "test", Exists: p.exists, Setup: "create"}, p.err
}
func (p *testDestination) Provision(context.Context) (bool, error) {
	p.creates++
	p.exists = true
	return true, nil
}
func (p *testDestination) CanonicalURL(context.Context) (string, error) { return "", nil }

func TestInspection(t *testing.T) {
	ctx := t.Context()
	existing := &testDestination{exists: true}
	missing := &testDestination{}
	targets := []deployTarget{{id: "storage", pub: missing}, {id: "site", pub: existing}}
	if err := (inspection{}).run(ctx, targets); err != nil {
		t.Fatal(err)
	}
	if err := (inspection{doctor: true}).run(ctx, targets); err == nil {
		t.Fatal("doctor missed absent bucket")
	}
	existing.err = errors.New("denied")
	apply := inspection{apply: true}
	if err := apply.run(ctx, targets); !errors.Is(err, existing.err) {
		t.Fatal(err)
	}
	if missing.creates != 0 || existing.creates != 0 {
		t.Fatal("unexpected mutation")
	}
	existing.err = nil
	for range 2 {
		if err := apply.run(ctx, targets); err != nil {
			t.Fatal(err)
		}
	}
	if missing.creates != 1 || existing.creates != 0 {
		t.Fatal("apply must only create missing resources once")
	}
	d := inspection{doctor: true, routes: map[string][]string{"storage": {""}}}
	if err := d.run(ctx, targets); err == nil {
		t.Fatal("expected missing public URL error")
	}
	d.routes["storage"] = []string{"https://127.0.0.1"}
	d.dns = true
	if err := d.run(ctx, targets); err != nil {
		t.Fatal(err)
	}
	if err := (&ProvisionCmd{Apply: true, Plan: true}).Run(); err == nil {
		t.Fatal("conflicting modes accepted")
	}
}

type urlOnly struct {
	core.Publisher
	url string
}

func (u urlOnly) CanonicalURL(context.Context) (string, error) { return u.url, nil }
func TestWebsiteSelection(t *testing.T) {
	cfg := &config.Config{Sites: []core.Site{{BaseURL: "https://fallback.example", Routing: []core.RouteRule{{Publisher: "assets", Match: "assets/**"}}}}}
	env := &config.Environment{Publish: []string{"assets", "web"}}
	targets := []deployTarget{{id: "assets", pub: urlOnly{url: "https://cdn.example"}}, {id: "web", pub: urlOnly{url: "https://web.example"}}}
	for _, web := range []string{"https://web.example", "https://fallback.example"} {
		base, routes := resolveBaseURLs(t.Context(), cfg, env, targets, false, "test", newLogger(false))
		if base != web || routes[0].BaseURL != "https://cdn.example" {
			t.Errorf("base %q routes %v", base, routes)
		}
		targets[1].pub = urlOnly{}
	}
	targets[1].pub = urlOnly{url: "https://[bad"}
	if err := (inspection{doctor: true, dns: true}).run(t.Context(), targets[1:]); err == nil {
		t.Error("manual provider URL was skipped")
	}
}
func TestFixPreview(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	original := "sites:\n  - id: demo\n    title: test\n    theme: default\npublishers:\n  - id: local\n    driver: local\n    path: ./dist\n"
	if err := os.WriteFile("colophon.yaml", []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false, false} {
		if err := (&DoctorCmd{Fix: true, DryRun: dry}).Run(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile("colophon.yaml")
		if (string(b) == original) != dry {
			t.Fatal(string(b))
		}
	}
}

func TestExplicitPrimary(t *testing.T) {
	cfg := &config.Config{}
	e := &config.Environment{Primary: "secondary", Publish: []string{"first", "secondary"}}
	ts := []deployTarget{{id: "first", pub: urlOnly{url: "https://a.example"}}, {id: "secondary", pub: urlOnly{url: "https://b.example"}}}
	got, _ := resolveBaseURLs(t.Context(), cfg, e, ts, false, "test", newLogger(false))
	if got != "https://b.example" {
		t.Fatal(got)
	}
}

func TestDoctorWebsiteFallback(t *testing.T) {
	cfg := &config.Config{Sites: []core.Site{{BaseURL: "https://[bad"}}}
	opts := newInspection(cfg, &config.Environment{})
	opts.doctor = true
	opts.dns = true
	if err := opts.run(t.Context(), []deployTarget{{id: "local", pub: urlOnly{}}}); err == nil {
		t.Error("site URL never checked")
	}
	if err := opts.run(t.Context(), []deployTarget{{id: "one", pub: urlOnly{url: "https://127.0.0.1"}}, {id: "two", pub: urlOnly{url: "https://127.0.0.2"}}}); err == nil {
		t.Error("ambiguous site URL")
	}
}

func TestSharedStorageCredentialsWarning(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "one")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "redacted")
	t.Setenv("R2_ACCESS_KEY_ID", "")
	t.Setenv("R2_SECRET_ACCESS_KEY", "")
	c := &config.Config{Publishers: []config.PublisherConfig{
		{ID: "a", Driver: "s3", Settings: map[string]any{"endpoint": "https://s3.example", "bucket": "bucket"}},
		{ID: "b", Driver: "cloudflare-r2", Settings: map[string]any{"account_id": "acct", "bucket": "bucket"}},
	}, Environments: []config.Environment{{Name: "deploy", Publish: []string{"a", "b"}}}}
	r := &report{}
	checkPublishers("", c, "deploy", r)
	if len(r.warns) != 1 || !strings.Contains(r.warns[0], "AWS_ACCESS_KEY_ID") || strings.Contains(r.warns[0], "redacted") {
		t.Fatal(r.warns)
	}
}

func TestDoctorUnresolvedLocalRoute(t *testing.T) {
	cfg := &config.Config{Sites: []core.Site{{Routing: []core.RouteRule{{Match: "assets/**", Publisher: "assets"}}}}, Publishers: []config.PublisherConfig{
		{ID: "assets", Driver: "local", Settings: map[string]any{"path": "dist"}},
		{ID: "web", Driver: "local", Settings: map[string]any{"path": "web"}},
	}, Environments: []config.Environment{{Name: "demo", Publish: []string{"assets"}}}}
	check := func() error { return inspectEnvironment(cfg, "demo", false, true, false) }
	if err := check(); err == nil {
		t.Error("no usable destination but doctor passed")
	}
	cfg.Environments[0].Publish = append(cfg.Environments[0].Publish, "web")
	if err := check(); err == nil {
		t.Error("inactive asset route missed")
	}
	cfg.Sites[0].Routing[0].BaseURL = "https://cdn.example.com"
	if err := check(); err != nil {
		t.Fatal(err)
	}
	cfg.Environments[0].Publish = []string{"web"}
	if err := check(); err != nil {
		t.Fatal(err)
	}
}
