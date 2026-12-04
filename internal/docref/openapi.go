package docref

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type apiConfig struct {
	SHA256      string `yaml:"sha256"`
	Spec        string `yaml:"spec"`
	OperationID string `yaml:"operationId"`
}

type object = map[string]any

func obj(v any) object { o, _ := v.(object); return o }
func list(v any) []any { a, _ := v.([]any); return a }
func str(v any) string { s, _ := v.(string); return s }

// Use the YAML tree to preserve numeric HTTP status keys, reject duplicate keys and
// avoid expanding aliases. Both YAML and JSON OpenAPI documents take this path.
func yamlValue(n *yaml.Node, depth int) (any, error) {
	if depth > 96 {
		return nil, fmt.Errorf("OpenAPI nesting limit exceeded")
	}
	switch n.Kind {
	case yaml.MappingNode:
		o := object{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("non-scalar OpenAPI key at line %d", k.Line)
			}
			if _, exists := o[k.Value]; exists {
				return nil, fmt.Errorf("duplicate OpenAPI key %q at line %d", k.Value, k.Line)
			}
			v, err := yamlValue(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			if k.Value == "$ref" && !strings.HasPrefix(str(v), "#/") {
				return nil, fmt.Errorf("only local JSON pointer references are supported (line %d)", k.Line)
			}
			o[k.Value] = v
		}
		return o, nil
	case yaml.SequenceNode:
		a := make([]any, 0, len(n.Content))
		for _, entry := range n.Content {
			v, err := yamlValue(entry, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		return a, nil
	case yaml.ScalarNode:
		return n.Value, nil
	default:
		return nil, fmt.Errorf("unsupported OpenAPI YAML node at line %d", n.Line)
	}
}

type specDoc struct{ root object }

// Resolve the object currently needed for display. Recursive schema properties stay lazy.
func (d specDoc) resolve(value any) (object, error) { return d.resolveObject(value, false) }

func (d specDoc) resolveObject(value any, pathItem bool) (object, error) {
	var referring []object
	o := obj(value)
	for depth := 0; depth < 64; depth++ {
		if o == nil {
			return nil, fmt.Errorf("expected OpenAPI object")
		}
		ref, ok := o["$ref"]
		if !ok {
			if len(referring) == 0 {
				return o, nil
			}
			merged := maps.Clone(o)
			for i := len(referring) - 1; i >= 0; i-- {
				for k, v := range referring[i] {
					if k == "$ref" {
						continue
					}
					if !pathItem && k != "description" && k != "summary" {
						return nil, fmt.Errorf("unsupported sibling %q beside $ref; bundle this object explicitly", k)
					}
					if _, conflict := merged[k]; conflict && k != "description" && k != "summary" {
						return nil, fmt.Errorf("ambiguous %s beside $ref; bundle this object explicitly", k)
					}
					merged[k] = v
				}
			}
			return merged, nil
		}
		if len(o) > 1 {
			referring = append(referring, o)
		}
		target := any(d.root)
		pointer, err := url.PathUnescape(strings.TrimPrefix(str(ref), "#/"))
		if err != nil {
			return nil, fmt.Errorf("invalid reference %q", ref)
		}
		for _, part := range strings.Split(pointer, "/") {
			key := jsonPointerEscapes.Replace(part)
			switch node := target.(type) {
			case object:
				target = node[key]
			case []any:
				i, err := strconv.Atoi(key)
				if err != nil || i < 0 || i >= len(node) || strconv.Itoa(i) != key {
					return nil, fmt.Errorf("invalid array index in reference %q", ref)
				}
				target = node[i]
			default:
				target = nil
			}
		}
		o = obj(target)
		if o == nil {
			return nil, fmt.Errorf("unresolved reference %q", ref)
		}
	}
	return nil, fmt.Errorf("cyclic or deeply nested reference")
}

var jsonPointerEscapes = strings.NewReplacer("~1", "/", "~0", "~")

var methods = []string{"get", "head", "post", "put", "patch", "delete", "options", "trace"}

func apiReference(root, file string, config []byte, block int) (string, error) {
	var c apiConfig
	if err := decode(config, &c); err != nil {
		return "", err
	}
	data, err := localFile(root, file, c.Spec, c.SHA256)
	if err != nil {
		return "", err
	}
	var tree yaml.Node
	if err := decode(data, &tree); err != nil {
		return "", err
	}
	if len(tree.Content) != 1 {
		return "", fmt.Errorf("empty OpenAPI document")
	}
	value, err := yamlValue(tree.Content[0], 0)
	if err != nil {
		return "", err
	}
	d := specDoc{obj(value)}
	version := str(d.root["openapi"])
	if !strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.") {
		return "", fmt.Errorf("expected OpenAPI 3.0 or 3.1, got %q", version)
	}
	paths := obj(d.root["paths"])
	operationIDs := map[string]bool{}
	var out strings.Builder
	count := 0
	for _, route := range slices.Sorted(maps.Keys(paths)) {
		if !strings.HasPrefix(route, "/") {
			continue
		}
		item, err := d.resolveObject(paths[route], true)
		if err != nil {
			return "", err
		}
		for _, method := range methods {
			raw, ok := item[method]
			if !ok {
				continue
			}
			op, err := d.resolve(raw)
			if err != nil {
				return "", err
			}
			id := str(op["operationId"])
			if id != "" {
				if operationIDs[id] {
					return "", fmt.Errorf("duplicate operationId %q", id)
				}
				operationIDs[id] = true
			}
			if c.OperationID != "" && id != c.OperationID {
				continue
			}
			count++
			if err := d.operation(&out, route, method, item, op, operationAnchor(block, id, method, route)); err != nil {
				return "", fmt.Errorf("%s %s: %w", method, route, err)
			}
			if err := checkSize(&out); err != nil {
				return "", err
			}
		}
	}
	if count == 0 {
		if c.OperationID != "" {
			return "", fmt.Errorf("unknown operationId %q", c.OperationID)
		}
		return "", fmt.Errorf("no HTTP operations in specification")
	}
	return out.String(), nil
}

var fragmentName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Goldmark's automatic heading IDs contain only lowercase alphanumerics and hyphens.
// Underscores keep these fragments distinct while preserving ordinary CSS selectors.
func operationAnchor(block int, id, method, route string) string {
	if fragmentName.MatchString(id) {
		return fmt.Sprintf("_api_%d_id_%s", block, id)
	}
	sum := sha256.Sum256([]byte(route))
	return fmt.Sprintf("_api_%d_route_%s_%x", block, method, sum[:12])
}

// Reused parameter and response components can render many times from one small input.
func checkSize(out *strings.Builder) error {
	if out.Len() > 8<<20 {
		return fmt.Errorf("generated API reference exceeds 8 MiB")
	}
	return nil
}

type parameter struct {
	name, location, kind, description string
	required, interactive             bool
}

func (d specDoc) parameters(item, op object) ([]parameter, error) {
	byKey := map[[2]string]int{}
	var params []parameter
	for _, source := range []object{item, op} {
		raw, exists := source["parameters"]
		if !exists {
			continue
		}
		items, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("parameters must be an array")
		}
		seen := map[[2]string]bool{}
		for _, entry := range items {
			p, err := d.resolve(entry)
			if err != nil {
				return nil, err
			}
			name, loc := str(p["name"]), str(p["in"])
			if name == "" || loc == "" {
				return nil, fmt.Errorf("parameter needs a name and location")
			}
			var kind string
			if s := p["schema"]; s != nil {
				schema, err := d.resolve(s)
				if err != nil {
					return nil, err
				}
				kind = str(schema["type"])
			}
			simple := kind == "string" || kind == "integer" || kind == "number" || kind == "boolean"
			style := str(p["style"])
			supported := simple && ((loc == "path" && (style == "" || style == "simple")) || (loc == "query" && (style == "" || style == "form"))) && str(p["allowReserved"]) != "true"
			param := parameter{name, loc, kind, str(p["description"]), str(p["required"]) == "true" || loc == "path", supported}
			key := [2]string{loc, name}
			if seen[key] {
				return nil, fmt.Errorf("duplicate %s parameter %q", loc, name)
			}
			seen[key] = true
			if i, exists := byKey[key]; exists {
				params[i] = param
			} else {
				byKey[key] = len(params)
				params = append(params, param)
			}
		}
	}
	return params, nil
}

func inherited(key string, levels ...object) any {
	for _, o := range levels {
		if v, ok := o[key]; ok {
			return v
		}
	}
	return nil
}

func anonymous(security any) bool {
	if security == nil {
		return true
	}
	items, ok := security.([]any)
	if !ok {
		return false
	}
	if len(items) == 0 {
		return true
	}
	for _, v := range items {
		if o := obj(v); o != nil && len(o) == 0 {
			return true
		}
	}
	return false
}

func tryServer(servers any) (string, bool) {
	if servers == nil {
		return "/", true
	}
	items := list(servers)
	if len(items) == 0 {
		return "", false
	}
	s := str(obj(items[0])["url"])
	if s == "" || strings.HasPrefix(s, "//") || strings.ContainsAny(s, ":\\{}?#%") || strings.ContainsFunc(s, func(r rune) bool { return r <= 32 || r == 127 }) {
		return "", false
	}
	return s, true
}

var placeholder = regexp.MustCompile(`\{[A-Za-z0-9_.-]+\}`)

func tryRoute(route string, params []parameter) bool {
	if strings.Contains(route, "//") || strings.ContainsAny(route, "\\?#%") || strings.ContainsFunc(route, func(r rune) bool { return r <= 32 || r == 127 }) {
		return false
	}
	for _, p := range strings.Split(route, "/") {
		if p == "." || p == ".." {
			return false
		}
	}
	clean := placeholder.ReplaceAllString(route, "")
	if strings.ContainsAny(clean, "{}") {
		return false
	}
	names := map[string]bool{}
	for _, p := range params {
		if !p.interactive {
			return false
		}
		if p.location == "path" {
			names["{"+p.name+"}"] = true
			if !strings.Contains(route, "{"+p.name+"}") {
				return false
			}
		}
	}
	for _, p := range placeholder.FindAllString(route, -1) {
		if !names[p] {
			return false
		}
	}
	return true
}

func (d specDoc) operation(out *strings.Builder, route, method string, item, op object, anchor string) error {
	title := str(op["summary"])
	if title == "" {
		title = str(op["operationId"])
	}
	if title == "" {
		title = strings.ToUpper(method) + " " + route
	}
	fmt.Fprintf(out, `<section class="api-operation"><h3 id="%s">%s</h3><p><code>%s %s</code>`, anchor, escape(title), strings.ToUpper(method), escape(route))
	if id := str(op["operationId"]); id != "" {
		fmt.Fprintf(out, " · <code>%s</code>", escape(id))
	}
	out.WriteString("</p>")
	if desc := str(op["description"]); desc != "" {
		fmt.Fprintf(out, "<p>%s</p>", escape(desc))
	}
	params, err := d.parameters(item, op)
	if err != nil {
		return err
	}
	if len(params) > 0 {
		out.WriteString(`<div class="table-scroll" tabindex="0"><table><caption>Parameters</caption><thead><tr><th scope="col">Name</th><th scope="col">Location</th><th scope="col">Type</th><th scope="col">Description</th></tr></thead><tbody>`)
		for _, p := range params {
			if err := checkSize(out); err != nil {
				return err
			}
			name := escape(p.name)
			if p.required {
				name += " (required)"
			}
			fmt.Fprintf(out, `<tr><th scope="row">%s</th><td>%s</td><td>%s</td><td>%s</td></tr>`, name, escape(p.location), escape(p.kind), escape(p.description))
		}
		out.WriteString("</tbody></table></div>")
	}
	if raw, ok := op["requestBody"]; ok {
		request, err := d.resolve(raw)
		if err != nil {
			return err
		}
		out.WriteString("<p><strong>Request body</strong> " + escape(str(request["description"])) + "</p>")
		if err := d.content(out, request); err != nil {
			return err
		}
	}
	responses := obj(op["responses"])
	if len(responses) > 0 {
		out.WriteString(`<div class="table-scroll" tabindex="0"><table><caption>Documented responses</caption><thead><tr><th scope="col">Status</th><th scope="col">Description</th><th scope="col">Content</th></tr></thead><tbody>`)
		for _, status := range slices.Sorted(maps.Keys(responses)) {
			if err := checkSize(out); err != nil {
				return err
			}
			resp, err := d.resolve(responses[status])
			if err != nil {
				return err
			}
			fmt.Fprintf(out, `<tr><th scope="row">%s</th><td>%s</td><td>`, escape(status), escape(str(resp["description"])))
			if err := d.content(out, resp); err != nil {
				return err
			}
			out.WriteString("</td></tr>")
		}
		out.WriteString("</tbody></table></div>")
	}
	server, ok := tryServer(inherited("servers", op, item, d.root))
	if ok && (method == "head" || method == "get") && op["requestBody"] == nil && anonymous(inherited("security", op, d.root)) && tryRoute(route, params) {
		writeForm(out, server, route, method, params)
	}
	out.WriteString("</section>")
	return nil
}

func (d specDoc) content(out *strings.Builder, v object) error {
	content := obj(v["content"])
	for _, mime := range slices.Sorted(maps.Keys(content)) {
		if err := checkSize(out); err != nil {
			return err
		}
		fmt.Fprintf(out, "<p><code>%s</code>", escape(mime))
		media := obj(content[mime])
		if raw := media["schema"]; raw != nil {
			schema, err := d.resolve(raw)
			if err != nil {
				return err
			}
			kind := str(schema["type"])
			if kind != "" {
				fmt.Fprintf(out, " (%s)", escape(kind))
			}
			if fields := slices.Sorted(maps.Keys(obj(schema["properties"]))); len(fields) > 0 {
				fmt.Fprintf(out, " · %s", escape(strings.Join(fields, ", ")))
			}
		}
		out.WriteString("</p>")
	}
	return nil
}

func writeForm(out *strings.Builder, server, route, method string, params []parameter) {
	verb := strings.ToUpper(method)
	fmt.Fprintf(out, `<details hidden data-docref-try><summary>Try this operation <code><span>%s</span> <span data-docref-target>%s</span></code></summary><form data-docref-form data-server="%s" data-route="%s" data-method="%s"><p>Requests are sent without credentials.</p>`, verb, escape(route), escape(server), escape(route), verb)
	for _, p := range params {
		required, hint := "", p.location
		if p.required {
			required = " required"
			hint += ", required"
		}
		fmt.Fprintf(out, `<label class="docref-field"><span><strong>%s</strong> <small>%s</small></span><input type="text" data-name="%s" data-location="%s" maxlength="2048"%s></label>`, escape(p.name), escape(hint), escape(p.name), escape(p.location), required)
	}
	out.WriteString(`<div class="docref-actions"><button type="submit">Send request</button><output aria-live="polite"></output></div><pre hidden tabindex="0" role="region" aria-label="Response body"><code></code></pre></form></details>`)
}
