// Package skills installs colophon's embedded authoring SKILL.md files into whichever agent
// harness is present on the machine (Claude Code, Codex, opencode, Cursor, Copilot, Gemini CLI,
// Antigravity).
// Installed files carry a comment marker recording the colophon version + content hash, so a later
// run can tell whether each copy is up to date, superseded, or locally edited.
package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	embedded "github.com/jmylchreest/colophon/contrib/skills"
)

// claudePluginName is the plugin id colophon publishes to the Claude plugin marketplace.
const claudePluginName = "colophon-skills"

// ClaudePlugin reports whether the colophon-skills plugin is installed via Claude Code's plugin
// marketplace, and the version Claude recorded. It reads ~/.claude/plugins/installed_plugins.json
// (keys are "<plugin>@<marketplace>"), so `skills detect`/`install` can recognise the marketplace
// path instead of treating Claude as "not installed".
func ClaudePlugin(home string) (installed bool, version string) {
	b, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"))
	if err != nil {
		return false, ""
	}
	var doc struct {
		Plugins map[string][]struct {
			Version string `json:"version"`
		} `json:"plugins"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return false, ""
	}
	for key, insts := range doc.Plugins {
		name := key
		if i := strings.IndexByte(key, '@'); i >= 0 {
			name = key[:i]
		}
		if name == claudePluginName && len(insts) > 0 {
			return true, insts[len(insts)-1].Version
		}
	}
	return false, ""
}

// Skill is one embedded skill: its directory name, the SKILL.md metadata, the canonical file
// content (no marker), and a short content hash used for staleness detection.
type Skill struct {
	Name        string // directory name, e.g. colophon-write
	Title       string // frontmatter name
	Description string
	Content     string // canonical SKILL.md bytes (as embedded, no marker)
	Hash        string // sha256(Content)[:12]
}

// Embedded returns every skill baked into the binary, sorted by name.
func Embedded() ([]Skill, error) {
	const root = "skills"
	entries, err := embedded.FS.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := embedded.FS.ReadFile(path.Join(root, e.Name(), "SKILL.md"))
		if err != nil {
			continue // a skill dir without a SKILL.md is not a skill
		}
		content := string(b)
		title, desc := frontmatterMeta(content)
		out = append(out, Skill{
			Name: e.Name(), Title: title, Description: desc,
			Content: content, Hash: hashContent(content),
		})
	}
	return out, nil
}

var fmNameRE = regexp.MustCompile(`(?m)^name:[ \t]*(.+?)[ \t]*$`)
var fmDescRE = regexp.MustCompile(`(?m)^description:[ \t]*(.+?)[ \t]*$`)

// frontmatterMeta pulls name/description out of a SKILL.md's leading --- block. It reads the
// lines directly rather than YAML-parsing, because authored SKILL.md descriptions routinely
// contain "key: value" fragments (e.g. "the seo: block") that aren't valid YAML plain scalars
// but which every harness accepts.
func frontmatterMeta(content string) (name, desc string) {
	block := content
	if strings.HasPrefix(content, "---") {
		if i := strings.Index(content[3:], "\n---"); i >= 0 {
			block = content[3 : 3+i]
		}
	}
	if m := fmNameRE.FindStringSubmatch(block); m != nil {
		name = strings.Trim(m[1], `"'`)
	}
	if m := fmDescRE.FindStringSubmatch(block); m != nil {
		desc = strings.Trim(m[1], `"'`)
	}
	return name, desc
}

func hashContent(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

// --- harnesses ---------------------------------------------------------------

const (
	sharedSkills       = ".agents/skills"
	legacyGeminiSkills = ".gemini/skills"
	antigravitySkills  = ".gemini/config/skills"
)

// Harness is a supported agent tool: how to detect it, and where its user-level skills live.
type Harness struct {
	ID, Name        string
	configRel       string   // config dir relative to $HOME (presence ⇒ the tool is used); "" if none
	bin             string   // binary name on PATH; "" if none
	skillsRel       string   // user-level skills dir relative to $HOME
	extraSkillsRel  []string // additional user-level skills dirs read by the harness
	legacySkillsRel []string // prior dirs managed only when they contain Colophon skills
	Note            string   // extra guidance (e.g. the Claude plugin-marketplace alternative)
}

// Harnesses is the static table of supported tools. Codex, opencode, Cursor, Copilot, Gemini CLI,
// and Antigravity App/CLI read the tool-neutral ~/.agents/skills. All Antigravity surfaces also
// read ~/.gemini/config/skills, which is required by its IDE. Claude Code has its own skills
// directory. Aider has no skill discovery and is intentionally absent.
func Harnesses() []Harness {
	return []Harness{
		{ID: "claude", Name: "Claude Code", configRel: ".claude", bin: "claude", skillsRel: ".claude/skills",
			Note: "alternatively: /plugin marketplace add jmylchreest/colophon && /plugin install colophon-skills@colophon (self-updating)"},
		{ID: "codex", Name: "Codex CLI", configRel: ".codex", bin: "codex", skillsRel: sharedSkills},
		{ID: "opencode", Name: "opencode", configRel: ".config/opencode", bin: "opencode", skillsRel: sharedSkills},
		{ID: "cursor", Name: "Cursor", configRel: ".cursor", skillsRel: sharedSkills},
		{ID: "copilot", Name: "GitHub Copilot", configRel: ".copilot", bin: "copilot", skillsRel: sharedSkills},
		{ID: "antigravity", Name: "Antigravity", configRel: ".gemini/antigravity", bin: "agy", skillsRel: sharedSkills,
			extraSkillsRel: []string{antigravitySkills}},
		{ID: "gemini", Name: "Gemini CLI", configRel: legacyGeminiSkills, bin: "gemini", skillsRel: sharedSkills,
			legacySkillsRel: []string{legacyGeminiSkills}},
	}
}

// Detected reports whether the harness is present: its config dir exists, or its binary is on PATH.
func (h Harness) Detected(home string) bool {
	if h.configRel != "" {
		if fi, err := os.Stat(filepath.Join(home, h.configRel)); err == nil && fi.IsDir() {
			return true
		}
	}
	if h.bin != "" {
		if _, err := exec.LookPath(h.bin); err == nil {
			return true
		}
	}
	return false
}

// Dir is the harness's absolute user-level skills directory.
func (h Harness) Dir(home string) string { return filepath.Join(home, h.skillsRel) }

func (h Harness) dirs(home string) []string {
	dirs := []string{h.Dir(home)}
	for _, rel := range h.extraSkillsRel {
		dirs = append(dirs, filepath.Join(home, rel))
	}
	for _, rel := range h.legacySkillsRel {
		dir := filepath.Join(home, rel)
		if hasManagedSkills(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func hasManagedSkills(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name(), "SKILL.md"))
		if err == nil && markerRE.Match(content) {
			return true
		}
	}
	return false
}

// Target is one install directory plus the detected harnesses that read it (several tools share
// ~/.agents/skills, so one Target can serve more than one harness).
type Target struct {
	Dir           string
	Harnesses     []Harness
	Shared        bool
	lowerPriority []string
}

// Directory precedence applies even when another tool selected the target.
// Gemini prefers shared skills to legacy copies. Antigravity prefers its own
// config directory to both, regardless of the order of --harness arguments.
func harnessTarget(home, dir string) Target {
	t := Target{Dir: dir}
	shared := filepath.Join(home, sharedSkills)
	legacy := filepath.Join(home, legacyGeminiSkills)
	switch dir {
	case shared:
		t.Shared = true
		t.lowerPriority = []string{legacy}
	case filepath.Join(home, antigravitySkills):
		t.lowerPriority = []string{shared, legacy}
	}
	// Removing children through a directory symlink would affect every user
	// of the shared installation too.
	if !t.Shared {
		a, errA := os.Stat(dir)
		b, errB := os.Stat(shared)
		t.Shared = errA == nil && errB == nil && os.SameFile(a, b)
	}
	return t
}

// Targets groups the given harnesses by their install directory, preserving first-seen order.
func Targets(home string, harnesses []Harness) []Target {
	var out []Target
	idx := map[string]int{}
	for _, h := range harnesses {
		for _, dir := range h.dirs(home) {
			if i, ok := idx[dir]; ok {
				out[i].Harnesses = append(out[i].Harnesses, h)
				continue
			}
			idx[dir] = len(out)
			t := harnessTarget(home, dir)
			t.Harnesses = []Harness{h}
			out = append(out, t)
		}
	}
	return out
}

// Detect returns the harnesses present on this machine.
func Detect(home string) []Harness {
	var out []Harness
	for _, h := range Harnesses() {
		if h.Detected(home) {
			out = append(out, h)
		}
	}
	return out
}

// --- marker + status ---------------------------------------------------------

var markerRE = regexp.MustCompile(`(?m)^# colophon-skill: (\S+) sha:([0-9a-f]+).*\n`)

// markerLine is the YAML comment injected into an installed SKILL.md. It is invisible to every
// harness (a comment inside the frontmatter) but lets us recognise and version our own files.
func markerLine(version, hash string) string {
	return fmt.Sprintf("# colophon-skill: %s sha:%s — managed by `colophon skills`; local edits are overwritten on update\n", version, hash)
}

// withMarker injects the marker as the first line after the opening frontmatter fence.
func withMarker(content, version, hash string) string {
	if i := strings.Index(content, "\n"); strings.HasPrefix(content, "---") && i >= 0 {
		return content[:i+1] + markerLine(version, hash) + content[i+1:]
	}
	return markerLine(version, hash) + content
}

// Status classifies an installed skill relative to its embedded counterpart.
type Status string

const (
	StatusMissing   Status = "not installed"
	StatusUpToDate  Status = "up to date"
	StatusOutdated  Status = "update available"
	StatusModified  Status = "locally modified"
	StatusUnmanaged Status = "unmanaged" // a same-named skill we didn't install
)

// SkillStatus is the per-skill result for one directory.
type SkillStatus struct {
	Skill   Skill
	Status  Status
	Version string // version recorded in the installed marker, when present
}

// statusOf inspects the on-disk SKILL.md for skill s in dir.
func statusOf(dir string, s Skill) SkillStatus {
	p := filepath.Join(dir, s.Name, "SKILL.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return SkillStatus{Skill: s, Status: StatusMissing}
	}
	content := string(b)
	m := markerRE.FindStringSubmatch(content)
	if m == nil {
		return SkillStatus{Skill: s, Status: StatusUnmanaged}
	}
	markerVer, markerHash := m[1], m[2]
	canonical := markerRE.ReplaceAllString(content, "")
	switch {
	case hashContent(canonical) != markerHash:
		return SkillStatus{Skill: s, Status: StatusModified, Version: markerVer}
	case markerHash != s.Hash:
		return SkillStatus{Skill: s, Status: StatusOutdated, Version: markerVer}
	default:
		return SkillStatus{Skill: s, Status: StatusUpToDate, Version: markerVer}
	}
}

// StatusFor returns the status of every skill in dir.
func StatusFor(dir string, skills []Skill) []SkillStatus {
	out := make([]SkillStatus, len(skills))
	for i, s := range skills {
		out[i] = statusOf(dir, s)
	}
	return out
}

// --- install / uninstall -----------------------------------------------------

// Action records what install/uninstall did (or would do) for one skill.
type Action struct {
	Skill  string
	Result string // installed | updated | unchanged | skipped (reason) | removed
}

// Install writes directly to a directory explicitly selected by the caller.
func Install(dir, version string, skills []Skill, force, dryRun bool) ([]Action, error) {
	return Target{Dir: dir}.Install(version, skills, force, dryRun)
}

func (t Target) hiddenCopy(s Skill) string {
	for _, dir := range t.lowerPriority {
		st := statusOf(dir, s)
		if st.Status == StatusModified || st.Status == StatusUnmanaged {
			return fmt.Sprintf("%s copy in %s", st.Status, dir)
		}
	}
	return ""
}

// Install updates the target and skips any new copy that would hide a
// customisation. A dry run makes the same decisions without writing files.
func (t Target) Install(version string, skills []Skill, force, dryRun bool) ([]Action, error) {
	var actions []Action
	for _, st := range StatusFor(t.Dir, skills) {
		s := st.Skill
		switch st.Status {
		case StatusMissing:
			if !force {
				if hidden := t.hiddenCopy(s); hidden != "" {
					actions = append(actions, Action{s.Name, "skipped (would hide " + hidden + ")"})
					continue
				}
			}
		case StatusUpToDate:
			actions = append(actions, Action{s.Name, "unchanged"})
			continue
		case StatusModified, StatusUnmanaged:
			if !force {
				actions = append(actions, Action{s.Name, "skipped (" + string(st.Status) + "; use --force)"})
				continue
			}
		}
		result := "installed"
		if st.Status == StatusOutdated || st.Status == StatusModified || st.Status == StatusUnmanaged {
			result = "updated"
		}
		if !dryRun {
			d := filepath.Join(t.Dir, s.Name)
			if err := os.MkdirAll(d, 0o755); err != nil {
				return actions, err
			}
			if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(withMarker(s.Content, version, s.Hash)), 0o644); err != nil {
				return actions, err
			}
		}
		actions = append(actions, Action{s.Name, result})
	}
	return actions, nil
}

// Uninstall removes colophon-managed skills from dir. A locally-modified or unmanaged file is left
// in place unless force. dryRun reports without deleting.
func Uninstall(dir string, skills []Skill, force, dryRun bool) ([]Action, error) {
	var actions []Action
	for _, st := range StatusFor(dir, skills) {
		s := st.Skill
		switch st.Status {
		case StatusMissing:
			continue
		case StatusModified, StatusUnmanaged:
			if !force {
				actions = append(actions, Action{s.Name, "skipped (" + string(st.Status) + "; use --force)"})
				continue
			}
		}
		if !dryRun {
			if err := os.RemoveAll(filepath.Join(dir, s.Name)); err != nil {
				return actions, err
			}
		}
		actions = append(actions, Action{s.Name, "removed"})
	}
	return actions, nil
}

// HomeDir returns the user's home directory.
func HomeDir() (string, error) { return os.UserHomeDir() }
