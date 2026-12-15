package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

func TestPreviewImageLifecycle(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Root: root, Sources: []config.SourceConfig{{ID: "local", Driver: "md-dir", Settings: map[string]any{"path": "."}}}, Sites: []core.Site{{Title: "Demo", BaseURL: "https://test.invalid/"}}}
	cfg.Generation.Image = variantConfig(cache)
	cfg.Generation.Image.SystemPrompt = "House"
	gr := newGenResolver(cfg.Generation.Image, "", "", "House", false, nil)
	const ref = "gen:Books?variants=paper,blue-hour"
	j := gr.note(ref, "")
	master := filepath.Join(cache, j.stem+".png")
	mustWrite(t, master, string(testPrint(t)))
	writeMaster := func(prompt string) string {
		name := filepath.Join(cache, generate.Stem("", "", prompt, "", nil)+".png")
		mustWrite(t, name, string(testPrint(t)))
		if err := generate.WriteSidecar(name, generate.Sidecar{Provider: "fake", MIME: "image/png", Prompt: prompt}); err != nil {
			t.Fatal(err)
		}
		return name
	}
	stale := writeMaster("old")
	literal := writeMaster("literal")
	manual := filepath.Join(cache, "manual.png")
	mustWrite(t, manual, "manual")
	mustWrite(t, manual+".json", "{}")
	audio := filepath.Join(cache, "speech.wav")
	mustWrite(t, audio, "speech")
	page := filepath.Join(root, "page.md")
	body := "---\ntitle: Boats\n---\n![Boat](<" + ref + ">)\n\n<img src=\"/assets/generated/" + filepath.Base(literal) + "\">\n"
	mustWrite(t, page, body)
	draft := filepath.Join(root, "draft.md")
	mustWrite(t, draft, "---\ntitle: Draft\ndraft: true\n---\n![Boat](<gen:Books?variants=jade,blue-hour>)\n")
	opts := Options{OutDir: t.TempDir(), IncludeDrafts: true, Showcase: true}
	run := func() {
		t.Helper()
		if _, err := Run(cfg, opts); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path string, present bool) {
		t.Helper()
		_, err := os.Stat(path)
		if (present && err != nil) || (!present && !os.IsNotExist(err)) {
			t.Fatalf("%s present=%v, stat=%v", path, present, err)
		}
	}
	run()
	check(stale, true)
	opts.PruneImages = true
	opts.IncludeDrafts = false
	run()
	check(stale, true)
	opts.IncludeDrafts = true
	mustWrite(t, page, body+"\n![Missing](<gen:Missing>)\n")
	run()
	check(stale, true)
	mustWrite(t, page, body)
	run()
	check(stale, false)
	check(stale+".json", false)
	match := func(pattern string) []string {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(cache, j.stem+pattern+".png"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v %v", pattern, files, err)
		}
		return files
	}
	jade := match("-variant-jade-*")
	keep := append(match("-mask-*"), match("-variant-blue-hour-*")...)
	keep = append(keep, match("-variant-paper-*")...)
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	run()
	for _, f := range jade {
		check(f, false)
		check(f+".json", false)
	}
	for _, f := range keep {
		check(f, true)
		check(f+".json", true)
	}
	for _, f := range []string{master, literal, literal + ".json", manual, manual + ".json", audio} {
		check(f, true)
	}
}
