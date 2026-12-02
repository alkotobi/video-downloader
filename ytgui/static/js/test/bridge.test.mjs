// bridge.test.mjs — regression tests for the nativeView transport. The real
// __nv.send requires a pre-serialized JSON string, and typed events must reach
// onBus(type, cb); both bugs made every button look dead.

import { test, describe } from "node:test";
import assert from "node:assert/strict";

const calls = [];
let handlers = {};

globalThis.__nv = {
  on(event, fn) {
    handlers[event] = fn;
  },
  send(event, json) {
    calls.push({ event, json });
  },
};

function reset() {
  calls.length = 0;
  handlers = {};
}


let modSeq = 0;
function freshBridge() {
  modSeq += 1;
  return import(`../bridge.js?case=${modSeq}`);
}

describe("bridge transport", () => {
  test("call sends a JSON string and resolves on response", async () => {
    reset();
    const { call } = await freshBridge();
    const p = call("app.info", { x: 1 });
    assert.equal(calls.length, 1);
    assert.equal(calls[0].event, "rpc");
    assert.equal(typeof calls[0].json, "string");
    const sent = JSON.parse(calls[0].json);
    assert.equal(sent.method, "app.info");
    assert.deepEqual(sent.params, { x: 1 });
    assert.equal(typeof sent.id, "string");

    handlers["rpc:response"]({ id: sent.id, ok: true, result: { hello: "world" } });
    assert.deepEqual(await p, { hello: "world" });
  });

  test("call rejects on an error response", async () => {
    reset();
    const { call } = await freshBridge();
    const p = call("yt.search", {});
    const sent = JSON.parse(calls[0].json);
    handlers["rpc:response"]({ id: sent.id, ok: false, error: "boom" });
    await assert.rejects(p, /boom/);
  });

  test("onBus subscribes by event type, not the wire channel", async () => {
    reset();
    const { onBus } = await freshBridge();
    const seen = [];
    onBus("download.progress", (p) => seen.push(p));
    onBus("download.done", () => seen.push({ done: true }));

    handlers.event({ type: "download.progress", properties: JSON.stringify({ jobId: "1" }) });
    handlers.event({ type: "download.done", properties: JSON.stringify({ jobId: "1" }) });

    assert.deepEqual(seen, [{ jobId: "1" }, { done: true }]);
  });

  test("ready sends a JSON string", async () => {
    reset();
    const { ready } = await freshBridge();
    ready();
    assert.equal(calls[0].event, "ui.ready");
    assert.equal(calls[0].json, "{}");
  });

});
