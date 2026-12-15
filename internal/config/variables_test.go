package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const varsYAML = `sites:
  - id: site
    title: Example
    theme: default
publishers:
  - id: web
    driver: cloudflare-pages
    project: "{env:EXAMPLE_SITE:-example}" # keep me
    account_id: old
    variables:
      account_id: ""
      api_token: "{env:PRIVATE_TEST}"
environments:
  - name: preview
    publish: [web]
    overrides:
      web:
        account_id: preview
        variables:
          branch: dev
`

func TestPublisherVariables(t *testing.T) {
	t.Setenv("PRIVATE_TEST", "super-secret")
	root := writeProject(t, varsYAML, "")
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprint(cfg.Publishers), "super-secret") {
		t.Fatal("secret interpolated at config load")
	}
	p := cfg.Publishers[0]
	m := p.Merged(cfg.Environments[0].Overrides["web"])
	if p.Settings["account_id"] != "" || m.Settings["account_id"] != "preview" || m.Settings["branch"] != "dev" || m.Settings["api_token"] != "{env:PRIVATE_TEST}" || m.Settings["project"] != "example" {
		t.Fatal("layering failed")
	}
}
func TestModernise(t *testing.T) {
	root := writeProject(t, varsYAML, "")
	path := filepath.Join(root, ConfigFile)
	if _, err := Modernise(root, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != varsYAML {
		t.Fatal("dry run wrote config")
	}
	if _, err := Modernise(root, true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if !bytes.Contains(b, []byte("# keep me")) || !bytes.Contains(b, []byte("{env:EXAMPLE_SITE:-example}")) || bytes.Contains(b, []byte("account_id: old")) {
		t.Fatal(string(b))
	}
	if changes, err := Modernise(root, true); err != nil || len(changes) > 0 {
		t.Fatal(changes, err)
	}
}

func TestModerniseComments(t *testing.T) {
	raw := []byte("publishers:\n  - id: cf\n    driver: cloudflare-pages\n    project: example\n    # keep this with prune\n    prune: never\n")
	b, _, err := modernised(raw)
	if err != nil || !bytes.Contains(b, []byte("      # keep this with prune\n      prune: never")) {
		t.Fatalf("%s %v", b, err)
	}
}
func TestSecretHandling(t *testing.T) {
	for _, value := range []string{"token-literal", "{env:PRIVATE_TEST:-literal}", "prefix-{env:PRIVATE_TEST}"} {
		if _, err := Load(writeProject(t, strings.ReplaceAll(varsYAML, "{env:PRIVATE_TEST}", value), "")); err == nil || strings.Contains(err.Error(), "literal") {
			t.Fatal("must reject and redact literals")
		}
	}
	t.Setenv("SECRET_OVERRIDE", "must-not-be-in-config")
	c, err := Load(writeProject(t, strings.ReplaceAll(varsYAML, "branch: dev", "api_token: \"{env:SECRET_OVERRIDE}\""), ""))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprint(c.Environments), "must-not-be-in-config") {
		t.Fatal("environment override exposed")
	}
}

func TestMigrationUnsafeLayout(t *testing.T) {
	raw := []byte("publishers:\n  - id: cf\n    driver: cloudflare-pages\n    project: old\n    variables:\n      project: new")
	out, _, err := modernised(raw)
	if err != nil || bytes.Contains(out, []byte("old")) {
		t.Fatal(err)
	}
	raw = []byte("publishers:\n  - id: cf\n    driver: cloudflare-pages\n    project: example\n    variables:\n      account_id: test")
	if _, _, err := modernised(raw); err != nil {
		t.Fatal(err)
	}
}

func TestModerniseInline(t *testing.T) {
	raw := []byte("publishers:\n  - {id: files, driver: local, path: ./dist} # keep\nenvironments:\n  - name: dev\n    overrides:\n      files: {path: ./other}\n")
	out, changes, err := modernised(raw)
	if err != nil || len(changes) != 2 || !bytes.Contains(out, []byte("# keep")) || bytes.Count(out, []byte("variables:")) != 2 {
		t.Fatalf("%v %q", err, out)
	}
	if _, changes, err := modernised(out); err != nil || len(changes) > 0 {
		t.Fatal(changes, err)
	}
}

func TestModerniseDoesNotChangeSharedVariables(t *testing.T) {
	raw := []byte("publishers:\n  - id: a\n    driver: cloudflare-pages\n    variables: &shared\n      account_id: id\n    project: first\n  - id: b\n    driver: cloudflare-pages\n    variables: *shared\n")
	if _, _, err := modernised(raw); err == nil {
		t.Fatal("migration would add project to another publisher through YAML anchor")
	}
}

func TestModernisePreservesInheritedVariable(t *testing.T) {
	root := writeProject(t, `sites:
  - id: test
    theme: default
    title: Test
defaults: &defaults
  account_id: nested
publishers:
  - id: web
    driver: cloudflare-pages
    account_id: flat
    project: site
    variables:
      <<: *defaults
`, "")
	path := filepath.Join(root, ConfigFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, apply := range []bool{false, true} {
		if _, err := Modernise(root, apply); err == nil {
			t.Error("must decline a nested YAML merge")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatal("original config changed")
	}
}

func TestDeferredCredentialByName(t *testing.T) {
	t.Setenv("PRIVATE_TEST", "fake-credential-value")
	t.Setenv("NON_SECRET", "example")
	for _, suffix := range []string{"", ":-", ":-default"} {
		raw := strings.Replace(varsYAML, "environments:", `  - id: custom
    driver: command
    variables:
      command: ["example", "{env:PRIVATE_TEST`+suffix+`}", "{env:NON_SECRET:-}"]
environments:`, 1)
		c, err := Load(writeProject(t, raw, ""))
		if err != nil {
			t.Fatal(err)
		}
		args := fmt.Sprint(c.Publishers[1].Settings["command"])
		if strings.Contains(args, "fake-credential-value") || !strings.Contains(args, "{env:PRIVATE_TEST"+suffix+"}") || !strings.HasSuffix(args, " example]") {
			t.Fatal("incorrect interpolation of credential or unrelated variable")
		}
	}
}
