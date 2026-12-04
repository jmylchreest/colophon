package docref

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

func fixture(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

const spec = `openapi: 3.1.0
info: {title: Colophon feed, version: '1'}
servers: [{url: ../../}]
paths:
  /items/{name}:
    parameters:
      - {$ref: '#/components/parameters/Name'}
    get:
      operationId: getItem
      summary: Read an item
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Item'}
    delete:
      operationId: deleteItem
      responses: {'204': {description: Removed}}
components:
  parameters:
    Name: {in: path, name: name, required: true, schema: {type: string}}
  schemas:
    Item: {type: object, properties: {description: {type: string}}}
`

func TestExpand(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "assets/spec.yaml", spec)
	fixture(t, root, "assets/example.go", "package example\n\nfunc First() {}\n\n// Second returns a label.\nfunc Second() string { return \"<user>\" }\n")
	body := "Before\n\n~~~~markdown\n```openapi\nspec: missing.yaml\n```\n~~~~\n\n```openapi\nspec: ../assets/spec.yaml\noperationId: getItem\n```\n\n```coderef\nfile: ../assets/example.go\nsymbol: Second\nsource: https://example.org/blob/abc/example.go\n```\nAfter\n"
	got, err := Expand(root, "guide/example.md", body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"spec: missing.yaml", "Read an item", "/items/{name}", "getItem", "application/json", "description", "data-docref-form", "func Second()", "&lt;user&gt;", "#L5-L6", "After\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, bad := range []string{"deleteItem", "func First()"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
}

// The live controls sit outside both horizontally scrollable reference tables.
func TestOperationPanelMarkup(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "spec.yaml", spec)
	page, err := Expand(root, "index.md", "```openapi\nspec: spec.yaml\noperationId: getItem\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`<caption>Documented responses</caption>`, `</table></div><details hidden data-docref-try>`, `Try this operation <code><span>GET</span> <span data-docref-target>/items/{name}</span></code>`, `<output aria-live="polite"></output>`, `aria-label="Response body"`} {
		if !strings.Contains(page, part) {
			t.Errorf("missing panel markup %q", part)
		}
	}
}
func TestReferenceErrors(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "spec.yaml", spec)
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, block := range []string{"coderef\nfile: ../escape", "coderef\nfile: link", "coderef\nfile: .git/config", "coderef\nfile: spec.yaml\nsource: javascript:code", "openapi\nspec: https://example.org/spec", "openapi\nspec: spec.yaml\noperationId: typo", "openapi\nspec: spec.yaml\nunknown: yes"} {
		if _, err := Expand(root, "a.md", "```"+block+"\n```\n"); err == nil {
			t.Errorf("accepted %s", block)
		}
	}
}
func TestTryAvailability(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		forms     int
	}{{"relative server", spec, 1}, {"external server", strings.Replace(spec, "../../", "https://api.example.org", 1), 0}, {"required security", strings.Replace(spec, "paths:", "security: [{key: []}]\npaths:", 1), 0}, {"complex parameter", strings.Replace(spec, "schema: {type: string}", "schema: {type: array}", 1), 0}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			fixture(t, root, "spec.yaml", tc.doc)
			got, err := Expand(root, "a.md", "```openapi\nspec: spec.yaml\n```\n")
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(got, "data-docref-form"); n != tc.forms {
				t.Errorf("got %d forms, want %d", n, tc.forms)
			}
		})
	}
}

func TestPinnedReference(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "spec.yml", spec)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(spec)))
	for _, config := range []string{"openapi\nspec: spec.yml", "coderef\nfile: spec.yml"} {
		if _, err := Expand(root, "index.md", "```"+config+"\nsha256: "+sum+"\n```\n"); err != nil {
			t.Fatal(err)
		}
		if _, err := Expand(root, "index.md", "```"+config+"\nsha256: "+strings.Repeat("a", 64)+"\n```\n"); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
			t.Errorf("unexpected error %v", err)
		}
	}
}

func TestReferenceSourceStaysText(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "help.txt", "Use <label>\n\n**literal**\n")
	fixture(t, root, "spec.yaml", strings.Replace(spec, "Read an item", "'Read <label>'", 1))
	body := "```coderef\nfile: help.txt\n```\n\n```openapi\nspec: spec.yaml\n```\n"
	expanded, err := Expand(root, "page.md", body)
	if err != nil {
		t.Fatal(err)
	}
	var html bytes.Buffer
	if err := goldmark.New(goldmark.WithRendererOptions(gmhtml.WithUnsafe())).Convert([]byte(expanded), &html); err != nil {
		t.Fatal(err)
	}
	output := html.String()
	for _, want := range []string{"Use &lt;label&gt;&#10;&#10;**literal**", `<h3 id="_api_2_id_getItem">Read &lt;label&gt;</h3>`} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in %s", want, output)
		}
	}
}
func TestUnsupportedDocuments(t *testing.T) {
	for _, doc := range []string{strings.Replace(spec, "#/components/parameters/Name", "other.yaml#/parameters/Name", 1), strings.Replace(spec, "#/components/parameters/Name", "#/missing", 1), strings.Replace(spec, "3.1.0", "2.0", 1), spec + "---\nother: document\n", strings.Replace(spec, "Name: {in: path, name: name, required: true, schema: {type: string}}", "Name: {$ref: '#/components/parameters/Name'}", 1)} {
		root := t.TempDir()
		fixture(t, root, "spec.yaml", doc)
		if _, err := Expand(root, "page.md", "```openapi\nspec: spec.yaml\n```\n"); err == nil {
			t.Error("accepted invalid document")
		}
	}
}
func TestMethodSelection(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "item.go", "package item\ntype Box[T any] struct{}\nfunc (x *Box[T]) Close() {}\n")
	got, err := Expand(root, "page.md", "~~~coderef\r\nfile: item.go\r\nsymbol: Box.Close\r\n~~~")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "func (x *Box[T]) Close()") || strings.Contains(got, "type Box[T any]") {
		t.Error(got)
	}
}

func TestOperationReferenceInheritance(t *testing.T) {
	// The path item adds an external server alongside its reference. Its operations can
	// still be rendered, while the inherited server disqualifies the local request form.
	doc := `openapi: 3.1.0
paths:
  /current:
    $ref: '#/components/pathItems/Shared'
    servers: [{url: https://example.org}]
components:
  pathItems:
    Shared:
      get:
        operationId: currentFeed
        responses: {'200': {description: OK}}
`
	root := t.TempDir()
	fixture(t, root, "spec.yml", doc)
	got, err := Expand(root, "page.md", "```openapi\nspec: spec.yml\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "data-docref-form") || !strings.Contains(got, `id="_api_1_id_currentFeed"`) {
		t.Error(got)
	}
}
func TestMalformedParameterLists(t *testing.T) {
	for _, parameters := range []string{"{name: q, in: query}", "false", "[{name: q, in: query}, {name: q, in: query}]"} {
		root := t.TempDir()
		fixture(t, root, "spec.yml", "openapi: 3.1.0\npaths:\n  /feed:\n    get:\n      parameters: "+parameters+"\n      responses: {'200': {description: OK}}\n")
		if _, err := Expand(root, "page.md", "```openapi\nspec: spec.yml\n```\n"); err == nil {
			t.Errorf("accepted %s", parameters)
		}
	}
}
func TestLocalPointerArrayIndex(t *testing.T) {
	d := specDoc{object{"entries": []any{object{"description": "OK"}}}}
	if v, err := d.resolve(object{"$ref": "#/entries/0"}); err != nil || str(v["description"]) != "OK" {
		t.Fatalf("got %v, %v", v, err)
	}
}

func TestOperationFragments(t *testing.T) {
	root := t.TempDir()
	fixture(t, root, "spec.yml", spec)
	body := "## API 1 1\n\n```openapi\nspec: spec.yml\n```\n"
	expanded, err := Expand(root, "page.md", body)
	if err != nil {
		t.Fatal(err)
	}
	var html bytes.Buffer
	if err := goldmark.New(goldmark.WithParserOptions(parser.WithAutoHeadingID()), goldmark.WithRendererOptions(gmhtml.WithUnsafe())).Convert([]byte(expanded), &html); err != nil {
		t.Fatal(err)
	}
	if strings.Count(html.String(), `id="api-1-1"`) != 1 || strings.Count(html.String(), `id="_api_1_id_getItem"`) != 1 {
		t.Error(html.String())
	}
}
