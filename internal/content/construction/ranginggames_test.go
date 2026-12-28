package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestHoopScore(t *testing.T) {
	// A roll under the hit chance scores 1; over it scores 0.
	// Level 1 hit chance is 0.4 + 1/165, capped at 0.95.
	if got := hoopScore(1, 0.0, 0); got != 1 {
		t.Errorf("hoopScore(1, 0.0): got %d, want 1", got)
	}
	if got := hoopScore(1, 1.0, 0); got != 0 {
		t.Errorf("hoopScore(1, 1.0): got %d, want 0", got)
	}
	// Level 99 caps the chance at 0.95, so a 0.99 roll misses.
	if got := hoopScore(99, 0.99, 0); got != 0 {
		t.Errorf("hoopScore(99, 0.99): got %d, want 0", got)
	}
	if got := hoopScore(99, 0.0, 0); got != 1 {
		t.Errorf("hoopScore(99, 0.0): got %d, want 1", got)
	}
}

func TestRingScore(t *testing.T) {
	// A miss scores nothing; a hit scores 1 + a roll up to
	// the reach (2 + level/12, capped at 10).
	if got := ringScore(1, 1.0, 1.0); got != 0 {
		t.Errorf("ringScore miss: got %d, want 0", got)
	}
	// Level 1, hit, zero score roll: reach 2, score 1.
	if got := ringScore(1, 0.0, 0.0); got != 1 {
		t.Errorf("ringScore(1, hit, 0.0): got %d, want 1", got)
	}
	// Level 99, hit, perfect score roll: reach 10, score 11.
	if got := ringScore(99, 0.0, 1.0); got != 11 {
		t.Errorf("ringScore(99, hit, 1.0): got %d, want 11", got)
	}
	// Level 99 hit chance caps at 0.95.
	if got := ringScore(99, 0.99, 1.0); got != 0 {
		t.Errorf("ringScore(99, 0.99): got %d, want 0", got)
	}
}

func TestThrownWeaponName(t *testing.T) {
	for _, name := range []string{"Bronze dart", "Iron knife", "Steel thrownaxe", "Adamant javelin"} {
		if !thrownWeaponName(name) {
			t.Errorf("thrownWeaponName(%q): got false, want true", name)
		}
	}
	for _, name := range []string{"Bronze arrow", "Oak shortbow", "Rune sword", ""} {
		if thrownWeaponName(name) {
			t.Errorf("thrownWeaponName(%q): got true, want false", name)
		}
	}
}

func TestRangingGameKinds(t *testing.T) {
	ids := installC2IDs(t)
	kinds := rangingKinds(ids)
	if len(kinds) != 3 {
		t.Fatalf("rangingKinds: got %d kinds, want 3", len(kinds))
	}
	if kinds["HOOP_AND_STICK"] == nil || kinds["DARTBOARD"] == nil || kinds["ARCHERY_TARGET"] == nil {
		t.Fatalf("rangingKinds: missing a kind: %+v", kinds)
	}
}

func TestRangingBusyUntil(t *testing.T) {
	p := newC2Player("ranger")
	if got := rangingBusyUntil(p); got != 0 {
		t.Errorf("rangingBusyUntil fresh: got %d, want 0", got)
	}
}

func TestResetRangingGames(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "HOOP_AND_STICK"})
	// A live game on this house's board is ended by the reset.
	board := rangingBoard{house: h}
	rangingMu.Lock()
	rangingGames[board] = &rangingState{players: map[*game.Player]*rangingEntry{}}
	rangingMu.Unlock()
	t.Cleanup(func() {
		rangingMu.Lock()
		delete(rangingGames, board)
		rangingMu.Unlock()
	})
	resetRangingGames(h)
	rangingMu.Lock()
	_, still := rangingGames[board]
	rangingMu.Unlock()
	if still {
		t.Error("resetRangingGames: game survives, want ended")
	}
}

func TestLeftRangingGames(t *testing.T) {
	p := newC2Player("leaver")
	// Leaving with no house and no game must not panic.
	leftRangingGames(p, nil)
	_ = game.Location{}
}
