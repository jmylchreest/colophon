# Maintain a versioned manual

Keep the manual in its own source directory alongside the blog content. Each Markdown file in that directory defines one page, or one revision of a page. A site lists its supported documentation versions in release order, oldest first. Quote the identifiers in YAML so values such as `"1.10"` retain their spelling.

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
