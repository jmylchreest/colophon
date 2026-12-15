package publish

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/jmylchreest/colophon/internal/config"
)

// StorageKeys chooses a complete credential source and returns its prefix. Never silently combine
// one provider key with a secret from a different account.
func StorageKeys(prefix string) (string, string, string) {
	id, secret := FirstEnv(prefix+"_ACCESS_KEY_ID"), FirstEnv(prefix+"_SECRET_ACCESS_KEY")
	if id == "" && secret == "" && prefix != "AWS" {
		return FirstEnv("AWS_ACCESS_KEY_ID"), FirstEnv("AWS_SECRET_ACCESS_KEY"), "AWS"
	}
	return id, secret, prefix
}

// FirstEnv returns the trimmed value of the first set, non-empty environment variable among
// keys, or "" if none is set. Drivers use it to accept a primary credential var with provider
// aliases (e.g. R2_ACCESS_KEY_ID falling back to AWS_ACCESS_KEY_ID).
func FirstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// Credential resolves an explicit reference without trying any other account.
// Only omitted settings may use ordered driver defaults.
func Credential(cfg config.PublisherConfig, key string, defaults ...string) (value, source string, err error) {
	if v, ok := cfg.Settings[key]; ok {
		name, e := config.SecretName(v)
		if e != nil {
			return "", "", fmt.Errorf("publisher %q variables.%s: %w", cfg.ID, key, e)
		}
		val := strings.TrimSpace(os.Getenv(name))
		if val == "" {
			return "", "", fmt.Errorf("publisher %q variables.%s: %s is missing or empty", cfg.ID, key, name)
		}
		return val, name, nil
	}
	for _, name := range defaults {
		if val := FirstEnv(name); val != "" {
			return val, name, nil
		}
	}
	return "", "", nil
}

func ObjectKeys(cfg config.PublisherConfig, prefix string) (id, secret, names string, err error) {
	_, hasID := cfg.Settings["access_key_id"]
	_, hasSecret := cfg.Settings["secret_access_key"]
	if hasID != hasSecret {
		return "", "", "", fmt.Errorf("publisher %q requires both access_key_id and secret_access_key", cfg.ID)
	}
	if !hasID {
		id, secret, prefix = StorageKeys(prefix)
		return id, secret, prefix + "_ACCESS_KEY_ID + " + prefix + "_SECRET_ACCESS_KEY", nil
	}
	id, first, err := Credential(cfg, "access_key_id")
	if err != nil {
		return "", "", "", err
	}
	secret, second, err := Credential(cfg, "secret_access_key")
	return id, secret, first + " + " + second, err
}

// PublisherEnv lists references without loading their values. Explicit bindings
// replace the corresponding driver defaults, including all fallback names.
func PublisherEnv(p config.PublisherConfig) []string {
	names := map[string]bool{}
	for _, v := range DriverEnvVars([]string{p.Driver}) {
		key := "api_token"
		switch {
		case strings.HasSuffix(v, "_ACCESS_KEY_ID"):
			key = "access_key_id"
		case strings.HasSuffix(v, "_SECRET_ACCESS_KEY"):
			key = "secret_access_key"
		case v == "CLOUDFLARE_ACCOUNT_ID":
			key = "account_id"
		}
		if _, ok := p.Settings[key]; !ok {
			names[v] = true
		}
	}
	for _, k := range []string{"api_token", "access_key_id", "secret_access_key"} {
		if name, err := config.SecretName(p.Settings[k]); err == nil {
			names[name] = true
		}
	}
	out := make([]string, 0, len(names))
	for k := range names {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
