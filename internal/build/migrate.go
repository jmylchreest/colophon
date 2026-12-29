package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/wav"
)

// SpeechStem and SpeechContentStem both end in a twelve-digit hexadecimal cache key.
var readingWAV = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*-[a-f0-9]{12}\.wav$`)

type migrationCache struct {
	encoders []generate.SpeechSettings
	keepWAV  bool
}

// Resolve every profile before a cache maintenance operation. Otherwise a
// misconfigured format could make a live reading look like an orphan.
func speechCacheProfiles(speech core.SpeechGen) ([]generate.SpeechSettings, error) {
	var profiles []generate.SpeechSettings
	for _, name := range append([]string{""}, slices.Sorted(maps.Keys(speech.Profiles))...) {
		g, err := speech.ResolveProfile(name)
		if err != nil {
			return nil, err
		}
		if !g.Configured() {
			continue
		}
		s, err := generate.ResolveSpeech(g)
		if err != nil {
			return nil, fmt.Errorf("speech profile %q: %w", name, err)
		}
		profiles = append(profiles, s)
	}
	return profiles, nil
}

// An author can pin a generated reading as a recording. Resolve references
// through the same source as the build, before filtering drafts and embargoes.
// A symlink and the file it points at must both survive cache maintenance.
func attachedAudioFiles(docs []sourceDoc) (map[string]bool, error) {
	attached := make(map[string]bool)
	for _, sd := range docs {
		ref := sd.doc.Frontmatter.AudioFile
		if !localRef(ref) {
			continue
		}
		name, ok := sd.src.Resolve(context.Background(), path.Join(path.Dir(sd.doc.SourcePath), ref))
		if !ok {
			continue
		}
		name, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		target, err := filepath.EvalSymlinks(name)
		if err != nil {
			return nil, err
		}
		attached[name], attached[target] = true, true
	}
	return attached, nil
}

// MigrateAudioLegacy converts generated WAV caches to Ogg Opus. Both naming
// schemes keep their original stems, so no provider call is needed for adoption.
func MigrateAudioLegacy(cfg *config.Config, dryRun bool) ([]string, error) {
	// Resolve every profile before deleting anything. WAV and Ogg profiles
	// often share a directory, and either may need the same content key.
	caches := make(map[string]*migrationCache)
	profiles, err := speechCacheProfiles(cfg.Generation.Speech)
	if err != nil {
		return nil, err
	}
	for _, s := range profiles {
		dir := s.OutputDir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cfg.Root, filepath.FromSlash(dir))
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		dir, err = filepath.EvalSymlinks(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		cache := caches[dir]
		if cache == nil {
			cache = &migrationCache{}
			caches[dir] = cache
		}
		switch s.DeliveryFormat() {
		case "wav":
			cache.keepWAV = true
		case "ogg":
			if s.Output == "ogg" {
				cache.encoders = append(cache.encoders, s)
			}
		}
	}

	docs, err := gatherDocuments(cfg, nil)
	if err != nil {
		return nil, err
	}
	attached, err := attachedAudioFiles(docs)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, dir := range slices.Sorted(maps.Keys(caches)) {
		cache := caches[dir]
		if len(cache.encoders) == 0 {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return lines, err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !readingWAV.MatchString(entry.Name()) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if attached[path] {
				lines = append(lines, path+": skipped, referenced by audio_file")
				continue
			}
			result, err := cache.migrate(path, dryRun)
			if err != nil {
				return lines, fmt.Errorf("migrate %s: %w", path, err)
			}
			if result != "" {
				lines = append(lines, path+": "+result)
			}
		}
	}
	return lines, nil
}

// Early sidecars predate the provider field. Require their speech-specific
// metadata as well as a matching model. A post can override the profile voice.
func (c *migrationCache) owns(data []byte) bool {
	var sc struct {
		Provider  string
		Model     string
		Voice     *string
		TextChars int `json:"text_chars"`
		Generated string
	}
	if json.Unmarshal(data, &sc) != nil || sc.Voice == nil || sc.Model == "" {
		return false
	}
	if sc.Provider == "" && (sc.TextChars <= 0 || sc.Generated == "") {
		return false
	}
	for _, s := range c.encoders {
		if s.Model == sc.Model && (sc.Provider == "" || s.Provider == sc.Provider) {
			return true
		}
	}
	return false
}

func (c *migrationCache) migrate(src string, dryRun bool) (string, error) {
	dst := strings.TrimSuffix(src, ".wav") + ".ogg"
	for _, p := range []string{dst, dst + ".json"} {
		if _, err := os.Lstat(p); err == nil {
			return "", nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	info, err := os.Lstat(src + ".json")
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return "skipped, no regular speech sidecar", nil
	}
	if err != nil {
		return "", err
	}
	meta, err := os.ReadFile(src + ".json")
	if err != nil {
		return "", err
	}
	if !c.owns(meta) {
		return "skipped, no matching speech provenance", nil
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	pcm, rate, channels, ok := wav.PCM16(b)
	if !ok || channels > 2 {
		return "skipped, invalid or unsupported WAV", nil
	}
	ogg, err := encodeOpus(wavSamples(pcm, channels), rate)
	if err != nil {
		return "skipped, " + err.Error(), nil
	}
	decoded := decodeOpus(ogg)
	if len(decoded) == 0 {
		return "", errors.New("converted Ogg failed to decode")
	}
	// A very short or silent clip can be valid without a waveform.
	var sc map[string]json.RawMessage
	if err := json.Unmarshal(meta, &sc); err != nil {
		return "", err
	}
	delete(sc, "peaks")
	sc["source"] = json.RawMessage(`"wav"`)
	if peaks, ok := peaksFromSamples(decoded); ok {
		sc["peaks"], err = json.Marshal(peaks)
		if err != nil {
			return "", err
		}
	}
	sidecar, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return "", err
	}

	result := fmt.Sprintf(" to %s (%d bytes)", filepath.Base(dst), len(ogg))
	if c.keepWAV {
		result += ", retaining shared WAV"
	}
	if dryRun {
		return "would convert" + result, nil
	}
	if err := writeNewCachePair(dst, ogg, append(sidecar, '\n')); err != nil {
		return "", err
	}
	if !c.keepWAV {
		if err := os.Remove(src); err != nil {
			return "", err
		}
		if err := os.Remove(src + ".json"); err != nil {
			return "", err
		}
	}
	return "converted" + result, nil
}

// Create the metadata first so the build cannot adopt an incomplete pair.
// Exclusive creation also protects files created after the dry-run checks.
func writeNewCachePair(dst string, audio, metadata []byte) error {
	if err := writeNewCacheFile(dst+".json", metadata); err != nil {
		return err
	}
	if err := writeNewCacheFile(dst, audio); err != nil {
		return errors.Join(err, os.Remove(dst+".json"))
	}
	return nil
}

func writeNewCacheFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
