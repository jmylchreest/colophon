package cloudflare

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jmylchreest/colophon/internal/core"
)

var ruleToken = regexp.MustCompile(`\*|:[A-Za-z][A-Za-z0-9_]*`)

// Cloudflare joins headers across matching rules. Reject a conflicting operator
// directive before upload and reuse an identical one rather than doubling it.
func deploymentHeaders(tree core.DeliveryTree) (string, error) {
	raw, err := fs.ReadFile(tree.FS, "_headers")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	var result strings.Builder
	result.Write(raw)
	rules := 0
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") && t == strings.TrimRight(line, " \t\r") {
			rules++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(tree.Headers)) {
		h := tree.Headers[name]
		path := tree.PublicPaths[name]
		if path == "" {
			path = "/" + name
		}
		parts := strings.Split(path, "/")
		for i, p := range parts {
			parts[i] = strings.ReplaceAll(url.PathEscape(p), ":", "%3A")
		}
		path = strings.Join(parts, "/")
		present := false
		reset := false
		matches := false
		hostSpecific := false
		for _, line := range strings.Split(string(raw), "\n") {
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if line[0] != ' ' && line[0] != '\t' {
				hostSpecific = strings.HasPrefix(t, "https://")
				matches = matchesHeaderPath(t, path)
				continue
			}
			if !matches {
				continue
			}
			key, val, _ := strings.Cut(t, ":")
			if h.ContentType != "" && (strings.EqualFold(t, "! Content-Type") || strings.EqualFold(key, "Content-Type") && strings.TrimSpace(val) != h.ContentType) {
				return "", fmt.Errorf("_headers conflicts with content type for %s", path)
			}
			if h.ContentDisposition == "" {
				continue
			}
			if strings.EqualFold(t, "! Content-Disposition") || strings.EqualFold(key, "Content-Disposition") && strings.TrimSpace(val) != h.ContentDisposition {
				return "", fmt.Errorf("_headers conflicts with disposition for %s", path)
			}
			if strings.EqualFold(key, "Content-Disposition") {
				reset = reset || hostSpecific || present
				present = true
			}
		}
		if reset {
			fmt.Fprintf(&result, "\n%s\n  ! Content-Disposition\n  Content-Disposition: %s\n", path, h.ContentDisposition)
			rules++
		} else if !present && h.ContentDisposition != "" {
			fmt.Fprintf(&result, "\n%s\n  Content-Disposition: %s\n", path, h.ContentDisposition)
			rules++
		}
	}
	if rules > 100 {
		return "", fmt.Errorf("_headers has %d rules (limit 100)", rules)
	}
	for _, line := range strings.Split(result.String(), "\n") {
		if utf8.RuneCountInString(line) > 2000 {
			return "", fmt.Errorf("_headers line exceeds 2000 characters")
		}
	}
	return result.String(), nil
}

func matchesHeaderPath(pattern, path string) bool {
	if strings.HasPrefix(pattern, "https://") {
		_, suffix, ok := strings.Cut(strings.TrimPrefix(pattern, "https://"), "/")
		if !ok {
			suffix = ""
		}
		pattern = "/" + suffix
	}
	expr := strings.Builder{}
	start := 0
	for _, idx := range ruleToken.FindAllStringIndex(pattern, -1) {
		expr.WriteString(regexp.QuoteMeta(pattern[start:idx[0]]))
		if pattern[idx[0]] == '*' {
			expr.WriteString(".*")
		} else {
			expr.WriteString("[^/]+")
		}
		start = idx[1]
	}
	expr.WriteString(regexp.QuoteMeta(pattern[start:]))
	matches, _ := regexp.MatchString("^"+expr.String()+"$", path)
	return matches
}
