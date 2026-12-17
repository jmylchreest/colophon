package compat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

const Path = ".well-known/colophon.json"

// Reader returns nil for a missing manifest. Empty files are invalid.
type Reader interface {
	ReadManifest(context.Context) ([]byte, error)
}

func Read(r io.Reader) ([]byte, error) {
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if len(b) > limit {
		return nil, fmt.Errorf("publishing manifest exceeds %d bytes", limit)
	}
	return b, err
}

func Response(resp *http.Response) ([]byte, error) {
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, nil
	case http.StatusOK:
		return Read(resp.Body)
	default:
		return nil, fmt.Errorf("reading %s: %s", Path, resp.Status)
	}
}

// ReadURL is for publishers exposing a deployed tree over HTTP only.
func ReadURL(ctx context.Context, base string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/"+Path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	return Response(resp)
}

// SiteManifest records the publishing contract and provenance for one destination.
type SiteManifest struct {
	Compatibility
	Version     string            `json:"version"`
	Generator   string            `json:"generator"`
	Site        string            `json:"site,omitempty"`
	Sitemap     string            `json:"sitemap,omitempty"`
	Feeds       map[string]string `json:"feeds,omitempty"`
	Description string            `json:"description,omitempty"`
	Bucket      string            `json:"bucket,omitempty"`
	PublicURL   string            `json:"public_url,omitempty"`
	extra       map[string]json.RawMessage
}

type Describer interface{ DescribeManifest(*SiteManifest) }

// Next retains compatible extensions but refreshes the local provenance.
// A forced incompatible rewrite starts with this writer's contract.
func (p SiteManifest) Next(version string) *SiteManifest {
	m := &SiteManifest{Compatibility: Current(), Generator: "colophon", Version: version}
	if p.Allows(m.Format) {
		m.MinimumWriter = max(m.MinimumWriter, p.MinimumWriter)
		m.extra = p.extra
	}
	return m
}

func (p SiteManifest) Encode() ([]byte, error) {
	if len(p.extra) == 0 {
		return json.MarshalIndent(p, "", "  ")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	fields := maps.Clone(p.extra)
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	return json.MarshalIndent(fields, "", "  ")
}

func Decode(data []byte) (SiteManifest, error) {
	var p SiteManifest
	if data == nil {
		return p, nil
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if p.Generator != "colophon" {
		return p, fmt.Errorf("unexpected generator %q", p.Generator)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return p, err
	}
	// Older object-store manifests contained only provenance.
	legacy := fields["format"] == nil && fields["minimum_writer"] == nil && fields["version"] == nil && p.Compatibility == (Compatibility{})
	for _, key := range []string{"generator", "format", "minimum_writer", "version", "site", "sitemap", "feeds", "bucket", "description", "public_url"} {
		delete(fields, key)
	}
	p.extra = fields
	if legacy {
		return p, nil
	}
	if p.MinimumWriter < 1 || p.Format < p.MinimumWriter || strings.TrimSpace(p.Version) == "" {
		return p, fmt.Errorf("invalid version, format or minimum_writer")
	}
	return p, nil
}
