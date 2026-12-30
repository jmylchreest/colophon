# Design: static search

> Colophon builds public search with [Indicis static v3](https://github.com/jmylchreest/indicis/tree/v0.3.2/go/search).
> Earlier Colophon search releases remain available through their existing Go module tags.
> The v3 collection shares document metadata and projections while retaining the static v1 shard and card formats.

Goal: public-site search that is **fully static** (no server, no external service), **low
bandwidth** (never load the whole index into the browser), and **incremental-friendly** (a
content edit rewrites a handful of files, not the index). The CLI builds the same static snapshot in memory and skips the passage files used for browser snippets.

The design borrows its *architecture* from [Pagefind](https://github.com/Pagefind/pagefind)
(MIT — reviewed, not vendored) — build-from-output, a sharded word index, per-page fragments,
two-stage fetch — but uses **our own format** and a **vanilla-JS reader**, so we own every byte
and track no private binary spec.

## Why not just use Pagefind

Pagefind is excellent but is a Rust/WASM toolchain — bundling it breaks colophon's
single-binary principle, and there is **no Go port of its indexer** (even Hugo, a Go SSG, shells
out to the Rust binary). Targeting Pagefind's on-disk format from Go is worse: it's an internal,
versioned, CBOR layout with an index↔WASM version handshake — we'd be the sole maintainer of a
reverse-engineered emitter chasing every release. So: borrow the ideas, own the format.

## Surfaces and engine sharing

Colophon uses the Indicis **static v3 collection** API for the public site.
The Go publisher builds the collection and native readers score the same
published plans as the browser reader. The general ranked store, hybrid vector
search and history indexes are separate Indicis APIs.

| Surface | Index and ranking |
|---|---|
| Public site | The default scoring plan depends on whether the site contains manual sections. The site can enable a trigram index for typos. |
| Manual | Each release has its own index of sections. The site index includes the latest release. |
| Federated widget | Each source ranks independently. The widget takes each source’s first hit in configuration order, then each second hit, and so on. |
| `colophon search` | Each invocation builds an in-memory index with typo matching enabled. A version filter restricts the corpus to one manual release. |
| Persona exemplars | A separate Go scorer uses its own tokenization and BM25 with k1 = 1.5 and b = 0.75. With no topic terms it prefers newer documents. |

[Site search settings](../site-search.md#tune-ranking) override the default plans per site.
Each snapshot uses the simple analyser. By default, whole pages use BM25F to combine
term frequencies across title and body with weights 4 and 1. The engine
uses k1 = 2.4 and b = 0.75. Deploy the matching Indicis 0.3.2 reader with
the snapshot so it recognises the scoring mode.

A site containing manual sections and each versioned manual use reciprocal
rank fusion. One engine favours page titles and the other favours headings.
Their weights for page title, heading, body and full display title are
5:4:1:4 and 3:5:1:4. Both use k1 = 0.4 and b = 0.25. The display title
allows terms from the page and section to match together. Both engines reuse
the same four stored projections. Non-manual titles stay intact.

Indicis 0.3.2 supports streamed v5 collections with fusion. Compact v3
keeps the measured snapshots smaller and supports both ranking plans.
The default 64 KiB per-column threshold keeps small
metadata columns inline. Larger ones use separate objects.

Colophon defines field preferences and expected results in the
[documentation relevance suite](../../benchmarks/indicis/relevance/README.md).
Indicis builds the indexes and scores the queries. Run `just relevance` to
compare v3 BM25, field weights and fusion plans on the corpus.

## Packaging and updates

The CLI and site builder use `github.com/jmylchreest/indicis/go/search` with
`github.com/jmylchreest/indicis/embed/go` at the same module version and cgo
disabled. The builder calls `search.BuildCompact` by default or
`search.BuildPagedCollection` for paged v5, then uses
`assets.FromManifests(engines.All, manifest)` to publish only matching browser
modules. The federated widget keeps Indicis’s standalone bundle so remote
collections can load independently. Indicis loads its bundled native library
from a temporary directory.

Colophon extracts text from rendered HTML, assigns stable IDs and resolves manual versions.
Indicis builds the index and ranks queries. The [v3 specification](https://github.com/jmylchreest/indicis/blob/v0.3.2/docs/static-v3.md)
defines the collection manifest and metadata columns. The browser loads only
the shards it needs and fetches result cards after ranking.

The embed module supplies `reader.js`, the scorer and selected engine modules.
Colophon serves them beside the local manifest. Federation uses the standalone
`search.js` bundle from the same module. The manifest key remains `analyzer`.

For fuzzy results the widget passes each card’s `match` to the title highlighter,
snippet formatter and occurrence counter. Each source can match a different
spelling of the same query. The reader uses those spellings to select passages
and preserves the original text for display. Older readers without `match`
fall back to the query string.

Public site and manual indexes also emit content-addressed files under `passage/`.
Colophon uses the `density` strategy for local and federated results. When a
preview misses a query term, the reader can fetch its passage directory and one
passage covering more distinct terms. The snippet centres on the tightest group
of matches with the greatest coverage. This leaves document ranking unchanged. Older indexes and failed passage
requests fall back to the preview or excerpt. If a normalised body exceeds the
Indicis limit of 1 MiB, only that document falls back to its preview. Other
documents retain their passages. Ranking still uses the full text.

Run the reader and widget tests with `node --test internal/build/assets/search*.test.mjs`
and the Go tests with `go test ./...`. The fixtures under `internal/build/testdata/search-v1`
retain historical publications for compatibility checks. Run `just relevance`
to rerun the corpus comparison and keep its output with the benchmarks.

### Engine API

By default, the site builder passes `[]search.Doc` to `search.BuildCompact` with one
`search.Collection`. A writer with `Put(name string, data []byte) error`
routes files to the selected publisher. Colophon publishes reader assets before
the v3 manifest so a deployment can switch formats without racing the new reader.
The CLI calls `search.QueryCompact` with the same plan and typo matching
enabled. Indicis builds, queries and releases the private snapshot in one
call, avoiding a copy of every encoded object into a Go map.
Use `search.OpenLazyManifest` to query a named deployment on disk.

## The analyzer (the contract)

The v3 `simple` analyser preserves the [simple-1 behaviour](https://github.com/jmylchreest/indicis/blob/v0.3.2/docs/static-format.md#the-analyser-simple-1).

1. Apply Unicode simple lowercase per code point. The browser maps `Σ` to `σ` and `İ` to `i`
   before calling `toLowerCase()` to match Go's `unicode.ToLower`.
2. Split on any run of non-(letter|number) → tokens (Go `unicode.IsLetter/IsNumber` via
   `strings.FieldsFunc` / JS `/[^\p{L}\p{N}]+/u`).
3. **No NFC normalization, no stop-words, no stemming** in v1.

That's it — two implementations of one pure function `Analyse(string) []string`. A shared
golden-vector fixture (`testdata/analyzer.json`: input → expected tokens) is run by **both** the
Go and JS test suites, so drift is caught mechanically.

NFC is deferred deliberately: stdlib Go has no NFC, and adding it would pull in `x/text` —
against the zero-dep goal. The consequence is that *decomposed* Unicode (e.g. `e`+combining
accent) tokenizes differently from *composed* (`é`); content from normal editors is composed, and
the golden fixture stays ASCII to avoid encoding ambiguity. NFC + a matched Go/JS stemmer arrive
together behind an analyzer-id bump (`simple-1` → `…-2`), which a stale reader can detect.

Stemming (e.g. a matched Go+JS Snowball/Porter2 pair) and stop words are **deferred** — added
only as a matched pair, behind a version bump of the analyzer id recorded in the manifest.

## Index format

Emitted as plain static files under a configurable base (default `/_search/`):

```
_search/
  manifest.json                 # the mutable root — small, short-TTL
  index/<range>.<hash>.json.gz  # postings shards — immutable, content-addressed
  fragment/<docid>.<hash>.json  # per-result cards — immutable, content-addressed
```

**`manifest.json`** — routing + scoring constants, loaded once (a few KB):

```json
{
  "v": 1,
  "analyzer": "simple-1",
  "bm25": { "k1": 1.2, "b": 0.75 },
  "docs": 412,
  "avgdl": 680.4,
  "shards": [
    { "lo": "a",  "hi": "cz", "url": "index/a-cz.7c1e9b.json.gz" },
    { "lo": "d",  "hi": "gz", "url": "index/d-gz.2f4a01.json.gz" }
  ],
  "fragments": { "...": "docid → fragment/<docid>.<hash>.json" }
}
```

**A postings shard** — `term → [[docId, termFreq]]` (positions omitted in v1 → no phrase search):

```json
{ "tiger": [[7,1],[88,2]], "tigris": [[7,3]] }
```

DocIds in postings are **small integers** interned from the stable string ID via a table in the
manifest — compact in postings, while the *interning is deterministic from sorted stable IDs*
(see below). Fragments are keyed by the string docId.

**A fragment** — everything needed to render one result, fetched only for shown hits:

```json
{ "url": "/posts/tigris/", "title": "Publishing to Tigris", "excerpt": "…", "meta": {"type":"post"} }
```

## Extensibility: shared substrate + pluggable index types

The format separates a **substrate** (shared by every search mode) from **index types** layered
over it. This is the seam that lets fuzzy and semantic search be added later as *additive
artifacts*, never a reformat.

**Substrate (always present):**
- **Doc identity** — the stable string ID ↔ interned int table (in the manifest).
- **Fragments** — per-doc result cards (`fragment/…`).
- **Manifest** — the mutable root, listing which index types are present and where their shards live.

**Index types** (each optional; each sharded + content-addressed + deterministic the same way):

| Type | Maps | Status | Adds |
|---|---|---|---|
| `lexical` | term → [docId, tf] (BM25) | **v1** | `index/` shards |
| `fuzzy` | trigram → [termId] | opt-in, additive | `trigram/` shards |
| `semantic` | docId/chunk → vector (+ ANN) | future, additive | `vector/` shards |

The manifest gains one optional section per present type; the Go query layer and JS reader
dispatch on what's there. Turning a type on is a build flag plus more emitted files — the
substrate, the postings format, and existing files are untouched. `BuildOptions` gains `Fuzzy
bool` (and later `Semantic …`) accordingly.

### Fuzzy / typo-tolerance (n-gram + Levenshtein)

For each token the reader first looks for exact and prefix matches. Only
when neither exists does it use the optional trigram index to find candidate
terms, filter them by bounded prefix edit distance and score their postings
with BM25. Edit distance controls eligibility. It does not discount the score.

## Sharding — fixed lexical ranges

Shards are bucketed by **fixed, stable lexical term ranges** (`a–cz`, `d–gz`, …), **not**
Pagefind's fixed-*count* chunks. Rationale: fixed-count chunks shift their split points as
vocabulary grows, cascading rewrites across many shards; fixed ranges mean a new term lands in
its existing bucket and only that bucket changes. Cost: uneven shard sizes — handled by a
deterministic rule that **sub-splits only over-large ranges** (e.g. `a` → `aa–am`, `an–az`),
which is itself stable given the same vocabulary.

## Determinism & incrementality

The point: an edit should rewrite **as few files as possible**, so the incremental publisher
(content-hash diff + orphan prune, already built) uploads almost nothing and the CDN caches the
rest forever. Five composing rules:

1. **Content-addressed filenames** — every shard and fragment is named by a hash of its bytes.
   Unchanged content → identical name → publisher sees no change → no upload; and the file can be
   served `Cache-Control: immutable, max-age=1y`. The **manifest is the only mutable file** (it
   maps logical keys → current hashes): a *mutable root over an immutable, content-addressed
   tree* (git's model).
2. **Stable doc IDs, never positional.** Postings key off a stable per-doc ID (colophon: the
   page URL). Adding/removing a post must not renumber the others. Integer interning for
   compactness is assigned by **sorted stable-ID order recorded in the manifest** — deterministic
   and stateless (no committed id-map; honors §8 "regenerable, not committed"). *(Note: a pure
   insert still renumbers ints after it; if that churn proves costly we revisit with a
   prev-manifest-seeded allocator. v1 keeps it stateless.)*
3. **Stable shard boundaries** (fixed lexical ranges, above) — vocabulary growth doesn't reshuffle.
4. **Canonical serialization** — sorted keys, stable number formatting, fixed field order, and
   **gzip with mtime=0 + fixed level**. Without this, "unchanged" content re-hashes every build
   (gzip embeds a timestamp by default). This is what makes the content-addressing actually hold.
5. **Postings/presentation split** — volatile display data (excerpt, title styling, meta) lives
   in **fragments**; postings are just `term → [id, tf]`. A cosmetic edit touches one fragment and
   **zero shards**; a body edit touches that fragment plus only the shards for the terms that
   actually changed.

**Inherent churn (accepted):** the manifest (small, by design); hot-term shards (`the`, `and`)
on most edits (a few files, not the index). **Orphans** (superseded content-addressed files) are
removed by the publisher's existing `delete_orphaned`; the manifest is marked `Protected` so it
is never deleted mid-swap.

Typical "edit one post" outcome: **1 new fragment + 1 changed manifest + a few hot-term shards**,
everything else byte-identical and skipped.

### Multi-deployment sharing & the protection trade-off

Several deployments (sites × environments) can publish to **one** object store. Only the manifest
is per-deployment — its name is a short hash of `(siteID, env)` (`manifest-<hash>.json`; the bare
`manifest.json` is the no-site/no-env default) — so the mutable roots don't collide. The
content-addressed shards/fragments are **shared**: identical content across deployments dedupes to
one object, and each deployment's reader loads its own manifest (told via `data-search-manifest`).

To make that safe, the whole `_search/` prefix is exempt from orphan-deletion: each publisher's
`Protected(name)` returns true for it, and the incremental planner deletes a deployed object only
when it is *both* absent from the current build *and* not protected. So a deployment never prunes
another's shards or manifest — it only writes its own manifest and adds shards.

> **TODO (revisit): garbage collection for `_search/`.** The cost of the protection is that
> superseded shards/fragments (and the pre-hash `manifest.json`) accumulate, never auto-pruned —
> tiny (~200 B each) and deduped, but unbounded over time. A proper fix is a **mark-and-sweep GC**:
> read *every* live `manifest-*.json` in the store, union the shards/fragments they reference, and
> delete the `_search/` objects nothing references. This can't be the per-publish `delete_orphaned`
> (which only sees one deployment's set); it wants to be an explicit pass (e.g. `colophon search gc`
> / `publish --gc`). Related: the protected-prefix list is currently **hardcoded and duplicated**
> across the r2/s3/local `Protected` methods — worth centralizing (and possibly making
> configurable) at the same time.

## Browser query flow

The whole reader is ~a screen of dependency-free JS:

1. Fetch `manifest.json` once (cache in memory).
2. `analyse()` the query (the shared analyzer).
3. For each term, binary-search `shards` for its range, fetch **only that shard** (dedupe + cache).
4. BM25 over the loaded postings:
   `idf = ln(1 + (N − df + 0.5)/(df + 0.5))`,
   `score += idf · tf·(k1+1) / (tf + k1·(1 − b + b·dl/avgdl))`
   (`N`, `avgdl`, per-shard `df`, per-doc `dl` all come from the manifest/shard).
5. Sort, take top-`limit`, fetch **only those** fragments, render.

Memory at any instant = manifest + the shards the query touched + the visible fragments. Never
the whole index.

## Progressive enhancement & theme integration

Search ships **only when enabled** (like the glossary ships only when used) and is a
**progressive enhancement** (consistent with the raw-block contract): the search box degrades to
a plain link to an archive/index page without JS, and enhances to live search when `search.js`
loads. The `search.js` + CSS are theme/engine-emitted assets; the index files are emitted by the
build (and routable like any other output — so the index can even live on an object store while
HTML is on Pages).

## Semantic — a future index type over the same substrate

v1 is **lexical only**, but semantic is designed-in as the `semantic` index type (above), not a
parallel system. It emits per-chunk **embedding vectors** as content-addressed, sharded files
reusing the *same* doc identity and fragments — added alongside lexical, never instead.

The only genuinely new cost is **query-time embedding**: the browser needs a model or a query
endpoint; the *index* slots into the existing file model. Scaling options that fit the sharded
design: small corpora load all vectors (brute-force cosine); larger ones use IVF-style **centroid
prefiltering** (centroids in the manifest → fetch only the nearest clusters' vector shards), or
the §8 pure-Go **HNSW** behind the `Retriever` interface. The CLI semantic path (§8 `vectors.f32`)
is the same vectors consumed in Go. None of this is in v1 — but the substrate makes it additive.

**Embedder-parity contract** (the embedding analog of the analyzer contract): the build-side
embedder (Go) and the query-side embedder (browser) must be the **same model**, or query vectors
won't share the doc vectors' space. The recommended future embedder is therefore **static
embeddings (Model2Vec / `potion-*`)**: a token→vector lookup table that is implementable
identically in Go and JS from one shared weights file (golden-vector tested, like the analyzer),
runs in pure code with **no ONNX/WASM runtime on either side**, and is a few MB rather than ~30MB.
It trades ~10–20% quality vs a MiniLM transformer — acceptable because semantic is used as a
**hybrid recall/rerank assist over lexical BM25**, not a replacement. A full transformers.js
MiniLM stays the higher-quality opt-in fallback.

## Key decisions

| Decision | Choice | Rationale |
|---|---|---|
| Build vs runtime | Build-time static index | Fully static, no server (§8) |
| Format | Our own JSON(.gz) | Own every byte; no Pagefind-format/version coupling |
| Browser runtime | Vanilla JS scorer | No WASM; fine at blog/medium scale; ours to maintain |
| Architecture | Substrate + pluggable index types | Fuzzy/semantic become additive, not a reformat |
| Index shape | Sharded inverted (BM25) | Never load the whole index; low bandwidth |
| Fuzzy | Opt-in trigram index + Levenshtein filter | Typo tolerance without bloating the default index |
| Sharding | Fixed lexical ranges | Stable boundaries → minimal rewrites on edit |
| Filenames | Content-addressed | Incremental publish + immutable CDN caching |
| Doc IDs | Stable (URL-derived) | Edits don't renumber → postings stay stable |
| Serialization | Canonical, gzip mtime=0 | Identical content → identical bytes (determinism) |
| Analyzer | V3 `simple` (simple-1 behaviour) | Trivial Go/JS parity; golden-vector tested |
| Packaging | Matching Indicis Go and embed/go modules | Independent releases and static browser support |
| Engine deps | Hand-rolled, stdlib-only | Adoptable library; Bleve (if any) stays CLI-side |
| Semantic | CLI-side only | Public semantic needs a model at query time (§8) |

## Acceptance criteria

- [ ] `search.Build` emits manifest + shards + fragments to a `Writer`; re-running on unchanged
      input produces **byte-identical** shard/fragment files (determinism).
- [ ] Editing one doc changes only its fragment, the manifest, and the shards for its changed
      terms — all other files byte-identical.
- [ ] A query loads the manifest + only the shards for its terms (verified by fetch count), and
      fetches fragments only for displayed results.
- [x] BM25 ranking from the JS reader matches the Go `Index.Search` ranking on a shared fixture.
- [ ] The shared analyzer golden-vector fixture passes in **both** Go and JS suites.
- [ ] `colophon search --json` returns ranked results from the same engine (replaces the stub).
- [ ] With JS disabled, the search UI degrades to a working archive link.
- [ ] `go get github.com/jmylchreest/indicis/go/search` pulls a lean module (no SSG deps).

## Existing Go consumers

The last standalone release remains available with
`go get github.com/jmylchreest/colophon/search@v0.0.40`.
New integrations should use the
[Indicis v3 static search guide](https://github.com/jmylchreest/indicis/blob/v0.3.2/docs/static-v3.md).
Go callers migrating custom code should use `Analyse`, `Analyser` and
`SimpleAnalyserID`. Colophon’s public site uses the v3 compact collection format.

## Out of scope (future)

Stemming/stop-words (matched Go+JS pair, analyzer-id bump); positions → phrase/proximity;
filters/facets + sorts; sub-splitting heuristics tuning; in-browser semantic; a published npm
package for `search.js`.
