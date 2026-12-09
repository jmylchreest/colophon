package build

import (
	"bytes"
	"strings"
	"time"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var manualGroupKey = parser.NewContextKey()

// The Markdown parser invokes this only in inline prose, leaving code examples and
// the original versioned Markdown objects intact.
type manualGroupParser struct{}

func (manualGroupParser) Trigger() []byte { return []byte{'['} }
func (manualGroupParser) Parse(_ ast.Node, r text.Reader, ctx parser.Context) ast.Node {
	links, _ := ctx.Get(manualGroupKey).(linkResolver)
	line, _ := r.PeekLine()
	if len(links) == 0 || !bytes.HasPrefix(line, []byte("[[group:")) {
		return nil
	}
	end := bytes.Index(line, []byte("]]"))
	if end < 0 {
		return nil
	}
	target, label, hasLabel := strings.Cut(string(line[2:end]), "|")
	key, anchor, _ := strings.Cut(target, "#")
	href := links[strings.ToLower(strings.TrimSpace(key))]
	if !hasLabel {
		label = key
	}
	r.Advance(end + 2)
	name := ast.NewString([]byte(label))
	if href == "" {
		return name
	}
	if anchor != "" {
		href += "#" + headingAnchor(anchor)
	}
	link := ast.NewLink()
	link.Destination = []byte(href)
	link.AppendChild(link, name)
	return link
}

func manualCollectionLinks(docs []sourceDoc, base string, drafts bool, now time.Time) linkResolver {
	links := linkResolver{"group:nav_pages": base + collectionPath("nav_pages")}
	for _, d := range docs {
		fm := d.doc.Frontmatter
		if fm.NavHidden || !drafts && (fm.Draft || fm.PublishAfter != nil && now.Before(*fm.PublishAfter)) {
			continue
		}
		typ := resolvePageType(fm)
		for group := range groupMembership(typ, fm.Static || standingType(typ), strings.ToLower(strings.TrimSpace(fm.Group))) {
			links["group:"+group] = base + collectionPath(group)
		}
	}
	return links
}
