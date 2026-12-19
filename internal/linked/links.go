// Package linked resolves cross-project navigation in rendered HTML.
package linked

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Bases maps public URL prefixes (without trailing slashes) to alternate roots.
type Bases map[string]string

// Rewrite changes anchor destinations only. Copy untouched source verbatim so
// scripts, code examples and canonical metadata survive the round trip.
func (bases Bases) Rewrite(page []byte) []byte {
	if len(bases) == 0 {
		return page
	}
	return RewriteAnchors(page, bases.Resolve)
}

// RewriteAnchors applies resolve to each anchor href in rendered HTML.
// Returning the original href preserves the entire start tag verbatim.
func RewriteAnchors(page []byte, resolve func(string) string) []byte {
	z := html.NewTokenizer(bytes.NewReader(page))
	var out bytes.Buffer
	start, offset := 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := z.Raw()
		end := offset + len(raw)
		if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && len(raw) > 1 && (raw[1] == 'a' || raw[1] == 'A') {
			token := z.Token()
			if token.Data == "a" && replace(&token, resolve) {
				out.Write(page[start:offset])
				out.WriteString(token.String())
				start = end
			}
		}
		offset = end
	}
	if start == 0 {
		return page
	}
	out.Write(page[start:])
	return out.Bytes()
}

func replace(tag *html.Token, resolve func(string) string) bool {
	for i, attr := range tag.Attr {
		if attr.Key != "href" {
			continue
		}
		href := resolve(attr.Val)
		if href == attr.Val {
			return false
		}
		tag.Attr[i].Val = href
		return true
	}
	return false
}

// Resolve maps an absolute link to the configured environment for its site.
func (bases Bases) Resolve(href string) string {
	if len(bases) == 0 {
		return href
	}
	u, err := url.Parse(href)
	if err != nil || u.User != nil || u.Host == "" {
		return href
	}
	origin := u.Scheme + "://" + u.Host
	path := u.EscapedPath()
	// Prefer the longest matching path, including a possible subdirectory deployment.
	var prefix, base string
	for root, dest := range bases {
		candidate, ok := strings.CutPrefix(root, origin)
		if !ok || (candidate != "" && !strings.HasPrefix(candidate, "/")) {
			continue
		}
		if len(candidate) >= len(prefix) && (path == candidate || strings.HasPrefix(path, candidate+"/")) {
			prefix, base = candidate, dest
		}
	}

	if base == "" {
		return href
	}
	suffix := strings.TrimPrefix(path, prefix)
	if suffix == "" {
		suffix = "/"
	}
	if u.RawQuery != "" || u.ForceQuery {
		suffix += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		suffix += "#" + u.EscapedFragment()
	}
	return strings.TrimRight(base, "/") + suffix
}
