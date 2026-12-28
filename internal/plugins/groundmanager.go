package plugins

// Ground-item manager access: the Go form of
// PluginApi.getItemOnGroundManager (PluginTypes.ts) and
// its createApi accessor, installed as a Hub seam by the
// coordinator, mirroring the object-manager seam
// (objects.go GetObjectManager): the manager closes over
// the world, so content calls Api.GetItemOnGroundManager
// without naming it. First user: Death Plateau's
// stone-ball puzzle, whose placed balls are owner-only
// ground items synced per player (registerNonGlobals /
// getGroundItem / deregister upstream).

import (
	"osrs-go-server/internal/game"
)

func (r *hookRegistry) setItemOnGroundManager(manager *game.GroundItemManager) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.itemOnGroundManager = manager
}

func (r *hookRegistry) installedItemOnGroundManager() *game.GroundItemManager {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.itemOnGroundManager
}

// SetItemOnGroundManager installs the world's ground-item
// manager on the Hub. A nil Hub or a Hub without a
// registry is a no-op. The coordinator installs it once,
// before the engine starts; installing nil clears it.
func (h *Hub) SetItemOnGroundManager(manager *game.GroundItemManager) {
	if h == nil || h.hooks == nil {
		return
	}
	h.hooks.setItemOnGroundManager(manager)
}

// ItemOnGroundManager returns the installed ground-item
// manager, or nil when none is installed (or the Hub is
// nil): the read half of the install seam, for the
// coordinator and tests.
func (h *Hub) ItemOnGroundManager() *game.GroundItemManager {
	if h == nil || h.hooks == nil {
		return nil
	}
	return h.hooks.installedItemOnGroundManager()
}

// GetItemOnGroundManager returns the installed
// ground-item manager, mirroring the PluginApi
// getItemOnGroundManager member, or nil when the
// coordinator has not installed it. A nil Api or a nil
// hub yields nil. This is a read, not a registration: it
// has no load-phase gate.
func (a *Api) GetItemOnGroundManager() *game.GroundItemManager {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.ItemOnGroundManager()
}
