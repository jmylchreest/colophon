package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/generate"
)

func TestDoctorKeepsReferencedLegacyMaster(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, dir := range []string{"content", "cache"} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("colophon.yaml", `sites:
  - id: demo
    title: Demo
    base_url: https://test.invalid/
generation:
  speech:
    provider: command
    model: local
    output_dir: cache
`)
	write("content/clip.md", "---\ntitle: Clip\naudio: true\n---\nHello\n")
	// One 16-bit sample in a 16 kHz mono PCM container.
	const wav = "RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x00\x40"
	live := filepath.Join("cache", generate.SpeechStem("command", "local", "", "clip", "Hello", nil)+".wav")
	orphan := filepath.Join("cache", generate.SpeechStem("command", "local", "", "old", "Removed", nil)+".wav")
	for _, p := range []string{live, orphan} {
		write(p, wav)
		write(p+".json", `{"provider":"command","model":"local","voice":""}`)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := build.Run(cfg, build.Options{OutDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	// The Ogg now uses the content name. Its master still has a renderer-specific name.
	meta, err := os.ReadFile(filepath.Join("cache", generate.SpeechContentStem("clip", "Hello", nil)+".ogg.json"))
	if err != nil || !strings.Contains(string(meta), "legacy_master") {
		t.Fatalf("expected an adopted WAV, %v", err)
	}
	if err := (&DoctorCmd{RemoveWAV: true}).Run(); err == nil || !strings.Contains(err.Error(), "--prune") {
		t.Fatalf("expected --prune requirement, %v", err)
	}
	for _, remove := range []bool{false, true} {
		if err := (&DoctorCmd{Prune: true, RemoveWAV: remove}).Run(); err != nil {
			t.Fatal(err)
		}
		for _, ext := range []string{"", ".json"} {
			if _, err := os.Stat(live + ext); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(orphan + ext); os.IsNotExist(err) != remove {
				t.Fatalf("remove=%v, orphan %s: %v", remove, ext, err)
			}
		}
	}
}
