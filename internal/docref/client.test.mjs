import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';

const source = await readFile(new URL('./client.js', import.meta.url), 'utf8');

// Exercise the published script through the same submit event a browser delivers.
function mount(dataset, inputs, fetch) {
  const location = new URL('https://example.org/site/docs/v/1/reference/feed/');
  const button = {disabled: false};
  const status = {};
  const code = {};
  const pre = {querySelector: () => code};
  let listener;
  const form = {
    dataset,
    querySelector: name => ({button, output: status, pre})[name],
    querySelectorAll: () => inputs,
    addEventListener: (event, fn) => { assert.equal(event, 'submit'); listener = fn; },
  };
  const details = {hidden: true, querySelector: () => form};
  const document = {readyState: 'complete', querySelectorAll: () => [details]};
  runInNewContext(source, {window: {location}, document, fetch, TextDecoder, AbortController,
    URL, URLSearchParams, setTimeout, clearTimeout});
  assert.equal(details.hidden, false);
  return {status, code, button, run: () => listener({preventDefault() {}, currentTarget: form})};
}

test('a release-scoped page sends anonymous read requests and displays the decoded body as text', async () => {
  const input = (location, name, value) => ({dataset: {location, name}, value, required: true});
  const page = mount({server: '../../../../../', route: '/items/{name}', method: 'GET'},
    [input('path','name','press & ink'), input('query','lang','en GB')], async (url, options) => {
      assert.equal(url.href, 'https://example.org/site/items/press%20%26%20ink?lang=en+GB');
      assert.equal(options.method, 'GET');
      assert.equal(options.mode, 'same-origin');
      assert.equal(options.credentials, 'omit');
      assert.equal(options.redirect, 'error');
      assert.equal(options.referrerPolicy, 'no-referrer');
      return new Response('<entry>Read me</entry>', {status: 200, statusText: 'OK'});
    });
  await page.run();
  assert.equal(page.status.textContent, 'HTTP 200 OK');
  assert.equal(page.code.textContent, '<entry>Read me</entry>');
  assert.equal(page.button.disabled, false);
});

test('readable HTTP errors and bounded streamed responses', async () => {
  const page = mount({server: '/', route: '/feed.json', method: 'GET'}, [], async () =>
    new Response('x'.repeat(100000), {status:404,statusText:'Not Found'}));
  await page.run();
  assert.equal(page.status.textContent, 'HTTP 404 Not Found (first 64 KiB shown)');
  assert.equal(page.code.textContent.length, 65536);
});

test('unsupported operations never issue a request', async () => {
  for (const [server, method] of [['https://elsewhere.example', 'GET'], ['//elsewhere.example', 'GET'], ['/', 'PATCH']]) {
    let called = false;
    const page = mount({server, method, route:'/feed.json'}, [], async () => { called = true; });
    await page.run();
    assert.equal(called, false);
    assert.match(page.status.textContent, /Request failed/);
  }
});
