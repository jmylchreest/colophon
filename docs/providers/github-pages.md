---
group: sidebar
position: 453
theme:
  hints:
    section: Providers
    label: GitHub Pages
---

# GitHub Pages

1. Create a repository and replace `owner/field-notes` below. Reserve `gh-pages` for generated files. Colophon force-pushes this branch.
2. For HTTPS, set `GITHUB_TOKEN` with repository contents write access in your local shell. Alternatively use an SSH remote with an authorised SSH agent.

In `colophon.yaml`, use these publisher and environment settings.

```yaml
publishers:
  - id: web
    driver: github-pages
    variables:
      repo: https://github.com/owner/field-notes.git
      branch: gh-pages

environments:
  - name: production
    publish: [web]
    allow_publish: false
```

## What Colophon does

Run `colophon publish --env production --allow-publish`. Colophon commits the built site, pushes it to `gh-pages` and can infer the usual GitHub Pages URL.

In [Settings → Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site), choose **Deploy from a branch**, select `gh-pages` and `/ (root)`, then save. Check the published URL. In GitHub Actions, pushes made with the built-in `GITHUB_TOKEN` do not trigger a Pages build. Use a deployment workflow or a suitable separate credential.
