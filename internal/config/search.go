package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/jmylchreest/colophon/internal/core"
)

// ValidateSearchSources also runs after environment overrides, since an environment
// can change the local label shown next to results.
func ValidateSearchSources(site core.Site) error {
	if len(site.Search.Sources) == 0 {
		return nil
	}
	field := "sites." + site.ID + ".search.sources"
	if !site.Search.Enabled() {
		return &core.ValidationError{Field: field, Msg: "sources require an enabled search mode"}
	}
	labels := map[string]bool{strings.ToLower(site.SearchLabel()): true}
	for i, src := range site.Search.Sources {
		where := fmt.Sprintf("%s[%d]", field, i)
		if len(src.Unknown) > 0 {
			return &core.ValidationError{Field: where, Msg: "unknown source option; expected name, url or site_url"}
		}
		if src.Name == "" || strings.TrimSpace(src.Name) != src.Name || strings.ContainsFunc(src.Name, unicode.IsControl) {
			return &core.ValidationError{Field: where + ".name", Msg: "expected a nonempty display name without surrounding whitespace or controls"}
		}
		key := strings.ToLower(src.Name)
		if labels[key] {
			return &core.ValidationError{Field: where + ".name", Msg: "duplicate search source label: " + src.Name}
		}
		labels[key] = true
		if !publicSearchURL(src.URL) {
			return &core.ValidationError{Field: where + ".url", Msg: "expected an absolute HTTP(S) manifest URL without credentials or fragment"}
		}
		if src.SiteURL != "" && !publicSearchURL(src.SiteURL) {
			return &core.ValidationError{Field: where + ".site_url", Msg: "expected an absolute HTTP(S) site URL without credentials or fragment"}
		}
	}
	return nil
}

func publicSearchURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(value, "\\#") || strings.ContainsFunc(value, unicode.IsSpace) {
		return false
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	return true
}
