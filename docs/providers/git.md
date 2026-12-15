---
group: sidebar
position: 454
theme:
  hints:
    section: Providers
    label: Git remote
---

# Git remote

1. Create a repository on GitLab, Codeberg or your own Git server. Give your SSH agent write access or use an HTTPS remote with `GIT_TOKEN`.
2. Choose a dedicated output branch. The Git driver defaults to `main` and force-pushes the destination. Always specify a branch separate from your source.
3. Replace the repository and reader-facing address below.

In `colophon.yaml`, use these publisher and environment settings.

```yaml
publishers:
  - id: web
    driver: git
    variables:
      repo: git@example.org:team/field-notes.git
      branch: published
    public_url: https://notes.example.org

environments:
  - name: production
    publish: [web]
    allow_publish: false
```

## What Colophon does

Run `colophon publish --env production --allow-publish`. Colophon commits the built files and replaces the destination branch. Check for `index.html` at its root.

Your host still needs to serve that branch. Set up the host’s Pages or deployment job and open the public URL. See the [GitLab](../publishing.md#gitlab-pages) and [Codeberg](../publishing.md#codeberg-pages) examples.
