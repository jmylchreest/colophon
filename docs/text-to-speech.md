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

## Choose a recording format

By default, Colophon encodes new readings as Ogg Opus. To keep publishing WAV files at their existing URLs, set `output: wav` under `generation.speech`. The same options work on named speech profiles. A recording attached with `audio_file` keeps its original format.

`source` selects the provider format. `output` controls the file published on the site and in feeds.

| Source | Output | What Colophon publishes |
| --- | --- | --- |
| `wav` (default) or `raw` | `ogg` (default) | A single Ogg Opus recording encoded from PCM. |
| `wav` or `raw` | `wav` | The original WAV, or a WAV container around raw PCM. |
| `wav` | `source` | WAV. Hosted drivers request PCM and Colophon adds the WAV header when needed. |
| `ogg` | `ogg` (default) | The provider's Ogg Opus bytes when available. For long hosted readings Colophon requests PCM, joins the chunks with their pauses and encodes one file. |
| `ogg` or `mp3` | `source` | The original Ogg Opus or MP3 bytes. This is the default for MP3. |

For example, request native Opus from ElevenLabs and allow Colophon to join long readings.

```yaml
generation:
  speech:
    provider: elevenlabs
    source: ogg
    output: ogg
```

MiniMax and ElevenLabs also support MP3. Compressed audio with `output: source` requires a single response. If the text needs several requests, Colophon skips synthesis and warns before spending speech quota. For long articles, use `source: wav` with `output: ogg` or leave both settings unset. Colophon rejects incompatible conversions, such as MP3 to WAV, and raw PCM without a playback container. An unexpected complete Ogg Opus response is usable for Ogg delivery. Other codecs in Ogg containers, such as Vorbis, are unsupported for generation.

Colophon checks the response before caching it. For Ogg Opus, it checks page order and decodes the recording to catch missing or damaged audio. For streamed WAV recordings, it fills in the final lengths if the provider left placeholders. Colophon also checks for audio frames after MP3 metadata and rejects incompatible PCM rates and channel counts when joining chunks.

If a provider request fails, Colophon can use a compatible cached reading, including one from an older cache layout. If none is available, the page is built without a player. Waveform peaks come from decoded audio when available. The player can draw a waveform in the browser for MP3.

## Reuse existing WAV readings

Ordinary builds can encode matching cached WAV readings as Ogg Opus without calling a provider. They leave the original WAV in the cache. If the cache is read-only or another voice already occupies the Ogg path, Colophon publishes the conversion from memory. Keep the generated clips and their JSON sidecars together.

To convert an existing cache in place, preview the operation **before** the first Ogg build.

```sh
colophon migrate-audio --dry-run
colophon migrate-audio
```

The command checks generated filenames and matching speech metadata, then writes the Ogg file and sidecar under the same stem. It removes the original pair after verifying conversion unless a WAV profile shares the directory.

Colophon keeps recordings used by `audio_file`, downloads and inline audio embeds, including those on drafts and scheduled posts. The `doctor --prune` command also checks the speech profiles selected by other environments.

Migration skips files without matching provenance, unsupported WAVs and existing destinations. If mixing the two channels of a stereo recording would cancel the audio, migration keeps the WAV. Use `output: wav` to preserve stereo playback. Keep a backup if you may need the lossless originals.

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
complete recording to stdout. The model, voice and requested container arrive in
`COLOPHON_MODEL`, `COLOPHON_VOICE` and `COLOPHON_SOURCE`. Return a 16-bit PCM
WAV by default, or Ogg Opus or MP3 when requested. Local tools supply WAV for
`source: raw` too, so Colophon can read the sample rate before extracting mono PCM.
Piper always supplies WAV.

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
