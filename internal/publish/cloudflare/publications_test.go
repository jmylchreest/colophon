package cloudflare

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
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
