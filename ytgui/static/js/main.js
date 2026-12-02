// main.js — bootstrap and event wiring. Rendering lives in ui.js, state in
// store.js, the rpc layer in api.js/bridge.js. This is the composition point
// that glues them to the DOM.

import {
  appInfo,
  version,
  update,
  search,
  list,
  formats,
  download,
  cancel,
  pickFolder,
  revealPath,
  deleteDownloadedFile,
  historyList,
  historyDelete,
  historyClear,
} from "./api.js";
import { onBus, ready, bridgeAvailable } from "./bridge.js";
import { isBusy, runBusy } from "./busy.js";
import { debug } from "./debug.js";
import {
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
  activeCount,
  get,
  setFormat,
  setOutDir,
  settings,
} from "./store.js";
import { el, gridFrom, jobView, downloadedCard, formatRow, openUrl, openPath } from "./ui.js";

// --- DOM refs ---
const $ = (id) => document.getElementById(id);
const tabsEl = document.querySelectorAll(".tab");
const viewsEl = document.querySelectorAll(".view");

const els = {
  searchForm: $("search-form"),
  searchBtn: $("search-btn"),
  searchInput: $("search-input"),
  searchResults: $("search-results"),
  searchEmpty: $("search-empty"),
  searchLoading: $("search-loading"),
  searchError: $("search-error"),
  linkForm: $("link-form"),
  linkBtn: $("link-btn"),
  linkInput: $("link-input"),
  linkResults: $("link-results"),
  linkEmpty: $("link-empty"),
  linkLoading: $("link-loading"),
  linkError: $("link-error"),
  jobList: $("job-list"),
  jobEmpty: $("job-empty"),
  historyList: $("history-list"),
  historyEmpty: $("history-empty"),
  downloadedGrid: $("downloaded-grid"),
  downloadedEmpty: $("downloaded-empty"),
  queueCount: $("queue-count"),
  downloadedCount: $("downloaded-count"),
  historyCount: $("history-count"),
  metaVersion: $("meta-version"),
  btnUpdate: $("btn-update"),
  status: $("status"),
  formatSelect: $("setting-format"),
  btnFolder: $("btn-folder"),
  outDir: $("setting-outdir"),
  btnClearHistory: $("btn-clear-history"),
};

const resultsLimit = 30;

// Jobs whose done event arrived before the start RPC resolved. They are already
// in history, so startDownload must not add a phantom queued job.
const finishedJobs = new Set();

// Trace every button press so a dead control is obvious in the console.
document.addEventListener("click", (e) => {
  const btn = e.target instanceof Element ? e.target.closest("button") : null;
  if (!btn) return;
  debug("click", btn.id || btn.getAttribute("title") || btn.textContent?.trim(), {
    tab: btn.dataset?.tab,
    disabled: btn.disabled,
  });
}, true);

// --- tab switching ---
tabsEl.forEach((tab) => (tab.onclick = () => switchTab(tab.dataset.tab)));
function switchTab(name) {
  debug("tab", name);
  tabsEl.forEach((t) => t.classList.toggle("is-active", t.dataset.tab === name));
  viewsEl.forEach((v) => (v.hidden = v.dataset.view !== name));
}

function status(msg) {
  debug("status", msg);
  els.status.textContent = msg;
}
function show(node, visible) {
  node.hidden = !visible;
}
function showError(node, msg) {
  node.textContent = msg;
  show(node, true);
}

// --- render a Browse into a grid, with download + open affordances ---
function renderBrowse(target, browse) {
  const items = browse?.items ?? [];
  const opts = {
    isPlaylist: !!browse?.isPlaylist,
    onDownload: (item, isAll) => openModal(item, isAll),
    onOpen: openUrl,
  };
  gridFrom(target, browse, opts);
  const emptyEl = target.parentElement.querySelector(".empty");
  if (emptyEl) emptyEl.hidden = items.length !== 0;
  return items;
}

// --- search form ---
els.searchForm.onsubmit = (e) => {
  e.preventDefault();
  return runBusy(els.searchBtn, "Searching…", async () => {
    const q = els.searchInput.value.trim();
    if (!q) return;
    els.searchResults.innerHTML = "";
    show(els.searchLoading, true);
    show(els.searchEmpty, false);
    status(`Searching ${q}…`);
    debug("search", "submit", q, resultsLimit);
    try {
      const browse = await search(q, resultsLimit);
      const items = renderBrowse(els.searchResults, browse);
      status(`${items.length} result(s) for “${q}”.`);
    } catch (err) {
      debug("search", "error", err.message);
      showError(els.searchError, err.message);
      status("Search failed.");
    } finally {
      show(els.searchLoading, false);
    }
  });
};

// --- link form ---
els.linkForm.onsubmit = (e) => {
  e.preventDefault();
  return runBusy(els.linkBtn, "Looking up…", async () => {
    const url = els.linkInput.value.trim();
    if (!url) return;
    els.linkResults.innerHTML = "";
    show(els.linkLoading, true);
    show(els.linkEmpty, false);
    status("Looking up link…");
    debug("link", "submit", url);
    try {
      const browse = await list(url);
      const items = renderBrowse(els.linkResults, browse);
      status(`${items.length} item(s) from link.`);
    } catch (err) {
      debug("link", "error", err.message);
      showError(els.linkError, err.message);
      status("Lookup failed.");
    } finally {
      show(els.linkLoading, false);
    }
  });
};

// --- format modal ---
let modal = null;

async function openModal(item, isAll) {
  closeModal();
  const defaultSel = settings().format;
  const title = isAll
    ? "Download whole playlist"
    : item.title || item.id || "Download";
  debug("modal", "open", { title, isAll, url: item.url });

  const backdrop = el("div", { class: "modal-backdrop" });
  const body = el("div", { class: "modal" });
  body.append(el("h3", {}, title));

  const listEl = el("div", { class: "format-list" });
  const errEl = el("p", { class: "error mini" }, "");
  errEl.hidden = true;
  const foot = el("div", { class: "modal-foot" });
  const cancelBtn = el("button", {}, "Cancel");
  const startBtn = el("button", { class: "primary" }, "Start");
  cancelBtn.onclick = () => {
    if (!isBusy(startBtn)) closeModal();
  };
  foot.append(cancelBtn, startBtn);
  body.append(listEl, errEl, foot);
  backdrop.append(body);
  document.body.append(backdrop);
  modal = backdrop;

  // Single-item downloads pick one format; playlist downloads use the top-bar
  // selection for every entry, so no picker is shown.
  let chosen = defaultSel;
  const single = !isAll && item.url && /^https?:/i.test(item.url);
  if (single) {
    startBtn.disabled = true;
    let fs = [];
    try {
      debug("modal", "fetch formats", item.url);
      const res = await formats(item.url);
      fs = res.formats || res || [];
      debug("modal", "formats", fs.length);
    } catch (err) {
      debug("modal", "formats error", err.message);
      listEl.append(el("p", { class: "error mini" }, "Could not fetch formats: " + err.message));
    }
    const rows = (fs.length ? fs : []).map((f) =>
      formatRow(f, f.id === defaultSel, () => {
        chosen = f.id;
        selectRow(listEl, f.id);
        startBtn.disabled = false;
      }),
    );
    if (fs.length === 0) {
      listEl.append(el("p", { class: "mini" }, `Using top-bar format: ${defaultSel}`));
      startBtn.disabled = false;
    }
    rows.forEach((r) => listEl.append(r));
  } else {
    listEl.append(el("p", { class: "mini" }, `Top-bar format: ${defaultSel}`));
  }

  startBtn.onclick = () =>
    runBusy(startBtn, "Starting…", async () => {
      errEl.hidden = true;
      const res = await startDownload({
        url: item.url,
        title: item.title || item.id || "",
        caption: item.description || item.title || "",
        thumb: item.thumbnail || "",
        format: chosen,
        playlist: isAll,
      });
      if (res.ok) {
        closeModal();
        return;
      }
      errEl.textContent = res.error || "Could not start download.";
      errEl.hidden = false;
    });
}

function selectRow(listEl, id) {
  [...listEl.children].forEach((c) => {
    if (c.dataset && c.dataset.fid === id) c.classList.add("selected");
  });
}

function closeModal() {
  if (modal) debug("modal", "close");
  modal?.remove();
  modal = null;
}

// --- start a download ---
async function startDownload({ url, title, caption, thumb, format, playlist }) {
  status("Starting download…");
  const outDir = settings().outDir;
  const rec = { title: title || url, caption: caption || "", thumb: thumb || "", url, folder: outDir, format };
  debug("download", "start", { url, title, format, playlist, outDir });
  try {
    const res = await download({
      url,
      title: rec.title,
      caption: rec.caption,
      thumb: rec.thumb,
      format,
      outDir,
      playlist,
    });
    debug("download", "started", res);
    if (finishedJobs.delete(res.jobId)) {
      debug("download", "already finished before start response", res.jobId);
      return { ok: true };
    }
    addJob({
      id: res.jobId,
      historyId: res.historyId || 0,
      title: rec.title,
      caption: rec.caption,
      thumb: rec.thumb,
      url,
      status: "starting",
      percent: 0,
      eta: "",
      speed: "",
      size: 0,
      file: "",
      error: "",
      folder: outDir,
      format,
    });
    switchTab("queue");
    status("Download started.");
    return { ok: true };
  } catch (err) {
    debug("download", "start error", err.message);
    status("Failed to start download: " + err.message);
    refreshHistory();
    return { ok: false, error: err.message };
  }
}

// refreshHistory re-reads persisted history after an out-of-band change, such
// as a download that failed before the UI could attach a job to it.
async function refreshHistory() {
  try {
    setHistory(await historyList());
  } catch (err) {
    debug("history", "refresh error", err.message);
  }
}

// --- cancel ---
function doCancel(id, btn) {
  const task = async () => {
    debug("download", "cancel", id);
    try {
      const res = await cancel(id);
      debug("download", "cancel result", id, res);
      updateJob(id, { status: "cancelled" });
      status("Download cancelled.");
    } catch (err) {
      debug("download", "cancel error", id, err.message);
      status("Could not cancel: " + err.message);
    }
  };
  if (btn) return runBusy(btn, "Cancelling…", task);
  return task();
}

// --- bridge subscriptions ---
onBus("download.progress", (p) => {
  if (!p || !p.jobId) return;
  updateJob(p.jobId, {
    status: p.status === "done" || p.status === "error" ? p.status : "running",
    percent: p.percent || 0,
    eta: p.eta || "",
    speed: p.speed || "",
    size: p.size || 0,
    filename: p.filename || "",
  });
});

onBus("download.done", (r) => {
  if (!r || !r.jobId) return;
  finishedJobs.add(r.jobId);
  setTimeout(() => finishedJobs.delete(r.jobId), 5 * 60 * 1000);
  const job = get().jobs.get(r.jobId);
  const rec = {
    id: r.historyId || job?.historyId || 0,
    title: r.title || job?.title || r.file || "download",
    caption: r.caption || job?.caption || "",
    thumb: r.thumb || job?.thumb || "",
    url: r.url || job?.url || "",
    folder: r.folder || job?.folder || "",
    format: r.format || job?.format || "",
    status: r.status,
    file: r.file || "",
    error: r.err || "",
  };
  if (rec.id) upsertHistory(rec);
  if (job) {
    updateJob(r.jobId, { status: r.status, file: r.file || "", error: r.err || "" });
    removeJob(r.jobId);
  }
  status(r.status === "done" ? `Saved: ${r.file || "?"}` : `Download ${r.status}.`);
});

// --- header + update ---
els.btnUpdate.onclick = () =>
  runBusy(els.btnUpdate, "Updating…", async () => {
    status("Updating yt-dlp…");
    debug("update", "start");
    try {
      const res = await update();
      debug("update", "done", res);
      status("yt-dlp updated.");
      refreshHead();
    } catch (err) {
      debug("update", "error", err.message);
      status("Update failed: " + err.message);
    }
  });

// --- settings ---
els.formatSelect.onchange = () => {
  debug("settings", "format", els.formatSelect.value);
  setFormat(els.formatSelect.value);
};

els.btnFolder.onclick = () =>
  runBusy(els.btnFolder, "Choosing…", async () => {
    try {
      const res = await pickFolder();
      debug("settings", "pickFolder", res);
      if (!res || !res.path) return;
      setOutDir(res.path);
      status(`Saving to ${res.path}`);
    } catch (err) {
      debug("settings", "pickFolder error", err.message);
      status("Could not choose folder: " + err.message);
    }
  });

function renderSettings() {
  const { outDir } = settings();
  els.outDir.textContent = outDir || "—";
  els.outDir.title = outDir || "";
}

renderSettings();

// --- render loops (driven by store subscription) ---
function renderQueue() {
  const jobs = [...get().jobs.values()];
  els.jobList.innerHTML = "";
  jobs.forEach((job) => els.jobList.append(jobView(job, { onCancel: doCancel, openPath })));
  els.jobEmpty.hidden = jobs.length !== 0;
  els.queueCount.textContent = String(activeCount());
}

function renderHistory() {
  const items = visibleHistory();
  els.historyList.innerHTML = "";
  items.forEach((rec) => els.historyList.append(jobView(rec, {
    onCancel: doCancel,
    onDelete: doDeleteHistory,
    openPath,
  })));
  els.historyEmpty.hidden = items.length !== 0;
  els.historyCount.textContent = String(items.length);
}

function renderDownloaded() {
  const items = downloadedHistory();
  els.downloadedGrid.innerHTML = "";
  items.forEach((rec) => els.downloadedGrid.append(downloadedCard(rec, {
    openPath: doOpenDownloaded,
    revealPath: doRevealDownloaded,
    onDeleteFile: doDeleteDownloadedFile,
  })));
  els.downloadedEmpty.hidden = items.length !== 0;
  els.downloadedCount.textContent = String(items.length);
}

function doOpenDownloaded(path, btn) {
  return runBusy(btn, "Opening…", async () => {
    try {
      await openPath(path);
    } catch (err) {
      debug("downloaded", "open error", err.message);
      status("Could not open file: " + err.message);
    }
  });
}

function doRevealDownloaded(path, btn) {
  return runBusy(btn, "Opening Finder…", async () => {
    try {
      await revealPath(path);
    } catch (err) {
      debug("downloaded", "reveal error", err.message);
      status("Could not show file: " + err.message);
    }
  });
}

function doDeleteDownloadedFile(rec, btn) {
  if (typeof confirm === "function" && !confirm(`Delete "${rec.title || rec.file}"? This cannot be undone.`)) {
    return Promise.resolve();
  }
  return runBusy(btn, "Deleting…", async () => {
    try {
      await deleteDownloadedFile(rec.id);
      removeHistory(rec.id);
      status("File deleted.");
    } catch (err) {
      debug("downloaded", "delete error", err.message);
      status("Could not delete file: " + err.message);
    }
  });
}

function doDeleteHistory(id, btn) {
  return runBusy(btn, "Deleting…", async () => {
    try {
      await historyDelete(id);
      removeHistory(id);
      status("History entry deleted.");
    } catch (err) {
      debug("history", "delete error", err.message);
      status("Could not delete history entry: " + err.message);
    }
  });
}

els.btnClearHistory.onclick = () =>
  runBusy(els.btnClearHistory, "Clearing…", async () => {
    try {
      const res = await historyClear();
      debug("history", "cleared", res);
      clearHistoryState();
      status("History cleared.");
    } catch (err) {
      debug("history", "clear error", err.message);
      status("Could not clear history: " + err.message);
    }
  });

subscribe(() => {
  renderQueue();
  renderHistory();
  renderDownloaded();
  renderSettings();
});

// --- header + boot ---
async function refreshHead() {
  const v = await version().catch((err) => {
    debug("version", "error", err.message);
    return { connected: false };
  });
  debug("version", v);
  els.metaVersion.textContent = v.connected ? v.version || "yt-dlp" : "yt-dlp unavailable";
}

async function boot() {
  debug("boot", { bridgeAvailable });
  ready();
  try {
    const info = await appInfo();
    debug("app.info", info);
    if (info && info.format) els.formatSelect.value = matchFormatOption(info.format, els.formatSelect);
    if (info && info.outDir) setOutDir(info.outDir);
  } catch (err) {
    debug("app.info", "error", err.message);
  }
  await refreshHead();
  try {
    const records = await historyList();
    debug("history", "loaded", records.length);
    setHistory(records);
  } catch (err) {
    debug("history", "load error", err.message);
  }
  if (!bridgeAvailable) status("Dev mode: running without nativeView.");
  renderQueue();
  renderHistory();
  renderDownloaded();
}

function matchFormatOption(sel, select) {
  for (const opt of select.options) {
    if (opt.value === sel) return opt.value;
  }
  return select.options[0] ? select.options[0].value : sel;
}

boot();
