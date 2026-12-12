package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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

// The manual and release workflows run independently. Both can read the
// same local tags and Markdown before a release exists on a hosting service.
func releases(dir string) ([]release, error) {
	src, err := os.ReadFile(filepath.Join(dir, "changelog.md"))
	if err != nil {
		return nil, err
	}
	sections, err := releaseSections(string(src))
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("git", "-C", filepath.Dir(dir), "tag", "--sort=version:refname", "--format=%(refname:short) %(creatordate:short)", "--list", "v*")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("read release tags: %w", err)
	}
	return taggedNotes(string(out), sections), nil
}

func taggedNotes(tags string, sections map[string]string) []release {
	var result []release
	for _, line := range strings.Split(tags, "\n") {
		tag, date, ok := strings.Cut(line, " ")
		if !ok || !stableTag.MatchString(tag) {
			continue
		}
		notes := strings.TrimSpace(sections[tag])
		// The repository's written release history starts at v0.0.29.
		if notes == "" && len(result) == 0 {
			continue
		}
		if notes == "" {
			prev := result[len(result)-1].tag
			notes = fmt.Sprintf("[Compare changes since %s](%s/compare/%s...%s).", prev, repoURL, prev, tag)
		}
		result = append(result, release{tag, date, notes})
	}
	return result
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
		body: body, src: "docs/changelog.md", releaseDate: r.date, position: position,
	}
}
