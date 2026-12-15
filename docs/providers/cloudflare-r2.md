---
group: sidebar
position: 456
theme:
  hints:
    section: Providers
    label: Cloudflare R2
---

# Cloudflare R2

1. Choose a dedicated bucket and replace `field-notes-assets` below. Set `CLOUDFLARE_ACCOUNT_ID`, `R2_ACCESS_KEY_ID` and `R2_SECRET_ACCESS_KEY`. The keys need object read and write access.
2. For a production domain, open the bucket’s **Settings → Custom Domains** and [connect the hostname](https://developers.cloudflare.com/r2/buckets/public-buckets/#custom-domains). Wait for it to become active. If Cloudflare reports a conflicting DNS record, check its purpose before replacing it.
3. For discovery, set `R2_API_TOKEN` with permission to read bucket domains or use a shared `CLOUDFLARE_API_TOKEN` with that access. The account endpoint ending in `.r2.cloudflarestorage.com` accepts authenticated uploads. Pointing a CNAME there does not connect a hostname to your bucket.

Follow [the storage setup](index.md#where-should-the-files-go) and add this entry under `publishers`.

```yaml
- id: media
  driver: cloudflare-r2
  variables:
    bucket: field-notes-assets
    account_id: "{env:CLOUDFLARE_ACCOUNT_ID}"
  # public_url: https://assets.example.org   # optional override
  delete_orphaned: false
```

## What Colophon does

Colophon derives the upload endpoint from the account ID. An explicit `public_url` takes priority. If you omit it and supply a discovery token, Colophon looks for the shortest enabled custom domain, then an enabled `r2.dev` address.

Existing buckets keep their current access and CORS settings. With sufficient permissions, `provision --apply` or `publish --create` can create the bucket and request browser read access through CORS. To enable the managed development address on a new bucket, explicitly set `provision: {public_access: managed}` alongside `variables` and provide an R2 management token. You connect the production domain yourself.

If uploads succeed but public requests return 403, check the bucket’s custom domain and any `R2_PUBLIC_URL` override. If images work but search or waveform requests fail, check [CORS](../publishing.md#routing-the-search-index).

Run `colophon publish --env production --allow-publish`. Check for `verified_public_assets` in the log and open an image from the published site in a private window.
