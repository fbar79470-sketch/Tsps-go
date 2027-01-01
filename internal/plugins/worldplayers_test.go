package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// TestWorldNPCs pins the Phase 189 gap fix: the world NPC
// list source answers Api.WorldNPCs, nil without one.
func TestWorldNPCs(t *testing.T) {
	hub := NewHub(nil, HubOptions{})
	api := &Api{hub: hub, name: "test"}
	if got := api.WorldNPCs(); got != nil {
		t.Fatalf("WorldNPCs without source = %v, want nil", got)
	}
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200})
	hub.SetWorldNPCsSource(func() []*game.NPC { return []*game.NPC{npc} })
	got := api.WorldNPCs()
	if len(got) != 1 || got[0] != npc {
		t.Fatalf("WorldNPCs = %v, want [npc]", got)
	}
	hub.SetWorldNPCsSource(nil)
	if got := api.WorldNPCs(); got != nil {
		t.Fatalf("WorldNPCs after clear = %v, want nil", got)
	}
}
