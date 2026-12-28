package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Ground-item manager seam tests: the Hub install seam
// and Api accessor in groundmanager.go. Fixtures only.

func TestGetItemOnGroundManagerDelegatesToInstalled(t *testing.T) {
	h, _ := newTestHub()
	manager := game.NewGroundItemManager(game.GroundItemManagerConfig{})
	h.SetItemOnGroundManager(manager)
	if got := newApi(h, "P").GetItemOnGroundManager(); got != manager {
		t.Fatalf("GetItemOnGroundManager = %v, want the installed manager", got)
	}
	if got := h.ItemOnGroundManager(); got != manager {
		t.Fatalf("Hub.ItemOnGroundManager = %v, want the installed manager", got)
	}
	// Installing nil clears it.
	h.SetItemOnGroundManager(nil)
	if got := newApi(h, "P").GetItemOnGroundManager(); got != nil {
		t.Fatalf("cleared GetItemOnGroundManager = %v, want nil", got)
	}
}

func TestGetItemOnGroundManagerNilSeamSafety(t *testing.T) {
	h, _ := newTestHub()
	if got := newApi(h, "P").GetItemOnGroundManager(); got != nil {
		t.Fatalf("uninstalled GetItemOnGroundManager = %v, want nil", got)
	}
	var api *Api
	if got := api.GetItemOnGroundManager(); got != nil {
		t.Fatalf("nil Api GetItemOnGroundManager = %v, want nil", got)
	}
	var hub *Hub
	hub.SetItemOnGroundManager(nil)
	if got := hub.ItemOnGroundManager(); got != nil {
		t.Fatalf("nil Hub ItemOnGroundManager = %v, want nil", got)
	}
}
