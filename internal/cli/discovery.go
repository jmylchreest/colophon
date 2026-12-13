package cli

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/html"
)

// Colophon writes the site root first. Use its path as the deployment prefix,
// including when public/ itself is mounted below a subdirectory.
func visitSitemap(dir string, visit func(string, []byte)) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile("sitemap.xml")
	if err != nil {
		return "", err
	}
	var sm struct {
		XMLName xml.Name `xml:"urlset"`
		URLs    []string `xml:"url>loc"`
	}
	if err = xml.Unmarshal(data, &sm); err != nil {
		return "", err
	}
	if len(sm.URLs) == 0 {
		return "", fmt.Errorf("empty sitemap")
	}
	base := sm.URLs[0]
	seen := map[string]bool{}
	for _, loc := range sm.URLs {
		u, e := url.Parse(loc)
		if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(loc, "?#") || !strings.HasPrefix(loc, base) || !strings.HasSuffix(loc, "/") || seen[loc] {
			return "", fmt.Errorf("invalid or duplicate sitemap URL %q", loc)
		}
		seen[loc] = true
		file, e := url.PathUnescape(strings.TrimPrefix(loc, base) + "index.html")
		if e != nil || !fs.ValidPath(file) {
			return "", fmt.Errorf("invalid path %q", loc)
		}
		page, e := root.ReadFile(file)
		if e != nil {
			return "", fmt.Errorf("%s: %w", loc, e)
		}
		visit(loc, page)
	}
	return base, nil
}

func checkSEO(dir string, r *report) {
	titles := map[string]string{}
	base, err := visitSitemap(dir, func(loc string, data []byte) {
		doc, e := html.Parse(bytes.NewReader(data))
		if e != nil {
			r.err("%s: %v", loc, e)
			return
		}
		var title, desc, canonical, image string
		var links, h1 int
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			attr := func(key string) string {
				for _, a := range n.Attr {
					if a.Key == key {
						return strings.TrimSpace(a.Val)
					}
				}
				return ""
			}
			switch n.Data {
			case "title":
				if n.Parent.Data == "head" && n.FirstChild != nil {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "link":
				if strings.EqualFold(attr("rel"), "canonical") {
					links++
					canonical = attr("href")
				}
			case "h1":
				h1++
			case "meta":
				switch strings.ToLower(attr("name")) {
				case "description":
					desc = attr("content")
				case "robots":
					if strings.Contains(strings.ToLower(attr("content")), "noindex") {
						r.err("%s: noindex page in sitemap", loc)
					}
				}
				if attr("property") == "og:image" {
					image = attr("content")
				}
			}
		}
		if title == "" {
			r.err("%s: missing title", loc)
		} else if prev := titles[title]; prev != "" {
			r.warn("%s: same title as %s", loc, prev)
		} else {
			titles[title] = loc
		}
		if links != 1 || canonical != loc {
			r.err("%s: expected one matching canonical, found %d (%s)", loc, links, canonical)
		}
		if desc == "" {
			r.warn("%s: missing description", loc)
		}
		if image == "" {
			r.warn("%s: missing og:image", loc)
		}
		if h1 != 1 {
			r.warn("%s: found %d h1 headings", loc, h1)
		}
	})
	if err != nil {
		r.err("SEO: build the site first and check sitemap.xml: %v", err)
		return
	}
	robots, _ := os.ReadFile(dir + "/robots.txt")
	if !strings.Contains(string(robots), "Sitemap: "+base+"sitemap.xml") {
		r.err("robots.txt: missing sitemap for %s", base)
	}
	if _, err := os.Stat(dir + "/404.html"); err != nil {
		r.warn("missing 404.html")
	}
}
