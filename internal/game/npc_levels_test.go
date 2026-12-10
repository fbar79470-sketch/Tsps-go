package game

import "testing"

// npcWithStats builds an NPC whose definition carries the
// given combat stats (slots 0..4 = Attack/Strength/Defence/
// Ranged/Magic; slot 6 = melee strength bonus, slot 8 =
// ranged strength bonus).
func npcWithStats(stats [18]int, maxHit int) *NPC {
	n := NewNPC(1, Location{X: 3200, Y: 3200, Z: 0})
	def := newCombatFakeDef()
	def.stats = stats
	def.maxHit = maxHit
	n.definition = def
	n.GetCombat()
	return n
}

func levelTestCycle(t *testing.T, cycle *int64) {
	t.Helper()
	SetCombatCycleSource(func() int64 { return *cycle })
	t.Cleanup(func() { SetCombatCycleSource(nil) })
}

func TestNPCDrainRestoration(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)

	if got := n.CurrentLevel(SkillDefence); got != 100 {
		t.Fatalf("undrained defence = %d, want 100", got)
	}
	n.SetCurrentLevels(SkillDefence, 95)
	if got := n.CurrentLevel(SkillDefence); got != 95 {
		t.Fatalf("drained defence = %d, want 95", got)
	}
	cycle = 1099
	if got := n.CurrentLevel(SkillDefence); got != 95 {
		t.Fatalf("defence at +99 = %d, want 95", got)
	}
	cycle = 1100
	if got := n.CurrentLevel(SkillDefence); got != 96 {
		t.Fatalf("defence at +100 = %d, want 96", got)
	}
	cycle = 1499
	if got := n.CurrentLevel(SkillDefence); got != 99 {
		t.Fatalf("defence at +499 = %d, want 99", got)
	}
	cycle = 1500
	if got := n.CurrentLevel(SkillDefence); got != 100 {
		t.Fatalf("defence at +500 = %d, want 100 (restored)", got)
	}
	if n.drainedLevels[2].active {
		t.Fatalf("drain entry still active after full restoration")
	}
}

func TestNPCDrainAnchorPreservedOnRewrite(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)

	n.SetCurrentLevels(SkillAttack, 95)
	cycle = 1050
	// A rewrite keeps the original anchor (NPC.ts:617), so
	// the next restore step lands at 1100, not 1150.
	n.SetCurrentLevels(SkillAttack, 90)
	cycle = 1100
	if got := n.CurrentLevel(SkillAttack); got != 91 {
		t.Fatalf("attack at 1100 = %d, want 91 (anchor preserved)", got)
	}
}

func TestNPCDrainPreviewClampAndImmune(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)

	n.SetStatMinimumLevel(SkillDefence, 97)
	if got := n.PreviewCurrentLevel(SkillDefence, 50); got != 97 {
		t.Fatalf("preview with floor 97 = %d, want 97", got)
	}
	n.SetCurrentLevels(SkillDefence, 50)
	if got := n.CurrentLevel(SkillDefence); got != 97 {
		t.Fatalf("drain with floor 97 = %d, want 97", got)
	}
	// A floor above base clamps to base (min(base, minimum)).
	n.SetStatMinimumLevel(SkillDefence, 150)
	if got := n.PreviewCurrentLevel(SkillDefence, 50); got != 100 {
		t.Fatalf("preview with floor 150 = %d, want 100", got)
	}
	// Immunity clears live drains and blocks new ones.
	n.SetStatMinimumLevel(SkillDefence, -1)
	n.SetCurrentLevels(SkillDefence, 90)
	n.SetStatDrainImmune(true)
	if got := n.CurrentLevel(SkillDefence); got != 100 {
		t.Fatalf("defence after immunity set = %d, want 100 (cleared)", got)
	}
	n.SetCurrentLevels(SkillDefence, 50)
	if got := n.CurrentLevel(SkillDefence); got != 100 {
		t.Fatalf("defence drained while immune = %d, want 100", got)
	}
	if got := n.PreviewCurrentLevel(SkillDefence, 99); got != 100 {
		t.Fatalf("immune preview(99) = %d, want 100", got)
	}
}

func TestNPCMaxLevelBoost(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)

	n.SetMaxLevelBoost(SkillDefence, 20)
	if got := n.MaxLevel(SkillDefence); got != 120 {
		t.Fatalf("boosted max defence = %d, want 120", got)
	}
	n.SetCurrentLevels(SkillDefence, 100)
	cycle = 3000
	if got := n.CurrentLevel(SkillDefence); got != 120 {
		t.Fatalf("defence restored to %d, want boosted 120", got)
	}
	n.SetMaxLevelBoost(SkillDefence, 0)
	if got := n.MaxLevel(SkillDefence); got != 100 {
		t.Fatalf("cleared boost max = %d, want 100", got)
	}
}

func TestNPCDrainReachesFormulas(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	// Strength 100, strength bonus 0, def maxHit 20.
	n := npcWithStats([18]int{100, 100, 100, 100, 100, 0, 0}, 20)
	c := combatantFor(&n.Mobile)

	if got := npcCurrentMaxHit(c, CombatTypeMelee); got != 20 {
		t.Fatalf("undrained max hit = %d, want 20", got)
	}
	n.SetCurrentLevels(SkillStrength, 50)
	// floor(0.5 + (50+9)*(0+64)/640) = floor(6.4) = 6.
	if got := npcCurrentMaxHit(c, CombatTypeMelee); got != 6 {
		t.Fatalf("drained max hit = %d, want 6", got)
	}
	// Magic max hit ignores drains (NPC.ts:656).
	if got := npcCurrentMaxHit(c, CombatTypeMagic); got != 20 {
		t.Fatalf("magic max hit = %d, want 20", got)
	}
	// The defence roll reads the drained level.
	before := effectiveDefenseLevel(c)
	n.SetCurrentLevels(SkillDefence, 50)
	after := effectiveDefenseLevel(c)
	if after >= before {
		t.Fatalf("defence level after drain = %d, want < %d", after, before)
	}
}

func TestNPCDrainCloneFresh(t *testing.T) {
	var cycle int64 = 1000
	levelTestCycle(t, &cycle)
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)
	n.SetCurrentLevels(SkillDefence, 50)
	clone := n.Clone()
	if got := clone.CurrentLevel(SkillDefence); got != 100 {
		t.Fatalf("clone defence = %d, want 100 (fresh)", got)
	}
}

func TestNPCUnsupportedSkillLevels(t *testing.T) {
	n := npcWithStats([18]int{100, 100, 100, 100, 100}, 20)
	if got := n.CurrentLevel(SkillWoodcutting); got != 0 {
		t.Fatalf("woodcutting level = %d, want 0", got)
	}
	n.SetCurrentLevels(SkillWoodcutting, 5) // no-op, no panic
	n.SetMaxLevelBoost(SkillWoodcutting, 5)
	n.SetStatMinimumLevel(SkillWoodcutting, 5)
}
