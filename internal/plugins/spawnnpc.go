// NPC spawning: the Go form of PluginApi.spawnNpc
// (PluginTypes.ts:1024) and PluginManager.spawnNpc
// (PluginManager.ts:1034-1082), installed as a Hub seam by the
// coordinator (the TaskManager precedent, skills.go): the
// spawner closes over the world and the definition sources, so
// content calls Api.SpawnNpc without naming them.
//
// The Go shape is positional — SpawnNpc(id, loc, owner) —
// where TS takes a PluginNpcSpawnDefinition object
// (PluginTypes.ts:298-317). The fields the positional shape
// cannot carry are NOT carried: wanderRadius, face, ownerOnly,
// unique, and the plugin spawn lineage. Content that needs
// them sets them on the returned NPC directly
// (MovementCoordinator().SetRadius, SetFace, SetOwnerOnly;
// unique-key claiming has no Go form yet). The spawner itself
// mirrors the rest of the TS spawn: an id below 0 returns nil
// (TS returns null for a non-finite or negative id); the NPC is
// built like a spawn-file NPC (Visible, hitpoints from the
// definition clamped to DefaultNPCHitpoints, definition set —
// the SpawnNPCsWithHitpointsAndDefinitions shape,
// internal/game spawns.go:125-156); an owner is set, and an
// owned spawn never falls back to a global unowned respawn
// clone (SetSkipDefaultRespawn, PluginManager.ts:1067-1072).
// The NPC joins the world through World.QueueAddNPC, so it
// appears on the NEXT cycle (drainAddNPCs installs the area
// manager, collision/clipping, and combat identity before the
// first tick), syncing like a normal NPC — never instantly.
//
// Attack hookup is content-side, through the returned *game.NPC
// (GetCombat().Attack).

package plugins

import (
	"osrs-go-server/internal/game"
)

func (r *hookRegistry) setNpcSpawner(fn func(id int, loc game.Location, owner *game.Player) *game.NPC) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.npcSpawner = fn
}

func (r *hookRegistry) installedNpcSpawner() func(id int, loc game.Location, owner *game.Player) *game.NPC {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.npcSpawner
}

// SetNpcSpawner installs the world NPC spawner on the Hub. A nil
// Hub or a Hub without a registry is a no-op. The coordinator
// installs it once, after the definitions load and before the
// engine starts; installing a nil spawner clears it.
func (h *Hub) SetNpcSpawner(fn func(id int, loc game.Location, owner *game.Player) *game.NPC) {
	if h == nil || h.hooks == nil {
		return
	}
	h.hooks.setNpcSpawner(fn)
}

// NpcSpawner returns the installed world NPC spawner, or nil
// when none is installed (or the Hub is nil). It mirrors
// Hub.TaskManager: the read half of the install seam, for the
// coordinator and tests.
func (h *Hub) NpcSpawner() func(id int, loc game.Location, owner *game.Player) *game.NPC {
	if h == nil || h.hooks == nil {
		return nil
	}
	return h.hooks.installedNpcSpawner()
}

// SpawnNpc spawns an NPC from a plugin, mirroring
// PluginApi.spawnNpc (PluginTypes.ts:1024). It delegates to
// the spawner the coordinator installed (Hub.SetNpcSpawner)
// and returns nil when none is installed. The returned NPC is
// the live world NPC: content attacks with it through
// GetCombat().Attack, and sets wander radius, facing, or
// owner-only scope on it directly.
func (a *Api) SpawnNpc(id int, loc game.Location, owner *game.Player) *game.NPC {
	if a == nil || a.hub == nil {
		return nil
	}
	spawner := a.hub.NpcSpawner()
	if spawner == nil {
		return nil
	}
	return spawner(id, loc, owner)
}

// NpcSpawnInfoResolver answers the ::npc command's
// validation facts for one NPC id as one player sees them
// (validateNpcSpawn + the model-visibility check,
// AdminCommands.plugin.js:302-308,352-354): ok reports
// whether the cache carries the definition
// (CacheDefinitions.hasDefinition("npc", id)); name is the
// base definition's name for the success message;
// hasModel reports whether the per-player resolved form
// has model ids. Installed by the coordinator from the
// definition Store (Store.NPCSpawnInfo).
type NpcSpawnInfoResolver func(id int, player *game.Player) (name string, hasModel bool, ok bool)

func (r *hookRegistry) setNpcSpawnInfoResolver(fn NpcSpawnInfoResolver) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.npcSpawnInfoResolver = fn
}

func (r *hookRegistry) installedNpcSpawnInfoResolver() NpcSpawnInfoResolver {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.npcSpawnInfoResolver
}

// SetNpcSpawnInfoResolver installs the ::npc validation
// resolver on the Hub. A nil Hub or a Hub without a
// registry is a no-op; installing nil clears it.
func (h *Hub) SetNpcSpawnInfoResolver(fn NpcSpawnInfoResolver) {
	if h == nil || h.hooks == nil {
		return
	}
	h.hooks.setNpcSpawnInfoResolver(fn)
}

// NpcSpawnInfo answers the ::npc validation facts through
// the installed resolver. With no resolver installed it
// reports not-ok, so the command refuses exactly as an
// unloaded world would.
func (a *Api) NpcSpawnInfo(id int, player *game.Player) (string, bool, bool) {
	if a == nil || a.hub == nil || a.hub.hooks == nil {
		return "", false, false
	}
	resolver := a.hub.hooks.installedNpcSpawnInfoResolver()
	if resolver == nil {
		return "", false, false
	}
	return resolver(id, player)
}
