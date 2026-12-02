// busy.js — guards action buttons so each one runs at most one task at a time
// and shows a visible busy state (spinner + label) until the task settles.
import { debug } from "./debug.js";

const active = new WeakSet();

function isBusy(btn) {
  return !!btn && active.has(btn);
}

function begin(btn, label) {
  active.add(btn);
  const previous = btn.textContent;
  if (label) btn.textContent = label;
  btn.disabled = true;
  btn.classList.add("is-busy");
  return previous;
}

function end(btn, previous) {
  if (!active.has(btn)) return;
  active.delete(btn);
  btn.disabled = false;
  btn.classList.remove("is-busy");
  btn.textContent = previous;
}

async function runBusy(btn, label, task) {
  if (isBusy(btn)) return;
  const previous = begin(btn, label);
  try {
    return await task();
  } finally {
    end(btn, previous);
  }
}

function once(btn, task) {
  if (isBusy(btn)) return;
  const previous = begin(btn, null);
  Promise.resolve()
    .then(task)
    .catch((err) => debug("busy", "task failed", err.message))
    .finally(() => end(btn, previous));
}

export { isBusy, runBusy, once };
