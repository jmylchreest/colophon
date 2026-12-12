---
group: sidebar
position: 95
theme:
  hints:
    section: Getting started
    label: Automate publishing
---

# Automate publishing

Once you’ve [built your blog](quickstart.md), you can publish each change to `main` automatically. This example uses GitHub Actions and Cloudflare Pages. For other hosts, see [publishing](publishing.md).

## 1. Connect your project

Keep your blog in a GitHub repository with `colophon.yaml` at the root. Use a Cloudflare Pages [Direct Upload project](https://developers.cloudflare.com/pages/get-started/direct-upload/) with `main` as its production branch.

In GitHub, open **Settings → Secrets and variables → Actions**. Add these repository secrets.

- `CLOUDFLARE_ACCOUNT_ID` holds the ID of the account that owns the project.
- `CLOUDFLARE_API_TOKEN` holds a [Cloudflare token](https://developers.cloudflare.com/pages/how-to/use-direct-upload-with-continuous-integration/) with **Cloudflare Pages → Edit** on that account. Keep the token out of your repository.

## 2. Choose the destination

Replace the starter `publishers` and `environments` blocks in `colophon.yaml`. Change `field-notes` to your Pages project name and set your site's `base_url` to its public address.

```yaml
publishers:
  - id: pages
    driver: cloudflare-pages
    project: field-notes
    account_id: "{env:CLOUDFLARE_ACCOUNT_ID}"

environments:
  - name: production
    publish: [pages]
    allow_publish: false
    overrides:
      pages: {branch: main}
```

Run `colophon build --env production` locally to check the site. The publish gate requires the workflow to explicitly allow deployment.

## 3. Add the workflow

Save this as `.github/workflows/publish.yml`. The setup action installs Colophon, then `publish` builds and uploads the site.

```yaml
name: Publish blog
on:
  push:
    branches: [main]
permissions:
  contents: read
concurrency: publish-blog
jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
        with:
          persist-credentials: false
      - uses: jmylchreest/colophon@f773d436d8b14ac9380c59463a2ad08c47e5eb2a
        with:
          version: v0.0.44
      - run: colophon publish --env production --allow-publish
        env:
          CLOUDFLARE_ACCOUNT_ID: ${{ secrets.CLOUDFLARE_ACCOUNT_ID }}
          CLOUDFLARE_API_TOKEN: ${{ secrets.CLOUDFLARE_API_TOKEN }}
```

## 4. Verify the first deployment

Commit the configuration and workflow. Pushing to `main` will publish your site. Open **Actions → Publish blog** in GitHub and check that the run succeeds. Visit the public URL and open your first post.
