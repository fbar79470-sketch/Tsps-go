package game

import "testing"

// TestNPCPursuesPlayerWhoWalksAway pins the walk-away
// contract (Phase 69, gap 34(d)): the walk hook resets only
// the player's combat, so a retaliating NPC keeps its target,
// pursues, and lands further hits. It also pins the diagonal
// trap the live leg found: an NPC arriving on a diagonal
// corner of its target must step to an orthogonal edge tile
// (TS naiveEntityDestination is shape-aware) instead of
// standing on the corner until its combat gives up.
func TestNPCPursuesPlayerWhoWalksAway(t *testing.T) {
	advance := setCombatCycle(t, 100)
	resetCombatHooks(t)
	player, _ := combatTestPlayer(t, "walker", 3004, 3000)
	npc := combatTestNPC(t, 1, 3005, 3000, nil)
	npc.Hitpoints = 99
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	setPlayerLevels(player, map[int]int{SkillHitpoints: 99})
	player.Skills().SetCurrentLevel(SkillHitpoints, 99, false)

	step := func(cycle int64) {
		advance(cycle)
		player.GetCombat().PreMovementProcess()
		player.MovementQueue().BeginCycle()
		player.MovementQueue().Process(cycle)
		player.GetCombat().PostMovementProcess()
		npc.Process(cycle)
		player.GetCombat().ProcessHitQueue(cycle)
	}

	player.GetCombat().Attack(&npc.Mobile)
	for cycle := int64(100); cycle < 112; cycle++ {
		step(cycle)
	}
	if npc.GetCombat().Target() != &player.Mobile {
		t.Fatalf("NPC never took the player as target")
	}
	hpAtWalk := player.Skills().CurrentLevel(SkillHitpoints)

	// The walk-away hook sequence: reset the player's combat,
	// then walk.
	player.GetCombat().Reset()
	player.MovementQueue().RequestWalk(Location{X: 2999, Y: 3000, Z: 0}, nil)
	for cycle := int64(112); cycle < 132; cycle++ {
		step(cycle)
	}

	if player.Location().X != 2999 {
		t.Errorf("player did not walk away: %v", player.Location())
	}
	if npc.GetCombat().Target() != &player.Mobile {
		t.Errorf("NPC dropped its target after the walk-away")
	}
	if !CanReach(combatantFor(&npc.Mobile), MeleeMethod, combatantFor(&player.Mobile)) {
		t.Errorf("NPC ended unable to reach the player: npc %v player %v",
			npc.Location(), player.Location())
	}
	if got := player.Skills().CurrentLevel(SkillHitpoints); got >= hpAtWalk {
		t.Errorf("NPC landed no hit after the walk-away: HP %d -> %d", hpAtWalk, got)
	}
}

// TestNaiveEntityDestinationEdgeTiles pins the shape-aware
// destination: for a size-1 target the destination is always
// an orthogonal neighbour, including from diagonal corners.
func TestNaiveEntityDestinationEdgeTiles(t *testing.T) {
	resetCombatHooks(t)
	target, _ := combatTestPlayer(t, "target", 3000, 3000)
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			attacker := combatTestNPC(t, 1, 3000+dx, 3000+dy, nil)
			dest := naiveEntityDestination(&attacker.Mobile, &target.Mobile)
			manhattan := absInt(dest.X-3000) + absInt(dest.Y-3000)
			if manhattan != 1 {
				t.Errorf("attacker offset (%d,%d): dest %v is not orthogonally adjacent",
					dx, dy, dest)
			}
		}
	}
	// The diagonal-corner case from the live failure.
	attacker := combatTestNPC(t, 1, 3001, 2999, nil)
	if dest := naiveEntityDestination(&attacker.Mobile, &target.Mobile); dest != (Location{X: 3000, Y: 2999, Z: 0}) {
		t.Errorf("diagonal corner dest = %v, want (3000,2999)", dest)
	}
}
