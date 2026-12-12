---
type: documentation
title: "Build and search a site"
description: "Render the English and Spanish posts and locate a result with the CLI."
docs:
  order: 10
---

Run these commands from the example directory. `colophon.yaml` defines a site, a local publisher, and a preview environment. The site reads Markdown under `content/` and enables lexical search.

```sh
colophon --version
colophon doctor
colophon build
colophon search newsreader --json
```

## Check the files

The English post lives at `content/posts/first-build.md`. Its Spanish sibling is `first-build.es.md`. The configured languages are `en` and `es`.

| Open this file under `public/` | What you should find |
| --- | --- |
| `posts/first-build/index.html` | The English post with the Colophon editors byline |
| `es/posts/first-build/index.html` | The Spanish translation with its own URL |
| `feed.json` | Two JSON Feed items, each with a title, URL and rendered body |
| `_search/` | A lexical search manifest, shards and fragments |

## Read a search result

Across the three tested releases, the build indexed two post documents in 19 shards. The English text contains “newsreader”. Searching for it returned one result with the title `A feed in two languages` and the URL `/posts/first-build/`. Those counts describe the historical example build. Your site's corpus and hosting prefix determine its counts and URLs.

The browser reader uses the published index. To open the English post in the local preview, run the following command and choose the English edition from the home page.

```sh
colophon serve --addr 127.0.0.1:8080 --env preview --open home
```

[Preview links between sites](linked-sites/) when the website and manual live in different repositories.
