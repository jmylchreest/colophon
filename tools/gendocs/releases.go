package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jmylchreest/colophon/internal/publish/compat"
)

var stableTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Release headings are also used as anchors on the existing reference page.
// Ignore examples in fences and leave Unreleased out of published editions.
func releaseSections(markdown string) (map[string]string, error) {
	sections := map[string]string{}
	tag, fence := "", ""
	for _, line := range strings.Split(markdown, "\n") {
		t := strings.TrimSpace(line)
		if fence == "" && strings.HasPrefix(line, "## ") {
			tag = strings.TrimSpace(line[3:])
			if !stableTag.MatchString(tag) {
				tag = ""
				continue
			}
			if _, ok := sections[tag]; ok {
				return nil, fmt.Errorf("duplicate changelog heading %s", tag)
			}
			sections[tag] = ""
			continue
		}
		if fence == "" {
			fence = fenceOpen(t)
		} else if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
			fence = ""
		}
		if tag != "" {
			sections[tag] += line + "\n"
		}
	}
	return sections, nil
}

type release struct {
	tag, date, notes string
}

// The last hand-written summaries are immutable in the published v0.0.42
// tree. Keep their links and prose without maintaining a second source.
const archiveTag = "v0.0.42"

func gitOutput(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// Both workflows use the checkout, including tags, without contacting a
// release host. Restrict the history to releases reachable from this build.
func releases(dir string) ([]release, error) {
	root := filepath.Dir(dir)
	tags, err := gitOutput(root, "tag", "--merged", "HEAD", "--sort=version:refname", "--format=%(refname:strip=2) %(creatordate:short)", "--list", "v*")
	if err != nil {
		return nil, err
	}
	var archive map[string]string
	if strings.Contains("\n"+tags, "\n"+archiveTag+" ") {
		src, err := gitOutput(root, "show", "refs/tags/"+archiveTag+":docs/changelog.md")
		if err != nil {
			return nil, err
		}
		archive, err = releaseSections(src)
		if err != nil {
			return nil, err
		}
	}
	var result []release
	for _, line := range strings.Split(tags, "\n") {
		tag, date, ok := strings.Cut(line, " ")
		if !ok || !stableTag.MatchString(tag) {
			continue
		}
		notes := strings.TrimSpace(archive[tag])
		if notes == "" && archive != nil && len(result) == 0 {
			continue // Published summaries start at v0.0.29.
		}
		if notes == "" {
			notes, err = gitNotes(root, tag)
			if err != nil {
				return nil, err
			}
		}
		for _, e := range compat.History() {
			if e.Introduced == tag {
				notes += fmt.Sprintf("\n\n## Publishing compatibility\n\nFormat %d requires writer format %d or later (%s). %s", e.Format, e.MinimumWriter, e.MinimumRelease(), e.Reason)
			}
		}
		result = append(result, release{tag, date, notes})
	}
	return result, nil
}

func changelogPage(history []release, links map[string]string) page {
	var b strings.Builder
	if len(history) > 0 {
		b.WriteString("[[group:changelog|Browse individual releases and subscribe to updates]].\n")
	}
	for i := len(history) - 1; i >= 0; i-- {
		r := history[i]
		// Standalone category headings sit one level lower under a version.
		notes := strings.ReplaceAll("\n"+r.notes, "\n## ", "\n### ")
		fmt.Fprintf(&b, "\n## %s\n%s\n", r.tag, rewriteBody(notes, ".", links))
	}
	return page{out: "reference/changelog.md", section: secReference, title: "Changelog",
		desc: "User-facing changes by release, with links to the relevant guides.", src: "Git release history", body: b.String()}
}

func printReleaseNotes(tag string) error {
	history, err := releases(docsDir)
	if err != nil {
		return err
	}
	for _, r := range history {
		if r.tag == tag {
			// Use repository links for readers outside the documentation site.
			fmt.Println(rewriteBody(r.notes, ".", nil))
			return nil
		}
	}
	return fmt.Errorf("no stable release tag %q in changelog history", tag)
}

func releasePage(r release, position int, links map[string]string) page {
	slug := strings.ReplaceAll(r.tag, ".", "-")
	body := rewriteBody(r.notes, ".", links)
	body += fmt.Sprintf("\n\n[[group:changelog|All releases]] · [Release downloads](%s/releases/tag/%s)", repoURL, r.tag)
	return page{
		out: "releases/" + slug + ".md", title: "Colophon " + r.tag,
		body: body, src: "Git tag " + r.tag, releaseDate: r.date, position: position,
	}
}

func compatibilityPage() page {
	var b strings.Builder
	b.WriteString("Each release inherits the most recent publishing format. The minimum writer is the oldest format that can safely update that deployment. Run `colophon publish compatibility` to inspect your installed binary.\n\n")
	b.WriteString("| Format | Introduced | Minimum writer | Earliest release | Change |\n|---|---|---|---|---|\n")
	for _, e := range compat.History() {
		fmt.Fprintf(&b, "| %d | %s | %d | %s | %s |\n", e.Format, e.Introduced, e.MinimumWriter, e.MinimumRelease(), strings.ReplaceAll(e.Reason, "|", "\\|"))
	}
	return page{out: "reference/publishing-compatibility.md", section: secReference, title: "Publishing compatibility", desc: "Check which Colophon releases can update an existing site.", src: "internal/publish/compat/history.yaml", body: b.String()}
}
