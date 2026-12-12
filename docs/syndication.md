---
group: sidebar
position: 404
theme:
  hints:
    label: Syndication
    section: Publish and share
---

# Syndication

Publish an article on your site first, then share a link through your social accounts. This approach is sometimes called POSSE, short for *Publish on your Own Site, Syndicate Elsewhere*. Start with the [guide for your account](howto/README.md) if you’re setting up your first connection.

Colophon records each delivery in `.colophon/syndication.json`. On the next build the article links back to the published copies using the same [icons](themes.md#silo-icons) as the responses beneath it.

## How it works

Check the proposed posts and destinations before sharing anything, particularly if you already have an archive.

```sh
colophon syndicate --env production --dry-run
```

Once the original articles are live and the list looks right, run `colophon syndicate --env production --allow-publish`. Colophon skips drafts and opted-out posts, checks the delivery record for each account and sends the remaining posts. Some services, including Bridgy, fetch the live page to make the copy.

### Editing a syndicated copy when the post changes

Colophon records a fingerprint of the title, summary, custom sharing text, link and tags. If these stay the same, it skips the post. When they change, the result depends on the service.

Mastodon updates the existing post and keeps its replies, likes and permalink. Bridgy and command integrations leave existing copies alone. Colophon also skips entries that have no recorded URL.

> [!warning] Replacing a Bluesky post resets engagement
> By default Colophon skips changed Bluesky posts. Running `--resync` replaces them at the same permalink with a new timestamp. Likes, reposts and replies reset. The flag also updates existing Mastodon posts in place.

Older delivery records may lack fingerprints. The first run fills these in without editing published copies and reports `backfilled=N`. Commit the updated file. Only changes made after that run trigger automatic edits.

### Check which posts will be sent

- Each environment can send only to the targets in its `syndicate` list. Omit the list to prevent sharing from a preview.
- A gated env (`allow_publish: false`, typically production) needs `--allow-publish`.
- `--dry-run` shows exactly what would post and writes nothing.
- If the ledger file is missing, a real run **refuses to start** (it would re-post your whole back
  catalogue) unless you pass `--allow-publish` to seed it.

### Keep the delivery record

Commit `.colophon/syndication.json` so a fresh checkout knows which posts have already been shared. The starter project includes the following pattern in `.gitignore`. Ignore the contents of the directory so Git can still track the ledger.

```gitignore
/.colophon/*
!/.colophon/syndication.json
```

### Persisting the ledger in CI (commit it back)

A CI runner discards local changes when it exits. Save the updated ledger in the repository before another job starts, or the next run may post the same links again.

```yaml
permissions:
  contents: write            # needed to push the ledger back
concurrency:
  group: deploy              # serialise: two overlapping runs must not both post before committing
jobs:
  deploy:
    steps:
      # … build + publish (the post must be live before you syndicate) …
      - name: Syndicate
        env:
          MASTODON_TOKEN: ${{ secrets.MASTODON_TOKEN }}
          BLUESKY_APP_PASSWORD: ${{ secrets.BLUESKY_APP_PASSWORD }}
        run: colophon syndicate --env production --allow-publish
      - name: Commit syndication ledger
        run: |
          git diff --quiet .colophon/syndication.json && exit 0
          git config user.name  "github-actions[bot]"
          git config user.email "github-actions[bot]@users.noreply.github.com"
          git add .colophon/syndication.json
          git commit -m "chore(syndication): update ledger [skip ci]"
          git push
```

The workflow needs write access to save the ledger. The concurrency group prevents two runs sharing the same article before either has recorded it. The commit message includes `[skip ci]` to avoid starting another workflow.

Look for the commented syndication steps in the workflow created by `colophon init`.

### Per-post controls (frontmatter)

| Frontmatter | Effect |
|-------------|--------|
| `syndicate: false` | Don't syndicate this post at all. |
| `syndicate: [bsky]` | Only these targets (a subset of the env's `syndicate:` list). |
| *(omitted)* | All of the environment's targets. |
| `syndicate_text: "…"` | A custom blurb for the silo copy (else the driver uses the title). |
| `syndication: [url, …]` | Manually-added "Also posted on…" URLs, shown alongside ledger ones. |

### Configuration shape

Give each destination an ID and driver under the site. List the IDs to use in each environment.

```yaml
sites:
  - id: main
    federation:
      syndication:
        - { id: mastodon, driver: mastodon, instance: https://hachyderm.io, token: "{env:MASTODON_TOKEN}" }
        - { id: bsky,     driver: bluesky,  handle: me.bsky.social, app_password: "{env:BLUESKY_APP_PASSWORD}" }
environments:
  - name: production
    syndicate: [mastodon, bsky]   # preview/draft omit this → never syndicate
```

Use `{env:VAR}` for tokens and app passwords. Keep the actual values out of version control.

### Multi-language sites: one target per language

A [translation](content.md#multiple-languages-translations) is a full post of its own, so without a
rule every account would receive *both* the English and the Spanish version of the same piece. Each
target therefore declares the post language it accepts:

```yaml
federation:
  syndication:
    - { id: masto-en, driver: mastodon, instance: https://hachyderm.io, token: "{env:MASTODON_TOKEN}" }
    - { id: masto-es, driver: mastodon, lang: es, instance: https://mastodon.social, token: "{env:MASTODON_ES_TOKEN}" }
    - { id: bsky,     driver: bluesky,  lang: "*", handle: me.bsky.social, app_password: "{env:BLUESKY_APP_PASSWORD}" }
```

| `lang:` | Receives |
|---------|----------|
| *(omitted)* | The **site's default language** only (`sites[].lang`, default `en`). |
| `lang: es` | Spanish posts only. |
| `lang: [en, fr]` | Either language. |
| `lang: "*"` | One account receives all languages. |

Tags match case-insensitively, and a bare subtag covers its regions (`es` accepts `es-MX`; `es-MX`
accepts `es`, but not `es-ES`). `colophon doctor` warns about a `lang:` the site doesn't publish, and
`--verbose` reports each post the language filter held back.

Because a translation has its own URL it also has its own ledger entry, so the two copies are tracked
independently. The language is passed on to the silo too: Mastodon statuses set `language`, Bluesky
records set `langs`, and the `command` driver gets `COLOPHON_POST_LANG`.

On a single-language site, omit `lang` to include all posts.

### Scheduling

`syndicate` is idempotent (the ledger guards it), so it's safe to run after every publish, or on a
cron. A typical CI step runs `publish` then `syndicate` for production.


## Drivers

Choose a driver for each account. They all use the same delivery record and support `--dry-run`.

### Run a command

Use `driver: command` to call a webhook, a network’s CLI or an internal tool.

**How:** runs your program once per post. The post is passed as environment variables
(`COLOPHON_POST_URL`, `_TITLE`, `_SUMMARY`, `_TEXT`, `_TAGS`, `_LANG`, `_KEY`, `_PUBLISHED`) and as JSON on
stdin. The **first line of stdout** is taken as the silo URL (print nothing for fire-and-forget); a
non-zero exit is a failure. Post content is never interpolated into the command, so it can't inject
shell.

```yaml
federation:
  syndication:
    - { id: silo, driver: command, command: "./bin/post-to-silo" }
```
```sh
#!/usr/bin/env bash
# bin/post-to-silo receives one post via env/stdin, prints the created URL
set -euo pipefail
curl -fsS -X POST https://silo.example/api/posts \
  -H "Authorization: Bearer $SILO_TOKEN" \
  --data-urlencode "text=${COLOPHON_POST_TITLE} ${COLOPHON_POST_URL}" | jq -r .url
```

### Mastodon

**For:** cross-posting to your own Mastodon (any instance). You hold the access token.

**How:** `POST <instance>/api/v1/statuses` with `Authorization: Bearer <token>`. The status text is
the blurb (custom text, else the title) plus the canonical link; Mastodon auto-links it and renders a
preview card. The status's `url` is recorded. Text is trimmed to 500 chars but the link is always
preserved.

```yaml
federation:
  syndication:
    - id: mastodon
      driver: mastodon
      instance: https://hachyderm.io
      token: "{env:MASTODON_TOKEN}"
```
**Set up:** on your instance, *Preferences → Development → New application* with the `write:statuses`
scope; copy the access token into `MASTODON_TOKEN`.

### Bluesky

**For:** cross-posting to your own Bluesky. You hold an app password.

In AT Protocol, `createSession` (handle + app password) gets a token, then `createRecord` writes
an `app.bsky.feed.post` with an **external embed card** linking back to the canonical post. Returns
the `https://bsky.app/profile/<handle>/post/<id>` permalink. Text (custom or title) is capped at 300
characters; the link-back is the card.

```yaml
federation:
  syndication:
    - id: bsky
      driver: bluesky
      handle: me.bsky.social
      app_password: "{env:BLUESKY_APP_PASSWORD}"
      # service: https://bsky.social   # optional; default
```
**Set up:** *Settings → Privacy and security → App passwords → Add* (don't use your main password);
copy it into `BLUESKY_APP_PASSWORD`.

### Bridgy

Connect your accounts at [Bridgy](https://brid.gy) to share links without storing social account tokens in Colophon.

Colophon sends Bridgy a publish webmention with your post as `source` and the following `target`.
`https://brid.gy/publish/<network>`. Bridgy fetches your post's microformats2 (which colophon emits)
and creates the silo post on your behalf, returning its URL. The post must be **live** (Bridgy
fetches it), and you must have **connected the account at brid.gy first**.

```yaml
federation:
  syndication:
    - { id: mast-via-bridgy, driver: bridgy, network: mastodon }
    - { id: bsky-via-bridgy, driver: bridgy, network: bluesky }
```
**Set up:** connect your silo account(s) at <https://brid.gy> and follow its instructions for your
domain. No tokens go in colophon.

> **`bridgy` driver vs Bridgy Fed:** different things. This driver is *syndication* (POSSE copies to
> accounts you have). [Bridgy **Fed**](howto/bridgy-fed.md) makes your *site itself* followable from
> the fediverse through federation. Configure it under `webmention`.

## Choosing a driver

| You want… | Use |
|-----------|-----|
| Direct control, own the token, one account | `mastodon` / `bluesky` |
| No credentials in colophon; already use Bridgy; several networks | `bridgy` |
| A silo with no built-in driver, a webhook, or custom logic | `command` |

To share to several accounts, list their IDs in the environment’s `syndicate` field.

## See also

- Quick recipes: [Mastodon](howto/syndicate-mastodon.md) · [Bluesky](howto/syndicate-bluesky.md) ·
  [command](howto/syndicate-command.md)
- [Show replies and likes on your posts](howto/webmentions.md).
- Design rationale: [design/federation.md](design/federation.md).
