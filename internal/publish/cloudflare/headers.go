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
		host := strings.ToLower(tree.PublicHosts[name])
		present := false
		reset := false
		matches := false
		hostSpecific := false
		otherHost := false
		scopeDisposition := false
		for _, line := range strings.Split(string(raw), "\n") {
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if line[0] != ' ' && line[0] != '\t' {
				pattern := t
				hostPattern := ""
				if absolute, ok := strings.CutPrefix(t, "https://"); ok {
					var suffix string
					hostPattern, suffix, _ = strings.Cut(absolute, "/")
					pattern = "/" + suffix
				}
				hostSpecific = hostPattern != ""
				otherHost = hostSpecific && host != "" && !matchesHeaderPattern(strings.ToLower(hostPattern), host, "[^.]+")
				matches = matchesHeaderPattern(pattern, path, "[^/]+")
				continue
			}
			if !matches {
				continue
			}
			key, val, _ := strings.Cut(t, ":")
			disposition := strings.EqualFold(key, "Content-Disposition")
			detachDisposition := strings.EqualFold(t, "! Content-Disposition")
			if otherHost {
				// A path-only rule would also run on this host and could join or
				// undo the operator's header. Scope our rule to the public host.
				scopeDisposition = scopeDisposition || disposition || detachDisposition
				continue
			}
			if h.ContentType != "" && (strings.EqualFold(t, "! Content-Type") || strings.EqualFold(key, "Content-Type") && strings.TrimSpace(val) != h.ContentType) {
				return "", fmt.Errorf("_headers conflicts with content type for %s", path)
			}
			if h.ContentDisposition == "" {
				continue
			}
			if detachDisposition || disposition && strings.TrimSpace(val) != h.ContentDisposition {
				return "", fmt.Errorf("_headers conflicts with disposition for %s", path)
			}
			if disposition {
				reset = reset || hostSpecific || present
				present = true
			}
		}
		if scopeDisposition {
			path = "https://" + host + path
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

func matchesHeaderPattern(pattern, value, placeholder string) bool {
	expr := strings.Builder{}
	start := 0
	for _, idx := range ruleToken.FindAllStringIndex(pattern, -1) {
		expr.WriteString(regexp.QuoteMeta(pattern[start:idx[0]]))
		if pattern[idx[0]] == '*' {
			expr.WriteString(".*")
		} else {
			expr.WriteString(placeholder)
		}
		start = idx[1]
	}
	expr.WriteString(regexp.QuoteMeta(pattern[start:]))
	matches, _ := regexp.MatchString("^"+expr.String()+"$", value)
	return matches
}
