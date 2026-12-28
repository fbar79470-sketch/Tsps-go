package worldadmin

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestParseSystemCPU(t *testing.T) {
	stat := "cpu  100 0 50 800 50 0 0 0 0 0\ncpu0 50 0 25 400 25 0 0 0 0 0\nintr 123\n"
	total, idle, ok := parseSystemCPU(stat)
	if !ok || total != 1000 || idle != 850 {
		t.Errorf("parseSystemCPU = %d, %d, %v; want 1000, 850, true", total, idle, ok)
	}
	if _, _, ok := parseSystemCPU("cpu0 1 2 3 4 5\n"); ok {
		t.Error("per-core only stat parsed as aggregate")
	}
	if _, _, ok := parseSystemCPU("cpu a b c d e\n"); ok {
		t.Error("garbage cpu line parsed")
	}
}

func TestParseSelfCPUTicks(t *testing.T) {
	// comm with spaces and parens; utime=field14, stime=field15.
	stat := "1234 (tsps (server) x) S 1 2 3 4 5 6 7 8 9 10 300 100 0 0\n"
	ticks, ok := parseSelfCPUTicks(stat)
	if !ok || ticks != 400 {
		t.Errorf("parseSelfCPUTicks = %d, %v; want 400, true", ticks, ok)
	}
	if _, ok := parseSelfCPUTicks("no parens here"); ok {
		t.Error("stat without comm parsed")
	}
	if _, ok := parseSelfCPUTicks("1 (x) S 1 2"); ok {
		t.Error("short stat parsed")
	}
}

func TestParseProcFields(t *testing.T) {
	status := "Name:\tserver\nVmHWM:\t  204800 kB\nVmRSS:\t  102400 kB\nThreads:\t23\n"
	if v, ok := parseKBField(status, "VmRSS"); !ok || v != 102400*1024 {
		t.Errorf("VmRSS = %d, %v", v, ok)
	}
	if v, ok := parseKBField(status, "VmHWM"); !ok || v != 204800*1024 {
		t.Errorf("VmHWM = %d, %v", v, ok)
	}
	if _, ok := parseKBField(status, "VmSwap"); ok {
		t.Error("absent field parsed")
	}
	if v, ok := parseCountField(status, "Threads"); !ok || v != 23 {
		t.Errorf("Threads = %d, %v", v, ok)
	}
	meminfo := "MemTotal:       16384000 kB\nMemAvailable:    8192000 kB\nSwapTotal:       2097152 kB\nSwapFree:        2097152 kB\n"
	if v, ok := parseKBField(meminfo, "MemTotal"); !ok || v != 16384000*1024 {
		t.Errorf("MemTotal = %d, %v", v, ok)
	}
	l1, l5, l15, ok := parseLoadAvg("0.52 0.58 0.59 2/1234 5678\n")
	if !ok || l1 != 0.52 || l5 != 0.58 || l15 != 0.59 {
		t.Errorf("loadavg = %v %v %v %v", l1, l5, l15, ok)
	}
	if _, _, _, ok := parseLoadAvg("junk\n"); ok {
		t.Error("junk loadavg parsed")
	}
}

func TestCPUSamplerDelta(t *testing.T) {
	s := &cpuSampler{}
	t0 := time.Unix(1000, 0)
	// First sample: no previous reading, both null.
	proc, sys := s.sample(cpuReadings{procTicks: 1000, procOK: true, sysTotal: 10000, sysIdle: 8000, sysOK: true}, t0, 4)
	if proc != nil || sys != nil {
		t.Errorf("first sample = %v, %v; want nil, nil", proc, sys)
	}
	// 2s later: process burned 100 ticks = 1 CPU-second over 2s on
	// 4 cores = 12.5% of capacity. System: 1000 jiffies total,
	// 600 idle = 40% busy.
	proc, sys = s.sample(cpuReadings{procTicks: 1100, procOK: true, sysTotal: 11000, sysIdle: 8600, sysOK: true}, t0.Add(2*time.Second), 4)
	if proc == nil || math.Abs(*proc-12.5) > 0.001 {
		t.Errorf("proc pct = %v; want 12.5", proc)
	}
	if sys == nil || math.Abs(*sys-40) > 0.001 {
		t.Errorf("sys pct = %v; want 40", sys)
	}
	// Counter reset (reboot/new process): null, not negative.
	proc, sys = s.sample(cpuReadings{procTicks: 10, procOK: true, sysTotal: 100, sysIdle: 90, sysOK: true}, t0.Add(4*time.Second), 4)
	if proc != nil || sys != nil {
		t.Errorf("reset sample = %v, %v; want nil, nil", proc, sys)
	}
	// Unreadable counters stay null and do not poison the next delta.
	proc, sys = s.sample(cpuReadings{}, t0.Add(6*time.Second), 4)
	if proc != nil || sys != nil {
		t.Errorf("empty sample = %v, %v; want nil, nil", proc, sys)
	}
}

func TestMonitorEndpoint(t *testing.T) {
	f := newFixture(t)
	if rec := f.request(t, "GET", "/api/monitor", "", "", false); rec.Code != 401 {
		t.Errorf("no token monitor = %d, want 401", rec.Code)
	}
	if rec := f.request(t, "POST", "/api/monitor", "{}", "application/json", true); rec.Code != 405 {
		t.Errorf("POST monitor = %d, want 405", rec.Code)
	}
	rec := f.request(t, "GET", "/api/monitor", "", "", true)
	if rec.Code != 200 {
		t.Fatalf("monitor = %d: %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	// Fixture live players: Alice + Botty.
	if body["players"] != float64(1) || body["bots"] != float64(1) {
		t.Errorf("players/bots = %v/%v, want 1/1", body["players"], body["bots"])
	}
	if g, _ := body["goroutines"].(float64); g < 1 {
		t.Errorf("goroutines = %v", body["goroutines"])
	}
	if up, _ := body["uptimeSeconds"].(float64); up < 0 {
		t.Errorf("uptimeSeconds = %v", body["uptimeSeconds"])
	}
	cpu, _ := body["cpu"].(map[string]any)
	if cpu == nil || cpu["cores"] == nil {
		t.Errorf("cpu section = %v", body["cpu"])
	}
	mem, _ := body["memory"].(map[string]any)
	if mem == nil {
		t.Fatalf("memory section missing: %v", body)
	}
	if heap, _ := mem["heapAllocBytes"].(float64); heap <= 0 {
		t.Errorf("heapAllocBytes = %v", mem["heapAllocBytes"])
	}
	// Nil Monitor seam: tick/gateway degrade to zero/wired=false,
	// runtime data still present.
	tick, _ := body["tick"].(map[string]any)
	if tick == nil || tick["wired"] != false {
		t.Errorf("tick section = %v, want wired=false", body["tick"])
	}
	gw, _ := body["gateway"].(map[string]any)
	if gw == nil || gw["enabled"] != false {
		t.Errorf("gateway section = %v, want enabled=false", body["gateway"])
	}
}

func TestMonitorEndpointWired(t *testing.T) {
	f := newFixture(t)
	// Rebuild the handler with a Monitor seam, as cmd/server does.
	seams := Seams{
		DefinitionsDir: f.defsDir,
		ImportedDir:    f.importDir,
		LivePlayers:    func() []LivePlayer { return f.live },
		Monitor: func() MonitorInfo {
			return MonitorInfo{
				TickRateMs: 600, TickNumber: 12345, TickSamples: 100,
				TickAvgMs: 12, TickMaxMs: 40, TickDriftAvgMs: 1, TickDriftMaxMs: 5,
				NPCs: 321, Tasks: 7,
				TopPhases:       []MonitorPhase{{Name: "players", AvgMs: 8, MaxMs: 30}},
				GatewayEnabled:  true,
				GatewayPort:     43594,
				GatewayConns:    3,
				GatewayJS5Conns: 1,
				GatewaySessions: 2,
				GatewayLogins:   9,
			}
		},
	}
	f.handler = NewHandler(seams, Access{Port: 49600, Host: "127.0.0.1", Loopback: true, Token: testToken, TokenSource: "env"})
	rec := f.request(t, "GET", "/api/monitor", "", "", true)
	if rec.Code != 200 {
		t.Fatalf("monitor = %d: %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["npcs"] != float64(321) || body["tasks"] != float64(7) {
		t.Errorf("npcs/tasks = %v/%v", body["npcs"], body["tasks"])
	}
	tick, _ := body["tick"].(map[string]any)
	if tick["wired"] != true || tick["number"] != float64(12345) {
		t.Errorf("tick = %v", tick)
	}
	if budget, _ := tick["budgetPct"].(float64); math.Abs(budget-2) > 0.001 {
		t.Errorf("budgetPct = %v, want 2 (12ms of 600ms)", tick["budgetPct"])
	}
	phases, _ := tick["topPhases"].([]any)
	if len(phases) != 1 {
		t.Errorf("topPhases = %v", tick["topPhases"])
	}
	gw, _ := body["gateway"].(map[string]any)
	if gw["enabled"] != true || gw["sessions"] != float64(2) || gw["js5"] != float64(1) {
		t.Errorf("gateway = %v", gw)
	}
}

func TestPanelHasMonitorTab(t *testing.T) {
	if !strings.Contains(string(panelHTML), `data-tab="monitor"`) ||
		!strings.Contains(string(panelHTML), `id="monitor"`) {
		t.Error("panel.html missing Monitor tab/section")
	}
	if !strings.Contains(string(panelJS), "/api/monitor") ||
		!strings.Contains(string(panelJS), "startMonitor") {
		t.Error("panel.js missing monitor polling")
	}
}
