// busy.test.mjs — action buttons must disable while one task runs so a second
// click (or an Enter submit) is ignored, then restore their original label.

import { test, describe } from "node:test";
import assert from "node:assert/strict";
import { runBusy, once, isBusy } from "../busy.js";

function fakeButton(text = "Go") {
  const classes = new Set();
  return {
    textContent: text,
    disabled: false,
    classList: {
      add(c) {
        classes.add(c);
      },
      remove(c) {
        classes.delete(c);
      },
      contains(c) {
        return classes.has(c);
      },
    },
  };
}

describe("busy buttons", () => {
  test("runBusy shows busy, ignores a second click, then restores", async () => {
    const btn = fakeButton("Look up");
    let release;
    const gate = new Promise((r) => (release = r));
    let runs = 0;

    const first = runBusy(btn, "Looking up…", async () => {
      runs += 1;
      await gate;
      return "done";
    });
    assert.equal(btn.disabled, true);
    assert.equal(btn.textContent, "Looking up…");
    assert.equal(btn.classList.contains("is-busy"), true);
    assert.equal(isBusy(btn), true);

    const second = await runBusy(btn, "Looking up…", async () => {
      runs += 1;
    });
    assert.equal(second, undefined);
    assert.equal(runs, 1);

    release();
    assert.equal(await first, "done");
    assert.equal(btn.disabled, false);
    assert.equal(btn.textContent, "Look up");
    assert.equal(btn.classList.contains("is-busy"), false);
    assert.equal(isBusy(btn), false);
  });

  test("runBusy restores the button when the task throws", async () => {
    const btn = fakeButton("Search");
    await assert.rejects(
      runBusy(btn, "Searching…", async () => {
        throw new Error("boom");
      }),
      /boom/,
    );
    assert.equal(btn.disabled, false);
    assert.equal(btn.textContent, "Search");
  });

  test("once ignores repeated clicks until the first task settles", async () => {
    const btn = fakeButton("Download");
    let release;
    const gate = new Promise((r) => (release = r));
    let runs = 0;

    once(btn, async () => {
      runs += 1;
      await gate;
    });
    once(btn, async () => {
      runs += 1;
    });
    await Promise.resolve();
    assert.equal(runs, 1);
    assert.equal(btn.disabled, true);

    release();
    await gate;
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(btn.disabled, false);
    assert.equal(btn.textContent, "Download");
  });
});
