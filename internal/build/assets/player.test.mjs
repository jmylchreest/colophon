import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {readFileSync} from "node:fs";
import test from "node:test";
import vm from "node:vm";

const player = readFileSync(new URL("./player.js", import.meta.url), "utf8");
const src = "https://cdn.example/reading.mp3";

const hash = bytes => createHash("sha256").update(new Uint8Array(bytes)).digest();
const digest = n => hash([n]).toString("hex");

async function play(sidecar, storage, sample = 1, cryptoAvailable = true) {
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
    return {ok: true, status: 200, arrayBuffer: async () => Uint8Array.of(sample).buffer};
  };
  class AudioContext {
    decodeAudioData() { return Promise.resolve({getChannelData: () => new Float32Array(120).fill(1)}); }
  }
  const crypto = cryptoAvailable ? {subtle: {
    async digest(algorithm, bytes) {
      if (algorithm !== "SHA-256") throw Error("unexpected hash");
      return Uint8Array.from(hash(bytes)).buffer;
    },
  }} : {};
  vm.runInNewContext(player, {
    fetch, URL, location: {href: "https://blog.example/post/"},
    localStorage: {getItem: key => storage.get(key), setItem: (key, value) => storage.set(key, value)},
    document: {querySelectorAll: () => [fig], createElement: () => new Element(), createElementNS: () => new Element()},
    window: {crypto, addEventListener() {}, matchMedia: () => new Element(), fetch, AudioContext},
    MutationObserver: class { observe() {} }, getComputedStyle: () => ({}), cancelAnimationFrame() {},
  });
  listeners.play(); // Start before the sidecar is available.
  await new Promise(setImmediate);
  return requests;
}

test("republishing at the same URL invalidates only the old recording's computed waveform", async () => {
  const storage = new Map([["cph.peaks." + src, "[0.5]"]]);
  const first = {sha256: digest(1)};
  const refreshed = {sha256: digest(2)};
  const manifest = [src + ".json", "no-cache"];
  const recording = [src, "no-cache"];
  assert.deepEqual(await play(first, storage), [manifest, recording]);
  assert.deepEqual(await play(first, storage), [manifest]);
  assert.deepEqual(await play(refreshed, storage, 2), [manifest, recording]);
  assert.deepEqual(await play(refreshed, storage, 2), [manifest]);
});

test("precomputed peaks and legacy URL caches avoid an extra audio download", async () => {
  const manifest = [src + ".json", "no-cache"];
  assert.deepEqual(await play({peaks: [1]}, new Map()), [manifest]);
  assert.deepEqual(await play({sha256: "a".repeat(64), peaks: [1]}, new Map()), [manifest]);
  assert.deepEqual(await play(null, new Map([["cph.peaks." + src, "[0.5]"]])), [manifest]);
});

test("a stale audio response cannot populate the refreshed waveform cache", async () => {
  const storage = new Map();
  const sidecar = {sha256: digest(2)};
  const requests = [[src + ".json", "no-cache"], [src, "no-cache"]];
  assert.deepEqual(await play(sidecar, storage, 1), requests);
  assert.equal(storage.size, 0);
  assert.deepEqual(await play(sidecar, storage, 2), requests);
  assert.equal(storage.size, 1);
  assert.deepEqual(await play(sidecar, storage, 2), requests.slice(0, 1));
});

test("without Web Crypto no computed waveform is saved under an unverified digest", async () => {
  const storage = new Map();
  assert.equal((await play({sha256: digest(1)}, storage, 1, false)).length, 2);
  assert.equal(storage.size, 0);
});
