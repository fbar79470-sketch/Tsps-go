package game

import "testing"

// Freeze is movement-only in TS and OSRS (Phase 73 grounding):
// a frozen NPC in range keeps swinging, in-flight hits land,
// retaliation still acquires, and neither expiry clock (the
// 10-tick attacker window, the 20-cycle unreachable give-up)
// pauses for freeze. These tests pin those clocks.

type freezeStep struct {
	advance func(int64)
	player  *Player
	npc     *NPC
}

func (s freezeStep) run(cycle int64) {
	s.advance(cycle)
	s.player.GetCombat().PreMovementProcess()
	s.player.MovementQueue().BeginCycle()
	s.player.MovementQueue().Process(cycle)
	s.player.GetCombat().PostMovementProcess()
	s.npc.Process(cycle)
	s.player.GetCombat().ProcessHitQueue(cycle)
}

func freezeTestSetup(t *testing.T, px, py, nx, ny int) freezeStep {
	t.Helper()
	advance := setCombatCycle(t, 100)
	resetCombatHooks(t)
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	player, _ := combatTestPlayer(t, "victim", px, py)
	setPlayerLevels(player, map[int]int{SkillHitpoints: 99, SkillMagic: 99})
	player.Skills().SetCurrentLevel(SkillHitpoints, 99, false)
	npc := combatTestNPC(t, 1, nx, ny, nil)
	npc.SetHitpoints(99)
	return freezeStep{advance: advance, player: player, npc: npc}
}

func (s freezeStep) playerHP() int {
	return s.player.Skills().CurrentLevel(SkillHitpoints)
}

// TestFrozenAdjacentNPCKeepsSwinging: freeze stops movement,
// not attacks (TS CombatFactory.freezeTicks resets only the
// movement queue).
func TestFrozenAdjacentNPCKeepsSwinging(t *testing.T) {
	s := freezeTestSetup(t, 3000, 3000, 3001, 3000)
	s.npc.GetCombat().Attack(&s.player.Mobile)
	FreezeTicks(&s.npc.Mobile, 32, nil, &s.player.Mobile, "ice")
	start := s.npc.Location()
	for cycle := int64(100); cycle < 120; cycle++ {
		s.run(cycle)
	}
	if s.npc.Location() != start {
		t.Errorf("frozen NPC moved: %v -> %v", start, s.npc.Location())
	}
	if got := s.playerHP(); got >= 99 {
		t.Errorf("frozen adjacent NPC landed no hit in 20 ticks: HP %d, want < 99", got)
	}
	if s.npc.GetCombat().Target() != &s.player.Mobile {
		t.Errorf("frozen NPC dropped its target")
	}
}

// TestFrozenSafespottedNPCResumesAtThaw: out of reach but
// safespotted (the target is fighting it), the NPC keeps its
// target past the 20-cycle give-up and resumes pursuit the
// tick the freeze ends.
func TestFrozenSafespottedNPCResumesAtThaw(t *testing.T) {
	s := freezeTestSetup(t, 3000, 3000, 3005, 3000)
	s.player.GetCombat().SetTarget(&s.npc.Mobile) // safespot: target fighting it
	s.npc.GetCombat().Attack(&s.player.Mobile)
	FreezeTicks(&s.npc.Mobile, 20, nil, &s.player.Mobile, "ice")
	start := s.npc.Location()
	for cycle := int64(100); cycle < 125; cycle++ {
		s.run(cycle)
	}
	if s.npc.Location() != start {
		t.Errorf("NPC moved while frozen: %v -> %v", start, s.npc.Location())
	}
	if s.npc.GetCombat().Target() != &s.player.Mobile {
		t.Fatalf("safespotted NPC dropped its target during freeze (give-up should exempt it)")
	}
	for cycle := int64(125); cycle < 145; cycle++ {
		s.run(cycle)
	}
	if got := s.playerHP(); got >= 99 {
		t.Errorf("NPC never hit after thaw: HP %d, want < 99", got)
	}
}

// TestFrozenDisengagedNPCDropsTarget: out of reach and not
// safespotted, the 20-cycle unreachable give-up runs during
// the freeze — the target drops while still frozen (the
// gap 29(g) shape: no resume after a barrage the caster
// walked away from).
func TestFrozenDisengagedNPCDropsTarget(t *testing.T) {
	s := freezeTestSetup(t, 3000, 3000, 3008, 3000)
	s.npc.GetCombat().Attack(&s.player.Mobile)
	FreezeTicks(&s.npc.Mobile, 32, nil, &s.player.Mobile, "ice")
	start := s.npc.Location()
	droppedAt := int64(-1)
	for cycle := int64(100); cycle < 132; cycle++ {
		s.run(cycle)
		if droppedAt < 0 && s.npc.GetCombat().Target() == nil {
			droppedAt = cycle
		}
	}
	if droppedAt < 0 {
		t.Fatalf("disengaged frozen NPC never dropped its target")
	}
	if droppedAt > 125 {
		t.Errorf("target dropped at cycle %d, want by ~125 (20-cycle give-up from 100)", droppedAt)
	}
	if s.npc.Location() != start {
		t.Errorf("NPC moved while frozen: %v -> %v", start, s.npc.Location())
	}
	if got := s.playerHP(); got != 99 {
		t.Errorf("player took damage from an out-of-reach frozen NPC: HP %d", got)
	}
}

// TestInFlightHitLandsThroughFreeze: a hit already in flight
// when the freeze lands still executes on its reveal cycle.
func TestInFlightHitLandsThroughFreeze(t *testing.T) {
	installStandardSpells(t)
	s := freezeTestSetup(t, 3000, 3000, 3005, 3000)
	spell := GetCombatSpell(1152) // Wind Strike.
	s.player.GetCombat().SetCastSpell(spell)
	hits := MagicMethod.Hits(&s.player.Mobile, &s.npc.Mobile)
	if len(hits) != 1 {
		t.Fatalf("Wind Strike hits = %d, want 1", len(hits))
	}
	hit := hits[0]
	reveal := int64(100 + hit.Delay())
	s.npc.GetCombat().HitQueue().AddPendingHit(hit, reveal)
	FreezeTicks(&s.npc.Mobile, 20, nil, &s.player.Mobile, "ice")
	hpBefore := s.npc.Hitpoints
	for cycle := int64(100); cycle <= reveal; cycle++ {
		s.run(cycle)
	}
	if s.npc.Hitpoints >= hpBefore {
		t.Errorf("in-flight hit did not land through freeze: NPC HP %d -> %d", hpBefore, s.npc.Hitpoints)
	}
}

// TestRetaliationWhileFrozen: a hit on a frozen NPC still
// acquires the attacker as its target; pursuit waits for
// thaw, then engages.
func TestRetaliationWhileFrozen(t *testing.T) {
	installStandardSpells(t)
	s := freezeTestSetup(t, 3000, 3000, 3003, 3000)
	FreezeTicks(&s.npc.Mobile, 16, nil, &s.player.Mobile, "ice")
	spell := GetCombatSpell(1152) // Wind Strike.
	s.player.GetCombat().SetCastSpell(spell)
	hits := MagicMethod.Hits(&s.player.Mobile, &s.npc.Mobile)
	hit := hits[0]
	reveal := int64(100 + hit.Delay())
	s.npc.GetCombat().HitQueue().AddPendingHit(hit, reveal)
	start := s.npc.Location()
	for cycle := int64(100); cycle <= reveal+2; cycle++ {
		s.run(cycle)
	}
	if s.npc.GetCombat().Target() != &s.player.Mobile {
		t.Fatalf("frozen NPC did not retaliate-acquire its attacker")
	}
	if s.npc.Location() != start {
		t.Errorf("NPC moved while frozen: %v -> %v", start, s.npc.Location())
	}
	for cycle := reveal + 3; cycle < 140; cycle++ {
		s.run(cycle)
	}
	if got := s.playerHP(); got >= 99 {
		t.Errorf("NPC never hit after thaw: HP %d, want < 99", got)
	}
}
