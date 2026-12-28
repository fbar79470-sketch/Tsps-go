package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// NPC spawner wiring (phase 54, see
// internal/plugins/spawnnpc.go): installs the world NPC spawner
// on the Hub, closing over the world and the definition sources
// (npcHitpointsSource / npcDefinitionSource, definitionwiring.go),
// plus its pair, the world NPC remover (phase 64, see
// internal/plugins/removenpc.go). Installed after the
// definition load (the hitpoints and definition sources read
// the loaded Store) and before the engine starts. A nil hub
// or world installs nothing: Api.SpawnNpc then returns nil
// and Api.RemoveNpc returns false.
func installNpcSpawner(hub *plugins.Hub, world *game.World, store *definition.Store) {
	if hub == nil || world == nil {
		return
	}
	// The remover (PluginManager.removeNpc,
	// PluginManager.ts:1084-1100): mark the NPC to skip the
	// default respawn, then queue its removal — the NPC
	// leaves on the next cycle (World.QueueRemoveNPC
	// ignores unknown indices and duplicates). True means
	// the removal was handed to the world.
	hub.SetNpcRemover(func(npc *game.NPC) bool {
		if npc == nil {
			return false
		}
		npc.SetSkipDefaultRespawn(true)
		world.QueueRemoveNPC(npc.Index)
		return true
	})
	hp := npcHitpointsSource(store)
	defs := npcDefinitionSource(store)
	// The ::npc validation resolver (Phase 67): the Store's
	// spawn-info facts through the player's session vars,
	// mirroring objectDefinitionResolver's reader shape.
	if store != nil {
		hub.SetNpcSpawnInfoResolver(func(id int, player *game.Player) (string, bool, bool) {
			var reader cache.VarReader
			if vars := sessionVarsReader(player); vars != nil {
				reader = objectVarReader{vars: vars}
			}
			return store.NPCSpawnInfo(id, reader)
		})
	}
	// Thrall summons (Phase 63) spawn through the same
	// definition sources so production thralls carry real
	// definitions (attack animations, hitpoints).
	world.InstallThrallWiring(hp, defs)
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
			// Hand the owner's private area to the NPC:
			// the AreaManager resolves areas spatially,
			// but a templated instance area is never
			// registered there (allocateHouse creates the
			// TIA without registering it), so an NPC
			// spawned at instance tiles would keep a nil
			// area and UpdateLocalNPCs' syncAreaOf check
			// would filter it out of every player's local
			// list forever — a hired servant spawned in a
			// house never appeared (found live
			// 2026-11-30). This mirrors tia.Enter, which
			// hands the same area to the entering player.
			// The area sticks: the TIA's boundaries cover
			// its tiles, and the unregistered area is never
			// re-resolved away by AreaManager.Process.
			if pa := owner.PrivateArea(); pa != nil {
				pa.Add(npc)
			}
		}
		// QueueAddNPC: the NPC appears on the NEXT cycle
		// (drainAddNPCs installs the area manager,
		// collision/clipping, and combat identity before
		// the first tick), never instantly.
		world.QueueAddNPC(npc)
		return npc
	})
}
