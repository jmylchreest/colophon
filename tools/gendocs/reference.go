package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/skills"
	"github.com/jmylchreest/colophon/markdown"
)

func codes(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return "`" + strings.Join(names, "`, `") + "`"
}

func providerTable(providers []generate.ProviderInfo, speech bool) string {
	var b strings.Builder
	if speech {
		b.WriteString("| Provider | Default model | Default voice | API key variable |\n|---|---|---|---|\n")
	} else {
		b.WriteString("| Provider | Default model | API key variable |\n|---|---|---|\n")
	}
	for _, p := range providers {
		model := "Set `model`"
		if p.Model != "" {
			model = codes([]string{p.Model})
		}
		keys := codes(p.KeyEnv)
		if keys == "" {
			keys = "None"
		}
		if p.Name == "custom" {
			keys = "Set `api_key`"
		}
		fmt.Fprintf(&b, "| `%s` | %s | ", p.Name, model)
		if speech {
			voice := "Tool default"
			if p.Voice != "" {
				voice = codes([]string{p.Voice})
			}
			fmt.Fprintf(&b, "%s | ", voice)
		}
		fmt.Fprintf(&b, "%s |\n", keys)
	}
	return strings.TrimSpace(b.String())
}

func yamlKeys(v any) []string {
	var keys []string
	t := reflect.TypeOf(v)
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if name != "" && name != "-" {
			keys = append(keys, name)
		}
	}
	slices.Sort(keys)
	return keys
}

func configIndex() string {
	var b strings.Builder
	b.WriteString("## Find a setting\n\nEach row lists the keys you can use directly inside that part of the file. Sources and publishers also accept settings specific to their driver.\n\n| Where | Keys |\n|---|---|\n")
	for _, section := range []struct {
		name  string
		value any
	}{
		{"Top level", config.Config{}},
		{"Each site", core.Site{}},
		{"Each environment", config.Environment{}},
		{"Each source", config.SourceConfig{}},
		{"Each publisher", config.PublisherConfig{}},
		{"`generation`", core.Generation{}},
		{"`generation.image`", core.ImageGen{}},
		{"`generation.speech`", core.SpeechGen{}},
	} {
		fmt.Fprintf(&b, "| %s | %s |\n", section.name, codes(yamlKeys(section.value)))
	}
	return b.String() + "\n## Annotated example\n\n"
}

// Keep the explanations in the guide, and require a row for every public field.
func checkFields(body string) error {
	_, table, _ := strings.Cut(body, "## Frontmatter fields")
	_, table, _ = strings.Cut(table, "| Field | Meaning |")
	table, _, _ = strings.Cut(table, "\n\n")
	rows := regexp.MustCompile("(?m)^\\| (`[a-z_.]+`(?:, `[a-z_.]+`)*) \\|").FindAllStringSubmatch(table, -1)
	keys := yamlKeys(markdown.Frontmatter{})
	for _, row := range rows {
		for _, field := range strings.Split(row[1], ", ") {
			key, _, _ := strings.Cut(strings.Trim(field, "`"), ".")
			if i := slices.Index(keys, key); i >= 0 {
				keys = slices.Delete(keys, i, i+1)
			}
		}
	}
	if len(keys) > 0 {
		return fmt.Errorf("missing frontmatter explanations for %v", keys)
	}
	return nil
}

// Read the map literals at the point where each renderer creates its context.
// Avoid collecting nested maps (such as fields of an individual list item).
func variableIndex() (string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(docsDir, "../internal/build/build.go"), nil, 0)
	if err != nil {
		return "", err
	}
	contexts := map[string][]string{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || (fn.Name.Name != "Run" && fn.Name.Name != "render") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
				return true
			}
			id, ok := a.Lhs[0].(*ast.Ident)
			lit, isLit := a.Rhs[0].(*ast.CompositeLit)
			if !ok || id.Name != "ctx" || !isLit {
				return true
			}
			for _, elt := range lit.Elts {
				pair, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := pair.Key.(*ast.BasicLit)
				if !ok {
					continue
				}
				if name, e := strconv.Unquote(key.Value); e == nil {
					contexts[fn.Name.Name] = append(contexts[fn.Name.Name], name)
				}
			}
			return false
		})
	}
	page, index := contexts["Run"], contexts["render"]
	if len(page) == 0 || len(index) == 0 {
		return "", fmt.Errorf("cannot find page and listing contexts")
	}
	var both, post, list []string
	for _, k := range page {
		if slices.Contains(index, k) {
			both = append(both, k)
		} else {
			post = append(post, k)
		}
	}
	for _, k := range index {
		if !slices.Contains(page, k) {
			list = append(list, k)
		}
	}
	slices.Sort(both)
	slices.Sort(post)
	slices.Sort(list)
	return fmt.Sprintf("| Template | Variables |\n|---|---|\n| Both | %s |\n| `page.html` | %s |\n| `index.html` | %s |", codes(both), codes(post), codes(list)), nil
}

func skillTable() (string, error) {
	all, err := skills.Embedded()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("| Skill | What you can ask for |\n|---|---|\n")
	for _, s := range all {
		var fm struct{ Metadata map[string]string }
		header, _, _ := strings.Cut(s.Content, "\n---\n")
		if err := yaml.Unmarshal([]byte(header), &fm); err != nil {
			return "", fmt.Errorf("%s: %w", s.Name, err)
		}
		desc := fm.Metadata["short-description"]
		if desc == "" {
			return "", fmt.Errorf("%s needs metadata.short-description", s.Name)
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", s.Name, strings.ReplaceAll(desc, "|", "\\|"))
	}
	return strings.TrimSpace(b.String()), nil
}

func expandReference(src, body string) (string, error) {
	var name, value string
	var err error
	switch src {
	case "writing.md":
		name = "post"
		value, err = postBody(body)
	case "content.md":
		return body, checkFields(body)
	case "skills.md":
		name = "skills"
		value, err = skillTable()
	case "image-generation.md":
		name = "images"
		value = providerTable(generate.ImagePresets(), false)
	case "text-to-speech.md":
		name = "speech"
		value = providerTable(generate.SpeechPresets(), true)
	case "themes.md":
		name = "variables"
		value, err = variableIndex()
	default:
		return body, nil
	}
	if err != nil {
		return "", err
	}
	marker := "<!-- generated:" + name + " -->"
	if strings.Count(body, marker) != 1 {
		return "", fmt.Errorf("expected one %s in %s", marker, src)
	}
	return strings.Replace(body, marker, value, 1), nil
}
