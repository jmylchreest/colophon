---
group: sidebar
position: 301
theme:
  hints:
    label: Groups and collections
    section: Shape your site
---

# Groups and collections

A group is a named collection of entries. The same membership drives a menu,
a public index and its feeds. To see the listed groups on a site, open
`/groups/` under its base path. A theme can inspect all populated groups
through `groups`, including those omitted from the directory.

## Which names have special meaning?

| Group key | Who adds members? | Template shortcut for the links |
| --- | --- | --- |
| `nav_pages` | **Colophon** adds visible standing pages and, when configured, the Documentation link to `docs/`. Entries can also opt in explicitly. | `nav_pages` |
| `navbar` | **Authors** choose `group: navbar` or `type: navbar`. | `nav_bar` |
| `topbar` | **Authors** choose `group: topbar` or `type: topbar`. | `top_bar` |
| Any custom type, such as `doc` or `changelog` | **Colophon** groups entries by their custom type. The documentation site uses `type: doc` for its articles. | Use `groups.doc.items` or `groups.changelog.items`. |
| Any other name, such as `reading` | **Authors** choose `group: reading`. | Use `groups.reading.items`. |

**Only `nav_pages` has built-in membership and is unlisted by default.**
You can extend it. The names `navbar` and `topbar` have convenient aliases,
but a theme must render those links. The bundled menu uses `site_nav`.
The built-in types `post` and `page` do not create groups named after themselves.

Group keys are separate from top-level template variables. For example,
`group: pages` adds a member to `groups.pages.items` and leaves `pages` alone.
Use lowercase names in site configuration. Colophon trims and lowercases
entry types and explicit group names. URL slugs can differ from keys.
For example, `nav_pages` becomes `/groups/nav-pages/`. A build fails if two
keys produce the same route or an entry or alias occupies a generated route.

## How entries join

| Markdown frontmatter | Effect |
| --- | --- |
| `type: page` | Standing page, even with a date. Without a type, an undated entry defaults to a standing page and a dated entry to a post. |
| `type: release` | Joins `release` and normally appears in post listings. |
| `static: true` | Makes the entry a standing page. A custom type still contributes its own group. |
| `group: navbar` | Adds one explicit group alongside automatic memberships. Use a single string. Duplicate memberships count once. |
| `position: 10` | Sets an integer position shared by all of the entry's groups. |
| `nav_hidden: true` | Removes the entry from **all** groups, including explicit ones and their feeds. The entry still publishes. |

Group links and indexes sort by ascending position, with unpositioned entries
last. Ties sort by title (case-sensitive), then newest date, then URL.
Group feeds sort dated members newest first, followed by undated members in
menu order. Drafts and scheduled entries follow the build's visibility rules.

## Collect release notes automatically

Have your release process write one Markdown file per version into a configured
content source. A person can write the same files by hand. For example, save
this as `content/releases/0-0-41.md`.

```markdown
---
title: "v0.0.41 · Little Internet"
date: 2026-12-12
type: changelog
position: -41
---

Choose Little Internet as your site theme and customise individual layouts.
```

Every `type: changelog` entry joins the same group. A generator can use a
negative release sequence for newest-first browsing, such as `-42` for the
next release. The date alone does not determine the index order. To keep
an existing entry type, use `group: changelog` instead. A dated post remains
in the main blog feed. Setting `static: true` also puts it in `nav_pages`.

Link to the index with `[[group:changelog|Release notes]]`. Under a root
deployment the index is `/groups/changelog/`. Enabled subscriptions live
there as `rss.xml`, `atom.xml` and `feed.json`. A single Markdown file with
several version headings contributes just one item. Colophon does not fetch
releases or split headings into entries.

The Colophon project uses a local Git checkout for this step. Its release
workflow and documentation build derive notes from the same stable tags and
commit messages. The build writes the individual Markdown entries and the
[combined reference](https://docs.colophon.blog/reference/changelog/).
The [generator instructions](../site/README.md#publishing-release-notes)
describe the commit conventions. Your own CI can supply Markdown from any
release system.

## Name a group or hide it from the directory

Add settings to the site's entry in `colophon.yaml`.

```yaml
sites:
  - id: main
    groups:
      changelog: {title: Release notes}
      navbar: {listed: false}
      nav_pages: {listed: true}
```

Settings only apply to populated groups. Hiding a group from the directory
keeps its index, feeds and template links accessible. Use `nav_hidden` on an
individual entry to exclude it from membership. Neither setting restricts access.

## Template reference

Entry, listing and versioned manual templates receive the following values.

| Variable | Contents |
| --- | --- |
| `groups`, `collections` | Two names for the same map of group descriptors. |
| `custom_pages` | Map of ordered link lists. For example, `custom_pages.navbar` and `nav_bar` both give `groups.navbar.items`. |
| `site_nav` | The `nav_pages` links plus a synthetic Groups link when any group is listed. Use `title` and `url` for all links in this list. |

Each descriptor, for example `groups.changelog`, has these fields.

| Property | Meaning |
| --- | --- |
| `name`, `title` | Lowercase key and display title. The default title replaces hyphens and underscores with spaces and capitalises the first letter. |
| `listed`, `count` | Directory visibility and number of members. |
| `path`, `url` | Index path relative to the site mount, e.g. `groups/changelog/`. |
| `href`, `permalink` | Index URL including the mount, and absolute URL respectively. |
| `items` | Ordered links. Each has `title`, `path`, `href`, `url` and `permalink`. For these links, `url` equals `href`. |
| `feeds` | Enabled subscriptions. Each has `label` and `href`. |

An authored link or listing item can also carry [theme hints](content.md#theme-hints-in-markdown). For example, `item.theme.hints.label` can supply a short navigation label. Fall back to `item.title` when it is absent.

Use `href` directly in a template. It already includes the site mount.
Guard the group so a new site can build before its first release.

```html
{% if groups.changelog %}
<nav aria-label="Releases">
  <a href="{{ groups.changelog.href }}">{{ groups.changelog.title }}</a>
  {% for item in groups.changelog.items|slice:":3" %}
    <a href="{{ item.href }}">{{ item.title }}</a>
  {% endfor %}
</nav>
{% endif %}
```

### Directory and group listings

Both use `index.html` with `group_index` and `collection_index` true. The
listing itself has `heading`, `path`, `href` and `permalink`.

- At `/groups/`, `group_directory` is true and `pages` contains listed
  descriptors sorted by key.
- At `/groups/changelog/`, `group_directory` is false and `pages` contains
  full listing items in group order. Use these when you need dates or tags.
  The listing's `feeds` are the group's subscriptions.

| Listing item properties | Contents |
| --- | --- |
| `title`, `type`, `date` | Entry title, resolved type and formatted date. |
| `path`, `url`, `href`, `permalink` | Here `url` equals the mount-relative `path`. Use `href` for a local link and `permalink` for an absolute one. |
| `draft`, `embargoed`, `embargo_until` | Publication state and scheduled time. |
| `image`, `image_alt`, `image_style` | Image URL, alternative text and display style. |
| `audio`, `has_audio`, `has_attachments`, `has_slides`, `slides` | Media and deck information. |
| `tags`, `series`, `langs` | Tags have `name` and `url`. Series gives the series label. Translated entries can have language links with `lang`, `label`, `url`, `current` and `default`. |

See [standing-page navigation](themes.md#standing-page-navigation) for theme
layouts and [groups and tag subscriptions](content.md#groups-and-tag-subscriptions)
for feed examples.
