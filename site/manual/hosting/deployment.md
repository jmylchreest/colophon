---
type: documentation
title: Deploy the rendered site
description: Publish a manual and blog from GitHub Actions to GitHub Pages, Cloudflare Pages or an existing Colophon publisher.
docs:
  order: 45
---

Colophon builds the blog, every selected manual edition and their search indexes together. The web host only needs the generated files. Git and the Colophon executable run in CI. This guide uses the publishing engine that introduced versioned manuals.

## GitHub Pages

Select **Settings → Pages → Source → GitHub Actions**. Copy the workflow in [Publish a manual from Git](git-releases.md#run-on-release-and-branch-pushes) to the application's repository. Configure the `github-pages` deployment environment to allow the protected branches and release tags that trigger the workflow.

Set the following field on the site in `colophon.yaml`. The workflow passes the URL reported by GitHub's Pages configuration to the build. This includes the repository path for a project site such as `https://jmylchreest.github.io/tinct` and the configured domain for a custom site.

```yaml
base_url: "{env:SITE_URL:-http://localhost:8080}"
```

The build job uploads only `site/public/`. This contains the blog, feeds, `docs/`, `_search/` and theme assets. The deployment job receives the Pages artifact from that run. A later release rebuilds the selected collection, so earlier editions remain available at their original paths. A domain or mount-path change requires a new build to update canonical, search and feed URLs. [GitHub Pages workflow documentation](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)

## Cloudflare Pages and the existing publishers

For a site that already runs `colophon publish`, keep the same workflow and add the manual to its site configuration. The native command renders into `.colophon/build/<environment>/`, applies that environment's routes, and sends the result to its publishers. Running `colophon build` beforehand is optional. To deploy an already built `public/` artifact to a Cloudflare Direct Upload project, Wrangler also accepts that directory, for example `wrangler pages deploy public --project-name my-app --branch main`. Build it with that site's URL. [Cloudflare Direct Upload](https://developers.cloudflare.com/pages/get-started/direct-upload/)

To use the Colophon Cloudflare driver in Actions, keep the checkout and engine build steps from the Git workflow. Replace the Pages-specific steps and deploy job with the following step in the build job. Give that job a protected `production` environment holding the Cloudflare token. Set `CLOUDFLARE_ACCOUNT_ID` as an environment variable in GitHub's Actions settings under Variables, and `CLOUDFLARE_API_TOKEN` as an environment secret with **Account → Cloudflare Pages → Edit** for the account that owns the project.

```yaml
- name: Publish to Cloudflare Pages
  working-directory: site
  env:
    CLOUDFLARE_ACCOUNT_ID: ${{ vars.CLOUDFLARE_ACCOUNT_ID }}
    CLOUDFLARE_API_TOKEN: ${{ secrets.CLOUDFLARE_API_TOKEN }}
  run: '"$RUNNER_TEMP/colophon" publish --env production --allow-publish'
```

Configure the site repository with the actual Pages project, its production branch and public URL. A preview can have its own environment, branch and base URL.

```yaml
publishers:
  - {id: pages, driver: cloudflare-pages, project: my-app}

environments:
  - name: production
    base_url: https://my-app.pages.dev
    publish: [pages]
    allow_publish: false
    overrides:
      pages: {branch: main}
```

| Destination | What gets published |
| --- | --- |
| Cloudflare Pages | A deployment manifest for the complete page-host tree. The driver asks Cloudflare which output hashes need uploading. |
| Local directory, R2, S3 or Tigris | Colophon compares destination keys and file fingerprints, then uploads new or changed files. A bucket serving the whole site needs a website endpoint or frontend that resolves directory URLs to `index.html`. |
| Git, including the `github-pages` branch driver | A new orphan commit replaces the configured output branch. Use a dedicated deployment branch. For GitHub Actions, the artifact workflow above deploys with the workflow token. |
| Command | The configured CLI receives the build directory, filtered to the files assigned to this publisher. It can hand that tree to an existing deployment service. |

## Keep large manuals on a separate asset host

A site with a Pages publisher and R2 can keep HTML on Pages and serve search and immutable manual objects from R2. Add the following rules to the site's existing `routing` list. Include both publisher IDs in the production environment, for example `publish: [pages, r2]`. Supply the bucket's public URL in its publisher configuration or let the native publisher resolve it. Enable cross-origin reads from the website on the asset host so the browser can load the search index.

```yaml
routing:
  - {match: "_search/**", publisher: r2}
  - {match: "docs/objects/**", publisher: r2}
```

The native publisher uploads the routed files before publishing the HTML. Per-edition manifests stay with the pages. Their `body_url` and `text_url` identify the exact Markdown and section text on the asset host. Relative media links in the manual point to that host too. For a plain `colophon build` all these files stay in `public/`, so the Pages artifact workflow can deploy the site by itself. If multiple environments share a bucket, set `delete_orphaned: false` on the bucket publisher or use a dedicated bucket for each environment. Otherwise one environment can prune files still referenced by another.

Identical manual bodies across releases contribute one `.md` object. Each edition still has complete HTML with its own navigation. Ordinary blog posts also retain one HTML file per URL. The provider compares the final output bytes when deciding what to transfer. Include all edition HTML files when estimating Pages file limits. [Cloudflare Pages limits](https://developers.cloudflare.com/pages/platform/limits/)
