---
group: sidebar
position: 203
theme:
  hints:
    label: Assistant skills
    section: Writing and editing
---

# Assistant skills

Colophon gives your assistant instructions for working with your blog. You can write posts in Markdown without installing any skills.

## Install the skills

Run this command from the project folder. Colophon detects supported assistants and installs the bundled skills. Gemini CLI and Antigravity App/CLI use the shared `~/.agents/skills/` directory. The standalone Antigravity IDE uses `~/.gemini/config/skills/`, so Colophon installs there too when Antigravity is detected.

```sh
colophon skills install
```

Run `colophon skills list` to see what ships with your CLI. Open the project in your assistant and ask it to do the task in your own words. You can name a skill if you want to be specific.

The **AI assistant tip** boxes in this manual give you prompts to try. Copy one and change the details to suit your blog.

<!-- generated:skills -->

Try [drafting a post](writing.md), [revising a draft](content.md), [preparing a link preview](seo.md), [reviewing replies](howto/webmentions.md) or [checking a build](build.md).

## Try a draft

Edit `style.guide` in `personas/default.yaml` to describe how you write. Then ask your assistant to try a short draft.

> Use colophon-write to draft a post about my first train journey. Use the default persona and the author me. Leave it as a draft for review.

Read the Markdown before publishing. Your [author](personas.md) supplies the public byline. The persona guides the writing.
