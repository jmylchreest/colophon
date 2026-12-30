---
group: sidebar
position: 303
theme:
  hints:
    label: Versioned manuals
    section: Shape your site
---

# Maintain a versioned manual

Keep the manual in its own source directory alongside the blog content. Git-backed manuals read the committed Markdown from release tags and selected branches. The [Git publishing guide](../examples/colophon-manual/manual/hosting/git-releases.md) includes a copyable CI workflow and a [same-repository Docusaurus migration](../examples/colophon-manual/manual/hosting/git-releases.md#replace-docusaurus-inside-the-application-repository).

Git-backed sites default to stable `vX.Y.Z` tags. Use [custom release selectors](../examples/colophon-manual/manual/hosting/git-releases.md#select-custom-release-tags) for globs, regular expressions, excluded tags, version extraction, sorting and a pinned default edition. Check the resulting editions with `colophon docs plan`.

For a curated collection, each Markdown file defines one page or one revision of a page. List the supported documentation versions in release order, oldest first. Quote the identifiers in YAML so values such as `"1.10"` retain their spelling.

Add the collection to a site in `colophon.yaml`. The source directory is relative to the project root.

```yaml
sites:
  - id: main
    title: My project
    theme: press
    search: lexical
    documentation:
      directory: manual
      versions: ["1.0", "1.1", "2.0"]
```

## Add a page

For example, `guides/build.md` supplies the `guides/build` page. This version is available from the first configured release.

```markdown
---
type: documentation
title: Build the site
description: Generate HTML from a local project.
docs:
  order: 10
---

Run `colophon build` in the project directory.
```

Frontmatter is optional. Colophon uses the first top-level Markdown H1 as the title when the frontmatter has no title. If the file has neither, it uses the final segment of the page path. `README.md` and `index.md` both address their parent directory. Put one at the top of the collection for a manual overview, or in `guides/` for a section introduction. Source paths are lowercased and runs of punctuation and spaces turn into hyphens.

Use `docs.slug` to give a page a stable path independent of its source filename. Write slash-separated segments of lowercase ASCII letters and digits, with single hyphens or underscores between words. For the manual overview, use `slug: ""` inside the `docs` mapping. `docs.order` sorts pages by ascending integer, then by slug for ties. Its default is zero.

## Change one page in a release

Suppose a manual covers `"1.0"`, `"1.1"`, and `"2.0"`. Leave `guides/build.md` in place. Add `guides/build-v2.md` with the same slug and a release boundary.

```markdown
---
type: documentation
title: Build the site
docs:
  slug: guides/build
  since: "2.0"
  order: 10
---

Run `colophon build` from the directory that contains your configuration.
```

Readers of 1.0 and 1.1 receive the original page. Readers of 2.0 and subsequent listed releases receive the new page. A revision carries the complete page metadata and body. For a new release with no manual changes, append just the release identifier to the site's version list. Editing a shared source updates every release that uses it. To preserve historical code snippets or API references, keep their input files and use a new reference target in the revised page.

To retire a page, add a revision for its slug with `docs.since` and `docs.removed: true`. A later revision with the same slug and its own body can restore it. The build reports duplicate revisions at the same boundary and unknown version identifiers.

## Body identity and visibility

The body identifier is the lowercase hexadecimal SHA-256 of the exact input bytes following the closing frontmatter line. An extra blank line, a changed line ending or a trailing newline changes the digest. For a file without frontmatter, the digest covers the whole file. Two revisions with identical prose can share the body even when their titles, order or URLs differ. Derived references, search text and HTML can depend on additional inputs.

Only regular Markdown files under the configured manual directory become pages. Hidden files and directories are skipped. A Markdown source symlink fails the build. Use `draft: true` or `publish: false` to withhold a revision. Earlier published revisions of the same page remain available until their replacement or removal. Use `docs.since` for release changes. Date-based embargoes and per-persona publications belong to the blog content pipeline.

## Navigation and search

Link to another source page with a relative Markdown link such as `[Build](guides/build.md#install)`. Colophon resolves the logical page for the selected release. Regular web links work as written. Relative PNG, JPEG, WebP, AVIF, GIF and PDF assets are copied under a content hash. The build reserves `/docs/` for the collection, and keeps the original blog indexes, feeds, author pages and syndication inputs. A documentation-only site opens the latest manual from its home page.

Press and its variants use the active site's colours, typography, header and theme switch. The left navigation follows slash-separated page slugs. The right outline uses level-two and level-three headings. The version menu links to the same page when available and labels the overview when a page is absent in another release. Minimal serves the manual without client scripts. Override the theme's `layouts/manual.html` or the shared `manual-content.html` partial to customise the layout.

With visitor search enabled, a manual page searches headings and content in its release. The site-wide index includes blog content and the latest manual. The CLI can query a historical release even when visitor search is disabled.

```sh
colophon search getFeed --docs-version 0.0.35 --json
```

The search reader uses Colophon's existing BM25 index and optional fuzzy matching. Each release has its own manifest in the same shard store. Unchanged postings share their content-addressed filenames. A heading result leads to the section in the selected release, including generated HTTP operations.

## Published manifests and embedding inputs

Applications can read `docs/manifest.json` to discover releases and branch editions, or open `docs/v/<version>/` directly. With search enabled, each edition includes a `search_manifest` URL for its own BM25 index. Resolve this value against the published manifest URL to support hosting prefixes and indexes routed to a CDN. Each release's `manifest.json` lists logical page slugs, titles, body hashes and section anchors. Each page supplies a `body_url` for its exact public Markdown body. By default it points to `docs/objects/<body_sha256>.md` under the site mount. A routing rule can move that object to a CDN. Treat everything in published bodies, including Markdown comments, as public.

The release manifest also associates each section with a `text_sha256`. The section’s `text_url` points to `docs/objects/<text_sha256>.txt` on the owning host. That file holds the section title and its resolved searchable text, including expanded code or OpenAPI material. A vector indexer can cache each embedding by that digest plus its model, tokenizer and preprocessing versions. Select the release manifest before ranking and resolve the matching section's URL through that release. This branch publishes the inputs and implements lexical search. It does not run a model or send text to an embedding service.

See the [reference fence guide](manual-references.md) for local code and OpenAPI blocks and the [runnable example](../examples/colophon-manual/) for regression data collected from three releases.
