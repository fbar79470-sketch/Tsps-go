package worldadmin

import (
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// System monitor (Phase 171): GET /api/monitor returns one JSON
// snapshot of process/system CPU and RAM, Go runtime state,
// uptime, players online, tick timing, and gateway sessions.
//
// CPU percentages are deltas between successive polls (a stateful
// sampler, no background goroutine): the first poll after boot
// reports null and the panel's 2s auto-refresh makes every later
// poll real. Process CPU is percent of total capacity across all
// cores, so 100 means every core saturated.
//
// System figures come from Linux /proc (the phone VM, distrobuilder
// and u-root targets are all Linux). Where /proc is absent the
// fields are null and the panel shows n/a; Go runtime fields are
// always real. Game-side facts (tick summary, NPC/task counts,
// gateway counters) arrive through the nil-safe Seams.Monitor;
// players/bots reuse Seams.LivePlayers.

// MonitorPhase is one top tick phase (game.ServerPerfSummary row).
type MonitorPhase struct {
	Name  string  `json:"name"`
	AvgMs float64 `json:"avgMs"`
	MaxMs float64 `json:"maxMs"`
}

// MonitorInfo is the game-side snapshot the wiring supplies.
// The zero value is a valid "not wired" answer.
type MonitorInfo struct {
	TickRateMs      int
	TickNumber      int64
	TickSamples     int
	TickAvgMs       float64
	TickMaxMs       float64
	TickDriftAvgMs  float64
	TickDriftMaxMs  float64
	NPCs            int
	Tasks           int
	TopPhases       []MonitorPhase
	GatewayEnabled  bool
	GatewayPort     int
	GatewayConns    int64
	GatewayJS5Conns int64
	GatewaySessions int64
	GatewayLogins   int64
}

// processStart approximates process start for uptime: package init
// runs before main, close enough for an admin page.
var processStart = time.Now()

// userHZ is the Linux USER_HZ for /proc stat tick counters: 100 on
// every architecture Go targets in practice (arm64, amd64).
const userHZ = 100.0

type cpuReadings struct {
	procTicks uint64
	procOK    bool
	sysTotal  uint64
	sysIdle   uint64
	sysOK     bool
}

// cpuSampler turns cumulative CPU counters into percentages
// between polls. Safe for concurrent polls.
type cpuSampler struct {
	mu         sync.Mutex
	lastTime   time.Time
	lastProc   uint64
	haveProc   bool
	lastTotal  uint64
	lastIdle   uint64
	haveSystem bool
}

// sample records r at now and returns process/system CPU percent
// since the previous sample, or nil for a leg with no previous
// reading (first poll, unreadable counters, or a counter reset).
func (s *cpuSampler) sample(r cpuReadings, now time.Time, numCPU int) (procPct, sysPct *float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	elapsed := now.Sub(s.lastTime).Seconds()
	if r.procOK {
		if s.haveProc && elapsed > 0 && r.procTicks >= s.lastProc && numCPU > 0 {
			cpuSeconds := float64(r.procTicks-s.lastProc) / userHZ
			pct := cpuSeconds / elapsed / float64(numCPU) * 100
			procPct = &pct
		}
		s.lastProc = r.procTicks
		s.haveProc = true
	}
	if r.sysOK {
		if s.haveSystem && r.sysTotal > s.lastTotal && r.sysIdle >= s.lastIdle {
			total := float64(r.sysTotal - s.lastTotal)
			idle := float64(r.sysIdle - s.lastIdle)
			pct := (total - idle) / total * 100
			sysPct = &pct
		}
		s.lastTotal = r.sysTotal
		s.lastIdle = r.sysIdle
		s.haveSystem = true
	}
	s.lastTime = now
	return procPct, sysPct
}

// monitorSampler is process-wide: percentages describe the process
// and machine, not one admin session.
var monitorSampler = &cpuSampler{}

// --- /proc parsers (pure, fixture-tested) ---

// parseSystemCPU reads the aggregate "cpu" line of /proc/stat:
// total jiffies and idle+iowait jiffies.
func parseSystemCPU(stat string) (total, idle uint64, ok bool) {
	for _, line := range strings.Split(stat, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[0] != "cpu" {
			continue
		}
		for i, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			total += v
			if i == 3 || i == 4 { // idle, iowait
				idle += v
			}
		}
		return total, idle, true
	}
	return 0, 0, false
}

// parseSelfCPUTicks reads utime+stime from /proc/self/stat. The
// comm field in parentheses may contain spaces/parens, so fields
// are counted from the last ')': state is field 3, utime 14,
// stime 15.
func parseSelfCPUTicks(stat string) (uint64, bool) {
	close := strings.LastIndex(stat, ")")
	if close < 0 {
		return 0, false
	}
	fields := strings.Fields(stat[close+1:])
	if len(fields) < 13 {
		return 0, false
	}
	utime, err1 := strconv.ParseUint(fields[11], 10, 64)
	stime, err2 := strconv.ParseUint(fields[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return utime + stime, true
}

// parseKBField reads a "Name: 1234 kB" value from /proc text.
func parseKBField(text, name string) (uint64, bool) {
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, name+":") {
			continue
		}
		fields := strings.Fields(line[len(name)+1:])
		if len(fields) == 0 {
			return 0, false
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, false
		}
		return kb * 1024, true
	}
	return 0, false
}

// parseCountField reads a unitless "Name: 123" value from /proc text.
func parseCountField(text, name string) (uint64, bool) {
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, name+":") {
			continue
		}
		fields := strings.Fields(line[len(name)+1:])
		if len(fields) == 0 {
			return 0, false
		}
		v, err := strconv.ParseUint(fields[0], 10, 64)
		return v, err == nil
	}
	return 0, false
}

// parseLoadAvg reads the 1/5/15-minute loads from /proc/loadavg.
func parseLoadAvg(text string) (load1, load5, load15 float64, ok bool) {
	fields := strings.Fields(text)
	if len(fields) < 3 {
		return 0, 0, 0, false
	}
	var err error
	if load1, err = strconv.ParseFloat(fields[0], 64); err != nil {
		return 0, 0, 0, false
	}
	if load5, err = strconv.ParseFloat(fields[1], 64); err != nil {
		return 0, 0, 0, false
	}
	if load15, err = strconv.ParseFloat(fields[2], 64); err != nil {
		return 0, 0, 0, false
	}
	return load1, load5, load15, true
}

func readProcFile(path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func ptrOrNil(v uint64, ok bool) *uint64 {
	if !ok {
		return nil
	}
	return &v
}

// monitorSnapshot builds the /api/monitor response body.
func (h *handler) monitorSnapshot() map[string]any {
	now := time.Now()
	numCPU := runtime.NumCPU()

	var readings cpuReadings
	if stat, ok := readProcFile("/proc/stat"); ok {
		readings.sysTotal, readings.sysIdle, readings.sysOK = parseSystemCPU(stat)
	}
	if stat, ok := readProcFile("/proc/self/stat"); ok {
		readings.procTicks, readings.procOK = parseSelfCPUTicks(stat)
	}
	procPct, sysPct := monitorSampler.sample(readings, now, numCPU)

	cpu := map[string]any{
		"processPercent": procPct,
		"systemPercent":  sysPct,
		"cores":          numCPU,
		"gomaxprocs":     runtime.GOMAXPROCS(0),
		"load1":          nil,
		"load5":          nil,
		"load15":         nil,
	}
	if text, ok := readProcFile("/proc/loadavg"); ok {
		if l1, l5, l15, ok := parseLoadAvg(text); ok {
			cpu["load1"], cpu["load5"], cpu["load15"] = l1, l5, l15
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	var gcLastPauseMs *float64
	if mem.NumGC > 0 {
		pause := float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e6
		gcLastPauseMs = &pause
	}
	memory := map[string]any{
		"processRssBytes":     nil,
		"processPeakRssBytes": nil,
		"threads":             nil,
		"heapAllocBytes":      mem.HeapAlloc,
		"heapSysBytes":        mem.HeapSys,
		"heapObjects":         mem.HeapObjects,
		"goSysBytes":          mem.Sys,
		"nextGcBytes":         mem.NextGC,
		"gcCount":             mem.NumGC,
		"gcPauseTotalMs":      float64(mem.PauseTotalNs) / 1e6,
		"gcLastPauseMs":       gcLastPauseMs,
		"gcCpuFraction":       mem.GCCPUFraction,
		"systemTotalBytes":    nil,
		"systemAvailBytes":    nil,
		"systemUsedPercent":   nil,
		"swapTotalBytes":      nil,
		"swapFreeBytes":       nil,
	}
	if status, ok := readProcFile("/proc/self/status"); ok {
		if v, ok := parseKBField(status, "VmRSS"); ok {
			memory["processRssBytes"] = v
		}
		if v, ok := parseKBField(status, "VmHWM"); ok {
			memory["processPeakRssBytes"] = v
		}
		if v, ok := parseCountField(status, "Threads"); ok {
			memory["threads"] = v
		}
	}
	if info, ok := readProcFile("/proc/meminfo"); ok {
		total, totalOK := parseKBField(info, "MemTotal")
		avail, availOK := parseKBField(info, "MemAvailable")
		memory["systemTotalBytes"] = ptrOrNil(total, totalOK)
		memory["systemAvailBytes"] = ptrOrNil(avail, availOK)
		if totalOK && availOK && total > 0 && avail <= total {
			used := float64(total-avail) / float64(total) * 100
			memory["systemUsedPercent"] = used
		}
		swapTotal, swapTotalOK := parseKBField(info, "SwapTotal")
		swapFree, swapFreeOK := parseKBField(info, "SwapFree")
		memory["swapTotalBytes"] = ptrOrNil(swapTotal, swapTotalOK)
		memory["swapFreeBytes"] = ptrOrNil(swapFree, swapFreeOK)
	}

	players, bots := 0, 0
	if h.seams.LivePlayers != nil {
		for _, p := range h.seams.LivePlayers() {
			if p.Bot {
				bots++
			} else {
				players++
			}
		}
	}

	var info MonitorInfo
	if h.seams.Monitor != nil {
		info = h.seams.Monitor()
	}
	tick := map[string]any{
		"rateMs":     info.TickRateMs,
		"number":     info.TickNumber,
		"samples":    info.TickSamples,
		"avgMs":      info.TickAvgMs,
		"maxMs":      info.TickMaxMs,
		"driftAvgMs": info.TickDriftAvgMs,
		"driftMaxMs": info.TickDriftMaxMs,
		"budgetPct":  nil,
		"topPhases":  info.TopPhases,
		"wired":      h.seams.Monitor != nil,
	}
	if info.TickRateMs > 0 {
		tick["budgetPct"] = info.TickAvgMs / float64(info.TickRateMs) * 100
	}
	if info.TopPhases == nil {
		tick["topPhases"] = []MonitorPhase{}
	}

	return map[string]any{
		"nowUnixMs":     now.UnixMilli(),
		"uptimeSeconds": now.Sub(processStart).Seconds(),
		"pid":           os.Getpid(),
		"goVersion":     runtime.Version(),
		"os":            runtime.GOOS,
		"arch":          runtime.GOARCH,
		"goroutines":    runtime.NumGoroutine(),
		"cpu":           cpu,
		"memory":        memory,
		"players":       players,
		"bots":          bots,
		"npcs":          info.NPCs,
		"tasks":         info.Tasks,
		"tick":          tick,
		"gateway": map[string]any{
			"enabled":     info.GatewayEnabled,
			"port":        info.GatewayPort,
			"connections": info.GatewayConns,
			"js5":         info.GatewayJS5Conns,
			"sessions":    info.GatewaySessions,
			"totalLogins": info.GatewayLogins,
		},
	}
}

func (h *handler) monitorAction(w http.ResponseWriter) error {
	sendJSON(w, 200, h.monitorSnapshot())
	return nil
}
