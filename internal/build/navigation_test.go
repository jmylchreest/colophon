package build

import (
	"reflect"
	"testing"
	"time"
)

func TestPageNavigation(t *testing.T) {
	first, second := 0, 10
	pages := []page{
		{URL: "last/", Title: "A", Static: true},
		{URL: "dated/", Title: "B", Position: &second, Static: true, Published: time.Unix(100, 0)},
		{URL: "first/", Title: "Z", Position: &first, Static: true},
		{URL: "alpha/", Title: "A", Position: &second, Static: true},
		{URL: "z/", Title: "B", Position: &second, Static: true},
		{URL: "a/", Title: "B", Position: &second, Static: true},
		{URL: "hidden/", Static: true, NavHidden: true},
		{URL: "post/", Position: &first},
	}
	var got []string
	links := navigationGroups(pages, "/blog/")["nav_pages"]
	for _, link := range links {
		got = append(got, link["url"].(string))
	}
	want := []string{"/blog/first/", "/blog/alpha/", "/blog/dated/", "/blog/a/", "/blog/z/", "/blog/last/"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNavigationGroupCollisions(t *testing.T) {
	groups := navigationGroups([]page{
		{Title: "A", Static: true, Type: "nav_pages", Group: "nav_pages"},
		{Title: "B", Type: "post", Group: "nav_pages"},
		{Title: "C", Static: true, Type: "page", Group: "pages"},
		{Title: "D", Type: "post", Group: "nav_pages", NavHidden: true},
	}, "/")
	for key, want := range map[string][]string{"nav_pages": {"A", "B", "C"}, "pages": {"C"}} {
		var got []string
		for _, link := range groups[key] {
			got = append(got, link["title"].(string))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("group %q got %v, want %v", key, got, want)
		}
	}
}
