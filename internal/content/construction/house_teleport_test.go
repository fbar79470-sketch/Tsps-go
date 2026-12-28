package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Bug 10 regression (found live 2026-11-30): a nexus
// teleport out of the house landed the player in
// Varrock, but nothing cleared the active house, so
// logoutHouse dragged them back to the house exit and
// the save came back at (2954,3224). A teleport that
// started inside a house must exit it to the landing
// tile.
func TestTeleportLandedExitsHouse(t *testing.T) {
	tables := setupServantTables(t)
	p := servantTestPlayer(t, tables, 99)
	if !plugin.enterHouse(p, true, nil, "portal") {
		t.Fatal("enterHouse: false")
	}
	if houseFor(p) == nil {
		t.Fatal("no active house after enterHouse")
	}
	landed := &game.TeleportLandedPayload{
		Player:       p,
		From:         p.Location(),
		FromInstance: true,
		To:           game.Location{X: 3213, Y: 3424, Z: 0},
	}
	plugin.teleportLanded(landed)
	if got := p.Location(); got != landed.To {
		t.Errorf("after teleportLanded: location = %v, want %v", got, landed.To)
	}
	if houseFor(p) != nil {
		t.Error("active house still set after teleporting out of it")
	}

	// A teleport that started outside leaves the house
	// alone (the house tablet's arrival path).
	p2 := servantTestPlayer(t, tables, 99)
	if !plugin.enterHouse(p2, true, nil, "portal") {
		t.Fatal("enterHouse p2: false")
	}
	before := p2.Location()
	plugin.teleportLanded(&game.TeleportLandedPayload{
		Player:       p2,
		From:         game.Location{X: 2956, Y: 3226, Z: 0},
		FromInstance: false,
		To:           game.Location{X: 2953, Y: 3224, Z: 0},
	})
	if houseFor(p2) == nil {
		t.Error("outside teleport cleared an active house")
	}
	if got := p2.Location(); got != before {
		t.Errorf("outside teleport moved the player to %v", got)
	}
}
