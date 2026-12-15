package publish

import (
	"slices"
	"testing"

	"github.com/jmylchreest/colophon/internal/config"
)

func TestCredentialInventory(t *testing.T) {
	p := config.PublisherConfig{Driver: "s3", Settings: map[string]any{"access_key_id": "{env:A}", "secret_access_key": "{env:B}"}}
	if got := PublisherEnv(p); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatal(got)
	}
}
