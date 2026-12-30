# Static search relevance

Run `just relevance` to rebuild the comparison with the pinned Go and embed/go
modules. Set `COLOPHON_STORAGE=1` to compare metadata placement with the embedded
reader, or `COLOPHON_GRID=1` to repeat the wider field and BM25 sweep.

## Mixed pages and manual sections

Run `just relevance-mixed` to repeat the [Indicis 0.3.2 comparison](v0.3.2-mixed.tsv).
The current mixed index retains the highest first-hit accuracy and MRR.
Splitting improved recall, but standard RRF reduced nDCG@10 on both query lists.

| Ranking | Relevant first | MRR@10 | nDCG@10 | Recall@5 |
| --- | ---: | ---: | ---: | ---: |
| Current mixed index | 63.58% | 0.7290 | 0.7508 | 0.8269 |
| Split RRF, ascending ID on ties | 41.35% | 0.6643 | 0.7354 | 0.9359 |
| Split RRF, pages first on ties | 42.36% | 0.6733 | 0.7399 | 0.9507 |
| Split RRF, sections first on ties | 49.13% | 0.7028 | 0.7587 | 0.9330 |

Each layout uses the same documents for both approaches. The mixed snapshot
uses the default two field rankings. The split snapshots use BM25F for whole
pages and the default manual RRF for sections. Both approaches use compact
storage, fuzzy matching and passages. The Go and embedded JavaScript readers
agreed on top-ten IDs and scores within 1e-9 for all 120 snapshots. The
first layout also checks all three snapshots against the CLI.

Every document belongs to exactly one list. Its only RRF contribution is
`1 / (60 + rank)`, so the two first results tie, then the two second results
tie, and so on. The benchmark merges the top ten from each list in that
order. Indicis breaks ties by ascending document ID. This improved nDCG
in 12 of 40 layouts. Giving sections priority raised pooled nDCG slightly
but lowered it on the 55-query list and put a relevant answer first in
only 97 of 1,440 cases where the preferred answer was a whole page.

The corpus uses 34 documentation files as a proxy for mixed content. For
each of 20 seeds we sort files by the SHA-256 digest of `seed:slug` and
assign alternate files to whole pages or manual sections. We then reverse
the assignments. Each layout has 17 pages and 81 to 167 sections. Judgments
for a whole page collapse to its URL, preserving the first occurrence.
We repeat the same 72 queries across 40 layouts, giving 2,880 evaluations.
These queries also informed the original tuning. A site's actual query
mix and URL prefixes can change the outcome.

Index files averaged 789,209 bytes for the mixed snapshot and 839,151
bytes for the two split snapshots together, excluding reader modules.
Over 72 queries the embedded reader requested 1.42 MB per layout on
average for mixed search and 2.30 MB across both split readers. These
figures count local fixture reads, including repeated requests. They
do not estimate network latency or browser caching.

## Indicis 0.3.2

Run `COLOPHON_BM25F=1 just relevance` for the [field comparison](v0.3.2-fields.tsv).
The comparison uses the v0.0.55 documentation corpus. We selected by pooled
nDCG@10 over both lists, with 55 and 17 queries respectively. Both lists
informed the choice, so this measures fit to these judgments.

| Corpus and scoring | nDCG@10 |
|---|---:|
| Manual sections, best-field RRF | 0.9422 |
| Manual sections, best standalone BM25F | 0.9306 |
| Whole pages, previous sum | 0.7888 |
| Whole pages, best RRF (BM25F and BM25) | 0.8151 |
| Whole pages, standalone BM25F | 0.8405 |

Of 168 section configurations, the existing dual ranking still won. It
placed a relevant result first for 66 of 72 queries. Of 241 page plans,
BM25F with title weight 4, body weight 1, k1 = 2.4 and b = 0.75 won.
It placed a relevant result first for 49 queries, up from 46. Recall@5
rose from 0.9167 to 0.9514. The page snapshot shrank from 759,350 to
643,121 bytes. Mixed sites continue to use the section plan.

The matrix reports each list separately to four decimal places. The selected
plans also ran through the CLI, published Go reader and embedded JavaScript
reader. All three agreed on top-ten IDs and scores within 1e-9. Candidate
section sizes omit the common manual ID prefix as in the earlier matrix.

## Indicis 0.3.1 release check

On the Colophon v0.0.54 documentation tree, Indicis 0.3.0 and 0.3.1 returned
identical top-ten IDs in order for both query lists on both corpora. Each
release's embedded JavaScript reader matched its Go reader within 1e-9.
The release branch includes three more sections than the initial tuning run.

| Corpus | Relevant first | MRR@10 | nDCG@10 | Recall@5 |
|---|---:|---:|---:|---:|
| 245 sections | 66/72 | 0.9444 | 0.9422 | 0.9653 |
| 34 whole pages | 46/72 | 0.7440 | 0.7888 | 0.9167 |

The 0.3.1 paged-store optimisation targets a different query path. Colophon
continues to use compact static snapshots. Upstream requests cover
[cross-field scoring](https://github.com/jmylchreest/indicis/issues/248),
[single-use CLI queries](https://github.com/jmylchreest/indicis/issues/249)
and [streaming with fusion](https://github.com/jmylchreest/indicis/issues/250).

## Indicis 0.3.0

The [December 30 results](v0.3.0-20261230T020220Z.tsv) include top-ten rankings
for the incoming and selected public plans, candidate scores, corpus hashes,
storage measurements and reader diagnostics. Both plans use the same release
so the comparison isolates scoring. The earlier working tree used a development
version of Indicis and the 4:3:1 fields plan for public search. Its CLI and
archived manuals used plain BM25.

| Corpus and plan | Relevant first | MRR@10 | nDCG@10 | Recall@5 | Snapshot bytes |
|---|---:|---:|---:|---:|---:|
| 242 sections, previous | 60/72 | 0.8854 | 0.8966 | 0.9444 | 808,459 |
| 242 sections, two field rankings | 65/72 | 0.9375 | 0.9371 | 0.9653 | 855,246 |
| 34 pages, previous | 37/72 | 0.6748 | 0.7240 | 0.9236 | 619,631 |
| 34 pages, fields plus BM25 | 46/72 | 0.7433 | 0.7881 | 0.9236 | 733,179 |

We selected by pooled nDCG@10 because the judgments distinguish a preferred
answer from other useful results. For sections, reciprocal rank fusion of two
best-field engines shares all four projections. It scored 0.9334 and 0.9489
on the two query lists. Adding BM25 to a single tuned fields engine with
weighted RRF at 1:0.15 won the first list at 0.9397 but fell to 0.8988 on
the second and used about 359 KB more. Equal weights in weighted RRF give
the same ordering as the plain RRF used in production.

For whole pages, adding the best-field and full-document scores with equal
weights scored 0.8267 and 0.6631. Full documents benefited from stronger
term frequency and length effects. See the [scoring parameters](../../../docs/design/search.md).
Mixed sites use the section plan. The whole-page corpus uses the same source
documents with section targets collapsed to unique page IDs. It is a proxy
for sites without a manual. Mixed-site ranking and real visitor behaviour
were not measured.

### Storage and latency

Keep the default 64 KiB inline threshold. On 55 queries, forcing external
columns saved 11,489 bytes for sections and 1,196 for pages but added five
and four fetches respectively. Raising the limit to 256 KiB changed neither
snapshot. The CLI builds a single-use snapshot without passage files. The
public snapshots retain passages and optional typo matching.

The embedded reader ran against local files with Node, with one reader per
list. On the 55-query list the median section query went from 0.85 to 0.87 ms
and the median page query from 1.83 to 1.69 ms. Section requests increased
from 367 to 411 and page requests from 501 to 523. These single runs omit
network latency. See [repeated native benchmarks](../README.md) for timings.
Index sizes exclude JavaScript and include fuzzy matching and passages.
The candidate matrix strips the common manual ID prefix for historical
comparability. Use the baseline and production log rows for actual sizes.

### Judgments

The [original 55 queries](queries.tsv) and [17 additional queries](check.tsv)
are editorial judgments. Both lists informed selection. Neither provides an
independent estimate of future performance. The suite renders Markdown from
docs, providers and howto, excluding PLAN.md, generated references and
historical releases. It verifies the embedded reader’s top-ten IDs and
scores against Go to within 1e-9.

MRR averages the reciprocal rank of the first listed result in the top ten.
nDCG gives the preferred answer gain 3 and alternatives gain 1, discounts
by rank and divides by ideal gain. Recall averages the fraction of listed
targets in the first five. A missing target receives no credit.

Earlier comparisons cover [v3 development](v3-350c07b-20261222T234610Z.tsv),
[v2 field weights](v0.0.10-v2-fields-2026-12-22.md) and
[v2 fusion](v0.0.10-v2-strategies-2026-12-22.md).
