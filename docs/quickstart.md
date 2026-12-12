---
group: sidebar
position: 90
theme:
  hints:
    section: Getting started
    label: Quickstart
    home_action: Start a new blog
---

# Start a new blog

Create a blog, write your first post and publish it on a static host.

> [!assistant] AI assistant tip
> “Once the blog is set up, help me write my first post. Ask me what I want to say, then save a draft for review.”
>
> [Use the colophon-write skill](skills.md#install-the-skills)

## 1. Install Colophon

- [Download the latest release](https://github.com/jmylchreest/colophon/releases/latest) for your system. Extract the archive and put the executable on your `PATH`.
- On Arch Linux, install [colophon-bin from the AUR](https://aur.archlinux.org/packages/colophon-bin) with `yay -S colophon-bin` if you use Yay.

Run `colophon --version` to check the installation.

## 2. Create your blog

```sh
colophon init my-blog
cd my-blog
```

## 3. Configure your site

Open `colophon.yaml` and edit the first entry under `sites`. Use your own title and public URL. Keep the rest of the file as generated.

```yaml
sites:
  - id: main
    title: "Field Notes"
    base_url: "https://blog.example.com"
    theme: little-internet
```

## 4. Set your byline

Open `authors/me.yaml` and change `name` and `bio`. Keep `id: me`. Colophon uses this [author](personas.md) by default.

## 5. Set up a writing assistant (optional)

If you use an AI assistant, run `colophon skills install` to install the [writing skills](skills.md). Describe your writing style in `personas/default.yaml` under `style.guide`.

## 6. Write your first post

```sh
colophon new post "First light"
```

Open `content/posts/first-light.md`. Write your post below the second `---` line. Change `draft: true` to `draft: false` so the post appears on your site.

## 7. Preview locally

```sh
colophon serve
```

Open the URL printed in the terminal and select **First light**. Save an edit to see the page refresh. Press Ctrl+C to stop the preview.

## 8. Build and publish

Edit or remove the sample post and About page, then build your site.

```sh
colophon build
```

Upload the contents of `public/` to your static host. Open your public URL and check that **First light** appears.

**Next step** · [Automate publishing](automation.md) so a push to your repository updates your blog.
