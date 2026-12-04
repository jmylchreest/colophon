package build

import (
	"fmt"
	"html"
	"strings"
)

type manualNav struct {
	label, slug string
	linked      bool
	children    []*manualNav
	byName      map[string]*manualNav
}

func manualTree(pages []manualPage) *manualNav {
	root := &manualNav{}
	for _, p := range pages {
		n := root
		if p.Slug != "" {
			for _, part := range strings.Split(p.Slug, "/") {
				child := n.byName[part]
				if child == nil {
					child = &manualNav{label: strings.ReplaceAll(strings.ReplaceAll(part, "-", " "), "_", " ")}
					if n.byName == nil {
						n.byName = make(map[string]*manualNav)
					}
					n.byName[part] = child
					n.children = append(n.children, child)
				}
				n = child
			}
		}
		n.label, n.slug, n.linked = p.Title, p.Slug, true
	}
	return root
}

func (n *manualNav) html(base, current string) string {
	var b strings.Builder
	n.write(&b, base, current)
	return b.String()
}

func (n *manualNav) write(b *strings.Builder, base, current string) {
	label := html.EscapeString(n.label)
	if n.linked {
		state := ""
		if n.slug == current {
			state = ` aria-current="page"`
		}
		dest := base
		if n.slug != "" {
			dest += n.slug + "/"
		}
		fmt.Fprintf(b, `<a href="%s"%s>%s</a>`, html.EscapeString(dest), state, label)
	} else {
		fmt.Fprintf(b, "<span>%s</span>", label)
	}
	if len(n.children) > 0 {
		b.WriteString("<ul>")
		for _, child := range n.children {
			b.WriteString("<li>")
			child.write(b, base, current)
			b.WriteString("</li>")
		}
		b.WriteString("</ul>")
	}
}
