package r2

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/publish"
	"github.com/jmylchreest/colophon/internal/publish/compat"
	"github.com/jmylchreest/colophon/internal/publish/s3common"
)

func TestDescribeManifest(t *testing.T) {
	p := &Publisher{description: "blog.example.com assets", publicURL: "https://assets.example.com", s3: &s3common.Client{Bucket: "b"}}
	m := compat.SiteManifest{
		Generator: "colophon", Site: "https://blog.example.com", Sitemap: "https://blog.example.com/sitemap.xml",
		Feeds: map[string]string{"rss": "https://blog.example.com/rss.xml"},
	}
	p.DescribeManifest(&m)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	for _, want := range []string{
		`"generator": "colophon"`,
		`"site": "https://blog.example.com"`,
		`"sitemap": "https://blog.example.com/sitemap.xml"`,
		`"rss": "https://blog.example.com/rss.xml"`,
		`"description": "blog.example.com assets"`,
		`"bucket": "b"`,
		`"public_url": "https://assets.example.com"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("manifest missing %s\n%s", want, body)
		}
	}
}

// fakeStore is an in-memory S3-ish server: PUT stores the object's MD5, HEAD returns it as
// the ETag (so the publisher's skip-unchanged check works), and "/<bucket>" is the bucket.
type fakeStore struct {
	objects       map[string]string // path -> md5 hex
	bucketCreated bool
	auths         []string
}

func (f *fakeStore) handler(bucket string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.auths = append(f.auths, r.Header.Get("Authorization"))
		isBucket := r.URL.Path == "/"+bucket
		switch r.Method {
		case http.MethodHead:
			if isBucket {
				if f.bucketCreated {
					w.WriteHeader(http.StatusOK)
				} else {
					w.WriteHeader(http.StatusNotFound)
				}
				return
			}
			if etag, ok := f.objects[r.URL.Path]; ok {
				w.Header().Set("ETag", `"`+etag+`"`)
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case http.MethodGet: // ListObjectsV2
			if !isBucket {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			prefix := "/" + bucket + "/"
			var sb strings.Builder
			sb.WriteString(`<?xml version="1.0"?><ListBucketResult>`)
			for path, etag := range f.objects {
				fmt.Fprintf(&sb, `<Contents><Key>%s</Key><ETag>"%s"</ETag></Contents>`,
					strings.TrimPrefix(path, prefix), etag)
			}
			sb.WriteString(`<IsTruncated>false</IsTruncated></ListBucketResult>`)
			_, _ = w.Write([]byte(sb.String()))
		case http.MethodPut:
			if isBucket {
				f.bucketCreated = true
			} else {
				body, _ := io.ReadAll(r.Body)
				f.objects[r.URL.Path] = publish.MD5Hex(body)
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(f.objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
}

func newTestPublisher(t *testing.T) (*Publisher, *fakeStore) {
	t.Helper()
	store := &fakeStore{objects: map[string]string{}}
	srv := httptest.NewServer(store.handler("b"))
	t.Cleanup(srv.Close)
	p := &Publisher{
		id: "r2", deleteOrphaned: true,
		s3: &s3common.Client{Name: "r2", Bucket: "b", Endpoint: srv.URL, Region: "auto",
			AccessKey: "AKID", SecretKey: "secret", HTTPClient: srv.Client()},
	}
	return p, store
}

func TestProvisionCreatesMissingBucket(t *testing.T) {
	p, _ := newTestPublisher(t)
	created, err := p.Provision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Error("expected the missing bucket to be created")
	}
}

func TestProvisionSendsLocationHint(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNotFound) // bucket missing
			return
		}
		if r.URL.RawQuery == "cors=" { // the CORS PUT, not the CreateBucket PUT
			w.WriteHeader(http.StatusOK)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	p := &Publisher{id: "r2", location: "weur",
		s3: &s3common.Client{Name: "r2", Bucket: "b", Endpoint: srv.URL, Region: "auto",
			AccessKey: "AKID", SecretKey: "secret", HTTPClient: srv.Client()}}
	if _, err := p.Provision(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "<LocationConstraint>weur</LocationConstraint>") {
		t.Errorf("CreateBucket body missing location hint: %q", body)
	}
}

func TestRunUploadsSkipsAndDeletes(t *testing.T) {
	p, store := newTestPublisher(t)
	tree := fstest.MapFS{
		"index.html":             {Data: []byte("<h1>hi</h1>")},
		"posts/p/assets/cat.png": {Data: []byte("img-bytes")},
	}

	res, err := publish.Run(context.Background(), tree, p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Uploaded != 2 || res.Total != 2 {
		t.Errorf("first run: uploaded=%d total=%d, want 2/2", res.Uploaded, res.Total)
	}
	if _, ok := store.objects["/b/posts/p/assets/cat.png"]; !ok {
		t.Error("asset was not stored at its keyed path")
	}
	// Every request must carry a SigV4 Authorization header.
	for _, a := range store.auths {
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKID/") {
			t.Errorf("request not signed: %q", a)
		}
	}

	// Re-run unchanged: the listing reports the ETags, so nothing transfers or deletes.
	res, err = publish.Run(context.Background(), tree, p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Uploaded != 0 || res.Deleted != 0 || res.Total != 2 {
		t.Errorf("re-run: uploaded=%d deleted=%d total=%d, want 0/0/2", res.Uploaded, res.Deleted, res.Total)
	}

	// Drop a file from the tree: the orphaned object is deleted.
	smaller := fstest.MapFS{"index.html": {Data: []byte("<h1>hi</h1>")}}
	res, err = publish.Run(context.Background(), smaller, p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 1 || res.Total != 1 {
		t.Errorf("after removal: deleted=%d total=%d, want 1/1", res.Deleted, res.Total)
	}
	if _, ok := store.objects["/b/posts/p/assets/cat.png"]; ok {
		t.Error("orphaned object was not deleted")
	}
}

func TestNewRejectsBadBucket(t *testing.T) {
	_, err := New("", config.PublisherConfig{ID: "r2", Driver: "cloudflare-r2",
		Settings: map[string]any{"bucket": "Uppercase", "account_id": "acct"}})
	if err == nil {
		t.Error("New should reject an invalid bucket name")
	}
}

func TestDeployedRequiresCreds(t *testing.T) {
	p := &Publisher{id: "r2", s3: &s3common.Client{Bucket: "b", Endpoint: "https://x", Region: "auto"}}
	if _, _, err := p.Deployed(context.Background()); err == nil {
		t.Error("Deployed without credentials should error")
	}
}

func TestProvisionLeavesExistingBucketAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("unexpected write %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	p := &Publisher{s3: &s3common.Client{Bucket: "bucket", Endpoint: srv.URL, Region: "auto", AccessKey: "AKID", SecretKey: "secret", HTTPClient: srv.Client()}}
	if created, err := p.Provision(t.Context()); err != nil || created {
		t.Fatalf("created %v, error %v", created, err)
	}
}

func TestDiscoveryTokenSelection(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "shared")
	for dedicated, want := range map[string]string{"specific": "specific", "": "shared"} {
		t.Setenv("R2_API_TOKEN", dedicated)
		p, err := New("", config.PublisherConfig{Settings: map[string]any{"bucket": "bucket", "account_id": "acct"}})
		if err != nil {
			t.Fatal(err)
		}
		if p.(*Publisher).cf.token != want {
			t.Fatal("incorrect discovery credential source")
		}
	}
}
func TestDiscoveryFailureDoesNotExposeBucket(t *testing.T) {
	enabled := false
	p := r2Publisher(enableTracker(t, "invalid", "{}", &enabled), "")
	if err := r2EnablePublicAccess(t.Context(), p); err == nil || enabled {
		t.Fatal("failed discovery should stop public access setup")
	}
}
func TestStorageKeyPair(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "aws")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-secret")
	t.Setenv("R2_ACCESS_KEY_ID", "dedicated")
	t.Setenv("R2_SECRET_ACCESS_KEY", "")
	if _, secret, _ := publish.StorageKeys("R2"); secret != "" {
		t.Fatal("mixed provider credentials")
	}
	t.Setenv("R2_ACCESS_KEY_ID", "")
	if key, secret, _ := publish.StorageKeys("R2"); key != "aws" || secret != "aws-secret" {
		t.Fatal("missing fallback")
	}
}

func TestExplicitCredentials(t *testing.T) {
	t.Setenv("R2_API_TOKEN", "default")
	t.Setenv("MY_TOKEN", "explicit")
	t.Setenv("MY_ID", "access")
	t.Setenv("MY_SECRET", "secret")
	cfg := config.PublisherConfig{ID: "r", Driver: "cloudflare-r2", Settings: map[string]any{"bucket": "bucket", "account_id": "acct", "api_token": "{env:MY_TOKEN}", "access_key_id": "{env:MY_ID}", "secret_access_key": "{env:MY_SECRET}"}}
	v, err := New("", cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := v.(*Publisher)
	if p.cf.token != "explicit" || p.s3.AccessKey != "access" || p.s3.SecretKey != "secret" {
		t.Fatal("ignored explicit references")
	}
	t.Setenv("MY_TOKEN", "")
	if _, err := New("", cfg); err == nil {
		t.Fatal("fell back on empty reference")
	}
	cfg.Settings["api_token"] = "literal"
	if _, err := New("", cfg); err == nil {
		t.Fatal("accepted inline token")
	}
	delete(cfg.Settings, "api_token")
	delete(cfg.Settings, "secret_access_key")
	if _, err := New("", cfg); err == nil {
		t.Fatal("incomplete pair")
	}
}

func TestManagedAccessRequiresOptIn(t *testing.T) {
	t.Setenv("R2_API_TOKEN", "mock")
	for _, mode := range []string{"", "managed", "private", "bad"} {
		cfg := config.PublisherConfig{ID: "r", Driver: "cloudflare-r2", Settings: map[string]any{"bucket": "bucket", "account_id": "acct"}}
		if mode != "" {
			cfg.Settings["provision"] = map[string]any{"public_access": mode}
		}
		v, err := New("", cfg)
		if mode == "bad" {
			if err == nil {
				t.Error("accepted invalid policy")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		p := v.(*Publisher)
		if p.managed != (mode == "managed") {
			t.Error("wrong exposure policy")
		}
	}
}

func TestRepublishAudioSidecarMissingAfterList(t *testing.T) {
	p, store := newTestPublisher(t)
	tree := fstest.MapFS{
		"reading.mp3":      {Data: []byte("recording")},
		"reading.mp3.json": {Data: []byte(`{"sha256":"digest"}`)},
	}
	// The fake store lists both ETags but returns 404 for an object GET.
	// Repair only the JSON while leaving the matching audio untouched.
	for key, file := range tree {
		store.objects["/b/"+key] = publish.MD5Hex(file.Data)
	}
	res, err := publish.Run(t.Context(), tree, p)
	if err != nil || res.Uploaded != 1 || res.Bytes != int64(len(tree["reading.mp3.json"].Data)) {
		t.Fatalf("repair: %+v, error=%v", res, err)
	}
}
