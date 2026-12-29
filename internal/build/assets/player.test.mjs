import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import test from "node:test";
import vm from "node:vm";

const player = readFileSync(new URL("./player.js", import.meta.url), "utf8");
const src = "https://cdn.example/reading.mp3";

async function play(sidecar, storage) {
  const requests = [];
  const listeners = {};
  class Element {
    classList = {add() {}};
    appendChild() {}
    insertBefore() {}
    setAttribute() {}
    removeAttribute() {}
    addEventListener(event, fn) { listeners[event] = fn; }
    getContext() { return {setTransform() {}, clearRect() {}, fillRect() {}}; }
  }
  const fig = new Element();
  fig.getAttribute = name => name === "data-src" ? src : null;
  fig.querySelector = () => new Element();
  const fetch = async (url, {cache}) => {
    requests.push([url, cache]);
    if (url === src + ".json") {
      if (!sidecar) throw Error("no sidecar");
      return {ok: true, json: async () => sidecar};
    }
    return {ok: true, arrayBuffer: async () => new ArrayBuffer(1)};
  };
  class AudioContext {
    decodeAudioData() { return Promise.resolve({getChannelData: () => new Float32Array(120).fill(1)}); }
  }
  vm.runInNewContext(player, {
    fetch, URL, location: {href: "https://blog.example/post/"},
    localStorage: {getItem: key => storage.get(key), setItem: (key, value) => storage.set(key, value)},
    document: {querySelectorAll: () => [fig], createElement: () => new Element(), createElementNS: () => new Element()},
    window: {addEventListener() {}, matchMedia: () => new Element(), fetch, AudioContext},
    MutationObserver: class { observe() {} }, getComputedStyle: () => ({}), cancelAnimationFrame() {},
  });
  listeners.play(); // Start before the sidecar is available.
  await new Promise(setImmediate);
  return requests;
}

test("republishing at the same URL invalidates only the old recording's computed waveform", async () => {
  const storage = new Map([["cph.peaks." + src, "[0.5]"]]);
  const first = {sha256: "1".repeat(64)};
  const refreshed = {sha256: "2".repeat(64)};
  const manifest = [src + ".json", "no-cache"];
  const recording = [src, "no-cache"];
  assert.deepEqual(await play(first, storage), [manifest, recording]);
  assert.deepEqual(await play(first, storage), [manifest]);
  assert.deepEqual(await play(refreshed, storage), [manifest, recording]);
  assert.deepEqual(await play(refreshed, storage), [manifest]);
});

test("precomputed peaks and legacy URL caches avoid an extra audio download", async () => {
  const manifest = [src + ".json", "no-cache"];
  assert.deepEqual(await play({peaks: [1]}, new Map()), [manifest]);
  assert.deepEqual(await play({sha256: "a".repeat(64), peaks: [1]}, new Map()), [manifest]);
  assert.deepEqual(await play(null, new Map([["cph.peaks." + src, "[0.5]"]])), [manifest]);
});
