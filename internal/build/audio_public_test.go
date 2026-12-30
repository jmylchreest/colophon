package build

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

const privateReadingMeta = `{"provider":"command","model":"local","voice":"","prompt":"private transcript","secret":"private key","source_sha256":"private checksum","extra":{"client":"private client"},"peaks":[0,0.4,1]}`

func TestPublicAudioSidecar(t *testing.T) {
	t.Run("attachment", func(t *testing.T) {
		root, out := t.TempDir(), t.TempDir()
		cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}}}
		dir := filepath.Join(root, "content")
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		// The same recording can also appear as an inline player.
		mustWrite(t, filepath.Join(dir, "post.md"), "---\ntitle: Demo\naudio_file: clip.wav\n---\n![Audio](clip.wav)\n")
		mustWrite(t, filepath.Join(dir, "clip.wav"), string(wavBytes()))
		mustWrite(t, filepath.Join(dir, "clip.wav.json"), privateReadingMeta)
		if _, err := Run(cfg, Options{OutDir: out, Publishers: []string{"web", "store"}, Routes: []core.RouteRule{{Match: "**/*.wav", Publisher: "store", BaseURL: "https://cdn.example"}}}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(read(t, filepath.Join(out, "post/index.html")), "https://cdn.example/post/clip.wav") {
			t.Fatal("attached reading did not use its routed URL")
		}
		want := fmt.Sprintf(`{"sha256":"%x","peaks":[0,0.4,1]}`, sha256.Sum256(wavBytes()))
		if got := read(t, filepath.Join(out, "post/clip.wav.json")); got != want {
			t.Errorf("public sidecar = %s, want %s", got, want)
		}
		if read(t, filepath.Join(dir, "clip.wav.json")) != privateReadingMeta {
			t.Error("changed the author's original metadata")
		}
	})
	for _, tc := range []struct {
		name, source, output string
		data                 []byte
	}{
		{"native mp3", "mp3", "source", append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...)},
		{"silent wav", "wav", "wav", encodeWAV(make([]int16, 300), 16000)},
		{"fallback", "wav", "ogg", wavBytes()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, j := speechJob(t, tc.source, tc.output)
			output := j.outPath
			if tc.name == "fallback" {
				j.untimedCache = filepath.Join(j.rs.cacheDir, "earlier.ogg")
				prev := filepath.Join(j.rs.cacheDir, "earlier.wav")
				mustWrite(t, prev, string(tc.data))
				mustWrite(t, prev+".json", privateReadingMeta)
				output = genOutDir + "/earlier.ogg"
				ar.generateAI = false
			} else {
				withSpeechGen(j.rs, &nativeSpeech{result: generate.SpeechResult{Source: tc.source, Bytes: tc.data}})
			}
			writes := map[string][]byte{}
			if err := ar.run(func(name string, b []byte) error { writes[name] = b; return nil }, time.Now()); err != nil {
				t.Fatal(err)
			}
			if tc.name == "fallback" {
				ogg := writes[output]
				if len(writes) != 2 || len(decodeOpus(ogg)) == 0 || len(parsePeaks(writes[output+".json"])) == 0 {
					t.Fatal("fallback must deliver only Opus and its sidecar")
				}
				var meta map[string]json.RawMessage
				if err := json.Unmarshal(writes[output+".json"], &meta); err != nil || len(meta) != 2 || string(meta["sha256"]) != fmt.Sprintf("%q", audioDigest(ogg)) {
					t.Fatal("unexpected public fallback metadata")
				}
				if read(t, filepath.Join(j.rs.cacheDir, "earlier.wav")) != string(tc.data) {
					t.Fatal("changed private WAV fallback")
				}
				return
			}
			want := fmt.Sprintf(`{"sha256":"%x"}`, sha256.Sum256(tc.data))
			if len(writes) != 2 || string(writes[output]) != string(tc.data) || string(writes[output+".json"]) != want {
				t.Errorf("expected just %s and its public sidecar %s, got sidecar %s", output, want, writes[output+".json"])
			}
		})
	}
}

func TestPublicAudioSidecarForTranscodedReading(t *testing.T) {
	ar, job := speechJob(t, "wav", "ogg")
	ar.generateAI = false
	wav := strings.TrimSuffix(job.cache, ".ogg") + ".wav"
	mustWrite(t, wav, string(wavBytes()))
	mustWrite(t, wav+".json", privateReadingMeta)
	writes := make(map[string][]byte)
	for range 2 {
		// Check both the first conversion and the later Ogg cache hit.
		job.attempted = false
		clear(writes)
		if err := ar.run(func(name string, b []byte) error { writes[name] = b; return nil }, time.Now()); err != nil {
			t.Fatal(err)
		}
		ogg := writes[job.outPath]
		if len(writes) != 2 || len(decodeOpus(ogg)) == 0 {
			t.Fatal("expected just the Opus recording and its public JSON")
		}
		var data map[string]json.RawMessage
		public := writes[job.outPath+".json"]
		if err := json.Unmarshal(public, &data); err != nil {
			t.Fatal(err)
		}
		if len(data) != 2 || string(data["sha256"]) != fmt.Sprintf(`"%x"`, sha256.Sum256(ogg)) || len(parsePeaks(public)) == 0 {
			t.Errorf("unexpected fields in the Opus public sidecar: %s", public)
		}
		if !strings.Contains(read(t, job.cache+".json"), "private key") {
			t.Error("expected private metadata retained in the local cache")
		}
	}
}

func TestPublicAudioPeaksRejectInvalidValues(t *testing.T) {
	for _, bad := range []string{`null`, `-1`, `1.01`, `"private"`, `1e400`, `{"secret":0.4}`} {
		if got := parsePeaks([]byte(`{"peaks":[0,` + bad + `,1]}`)); got != nil {
			t.Errorf("accepted unsupported peak %s as %v", bad, got)
		}
	}
}

func TestPublicAudioPreventsRawSidecarCopies(t *testing.T) {
	for _, tc := range []struct{ name, front, body string }{
		{"overwrite", "audio_file: clip.wav", "![metadata](clip.wav.json)"},
		{"inline only", "", "![metadata](clip.wav.json)"},
		{"download", "attachments:\n  - path: clip.wav.json\n    show_source: true", "Text"},
		{"recording", "audio_file: clip.wav.json", "Text"},
		{"alias", "", "![metadata](picture.png)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, out := t.TempDir(), t.TempDir()
			cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}}}
			dir := filepath.Join(root, "content")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(dir, "post.md"), "---\ntitle: Demo\n"+tc.front+"\n---\n"+tc.body+"\n")
			mustWrite(t, filepath.Join(dir, "clip.wav"), string(wavBytes()))
			mustWrite(t, filepath.Join(dir, "clip.wav.json"), privateReadingMeta)
			if tc.name == "alias" {
				if err := os.Symlink("clip.wav.json", filepath.Join(dir, "picture.png")); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Run(cfg, Options{OutDir: out}); err == nil || !strings.Contains(err.Error(), "audio sidecar") {
				t.Fatalf("expected to reject raw audio sidecar copy, got %v", err)
			}
			for _, name := range []string{"clip.wav.json", "picture.png"} {
				if p := filepath.Join(out, "post", name); fileExists(p) && strings.Contains(read(t, p), "private key") {
					t.Fatalf("private metadata leaked through %s", name)
				}
			}
		})
	}
}

func TestSpeechCacheIsolation(t *testing.T) {
	for _, tc := range []struct{ name, cache, output, dest, override, link, target string }{
		{name: "custom build", cache: "out/private", output: "out"},
		{name: "default build during publish", cache: "public/assets", output: ".colophon/build/staging"},
		{name: "old environment", cache: ".colophon/build/removed"},
		{name: "preview", cache: ".colophon/serve/preview"},
		{name: "local publisher", cache: "dist/private", dest: "dist"},
		{name: "output under cache", cache: "cache", dest: "cache/dist"},
		{name: "environment override", cache: "staging", dest: "dist", override: "staging"},
		{name: "linked publisher parent", cache: "cache", dest: "shared/new", link: "shared", target: "cache"},
		{name: "linked cache parent", cache: "shared/private", dest: "dist", link: "shared", target: "dist"},
		{name: "cache link under output", cache: "dist/private", dest: "dist", link: "dist/private", target: "../backup"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo"}}}
			cfg.Generation.Speech = core.SpeechGen{Provider: "command", Model: "test", Profiles: map[string]core.SpeechGen{
				"other": {OutputDir: tc.cache},
			}}
			if tc.dest != "" {
				cfg.Publishers = []config.PublisherConfig{{ID: "storage", Driver: "local", Settings: map[string]any{"path": tc.dest, "delete_orphaned": false}}}
				cfg.Environments = []config.Environment{{Name: "staging", Publish: []string{"storage"}}}
				if tc.override != "" {
					cfg.Environments[0].Overrides = map[string]map[string]any{"storage": {"path": tc.override}}
				}
			}
			if tc.link != "" {
				link := filepath.Join(root, tc.link)
				if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(filepath.Dir(link), tc.target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(tc.target, link); err != nil {
					t.Fatal(err)
				}
			}
			dir := filepath.Join(root, tc.cache)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			master := filepath.Join(dir, "original.wav")
			mustWrite(t, master, string(wavBytes()))
			mustWrite(t, master+".json", privateReadingMeta)
			out := filepath.Join(root, "public")
			if tc.output != "" {
				out = filepath.Join(root, tc.output)
			}
			if _, err := Run(cfg, Options{OutDir: out}); err == nil || !strings.Contains(err.Error(), "speech cache") {
				t.Fatalf("expected incompatible speech cache, got %v", err)
			}
			if fileExists(filepath.Join(out, "index.html")) || read(t, master) != string(wavBytes()) || read(t, master+".json") != privateReadingMeta {
				t.Fatal("modified output or private cache before checking paths")
			}
		})
	}
}

func TestPublicAudioRejectsThemeAliases(t *testing.T) {
	for _, tc := range []struct{ name, target string }{
		{"metadata.json", "clip.wav.json"},
		{"favicon.svg", "clip.wav.json"},
		{"source.bin", "clip.wav"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, out := t.TempDir(), t.TempDir()
			cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo"}}}
			theme := filepath.Join(root, "themes", "press")
			if err := os.MkdirAll(theme, 0755); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(root, "clip.wav"), string(wavBytes()))
			mustWrite(t, filepath.Join(root, "clip.wav.json"), privateReadingMeta)
			if err := os.Symlink(filepath.Join(root, tc.target), filepath.Join(theme, tc.name)); err != nil {
				t.Fatal(err)
			}
			if _, err := Run(cfg, Options{OutDir: out}); err == nil || !strings.Contains(err.Error(), "audio") {
				t.Fatalf("expected private audio rejection, got %v", err)
			}
			if fileExists(filepath.Join(out, tc.name)) {
				t.Fatal("copied private recording or metadata")
			}
		})
	}
}

func TestPublicAudioReservations(t *testing.T) {
	for _, name := range []string{"clip.wav", "clip.wav.json", "alias.css", "alias/clip.wav"} {
		t.Run(name, func(t *testing.T) {
			root, out := t.TempDir(), t.TempDir()
			cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo"}}}
			content, theme := filepath.Join(root, "content"), filepath.Join(root, "themes", "press", "post")
			for _, dir := range []string{content, filepath.Dir(filepath.Join(theme, name))} {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			mustWrite(t, filepath.Join(content, "post.md"), "---\ntitle: Demo\naudio_file: clip.wav\n---\nText.\n")
			mustWrite(t, filepath.Join(content, "clip.wav"), string(wavBytes()))
			mustWrite(t, filepath.Join(theme, name), "conflicting theme asset")
			if strings.HasPrefix(name, "alias") {
				if err := os.Mkdir(filepath.Join(out, "post"), 0755); err != nil {
					t.Fatal(err)
				}
				link, target := name, "clip.wav"
				if name == "alias/clip.wav" {
					link, target = "alias", "."
				}
				if err := os.Symlink(target, filepath.Join(out, "post", link)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Run(cfg, Options{OutDir: out}); err == nil {
				t.Fatal("expected recording collision")
			}
			if read(t, filepath.Join(out, "post", name)) == "conflicting theme asset" {
				t.Fatal("theme overwrote the public recording or checksum")
			}
		})
	}
}

func TestSpeechCacheDanglingAlias(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo"}}}
	cfg.Generation.Speech = core.SpeechGen{Provider: "command", Model: "test", OutputDir: "cache"}
	if err := os.Symlink("cache", filepath.Join(root, "public")); err != nil {
		t.Fatal(err)
	}
	if err := CheckAudioPrivacy(cfg, ""); err == nil || !strings.Contains(err.Error(), "speech cache") {
		t.Fatalf("expected unresolved output directory error, got %v", err)
	}
}

func TestPublicAudioStaleOutputLink(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	cfg := &config.Config{Root: root, Sites: []core.Site{{Title: "Demo"}}}
	content := filepath.Join(root, "content")
	if err := os.Mkdir(content, 0755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(content, "post.md"), "---\ntitle: Demo\naudio_file: clip.wav\n---\nText.\n")
	mustWrite(t, filepath.Join(content, "clip.wav"), string(wavBytes()))
	if err := os.Mkdir(filepath.Join(out, "post"), 0755); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(content, "clip.wav.json")
	mustWrite(t, private, privateReadingMeta)
	if err := os.Symlink(private, filepath.Join(out, "post", "clip.wav.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(cfg, Options{OutDir: out}); err == nil || read(t, private) != privateReadingMeta {
		t.Fatalf("unsafe sidecar write via output link, got %v", err)
	}
}

func TestSharedImageCacheProtectsAudio(t *testing.T) {
	for _, tc := range []struct {
		name, ext string
		fresh     bool
	}{
		{"WAV under image stem", ".wav", false},
		{"image alias", ".png", false},
		{"refresh image alias", ".png", true},
		{"refresh metadata alias", ".png.json", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			gr := newGenResolver(core.ImageGen{Provider: "minimax", OutputDir: dir}, "", dir, "", tc.fresh, nil)
			withImageGen(gr.resolve(""), &fakeImageGen{bytes: testPrint(t)})
			job := gr.note("gen:Birds", "")
			file := filepath.Join(dir, job.stem+tc.ext)
			private := filepath.Join(dir, "clip.wav.json")
			mustWrite(t, private, privateReadingMeta)
			if tc.ext == ".wav" {
				mustWrite(t, file, string(wavBytes()))
			} else if err := os.Symlink(private, file); err != nil {
				t.Fatal(err)
			}
			err := gr.ensure(tc.fresh, nil, time.Now())
			if tc.fresh {
				if err == nil || read(t, private) != privateReadingMeta {
					t.Fatal("refresh wrote through an image cache alias")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := publishGeneratedImages(func(name string, data []byte) error {
				t.Errorf("generated image %q published %d private bytes", name, len(data))
				return nil
			}, gr, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}
