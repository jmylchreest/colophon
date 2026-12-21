package build

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Stream rendered HTML so even documents beyond the HTML tree builder's
// nesting limit retain their text. Inline tags can split a highlighted word.
func htmlToText(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return strings.Join(strings.Fields(s), " ")
	}
	var text strings.Builder
	var skipped string
	var depth int
	afterImage := false
	z := html.NewTokenizer(strings.NewReader(s))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return strings.Join(strings.Fields(text.String()), " ")
		}
		t := z.Token()
		if depth > 0 {
			if t.Data == skipped {
				switch kind {
				case html.StartTagToken:
					depth++
				case html.EndTagToken:
					depth--
				}
			}
			continue
		}
		switch kind {
		case html.TextToken:
			// Separate alt text from an adjacent word, but keep punctuation attached.
			if r, _ := utf8.DecodeRuneInString(t.Data); afterImage && !unicode.IsPunct(r) {
				text.WriteByte(' ')
			}
			afterImage = false
			text.WriteString(t.Data)
			continue
		case html.StartTagToken, html.SelfClosingTagToken:
			if skipSearchElement(t) {
				if kind == html.StartTagToken && !voidSearchElement(t.DataAtom) {
					skipped, depth = t.Data, 1
				}
				continue
			}
			if t.DataAtom == atom.Img {
				for _, a := range t.Attr {
					if a.Key == "alt" && strings.TrimSpace(a.Val) != "" {
						text.WriteByte(' ')
						text.WriteString(strings.TrimSpace(a.Val))
						afterImage = true
						break
					}
				}
			}
		case html.EndTagToken:
		default:
			continue
		}
		switch t.DataAtom {
		case atom.Address, atom.Article, atom.Aside, atom.Blockquote, atom.Br, atom.Caption,
			atom.Dd, atom.Details, atom.Div, atom.Dl, atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure,
			atom.Footer, atom.Form, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
			atom.Header, atom.Hr, atom.Legend, atom.Li, atom.Main, atom.Nav, atom.Ol, atom.P, atom.Pre,
			atom.Section, atom.Summary, atom.Table, atom.Td, atom.Th, atom.Tr, atom.Ul:
			text.WriteByte(' ')
			afterImage = false
		}
	}
}

func skipSearchElement(t html.Token) bool {
	switch t.DataAtom {
	case atom.Script, atom.Style, atom.Template, atom.Noscript:
		return true
	}
	for _, a := range t.Attr {
		if a.Key == "hidden" || a.Key == "aria-hidden" && strings.EqualFold(a.Val, "true") {
			return true
		}
	}
	return false
}

// Hidden void elements have no closing tag to resume extraction at.
func voidSearchElement(tag atom.Atom) bool {
	switch tag {
	case atom.Area, atom.Base, atom.Br, atom.Col, atom.Embed, atom.Hr, atom.Img, atom.Input,
		atom.Link, atom.Meta, atom.Param, atom.Source, atom.Track, atom.Wbr:
		return true
	}
	return false
}
