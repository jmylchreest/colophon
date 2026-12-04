---
type: documentation
title: "Check syndication targets"
description: "Preview which destinations receive each language before publishing."
docs:
  order: 20
---

The example has two translations and two local command targets, named `english` and `spanish`. You can inspect all candidates before posting.

```sh
colophon syndicate --env preview --dry-run
```

## Read the plan on 0.0.34

The command reported `would_post=4`. Each of the two post URLs appeared once for each of the two targets. This release sends all eligible translations to all selected targets, including when a later release's `lang` setting appears in the target configuration.

For an installation on 0.0.34, choose the syndication target in each post's frontmatter when a destination should receive only one language.

```yaml
syndicate: [spanish]
```

Put that list on the Spanish translation. Use `syndicate: [english]` on the English post and rerun the dry run to confirm the planned destinations.
