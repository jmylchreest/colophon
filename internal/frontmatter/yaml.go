// Package frontmatter decodes YAML with positions relative to the Markdown file.
package frontmatter

import (
	"bytes"
	"fmt"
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
	err := yaml.Unmarshal(data, dst)
	if err != nil && strings.HasSuffix(err.Error(), "mapping values are not allowed in this context") {
		return fmt.Errorf(`%w (if the value contains a colon followed by a space, quote the whole value, e.g. description: "Setup: first steps")`, err)
	}
	return err
}
