package publish

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

func TestVerifyAssets(t *testing.T) {
	var attempts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad.webp":
			_, _ = w.Write([]byte("<html>error</html>"))
		case "/retry.mp3":
			if attempts.Add(1) == 1 {
				w.WriteHeader(503)
				return
			}
			_, _ = w.Write([]byte("audio"))
		case "/empty":
			w.WriteHeader(200)
		default:
			_, _ = w.Write([]byte("waveform"))
		}
	}))
	defer s.Close()
	for _, name := range []string{"bad.webp", "empty", "retry.mp3", "peaks.json"} {
		n, err := VerifyAssets(t.Context(), fstest.MapFS{name: &fstest.MapFile{}}, func(p string) string { return s.URL + "/" + p })
		if name == "bad.webp" || name == "empty" {
			if err == nil {
				t.Fatalf("accepted %s", name)
			}
		} else if err != nil || n != 1 {
			t.Fatalf("%s: %d, %v", name, n, err)
		}
	}
	if attempts.Load() != 2 {
		t.Fatal("missing retry")
	}
}

func TestVerifyPublicAudioSidecar(t *testing.T) {
	const name = "reading.wav.json"
	want := `{"peaks":[` + strings.Repeat("0,", 300) + `1],"sha256":"digest"}`
	var stale atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			t.Error("audio sidecar was sampled")
		}
		body := want
		if stale.Load() {
			body = strings.Replace(body, "digest", "secret", 1)
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	verify := func() error {
		_, err := VerifyAssets(t.Context(), fstest.MapFS{name: {Data: []byte(want)}}, func(p string) string { return server.URL + "/" + p })
		return err
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	stale.Store(true)
	if err := verify(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("expected a mismatch without remote data, got %v", err)
	}
}
