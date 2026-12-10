package game

import "testing"

// Stationary-target engagement (Phase 73, gap 35(n)): an NPC
// must engage a stationary player from any approach geometry
// — the Phase 52 White Knight shape. The pre-Phase-69
// pursuit appended checkpoints without resetting and used a
// ring-nearest destination that returned diagonal corners
// (and the NPC's own tile), stranding the NPC diagonally
// adjacent forever; Phase 69 replaced both. These tests pin
// the closure, the TS-faithful safespot stall, the AWAY
// retaliation gate, and the player route-destination fix.

type stationaryStep struct {
	advance func(int64)
	player  *Player
	npc     *NPC
}

func (s stationaryStep) run(cycle int64) {
	s.advance(cycle)
	s.player.GetCombat().PreMovementProcess()
	s.player.MovementQueue().BeginCycle()
	s.player.MovementQueue().Process(cycle)
	s.player.GetCombat().PostMovementProcess()
	s.npc.Process(cycle)
	s.player.GetCombat().ProcessHitQueue(cycle)
}

func (s stationaryStep) playerHP() int {
	return s.player.Skills().CurrentLevel(SkillHitpoints)
}

func stationarySetup(t *testing.T, nx, ny int) stationaryStep {
	t.Helper()
	advance := setCombatCycle(t, 100)
	resetCombatHooks(t)
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	player, _ := combatTestPlayer(t, "stationary", 3000, 3000)
	setPlayerLevels(player, map[int]int{SkillHitpoints: 99, SkillMagic: 99})
	player.Skills().SetCurrentLevel(SkillHitpoints, 99, false)
	npc := combatTestNPC(t, 1, nx, ny, nil)
	npc.SetHitpoints(99)
	return stationaryStep{advance: advance, player: player, npc: npc}
}

// chebyshevToPlayer is the NPC's tile distance to the player.
func (s stationaryStep) chebyshevToPlayer() int {
	dx := s.npc.Location().X - 3000
	if dx < 0 {
		dx = -dx
	}
	dy := s.npc.Location().Y - 3000
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// engageAndAssert drives the fight and asserts the NPC
// closes monotonically to reach and lands a hit within 30
// cycles of cycle 100.
func (s stationaryStep) engageAndAssert(t *testing.T) {
	t.Helper()
	prev := s.chebyshevToPlayer()
	reachAt := int64(-1)
	for cycle := int64(100); cycle < 130; cycle++ {
		s.run(cycle)
		d := s.chebyshevToPlayer()
		if d > prev {
			t.Fatalf("cycle %d: NPC distance grew %d -> %d (npc %v)", cycle, prev, d, s.npc.Location())
		}
		if d < prev && prev > 1 && d != prev-1 {
			t.Fatalf("cycle %d: NPC distance jumped %d -> %d", cycle, prev, d)
		}
		prev = d
		if reachAt < 0 && CanReach(combatantFor(&s.npc.Mobile), MeleeMethod, combatantFor(&s.player.Mobile)) {
			reachAt = cycle
		}
	}
	if reachAt < 0 {
		t.Fatalf("NPC never reached the stationary player (npc %v)", s.npc.Location())
	}
	if s.npc.GetCombat().Target() != &s.player.Mobile {
		t.Fatalf("NPC lost its stationary target")
	}
	if got := s.playerHP(); got >= 99 {
		t.Fatalf("NPC landed no hit on the stationary player in 30 cycles: HP %d", got)
	}
}

func TestStationaryTargetEngagedDirectAttack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		nx, ny int
	}{
		{"diagonal approach", 3005, 3005},
		{"diagonal adjacent (the C1 trap)", 3001, 3001},
		{"cardinal approach", 3006, 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := stationarySetup(t, tc.nx, tc.ny)
			s.npc.GetCombat().Attack(&s.player.Mobile)
			s.engageAndAssert(t)
		})
	}
}

func TestStationaryTargetEngagedRetaliation(t *testing.T) {
	installStandardSpells(t)
	for _, tc := range []struct {
		name   string
		nx, ny int
	}{
		{"diagonal approach", 3005, 3005},
		{"diagonal adjacent (the C1 trap)", 3001, 3001},
		{"cardinal approach", 3006, 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := stationarySetup(t, tc.nx, tc.ny)
			// One magic hit from the stationary player; the
			// NPC must retaliate-acquire and engage. The
			// player never takes a combat target, so nothing
			// moves it.
			spell := GetCombatSpell(1152) // Wind Strike.
			s.player.GetCombat().SetCastSpell(spell)
			hits := MagicMethod.Hits(&s.player.Mobile, &s.npc.Mobile)
			if len(hits) != 1 {
				t.Fatalf("Wind Strike hits = %d, want 1", len(hits))
			}
			s.npc.GetCombat().HitQueue().AddPendingHit(hits[0], int64(100+hits[0].Delay()))
			s.engageAndAssert(t)
		})
	}
}

// TestStationarySafespotStallPinned (C2): an NPC edge-adjacent
// across a walled shared edge, safespotted by a target
// fighting it, keeps its target and never lands a hit —
// TS-faithful (MovementQueue.ts:321-330 destination ==
// current tile; Combat.ts:538-542 safespot exemption). The
// player fights with magic from its tile, so it never
// routes around the wall.
func TestStationarySafespotStallPinned(t *testing.T) {
	installStandardSpells(t)
	s := stationarySetup(t, 2999, 3000)
	// Wall on the shared edge: east exit of the NPC tile
	// (0x8) blocked.
	SetCombatClippingSource(func(x, y, z int) int32 {
		if x == 2999 && y == 3000 {
			return 0x8
		}
		return 0
	})
	t.Cleanup(func() { SetCombatClippingSource(nil) })
	// Autocast keeps the player fighting from its tile (a
	// manual cast would end combat after one spell).
	s.player.Equipment().Set(WeaponSlot, NewItem(1381, 1)) // staff of air
	s.player.GetCombat().SetAutoCastSpell(GetCombatSpell(1152))
	giveRunes(t, s.player, 556, 14, 558, 14)   // Wind Strike: air + mind (unstacked in unit tests)
	s.player.GetCombat().Attack(&s.npc.Mobile) // safespot: target fighting it
	s.npc.GetCombat().Attack(&s.player.Mobile)
	start := s.npc.Location()
	for cycle := int64(100); cycle < 145; cycle++ {
		s.run(cycle)
	}
	if s.npc.Location() != start {
		t.Errorf("safespotted NPC moved: %v -> %v", start, s.npc.Location())
	}
	if s.npc.GetCombat().Target() != &s.player.Mobile {
		t.Errorf("safespotted NPC dropped its target (TS keeps it)")
	}
	if got := s.playerHP(); got != 99 {
		t.Errorf("safespotted NPC landed a hit through the wall: HP %d", got)
	}
	if CanReach(combatantFor(&s.npc.Mobile), MeleeMethod, combatantFor(&s.player.Mobile)) {
		t.Errorf("CanReach true across a walled edge")
	}
}

// TestStationaryAwayNPCRetaliatesAfterHome (C4): an NPC hit
// while AWAY does not retaliate — it walks home first
// (CombatFactory.ts:1576-1577 HOME gate) — then retaliates
// on the next hit.
func TestStationaryAwayNPCRetaliatesAfterHome(t *testing.T) {
	installStandardSpells(t)
	advance := setCombatCycle(t, 100)
	resetCombatHooks(t)
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	player, _ := combatTestPlayer(t, "stationary", 3000, 3000)
	setPlayerLevels(player, map[int]int{SkillHitpoints: 99, SkillMagic: 99})
	player.Skills().SetCurrentLevel(SkillHitpoints, 99, false)
	npc := combatTestNPC(t, 1, 3010, 3000, nil) // spawn/home (3010,3000)
	npc.SetHitpoints(99)
	npc.MovementCoordinator().SetRadius(5) // TS default wander radius
	npc.Mobile.SetLocation(Location{X: 3002, Y: 3000, Z: 0})
	s := stationaryStep{advance: advance, player: player, npc: npc}

	hitNPC := func(cycle int64) {
		spell := GetCombatSpell(1152)
		player.GetCombat().SetCastSpell(spell)
		hits := MagicMethod.Hits(&player.Mobile, &npc.Mobile)
		npc.GetCombat().HitQueue().AddPendingHit(hits[0], cycle+int64(hits[0].Delay()))
	}
	// Settle the coordinator to AWAY, then land a hit.
	s.run(100)
	hitNPC(100)
	for cycle := int64(101); cycle < 106; cycle++ {
		s.run(cycle)
	}
	if npc.GetCombat().Target() != nil {
		t.Fatalf("AWAY NPC retaliated (target set); TS walks it home first")
	}
	// It walks home; wait for HOME at spawn.
	homeAt := int64(-1)
	for cycle := int64(106); cycle < 150; cycle++ {
		s.run(cycle)
		if npc.Location().Equals(npc.Spawn) && npc.MovementCoordinator().GetCoordinateState() == CoordinateStateHome {
			homeAt = cycle
			break
		}
	}
	if homeAt < 0 {
		t.Fatalf("AWAY NPC never returned home (npc %v state %v)", npc.Location(), npc.MovementCoordinator().GetCoordinateState())
	}
	// Second hit at HOME: retaliation engages.
	hitNPC(homeAt)
	engaged := false
	for cycle := homeAt + 1; cycle < homeAt+40; cycle++ {
		s.run(cycle)
		if npc.GetCombat().Target() == &player.Mobile && s.playerHP() < 99 {
			engaged = true
			break
		}
	}
	if !engaged {
		t.Fatalf("HOME NPC never retaliated after the second hit (target %v, HP %d)", npc.GetCombat().Target(), s.playerHP())
	}
}

// TestCombatRouteSkipsClippedPlacement (C3): the nearest
// open-edge placement is clipped (a loc on the tile, its
// shared edge open) and routing cannot end on it; the
// player must route to the farther open placement and land
// the first hit instead of stranding with "I can't reach
// that!".
func TestCombatRouteSkipsClippedPlacement(t *testing.T) {
	s := stationarySetup(t, 3010, 3010)
	s.player.Mobile.SetLocation(Location{X: 3005, Y: 3010, Z: 0})
	// West placement (3009,3010): clipped for selection
	// (north walk mask set — nonzero, east edge open) and
	// unroutable for the queue's finder (fully blocked).
	// Production reads both from RegionManager; the test
	// fakes the one physical tile through both seams.
	SetCombatClippingSource(func(x, y, z int) int32 {
		if x == 3009 && y == 3010 {
			return 0x2
		}
		return 0
	})
	t.Cleanup(func() { SetCombatClippingSource(nil) })
	s.player.MovementQueue().SetClipping(func(x, y, z int) int32 {
		if x == 3009 && y == 3010 {
			return 0xFF | ClipBlockedTile
		}
		return 0
	})
	dests := combatRouteDestinations(combatantFor(&s.player.Mobile), combatantFor(&s.npc.Mobile), 1)
	if len(dests) == 0 || dests[0] == (Location{X: 3009, Y: 3010, Z: 0}) {
		t.Fatalf("route destinations = %v, want the clipped west placement skipped first", dests)
	}
	s.player.GetCombat().Attack(&s.npc.Mobile)
	hit := false
	for cycle := int64(100); cycle < 140; cycle++ {
		s.run(cycle)
		if s.npc.Hitpoints < 99 {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatalf("player never landed a hit past the clipped placement (player %v, npc HP %d)", s.player.Location(), s.npc.Hitpoints)
	}
}
