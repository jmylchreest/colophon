// Check the shipped reader against the previous publisher's v1 files.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
// Test the standalone ES module distributed by Indicis.
const dir = execFileSync('go', ['list', '-f', '{{.Dir}}', 'github.com/jmylchreest/indicis/embed/go'], {
  cwd: new URL('.', import.meta.url), encoding: 'utf8',
}).trim();
const source = readFileSync(dir + '/search.js', 'base64');
const { analyse, createReader, createMultiReader, highlight, snippet, countMatches } =
  await import('data:text/javascript;base64,' + source);

const fixtures = fileURLToPath(new URL('../testdata/search-v1/', import.meta.url));
const json = path => JSON.parse(readFileSync(path));

test('Indicis keeps the published simple-1 tokens and preview offsets', () => {
  for (const row of json(fixtures + 'analyzer.json')) {
    assert.deepEqual(analyse(row.in), row.out);
  }
  const text = '🌍 İstanbul ice ΟΣ ος';
  for (const split of [highlight, snippet]) {
    const parts = split(text, 'istanbul οσ');
    assert.deepEqual(parts.filter(p => p.mark).map(p => p.text), ['İstanbul', 'ΟΣ']);
    assert.equal(parts.map(p => p.text).join(''), text);
  }
  assert.ok(snippet('intro needle.' + 'x'.repeat(120), 'needle').some(s => s.mark && s.text === 'needle'));
  assert.equal(countMatches(text, 'istanbul οσ'), 2);
});

test('density shows a later cluster of distinct terms instead of an isolated hit', () => {
  const text = 'image introduction ' + 'background '.repeat(40) + 'image of a fisherman';
  const parts = snippet(text, 'image fisherman', {snippetStrategy: 'density'});
  assert.deepEqual(parts.filter(p => p.mark).map(p => p.text), ['image', 'fisherman']);
});

for (const name of ['fixture', 'casing', 'unicode']) {
  test('Indicis reads Colophon v1 results from ' + name, async () => {
    const base = fixtures + name + '/';
    const reader = createReader({base, fetch: async path => new Response(readFileSync(path))});
    for (const [q, expected] of Object.entries(json(base + 'expected.json'))) {
      const rows = await reader.query(q, 0);
      assert.deepEqual(rows.map(r => r.id), expected.map(r => r.id), q);
      rows.forEach((row, i) => assert.ok(Math.abs(row.score - expected[i].score) < 1e-9, q));
    }
  });
}

test('a named remote manifest keeps site-relative links and isolates unavailable peers', async () => {
  const origin = 'https://objects.example/indices/';
  const reader = createReader({
    url: origin + 'manual-dev.json', siteURL: 'https://docs.example/',
    fetch: async (url, init) => {
      assert.equal(init.credentials, 'omit');
      assert.ok(url.startsWith(origin));
      const path = url.slice(origin.length);
      return new Response(readFileSync(fixtures + 'fixture/' + (path === 'manual-dev.json' ? 'manifest.json' : path)));
    },
  });
  const multi = createMultiReader([
    {name: 'Manual', reader},
    {name: 'Other', reader: {query: async () => { throw new Error('offline'); }}},
  ]);
  const {results, unavailable} = await multi.queryWithStatus('go', 1);
  assert.deepEqual(unavailable, ['Other']);
  assert.equal(results[0].url, 'https://docs.example/go/');
});

test('federation interleaves source ranks regardless of local BM25 scores', async () => {
  const source = (name, scores) => ({
    name,
    reader: {query: async () => scores.map((score, i) => ({id: String(i), score}))},
  });
  const reader = createMultiReader([source('Manual', [2, 1]), source('Blog', [100, 90])]);
  const {results} = await reader.queryWithStatus('go', 3);
  assert.deepEqual(results.map(r => [r.source, r.id]), [
    ['Manual', '0'], ['Blog', '0'], ['Manual', '1'],
  ]);
});
