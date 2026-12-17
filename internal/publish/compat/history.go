// Package compat defines the publishing contract independently of software versions.
package compat

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Compatibility struct {
	Format        int `json:"format" yaml:"format"`
	MinimumWriter int `json:"minimum_writer" yaml:"minimum_writer"`
}

type Entry struct {
	Compatibility `yaml:",inline"`
	Introduced    string `yaml:"introduced"`
	Reason        string `yaml:"reason"`
}

//go:embed history.yaml
var source []byte

var release = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func releaseParts(tag string) ([3]int, bool) {
	var v [3]int
	if !release.MatchString(tag) {
		return v, false
	}
	_, err := fmt.Sscanf(tag, "v%d.%d.%d", &v[0], &v[1], &v[2])
	return v, err == nil
}

// NewerRelease is advisory. Unversioned and snapshot binaries use the
// embedded format for enforcement even when the versions cannot be ordered.
func NewerRelease(remote, local string) bool {
	r, rok := releaseParts(remote)
	l, lok := releaseParts(local)
	return rok && lok && slices.Compare(r[:], l[:]) > 0
}

func Parse(data []byte) ([]Entry, error) {
	var doc struct {
		Formats []Entry `yaml:"formats"`
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&doc); err != nil {
		return nil, err
	}
	if len(doc.Formats) == 0 || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("expected a single nonempty publishing matrix")
	}
	minimum := 1
	var last [3]int
	for i, e := range doc.Formats {
		v, ok := releaseParts(e.Introduced)
		if !ok || i > 0 && slices.Compare(v[:], last[:]) <= 0 {
			return nil, fmt.Errorf("invalid or out-of-order release %q", e.Introduced)
		}
		if e.Format != i+1 || e.MinimumWriter < minimum || e.MinimumWriter > e.Format || strings.TrimSpace(e.Reason) == "" {
			return nil, fmt.Errorf("invalid publishing format entry %d", i+1)
		}
		last = v
		minimum = e.MinimumWriter
	}
	return doc.Formats, nil
}

var history = func() []Entry {
	h, err := Parse(source)
	if err != nil {
		panic(err)
	}
	return h
}()

func History() []Entry                         { return append([]Entry(nil), history...) }
func Current() Compatibility                   { return history[len(history)-1].Compatibility }
func (c Compatibility) Allows(writer int) bool { return writer >= c.MinimumWriter }
func (c Compatibility) MinimumRelease() string {
	if c.MinimumWriter < 1 || c.MinimumWriter > len(history) {
		return ""
	}
	return history[c.MinimumWriter-1].Introduced
}
