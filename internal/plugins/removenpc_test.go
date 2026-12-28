package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// NPC-removal seam tests: the Hub install seam and Api
// method in removenpc.go, grounded in
// PluginManager.removeNpc (PluginManager.ts:1084-1100)
// and PluginTypes.ts (removeNpc 1025). Fixtures only: the
// fake remover stands in for the coordinator's
// world-backed remover.

func TestRemoveNpcDelegatesToInstalledRemover(t *testing.T) {
	h, _ := newTestHub()
	var seen *game.NPC
	h.SetNpcRemover(func(npc *game.NPC) bool {
		seen = npc
		return true
	})
	api := newApi(h, "P")
	npc := game.NewNPC(5566, game.Location{X: 2503, Y: 3498, Z: 0})
	if !api.RemoveNpc(npc) {
		t.Fatal("RemoveNpc = false, want the remover's true")
	}
	if seen != npc {
		t.Fatalf("remover saw %v, want the NPC passed to RemoveNpc", seen)
	}
	// The remover's refusal passes through.
	h.SetNpcRemover(func(npc *game.NPC) bool { return false })
	if api.RemoveNpc(npc) {
		t.Fatal("RemoveNpc = true, want the remover's false")
	}
}

func TestRemoveNpcNilSeamSafety(t *testing.T) {
	npc := game.NewNPC(5566, game.Location{X: 2503, Y: 3498, Z: 0})

	// No remover installed: false, no panic.
	h, _ := newTestHub()
	if newApi(h, "P").RemoveNpc(npc) {
		t.Fatal("uninstalled RemoveNpc = true, want false")
	}
	// A nil NPC never reaches the remover (TS removeNpc
	// returns early on a falsy npc).
	called := false
	h.SetNpcRemover(func(n *game.NPC) bool { called = true; return true })
	if newApi(h, "P").RemoveNpc(nil) {
		t.Fatal("RemoveNpc(nil) = true, want false")
	}
	if called {
		t.Fatal("remover ran for a nil NPC, want the early return")
	}
	// Installing a nil remover clears it.
	h.SetNpcRemover(nil)
	if newApi(h, "P").RemoveNpc(npc) {
		t.Fatal("cleared RemoveNpc = true, want false")
	}
	// A nil Hub is a no-op for both halves of the seam.
	var nilHub *Hub
	if nilHub.NpcRemover() != nil {
		t.Fatal("nil Hub NpcRemover must return nil")
	}
	nilHub.SetNpcRemover(func(*game.NPC) bool { return true })
	if nilHub.NpcRemover() != nil {
		t.Fatal("SetNpcRemover on a nil Hub must stay unset")
	}
	if (*Api)(nil).RemoveNpc(npc) {
		t.Fatal("nil Api RemoveNpc = true, want false")
	}
}
