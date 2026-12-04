---
type: documentation
title: "Fenced code in Press"
description: "Inspect the shell block in the built English post."
docs:
  order: 10
---

Put the language after the opening fence so readers and tools can identify the example.

````markdown
```sh
colophon build
```
````

## Check the rendered page

Build the bilingual example and open `public/posts/first-build/index.html`. The released Press template renders this block inside a focusable `<pre tabindex="0">` with `class="language-sh"` on the code element. You can tab into a long line and scroll it with the keyboard.

In this release the example page omits the syntax highlighter script. The command remains readable as plain code. [Build and inspect the sample](../).
