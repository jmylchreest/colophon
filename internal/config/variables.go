package config

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

var secretRef = regexp.MustCompile(`^\{env:([A-Za-z_][A-Za-z0-9_]*)\}$`)

// SecretName returns a reference only. The publisher reads its value when opened.
func SecretName(value any) (string, error) {
	s, _ := value.(string)
	m := secretRef.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("use only a quoted {env:NAME} reference")
	}
	return m[1], nil
}

func credential(k string) bool {
	return k == "api_token" || k == "access_key_id" || k == "secret_access_key"
}

// Identify references before raw YAML interpolation. Stand-ins keep even unquoted
// non-secret placeholders parseable. Never expand a credential into the config.
func publisherEnv(raw []byte) ([]byte, error) {
	if !bytes.Contains(raw, []byte("api_token")) && !bytes.Contains(raw, []byte("access_key_id")) && !bytes.Contains(raw, []byte("secret_access_key")) {
		return interpolateEnv(raw), nil
	}
	refs := map[string]string{}
	probe := envPattern.ReplaceAllStringFunc(string(raw), func(ref string) string {
		marker := fmt.Sprintf("COLOPHON_REFERENCE_%d_", len(refs))
		refs[marker] = ref
		return marker
	})
	var data struct {
		Publishers   []map[string]any
		Environments []struct{ Overrides map[string]map[string]any }
	}
	if err := yaml.Unmarshal([]byte(probe), &data); err != nil {
		return nil, fmt.Errorf("invalid publisher YAML: %w", err)
	}
	deferred := map[string]bool{}
	check := func(settings map[string]any) error {
		for key, v := range settings {
			if !credential(key) {
				continue
			}
			marker, _ := v.(string)
			ref := refs[marker]
			name, err := SecretName(ref)
			if err != nil {
				return fmt.Errorf("publisher %s: %w", key, err)
			}
			deferred[name] = true
		}
		return nil
	}
	groups := data.Publishers
	for _, env := range data.Environments {
		for _, m := range env.Overrides {
			groups = append(groups, m)
		}
	}
	for _, m := range groups {
		if err := check(m); err != nil {
			return nil, err
		}
		variables, _ := m["variables"].(map[string]any)
		if err := check(variables); err != nil {
			return nil, err
		}
	}
	return interpolateExcept(raw, deferred), nil
}

func commonPublisherKey(key string) bool {
	switch key {
	case "id", "driver", "variables", "description", "public_url", "delete_orphaned", "provision", "domains":
		return true
	}
	return false
}

// Normalise each layer independently so a legacy override can still replace
// a nested base setting. Presence wins even for an empty string or false.
func publisherLayer(settings map[string]any, driver string) (map[string]any, error) {
	if settings == nil {
		return nil, nil
	}
	out := make(map[string]any, len(settings))
	for k, v := range settings {
		if k != "variables" {
			out[k] = v
		}
	}
	if value, ok := settings["variables"]; ok {
		vars, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("variables must be a mapping")
		}
		for k, v := range vars {
			if commonPublisherKey(k) {
				return nil, fmt.Errorf("%s belongs outside variables", k)
			}
			out[k] = v
		}
	}
	for k, v := range out {
		if !credential(k) {
			continue
		}
		supported := driver == "cloudflare-r2" || (k == "api_token" && (driver == "cloudflare-pages" || driver == "github-pages" || driver == "git")) || (k != "api_token" && (driver == "s3" || driver == "tigris"))
		if !supported {
			return nil, fmt.Errorf("unsupported credential %s for %s", k, driver)
		}
		if _, err := SecretName(v); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	_, id := out["access_key_id"]
	_, secret := out["secret_access_key"]
	if id != secret {
		return nil, fmt.Errorf("set access_key_id and secret_access_key together")
	}
	return out, nil
}

func (c *Config) normalisePublishers() error {
	normalise := func(id, driver string, m map[string]any) (map[string]any, error) {
		for key := range m {
			if !commonPublisherKey(key) {
				c.LegacyPublisherSettings = append(c.LegacyPublisherSettings, strings.Join([]string{id, key}, "."))
			}
		}
		out, err := publisherLayer(m, driver)
		if err != nil {
			return nil, fmt.Errorf("publisher %q: %w", id, err)
		}
		return out, nil
	}
	for i := range c.Publishers {
		p := &c.Publishers[i]
		m, err := normalise(p.ID, p.Driver, p.Settings)
		if err != nil {
			return err
		}
		p.Settings = m
	}
	for _, e := range c.Environments {
		for id, v := range e.Overrides {
			if p := c.Publisher(id); p != nil {
				m, err := normalise(id, p.Driver, v)
				if err != nil {
					return err
				}
				e.Overrides[id] = m
			}
		}
	}
	return nil
}
