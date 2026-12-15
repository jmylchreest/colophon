---
group: sidebar
position: 458
theme:
  hints:
    section: Providers
    label: Tigris
---

# Tigris

1. Choose a dedicated bucket. Set `TIGRIS_ACCESS_KEY_ID` and `TIGRIS_SECRET_ACCESS_KEY` with list, read and write access.
2. Enable public access for the intended assets in Tigris. Copy the bucket’s public URL from your dashboard or attach your own domain.
3. Replace the bucket name and public URL below.

Follow [the storage setup](index.md#where-should-the-files-go) and add this entry under `publishers`.

```yaml
- id: media
  driver: tigris
  variables:
    bucket: field-notes-assets
  public_url: https://assets.example.org
  delete_orphaned: false
```

## What Colophon does

Colophon supplies the Tigris endpoint and the `auto` region, then synchronises changed files. It falls back to the AWS access key variables if Tigris credentials are absent. With suitable permissions, `--create` can create a missing bucket and request CORS. You manage public access and custom domains in Tigris.

Run `colophon publish --env production --allow-publish`. Check for `verified_public_assets` in the log and open an image from the published site in a private window.
