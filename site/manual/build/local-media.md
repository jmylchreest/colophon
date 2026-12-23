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

Look for an Ogg Opus file in `content/assets/generated/`. Colophon encodes the
narration in memory — Piper still writes a temporary WAV, but that file is deleted right
after the tool returns and is never kept. Ogg Opus plays natively in browsers.

Two knobs control the pipeline:

- `source` — what the provider is asked to **emit**: `wav` (default), `raw`, or `mp3`.
- `output` — what Colophon **delivers**: `ogg` (default) or `wav`.

For a wav/raw source, the provider's PCM is parsed and transcoded to `output` (`ogg` default,
`wav` to deliver WAV unchanged). A `wav` source with `output: wav` or `output: source` delivers
the provider's WAV as-is — nothing is transcoded, no re-wrap, no peaks beyond the original file.
For `mp3` (or any other source we cannot parse), the bytes are passed through as-is with a warning.
To deliver the original WAV instead of Ogg Opus, set `output: wav` on the speech block:

```yaml
generation:
  speech:
    provider: piper
    model: /usr/share/piper-voices/en/en_GB/alan/medium/en_GB-alan-medium.onnx
    output: wav
```

Run the command again with `-v` to see cache hits. Commit the generated files and
their JSON sidecars so an ordinary build can reuse them without installing Piper.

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
  `COLOPHON_VOICE`. Write a complete mono 16-bit PCM WAV to standard output. The
  WAV is parsed in memory and encoded as Ogg Opus (unless `output: wav` is set).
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
