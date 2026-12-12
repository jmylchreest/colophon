---
group: sidebar
position: 200
theme:
  hints:
    label: Write and preview a post
    section: Writing and editing
---

# Write and preview a post

Start with a few lines and a picture. You can use the basil illustration below or try a photograph of your own.

> [!assistant] AI assistant tip
> “Draft a post called ‘First leaves’ from my notes about growing basil. Tag it garden and show me the local preview.”
>
> [Use the colophon-write skill](skills.md#install-the-skills)

From the directory containing `colophon.yaml`, run this command.

```sh
colophon new post "First leaves" --tag garden
```

Open `content/posts/first-leaves.md`. The part between the two lines of three hyphens is called frontmatter. Colophon fills in today’s date and marks the post as a draft. Your date will differ from the example.

<!-- example:first-leaves -->

The `slug` gives the post its address. You can change the title later and keep the same link. The `garden` tag gives readers a way to find your other gardening posts.

## Add a picture

Save the illustration as `first-leaves.webp` in a new `content/posts/assets/` folder. You can also [generate your own illustration](image-generation.md#illustrate-a-post).

Add the following below the frontmatter. If you use your own picture, change the filename and describe what the picture shows.

```markdown
For six days I stared at dirt. This morning there were three green commas
on the kitchen windowsill.

![Three pots of basil on a kitchen windowsill overlooking violet hills at sunrise.](assets/first-leaves.webp)

The first pair of leaves is smooth. The tiny pair growing between them
already smells of basil.
```

Here’s how the post reads.

<!-- generated:post -->

Colophon looks for the picture relative to the Markdown file. If you move the post to another folder, move the picture with it or update the path.

## Read the draft in your browser

The starter project leaves drafts out of production. Add a preview entry to the existing `environments` list in `colophon.yaml`. Keep your production settings, including any publishers you added when you set up automation. A fresh project looks like this after the change.

```yaml
environments:
  - name: production
    publish: [local]
  - name: preview
    include_drafts: true
```

Run `colophon serve` and open the **preview** link printed in the terminal. Choose **First leaves**. Change a sentence and save the file. The browser refreshes so you can read the edit in context.

Open **production** in another tab. The draft should be missing there. When you’re happy with the post, set `draft: false` and check both tabs. Follow the garden tag to see which posts share it.

Stop the server with Ctrl+C. You’re ready to [check the files you’ll publish](build.md).

> [!tip] Writing an About page?
> Run `colophon new page "About the garden"` for a page that belongs in the menu. Colophon leaves out the date so it stays out of the chronological list of posts. See [page types](content.md#page-types).
