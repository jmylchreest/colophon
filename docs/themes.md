---
group: sidebar
position: 300
theme:
  hints:
    label: Themes
    section: Shape your site
---

# Themes

To try a different look, change the `theme` field in your site entry and run `colophon serve --showcase`. Open the showcase link to see how the same article looks with photographs, code, tables and audio.

Press is the default. Choose `little-internet` for a warm paper background, violet ink and self-hosted fonts. Choose `minimal` for plain text without JavaScript or web fonts. It displays the [source of rich blocks](content.md#the-raw-block-contract-progressive-enhancement).

More themes (`flux`, `signal`, `obsidian`) live in [`contrib/themes/`](#community-themes-contribthemes)
and are installed by copying them into your project.

## Selecting a theme

Set a theme for the whole site or try a different one in a single environment. Here the production site keeps its usual theme while the text preview uses Minimal.

```yaml
sites:
  - id: main
    theme: default        # site default

environments:
  - name: production
    # inherits theme: default
  - name: text
    theme: minimal        # this environment builds with the minimal theme
```

Precedence: **environment `theme` > site `theme` > `default`**. Build or serve an environment
to see its theme:

```sh
colophon build --env text     # builds public/ with the minimal theme
colophon serve                # serves every environment, each with its own theme
```

## Per-entry presentation

Read `theme.hints` on the current page and `item.theme.hints` on an entry in a listing or menu. Document the keys your theme recognises and provide defaults for entries without hints. See [Theme hints in Markdown](content.md#theme-hints-in-markdown) for YAML and template examples.

## Audio player

The Press page template includes `{% include "components/audio.html" %}`. Little Internet inherits it. Use that partial once when replacing the page body if you want to reposition the player. It renders only when the page carries a recording. Inherit `layouts/press.html` to keep the player script and native controls fallback.

See [Text-to-speech and audio players](text-to-speech.md) for an example with a transcript.

## Colour preference

Little Internet shows the active colour on a folded page. Choose **Light** or **Dark** to save a preference. The computer icon beside the arrow is dimmed while the colours match. When your choice differs from your device, the icon lights up. Press it to clear the saved choice and follow your device again.

Use the arrow keys to move through the open dropdown, Enter to select and Escape to close. With reduced motion enabled, the choices appear immediately. Press offers the same preferences as three radio buttons.

For custom navigation, include `{% include "layouts/appearance-head.html" %}` in the document head and `{% include "layouts/appearance.html" %}` in the navigation.

Override `layouts/appearance.html` in a project theme to change the presentation. To use the original Press selector, put `{% include "layouts/appearance-radios.html" %}` in that override. Both presentations use the shared Press preference and system detection.

### Matching illustrations to theme colours

All built-in themes supply light and dark recipes. Try the
[enamel kettle example](image-generation.md#one-enamel-kettle-three-palettes)
with `?variants=all`. Press, Broadsheet, Gazette and Little Internet follow
the appearance menu. Minimal uses the browser's colour preference.

A local theme with `base: little-internet` inherits the recipes. Import
`little-internet.css` from your `style.css` to keep the colour bindings.
Override `--cover` for the background or `--print-dark-ink` for dark outlines.

Declare the meaning of each ink once in `theme.yaml`. Colophon reads the
colours from your theme's `style.css` at build time. Choose roles that can
change independently. For example, a sky and a sheet of paper need separate
source colours if only the sky will turn dark.

```css
:root { --cover: #FFDB69; --stroke: #231834; --paper: #FFF7E1; }
[data-theme="dark"] { --cover: #1B152A; --stroke: #4D445D; }
[data-theme="forest"] { --cover: #C5E8B6; --stroke: #163723; }
```

```yaml
image:
  variants:
    default: light
    roles:
      sky: "var(--cover)"
      ink: "var(--stroke)"
      paper: "var(--paper)"
    recipes:
      light: {}
      dark: {strength: 1, contrast: 0.8}
      forest: {}
```

Each recipe inherits the root colours and reads overrides from its matching
`data-theme` selector. For ten palettes, add seven more named selectors and
seven matching recipe entries. Each entry can be as small as `dawn: {}`.
The number of palettes is independent of the number of inks. This example
uses three masks for one master drawing, even with ten palettes. Each extra
edition costs local rendering time and storage. To limit a page to the
default plus two editions, use `hero: "gen:A mailbox?variants=dark,forest"`.

Only light and dark follow the device preference. Press's built-in menu
offers those choices and System. For a custom menu using Press's
`appearance.js`, set `document.documentElement.dataset.theme = "forest"`
to switch CSS and generated pictures together. Adding recipes alone does
not add menu items. When using `light-dark()` for a custom name, set
`scheme: light` or `scheme: dark` in the recipe to select a branch.

`strength` controls the colour shift. `contrast` controls how much original
dark ink returns near pale areas after recolouring. Both range from 0 to 1.
Inspect fine lines against both backgrounds before overriding contrast.
A dark stroke on pale paper can recover definition while the same stroke
on dark grass stays lighter. Nearby highlights can also darken hatching.
Changing a target recipe reuses the saved masks and master. Changing the
default colours changes the generation prompt.

See [image variants](image-generation.md#named-image-variants-and-palette-correction)
for supported CSS expressions, site overrides, custom templates and caching.

Defining recipes leaves ordinary images unchanged. A site opts in with
`sites[].image_variants.enabled: true`, a project with
`generation.image.variants.enabled: true`, or an image with `?variants=all`
or a list of names. A theme cannot opt a site in. Active variants use
`auto` by default. Set `image.variants.tuning: manual`
to opt out. A standalone palette keeps manual defaults.
Read [choosing a tuning strategy](image-generation.md#choosing-a-tuning-strategy)
for recipe overrides and how to inspect the decision in a sidecar.
[Edge trimming](image-generation.md#trimming-the-edges-of-a-print) can remove
stray paper marks or crop a fixed number of pixels from each edge.

See [when Colophon calls the image provider](image-generation.md#when-does-colophon-call-the-image-provider)
before changing shared CSS tokens. [Local edition controls](image-generation.md#tuning-a-local-edition)
cover exterior grain, shadow density and interior colour. You can enable
them later using the masks saved alongside each master.

## Inspecting and ejecting themes

```sh
colophon themes list            # default, minimal, press
colophon themes eject minimal   # copies the built-in into themes/minimal/ to edit
colophon themes eject default   # full default theme, incl. its vendored libraries
```

Eject a theme to edit its files in `themes/<name>/`. Files in this folder take precedence over the built-in copies. Use `--force` only if you intend to overwrite your changes. An overlay such as Press inherits files from its base, so Colophon writes only the files the overlay supplies.

## Supplying your own theme

Put files under `themes/<name>/` in your project root and set `theme: <name>` (or eject one
to start from). Files there **override the built-in default per file**, so you only write
what you want to change:

```
themes/
  mytheme/
    page.html      # overrides the post template
    style.css      # overrides the stylesheet
    logo.svg       # a new static asset, copied to the output root
```

An unknown theme name with no `themes/<name>/` directory falls back to the `default` theme.

### Base themes (inheriting another theme)

For a project theme named `journal`, set `theme: journal` on the site and create
`themes/journal/theme.yaml` with these settings.

```yaml
base: little-internet
trim_vendor: true
```

Your files take precedence over the named built-in theme and its parents.
Without a base, a new project theme inherits the underlying default templates.
A directory named after a built-in theme overrides that theme by file.
A project base must name an embedded theme.

To customise the palette, start your `style.css` with `@import url("little-internet.css");`.
Replace `components/brand.html` for your logo. Press and Little Internet share
header, search, menu, feeds, byline and contents templates. For a custom home
page, extend `layouts/listing.html` and override the `listing` block. Include
`components/listing.html` for archive pages you want to keep unchanged.

The optional `trim_vendor` setting omits unused Mermaid, KaTeX and highlight.js
directories based on references in generated HTML, including slides. Leave it
off if your own scripts load these libraries dynamically. Versioned manuals
keep all three libraries.

### Favicons

Set `favicon: art/icon.svg` on the site, relative to the project root. Preview
and production builds copy it to `favicon.svg` and link it from the theme.
PNG and ICO files retain their extensions. Without this setting, the theme's
`favicon.svg` is used when present.

### Community themes (`contrib/themes/`)

The colophon repo ships extra themes under `contrib/themes/` that are **not** baked into the
binary. To use one, copy it into your project and select it:

```sh
cp -r contrib/themes/flux myblog/themes/flux
# then, in colophon.yaml:  theme: flux
```

Because on-disk themes inherit `default`, a contrib theme only carries its own templates and
`style.css`; the vendored libraries and fonts come from the built-in `default` at build time.

### Theme files

| File | Role |
|------|------|
| `page.html` | Renders a single entry (post or page). The default for every page type. |
| `index.html` | Renders the site index (post list). |
| `<type>.html` | *Optional.* Renders entries of page type `<type>` (e.g. `project.html`); falls back to `page.html`. See [Page types](#page-types). |
| `favicon.svg` | Default site icon (override per-site with `favicon:` pointing at a project file). |
| `theme.yaml` | *Optional.* Theme metadata includes a `description`, and `image.genai.system_prompt` (the house style for [generated images](image-generation.md#house-style-theme-system-prompt)). Not copied to the output. |
| *anything else* | Any non-`.html` file is copied verbatim to the output root (CSS, JS, fonts, images). |

Static assets keep their relative path: `themes/mytheme/vendor/app.js` is written to
`/vendor/app.js` and referenced as `{{ base_path }}vendor/app.js`.

### Page types

By default, a dated entry is a post and appears on the index, in feeds and on tag pages. An undated entry is a page and appears in the navigation menu.
An author can override this with a `type:` in frontmatter (see
[Authoring → page types](content.md#page-types)), including custom types like `project`.

Every type uses `page.html` by default. To change how one type looks, give it its own template or add a condition to the shared template.

**1. A dedicated template.** Add `themes/<theme>/<type>.html`. An entry of that type renders
with it; any type without its own file falls back to `page.html`. The file is an ordinary
single-entry template and receives the **same variables as `page.html`** (see the table below).
For example, to give `type: project` entries a bespoke layout:

```html
{# themes/mytheme/project.html renders entries with `type: project` #}
<!doctype html>
<html lang="{{ lang }}">
<head>
  <meta charset="utf-8"><title>{{ meta_title }}</title>
  <link rel="stylesheet" href="{{ base_path }}style.css">{{ seo_head|safe }}
</head>
<body>
  <article class="project">
    <h1>{{ title }}</h1>
    {% if image %}<img class="project-shot" src="{{ image }}" alt="{{ title }}">{% endif %}
    {{ content|safe }}
    {% if tags %}<footer>{% for t in tags %}<a href="{{ t.url }}">{{ t.name }}</a> {% endfor %}</footer>{% endif %}
  </article>
</body>
</html>
```

**2. Branch inside `page.html`**. The `page_type` variable holds the resolved type, so one
template can switch on it without a separate file:

```html
{% if page_type == "project" %}
  <span class="badge">Project</span>
{% elif page_type == "page" %}
  {# a standing page, so you can hide the date/reading-time line #}
{% else %}
  <time>{{ date }}</time> · {{ read_time }} min
{% endif %}
```

**Placement.** A custom type is *listed* (post-like) by default; the built-in `page` is the default
*standing* (nav) type. So `type: page` makes a dated entry standing (it appears in `nav_pages`,
not in the index list or feeds), and `type: post` makes a dateless one listed. You don't render
the nav/list yourself per type. The build routes entries into `nav_pages` (standing) vs `pages`
(listed) for you; your per-type template only styles the single entry.

### Standing-page navigation

See [Groups and collections](groups.md) for the complete list of group keys,
shortcuts, descriptor fields and listing item properties.

Loop over `nav_pages` in any entry or listing template to place the menu in a header,
sidebar or footer. Each link has a title and a URL that includes the site's base path.
Entries without a date or explicit type are standing pages by default. Set `type: page` to include a dated entry.

Declare a static page and its menu position in its Markdown frontmatter:

```yaml
---
title: About
type: page
position: 20
---
```

Lower integer positions come first, followed by pages without a position.
Pages sharing a position sort by title in case-sensitive lexical order, then by
frontmatter date (newest first), then by URL. Unpositioned pages use the same
tie-breakers. Set `nav_hidden: true` to publish a static page outside the menu.

For a named group, declare a custom type and mark it static:

```yaml
---
title: About
type: topbar
static: true
position: 20
---
```

```html
{% for page in groups.topbar.items %}
  <a href="{{ page.url }}">{{ page.title }}</a>
{% endfor %}
```

Entry and listing templates receive a group descriptor for each lowercase group name.
Use its `items` list to iterate members.
Groups use the same ordering as `nav_pages`. Both listed and static entries
join their custom type’s group. Set `group: navbar` on any entry to
include it in the navbar as well. The template shortcuts `nav_bar` and `top_bar`
refer to `groups.navbar.items` and `groups.topbar.items` respectively.
Every visible standing page automatically joins `nav_pages`. The template variable
`nav_pages` is shorthand for `groups.nav_pages.items`. Explicit membership is
additive: a standing page with `group: navbar` appears in both menus, and a post
with `group: nav_pages` joins the existing dropdown. Each entry appears once per
group, even if its type and explicit group have the same name.

User group names live under `groups`. For instance, `group: pages` creates
or joins `groups["pages"]`. The home template’s top-level `pages` still
contains chronological post cards, and tag and author listings get their own
filtered cards. Posts keep their place on the blog index and in the main feed when they join a group.

The standard themes link to the group directory at `/groups/` from the home
page. The directory omits the built-in nav_pages group by default. On a site, set `groups.nav_pages.listed: true` to include it or set `listed: false` for another group. Set `groups.navbar.title` to give that group a reader-facing title. Templates can use `groups.navbar.listed` and `groups.navbar.count`. Directory visibility affects discovery only. Each nonempty group has an index in menu order. For example,
`[Navbar](/groups/navbar/)` links to the navbar on a root-hosted site.
Group names use lowercase URL slugs (`nav_pages` becomes `nav-pages`).
Both levels use the listing template with `group_index` set to true.

Use `[[group:navbar|Browse the navbar]]` in Markdown to resolve a group
under the current site mount. Templates can use `groups.navbar.href`
directly in a link, `groups.navbar.path` for its mount-relative path,
and `groups.navbar.permalink` for its absolute URL. Its `items` are
ordered menu links with the same three properties. Its `feeds` lists the
configured formats with a label and href.

Each populated group publishes subscriptions under its index path, for example
`/groups/navbar/rss.xml`, `atom.xml` and `feed.json` in that directory.
Membership changes and menu reordering preserve those addresses. Entry IDs
use the original content permalinks across feeds. Dated members appear newest
first, followed by undated members in menu order. Renaming the group slug
changes its subscription URLs.

A theme can provide `topbar.html` for these pages. Otherwise they use the
standing layout. Custom types without `static: true` retain post placement.

Standing entries use `layouts/standing.html`, which extends the theme's
`page.html`. The bundled themes leave the `standing_navigation` block empty.
Override it to render previous and next links, a disclosure menu, or a
JavaScript-enhanced popup. The optional `previous_page` and `next_page` values
each provide a title and URL. Use `site_nav` to render the theme menu including
the Groups directory. Tag pages advertise tag-specific feeds and provide subscription links for both the tag and the whole blog. For example, `/tags/hardware/rss.xml` contains the posts listed at `/tags/hardware/`. Themes can iterate over `tag_feeds` and `blog_feeds`, each containing a label and href per configured format. Group indexes
advertise the group's feeds.

## The templating language

Templates are [pongo2](https://github.com/flosch/pongo2) templates with Jinja2/Django syntax.

- `{{ value }}` prints a value (HTML-escaped by default).
- `{{ value|safe }}` prints pre-rendered HTML **without** escaping, as required for `content`,
  `feed_head` and `seo_head`.
- `{% if x %}…{% elif y %}…{% else %}…{% endif %}` and `{% for item in list %}…{% endfor %}`.
- Filters chain with `|`, e.g. `{{ title|default:site_title }}`, `{{ tags|length }}`.
- `{# comment #}` (keep it on one line because pongo2 rejects a newline inside `{# … #}`).

> **Always prefix internal links with `{{ base_path }}`** (`{{ base_path }}style.css`,
> `{{ base_path }}{{ p.url }}`). `base_path` makes the theme work whether the site is served
> from `/` or a sub-path.

## Template variables

Use `manual_versions` to link to other versions of the manual. Each entry has a `label`, `url`, `branch`, `current` and `overview`. On a manual page, the link points to the same article when available. If the article is missing, `overview` is true and the link opens the version’s home page. Shared guides and listings link to each version’s home page.


### `page.html` (a single post)

| Variable | Description |
|----------|-------------|
| `site_title` | The site title. |
| `title`, `date`, `description` | Post metadata (`date` is a date; may be empty). |
| `meta_title` | Pre-resolved `<title>` text (SEO title → title → site title). |
| `content` | The rendered post HTML. Output with `{{ content\|safe }}`. |
| `base_path` | URL prefix for internal links (always starts and ends with `/`). |
| `base_url` | Absolute site root, for canonical/social URLs. |
| `feed_head` | `<link rel="alternate">` feed-discovery tags. Output with `{{ feed_head\|safe }}`. |
| `seo_head` | Full SEO `<head>`: canonical, robots, Open Graph, Twitter, JSON-LD. `{{ seo_head\|safe }}`. |
| `analytics_head` | Analytics provider markup (statsfactory beacon and/or GA loader). Output once before `</body>` with `{{ analytics_head\|safe }}`. Empty when the site configures no analytics. See [Analytics](#analytics). |
| `glossary_head` | Glossary styles + decorator `<link>`/`<script>`. Output once before `</body>` with `{{ glossary_head\|safe }}`. Empty unless the page uses a glossary term. See [Glossary](#glossary). |
| `lang` | The page's BCP-47 language tag. Put it on `<html lang="{{ lang }}">`. |
| `favicon` | Favicon filename, or empty. |
| `hero` | Hero banner URL (page-relative, or absolute when routed), or empty. |
| `hero_alt`, `hero_style` | Hero alt text, and a ready `object-fit`/`object-position` style string (may be empty). Use as `alt="{{ hero_alt }}"`{% if hero_style %} `style="{{ hero_style }}"`{% endif %}. |
| `image`, `image_abs` | Preview image href; absolute preview URL for `og:image`. |
| `image_alt`, `image_style` | Card-image alt text and `object-fit` style (the index list items carry `image_alt`/`image_style` too). |
| `tags` | List of `{name, url}` pairs for linked tag chips. Prefix nothing; `url` is ready to use. |
| `category` | Primary category string (first category, else first tag, else empty). |
| `read_time` | Estimated reading time in whole minutes (integer). |
| `toc` | List of `{level, id, text}` headings, for a table of contents. |
| `page_type` | The resolved page type (`post`, `page`, or a custom value) for branching within a shared template. |
| `draft`, `embargoed`, `embargo_until` | Preview-only flags for not-yet-public posts. |
| `has_code`, `has_math`, `has_mermaid` | True when the post uses that block type. Load the matching library only when set. |
| `author_name`, `author_initials`, `author_bio`, `author_url`, `author_avatar` | Author h-card fields for the byline (empty when unset). `author_avatar` is a ready-to-use `src`: a file-path avatar is published to `/assets/<name>` and emitted root-anchored (or as the object-store URL when routed); `data:`/`http(s)://` and `gravatar` avatars resolve to a URL that passes through. |
| `has_audio`, `audio`, `audio_type` | True when the post has an audio reading (recorded or generated TTS); `audio` is its URL and `audio_type` its MIME. See [Audio, video & downloads](#audio-video--downloads). |
| `audio_listen`, `audio_play`, `audio_pause` | Localised player UI strings (figcaption + play/pause aria-labels), in the page's language. Present only when `has_audio`. |
| `has_attachments`, `attachments`, `attachments_html` | Downloads. `attachments_html` is a ready-to-drop-in, no-JS block (`{{ attachments_html\|safe }}`); `attachments` is the structured list of `{url, label, description, name, type, type_label, size, bytes, source_url, view, filename}` entries if you'd rather build your own. `has_attachments` is the flag. See [Audio, video & downloads](#audio-video--downloads). |
| `mentions_enabled`, `has_mentions`, `mentions`, `mentions_html`, `mentions_attrs`, `mentions_src` | Webmentions (replies/likes/reposts). What's populated depends on the site's `display.mode`. See [Webmentions](#webmentions-responses). |
| `has_syndication`, `syndication`, `syndication_html` | "Also posted on…" links from the post's `syndication:` frontmatter (absolute URLs). `syndication_html` is a no-JS drop-in of mf2 `u-syndication` links (`{{ syndication_html\|safe }}`, empty when none); `syndication` is the raw URL list to build your own. |

### `index.html` (the post list, and per-tag pages)

| Variable | Description |
|----------|-------------|
| `lang`, `site_title`, `base_path`, `base_url`, `feed_head`, `favicon`, `analytics_head` | As above. (Listing pages carry no prose, so no `glossary_head`.) |
| `heading` | Page heading. This is the site title on the home page, or `Tagged “<name>”` on a tag page. |
| `tagline` | The site's optional `tagline:`, for a hero lede under the title. Empty when unset. Guard with `{% if tagline %}`. |
| `seo_head` | The listing's SEO `<head>` block (canonical, Open Graph/Twitter, JSON-LD). Emit with `{{ seo_head\|safe }}`. |
| `feeds` | List of `{label, href}` for subscribe links. |
| `pages` | List of posts: `{title, url, date, draft, embargoed, embargo_until, image, image_alt, image_style, audio, has_audio, has_attachments, tags, series}`. Prefix `url` with `base_path`. Use `has_audio`/`has_attachments` to flag entries with media (see below). |

### Look up a variable

These names come from the initial context Colophon passes to the two templates. Individual views can add more, such as feeds on the home page.

<!-- generated:variables -->

## Enhancing rich blocks

colophon emits the raw-block markup; **how to enhance it is entirely the theme's choice**.
The `default` theme loads vendored libraries from `themes/default/vendor/`, gated on the
`has_*` flags so a page only pulls in what it uses:

```html
{% if has_math %}
<link rel="stylesheet" href="{{ base_path }}vendor/katex/katex.min.css">
<script defer src="{{ base_path }}vendor/katex/katex.min.js"></script>
<script>/* render every .math element with katex */</script>
{% endif %}
```

To refresh the bundled libraries, update the pinned versions, archive URLs and SHA-512 integrity
values in `contrib/scripts/vendor-libraries.json`, then run
`python3 contrib/scripts/update-vendor.py`. The script verifies each npm archive before copying
its browser assets, fonts and licence. Keep Mermaid on 11.x until the browser requirements of
version 12 have been reviewed. After an update, check math, diagrams and syntax highlighting in
both a normal page and a slide deck.

The bundled themes load `mermaid-init.js` after Mermaid. It preserves diagram source and
re-renders when `data-theme` changes (or when the system theme changes without an explicit
theme). Slide decks use the same renderer but only measure visible diagrams.

Your theme is free to do something else with the same markup: load the libraries from a CDN,
swap in a different highlighter, or follow the example of `minimal` and let the raw
text stand. The markup contract (`<pre class="mermaid">`, `<span class="math …">`,
`<pre><code class="language-…">`, `<div class="callout …">`) does not change.

## Audio, video & downloads

colophon resolves media; the theme decides how it looks. There are four touch-points.

**1. Inline video/audio embeds.** A body embed pointing at a media file (`![](demo.mp4)`,
`![](clip.mp3)`) is rendered for you as `<video class="post-video" controls …>` or
`<audio class="post-inline-audio" controls …>`. You only need to make them
responsive in your prose:

```css
.prose .post-video { display: block; max-width: 100%; height: auto; }
.prose .post-inline-audio { display: block; width: 100%; }
```

**2. The audio reading + player.** When `has_audio` is set, a post has a podcast-style reading
(recorded `audio_file:` or generated TTS). The build emits a shared, dependency-free
`player.js` to the site root whenever any page has audio. Opt in with the following markup. Use a
container marked `data-audioplayer` with the source and localised labels, plus the script:

```html
{% if has_audio %}
<figure class="post-audio" data-audioplayer data-src="{{ audio }}"
        data-label-play="{{ audio_play }}" data-label-pause="{{ audio_pause }}">
  <figcaption>{{ audio_listen }}</figcaption>
  <audio controls preload="none" src="{{ audio }}"></audio>   <!-- no-JS fallback -->
</figure>
{% endif %}
...
{% if has_audio %}<script defer src="{{ base_path }}player.js"></script>{% endif %}
```

`player.js` progressively enhances the `<figure>` into a play/pause control with a scrubbable
waveform (a `<src>.json` peaks sidecar when present, else peaks decoded from the audio in-browser
on first play and cached, else live Web Audio, else idle); with JS off the native `<audio>` still
plays. Style the enhanced parts via `.post-audio.ap-ready`,
`.ap-toggle`, `.ap-wave`, `.ap-time`. See any bundled theme's CSS.

> The *content* of a generated reading is shaped by authoring hints, including type-aware cues for
> code/diagrams/tables, and `<notts>`/`<tts>` to hide or force text. Those are an author concern,
> documented in [Authoring content](content.md); a theme doesn't handle them.

**3. The downloads block.** The engine renders the whole Downloads list for you as a no-JS,
semantic fragment with stable classes. Drop it in wherever you like (the bundled themes put it
below the author box) and style it with CSS:

```html
{{ attachments_html|safe }}   {# empty when the post has none, so no guard needed #}
```

It emits `.post-downloads > .downloads-title + .downloads-list > .dl-item > a.dl`, each row with
`.dl-ico` (paperclip), `.dl-main` (`.dl-label` + optional `.dl-desc`) and `.dl-meta`
(`.dl-type` badge + `.dl-size`). Style those classes to taste.

Prefer your own markup? Ignore the fragment and loop the structured `attachments` list instead.
Each entry has `url`, `label`, `description`, `name`, `type`, `type_label`, `size`, `bytes`:

```html
{% if attachments %}<ul class="my-downloads">
  {% for f in attachments %}
  <li><a href="{{ f.url }}" download>{{ f.label }}</a>
      {% if f.description %}<p>{{ f.description }}</p>{% endif %}
      <span>{{ f.type_label }} · {{ f.size }}</span></li>
  {% endfor %}
</ul>{% endif %}
```

**4. Listing markers.** On `index.html`, each `pages` entry carries `has_audio` and
`has_attachments`. The press and contrib themes show a small inert speaker / paperclip mark in
the row's top-right corner so readers can spot posts with media at a glance. Copy that pattern,
or surface it however suits your design:

```html
{% if p.has_audio or p.has_attachments %}<span class="post-flags">
  {% if p.has_audio %}<span class="pf" aria-label="Has an audio reading">…speaker svg…</span>{% endif %}
  {% if p.has_attachments %}<span class="pf" aria-label="Has downloadable files">…paperclip svg…</span>{% endif %}
</span>{% endif %}
```

## Microformats2 (IndieWeb)

The bundled themes use [microformats2](https://microformats.org/wiki/microformats2) classes so readers, Webmention senders and Bridgy can identify the author and content of a page. If you write your own theme, include the following classes.

- Post page: the post container is `h-entry`, with `p-name` (title), `dt-published` (the `<time>`),
  `e-content` (the rendered body), a `u-url` permalink (`{{ permalink }}` is the absolute URL), and a
  nested `p-author h-card` (`p-name` + `u-url` on the author, `u-photo` on the avatar).
- Listing/index: the list is `h-feed`, each entry `h-entry`, the title link `u-url p-name`, the date
  `dt-published`.
- Identity: author profile links carry `rel="me"`.

When a theme splits the title/byline away from the body (e.g. a hero block), carry the stray
properties into the `h-entry` root as hidden elements (`<data class="p-name" value="…">`, a hidden
`<time class="dt-published">`). See the `signal`/`obsidian` contrib themes.

## Webmentions (responses)

> Shipped. All bundled + contrib themes carry the responses block; configure
> `federation.indieweb.webmention.display.mode` (and run `colophon webmention fetch`) to populate it.
> See [Show webmentions](howto/webmentions.md).

Webmentions are replies, likes and reposts from other sites. The theme controls their appearance. The value of `federation.indieweb.webmention.display.mode` determines which data the template receives.

| Variable | `live` | `asset` | `disabled` |
|----------|--------|---------|-----------|
| `mentions_enabled` | `true` (unless the post sets `webmentions: false`) | `true` (unless opted out) | **`false`** |
| `has_mentions` | `false` because the count is unknown at build time (JS fills the count) | accurate, from the synced list | `false` |
| `mentions` | empty at build time | structured list (bake your own) | empty |
| `mentions_html` | empty | engine-rendered drop-in block | empty |
| `mentions_src` | the receiver's client-fetch endpoint | your published `_mentions/<post>.json` | unset |

- In **`live`** mode the browser fetches the receiver directly; most realtime, no rebuild, but no
  build-time data (so no count, no baking) and nothing for no-JS readers.
- In **`asset`** mode the browser fetches *your* curated `_mentions/` asset (refreshed out-of-band by
  `webmention publish`); because that list also exists at build, the engine fills `mentions` /
  `mentions_html` / `has_mentions`, so a theme **may bake** instead of relying on JS.
- With **`disabled`**, nothing is exposed or shipped, regardless of the per-post setting.

Always guard the block on `mentions_enabled` and keep it a **sibling of the content element**, never
inside it (so it's never read aloud by the TTS reading, the same rule as the author card/downloads).

**Progressive-enhancement block (what `press` uses).** Bake the asset-mode HTML server-side, then let
the engine-emitted `mentions.js` refresh it (or, in `live` mode, populate it):

```django
{% if mentions_enabled %}
<section class="responses" {{ mentions_attrs|safe }} aria-label="Responses">{{ mentions_html|safe }}</section>
{% endif %}
…
{% if mentions_enabled %}<script defer src="{{ base_path }}mentions.js"></script>{% endif %}
```

`mentions_attrs` is the engine-owned `data-mentions*` wiring (the source URL, plus `data-mentions-live`
+ target + blocklist in `live` mode). Drop it in and the same markup works across modes and reader
drivers. With JS off (and `asset` mode) the baked `mentions_html` still shows; with JS on, `mentions.js`
fetches and renders/refreshes.

**Build your own from the structured list** (`asset` mode), e.g. to restyle or split by type:

```django
{% if has_mentions %}<section class="responses">
  {% for m in mentions %}
  <article class="response {{ m.type }} h-cite">
    {% if m.author.photo %}<img class="u-photo" src="{{ m.author.photo }}" alt="">{% endif %}
    <a class="p-author h-card u-url" href="{{ m.author.url }}">{{ m.author.name }}</a>
    {% if m.content %}<div class="p-content">{{ m.content }}</div>{% endif %}
    <a class="u-url" href="{{ m.url }}"><time class="dt-published">{{ m.published }}</time></a>
  </article>
  {% endfor %}
</section>{% endif %}
```

Each `mentions` item is `{type (like|repost|reply|mention), author{name,url,photo}, url, content,
published}`. A **no-JS / text theme** (e.g. `minimal`) just uses `asset` mode + `{{ mentions_html|safe }}`
and skips the script entirely.

### Silo icons

Responses, the "Also posted on…" (`u-syndication`) links, and the author h-card links show a small
**brand icon** when colophon recognises the source silo (Bluesky, Mastodon, GitHub, X, Reddit,
Hacker News, Threads, Flickr, LinkedIn, Tumblr, GitLab, otherwise a generic website globe). These are
glyphs in a tiny webfont, **`silos.woff2`**, that the engine emits at the site root (when responses
are active) and renders into `<span class="silo">`. A theme just declares the face and styles the
span:

```css
@font-face { font-family: "Colophon Silos"; src: url("silos.woff2") format("woff2"); font-display: swap; }
.silo { font-family: "Colophon Silos"; line-height: 1; }
```

The font is curated from Font Awesome (Brands + Solid) by
[`contrib/scripts/silo-font`](../contrib/scripts/silo-font/). Run it to add a network or change
the set. Detection (`host → silo`) lives in `internal/build/mentions.go` + `assets/mentions.js`, kept
in sync with the font's `silos.json` codepoints.

## Analytics

Include `analytics_head` before `</body>` to load the [analytics providers](analytics.md) configured for the site. Colophon writes the matching scripts to the site root.

```html
{% if analytics_head %}{{ analytics_head|safe }}{% endif %}
</body>
```

The theme never names a provider: `analytics_head` already contains whichever loaders are
enabled (statsfactory, GA, both, or nothing when the site configures none, leaving the line
inert). Every built-in and contrib theme includes it; a JS-enabled custom theme should too.

## Glossary

If the site ships a `glossary.yaml` (see [authoring](content.md#glossary)) and a page uses a
term, the build publishes the data + a small decorator and exposes a `glossary_head` variable.
A theme opts in with one line before `</body>` (right where the analytics line goes):

```html
{% if glossary_head %}{{ glossary_head|safe }}{% endif %}
</body>
```

No additional CSS or JavaScript is required.

- The **decorator and styles are engine-provided** (`glossary.js` + `glossary.css`, written to
  the site root). The decorator wraps terms in `<abbr class="gloss" data-gloss="…">` and shows
  an accessible pop-over on hover/focus (`role="tooltip"` + `aria-describedby`, Escape to
  dismiss).
- The default styling **adapts to your theme** through the token contract: it uses
  `--accent` for the underline and `--elevated`/`--text`/`--muted`/`--border` + `--serif`/`--sans`
  for the dictionary-stanza card (with neutral fallbacks for token-less themes).
- To customise the look, **override `.gloss` and `.gloss-tip`** (and `.gloss-tip .gloss-term`
  / `.gloss-def`) in your own stylesheet, for example `press` gives `.gloss` a light wavy underline.
- A **text-only / no-JS theme** simply omits the line: terms stay plain readable text, so the
  page still works correctly without the decorator (this is what `minimal` does).

## Build a theme step by step

The fastest route is to start from a built-in and change only what you want. A new theme
inherits `default`, so you can ship as little as one CSS file.

**1. Create the theme directory** in your project and point a build at it:

```sh
mkdir -p themes/mytheme
```
```yaml
# colophon.yaml
sites:
  - id: main
    theme: mytheme          # or set it on one environment to preview first
```

**2. Add a stylesheet.** With nothing else present, `mytheme` uses the `default` templates
and your CSS:

```css
/* themes/mytheme/style.css */
body { font-family: Georgia, serif; max-width: 42rem; margin: 2rem auto; }
```

```sh
colophon serve            # open the printed URL; edits live-reload
```

That alone is a working theme. Everything below is optional, added when you want more control.

**3. Take over the post template.** Copy a built-in as a starting point, then edit it:

```sh
colophon themes eject default   # writes themes/default/. Copy what you need into mytheme/
```

A minimal `themes/mytheme/page.html`:

```html
<!doctype html>
<html lang="{{ lang }}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ meta_title }}</title>
  <link rel="stylesheet" href="{{ base_path }}style.css">
  {{ feed_head|safe }}
  {{ seo_head|safe }}
</head>
<body>
  <header><a href="{{ base_path }}">{{ site_title }}</a></header>
  <article>
    <h1>{{ title }}</h1>
    {% if date %}<time>{{ date }}</time>{% endif %}
    {% if read_time %}<span>· {{ read_time }} min read</span>{% endif %}
    {{ content|safe }}
    {% if tags %}<footer>{% for t in tags %}<a href="{{ t.url }}">{{ t.name }}</a> {% endfor %}</footer>{% endif %}
  </article>
</body>
</html>
```

**4. Add the index** (`themes/mytheme/index.html`) for the post list, the nav menu (standing
pages like About), and per-tag pages:

```html
<!doctype html>
<html lang="{{ lang }}">
<head><meta charset="utf-8"><title>{{ heading }}</title>
  <link rel="stylesheet" href="{{ base_path }}style.css">{{ feed_head|safe }}</head>
<body>
  {% if nav_pages %}<nav>{% for n in nav_pages %}<a href="{{ n.url }}">{{ n.title }}</a> {% endfor %}</nav>{% endif %}
  <h1>{{ heading }}</h1>
  <ul>
  {% for p in pages %}
    <li><a href="{{ base_path }}{{ p.url }}">{{ p.title }}</a>
        {% if p.date %}<small>{{ p.date }}</small>{% endif %}</li>
  {% endfor %}
  </ul>
</body>
</html>
```

On the home page, `nav_pages` holds standing pages and explicit additions.
The `pages` list holds chronological posts.
The build sorts entries into these two buckets by [page type](#page-types). Render
them. (Add the same `nav_pages` block to `page.html` so the menu appears on entries too.)

**5. (Optional) Tailor specific page types.** Add a `<type>.html` template, or branch on the
`page_type` variable inside `page.html`, to give a type its own look. See
[Page types](#page-types). Skip this and every entry just uses `page.html`.

**6. Decide how rich blocks render.** Do nothing (raw text shows, like `minimal`), or enhance
them with the `has_*` gates as shown in [Enhancing rich blocks](#enhancing-rich-blocks). The
vendored libraries are inherited from `default`, so `{{ base_path }}vendor/katex/…` resolves
with no extra files in your theme.

**7. Add your own assets.** Any non-`.html` file under `themes/mytheme/` is copied to the
output root, keeping its path: `themes/mytheme/logo.svg` → `/logo.svg`, referenced as
`{{ base_path }}logo.svg`. Self-host fonts the same way and `@import` them from your CSS.

**8. Build and ship:**

```sh
colophon build --env production    # writes public/ with your theme
```

Checklist: every internal `href`/`src` starts with `{{ base_path }}`; `content`, `feed_head`
and `seo_head` use `|safe`; `{# comments #}` stay on one line. To contribute a theme back, drop
it in [`contrib/themes/`](#community-themes-contribthemes) following the existing ones.

## Source credits

Generated guides and references can supply a source label and an optional HTTP or HTTPS
link in frontmatter. The article body, feeds and search excerpts contain the article text.

```yaml
source_credit:
  label: docs/image-generation.md
  url: https://github.com/jmylchreest/colophon/blob/main/docs/image-generation.md
```

The bundled themes and the documentation site leave source credits hidden by default.
To show a credit, place `{% include "layouts/source-credit.html" %}` in your page template
where you want it to appear. The partial renders nothing when the label is absent.

Style the credit with `.doc-source`. To change the wording or markup, add
`layouts/source-credit.html` to your theme and use `source_credit.label` and
`source_credit.url`.
