package agentmcp

// Perf tools: server_perf, plugin_perf, perf_sample
// (Perf.AgentMcp.js). Reads marshal onto the tick goroutine
// (ServerPerf samples are tick-owned; PluginPerf stats are
// mutex-guarded but read here for a consistent window).

import (
	"encoding/json"
	"math"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// perfMs rounds to 3 decimals (Perf.AgentMcp.js ms()).
func perfMs(v float64) float64 { return math.Round(v*1000) / 1000 }

// serverSummary builds the server_perf result (TS
// serverSummary over ServerPerf.getSummary). Tick only.
func serverSummary(ticks int) map[string]any {
	summary := game.ServerPerfSummary{TopPhases: []game.PerfPhaseSummary{}}
	if rt.seams.World != nil {
		summary = rt.seams.World.Perf().Summary(ticks)
	}
	phases := make([]any, 0, len(summary.TopPhases))
	for _, phase := range summary.TopPhases {
		phases = append(phases, map[string]any{
			"name":    phase.Name,
			"totalMs": perfMs(phase.TotalMs),
			"avgMs":   perfMs(phase.AvgMs),
			"maxMs":   perfMs(phase.MaxMs),
		})
	}
	return map[string]any{
		"ticks":          summary.Ticks,
		"avgTickMs":      perfMs(summary.AvgTickMs),
		"maxTickMs":      perfMs(summary.MaxTickMs),
		"avgDriftMs":     perfMs(summary.AvgDriftMs),
		"maxDriftMs":     perfMs(summary.MaxDriftMs),
		"lastTickNumber": summary.LastTickNumber,
		"lastPlayers":    summary.LastPlayers,
		"lastNpcs":       summary.LastNpcs,
		"lastTasks":      summary.LastTasks,
		"topPhases":      phases,
	}
}

// pluginRows builds the plugin_perf rows (TS pluginRows over
// PluginPerf.snapshot).
func pluginRows(limit int) []any {
	var snapshot []plugins.PluginPerfRow
	if rt.api != nil {
		snapshot = rt.api.PluginPerfSnapshot(limit)
	}
	rows := make([]any, 0, len(snapshot))
	for _, row := range snapshot {
		rows = append(rows, map[string]any{
			"pluginName":      row.PluginName,
			"calls":           row.Calls,
			"errors":          row.Errors,
			"totalMs":         perfMs(row.TotalMs),
			"avgMs":           perfMs(row.AvgMs),
			"maxMs":           perfMs(row.MaxMs),
			"maxEventName":    row.MaxEventName,
			"maxHandlerName":  row.MaxHandlerName,
			"topEventName":    row.TopEventName,
			"topEventCalls":   row.TopEventCalls,
			"topEventTotalMs": perfMs(row.TopEventTotalMs),
			"topEventAvgMs":   perfMs(row.TopEventAvgMs),
			"topEventP95Ms":   perfMs(row.TopEventP95Ms),
		})
	}
	return rows
}

func registerPerfTools(s *Server) {
	tool(s, "server_perf",
		"Game tick timings over the last N ticks: average/max tick and drift, plus the 20 most expensive phases (e.g. area, npc_aggression, combat.process.can_attack). Always collected.",
		schemaObject(map[string]any{
			"ticks": schemaInt("Ticks to summarize (default 60)", intPtr(1), intPtr(300)),
		}),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Ticks *int `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			ticks := 60
			if args.Ticks != nil {
				ticks = *args.Ticks
			}
			return valueOnTick(func() (any, error) {
				return serverSummary(ticks), nil
			})
		})

	tool(s, "plugin_perf",
		"Per-plugin hook and area timings since the last reset, most expensive first. Only collected while profiling is on (it adds a little overhead): turn it on, let the server run, then read.",
		schemaObject(map[string]any{
			"profiling": schemaEnum("Start or stop collecting; omit to leave it as is", "on", "off"),
			"reset":     schemaBool("Clear collected stats before reading"),
			"limit":     schemaInt("Plugins to return (default 15)", intPtr(1), intPtr(50)),
		}),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Profiling string `json:"profiling"`
				Reset     bool   `json:"reset"`
				Limit     *int   `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			limit := 15
			if args.Limit != nil {
				limit = *args.Limit
			}
			return valueOnTick(func() (any, error) {
				if rt.api != nil {
					if args.Profiling != "" {
						rt.api.SetPluginPerfEnabled(args.Profiling == "on")
					}
					if args.Reset {
						rt.api.ResetPluginPerf()
					}
				}
				profiling := false
				if rt.api != nil {
					profiling = rt.api.PluginPerfEnabled()
				}
				return map[string]any{
					"profiling": profiling,
					"plugins":   pluginRows(limit),
				}, nil
			})
		})

	tool(s, "perf_sample",
		"One before/after measurement: clears plugin stats, profiles for `seconds`, then returns server tick timings and per-plugin timings for exactly that window, with the player count. Run it once before a change and once after, under the same load_spawn load.",
		schemaObject(map[string]any{
			"seconds": schemaInt("Sample window in seconds (default 30)", intPtr(5), intPtr(180)),
			"limit":   schemaInt("Plugins to return (default 15)", intPtr(1), intPtr(50)),
		}),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Seconds *int `json:"seconds"`
				Limit   *int `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			seconds := 30
			if args.Seconds != nil {
				seconds = *args.Seconds
			}
			limit := 15
			if args.Limit != nil {
				limit = *args.Limit
			}
			wasProfiling := false
			if rt.api != nil {
				wasProfiling = rt.api.PluginPerfEnabled()
				rt.api.SetPluginPerfEnabled(true)
				rt.api.ResetPluginPerf()
			}
			time.Sleep(time.Duration(seconds) * time.Second)
			result, err := valueOnTick(func() (any, error) {
				tickMs := rt.seams.TickMs
				if tickMs <= 0 {
					tickMs = 600
				}
				playersOnline := 0
				if rt.seams.World != nil {
					playersOnline = rt.seams.World.Players().Len()
				}
				return map[string]any{
					"seconds":       seconds,
					"playersOnline": playersOnline,
					"loadPlayers":   rt.loadPlayerCount(),
					"server":        serverSummary(int(math.Round(float64(seconds*1000) / float64(tickMs)))),
					"plugins":       pluginRows(limit),
				}, nil
			})
			if rt.api != nil && !wasProfiling {
				rt.api.SetPluginPerfEnabled(false)
			}
			return result, err
		})
}
