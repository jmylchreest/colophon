---
group: sidebar
position: 405
theme:
  hints:
    label: Analytics
    section: Publish and share
---

# Analytics & telemetry

Site analytics tell you which pages people read. App telemetry tells the Colophon maintainer how the publishing tool is used. You control them separately.

Site analytics stay off until you configure a provider under `sites[].analytics`. Check the [telemetry settings](#opting-out) separately if you use a release binary.

## Site analytics (reader beacon)

Add the providers you use to the appropriate site entry.

```yaml
sites:
  - id: main
    analytics:
      statsfactory:                       # cookieless, DNT-respecting
        server_url: "{env:STATSFACTORY_SERVER_URL:-}"
        app_key: "{env:STATSFACTORY_APP_KEY:-}"
      google_analytics:                   # GA4 sets cookies
        measurement_id: "{env:GA_MEASUREMENT_ID:-}"
```

Each provider is independent and inert until configured. The **statsfactory** beacon is a
~2 KB dependency-free `analytics-sf.js` written once to the site root and referenced by every
page. It:

- sends `page_view` on load and `page_engagement` (active milliseconds, as the metric value)
  on hide/unload;
- is **cookieless** (session id in `sessionStorage`, per tab);
- **honours Do-Not-Track / Global Privacy Control** and sends nothing when either is set.

Its public per-page dimensions are `post.slug`, `post.type`, `post.author`, `post.tags`, plus
`page.path` and `referrer`. The statsfactory ingest key is a **public `sf_live_` key**, safe to
embed in pages. The **hidden persona is never sent to the beacon**.

Google Analytics uses `analytics-ga.js` to load Google’s `gtag.js`. Colophon includes a loader only for the providers you enable.

Every built-in and contrib theme includes the beacon by rendering `{{ analytics_head|safe }}`
before `</body>`; a JS-enabled custom theme should too (see [themes](themes.md#analytics)).

> [!note] Google Analytics sets cookies
> Check your site’s consent requirements before enabling it.

### Injecting site credentials

Values usually come from `{env:VAR}` placeholders. colophon loads two dot-env files from the
project root before interpolation and **never overrides a variable already set in the real
environment**:

```
real environment (e.g. CI secrets)  >  .env (local, gitignored)  >  .env.defaults (committed)
```

So: commit your statsfactory endpoint + public key in `.env.defaults`, override per-machine in
a local `.env`, and override in CI via repository Variables/Secrets.

In GitHub Actions, open **Settings → Secrets and variables → Actions**. Put `STATSFACTORY_SERVER_URL` and the public `STATSFACTORY_APP_KEY` in Variables. Keep private deployment credentials such as `CLOUDFLARE_API_TOKEN` and `R2_SECRET_ACCESS_KEY` in Secrets.

## App telemetry (colophon's own usage)

When telemetry is enabled, `colophon build` and `colophon publish` report usage to the maintainer. These events exclude article content. Colophon caches a SHA-256 identifier in `.colophon/telemetry.id`. A reporting failure does not interrupt a build, and `colophon serve` sends no events.

Credentials default to values **baked into the binary at release**, so a released colophon
reports by default (opt-out); a source/dev build has no baked creds and reports nothing. To
build a release with telemetry:

```sh
go build -ldflags "\
  -X github.com/jmylchreest/colophon/internal/telemetry.DefaultServerURL=https://stats.example.com \
  -X github.com/jmylchreest/colophon/internal/telemetry.DefaultAppKey=sf_live_xxxxxxxx" \
  ./cmd/colophon
```

colophon's release workflow (`.github/workflows/build-release.yml`) bakes these from the
repository's `COLOPHON_TELEMETRY_*` secrets/variables, alongside the version (from the git tag),
so tagged binaries are versioned and report by default. A project may override the destination
(e.g. to self-host the maintainer role) under `telemetry.statsfactory`.

## Event model

statsfactory dimensions are arbitrary and defined at ingest time, so these compose into pivot
and breakdown views.

| Surface | Event | Value | Key dimensions | Answers |
|---------|-------|-------|----------------|---------|
| Site | `page_view` | None | `post.slug`, `post.type`, `post.tags`, `post.author` | most popular posts |
| Site | `page_engagement` | active ms | `post.slug` | engagement time per post |
| App | `build` | page count | `theme`, `env` | builds over time |
| App | `source_indexed` | doc count | `source.type`, `source.id`, `env` | document count × source type |
| App | `publish` | uploaded | `publisher.type`, `publisher.id`, `status`, `env` | published docs/executions × publisher type |

## Opting out

- **App telemetry:** `telemetry.enabled: false`, `COLOPHON_TELEMETRY=off`, or
  `telemetry.statsfactory.enabled: false`.
- **A site analytics provider:** omit it, or set its `enabled: false`.
- **Readers** opt out of the beacon automatically via Do-Not-Track / Global Privacy Control.
