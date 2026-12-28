// NPC removal: the Go form of PluginApi.removeNpc
// (PluginTypes.ts:1025) and PluginManager.removeNpc
// (PluginManager.ts:1084-1100), installed as a Hub seam by
// the coordinator, mirroring the NPC spawner seam
// (spawnnpc.go): the remover closes over the world, so
// content calls Api.RemoveNpc without naming it.
//
// TS removeNpc marks the NPC __skipDefaultRespawn (a
// removed plugin NPC never falls back to a global unowned
// respawn clone), splices it out of the world's add queue
// when it is still queued there, and removes it from the
// world when registered. The Go remover the coordinator
// installs (cmd/server/spawnnpcwiring.go) sets
// SetSkipDefaultRespawn and queues the removal through
// World.QueueRemoveNPC, so a registered NPC leaves on the
// NEXT cycle like every other queued removal (TS removes
// immediately; Go's queue is the world's one removal
// path). One TS term
// has no Go form yet: the add-queue splice. Go's world
// exposes no unqueue for a not-yet-drained add, so removing
// an NPC in the same tick it was spawned (before
// drainAddNPCs registers it) queues nothing and the NPC
// still appears; removing it from the next cycle on works.
// Content that expires NPCs on a timer (BarbarianPyres'
// spirit, 300 ticks) is unaffected.

package plugins

import (
	"osrs-go-server/internal/game"
)

func (r *hookRegistry) setNpcRemover(fn func(npc *game.NPC) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.npcRemover = fn
}

func (r *hookRegistry) installedNpcRemover() func(npc *game.NPC) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.npcRemover
}

// SetNpcRemover installs the world NPC remover on the Hub.
// A nil Hub or a Hub without a registry is a no-op. The
// coordinator installs it once, next to the spawner and
// before the engine starts; installing a nil remover
// clears it.
func (h *Hub) SetNpcRemover(fn func(npc *game.NPC) bool) {
	if h == nil || h.hooks == nil {
		return
	}
	h.hooks.setNpcRemover(fn)
}

// NpcRemover returns the installed world NPC remover, or
// nil when none is installed (or the Hub is nil). It
// mirrors Hub.NpcSpawner: the read half of the install
// seam, for the coordinator and tests.
func (h *Hub) NpcRemover() func(npc *game.NPC) bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	return h.hooks.installedNpcRemover()
}

// RemoveNpc removes an NPC from the world, mirroring
// PluginApi.removeNpc (PluginTypes.ts:1025). It delegates
// to the remover the coordinator installed
// (Hub.SetNpcRemover) and reports whether the removal was
// handed to the world: false when the NPC is nil (TS
// removeNpc returns early on a falsy npc,
// PluginManager.ts:1086-1088), when no remover is
// installed, or when the remover itself refuses. TS
// removeNpc returns void; the bool is the Go form of
// "the seam answered", so content can tell a queued
// removal from an unwired one instead of assuming.
func (a *Api) RemoveNpc(npc *game.NPC) bool {
	if a == nil || a.hub == nil || npc == nil {
		return false
	}
	remover := a.hub.NpcRemover()
	if remover == nil {
		return false
	}
	return remover(npc)
}
