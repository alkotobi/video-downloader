// api.test.mjs — the named wrappers must forward fields the Go handlers need;
// dropping `title` silently persisted history rows under the raw URL.

import { test } from "node:test";
import assert from "node:assert/strict";

const calls = [];
const handlers = {};

globalThis.__nv = {
  on(event, fn) {
    handlers[event] = fn;
  },
  send(event, json) {
    calls.push({ event, json });
  },
};

const api = await import("../api.js");

function answerAll() {
  for (const c of calls) {
    const env = JSON.parse(c.json);
    handlers["rpc:response"]({ id: env.id, ok: true, result: null });
  }
}

test("download forwards display metadata for history", () => {
  calls.length = 0;
  api.download({
    url: "https://v/1",
    title: "Video One",
    caption: "A caption",
    thumb: "https://i/1.jpg",
    format: "best",
  });
  const sent = JSON.parse(calls[0].json);
  assert.equal(sent.method, "yt.download");
  assert.equal(sent.params.title, "Video One");
  assert.equal(sent.params.caption, "A caption");
  assert.equal(sent.params.thumb, "https://i/1.jpg");
  answerAll();
});

test("downloaded-file actions use the documented RPC names", () => {
  calls.length = 0;
  api.revealPath("/tmp/video.mp4");
  api.deleteDownloadedFile(9);
  assert.equal(JSON.parse(calls[0].json).method, "app.revealPath");
  assert.deepEqual(JSON.parse(calls[0].json).params, { path: "/tmp/video.mp4" });
  assert.equal(JSON.parse(calls[1].json).method, "downloads.deleteFile");
  assert.deepEqual(JSON.parse(calls[1].json).params, { id: 9 });
  answerAll();
});

test("history wrappers use the documented RPC names", () => {
  calls.length = 0;
  api.historyDelete(7);
  api.historyClear();
  assert.equal(JSON.parse(calls[0].json).method, "history.delete");
  assert.deepEqual(JSON.parse(calls[0].json).params, { id: 7 });
  assert.equal(JSON.parse(calls[1].json).method, "history.clear");
  answerAll();
});
