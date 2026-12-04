const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const SRC = path.join(__dirname, "..", "src");

/** Loads bridge.js in a sandbox with a fake chrome and window; returns what it posted and the storage listener. */
function loadBridge(stored) {
  const posted = [];
  let changed = null;
  const chrome = {
    runtime: {
      id: "ext",
      getManifest: () => ({ version: "9.9.9" }),
      sendMessage: () => Promise.resolve(null),
      onMessage: { addListener() {} },
    },
    storage: {
      local: { get: async () => Object.assign({}, stored) },
      onChanged: { addListener: (fn) => { changed = fn; } },
    },
  };
  const window = { location: { origin: "http://localhost:8080" }, postMessage: (m) => posted.push(m), addEventListener() {} };
  const ctx = vm.createContext({ chrome, window, console, globalThis: null });
  ctx.globalThis = ctx;
  for (const f of ["protocol.js", "providers.js", "bridge.js"]) {
    vm.runInContext(fs.readFileSync(path.join(SRC, f), "utf8"), ctx, { filename: f });
  }
  return { posted, stored, fire: (changes) => changed(changes, "local") };
}

const tick = () => new Promise((r) => setTimeout(r, 0));
const pongs = (posted) => posted.filter((m) => m.type === "pong");

test("the pong reports auto_apply off when nothing is stored", async () => {
  const b = loadBridge({});
  await tick();
  assert.equal(pongs(b.posted)[0].auto_apply, false);
});

test("the pong reports auto_apply on when the Creator turned it on", async () => {
  const b = loadBridge({ autoApply: true });
  await tick();
  assert.equal(pongs(b.posted)[0].auto_apply, true);
});

test("changing auto apply sends a new pong; other keys do not", async () => {
  const b = loadBridge({});
  await tick();
  b.stored.autoApply = true;
  b.fire({ backgroundTab: { newValue: true } });
  await tick();
  assert.equal(pongs(b.posted).length, 1);
  b.fire({ autoApply: { newValue: true } });
  await tick();
  assert.equal(pongs(b.posted).length, 2);
  assert.equal(pongs(b.posted)[1].auto_apply, true);
});
