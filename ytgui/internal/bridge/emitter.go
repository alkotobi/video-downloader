package bridge

import (
	"encoding/json"
	"sync"
)

// Emitter is a thread-safe, ordered queue for events emitted to the webview.
// It buffers until the UI reports ready, then flushes in order.
type Emitter struct {
	mu    sync.Mutex
	ready bool
	queue []envelope
	sink  func(event string, payload []byte)
	logf  func(string, ...any)
}

// envelope holds one buffered event.
type envelope struct {
	event   string
	payload []byte
}

// NewEmitter creates an Emitter with the given sink.
func NewEmitter(sink func(event string, payload []byte)) *Emitter {
	return &Emitter{sink: sink, queue: make([]envelope, 0, 32), logf: func(string, ...any) {}}
}

// MarkReady flushes anything queued before the UI signalled ready.
func (e *Emitter) MarkReady() {
	e.mu.Lock()
	e.ready = true
	pending := e.queue
	e.queue = nil
	e.mu.Unlock()
	e.logf("bridge: emitter ready, flushing %d event(s)", len(pending))
	for _, ev := range pending {
		e.logf("bridge: flush event=%s bytes=%d", ev.event, len(ev.payload))
		e.sink(ev.event, ev.payload)
	}
}

// Emit queues (or, once ready, delivers) an event toward the webview.
// It is safe to call from any goroutine.
func (e *Emitter) Emit(event string, payload []byte) {
	e.mu.Lock()
	if e.sink == nil {
		e.mu.Unlock()
		return
	}
	if !e.ready {
		e.logf("bridge: emit queued event=%s bytes=%d", event, len(payload))
		e.queue = append(e.queue, envelope{event, payload})
	} else {
		e.logf("bridge: emit event=%s bytes=%d", event, len(payload))
		e.sink(event, payload)
	}
	e.mu.Unlock()
}

// EmitBus marshals props to JSON and emits a typed event {type, properties}
// down the EventBus.
func (e *Emitter) EmitBus(eventType string, props any) {
	raw, err := json.Marshal(props)
	if err != nil {
		return // never fail a progress emit on a marshal error
	}
	env, err := json.Marshal(BusEnvelope{Type: eventType, Properties: raw})
	if err != nil {
		return
	}
	e.Emit(EventBus, env)
}

// Close flushes any events still queued (best-effort) so nothing is dropped on
// the way down. It is idempotent.
func (e *Emitter) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sink == nil {
		return
	}
	e.logf("bridge: emitter closing, flushing %d event(s)", len(e.queue))
	for _, ev := range e.queue {
		e.sink(ev.event, ev.payload)
	}
	e.queue = nil
	e.sink = nil
}
