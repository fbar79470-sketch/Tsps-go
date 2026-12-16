package agentmcp

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestMarshalQueueRunsOnDrain(t *testing.T) {
	q := newMarshalQueue()
	ran := make(chan struct{})
	go func() {
		if err := q.run(func() { close(ran) }); err != nil {
			t.Errorf("run: %v", err)
		}
	}()
	select {
	case <-ran:
		t.Fatal("closure ran before drain")
	case <-time.After(50 * time.Millisecond):
	}
	q.drain()
	select {
	case <-ran:
	case <-time.After(time.Second):
		t.Fatal("closure did not run on drain")
	}
}

func TestMarshalQueueValueAndError(t *testing.T) {
	q := newMarshalQueue()
	go func() {
		for {
			q.drain()
			time.Sleep(time.Millisecond)
		}
	}()
	v, err := runValue(q, func() int { return 42 })
	if err != nil || v != 42 {
		t.Fatalf("runValue = %d, %v; want 42, nil", v, err)
	}
	wantErr := errMarshalTimeout
	if err := q.runErr(func() error { return wantErr }); err != wantErr {
		t.Fatalf("runErr = %v, want %v", err, wantErr)
	}
}

func TestSleepTicksWaitsForCycle(t *testing.T) {
	var cycle atomic.Int64
	go func() {
		for i := 0; i < 5; i++ {
			time.Sleep(10 * time.Millisecond)
			cycle.Add(1)
		}
	}()
	start := time.Now()
	sleepTicks(cycle.Load, 3)
	if elapsed := time.Since(start); elapsed < 25*time.Millisecond {
		t.Fatalf("sleepTicks returned after %v, want >= ~30ms", elapsed)
	}
	if cycle.Load() < 3 {
		t.Fatalf("cycle = %d, want >= 3", cycle.Load())
	}
	sleepTicks(cycle.Load, 0) // must not block
}
