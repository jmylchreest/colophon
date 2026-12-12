# Show replies on a post

A webmention tells your site that someone has linked to one of your articles. A service such as [webmention.io](https://webmention.io) receives those notifications while your site stays static.

> [!assistant] AI assistant tip
> “Review recent webmentions for recurring spam. Show me a proposed rule and which replies it would hide before changing anything.”
>
> [Use the colophon-moderate-mentions skill](../skills.md#install-the-skills)

## Connect a receiver

1. **Sign in to [webmention.io](https://webmention.io)** via IndieAuth, which needs `rel="me"` on the
   **exact URL you sign in with**, linking *bidirectionally* to a provider it can authenticate
   (GitHub is the easy path). colophon emits an author's `rel="me"` (all of their `urls:`) in the
   `<head>` of **their posts and their author feed page**, so:
   - Use your author page, for example `https://example.com/authors/rowan/`. The home page can list several authors.
   - Make the link **bidirectional**: set your GitHub profile's *website* field to that **same**
     author-page URL (colophon already emits `rel="me"` → your GitHub from your `urls:`).

   webmention.io then gives you:
   - a receiver endpoint: `https://webmention.io/yourdomain/webmention`
   - an **API token** (for reading your mentions back).
2. **Configure it** (token via env, never in config):
   ```yaml
   federation:
     indieweb:
       webmention:
         receiver: https://webmention.io/yourdomain/webmention
         driver: jf2
         token: "{env:WEBMENTION_IO_TOKEN}"
         display:
           mode: asset
   ```
3. Set `WEBMENTION_IO_TOKEN` in your environment. Build and publish the site. Check the page source for `<link rel="webmention">`.
4. **Pull mentions in:**
   ```sh
   colophon webmention fetch        # writes _mentions/<post>.json (the display data)
   colophon webmention publish      # pushes only _mentions/ to your asset host (R2), on its own schedule
   ```
   JS-rendered themes fetch that asset live, so a scheduled `webmention publish` keeps responses
   fresh **without rebuilding the site**. (No-JS/text themes show them as of the last build.)
5. **Send webmentions** when *you* link to others, so you show up in their comments:
   ```sh
   colophon webmention send --env production   # run AFTER publish; the source URLs must be live
   ```
   It scans the built output's outbound links (per page's canonical URL), discovers each target's
   endpoint, and POSTs. A sent-cache (`.colophon/cache/webmention-sent.json`) makes re-runs send only
   new links and re-ping removed ones. `--dry-run` reports without sending.
6. **(Optional) Social replies via Bridgy**. Connect your silo accounts at <https://brid.gy>; it
   backfeeds replies/likes from Mastodon/Bluesky to your webmention.io endpoint, so they appear the
   same way. No extra colophon config.

## Notes

- Self-hosting: webmention.io is open source, or use a JF2-compatible receiver. Point `source:` at
  its API (`driver: jf2`).
- Privacy/spam: drop spam with a committed glob blocklist at `.colophon/webmention-block.yml`
  (by domain/url/author/content/type), applied at `fetch` and shipped to the browser in `live` mode.
  The `colophon-moderate-mentions` skill helps distill spam into small rules. Treat displayed
  third-party content accordingly.
