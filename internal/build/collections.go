package build

import (
	"fmt"
	"sort"

	"github.com/jmylchreest/colophon/internal/render"
)

func collectionPath(name string) string { return "groups/" + slugifySegment(name) + "/" }

type collectionIndex struct{ name, path string }

// Reserve routes before writing entries so a generated listing cannot replace authored content.
func collectionIndexes(groups map[string][]map[string]any, pages []page) ([]collectionIndex, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	taken := map[string]string{}
	for _, p := range pages {
		taken[p.URL] = p.SourcePath
		for _, alias := range p.Aliases {
			taken[alias+"/"] = p.SourcePath
		}
	}
	if source, ok := taken["groups/"]; ok {
		return nil, fmt.Errorf("collection directory groups/ conflicts with %q", source)
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	var indexes []collectionIndex
	for _, name := range names {
		slug := slugifySegment(name)
		if slug == "" {
			return nil, fmt.Errorf("collection %q has an empty URL slug", name)
		}
		route := collectionPath(name)
		if other, ok := taken[route]; ok {
			return nil, fmt.Errorf("collection %q at %s conflicts with %q", name, route, other)
		}
		taken[route] = name
		indexes = append(indexes, collectionIndex{name, route})
	}
	return indexes, nil
}

func (c listingChrome) writeCollection(write func(string, []byte) error, eng render.Engine, route, title string, items []map[string]any) error {
	extra := map[string]any{"group_directory": route == "groups/", "group_index": true, "collection_index": true, "path": route, "href": c.basePath + route, "permalink": absURL(c.baseURL, route), "seo_head": c.seoHead(route, title, false)}
	if route != "groups/" {
		site := c.site
		site.BaseURL = absURL(c.baseURL, route)
		site.Title += " · " + title
		formats := feedFormats(site)
		extra["feeds"] = feedLinks(formats, c.basePath+route)
		extra["feed_head"] = feedDiscoveryLinks(site, formats) + webmentionHead(c.site)
	}
	data, err := c.render(eng, title, items, extra)
	if err != nil {
		return err
	}
	return write(route+"index.html", data)
}
