// Package frontmatter decodes YAML with positions relative to the Markdown file.
package frontmatter

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Unmarshal takes the file through the end of the YAML and the byte offset
// immediately after the opening fence line. Keep the line breaks the parser
// would otherwise miss, including any blank lines before the fence.
func Unmarshal(block []byte, start int, dst any) error {
	data := block
	if start > 0 {
		// The usual one-line opening fence needs no allocation.
		data = block[start-1:]
		if extra := bytes.Count(block[:start-1], []byte("\n")); extra > 0 {
			data = append(bytes.Repeat([]byte("\n"), extra), data...)
		}
	}
	if err := yaml.Unmarshal(data, dst); err != nil {
		return diagnostic(data, err)
	}
	return nil
}

func diagnostic(data []byte, err error) error {
	text, ok := strings.CutPrefix(err.Error(), "yaml: line ")
	if !ok {
		return err
	}
	number, problem, ok := strings.Cut(text, ": ")
	line, parseErr := strconv.Atoi(number)
	if !ok || parseErr != nil || line < 1 {
		return err
	}

	// go.yaml.in/yaml/v3 parser.fail prints zero-based marks for parser
	// errors, but one-based marks for scanner errors. The library exposes
	// these as plain strings. Only adjust known parser messages.
	switch problem {
	case "did not find expected ',' or ']'", "did not find expected ',' or '}'",
		"did not find expected '-' indicator", "did not find expected key",
		"did not find expected node content", "did not find expected <document start>",
		"found undefined tag handle", "found duplicate %YAML directive",
		"found duplicate %TAG directive", "found incompatible YAML document":
		return fmt.Errorf("yaml: line %d: %s", line+1, problem)
	case "mapping values are not allowed in this context":
		// A misindented key also produces this error. Suggest quoting only
		// when the value on the reported line contains a second separator.
		for row := range bytes.Lines(data) {
			line--
			if line == 0 {
				if bytes.Count(row, []byte(": ")) >= 2 {
					return fmt.Errorf(`%w (quote values containing a colon and space, e.g. description: "Setup: first steps")`, err)
				}
				break
			}
		}
	}
	return err
}
