// Active-regions hooks: the onActiveRegionsUpdated hub family
// (phase 74, region gating). World.refreshActiveRegions emits
// the snapshot after every refresh (World.ts:904,
// PluginManager.emitActiveRegionsUpdated); the plugin API also
// exposes getActiveRegionSnapshot (PluginManager.ts:4640-4644).
// Upstream consumers are the Cabin Fever quest and PlayerBots,
// both unported — the emit and snapshot surface are the parity
// contract they will register against.

package plugins

import (
	"osrs-go-server/internal/game"
)

// ActiveRegionsEvent is the payload of the
// onActiveRegionsUpdated hooks: the snapshot itself, mirroring
// PluginActiveRegionsEvent (PluginTypes.ts, the
// ActiveRegionSnapshot shape).
type ActiveRegionsEvent struct {
	Snapshot game.ActiveRegionSnapshot
}

// OnActiveRegionsUpdated registers an active-regions hook,
// mirroring onActiveRegionsUpdated (PluginTypes.ts:1035).
// Hooks run in registration order on every refresh. A nil
// handler is ignored silently, mirroring the createApi guard.
func (a *Api) OnActiveRegionsUpdated(handler func(*ActiveRegionsEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onActiveRegionsUpdated") {
		return
	}
	a.hub.hooks.addActiveRegionsUpdated(hookEntry[*ActiveRegionsEvent]{pluginName: a.name, handler: func(event *ActiveRegionsEvent) {
		if event == nil {
			return
		}
		handler(event)
	}})
}

// EmitActiveRegionsUpdated runs the onActiveRegionsUpdated
// hooks in registration order. A nil Hub or a Hub without a
// registry runs no hooks.
func (h *Hub) EmitActiveRegionsUpdated(snapshot game.ActiveRegionSnapshot) {
	if h == nil || h.hooks == nil {
		return
	}
	emitHooks(h.Logger(), "active_regions_updated",
		h.hooks.snapshotActiveRegionsUpdated(),
		&ActiveRegionsEvent{Snapshot: snapshot})
}

// GetActiveRegionSnapshot answers the current snapshot through
// the hub's installed source, mirroring the PluginApi
// getActiveRegionSnapshot member (PluginTypes.ts:1365,
// PluginManager.ts:4640-4644: the world snapshot, or the empty
// shape when no world is wired).
func (a *Api) GetActiveRegionSnapshot() game.ActiveRegionSnapshot {
	if a == nil || a.hub == nil || a.hub.activeRegionSnapshotSource == nil {
		return game.ActiveRegionSnapshot{}
	}
	return a.hub.activeRegionSnapshotSource()
}

// SetActiveRegionSnapshotSource installs the snapshot source
// GetActiveRegionSnapshot reads (the world's index). Call once
// at boot, before ticking starts.
func (h *Hub) SetActiveRegionSnapshotSource(source func() game.ActiveRegionSnapshot) {
	if h == nil {
		return
	}
	h.activeRegionSnapshotSource = source
}

// --- hookRegistry storage for the onActiveRegionsUpdated family ---

func (r *hookRegistry) addActiveRegionsUpdated(e hookEntry[*ActiveRegionsEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.activeRegionsUpdated = append(r.activeRegionsUpdated, e)
}

func (r *hookRegistry) snapshotActiveRegionsUpdated() []hookEntry[*ActiveRegionsEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	matched := make([]hookEntry[*ActiveRegionsEvent], len(r.activeRegionsUpdated))
	copy(matched, r.activeRegionsUpdated)
	return matched
}
