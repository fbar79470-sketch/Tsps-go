package main

import (
	"sync"
	"testing"
	"time"
)

func TestTickTaskQueueRunsOnDrain(t *testing.T) {
	q := &tickTaskQueue{}
	ran := make(chan struct{})
	go q.run(func() { close(ran) })
	select {
	case <-ran:
		t.Fatal("task ran before drain")
	case <-time.After(50 * time.Millisecond):
	}
	q.drain()
	select {
	case <-ran:
	case <-time.After(time.Second):
		t.Fatal("task did not run on drain")
	}
}

func TestTickTaskQueueNilRunsInline(t *testing.T) {
	var q *tickTaskQueue
	ran := false
	q.run(func() { ran = true })
	if !ran {
		t.Fatal("nil queue did not run inline")
	}
	q.drain() // must not panic
}

func TestTickTaskQueueConcurrentRunsSerialize(t *testing.T) {
	q := &tickTaskQueue{}
	var mu sync.Mutex
	var order []int
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			q.run(func() {
				mu.Lock()
				order = append(order, n)
				mu.Unlock()
			})
		}(i)
	}
	// Drain repeatedly until all runs complete; each task
	// must execute exactly once.
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case <-done:
			if len(order) != 20 {
				t.Fatalf("executed %d tasks, want 20", len(order))
			}
			return
		default:
			q.drain()
			if time.Now().After(deadline) {
				t.Fatalf("tasks never completed; order=%v", order)
			}
			time.Sleep(time.Millisecond)
		}
	}
}
