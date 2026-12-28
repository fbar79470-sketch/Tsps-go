package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestTreasureFeelMessage(t *testing.T) {
	here := game.Location{X: 3200, Y: 3200, Z: 0}
	// A different plane is always cold.
	if got := treasureFeelMessage(here, game.Location{X: 3200, Y: 3200, Z: 1}, -1); got != "Cold." {
		t.Errorf("feel other plane: got %q, want Cold.", got)
	}
	// Standing on the tile: found (empty message).
	if got := treasureFeelMessage(here, here, -1); got != "" {
		t.Errorf("feel on tile: got %q, want empty", got)
	}
	// Within 2: very hot.
	if got := treasureFeelMessage(here, game.Location{X: 3202, Y: 3200, Z: 0}, -1); got != "Very hot!" {
		t.Errorf("feel distance 2: got %q, want Very hot!", got)
	}
	// Within 4: hot.
	if got := treasureFeelMessage(here, game.Location{X: 3204, Y: 3200, Z: 0}, -1); got != "Hot!" {
		t.Errorf("feel distance 4: got %q, want Hot!", got)
	}
	// First feel beyond 4: cold.
	if got := treasureFeelMessage(here, game.Location{X: 3208, Y: 3200, Z: 0}, -1); got != "Cold." {
		t.Errorf("feel first far: got %q, want Cold.", got)
	}
	// Closer than last time: warmer; further: colder.
	if got := treasureFeelMessage(here, game.Location{X: 3208, Y: 3200, Z: 0}, 10); got != "Warmer..." {
		t.Errorf("feel closer: got %q, want Warmer...", got)
	}
	if got := treasureFeelMessage(here, game.Location{X: 3210, Y: 3200, Z: 0}, 8); got != "Colder..." {
		t.Errorf("feel further: got %q, want Colder...", got)
	}
	// Same distance as last time: cold.
	if got := treasureFeelMessage(here, game.Location{X: 3208, Y: 3200, Z: 0}, 8); got != "Cold." {
		t.Errorf("feel same distance: got %q, want Cold.", got)
	}
	// Beyond 12 tiles: cold even when closer than last.
	if got := treasureFeelMessage(here, game.Location{X: 3213, Y: 3200, Z: 0}, 20); got != "Cold." {
		t.Errorf("feel beyond 12: got %q, want Cold.", got)
	}
}

func TestTreasureHidingPlaceFailsClosed(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "TREASURE_HUNT"})
	// No Slice B room corners: there is nowhere to hide.
	if _, ok := treasureHidingPlace(h, 0); ok {
		t.Error("treasureHidingPlace: got a tile, want none (fails closed)")
	}
}

func TestResetHunt(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "TREASURE_HUNT"})
	treasureMu.Lock()
	treasureHunts[h] = &treasureHunt{last: map[*game.Player]int{}}
	treasureMu.Unlock()
	t.Cleanup(func() {
		treasureMu.Lock()
		delete(treasureHunts, h)
		treasureMu.Unlock()
	})
	resetHunt(h)
	treasureMu.Lock()
	_, still := treasureHunts[h]
	treasureMu.Unlock()
	if !still {
		t.Error("resetHunt outside building mode: hunt ended, want kept")
	}
	h.BuildingMode = true
	resetHunt(h)
	treasureMu.Lock()
	_, still = treasureHunts[h]
	treasureMu.Unlock()
	if still {
		t.Error("resetHunt in building mode: hunt survives, want ended")
	}
}

func TestLeftHunt(t *testing.T) {
	p := newC2Player("leaver")
	// Leaving with no hunt must not panic.
	leftHunt(p)
}
