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
manifest, shards and fragments. The browser fetches JSON and gzip data from those locations.

```js
import { createReader, createMultiReader } from "/_search/search.js";

const search = createMultiReader([
  { name: "Blog", reader: createReader({ url: "https://blog.example/_search/manifest.json" }) },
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
