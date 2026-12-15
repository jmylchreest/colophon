---
group: sidebar
position: 450
theme:
  hints:
    section: Providers
    label: Choose a provider
---

# Choose a provider

A publisher sends a finished site to a destination. Start with one host. Add object storage only if you want to serve media or search files separately.

## Where should the pages go?

- [Local directory](local.md) lets you inspect the output or serve it from your own web server.
- [Cloudflare Pages](cloudflare-pages.md) hosts the site directly.
- [GitHub Pages](github-pages.md) publishes from a dedicated branch.
- [Git remote](git.md) sends files to GitLab, Codeberg or your own repository.
- [External command](command.md) runs a deployment tool you already use.

## Where should the files go?

By default the files travel with the pages. For separate storage choose [Cloudflare R2](cloudflare-r2.md), [S3-compatible storage](s3.md) or [Tigris](tigris.md).

Add this rule to the existing entry under `sites` in `colophon.yaml`.

```yaml
routing:
  - match: "**/assets/**"
    publisher: media
```

Keep the page publisher named `web`. Append the storage guide’s `media` entry to the same `publishers` list. Update the production environment to use both.

```yaml
environments:
  - name: production
    publish: [web, media]
    allow_publish: false
```

Use a dedicated bucket. By default Colophon removes orphaned files when it synchronises storage. The examples disable deletion for your first deployment.

## Publish and check

[Inspect your destinations](../publishing.md#check-a-destination-before-deploying) with `colophon provision --env production`. Add `--apply` only to create missing resources. Run `colophon doctor --env production --check-dns` to check read access and hostname resolution.

Keep credentials in your shell or CI secrets. Run `colophon build --env production` to check the build. When ready to deploy, run `colophon publish --env production --allow-publish`. Add `--create` only when you want Colophon to provision supported destinations.

With an active route, Colophon uploads the files first, checks their public URLs, then publishes the pages. If no public URL resolves, the route stays inactive and the files stay with the pages. See [routing details](../publishing.md#routing-assets-to-an-object-store).

Looking for generation providers? See [image generation](../image-generation.md) and [text-to-speech](../text-to-speech.md).
