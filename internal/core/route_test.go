package core

import "testing"

func assetsRoute() []RouteRule {
	return []RouteRule{{Match: "**/assets/**", Publisher: "r2", BaseURL: "https://cdn.example.com/"}}
}

func TestRouterAssetURL(t *testing.T) {
	r := NewRouter(assetsRoute(), []string{"cf", "r2"})
	if got := r.AssetURL("posts/hi/assets/x.png"); got != "https://cdn.example.com/posts/hi/assets/x.png" {
		t.Errorf("AssetURL = %q", got)
	}
	if got := r.AssetURL("posts/hi/index.html"); got != "" {
		t.Errorf("non-asset should not route, got %q", got)
	}
}

func TestRouterKeepPartition(t *testing.T) {
	r := NewRouter(assetsRoute(), []string{"cf", "r2"})
	cases := []struct {
		pub, path string
		want      bool
	}{
		{"cf", "posts/hi/index.html", true},    // default publisher gets unrouted
		{"cf", "posts/hi/assets/x.png", false}, // ...but not routed files
		{"r2", "posts/hi/assets/x.png", true},  // route target gets its files
		{"r2", "posts/hi/index.html", false},   // ...but not the rest
	}
	for _, c := range cases {
		if got := r.Keep(c.pub, c.path); got != c.want {
			t.Errorf("Keep(%q, %q) = %v, want %v", c.pub, c.path, got, c.want)
		}
	}
}

func TestRouterInactiveWithoutBaseURL(t *testing.T) {
	r := NewRouter([]RouteRule{{Match: "**/assets/**", Publisher: "r2"}}, []string{"r2"}) // no base_url
	if r.Active() {
		t.Error("route without base_url should be inactive")
	}
	if !r.Keep("cf", "posts/assets/x.png") {
		t.Error("inactive routing should keep every file for every publisher")
	}
	if r.AssetURL("posts/assets/x.png") != "" {
		t.Error("inactive routing should not rewrite URLs")
	}
}

func TestRouterInactiveWhenTargetNotDeploying(t *testing.T) {
	// r2 owns the route but only cf is deploying — routing must not strip the assets.
	r := NewRouter(assetsRoute(), []string{"cf"})
	if r.Active() {
		t.Error("route should be inert when its target publisher is not deploying")
	}
	if !r.Keep("cf", "posts/assets/x.png") {
		t.Error("cf should keep the asset (co-located) when r2 is not deploying")
	}
	if r.AssetURL("posts/assets/x.png") != "" {
		t.Error("no rewrite when the route target is not deploying")
	}
}

func TestGlobMatching(t *testing.T) {
	r := NewRouter([]RouteRule{{Match: "img/*.png", Publisher: "r2", BaseURL: "https://c/"}}, []string{"r2"})
	if r.AssetURL("img/a.png") == "" {
		t.Error("img/a.png should match img/*.png")
	}
	if r.AssetURL("img/sub/a.png") != "" {
		t.Error("single * must not cross a slash")
	}
}

// "**/x/**" must match x at the root, not only when nested under another directory.
func TestGlobDoubleStarMatchesRoot(t *testing.T) {
	r := NewRouter([]RouteRule{{Match: "**/assets/**", Publisher: "r2", BaseURL: "https://c/"}}, []string{"r2"})
	for _, p := range []string{"assets/generated/foo.wav", "posts/assets/x.png"} {
		if r.AssetURL(p) == "" {
			t.Errorf("%q should match **/assets/**", p)
		}
	}
	if r.AssetURL("index.html") != "" {
		t.Error("index.html should not match **/assets/**")
	}
}

func TestRouterKeepsRecordingAndSidecarTogether(t *testing.T) {
	r := NewRouter([]RouteRule{
		{Match: "**/*.json", Publisher: "metadata", BaseURL: "https://metadata.example"},
		{Match: "**/*.ogg", Publisher: "audio", BaseURL: "https://audio.example"},
	}, []string{"audio", "metadata", "pages"})
	for _, audio := range []string{
		"assets/generated/example.ogg", "post/reading.wav", "chapter.MP3", "x.m4a", "y.oga", "z.aac", "a.opus", "b.flac",
	} {
		meta := audio + ".json"
		if !AudioSidecarPath(meta) {
			t.Errorf("unrecognised sidecar %s", meta)
		}
		want := ""
		if url := r.AssetURL(audio); url != "" {
			want = url + ".json"
		}
		if got := r.AssetURL(meta); got != want {
			t.Errorf("AssetURL(%q) = %q, want %q", meta, got, want)
		}
		for _, pub := range []string{"audio", "metadata", "pages"} {
			if r.Keep(pub, audio) != r.Keep(pub, meta) {
				t.Errorf("routing split %s and its sidecar on %s", audio, pub)
			}
		}
	}
	if !AudioSidecarPath("Reading.WAV.JSON") {
		t.Error("case-insensitive filesystems can expose a sidecar through another spelling")
	}
	for _, file := range []string{"feed.json", "nested/b.mp3/articles.json", "x.ogg.json.json", "foo.wav", "icon.png.json"} {
		if AudioSidecarPath(file) {
			t.Errorf("unrelated file marked as an audio sidecar: %s", file)
		}
	}
	if !r.Keep("metadata", "feed.json") || r.Keep("pages", "feed.json") || r.AssetURL("feed.json") != "https://metadata.example/feed.json" {
		t.Error("unrelated JSON lost its normal routing")
	}
}
