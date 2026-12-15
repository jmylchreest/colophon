package cli

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
)

type providerTransport func(*http.Request) (*http.Response, error)

func (f providerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMixedProviders(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = providerTransport(func(r *http.Request) (*http.Response, error) {
		body := "{}"
		auth := r.Header.Get("Authorization")
		if r.Method == "HEAD" {
			want := "AWS"
			if strings.Contains(r.URL.Host, "cloudflarestorage") {
				want = "R2"
			} else if strings.Contains(r.URL.Host, "tigris") {
				want = "TIGRIS"
			}
			if !strings.Contains(auth, "Credential="+want+"/") {
				t.Errorf("wrong key for %s", want)
			}
		} else if strings.Contains(r.URL.Path, "/pages/") && auth != "Bearer pages" || strings.Contains(r.URL.Path, "/r2/") && auth != "Bearer r2" {
			t.Error("wrong API token")
		}
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/pages/") {
			body = `{"success":true,"result":{"subdomain":"test.pages.dev","production_branch":"main"}}`
		} else if r.Method == "GET" {
			body = `{"success":true,"result":{"domains":[{"domain":"assets.example.org","enabled":true}]}}`
		} else if r.Method != "HEAD" {
			return nil, fmt.Errorf("write blocked")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})
	for _, s := range []string{"AWS", "R2", "TIGRIS"} {
		t.Setenv(s+"_ACCESS_KEY_ID", s)
		t.Setenv(s+"_SECRET_ACCESS_KEY", "fake")
	}
	t.Setenv("CLOUDFLARE_API_TOKEN", "pages")
	t.Setenv("R2_API_TOKEN", "r2")
	for _, web := range []string{"cloudflare-pages", "github-pages", "git", "local", "command"} {
		for _, store := range []string{"cloudflare-r2", "s3", "tigris"} {
			c := &config.Config{
				Environments: []config.Environment{{Name: "test", Publish: []string{"web", "assets"}}},
				Sites:        []core.Site{{BaseURL: "https://fallback.example", Routing: []core.RouteRule{{Match: "assets/**", Publisher: "assets"}}}},
				Publishers: []config.PublisherConfig{
					{ID: "web", Driver: web, Settings: map[string]any{
						"project": "test", "account_id": "fake", "repo": "https://github.com/sample/sample.git",
						"path": "out", "command": []any{"never-run"}, "public_url": "https://web.example.org",
					}},
					{ID: "assets", Driver: store, Settings: map[string]any{"bucket": "test-assets", "account_id": "fake"}},
				},
			}
			if store != "cloudflare-r2" {
				c.Publishers[1].Settings["endpoint"] = "https://" + store + ".example"
				c.Publishers[1].Settings["public_url"] = "https://cdn.example.org"
			}
			e := &c.Environments[0]
			if err := inspectEnvironment(c, "test", false, true, false); err != nil {
				t.Errorf("%s/%s %v", web, store, err)
				continue
			}
			log := newLogger(false)
			ts, err := openTargets("", c, e, "test", log)
			if err != nil {
				t.Fatal(err)
			}
			base, rs := resolveBaseURLs(t.Context(), c, e, ts, false, "test", log)
			ts[0], ts[1] = ts[1], ts[0]
			rev, _ := resolveBaseURLs(t.Context(), c, e, ts, false, "test", log)
			want := "https://web.example.org"
			switch web {
			case "local":
				want = "https://fallback.example"
			case "cloudflare-pages":
				want = "https://test.pages.dev"
			}
			if base != want || rev != want || rs[0].BaseURL == "" {
				t.Errorf("%s/%s: site=%q reversed=%q route=%q", web, store, base, rev, rs[0].BaseURL)
			}
		}
	}
}
