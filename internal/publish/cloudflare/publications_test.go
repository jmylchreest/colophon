package cloudflare

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type publicationTransport func(*http.Request) (*http.Response, error)

func (f publicationTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDeploymentProvenance(t *testing.T) {
	c := newAPIClient("test")
	c.hc.Transport = publicationTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseMultipartForm(4096); err != nil {
			t.Fatal(err)
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("commit_hash") != "abcd" || r.FormValue("commit_message") != "colophon-docs/refs/heads/main" || r.FormValue("branch") != "main" {
			t.Error(r.MultipartForm.Value)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"result":{"id":"1234"}}`))}, nil
	})
	if _, err := c.createDeployment(context.Background(), "account", "docs", "main", map[string]string{}, "", "abcd", "colophon-docs/refs/heads/main"); err != nil {
		t.Fatal(err)
	}
}

func TestPublishedHistory(t *testing.T) {
	var d deploymentInfo
	if err := json.Unmarshal([]byte(`{"environment":"production","url":"https://abcd.docs.pages.dev","deployment_trigger":{"metadata":{"branch":"main","commit_hash":"abcd","commit_message":"docs"}},"latest_stage":{"name":"deploy","status":"success"}}`), &d); err != nil {
		t.Fatal(err)
	}
	failed, preview, building, older, unknown := d, d, d, d, d
	failed.LatestStage.Status = "failure"
	preview.Environment = "preview"
	building.LatestStage.Name = "build"
	unknown.DeploymentTrigger.Metadata = nil
	older.URL = "https://1111.docs.pages.dev"
	d.CreatedOn = d.CreatedOn.AddDate(1, 0, 0)
	p := Publisher{branch: "main"}
	got := p.publications([]deploymentInfo{older, preview, failed, unknown, building, d})
	if len(got) != 2 || got[0].URL != d.URL || got[0].CommitHash != "abcd" || got[0].CommitMessage != "docs" {
		t.Fatal(got)
	}
}

func TestReadBranchManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/colophon.json" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request", r)
		}
		_, _ = w.Write([]byte("found"))
	}))
	defer srv.Close()
	c := newAPIClient("test")
	c.hc.Transport = publicationTransport(func(r *http.Request) (*http.Response, error) {
		body := "{}"
		if strings.HasSuffix(r.URL.Path, "/deployments") {
			body = fmt.Sprintf(`{"success":true,"result":[
 {"url":"invalid","created_on":"2026-01-02T00:00:00Z","deployment_trigger":{"metadata":{"branch":"other"}},"latest_stage":{"name":"deploy","status":"success"}},
 {"url":"invalid","created_on":"2025-01-01T00:00:00Z","deployment_trigger":{"metadata":{"branch":"preview"}},"latest_stage":{"name":"deploy","status":"success"}},
 {"url":%q,"created_on":"2026-01-01T00:00:00Z","deployment_trigger":{"metadata":{"branch":"preview"}},"latest_stage":{"name":"deploy","status":"success"}}]}`, srv.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	p := Publisher{branch: "preview", project: "docs", api: c}
	if b, err := p.ReadManifest(t.Context()); err != nil || string(b) != "found" {
		t.Fatal(string(b), err)
	}
}
