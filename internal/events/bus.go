// Package events is the event manager: a thin, thread-safe wrapper around
// the Wails event runtime with helpers that coalesce high-frequency updates so
// the frontend is never flooded.
package events

import (
	"context"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type Bus struct {
	mu   sync.RWMutex
	ctx  context.Context
	sink func(name string, data []any)
}

// SetSink routes events to fn instead of the Wails runtime (used by the
// Android app, which has no Wails window).
func (b *Bus) SetSink(fn func(name string, data []any)) {
	b.mu.Lock()
	b.sink = fn
	b.mu.Unlock()
}

func New() *Bus { return &Bus{} }

// SetContext stores the Wails runtime context (from OnStartup).
func (b *Bus) SetContext(ctx context.Context) {
	b.mu.Lock()
	b.ctx = ctx
	b.mu.Unlock()
}

func (b *Bus) Context() context.Context {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.ctx
}

// Emit sends an event to the frontend. It is a no-op before startup.
func (b *Bus) Emit(name string, data ...any) {
	b.mu.RLock()
	sink := b.sink
	b.mu.RUnlock()
	if sink != nil {
		sink(name, data)
		return
	}
	ctx := b.Context()
	if ctx == nil {
		return
	}
	wruntime.EventsEmit(ctx, name, data...)
}

// Throttle coalesces values per key and flushes them at a fixed interval.
// Only the last value for each key within one interval is delivered.
type Throttle struct {
	mu      sync.Mutex
	pending map[string]any
	flush   func(batch map[string]any)
	stop    chan struct{}
	once    sync.Once
}

func NewThrottle(interval time.Duration, flush func(batch map[string]any)) *Throttle {
	t := &Throttle{pending: map[string]any{}, flush: flush, stop: make(chan struct{})}
	go func() {
		tk := time.NewTicker(interval)
		defer tk.Stop()
		for {
			select {
			case <-t.stop:
				return
			case <-tk.C:
				t.mu.Lock()
				if len(t.pending) == 0 {
					t.mu.Unlock()
					continue
				}
				batch := t.pending
				t.pending = map[string]any{}
				t.mu.Unlock()
				t.flush(batch)
			}
		}
	}()
	return t
}

func (t *Throttle) Put(key string, v any) {
	t.mu.Lock()
	t.pending[key] = v
	t.mu.Unlock()
}

func (t *Throttle) Close() { t.once.Do(func() { close(t.stop) }) }
