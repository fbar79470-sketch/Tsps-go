package game

import (
	"sort"
	"time"
)

// ServerPerf ports util/ServerPerf.ts: a 300-tick ring of tick
// samples (duration, drift, entity counts, per-phase totals)
// behind the ::serverperf numbers and the AgentMcp server_perf
// tool. Collection is always on (TS parity): a phase measure is
// two monotonic clock reads plus one map add.
//
// Concurrency: the open sample and the ring are
// tick-goroutine-owned. BeginTick/EndTick and every phase add
// run on the tick goroutine (Engine hooks + World.runPhase +
// Player.Process segments); Summary must be called on the tick
// goroutine too (the MCP tools marshal onto it). No locks.
//
// The TS snapshot-file writers (auto/periodic logs under logs/)
// are not ported: no tool reads them (PHASE71B_PLAN §3.1).

const perfSampleCap = 300

type perfSample struct {
	tickNumber int64
	driftMs    float64
	durationMs float64
	players    int
	npcs       int
	tasks      int
	phases     map[string]float64
}

// PerfPhaseSummary is one row of ServerPerfSummary.TopPhases
// (ServerPerf.ts PhaseSummary).
type PerfPhaseSummary struct {
	Name    string
	TotalMs float64
	AvgMs   float64
	MaxMs   float64
}

// ServerPerfSummary mirrors ServerPerf.getSummary's return.
type ServerPerfSummary struct {
	Ticks          int
	AvgTickMs      float64
	MaxTickMs      float64
	AvgDriftMs     float64
	MaxDriftMs     float64
	LastTickNumber int64
	LastPlayers    int
	LastNpcs       int
	LastTasks      int
	TopPhases      []PerfPhaseSummary
}

// ServerPerf is the tick-sample collector. The zero value is
// ready to use.
type ServerPerf struct {
	samples []perfSample
	current *perfSample
}

// BeginTick opens a sample (ServerPerf.beginTick). A sample
// left open by a missed EndTick is replaced, as in TS.
func (p *ServerPerf) BeginTick(tickNumber int64, driftMs float64, players, npcs, tasks int) {
	p.current = &perfSample{
		tickNumber: tickNumber,
		driftMs:    driftMs,
		players:    players,
		npcs:       npcs,
		tasks:      tasks,
		phases:     map[string]float64{},
	}
}

// AddPhaseDuration adds ms to a phase of the open sample
// (ServerPerf.addPhaseDuration); with no open sample it is a
// no-op.
func (p *ServerPerf) AddPhaseDuration(phase string, durationMs float64) {
	if p.current == nil {
		return
	}
	p.current.phases[phase] += durationMs
}

// MeasurePhase runs fn and records its duration under phase
// (ServerPerf.measurePhase).
func (p *ServerPerf) MeasurePhase(phase string, fn func()) {
	started := time.Now()
	defer func() {
		p.AddPhaseDuration(phase, float64(time.Since(started).Microseconds())/1000)
	}()
	fn()
}

// EndTick closes the open sample with the tick duration and
// fresh entity counts (ServerPerf.endTick), pushing it onto
// the ring (oldest dropped past 300).
func (p *ServerPerf) EndTick(durationMs float64, players, npcs, tasks int) {
	current := p.current
	if current == nil {
		return
	}
	current.durationMs = durationMs
	current.players = players
	current.npcs = npcs
	current.tasks = tasks
	p.samples = append(p.samples, *current)
	if len(p.samples) > perfSampleCap {
		p.samples = append([]perfSample(nil), p.samples[len(p.samples)-perfSampleCap:]...)
	}
	p.current = nil
}

// Summary aggregates the last limitTicks samples
// (ServerPerf.getSummary): tick/drift averages and maxima,
// phase totals with per-tick averages (total/actualCount) and
// per-tick maxima, top 20 phases by total.
func (p *ServerPerf) Summary(limitTicks int) ServerPerfSummary {
	count := limitTicks
	if count < 1 {
		count = 1
	}
	if len(p.samples) > 0 && count > len(p.samples) {
		count = len(p.samples)
	}
	var samples []perfSample
	if len(p.samples) > 0 {
		samples = p.samples[len(p.samples)-count:]
	}
	if len(samples) == 0 {
		return ServerPerfSummary{TopPhases: []PerfPhaseSummary{}}
	}

	var tickTotal, tickMax, driftTotal, driftMax float64
	type phaseAgg struct{ total, max float64 }
	agg := map[string]*phaseAgg{}
	for _, s := range samples {
		tickTotal += s.durationMs
		if s.durationMs > tickMax {
			tickMax = s.durationMs
		}
		driftTotal += s.driftMs
		if s.driftMs > driftMax {
			driftMax = s.driftMs
		}
		for phase, ms := range s.phases {
			a := agg[phase]
			if a == nil {
				a = &phaseAgg{}
				agg[phase] = a
			}
			a.total += ms
			if ms > a.max {
				a.max = ms
			}
		}
	}

	actual := float64(len(samples))
	top := make([]PerfPhaseSummary, 0, len(agg))
	for name, a := range agg {
		top = append(top, PerfPhaseSummary{
			Name:    name,
			TotalMs: a.total,
			AvgMs:   a.total / actual,
			MaxMs:   a.max,
		})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].TotalMs != top[j].TotalMs {
			return top[i].TotalMs > top[j].TotalMs
		}
		return top[i].Name < top[j].Name
	})
	if len(top) > 20 {
		top = top[:20]
	}

	last := samples[len(samples)-1]
	return ServerPerfSummary{
		Ticks:          len(samples),
		AvgTickMs:      tickTotal / actual,
		MaxTickMs:      tickMax,
		AvgDriftMs:     driftTotal / actual,
		MaxDriftMs:     driftMax,
		LastTickNumber: last.tickNumber,
		LastPlayers:    last.players,
		LastNpcs:       last.npcs,
		LastTasks:      last.tasks,
		TopPhases:      top,
	}
}

// perfSource is the process-wide phase-measure target for code
// without a World handle (Player.Process segments, combat
// checks), installed at boot like combatCycleSource. Nil means
// phase measures are no-ops (tests without a wired world).
var perfSource *ServerPerf

// SetPerfSource installs the phase-measure target. The
// coordinator calls it with World.Perf() before the engine
// starts.
func SetPerfSource(p *ServerPerf) { perfSource = p }

// PerfSummary reads the installed source's summary (Phase
// 191 supporting seam for PluginPerfCommand's
// ::serverperf); ok is false with no source installed.
func PerfSummary(limitTicks int) (ServerPerfSummary, bool) {
	if perfSource == nil {
		return ServerPerfSummary{}, false
	}
	return perfSource.Summary(limitTicks), true
}

// MeasurePerfPhase records fn's duration under phase on the
// installed source, if any.
func MeasurePerfPhase(phase string, fn func()) {
	if perfSource == nil {
		fn()
		return
	}
	perfSource.MeasurePhase(phase, fn)
}
