// store.test.mjs — destination-folder setting updates the download payload and
// notifies renderers.

import { test } from "node:test";
import assert from "node:assert/strict";
import {
  settings,
  setOutDir,
  subscribe,
  setHistory,
  upsertHistory,
  removeHistory,
  clearHistoryState,
  visibleHistory,
  downloadedHistory,
} from "../store.js";

test("setOutDir updates settings and notifies subscribers", () => {
  const previous = settings().outDir;
  let calls = 0;
  const off = subscribe(() => {
    calls += 1;
  });

  setOutDir("/tmp/media");
  assert.equal(settings().outDir, "/tmp/media");
  assert.equal(calls, 1);

  off();
  setOutDir("/tmp/other");
  assert.equal(calls, 1);

  setOutDir(previous);
});


test("history keeps newest first and hides active rows", () => {
  setHistory([
    { id: 2, title: "Two", status: "done" },
    { id: 1, title: "One", status: "running" },
  ]);
  assert.deepEqual(visibleHistory().map((r) => r.id), [2]);

  upsertHistory({ id: 2, status: "error", error: "boom" });
  assert.equal(visibleHistory()[0].status, "error");
  assert.equal(visibleHistory()[0].title, "Two");

  upsertHistory({ id: 3, title: "Three", status: "done" });
  assert.deepEqual(visibleHistory().map((r) => r.id), [3, 2]);

  removeHistory(2);
  assert.deepEqual(visibleHistory().map((r) => r.id), [3]);

  clearHistoryState();
  assert.deepEqual(visibleHistory(), []);
});


test("downloadedHistory keeps completed rows with a file", () => {
  setHistory([
    { id: 4, status: "done", file: "/media/four.mp4" },
    { id: 3, status: "done", file: "" },
    { id: 2, status: "running", file: "/media/two.mp4" },
    { id: 1, status: "error", file: "/media/one.mp4" },
  ]);
  assert.deepEqual(downloadedHistory().map((r) => r.id), [4]);
  clearHistoryState();
});
