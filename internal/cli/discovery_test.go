package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func discoveryFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for file, data := range map[string]string{
		"sitemap.xml": "<urlset><url><loc>https://example.org/blog/</loc></url></urlset>",
		"robots.txt":  "Sitemap: https://example.org/blog/sitemap.xml",
		"404.html":    "missing",
		"index.html":  `<title>Test</title><meta name="description" content="abc"><meta property="og:image" content="pic"><link rel="canonical" href="https://example.org/blog/"><h1>Test</h1>`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
func TestSEOAudit(t *testing.T) {
	dir := discoveryFixture(t)
	r := new(report)
	checkSEO(dir, r)
	if len(r.errs)+len(r.warns) != 0 {
		t.Fatal(r)
	}
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<meta name="robots" content="noindex">`), 0644)
	checkSEO(dir, r)
	if len(r.errs) != 3 || len(r.warns) != 3 {
		t.Fatal(r)
	}
}

func TestIndexNowChanges(t *testing.T) {
	dir := discoveryFixture(t)
	const home = "https://example.org/blog/"
	state := filepath.Join(t.TempDir(), "history.json")
	for _, bad := range []struct{ url, key string }{{home, "../badkey"}, {"https://other.org/", "12345678"}} {
		if _, err := prepareIndex(dir, bad.url, bad.key, state); err == nil {
			t.Fatal("accepted invalid plan")
		}
	}
	plan, err := prepareIndex(dir, home, "abcdefgh", state)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "abcdefgh.txt")); string(data) != "abcdefgh" {
		t.Fatal("missing key")
	}
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Host, Key, KeyLocation string
			URLList                []string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Host != "example.org" || body.Key != "abcdefgh" || body.KeyLocation != home+"abcdefgh.txt" || len(body.URLList) != 1 || body.URLList[0] != home {
			t.Errorf("unexpected submission %+v", body)
		}
		calls++
		if calls == 1 {
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(202)
	}))
	defer server.Close()
	if _, err = plan.notify(t.Context(), server.URL); err == nil {
		t.Fatal("missed rejection")
	}
	for i, want := range []int{1, 0, 1, 1} {
		if i == 2 {
			plan.pages[home] = "changed"
		}
		if i == 3 {
			delete(plan.pages, home)
		}
		if got, e := plan.notify(t.Context(), server.URL); got != want || e != nil {
			t.Fatalf("%d: %d %v", i, got, e)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}
