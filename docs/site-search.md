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

## Tune ranking

Start with `search: lexical`. The default `auto` profile uses BM25F to combine title and body matches on sites with whole pages. Whenever an index contains manual sections, including the main index of a mixed site, Colophon combines two rankings with reciprocal rank fusion (RRF). One ranking favours page titles and the other favours section headings.

The following site setting spells out the defaults. Omit any settings you want Colophon to keep tuning for you. To try a different profile, remove the explicit `pages` and `manual` blocks first because they override the profile.

```yaml
search:
  mode: lexical
  fuzzy: false
  ranking:
    profile: auto
    pages:
      engine: bm25f
      weights: {title: 4, body: 1}
      k1: 2.4
      b: 0.75
    manual:
      k1: 0.4
      b: 0.25
      fusion: rrf
      engines:
        - weights: {title: 5, heading: 4, body: 1, full: 4}
        - weights: {title: 3, heading: 5, body: 1, full: 4}
  storage:
    format: compact
    inline_bytes: 65536
    passages: true
  snippets:
    strategy: density
```

| Profile | How it scores documents |
| --- | --- |
| `auto` | Uses BM25F for pages and RRF for manuals and mixed sites. |
| `bm25` | Scores the full document without field weights. |
| `fields` | Uses the best weighted field score. |
| `bm25f` | Combines term frequencies across weighted fields before scoring. |
| `rrf` | Combines BM25F (title 8, body 1) and BM25 for pages with `k1: 4` and `b: 0.75`, or the two manual rankings above. |

Within either scope, set `engine` to `bm25`, `fields` or `bm25f` for one scorer. For multiple scorers, use `engines` with at least two entries and put any weights inside each entry. Entries default to `fields`. Partial field weights inherit the values above by position. Additional manual engines use the first engine’s defaults. A scope-level `weights` map applies to every inherited engine. Weights must be positive and BM25 accepts none. The manual field `full` contains the display title including the heading. Ordinary pages in a mixed index keep their full title and have an empty heading.

Higher `k1` lets repeated terms contribute more. Use a positive value. The length adjustment `b` ranges from 0 (off) to 1 (full). Both apply to every scorer in the scope.

For example, give the title ranking twice the influence of the heading ranking while retaining the default manual engines.

```yaml
search:
  mode: lexical
  ranking:
    manual:
      fusion: weighted-rrf
      fusion_weights: [2, 1]
```

Equal `rrf` uses ranks alone. Use `weighted-rrf` with one positive weight per engine in order. The `sum` and `max` methods combine weighted scores by addition or maximum and default to equal weights. Fusion operates inside each local index. Federated sources still interleave their results.

## Choose storage and snippets

Both formats publish static files. Compact v3 keeps small metadata columns in the manifest. Set `inline_bytes` to the maximum size per column in bytes (0 selects 65536). Paged v5 uses a temporary working directory during the build. To try it, set `storage: {format: paged}` and omit `inline_bytes`. Colophon still gathers the documents in memory.

Set `passages: false` to omit extra passage data and limit snippets to previews. The widget uses `density` to favour nearby matches, `coverage` to favour distinct matched terms or `first` to show the first match. This choice affects snippets only. Rebuild and deploy the index and reader together after changing settings.

## Benchmark your site

Run the command in the project directory. It uses the first site, skips drafts and gathers the same local content as CLI search. Use `--docs-version` to restrict it to one manual edition. The benchmark builds disposable snapshots without publishing or querying remote sources.

```sh
colophon search benchmark --query "install" --query "preview locally" --json
colophon search benchmark --queries queries.tsv --profiles configured,auto,bm25f,rrf --runs 5
```

The default `configured` uses your entire search configuration. Other profiles replace the ranking block and retain storage and public fuzzy settings. To compare storage, change the storage block between runs. Ordinary `colophon search` uses your ranking with a temporary compact index and always enables typo matching. Use `colophon search query benchmark` or `colophon search query query` to find the literal subcommand names.

Use the top ten IDs in `--json` to identify good answers. Create a tab-separated file with no header and one unique query per line. Put the preferred answer first, followed by other relevant answers. Each target can be an ID or an exact indexed URL path including any fragment. Manual IDs may omit the `manual:` prefix. Replace these examples with targets from your own site.

```text
install colophon	manual:quickstart#1-install-colophon
start a blog	manual:quickstart	manual:quickstart#2-create-your-blog
preview locally
```

Only queries with targets count toward accuracy. MRR@10 rewards an early relevant hit. nDCG@10 gives the preferred answer three times the gain of each alternative and discounts lower ranks. Recall@5 measures the fraction of relevant answers in the first five results. Higher is better for all three. Check the results against fresh queries before adopting a setting.

The benchmark builds and opens each snapshot once. It measures p50 and p95 across all queries and passes (three by default) using the local Go reader. Times exclude content rendering, native library loading and browser network requests. Bytes include the manifest and index files and exclude JavaScript. Use the browser to check snippet quality and download behaviour separately.

## Add search to a custom theme

If you replace the Press header, include `{% include "components/search.html" %}` once in the template. The Press layout loads the search reader when search is enabled. Keep ordinary navigation available for readers without JavaScript.

To keep the field visible, use the following include instead. Readers type directly into the field. Results open underneath it and Escape dismisses the list without clearing the query. Set `search_prompt` to describe what readers can search.

```html
{% include "components/search.html" with inline_search=true search_prompt="Search the manual" %}
```

## Publish the index

Deploy the full build output, including `_search/` and `search-index.json`. If a box appears without results, check that those files are available under the site's public URL.

A versioned manual uses a separate index for each edition. To combine an independently hosted blog and manual, follow [search across two Colophon sites](publishing.md#search-across-two-colophon-sites).
