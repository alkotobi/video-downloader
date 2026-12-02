// api.js — strongly-named wrappers over the generic rpc.call, so UI code never
// builds method strings or payloads by hand.

import { call } from "./bridge.js";

// AppInfo mirrors the Go bridge.AppInfo shape.
export async function appInfo() {
  return call("app.info", {});
}

// openUrl opens a URL in the system browser.
export async function openUrl(url) {
  return call("app.openUrl", { url });
}

// openPath opens a file/folder in the system default app or file manager.
export async function openPath(path) {
  return call("app.openPath", { path });
}

// revealPath selects a file in the system file manager (Finder on macOS).
export function revealPath(path) {
  return call("app.revealPath", { path });
}

// pickFolder opens the native folder chooser. Returns { path }, where an empty
// path means the user cancelled.
export function pickFolder() {
  return call("app.pickFolder", {});
}

// version returns { connected, version } from the running yt-dlp binary.
export async function version() {
  return call("yt.version", {});
}

// update downloads the latest standalone yt-dlp binary (Go does this).
export async function update() {
  return call("yt.update", {});
}

// search runs a YouTube query and returns a { isPlaylist, title, items } Browse.
export function search(query, n) {
  return call("yt.search", { query, n: n || 0 });
}

// list fetches the entries of a channel or playlist URL.
export function list(url) {
  return call("yt.list", { url });
}

// formats returns the selectable formats for a single media URL.
export function formats(url) {
  return call("yt.formats", { url });
}

// download starts a background download. playlist: true forces the whole
// playlist, false forces a single item. Returns { jobId, status, historyId }.
export function download({ url, title, caption, thumb, format, outDir, outTemplate, playlist }) {
  return call("yt.download", {
    url,
    title: title || "",
    caption: caption || "",
    thumb: thumb || "",
    format: format || "",
    outDir: outDir || "",
    outTemplate: outTemplate || "",
    playlist: playlist ?? null,
  });
}

// cancel cancels an in-flight download by job id.
export async function cancel(jobId) {
  return call("yt.cancel", { jobId });
}

// historyList returns persisted download history, newest first.
export function historyList() {
  return call("history.list", {});
}

// historyAdd inserts a history record and returns it with an id.
export function historyAdd(record) {
  return call("history.add", record);
}

// historyUpdate replaces a record's fields by id.
export function historyUpdate(record) {
  return call("history.update", record);
}

// historyDelete removes one history record.
export function historyDelete(id) {
  return call("history.delete", { id });
}

// historyClear removes every history record.
export function historyClear() {
  return call("history.clear", {});
}

// deleteDownloadedFile deletes a recorded file from disk and removes its row.
export function deleteDownloadedFile(id) {
  return call("downloads.deleteFile", { id });
}
