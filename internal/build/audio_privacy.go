package build

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/generate"
)

// CheckAudioPrivacy runs before generating media or cleaning up old deployments.
// A cache used by another profile is still at risk when this build sweeps its
// output, or when a local publisher exposes files without pruning them.
func CheckAudioPrivacy(cfg *config.Config, outDir string) error {
	speech := cfg.Generation.Speech
	var caches []string
	for _, name := range append([]string{""}, slices.Sorted(maps.Keys(speech.Profiles))...) {
		profile, err := speech.ResolveProfile(name)
		if err != nil {
			return err
		}
		dir := profile.OutputDir
		if strings.TrimSpace(dir) == "" {
			if !profile.Configured() {
				continue
			}
			dir = generate.DefaultOutputDir
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cfg.Root, dir)
		}
		caches = append(caches, dir)
	}
	if len(caches) == 0 {
		return nil
	}
	outputs := []string{
		filepath.Join(cfg.Root, "public"),
		filepath.Join(cfg.Root, ".colophon", "build"),
		filepath.Join(cfg.Root, ".colophon", "serve"),
	}
	if outDir != "" {
		outputs = append(outputs, outDir)
	}
	for _, pub := range cfg.Publishers {
		if pub.Driver != "local" {
			continue
		}
		add := func(settings map[string]any) {
			dir, _ := settings["path"].(string)
			if dir == "" {
				return
			}
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(cfg.Root, dir)
			}
			outputs = append(outputs, dir)
		}
		add(pub.Settings)
		for _, env := range cfg.Environments {
			if slices.Contains(env.Publish, pub.ID) {
				add(env.Overrides[pub.ID])
			}
		}
	}
	caches, err := directoryAliases(caches)
	if err != nil {
		return err
	}
	outputs, err = directoryAliases(outputs)
	if err != nil {
		return err
	}
	for _, dest := range outputs {
		for _, cache := range caches {
			if config.OverlappingDirectories(cache, dest) {
				return fmt.Errorf("speech cache %q overlaps output directory %q, choose a separate generation.speech.output_dir", cache, dest)
			}
		}
	}
	return nil
}

// Check both the declared paths and their targets. A cache symlink
// inside an output would itself be published or swept away.
func directoryAliases(dirs []string) ([]string, error) {
	var paths []string
	for _, dir := range dirs {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		if slices.Contains(paths, abs) {
			continue
		}
		real, err := canonicalDirectory(abs)
		if err != nil {
			return nil, fmt.Errorf("checking speech cache isolation for %q: %w", dir, err)
		}
		paths = append(paths, abs)
		if abs != real {
			paths = append(paths, real)
		}
	}
	return paths, nil
}
