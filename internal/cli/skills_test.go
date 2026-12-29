package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmylchreest/colophon/internal/skills"
)

func skillTestHome(t *testing.T) (string, []skills.Skill) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	emb, err := skills.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return home, emb
}

func TestSkillUpgradePreservesEffectiveEdits(t *testing.T) {
	const legacy, shared, ide = ".gemini/skills", ".agents/skills", ".gemini/config/skills"
	for _, tc := range []struct {
		name, edited, higher string
		ids                  []string
	}{
		{"detected Gemini", legacy, shared, nil},
		{"Gemini first", legacy, shared, []string{"gemini", "codex"}},
		{"Codex first", legacy, shared, []string{"codex", "gemini"}},
		{"Codex only", legacy, shared, []string{"codex"}},
		{"Antigravity", shared, ide, []string{"antigravity"}},
		{"Antigravity and Gemini", legacy, ide, []string{"antigravity", "gemini"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, emb := skillTestHome(t)
			edited := filepath.Join(home, tc.edited)
			higher := filepath.Join(home, tc.higher)
			if _, err := skills.Install(edited, "v0.0.53", emb, false, false); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(edited, emb[0].Name, "SKILL.md")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			want := string(data) + "\nLocal instructions.\n"
			if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := SkillsInstallCmd{Harness: tc.ids}
			if err := cmd.Run(); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != want {
				t.Fatal("local edit lost", err)
			}
			got := skills.StatusFor(higher, emb)
			if got[0].Status != skills.StatusMissing || got[1].Status != skills.StatusUpToDate {
				t.Fatalf("higher-priority copies: edited skill %s, ordinary skill %s", got[0].Status, got[1].Status)
			}
			cmd.Force = true
			if err := cmd.Run(); err != nil {
				t.Fatal(err)
			}
			if got := skills.StatusFor(higher, emb)[0].Status; got != skills.StatusUpToDate {
				t.Errorf("--force left the higher-priority copy %s", got)
			}
		})
	}
}

func TestSkillsUninstallKeepsSharedDirectoryAlias(t *testing.T) {
	home, emb := skillTestHome(t)
	shared := filepath.Join(home, ".agents/skills")
	if _, err := skills.Install(shared, "v0.0.53", emb, false, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, ".gemini"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(home, ".gemini/skills")); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	cmd := SkillsUninstallCmd{Harness: []string{"gemini"}, Force: true}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, st := range skills.StatusFor(shared, emb) {
		if st.Status != skills.StatusUpToDate {
			t.Errorf("shared %s is %s", st.Skill.Name, st.Status)
		}
	}
}

func TestSkillScopedUninstallKeepsSharedFiles(t *testing.T) {
	home, emb := skillTestHome(t)
	shared := filepath.Join(home, ".agents/skills")
	legacy := filepath.Join(home, ".gemini/skills")
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := skills.Install(shared, "v0.0.53", emb, false, false); err != nil {
		t.Fatal(err)
	}
	uninstall := SkillsUninstallCmd{Harness: []string{"gemini"}}
	for _, withLegacy := range []bool{false, true} {
		if withLegacy {
			if _, err := skills.Install(legacy, "v0.0.53", emb, false, false); err != nil {
				t.Fatal(err)
			}
		}
		if err := uninstall.Run(); err != nil {
			t.Fatal(err)
		}
		if !allMissing(skills.StatusFor(legacy, emb)) {
			t.Error("legacy Gemini files remain")
		}
		for _, st := range skills.StatusFor(shared, emb) {
			if st.Status != skills.StatusUpToDate {
				t.Fatalf("shared %s is %s", st.Skill.Name, st.Status)
			}
		}
	}
	explicit := SkillsUninstallCmd{Dir: shared}
	if err := explicit.Run(); err != nil {
		t.Fatal(err)
	}
	if !allMissing(skills.StatusFor(shared, emb)) {
		t.Error("explicit directory uninstall left shared files")
	}
}
