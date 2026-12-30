package markdown

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	src := []byte("---\ntitle: Hello\ndate: 2026-06-14\ndraft: true\n---\n\n# Body\n\ntext\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Frontmatter.Title != "Hello" {
		t.Errorf("title = %q", doc.Frontmatter.Title)
	}
	if !doc.Frontmatter.Draft {
		t.Error("draft should be true")
	}
	if got, want := doc.Frontmatter.Date, time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("date = %v, want %v", got, want)
	}
	if doc.Body != "# Body\n\ntext\n" {
		t.Errorf("body = %q", doc.Body)
	}
}

func TestParseNoFrontmatter(t *testing.T) {
	src := []byte("# Just markdown\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Frontmatter.Title != "" {
		t.Errorf("expected empty frontmatter, got %q", doc.Frontmatter.Title)
	}
	if doc.Body != string(src) {
		t.Errorf("body = %q", doc.Body)
	}
}

func TestRoundTrip(t *testing.T) {
	doc := &Document{
		Frontmatter: Frontmatter{Title: "Hello", Persona: "technical", Draft: true},
		Body:        "Body **text**.\n",
	}
	out, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Frontmatter, doc.Frontmatter) {
		t.Errorf("frontmatter round-trip: got %+v want %+v", got.Frontmatter, doc.Frontmatter)
	}
	if got.Body != doc.Body {
		t.Errorf("body round-trip: got %q want %q", got.Body, doc.Body)
	}
	if strings.Contains(string(out), "date:") {
		t.Errorf("zero date should be omitted, got:\n%s", out)
	}
}

func TestDocumentationRoundTrip(t *testing.T) {
	doc, err := Parse([]byte("---\ntype: documentation\ndocs: {slug: '', since: '1.2', order: 2, removed: true}\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	empty := ""
	want := &DocsConfig{Slug: &empty, Since: "1.2", Order: 2, Removed: true}
	if !reflect.DeepEqual(doc.Frontmatter.Docs, want) {
		t.Fatalf("docs = %+v", doc.Frontmatter.Docs)
	}
	out, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Frontmatter.Docs, want) {
		t.Fatalf("after round trip: %+v", again.Frontmatter.Docs)
	}
}

func TestThemeHints(t *testing.T) {
	doc, err := Parse([]byte("---\ntheme:\n  hints:\n    label: Guide\n    open: false\n    columns: 2\n    nav: {section: Start}\n    badges: [new, beta]\n---\nBody"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"label": "Guide", "open": false, "columns": 2, "nav": map[string]any{"section": "Start"}, "badges": []any{"new", "beta"}}
	data, err := doc.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(data)
	if err != nil || !reflect.DeepEqual(again.Frontmatter.Theme.Hints, want) {
		t.Fatalf("round trip %s: %v", data, err)
	}
	for _, s := range []string{"theme: dark", "theme: {other: value}", "theme.hints.label: ignored"} {
		fm, _, err := ParseFrontmatter([]byte("---\n" + s + "\n---\n"))
		if err != nil || len(fm.Theme.Hints) != 0 {
			t.Fatalf("%s: %+v, %v", s, fm, err)
		}
	}
	if _, _, err := ParseFrontmatter([]byte("---\ntheme: {hints: bad}\n---\n")); err == nil {
		t.Fatal("expected a mapping error")
	}
}

func TestFrontmatterSourceLines(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		hint            bool
	}{
		{"first field", "---\ndescription: Setup: first steps\n---\n", "line 2:", true},
		{"leading lines", "\ufeff\r\n \r\n---\r\ntitle: Guide\r\ndescription: Setup: first steps\r\n---\r\n", "line 5:", true},
		{"indentation", "---\ntitle: Guide\n  description: Text\n---\n", "line 3:", false},
		{"unclosed list", "---\ntitle: Guide\ntags: [one, two\n---\n", "line 3:", false},
		{"unclosed mapping", "---\nseo: {title: Guide\n---\n", "line 2:", false},
		{"type error", "---\ntitle: Guide\ndraft: [yes]\n---\n", "line 3:", false},
		{"duplicate key", "---\ntitle: Hello\ntitle: Again\n---\n", `line 3: mapping key "title" already defined at line 2`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.src))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if strings.Contains(err.Error(), "quote") != tc.hint {
				t.Errorf("want quoting hint %t, got %v", tc.hint, err)
			}
		})
	}
}
