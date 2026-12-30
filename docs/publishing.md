---
group: sidebar
position: 401
theme:
  hints:
    label: Hosting and deployment
    section: Publish and share
---

# Hosting and deployment

If your host accepts static files, [build the site](build.md) and upload the contents of `public/`. For a deployment on every push to GitHub, follow [Automate publishing](automation.md).

> [!assistant] AI assistant tip
> “Which environment should I use to publish this blog? Check the configured destinations and list any missing variable names. Stop before deploying.”
>
> [Use the colophon-publish skill](skills.md#install-the-skills)

To publish from your computer, choose a **publisher** for the destination and an **environment** for the settings you want to use. Try the local publisher first. This example copies the site to `dist/` so you can inspect it before connecting a remote host.

```yaml
publishers:
  - id: local
    driver: local
    variables:
      path: ./dist

environments:
  - name: production
    publish: [local]
    allow_publish: false   # safety latch: requires --allow-publish to deploy
```

```sh
colophon publish --env production --allow-publish
```

## Check publishing compatibility

Run `colophon version` to see the format this binary writes. Run
`colophon publish compatibility` to see which release introduced each format
and the oldest writer that can safely update it. The existing `--version`
flag still prints just the software version.

Before provisioning or uploading, Colophon checks each selected destination
in every ungated environment. A full publish reserves
`.well-known/colophon.json` on each destination, including routed asset hosts.
The manifest records the software `version`, publishing `format` and
`minimum_writer`. Format 2 requires a publisher that supports at least format 2.
Format 1 publishers can delete Ogg Opus readings and their JSON sidecars or
publish a private WAV master in place of the Ogg.

The next full publish upgrades every selected destination, including sites
without audio. Upgrade all publishers that share a destination, including CI
runners. Incremental publishers write a higher minimum before transferring
files, so the new minimum still applies if the transfer fails.

Local cleanup runs without checking the destination manifest. Before your
first build with v0.0.54, [back up the speech cache](text-to-speech.md#reuse-and-retain-recordings)
and upgrade any scheduled cleanup jobs. Running `doctor --prune` with v0.0.53
can delete WAV masters that another voice profile still uses.

Upgrade Colophon if a publish stops. For an intentional rollback, first back
up the destination and check which files and metadata the older writer might
delete. Then run `colophon publish --env production --force-downgrade` for
that environment. During a forced downgrade, incremental publishers keep the
previous minimum until file transfer, orphan cleanup and any public asset
checks succeed. A failed downgrade still requires an explicit override on
retry. This overrides only the format check. Unreadable or malformed manifests
still stop publication. Missing manifests and legacy Colophon provenance files
are accepted. Binaries released before the compatibility check cannot enforce it.

Local and Git publishers inspect the directory or branch directly. Object
stores require read access to the manifest. Cloudflare Pages uses the latest
successful deployment URL for the selected branch. A command publisher checks
its configured `public_url` over HTTP. Without one it warns and delegates the
check to the external command. Ensure the command uploads hidden directories
and the host serves missing files with HTTP 404. Serialize deployments to the
same destination because another process could publish after the check.

A mentions-only refresh checks compatibility and preserves the original
manifest. Use a full publish for destinations that replace the entire tree.

### Maintaining the publishing matrix

When changing destination state, review manifest fields, ownership and
protected paths, pruning, generated assets, attachment headers, partial updates
and provider-specific state. Include one declaration in your pull request
description or commit message.

- `Publish-Compatibility: unchanged` applies when the deployed contract stays the same.
- `Publish-Compatibility: backward-compatible` requires a new format with the same minimum writer.
- `Publish-Compatibility: breaking` requires a new format and a higher minimum writer.

For a changed contract, append the next format to
`internal/publish/compat/history.yaml` in the same change. Record the first
stable release, the earliest safe writer and the reason. Each new format
must target a later, unpublished release. Leave prior entries
intact. Add regression tests and keep a minimal historical example only when
needed to exercise a previous representation. Run the same check as CI with
`go run ./tools/checkpublish -base origin/main -assessment unchanged`,
substituting the appropriate assessment.

## Publishers

[Choose a provider](providers/index.md) for setup steps, credentials and what Colophon handles automatically.

| Driver | Purpose |
|--------|---------|
| `local` | Copy the built tree to a directory (offline preview / diffing). |
| `cloudflare-pages` | Deploy the site to Cloudflare Pages (direct upload). |
| `cloudflare-r2` | Upload files to Cloudflare R2 (S3 + R2 control-plane: public-URL discovery, `--create` expose). |
| `s3` | Upload files to any S3-compatible store (MinIO, B2, Wasabi, Amazon S3). |
| `tigris` | The `s3` driver with Tigris (Fly.io) defaults. Specify only a bucket. |
| `git` | Force-push the built tree to a branch of any git remote (GitHub/GitLab/Codeberg Pages, mirrors, self-hosted). |
| `github-pages` | The `git` driver with GitHub-friendly defaults (branch `gh-pages`). |
| `command` | Run any CLI against the built tree (surge, Netlify, Vercel, rsync, …). |

### Configuration and interpolation

Put driver settings under `variables`. Keep `id`, `driver`, `description`, `public_url`, `delete_orphaned` and `provision` on the publisher. Ordinary settings support either form below. Credential references are resolved separately when the driver opens.

| Form | Resolves to |
|------|-------------|
| `{env:VAR}` | the value of `VAR`, or empty if unset |
| `{env:VAR:-default}` | the value of `VAR`, or `default` if unset |

A variable in the shell takes precedence over `.env`, which takes precedence over `.env.defaults`. Run `colophon env` to see which variables the project references. In this example you can change the bucket without editing the file.

```yaml
publishers:
  - id: r2
    driver: cloudflare-r2
    variables:
      bucket: "{env:R2_BUCKET:-my-assets}"          # default when unset
      account_id: "{env:CLOUDFLARE_ACCOUNT_ID}"
    public_url: "{env:R2_PUBLIC_URL:-}"           # optional; empty default
```

The [command publisher](#run-any-cli-the-command-publisher) also fills in values such as `{dir}` and `{public_url}` at publish time. You can use both kinds of substitution in one command.


### Migrating publisher settings

Legacy flat fields still work. Within each publisher or override, a nested key wins even when empty. Colophon applies environment overrides one key at a time, so a legacy preview branch still overrides the base branch without replacing the other variables.

```sh
colophon doctor --fix --dry-run
colophon doctor --fix
```

The first command previews the file changes. The second updates publisher settings and environment overrides in `colophon.yaml`. Both `--modernise` and `--modernize` are aliases for `--fix`. The migration works on the original placeholders, checks the resulting YAML and replaces the file atomically. It refuses layouts it cannot safely convert, including shared YAML anchors and merge keys. Review the diff before committing. Older versions of Colophon need flat fields, so upgrade your CI runner before migrating.

### Secrets and permissions

Set credentials in the process environment or a private `.env` file. Omit the credential fields to use the driver defaults below. To use separate accounts, name the environment variables per publisher.

```yaml
publishers:
  - id: web
    driver: cloudflare-pages
    variables:
      project: my-site
      account_id: "{env:WEB_ACCOUNT}"
      api_token: "{env:WEB_TOKEN}"
  - id: media
    driver: cloudflare-r2
    variables:
      bucket: my-assets
      account_id: "{env:MEDIA_ACCOUNT}"
      api_token: "{env:MEDIA_TOKEN}"
      access_key_id: "{env:MEDIA_KEY}"
      secret_access_key: "{env:MEDIA_SECRET}"

environments:
  - name: preview
    publish: [web, media]
    primary: web
    overrides:
      web:
        variables:
          branch: preview
```

Only an exact quoted `"{env:NAME}"` is valid for `api_token`, `access_key_id` and `secret_access_key`. A missing or empty explicit reference fails when needed. Colophon never retries rejected credentials against another account. Supply both object key references together, including in overrides. HTTPS Git publishers also accept `variables.api_token`. External commands inherit their own credentials from the environment. Keep secrets out of command arguments.

For the website URL Colophon prefers the environment’s `base_url`, then the selected `primary` publisher, then the site default. Without `primary`, it looks for a website publisher in deployment order and excludes asset route targets. Remote doctor reports conflicting website URLs. Use `primary` or `base_url` to resolve them.

| Publisher | Secret env vars | Token permission |
|-----------|-----------------|------------------|
| `cloudflare-pages` | `CLOUDFLARE_API_TOKEN` | Account → Cloudflare Pages → **Edit** |
| `cloudflare-r2` | `R2_ACCESS_KEY_ID` / `R2_SECRET_ACCESS_KEY` (or `AWS_*`) | R2 → **Object Read & Write** (+ bucket-create for `--create`) |
| R2 domain discovery | `R2_API_TOKEN`, falling back to `CLOUDFLARE_API_TOKEN` | R2 domain read access for discovery, R2 management access to enable managed public access |
| `s3` | `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` | Object read & write (+ bucket-create for `--create`) |
| `tigris` | `TIGRIS_ACCESS_KEY_ID` / `TIGRIS_SECRET_ACCESS_KEY` (or `AWS_*`) | Tigris access key (`tid_`/`tsec_`) with Editor access |
| `git` / `github-pages` | `GITHUB_TOKEN` / `GH_TOKEN` / `GIT_TOKEN` (HTTPS remotes only) | Repo contents → **write** (e.g. a GitHub fine-grained PAT or `GITHUB_TOKEN` in Actions). SSH remotes use the agent without a token. |

Non-secret settings (account id, bucket, project) may use `{env:VAR}`
[config interpolation](#configuration-and-interpolation). Each driver's README documents its
settings and interpolation:
[local](../internal/publish/local/README.md),
[cloudflare-pages](../internal/publish/cloudflare/README.md),
[cloudflare-r2](../internal/publish/r2/README.md),
[s3 / tigris](../internal/publish/s3/README.md),
[git / github-pages](../internal/publish/git/README.md),
[command](../internal/publish/command/README.md).

Pages and storage are independent. With Pages alone, set the Pages token. With Pages and Amazon S3, add the AWS key pair and set the storage publisher’s `public_url` to the bucket or CDN address readers use. Neither arrangement needs R2. For Pages with R2, add the R2 object key pair. You can use a separate `R2_API_TOKEN` for domain discovery or grant the Pages token the necessary R2 access. A dedicated token takes precedence even if it fails. Use complete key pairs. A partial R2 or Tigris pair prevents fallback to AWS.

### Check a destination before deploying

```sh
colophon provision --env production --plan
colophon doctor --env production --check-credentials --check-dns
```

The default provision action is a read-only plan. It uses the selected environment’s publishers and overrides. Pages checks for the project and object stores issue a signed bucket HEAD request. A missing destination is a proposed creation in the plan and an error in remote doctor. Access denied stops creation. A successful check establishes read access only. Verify deployment, bucket creation and CORS permissions separately. Providers without a remote check are marked for manual setup. Neither command runs the site build, an external publisher command or an upload.

Plain `doctor` runs local checks. Add `--env production` to narrow publisher checks. The remote flags select a separate read-only check. `--check-dns` includes credential checks and resolves the configured site, active route and discovered public hosts. It cannot verify the DNS target, domain ownership, HTTPS or browser CORS. Attach a custom domain in Pages or the R2 bucket settings first, then follow the provider’s DNS instructions at your authoritative DNS host. For S3, use the CDN or hosting provider’s instructions. Colophon never changes DNS records.

### Provisioning with `--create`

Run `colophon provision --env production --apply` to create missing destinations without publishing. It checks all supported destinations before writing, then checks each missing destination again before creating it. A failure can leave earlier creations in place. Inspect the next plan before retrying. Existing projects, buckets, public access and CORS settings are left alone. For a combined setup and deployment, `colophon publish --env production --allow-publish --create` still deploys to existing destinations.

On **new buckets only**, both setup paths request CORS for GET and HEAD from any origin. R2 managed public access now requires explicit opt-in. Set `provision: {public_access: managed}` on the R2 publisher only if you want a new bucket served through `r2.dev`. This requires an R2 management token. Omit the setting or use `preserve` or `private` to leave public access alone. Existing domains remain discoverable regardless of this setting. Check warnings and configure any missing settings manually. Cross-origin [search](#routing-the-search-index) requires browser access.

### Generic S3 / MinIO / Backblaze / Wasabi

The `s3` driver is plain S3 (SigV4) with no control-plane code. Point it at any S3-compatible
store with an `endpoint` and `region`:

```yaml
publishers:
  - id: s3
    driver: s3
    variables:
      bucket: my-assets
      endpoint: "https://s3.us-east-1.amazonaws.com"   # or http://localhost:9000 (MinIO)
      region: us-east-1
    public_url: "https://my-assets.s3.us-east-1.amazonaws.com"
```

Credentials come from `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY`. With sufficient access, `publish --create` creates a missing bucket.
Set `public_url` to the address readers use for this bucket. A route without a resolvable URL stays inactive.

### Tigris (Fly.io)

[Tigris](https://www.tigrisdata.com/) uses the S3 client. The `tigris` driver supplies the endpoint (`https://t3.storage.dev`) and region (`auto`) so you only need to specify a bucket.

```yaml
publishers:
  - id: assets
    driver: tigris
    variables:
      bucket: my-blog-assets
    public_url: "https://my-blog-assets.t3.storage.dev"   # the bucket's public/CDN domain
```

Credentials come from `TIGRIS_ACCESS_KEY_ID` / `TIGRIS_SECRET_ACCESS_KEY` (the `tid_`/`tsec_`
keys, falling back to `AWS_*`). `publish --create` creates the bucket. Two things are one-time
**dashboard** settings (Tigris has no data-plane API for them, which is what keeps publishing
SDK-free): **make the bucket public** to serve a site from it, and optionally **attach a custom
domain** (a CNAME to `<bucket>.t3.storage.dev`). Newer accounts serve public content from
`t3.tigrisfiles.io`. Set `public_url` to whatever the bucket actually serves at.

> Provisioning credentials is separate: `flyctl storage create` issues a bucket + keys, but
> that's a one-time setup step, not part of `colophon publish`. colophon only consumes the keys
> from the environment.

## Git-based hosting (GitHub / GitLab / Codeberg Pages)

The `git` driver replaces the destination branch with a single commit containing the current build. A service such as GitHub Pages can serve that branch directly. Colophon stages the files in a temporary repository and pushes with [go-git](https://github.com/go-git/go-git).

> [!warning] Choose a dedicated branch
> Each publish force-pushes the new build and replaces the branch history. Keep your source files on a different branch.

| Setting | Default | Purpose |
|---------|---------|---------|
| `repo` | *(required)* | Remote URL (`https://…`, `git@host:owner/repo`, `ssh://…`) or local path. |
| `branch` | `main` (`gh-pages` for `github-pages`) | The branch to force-push. |
| `public_url` | *(provider-derived)* | The site's canonical URL. Auto-derived for known hosts (below); set it for a custom domain. |
| `commit_author` / `commit_email` | `colophon` / `colophon@users.noreply.github.com` | Author of the publish commit. |
| `commit_message` | `colophon: publish <timestamp>` | Commit message. |

`public_url` is auto-derived from the remote for known hosts, so you usually don't set it:

| Host | Repo | Derived URL |
|------|------|-------------|
| `github.com` | `me/blog` | `https://me.github.io/blog/` |
| `github.com` | `me/me.github.io` | `https://me.github.io/` (user/org site) |
| `gitlab.com` | `me/site` | `https://me.gitlab.io/site/` |
| `codeberg.org` | `me/pages` | `https://me.codeberg.page/` |

Anything else (a self-hosted host, a custom domain via a `CNAME`) resolves no URL. Set
`public_url` explicitly.

### GitHub Pages

```yaml
publishers:
  - id: pages
    driver: github-pages              # branch defaults to gh-pages
    variables:
      repo: "git@github.com:me/blog.git"   # SSH: pushes via your ssh-agent

environments:
  - name: production
    publish: [pages]
    allow_publish: true
```

For branch-based publishing, select the dedicated `gh-pages` branch and its root folder in **Settings → Pages**. GitHub excludes pushes made with an Actions workflow's default `GITHUB_TOKEN` from triggering a branch-based Pages build. [GitHub's branch publishing rules](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site)

For a deploy from GitHub Actions, select **GitHub Actions** as the Pages source. The example workflow reads the repository's actual Pages URL, runs `colophon build`, uploads `public/`, and deploys that artifact in a separate job. Use the site's `base_url: "{env:SITE_URL:-http://localhost:8080}"` so project prefixes and custom domains reach the generated links. [Example Actions workflow](../examples/colophon-manual/manual/hosting/ci/manual.yml) · [Deploying manuals to Pages and other providers](../examples/colophon-manual/manual/hosting/deployment.md)

### GitLab Pages

```yaml
  - id: pages
    driver: git
    variables:
      repo: "git@gitlab.com:me/site.git"
      branch: pages                      # match your .gitlab-ci.yml `pages` job source
```

GitLab serves Pages from a CI job, so the branch is whatever your `pages:` job builds from.

### Codeberg Pages

```yaml
  - id: pages
    driver: git
    variables:
      repo: "git@codeberg.org:me/pages.git"
      branch: pages                      # Codeberg serves the `pages` branch
```

### Any git remote

You can push to a mirror, a self-hosted Forgejo/Gitea, or a local bare
repo (handy for tests). Set `public_url` since the host is unknown:

```yaml
  - id: mirror
    driver: git
    variables:
      repo: "git@git.example.com:web/site.git"
      branch: deploy
    public_url: "https://www.example.com"
```

**Authentication** follows the remote scheme: an `https://` remote uses a token from
`GITHUB_TOKEN` / `GH_TOKEN` / `GIT_TOKEN`; an `git@…` / `ssh://` remote uses your SSH agent; a
local path needs neither.

## Run any CLI: the `command` publisher

Use the `command` driver to pass the built directory to a deployment tool such as Netlify, Vercel, Wrangler or `rsync`.

colophon materialises the (routed) tree to a temp directory and runs your command there, with
the directory as its working dir, the parent environment inherited (so the tool's own token var
flows through), `COLOPHON_*` context injected, and `CI=true`. A non-zero exit fails the publish.

```yaml
publishers:
  - id: surge
    driver: command
    variables:
      command: ["surge", "{dir}", "myblog.surge.sh"]   # argument list
    public_url: "https://myblog.surge.sh"            # SURGE_TOKEN comes from the env

  - id: rsync
    driver: command
    variables:
      host: "deploy@example.com:/var/www/blog"          # any custom setting → {host}
      command: ["rsync", "-az", "--delete", "{dir}/", "{host}"]
    public_url: "https://www.example.com"
```

Colophon runs the argument list directly. For shell syntax such as pipes or `&&`, invoke the shell explicitly.
`["sh", "-c", "aws s3 sync {dir} s3://bucket --cache-control max-age=3600"]`.

**Interpolation.** Every argument is interpolated with `{placeholder}` tokens drawn from your own
publisher settings plus colophon runtime values (which win on a clash): `{dir}` / `{output_dir}`
(the materialised tree, also the CWD), `{manifest}` (a JSON file classifying each path as
page/asset/feed/… with content-type and size, written *beside* the tree so it isn't published
unless you reference it), `{public_url}`, `{id}`, `{file_count}`, and any setting you declare
(`{host}`, `{domain}`, `{project}`, …). Unknown placeholders error, so a typo fails loudly.
Per-environment `overrides` vary any setting, so one `command` publisher can target staging vs
production. The same values are exposed as `COLOPHON_OUTPUT_DIR` / `COLOPHON_MANIFEST` /
`COLOPHON_PUBLIC_URL` / … env vars.

> [!tip] Keep credentials out of the argument list
> The program inherits your environment and runs with your privileges. Let it read a token such as `$SURGE_TOKEN` directly. Command arguments can appear in process listings and shell history.

## Per-environment overrides

Use `overrides` with a publisher ID to change one setting for a particular environment. For example, a single local publisher can write two versions of the site to different directories.

```yaml
publishers:
  - id: local
    driver: local
    variables:
      path: ./dist            # default output dir

environments:
  - name: dist
    publish: [local]        # → ./dist
  - name: text
    publish: [local]
    theme: minimal
    overrides:
      local:
        variables:
          path: ./dist-text   # same publisher, a different dir for this env
```

Overrides also carry per-environment publisher tweaks like a Cloudflare Pages `branch`.

## Link sites across environments

Write ordinary public links in Markdown and templates, including any section
anchor. For example, use `[Install](https://docs.example.org/start/#install)`.
Two local projects can follow each other without sharing a repository.

### Automatic local discovery

Keep the public `base_url` in each site configuration. Run these commands in
separate terminals, each from its own project directory.

```sh
# Website with site ID www and base_url https://example.org
colophon serve --addr 127.0.0.1:8474

# Manual with site ID docs and base_url https://docs.example.org
colophon serve --addr 127.0.0.1:8479
```

Open `http://127.0.0.1:8474/www/preview/`. The Install link now opens
`http://127.0.0.1:8479/docs/preview/start/#install`. A link back to the
website works the same way. Refresh after starting or stopping either server.

Colophon matches the other project's public base URL and the current
environment name. Both processes must share the same user's cache directory.
Discovery works for local requests on loopback or wildcard listeners. It uses
short-lived files under `colophon/previews` in the user cache. If the other
server crashes, its registration expires after six seconds. Missing or
ambiguous matches keep the public link. Check for duplicate previews, a
different environment name or a changed `base_url` if a link stays public.

### Override destinations with linked_sites

Add the optional top-level `linked_sites` list to the project containing
the links. Configure the other project too if it needs a return override.

```yaml
linked_sites:
  - origin: https://docs.example.org
    serve: "http://127.0.0.1:9000/docs/{environment}/"
    environments:
      preview: "https://preview.docs.example.org/"
```

- `origin` is a unique public HTTP or HTTPS origin, including the port if
  needed. Omit the path.
- `serve` takes precedence over discovery, even if that address is offline.
  Use `{environment}` for the current name or a fixed URL to target a specific
  environment. Omit this field to keep automatic discovery.
- `environments` maps named builds and publishes to deployed base URLs.
  For example, `colophon build --env preview` uses the hosted preview above.
  An empty or missing destination keeps the public link. Builds and publishes
  never consult the local registry.

Only HTML anchor destinations change. Paths, query strings and section IDs
survive the change. Canonical tags, media sources, code examples and feed
files keep their original URLs. No browser script is required.

## Redirects (aliases)

A post's `aliases:` ([Authoring → Redirects](content.md#redirects-aliases)) produce, at build
time, a meta-refresh stub per old URL, a root `_redirects` file, and a root `.nojekyll`. How that
becomes a redirect depends on the host:

| Host | Result |
|------|--------|
| Cloudflare Pages, Netlify, GitLab Pages | real **301** from `_redirects` |
| S3 static-website hosting | real **301** because the `s3` publisher sets the object redirect header on publish |
| Cloudflare R2, bare S3/MinIO, local | client-side **meta-refresh** stub (no in-bucket redirects) |
| GitHub Pages | client-side **meta-refresh** stub; the `.nojekyll` is what keeps `_search/` and the stubs from being stripped |

So redirects work everywhere; hosts that support server-side rules get a true 301, the rest fall
back to the (always-emitted) stub. `colophon doctor` warns about alias conflicts before you ship.

## WebSub (real-time feeds)

[WebSub](https://www.w3.org/TR/websub/) lets subscribers get your new posts pushed instantly
instead of polling. List one or more public hubs and colophon does both halves: it advertises them
in every feed (`<link rel="hub">` in RSS/Atom, a `hubs` entry in JSON Feed, plus `rel="self"`), and
**pings them after each successful publish** so the hub re-fetches and fans out to subscribers.

```yaml
sites:
  - id: main
    federation:
      websub:
        hubs:
          - https://pubsubhubbub.appspot.com/   # Google's public hub (or run your own)
```

Colophon contacts configured hubs only on a real deployment with a public `base_url`. If a hub fails to respond, the log shows `WEBSUB … ping failed` and the deployment continues.

## On-site search

Follow [Site search](site-search.md) to enable and test the search box.

The browser searches the files under `_search/`. Choose `search: lexical` for exact and prefix matches. Enable `fuzzy` to find words with small spelling errors. This roughly doubles the index size.

Results are **prefix-matched** by default ("wiki" → "wikilinks"), with query-aware highlighting
and an occurrence count. The index + reader ship only when search is on, under `_search/`; a theme
renders the box (the `press`, `press-gazette` and `press-broadsheet` themes include one). `colophon search "<query>"` queries
the same engine from the CLI (always fuzzy), in text or `--json`.

For large sites, the index can be **routed to an object store** to keep it off a Pages-style file
budget. See [Routing the search index](#routing-the-search-index) below (it also covers the CORS
that a cross-origin index needs, requested by `--create` on new buckets).

### Search across two Colophon sites

A site's `search.sources` adds independently published indexes to its visitor search box. For example, to search a journal at `colophon.blog` and its handbook at `docs.colophon.blog`, enable `search: lexical` on both sites and publish the handbook first. Each search-enabled build writes `search-index.json` at the site's public root. Set `discover` to the handbook’s public directory. The visitor’s browser reads the descriptor on its first search to find the current manifest.

```yaml
sites:
  - id: journal
    title: Colophon
    base_url: https://colophon.blog
    search:
      mode: lexical
      sources:
        - name: Handbook
          discover: https://docs.colophon.blog/
```

Rebuild and publish the journal. A query runs against the journal and the handbook. Results carry their site labels and open the original page or section directly. The reader interleaves one hit per source at each rank, starting with the local site. A failed or timed-out source is identified in the results panel, and readers can open matches from the available sites. A page that explicitly selects a different local manifest, such as a release-specific manual, keeps its scoped search. A source can also point directly to a specific remote release manifest. Each site's CLI `colophon search` continues to query that project's local content.

For a subpath deployment, use `discover: https://example.org/manual/`. For a specific release, set `url` to the release manifest instead of setting `discover`. Each source needs a unique display name.

When the index lives on a CDN, discovery reads the manifest from the descriptor’s `url` and opens results on the public site. Set `site_url` explicitly if the intended result origin differs from the discovery site, or if you pin a CDN manifest. Allow anonymous cross-origin GET requests from the journal on the descriptor, manifest, shards and fragments. For example, send `Access-Control-Allow-Origin: https://colophon.blog` on those resources. In a two-way setup each site lists its peer. An HTTPS site needs HTTPS resources.

## Routing assets to an object store

If your host limits the number or size of files, send large assets to an object store. A route selects files by path and rewrites their URLs to point at the store.

```yaml
sites:
  - id: main
    routing:
      - match: "**/assets/**"          # glob; ** crosses slashes, * does not
        publisher: r2                  # rewrite target inherited from the r2 publisher

publishers:
  - id: r2
    driver: cloudflare-r2
    variables:
      bucket: "{env:R2_BUCKET:-my-assets}"
      account_id: "{env:CLOUDFLARE_ACCOUNT_ID}"
    public_url: "{env:R2_PUBLIC_URL:-}"  # optional; auto-discovered for R2 (see below)

environments:
  - name: production
    publish: [cf, r2]    # HTML to Pages, routed images to R2
```

How it works:

1. **Build** points routed images at the object store. Links in rendered HTML also use
   the store URL when they point to an asset included in the build. For example, a theme
   can link to a chart embedded in another post. A link alone does not import a file.
2. **Publish** partitions the tree: the route's publisher (`r2`) receives only the matched
   files; every other publisher (`cf`) receives the unrouted remainder.

Colophon uses the route’s `base_url` first, then the target publisher’s `public_url`. For R2, omit both to discover the shortest enabled custom domain, then the enabled managed `r2.dev` address. Connect a custom domain later and the next publish will prefer it. Use an override to pin a particular domain or external CDN.

A rule is **inactive until a URL resolves _and_ its publisher is deploying** in the
environment. With nothing resolvable, routing is a no-op: images stay co-located and the
whole tree goes to the default publisher, so local builds and previews work with no object
store configured.

### Verify public asset delivery

After uploading to a remote route target, `colophon publish` checks every routed file at its public URL before deploying the pages. It includes unchanged files. Look for `verified_public_assets` in the publish log. A storage upload count alone only confirms that the store accepted the files.

Generated readings and `audio_file` recordings have a public JSON sidecar beside the recording, even when the routing rule only matches the audio extension. It contains the SHA-256 checksum of the published bytes and optional waveform peaks. S3, R2 and Tigris read back a sidecar before accepting an unchanged listing on republish. Colophon compares up to four sidecars at a time before uploading missing or different copies. Read errors stop publication. Local publishers compare files on disk. Use regular files in the destination. A symbolic link can redirect a repair to another file, so Colophon stops if it finds one.

The public check requests the entire audio sidecar and compares it with the build. It requests only the first 512 bytes of other assets, including the audio itself. These requests use no storage credentials, with up to four requests in flight. It retries transient errors and missing objects up to twice. A failed check stops the publish. Files already delivered to storage stay there. Fix the public URL or permissions and rerun the same command. Local directory publishers and ordinary builds do not perform these requests.

For R2, check that the hostname is connected to the bucket under **Custom Domains**. Use the [R2 custom domain setup](https://developers.cloudflare.com/r2/buckets/public-buckets/#custom-domains) to connect the hostname. A CNAME pointing to the account’s S3 API endpoint (`<account-id>.r2.cloudflarestorage.com`) does not select a bucket.

An explicit `public_url` overrides discovery, including a value supplied through `.env.defaults`. Test that address from a reader’s browser. The check verifies reachability, not browser CORS policy or complete file integrity.

### Routing the search index

The static search index (`_search/**`) can be routed to the object store too, to keep it off a
Pages-style file budget:

```yaml
routing:
  - match: "_search/**"
    publisher: r2
```

The browser fetches the index and imports `search.js` from the store. Allow cross-origin GET requests on the bucket. See [Provisioning](#provisioning-with---create) for automatic setup.
Unrouted, the index stays on the same origin and no CORS is involved.
