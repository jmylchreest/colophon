# Ogg Opus output for generated readings — design

Target: colophon's `generation.speech` pipeline (provider PCM → delivery file → player)
delivering Ogg Opus instead of WAV, with the original WAV never stored.

Decisions (from the spike): use **pion/opus v0.2.0** (pure Go, maintained; CELT+SILK)
at 48 kHz mono, audio mode, 96 kbps, complexity 10, 20 ms frames; resample 16 kHz (provider
native rate) → 48 kHz with the proven ×3 polyphase interpolator. Verified against ffmpeg
libopus on the same fixture: 47.0 dB PSNR vs 50.0 dB reference — reliable and
high-quality (not distorted, unlike the CELT-only pion spike).

## Config surface

- `generation.speech.output` — new field on the speech block, `yaml: "output,omitempty"`.
  Values: `wav` (default, back-compat) | `ogg` (Ogg Opus). Per-profile override via
  `speech_profile` + the same merge logic. Same treatment as provider/model/voice.
- `core.SpeechGen` (internal/core/generation.go): add `Output string` with yaml.
- `mergeSpeechGen`: `out.Output = pick(ov.Output, base.Output)`.
- `generate.SpeechSettings` (internal/generate/speech.go): `Output string`.
- `ResolveSpeech`: default to `wav`; validate `wav` | `ogg` with a clear error.
- `SpeechSettings` used by audioResolver carries the format; `audio_encode.go` becomes a
  per-profile selector.

## Encode path

- `internal/build/opus.go` (new): resample ×3 (16 kHz→48 kHz, polyphase windowed-sinc,
  from `spike/pure-go-audio-codecs`) + `pion/opus` CELT/SILK (audio mode, 96 kbps) +
  Ogg mux (BOS/OpusHead, OpusTags, audio pages; reuse the proven mux code).
  ~3/4 the size of the 16 kHz WAV it replaces.
- `internal/build/audio_encode.go`: replace the fixed `ttsOutputExt`/`ttsOutputMIME` with
  `ttsOutputExt(settings)` / `ttsOutputMIME(settings)` and `encodeOpus(settings, samples, rate)`.
  `encodeWAV` stays for recorded files and the wav default.
- `internal/generate/speech.go`: `SpeechResult` unchanged (raw mono PCM + sample rate) —
  the provider returns PCM and the caller encodes; no WAV container needed.

## Caching / publish (avoid storing the original WAV)

- Generated cache path: `<content>.ogg` in the profile's `output_dir` (was `.wav`).
- Output path: `<content>.ogg` (was `.wav`). Same for legacy / priorTimingCaches / untimedCache.
- Sidecar peaks (`<clip>.json`) unchanged — derived from the sample-stream, not the file.
- `produce()` (tts): samples → peaks (for the sidecar) → encodeOpus → write `.ogg` + sidecar.
- Legacy adopt (pre-content-naming .wav cache): re-encode the WAV into Ogg and delete/
  ignore the WAV — same content, never a stored WAV for generated clips.
- Backfill (cached .ogg with missing peaks): derive peaks from the Ogg via the pion
  decoder (it's pure Go — no ffmpeg dependency), or fall back to the in-browser
  visualiser; do not parse anything from the WAV since it isn't stored.
- `peaksFromWAV` stays for recorded .wav attachments (author-committed), unchanged.
- Peaks stored sidecar JSON is published beside the audio — the player fetches it,
  unchanged.
- Player markup (`assets/player.js`, mdrender, feeds): unchanged — browser plays Ogg Opus
  natively; `audioMIMEByExt` maps `.ogg`→`audio/ogg` (already registered).

## What changes in tests

- `audio_waveform_test.go`: WAV-expectation tests become "wav" default; add an Ogg case
  (assert `OggS` header, `.ogg` cache paths).
- `audio_reuse_test.go`: .wav cache paths become .ogg; legacy-adopt test asserts re-encode.
- `audio_profile_test.go` / `speech.go` / `generation.go`: output field plumbing tests.

## What does NOT change

- Player, peak sidecar, enclosure MIME, cache policy, pronunciation/pause logic,
  `audio_file` recorded-file path, `.wav` sidecar path for recordings.
- TTS providers (MiniMax/ElevenLabs/Piper/command). Piper/command write transient
  temp WAV; we read it once and never keep it. ElevenLabs/MiniMax return raw PCM.
