---
group: sidebar
position: 202
theme:
  hints:
    label: Authors and personas
    section: Writing and editing
---

# Authors & personas

The author is the byline readers see. A persona holds private writing instructions you can share across authors. A post can choose both with `author` and `persona`. If you enable narration, readers can hear the persona’s speaking voice.

> [!assistant] AI assistant tip
> “Show me the authors and personas on this site. Help me choose a byline and a writing style for a new field journal entry.”
>
> [Use the colophon-write skill](skills.md#install-the-skills)

## Byline, writing style and narration

For a journal, company blog and football club, choose a public author, a writing persona and an optional speaking voice separately.

| Publication | Public byline | Persona style |
| --- | --- | --- |
| Field journal | Rowan Vale, a pen name | First person, small observations |
| Company news | Product team | Direct, factual release notes |
| Football club | Match desk | Lively match reports |

For example, save this as `authors/rowan.yaml`. A pen name works like any other display name. Check any public profile links or photos before publishing.

```yaml
id: rowan
name: Rowan Vale
```

Save the writing and speaking preferences in `personas/journal.yaml`. Use a voice ID from your speech provider. For a personal journal, you could use the ID of a clone of your own voice. Your football club persona can use a different narrator.

```yaml
id: journal
name: Field journal
style:
  guide: "Write in the first person. Start with a small detail."
voice: English_Graceful_Lady
```

Choose both in the post frontmatter.

```yaml
author: rowan
persona: journal
audio: true
```

The [assistant skills](skills.md) use the style guide and related writing. [Text-to-speech](text-to-speech.md) reads the finished article. A voice specified on the post or author overrides the persona's voice.

## Authors

Authors live in `authors/<id>.yaml` and supply the byline, author page, feed author and
JSON-LD `author`:

```yaml
id: ada                       # the id (defaults to the file stem, e.g. authors/ada.yaml)
name: "Ada Lovelace"          # the byline shown to readers
bio: "Writes about distributed systems."
avatar: assets/avatar.png     # a file, a data:/https:// URL, or `gravatar`
urls: ["https://example.com"]
email: ada@example.com
```

The `avatar` may be:

- a **file under a content source** (e.g. `assets/avatar.png`, resolved the same way a
  markdown image embed is. The first source that can open it wins). It is published once to
  `/assets/<name>` and the byline/topbar `src` is root-anchored, so it renders from every page
  depth (and is rewritten to the object-store URL when an `assets/**` route is active).
- a **`data:` URI** (a self-contained inline image),
- a fully-qualified **`http(s)://` URL** (a hosted image), or
- **Gravatar**. `avatar: gravatar` uses this author's `email:`, or `avatar: "gravatar:me@example.com"`
  carries the address inline. It resolves to the author's Gravatar image. Append Gravatar options
  after a `?` to override the defaults (`s=200&d=mp`), e.g. `"gravatar:me@example.com?d=identicon&s=256"`.

`data:`, `http(s)://` and resolved `gravatar` avatars pass through untouched; a file path that no
source can open is warned about (no broken `src` is emitted).

Set `author: ada` to use Ada’s byline. If you omit the field, Colophon uses the first configured author. With no authors configured, the byline reads “Anonymous”.

```sh
colophon authors               # list bylines (alias: colophon author)
colophon author show ada       # one author's full h-card
colophon authors --json        # machine-readable (for a skill/agent)
```

## Personas (the writing voice)

Personas live in `personas/<id>.yaml` and describe the writing style, references and optional speaking voice an author can use.

```yaml
id: technical
name: "Senior engineer"        # a human label (not shown)
style:
  guide: "Plain, precise, technical. Short sentences. No hype. Senior-engineer perspective."
  references:
    - "https://example.com/glossary"
```

The same persona can be used by **different authors**. Ada and Grace can both publish in the
`technical` voice under their own bylines. A persona's *corpus* is every post written in it,
regardless of author, so the voice stays consistent and the exemplar pool grows.

```sh
colophon persona list            # id, label, and whether a style guide is set
colophon persona list --json     # machine-readable (for a skill/agent)
```

## Write-as context

colophon does **not** generate prose. It emits *context* and the calling agent does the
writing. `persona context` returns a voice's style guide and references plus the most relevant
**exemplars** drawn from the posts written in that voice:

```sh
colophon persona context technical --topic "raft leader election"
colophon persona context technical --topic "raft" --tag distributed --top-k 5 --json
```

- With `--topic`, Colophon uses BM25 to find relevant posts locally. Without a topic it returns the most recent posts.
- `--tag` (repeatable) narrows the corpus to exemplars carrying that tag.
- `--top-k` sets how many exemplars to emit (default 3).
- The persona id is optional when there is a single persona (or one named `default`).

## Finding where to write & what exists

Two commands round out the authoring toolbox (both take `--json`):

```sh
colophon sources               # where each source's content lives + how a post is marked live
colophon posts                 # existing entries: slug, title, type, author, persona, tags
colophon posts --tag go --author ada   # filter, e.g. to find cross-reference targets
```

## Creating & previewing

Use `colophon new` to create a draft with a byline and writing style. Colophon checks both IDs, chooses a unique slug and prints the path and URL. Open the file to write the body.

```sh
colophon new post "Raft leader election" --author ada --persona technical --tag distributed
# wrote:  content/posts/raft-leader-election.md
# slug:   posts/raft-leader-election
# url:    /posts/raft-leader-election/   (preview: colophon serve)
```

- `--author` / `--persona` are validated against `authors/*.yaml` / `personas/*.yaml` (errors
  list the valid ids); both are optional.
- the slug derives from the title and is made unique. `--unique=hash` (default) appends a
  short id on a collision, `--unique=counter` appends `-2`; `--slug` sets it explicitly.
- `--in <source>` chooses the source to write into; `--print` emits to stdout instead of writing.

Preview, and jump straight to a page:

```sh
colophon serve --open=latest     # opens the newest post in the browser
colophon serve --open=sitemap    # also: home | atom | rss | json | robots | <slug>
colophon serve --open=latest --env=production   # pick which environment --open lands in
```
Every environment is served at once under `/<site>/<env>/`. `--open` defaults to the first
environment that includes drafts, since a production env omits them and a just-written post
would 404 there.
`serve` also prints the home/latest/sitemap/feed URLs at startup, so an agent can read them
without a browser.

See [Assistant skills](skills.md) for a walkthrough of drafting with a persona.
