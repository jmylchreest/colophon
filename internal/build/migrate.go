package build

import (
	"bytes"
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

// Authors can use cached recordings as downloads, inline audio or audio_file.
// Resolve each through its source before filtering drafts and embargoes.
// A symlink and the file it points at must both survive cache maintenance.
func attachedAudioFiles(docs []sourceDoc) (map[string]string, error) {
	attached := make(map[string]string)
	for _, sd := range docs {
		refs := append(docRefs(sd.doc), docRef{Kind: "audio_file", Ref: sd.doc.Frontmatter.AudioFile})
		for _, ref := range refs {
			if !localRef(ref.Ref) {
				continue
			}
			name, ok := sd.src.Resolve(context.Background(), path.Join(path.Dir(sd.doc.SourcePath), ref.Ref))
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
			if ref.Kind == "audio_file" || mediaKind(name) == "audio" || mediaKind(target) == "audio" {
				attached[name], attached[target] = ref.Kind, ref.Kind
			}
		}
	}
	return attached, nil
}

// MigrateAudioLegacy keeps the original lossless recordings.
func MigrateAudioLegacy(cfg *config.Config, dryRun bool) ([]string, error) {
	return MigrateAudio(cfg, AudioMigrationOptions{DryRun: dryRun})
}

type AudioMigrationOptions struct {
	DryRun    bool
	RemoveWAV bool
}

// MigrateAudio converts generated WAV caches to Ogg Opus. Both naming
// schemes keep their original stems, so no provider call is needed for adoption.
func MigrateAudio(cfg *config.Config, opts AudioMigrationOptions) ([]string, error) {
	if err := CheckAudioPrivacy(cfg, ""); err != nil {
		return nil, err
	}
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
		configured := dir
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
		// A symlinked cache can share masters with another project.
		if configured != dir {
			cache.keepWAV = true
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
			if kind := attached[path]; kind != "" {
				lines = append(lines, path+": skipped, referenced by "+kind)
				continue
			}
			result, err := cache.migrate(path, opts)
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

type wavMaster struct {
	Provider     string
	Model        string
	Voice        *string
	TextChars    int `json:"text_chars"`
	Generated    string
	Source       string
	SHA256       string
	LegacyMaster bool `json:"legacy_master"`
	audio, meta  []byte
}

// A cache directory can also contain author recordings. Require a generated
// name, regular files and speech metadata before treating a WAV as a master.
func readWAVMaster(src string) (*wavMaster, error) {
	if !readingWAV.MatchString(filepath.Base(src)) {
		return nil, nil
	}
	meta, err := readRegularCacheFile(src + ".json")
	if err != nil {
		return nil, err
	}
	var m wavMaster
	if json.Unmarshal(meta, &m) != nil || m.Voice == nil || m.Model == "" ||
		(m.Source != "" && m.Source != "wav" && m.Source != "raw") {
		return nil, nil
	}
	// Early sidecars predate the provider field. They can still be
	// converted, but cannot establish ownership for destructive cleanup.
	if m.Provider == "" && (m.TextChars <= 0 || m.Generated == "") {
		return nil, nil
	}
	audio, err := readRegularCacheFile(src)
	if err != nil || len(audio) == 0 || (m.SHA256 != "" && m.SHA256 != audioDigest(audio)) {
		return nil, err
	}
	m.audio, m.meta = audio, meta
	return &m, nil
}

func readRegularCacheFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (c *migrationCache) owns(m *wavMaster) bool {
	// A post can override the profile voice.
	for _, s := range c.encoders {
		if s.Model == m.Model && (m.Provider == "" || s.Provider == m.Provider) {
			return true
		}
	}
	return false
}

func (c *migrationCache) migrate(src string, opts AudioMigrationOptions) (string, error) {
	dst := strings.TrimSuffix(src, ".wav") + ".ogg"
	existing := false
	for _, p := range []string{dst, dst + ".json"} {
		if _, err := os.Lstat(p); err == nil {
			if !opts.RemoveWAV || c.keepWAV {
				return "", nil
			}
			existing = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	m, err := readWAVMaster(src)
	if err != nil {
		return "", err
	}
	if m == nil || !c.owns(m) {
		return "skipped, no matching speech provenance", nil
	}
	pcm, rate, channels, ok := wav.PCM16(m.audio)
	if !ok || channels > 2 || rate < 8000 || rate > 192000 {
		return "skipped, invalid or unsupported WAV", nil
	}
	samples, err := wavSamples(pcm, channels)
	if err != nil {
		return "skipped, " + err.Error(), nil
	}
	expected := opusSampleCount(len(samples), rate)
	remove := opts.RemoveWAV && !c.keepWAV && m.Provider != ""
	if existing {
		if !remove {
			return "skipped, retaining legacy WAV", nil
		}
		return m.removeConverted(src, dst, expected, opts.DryRun)
	}
	ogg, err := encodeOpus(samples, rate)
	if err != nil {
		return "skipped, " + err.Error(), nil
	}
	decoded := decodeOpus(ogg)
	if len(decoded) != expected {
		return "", fmt.Errorf("converted Ogg decoded to %d samples, expected %d", len(decoded), expected)
	}
	// A very short or silent clip can be valid without a waveform.
	peaks, _ := peaksFromSamples(decoded)
	sidecar, err := derivedAudioMetadata(m.meta, m.audio, ogg, peaks)
	if err != nil {
		return "", err
	}
	result := fmt.Sprintf(" to %s (%d bytes)", filepath.Base(dst), len(ogg))
	if opts.DryRun {
		if remove {
			return "would convert" + result + " and remove WAV after verification", nil
		}
		return "would convert" + result + ", retaining WAV", nil
	}
	if err := writeNewCachePair(dst, ogg, sidecar); err != nil {
		return "", err
	}
	cleanup := "retaining WAV"
	if remove {
		cleanup, err = m.removeConverted(src, dst, expected, false)
	}
	return "converted" + result + ", " + cleanup, err
}

// Recheck the files on disk even when this invocation wrote the Ogg.
// A playable file with the same name may belong to another renderer.
func (m *wavMaster) removeConverted(src, dst string, expected int, dryRun bool) (string, error) {
	ogg, err := readRegularCacheFile(dst)
	if err != nil {
		return "", err
	}
	meta, err := readRegularCacheFile(dst + ".json")
	if err != nil {
		return "", err
	}
	var derived wavMaster
	if json.Unmarshal(meta, &derived) != nil || derived.LegacyMaster || derived.Provider != m.Provider || derived.Model != m.Model ||
		derived.Voice == nil || *derived.Voice != *m.Voice ||
		!matchesDerivedAudio(meta, m.audio, ogg) {
		return "skipped, no verified matching Ogg", nil
	}
	skip, end, ok := generate.ReadOggOpus(ogg, nil)
	if !ok || end-uint64(skip) != uint64(expected) {
		return "skipped, no complete recording of the expected duration", nil
	}
	if dryRun {
		return "would remove WAV after verifying " + filepath.Base(dst), nil
	}
	current, err := readWAVMaster(src)
	if err != nil {
		return "", err
	}
	if current == nil || !bytes.Equal(current.audio, m.audio) || !bytes.Equal(current.meta, m.meta) {
		return "skipped, WAV changed during migration", nil
	}
	if err := os.Remove(src); err != nil {
		return "", err
	}
	if err := os.Remove(src + ".json"); err != nil {
		return "", err
	}
	return "removed WAV after verifying " + filepath.Base(dst), nil
}
