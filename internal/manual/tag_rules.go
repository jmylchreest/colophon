package manual

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/go-git/go-git/v5/plumbing"
	"golang.org/x/mod/semver"

	"github.com/jmylchreest/colophon/internal/core"
)

type tagMatcher func(string) (string, bool)

type tagRules struct {
	prefix, order    string
	include, exclude []tagMatcher
}

func compileTagRules(o core.DocumentationGit) (tagRules, error) {
	r := tagRules{order: o.Sort}
	if len(o.Unknown) > 0 {
		return r, fmt.Errorf("unknown settings %v", slices.Sorted(maps.Keys(o.Unknown)))
	}
	if o.Tags == nil {
		r.prefix = cmp.Or(o.TagPrefix, "v")
		if err := plumbing.NewTagReferenceName(r.prefix + "0.0.0").Validate(); err != nil {
			return r, fmt.Errorf("invalid documentation tag prefix %q: %w", r.prefix, err)
		}
		r.order = cmp.Or(r.order, "semver")
	} else {
		if len(o.Tags) == 0 || o.TagPrefix != "" {
			return r, fmt.Errorf("tags requires at least one selector and cannot accompany tag_prefix")
		}
		r.order = cmp.Or(r.order, "natural")
	}
	switch r.order {
	case "semver", "natural", "date":
	default:
		return r, fmt.Errorf("unknown sort %q", r.order)
	}
	for i, s := range o.Tags {
		match, err := compileMatcher(s)
		if err != nil {
			return r, fmt.Errorf("tags[%d]: %w", i, err)
		}
		r.include = append(r.include, match)
	}
	for i, s := range o.Exclude {
		match, err := compileMatcher(s)
		if err != nil {
			return r, fmt.Errorf("exclude[%d]: %w", i, err)
		}
		r.exclude = append(r.exclude, match)
	}
	return r, nil
}

func compileMatcher(s core.DocumentationTagSelector) (tagMatcher, error) {
	if len(s.Unknown) > 0 {
		return nil, fmt.Errorf("unknown settings %v", slices.Sorted(maps.Keys(s.Unknown)))
	}
	if (s.Glob == "") == (s.Regex == "") {
		return nil, fmt.Errorf("set exactly one of glob or regex")
	}
	if s.Glob != "" {
		if !doublestar.ValidatePattern(s.Glob) {
			return nil, fmt.Errorf("invalid glob %q", s.Glob)
		}
		return func(name string) (string, bool) { return path.Base(name), doublestar.MatchUnvalidated(s.Glob, name) }, nil
	}
	re, err := regexp.Compile(s.Regex)
	if err != nil {
		return nil, err
	}
	// Compile the user expression unchanged. Longest lets a later alternative
	// match the complete tag even if an earlier one matches a prefix.
	re.Longest()
	capture := re.SubexpIndex("version")
	for i, name := range re.SubexpNames() {
		if name == "version" && i != capture {
			return nil, fmt.Errorf("duplicate version capture")
		}
	}
	return func(name string) (string, bool) {
		m := re.FindStringSubmatch(name)
		if m == nil || m[0] != name {
			return "", false
		}
		if capture >= 0 {
			return m[capture], true
		}
		return path.Base(name), true
	}, nil
}

// The first matching include owns the label. Retain excluded labels for
// archive validation without reading or publishing the excluded snapshots.
func (r tagRules) match(name string) (label string, excluded bool, err error) {
	if r.prefix != "" {
		value, ok := strings.CutPrefix(name, r.prefix)
		if !ok || !stableTag.MatchString(value) {
			return "", false, nil
		}
		label = value
	} else {
		var matched bool
		for _, include := range r.include {
			if label, matched = include(name); matched {
				break
			}
		}
		if !matched {
			return "", false, nil
		}
	}
	for _, exclude := range r.exclude {
		if _, ok := exclude(name); ok {
			return label, true, nil
		}
	}
	if !versionID.MatchString(label) {
		return "", false, fmt.Errorf("documentation tag %q produced invalid version %q", name, label)
	}
	if r.order == "semver" && !semver.IsValid(semanticLabel(label)) {
		return "", false, fmt.Errorf("documentation tag %q produced non-semver version %q", name, label)
	}
	return label, false, nil
}

func semanticLabel(s string) string { return "v" + strings.TrimPrefix(s, "v") }

func (r tagRules) compare(a, b candidate) int {
	var c int
	switch r.order {
	case "date":
		c = a.commit.Committer.When.Compare(b.commit.Committer.When)
	case "semver":
		c = semver.Compare(semanticLabel(a.Version), semanticLabel(b.Version))
	}
	if c != 0 {
		return c
	}
	return naturalCompare(a.Version, b.Version)
}

// Compare digit runs without converting to an integer. The original label
// breaks ties between equivalent spellings such as build02 and build2.
func naturalCompare(a, b string) int {
	x, y := a, b
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	for len(x) > 0 && len(y) > 0 {
		if digit(x[0]) && digit(y[0]) {
			i, j := 1, 1
			for i < len(x) && digit(x[i]) {
				i++
			}
			for j < len(y) && digit(y[j]) {
				j++
			}
			n, m := strings.TrimLeft(x[:i], "0"), strings.TrimLeft(y[:j], "0")
			if c := cmp.Or(cmp.Compare(len(n), len(m)), strings.Compare(n, m)); c != 0 {
				return c
			}
			x, y = x[i:], y[j:]
		} else {
			if x[0] != y[0] {
				return cmp.Compare(x[0], y[0])
			}
			x, y = x[1:], y[1:]
		}
	}
	return cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(a, b))
}
