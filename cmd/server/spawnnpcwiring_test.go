package main

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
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

// Bug 6 regression (found live 2026-11-30): a hired servant
// spawned in a house never appeared in the owner's NPC sync.
// The NPC's PrivateArea stayed nil, so UpdateLocalNPCs'
// syncAreaOf check filtered it out forever. The AreaManager
// resolves areas spatially, but a templated instance area is
// never registered there, so nothing standing at instance
// tiles resolves to it — the spawner must hand the owner's
// private area to an owner-spawned NPC, and the area must
// survive the NPC's own ticks (the TIA's boundaries cover its
// tiles, so AreaManager.Process keeps a pre-set area).
func TestInstallNpcSpawnerHandsOwnerPrivateAreaToNpc(t *testing.T) {
	world := game.NewWorld(game.Location{X: 3000, Y: 3000})
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name:     "SpawnProbe",
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()
	installNpcSpawner(hub, world, nil)
	if api == nil {
		t.Fatal("plugin Register never ran")
	}
	tia := game.NewTemplatedInstanceArea(2, 2)
	owner := game.NewPlayer("owner", game.Location{X: tia.GetBaseX() + 1, Y: tia.GetBaseY() + 1, Z: 0})
	tia.Add(owner)
	if owner.PrivateArea() == nil {
		t.Fatal("owner has no private area after TIA Add")
	}
	loc := game.Location{X: tia.GetBaseX() + 1, Y: tia.GetBaseY() + 1, Z: 0}
	npc := api.SpawnNpc(100, loc, owner)
	if npc == nil {
		t.Fatal("SpawnNpc returned nil")
	}
	if npc.PrivateArea() != owner.PrivateArea() {
		t.Fatalf("spawned NPC private area = %v, want the owner's %v", npc.PrivateArea(), owner.PrivateArea())
	}
	for i := 0; i < 3; i++ {
		world.Process()
	}
	if !npc.IsRegistered() {
		t.Fatal("spawned NPC must be registered after world cycles")
	}
	if npc.PrivateArea() != owner.PrivateArea() {
		t.Fatalf("spawned NPC private area after 3 cycles = %v, want the owner's %v", npc.PrivateArea(), owner.PrivateArea())
	}
}

// NPC-remover wiring tests (phase 64): the production
// remover queues a registered NPC's removal, and the next
// world cycle drains it out of the world.
func TestInstallNpcRemoverQueuesAndDrains(t *testing.T) {
	world := game.NewWorld(game.Location{X: 3000, Y: 3000})
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name:     "RemoveProbe",
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()
	installNpcSpawner(hub, world, nil)
	if api == nil {
		t.Fatal("plugin Register never ran")
	}
	if hub.NpcRemover() == nil {
		t.Fatal("installNpcSpawner must install the remover alongside the spawner")
	}
	npc := api.SpawnNpc(100, game.Location{X: 3001, Y: 3000, Z: 0}, nil)
	if npc == nil {
		t.Fatal("SpawnNpc returned nil")
	}
	world.Process()
	if !npc.IsRegistered() {
		t.Fatal("spawned NPC must be registered after one world cycle")
	}
	if !api.RemoveNpc(npc) {
		t.Fatal("RemoveNpc = false, want the removal queued")
	}
	// Still registered until the removal queue drains.
	if !npc.IsRegistered() {
		t.Fatal("NPC left before the removal queue drained")
	}
	world.Process()
	if npc.IsRegistered() {
		t.Fatal("NPC still registered after the removal drained")
	}
	if _, ok := world.NPCs().Get(npc.GetIndex()); ok {
		t.Fatal("NPC still in the world list after removal")
	}
	// Removing again still hands the request to the world
	// (QueueRemoveNPC ignores the unknown index).
	if !api.RemoveNpc(npc) {
		t.Fatal("second RemoveNpc = false, want true (queued, then ignored by the world)")
	}
	// A nil NPC is refused by the seam itself.
	if api.RemoveNpc(nil) {
		t.Fatal("RemoveNpc(nil) = true, want false")
	}
}
