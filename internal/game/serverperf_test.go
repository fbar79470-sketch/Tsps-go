package game

import (
	"testing"
)

func TestServerPerfEmptySummary(t *testing.T) {
	perf := &ServerPerf{}
	summary := perf.Summary(60)
	if summary.Ticks != 0 || summary.AvgTickMs != 0 || summary.MaxTickMs != 0 ||
		summary.AvgDriftMs != 0 || summary.MaxDriftMs != 0 || len(summary.TopPhases) != 0 {
		t.Fatalf("empty summary = %+v, want zeros", summary)
	}
}

func TestServerPerfSummaryMath(t *testing.T) {
	perf := &ServerPerf{}
	perf.BeginTick(1, 0, 2, 100, 3)
	perf.AddPhaseDuration("world.process_players", 4)
	perf.AddPhaseDuration("world.process_players", 2)
	perf.AddPhaseDuration("world.process_npcs", 3)
	perf.EndTick(10, 2, 100, 3)
	perf.BeginTick(2, 5, 4, 90, 2)
	perf.AddPhaseDuration("world.process_players", 6)
	perf.EndTick(20, 4, 90, 2)

	summary := perf.Summary(60)
	if summary.Ticks != 2 || summary.AvgTickMs != 15 || summary.MaxTickMs != 20 ||
		summary.AvgDriftMs != 2.5 || summary.MaxDriftMs != 5 ||
		summary.LastTickNumber != 2 || summary.LastPlayers != 4 || summary.LastNpcs != 90 || summary.LastTasks != 2 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(summary.TopPhases) != 2 {
		t.Fatalf("topPhases = %+v", summary.TopPhases)
	}
	players := summary.TopPhases[0]
	if players.Name != "world.process_players" || players.TotalMs != 12 || players.AvgMs != 6 || players.MaxMs != 6 {
		t.Fatalf("process_players = %+v, want total 12 avg 6 (per actual count) max 6", players)
	}
	npcs := summary.TopPhases[1]
	if npcs.Name != "world.process_npcs" || npcs.TotalMs != 3 || npcs.AvgMs != 1.5 || npcs.MaxMs != 3 {
		t.Fatalf("process_npcs = %+v", npcs)
	}
}

func TestServerPerfRingCapAndLimit(t *testing.T) {
	perf := &ServerPerf{}
	for tick := int64(1); tick <= 305; tick++ {
		perf.BeginTick(tick, 0, 0, 0, 0)
		perf.EndTick(float64(tick), 0, 0, 0)
	}
	summary := perf.Summary(300)
	if summary.Ticks != 300 || summary.LastTickNumber != 305 || summary.MaxTickMs != 305 {
		t.Fatalf("summary = %+v, want 300 samples ending at tick 305", summary)
	}
	limited := perf.Summary(2)
	if limited.Ticks != 2 || limited.AvgTickMs != 304.5 {
		t.Fatalf("limited = %+v, want last 2 samples", limited)
	}
	over := perf.Summary(9999)
	if over.Ticks != 300 {
		t.Fatalf("over-limit = %+v, want clamp to 300", over)
	}
}

func TestServerPerfNoOpenSampleNoOps(t *testing.T) {
	perf := &ServerPerf{}
	perf.AddPhaseDuration("world.process_players", 1)
	perf.EndTick(5, 0, 0, 0)
	if got := perf.Summary(60).Ticks; got != 0 {
		t.Fatalf("ticks = %d, want 0 (no open sample)", got)
	}
	// A second BeginTick discards the open sample (TS
	// overwrites current).
	perf.BeginTick(1, 0, 0, 0, 0)
	perf.BeginTick(2, 0, 0, 0, 0)
	perf.EndTick(7, 0, 0, 0)
	summary := perf.Summary(60)
	if summary.Ticks != 1 || summary.LastTickNumber != 2 {
		t.Fatalf("summary = %+v, want only tick 2", summary)
	}
}

func TestMeasurePerfPhaseNoSource(t *testing.T) {
	SetPerfSource(nil)
	defer SetPerfSource(nil)
	ran := false
	MeasurePerfPhase("player.process.movement", func() { ran = true })
	if !ran {
		t.Fatal("MeasurePerfPhase did not run fn without a source")
	}
}

func TestWorldPerfPhaseRecording(t *testing.T) {
	world := NewWorld(Location{X: 3222, Y: 3218})
	ran := false
	world.runPhase("process_players", func() { ran = true })
	if !ran {
		t.Fatal("runPhase did not run fn")
	}
	world.Perf().BeginTick(1, 0, 0, 0, 0)
	world.runPhase("process_players", func() {})
	world.Perf().EndTick(1, 0, 0, 0)
	summary := world.Perf().Summary(60)
	if len(summary.TopPhases) != 1 || summary.TopPhases[0].Name != "world.process_players" {
		t.Fatalf("topPhases = %+v, want world.process_players", summary.TopPhases)
	}
}
