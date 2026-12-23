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
post) changes which cached master Colophon looks for.

## Named image variants and palette correction

**Variants are off by default.** A plain `gen:` reference produces one image,
even if the theme supplies palettes. Request variants on one image or enable
them for a site. Colophon then tunes each edition automatically.

### One enamel kettle, three palettes

| Light | Dark | Christmas |
| --- | --- | --- |
| ![Violet enamel kettle on yellow](assets/kettle/Light.png) | ![Lilac enamel kettle on deep purple](assets/kettle/Dark.png) | ![Red enamel kettle on evergreen](assets/kettle/Christmas.png) |

Follow the curve of the handle and the steam. All three editions use one
drawing, called the **master**. A **recipe** assigns colours to parts of
the palette. A **mask** records how strongly each pixel matches a colour.
The same masks let you change the enamel or background without redrawing
the kettle. A mask can also pick up other objects of the same colour.

Every built-in theme supplies light and dark recipes. Try this in Markdown
to use both. Little Internet uses the site's cover colour for the background
and a softer ink for fine lines on dark paper.

```markdown
![Enamel kettle](<gen:A violet enamel kettle with a loop handle and curling ivory steam?variants=all>)
```

To add Christmas, put this complete set of recipes under your configured
image provider in `colophon.yaml`. It replaces the built-in set. The example uses `sky` for the background, `ink` for
outlines, `paper` for highlights and `accent` for the enamel.

```yaml
generation:
  image:
    variants:
      default: light
      recipes:
        light:
          palette: {sky: "#FFDB69", ink: "#231834", paper: "#FFF9EA", accent: "#512097"}
        dark:
          palette: {sky: "#1B152A", ink: "#4D445D", paper: "#FFF7E1", accent: "#D4B8FF"}
        christmas:
          palette: {sky: "#103F34", ink: "#326957", paper: "#FFF2D2", accent: "#EC5260"}
```

Run `colophon build --generate-ai` once to create a missing master.
A new drawing will differ from the example. To try a different Christmas
enamel, change only its `accent` and run `colophon build`. That build reuses
the saved master and masks. Your theme needs a matching appearance for
readers to switch to that edition.

### Variant settings at a glance

To use variants on every generated image for one site, add
`image_variants` to its existing entry in `colophon.yaml`. Only
`enabled: true` is needed when recipes are available.

```yaml
sites:
  - id: main
    image_variants:
      enabled: true
      tuning: auto
      edge_trim: auto
```

| Setting | Default | What it does |
| --- | --- | --- |
| `enabled` | `false` | Enables the available recipes for ordinary `gen:` images. |
| `variants` on an image | Follows the site | `all` requests every recipe. A comma-separated list adds names to the default edition. `off` skips named variants. |
| `tuning` | `auto` for variants | Chooses settings for each palette. Use `manual` to control them yourself, or force `adaptive` or `selective`. |
| `edge_trim` | `auto` with a background role | Cleans stray marks at the canvas edge without resizing. Use `off` to keep them or a pixel count to crop each side. Independent of tuning. |
| `scope` on an image | `all` | Change the whole print, only the connected background (`exterior`), only the rest (`interior`), or keep the master (`none`). |

For a project-wide default set `generation.image.variants.enabled: true`.
A site can override it with `enabled: false`. A theme can supply recipes
under `image.variants` in `theme.yaml`, but cannot turn variants on.

| For one kettle | Add to the prompt |
| --- | --- |
| Make light and dark only | `?variants=dark` |
| Include the seasonal edition too | `?variants=dark,christmas` |
| Keep the original enamel and change the outer background | `?variants=all&scope=exterior` |
| Disable tuning for all editions of this image | `?variants=all&tuning=manual` |
| Make an ordinary single image on an enabled site | `?variants=off` |

Use `?` before the first parameter and `&` between parameters.
The values `all` and `off` have special meanings when used alone.
See [recipe controls](#tuning-a-local-edition) for strength, contrast,
background cleanup, shadows and interior protection.

### Recipe and reference overrides

Settings apply in order from theme to project, site and named image profile.
Each can override just the switches above. Supplying a new definition
(`default`, `roles`, `recipes` or `appearances`) replaces those four fields
together. Recipe values take precedence over shared tuning and trim.
Reference parameters have the final say for the editions they affect.

- The default recipe supplies the source palette of 1–16 inks. Every other
  recipe selects some or all of those roles. Omitted roles keep their original
  pixels. Mask weights are inferred from colours, not object recognition.
- Names start with a lowercase letter and can contain lowercase ASCII letters,
  digits, hyphens and underscores, up to 64 characters. Quote hex values in YAML.
- The default recipe's prompt follows the resolved house style. The default
  palette follows both, even with `systemprompt=none`. A non-default prompt is
  recorded as metadata only. Local recolouring cannot add stars or redraw a scene.
- When enabled, every recipe runs unless a reference selects a comma-separated subset, e.g.
  `hero: "gen:Enamel kettle?variants=dark,christmas&strength=0.7"`.
  The default always participates. Per-reference strength and contrast change only the
  default edition. Per-reference `palette` entries override individual source
  inks, so changing those entries changes the provider request.
- Use `colophon build --generate-ai` for a missing master. Commit the cached
  master, grayscale masks, editions and JSON sidecars. Later ordinary builds can
  change the appearance map, target colours, strengths or contrast offline.
  A changed master digest invalidates its masks. Missing or damaged masks are recomputed
  locally. A changed source prompt or source palette needs a matching master.
  Only selected editions are published. A strength of zero publishes the master.
  Use PNG or JPEG source images.

### A single custom palette

For a single corrected image, specify the inks directly in the reference.

```markdown
![A pigeon carrying a letter](<gen:A pigeon carrying a letter?palette=sky:FFDA62,bag:694484&strength=0.8&contrast=0.25>)
```

Use six hexadecimal digits per role in a URL. A literal leading hash can also be
encoded as `%23`. Colophon adds the role names and colours to the model prompt.
The local `strength` parameter ranges from 0 (original bytes) to 1 (full palette
correction, the manual default). Optional local `contrast` recovers ink contrast from
0 (off, the manual default) to 1. Both settings are available per recipe or on a
reference with a palette or variants. Neither reaches the provider.
Correction aims at the requested ink colours while
retaining texture and transparency. It cannot guarantee an exact match for every
pixel. Check that objects sharing an ink should change together.

### When does Colophon call the image provider?

To adjust the colours of an existing illustration, run `colophon build`
with the cached master available. Local rendering may write new files.
It can run without an API key. A normal build skips missing masters and
reports them. Add `--generate-ai` when you want Colophon to request missing
masters. Add `--regenerate` together with `--generate-ai` only to deliberately
replace cached generations.

| Change | What Colophon does |
| --- | --- |
| Scene text, effective house style, default recipe prompt, default role names or colours, inline `palette` | Looks for a master matching the resulting prompt. A cache miss needs a provider request. |
| Effective provider parameters such as aspect ratio, including inherited defaults | Looks for a matching master. A cache miss needs a provider request. |
| Provider or model | The default `reuse: exact` checks the recorded renderer. `reuse: content` allows a matching master from another renderer. Other changes to the effective prompt or parameters still matter. |
| A CSS variable, alias, scheme or selector used by several recipes | Check the resolved default palette first. If it changes the prompt, the master key changes too. If only target colours change, rendering stays local. |
| Target palette, non-default prompt metadata, tuning, strength, contrast, exterior cleanup, shadow, interior, scope, edge trim or background role | Reuses the master and masks. Only affected local editions need new cache entries. Non-default prompt text does not redraw a scene. |
| Selected `variants`, appearance mapping, adding or removing a target recipe | Selects local editions and updates markup. Missing editions are rendered locally. |
| Lost or corrupt mask or edition, with an intact master | Rebuilds the missing asset locally. Mask and edition sidecars contain digests. |
| Replacing the cached master bytes | The new master digest invalidates derived assets. Never edit a saved mask in place to override it. |
| Moving the cache, changing profiles or changing the default recipe | Reuse depends on finding the effective master in the selected cache and satisfying the renderer policy. |

A four-ink master stores seven grayscale PNGs. Four separate the requested
colours. The other three estimate the connected exterior, cast-shadow density
and enclosed areas similar to the ground. They are saved even when their
effects are disabled. An older cached master gets those extra masks locally
on the next variant build. Adding `shadow: 0.5` later needs no provider call.
This assumes variants or an inline palette were already active. Introducing
a source palette to a previously unprompted image changes the system prompt.

### Choosing a tuning strategy

Active variants use `auto` by default, even when you select just one
recipe with `?variants=`. A standalone `?palette=` without active variants
uses manual defaults. Plain images skip tuning entirely.

Use `tuning: manual` in the site's `image_variants` block to disable automatic
tuning by default. A recipe can override this policy. In
`gen:Clock?variants=all&tuning=selective&contrast=0`, the tuning strategy
applies to every selected edition and the contrast override applies only to
the default edition. Set `edge_trim: off` separately to disable automatic
edge cleanup. Changing these controls reuses the master and masks.

```yaml
image:
  variants:
    default: parchment
    tuning: auto
    roles: {sky: "var(--cover)", ink: "var(--stroke)", paper: "var(--paper)"}
    recipes:
      parchment: {}
      pine: {interior: 0, shadow_off: true}
      etching: {tuning: selective, contrast: 0.7}
```

Use `background_role` on a recipe if the ground ink has another name.
Each tuned palette must supply that role. For a partial palette that
changes only an accent, set `tuning: manual` on that recipe. Bind the CSS variables above in
the matching theme selectors, or use literal hex colours.

| Policy | Behaviour |
| --- | --- |
| `manual` | Preserves existing defaults. No automatic choices. |
| `selective` | Correct colour at 100% and clean the exterior on a clear margin. Otherwise correct colour at 55% without cleanup. Contrast is 50%, shadow and interior protection are off. |
| `adaptive` | Tune the five controls independently using the observed ground, saved masks and destination. An uncertain margin falls back to 55% colour correction with extra effects off. |
| `auto` | Choose one of the two tuners before the final render. The choice depends on the resolved colours and image, independent of the recipe name. |

Auto uses the destination ground's brightness on a 0–255 scale
(`0.299 R + 0.587 G + 0.114 B`). At 160 or higher it uses Adaptive.
At 96 or lower it uses Selective. In between, it uses Adaptive only
when a consistent exterior becomes more than 65 levels brighter.
Otherwise it uses Selective. These experimental thresholds come from
a limited illustration set. Check artwork with open contours, coloured
shadows or full-bleed edges before relying on them.

After routing, Auto also checks for a clear source margin and a drop
of more than 90 brightness levels to a background of 96 or lower.
In that case it restores foreground tones using the original image,
the background ink mask and nearby highlights. This helps when a face
or a coat shares an ink with the background. It skips the exterior and
detected shadows. The sidecar records `restore_foreground` in the tuning
settings. The pass scales with strength and contrast. Set `contrast: 0`
to disable contrast restoration, or choose `selective` explicitly for the
base policy without this extra pass. Review thin strokes against dark
backgrounds and any deliberate changes to foreground brightness.

Selective requires the exterior mask to cover at least 85% of the outer
2.5% strip and between 12% inclusive and 95% exclusive of the image.
Adaptive also checks edge colour consistency. On plausible cast shadows
it can run a local colour-only pass to check for brightness reversal.
It does not generate alternative images through the provider.

Explicit numeric controls override the chosen defaults, including zero.
For shadows, `shadow: 0` flattens the detected shadow. Use
`shadow_off: true` **instead of** a numeric shadow to leave it alone
even when the tuner would correct it. Use `shadow=off` in a reference.
A strength of zero always publishes the original.

Changing tuning is local. A cached variant's JSON sidecar records
`tuning.strategy`, `tuning.reason`, the recommended `tuning.defaults`
and the final `tuning.applied` after overrides. The original and manual
outputs do not need a tuning record. Switching strategy reuses saved
masks and the same master. For a new source prompt or changed source
colours, see [provider requests](#when-does-colophon-call-the-image-provider).

### Choosing what changes on one image

To keep a framed illustration intact and change only the surrounding
paper, append `?scope=exterior` to its existing reference. If it already
has query parameters, append `&scope=exterior` instead.

```markdown
![Street musician](<gen:Street musician playing an accordion?scope=exterior>)
```

With variants or an inline palette, `scope` applies across **every selected
edition of this reference**. Other references can use the same master
with different scopes. Changing only the scope reuses the master and masks
without a provider request.

| Scope | Result |
| --- | --- |
| `all` (default) | Apply the usual recipe to the whole image. |
| `exterior` | Replace the edge-connected background with the recipe’s background colour. Keep the original elsewhere. Each selected recipe needs the background role, normally `sky`. |
| `interior` | Apply the usual recipe, then restore the original edge-connected background. |
| `none` | Publish the original master, bypassing all corrections and trimming. |

Both restricted scopes use the saved exterior mask. An enclosed opening
such as the centre of a wreath can stay unchanged with `exterior`. A gap in
a frame can let the mask reach inside. The separate `interior` strength
controls protection of enclosed details during regular recolouring.

Exterior replacement bypasses colour tuning and uses the full target
background. Strength zero still returns the original in any scope.
Automatic edge cleanup runs after `exterior` replacement by default for
configured variants. It is skipped for `interior` to protect the original
margin. Explicit pixel crops apply after either restricted scope.

### Trimming the edges of a print

Set `edge_trim` under `generation.image.variants` in the site or
`image.variants` in the theme. A recipe overrides the shared setting.
For example, this makes the automatic default explicit
and keeps a deliberate frame on one recipe.

```yaml
image:
  variants:
    default: day
    edge_trim: auto
    recipes:
      day:
        palette: {sky: "#FFDB69", ink: "#231834"}
      framed:
        edge_trim: off
        palette: {sky: "#1B152A", ink: "#FFF7E1"}
```

- Configured variants with a background colour default to `auto` for
  `scope=all` and `scope=exterior`, independently of tuning. Standalone
  inline palettes and recipes without a background role skip automatic
  trimming by default. Use `off` or `0` to disable it.
- A positive whole number crops that many source pixels from **each** edge.
  For example, `edge_trim: 2` turns 1024 × 1024 into 1020 × 1020 without
  resampling. The crop must leave at least one pixel on both axes.
  Apply the same count across recipes to keep editions aligned.
- `auto` keeps the dimensions. It uses the saved exterior mask and the
  rendered background colour (`sky` or `background_role`). It clears stray
  marks only when they touch the outer edge. Each scan stops at the first
  background-coloured pixel. An inset border stays intact. Marks can be
  different depths along the same edge, for example 2 or 6 pixels. Auto
  requires three clear pixels behind each mark and a clear margin along at
  least 94% of that side. It skips runs deeper than 1/64 of the shorter
  dimension (limit clamped to 6–16 pixels). Review full-bleed work before enabling
  this. Images shorter than 64 pixels on either axis or wider or taller
  than 8:1 skip detection.

Use `gen:Wreath?edge_trim=2` or `gen:Musician?edge_trim=auto` to override
only the default edition of a configured set. A standalone inline palette
also supports this option. Trimming happens after recolouring and contrast
restoration. Changing the trim reuses the master and masks and needs no
provider request. A strength of zero still publishes the untouched master.
The separate provider setting `postprocess.trim_letterbox` acts on the
master before mask creation.

### Tuning a local edition

Here is a starting point for a flat illustration. Put the block in
`theme.yaml`, or use `generation.image.variants` in the site configuration.

```yaml
image:
  variants:
    default: day
    appearances: {light: day, dark: night}
    recipes:
      day:
        palette: {sky: "#BFEAF4", ink: "#253443", paper: "#FFFFFF", accent: "#007F9F"}
      night:
        palette: {sky: "#2E2459", ink: "#2A3439", paper: "#F8F8F2", accent: "#7EE787"}
        strength: 1
        contrast: 0
        background_cleanup: 1
        shadow: 0.5
        interior: 0.5
```

| Recipe field | Manual default | Effect |
| --- | --- | --- |
| `strength` | 1 | Scales palette correction. Zero publishes the original and bypasses all effects. |
| `contrast` | 0 | Restores dark strokes near pale areas after recolouring. |
| `background_role` | `sky` | Names the target ink for exterior cleanup and shadow. Set it to your own role such as `ground` when needed. |
| `background_cleanup` | 0 | Blends selected exterior pixels towards the ground colour. At 0.5 half the variation remains. At 1 the selected ground becomes flat. |
| `shadow` | omitted | In manual mode omission keeps ordinary recolouring. Zero flattens detected shadows to the ground. At 0.5 half the estimated darkening is applied to the new ground. At 1 the full estimated darkening is applied. |
| `interior` | 0 | Blends enclosed ground-coloured details towards the original. Try 0.5 for clocks. Lower it when windows look sunlit at night. |

Numeric controls range from 0 to 1. In a reference, the overrides apply to
the default edition only, for example
`gen:Workshop?background_cleanup=0.8&shadow=0.5&interior=0.5`.
Use `shadow=off` to disable a recipe's shadow override in a reference.
Keep local controls on recipes or references, outside provider defaults.

Inspect the grayscale masks before enabling these experimental effects.
White indicates full coverage or light loss. The detector samples the
outer margin and estimates grain from neighbouring pixels. Strength changes
the blend within the selected area. It cannot recover missed pixels.
Paintings that fill the frame, objects touching the edge, thin lines,
platforms resembling shadows and windows matching the sky can be misread.
Use lower cleanup for deliberate texture and leave uncertain effects off.

### Binding inks to theme colours

Use `roles` to share ink bindings across recipes. Each recipe can override any
binding with its own `palette` entry. Both maps accept `#RRGGBB` and `var(--name)`.
The following `image.variants` block uses the theme's cover, text and accent
colours for two editions. A third edition looks up the forest appearance and
replaces one ink.

```yaml
variants:
  default: paper
  roles: {sky: "var(--cover)", ink: "var(--text)", bag: "var(--accent)"}
  appearances: {light: paper, dark: midnight, forest: evergreen}
  recipes:
    paper: {scheme: light}
    midnight: {scheme: dark}
    evergreen:
      appearance: forest
      scheme: dark
      palette: {bag: "#FF804B"}
```

For each role, Colophon looks up the recipe's `appearance` (by default its
name), falling back to `:root`. An explicit `appearances` map overrides browser
selection only. `scheme` selects a `light-dark()` branch. Set it explicitly
unless the lookup appearance itself is called `light` or `dark`. Fixed colours
need no scheme. Changing a CSS colour used only by a target recipe reuses the
stored master and masks. Changing a source ink also changes the provider prompt.

Colophon reads the active theme's `style.css` through its normal asset lookup,
including inherited assets and simple relative local CSS imports. It supports
standalone `:root`, `[data-theme="name"]`, `html[data-theme="name"]` and
`:root[data-theme="name"]` blocks, including inside a
`@supports (color: light-dark(black, white))` guard. Later declarations for
the same appearance win. Values can be six-digit hex colours, simple `var()`
aliases or a `light-dark()` pair of those values. Missing or cyclic bindings
and unsupported colour expressions fail before generation.

This lookup does not run a browser cascade. Other selectors, media queries,
remote stylesheets and runtime overrides do not supply bindings. Use literal
hex values when your theme computes colours outside this subset.

### Resolving appearances in a theme

Hero and inline images use a single `img` fallback inside a `picture` when there
are mapped alternatives. Without JavaScript the browser selects by the system
light/dark preference. Press also honours an explicit `data-theme` selection.
Custom themes can map their own modes. Each recipe maps to its `appearance`
or, if omitted, its own name. An explicit `appearances` map replaces these
automatic mappings. Unmapped or unrequested modes use the default.
Social metadata uses the default.

Custom page templates can read `hero_variants`, `hero_variants_abs`,
`image_variants` and `image_variants_abs` keyed by recipe name. The ordinary
URLs (`hero`, `image`) still work. To use the bundled responsive markup, pair the
opening sources with the closing tag around the existing image.

```html
{{ hero_picture|safe }}<img src="{{ hero }}" alt="{{ hero_alt }}">{% if hero_picture %}</picture>{% endif %}
```

The equivalent `image_picture` and preview maps are also available on post list
entries. Template-controlled CSS background images still need their own wiring.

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

Generated readings default to Ogg Opus. Set `output: wav` on the `speech` block (or on a speech profile) to deliver the original WAV instead. `source` controls what the provider is asked to emit (`wav` default | `raw` | `mp3`); `output` controls what Colophon delivers (`ogg` default | `wav` | `source`). For `source: wav` + `output: wav` (or `output: source`), the provider's WAV is delivered untouched — no transcode. For an unsupported source (e.g. mp3), the bytes are passed through as-is with a warning.

```yaml
generation:
  speech:
    provider: minimax
    voice: "English_Graceful_Lady"
    output: wav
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

Colophon calculates waveform peaks from the generated audio during the build. Generated readings are delivered as Ogg Opus (encoded in memory; no WAV is kept). For a recorded WAV file, it can read the samples directly. For a recorded MP3 or Ogg, you can supply a file such as `episode.mp3.json` beside the recording with values between zero and one.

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

By default, `colophon serve` and `colophon build --env preview` clean up
generated images after a successful build that includes drafts. This removes
obsolete originals, masks, variants and their JSON sidecars from the project
image cache. The build keeps the union of the files used by every post,
including drafts and all recipes for a shared original. Audio is left alone.

Use `--keep-generated-images` on either command to keep previous attempts
while experimenting. Recreating a deleted original can cost another provider
request. Use this option for a cache shared with another project.

Cleanup skips incomplete previews, sites with different environment themes
or image profiles, and caches outside the project. It only removes images
with matching Colophon metadata. Production builds that exclude drafts
leave the cache alone.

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
