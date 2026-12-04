package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPublishManualToSeparatePageAndAssetHosts(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("COLOPHON_TELEMETRY", "off")
	const cdn = "https://assets.example.test/library/"
	const config = `sites:
  - id: app
    title: Application
    base_url: https://example.test/project
    search: lexical
    documentation: {directory: manual, versions: ['1', '2']}
    routing:
      - {match: 'docs/objects/**', publisher: assets, base_url: 'https://assets.example.test/library'}
      - {match: '_search/**', publisher: assets, base_url: 'https://assets.example.test/library'}
publishers:
  - {id: pages, driver: local, path: pages}
  - {id: assets, driver: local, path: assets}
environments:
  - {name: production, publish: [pages, assets]}
`
	const body = "# Manual\n\n[Download](guide.pdf?download=1#page=2)\n"
	if err := os.Mkdir("manual", 0755); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{"colophon.yaml": config, "manual/index.md": body, "manual/guide.pdf": "download"} {
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	hash := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	if err := (&PublishCmd{Env: []string{"production"}, AllowPublish: true}).Run(); err != nil {
		t.Fatal(err)
	}
	for _, subtree := range []string{"docs/objects", "_search"} {
		if _, err := os.Stat("pages/" + subtree); !os.IsNotExist(err) {
			t.Fatalf("%s on page host: %v", subtree, err)
		}
	}
	var discovery struct {
		Editions []struct {
			Path           string
			SearchManifest string `json:"search_manifest"`
		}
	}
	if err := json.Unmarshal(read("pages/docs/manifest.json"), &discovery); err != nil || len(discovery.Editions) != 2 {
		t.Fatalf("unexpected editions: %+v, %v", discovery, err)
	}
	checkObject := func(url, key string) []byte {
		t.Helper()
		if url != cdn+key {
			t.Fatalf("published URL %q, want %q", url, cdn+key)
		}
		return read("assets/" + key)
	}
	for _, edition := range discovery.Editions {
		if !strings.HasPrefix(edition.SearchManifest, cdn+"_search/") {
			t.Fatalf("search manifest URL %q", edition.SearchManifest)
		}
		if !json.Valid(read("assets/" + strings.TrimPrefix(edition.SearchManifest, cdn))) {
			t.Fatal("invalid deployed search manifest")
		}
		page := string(read("pages/" + edition.Path + "index.html"))
		pdf := "docs/objects/" + hash([]byte("download")) + ".pdf"
		if !strings.Contains(page, cdn+pdf+"?download=1#page=2") || string(read("assets/"+pdf)) != "download" || !strings.Contains(page, "https://example.test/project/"+edition.Path) {
			t.Fatalf("wrong download link or canonical URL on %s", edition.Path)
		}
		var entries []struct {
			BodyHash string `json:"body_sha256"`
			BodyURL  string `json:"body_url"`
			Sections []struct {
				Hash string `json:"text_sha256"`
				URL  string `json:"text_url"`
			}
		}
		if err := json.Unmarshal(read("pages/"+edition.Path+"manifest.json"), &entries); err != nil || len(entries) != 1 || len(entries[0].Sections) != 1 {
			t.Fatalf("unexpected edition manifest: %+v, %v", entries, err)
		}
		e := entries[0]
		if string(checkObject(e.BodyURL, "docs/objects/"+e.BodyHash+".md")) != body || e.BodyHash != hash([]byte(body)) {
			t.Fatal("incorrect published Markdown")
		}
		section := e.Sections[0]
		if hash(checkObject(section.URL, "docs/objects/"+section.Hash+".txt")) != section.Hash {
			t.Fatal("incorrect published search input")
		}
	}
}

func TestPublishHistoryTracksOnlySuccessfulEligibleRoutes(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("COLOPHON_TELEMETRY", "off")
	if err := os.MkdirAll("content/posts", 0755); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"colophon.yaml":          "sites: [{id: blog, title: Blog}]\npublishers: [{id: pages, driver: local, path: pages}]\nenvironments: [{name: preview, publish: [pages], include_drafts: true, allow_publish: false}]\n",
		"content/posts/live.md":  "---\ntitle: Live\n---\nReady.",
		"content/posts/draft.md": "---\ntitle: Draft\ndraft: true\n---\nDraft.",
	} {
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := PublishCmd{Env: []string{"preview"}}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	state := ".colophon/published/preview.json"
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("gated build recorded history: %v", err)
	}
	cmd.AllowPublish = true
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var routes map[string]bool
	if err := json.Unmarshal(raw, &routes); err != nil || !routes["posts/live"] || routes["posts/draft"] {
		t.Fatalf("unexpected history: %s", raw)
	}
}
