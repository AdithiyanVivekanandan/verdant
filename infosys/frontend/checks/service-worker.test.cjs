const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { runInNewContext } = require("node:vm");

const publicDir = path.resolve(__dirname, "../public");
const origin = "https://verdant.test";
const read = (name) => readFileSync(path.join(publicDir, name));

function harness() {
  const handlers = new Map();
  const entries = new Map();
  const removed = [];
  const opened = [];
  let offline = false;
  const normalize = (request) => new URL(request.url || request, origin).href;
  const fetch = async (request) => {
    if (offline) throw new Error("offline");
    const url = normalize(request);
    const headers = url.includes("/_next/static/") ? {
      "Cache-Control": url.includes("private") ? "private, no-store" : "public, max-age=31536000, immutable",
    } : {};
    return new Response(url, { headers });
  };
  const cache = {
    addAll: async (requests) => {
      for (const request of requests) entries.set(normalize(request), await fetch(request));
    },
    match: async (request) => entries.get(normalize(request))?.clone(),
    put: async (request, response) => entries.set(normalize(request), response),
  };
  runInNewContext(read("sw.js").toString(), {
    self: {
      addEventListener: (name, callback) => handlers.set(name, callback),
      location: { origin }, skipWaiting: async () => {},
      clients: { claim: async () => {}, matchAll: async () => [], openWindow: async (url) => opened.push(url) },
    },
    caches: {
      open: async () => cache,
      keys: async () => ["other-app", "verdant-shell-v4", "verdant-shell-v5"],
      delete: async (name) => removed.push(name),
    },
    Request: class extends Request {
      constructor(input, init) {
        super(typeof input === "string" ? normalize(input) : input, init);
      }
    },
    Response, URL, fetch,
  });
  function dispatch(name, attributes = {}) {
    let result;
    handlers.get(name)({
      ...attributes, waitUntil: (pending) => { result = pending; },
      respondWith: (pending) => { result = pending; },
    });
    return result;
  }
  return { dispatch, entries, removed, opened, disconnect: () => { offline = true; } };
}

test("manifest references locally available install icons at their declared sizes", () => {
  const manifest = JSON.parse(read("manifest.webmanifest"));
  assert.equal(manifest.scope, "/");
  assert.equal(manifest.start_url, "/");
  assert.equal(manifest.display, "standalone");
  assert.ok(manifest.short_name && manifest.theme_color);
  for (const icon of manifest.icons) {
    const png = read(icon.src.slice(1));
    assert.equal(png.subarray(1, 4).toString(), "PNG");
    assert.equal(`${png.readUInt32BE(16)}x${png.readUInt32BE(20)}`, icon.sizes);
  }
});

test("only public immutable assets are cached and offline navigation uses the public fallback", async () => {
  const worker = harness();
  await worker.dispatch("install");
  await worker.dispatch("activate");
  assert.deepEqual(worker.removed, ["verdant-shell-v4"]);
  for (const [url, headers] of [
    ["/api/v1/fields", {}], ["/fields?_rsc=abc", { rsc: "1" }],
    ["/_next/static/chunks/auth.js", { authorization: "Bearer fixture" }],
    ["https://other.test/_next/static/app.js", {}],
  ]) {
    assert.equal(worker.dispatch("fetch", { request: new Request(new URL(url, origin), { headers }) }), undefined);
  }
  const asset = new Request(origin + "/_next/static/chunks/main.js");
  const privateAsset = new Request(origin + "/_next/static/chunks/private.js");
  const page = { method: "GET", headers: new Headers(), mode: "navigate", url: origin + "/fields" };
  await worker.dispatch("fetch", { request: asset });
  await worker.dispatch("fetch", { request: privateAsset });
  await worker.dispatch("fetch", { request: page });
  assert.ok(worker.entries.has(asset.url));
  assert.ok(!worker.entries.has(page.url) && !worker.entries.has(privateAsset.url));
  worker.disconnect();
  assert.ok((await worker.dispatch("fetch", { request: asset })).ok);
  assert.equal(await (await worker.dispatch("fetch", { request: page })).text(), origin + "/offline.html");
});

test("notification click opens an alert on the app origin", async () => {
  const worker = harness();
  await worker.dispatch("notificationclick", {
    notification: { close() {}, data: { url: "https://unrelated.test/", alert_id: "a-1" } },
  });
  assert.deepEqual(worker.opened, [origin + "/alerts?id=a-1"]);
});
