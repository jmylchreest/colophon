---
group: sidebar
position: 204
theme:
  hints:
    label: AI images
    section: Writing and editing
---

# Image & audio generation

Start with a description of the image you want. Colophon can generate a cover, a social preview or an illustration in the body of a post. Keep the result with your content so the next build can reuse it. You can also [add a reading](text-to-speech.md).

> [!assistant] AI assistant tip
> “Check the cover and social preview images on my latest post. Suggest alt text for each one based on what the image shows.”
>
> [Use the colophon-edit skill](skills.md#install-the-skills)

## Illustrate a post

After [configuring a provider](#configuration), place the prompt in the frontmatter. The `hero` is the wide illustration on the article. Use `image` for the social preview and supply descriptive alternative text for both.

```yaml
hero: "gen:Three basil seedlings on a windowsill at dawn, violet hills, golden sky, linocut?aspect=16:9"
hero_alt: "Three pots of basil on a kitchen windowsill overlooking violet hills at sunrise."
image: "gen:A sprig of basil in violet ink"
image_alt: "A sprig of basil printed in violet ink."
```

![Three pots of basil on a kitchen windowsill overlooking violet hills at sunrise.](assets/examples/first-leaves/images/hero.webp)

You can also use the social preview prompt inside the story. Put the prompt in angle brackets so Markdown accepts the spaces.

```markdown
![A sprig of basil](<gen:A sprig of basil in violet ink>)
```

![A sprig of basil printed in violet ink.](assets/examples/first-leaves/images/basil-sprig.webp)

Run `colophon build --generate-ai` and review the results. Providers may charge for generation. Keep the cached files for subsequent builds. The same prompt can produce different artwork across providers and runs.

For narrated articles, follow [Text-to-speech and audio players](text-to-speech.md).

## Writing a `gen:` reference

Anywhere you'd put an image path, write `gen:` followed by the prompt.

In frontmatter:

```yaml
---
title: On Patience
hero: "gen:a weathered fisherman waiting by a still lake at dawn, photoreal"
hero_alt: "A fisherman waiting by a calm lake at first light"
image: "gen:a minimalist book cover, muted teal palette"
---
```

In the body, **wrap the prompt in `<…>` whenever it contains spaces** (plain Markdown
image syntax stops at the first space):

```markdown
![A fisherman at dawn](<gen:a weathered fisherman by a still lake at dawn, photoreal>)
```

The alt text works exactly as for any image. Write it for meaning, leave it empty for
purely decorative banners.

### Tuning a single image

Append query-style parameters to the prompt:

```markdown
![cover](<gen:a quiet mountain road in fog?aspect=16:9>)
```

`aspect` (e.g. `1:1`, `16:9`, `9:16`) is the common one; available parameters depend on
the provider. Per-reference parameters override the `defaults:` in your config.

### Reuse

When the cover and an illustration use the same prompt, style and parameters, Colophon can use one file for both. By default, changing the model triggers a fresh render on the next generation build.

## Configuration

For local generation, use [Piper](#piper) for speech or [a command wrapper](#other-speech-and-image-tools) for speech or images. Both read text from stdin and need no API key. A speech wrapper can use FFmpeg to convert audio to mono 16-bit PCM WAV. Piper writes WAV directly.

Add a `generation:` block to `colophon.yaml`:

```yaml
generation:
  image:
    provider: minimax            # which service to use (see table below)
    model: ""                    # optional, defaults per provider
    defaults:                    # optional, params applied to every prompt
      aspect: "16:9"
    output_dir: ""               # optional, default: content/assets/generated
    concurrency: 5               # optional, max images generated at once
    system_prompt: ""            # optional, house style; overrides the theme's (see below)
    # api_key: "{env:MINIMAX_API_KEY}"   # optional, see "API keys" below
```

### Providers

<!-- generated:images -->

For a local image tool, [set up the command provider](#local-generation).

`custom` targets any OpenAI-compatible images endpoint. Set `base_url:` and
`api_path:` (e.g. `/images/generations`).

`xai` is Grok Imagine: xAI's OpenAI-compatible images endpoint. Set
`model: grok-imagine-image` for the cheaper tier, and use `aspect` as usual (it is
sent as xAI's `aspect_ratio`):

```yaml
generation:
  image:
    provider: xai                # Grok Imagine reads XAI_API_KEY
    defaults:
      aspect: "16:9"
```

### API keys

Keys are read from the environment, never required in the file:

- If you set `api_key:` (typically `"{env:VAR}"`), that value is used.
- Otherwise colophon reads the provider's default environment variable from the table.

Either way the secret stays in your shell / `.env` / CI secrets, not in `colophon.yaml`.

## Local generation

Run `colophon build --generate-ai` to generate missing media locally. Ordinary
builds can reuse the cache without any generator installed. Local providers need
no API key. They default to one job at a time per modality when selected as the
default provider, since each process may load a model into memory. When mixing
local and hosted profiles, set `concurrency: 1` on the parent block to limit work.

### Piper

Install [Piper](https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/CLI.md)
and a voice with its matching `.onnx.json` file. Colophon looks for `piper-tts`
first, then `piper` on your PATH. Set the model path for your machine.

```yaml
generation:
  speech:
    provider: piper
    model: /usr/share/piper-voices/en/en_GB/alan/medium/en_GB-alan-medium.onnx
    # voice: "2"  # Optional numeric speaker ID for a multi-speaker model.
```

The model selects the voice pack. Any post, author or persona voice override
must also be a numeric speaker ID. Use named speech profiles to switch packs.
Set `voice: "0"` to override an inherited hosted voice ID.
The cache sidecar records the model path, so choose a path you can commit.

### Other speech and image tools

Install an executable named `colophon-speech` or `colophon-image` on your PATH
for the corresponding `command` provider. Each invocation handles one request.
Use a wrapper to adapt your tool's options or call a local model server.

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

Both programs receive UTF-8 text on stdin and the configured model in
`COLOPHON_MODEL`. Write only the result to stdout, send diagnostics to stderr
and exit nonzero on failure. Colophon stops a request after 30 minutes.

| Executable | Input | Extra environment variable | Output |
|---|---|---|---|
| `colophon-speech` | Narration | `COLOPHON_VOICE` carries the resolved voice | Complete mono 16-bit PCM WAV |
| `colophon-image` | Prompt followed by the house style, separated by a blank line | `COLOPHON_PARAMS` carries merged settings as JSON, e.g. `{"aspect":"16:9"}` | One PNG or JPEG |

For example, save this as `colophon-speech` and make it executable to use eSpeak.
Colophon accepts the streaming WAV headers produced by eSpeak and FFmpeg.

```sh
#!/bin/sh
exec espeak --stdin --stdout -v "$COLOPHON_VOICE"
```

Both local speech providers apply pronunciation dictionary `say` entries and
omit timed pauses and IPA markup. Treat input and settings as data in wrappers.
Colophon launches programs directly and they inherit the build environment.
Use trusted programs and sites. If you change a wrapper or replace model weights
under the same name, use `--generate-ai --regenerate` to refresh the cache.

## House style (theme system prompt)

Describe the subject in each prompt and set a common style for the site. Colophon uses the first available instruction in the following order.

1. **Per-reference** `?systemprompt=…` (below)
2. The site setting `generation.image.system_prompt`
3. The theme setting `image.genai.system_prompt` in the theme's `theme.yaml`
4. The theme’s `description` (a gentle fallback)

A theme sets its style in `theme.yaml`:

```yaml
# themes/<name>/theme.yaml
description: "A clean editorial broadsheet theme."
image:
  genai:
    system_prompt: "editorial illustration, muted palette, soft depth, no text or lettering"
```

So `hero: "gen:a lighthouse on a rocky coast"` is generated *in the theme's style* with no
extra wording in the post.

Per image, you can override or switch it off with the reserved `systemprompt` parameter:

- `?systemprompt=bold woodcut print, two-tone` applies this style to this image
- `?systemprompt=none` (or `nil`, or empty) removes the house style

```markdown
![A lighthouse, in woodcut](<gen:a lighthouse on a rocky coast?systemprompt=bold woodcut, two-tone>)
```

The house style is part of the cache identity, so changing it (in the theme, the config, or a
post) regenerates the affected images.

## Generation order

When a build or publish generates media, Colophon finishes the images and readings for
one group of posts before spending provider quota on the next. Missing media takes priority across the whole build:

1. Release-ready posts missing a requested image or reading.
2. Included drafts and embargoed posts missing a requested image or reading.
3. Release-ready posts with all requested media available.
4. Included drafts and embargoed posts with all requested media available.

Within each group, new routes go before previously published routes. A compatible cached
reading with older pause timings counts as available. For example, a preview generates
a draft’s first reading before refreshing a release-ready post’s cached reading.
Colophon resolves images before narrating each group. Jobs of the same type can run
concurrently. Environments that exclude drafts also exclude embargoed posts.

A successful full publish saves the eligible routes for its environment under
`.colophon/published/<environment>.json`. Preserve that directory and the media cache
between CI runs. Without local publication history, all routes have equal publication
priority and missing assets still go first. Standalone builds use cache availability
and draft eligibility.

For a forced voice refresh, use `colophon publish --env preview --generate-ai --regenerate-audio`.
Keep cached audio in place so Colophon can prioritize missing recordings and use compatible
fallbacks if the provider exhausts its quota.

## Audio readings (podcasts)

A post can carry an audio reading generated from the text or recorded separately. Both
become a player in the theme and a podcast `<enclosure>` in the feeds (RSS/Atom/JSON).

```yaml
# Attach a recording using its file path.
audio_file: episode.mp3
# AI text-to-speech: omit to use the site default; set true/false to force per-post
audio: true
audio_voice: "English_Graceful_Lady"   # optional; else the author's/persona's voice, else the default
```

`audio:` is optional and three-state: **omit it** to follow the site default (read aloud when
a speech provider is configured), or set `true`/`false` to force it for this post. `audio_file`
wins if both are set. The reading voice resolves: post `audio_voice` → the
author's `voice:` → the persona's `voice:` → the `generation.speech` default.

Configure the speech provider alongside the image one:

```yaml
generation:
  speech:
    provider: minimax
    model: speech-2.6-hd
    voice: "English_Graceful_Lady"
```

Authors/personas can carry a default voice (e.g. a cloned voice id):

```yaml
# authors/sam.yaml
id: sam
name: Sam Avery
voice: "English_Graceful_Lady"
```

Themes get `has_audio` (bool) and `audio` (URL) to render a player or filter audio posts. The
press theme shows a themed play/pause + **scrubbable waveform** player under the byline.

Colophon calculates waveform peaks from the generated audio during the build. For a recorded WAV file, it can read the samples directly. For an MP3, you can supply a file such as `episode.mp3.json` beside the recording with values between zero and one.

```json
{"peaks":[0.1,0.7,0.4,0.2]}
```

The player can also analyse audio in the browser. If you host recordings or peaks on another domain, allow cross-origin GET requests on the bucket.

### What gets read aloud

For code, maths, tables and diagrams, Colophon speaks a short
cue ("Here, the post shows a Go code example."), the first cue adds "Visit the post to view
it.", and a closing note is appended. Prose, headings, lists, blockquotes and callouts are
read normally. Tune it per type:

```yaml
generation:
  speech:
    transcript:
      blocks:                # cue | drop (silent) | keep (read the text)
        code: cue
        math_display: cue
        math_inline: drop
        table: cue
        diagram: cue
        inline_code: spell   # spell | keep | drop. "spell" voices symbols ("/etc" → "slash etc")
      wrap_up: true          # append the closing "visit the post" note
```

**Acronyms** in your [glossary](content.md#glossary) are read as their expansion so they're
spoken as words, not letters. For example, `SSH` → "Secure Shell", `DDD` → "Domain Driven Design". Only
entries that *look* like acronym expansions qualify (an all-caps term with a short Title-Case
definition whose letters spell the acronym), so an ordinary term like `Rust` is left alone.
Turn it off with `generation.speech.transcript.expand_acronyms: false`.

### Narration pauses

Supported models use these defaults. Set just the timings you want to change in `colophon.yaml`.

```yaml
generation:
  speech:
    transcript:
      pauses:
        title_before: 850ms
        title_after: 650ms
        paragraph_before: 0
        paragraph_after: 450ms
        list_item_before: 0
        list_item_after: 350ms
```

The `title` settings apply to Markdown headings in the spoken body. Each pair controls
entry to and exit from its element. Where boundaries meet, Colophon uses the longest
pause once. For example, a paragraph followed by a heading gets 850 ms with these defaults.
A single line break within a paragraph uses the voice's normal pacing.

Bare numbers mean milliseconds. `73`, `73ms`, and `0.073s` all round to 70 ms.
Times round to the nearest 10 ms, with ties rounding up (`75` gives 80 ms).
Zero disables that cue, positive values below 10 ms give 10 ms, and the maximum is 3 s.
Earlier configurations using `before_title`, `title`, `paragraph_end`, or `list_item`
still work. The last two legacy keys keep their between-siblings behaviour.
Named speech profiles inherit each omitted timing from the site's speech settings.
Set `structural_pauses: false` alongside `pauses` to keep only author-specified cues.
Changing a timing can regenerate readings that use it on the next audio generation build.

To request a pause anywhere between spoken words, write a hidden Markdown comment,
for example `Unlock the vault. <!-- tts:pause 750ms --> Then sign in.`
Markdown cues use the same units and rounding as the YAML settings.
Colophon chooses the pause syntax from the configured driver and model. MiniMax speech-01,
speech-02, speech-2.6 and speech-2.8 HD and Turbo use native pause tags. ElevenLabs
Multilingual v2, Flash v2 and Flash v2.5 use timed breaks. Other models receive ordinary
text and keep their existing audio cache identity. Manual pauses work independently of
the structural setting.

If the provider throttles a long reading, Colophon retries the affected chunk. If those
retries run out or the provider refuses generation because the account has reached its
quota, the site can still publish. When the cache contains the same words and
pronunciations with the previous default timing or without timed pauses, the player and feed can use that recording at its
original URL, subject to the configured reuse policy. A later build with `--generate-ai`
retries the new recording. A post with no matching recording publishes without audio.

For finer control, wrap content in the body:

- Wrap an aside in `<notts>…</notts>` to keep it on the page and omit it from the recording.
- Wrap a short example in `<tts>…</tts>` to have it read aloud.

Both the injected speech (cues, hint, wrap-up, inline-code symbol names) **and the player UI**
(the "Listen" caption and Play/Pause labels) are **localised to the post's language** (`lang:`
frontmatter, else the site `lang`). English, Spanish, French, German, Italian and Mandarin ship
built in; add or override any language with a project `i18n/tts/replacements.json` (same shape
as the built-in table). A missing language or field falls back to English.

The cues use fixed text.

## Turning generation on/off

Three nested switches, all defaulting **on**, all behaving the same way: when off, no new
assets of that kind are generated (no provider/API calls) even with `--generate-ai`, while
everything already generated and committed keeps being served.

```yaml
generation:
  enabled: true          # set to false to disable all generation
  image:
    enabled: true        # just images
  speech:
    enabled: true        # just audio (also the per-post audio default, explained below)
```

`generation.speech.enabled` does double duty: it's the audio guard **and** the default for a
post's `audio:` field. With a speech provider configured and speech enabled, **every post
reads aloud by default**; a post opts out with `audio: false`. Without a provider, audio is
off regardless (so speech effectively self-disables). Image generation has no per-post
equivalent (images are explicit `gen:` references), so `image.enabled` is purely the guard.

## Cleaning up the cache

`colophon doctor` reports cached generated assets that no content references any more (after
an edited prompt, a changed style/model/voice, or a deleted post). `colophon doctor --prune`
deletes them (and their sidecars).

## Image post-processing

Some providers bake black letterbox bars into images. colophon removes them deterministically
after generation (`generation.image.postprocess.trim_letterbox`, on by default): it crops
solid black borders and re-frames to the requested aspect. It's a no-op on clean images and
needs no configuration; set it to `false` to disable.

## Generating images

To create missing media, run the following command.

```bash
colophon build --generate-ai
```

This produces only the images that **aren't already cached**, writing each into
`output_dir` alongside a `.json` sidecar that records the prompt, provider, model,
parameters and date. Set `concurrency` to limit simultaneous jobs. The default is one for local providers and five for hosted providers.

You can also generate media while deploying with `colophon publish --env production --generate-ai`. This applies to readings as well as images.

Commit `content/assets/generated/` with your posts so ordinary builds in CI can reuse the results without credentials. If an image or reading is missing and generation is unavailable, Colophon warns you and builds the page without it. The doctor command ignores unresolved `gen:` references.

## Good to know

- **File format follows the provider.** colophon names each file by its actual content
  (e.g. MiniMax returns JPEG, so you get `.jpg`), so the served `Content-Type` is always
  correct.
- If you replace the weights under the same model name, pass `--generate-ai --regenerate` to refresh the cached results.
- **Provider model names change.** Pin `model:` if you need stability; the defaults track
  each provider's current recommended image model.
