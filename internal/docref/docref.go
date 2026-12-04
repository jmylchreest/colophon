// Package docref expands local source and OpenAPI references in documentation Markdown.
package docref

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

// Script progressively enables anonymous, same-origin read-only requests.
//
//go:embed client.js
var Script []byte

// Expand replaces top-level reference fences. Goldmark identifies the actual blocks so a
// manual can teach the syntax inside a longer example fence without executing the example.
func Expand(root, file, body string) (string, error) {
	if !strings.Contains(body, "openapi") && !strings.Contains(body, "coderef") {
		return body, nil
	}
	source := []byte(body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	pos, count := 0, 0
	var out strings.Builder
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok || block.Info == nil {
			continue
		}
		kind := string(block.Info.Segment.Value(source))
		if kind != "openapi" && kind != "coderef" {
			continue
		}
		count++
		start := strings.LastIndexByte(body[:block.Info.Segment.Start], '\n') + 1
		closeStart := lineEnd(body, start)
		if lines := block.Lines(); lines.Len() > 0 {
			closeStart = lines.At(lines.Len() - 1).Stop
		}
		if closeStart >= len(body) {
			return "", fmt.Errorf("%s: unclosed %s fence", file, kind)
		}
		var rendered string
		var err error
		config := block.Lines().Value(source)
		switch kind {
		case "coderef":
			rendered, err = codeReference(root, file, config)
		case "openapi":
			rendered, err = apiReference(root, file, config, count)
		}
		if err != nil {
			return "", fmt.Errorf("%s: %s block %d: %w", file, kind, count, err)
		}
		out.WriteString(body[pos:start])
		out.WriteString("\n")
		out.WriteString(rendered)
		out.WriteString("\n\n")
		pos = lineEnd(body, closeStart)
	}
	if count == 0 {
		return body, nil
	}
	out.WriteString(body[pos:])
	return out.String(), nil
}
func lineEnd(s string, start int) int {
	if i := strings.IndexByte(s[start:], '\n'); i >= 0 {
		return start + i + 1
	}
	return len(s)
}

func decode(data []byte, target any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(target); err != nil {
		return err
	}
	var extra yaml.Node
	err := d.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	return fmt.Errorf("expected a single YAML document")
}

// os.Root confines the actual open even if directory entries change during the build.
func localFile(root, file, ref, digest string) ([]byte, error) {
	if !fs.ValidPath(file) || ref == "" || strings.ContainsAny(ref, "\\:\x00?#") || path.IsAbs(ref) {
		return nil, fmt.Errorf("invalid local file reference %q", ref)
	}
	name := path.Join(path.Dir(file), ref)
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("reference %q leaves the documentation source", ref)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	var prefix string
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return nil, fmt.Errorf("hidden reference %q", ref)
		}
		prefix = filepath.Join(prefix, part)
		info, err := dir.Lstat(prefix)
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("reference %q follows a symlink", ref)
		}
		if prefix == filepath.FromSlash(name) && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("reference %q must be a regular file", ref)
		}
	}
	f, err := dir.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("reference %q must contain at most 4 MiB of UTF-8 text", ref)
	}
	if digest != "" {
		sum := sha256.Sum256(data)
		actual := hex.EncodeToString(sum[:])
		if actual != digest {
			return nil, fmt.Errorf("%s: SHA-256 mismatch (got %s, want %s)", ref, actual, digest)
		}
	}
	return data, nil
}

// Keep each generated HTML block on one physical line. A blank line inside a code sample or
// a description would otherwise terminate Goldmark's raw HTML block and reenter Markdown.
var htmlLines = strings.NewReplacer("\n", "&#10;", "\r", "&#13;")

func escape(s string) string { return htmlLines.Replace(html.EscapeString(s)) }
