package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// NPC-spawn seam tests: the Hub install seam and Api method in
// spawnnpc.go, grounded in PluginManager.spawnNpc
// (PluginManager.ts:1034-1082) and PluginTypes.ts
// (spawnNpc 1024, PluginNpcSpawnDefinition 298-317). Fixtures
// only: the fake spawner stands in for the coordinator's
// world-backed spawner.

func TestSpawnNpcDelegatesToInstalledSpawner(t *testing.T) {
	h, _ := newTestHub()
	var seenID int
	var seenLoc game.Location
	var seenOwner *game.Player
	want := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	h.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		seenID, seenLoc, seenOwner = id, loc, owner
		return want
	})
	api := newApi(h, "P")
	owner := testObjectPlayer()
	got := api.SpawnNpc(100, game.Location{X: 3090, Y: 3524, Z: 0}, owner)
	if got != want {
		t.Fatalf("SpawnNpc = %v, want the spawner's NPC", got)
	}
	if seenID != 100 || seenLoc != (game.Location{X: 3090, Y: 3524, Z: 0}) || seenOwner != owner {
		t.Fatalf("spawner saw id %d loc %+v owner %v, want 100/(3090,3524,0)/owner", seenID, seenLoc, seenOwner)
	}
	// No spawner installed: nil.
	h2, _ := newTestHub()
	if got := newApi(h2, "P").SpawnNpc(100, game.Location{X: 3090, Y: 3524, Z: 0}, owner); got != nil {
		t.Fatalf("uninstalled SpawnNpc = %v, want nil", got)
	}
	// A nil Hub is a no-op for both halves of the seam.
	var nilHub *Hub
	if nilHub.NpcSpawner() != nil {
		t.Fatal("nil Hub NpcSpawner must return nil")
	}
	nilHub.SetNpcSpawner(func(int, game.Location, *game.Player) *game.NPC { return want })
	if nilHub.NpcSpawner() != nil {
		t.Fatal("SetNpcSpawner on a nil Hub must stay unset")
	}
	if got := (*Api)(nil).SpawnNpc(100, game.Location{X: 3090, Y: 3524, Z: 0}, owner); got != nil {
		t.Fatalf("nil Api SpawnNpc = %v, want nil", got)
	}
	// Installing a nil spawner clears it.
	h.SetNpcSpawner(nil)
	if got := api.SpawnNpc(100, game.Location{X: 3090, Y: 3524, Z: 0}, owner); got != nil {
		t.Fatalf("cleared SpawnNpc = %v, want nil", got)
	}
}
