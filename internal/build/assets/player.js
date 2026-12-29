// Custom audio player for posts with `audio`/`audio_file`. Progressive enhancement: the
// markup ships a native <audio controls>; this upgrades it to a themed play/pause + scrubbable
// waveform. Waveform peaks come from a public <audio>.json sidecar or a localStorage cache.
// When neither supplies peaks, the browser computes and caches them on first play with
// Web Audio decodeAudioData. Until then a live visualiser or a resting shape shows.
// Bars map linearly to time, so clicking/dragging seeks accurately.
(function () {
  var PLAY = 'M7 4v16l13-8z';
  var PAUSE = 'M5 4h5v16H5zM14 4h5v16h-5z';

  var nodes = document.querySelectorAll('[data-audioplayer]');
  for (var i = 0; i < nodes.length; i++) init(nodes[i]);

  function init(fig) {
    var audio = fig.querySelector('audio');
    if (!audio) return;
    audio.removeAttribute('controls');
    var src = fig.getAttribute('data-src') || audio.getAttribute('src') || '';
    var labelPlay = fig.getAttribute('data-label-play') || 'Play';
    var labelPause = fig.getAttribute('data-label-pause') || 'Pause';

    var btn = el('button', 'ap-toggle');
    btn.type = 'button';
    btn.setAttribute('aria-label', labelPlay);
    var icon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    icon.setAttribute('viewBox', '0 0 24 24');
    icon.setAttribute('width', '50%');
    icon.setAttribute('height', '50%');
    icon.setAttribute('aria-hidden', 'true');
    var glyph = document.createElementNS(icon.namespaceURI, 'path');
    glyph.setAttribute('fill', 'currentColor');
    glyph.setAttribute('d', PLAY);
    icon.appendChild(glyph);
    btn.appendChild(icon);
    var canvas = el('canvas', 'ap-wave');
    var time = el('span', 'ap-time');
    time.textContent = '0:00';
    fig.insertBefore(btn, audio);
    fig.insertBefore(canvas, audio);
    fig.insertBefore(time, audio);
    fig.classList.add('ap-ready');

    var colPlayed, colBase;

    var peaks = null, mode = 'idle', analyser = null, freq = null, raf = 0, computed = false;

    // A refreshed reading can keep its URL. Revalidate the small sidecar
    // and use the recording digest when present, even if it has no peaks.
    var peakKey = src, digest = '';
    var waveformReady = fetch(src + '.json', { cache: 'no-cache' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .catch(function () { return null; })
      .then(function (d) {
        if (d && typeof d.sha256 === 'string' && /^[a-f0-9]{64}$/.test(d.sha256)) {
          digest = d.sha256;
          peakKey = 'sha256.' + digest;
        }
        adoptPeaks(d && d.peaks && d.peaks.length ? d.peaks : cachedPeaks(peakKey));
      });

    function adoptPeaks(pk) {
      if (pk && pk.length) { peaks = pk; mode = 'static'; }
      else { mode = sameOrigin(src) ? 'live' : 'idle'; }
      draw();
    }

    btn.addEventListener('click', function () { audio.paused ? audio.play() : audio.pause(); });
    audio.addEventListener('play', function () {
      glyph.setAttribute('d', PAUSE); btn.setAttribute('aria-label', labelPause);
      waveformReady.then(computePeaks); // immediate playback may race the sidecar request
      if (mode === 'live') { resumeCtx(); cancelAnimationFrame(raf); raf = requestAnimationFrame(tick); }
    });
    audio.addEventListener('pause', function () {
      glyph.setAttribute('d', PLAY); btn.setAttribute('aria-label', labelPlay);
      cancelAnimationFrame(raf); draw();
    });
    audio.addEventListener('ended', function () { glyph.setAttribute('d', PLAY); btn.setAttribute('aria-label', labelPlay); });
    audio.addEventListener('timeupdate', function () { updateTime(); if (mode !== 'live') draw(); });

    window.addEventListener('resize', draw);
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', draw);
    new MutationObserver(draw).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });

    // Enable keyboard seeking once there is a duration to announce.
    audio.addEventListener('loadedmetadata', function () {
      if (!isFinite(audio.duration)) return;
      canvas.tabIndex = 0;
      canvas.setAttribute('role', 'slider');
      canvas.setAttribute('aria-label', fig.querySelector('figcaption')?.textContent || labelPlay);
      canvas.setAttribute('aria-valuemin', '0');
      canvas.setAttribute('aria-valuemax', String(audio.duration));
      updateTime(); draw();
    });
    canvas.addEventListener('keydown', function (e) {
      if (!isFinite(audio.duration)) return;
      var t = audio.currentTime;
      switch (e.key) {
        case 'Home': t = 0; break;
        case 'End': t = audio.duration; break;
        case 'ArrowLeft': case 'ArrowDown': t -= 5; break;
        case 'ArrowRight': case 'ArrowUp': t += 5; break;
        default: return;
      }
      e.preventDefault();
      audio.currentTime = Math.max(0, Math.min(audio.duration, t));
      updateTime(); draw();
    });
    var dragging = false;
    canvas.addEventListener('pointerdown', function (e) { dragging = true; canvas.setPointerCapture(e.pointerId); seek(e.clientX); });
    canvas.addEventListener('pointermove', function (e) { if (dragging) seek(e.clientX); });
    canvas.addEventListener('pointerup', function () { dragging = false; });

    function updateTime() {
      time.textContent = fmt(audio.currentTime) + (isFinite(audio.duration) ? ' / ' + fmt(audio.duration) : '');
      if (canvas.hasAttribute('role')) {
        canvas.setAttribute('aria-valuenow', String(audio.currentTime));
        canvas.setAttribute('aria-valuetext', time.textContent);
      }
    }
    function seek(clientX) {
      var r = canvas.getBoundingClientRect();
      var f = Math.max(0, Math.min(1, (clientX - r.left) / r.width));
      if (isFinite(audio.duration)) audio.currentTime = f * audio.duration;
      draw();
    }
    function progress() { return isFinite(audio.duration) && audio.duration ? audio.currentTime / audio.duration : 0; }

    function draw() {
      // Canvas needs resolved colours, including when the theme uses light-dark().
      colPlayed = getComputedStyle(btn).backgroundColor;
      colBase = getComputedStyle(canvas).color;
      if (mode === 'static' && peaks) bars(peaks, progress());
      else if (mode === 'live') live();
      else bars(idle(src), progress());
    }
    function bars(vals, played) {
      var c = ctx(), w = c.w, h = c.h, n = vals.length, bw = w / n;
      c.x.clearRect(0, 0, w, h);
      for (var i = 0; i < n; i++) {
        var bh = Math.max(2, vals[i] * h);
        c.x.fillStyle = (i / n) < played ? colPlayed : colBase;
        c.x.fillRect(i * bw + bw * 0.15, (h - bh) / 2, bw * 0.7, bh);
      }
    }
    function live() {
      if (!setupCtx()) { mode = 'idle'; draw(); return; }
      analyser.getByteFrequencyData(freq);
      var vals = [], n = freq.length;
      for (var i = 0; i < n; i++) vals.push(freq[i] / 255);
      bars(vals, progress());
    }
    function tick() { if (mode === 'live' && !audio.paused) { live(); raf = requestAnimationFrame(tick); } }

    function setupCtx() {
      if (analyser) return true;
      try {
        var AC = window.AudioContext || window.webkitAudioContext;
        if (!AC) return false;
        var c = new AC();
        var s = c.createMediaElementSource(audio);
        analyser = c.createAnalyser(); analyser.fftSize = 128;
        s.connect(analyser); analyser.connect(c.destination);
        freq = new Uint8Array(analyser.frequencyBinCount);
        audio._ac = c;
        return true;
      } catch (e) { return false; }
    }
    function resumeCtx() { if (audio._ac && audio._ac.state === 'suspended') audio._ac.resume(); }

    function ctx() {
      var w = canvas.clientWidth || 320, h = canvas.clientHeight || 44, dpr = window.devicePixelRatio || 1;
      canvas.width = w * dpr; canvas.height = h * dpr;
      var x = canvas.getContext('2d'); x.setTransform(dpr, 0, 0, dpr, 0, 0);
      return { x: x, w: w, h: h };
    }
    // computePeaks fetches the audio after playback starts and decodes it with
    // the browser's native codec to a real 120-bar waveform — no second server render. Runs at most
    // once; result is cached in localStorage so return visits are instant. Cross-origin needs CORS
    // (our object store sends it); on any failure the live/idle visual just stays.
    function computePeaks() {
      if (computed || peaks) return;
      computed = true;
      var AC = window.AudioContext || window.webkitAudioContext;
      if (!AC || !window.fetch) return;
      var cacheable = !digest;
      fetch(src, { cache: digest ? 'no-cache' : 'force-cache' })
        .then(function (r) { return r.status === 200 ? r.arrayBuffer() : null; })
        .then(function (buf) {
          if (!buf) return null;
          // A CDN can serve the old recording after the new sidecar arrives.
          // Hash before decodeAudioData takes ownership of the buffer.
          if (!digest || !window.crypto?.subtle) return decode(new AC(), buf);
          return window.crypto.subtle.digest('SHA-256', buf).then(function (sum) {
            var hex = Array.from(new Uint8Array(sum), function (b) { return b.toString(16).padStart(2, '0'); }).join('');
            if (hex !== digest) return null;
            cacheable = true;
            return decode(new AC(), buf);
          });
        })
        .then(function (audioBuffer) {
          if (!audioBuffer) return;
          var pk = reduce(audioBuffer);
          if (!pk) return;
          peaks = pk; mode = 'static'; cancelAnimationFrame(raf);
          if (cacheable) cachePeaks(peakKey, pk);
          draw();
        })
        .catch(function () {});
    }
    function decode(ac, buf) {
      return new Promise(function (res, rej) {
        var p = ac.decodeAudioData(buf, res, rej); // Safari uses the callback form; modern returns a Promise
        if (p && p.then) p.then(res, rej);
      });
    }
    function reduce(ab) {
      var ch = ab.getChannelData(0), n = 120, per = ch.length / n, out = [], max = 0;
      if (ch.length < n) return null;
      for (var i = 0; i < n; i++) {
        var lo = Math.floor(i * per), hi = Math.floor((i + 1) * per), m = 0;
        for (var j = lo; j < hi; j++) { var v = ch[j] < 0 ? -ch[j] : ch[j]; if (v > m) m = v; }
        out.push(m); if (m > max) max = m;
      }
      if (max === 0) return null;
      for (var k = 0; k < n; k++) out[k] = Math.round(out[k] / max * 1000) / 1000;
      return out;
    }
    function cachePeaks(u, pk) { try { localStorage.setItem('cph.peaks.' + u, JSON.stringify(pk)); } catch (e) {} }
    function cachedPeaks(u) { try { var s = localStorage.getItem('cph.peaks.' + u); return s ? JSON.parse(s) : null; } catch (e) { return null; } }

    function sameOrigin(u) { try { return new URL(u, location.href).origin === location.origin; } catch (e) { return true; } }
    function idle(seed) {
      var h = 2166136261; for (var i = 0; i < seed.length; i++) { h ^= seed.charCodeAt(i); h = (h * 16777619) >>> 0; }
      var out = []; for (var j = 0; j < 64; j++) { h = (h * 1103515245 + 12345) >>> 0; out.push(0.2 + (h % 1000) / 1000 * 0.6); }
      return out;
    }
    function fmt(t) { if (!isFinite(t) || t < 0) t = 0; var m = Math.floor(t / 60), s = Math.floor(t % 60); return m + ':' + (s < 10 ? '0' : '') + s; }
    function el(tag, cls) { var e = document.createElement(tag); e.className = cls; return e; }
  }
})();
