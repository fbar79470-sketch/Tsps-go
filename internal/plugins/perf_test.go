package plugins

import (
	"testing"
)

// resetPerfForTest restores the process-wide collector to its
// default (off, empty) state.
func resetPerfForTest(t *testing.T) {
	t.Helper()
	globalPluginPerf.enabled.Store(false)
	globalPluginPerf.reset()
	t.Cleanup(func() {
		globalPluginPerf.enabled.Store(false)
		globalPluginPerf.reset()
	})
}

func TestPluginPerfDisabledRecordsNothing(t *testing.T) {
	resetPerfForTest(t)
	recovered, stack := perfTime("P", "login", "handler", func() {})
	if stack != nil {
		t.Fatalf("stack = %s, want nil without a panic", stack)
	}
	if recovered != nil {
		t.Fatalf("recovered = %v, want nil", recovered)
	}
	if rows := globalPluginPerf.snapshot(15); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none while disabled", rows)
	}
}

func TestPluginPerfRecordAndSnapshot(t *testing.T) {
	resetPerfForTest(t)
	globalPluginPerf.enabled.Store(true)
	perfTime("Alpha", "player_login", "onLogin", func() {})
	if recovered, stack := perfTime("Alpha", "player_login", "onLogin", func() { panic("boom") }); recovered == nil || len(stack) == 0 {
		t.Fatalf("panic run: recovered = %v, stack = %q; want both set", recovered, stack)
	}
	perfTime("Alpha", "area:process", "AlphaArea.process", func() {})
	perfTime("Beta", "player_login", "onLogin", func() {})

	rows := globalPluginPerf.snapshot(15)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want Alpha and Beta", rows)
	}
	byName := map[string]PluginPerfRow{}
	for _, row := range rows {
		byName[row.PluginName] = row
	}
	alpha := byName["Alpha"]
	if alpha.Calls != 3 || alpha.Errors != 1 {
		t.Fatalf("Alpha = %+v, want 3 calls 1 error", alpha)
	}
	if alpha.MaxEventName == "n/a" || alpha.MaxHandlerName == "n/a" {
		t.Fatalf("Alpha max attribution missing: %+v", alpha)
	}
	if alpha.TopEventName == "n/a" || alpha.TopEventCalls == 0 {
		t.Fatalf("Alpha top event missing: %+v", alpha)
	}
	if byName["Beta"].Calls != 1 || byName["Beta"].Errors != 0 {
		t.Fatalf("Beta = %+v", byName["Beta"])
	}
}

func TestPluginPerfResetAndLimit(t *testing.T) {
	resetPerfForTest(t)
	globalPluginPerf.recordHookTiming("A", "e", 100, false, "h")
	globalPluginPerf.recordHookTiming("B", "e", 200, false, "h")
	rows := globalPluginPerf.snapshot(1)
	if len(rows) != 1 || rows[0].PluginName != "B" {
		t.Fatalf("rows = %+v, want B first (higher total)", rows)
	}
	globalPluginPerf.reset()
	if rows := globalPluginPerf.snapshot(15); len(rows) != 0 {
		t.Fatalf("rows after reset = %+v", rows)
	}
}

func TestPerfPercentileNs(t *testing.T) {
	samples := []int64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	if got := perfPercentileNs(samples, 0.95); got != 100 {
		t.Fatalf("p95 = %d, want 100 (ceil rank)", got)
	}
	if got := perfPercentileNs(samples, 0.5); got != 50 {
		t.Fatalf("p50 = %d, want 50", got)
	}
	if got := perfPercentileNs(nil, 0.95); got != 0 {
		t.Fatalf("empty p95 = %d, want 0", got)
	}
}

func TestPerfRecentRingCap(t *testing.T) {
	resetPerfForTest(t)
	for i := 0; i < 200; i++ {
		globalPluginPerf.recordHookTiming("A", "e", int64(i), false, "h")
	}
	globalPluginPerf.mu.Lock()
	recent := globalPluginPerf.stats["A"].events["e"].recent
	globalPluginPerf.mu.Unlock()
	if len(recent) != perfEventSampleLimit || recent[0] != 72 || recent[len(recent)-1] != 199 {
		t.Fatalf("recent len=%d first=%v last=%v, want last 128 samples", len(recent), recent[0], recent[len(recent)-1])
	}
}

func TestExecuteHookPerfProfileNames(t *testing.T) {
	resetPerfForTest(t)
	globalPluginPerf.enabled.Store(true)
	executeHook(nil, "P", "login", func(int) {}, 0)
	executeHook(nil, "P", "map_square_change", func(int) {}, 0)
	rows := globalPluginPerf.snapshot(15)
	if len(rows) != 1 || rows[0].Calls != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	globalPluginPerf.mu.Lock()
	events := globalPluginPerf.stats["P"].events
	_, hasLogin := events["player_login"]
	_, hasSquare := events["player_map_square_change"]
	globalPluginPerf.mu.Unlock()
	if !hasLogin || !hasSquare {
		t.Fatalf("events = %v, want TS profile names", events)
	}
}

func TestPerfHandlerName(t *testing.T) {
	if got := perfHandlerName(nil); got != "anonymous" {
		t.Fatalf("nil handler = %q", got)
	}
	if got := perfHandlerName(func() {}); got == "" || got == "anonymous" {
		t.Fatalf("closure handler = %q, want a runtime name", got)
	}
}
