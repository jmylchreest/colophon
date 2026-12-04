// The static reference is complete before this script runs. Reveal only the controls
// whose anonymous request can be represented by the documented operation.
(() => {
  'use strict';
  const responseLimit = 64 * 1024;

  function requestURL(form) {
    const {server, route, method} = form.dataset;
    if (!['GET', 'HEAD'].includes(method) || !route.startsWith('/') ||
        /[\\?#%\s]/u.test(route) || route.includes('//') ||
        /[\\:?#%{}\s]/u.test(server) || server.startsWith('//')) {
      throw new Error('Unsupported API address.');
    }
    const base = new URL(server.endsWith('/') ? server : `${server}/`, window.location.href);
    let path = route.slice(1);
    const query = new URLSearchParams();
    for (const field of form.querySelectorAll('input[data-name]')) {
      const value = field.value;
      if (!value && !field.required) continue;
      if (!value || value.length > 2048) throw new Error('Enter a parameter value of up to 2048 characters.');
      if (field.dataset.location === 'path') {
        if (value === '.' || value === '..' || /[/%\\]/u.test(value)) {
          throw new Error('A path parameter must be a single path segment.');
        }
        path = path.replaceAll(`{${field.dataset.name}}`, () => encodeURIComponent(value));
      } else if (field.dataset.location === 'query') {
        query.append(field.dataset.name, value);
      } else {
        throw new Error('Unsupported parameter location.');
      }
    }
    if (/[{}]/u.test(path) || path.split('/').some(s => s === '.' || s === '..')) {
      throw new Error('Invalid API path.');
    }
    // Assign pathname so a colon or two leading slashes can never select a new scheme or host.
    base.pathname += path;
    base.search = query.toString();
    if (base.origin !== window.location.origin || !['https:', 'http:'].includes(base.protocol) ||
        base.username || base.password || base.href.length > 8192) {
      throw new Error('The request must use a local URL of up to 8192 characters.');
    }
    return base;
  }

  async function responseText(response) {
    if (!response.body) return {text: '', truncated: false};
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let size = 0;
    let text = '';
    try {
      while (true) {
        const {done, value} = await reader.read();
        if (done) return {text: text + decoder.decode(), truncated: false};
        const remaining = responseLimit - size;
        text += decoder.decode(value.subarray(0, remaining), {stream: true});
        if (value.byteLength > remaining) {
          await reader.cancel();
          return {text: text + decoder.decode(), truncated: true};
        }
        size += value.byteLength;
      }
    } finally {
      reader.releaseLock();
    }
  }

  async function submit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const button = form.querySelector('button');
    if (button.disabled) return;
    const status = form.querySelector('output');
    const pre = form.querySelector('pre');
    const code = pre.querySelector('code');
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 10000);
    pre.hidden = true;
    code.textContent = '';
    button.disabled = true;
    status.dataset.state = 'pending';
    status.textContent = 'Sending request…';
    try {
      const url = requestURL(form);
      const response = await fetch(url, {
        method: form.dataset.method, credentials: 'omit', redirect: 'error',
        mode: 'same-origin', referrerPolicy: 'no-referrer', cache: 'no-store', signal: controller.signal,
      });
      const {text, truncated} = await responseText(response);
      status.dataset.state = response.ok ? 'ok' : 'error';
      status.textContent = `HTTP ${response.status} ${response.statusText}${truncated ? ' (first 64 KiB shown)' : ''}`;
      code.textContent = text;
      pre.hidden = !text;
    } catch (error) {
      status.dataset.state = 'error';
      status.textContent = error.name === 'AbortError' ? 'Request timed out.' : `Request failed. ${error.message}`;
    } finally {
      clearTimeout(timer);
      button.disabled = false;
    }
  }

  function enable() {
    for (const details of document.querySelectorAll('[data-docref-try]')) {
      const form = details.querySelector('form[data-docref-form]');
      if (!form) continue;
      const target = details.querySelector('[data-docref-target]');
      function showTarget() {
        // Missing or invalid parameter values leave the documented route visible.
        // Display and submit use the same URL builder, including the site's hosting prefix.
        try { target.textContent = requestURL(form).href; }
        catch { target.textContent = form.dataset.route; }
      }
      if (target) {
        showTarget();
        form.addEventListener('input', showTarget);
      }
      form.addEventListener('submit', submit);
      details.hidden = false;
    }
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', enable, {once: true});
  else enable();
})();
