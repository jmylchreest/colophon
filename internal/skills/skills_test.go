package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedSkills(t *testing.T) {
	got, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 5 {
		t.Fatalf("expected the bundled skills, got %d", len(got))
	}
	for _, s := range got {
		if s.Name == "" || s.Content == "" || len(s.Hash) != 12 {
			t.Errorf("incomplete skill: %+v", Skill{Name: s.Name, Hash: s.Hash})
		}
		// Descriptions can contain "key: value" fragments; they must still be extracted.
		if s.Name == "colophon-metadata" && !strings.Contains(s.Description, "seo:") {
			t.Errorf("metadata description not extracted: %q", s.Description)
		}
	}
}

func TestInstallStatusLifecycle(t *testing.T) {
	dir := t.TempDir()
	emb, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Install(dir, "v1.2.3", emb, false, false); err != nil {
		t.Fatal(err)
	}
	for _, st := range StatusFor(dir, emb) {
		if st.Status != StatusUpToDate {
			t.Errorf("%s: want up-to-date, got %s", st.Skill.Name, st.Status)
		}
	}

	// Marker is injected as a frontmatter comment, invisible to harnesses.
	first := emb[0]
	p := filepath.Join(dir, first.Name, "SKILL.md")
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "# colophon-skill: v1.2.3 sha:"+first.Hash) {
		t.Errorf("marker missing/incorrect in %s:\n%s", first.Name, b)
	}

	// Editing the body → locally modified; install without force skips it.
	if err := os.WriteFile(p, append(b, []byte("\nedited\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(dir, first).Status; got != StatusModified {
		t.Errorf("after edit: want modified, got %s", got)
	}
	acts, _ := Install(dir, "v1.2.3", emb, false, false)
	if !strings.Contains(acts[0].Result, "skipped") {
		t.Errorf("modified skill should be skipped without force, got %q", acts[0].Result)
	}
	// With force it is restored.
	if _, err := Install(dir, "v1.2.3", emb, true, false); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(dir, first).Status; got != StatusUpToDate {
		t.Errorf("after force install: want up-to-date, got %s", got)
	}

	// A marker-less file is unmanaged and left alone by uninstall without force.
	if err := os.WriteFile(p, []byte("---\nname: x\n---\nmine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(dir, first).Status; got != StatusUnmanaged {
		t.Errorf("want unmanaged, got %s", got)
	}
	uacts, _ := Uninstall(dir, emb, false, false)
	if !strings.Contains(uacts[0].Result, "skipped") {
		t.Errorf("unmanaged skill should be skipped on uninstall, got %q", uacts[0].Result)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("unmanaged file should remain: %v", err)
	}
}

func TestClaudePlugin(t *testing.T) {
	home := t.TempDir()
	if ok, _ := ClaudePlugin(home); ok {
		t.Error("no config ⇒ not installed")
	}
	dir := filepath.Join(home, ".claude", "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := `{"plugins":{"other@x":[{"version":"1.0.0"}],"colophon-skills@colophon":[{"version":"0.1.0"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "installed_plugins.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	ok, ver := ClaudePlugin(home)
	if !ok || ver != "0.1.0" {
		t.Errorf("want installed v0.1.0, got ok=%v ver=%q", ok, ver)
	}
}

func TestTargetsDedupe(t *testing.T) {
	// Gemini CLI, Antigravity App/CLI and the other cross-tool clients share ~/.agents/skills.
	var codex, cursor, antigravity, gemini Harness
	for _, h := range Harnesses() {
		switch h.ID {
		case "codex":
			codex = h
		case "cursor":
			cursor = h
		case "antigravity":
			antigravity = h
		case "gemini":
			gemini = h
		}
	}
	ts := Targets("/home/u", []Harness{codex, cursor, antigravity, gemini})
	if len(ts) != 2 {
		t.Fatalf("want shared and Antigravity IDE targets, got %d", len(ts))
	}
	if len(ts[0].Harnesses) != 4 {
		t.Errorf("want all four harnesses on shared dir, got %d", len(ts[0].Harnesses))
	}
	if !strings.HasSuffix(ts[0].Dir, "/.agents/skills") {
		t.Errorf("shared dir should be ~/.agents/skills, got %s", ts[0].Dir)
	}
	if !strings.HasSuffix(ts[1].Dir, "/.gemini/config/skills") || len(ts[1].Harnesses) != 1 || ts[1].Harnesses[0].ID != "antigravity" {
		t.Errorf("Antigravity IDE target should be separate, got %+v", ts[1])
	}
}

func TestGeminiLegacySkillsTarget(t *testing.T) {
	var gemini Harness
	for _, h := range Harnesses() {
		if h.ID == "gemini" {
			gemini = h
			break
		}
	}
	home := t.TempDir()
	if got := Targets(home, []Harness{gemini}); len(got) != 1 || !strings.HasSuffix(got[0].Dir, "/.agents/skills") {
		t.Fatalf("new Gemini installs should use shared skills dir, got %+v", got)
	}
	emb, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(home, ".gemini/skills")
	if _, err := Install(legacy, "v1.2.3", emb, false, false); err != nil {
		t.Fatal(err)
	}
	got := Targets(home, []Harness{gemini})
	if len(got) != 2 || got[1].Dir != legacy {
		t.Fatalf("managed Gemini legacy dir should remain manageable, got %+v", got)
	}
	if _, err := Uninstall(legacy, emb, false, false); err != nil {
		t.Fatal(err)
	}
	if got := Targets(home, []Harness{gemini}); len(got) != 1 {
		t.Fatalf("removed legacy skills should no longer be targeted, got %+v", got)
	}
}

func TestInstallPreviewProtectsUnmanagedLegacySkill(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".gemini/skills/colophon-write")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "SKILL.md"), []byte("personal skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	targets := Targets(home, Detect(home))
	if len(targets) != 1 {
		t.Fatalf("want shared target only, got %v", targets)
	}
	emb := []Skill{{Name: "colophon-write"}}
	for _, dryRun := range []bool{true, false} {
		actions, err := targets[0].Install("v0.0.54", emb, false, dryRun)
		if err != nil || len(actions) != 1 || !strings.Contains(actions[0].Result, "would hide unmanaged copy") {
			t.Fatalf("dryRun=%v: got actions %v and error %v", dryRun, actions, err)
		}
		if _, err := os.Stat(targets[0].Dir); !os.IsNotExist(err) {
			t.Fatalf("unexpected shared directory: %v", err)
		}
	}
}

func TestAntigravityDetectedByConfigOrCLI(t *testing.T) {
	var antigravity Harness
	for _, h := range Harnesses() {
		if h.ID == "antigravity" {
			antigravity = h
			break
		}
	}
	if antigravity.ID == "" {
		t.Fatal("Antigravity harness is missing")
	}
	home := t.TempDir()
	noBin := t.TempDir()
	t.Setenv("PATH", noBin)
	if antigravity.Detected(home) {
		t.Fatal("Antigravity detected without its config directory or CLI")
	}
	if err := os.MkdirAll(filepath.Join(home, antigravity.configRel), 0o755); err != nil {
		t.Fatal(err)
	}
	if !antigravity.Detected(home) {
		t.Fatal("Antigravity config directory should detect the harness")
	}
	var gemini Harness
	for _, h := range Harnesses() {
		if h.ID == "gemini" {
			gemini = h
			break
		}
	}
	if gemini.Detected(home) {
		t.Fatal("Antigravity config must not be mistaken for Gemini CLI")
	}
	// Test CLI detection independently of config directory detection.
	home = t.TempDir()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if !antigravity.Detected(home) {
		t.Fatal("Antigravity CLI should detect the harness")
	}
}
