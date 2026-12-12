---
group: sidebar
position: 403
theme:
  hints:
    label: Social publishing guides
    section: Publish and share
---

# Share a post and bring replies back

Start with a published article. Open it in a private browser window and copy its public address. The services below use that address to find your post, so a local preview won’t work.

## Share a link from an account you already use

Follow the [Mastodon](syndicate-mastodon.md) or [Bluesky](syndicate-bluesky.md) guide to connect your account. If you already have a script that posts to another service, [use the command driver](syndicate-command.md).

Before sending anything, check which articles and accounts Colophon has selected.

```sh
colophon syndicate --env production --dry-run
```

On an established blog, check for older posts in the list. Read [how Colophon records deliveries](../syndication.md) before your first run. Keep the delivery record with your project so the next run knows what you’ve already shared.

## Let people follow the blog itself

[Set up Bridgy Fed](bridgy-fed.md) if you want someone to follow your site from a social app. They can find the blog by its domain even if they don’t follow your personal account.

## Show responses on the article

[Set up webmentions](webmentions.md) to display replies and reactions under the post. Try it with one public article first. Follow a response back to its source and check how it appears on the page.
