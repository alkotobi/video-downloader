// store.js — session state for active downloads and persisted history, plus
// the format-selector mapping. It re-renders by notifying subscribers. History
// is backed by SQLite through the Go bridge; everything else is per-session.

// formatMap translates the dropdown value to a yt-dlp format selector.
const formatMap = {
  "bestvideo+bestaudio/best": "bestvideo+bestaudio/best",
  best: "best",
  "audio-only": "bestaudio",
  "1080": "bestvideo[height<=1080]+bestaudio/best",
};

const state = {
  settings: { format: "bestvideo+bestaudio/best", outDir: "" },
  jobs: new Map(), // jobId -> job record
  history: [], // persisted records, most-recent first
  busy: false, // a search/lookup is in flight
  searchQuery: "",
};

const listeners = new Set();

function notify() {
  for (const cb of listeners) {
    try {
      cb(state);
    } catch (err) {
      console.error("store listener threw:", err);
    }
  }
}

// subscribe(cb) registers a re-render callback. Returns an unsubscribe fn.
function subscribe(cb) {
  listeners.add(cb);
  return () => listeners.delete(cb);
}

// resolveFormat maps a dropdown key to a yt-dlp selector.
function resolveFormat(key) {
  return formatMap[key] ?? key;
}

// addJob inserts a freshly started download and notifies.
function addJob(record) {
  state.jobs.set(record.id, record);
  notify();
}

// updateJob mutates a job record in place and notifies.
function updateJob(id, patch) {
  const j = state.jobs.get(id);
  if (!j) return;
  Object.assign(j, patch);
  notify();
}

// removeJob evicts a job once it has landed in history.
function removeJob(id) {
  state.jobs.delete(id);
  notify();
}

// setHistory replaces the persisted history list (newest first).
function setHistory(records) {
  state.history = Array.isArray(records) ? records : [];
  notify();
}

// upsertHistory inserts a new record or merges an existing one by id.
function upsertHistory(record) {
  if (!record) return;
  const i = state.history.findIndex((r) => r.id === record.id);
  if (i >= 0) state.history[i] = { ...state.history[i], ...record };
  else state.history.unshift(record);
  notify();
}

// removeHistory drops one persisted record.
function removeHistory(id) {
  state.history = state.history.filter((r) => r.id !== id);
  notify();
}

// clearHistoryState drops every persisted record from local state.
function clearHistoryState() {
  state.history = [];
  notify();
}

// visibleHistory hides rows for downloads that are still active; those are
// already shown in the Queue tab.
function visibleHistory() {
  return state.history.filter((r) => r.status !== "starting" && r.status !== "running");
}

// downloadedHistory returns completed records that still record a file path.
function downloadedHistory() {
  return state.history.filter((r) => r.status === "done" && r.file);
}

// jobCount returns the number of active (non-terminal) jobs, for tab badges.
function activeCount() {
  let n = 0;
  for (const j of state.jobs.values()) {
    if (j.status === "starting" || j.status === "running") n++;
  }
  return n;
}

function get() {
  return state;
}

// settings returns the current settings snapshot (format/outDir).
function settings() {
  return state.settings;
}

// setFormat updates the active format dropdown selection as a yt-dlp selector.
function setFormat(key) {
  state.settings.format = key;
  notify();
}

// setOutDir updates the destination folder used by subsequent downloads.
function setOutDir(path) {
  state.settings.outDir = path;
  notify();
}

export {
  subscribe,
  addJob,
  updateJob,
  removeJob,
  setHistory,
  upsertHistory,
  removeHistory,
  clearHistoryState,
  visibleHistory,
  downloadedHistory,
  resolveFormat,
  activeCount,
  get,
  settings,
  setFormat,
  setOutDir,
  formatMap,
};
