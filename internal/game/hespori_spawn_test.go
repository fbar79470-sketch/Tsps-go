package game

import (
	"testing"
)

// TestHesporiSpawnVisibleInPrivateArea: an NPC spawned the Hespori way (QueueAddNPC, Visible,
// private-area Enter) must land in a nearby player's LocalNPCs.
func TestHesporiSpawnVisibleInPrivateArea(t *testing.T) {
	w := newTestWorld()
	obs := newVisibilityObserver(t, w, "obs", Location{X: 1246, Y: 10085, Z: 0})
	area := NewPrivateArea([]Boundary{NewBoundary(1216, 1279, 10048, 10111, 0)})
	area.Enter(obs)
	boss := NewNPC(8583, Location{X: 1246, Y: 10086, Z: 0})
	boss.Visible = true
	area.Enter(boss)
	w.QueueAddNPC(boss)
	// Run the world tick so the queue drains and visibility updates.
	w.Process()
	w.Process()
	if !boss.IsRegistered() {
		t.Fatalf("boss not registered after Process (index=%d)", boss.Index)
	}
	t.Logf("boss index=%d registered=%v visible=%v", boss.Index, boss.IsRegistered(), boss.Visible)
	w.RebuildUpdateBuckets()
	w.UpdateLocalNPCs(obs, w.NearbyNPCsForUpdate(obs))
	found := false
	for _, n := range obs.LocalNPCs() {
		if n == boss {
			found = true
		}
		t.Logf("local npc id=%d index=%d", n.ID, n.Index)
	}
	if !found {
		t.Fatalf("boss not in observer LocalNPCs (locals=%d)", len(obs.LocalNPCs()))
	}
}
