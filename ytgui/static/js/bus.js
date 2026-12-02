// bus.js — a minimal typed event bus (EventTarget-style map). Decouples the
// bridge from UI modules.
const listeners = new Map();

// on(type, cb) subscribes to a bus event. Returns an unsubscribe function.
function on(type, cb) {
  if (!listeners.has(type)) listeners.set(type, new Set());
  listeners.get(type).add(cb);
  return () => listeners.get(type)?.delete(cb);
}

// emit(type, payload) delivers to all current subscribers.
function emit(type, payload) {
  const set = listeners.get(type);
  if (!set) return;
  for (const cb of [...set]) {
    try {
      cb(payload);
    } catch (err) {
      console.error(`bus handler for ${type} threw:`, err);
    }
  }
}

export { on, emit };
