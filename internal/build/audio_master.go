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
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	Voice              string `json:"voice"`
	Source             string `json:"source"`
	SHA256             string `json:"sha256"`
	SourceSHA256       string `json:"source_sha256"`
	Codec              string `json:"codec"`
	Bitrate            int    `json:"bitrate"`
	EncoderVersion     string `json:"encoder_version"`
	LegacyMaster       bool   `json:"legacy_master"`
	ResponseGeneration uint64 `json:"response_generation"`
}

func readAudioMetadata(candidate string) (audioMetadata, bool) {
	var fields audioMetadata
	if candidate == "" {
		return fields, false
	}
	meta, err := readRegularCacheFile(candidate + ".json")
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

// The original renderer determines the older cache name.
// Never accept a path from the sidecar.
func (j *audioJob) masterFor(ogg string, m audioMetadata) string {
	if m.LegacyMaster {
		text := j.priorText[ogg]
		if ogg == j.cache {
			text = j.req.Text
		}
		if text != "" && m.Provider != "" && j.label != "" {
			stem := generate.SpeechStem(m.Provider, m.Model, m.Voice, j.label, text, j.req.Pronunciation)
			return filepath.Join(j.rs.cacheDir, stem+".wav")
		}
		if ogg == j.cache {
			return j.legacy
		}
	}
	return wavPath(ogg)
}

func (j *audioJob) rendererOutput() string {
	switch filepath.Ext(j.cache) {
	case ".ogg":
		return j.legacyOgg
	case ".mp3":
		if j.legacy == "" {
			return ""
		}
		return strings.TrimSuffix(j.legacy, ".wav") + ".mp3"
	default:
		return j.legacy
	}
}

// A WAV is an editable master. Replacing its samples invalidates the Ogg.
// A verified recording can stand alone after explicit master removal.
func (j *audioJob) currentOutput(candidate string, b []byte) bool {
	m, _ := readAudioMetadata(candidate)
	// Legacy clips can lack provenance. When the matching WAV exists,
	// prefer a fresh in-memory conversion to trusting an untraceable Ogg.
	if filepath.Ext(candidate) == ".ogg" && (m.Source != "ogg" || m.derived()) {
		path := j.masterFor(candidate, m)
		if master, err := readRegularCacheFile(path); err == nil && j.matchesCache(path) && generate.ValidateSpeechAudio("wav", master) == nil {
			return m.current(master, b)
		}
	}
	return m.SHA256 == "" || m.SHA256 == audioDigest(b)
}

// Reuse policy only governs reads. A refresh cannot take a different
// renderer's slot or replace a hand-placed recording with no provenance.
func (m audioMetadata) sameRenderer(other audioMetadata) bool {
	return m.Provider != "" && m.Provider == other.Provider && m.Model == other.Model && m.Voice == other.Voice
}

func availableAudioPath(name string, owner audioMetadata) bool {
	if name == "" {
		return false
	}
	_, audioErr := os.Lstat(name)
	_, metaErr := os.Lstat(name + ".json")
	if errors.Is(audioErr, os.ErrNotExist) && errors.Is(metaErr, os.ErrNotExist) {
		return true
	}
	m, ok := readAudioMetadata(name)
	// A native Opus recording is irreplaceable by a local transcode,
	// including when two profiles use the same provider, model and voice.
	if filepath.Ext(name) == ".ogg" && (m.Source == "ogg") != (owner.Source == "ogg") {
		return false
	}
	return ok && m.sameRenderer(owner)
}

func (j *audioJob) renderer() audioMetadata {
	return audioMetadata{Provider: j.rs.provider, Model: j.req.Model, Voice: j.req.Voice}
}

// sourcePaths returns the private delivery and (when converting) its master.
// Raw PCM gets the same lossless WAV container and cache identity as WAV input.
func (j *audioJob) sourcePaths(source string) []string {
	if j.derivedOgg == "" {
		return nil
	}
	if source == "ogg" {
		return []string{j.nativeOgg}
	}
	master := wavPath(j.derivedOgg)
	if j.rs.settings.DeliveryFormat() == "wav" {
		return []string{master}
	}
	return []string{j.derivedOgg, master}
}

// Keep the first response discoverable across voices for reuse: content.
// A voice that has explicitly refreshed its own copy always reads that one.
func (j *audioJob) providerResponse() (string, audioMetadata) {
	if m, ok := readAudioMetadata(j.voiceResponseOgg); ok && m.sameRenderer(j.renderer()) {
		return j.voiceResponseOgg, m
	}
	m, _ := readAudioMetadata(j.responseOgg)
	return j.responseOgg, m
}

func (j *audioJob) generatedPaths(source string) (string, string, error) {
	owner := j.renderer()
	owner.Source = source
	if source == "ogg" && j.responseOgg != "" && j.rs.settings.Source != "ogg" {
		name, _ := j.providerResponse()
		if availableAudioPath(name, owner) {
			return name, "", nil
		}
		if name == j.responseOgg && availableAudioPath(j.voiceResponseOgg, owner) {
			return j.voiceResponseOgg, "", nil
		}
		return "", "", fmt.Errorf("cannot replace unrelated recording %s", filepath.Base(name))
	}
	paths := []string{j.cache, j.rendererOutput()}
	if specific := j.sourcePaths(source); len(specific) > 0 {
		paths = append(paths, specific[0])
		// Pruning can leave just the master. Refresh it in place or a later
		// build will find it before the new recording and undo the refresh.
		for _, path := range specific {
			if m, ok := readAudioMetadata(path); ok && m.sameRenderer(owner) {
				paths = specific[:1]
				break
			}
		}
	}
	for _, dst := range paths {
		if !availableAudioPath(dst, owner) {
			continue
		}
		if j.rs.settings.DeliveryFormat() != "ogg" || source == "ogg" {
			return dst, "", nil
		}
		if name := wavPath(dst); availableAudioPath(name, owner) {
			return dst, name, nil
		}
		if dst == j.cache && availableAudioPath(j.legacy, owner) {
			return dst, j.legacy, nil
		}
	}
	return "", "", fmt.Errorf("cannot save reading for %s without replacing an unrelated recording", filepath.Base(j.cache))
}

// A local re-encode inherits its master's generation. The original and the
// conversion can be pruned independently, so inspect both halves of each pair.
func (j *audioJob) losslessGeneration() uint64 {
	var latest uint64
	for _, ogg := range []string{j.cache, j.legacyOgg, j.derivedOgg} {
		for _, name := range []string{ogg, wavPath(ogg)} {
			if m, ok := readAudioMetadata(name); ok && m.sameRenderer(j.renderer()) && m.derived() {
				latest = max(latest, m.ResponseGeneration)
			}
		}
	}
	return latest
}

// Order successful switches without relying on wall time or file mtimes.
// Only a provider response can change the selection. The private metadata
// commits or rolls back with its audio under the content lock.
func (j *audioJob) recordResponse(output *audioCachePair, masters []audioCachePair) error {
	if j.responseOgg == "" {
		return nil
	}
	var last uint64
	switch {
	case output.name == j.responseOgg || output.name == j.voiceResponseOgg:
		last = j.losslessGeneration()
	case len(masters) != 0:
		_, m := j.providerResponse()
		if !m.sameRenderer(j.renderer()) {
			return nil
		}
		last = m.ResponseGeneration
	default:
		return nil
	}
	if last == ^uint64(0) {
		return errors.New("invalid speech cache generation")
	}
	set := func(pair *audioCachePair) error {
		var sc map[string]json.RawMessage
		if err := json.Unmarshal(pair.meta, &sc); err != nil {
			return err
		}
		sc["response_generation"], _ = json.Marshal(last + 1)
		meta, err := marshalAudioMetadata(sc)
		pair.meta = meta
		return err
	}
	for i := range masters {
		if err := set(&masters[i]); err != nil {
			return err
		}
	}
	return set(output)
}

func (j *audioJob) saveGenerated(res generate.SpeechResult, audio []byte, peaks []float64, now time.Time) error {
	dst, name, err := j.generatedPaths(res.Source)
	if err != nil {
		return err
	}
	j.selectedCache = dst
	if name == "" {
		meta, err := audioSidecar(j.rs.provider, res.Source, j.req, audio, peaks, now)
		if err != nil {
			return err
		}
		return j.replaceAudioCache(audioCachePair{dst, audio, meta})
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
	output := audioCachePair{name: dst, data: audio}
	output.meta, err = derivedAudioMetadata(sourceMeta, master, audio, peaks)
	if err != nil {
		return err
	}
	if dst == j.cache && name == j.legacy {
		output.meta, err = markLegacyMaster(output.meta)
		if err != nil {
			return err
		}
	}
	return j.replaceAudioCache(output, audioCachePair{name, master, sourceMeta})
}

func markLegacyMaster(meta []byte) ([]byte, error) {
	var sc map[string]json.RawMessage
	if err := json.Unmarshal(meta, &sc); err != nil {
		return nil, err
	}
	sc["legacy_master"] = json.RawMessage("true")
	return marshalAudioMetadata(sc)
}
