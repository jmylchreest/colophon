# Share a post on Mastodon

Create an application on your instance under **Preferences → Development**. Give it `write:statuses` and add `write:media` if you intend to upload images. Save the access token as `MASTODON_TOKEN` in the environment that runs Colophon. Replace the instance below with your own.

Add the syndication settings to your existing site and production environment in `colophon.yaml`. Keep the other fields in those entries.

```yaml
sites:
  - id: main
    federation:
      syndication:
        - id: mastodon
          driver: mastodon
          instance: https://hachyderm.io
          token: "{env:MASTODON_TOKEN}"   # never a literal
environments:
  - name: production
    syndicate: [mastodon]     # only this env cross-posts; preview/draft never do
```

## Check the list before sending

Publish the original article first. Run the following command and check that the list includes only the articles you intend to share.

```sh
colophon syndicate --env production --dry-run
```

Set `syndicate: false` on any article you want to exclude. Use `syndicate_text` to write a short introduction for the link. Repeat the dry run after editing.

When the list looks right, run `colophon syndicate --env production --allow-publish`. Open the link on Mastodon and follow it back to your article. Commit `.colophon/syndication.json` so the next build knows which posts you’ve already shared.

Mastodon edits a changed post in place and preserves its replies.

See [syndication](../syndication.md) for other account settings or [show replies](webmentions.md) on the original article.
