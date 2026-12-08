package main

// AgentMcp wiring (Phase 70): installs the MCP seams, the
// tick-start marshal drain, the activity cycle source, the
// rights override consult, and the transports data. The HTTP
// listener starts in Server.Start under AGENT_MCP=1 only.

import (
	"os"
	"path/filepath"

	"tsps-go/internal/cache"
	"tsps-go/internal/content/agentmcp"
	"tsps-go/internal/definition"
	"tsps-go/internal/game"
	"tsps-go/internal/session"
)

// installAgentMcpSeams is called from buildServer once the
// world, adapter, shops, prompts, ground items and login deps
// exist, before the engine starts.
func installAgentMcpSeams(world *game.World, adapter *worldAdapter, loginDeps *session.LoginDeps, tickRateMs, revision int, groundItems *game.GroundItemManager, store *definition.Store, defs *cache.CacheDefinitions, prompts *game.MultiChatboxPrompt, shops *game.ShopManager, replacements *game.MapRegionReplacementManager, regions game.RegionDataSource) {
	var transports *agentmcp.TransportIndex
	raw, err := os.ReadFile(filepath.Join("data", "definitions", "transports.json"))
	if err != nil {
		// Travel tools degrade with useful errors; boot continues.
		transports = nil
	} else if ix, err := agentmcp.ParseTransports(raw); err == nil {
		transports = ix
	}
	agentmcp.SetSeams(agentmcp.Seams{
		World:        world,
		LoginDeps:    loginDeps,
		WorldPort:    adapter,
		TickMs:       tickRateMs,
		Revision:     revision,
		GroundItems:  groundItems,
		Store:        store,
		Defs:         defs,
		Prompts:      prompts,
		Shops:        shops,
		Transports:   transports,
		Replacements: replacements,
		Regions:      regions,
	})
	// Tick start: login activation tasks first (so a login
	// completing this tick is fully activated before MCP
	// marshaled work observes it), then the MCP marshal drain
	// + load wander.
	mcpTickStart := agentmcp.TickStart()
	world.Hooks.TickStart = func(cycle int64) {
		adapter.tickTasks.drain()
		mcpTickStart(cycle)
	}
	game.SetActivityCycleSource(world.ProcessCycle)
}
