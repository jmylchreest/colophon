---
type: documentation
title: "Preview links between sites"
description: "Follow ordinary public links across local projects and override destinations with linked_sites."
docs:
  order: 30
---

## Try two local servers

Suppose your website links to a manual in another repository. Give each site
its own public `base_url` and a `preview` environment. In this example the
manual's site ID is `docs` and its public URL is `https://docs.example.org`.

1. Add `[Install](https://docs.example.org/start/#install)` to a website page.
2. In the website project, run `colophon serve --addr 127.0.0.1:8474`.
3. In the manual project, run `colophon serve --addr 127.0.0.1:8479`.
4. Open the website's preview and follow Install. It should open
   `http://127.0.0.1:8479/docs/preview/start/#install`.
5. Stop the manual server and refresh the website. Install should point back
   to the public manual.

Run both servers as the same user and open them locally. Discovery matches
the public base URL and current environment. If another project claims the
same destination, stop the duplicate or choose an explicit address.

## Set an override

In the linking project's `colophon.yaml`, add this optional top-level list.

```yaml
linked_sites:
  - origin: https://docs.example.org
    serve: "http://127.0.0.1:9000/docs/{environment}/"
    environments:
      preview: https://preview.docs.example.org/
```

Use a public origin without a path. The `serve` address overrides discovery
even when offline. Remove that line to resume discovery. The placeholder
expands to the current environment name.

Only `build` and `publish` use the `environments` map. Here, a preview build
links to the hosted preview. Production links stay public. Local addresses
from discovery never enter a published build.
