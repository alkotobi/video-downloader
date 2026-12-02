// ui.test.mjs — unit tests for the pure DOM-formatting helpers in ui.js. These
// avoid touching the DOM (durationFmt is pure) so they run under node --test.
import { test, describe } from "node:test";
import assert from "node:assert/strict";
import { durationFmt, downloadedCard } from "../ui.js";
import { runBusy } from "../busy.js";

function fakeNode(tag) {
  const classes = new Set();
  return {
    tag,
    children: [],
    textContent: "",
    className: "",
    disabled: false,
    classList: {
      add: (c) => classes.add(c),
      remove: (c) => classes.delete(c),
    },
    attrs: {},
    append(...kids) {
      for (const kid of kids) {
        const node = typeof kid === "string" ? { textContent: kid } : kid;
        this.children.push(node);
        if (typeof node.textContent === "string") this.textContent += node.textContent;
      }
    },
    setAttribute(k, v) { this.attrs[k] = v; },
    remove() {},
  };
}

globalThis.document = {
  createElement: (tag) => fakeNode(tag),
  createTextNode: (text) => ({ textContent: text }),
};

function buttons(node, out = []) {
  if (node.tag === "button") out.push(node);
  for (const kid of node.children || []) buttons(kid, out);
  return out;
}

describe("durationFmt", () => {
  test("minutes and seconds", () => {
    assert.equal(durationFmt(0), "");
    assert.equal(durationFmt(65), "1:05");
    assert.equal(durationFmt(59), "0:59");
  });

  test("hours pad correctly", () => {
    assert.equal(durationFmt(3661), "1:01:01");
    assert.equal(durationFmt(3600), "1:00:00");
  });

  test("negative and zero return empty", () => {
    assert.equal(durationFmt(-10), "");
    assert.equal(durationFmt(null), "");
  });
});


test("downloadedCard open and reveal actually run their callbacks", async () => {
  let opened = "";
  let revealed = "";
  const card = downloadedCard(
    { file: "/tmp/video.mp4", title: "Video", folder: "/tmp" },
    {
      openPath: (path, btn) => runBusy(btn, "Opening…", async () => { opened = path; }),
      revealPath: (path, btn) => runBusy(btn, "Finder…", async () => { revealed = path; }),
      onDeleteFile: () => {},
    },
  );
  const all = buttons(card);
  const open = all.find((b) => b.textContent === "Open");
  const reveal = all.find((b) => b.textContent === "Show in Finder");
  assert.ok(open);
  assert.ok(reveal);
  open.onclick();
  reveal.onclick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(opened, "/tmp/video.mp4");
  assert.equal(revealed, "/tmp/video.mp4");
});
