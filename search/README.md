# colophon/search

A standalone, **dependency-free** static search engine: build a sharded, content-addressed BM25
index from a set of documents, query it server-side in Go, or query it in the browser with a tiny
reader that loads only the shards a query touches — no server, no service, no WASM.

It powers [colophon](../README.md)'s on-site search, but knows nothing about colophon: it indexes
any `{ID, URL, Title, Body}` documents, so it's reusable on its own.

- **The contract is specified language-neutrally in [SPEC.md](SPEC.md)** — implement a conformant
  reader or builder in any language from that document alone, and check it against the committed
  test vectors (`testdata/`).
- The design rationale is in [../docs/design/search.md](../docs/design/search.md).

## Go usage

```go
import "github.com/jmylchreest/colophon/search"

docs := []search.Doc{
    {ID: "/a/", URL: "/a/", Title: "Go", Body: "the go programming language"},
    {ID: "/b/", URL: "/b/", Title: "Rust", Body: "a systems programming language"},
}

// Query in memory.
ix, _ := search.NewIndex(docs, search.BuildOptions{})
for _, r := range ix.Search("programming", 10) {
    fmt.Println(r.URL, r.Score)
}

// Or emit a static index for the browser, then re-open it server-side.
man, _ := search.Build(docs, search.DirWriter("public/_search"), search.BuildOptions{})
reopened, _ := search.Open(os.DirFS("public/_search"))
_ = man
_ = reopened
```

`Writer` is a one-method sink (`Put(name string, data []byte) error`) so the index can stream to
a directory (`DirWriter`) or straight through a deploy target.

## Browser usage

`search.js` is the dependency-free ES-module reader. Point it at the emitted directory:

```js
import { createReader } from "/_search/search.js";
const reader = createReader({ base: "/_search/" });
const results = await reader.query("programming", 8); // [{ id, url, title, excerpt, meta, score }]
```

It loads `manifest.json` once, fetches only the shards the query needs (gunzipping them in-browser
via `DecompressionStream`), scores BM25, and fetches only the fragments it shows.

### Search multiple sites

Import the reader module from the site hosting the search form. Each source supplies its own
manifest, shards and fragments. Pass `discover` with a site's public directory URL to resolve its `search-index.json` automatically, or pass `url` to pin a manifest. To use the stock search box, see [Search across two Colophon sites](../docs/publishing.md#search-across-two-colophon-sites).

```js
import { createReader, createMultiReader } from "/_search/search.js";

const search = createMultiReader([
  { name: "Blog", reader: createReader({ discover: "https://blog.example/" }) },
  { name: "Manual", reader: createReader({
    url: "https://cdn.example/manual-index/manifest-prod.json",
    siteURL: "https://docs.example/product/",
  }) },
]);
const { results, unavailable } = await search.queryWithStatus("programming", 8);
```

`results` has up to eight hits across both sites. Each hit includes its `source` name and its
absolute public `url`. `unavailable` lists the sources that failed for this query. The next
query retries them. Use `search.query(text, limit)` when you only need the hits. With either
method the default limit is ten, and a nonpositive limit returns all matches. Site names must
be unique. To combine corpora with different BM25 statistics, the reader interleaves their
first-ranked hits in configuration order, followed by their second-ranked hits, and so on.
A document ID belongs to its source, so different sites can both publish `/install/`.

### Can a source use semantic search?

Yes. The built-in `createReader` searches a static BM25 index. The browser’s
`createMultiReader` accepts any reader with a `query(text, limit)` method that returns
ranked results (or a promise for them). For example, you can supply your own semantic
reader alongside the blog reader. Have it return hits with public page URLs and titles
in display order. The merger adds the source name and interleaves by position, so BM25
scores and vector similarities can stay on their own scales. To combine both rankings **within one site**, supply a semantic reader and wrap it with the site's lexical reader:

```js
import { createHybridReader, createReader } from "/_search/search.js";

const lexical = createReader({ discover: "https://docs.example/manual/" });
const hybrid = createHybridReader({ lexical, semantic: mySemanticReader });
const hits = await hybrid.query("put draft posts online", 8);
```

Both readers should return the same document ID for the same page or section. Hybrid search uses reciprocal rank fusion with a constant of 60 and requests at least 50 candidates per reader for bounded queries. A result receives one contribution per reader. Equal scores retain lexical order first. Use the hybrid reader as a source in `createMultiReader` for cross-site results. A failed child query rejects the hybrid query and federation reports that site as unavailable. Colophon currently ships a lexical index. Applications supply their own semantic reader and embeddings.

### Remote index URLs

In URL mode, `url` is the absolute manifest URL. Data files resolve within its directory.
Relative result links resolve against `siteURL` as a directory, and root-relative result
links resolve against its origin. The default public site is the manifest's origin. If an
index lives on a CDN, supply the public site's URL explicitly. Only HTTP(S) links on that
public origin are returned. The index host must permit CORS reads of its manifest, shards
and fragments by the site hosting the search form. Requests omit credentials and referrers
and reject redirects. Each decoded data file may contain up to 32 MiB of JSON. A URL reader
allows five seconds per query by default. Set `timeoutMs` to change that deadline, or pass
`fetch` to supply a transport. The `base` form above keeps the index's original result URLs.

## Parity

The Go builder and the JS reader must agree. `analyze()` is specified once (SPEC §6) and tested on
both sides with the same `testdata/analyzer.json` golden vectors; `search.test.mjs` additionally
replays a Go-emitted fixture and asserts identical ranking and scores. Run:

```sh
go test ./...                 # Go engine + regenerates the fixture
node --test search.test.mjs   # analyzer + ranking parity against the fixture
```

## Status

Lexical (BM25) with **prefix** matching and opt-in **fuzzy** typo tolerance (trigram + bounded
Levenshtein, `BuildOptions.Fuzzy` — SPEC §10). Semantic (embedding vectors) is still a reserved
additive index type over the same substrate (SPEC §11).
