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
