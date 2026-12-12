package publish

import (
	"net/http"
	"net/http/httptest"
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
