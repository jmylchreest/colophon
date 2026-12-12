---
group: sidebar
position: 400
theme:
  hints:
    label: Check the build
    section: Publish and share
---

# Check the build before publishing

A local preview can include drafts and use local links. Build the production version to see exactly which files you’ll upload.

> [!assistant] AI assistant tip
> “Check my site for build problems and open a local preview of the latest post. Tell me about any warnings. Don’t publish anything.”
>
> [Use the colophon-publish skill](skills.md#install-the-skills)

Run these commands from the directory containing `colophon.yaml`. If you renamed the starter project’s production environment, use its new name.

```sh
colophon doctor
colophon build --env production
```

Read any warnings in the terminal. The starter configuration mentions optional services, so you may see unset variables for providers you don’t use. If a photograph is missing, check its path relative to the post, including capital letters in the filename. Rebuild after correcting it.

## Follow one post through the site

For the [First leaves example](writing.md), start at `public/index.html`. Look for the title and follow the link to the article. In the starter site you’ll find the same entry in several places.

| File under `public/` | What to check |
| --- | --- |
| `posts/first-leaves/index.html` | The title, byline and illustration belong to this post. |
| `tags/garden/index.html` | The article appears alongside other posts tagged `garden`. |
| `feed.json` | The entry links to your public domain and includes the article text. |

If you can see the article only in preview, check `draft` and the publication date. If a feed link points to localhost, set the site’s `base_url` to its public address and build again.

## Put the files online

If your host accepts a directory, upload the contents of `public/` so that `index.html` sits at the root. Keep the Markdown files and `colophon.yaml` in your project.

If you use [a publisher](publishing.md), check the destination first. The starter project’s local publisher copies files to `dist/` on your machine. To deploy on each push to GitHub, follow [Automate publishing](automation.md).

After the upload, open the public article in a fresh browser tab. Follow the garden link and open the feed to check that both use the same domain.
