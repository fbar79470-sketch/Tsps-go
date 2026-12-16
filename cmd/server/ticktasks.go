package main

import (
	"log"
	"sync"
	"time"
)

// tickTaskQueue marshals closures from connection goroutines
// onto the tick goroutine, drained at tick start. Phase 71b:
// the login activation block (save activation, sailing
// OnLogin, EmitPlayerLogin) runs here so content login
// handlers — which touch shared content maps written for TS's
// single-threaded event loop — execute serially with ticks,
// never concurrently with each other or with tick-side
// handlers. Concurrent logins (AgentMcp load_spawn batches)
// otherwise race those maps (observed: farming onPlayerLogin
// concurrent map writes).
type tickTaskQueue struct {
	mu    sync.Mutex
	tasks []*tickTask
}

type tickTask struct {
	fn   func()
	done chan struct{}
	once sync.Once
}

func (t *tickTask) execute() {
	t.once.Do(func() {
		t.fn()
		close(t.done)
	})
}

// run executes fn on the tick goroutine and waits for it. A
// nil queue runs fn inline (standalone adapters in tests,
// where no engine ticks). If no tick drains within the
// timeout (engine stopped during shutdown), fn runs inline —
// with no tick in flight there is nothing to race.
func (q *tickTaskQueue) run(fn func()) {
	if q == nil {
		fn()
		return
	}
	done := make(chan struct{})
	task := &tickTask{fn: fn, done: done}
	q.mu.Lock()
	q.tasks = append(q.tasks, task)
	q.mu.Unlock()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		log.Printf("[ticktasks] no tick drained a login task in 10s; running inline")
		task.execute()
	}
}

// drain runs queued tasks in order. Tick goroutine only
// (WorldHooks.TickStart).
func (q *tickTaskQueue) drain() {
	if q == nil {
		return
	}
	q.mu.Lock()
	tasks := q.tasks
	q.tasks = nil
	q.mu.Unlock()
	for _, task := range tasks {
		task.execute()
	}
}
