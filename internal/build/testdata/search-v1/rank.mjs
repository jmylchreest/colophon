import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';

const [, , index, fixture, limit = '8'] = process.argv;
const {createReader} = await import(pathToFileURL(index + '/reader.mjs'));
let bytes = 0, requests = 0;
const times = [];
const reader = createReader({
  base: index + '/',
  snippetStrategy: 'density',
  fetch: async path => {
    const data = readFileSync(path);
    requests++;
    bytes += data.length;
    return new Response(data);
  },
});
const queries = JSON.parse(readFileSync(fixture + '/expected.json'));
const start = performance.now();
for (const [q, expected] of Object.entries(queries)) {
  const before = performance.now();
  const hits = await reader.query(q, Number(limit));
  times.push(performance.now() - before);
  assert.deepEqual(hits.map(h => h.id), expected.map(h => h.id), q);
  hits.forEach((h, i) => assert.ok(Math.abs(h.score - expected[i].score) < 1e-9, q));
}
times.sort((a,b) => a-b);
const percentile = p => times[Math.ceil(p * times.length) - 1].toFixed(2);
console.log('requests=' + requests, 'p50_ms=' + percentile(0.5), 'p95_ms=' + percentile(0.95), 'reader_ms=' + (performance.now() - start).toFixed(1), 'fetched_bytes=' + bytes);
