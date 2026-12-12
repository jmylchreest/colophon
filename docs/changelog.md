# Changelog

User-facing changes by release, with links to the relevant guides.

## v0.0.42

- Publish one Markdown file per release and Colophon can collect them into a [changelog](groups.md#collect-release-notes-automatically) with a permanent index and feeds. The new [groups reference](groups.md) explains automatic membership, navigation shortcuts and the fields available to themes.
- The Colophon manual now publishes individual release notes from this file. The release workflow uses the same Markdown for stable releases. The manual and project site also have labelled Light, Dark and System controls.

## v0.0.41

- Choose [Little Internet](themes.md) for a light and dark theme with self-hosted fonts. Project themes can inherit a built-in theme and customise individual components.
- Custom SVG favicons survive builds. Themes can omit unused diagram, maths and highlighting libraries.

## v0.0.40

- [Attachments](content.md) can offer a source view for text files. Publishing respects download headers and checks for output conflicts.

## v0.0.39

- Use [groups and tag subscriptions](content.md#groups-and-tag-subscriptions) to publish ordered collections and let readers follow individual topics.

## v0.0.38

- Install a verified Colophon release in GitHub Actions or use the Arch User Repository packages.

## v0.0.37

- Search across independently published sites and choose Light, Dark or System in Press-based themes.

- Build with Go 1.26.11 and patched Go networking dependencies to address the security advisories found by the release vulnerability scan.

- Sites can publish a [versioned software manual](manual-authoring.md) alongside their blog. Releases share Markdown revisions and searchable section text. [Reference fences](manual-references.md) render pinned source declarations and OpenAPI operations, with an anonymous same-origin tester for supported read operations.

## v0.0.36

- **Diagrams follow theme changes.** Pages and slide decks re-render Mermaid diagrams from their
  original source when the colour theme changes. Rendering is serialised across rapid toggles,
  and hidden slides remain lazy so diagrams are measured only when visible.
- **Code highlighting on accessible blocks.** Pages now detect code blocks whose `<pre>` tag
  carries keyboard-focus attributes and load the syntax highlighter. Previously the exact-tag
  check missed these blocks in both bundled page themes. Slide decks use the same detection.
  Press also uses its active theme's text colours for highlighted tokens, keeping them readable
  when a page or deck switches between light and dark mode.
- **Webmention cache containment.** Received target paths are validated before the cache is
  regenerated. Cache reads and writes stay within their directory, including when a path contains
  a symlink. Crafted targets can no longer write JSON outside the webmention cache.
- **Safe webmention links.** Static HTML, theme variables and the live browser renderer accept
  only absolute HTTP(S) sender links and avatar URLs. This prevents executable URL schemes from
  reaching published links, including from previously cached mentions.
- **Lower memory use during local publishing.** Deployed files are hashed as streams instead of
  being loaded entirely into memory. A 16 MiB media-file benchmark reduced allocations from
  about 16 MiB to 34 KiB per scan, with identical content hashes and about 3% lower elapsed time.
- **Dependency refresh.** Both Go modules require Go 1.26.9. Runtime dependencies include
  go-git 5.19.3, koanf 2.3.8, x/crypto 0.58.0 and x/net 0.61.0, plus updated transitive libraries.
  Bundled browser assets are Mermaid 11.17.2, KaTeX 0.19.0 and highlight.js 11.12.0. Mermaid stays
  on its patched 11.x line to avoid the browser requirement changes in version 12. The vendor
  refresh script records exact versions and verifies archive integrity. CI uses golangci-lint
  2.14.0 and exercises webmention URL validation and Mermaid theme changes.

## v0.0.35

- **Syndication targets are per-language.** A post with translations used to send *every* language's
  version to *every* account. Each syndicator now declares the post language it accepts —
  `lang: es`, `lang: [en, fr]`, or `lang: "*"` for all — and an omitted `lang:` means the site's
  default language only, so the Spanish target takes the Spanish post and the English target the
  English one. Single-language sites are unaffected. The language also reaches the silo: Mastodon
  statuses set `language`, Bluesky records set `langs`, and the `command` driver gets
  `COLOPHON_POST_LANG`. `doctor` warns about a `lang:` the site doesn't publish. See
  [Syndication → Multi-language sites](syndication.md#multi-language-sites-one-target-per-language).

## v0.0.34

- **`serve --open` lands in an environment that has drafts.** `serve` builds every environment at
  once, and `--open` used to take the first one listed. With production first that meant
  `--open=latest` opened the production build, which omits drafts — so the post you were writing
  404'd. `--open` now defaults to the first environment that *includes* drafts (falling back to the
  first environment when none do), and the new `--env` flag picks one explicitly; an unknown name
  fails immediately, listing what's available, instead of quietly serving the wrong site. See
  [Personas → Preview](personas.md).

## v0.0.33

- **xAI (Grok Imagine) image provider.** `generation.image.provider: xai` targets xAI's
  OpenAI-compatible images endpoint (default model `grok-imagine-image-quality`, key from
  `XAI_API_KEY`); the standard `aspect` param is sent as xAI's `aspect_ratio`. See
  [Image & audio generation → Providers](image-generation.md#providers).

- **Per-language pronunciation dictionaries.** `pronunciation_dict:` now takes either a naked ref
  (`en_GB`) — which applies to the **site default language only**, no longer to every language — or a
  map keyed by BCP-47 tag: `pronunciation_dict: {en: en_GB, es: es_ES}` (matched exact-then-base, so
  `es-MX` uses `es`). A language with no entry gets no dictionary, so an English dict never rewrites a
  Spanish reading. A Spanish dict (`es_ES`) is now bundled alongside `en_GB`. For ElevenLabs, each dict
  syncs as its own account dictionary (named `colophon:<site>/<ref>`); a previously-synced dictionary
  is adopted when its rules are unchanged. Spoken block cues ("Here, the post shows a code example…")
  now also follow a translation's language detected from its `<slug>.<lang>.md` filename, not just an
  explicit frontmatter `lang:`. Default-language readings keep their content identity — no re-render.

- **Multi-language posts (translations).** Set `languages:` on the site and add a `<slug>.<lang>.md`
  file (e.g. `my-post.es.md`) to publish a translation at `/<lang>/<slug>/`, linked to the original by
  its base slug. Translations emit `hreflang` alternates (with `x-default`); the **press** theme shows
  a **language selector** in the post header and a dismissible "available in your language" banner
  driven by the browser's preference (no forced redirect). Each translation is a normal post with its
  own reading/feeds/glossary/deck. See [Authoring content → Multiple languages](content.md#multiple-languages-translations).

- **Slide decks: styled by the site theme + a fuller reader.** A published deck now links the active
  theme's stylesheet and renders content in the theme's `.prose` class, so quotes, callouts, code,
  tables and Mermaid look like the site and theme authors can style `.slide*` themselves. The reader
  gained: **touch/swipe** navigation and on-screen **prev/next** buttons; on-screen **presenter** and
  **fullscreen** toggles (so they work without a keyboard); a **light/dark** toggle (reusing the
  theme's `data-theme`); a large **mobile presenter card** (the notes fill the phone as a teleprompter
  while the slide shows on the big screen); and an **autocue** that auto-scrolls each slide's notes and
  auto-advances at a reading pace — adjustable live with `+`/`−` (or the on-screen slower/faster
  buttons), shown in the counter and remembered. Stop with Back, restart from the button. Mermaid
  renders lazily per slide (it can't measure a hidden one), and a `<base href>` fixes co-located
  asset URLs in the deck.

## v0.0.32

- **Slide decks render the post's content well by default.** A **cover slide** (title, description,
  author avatar/initials) leads; content is **paginated** to fit (blocks pack onto a slide, overflow
  spills to a continuation slide, an oversized code block truncates with a link back to the post,
  images/video scale to fit); **math, diagrams and syntax highlighting hydrate** from the published
  `/vendor` assets; media (images/audio/video) stays **on the slide**, not in notes; callouts and
  pull-quotes are styled. Prose paragraphs become the **presenter notes** (shown in presenter mode);
  everything else is on the slide — never both. The Downloads-box **Slides** link opens the deck in a
  **new tab**. New keys: **Enter** plays/pauses the slide's media, **Esc** closes the deck (back to
  the post).
- **Slide decks (`slides:`).** A post can be projected into a themed slide deck, published at
  `…/<slug>/slides/`, linked from the Downloads box, and flagged with a marker in the listing. It's
  derived from the post (headings → slides/bullets, prose → speaker notes, other blocks on the
  slide); with JS it's a keyboard/swipe presentation (presenter notes, fullscreen), and with JS off
  the same file reads as a long-form document. Configure with `slides.enabled`/`slides.split` at the
  site level and override per post (`slides: true`/`false` or the block form; overwrites by key).
  Split targets: `h1`–`h6`, `hr`, `splitslide`, `image`/`table`/`code`/`math`/`diagram`/`audio`/
  `video`, and `text:<match>`. Inline markers `<splitslide>`, `<slide>…</slide>` and `<noslide>…
  </noslide>` mirror the `<tts>` family. See [Authoring content → Slide decks](content.md#slide-decks).

## v0.0.31

- **Bluesky: refresh a card via an atomic swap, only on `--resync`.** The earlier "edit in place"
  for Bluesky (v0.0.29) was a no-op — Bluesky's AppView ignores record edits, so the public card
  never changed. colophon now refreshes a Bluesky card by atomically deleting and recreating the
  record at the **same rkey** (`applyWrites`): the card re-indexes and the **permalink is kept**,
  but it's a new record so **likes/reposts/replies reset** and the timestamp updates. Because that's
  lossy, it runs **only on `--resync`** (an explicit opt-in); automatic edit-on-change now **skips**
  Bluesky with a note. **Mastodon** still edits in place automatically (no engagement loss).
- **Accessibility: a sweep toward WCAG AAA** (see the `wcag-aaa-compliance` decision). Engine: code
  blocks, Mermaid and display math are keyboard-focusable scroll regions (2.1.1); tables are wrapped
  in a focusable `.table-scroll` (semantics preserved, no `display:block` hack); GFM task-list
  checkboxes get an `aria-label`. Press theme: a visible keyboard-focus indicator on every control;
  `role="img"` on the audio/attachment markers; the home page hero moved inside `<main>`; and a
  contrast pass — `--muted`/`--faint` raised to ≥7:1 and a new `--link` token (≥7:1) for accent
  text (links, inline code, badges, pull-quote attribution), with `--accent` kept for decoration.

## v0.0.30

- **Syndication card descriptions fall back to a body excerpt.** A post with no `description:`
  frontmatter previously syndicated with an empty summary (a bare Bluesky/Mastodon card);
  `build.Entries` now mirrors the page — explicit `description:`, else a short excerpt of the
  rendered body. Also fixes empty descriptions in feeds for such posts. Re-run
  `colophon syndicate --resync` once to push the new descriptions onto existing cards.
- **`syndicate` skips, doesn't fail, an entry with no recorded silo URL.** Ledger entries posted
  via a fire-and-forget driver (Bridgy) have no editable handle; `--resync` now reports them as
  `skipped` with a note instead of erroring the whole run non-zero.

## v0.0.29

### Content & themes

- **Pull-quotes / epigraphs.** A `> [!quote] Attribution` callout renders as a semantic
  `<figure class="pullquote">` with the attribution as `<figcaption>` (omit it for an unattributed
  quote); the **press** theme styles it as a large display quote. See
  [Authoring content → Markdown support](content.md#markdown-support).
- **Glossary reference links.** A `glossary.yaml` term can carry reference links, rendered as
  citation-style superscripts after the decorated term. See
  [Authoring content → Glossary](content.md#glossary).
- **Tables are styled in press** (borders, padding, header underline, row hover, horizontal
  scroll on narrow screens). goldmark's per-column alignment is preserved.
- **`colophon serve --showcase`.** Injects a built-in `/showcase/` page — embedded in the binary,
  never written to your content — that renders *every* content feature (callouts, pull-quotes,
  tables, maths, diagrams, image/video/audio embeds, attachments, glossary, post hero/description/
  audio reading) in your active theme, with the source shown alongside. The single living
  reference for what a theme can style.

### Generation (image & speech)

- **Named generation profiles.** Each modality (`generation.image` / `generation.speech`) takes a
  default block plus named `profiles:` that inherit it and override only what they set. Select a
  profile with the same key at every scope — `image_profile:` / `speech_profile:` — on an
  *environment*, in a *post's frontmatter*, or per image via `<gen:…?profile=name>`; narrowest
  scope wins. Fully annotated in [`colophon.reference.yaml`](colophon.reference.yaml); see also
  [Image & audio generation](image-generation.md).
- **Provider-agnostic pronunciation dictionaries** with a bundled British dict (`pronunciation_dict:
  en_GB`): `ipa:` entries render to each provider's phoneme mechanism (ElevenLabs uploads a
  versioned dictionary; MiniMax sends them inline), `say:` entries substitute as plain text.
- **Speech: headings pause.** A heading now ends on a sentence boundary in the spoken reading, so
  it no longer runs into the next paragraph.
- **Speech: the waveform is precomputed** from the same audio (no second render) and shipped as the
  `<audio>.json` sidecar; the in-browser visualiser is the fallback when it's absent.

### Syndication (POSSE)

- **Edit a syndicated copy when the post changes.** The ledger stores a content fingerprint; a
  later run edits the existing silo copy in place (Mastodon `PUT`, Bluesky `putRecord`) instead of
  skipping — keeping its permalink/likes/replies. Bridgy/command can't edit and are left as-is. The
  first run after upgrading **backfills** fingerprints without editing.
- **`colophon syndicate --resync`.** A one-shot that re-edits every already-syndicated copy to its
  current content, ignoring fingerprints — to catch up copies created before the feature. Entries
  with no recorded silo URL (e.g. posted via Bridgy) are skipped, not failed.

  See [Syndication (POSSE) → Editing a syndicated copy](syndication.md#editing-a-syndicated-copy-when-the-post-changes).
