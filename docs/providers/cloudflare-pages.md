---
group: sidebar
position: 452
theme:
  hints:
    section: Providers
    label: Cloudflare Pages
---

# Cloudflare Pages

1. Choose a [Direct Upload](https://developers.cloudflare.com/pages/get-started/direct-upload/) project name. Use its production branch below.
2. Set `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN` with Pages Edit access for that account.
3. Replace `field-notes` with your project name.

In `colophon.yaml`, use these publisher and environment settings.

```yaml
publishers:
  - id: web
    driver: cloudflare-pages
    project: field-notes
    branch: main

environments:
  - name: production
    publish: [web]
    allow_publish: false
```

## What Colophon does

Run `colophon publish --env production --allow-publish --create` to create a missing project and deploy. Omit `--create` for normal updates. Colophon uploads changed files and reports a deployment URL. By default it keeps the latest deployment per branch. Set `prune: never` on the publisher to keep older deployments.

Open the project URL and follow a page link. Connect a custom domain in Pages if you want one. For push-to-deploy, see [Automate publishing](../automation.md).
