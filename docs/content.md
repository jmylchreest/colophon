---
group: sidebar
position: 201
theme:
  hints:
    label: Markdown and media
    section: Writing and editing
---

# Authoring content

Write a post in Markdown. The YAML at the top of the file is called frontmatter. It tells Colophon how to list the post, who wrote it and when to publish it. For a worked example, [write and preview a post](writing.md).

> [!assistant] AI assistant tip
> “Tighten the opening of my latest draft and check the heading order. Keep my voice and leave the post in draft.”
>
> [Use the colophon-edit skill](skills.md#install-the-skills)

```markdown
---
title: My first post
date: 2026-06-15
description: A one-line summary for feeds and link previews.
tags: [notes, colophon]
draft: false
---

Write the body in **Markdown**.
```

## Frontmatter fields

All fields are optional unless noted.

| Field | Meaning |
|-------|---------|
| `title` | Post title. If omitted, falls back to a leading `# heading` or the file name. |
| `date` | Publish date (`YYYY-MM-DD`). If omitted (Obsidian), the file's modified time is used. |
| `type` | Page type (`post`, `page`, or a custom value). Overrides the date-based default. See [Page types](#page-types). |
| `group` | One named group to join, such as `building-the-blog`. Members share a page and feeds. |
| `position` | Integer menu and group position. Lower numbers appear first. |
| `static` | Set to `true` for standing-page placement with a custom type. An ordinary `type: page` already has this placement. |
| `source_credit.label`, `source_credit.url` | Name the input used to generate the page and optionally link to it. See [Source credits](themes.md#source-credits). |
| `theme.hints` | Optional mapping of presentation choices for the active theme. See [Theme hints in Markdown](#theme-hints-in-markdown). |
| `nav_hidden` | Set to `true` to omit this entry from all navigation groups while keeping its own page published. |
| `slug` | Overrides the final URL segment (otherwise derived from the file path). |
| `aliases` | Old/alternate URL paths that redirect here (e.g. after a rename). See [Redirects](#redirects-aliases). |
| `description` | Summary for feeds, `<meta name="description">` and `og:description`. |
| `tags`, `categories` | Lists for organisation/feeds. |
| `author` | The byline uses an `authors/<id>.yaml` id. Defaults to the first author, else "Anonymous". See [Authors & personas](personas.md). |
| `persona` | The hidden writing *voice* (a `personas/<id>.yaml` id) used by the agent; never shown. |
| `hero` | Banner image shown at the top of the post. A path, an Obsidian `"[[image.png]]"`, or a `"gen:<prompt>"` to generate one. See [Image generation](image-generation.md). |
| `image` | Preview/social-card image (`og:image` + index thumbnail). Accepts a path or a `"gen:<prompt>"`. |
| `hero_alt`, `image_alt` | Alt text for those images. Empty = decorative (`alt=""`); set it when the image carries meaning. |
| `hero_fit`, `image_fit` | How the image fills its box using CSS `object-fit`: `cover` (crop, default), `contain` (letterbox), `fill`, `scale-down`, `none`. |
| `hero_position`, `image_position` | Which part shows when cropping using CSS `object-position`, e.g. `top` or `50% 20%`. |
| `audio` | Spoken (TTS) reading of the post. Omit to follow the site default (on when a speech provider is configured); set `true`/`false` to force it. Needs `generation.speech`. See [Image & audio generation](image-generation.md). |
| `audio_file` | Attach a pre-recorded audio file (a path or `[[embed]]`) instead of generating one. Wins over `audio`. |
| `audio_voice` | Override the reading voice id (generated audio only); else the author's/persona's `voice`, else the site default. |
| `attachments` | Downloadable files shipped with the post (scripts, archives, datasets, PDFs…). A list of paths or `{path, label, feed}` mappings. See [Attachments (downloads)](#attachments-downloads). |
| `syndication` | URLs where this post also lives (e.g. a Mastodon/Bluesky copy you cross-posted). A list of absolute URLs, rendered as mf2 `u-syndication` "Also posted on…" links. The `colophon syndicate` ledger also feeds these automatically. |
| `syndicate` | POSSE control for `colophon syndicate`: `false` opts this post out; a list (`[mastodon]`) picks a subset of the environment's targets; absent = all of them. |
| `syndicate_text` | Optional custom blurb for the syndicated copy (else the driver derives one from the title/summary). |
| `lang` | Per-post language (BCP-47, e.g. `fr`), overriding the site `lang`. Emitted as `<html lang>`. |
| `glossary` | `false` turns off automatic [glossary](#glossary) decoration for this post; an explicit `<abbr>` still works. |
| `draft` | `true` keeps the post out of production builds (shown in preview/serve). |
| `publish` | Obsidian whitelist flag, honoured when a source sets `publish_required: true`. |
| `publish_after` | Embargo: not published until this time (ISO 8601, e.g. `2026-07-01T09:00:00Z`). |
| `predecessor` | The slug (or bare filename) of the post that *immediately precedes* this one in a series. See [Post series](#post-series). |
| `speech_profile`, `image_profile` | Pick a named generation profile for this post, overriding the environment. |
| `slides` | Enable a slide deck for the post or adjust how it splits into slides. |
| `webmentions` | Set to `false` to hide replies when the site displays webmentions. |
| `seo` | Override the title, description and image used in [link previews](seo.md). |
| `publications` | Publish variants of one post with different personas, slugs or dates. |
| `docs` | Set the position and other options for a versioned manual page. |
| `series` | Optional series **title**. Latest-wins: the newest post in the chain that sets it names the series. |

Slugs are normalised: each path segment is lower-cased and non-alphanumerics collapse to
single hyphens, so `Archive/My Post.md` → `archive/my-post`.

## Theme hints in Markdown

Use `theme.hints` to give a theme information about how to present an entry.
For example, a manual might use a short sidebar label while keeping the full
article title in search results. Put the hints in the YAML block at the top
of the Markdown file.

```markdown
---
title: Authors and writing personas
type: doc
group: writing
position: 20
theme:
  hints:
    label: Personas
    expanded: true
    layout: compact
    badges: [guide, beginner]
    navigation:
      section: Writing and editing
---

Choose an author to set the byline.
```

Colophon puts this entry in the `doc` and `writing` groups and uses
`position` to order it. The theme decides whether to use the shorter label,
open a section or render a compact layout. These names are examples. A theme
that ignores them renders the entry as usual. The site configuration still
chooses the active theme.

### Write hint values

- Nest a YAML mapping under `theme`, then `hints`. A literal key such as
  `theme.hints.label: Personas` is ignored.
- Choose simple keys such as `short_title` for easy template access. Values
  can be text, booleans, numbers, lists or nested mappings. Quote text such
  as `"false"` when you intend a string. Use `false` for a boolean.
- Omit the block when the theme defaults work. Missing or empty hints add
  no template data. A scalar or list in place of the hints mapping causes
  a frontmatter parse error.
- Treat hints as public. Any template with access to the entry can display
  them. Keep credentials and editorial notes out of this block.

### Read hints in a theme

| Context | Example expression |
| --- | --- |
| Entry or versioned manual page | `theme.hints.navigation.section` |
| Entry in a listing, including a group index | `item.theme.hints.layout` |
| Link in a group or navigation shortcut | `item.theme.hints.label` |

The variable `item` is the loop variable in these examples. A group descriptor
describes the collection itself. Each authored link in its `items` list carries
its own hints. Generated links may have none.

This [theme](themes.md) example opens a section when its current page
belongs to it or when the page requests expansion. A reader can still close
it with the native disclosure control.

```html
{% if groups.writing %}
<details{% if theme.hints.expanded or theme.hints.navigation.section == "Writing and editing" %} open{% endif %}>
  <summary>{{ groups.writing.title }}</summary>
  {% for item in groups.writing.items %}
    <a href="{{ item.href }}"{% if item.path == path %} aria-current="page"{% endif %}>
      {{ item.theme.hints.label|default:item.title }}
    </a>
  {% endfor %}
</details>
{% endif %}
```

Keep HTML escaping enabled for labels. For a style choice, compare the value
with a known option such as `{% if theme.hints.layout == "compact" %}` and
emit the corresponding class from the template. Colophon passes the data to
templates at build time. It adds no browser script or stylesheet for hints.

See [Groups and collections](groups.md) for membership and ordering rules.

## Page types

Colophon treats a dated entry as a post. It appears in the chronological list, feeds and tag pages. An undated entry such as About is a page and appears in the navigation menu.

Set `type` in the frontmatter to override this choice or give the entry a custom type.

```yaml
---
title: Side Projects
type: project        # a custom type; styled by a theme's project.html if it has one
---
```

- `type: page` makes a *dated* entry standing (nav, not feeds); `type: post` makes a *dateless*
  entry a listed post.
- A custom type (e.g. `project`) is listed like a post, but a theme can give it its own look.
  See [Themes → Page types](themes.md#page-types). This `type` is unrelated to `seo.type`
  (the schema.org type).

## Groups and tag subscriptions

See [Groups and collections](groups.md) for automatic memberships, navigation shortcuts,
item properties and a release changelog example.

To put an About page in the default menu, give it `type: page`. Add an integer
`position` to place it before unpositioned entries. Ties sort by title, then
newest date, then URL. To collect posts into a reading list, give each post the
same `group` in its Markdown frontmatter:

```yaml
---
title: Wiring the blog into the IndieWeb
date: 2026-06-22
group: building-the-blog
tags: [hardware, indieweb]
---
```

Readers can browse the group at `/groups/building-the-blog/`. Link to it from
another entry with `[[group:building-the-blog|Building the blog]]`.
Group indexes follow menu order. Group feeds put dated entries first, newest
first. Placing a post in a group keeps it on the blog index.

Each tag page also offers subscriptions. On `/tags/hardware/`, **This tag**
links to feeds for hardware posts and **All posts** links to the main blog feeds.
For RSS the two addresses are `/tags/hardware/rss.xml` and `/rss.xml`.
Groups and tags use the site's enabled feed formats.

Use the site's `groups` settings in `colophon.yaml` to name a group or control
its appearance in the directory. These settings apply to groups with members:

```yaml
sites:
  - id: main
    groups:
      building-the-blog:
        title: Building the blog
      navbar:
        listed: false
```

Standing pages automatically join `nav_pages`, which is hidden from the
directory by default. A hidden group's index and feeds remain accessible by URL.
See [Standing-page navigation](themes.md#standing-page-navigation) for custom menus
and the template variables available on group and tag pages.

## Post series

Set `predecessor` on each new instalment to link it to the previous one. Colophon adds the part number and links to neighbouring posts throughout the series.

```yaml
---
title: "Building a Widget, Part Two"
date: 2026-06-11
predecessor: building-a-widget-part-one   # the post just before this one
---
```

- **`predecessor:`** pins the slug (or bare filename, resolved like a `[[wikilink]]`) of the
  immediately preceding post. It's a single linear chain. A post is in at most one series.
- **`series:`** is the optional title. It's **latest-wins**: the name is taken from the *newest*
  post in the chain that sets it; if no member sets it, the series is untitled.

When you publish Part Two, Colophon adds the forward link to Part One on the next build. You can leave Part One untouched. Readers see the series in chronological order with the current post highlighted.

Themes get per-post variables (`series_name`, `series_total`, `series_index`,
`series_parts`, `series_prev`, `series_next`) for series of two or more posts
and a `series` flag on each post-list item. The bundled **press** theme shows the series in the
left rail and marks series entries on the index; other themes can adopt the variables.

`colophon doctor` warns (without failing) when a `predecessor:` doesn't resolve to a known post,
when the links form a cycle, or when two posts name the same predecessor (a branch).

## Markdown support

Colophon supports [GitHub Flavored Markdown](https://github.github.com/gfm/), including tables, strikethrough, task lists and autolinks. Headings get automatic IDs, so you can link to `## My Heading` with `#my-heading`.

### The raw-block contract (progressive enhancement)

Rich blocks are rendered as **semantic HTML that carries its raw source as text**, tagged by
type. colophon itself loads **no JavaScript** for these blocks. A theme then
chooses how to present each block: a no-JS/minimal theme shows readable raw text; the default
theme upgrades it with [highlight.js](https://highlightjs.org/),
[KaTeX](https://katex.org/) and [Mermaid](https://mermaid.js.org/).

| You write | colophon emits | Enhanced by |
|-----------|----------------|-------------|
| ` ```go … ``` ` | `<pre><code class="language-go">…</code></pre>` | a syntax highlighter |
| ` ```mermaid … ``` ` | `<pre class="mermaid">…</pre>` | Mermaid |
| `$E=mc^2$` (inline) | `<span class="math math-inline">E=mc^2</span>` | KaTeX |
| `$$ … $$` (display) | `<div class="math math-display">…</div>` | KaTeX |
| `> [!note] Title` … | `<div class="callout callout-note">…</div>` | CSS only (no JS) |
| `> [!quote] Attribution` … | `<figure class="pullquote"><blockquote>…</blockquote><figcaption>…</figcaption></figure>` | CSS only (no JS) |

Notes:

- **Maths** is matched on a single line. A currency heuristic leaves prose like `$5 and $10`
  alone. The LaTeX source is preserved verbatim, so it is readable even without KaTeX.
- **Callouts** use Obsidian syntax with a blockquote whose first line is `[!type] Optional
  Title`. The body is normal Markdown. Types map to colours via CSS classes
  (`note`/`info`, `tip`/`success`, `warning`, `danger`, `example`, …).
- **Pull-quotes** are the `[!quote]` callout type. They render as a semantic `<figure>` with
  the text after `[!quote]` as the attribution `<figcaption>` (omit it for an unattributed
  quote). The **press** theme styles this as a large display epigraph; other themes can target
  `.pullquote`. Plain blockquotes (`>` without `[!quote]`) are unchanged.
- **Mermaid** uses the diagram source as the element's text, so it degrades to a readable
  description without the library.

> [!tip] Try the blocks in your own theme
> Run `colophon serve --showcase` and open the showcase page to compare the Markdown with the result. The examples live in the binary and leave your content directory untouched.

### Links, wikilinks and images

- Standard Markdown links and images work as usual.
- **Wikilinks** resolve across every source at build time. A vault note can link to a post
  in `content/` and vice versa: `[[note]]`, `[[note|alias]]`, `[[note#heading]]`. An
  unresolved link degrades to plain text rather than breaking.
- Follow a tag to `/tags/<tag>/` to see all posts with that tag.
- **Embeds** (`![[image.png]]`, `![[image.png|alt]]`) resolve attachments vault-wide and are
  copied next to the page.
- `![](relative.png)` images are copied beside the page so the relative `src` resolves;
  external (`https://…`) images are left untouched.
- **Generated images**. `![alt](<gen:a prompt here>)` produces the image with an AI provider
  and caches it. Wrap the prompt in `<…>` when it contains spaces. See
  [Image generation](image-generation.md).
- **Video & audio embeds**. An image embed whose target is a media file renders as a player,
  not a broken image. `![A short demo](demo.mp4)` becomes a `<video controls>`; `![](clip.mp3)`
  becomes an `<audio controls>`. The file is copied/routed exactly like an image (so object
  storage works the same), and the embed's alt text becomes the player's `aria-label`. See
  [Embedding video and audio](#embedding-video-and-audio).

### Images and object storage

By default images are co-located with the page and served relatively. A site can **route**
images (or any path glob) to an object store (e.g. Cloudflare R2) instead. See the publisher
configuration. When routing is active the build rewrites those image URLs to the store's
public base, so the page references `https://assets.example.com/…` while the bytes are
uploaded to the store rather than your HTML host.

### Embedding video and audio

There is **no new syntax**. Use the markdown image embed you already know, pointing at a media
file. colophon recognises the extension and renders a player instead of an `<img>`:

```markdown
![A short demo](demo.mp4)     <!-- → <video controls>, with the alt as its aria-label -->
![[demo.mp4]]                  <!-- Obsidian embeds work too -->
![](interview.mp3)            <!-- → <audio controls> -->
```

- **Video**: `.mp4`, `.webm`, `.mov`, `.m4v`, `.ogv`. **Audio**: `.mp3`, `.m4a`, `.aac`,
  `.oga`, `.ogg`, `.wav`, `.flac`, `.opus`.
- The file is discovered, copied beside the page, and **routed to object storage** exactly like
  an image, including when you host it on R2.
- A direct **external** file URL plays too (e.g. `![](https://cdn.example.com/clip.mp4)`); it is
  left untouched and not copied.
- This is independent of `audio_file:`/`audio:`, which attach a single *podcast-style reading* of
  the whole post (with the themed player and feed enclosure). Inline embeds are just media in the
  body.

> Big files belong in object storage or a CDN, not your Git host. Route a `**/*.mp4` glob to R2
> (see the publisher config) and the embed URL is rewritten automatically.

### Pauses in generated narration

Use a hidden comment between spoken words to give the listener a moment before the next instruction.

```markdown
Unlock the vault. <!-- tts:pause 750ms --> Then sign in.
```

This requests three quarters of a second of silence. Bare numbers mean milliseconds: `<!-- tts:pause 73 -->` requests 70 ms after rounding.
Use zero to disable the cue or a positive duration up to 3 s. Colophon also adds pauses between paragraphs, around headings and between list items by default.
Set `generation.speech.transcript.structural_pauses: false` to keep only the pauses you
write yourself. Readers see ordinary prose, and speech models without timed-pause support
receive ordinary prose too. Set individual defaults under `generation.speech.transcript.pauses`. See [Narration pauses](image-generation.md#narration-pauses)
for timings, supported models and recording reuse.

### Attachments (downloads)

List downloadable files in frontmatter and colophon copies/routes them like images and renders a
**Downloads** block on the post. Each entry is either a bare path or a `{path, label, feed}`
mapping:

```yaml
---
title: Release Notes
attachments:
  - changelog.txt                                   # label defaults to the file name
  - { path: build.sh, label: "Build script", description: "Sets up the toolchain", show_source: true }
  - { path: dataset.zip, label: "Dataset", description: "Raw measurements", feed: true }
---
```

- Paths resolve **relative to the post** (same rules as an image embed); `[[embed]]` works too.
- `label` sets the link text (defaults to the file name); `description` adds a one-line note
  beneath it. The file's **size** and a short **filetype** badge (ZIP, PDF, MP4…) are shown
  automatically.
- `show_source: true` adds a **View source** link for a local UTF-8 text file up to 4 MiB.
  The source page works without JavaScript and links to the original download.
- For local attachments, `content_type` overrides the inferred media type in feeds and local preview.
  Set `disposition: inline` to open the file or `disposition: attachment` to download it.
  An optional `filename` suggests a basename and defaults the disposition to `attachment`.
  For example, `{ path: measurements.dat, content_type: text/csv, filename: results.csv }`
  downloads the original bytes under the suggested name. Preview serves these headers on GET and HEAD.
  S3-compatible stores and R2 set the headers on each object. Cloudflare Pages uses asset
  metadata and deployment header rules. When a hostname-specific operator rule controls an
  attachment’s disposition on another host, the generated disposition rule applies only to
  the configured public hostname. The command publisher includes the headers in its
  manifest. For local and Git exports, configure the host using the public paths in
  `.well-known/colophon-attachment-headers.json`.
  If an S3 or R2 upload ends before the store confirms its result, Colophon keeps its pending
  tracking marker for later reconciliation. To retire an abandoned marker for an attachment
  that now uses default headers, pause publishes to the bucket and complete a full publish
  with the desired configuration. Then remove the corresponding `pending` marker under
  `.well-known/colophon-attachment-state/<sha256-of-output-path>/` before resuming publishes.
- `feed: true` also lists the file as a feed enclosure/attachment (see below). Without it, the
  file is downloadable on the page but stays out of the feeds.
- Posts with attachments get a small paperclip marker in the listing (alongside the audio
  speaker), in the press and contrib themes.

**Attachments in feeds.** A post's audio reading and any `feed: true` attachment are emitted to
the syndication feeds so podcast/feed clients can fetch them:

- In **JSON Feed**, every item appears in `attachments` (multiple allowed).
- In **Atom**, each is a `<link rel="enclosure">` (multiple allowed).
- **RSS** carries a single `<enclosure>` per the spec: the audio reading wins, else the first
  `feed: true` attachment.

### Slide decks

A post can be projected into a **themed slide deck** published at `…/<slug>/slides/`, linked from
the post's Downloads box, and flagged with a slides marker in the listing (alongside the audio and
attachment markers). It's **derived** from the post: headings become slides (or bullets), prose
becomes speaker notes, and other blocks render on the slide. With JavaScript it's a keyboard/swipe
presentation (<kbd>P</kbd> = presenter notes, <kbd>F</kbd> = fullscreen); with JS off the same file
reads as a long-form document.

Set the site default in `colophon.yaml` (`slides.enabled`), then opt a post in or out:

```yaml
---
title: A Short Talk
slides: true                 # or the block form below
# slides:
#   enabled: true
#   split: [h2]              # slide boundaries (a list). default: every heading.
---
```

- **`split`** lists the boundaries: `h1`–`h6`, `hr`, `splitslide`, the block kinds `image`/`table`/
  `code`/`math`/`diagram`/`audio`/`video`, and `text:<match>` (split before a block whose text begins
  with the match). The default splits on every heading; narrow it (e.g. `[h2]`) to fold deeper
  headings into bullets.
- The post's `slides:` **overwrites** the site default by key (it does not deep-merge): a key you set
  replaces that value, keys you omit inherit.
- A site-wide `slides.enabled: true` applies to **listed content** (posts and custom types); standing
  **pages** (About, etc.) don't get a deck from the default. They opt in with their own `slides: true`.
- An **environment** can override the site default (`slides: { enabled, split }` under the environment),
  e.g. decks **on in preview, off in production**.
- Three inline markers mirror the `<tts>` family: `<splitslide>` forces a break, `<slide>…</slide>`
  makes one verbatim slide, and `<noslide>…</noslide>` stays in the post but is kept out of the deck.

### Multiple languages (translations)

Publish the same post in several languages. Enable the languages on the site, then add a translation
with a `.<lang>.md` filename:

```yaml
# colophon.yaml
sites:
  - lang: en                 # the default language (stays at the normal URL)
    languages: [en, es, fr]  # the languages you publish in
```

```
content/posts/my-post.md       → English   →  /posts/my-post/
content/posts/my-post.es.md    → Spanish   →  /es/posts/my-post/
content/posts/my-post.fr.md    → French    →  /fr/posts/my-post/
```

- Translations are linked by their **base slug** (`my-post`); each can set its own `title`,
  `description`, hero, even `slug`. The default language stays at the normal path; others are
  published under a **`/<lang>/`** prefix.
- Every translation emits **`hreflang` alternates** (plus `x-default`) so search engines serve the
  right language, and the **press** theme shows a **language selector** in the post header.
- A small, dismissible banner offers a reader their preferred language (from the browser) when the
  post is available in it. Readers choose whether to switch.
- Each translation is a normal post, so it gets its own spoken reading, feeds, glossary and deck.
- Syndication targets each accept one language, so the Spanish account gets the Spanish post and the
  English account the English one. See [Syndication → Multi-language sites](syndication.md#multi-language-sites-one-target-per-language).
- A `.<lang>` is only treated as a language when `<lang>` is in `languages`. A file like
  `my.notes.md` is unaffected.

### How file references resolve

Two kinds of reference resolve differently:

- Colophon looks for post images, embeds, `hero` and `image` in the post’s own source. For a Markdown folder it starts beside the post. For Obsidian it checks the scan roots and vault.
- For an author’s `avatar`, Colophon checks each content source and finally the project root. That means `avatar: assets/me.png` can refer to a file shared by several sources.

`colophon doctor` dry-resolves every *defined* reference through the same machinery and warns when
one can't be sourced (a likely broken link). An *undefined* reference is fine. It just means none
was wanted. `data:`/`http(s)://` references always pass through untouched.

## Redirects (aliases)

When you rename a post (or want short links), list the old paths in `aliases:` so the old URLs
keep working:

```yaml
---
title: A Renamed Post
slug: renamed
aliases:
  - old-name            # /old-name/        → /posts/renamed/
  - 2020/legacy-post    # nested paths fine
---
```

Each alias is normalised like a slug (lower-cased, non-alphanumerics → hyphens, `/` kept). For
each, the build emits:

- a **meta-refresh stub** at `<alias>/index.html` → the post (works on *any* static host),
- a line in a root **`_redirects`** file, and
- a root **`.nojekyll`** (so GitHub Pages serves the stubs and the `_search/` index).

How that becomes a redirect depends on the host: **Cloudflare Pages, Netlify and GitLab Pages**
read `_redirects` and serve a real **301**; **S3 static-website** hosting gets a 301 too (colophon
sets the object redirect header on publish); plain object stores (R2, bare S3/MinIO) and GitHub
Pages fall back to the client-side meta-refresh stub. Either way the old URL resolves.

**Collisions** are resolved deterministically with a warning: an alias that matches a real page is
ignored (the page wins), and if two posts claim the same alias the newest wins.

## Glossary

Drop a `glossary.yaml` (term → definition) at the project root and colophon publishes it as
`glossary.json`; a JS-enabled theme then **automatically** decorates the first occurrence of
each term in your prose with an accessible pop-over (a "dictionary stanza" with the term and
its definition). It is never rendered as a page, and it degrades gracefully. The text-only
theme just shows the words plain.

```yaml
# glossary.yaml
API: "Application Programming Interface. The contract one program exposes for another to call."
SSG: "Static Site Generator. Renders content into static HTML served as-is."
```

Ordinary prose needs no extra markup. When you *do* want control over a specific word, three
controls are available (the syntactic sugar):

| You want… | Write… | Effect |
|-----------|--------|--------|
| Turn the whole post off | `glossary: false` in frontmatter | No automatic matching. Explicit `<abbr>` forces still work. |
| **Force** a specific word | `<abbr>API</abbr>` | Always decorated, even mid-post or in an opted-out post, using the same `<abbr>` auto-match produces. An `<abbr title="…">` you write yourself is left alone. |
| **Suppress** one word | `<noabbr>Go</noabbr>` | That occurrence is left plain (use it when a term is also a common word). The mirror of `<abbr>`. |

Decoration always skips code, links, headings, your own `<abbr title="…">` and anything inside
`<noabbr>`, and only the **first** occurrence of a term is auto-decorated, so a post is never
peppered with repeats.

## Sources

- **`md-dir`** reads a directory of Markdown files (default: `content/`).
- **`obsidian`** reads an Obsidian vault, read in place. By convention it publishes only notes
  with `publish: true` (unless the source sets `publish_required: false`), derives a missing
  title from a leading `# heading` or the file name, and a missing date from the file's
  modified time.

Multiple sources are merged into one site; deletions and renames flow through the build's
reconciliation, so the output always matches the inputs.
