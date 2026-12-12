# Let readers follow your domain

[Bridgy Fed](https://fed.brid.gy) lets readers follow your site from Mastodon or Bluesky. It reads your public feed and can send replies back as webmentions.

## Connect your site

1. **Publish your site** with colophon as usual. It already emits:
   - `h-entry`/`h-card`/`h-feed` microformats2, an RSS/Atom/JSON feed, and `rel="me"` identity
     links. An author's `rel="me"` (all of their `urls:`) is emitted in the `<head>` of **their
     posts and their author feed page** (`/authors/<id>/`). Your IndieWeb identity URL is that
     author page, not the bare domain (the home page lists every author, so it carries no single
     identity).
2. **Add a webmention endpoint pointing at Bridgy Fed** so it can receive interactions for you:
   ```yaml
   federation:
     indieweb:
       webmention:
         receiver: https://fed.brid.gy/webmention   # emitted as <link rel="webmention"> on every page
   ```
   Rebuild and publish the site so the receiver appears in the page head.
3. **Enrol** at <https://fed.brid.gy> and follow its current instructions for your domain (it
   verifies your site, then your handle becomes `@yourdomain@yourdomain`). Bridgy Fed's onboarding
   changes over time, so use its docs as the source of truth: <https://fed.brid.gy/docs>.
4. Search for your handle from a social app. Check that the profile links to your site and that a new post appears after publication.

You can [display replies](webmentions.md) later. To share links through an existing account, use the [social publishing guides](README.md).
