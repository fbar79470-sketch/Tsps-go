package main

import (
	"tsps-go/internal/definition"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// NPC spawner wiring (phase 54, see
// internal/plugins/spawnnpc.go): installs the world NPC spawner
// on the Hub, closing over the world and the definition sources
// (npcHitpointsSource / npcDefinitionSource, definitionwiring.go).
// Installed after the definition load (the hitpoints and
// definition sources read the loaded Store) and before the
// engine starts. A nil hub or world installs nothing: Api
// .SpawnNpc then returns nil.
func installNpcSpawner(hub *plugins.Hub, world *game.World, store *definition.Store) {
	if hub == nil || world == nil {
		return
	}
	hp := npcHitpointsSource(store)
	defs := npcDefinitionSource(store)
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		// A negative id spawns nothing (PluginManager
		// .spawnNpc returns null for a non-finite or
		// negative id).
		if id < 0 {
			return nil
		}
		npc := game.NewNPC(id, loc)
		// The spawn-file shape
		// (SpawnNPCsWithHitpointsAndDefinitions,
		// internal/game spawns.go:125-156): visible,
		// hitpoints from the definition clamped to the
		// default, definition set.
		npc.Visible = true
		hitpoints := game.DefaultNPCHitpoints
		if hp != nil {
			if resolved := hp(id); resolved > 0 {
				hitpoints = resolved
			}
		}
		npc.Hitpoints = hitpoints
		if defs != nil {
			if d := defs(id); d != nil {
				npc.SetDefinition(d)
			}
		}
		if owner != nil {
			npc.SetOwner(owner)
			// Owner-scoped spawns never fall back to a
			// global unowned respawn clone
			// (PluginManager.ts:1067-1072).
			npc.SetSkipDefaultRespawn(true)
		}
		// QueueAddNPC: the NPC appears on the NEXT cycle
		// (drainAddNPCs installs the area manager,
		// collision/clipping, and combat identity before
		// the first tick), never instantly.
		world.QueueAddNPC(npc)
		return npc
	})
}
