package plugins

import (
	"math"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PluginPerf ports PluginManager's opt-in hook/area profiling
// (PluginManager.ts:421 stats map, executeHook perf branch
// 429-466, callArea 481-512, recordHookTiming 515-567,
// snapshot 603-664): per-plugin and per-event call counts,
// errors, total/avg/max durations, and a p95 over the last
// 128 durations of each event. Collection is off by default;
// while off, executeHook pays one atomic load per call (the TS
// branch shape). While on, timings are recorded under a mutex
// (Go emits run on tick and session goroutines; TS is
// single-threaded).
//
// Like TS's static PluginManager state, the collector is
// process-wide: executeHook and the area caller are free
// functions without a hub handle, and production runs one hub.
//
// Deviations (PHASE71B_PLAN §3.2): handler names derive from
// the Go function value (TS: hook.handlerName ?? handler.name;
// withProfileLabel/profileName stay unported); area handler
// names use the area name (TS: constructor name). Dialogue
// hooks are not timed (TS does not route them through
// executeHook).

const perfEventSampleLimit = 128

type pluginPerfEventStat struct {
	calls   int64
	errors  int64
	totalNs int64
	maxNs   int64
	recent  []int64
}

type pluginPerfStat struct {
	calls          int64
	errors         int64
	totalNs        int64
	maxNs          int64
	maxEventName   string
	maxHandlerName string
	events         map[string]*pluginPerfEventStat
}

// PluginPerfRow is one row of PluginPerfSnapshot
// (getPluginPerformanceSnapshot's element shape).
type PluginPerfRow struct {
	PluginName      string
	Calls           int64
	Errors          int64
	TotalMs         float64
	AvgMs           float64
	MaxMs           float64
	MaxEventName    string
	MaxHandlerName  string
	TopEventName    string
	TopEventCalls   int64
	TopEventTotalMs float64
	TopEventAvgMs   float64
	TopEventP95Ms   float64
}

type pluginPerf struct {
	enabled atomic.Bool
	mu      sync.Mutex
	stats   map[string]*pluginPerfStat
}

var globalPluginPerf = &pluginPerf{stats: map[string]*pluginPerfStat{}}

// perfProfileNames maps Go emit labels to TS profile event
// names where they differ (PluginManager executeHook call
// sites pass errorLabel and profileEventName separately).
var perfProfileNames = map[string]string{
	"login":             "player_login",
	"logout":            "player_logout",
	"disconnect":        "player_disconnect",
	"map_square_change": "player_map_square_change",
}

func perfProfileName(label string) string {
	if name, ok := perfProfileNames[label]; ok {
		return name
	}
	return label
}

// perfHandlerName derives a short handler name from a Go func
// value (runtime name's last segment).
func perfHandlerName(handler any) string {
	if handler == nil {
		return "anonymous"
	}
	v := reflect.ValueOf(handler)
	if v.Kind() != reflect.Func || v.IsNil() {
		return "anonymous"
	}
	fn := runtime.FuncForPC(v.Pointer())
	if fn == nil {
		return "anonymous"
	}
	name := fn.Name()
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return "anonymous"
	}
	return name
}

// recordHookTiming mirrors PluginManager.recordHookTiming.
func (p *pluginPerf) recordHookTiming(pluginName, eventName string, durationNs int64, failed bool, handlerName string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	stat := p.stats[pluginName]
	if stat == nil {
		stat = &pluginPerfStat{
			maxEventName:   "n/a",
			maxHandlerName: "n/a",
			events:         map[string]*pluginPerfEventStat{},
		}
		p.stats[pluginName] = stat
	}
	stat.calls++
	stat.totalNs += durationNs
	if stat.calls == 1 || durationNs > stat.maxNs {
		stat.maxNs = durationNs
		stat.maxEventName = eventName
		stat.maxHandlerName = handlerName
	}
	if failed {
		stat.errors++
	}
	event := stat.events[eventName]
	if event == nil {
		event = &pluginPerfEventStat{}
		stat.events[eventName] = event
	}
	event.calls++
	event.totalNs += durationNs
	if durationNs > event.maxNs {
		event.maxNs = durationNs
	}
	if failed {
		event.errors++
	}
	if len(event.recent) >= perfEventSampleLimit {
		event.recent = append(event.recent[:0], event.recent[1:]...)
	}
	event.recent = append(event.recent, durationNs)
}

// perfPercentileNs mirrors computePercentileNs (ceil rank).
func perfPercentileNs(samples []int64, percentile float64) int64 {
	if len(samples) == 0 {
		return 0
	}
	normalized := percentile
	if math.IsNaN(normalized) || math.IsInf(normalized, 0) {
		normalized = 0.95
	}
	if normalized < 0 {
		normalized = 0
	}
	if normalized > 1 {
		normalized = 1
	}
	sorted := append([]int64(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	rank := int(math.Ceil(normalized * float64(len(sorted))))
	index := rank - 1
	if index < 0 {
		index = 0
	}
	if index > len(sorted)-1 {
		index = len(sorted) - 1
	}
	return sorted[index]
}

// snapshot mirrors getPluginPerformanceSnapshot.
func (p *pluginPerf) snapshot(limit int) []PluginPerfRow {
	p.mu.Lock()
	defer p.mu.Unlock()
	rows := make([]PluginPerfRow, 0, len(p.stats))
	for pluginName, stat := range p.stats {
		topEventName := "n/a"
		var topEvent *pluginPerfEventStat
		var topTotalNs int64
		var topCalls int64
		for eventName, event := range stat.events {
			if event.totalNs > topTotalNs {
				topEventName = eventName
				topEvent = event
				topTotalNs = event.totalNs
				topCalls = event.calls
			}
		}
		totalMs := float64(stat.totalNs) / 1e6
		row := PluginPerfRow{
			PluginName:      pluginName,
			Calls:           stat.calls,
			Errors:          stat.errors,
			TotalMs:         totalMs,
			MaxMs:           float64(stat.maxNs) / 1e6,
			MaxEventName:    stat.maxEventName,
			MaxHandlerName:  stat.maxHandlerName,
			TopEventName:    topEventName,
			TopEventCalls:   topCalls,
			TopEventTotalMs: float64(topTotalNs) / 1e6,
		}
		if stat.calls > 0 {
			row.AvgMs = totalMs / float64(stat.calls)
		}
		if topCalls > 0 {
			row.TopEventAvgMs = float64(topTotalNs) / 1e6 / float64(topCalls)
		}
		if topEvent != nil && len(topEvent.recent) > 0 {
			row.TopEventP95Ms = float64(perfPercentileNs(topEvent.recent, 0.95)) / 1e6
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].TotalMs != rows[j].TotalMs {
			return rows[i].TotalMs > rows[j].TotalMs
		}
		return rows[i].PluginName < rows[j].PluginName
	})
	if limit < 1 {
		limit = 1
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func (p *pluginPerf) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stats = map[string]*pluginPerfStat{}
}

// PluginPerfEnabled reports whether plugin profiling is on
// (PluginPerf.isEnabled). Safe on a nil Api.
func (a *Api) PluginPerfEnabled() bool {
	if a == nil {
		return false
	}
	return globalPluginPerf.enabled.Load()
}

// SetPluginPerfEnabled starts or stops profiling
// (PluginPerf.setEnabled).
func (a *Api) SetPluginPerfEnabled(enabled bool) {
	if a == nil {
		return
	}
	globalPluginPerf.enabled.Store(enabled)
}

// ResetPluginPerf clears collected stats (PluginPerf.reset).
func (a *Api) ResetPluginPerf() {
	if a == nil {
		return
	}
	globalPluginPerf.reset()
}

// PluginPerfSnapshot returns per-plugin timings, most
// expensive first (PluginPerf.snapshot).
func (a *Api) PluginPerfSnapshot(limit int) []PluginPerfRow {
	if a == nil {
		return nil
	}
	return globalPluginPerf.snapshot(limit)
}

// perfTime runs fn and, when profiling is on, records its
// duration. recovered reports a recovered panic (the panic
// value is returned for the caller's logging) and stack is
// the goroutine stack captured inside the recover, which
// still carries the panicking handler's frames — the caller
// logs it so a hook failure names its panic site, not just
// its plugin. While profiling is off this is one atomic load
// plus the run.
func perfTime(pluginName, eventName, handlerName string, fn func()) (recovered any, stack []byte) {
	if !globalPluginPerf.enabled.Load() {
		defer func() {
			recovered = recover()
			if recovered != nil {
				stack = debug.Stack()
			}
		}()
		fn()
		return nil, nil
	}
	started := time.Now()
	defer func() {
		recovered = recover()
		if recovered != nil {
			stack = debug.Stack()
		}
		globalPluginPerf.recordHookTiming(pluginName, eventName, time.Since(started).Nanoseconds(), recovered != nil, handlerName)
	}()
	fn()
	return nil, nil
}
