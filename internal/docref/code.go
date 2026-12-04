package docref

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"path"
	"strings"
)

type codeConfig struct {
	SHA256 string `yaml:"sha256"`
	File   string `yaml:"file"`
	Symbol string `yaml:"symbol"`
	Source string `yaml:"source"`
}

func codeReference(root, file string, data []byte) (string, error) {
	var c codeConfig
	if err := decode(data, &c); err != nil {
		return "", err
	}
	src, err := localFile(root, file, c.File, c.SHA256)
	if err != nil {
		return "", err
	}
	sample := strings.TrimSuffix(string(src), "\n")
	first, last := 1, strings.Count(sample, "\n")+1
	if c.Symbol != "" {
		if path.Ext(c.File) != ".go" {
			return "", fmt.Errorf("symbol selection requires a Go file")
		}
		first, last, err = symbolLines(c.File, src, c.Symbol)
		if err != nil {
			return "", err
		}
		lines := strings.Split(string(src), "\n")
		sample = strings.Join(lines[first-1:last], "\n")
	}
	caption := escape(c.File)
	if c.Symbol != "" {
		caption += " · " + escape(c.Symbol)
	}
	if c.Source != "" {
		u, err := url.Parse(c.Source)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return "", fmt.Errorf("source must be an absolute HTTPS file URL without credentials or a fragment")
		}
		u.Fragment = fmt.Sprintf("L%d-L%d", first, last)
		caption = fmt.Sprintf(`<a href="%s">%s (lines %d–%d)</a>`, escape(u.String()), caption, first, last)
	}
	return fmt.Sprintf(`<figure class="code-reference"><figcaption>%s</figcaption><pre><code>%s</code></pre></figure>`, caption, escape(sample)), nil
}
func symbolLines(file string, src []byte, symbol string) (int, int, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return 0, 0, err
	}
	var decl ast.Decl
	var start token.Pos
	for _, d := range parsed.Decls {
		var name string
		var comment *ast.CommentGroup
		match := false
		switch v := d.(type) {
		case *ast.FuncDecl:
			name = v.Name.Name
			comment = v.Doc
			if v.Recv != nil && len(v.Recv.List) > 0 {
				name = receiverName(v.Recv.List[0].Type) + "." + name
			}
			match = name == symbol
		case *ast.GenDecl:
			comment = v.Doc
			for _, s := range v.Specs {
				switch v := s.(type) {
				case *ast.TypeSpec:
					match = match || v.Name.Name == symbol
				case *ast.ValueSpec:
					for _, n := range v.Names {
						match = match || n.Name == symbol
					}
				}
			}
		}
		if match {
			if decl != nil {
				return 0, 0, fmt.Errorf("ambiguous Go symbol %q", symbol)
			}
			decl = d
			start = d.Pos()
			if comment != nil {
				start = comment.Pos()
			}
		}
	}
	if decl == nil {
		return 0, 0, fmt.Errorf("unknown Go symbol %q", symbol)
	}
	return fset.PositionFor(start, false).Line, fset.PositionFor(decl.End(), false).Line, nil
}

// A method on *Table[K, V] is addressed as Table.Lookup, the spelling used by go doc.
func receiverName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	case *ast.ParenExpr:
		return receiverName(t.X)
	default:
		return ""
	}
}
