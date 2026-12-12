package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Use the highest earlier stable version reachable from this tag. A newer patch on a different
// maintenance branch must not become the base for this release.
func gitNotes(root, tag string) (string, error) {
	ref := "refs/tags/" + tag
	merged, err := gitOutput(root, "tag", "--merged", ref, "--sort=-version:refname", "--list", "v*")
	if err != nil {
		return "", err
	}
	span := ref
	_, earlier, found := strings.Cut("\n"+merged, "\n"+tag+"\n")
	if !found {
		return "", fmt.Errorf("missing release tag %s", tag)
	}
	for _, other := range strings.Split(earlier, "\n") {
		if stableTag.MatchString(other) {
			span = "refs/tags/" + other + ".." + ref
			break
		}
	}
	log, err := gitOutput(root, "log", "--no-merges", "--reverse", "-z", "--format=%s%n%b", span, "--")
	if err != nil {
		return "", err
	}
	return commitNotes(log), nil
}

var (
	conventional = regexp.MustCompile(`^([a-zA-Z]+)(?:\([^)]+\))?(!)?:\s+(.+)$`)
	breaking     = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE:[ \t]*(.+)$`)
)

// A commit message is plain text. Keep links, raw HTML and Colophon
// directives in subjects from becoming active in either Markdown renderer.
func literalNote(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("&<>[]()!*`_~\\|@#{}$", r) {
			fmt.Fprintf(&b, "&#%d;", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func commitNotes(log string) string {
	const (
		incompatible = iota
		feature
		fix
		performance
		other
	)
	titles := [...]string{"Breaking changes", "Features", "Fixes", "Performance", "Other changes"}
	var groups [len(titles)][]string
	for _, msg := range strings.Split(log, "\x00") {
		subject, body, _ := strings.Cut(msg, "\n")
		if subject == "" {
			continue
		}
		group := other
		kind := ""
		if m := conventional.FindStringSubmatch(subject); m != nil {
			kind, subject = strings.ToLower(m[1]), m[3]
			if m[2] == "!" {
				group = incompatible
			}
		}
		if m := breaking.FindStringSubmatch(body); m != nil {
			group = incompatible
			if m[1] != subject {
				subject += ". " + m[1]
			}
		}
		if group != incompatible {
			switch kind {
			case "feat":
				group = feature
			case "fix":
				group = fix
			case "perf":
				group = performance
			case "chore", "ci", "build", "docs", "style", "test", "refactor", "deps":
				continue
			}
		}
		groups[group] = append(groups[group], literalNote(subject))
	}
	var b strings.Builder
	for i, items := range groups {
		if len(items) > 0 {
			fmt.Fprintf(&b, "### %s\n\n- %s\n\n", titles[i], strings.Join(items, "\n- "))
		}
	}
	if b.Len() == 0 {
		return "Maintenance release."
	}
	return strings.TrimSpace(b.String())
}
