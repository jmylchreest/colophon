---
group: sidebar
position: 302
theme:
  hints:
    label: Site search
    section: Shape your site
---

# Site search

Colophon builds a search index alongside the HTML. Readers search it in their browser, so the site can run on a static host.

## Enable search

Add `search` to the existing site entry in `colophon.yaml`. Keep your other site settings.

```yaml
sites:
  - id: main
    search:
      mode: lexical
      fuzzy: true
```

Lexical search matches words and prefixes. Fuzzy matching also handles typos when no exact or prefix result exists. It increases the index size. For a smaller index, use `search: lexical` alone.

Enabling site search publishes the normalised text of public pages and manual sections. Long documents add files under `_search/passage/` so readers can see a match beyond the opening preview. Deploy the whole `_search/` directory. The browser requests extra passages only for displayed results whose previews miss one or more query terms. Snippets favour closely grouped matches for distinct terms.

## Try it locally

Run `colophon serve` and open your preview. In a Press-based theme with the search control, press **/** and type a distinctive word from a published page. Move through results with the arrow keys, press Enter to open one or Escape to close the list.

To check your content from the terminal, run `colophon search "basil"` with a word from your site. The CLI searches local content independently of the browser control.

## Add search to a custom theme

If you replace the Press header, include `{% include "components/search.html" %}` once in the template. The Press layout loads the search reader when search is enabled. Keep ordinary navigation available for readers without JavaScript.

To keep the field visible, use the following include instead. Readers type directly into the field. Results open underneath it and Escape dismisses the list without clearing the query. Set `search_prompt` to describe what readers can search.

```html
{% include "components/search.html" with inline_search=true search_prompt="Search the manual" %}
```

## Publish the index

Deploy the full build output, including `_search/` and `search-index.json`. If a box appears without results, check that those files are available under the site's public URL.

A versioned manual uses a separate index for each edition. To combine an independently hosted blog and manual, follow [search across two Colophon sites](publishing.md#search-across-two-colophon-sites).
