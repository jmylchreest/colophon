import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {mkdir, mkdtemp, readFile, rm, writeFile} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {setTimeout as delay} from 'node:timers/promises';
import {pathToFileURL} from 'node:url';
import test from 'node:test';

class Element {
  constructor() { this.listeners = {}; this.children = []; this.attrs = {}; }
  setAttribute(name, value) { this.attrs[name] = value; }
  removeAttribute(name) { delete this.attrs[name]; }
  addEventListener(event, listener) { this.listeners[event] = listener; }
  append(...children) { this.children.push(...children); }
  set textContent(value) { this.text = value; this.children = []; }
  get textContent() { return this.text || ''; }
}

test('the emitted search UI labels hits, retains available matches and distinguishes failures from no results', async (t) => {
  const dir = await mkdtemp(join(tmpdir(), 'colophon-search-ui-'));
  t.after(() => rm(dir, {recursive: true, force: true}));
  const controls = Object.fromEntries(['toggle', 'panel', 'input', 'results', 'empty'].map(key => [`.search-${key}`, new Element()]));
  const root = {dataset: {searchBase: '/blog/_search/', searchManifest: 'manifest-local.json'}, querySelector: selector => controls[selector]};
  const doc = new Element();
  doc.querySelector = () => root;
  doc.createElement = () => new Element();
  doc.createTextNode = text => ({textContent:text});
  globalThis.document = doc;
  globalThis.location = new URL('https://journal.example/blog/');
  const readers = [];
  globalThis.readerFixture = {create: opts => { readers.push(opts); return {}; }, batches: {
    partial: {results:[{excerpt:'partial partial', title:'A handbook', url:'https://docs.example/guide/', source:'Handbook'}], unavailable:['Journal']},
    empty: {results: [], unavailable: []},
    offline: {results: [], unavailable: ['Handbook', 'Journal', 'Manual']},
  }};
  t.after(() => {delete globalThis.document; delete globalThis.location; delete globalThis.readerFixture;});
  await writeFile(join(dir, 'package.json'), '{"type":"module"}');
  await writeFile(join(dir, 'search-reader.js'), `export const createReader = globalThis.readerFixture.create;
    export const createMultiReader = () => ({queryWithStatus: async (q, limit, {signal}) => {
      if (q === 'slow') {
        globalThis.readerFixture.signal = signal;
        return new Promise((_, reject) => signal.addEventListener('abort', () => reject(signal.reason)));
      }
      return globalThis.readerFixture.batches[q];
    }});
    export const countMatches = (text, query) => text.split(' ').filter(word => word === query).length;
    export const highlight = text => [{text}]; export function snippet(text, q, options) {
      globalThis.readerFixture.strategy = options.snippetStrategy;
      return highlight(text);
    }`);
  const source = await readFile(new URL('./search-ui.js', import.meta.url), 'utf8');
  await writeFile(join(dir, 'ui.mjs'), source + '\nattachSearch({name:"Journal",manifest:"manifest-local.json",sources:[{name:"Handbook",url:"https://store.example/handbook.json",site_url:"https://docs.example/"},{name:"Manual",discover:"https://manual.example/"}]});');
  await import(pathToFileURL(join(dir, 'ui.mjs')).href);
  const input = controls['.search-input'], list = controls['.search-results'], status = controls['.search-empty'];
  assert.equal(status.attrs.role, 'status');
  async function query(value, expected) {
    input.value = value; input.listeners.input();
    for (let n=0;n<100 && status.textContent!==expected;n++) await delay(15);
    assert.equal(status.textContent, expected); assert.equal(status.hidden, false);
  }
  input.value = 'slow';
  input.listeners.input();
  for (let n=0;n<100 && !globalThis.readerFixture.signal;n++) await delay(15);
  const signal = globalThis.readerFixture.signal;
  assert.equal(signal.aborted, false);
  await query('partial','Search unavailable for Journal.');
  assert.equal(signal.aborted, true);
  const link = list.children[0].children[0];
  assert.equal(link.href, 'https://docs.example/guide/');
  assert.equal(link.children.find(el=>el.className==='search-hit-source').textContent,'Handbook');
  // Older readers may return just an excerpt and no resolved match object.
  assert.equal(link.children.find(el=>el.className==='search-hit-count')?.textContent, '2 matches');
  assert.equal(globalThis.readerFixture.strategy, 'density');
  assert.deepEqual(readers.map(r => r.snippetStrategy), ['density', 'density', 'density']);
  assert.deepEqual(readers.map(({snippetStrategy, ...rest}) => rest),[{url:'https://journal.example/blog/_search/manifest-local.json',siteURL:'https://journal.example'},{url:'https://store.example/handbook.json',discover:undefined,siteURL:'https://docs.example/'},{url:undefined,discover:'https://manual.example/',siteURL:undefined}]);
  await query('empty','No results.'); assert.equal(list.children.length, 0);
  await query('offline','Search unavailable for Handbook, Journal, Manual.');

  // A release-scoped page uses the same UI script and selects a separate local manifest.
  root.dataset.searchBase = pathToFileURL(dir).href + '/';
  root.dataset.searchManifest = 'release-1.json';
  await writeFile(join(dir, 'search.js'), `export const createReader = opts => ({query: async () => {
    if (opts.snippetStrategy !== 'density' || opts.manifest !== 'release-1.json') throw new Error('wrong release'); return [];
  }});`);
  await import(pathToFileURL(join(dir, 'ui.mjs')).href + '?scoped');
  await query('offline','No results.');
  assert.equal(readers.length, 3);
});

test('inline search keeps one input and only opens results for a query', async t => {
  const input = new Element(), panel = new Element(), doc = new Element();
  const controls = {'.search-panel': panel, '.search-input': input, '.search-results': new Element(), '.search-empty': new Element()};
  panel.hidden = true;
  input.value = '';
  input.focus = () => input.listeners.focus();
  doc.querySelector = () => ({dataset: {}, querySelector: selector => controls[selector]});
  globalThis.document = doc;
  t.after(() => {delete globalThis.document;});
  const source = await readFile(new URL('./search-ui.js', import.meta.url), 'utf8');
  await import('data:text/javascript,' + encodeURIComponent(source + '\nattachSearch(null);'));
  input.focus();
  assert.equal(panel.hidden, true);
  input.value = 'leaves';
  input.listeners.input();
  assert.equal(input.attrs['aria-expanded'], 'true');
  doc.listeners.keydown({key:'Escape', preventDefault() {}});
  assert.equal(panel.hidden, true);
  input.listeners.click();
  assert.equal(panel.hidden, false);
  input.value = '';
  input.listeners.input();
  assert.equal(panel.hidden, true);
});

test('visitor search keeps fuzzy passages, highlights and counts specific to each source', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'colophon-fuzzy-'));
  t.after(() => rm(dir, {recursive: true, force: true}));
  await writeFile(join(dir, 'package.json'), '{"type":"module"}');
  const bin = join(dir, process.platform === 'win32' ? 'colophon.exe' : 'colophon');
  execFileSync('go', ['build', '-o', bin, './cmd/colophon'], {cwd: new URL('../../../', import.meta.url)});

  // Both sites use the same page ID. Only the American index has an exact match.
  async function build(host, spelling, sources = []) {
    const cwd = join(dir, host);
    await mkdir(join(cwd, 'content'), {recursive:true});
    const site = {id:'demo', title:host, base_url:'https://' + host + '/', search:{mode:'lexical', fuzzy:true, sources}};
    await writeFile(join(cwd, 'colophon.yaml'), JSON.stringify({sites:[site]}));
    await writeFile(join(cwd, 'content', 'masks.md'),
      '---\ntitle: ' + spelling + ' techniques\n---\n' + 'Introduction. '.repeat(150) +
      spelling + ' masks preserve detail. ' + spelling + ' masks soften edges.');
    execFileSync(bin, ['build'], {cwd, stdio:'pipe'});
    return join(cwd, 'public');
  }
  const uk = await build('uk.example', 'Greyscale');
  const us = await build('us.example', 'Grayscale', [{name:'UK', discover:'https://uk.example/'}]);
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; delete globalThis.document; delete globalThis.location; });
  globalThis.fetch = async url => {
    const u = new URL(url);
    if (u.protocol === 'file:') return new Response(await readFile(u));
    return new Response(await readFile(join(dir, u.hostname, 'public', u.pathname)));
  };

  async function search(root, federated) {
    const controls = Object.fromEntries(['toggle','panel','input','results','empty'].map(k => ['.search-'+k, new Element()]));
    const doc = new Element();
    const {url} = JSON.parse(await readFile(join(root, 'search-index.json')));
    globalThis.location = new URL(url);
    const dataset = {searchManifest: url.split('/').pop(), searchBase: federated ? '/_search/' : pathToFileURL(join(root, '_search')).href + '/'};
    doc.querySelector = () => ({dataset, querySelector: key => controls[key]});
    doc.createElement = tag => Object.assign(new Element(), {tag});
    doc.createTextNode = text => ({textContent:text});
    globalThis.document = doc;
    await import(pathToFileURL(join(root, 'search-ui.js')).href);
    const input = controls['.search-input'], list = controls['.search-results'];
    input.value = 'grayscale';
    input.listeners.input();
    for (let i=0; i<150 && !list.children.length; i++) await delay(10);
    assert.equal(list.children.length, federated ? 2 : 1, controls['.search-empty'].textContent);
    return list.children.map(li => li.children[0]);
  }

  function check(hit, spelling) {
    const field = name => hit.children.find(el => el.className === 'search-hit-' + name);
    const marks = name => field(name).children.filter(el => el.tag === 'mark').map(el => el.textContent);
    assert.match(field('excerpt').children.map(el => el.textContent).join(''), /masks preserve detail/);
    assert.deepEqual(marks('excerpt'), [spelling, spelling]);
    assert.deepEqual(marks('title'), [spelling]);
    assert.equal(field('count')?.textContent, '2 matches');
  }
  check((await search(uk, false))[0], 'Greyscale');
  const results = await search(us, true);
  const byHost = new Map(results.map(hit => [new URL(hit.href).hostname, hit]));
  check(byHost.get('us.example'), 'Grayscale');
  check(byHost.get('uk.example'), 'Greyscale');
});
