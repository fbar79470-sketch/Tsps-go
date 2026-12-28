package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestDungeonDoorChance(t *testing.T) {
	// OAK pick odds [4, 98]: level 1 is 4%, level 99 is 98%.
	if got := dungeonDoorChance([2]float64{4, 98}, 1); got != 0.04 {
		t.Errorf("doorChance level 1: got %v, want 0.04", got)
	}
	if got := dungeonDoorChance([2]float64{4, 98}, 99); got != 0.98 {
		t.Errorf("doorChance level 99: got %v, want 0.98", got)
	}
	// Level 50 is halfway: (4 + 94*49/98)/100 = 0.51.
	if got := dungeonDoorChance([2]float64{4, 98}, 50); got != 0.51 {
		t.Errorf("doorChance level 50: got %v, want 0.51", got)
	}
	// Levels clamp to 1..99.
	if got := dungeonDoorChance([2]float64{4, 98}, 0); got != 0.04 {
		t.Errorf("doorChance level 0: got %v, want 0.04", got)
	}
	if got := dungeonDoorChance([2]float64{4, 98}, 120); got != 0.98 {
		t.Errorf("doorChance level 120: got %v, want 0.98", got)
	}
}

func TestDungeonStateOf(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "OAK_DOOR"})
	st := dungeonStateOf(h)
	if st == nil {
		t.Fatal("dungeonStateOf: got nil, want a state")
	}
	// The same house returns the same state.
	if got := dungeonStateOf(h); got != st {
		t.Error("dungeonStateOf: second call returned a different state")
	}
	// A nil house still yields a (degenerate) state — the
	// map is keyed by house pointer, nil included.
	if got := dungeonStateOf(nil); got == nil {
		t.Error("dungeonStateOf(nil): got nil, want a state")
	}
}

func TestChallengeMode(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "OAK_DOOR"})
	if inChallengeMode(h) {
		t.Error("challenge mode fresh: got true, want false")
	}
	setChallengeMode(h, true)
	if !inChallengeMode(h) {
		t.Error("challenge mode after set: got false, want true")
	}
	setChallengeMode(h, false)
	if inChallengeMode(h) {
		t.Error("challenge mode after clear: got true, want false")
	}
	if inChallengeMode(nil) {
		t.Error("challenge mode nil house: got true, want false")
	}
}

func TestDungeonTreasureAndChestLimit(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "WOODEN_CRATE"})
	// No chest: the default limit is the wooden crate's.
	if got := dungeonChestLimit(h); got != 10000 {
		t.Errorf("chestLimit no chest: got %d, want 10000", got)
	}
	tr := dungeonTreasure(h)
	if got := numInt(tr["coins"]); got != 0 {
		t.Errorf("treasure fresh coins: got %v, want 0", got)
	}
	tr["coins"] = 500
	if got := dungeonTreasure(h)["coins"]; got != 500 {
		t.Errorf("treasure after set: got %v, want 500", got)
	}
}

func TestGuardianAliveNoGuardians(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "OAK_DOOR"})
	// No guardian furniture in the cell: no guardian is alive.
	if guardianAlive(h, 0, 0, 0) {
		t.Error("guardianAlive with no guardian: got true, want false")
	}
}

func TestDungeonTrapAndFloorAt(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "OAK_DOOR"})
	// Tile mapping needs Slice B: both report nothing.
	if got := dungeonTrapAt(h, game.Location{X: 3200, Y: 3200, Z: 0}); got != "" {
		t.Errorf("dungeonTrapAt: got %q, want empty", got)
	}
	if got := dungeonFloorAt(h, game.Location{X: 3200, Y: 3200, Z: 0}); got != "" {
		t.Errorf("dungeonFloorAt: got %q, want empty", got)
	}
}

func TestRefreshMonstersBuildingMode(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "DUNGEON", map[string]string{"CENTREPIECE": "SKELETON_GUARD"})
	h.BuildingMode = true
	// Building mode clears the dead set without spawning.
	st := dungeonStateOf(h)
	st.dead["SKELETON_GUARD@0:0:0"] = true
	refreshMonsters(h)
	if len(st.dead) != 0 {
		t.Error("refreshMonsters building mode: dead set survives, want cleared")
	}
}
