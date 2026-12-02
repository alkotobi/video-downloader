// Package bridge.js wraps the nativeView bridge (window.__nv) so the rest of
// the UI talks to Go through a single object. When running in a plain browser
// over HTTP (dev preview) __nv is absent; in that case calls resolve through a
// small localStorage-free in-memory fallback so the shell stays inspectable.
// This module is dependency-free.

import { emit, on } from "./bus.js";
import { debug } from "./debug.js";

const nv = globalThis.__nv || null;

// nativeView's injected __nv.send requires a pre-serialized JSON string.
const callTimeoutMs = 15 * 60 * 1000;

// Pending RPC requests keyed by id.
const pending = new Map();
let nextId = 1;

// rpc:response arrives on the bridge under this event name.
if (nv) {
  nv.on("rpc:response", (raw) => {
    const env = safeParse(raw);
    if (!env || env.id == null) {
      debug("rpc", "ignoring malformed response", raw);
      return;
    }
    const key = String(env.id);
    const p = pending.get(key);
    if (!p) {
      debug("rpc", "response with no waiter", key, env);
      return;
    }
    pending.delete(key);
    clearTimeout(p.timer);
    debug("rpc", "response", key, env.ok ? "ok" : env.error || "error", env.result);
    if (env.ok) p.resolve(env.result ?? null);
    else p.reject(new Error(env.error || "unknown error"));
  });

  // The Go bridge fans typed events down a single "event" channel. Reroute it
  // onto the in-app bus so any module can subscribe by event type.
  nv.on("event", (raw) => {
    const env = safeParse(raw);
    if (!env || !env.type) {
      debug("bus", "ignoring malformed event", raw);
      return;
    }
    const props = safeParse(env.properties) ?? {};
    debug("bus", env.type, props);
    emit(env.type, props);
  });
}

// call(method, params) returns a Promise resolving to the handler's result.
function call(method, params) {
  return new Promise((resolve, reject) => {
    const id = nextId++;
    const key = String(id);
    if (!nv) {
      // Dev fallback: no bridge available.
      setTimeout(() => reject(new Error("bridge unavailable (running without nativeView)")), 0);
      return;
    }
    // Guard against handlers that never respond.
    const timer = setTimeout(() => {
      if (pending.has(key)) {
        pending.delete(key);
        reject(new Error(`rpc call ${method} timed out`));
      }
    }, callTimeoutMs);
    pending.set(key, { resolve, reject, timer });
    const payload = JSON.stringify({ id: key, method, params: params || {} });
    debug("rpc", "request", key, method, params || {});
    try {
      nv.send("rpc", payload);
    } catch (err) {
      clearTimeout(timer);
      pending.delete(key);
      reject(err);
    }
  });
}

// onBus(type, cb) subscribes to one typed bridge event. Returns an unsubscribe fn.
function onBus(type, cb) {
  return on(type, cb);
}

// ready notifies Go that the UI is up so it may flush buffered events.
function ready() {
  debug("rpc", "ready");
  if (nv) nv.send("ui.ready", "{}");
}

// bridgeAvailable reports whether a real nativeView bridge is present.
const bridgeAvailable = !!nv;

function safeParse(raw) {
  try {
    return typeof raw === "string" ? JSON.parse(raw) : raw;
  } catch {
    return null;
  }
}

export { call, onBus, ready, bridgeAvailable };
