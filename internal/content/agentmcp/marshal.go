package agentmcp

import (
	"errors"
	"time"
)

// marshal.go — the tick-marshal queue. Game state is owned by
// the engine tick goroutine (World.Process); MCP tool handlers
// run on HTTP goroutines. Every state touch in a handler goes
// through run(), which enqueues a closure drained at tick start
// (WorldHooks.TickStart) and waits for its result. sleepTicks
// waits on the atomic process cycle between marshaled steps —
// the TS Context.sleepTicks shape (Context:141-147).
//
// Nested run() calls from inside a marshaled closure would
// deadlock the drain; run() therefore times out with an error
// instead of hanging (a legit wait is one tick, ~600ms; the
// timeout is far above that).

const marshalTimeout = 10 * time.Second

var errMarshalTimeout = errors.New("agentmcp: tick marshal timed out (nested onTick call?)")

type marshalQueue struct {
	ch chan func()
}

func newMarshalQueue() *marshalQueue {
	return &marshalQueue{ch: make(chan func(), 256)}
}

// drain runs every queued closure. Called on the tick goroutine
// (WorldHooks.TickStart).
func (q *marshalQueue) drain() {
	for {
		select {
		case fn := <-q.ch:
			fn()
		default:
			return
		}
	}
}

// run executes fn on the tick goroutine and waits for it.
func (q *marshalQueue) run(fn func()) error {
	done := make(chan struct{})
	select {
	case q.ch <- func() {
		defer close(done)
		fn()
	}:
	case <-time.After(marshalTimeout):
		return errMarshalTimeout
	}
	select {
	case <-done:
		return nil
	case <-time.After(marshalTimeout):
		return errMarshalTimeout
	}
}

// runValue is run() returning a value.
func runValue[T any](q *marshalQueue, fn func() T) (T, error) {
	var out T
	err := q.run(func() { out = fn() })
	return out, err
}

// runErr is run() returning an error from fn.
func (q *marshalQueue) runErr(fn func() error) error {
	var out error
	if err := q.run(func() { out = fn() }); err != nil {
		return err
	}
	return out
}

// sleepTicks waits until the process cycle advances by n ticks
// (TS Context.sleepTicks polls World.getProcessCycle).
func sleepTicks(cycle func() int64, n int) {
	if n <= 0 {
		return
	}
	target := cycle() + int64(n)
	for cycle() < target {
		time.Sleep(5 * time.Millisecond)
	}
}
