package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 207: Pandemonium's shipyard-visit and
// tutorial-ship seams, Red Reef's static ships, and the
// map shape of leave-supplied-panel.
func TestQuestShipSeams207(t *testing.T) {
	s, _, hub := newSailingTestWorld(t)
	p, _ := portTestPlayer(t, s, "quest207", 30)

	// No boat yet: the shipyard visit refuses.
	visit := map[string]any{"player": p,
		"dock": "the_pandemonium", "questVisit": true,
		"accepted": true}
	hub.EmitCustomEvent("sailing:shipyard-visit", visit)
	if visit["accepted"] != false {
		t.Fatalf("visit without boat: %v", visit)
	}

	// Grant the raft (Phase 206), then the visit begins.
	grant := map[string]any{"player": p, "type": "raft",
		"dock": "the_pandemonium", "bare": true}
	hub.EmitCustomEvent("sailing:grant-boat", grant)
	if grant["accepted"] != true {
		t.Fatalf("grant raft: %v", grant)
	}
	hub.EmitCustomEvent("sailing:shipyard-visit", visit)
	if visit["accepted"] != true {
		t.Fatalf("shipyard visit: %v", visit)
	}
	if s.shipyardVisitOf(p) == nil {
		t.Fatal("no shipyard visit recorded")
	}
	if p.Location() != shipyardArrival {
		t.Fatalf("location = %v, want shipyard %v",
			p.Location(), shipyardArrival)
	}
	s.endVisit(p)

	// The tutorial ship spawns owner-only and boards;
	// take-helm then answers (it requires a static
	// owner-only boat the player is aboard).
	tutorial := map[string]any{"player": p,
		"ship":    "pandemonium_tutorial_ship",
		"atWreck": false, "accepted": false}
	hub.EmitCustomEvent("sailing:pandemonium-tutorial-ship",
		tutorial)
	if tutorial["accepted"] != true {
		t.Fatalf("tutorial ship: %v", tutorial)
	}
	boat, _ := tutorial["boat"].(*game.Boat)
	if boat == nil || !boat.Static || !boat.OwnerOnly {
		t.Fatalf("tutorial boat = %+v", boat)
	}
	manager := s.boatManager()
	if manager.GetBoatAboard(&p.Mobile) != boat {
		t.Fatal("player not aboard the tutorial ship")
	}
	helm := map[string]any{"player": p, "boat": boat,
		"accepted": false}
	hub.EmitCustomEvent("sailing:take-helm", helm)
	if helm["accepted"] != true {
		t.Fatalf("take-helm aboard tutorial ship: %v", helm)
	}
	// A repeat request reuses the same ship.
	again := map[string]any{"player": p,
		"ship": "pandemonium_tutorial_ship", "accepted": false}
	hub.EmitCustomEvent("sailing:pandemonium-tutorial-ship",
		again)
	if again["accepted"] != true || again["boat"] != boat {
		t.Fatalf("tutorial re-request: %v", again)
	}
	// The map leave-supplied-panel ends the panel lease.
	if s.panelState.supplied[p] == nil {
		t.Fatal("no supplied panel lease to end")
	}
	hub.EmitCustomEvent("sailing:leave-supplied-panel",
		map[string]any{"player": p, "boat": boat,
			"reason": ""})
	if s.panelState.supplied[p] != nil {
		t.Fatal("panel lease survived map leave")
	}

	// Red Reef ships spawn once and are reused; leaving
	// steps off the static ship.
	reef := map[string]any{"player": p,
		"ships":    []string{"red_reef_pirate_1", "the_zenith"},
		"accepted": false}
	hub.EmitCustomEvent("sailing:red-reef-ships", reef)
	if reef["accepted"] != true {
		t.Fatalf("red reef ships: %v", reef)
	}
	zenith := s.questShips[p]["the_zenith"]
	if zenith == nil {
		t.Fatal("zenith not tracked")
	}
	hub.EmitCustomEvent("sailing:red-reef-ships", reef)
	if s.questShips[p]["the_zenith"] != zenith {
		t.Fatal("zenith respawned on repeat request")
	}
	leave := map[string]any{"player": p, "ship": "the_zenith"}
	hub.EmitCustomEvent("sailing:leave-static-ship", leave)
	if leave["left"] != true {
		t.Fatalf("leave static ship: %v", leave)
	}
	if manager.GetBoatAboard(&p.Mobile) != nil {
		t.Fatal("player still aboard after leave")
	}
	// Unknown ship id refuses.
	bad := map[string]any{"player": p,
		"ships": []string{"no_such_ship"}, "accepted": true}
	hub.EmitCustomEvent("sailing:red-reef-ships", bad)
	if bad["accepted"] != false {
		t.Fatalf("unknown ship accepted: %v", bad)
	}
}
