package wilderness

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeZoneSource is a ZoneBoundarySource for tests: a PvP
// rect (the Wilderness proper), a safe rect, and a
// safe-building rect, all on the surface.
type fakeZoneSource struct{}

func (fakeZoneSource) ZoneBoundaries(tag string) []game.Boundary {
	switch tag {
	case "pvp":
		// Levelled Wilderness strip (y 3520-3600) plus an
		// unlevelled PvP patch (x 3400-3420, outside the
		// levelled strips' x range). Boundaries carry height
		// 0: a height-less boundary never matches (see
		// internal/game/boundary.go).
		return []game.Boundary{
			game.NewBoundary(3080, 3100, 3520, 3600, 0),
			game.NewBoundary(3400, 3420, 3600, 3610, 0),
		}
	case "safe":
		return []game.Boundary{game.NewBoundary(3085, 3090, 3560, 3570, 0)}
	case "all-buildings-safe":
		return []game.Boundary{game.NewBoundary(3095, 3100, 3590, 3600, 0)}
	}
	return nil
}

// fakeRoof is a RoofChecker that reports a roof over the
// safe-building rect only.
type fakeRoof struct{}

func (fakeRoof) IsUnderRoof(x, y, plane int) bool {
	return x >= 3095 && x <= 3100 && y >= 3590 && y <= 3600
}

func testWilderness() *wilderness {
	return &wilderness{wild: game.NewWilderness(fakeZoneSource{}, fakeRoof{}), denyUntil: make(map[*game.Player]int64)}
}

// testPlayer builds a player at loc with the given combat
// skills set. level 1 in every skill is the default; pass
// overrides as skill id -> level. GetCombat binds the
// player combat identity, so the Mobile's IsPlayer and
// AsPlayer read true (in production the world binds it on
// entry; a standalone test player must bind it explicitly).
func testPlayer(t *testing.T, name string, loc game.Location, levels map[int]int) *game.Player {
	t.Helper()
	p := game.NewPlayer(name, loc)
	p.GetCombat()
	for skill, level := range levels {
		p.Skills().SetLevel(skill, level)
	}
	return p
}

func TestWildernessAttackRange(t *testing.T) {
	cases := []struct {
		attacker, target, want int
	}{
		{5, 10, 5},  // min wins when both levelled
		{10, 5, 5},  // min wins, either order
		{0, 10, 10}, // unlevelled attacker keeps target's level
		{10, 0, 10}, // unlevelled target keeps attacker's level
		{0, 0, 0},   // neither levelled: no constraint
	}
	for _, tc := range cases {
		if got := wildernessAttackRange(tc.attacker, tc.target); got != tc.want {
			t.Errorf("wildernessAttackRange(%d, %d) = %d, want %d", tc.attacker, tc.target, got, tc.want)
		}
	}
}

func TestCanAttackNonPlayerIsSilent(t *testing.T) {
	w := testWilderness()
	attacker := testPlayer(t, "alice", game.Location{X: 3090, Y: 3560, Z: 0}, nil)
	npc := game.NewNPC(1, game.Location{X: 3091, Y: 3560, Z: 0})
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &npc.Mobile}
	w.canAttack(event)
	if event.Allow != nil {
		t.Errorf("non-player target: Allow = %v, want nil (no opinion)", *event.Allow)
	}
}

func TestCanAttackNeitherInWildIsSilent(t *testing.T) {
	w := testWilderness()
	attacker := testPlayer(t, "alice", game.Location{X: 3200, Y: 3200, Z: 0}, nil)
	target := testPlayer(t, "bob", game.Location{X: 3201, Y: 3200, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow != nil {
		t.Errorf("neither in Wild: Allow = %v, want nil (somebody else's rule)", *event.Allow)
	}
}

func TestCanAttackOneInWildDenied(t *testing.T) {
	w := testWilderness()
	attacker := testPlayer(t, "alice", game.Location{X: 3082, Y: 3550, Z: 0}, nil)
	target := testPlayer(t, "bob", game.Location{X: 3201, Y: 3200, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Errorf("one in Wild: Allow = %v, want false", event.Allow)
	}
}

func TestCanAttackBothInWildLevelRangeAllows(t *testing.T) {
	w := testWilderness()
	// Both at y 3550: Wilderness level 4, so a combat-level
	// difference of up to 4 is allowed. Equal combat levels.
	attacker := testPlayer(t, "alice", game.Location{X: 3082, Y: 3550, Z: 0}, nil)
	target := testPlayer(t, "bob", game.Location{X: 3083, Y: 3550, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow == nil || !*event.Allow {
		t.Errorf("both in Wild, equal combat: Allow = %v, want true", event.Allow)
	}
}

func TestCanAttackLevelDifferenceDenied(t *testing.T) {
	w := testWilderness()
	// Attacker combat 126 (all 99s), target combat 3 (all 1s):
	// difference 123, far above the level-4 range at y 3550.
	attacker := testPlayer(t, "alice", game.Location{X: 3082, Y: 3550, Z: 0}, map[int]int{
		game.SkillAttack: 99, game.SkillStrength: 99, game.SkillDefence: 99,
		game.SkillHitpoints: 99, game.SkillPrayer: 99, game.SkillRanged: 99, game.SkillMagic: 99,
	})
	target := testPlayer(t, "bob", game.Location{X: 3083, Y: 3550, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Errorf("level difference too great: Allow = %v, want false", event.Allow)
	}
	// The denial message is throttled: the second denial inside
	// the window does not re-arm the throttle (denyUntil stays
	// at the first cycle + interval).
	first := w.denyUntil[attacker]
	w.canAttack(event)
	if w.denyUntil[attacker] != first {
		t.Errorf("deny throttle re-armed inside window: %d, want %d", w.denyUntil[attacker], first)
	}
}

func TestCanAttackUnlevelledPvpGroundAllowsAnyLevel(t *testing.T) {
	w := testWilderness()
	// Both on the unlevelled PvP patch (x 3400-3420, y 3600-3610,
	// outside the levelled strips): range 0, so any
	// combat-level difference is allowed.
	attacker := testPlayer(t, "alice", game.Location{X: 3410, Y: 3605, Z: 0}, map[int]int{
		game.SkillAttack: 99, game.SkillStrength: 99, game.SkillDefence: 99,
		game.SkillHitpoints: 99, game.SkillPrayer: 99, game.SkillRanged: 99, game.SkillMagic: 99,
	})
	target := testPlayer(t, "bob", game.Location{X: 3411, Y: 3605, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow == nil || !*event.Allow {
		t.Errorf("unlevelled PvP ground: Allow = %v, want true", event.Allow)
	}
}

func TestCanAttackSafeBuildingDenied(t *testing.T) {
	w := testWilderness()
	// Attacker under a roof in the safe-building rect.
	attacker := testPlayer(t, "alice", game.Location{X: 3097, Y: 3595, Z: 0}, nil)
	target := testPlayer(t, "bob", game.Location{X: 3091, Y: 3560, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Errorf("attacker in safe building: Allow = %v, want false", event.Allow)
	}
}

func TestCanAttackSafeZoneIsNotWild(t *testing.T) {
	w := testWilderness()
	// Attacker in the safe rect (PvP ground carved out as a
	// safe zone): not in the Wilderness, so the hook is
	// silent when the target is outside too.
	attacker := testPlayer(t, "alice", game.Location{X: 3087, Y: 3565, Z: 0}, nil)
	target := testPlayer(t, "bob", game.Location{X: 3201, Y: 3200, Z: 0}, nil)
	event := &plugins.CanAttackEvent{Attacker: &attacker.Mobile, Target: &target.Mobile}
	w.canAttack(event)
	if event.Allow != nil {
		t.Errorf("safe-zone attacker, outside target: Allow = %v, want nil", *event.Allow)
	}
}

func TestCombatLevelOf(t *testing.T) {
	p := testPlayer(t, "alice", game.Location{X: 3200, Y: 3200, Z: 0}, map[int]int{
		game.SkillAttack: 99, game.SkillStrength: 99, game.SkillDefence: 99,
		game.SkillHitpoints: 99, game.SkillPrayer: 99, game.SkillRanged: 99, game.SkillMagic: 99,
	})
	if got := combatLevelOf(&p.Mobile); got != 126 {
		t.Errorf("combatLevelOf(all 99s) = %d, want 126", got)
	}
	if got := combatLevelOf(nil); got != 0 {
		t.Errorf("combatLevelOf(nil) = %d, want 0", got)
	}
}
