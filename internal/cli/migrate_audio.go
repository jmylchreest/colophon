package cli

import (
	"fmt"

	"github.com/jmylchreest/colophon/internal/build"
	"github.com/jmylchreest/colophon/internal/config"
)

// MigrateAudioCmd converts generated WAV caches to Ogg Opus without a provider call.
type MigrateAudioCmd struct {
	DryRun    bool `help:"Preview the conversion without writing or deleting files"`
	RemoveWAV bool `name:"remove-wav" help:"Delete unshared lossless masters only after verifying matching Ogg recordings"`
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
	lines, err := build.MigrateAudio(cfg, build.AudioMigrationOptions{DryRun: c.DryRun, RemoveWAV: c.RemoveWAV})
	for _, line := range lines {
		fmt.Println(line)
	}
	if err == nil && len(lines) == 0 {
		fmt.Println("No cached WAV readings to convert.")
	}
	return err
}
