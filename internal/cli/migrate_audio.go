package cli

import (
	"fmt"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/config"
)

// MigrateAudioCmd re-encodes cached pre-content-naming WAV readings to Ogg Opus, in place.
// Each legacy WAV keeps its stem: the .ogg is written next to it, the sidecar's peaks are
// re-derived from the Ogg bytes, and the legacy WAV is deleted. The adopt path in the build
// picks the already-converted legacy .ogg up without re-rendering.
type MigrateAudioCmd struct {
	DryRun bool `help:"Preview the re-encode without writing or deleting"`
}

func (c *MigrateAudioCmd) Run() error {
	root, err := findRoot()
	if err != nil {
		return err
	}
	cfg, err := config.Load(root)
	if err != nil {
		return err
	}
	lines := build.MigrateAudioLegacy(root, cfg.Generation.Speech, c.DryRun)
	if len(lines) == 0 {
		fmt.Println("No legacy WAV readings to re-encode.")
		return nil
	}
	if c.DryRun {
		fmt.Println("Preview (dry run) — nothing was written:")
	} else {
		fmt.Println("Re-encoded:")
	}
	for _, line := range lines {
		fmt.Printf("  %s\n", line)
	}
	return nil
}
