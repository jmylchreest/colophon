package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jmylchreest/colophon/internal/clog"
	"github.com/jmylchreest/colophon/internal/config"
	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/wav"
)

// resolvedSpeech is one speech profile resolved to live state: its rendered settings, loaded
// pronunciation entries, cache dir and reuse policy, plus a lazily-built generator (so provider
// setup — e.g. the ElevenLabs dictionary sync — happens once per profile, only if used). The
// resolver caches one of these per effective profile name as posts reference them.
type resolvedSpeech struct {
	settings     generate.SpeechSettings
	provider     string
	cacheDir     string
	reuseContent bool
	resolveErr   error // ResolveProfile/ResolveSpeech failure → TTS disabled for posts using it

	mu   sync.Mutex          // guards gens (produce() workers race to a profile's generators)
	gens map[string]*dictGen // generator per pronunciation dict ref ("" = none): the dict is provider state (ElevenLabs syncs each as its own account dictionary), so languages don't share one
}

// dictGen is one (speech profile, pronunciation dict) generator, built once on first use.
type dictGen struct {
	once sync.Once
	gen  generate.SpeechGenerator
	err  error // generator construction (PrepareSpeech/NewSpeech) failure
}

// retryPolicyFor is the default provider rate-limit backoff with a logging hook, so each backoff
// is visible under the given category (AUDIO/IMAGE) rather than looking like a stalled build.
func retryPolicyFor(category string, log *clog.Logger) generate.RetryPolicy {
	p := generate.DefaultRetryPolicy()
	p.OnRetry = func(attempt int, wait time.Duration, err error) {
		log.Step(category, "", "warn", fmt.Sprintf("rate limited, backing off %s (attempt %d): %v", wait.Round(time.Second), attempt, err))
	}
	return p
}

// audioVoiceFor builds the voice resolver: a post's audio_voice wins, else its author's
// voice, else its persona's voice, else "" (the speech default applies).
func audioVoiceFor(cfg *config.Config) func(postVoice, author, persona string) string {
	return func(postVoice, author, persona string) string {
		if v := strings.TrimSpace(postVoice); v != "" {
			return v
		}
		if a := resolveAuthor(cfg, author); strings.TrimSpace(a.Voice) != "" {
			return a.Voice
		}
		if persona != "" {
			for i := range cfg.Personas {
				if cfg.Personas[i].ID == persona && strings.TrimSpace(cfg.Personas[i].Voice) != "" {
					return cfg.Personas[i].Voice
				}
			}
		}
		return ""
	}
}

// audioJob is one post's audio attachment to publish: either a pre-recorded file copied
// from a source, or a TTS clip generated into the cache. Keyed by its output path.
type audioJob struct {
	attempted         bool
	kind              string // "file" | "tts"
	outPath           string // output-relative publish path
	mime              string
	src               core.Source // file: source to read the recording from
	srcPath           string      // file: path within that source
	req               generate.SpeechRequest
	label             string            // used to recover the renderer-specific master of a reused clip
	validated         map[string]string // immutable after media scheduling
	selectedCache     string            // input used by inspection or offline playback
	cache             string            // tts: absolute cache path, named by content identity
	priorText         map[string]string // prior spoken text, keyed by its content cache path
	priorTimingCaches []string          // same post rendered with the previous heading and paragraph timing
	untimedCache      string            // same transcript and pronunciation, before timed pauses
	publishedPath     string            // selected fallback URL, when different from the requested clip
	legacy            string            // tts: pre-split single-hash cache path (legacy WAV), adopted on migration if present
	legacyOgg         string            // tts: pre-split single-hash cache path (legacy Ogg, if already converted)
	nativeOgg         string            // private path for the original provider recording
	derivedOgg        string            // private path for a conversion by the same renderer
	responseOgg       string            // original Opus returned for a lossless request
	voiceResponseOgg  string            // alternate when another renderer owns responseOgg
	rs                *resolvedSpeech   // tts: the resolved speech profile that renders this clip
	dict              string            // tts: pronunciation dict ref for this post's language ("" = none)
	force             bool              // tts: re-render even if cache exists (--regenerate)
	size              int64             // filled after run()
	peaks             []float64         // waveform amplitude peaks (0–1), when computed
}

// audioResolver maps a post's audio (recorded audio_file or generated audio:true) to a
// stable URL, accumulates the clips to publish, and produces them. Recorded audio works
// whenever a resolver exists; TTS additionally needs speech to be configured.
type audioResolver struct {
	speechGen      core.SpeechGen // default block + named profiles
	configured     bool           // a speech provider is set (TTS possible)
	envProfile     string         // environment-selected speech profile; a post's wins over it
	root           string
	retry          generate.RetryPolicy // provider rate-limit backoff, applied to each resolved profile
	siteID         string               // namespaces shared-account provider state (e.g. ElevenLabs dict name)
	basePath       string
	baseURL        string
	router         *core.Router
	generateAI     bool
	inspectAudio   bool
	voiceFor       func(postVoice, author, persona string) string
	log            *clog.Logger
	i18n           ttsTable                   // injected-speech translations (block cues, hint, wrap-up, symbols)
	defaultLang    string                     // site language, used when a post sets none
	acronyms       *acronymReplacer           // glossary acronym → spoken expansion
	defaultAudioOn bool                       // per-post audio: default when a post sets none
	regenerate     bool                       // --regenerate: re-render even when cached
	profiles       map[string]*resolvedSpeech // resolved speech profiles, keyed by effective name
	pronMu         sync.Mutex                 // guards pronCache (read from produce() workers via ensureGen)
	pronCache      map[string][]generate.Pronunciation
	jobs           map[string]*audioJob
	validated      map[string]string // path to digest, so planning need not retain all recordings

	// During pruning, each environment's profile needs its own playback choices.
	inspectProfiles []*audioResolver
}

func newAudioResolver(speech core.SpeechGen, envProfile, root, basePath, baseURL string, router *core.Router, generateAI, regenerate bool, voiceFor func(string, string, string) string, defaultLang string, acronyms *acronymReplacer, defaultAudioOn bool, log *clog.Logger) *audioResolver {
	ar := &audioResolver{
		speechGen: speech, configured: speech.Configured(), envProfile: envProfile, root: root,
		basePath: basePath, baseURL: baseURL, router: router,
		generateAI: generateAI, regenerate: regenerate, voiceFor: voiceFor, defaultLang: defaultLang,
		acronyms: acronyms, defaultAudioOn: defaultAudioOn, i18n: loadTTSTable(root), log: log,
		profiles: map[string]*resolvedSpeech{}, pronCache: map[string][]generate.Pronunciation{},
		jobs: map[string]*audioJob{},
	}
	if u, err := url.Parse(baseURL); err == nil && u.Host != "" {
		ar.siteID = u.Host
	}
	return ar
}

// resolved returns the live state for a speech profile, resolving and caching it on first use.
// The post's profile name wins over the environment's; an empty name selects the default block.
// A resolution failure is cached (and warned once) so posts that reference it skip TTS cleanly.
func (ar *audioResolver) resolved(postProfile string) *resolvedSpeech {
	name := strings.TrimSpace(postProfile)
	if name == "" {
		name = strings.TrimSpace(ar.envProfile)
	}
	key := name
	if key == "" {
		key = "default"
	}
	if rs, ok := ar.profiles[key]; ok {
		return rs
	}
	rs := &resolvedSpeech{gens: map[string]*dictGen{}}
	g, err := ar.speechGen.ResolveProfile(name)
	if err == nil {
		var s generate.SpeechSettings
		if s, err = generate.ResolveSpeech(g); err == nil {
			s.SiteID = ar.siteID
			s.Retry = ar.retry
			rs.settings = s
			rs.provider = s.Provider
			rs.reuseContent = s.Reuse == "content"
			rs.cacheDir = ar.dirFor(s.OutputDir)
		}
	}
	if err != nil {
		ar.log.Step("AUDIO", "", "warn", fmt.Sprintf("speech profile %q unavailable: %v", key, err))
	}
	rs.resolveErr = err
	ar.profiles[key] = rs
	return rs
}

// dirFor resolves a possibly-relative output_dir against the site root.
func (ar *audioResolver) dirFor(dir string) string {
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(ar.root, filepath.FromSlash(dir))
	}
	return dir
}

// loadPron loads a pronunciation dictionary by ref (built-in name or path), caching by ref so
// posts and profiles that share a dict load it once. Safe from produce() workers (ensureGen
// loads a generator's dict concurrently).
func (ar *audioResolver) loadPron(ref string) []generate.Pronunciation {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	ar.pronMu.Lock()
	defer ar.pronMu.Unlock()
	if p, ok := ar.pronCache[ref]; ok {
		return p
	}
	entries, err := generate.ResolvePronunciationDict(ref, ar.root)
	if err != nil {
		ar.log.Step("AUDIO", "pronunciation dict ignored", "ref", ref, "err", err.Error())
		entries = nil
	} else {
		ar.log.Detail("AUDIO", "pronunciation dict loaded", "ref", ref, "entries", len(entries))
	}
	ar.pronCache[ref] = entries
	return entries
}

// ensureGen builds (once) the generator for a resolved profile rendering with the given
// pronunciation dict, running provider setup (the ElevenLabs sync uploads each dict as its own
// account dictionary, so per-language dicts under one profile never mix) and warning on failure.
func (ar *audioResolver) ensureGen(rs *resolvedSpeech, dictRef string) (generate.SpeechGenerator, error) {
	rs.mu.Lock()
	dg := rs.gens[dictRef]
	if dg == nil {
		dg = &dictGen{}
		rs.gens[dictRef] = dg
	}
	rs.mu.Unlock()
	dg.once.Do(func() {
		s, err := generate.PrepareSpeech(context.Background(), rs.settings, dictRef, ar.loadPron(dictRef), rs.cacheDir)
		if err != nil {
			ar.log.Step("AUDIO", "", "warn", "pronunciation dictionary sync failed: "+err.Error())
			s = rs.settings
		}
		dg.gen, dg.err = generate.NewSpeech(s)
		if dg.err != nil {
			ar.log.Step("AUDIO", rs.provider, "warn", "speech generator unavailable: "+dg.err.Error())
		}
	})
	return dg.gen, dg.err
}

func (ar *audioResolver) active() bool { return ar != nil }

// wantsAudio reports whether a post should get a generated reading: an explicit frontmatter
// `audio:` wins; otherwise the site default (speech configured + enabled).
func (ar *audioResolver) wantsAudio(audio *bool) bool {
	if !ar.active() {
		return false
	}
	if audio != nil {
		return *audio
	}
	return ar.defaultAudioOn
}

// uiLabels returns the localised player UI strings (figcaption, play/pause aria-labels) for a
// page language, falling back to the site default then English.
func (ar *audioResolver) uiLabels(lang string) (listen, play, pause string) {
	if strings.TrimSpace(lang) == "" {
		lang = ar.defaultLang
	}
	s := ar.i18n.For(lang)
	return s.Listen, s.Play, s.Pause
}

// urlFor builds the (page, absolute) URLs for an output path, routing to the object store
// when a route binds it, else rooting at base_path.
func (ar *audioResolver) urlFor(outPath string) (rel, abs string) {
	if u := ar.router.AssetURL(outPath); u != "" {
		return u, u
	}
	return ar.basePath + outPath, absURL(ar.baseURL, outPath)
}

// registerFile resolves a pre-recorded audio_file to its URLs and queues it for copy. An
// external (http/data) ref passes through unpublished. ok is false for a resolver that's
// off or an empty ref.
func (ar *audioResolver) registerFile(it included, ref string) (rel, abs, mime, outPath string, ok bool) {
	if !ar.active() || strings.TrimSpace(ref) == "" {
		return "", "", "", "", false
	}
	mime = audioMIMEByExt(ref)
	if !localRef(ref) {
		return ref, ref, mime, "", true // already-hosted recording
	}
	outPath = path.Clean(path.Join(it.slug, ref))
	if _, seen := ar.jobs[outPath]; !seen {
		ar.jobs[outPath] = &audioJob{
			kind: "file", outPath: outPath, mime: mime,
			src:     it.src,
			srcPath: path.Clean(path.Join(path.Dir(it.c.SourcePath), ref)),
		}
	}
	rel, abs = ar.urlFor(outPath)
	return rel, abs, mime, outPath, true
}

// registerTTS resolves a generated reading to its URLs and queues it, rendering with the post's
// speech profile (else the environment's, else the default block). ok is false when speech
// generation isn't configured or the selected profile failed to resolve.
func (ar *audioResolver) registerTTS(label, htmlBody, lang, postVoice, author, persona, speechProfile string) (rel, abs, mime, outPath string, ok bool) {
	if !ar.active() || !ar.configured {
		return "", "", "", "", false
	}
	rs := ar.resolved(speechProfile)
	if rs.resolveErr != nil {
		return "", "", "", "", false
	}
	if strings.TrimSpace(lang) == "" {
		lang = ar.defaultLang
	}
	// strip/cue code, math, tables, diagrams; spell inline-code symbols — in the post's language
	text := speechText(htmlBody, rs.settings.Transcript, ar.i18n.For(lang), ar.acronyms)
	text = generate.NormalizeSpeechPauses(text, rs.settings.Driver, rs.settings.Model)
	if strings.TrimSpace(text) == "" {
		return "", "", "", "", false
	}
	voice := rs.settings.Voice
	if v := strings.TrimSpace(ar.voiceFor(postVoice, author, persona)); v != "" {
		voice = v
	}
	// The dictionary follows the post's language (naked config ref = the site default language),
	// so an English dict never rewrites a Spanish reading.
	dictRef := rs.settings.PronunciationDict.For(lang, ar.defaultLang)
	pron := generate.FilterPronunciation(ar.loadPron(dictRef), text)
	// Publish and cache under the content identity (text + pronunciation) so the URL is stable
	// across provider/model/voice changes. Conflicting renderers use their own local names.
	content := generate.SpeechContentStem(label, text, pron)
	ext := "." + rs.settings.DeliveryFormat()
	outPath = genOutDir + "/" + content + ext
	mime = generate.SourceMIME(rs.settings.DeliveryFormat())
	if _, seen := ar.jobs[outPath]; !seen {
		legacy := filepath.Join(rs.cacheDir, generate.SpeechStem(rs.provider, rs.settings.Model, voice, label, text, pron))
		ar.jobs[outPath] = &audioJob{
			kind: "tts", outPath: outPath, mime: mime, rs: rs, dict: dictRef, label: label, validated: ar.validated,
			req:       generate.SpeechRequest{Text: text, Voice: voice, Model: rs.settings.Model, Pronunciation: pron},
			cache:     filepath.Join(rs.cacheDir, content+ext),
			legacy:    legacy + ".wav",
			legacyOgg: legacy + ".ogg",
			force:     ar.regenerate,
		}
		if ext == ".ogg" || ext == ".wav" {
			job := ar.jobs[outPath]
			sourcePath := func(source string) string {
				stem := generate.SpeechSourceStem(rs.provider, rs.settings.Model, voice, label, text, pron, source)
				return filepath.Join(rs.cacheDir, stem+".ogg")
			}
			job.nativeOgg, job.derivedOgg = sourcePath("ogg"), sourcePath("wav")
			if ext == ".ogg" && rs.settings.Source != "ogg" {
				// Explicit native profiles may use the very same voice. Their
				// originals must survive an unexpected reply to a PCM request.
				job.responseOgg = filepath.Join(rs.cacheDir, content+".response.ogg")
				job.voiceResponseOgg = sourcePath("opus-for-pcm")
			}
		}
		if plain := generate.NormalizeSpeechPauses(text, "", ""); plain != text {
			job := ar.jobs[outPath]
			job.priorText = make(map[string]string)
			priorCache := func(text string) string {
				name := filepath.Join(rs.cacheDir, generate.SpeechContentStem(label, text, pron)+ext)
				job.priorText[name] = text
				return name
			}
			for _, timing := range []speechTiming{previousProfileTiming(rs.settings.Transcript.Pauses), previousNarrationTiming} {
				prior := timedSpeechText(htmlBody, rs.settings.Transcript, ar.i18n.For(lang), ar.acronyms, timing)
				prior = generate.NormalizeSpeechPauses(prior, rs.settings.Driver, rs.settings.Model)
				if prior != plain && prior != text {
					job.priorTimingCaches = append(job.priorTimingCaches, priorCache(prior))
				}
			}
			job.untimedCache = priorCache(plain)
		}
	}
	rel, abs = ar.urlFor(outPath)
	return rel, abs, mime, outPath, true
}

// sidecarRenderMatches reports whether the clip's sidecar records the given renderer
// (provider/model/voice). A missing or unreadable sidecar matches (true) so clips without
// provenance — older builds, hand-placed files — are reused rather than churned.
func sidecarRenderMatches(cachePath, provider, model, voice string) bool {
	b, err := readRegularCacheFile(cachePath + ".json")
	if err != nil {
		return true
	}
	var sc struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Voice    string `json:"voice"`
	}
	if json.Unmarshal(b, &sc) != nil || sc.Provider == "" {
		return true // unreadable or pre-render-tracking sidecar → reuse, don't churn
	}
	return sc.Provider == provider && sc.Model == model && sc.Voice == voice
}

// size returns the published byte length for an output path (for feed enclosures), 0 if
// the clip wasn't produced.
func (ar *audioResolver) size(outPath string) int64 {
	if ar == nil {
		return 0
	}
	if j := ar.jobs[outPath]; j != nil {
		return j.size
	}
	return 0
}

// run produces and publishes every queued clip: recorded files are copied from their
// source; TTS clips are reused from cache or generated (when generateAI) into cache +
// sidecar. Work runs in a bounded pool; publishing (write) and logging replay serially.
func (ar *audioResolver) run(write func(string, []byte) error, now time.Time) error {
	if !ar.active() || len(ar.jobs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(ar.jobs))
	for k, j := range ar.jobs {
		if !j.attempted {
			keys = append(keys, k)
			j.attempted = true
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)

	// Sync provider-side state (the ElevenLabs IPA pronunciation dictionaries) for every
	// (speech profile, dict) pair in play even when its readings are all cached, so each
	// dictionary exists and refreshes on any --generate-ai build — not only when a reading is
	// (re)generated. Skipped for providers that send pronunciations inline (MiniMax), and a
	// no-op when nothing changed.
	if ar.generateAI {
		synced := map[*resolvedSpeech]map[string]bool{}
		for _, k := range keys {
			j := ar.jobs[k]
			if j.kind != "tts" || j.rs == nil || j.rs.resolveErr != nil || synced[j.rs][j.dict] {
				continue
			}
			if synced[j.rs] == nil {
				synced[j.rs] = map[string]bool{}
			}
			synced[j.rs][j.dict] = true
			if generate.NeedsDictSync(j.rs.settings, ar.loadPron(j.dict)) {
				_, _ = ar.ensureGen(j.rs, j.dict)
			}
		}
	}

	results := make([]audioOutcome, len(keys))
	limit := generate.DefaultConcurrency
	if ar.configured { // skip when only recorded files are queued (no TTS provider to resolve)
		if rs := ar.resolved(""); rs.resolveErr == nil && rs.settings.Concurrency > 0 {
			limit = rs.settings.Concurrency
		}
	}
	sem := make(chan struct{}, max(1, limit))
	var wg sync.WaitGroup
	for i, k := range keys {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, j *audioJob) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = ar.produce(j, now)
		}(i, ar.jobs[k])
	}
	wg.Wait()
	for i, k := range keys {
		r := results[i]
		if r.fatal != nil {
			return r.fatal
		}
		if r.detail {
			ar.log.Detail("AUDIO", ar.jobs[k].kind, r.logArgs...)
		} else {
			ar.log.Step("AUDIO", ar.jobs[k].kind, r.logArgs...)
		}
		if r.bytes != nil {
			output := k
			if published := ar.jobs[k].publishedPath; published != "" {
				output = published
			}
			if job := ar.jobs[k]; job.kind == "file" {
				if err := checkAudioSidecarCopy(job.src, job.srcPath); err != nil {
					return err
				}
			}
			// Only these fields are public. Cache and author metadata may include
			// private provider details, voice identifiers or arbitrary extra fields.
			sidecar, err := json.Marshal(struct {
				SHA256 string    `json:"sha256"`
				Peaks  []float64 `json:"peaks,omitempty"`
			}{SHA256: audioDigest(r.bytes), Peaks: ar.jobs[k].peaks})
			if err != nil {
				return err
			}
			if err := write(output, r.bytes); err != nil {
				return err
			}
			if err := write(output+".json", sidecar); err != nil {
				return err
			}
		}
	}
	return nil
}

// filePeaks resolves waveform peaks for a recorded file without any decoder dependency: an
// author-committed <file>.json sidecar wins, else a WAV is read directly; anything else
// returns nil so the player uses its live visualiser.
func (ar *audioResolver) filePeaks(src core.Source, srcPath string, audio []byte) []float64 {
	if rc, err := src.Open(context.Background(), srcPath+".json"); err == nil {
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		if pk := matchingPeaks(data, audio); pk != nil {
			return pk
		}
	}
	if strings.HasSuffix(strings.ToLower(srcPath), ".wav") {
		if pk, ok := peaksFromWAV(audio); ok {
			return pk
		}
	}
	return nil
}

// An author can replace the recording without replacing its waveform.
// Older and hand-written sidecars may have just the peaks.
func matchingPeaks(meta, audio []byte) []float64 {
	var m struct{ SHA256 string }
	if json.Unmarshal(meta, &m) != nil || (m.SHA256 != "" && m.SHA256 != audioDigest(audio)) {
		return nil
	}
	return parsePeaks(meta)
}

// parsePeaks reads a {"peaks":[…]} sidecar (author-provided or our cache metadata).
func parsePeaks(data []byte) []float64 {
	var s struct {
		Peaks []*float64 `json:"peaks"`
	}
	if json.Unmarshal(data, &s) != nil || len(s.Peaks) == 0 {
		return nil
	}
	// JSON null would silently decode as zero in a []float64.
	peaks := make([]float64, len(s.Peaks))
	for i, v := range s.Peaks {
		if v == nil || *v < 0 || *v > 1 {
			return nil
		}
		peaks[i] = *v
	}
	return peaks
}

// audioOutcome is one job's result from the parallel phase, replayed serially for
// deterministic publishing + logging.
type audioOutcome struct {
	bytes   []byte
	logArgs []any
	detail  bool
	fatal   error
}

func (ar *audioResolver) produce(j *audioJob, now time.Time) (out audioOutcome) {
	j.selectedCache, j.publishedPath = "", ""
	switch j.kind {
	case "file":
		rc, err := j.src.Open(context.Background(), j.srcPath)
		if err != nil {
			out.logArgs = []any{"warn", "missing recording: " + j.srcPath}
			return out
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			out.fatal = err
			return out
		}
		j.size = int64(len(b))
		j.peaks = ar.filePeaks(j.src, j.srcPath, b) // free: author sidecar or WAV; else live fallback
		out.bytes, out.detail, out.logArgs = b, true, []any{"file", j.outPath, "bytes", len(b)}
		return out
	default: // tts
		if ar.inspectAudio {
			// Doctor needs the stem of the actual input, including legacy names.
			// Select it in build order without adopting files or backfilling peaks.
			hit, _ := j.cachedFallback()
			return hit
		}
		rs := j.rs
		if !j.force {
			if hit, ok := j.cachedReading(now); ok {
				return hit
			}
		}
		if !ar.generateAI {
			if previous, ok := j.cachedFallback(); ok {
				return previous
			}
			out.logArgs = []any{"skip", path.Base(j.outPath), "hint", "build --generate-ai to create it"}
			return out
		}
		gen, err := ar.ensureGen(rs, j.dict)
		if err != nil {
			if previous, ok := j.cachedFallback(); ok {
				return previous
			}
			out.logArgs = []any{"skip", path.Base(j.outPath)}
			return out
		}
		// Reject known ownership conflicts before spending speech quota. The
		// provider may deliver another format, so recheck the actual result too.
		if _, _, err := j.generatedPaths(rs.settings.Source); err != nil {
			return audioOutcome{fatal: err}
		}
		res, err := gen.Generate(context.Background(), j.req)
		var audio []byte
		var peaks []float64
		if err == nil {
			audio, peaks, err = prepareSpeech(rs.settings, res)
		}
		if err != nil {
			if previous, ok := j.cachedFallback(); ok {
				previous.logArgs = append(previous.logArgs, "reason", err.Error())
				return previous
			}
			out.logArgs = []any{"warn", fmt.Sprintf("generate %q failed: %v", path.Base(j.outPath), err)}
			return out
		}
		if err := os.MkdirAll(rs.cacheDir, 0o755); err != nil {
			return audioOutcome{fatal: err}
		}
		if err := j.saveGenerated(res, audio, peaks, now); err != nil {
			return audioOutcome{fatal: err}
		}
		j.size, j.peaks = int64(len(audio)), peaks
		return audioOutcome{bytes: audio, logArgs: []any{"generated", path.Base(j.outPath), "voice", j.req.Voice, "bytes", len(audio)}}
	}
}

// Use the same order for builds, provider fallback, scheduling and pruning.
// A native and a derived Ogg can share the renderer but require distinct files.
func (j *audioJob) currentCandidates() []string {
	s := j.rs.settings
	var fallback []string
	// Flexible Ogg delivery can use either source. Strict passthrough
	// must never pick up a converted recording.
	if s.Output == "ogg" {
		if s.Source == "ogg" {
			fallback = j.sourcePaths("wav")
		} else {
			fallback = j.sourcePaths("ogg")
		}
	}
	paths := slices.Concat(j.sourcePaths(s.Source), j.sharedCandidates(), fallback)
	if j.responseOgg == "" || s.Output != "ogg" || s.Source == "ogg" {
		return paths
	}
	name, m := j.providerResponse()
	if m.Source != "ogg" || m.derived() || m.ResponseGeneration == 0 {
		return paths
	}
	if m.sameRenderer(j.renderer()) {
		if m.ResponseGeneration > j.losslessGeneration() {
			return append([]string{name}, paths...)
		}
	} else if j.rs.reuseContent {
		// When borrowing a voice, prefer its latest reply at the point
		// where we would otherwise reuse its older WAV or conversion.
		for i, candidate := range paths {
			old, ok := readAudioMetadata(candidate)
			if ok && old.sameRenderer(m) && (old.derived() || filepath.Ext(candidate) == ".wav") {
				if m.ResponseGeneration > old.ResponseGeneration {
					return slices.Insert(paths, i, name)
				}
				break
			}
		}
	} else {
		return paths
	}
	// A previous response can still cover a missing or damaged conversion.
	return append(paths, name)
}

func (j *audioJob) sharedCandidates() []string {
	s := j.rs.settings
	alt := j.rendererOutput()
	m, _ := readAudioMetadata(j.cache)
	other, _ := readAudioMetadata(alt)
	wantNative := s.Source == "ogg"
	betterSource := (other.Source == "ogg") == wantNative && (m.Source == "ogg") != wantNative
	// An intentional refresh must win over a different voice that the
	// content policy merely permits as a fallback.
	owner := j.renderer()
	preferAlt := other.sameRenderer(owner) && (!m.sameRenderer(owner) || betterSource)
	if s.Output != "ogg" {
		if preferAlt {
			return []string{alt, j.cache}
		}
		return []string{j.cache, alt}
	}
	if preferAlt {
		return []string{alt, j.legacy, j.cache, wavPath(j.cache)}
	}
	if j.matchesCache(j.cache) {
		if m.LegacyMaster {
			return []string{j.cache, j.masterFor(j.cache, m), alt, wavPath(j.cache), j.legacy}
		}
		if m.derived() {
			return []string{j.cache, wavPath(j.cache), alt, j.legacy}
		}
	}
	return []string{j.cache, alt, wavPath(j.cache), j.legacy}
}

// The public name can differ from the selected cache key. Keep both the
// real input and any separate master recorded by the original renderer.
func (j *audioJob) referencedAudioStems() []string {
	var stems []string
	if j.selectedCache != "" && j.selectedCache != j.cache {
		stems = append(stems, strings.TrimSuffix(filepath.Base(j.selectedCache), filepath.Ext(j.selectedCache)))
	}
	for _, name := range []string{j.cache, j.selectedCache} {
		if m, ok := readAudioMetadata(name); ok && m.LegacyMaster {
			if master := j.masterFor(name, m); master != "" {
				stems = append(stems, strings.TrimSuffix(filepath.Base(master), ".wav"))
			}
		}
	}
	return stems
}

// Strict native Opus delivery must not reuse locally encoded Ogg files.
// Both have the same URL, so only the cache metadata can distinguish them.
func (j *audioJob) matchesCache(candidate string) bool {
	// Only genuinely missing metadata qualifies for legacy reuse. A link or
	// device cannot safely establish the voice or native format of the file.
	if info, err := os.Lstat(candidate + ".json"); err == nil {
		if !info.Mode().IsRegular() {
			return false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	if j.rs.settings.Source == "ogg" && j.rs.settings.Output == "source" {
		sc, ok := readAudioMetadata(candidate)
		if !ok || sc.Source != "ogg" || sc.derived() {
			return false
		}
	}
	return j.rs.reuseContent || sidecarRenderMatches(candidate, j.rs.provider, j.req.Model, j.req.Voice)
}

func (j *audioJob) reusableAudio(candidate string) ([]byte, bool) {
	if candidate == "" {
		return nil, false
	}
	b, err := readRegularCacheFile(candidate)
	if err != nil || len(b) == 0 || !j.matchesCache(candidate) {
		return nil, false
	}
	format := strings.TrimPrefix(filepath.Ext(candidate), ".")
	// Playback still checks renderer and master freshness. Only skip the
	// potentially expensive decoder for exactly the bytes tested in planning.
	if digest := j.validated[candidate]; format == "wav" || digest == "" || digest != audioDigest(b) {
		if generate.ValidateSpeechAudio(format, b) != nil {
			return nil, false
		}
		if format == "wav" && j.rs.settings.DeliveryFormat() == "ogg" {
			pcm, _, channels, _ := wav.PCM16(b)
			if channels > 1 {
				if _, err := wavSamples(pcm, channels); err != nil {
					return nil, false
				}
			}
		}
	}
	if format != "wav" {
		if !j.currentOutput(candidate, b) {
			return nil, false
		}
	} else if j.rs.settings.DeliveryFormat() != "ogg" {
		// Earlier builds cached unseekable WAV headers. Fix the published
		// copy in memory so a read-only cache works too.
		b, err = wav.FinalizePCM16(b)
		return b, err == nil
	}
	return b, true
}

func (j *audioJob) cachedPeaks(candidate string, b []byte, backfill time.Time) []float64 {
	meta, _ := readRegularCacheFile(candidate + ".json")
	if peaks := matchingPeaks(meta, b); len(peaks) > 0 {
		return peaks
	}
	var peaks []float64
	switch filepath.Ext(candidate) {
	case ".wav":
		peaks, _ = peaksFromWAV(b)
	case ".ogg":
		peaks, _ = peaksFromOgg(b)
	}
	if candidate == j.cache && !backfill.IsZero() && len(peaks) > 0 {
		if next, err := j.adoptionMetadata(candidate, b, peaks); err == nil {
			j.backfillPeaks(meta, next)
		}
	}
	return peaks
}

func (j *audioJob) cachedReading(now time.Time) (audioOutcome, bool) {
	for _, candidate := range j.currentCandidates() {
		b, ok := j.reusableAudio(candidate)
		if !ok {
			continue
		}
		// Only legacy recordings need adoption. A source-specific file is
		// already in its final location, even when the shared path is free.
		if filepath.Ext(candidate) == filepath.Ext(j.cache) && candidate != j.rendererOutput() {
			j.selectedCache = candidate
			j.size = int64(len(b))
			j.peaks = j.cachedPeaks(candidate, b, now)
			return audioOutcome{bytes: b, detail: true, logArgs: []any{"cached", path.Base(j.outPath), "bytes", len(b)}}, true
		}
		var peaks []float64
		var master []byte
		if filepath.Ext(candidate) != filepath.Ext(j.cache) {
			master = b
			var err error
			b, peaks, err = prepareSpeech(j.rs.settings, generate.SpeechResult{Source: "wav", Bytes: b})
			if err != nil {
				continue
			}
		} else {
			peaks = j.cachedPeaks(candidate, b, time.Time{})
		}
		j.selectedCache = candidate
		j.size, j.peaks = int64(len(b)), peaks
		// Profiles can share the same content path. Publish from memory if
		// another renderer owns the destination or the cache is read-only.
		meta, err := j.adoptionMetadata(candidate, b, peaks)
		if err == nil && master != nil {
			meta, err = derivedAudioMetadata(meta, master, b, peaks)
		}
		dst := j.cache
		if j.derivedOgg != "" && candidate == wavPath(j.derivedOgg) {
			dst = j.derivedOgg
		} else if candidate == j.legacy && master != nil && j.legacyOgg != "" && !availableAudioPath(j.cache, j.renderer()) {
			dst = j.legacyOgg
		}
		if err == nil && dst == j.cache && filepath.Ext(j.cache) == ".ogg" && candidate != wavPath(j.cache) {
			if source, _ := readAudioMetadata(candidate); source.Source != "ogg" {
				meta, err = markLegacyMaster(meta)
			}
		}
		if err == nil {
			existing, ok := readAudioMetadata(dst)
			if master != nil && ok && existing.derived() && existing.Source != "ogg" && j.matchesCache(dst) {
				err = j.replaceAudioCache(audioCachePair{dst, b, meta})
			} else {
				err = writeNewCachePair(dst, b, meta)
			}
		}
		if err != nil {
			return audioOutcome{bytes: b, detail: errors.Is(err, os.ErrExist), logArgs: []any{"uncached", path.Base(j.outPath), "reason", err.Error()}}, true
		}
		return audioOutcome{bytes: b, detail: true, logArgs: []any{"adopted", path.Base(j.outPath), "bytes", len(b)}}, true
	}
	return audioOutcome{}, false
}

// A content-only cache hit can have a different voice. Preserve the original
// renderer and any extra metadata when changing the clip's name or format.
func (j *audioJob) adoptionMetadata(candidate string, audio []byte, peaks []float64) ([]byte, error) {
	data, err := readRegularCacheFile(candidate + ".json")
	var sc map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &sc) != nil || sc == nil {
		// A content key and waveform do not prove the current renderer
		// generated a hand-placed WAV. Cleanup depends on this distinction.
		sc = make(map[string]json.RawMessage)
	}
	if candidate == j.rendererOutput() || candidate == j.legacy {
		// The legacy filename includes all three renderer fields. Recover
		// that identity before switching to a renderer-independent name.
		var provider string
		if json.Unmarshal(sc["provider"], &provider) != nil || provider == "" {
			sc["provider"], _ = json.Marshal(j.rs.provider)
			sc["model"], _ = json.Marshal(j.req.Model)
			sc["voice"], _ = json.Marshal(j.req.Voice)
		}
	}
	sc["sha256"], _ = json.Marshal(audioDigest(audio))
	delete(sc, "peaks")
	if len(peaks) > 0 {
		sc["peaks"], err = json.Marshal(peaks)
		if err != nil {
			return nil, err
		}
	}
	return marshalAudioMetadata(sc)
}

// A fallback can use a renderer-specific input, but must keep the public
// URL of the transcript it belongs to.
type audioFallback struct {
	file, output string
}

func (j *audioJob) fallbackCandidates() []audioFallback {
	var candidates []audioFallback
	for _, input := range j.currentCandidates() {
		candidates = append(candidates, audioFallback{input, j.outPath})
	}
	var masters []audioFallback
	for _, name := range append(j.priorTimingCaches, j.untimedCache) {
		if name == "" {
			continue
		}
		out := path.Join(path.Dir(j.outPath), filepath.Base(name))
		candidates = append(candidates, audioFallback{name, out})
		if j.rs.settings.Output == "ogg" {
			m, _ := readAudioMetadata(name)
			masters = append(masters, audioFallback{j.masterFor(name, m), out})
		}
	}
	return append(candidates, masters...)
}

// Keep the previous URL when falling back so the next build can retry.
func (j *audioJob) cachedFallback() (audioOutcome, bool) {
	for _, fallback := range j.fallbackCandidates() {
		candidate := fallback.file
		b, ok := j.reusableAudio(candidate)
		if !ok {
			continue
		}
		if filepath.Ext(candidate) == ".wav" && j.rs.settings.DeliveryFormat() == "ogg" {
			// A fallback must never expose a private master, even when the
			// provider failed or the previous transcript used different pauses.
			var err error
			b, j.peaks, err = prepareSpeech(j.rs.settings, generate.SpeechResult{Source: "wav", Bytes: b})
			if err != nil {
				continue
			}
		} else {
			j.peaks = j.cachedPeaks(candidate, b, time.Time{})
		}
		j.selectedCache = candidate
		j.size = int64(len(b))
		j.publishedPath = fallback.output
		return audioOutcome{bytes: b, logArgs: []any{"cached fallback", filepath.Base(candidate), "pending", path.Base(j.outPath)}}, true
	}
	return audioOutcome{}, false
}

// audioSidecar records cache metadata next to a generated clip: provenance, the renderer
// identity (provider/model/voice) that reuse:exact compares against, and the precomputed waveform
// peaks (when available). The public player gets a separate checksum and optional peaks.
func audioSidecar(provider, source string, req generate.SpeechRequest, audio []byte, peaks []float64, now time.Time) ([]byte, error) {
	sc := map[string]any{
		"sha256":     audioDigest(audio),
		"text_chars": len(req.Text),
		"provider":   provider,
		"source":     source,
		"voice":      req.Voice,
		"model":      req.Model,
		"generated":  now.Format(time.RFC3339),
	}
	if len(peaks) > 0 {
		sc["peaks"] = peaks
	}
	b, err := json.MarshalIndent(sc, "", "  ")
	return append(b, '\n'), err
}

// audioMIMEByExt guesses an audio MIME from a filename extension (for recorded files).
func audioMIMEByExt(ref string) string {
	switch strings.ToLower(path.Ext(ref)) {
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".aac":
		return "audio/aac"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	default:
		return "audio/mpeg"
	}
}
