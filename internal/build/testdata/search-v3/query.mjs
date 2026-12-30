import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const dir = process.argv[2];
const { createReader } = await import(pathToFileURL(`${dir}/reader.js`));
const reader = createReader({
  base: 'https://search.example/',
  fetch: async url => {
    const path = new URL(url).pathname.slice(1);
    return new Response(await readFile(`${dir}/${path}`));
  },
});
const hits = await reader.query('deploy', 2);
assert.deepEqual(hits.map(hit => hit.id), ['manual:a', 'manual:b']);
assert.equal(hits[0].title, 'Guide · Deploy');
