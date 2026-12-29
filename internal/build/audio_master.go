package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/wav"
)

func audioDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Bump the revision for changes to mixing, resampling or encoding defaults.
// A Pion upgrade also invalidates local derivatives automatically.
var opusEncoderVersion = func() string {
	const recipe = "colophon-1"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/pion/opus" {
				if dep.Replace != nil {
					dep = dep.Replace
				}
				return recipe + "/pion-opus-" + dep.Version
			}
		}
	}
	return recipe
}()

// These fields are private to the local cache. The player only receives the
// digest of the published bytes and, when available, their waveform.
type audioMetadata struct {
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	Voice          string `json:"voice"`
	Source         string `json:"source"`
	SHA256         string `json:"sha256"`
	SourceSHA256   string `json:"source_sha256"`
	Codec          string `json:"codec"`
	Bitrate        int    `json:"bitrate"`
	EncoderVersion string `json:"encoder_version"`
	LegacyMaster   bool   `json:"legacy_master"`
}

func readAudioMetadata(candidate string) (audioMetadata, bool) {
	var fields audioMetadata
	meta, err := os.ReadFile(candidate + ".json")
	if err != nil || json.Unmarshal(meta, &fields) != nil {
		return audioMetadata{}, false
	}
	return fields, true
}

func (m audioMetadata) derived() bool {
	return m.Source == "wav" || m.Source == "raw" || m.SourceSHA256 != ""
}

func (m audioMetadata) current(master, ogg []byte) bool {
	return m.Source == "wav" && m.Codec == "opus" && m.Bitrate == opusBitrate &&
		m.EncoderVersion == opusEncoderVersion && m.SourceSHA256 == audioDigest(master) && m.SHA256 == audioDigest(ogg)
}

func matchesDerivedAudio(meta, master, ogg []byte) bool {
	var fields audioMetadata
	return json.Unmarshal(meta, &fields) == nil && fields.current(master, ogg)
}

// Preserve local extensions (including large numeric IDs) without decoding
// arbitrary values through float64. The public sidecar is constructed separately.
func derivedAudioMetadata(meta, master, ogg []byte, peaks []float64) ([]byte, error) {
	var sc map[string]json.RawMessage
	if err := json.Unmarshal(meta, &sc); err != nil || sc == nil {
		return nil, errors.New("invalid WAV cache metadata")
	}
	delete(sc, "peaks")
	delete(sc, "legacy_master")
	fields := map[string]any{
		"source": "wav", "source_sha256": audioDigest(master), "sha256": audioDigest(ogg),
		"codec": "opus", "bitrate": opusBitrate, "encoder_version": opusEncoderVersion,
	}
	if len(peaks) > 0 {
		fields["peaks"] = peaks
	}
	for k, v := range fields {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		sc[k] = b
	}
	return marshalAudioMetadata(sc)
}

func marshalAudioMetadata(sc map[string]json.RawMessage) ([]byte, error) {
	b, err := json.MarshalIndent(sc, "", "  ")
	return append(b, '\n'), err
}

func wavPath(ogg string) string {
	return strings.TrimSuffix(ogg, ".ogg") + ".wav"
}

// Never use a filesystem path supplied by a sidecar. Older names are computed
// from the request and are the only alternative to the sibling WAV.
func (j *audioJob) masterFor(ogg string, m audioMetadata) string {
	if ogg == j.cache && m.LegacyMaster {
		return j.legacy
	}
	return wavPath(ogg)
}

// A WAV is an editable master. Replacing its samples invalidates the Ogg.
// A verified recording can stand alone after explicit master removal.
func (j *audioJob) currentOutput(candidate string, b []byte) bool {
	m, _ := readAudioMetadata(candidate)
	// Legacy clips can lack provenance. When the matching WAV exists,
	// prefer a fresh in-memory conversion to trusting an untraceable Ogg.
	if filepath.Ext(candidate) == ".ogg" && (m.Source != "ogg" || m.derived()) {
		path := j.masterFor(candidate, m)
		if master, err := os.ReadFile(path); err == nil && j.matchesCache(path) && generate.ValidateSpeechAudio("wav", master) == nil {
			return m.current(master, b)
		}
	}
	return m.SHA256 == "" || m.SHA256 == audioDigest(b)
}

// Prefer the content name. A different voice or an untracked WAV may already
// own it, so keep that file and use the renderer-specific name in that case.
func (j *audioJob) newMasterPath() (string, error) {
	for _, name := range []string{wavPath(j.cache), j.legacy} {
		if name == "" {
			continue
		}
		_, audioErr := os.Lstat(name)
		_, metaErr := os.Lstat(name + ".json")
		if errors.Is(audioErr, os.ErrNotExist) && errors.Is(metaErr, os.ErrNotExist) {
			return name, nil
		}
		m, ok := readAudioMetadata(name)
		if ok && m.Provider != "" && m.Provider == j.rs.provider && m.Model == j.req.Model && m.Voice == j.req.Voice {
			return name, nil
		}
	}
	return "", fmt.Errorf("cannot save master for %s without replacing an unrelated WAV", filepath.Base(j.cache))
}

func (j *audioJob) saveGenerated(res generate.SpeechResult, audio []byte, peaks []float64, now time.Time) error {
	if j.rs.settings.DeliveryFormat() != "ogg" || res.Source == "ogg" {
		meta, err := audioSidecar(j.rs.provider, res.Source, j.req, audio, peaks, now)
		if err != nil {
			return err
		}
		return replaceAudioCache(audioCachePair{j.cache, audio, meta})
	}
	name, err := j.newMasterPath()
	if err != nil {
		return err
	}
	var master []byte
	if res.Source == "raw" {
		master = encodeWAV(pcmToSamples(res.Bytes), res.SampleRate)
	} else {
		master, err = wav.FinalizePCM16(res.Bytes)
		if err != nil {
			return err
		}
	}
	sourceMeta, err := audioSidecar(j.rs.provider, res.Source, j.req, master, peaks, now)
	if err != nil {
		return err
	}
	output := audioCachePair{name: j.cache, data: audio}
	output.meta, err = derivedAudioMetadata(sourceMeta, master, audio, peaks)
	if err != nil {
		return err
	}
	if name == j.legacy {
		output.meta, err = markLegacyMaster(output.meta)
		if err != nil {
			return err
		}
	}
	return replaceAudioCache(output, audioCachePair{name, master, sourceMeta})
}

func markLegacyMaster(meta []byte) ([]byte, error) {
	var sc map[string]json.RawMessage
	if err := json.Unmarshal(meta, &sc); err != nil {
		return nil, err
	}
	sc["legacy_master"] = json.RawMessage("true")
	return marshalAudioMetadata(sc)
}
