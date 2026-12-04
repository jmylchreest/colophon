---
type: documentation
title: "Fenced code in Press"
description: "Check keyboard access and syntax highlighting on the built page."
docs:
  slug: "build/code"
  since: "0.0.36"
  order: 10
---

Add a language identifier after the opening fence in your Markdown.

````markdown
```sh
colophon build
```
````

## Check the rendered page

Build the bilingual example and open `public/posts/first-build/index.html`. The example renders a focusable `<pre tabindex="0">` with `class="language-sh"` on the code element. You can tab into a long line and scroll it with the keyboard.

In 0.0.36 the generated page includes `vendor/highlight/highlight.min.js`. Press loads it for this language-tagged code block even though the opening `pre` element has keyboard attributes. Switch the page between light and dark mode to inspect the highlighted text. [Build and inspect the sample](../).
