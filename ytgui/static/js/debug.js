// debug.js — opt-in console logging for the webview. Enable with
// `?debug=1` on the page URL (the Go app does this for --verbose) or by
// setting `globalThis.YTGUI_DEBUG = true` before the modules load.

const search = globalThis.location?.search ?? "";
const enabled =
  globalThis.YTGUI_DEBUG === true || new URLSearchParams(search).get("debug") === "1";

function debug(area, ...args) {
  if (!enabled) return;
  console.log(`[ytgui:${area}]`, ...args);
}

function warn(area, ...args) {
  if (!enabled) return;
  console.warn(`[ytgui:${area}]`, ...args);
}

export { debug, warn, enabled as debugEnabled };
