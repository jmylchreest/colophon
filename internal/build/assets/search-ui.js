// search-ui.js — press theme search box. It reads the index location from [data-search-base],
// lazy-imports the engine reader (emitted at _search/search.js) on first open, runs a debounced
// query, and supports keyboarding: "/" focuses search from anywhere, Up/Down move through results,
// Enter opens the active (or first) hit, Escape closes. Progressive enhancement: it does nothing
// without JS, and the toggle is .js-gated in CSS.
// The build appends attachSearch(null) or the site's public source configuration.
function attachSearch(federation) {
  const root = document.querySelector('[data-search]');
  if (!root) return;
  const base = root.dataset.searchBase;
  const manifest = root.dataset.searchManifest || 'manifest.json';
  // A release or collection can select its own index without inheriting site-wide peers.
  if (federation && federation.manifest !== manifest) federation = null;
  const toggle = root.querySelector('.search-toggle');
  const panel = root.querySelector('.search-panel');
  const input = root.querySelector('.search-input');
  const list = root.querySelector('.search-results');
  const empty = root.querySelector('.search-empty');

  // The input is a combobox driving the results listbox (so screen readers track the active hit).
  input.setAttribute('role', 'combobox');
  input.setAttribute('aria-autocomplete', 'list');
  input.setAttribute('aria-expanded', 'false');
  list.setAttribute('role', 'listbox');
  if (!list.id) list.id = 'search-results';
  input.setAttribute('aria-controls', list.id);

  empty.setAttribute('role', 'status');
  // Use the same strategy to select a passage and to centre the visible text.
  const snippetStrategy = 'density';
  let reader = null;
  let lib = null; // the reader module and its text-tools loader
  const textTools = new Map();
  let hits = [];
  let active = -1;

  async function ensureReader() {
    if (!reader) {
      // Only the publisher's own code is executable. Remote source URLs are passed to its data reader.
      lib = await import(federation ? new URL('search-reader.js', import.meta.url) : base + 'search.js');
      if (federation) {
        const local = {name: federation.name, reader: lib.createReader({
          snippetStrategy, url: new URL(base + manifest, location.href).href, siteURL: location.origin,
        })};
        const peers = federation.sources.map(src => ({name: src.name, reader: lib.createReader({
          snippetStrategy, url: src.url, discover: src.discover, siteURL: src.site_url || undefined,
        })}));
        reader = lib.createMultiReader([local, ...peers]);
      } else {
        reader = lib.createReader({base, manifest, snippetStrategy});
      }
    }
    return reader;
  }

  function open() {
    panel.hidden = false;
    toggle?.setAttribute('aria-expanded', 'true');
    input.setAttribute('aria-expanded', 'true');
    input.focus();
  }
  function close() {
    panel.hidden = true;
    toggle?.setAttribute('aria-expanded', 'false');
    input.setAttribute('aria-expanded', 'false');
  }
  function isTyping(el) {
    return el && (el.isContentEditable || el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT');
  }

  if (toggle) {
    toggle.addEventListener('click', () => (panel.hidden ? open() : close()));
  } else {
    // Inline themes keep the input visible when results are dismissed.
    const resume = () => { if (panel.hidden && input.value.trim()) open(); };
    input.addEventListener('focus', resume);
    input.addEventListener('click', resume);
    document.addEventListener('focusin', e => { if (!root.contains(e.target)) close(); });
  }

  document.addEventListener('keydown', (e) => {
    // "/" focuses search from anywhere — unless the user is already typing in a field.
    if (e.key === '/' && !isTyping(e.target)) {
      e.preventDefault();
      if (toggle && panel.hidden) open();
      else input.focus();
    } else if (e.key === 'Escape' && !panel.hidden) {
      close();
      e.preventDefault();
      toggle?.focus();
    }
  });
  document.addEventListener('click', (e) => {
    if (!root.contains(e.target) && !panel.hidden) close();
  });

  function setActive(i) {
    if (!hits.length) { active = -1; return; }
    active = (i + hits.length) % hits.length; // wrap around
    hits.forEach((a, n) => {
      a.classList.toggle('is-active', n === active);
      a.setAttribute('aria-selected', String(n === active));
    });
    const el = hits[active];
    el.scrollIntoView({ block: 'nearest' });
    input.setAttribute('aria-activedescendant', el.id);
  }

  input.addEventListener('keydown', (e) => {
    if (panel.hidden) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActive(active + 1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive(active - 1);
    } else if (e.key === 'Enter') {
      const target = active >= 0 ? hits[active] : hits[0];
      if (target) location.href = target.href;
    }
  });

  let timer = 0;
  let seq = 0;
  let pending;
  input.addEventListener('input', () => {
    clearTimeout(timer);
    pending?.abort();
    const mine = ++seq;
    render([], '');
    if (!toggle) {
      if (!input.value.trim()) return close();
      open();
    }
    timer = setTimeout(() => run(mine), 120);
  });

  async function run(mine) {
    const q = input.value.trim();
    if (!q) return;
    if (federation) render([], q, 'Searching…');
    try {
      const r = await ensureReader();
      if (mine !== seq) return;
      // Older browsers can still discard stale results using the sequence number.
      pending = typeof globalThis.AbortSignal?.any === 'function' ? new AbortController() : undefined;
      const options = {signal: pending?.signal};
      const {results, unavailable} = federation
        ? await r.queryWithStatus(q, 8, options)
        : {results: await r.query(q, 8, options), unavailable: []};
      if (mine !== seq) return;
      let status = '';
      if (unavailable.length) {
        status = 'Search unavailable for ' + unavailable.join(', ') + '.';
        if (!results.length && unavailable.length < 1 + federation.sources.length) status = 'No results in available sources. ' + status;
      }
      const tools = await Promise.all(results.map(hit => toolsFor(hit.match ?? q)));
      if (mine !== seq) return;
      render(results, q, status, tools);
    } catch {
      if (mine === seq) render([], q, 'Search is unavailable.');
    } finally {
      if (mine === seq) pending = undefined;
    }
  }

  async function toolsFor(match) {
    if (typeof lib.loadTextTools !== 'function') return lib;
    const analyser = typeof match === 'object' && match?.analyser || 'simple-1';
    if (!textTools.has(analyser)) {
      const pending = lib.loadTextTools({analyser});
      textTools.set(analyser, pending);
      pending.catch(() => textTools.delete(analyser));
    }
    return textTools.get(analyser);
  }

  // appendSegments renders { text, mark } segments from the reader as text + <mark>, building DOM
  // (never innerHTML) so result content can't inject markup.
  function appendSegments(parent, segments) {
    for (const s of segments) {
      if (s.mark) {
        const mk = document.createElement('mark');
        mk.textContent = s.text;
        parent.append(mk);
      } else {
        parent.append(document.createTextNode(s.text));
      }
    }
  }

  function render(results, q, status = '', tools = []) {
    list.textContent = '';
    hits = [];
    active = -1;
    input.removeAttribute('aria-activedescendant');
    const message = status || (q && results.length === 0 ? 'No results.' : '');
    empty.hidden = !message;
    empty.textContent = message;
    results.forEach((r, i) => {
      const text = tools[i] ?? lib;
      const a = document.createElement('a');
      a.href = r.url;
      a.className = 'search-hit';
      a.id = 'search-hit-' + i;
      a.setAttribute('role', 'option');

      // Fuzzy spellings belong to this hit and can differ between sites.
      // Older cached readers only support the original query string.
      const match = r.match ?? q;
      const title = document.createElement('span');
      title.className = 'search-hit-title';
      appendSegments(title, text.highlight(r.title || r.url, match));

      const preview = r.text || r.excerpt || '';
      const ex = document.createElement('span');
      ex.className = 'search-hit-excerpt';
      appendSegments(ex, text.snippet(preview, match, {snippetStrategy}));

      a.append(title, ex);
      if (federation) {
        const source = document.createElement('span');
        source.className = 'search-hit-source';
        source.textContent = r.source;
        a.append(source);
      }

      // Occurrence count, shown only when a result matches more than once.
      const n = text.countMatches(preview, match);
      if (n > 1) {
        const count = document.createElement('span');
        count.className = 'search-hit-count';
        count.textContent = n + ' matches';
        a.append(count);
      }

      a.addEventListener('mouseenter', () => setActive(i)); // hover and keyboard share the highlight
      const li = document.createElement('li');
      li.setAttribute('role', 'presentation');
      li.append(a);
      list.append(li);
      hits.push(a);
    });
  }
}
