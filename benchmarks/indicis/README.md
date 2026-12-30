# Indicis benchmark history

See the [documentation relevance suite](relevance/README.md) for ranked results on real documentation.

To [benchmark your own project](../../docs/site-search.md#benchmark-your-site), run
`colophon search benchmark --queries queries.tsv --profiles configured,auto,bm25f,rrf`.
Use judgments for that project. The repository suite uses the source documentation corpus.

Run `just bench-indicis` to measure the Go and embed modules pinned in
`go.mod`. The benchmark includes the v1 reference, the v3 CLI and BM25, fields and
fusion plans. Historical release samples remain available below; new runs
test the current API because older releases cannot build v3 collections.

Each successful run adds a UTC timestamped file here. Keep the files with
the dependency change so you can compare releases later. Run both versions
on the same machine with the same checkout and Go toolchain. For example,
compare the initial runs with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat).

```sh
benchstat -col indicis benchmarks/indicis/v0.0.{5,8}-*.txt
```

## Indicis 0.3.2

The [CLI comparison](v0.3.2-cli.txt) uses the same BM25F page plan for
both paths. With the native library loaded, eight 500 ms samples on CPU 4
gave median build-and-query times of 11.79 ms with `QueryCompact` and
14.44 ms with the previous Go map and reader. Median Go allocations fell
from 1,184 to 167 per operation. These numbers exclude native allocations,
content rendering and process startup. The release benchmark runs
`TestSnapshotPlans` before timing to load the library for both cases.

## December 30 comparison

Medians from five rounds on CPU 4 with one Go scheduler thread, cgo disabled,
Go 1.27.5 and 180 ms per case. Each round ran the [incoming checkout](v0.0.11-0.20261222230829-350c07b861e8-20261230-paired.txt),
[0.2.0](v0.2.0-20261230-paired.txt) and [0.3.0](v0.3.0-20261230-paired.txt)
in order. Both release builds use the new plans with matching native libraries.
The incoming CLI uses v1. The original public plan is included as a control.

| Operation | Incoming | 0.2.0 | 0.3.0 |
|---|---:|---:|---:|
| Publish original fields | 13.43 ms | 14.16 ms | 13.34 ms |
| Query original fields | 583 µs | 538 µs | 574 µs |
| Publish tuned sections | | 15.31 ms | 15.61 ms |
| Query tuned sections | | 712 µs | 798 µs |
| Publish tuned pages | | 16.50 ms | 17.23 ms |
| Query tuned pages | | 600 µs | 651 µs |
| CLI build and query | 12.53 ms | 18.90 ms | 21.30 ms |

The new plans trade time for accuracy. Absolute timings varied with host
load, especially across the separate 300 ms runs for the
[incoming checkout](v0.0.11-0.20261222230829-350c07b861e8-20261230.txt),
[0.2.0](v0.2.0-20261230.txt) and [0.3.0](v0.3.0-20261230.txt).
Small release differences are inconclusive.

The [open and query test](v0.3.0-20261230-open.txt) held the published
snapshot fixed. The zero-retention reader took 1.47 ms, compared with
1.97 ms for a 4 MiB budget and 4.69 ms for automatic preloading with the
same budget. The CLI only issues one query per process.

## Cases

- Publishing builds a 100-document static index with Colophon's passage
  options. The writer counts emitted bytes including gzip shards without disk I/O.
- `buildAndQuery` constructs the CLI index, searches for `rollback page0042`
  with the default limit of 20, checks that the most relevant page wins and
  releases the index. This excludes process startup and content rendering.
  Only the third run of each initial release includes this case.
- Warm queries under `reusedReader` request five hits from an already built index. The exact
  query is `release` and the typo is `releaze`. These timings exclude
  startup, indexing and browser rendering.
- `IndicisV3` measures publication bytes and time for BM25, field-weight and
  fusion plans, plus warm lazy-reader queries over the same synthetic 100-doc
  corpus.

Go's allocation counters exclude native allocations. Indicis v0.0.8 uses
a native library, so lower Go allocation counts alone cannot establish
a reduction in total memory use.

## Ranking checks

The recipe requires Node and runs `TestIndicisRanking` before timing. It
rebuilds the six-page, casing and Unicode fixtures with the pinned module,
then checks the v1 reference index and the matching embedded JavaScript reader
against the saved IDs and scores. Both versions matched all 23 queries
within 1e-9. These checks cover prefix expansion, typo fallback, multiple
terms, ties and misses. They measure compatibility with the historical
rankings. They cannot establish which result a reader would prefer.
