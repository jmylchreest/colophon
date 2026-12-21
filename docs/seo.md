---
group: sidebar
position: 402
theme:
  hints:
    label: Search and social metadata
    section: Publish and share
---

# SEO & social metadata

Share the URL of a post and a social app can display its title, description and cover image. Colophon builds these previews from the post’s existing fields. Add an `seo` block when you want to change what readers see in a search result or a shared link.

> [!assistant] AI assistant tip
> “Write a short description for my latest post and suggest tags I already use. Show me how the link will look when shared.”
>
> [Use the colophon-metadata skill](skills.md#install-the-skills)

## The `seo:` block

```yaml
seo:
  title:        # <title> / og:title; ≤60 chars (else: the post title)
  description:  # meta description; 140–160 chars (else: description / excerpt)
  keywords: []  # focus terms (else: the post's tags)
  canonical:    # absolute URL override (else: base_url + slug)
  omit_dates: false # hide sorting dates from search metadata, social cards and sitemap
  noindex: false # robots noindex (drafts & embargoed posts are noindex regardless)
  image:        # absolute social-image URL override (else: the `image` field)
  type:         # schema.org @type (default: BlogPosting)
  social:       # copy tuned for sharing, when it should differ from the search copy
    title:
    description:
```

For example, set `seo.social.title` to shorten a link preview while keeping the full title on the article.

## What gets emitted (page `<head>`)

| Output | Source |
|--------|--------|
| `<link rel="canonical">` | `seo.canonical` → `base_url` + slug |
| `<meta name="description">` | `seo.description` → `description` |
| `<meta name="robots">` noindex | `seo.noindex`, or any draft/embargoed post |
| `<meta name="keywords">` | `seo.keywords` → tags |
| Open Graph (`og:type/site_name/url/title/description/image/locale`) | `seo` → post fields; `og:title`/`description` prefer `seo.social.*`; `og:image` is `seo.image` → the `image` field → the `hero` cover art; `og:locale` from the page/site `lang` |
| `article:published_time` / `modified_time` / `tag` / `author` | the post date, tags and byline |
| Twitter card (`summary_large_image` when an image exists, else `summary`) | the resolved image |
| `<script type="application/ld+json">` **BlogPosting** | headline, description, image, dates, keywords, `author` (byline → Person), `publisher` (site) |

Colophon uses the public byline for the JSON-LD author. The first URL in the author profile becomes `author.url`. The writing persona stays private.

## Defaults vs. overrides

You never need an `seo:` block. A plain post already produces all of the above from its
title, description, tags, date, image and byline. Use `seo:` to:

- give search a tighter `title`/`description` than the on-page ones,
- write punchier `social:` copy for shares,
- set an explicit `canonical` (e.g. a syndicated original),
- `noindex` a page, or point `image` at an external social card.

## Listing pages (home, tags, authors)

The home page and every generated listing, including `/tags/<tag>/` and `/authors/<id>/`, also carry
their own metadata: a canonical URL, `description`, website-flavoured Open Graph + Twitter
cards, `og:locale`, and schema.org JSON-LD (a `Blog` for the home page, a `CollectionPage` for
tag/author listings). These draw on two optional site-level fields:

```yaml
sites:
  - id: main
    title: My Blog
    base_url: https://example.com
    description: One line that becomes the home page's meta/OG description.
    image: /assets/social.png   # default share image (absolute URL, or resolved against base_url)
```

Both are optional. Leaving one unset omits the corresponding tags. `description` feeds the listing
pages' `<meta name="description">` and the JSON-LD; `image` is their default `og:image`/
`twitter:image`. Per-tag and per-author listings reuse the same `description`/`image` with their
own heading as the title.

## Homepage titles and structured data

Keep the site name short for the masthead and feeds. Use `home_seo` on the site
to give the homepage a more descriptive title and choose a Schema.org type.

```yaml
sites:
  - id: main
    title: Garden Notes
    base_url: https://example.org
    description: "A practical guide to growing vegetables in small spaces."
    image: /art/garden.webp
    home_seo:
      title: "Garden Notes — Growing vegetables on a balcony"
      type: WebSite
```

| Setting | Default | Effect |
| --- | --- | --- |
| `home_seo.title` | Site title | Homepage browser title, social titles and JSON-LD name |
| `home_seo.type` | `Blog` | Homepage JSON-LD type. Use `WebSite` for a general site |
| `description` | Omitted | Search and social summary for the homepage and listings |
| `image` | Omitted | Default sharing image for the homepage and listings |

Other listings keep their own titles and the `CollectionPage` type. Set
`seo.type: TechArticle` in a guide's frontmatter for a technical article.
Custom listing templates can use `{{ meta_title|default:heading|default:site_title }}`
inside `<title>`. Press-based themes can add a separate JSON-LD entity such as
`SoftwareApplication` in the listing layout's `extra_head` block.

Pages marked `noindex`, drafts, embargoed pages and pages pointing to a
different canonical URL stay out of the sitemap. If a date only controls
the order of your guides, `seo.omit_dates: true` leaves it out of JSON-LD,
Open Graph and the sitemap. It still controls sorting and feeds.

## Versioned manuals

Each manual edition keeps its own canonical URL and sitemap entry, even when two editions share a chapter. Colophon includes the edition in the page title, search description and social previews so readers can identify the version before opening a link. The structured data also includes a `version` field.

For example, a chapter called “Installation” in the Guide site's v1.2 manual has the browser title “Installation · v1.2 · Guide”. Its description starts with “Guide (v1.2) · ” followed by the chapter description or, if absent, the chapter title. The heading on the page stays “Installation”.

## Missing pages

Add `404.html` to the root of your theme to build a custom error page.
The template receives `site_title`, `lang`, `base_path` and `base_url`.
Use `base_path` for internal links so they work from deeply nested URLs.

```html
<!doctype html>
<html lang="{{ lang }}">
<head>
  <title>Page not found · {{ site_title }}</title>
  <meta name="robots" content="noindex">
</head>
<body><h1>Page not found</h1><a href="{{ base_path }}">Go home</a></body>
</html>
```

Colophon excludes this file from the sitemap, feeds and search index.
Configure your host to serve it with HTTP status 404. After deploying,
check a missing URL with `curl -I https://example.org/missing-page/`.

## Check a build before publishing

Run `colophon build --env production` and then `colophon doctor --seo` in your project. Use your own environment name. The audit reads the last build in `public/` without contacting search engines.

The command fails if the sitemap is empty or invalid, a listed page is missing, lacks a title, has a conflicting or missing canonical link, or declares `noindex`. It also checks the sitemap reference in `robots.txt`. Duplicate titles, missing descriptions or social images, unusual H1 counts and a missing `404.html` produce warnings. Pages outside the sitemap are outside the audit.

## Notify search engines with IndexNow

To opt in, generate a fresh **public** verification key with `openssl rand -hex 16`. Add it to the production entry under `environments` in `colophon.yaml`.

```yaml
  - name: production
    publish: [web]
    base_url: https://example.org
    indexnow_key: "replace-with-your-generated-key"
```

Use your own publisher ID and address. The key becomes a text file on your website. Never use a password or provider token. A full remote publish with drafts excluded deploys the file alongside your pages. After deployment, Colophon sends the sitemap URLs to [IndexNow](https://www.indexnow.org/documentation). Local builds, gated publishes and mentions-only updates send nothing.

Cache `.colophon/indexnow/` between deployments. With this history, subsequent publishes send only new, changed or removed URLs. Without it, the next publish sends the complete list. A rejected notification logs a warning and leaves the previous history in place for a retry. Acceptance does not guarantee indexing.
