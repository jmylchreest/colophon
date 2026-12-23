---
group: sidebar
position: 205
theme:
  hints:
    label: Text-to-speech
    section: Writing and editing
---

# Text-to-speech and audio players

Give readers a way to listen to an article. Colophon can synthesise the reading during a build or publish an existing recording. Press and Little Internet include a player with a waveform and native audio controls when JavaScript is off.

> [!assistant] AI assistant tip
> “Set audio to true in the frontmatter of my latest draft. Keep it as a draft and show me the change without generating audio.”
>
> [Use the colophon-edit skill](skills.md#install-the-skills)

## Generate a reading

Add a speech provider under the top-level `generation` key in `colophon.yaml`. The table shows what Colophon uses when you leave out the model or voice. Local tools run on the machine building your site.

<!-- generated:speech -->

This example uses MiniMax. Set `MINIMAX_API_KEY` in your environment and keep it out of Git.

```yaml
generation:
  speech:
    provider: minimax
    model: speech-2.6-hd
    voice: English_Graceful_Lady
```

With speech configured, posts can inherit automatic narration. Set `audio: false` on entries you want to exclude. Try one post in a small test project first. Providers may charge for each new recording.

```markdown
---
title: First leaves
date: 2026-12-12
audio: true
---

Six days of staring at dirt. This morning I counted three green commas on the kitchen windowsill. The basil is up.
```

Run `colophon build --generate-ai`, then `colophon serve`. Open the post and press Play. Review the audio before publishing. Keep the generated files with your site so ordinary builds can reuse them.

Generated readings are delivered as Ogg Opus, encoded in memory during the build — the raw provider PCM never lands on disk. Ogg Opus plays natively in browsers and is about half the size of a WAV for the same content.

Two knobs are distinct and deliberately named:

- `source` — what the provider is asked to **emit**: `wav` (default; PCM/WAV the pipeline parses), `raw`, or `mp3`.
- `output` — what Colophon **delivers**: `ogg` (default, Ogg Opus) or `wav`.

For `source: wav` (or `raw`), the provider's PCM is parsed and transcoded to `output`. For `source: mp3` (or any other source we cannot parse), the bytes are passed through as-is — published and cached untouched — with a warning, and no precomputed peaks are written (the player falls back to its in-browser visualiser). A `source: wav` + `output: wav` (or `output: source`) combination delivers the provider's WAV unchanged — no transcode, no re-wrap. To deliver the original WAV instead of Ogg Opus, set `output: wav`:

```yaml
generation:
  speech:
    provider: minimax
    source: wav
    output: wav
```

The clip (and its `.json` sidecar) is the only generated file you keep in `content/assets/generated/`.

**Legacy WAV caches.** Pre-content-naming builds cached readings as WAV. To re-encode those into Ogg Opus in place, run `colophon migrate-audio` (`--dry-run` to preview): each legacy `.wav` is re-encoded to `.ogg` (same stem, peaks re-derived, sidecar preserved), the WAV is deleted, and the build adopts the already-converted Ogg without re-rendering. The command is idempotent — Ogg files are never re-converted.

## Run Piper locally

Install `piper-tts` or `piper` on your PATH. Download a voice and keep its
`.onnx.json` file next to the model. Replace the hosted speech block with the
following settings and adjust the path to your model.

```yaml
generation:
  speech:
    provider: piper
    model: /usr/share/piper-voices/en/en_GB/alan/medium/en_GB-alan-medium.onnx
```

Run `colophon build --generate-ai`. Colophon sends the narration to Piper on
stdin and reads the WAV file it produces. No API key or FFmpeg installation is
required. For multi-speaker models use a numeric speaker ID such as `voice: "0"`.
Check for inherited voice IDs when switching from a hosted provider.

The [Features example](https://colophon.blog/features/#listen) uses the Piper provider with the Cori voice. We converted the generated WAV to MP3 for the website and attached it with `audio_file`.

## Use another local speech tool

Set `provider: command` and specify a `model`. Install an executable named
`colophon-speech` on your PATH. It reads narration from stdin and writes a
mono 16-bit PCM WAV to stdout. The model and voice arrive in `COLOPHON_MODEL`
and `COLOPHON_VOICE`.

For example, this wrapper uses eSpeak for speech and FFmpeg to resample the
audio to 24 kHz. Set `model: espeak` and `voice: en-gb` for this example.

```bash
#!/usr/bin/env bash
set -euo pipefail
espeak --stdin --stdout -v "$COLOPHON_VOICE" |
  ffmpeg -loglevel error -i pipe:0 -ac 1 -ar 24000 -c:a pcm_s16le -f wav pipe:1
```

See [local generation](image-generation.md#local-generation) for caching,
pronunciation and image wrappers.

## Choose the speaking voice

Colophon takes the first available voice in this order.

1. `audio_voice` in the post frontmatter
2. `voice` in the author profile
3. `voice` in the persona profile
4. The configured speech default

To give each persona its own narrator, set `voice` in its profile and leave the post and author overrides unset. See [authors and personas](personas.md#byline-writing-style-and-narration) for a complete example.

If your provider supports voice cloning, you can clone your own voice there and paste the resulting voice ID into `personas/journal.yaml`. Colophon sends the ID to the provider when generating the reading. Only use someone else’s voice with their explicit permission.

## Attach your own recording

To use a recording you already have, save an MP3 as `content/assets/first-leaves.mp3` in a starter project and add this field to the post.

```yaml
audio_file: assets/first-leaves.mp3
```

An attached file takes precedence over generated speech. You can supply a waveform in `first-leaves.mp3.json` alongside the recording. Keep the transcript on the page. Audio readings also appear as enclosures in enabled post feeds.

See the [audio reference](image-generation.md#audio-readings-podcasts) for pronunciation, pauses, caching and waveform details.
