package main

import (
	"testing"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// NPC-spawner wiring tests (phase 54): the production spawner
// builds a spawn-shaped NPC (visible, default hitpoints from
// the store-less sources, owner set) and queues it onto the
// world, where the next cycle drains it like a normal NPC.
func TestInstallNpcSpawnerQueuesAndDrains(t *testing.T) {
	world := game.NewWorld(game.Location{X: 3000, Y: 3000})
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name:     "SpawnProbe",
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()
	// Store-less sources: the default hitpoints shape, no
	// definition (the store-backed path shares
	// npcHitpointsSource with the spawn-file loader).
	installNpcSpawner(hub, world, nil)
	if api == nil {
		t.Fatal("plugin Register never ran")
	}
	owner := game.NewPlayer("owner", game.Location{X: 3000, Y: 3000})
	npc := api.SpawnNpc(100, game.Location{X: 3001, Y: 3000, Z: 0}, owner)
	if npc == nil {
		t.Fatal("SpawnNpc returned nil")
	}
	if !npc.Visible || npc.Hitpoints != game.DefaultNPCHitpoints {
		t.Fatalf("spawned NPC visible=%v hp=%d, want true/%d", npc.Visible, npc.Hitpoints, game.DefaultNPCHitpoints)
	}
	if npc.Owner() != owner {
		t.Fatalf("spawned NPC owner = %v, want the owner", npc.Owner())
	}
	// Not yet in the world: QueueAddNPC drains on the next cycle.
	if npc.IsRegistered() {
		t.Fatal("spawned NPC must not be registered before the next cycle")
	}
	world.Process()
	if !npc.IsRegistered() {
		t.Fatal("spawned NPC must be registered after one world cycle")
	}
	drained, ok := world.NPCs().Get(npc.GetIndex())
	if !ok || drained != npc {
		t.Fatalf("drained NPC = %v/%v, want the spawned NPC", drained, ok)
	}
	if !drained.Visible || drained.Hitpoints <= 0 {
		t.Fatalf("drained NPC visible=%v hp=%d, want true/>0", drained.Visible, drained.Hitpoints)
	}
	// A negative id spawns nothing (PluginManager.ts:1035-1037).
	if got := api.SpawnNpc(-1, game.Location{X: 3001, Y: 3000, Z: 0}, nil); got != nil {
		t.Fatalf("negative id SpawnNpc = %v, want nil", got)
	}
	// A nil hub or world installs nothing.
	installNpcSpawner(nil, world, nil)
	installNpcSpawner(hub, nil, nil)
}
