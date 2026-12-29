---
type: documentation
title: "Generate speech and images locally"
description: "Read a post with Piper or connect a speech or image generator through standard input."
docs:
  order: 20
---

## Read a post with Piper

Install Piper and download a voice. Keep its `.onnx.json` configuration beside
the `.onnx` file. In `colophon.yaml`, set the model path to your voice file.

```yaml
generation:
  speech:
    provider: piper
    model: /usr/share/piper-voices/en/en_GB/alan/medium/en_GB-alan-medium.onnx
```

Colophon looks for `piper-tts` and then `piper` on your PATH. It sends each
reading as a single line of UTF-8 text on standard input (stdin). Piper writes
a temporary WAV file. For a multi-speaker model, set `voice` to a quoted
numeric speaker ID. Check any `audio_voice` or author overrides too.

Speech is on by default for posts when configured. Set `audio: false` on any
post you want to skip. Run the following command from the site directory.

```sh
colophon build --generate-ai
```

By default, Colophon publishes an Ogg Opus recording and a JSON file with
the recording's checksum and optional waveform peaks. It removes Piper's
temporary file and keeps a lossless WAV master in the local cache at
`content/assets/generated/`. Set `output: wav` only if you want to publish
the WAV. If a parent profile requests compressed audio, set `source: wav`
on the Piper profile.

Run the command again with `-v` to see cache hits. Keep the recordings and
their local JSON files together in a private cache or private CI storage.
The local files include the model path and voice settings. Exclude them
from public repositories. Restore the cache before building without Piper.

If a parent speech profile sets a hosted voice, override it with `voice: "0"`
to select the first Piper speaker.

## Connect another generator

Choose either or both blocks below. Install the corresponding executable on
your PATH. Each process receives one UTF-8 request on stdin, followed by a
newline and end of file. It inherits the build environment, so use trusted
programs and sites. Treat all inputs as data.

```yaml
generation:
  speech:
    provider: command
    model: espeak
    voice: en-gb
  image:
    provider: command
    model: my-local-checkpoint
```

- `colophon-speech` receives the narration on stdin and the resolved voice in
  `COLOPHON_VOICE`. Write a complete 16-bit PCM WAV to standard output by
  default. If the tool already emits Ogg Opus or MP3, select `source: ogg`
  or `source: mp3` and `output: source` to publish the bytes unchanged.
  The command receives the requested container in `COLOPHON_SOURCE`.
- `colophon-image` receives the prompt on stdin followed by a blank line and
  the house style if set. Read merged parameters from `COLOPHON_PARAMS` as JSON.
  Write one PNG or JPEG to standard output. Try a Markdown image such as
  `![Red kite](<gen:a red kite in flight?aspect=16:9>)`.

Both programs receive the required model name in `COLOPHON_MODEL`. Write logs
to standard error and exit with a nonzero status on failure. Local speech
supports dictionary respellings with `say` and ignores IPA and timed pauses.

If you replace a model or script without changing the configured name,
run `colophon build --generate-ai --regenerate` to refresh all generated media.
Use `--regenerate-audio` instead of `--regenerate` to refresh only readings.
