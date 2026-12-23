package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/wav"
)

// MigrateAudioLegacy re-encodes cached pre-content-naming WAV readings in the speech profile's
// cache dir to Ogg Opus (when the profile delivers Ogg), in place: the .ogg keeps the legacy
// stem, its sidecar's peaks are re-derived from the Ogg bytes, and the legacy WAV is deleted.
// The adopt path in produce() picks up the already-converted legacy .ogg, so the build does
// not re-render the adopted file. It is idempotent: Ogg files are never re-converted, and
// WAV files that fail to parse are left in place with a note.
//
// Returns human-readable log lines (one per migrated file, plus any skip notes).
func MigrateAudioLegacy(root string, speech core.SpeechGen, dryRun bool) []string {
	var log []string
	profiles := []string{""}
	for n := range speech.Profiles {
		profiles = append(profiles, n)
	}
	sort.Strings(profiles)

	for _, name := range profiles {
		g, err := speech.ResolveProfile(name)
		if err != nil {
			log = append(log, fmt.Sprintf("profile %q: skipped — %v", name, err))
			continue
		}
		settings, err := generate.ResolveSpeech(g)
		if err != nil {
			log = append(log, fmt.Sprintf("profile %q: skipped — %v", name, err))
			continue
		}
		if settings.Output != "ogg" {
			continue // deliver WAV unchanged — nothing to re-encode
		}
		src := strings.ToLower(strings.TrimSpace(settings.Source))
		if src != "wav" && src != "raw" {
			// Pass-through source (e.g. mp3): legacy WAV bytes would not be re-usable.
			log = append(log, fmt.Sprintf("profile %q: skipped — source %q is pass-through, legacy WAV not re-encoded", name, src))
			continue
		}
		dir := settings.OutputDir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, filepath.FromSlash(dir))
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			log = append(log, fmt.Sprintf("profile %q: cache dir %s unreadable — %v", name, dir, err))
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".wav") {
				continue
			}
			wavPath := filepath.Join(dir, e.Name())
			oggPath := strings.TrimSuffix(wavPath, ".wav") + ".ogg"
			if fileExists(oggPath) {
				continue // already converted (or adopted)
			}
			b, err := os.ReadFile(wavPath)
			if err != nil {
				log = append(log, fmt.Sprintf("profile %q: %s — unreadable: %v", name, e.Name(), err))
				continue
			}
			data, rate, _, ok := wav.PCM16(b)
			if !ok {
				log = append(log, fmt.Sprintf("profile %q: %s — unreadable WAV, left unchanged", name, e.Name()))
				continue
			}
			samps := wavSamples(data, 1)
			migrated, err := encodePCM(settings, samps, rate)
			if err != nil {
				log = append(log, fmt.Sprintf("profile %q: %s — encode failed: %v", name, e.Name(), err))
				continue
			}
			pk, _ := peaksFromOgg(migrated)
			if dryRun {
				log = append(log, fmt.Sprintf("profile %q: %s — would convert to %s (%d bytes)", name, e.Name(), e.Name()[:len(e.Name())-4]+".ogg", len(migrated)))
				continue
			}
			if len(pk) == 0 {
				log = append(log, fmt.Sprintf("profile %q: %s — peaks not derivable, left in place", name, e.Name()))
				continue
			}
			if err := os.WriteFile(oggPath, migrated, 0o644); err != nil {
				log = append(log, fmt.Sprintf("profile %q: %s — write failed: %v", name, e.Name(), err))
				continue
			}
			writeMigratedSidecar(oggPath, wavPath, pk)
			_ = os.Remove(wavPath)
			_ = os.Remove(wavPath + ".json")
			log = append(log, fmt.Sprintf("profile %q: %s → %s (%d bytes)", name, e.Name(), e.Name()[:len(e.Name())-4]+".ogg", len(migrated)))
		}
	}
	return log
}

// writeMigratedSidecar preserves the legacy sidecar's provenance (provider/model/voice/text)
// and replaces its peaks with peaks derived from the converted Ogg bytes.
func writeMigratedSidecar(oggPath, wavPath string, peaks []float64) {
	b, err := os.ReadFile(wavPath + ".json")
	if err != nil {
		// No legacy sidecar: write a minimal sidecar with empty provenance.
		sc := map[string]any{"peaks": peaks, "generated": ""}
		mb, err := json.MarshalIndent(sc, "", "  ")
		if err == nil {
			_ = os.WriteFile(oggPath+".json", append(mb, '\n'), 0o644)
		}
		return
	}
	var sc map[string]any
	if json.Unmarshal(b, &sc) != nil {
		sc = map[string]any{}
	}
	sc["peaks"] = peaks
	mb, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(oggPath+".json", append(mb, '\n'), 0o644)
}
