package build

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/feed"
)

// feedSpec maps a configured feed name to its output file and MIME type.
var feedSpec = map[string]struct {
	file string
	mime string
}{
	"rss":  {"rss.xml", "application/rss+xml"},
	"atom": {"atom.xml", "application/atom+xml"},
	"json": {"feed.json", "application/feed+json"},
}

// feedFormats is the feeds to emit for a site: its configured federation.feeds, or
// rss+atom+json by default (PLAN §10: always RSS + Atom + JSON Feed).
func feedFormats(site core.Site) []string {
	if len(site.Federation.Feeds) > 0 {
		return site.Federation.Feeds
	}
	return []string{"rss", "atom", "json"}
}

// feedLabels are the visible link labels per format.
var feedLabels = map[string]string{"rss": "RSS", "atom": "Atom", "json": "JSON"}

// FeedURLs returns absolute URLs for a site's feeds keyed by format, for callers (e.g. a
// publisher's site manifest) that need to link to them outside the build itself.
func FeedURLs(site core.Site, baseURL string) map[string]string {
	base := strings.TrimRight(baseURL, "/")
	out := map[string]string{}
	for _, f := range feedFormats(site) {
		if spec, ok := feedSpec[f]; ok {
			out[f] = base + "/" + spec.file
		}
	}
	return out
}

// feedLinks returns visible {label, href} entries for on-page subscribe links. Hrefs
// are base_path-relative so they resolve under serve's /<site>/<env>/ prefix too.
func feedLinks(formats []string, basePath string) []map[string]any {
	var links []map[string]any
	for _, f := range formats {
		spec, ok := feedSpec[f]
		if !ok {
			continue
		}
		links = append(links, map[string]any{"label": feedLabels[f], "href": basePath + spec.file})
	}
	return links
}

// feedDiscoveryLinks returns the <link rel="alternate"> autodiscovery tags for the head.
func feedDiscoveryLinks(site core.Site, formats []string) string {
	base := strings.TrimRight(site.BaseURL, "/")
	var b strings.Builder
	for _, f := range formats {
		spec, ok := feedSpec[f]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, `<link rel="alternate" type="%s" title="%s" href="%s/%s">`,
			spec.mime, html.EscapeString(site.Title), base, spec.file)
	}
	return b.String()
}

// writeFeeds generates the configured feeds plus a sitemap and writes them. The feed
// includes dated pages (posts); the sitemap includes canonical, indexable pages and the home URL.
func writeFeeds(write func(string, []byte) error, site core.Site, cfg *config.Config, formats []string, pages []page) error {
	base := strings.TrimRight(site.BaseURL, "/")

	var items []feed.Item
	sitemap := make([]feed.SitemapEntry, 0, 1+len(pages))
	sitemap = append(sitemap, feed.SitemapEntry{URL: base + "/"})
	for _, p := range pages {
		abs := base + "/" + p.URL
		if !p.noIndex() && (p.SEO == nil || p.SEO.Canonical == "" || p.SEO.Canonical == abs) {
			entry := feed.SitemapEntry{URL: abs}
			if p.hasSEODates() {
				entry.LastMod = p.Published
			}
			sitemap = append(sitemap, entry)
		}
		// Feed items are chronological posts (standing pages like About are nav chrome, not
		// feed entries) that carry a date to order by.
		if !p.Static && !p.Published.IsZero() {
			items = append(items, pageFeedItem(&p, abs))
		}
	}

	fs := feed.Site{Title: site.Title, BaseURL: base, Author: feedByline(cfg), Hubs: webSubHubs(site)}
	if err := writeFeedFiles(write, fs, formats, "", items); err != nil {
		return err
	}

	sm, err := feed.Sitemap(sitemap)
	if err != nil {
		return err
	}
	if err := write("sitemap.xml", sm); err != nil {
		return err
	}

	// robots.txt makes the sitemap discoverable to crawlers (the standard mechanism).
	robots := fmt.Sprintf("User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", base)
	return write("robots.txt", []byte(robots))
}

func pageFeedItem(p *page, abs string) feed.Item {
	it := feed.Item{
		Title:       p.Title,
		URL:         abs,
		Description: p.Description,
		Content:     p.HTML,
		Published:   p.Published,
	}
	// Collect every feed-eligible media file: the audio reading plus any attachment
	// flagged feed: true. RSS carries one <enclosure> (audio wins, else the first
	// attachment); Atom and JSON Feed list the rest too.
	var encs []feed.Enclosure
	if p.HasAudio && p.AudioAbs != "" {
		encs = append(encs, feed.Enclosure{URL: p.AudioAbs, Type: p.AudioType, Length: p.AudioBytes})
	}
	for _, a := range p.Attachments {
		if a.Feed && a.Abs != "" {
			encs = append(encs, feed.Enclosure{URL: a.Abs, Type: a.Type, Length: a.Bytes})
		}
	}
	if len(encs) > 0 {
		it.Enclosure = &encs[0]
		it.Attachments = encs[1:]
	}
	return it
}

func writeFeedFiles(write func(string, []byte) error, fs feed.Site, formats []string, prefix string, items []feed.Item) error {
	renderers := map[string]func(feed.Site, []feed.Item) ([]byte, error){
		"rss": feed.RSS, "atom": feed.Atom, "json": feed.JSON,
	}
	for _, f := range formats {
		spec, ok := feedSpec[f]
		if !ok {
			continue
		}
		fs.Self = strings.TrimRight(fs.BaseURL, "/") + "/" + spec.file // rel="self": this format's own URL (WebSub)
		data, err := renderers[f](fs, items)
		if err != nil {
			return fmt.Errorf("render %s feed: %w", f, err)
		}
		if err := write(prefix+spec.file, data); err != nil {
			return err
		}
	}
	return nil
}

// feedByline derives the feed-level byline from the first configured author. It is the
// reader-facing name (an author), never a persona: the persona is the hidden writing voice
// and must not leak into a public feed.
func feedByline(cfg *config.Config) string {
	if len(cfg.Authors) == 0 {
		return ""
	}
	return cfg.Authors[0].Name
}

var tagRE = regexp.MustCompile(`<[^>]*>`)

// excerpt strips HTML tags from body and returns up to n runes of plain text.
func excerpt(body string, n int) string {
	text := strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(body, "")))
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}
