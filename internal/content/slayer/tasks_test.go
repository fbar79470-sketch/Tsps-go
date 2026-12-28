package slayer

import (
	"encoding/json"
	"io"
	"log"
	"slices"
	"strconv"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

func TestWeightedPick(t *testing.T) {
	s := newTestShared(t)
	entries := s.tables.Masters[5].Tasks
	s.rand = func() float64 { return 0 }
	if got := s.weightedPick(entries); got.Task.ID != 1 {
		t.Errorf("rand 0 picks task %d, want 1 (goblins)", got.Task.ID)
	}
	s.rand = func() float64 { return 0.99 }
	if got := s.weightedPick(entries); got.Task.ID != 98 {
		t.Errorf("rand 0.99 picks task %d, want 98 (boss)", got.Task.ID)
	}
	// A zero total falls through to the last entry, as TS does.
	zero := []*MasterTaskRow{{Task: entries[0].Task, Weight: 0}, {Task: entries[1].Task, Weight: 0}}
	if got := s.weightedPick(zero); got.Task.ID != 2 {
		t.Errorf("zero total picks task %d, want 2 (last)", got.Task.ID)
	}
}

func TestEligible(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	maxOutPlayer(p)
	master := s.tables.Masters[5]
	blocked := map[int]bool{}
	goblinRow := master.Tasks[0]
	if !s.eligible(p, master, goblinRow, blocked) {
		t.Errorf("goblins should be eligible for a maxed player")
	}
	demonRow := master.Tasks[1]
	if !s.eligible(p, master, demonRow, blocked) {
		t.Errorf("abyssal demons should be eligible for a maxed player")
	}
	// The Slayer level gates the task (TaskLevel 85).
	setLevel(p, game.SkillSlayer, 84)
	if s.eligible(p, master, demonRow, blocked) {
		t.Errorf("abyssal demons should not be eligible at Slayer 84")
	}
	setLevel(p, game.SkillSlayer, 99)
	// The combat level gates the task (bloodveld MinCombat 50).
	setLevel(p, game.SkillAttack, 1)
	setLevel(p, game.SkillStrength, 1)
	setLevel(p, game.SkillDefence, 1)
	setLevel(p, game.SkillRanged, 1)
	setLevel(p, game.SkillMagic, 1)
	setLevel(p, game.SkillPrayer, 1)
	setLevel(p, game.SkillHitpoints, 10)
	if s.eligible(p, master, master.Tasks[2], blocked) {
		t.Errorf("bloodveld should not be eligible below combat 50")
	}
	// A blocked task is not eligible.
	if s.eligible(p, master, goblinRow, map[int]bool{1: true}) {
		t.Errorf("a blocked task should not be eligible")
	}
	// The Boss row needs a boss choice; Krystilia's only boss
	// is Dagannoth Rex, which the fixture player qualifies for.
	krystilia := s.tables.Masters[7]
	if !s.eligible(p, krystilia, krystilia.Tasks[1], blocked) {
		t.Errorf("Krystilia's Boss row should be eligible")
	}
}

func TestMeetsMaster(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	maxOutPlayer(p)
	if !s.meetsMaster(p, s.tables.Masters[5]) {
		t.Errorf("maxed player should meet Duradel")
	}
	setLevel(p, game.SkillSlayer, 49)
	if s.meetsMaster(p, s.tables.Masters[5]) {
		t.Errorf("Slayer 49 should not meet Duradel (needs 50)")
	}
}

func TestRollAmount(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	// Boss amounts are 3-35.
	s.rand = func() float64 { return 0 }
	if got := s.rollAmount(p, s.tables.Masters[5].Tasks[3], 5); got != 3 {
		t.Errorf("boss amount with rand 0 = %d, want 3", got)
	}
	s.rand = func() float64 { return 0.999 }
	if got := s.rollAmount(p, s.tables.Masters[5].Tasks[3], 5); got != 35 {
		t.Errorf("boss amount with rand ~1 = %d, want 35", got)
	}
	// A plain row rolls min..max (110-170).
	s.rand = func() float64 { return 0.5 }
	if got := s.rollAmount(p, s.tables.Masters[5].Tasks[0], 0); got != 140 {
		t.Errorf("goblin amount with rand 0.5 = %d, want 140", got)
	}
}

func TestRollBoss(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	maxOutPlayer(p)
	// Krystilia has a single boss: Dagannoth Rex (5).
	if got := s.rollBoss(p, nil, s.tables.Masters[7]); got != 5 {
		t.Errorf("Krystilia rollBoss = %d, want 5", got)
	}
	// An `allowed` filter that rejects everything gives 0.
	if got := s.rollBoss(p, func(*TaskRow) bool { return false }, s.tables.Masters[7]); got != 0 {
		t.Errorf("rollBoss with no allowed boss = %d, want 0", got)
	}
	// Duradel's two bosses are both in range.
	got := s.rollBoss(p, nil, s.tables.Masters[5])
	if got != 5 && got != 6 {
		t.Errorf("Duradel rollBoss = %d, want 5 or 6", got)
	}
}

func TestStreakMultiplier(t *testing.T) {
	cases := map[int]int{1: 1, 5: 1, 9: 1, 10: 5, 20: 5, 50: 15, 100: 25, 250: 35, 1000: 50, 2000: 50}
	for streak, want := range cases {
		if got := streakMultiplier(streak); got != want {
			t.Errorf("streakMultiplier(%d) = %d, want %d", streak, got, want)
		}
	}
}

func TestGrantPointsCap(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	setVarbitDirect(t, s, p, "slayer_points", slayerPointsCap-10)
	s.grantPoints(p, 100)
	if got := s.points(p); got != slayerPointsCap {
		t.Errorf("points after over-cap grant = %d, want %d (cap)", got, slayerPointsCap)
	}
	s.grantPoints(p, -50)
	if got := s.points(p); got != slayerPointsCap {
		t.Errorf("points after negative grant = %d, want %d (unchanged)", got, slayerPointsCap)
	}
}

func TestTaskRewardDefaults(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	reward := s.taskReward(p, 5)
	if reward.FreeTasks != 4 {
		t.Errorf("FreeTasks = %d, want 4", reward.FreeTasks)
	}
	if reward.Multiplier != 1 {
		t.Errorf("Multiplier = %v, want 1", reward.Multiplier)
	}
	if reward.Master != "Duradel" {
		t.Errorf("Master = %q, want Duradel", reward.Master)
	}
}

func TestCompleteFreeTasksThenPoints(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("alice")
	maxOutPlayer(p)
	master := s.tables.Masters[5]
	entry := master.Tasks[0]
	// Assign a goblin task, then complete it four times: the
	// first four pay nothing (freeTasks), the fifth pays 15.
	for i := 0; i < 5; i++ {
		s.assign(p, master)
		_ = entry
		task := s.taskContextOf(p)
		if task.Task.Row == nil {
			t.Fatalf("iteration %d: no task assigned", i)
		}
		s.complete(p, task)
		wantPoints := 0
		if i == 4 {
			wantPoints = 15
		}
		if got := s.points(p); got != wantPoints {
			t.Errorf("after %d completions points = %d, want %d", i+1, got, wantPoints)
		}
		if got := s.streak(p, 5); got != i+1 {
			t.Errorf("after %d completions streak = %d, want %d", i+1, got, i+1)
		}
	}
	// The fifth completion's message names the points.
	if !sess.hasMessage("15 points") {
		t.Errorf("no 15-points message; messages: %v", sess.messages)
	}
	// A no-points master (Turael) says so instead.
	p2, sess2 := newTestPlayer("bob")
	maxOutPlayer(p2)
	setLevel(p2, game.SkillSlayer, 1)
	s.assign(p2, s.tables.Masters[1])
	s.complete(p2, s.taskContextOf(p2))
	if !sess2.hasMessage("more advanced Slayer Master") {
		t.Errorf("Turael completion should say the master pays no points; messages: %v", sess2.messages)
	}
}

func TestKeyDenominators(t *testing.T) {
	// Brimstone: >=350 -> 50; >=100 -> 120 - floor(L/5); else
	// 100 + floor((100-L)^2/5).
	cases := map[int]int{1: 2060, 50: 600, 80: 180, 99: 100, 100: 100, 150: 90, 349: 51, 350: 50, 400: 50}
	for level, want := range cases {
		if got := brimstoneDenominator(level); got != want {
			t.Errorf("brimstoneDenominator(%d) = %d, want %d", level, got, want)
		}
	}
	// Larran's: >350 -> 50; >80 -> floor(-5/27 * L) + 115;
	// else floor(3/10 * (80-L)^2) + 100. (TS floors; a
	// truncation toward zero gives the wrong answer for the
	// negative branch, e.g. L=100 is 96, not 97.)
	larran := map[int]int{1: 1972, 80: 100, 81: 100, 100: 96, 200: 77, 350: 50, 351: 50}
	for level, want := range larran {
		if got := larranDenominator(level); got != want {
			t.Errorf("larranDenominator(%d) = %d, want %d", level, got, want)
		}
	}
}

func TestSuperiorUniqueChance(t *testing.T) {
	s := newTestShared(t)
	// uniqueChance = 200 - (level+55)^2/125, min 1.
	// Level 1: 200 - 56^2/125 = 174.912.
	SetNpcSlayerLevel(func(id int) int { return 1 })
	t.Cleanup(func() { SetNpcSlayerLevel(nil) })
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200, Z: 0})
	if got := s.uniqueChance(npc); got < 174.9 || got > 174.92 {
		t.Errorf("uniqueChance(level 1) = %v, want ~174.912", got)
	}
	// Level 100: 200 - 155^2/125 = 200 - 192.2 = 7.8.
	SetNpcSlayerLevel(func(id int) int { return 100 })
	if got := s.uniqueChance(npc); got < 7.79 || got > 7.81 {
		t.Errorf("uniqueChance(level 100) = %v, want ~7.8", got)
	}
	SetNpcSlayerLevel(func(id int) int { return 500 })
	if got := s.uniqueChance(npc); got != 1 {
		t.Errorf("uniqueChance(level 500) = %v, want 1 (floor)", got)
	}
}

func TestSteppedValue(t *testing.T) {
	if got := steppedValue(7, 23, func() float64 { return 0 }); got != 10 {
		t.Errorf("steppedValue(7, 23, 0) = %d, want 10", got)
	}
	if got := steppedValue(7, 23, func() float64 { return 0.999 }); got != 20 {
		t.Errorf("steppedValue(7, 23, ~1) = %d, want 20", got)
	}
	if got := steppedValue(1, 3, func() float64 { return 0.5 }); got != 1 {
		t.Errorf("steppedValue(1, 3) = %d, want 1 (no multiple of 5 fits)", got)
	}
	if got := steppedValue(5, 25, func() float64 { return 0.5 }); got != 15 {
		t.Errorf("steppedValue(5, 25, 0.5) = %d, want 15", got)
	}
}

func TestBlockSlotQuestPoints(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	setVarbitDirect(t, s, p, "slayer_master_in_focus", 5)
	// Slot 1 needs 50 quest points; slot 6 needs 300.
	if s.slotOpen(p, "1") {
		t.Errorf("slot 1 should be closed at 0 quest points")
	}
	// quest points live on varp 101 directly (the fixture
	// varps map has no quest-points entry; set it raw).
	p.Session.(*fakeSession).varps[questPointsVarp] = 50
	if !s.slotOpen(p, "1") {
		t.Errorf("slot 1 should open at 50 quest points")
	}
	if s.slotOpen(p, "6") {
		t.Errorf("slot 6 should be closed at 50 quest points")
	}
	p.Session.(*fakeSession).varps[questPointsVarp] = 300
	if !s.slotOpen(p, "6") {
		t.Errorf("slot 6 should open at 300 quest points")
	}
	// The diary slot needs the Lumbridge elite varbit.
	if s.slotOpen(p, "diary") {
		t.Errorf("diary slot should be closed without the elite diary")
	}
	p.Session.(*fakeSession).varbits[lumbridgeEliteVarbit] = 1
	if !s.slotOpen(p, "diary") {
		t.Errorf("diary slot should open with the elite diary")
	}
}

func TestCombatGate(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("alice")
	p.GetCombat() // binds the player identity for AsPlayer
	SetNpcSlayerLevel(func(id int) int { return 85 })
	t.Cleanup(func() { SetNpcSlayerLevel(nil) })
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200, Z: 0})
	npc.GetCombat() // binds the NPC identity for AsNPC
	event := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &npc.Mobile}
	s.canAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Errorf("attack below Slayer 85 should be vetoed (Allow=false), got %v", event.Allow)
	}
	if !sess.hasMessage("higher Slayer level") {
		t.Errorf("refusal should say a higher Slayer level is needed; messages: %v", sess.messages)
	}
	// At the level, the attack goes through (no opinion).
	setLevel(p, game.SkillSlayer, 85)
	event2 := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &npc.Mobile}
	s.canAttack(event2)
	if event2.Allow != nil {
		t.Errorf("attack at Slayer 85 should pass through (Allow nil), got %v", event2.Allow)
	}
	// A monster with no requirement (level 1) never gates.
	SetNpcSlayerLevel(func(id int) int { return 1 })
	setLevel(p, game.SkillSlayer, 1)
	event3 := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &npc.Mobile}
	s.canAttack(event3)
	if event3.Allow != nil {
		t.Errorf("attack on a level-1 monster should pass through (Allow nil), got %v", event3.Allow)
	}
	// A non-NPC target passes through: no veto, no message.
	SetNpcSlayerLevel(func(id int) int { return 85 })
	other, _ := newTestPlayer("bob")
	other.GetCombat()
	event4 := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &other.Mobile}
	s.canAttack(event4)
	if event4.Allow != nil {
		t.Errorf("attack on a player should pass through (Allow nil), got %v", event4.Allow)
	}
	// A non-player attacker passes through.
	event5 := &plugins.CanAttackEvent{Attacker: &npc.Mobile, Target: &npc.Mobile}
	s.canAttack(event5)
	if event5.Allow != nil {
		t.Errorf("attack by an NPC should pass through (Allow nil), got %v", event5.Allow)
	}
}

// TestBlockedTaskIDs pins the block-varbit read-through:
// blockedTaskIDs reads the per-master block varbits out of
// the same VarbitID map LoadFromCache populates, so a blocked
// task is excluded from assignment (eligible).
func TestBlockedTaskIDs(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("alice")
	master := s.tables.Masters[1] // Turael
	if master == nil {
		t.Fatal("Turael missing from fixture masters")
	}
	// The fixture tables resolve no block varbits; install
	// one, as LoadFromCache does against the real cache.
	s.tables.VarbitIDs["slayer_blocked_turael_1"] = 17812
	entry := master.Tasks[0] // Goblins
	if entry == nil || entry.Task == nil || entry.Task.ID != 1 {
		t.Fatalf("Turael's first task = %+v, want Goblins (id 1)", entry)
	}
	// Unblocked: the task is eligible.
	blocked := map[int]bool{}
	for _, id := range s.blockedTaskIDs(p, master) {
		blocked[id] = true
	}
	if !s.eligible(p, master, entry, blocked) {
		t.Errorf("unblocked Goblins should be eligible")
	}
	// Blocked: the varbit holds the task id, blockedTaskIDs
	// returns it, and the task is ineligible.
	sess.varbits[17812] = 1
	got := s.blockedTaskIDs(p, master)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("blockedTaskIDs = %v, want [1]", got)
	}
	blocked = map[int]bool{}
	for _, id := range got {
		blocked[id] = true
	}
	if s.eligible(p, master, entry, blocked) {
		t.Errorf("blocked Goblins should be ineligible")
	}
}

func TestGearRules(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillHitpoints, 99)
	// A banshee hits 6 unprotected.
	banshee := gearMonsterByName("Banshee")
	if banshee == nil || banshee.Hit != 6 {
		t.Fatalf("banshee rule = %+v, want hit 6", banshee)
	}
	if got := s.unprotectedHit(banshee, p); got != 6 {
		t.Errorf("unprotected banshee hit = %d, want 6", got)
	}
	// A fever spider hits 12.5% of max Hitpoints (99 -> 12).
	spider := gearMonsterByName("Fever spider")
	if spider == nil {
		t.Fatalf("fever spider rule missing")
	}
	if got := s.unprotectedHit(spider, p); got != 12 {
		t.Errorf("unprotected fever spider hit = %d, want 12", got)
	}
	// A sourhog hits 20-30.
	sourhog := gearMonsterByName("Sourhog")
	if sourhog == nil || !sourhog.HasHitRange || sourhog.HitRange != [2]int{20, 30} {
		t.Fatalf("sourhog rule = %+v, want hitRange [20 30]", sourhog)
	}
	// Kurask/turoth are immune except to leaf-bladed weapons,
	// broad ammo and Magic Dart.
	if !isImmuneMonster("Kurask") || !isImmuneMonster("Turoth") {
		t.Errorf("kurask/turoth should be immune monsters")
	}
	if isImmuneMonster("Gargoyle") {
		t.Errorf("gargoyle should not be immune")
	}
	// Slayer helmet recognition covers every recolour.
	if !isSlayerHelmet("Slayer helmet (i)") || !isSlayerHelmet("Twisted slayer helmet") || isSlayerHelmet("Earmuffs") {
		t.Errorf("isSlayerHelmet misclassified a helmet name")
	}
	// Protection: earmuffs protect from a banshee.
	p.SetItemDefinitions(&fakeItemDefs{names: map[int]string{1001: "Earmuffs"}})
	p.Equipment().Set(2, game.NewItem(1001, 1))
	if !s.protectedFrom(p, banshee) {
		t.Errorf("earmuffs should protect from a banshee")
	}
	if s.protectedFrom(p, spider) {
		t.Errorf("earmuffs should not protect from a fever spider")
	}
}

// namedNPC builds a combat-bound NPC whose name resolves
// through the fixture tables (the definition is the DEFAULT
// shape, which carries no name, so npcName falls back to
// Tables.NPCName).
func namedNPC(s *shared, id int, name string) *game.NPC {
	npc := game.NewNPC(id, game.Location{X: 3200, Y: 3200, Z: 0})
	npc.GetCombat() // binds the NPC identity for AsNPC
	if s.tables.npcNames == nil {
		s.tables.npcNames = map[int]string{}
	}
	s.tables.npcNames[id] = name
	return npc
}

func TestEquipmentHitRoll(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	p.GetCombat() // binds the player identity for AsPlayer
	banshee := namedNPC(s, 1, "Banshee")
	// Unprotected: forced accurate + max, no prayer bypass.
	roll := &plugins.CombatHitRollEvent{Attacker: &banshee.Mobile, Target: &p.Mobile, CombatType: plugins.CombatTypeMelee}
	s.hitRoll(roll)
	if !roll.ForceAccurate || !roll.ForceMaxHit {
		t.Errorf("unprotected banshee roll = accurate %v max %v, want both true", roll.ForceAccurate, roll.ForceMaxHit)
	}
	if roll.BypassProtectionPrayer {
		t.Errorf("banshee should not bypass protection prayer")
	}
	// An aberrant spectre bypasses protection prayer.
	spectre := namedNPC(s, 2, "Aberrant spectre")
	roll2 := &plugins.CombatHitRollEvent{Attacker: &spectre.Mobile, Target: &p.Mobile, CombatType: plugins.CombatTypeMelee}
	s.hitRoll(roll2)
	if !roll2.BypassProtectionPrayer {
		t.Errorf("aberrant spectre should bypass protection prayer")
	}
	// Protected (earmuffs): nothing forced.
	p.SetItemDefinitions(&fakeItemDefs{names: map[int]string{1001: "Earmuffs"}})
	p.Equipment().Set(2, game.NewItem(1001, 1))
	roll3 := &plugins.CombatHitRollEvent{Attacker: &banshee.Mobile, Target: &p.Mobile, CombatType: plugins.CombatTypeMelee}
	s.hitRoll(roll3)
	if roll3.ForceAccurate || roll3.ForceMaxHit || roll3.BypassProtectionPrayer {
		t.Errorf("protected banshee roll should force nothing, got %+v", roll3)
	}
	// Wrong direction (player attacking): nothing forced.
	roll4 := &plugins.CombatHitRollEvent{Attacker: &p.Mobile, Target: &banshee.Mobile, CombatType: plugins.CombatTypeMelee}
	s.hitRoll(roll4)
	if roll4.ForceAccurate || roll4.ForceMaxHit {
		t.Errorf("player attacking should force nothing, got %+v", roll4)
	}
}

func TestEquipmentHitDamage(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	p.GetCombat()
	// Kurask, bare-handed: zeroed.
	kurask := namedNPC(s, 3, "Kurask")
	dmg := game.NewHitDamage(12, game.HitMaskBlue)
	s.hitDamage(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &kurask.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg, Accurate: true})
	if dmg.Damage() != 0 {
		t.Errorf("bare-handed kurask hit = %d, want 0", dmg.Damage())
	}
	// Leaf-bladed weapon: untouched.
	p.SetItemDefinitions(&fakeItemDefs{names: map[int]string{2001: "Leaf-bladed sword"}})
	p.Equipment().Set(game.WeaponSlot, game.NewItem(2001, 1))
	dmg2 := game.NewHitDamage(12, game.HitMaskBlue)
	s.hitDamage(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &kurask.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg2, Accurate: true})
	if dmg2.Damage() != 12 {
		t.Errorf("leaf-bladed kurask hit = %d, want 12", dmg2.Damage())
	}
	// Harpie bug swarm without its lantern: zeroed.
	swarm := namedNPC(s, 4, "Harpie Bug Swarm")
	dmg3 := game.NewHitDamage(12, game.HitMaskBlue)
	s.hitDamage(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &swarm.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg3, Accurate: true})
	if dmg3.Damage() != 0 {
		t.Errorf("lantern-less harpie bug swarm hit = %d, want 0", dmg3.Damage())
	}
	// With the lantern: untouched.
	p.SetItemDefinitions(&fakeItemDefs{names: map[int]string{2001: "Leaf-bladed sword", 2002: "Lit bug lantern"}})
	p.Equipment().Set(0, game.NewItem(2002, 1))
	dmg4 := game.NewHitDamage(12, game.HitMaskBlue)
	s.hitDamage(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &swarm.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg4, Accurate: true})
	if dmg4.Damage() != 12 {
		t.Errorf("lantern-wearing harpie bug swarm hit = %d, want 12", dmg4.Damage())
	}
	// Banshee -> unprotected player: the hit lands at the
	// gear value (6), accurate.
	banshee := namedNPC(s, 5, "Banshee")
	q, _ := newTestPlayer("victim")
	q.GetCombat()
	setLevel(q, game.SkillHitpoints, 99)
	dmg5 := game.NewHitDamage(3, game.HitMaskBlue)
	ev5 := &plugins.CombatHitDamageEvent{Attacker: &banshee.Mobile, Target: &q.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg5, Accurate: false}
	s.hitDamage(ev5)
	if dmg5.Damage() != 6 || !ev5.Accurate {
		t.Errorf("unprotected banshee hit = %d accurate %v, want 6 true", dmg5.Damage(), ev5.Accurate)
	}
	// Protected victim: untouched.
	q.SetItemDefinitions(&fakeItemDefs{names: map[int]string{1001: "Earmuffs"}})
	q.Equipment().Set(2, game.NewItem(1001, 1))
	dmg6 := game.NewHitDamage(3, game.HitMaskBlue)
	ev6 := &plugins.CombatHitDamageEvent{Attacker: &banshee.Mobile, Target: &q.Mobile, CombatType: plugins.CombatTypeMelee, Damage: dmg6, Accurate: false}
	s.hitDamage(ev6)
	if dmg6.Damage() != 3 || ev6.Accurate {
		t.Errorf("protected banshee hit = %d accurate %v, want 3 false", dmg6.Damage(), ev6.Accurate)
	}
}

func TestEquipmentHitResolved(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	p.GetCombat()
	setLevel(p, game.SkillAttack, 10)
	setLevel(p, game.SkillDefence, 10)
	// Sourhog: drains 90% of current Attack/Defence
	// (10 -> 1) and force-chats.
	sourhog := namedNPC(s, 6, "Sourhog")
	s.hitResolved(&plugins.CombatHitResolvedEvent{Attacker: &sourhog.Mobile, Target: &p.Mobile})
	if got := p.Skills().CurrentLevel(game.SkillAttack); got != 1 {
		t.Errorf("sourhog Attack after drain = %d, want 1", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillDefence); got != 1 {
		t.Errorf("sourhog Defence after drain = %d, want 1", got)
	}
	if chat := p.GetForcedChat(); chat == nil || *chat != "Argh! My eyes!" {
		t.Errorf("sourhog force chat = %v, want \"Argh! My eyes!\"", chat)
	}
	// Protected victim: no drain, no chat.
	q, _ := newTestPlayer("victim")
	q.GetCombat()
	setLevel(q, game.SkillAttack, 10)
	setLevel(q, game.SkillDefence, 10)
	q.SetItemDefinitions(&fakeItemDefs{names: map[int]string{1002: "Reinforced goggles"}})
	q.Equipment().Set(2, game.NewItem(1002, 1))
	s.hitResolved(&plugins.CombatHitResolvedEvent{Attacker: &sourhog.Mobile, Target: &q.Mobile})
	if got := q.Skills().CurrentLevel(game.SkillAttack); got != 10 {
		t.Errorf("protected Attack after sourhog = %d, want 10", got)
	}
	if chat := q.GetForcedChat(); chat != nil {
		t.Errorf("protected victim should not force-chat, got %q", *chat)
	}
}

func TestCaveHorrorScream(t *testing.T) {
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillHitpoints, 99)
	if got := screamDamage(p); got != 9 {
		t.Errorf("scream damage at 99 Hitpoints = %d, want 9", got)
	}
	setLevel(p, game.SkillHitpoints, 10)
	if got := screamDamage(p); got != 1 {
		t.Errorf("scream damage at 10 Hitpoints = %d, want 1", got)
	}
	// A fresh player at Hitpoints 5: set the experience to 0
	// first — MaxLevel is the max of the set level and the
	// XP-derived level, and a fresh player starts with
	// level-10 Hitpoints XP, which setLevel cannot lower.
	low := game.NewPlayer("low", game.Location{X: 3200, Y: 3200, Z: 0})
	low.Skills().SetExperience(game.SkillHitpoints, 0)
	low.Skills().SetMaxLevel(game.SkillHitpoints, 5)
	low.Skills().SetCurrentLevel(game.SkillHitpoints, 5, true)
	if got := screamDamage(low); got != 0 {
		t.Errorf("scream damage at 5 Hitpoints = %d, want 0", got)
	}
}

func TestSlayerTowerGeometry(t *testing.T) {
	s := newTestShared(t)
	in := []game.Location{
		{X: 3425, Y: 3550, Z: 0}, // Slayer Tower floors (area 9)
		{X: 3400, Y: 9950, Z: 3}, // basement
		{X: 1695, Y: 4575, Z: 0}, // Grotesque Guardians roof
	}
	for _, loc := range in {
		if !s.inSlayerTower(loc) {
			t.Errorf("location %+v should be in the Slayer Tower", loc)
		}
	}
	out := []game.Location{
		{X: 3200, Y: 3200, Z: 0},
		{X: 3400, Y: 9950, Z: 0}, // basement is z 3, not 0
		{X: 1700, Y: 4600, Z: 0}, // just outside the roof bounds
	}
	// NOTE: the roof bounds carry no z (the Grotesque
	// Guardians data is [minX, maxX, minY, maxY] only), so
	// the roof check is z-agnostic, as in TS.
	for _, loc := range out {
		if s.inSlayerTower(loc) {
			t.Errorf("location %+v should not be in the Slayer Tower", loc)
		}
	}
}

func TestFinisherLookupAndSprays(t *testing.T) {
	s := newTestShared(t)
	gargoyle := s.finisherByName("Gargoyle")
	if gargoyle == nil || gargoyle.Threshold != 9 || gargoyle.UnlockBit != 0 {
		t.Fatalf("gargoyle finisher = %+v, want threshold 9 unlockBit 0", gargoyle)
	}
	zygomite := s.finisherByName("Zygomite")
	if zygomite == nil || len(zygomite.Sprays) != 10 || zygomite.EmptySpray != 7431 {
		t.Fatalf("zygomite finisher = %+v, want 10 sprays ending at empty 7431", zygomite)
	}
	// A spray steps to the next charge: 7421 -> 7422, and the
	// last charge (7430) -> the empty spray (7431).
	p, _ := newTestPlayer("alice")
	p.Inventory().Adds(7421, 1)
	s.spendFinisherItem(p, zygomite, 7421, "spray")
	if got := p.Inventory().GetAmount(7422); got != 1 {
		t.Errorf("after using 7421 the inventory holds %d of 7422, want 1", got)
	}
	p.Inventory().DeleteNumber(7422, 1)
	p.Inventory().Adds(7430, 1)
	s.spendFinisherItem(p, zygomite, 7430, "spray")
	if got := p.Inventory().GetAmount(7431); got != 1 {
		t.Errorf("after using 7430 the inventory holds %d of 7431, want 1", got)
	}
	// Fungicide refills a spray to full (7421).
	p.Inventory().Adds(fungicideItemID, 1)
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: fungicideItemID, UsedWithItemID: 7431,
	}
	s.fungicideRefill(event)
	if got := p.Inventory().GetAmount(7421); got != 1 {
		t.Errorf("after fungicide the inventory holds %d of 7421, want 1", got)
	}
	if got := p.Inventory().GetAmount(fungicideItemID); got != 0 {
		t.Errorf("fungicide should be consumed, %d left", got)
	}
}

func TestBraceletCharges(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	if got := s.braceletCharges(p, "slayer:slaughter-charges"); got != 30 {
		t.Errorf("default bracelet charges = %d, want 30", got)
	}
	// The proc chance is 25% by default.
	s.rand = func() float64 { return 0.1 }
	procced, consume := s.braceletProc(p, nil, "slaughter")
	if !procced || !consume {
		t.Errorf("braceletProc(rand 0.1) = (%v, %v), want (true, true)", procced, consume)
	}
	s.rand = func() float64 { return 0.9 }
	procced, _ = s.braceletProc(p, nil, "slaughter")
	if procced {
		t.Errorf("braceletProc(rand 0.9) should not proc")
	}
	// Spending charges counts down; the last charge resets
	// the attribute to full for the next bracelet.
	setAttr(p, "slayer:slaughter-charges", 2)
	suffix := s.spendBraceletCharge(p, "slayer:slaughter-charges", s.isSlaughterBracelet)
	if suffix != "It has 1 charge left." {
		t.Errorf("spend suffix with 1 left = %q", suffix)
	}
	suffix = s.spendBraceletCharge(p, "slayer:slaughter-charges", s.isSlaughterBracelet)
	if got := s.braceletCharges(p, "slayer:slaughter-charges"); got != 30 {
		t.Errorf("charges after the last one = %d, want 30 (reset)", got)
	}
	if suffix == "" {
		t.Errorf("spend suffix on the last charge should name the crumble")
	}
}

// TestRegisterStatePersistsSlayerAttributes is the regression
// test for the Phase 54 live finding: the task snapshot and
// the bracelet charges were set with SetAttribute but never
// registered for save/restore, so a task did not survive a
// relogin (the live save held no slayer:varps after an
// assignment). Every Slayer attribute TS persists
// (State/Tasks/Bracelets/Offer.Slayer.js) must be registered:
// the varps snapshot and task XP with no default, the
// bracelet charges defaulting to full (30), the previous task
// defaulting to 0, the offered tasks defaulting to [].
func TestRegisterStatePersistsSlayerAttributes(t *testing.T) {
	persist.ResetAttributeRegistryForTest()
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name:     "SlayerProbe",
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0)})
	hub.Load()
	if api == nil {
		t.Fatal("probe plugin never received an Api")
	}
	s := newShared(api)
	s.tables = fixtureTables()
	s.registerState()
	s.registerBracelets()
	s.registerTasks()
	s.registerOffer()
	keys := persist.PersistentAttributeKeys()
	for _, key := range []string{
		"slayer:varps", slaughterChargesAttribute, expeditiousChargesAttribute,
		taskXPAttribute, previousTaskAttribute, offerAttribute,
	} {
		if !slices.Contains(keys, key) {
			t.Errorf("attribute %q is not registered (registered: %v)", key, keys)
		}
	}
}

// TestSnapshotVarpsRoundTrip is the shape half of the same
// live finding: the snapshot must survive a JSON round trip
// (the persist layer decodes a loaded value as
// map[string]any with float64 numbers), and restore() must
// re-send the varps from that shape.
func TestSnapshotVarpsRoundTrip(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	countID, _ := s.tables.VarpID("slayer_count")
	targetID, _ := s.tables.VarpID("slayer_target")
	setVarpDirect(t, s, p, "slayer_count", 20)
	setVarpDirect(t, s, p, "slayer_target", 6)
	s.save(p)
	raw, err := json.Marshal(attr(p, "slayer:varps"))
	if err != nil {
		t.Fatalf("marshalling the snapshot: %v", err)
	}
	var loaded any
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshalling the snapshot: %v", err)
	}
	parsed := snapshotVarps(loaded)
	if parsed[countID] != 20 || parsed[targetID] != 6 {
		t.Errorf("snapshot round trip = %v, want count 20 target 6", parsed)
	}
	// restore() re-sends the varps from the loaded shape.
	setVarpDirect(t, s, p, "slayer_count", 0)
	setVarpDirect(t, s, p, "slayer_target", 0)
	setAttr(p, "slayer:varps", loaded)
	s.restore(p)
	if got := p.Session.(*fakeSession).varps[countID]; got != 20 {
		t.Errorf("restored slayer_count = %d, want 20", got)
	}
	if got := p.Session.(*fakeSession).varps[targetID]; got != 6 {
		t.Errorf("restored slayer_target = %d, want 6", got)
	}
}

// TestSnapshotToggleVarbitsRoundTrip pins gap 37: the three
// Slayer toggle varbits persist in the TS "varbits"
// sub-object by name and restore as varbits, never as
// phantom varps.
func TestSnapshotToggleVarbitsRoundTrip(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("alice")
	countID, _ := s.tables.VarpID("slayer_count")
	superiorID, _ := s.tables.VarbitID("slayer_toggleoff_superiormobs")
	longerID, _ := s.tables.VarbitID("slayer_toggleoff_longerrevenants")
	setVarpDirect(t, s, p, "slayer_count", 20)
	setVarbitDirect(t, s, p, "slayer_toggleoff_superiormobs", 1)
	setVarbitDirect(t, s, p, "slayer_toggleoff_longerrevenants", 1)
	s.save(p)

	snapshot, ok := attr(p, "slayer:varps").(map[string]any)
	if !ok {
		t.Fatalf("snapshot type = %T, want map[string]any", attr(p, "slayer:varps"))
	}
	if _, ok := snapshot[strconv.Itoa(superiorID)]; ok {
		t.Fatalf("snapshot flattened superior toggle under numeric key %d: %v", superiorID, snapshot)
	}
	rawVarbits, ok := snapshot["varbits"].(map[string]any)
	if !ok {
		t.Fatalf("snapshot varbits = %T %v, want map[string]any", snapshot["varbits"], snapshot["varbits"])
	}
	if rawVarbits["slayer_toggleoff_superiormobs"] != 1 || rawVarbits["slayer_toggleoff_longerrevenants"] != 1 {
		t.Fatalf("snapshot varbits = %v, want both toggles set", rawVarbits)
	}

	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshalling the snapshot: %v", err)
	}
	var loaded any
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshalling the snapshot: %v", err)
	}
	sess.varps = make(map[int]int)
	sess.varbits = make(map[int]int)
	setAttr(p, "slayer:varps", loaded)
	s.restore(p)
	if got := sess.varps[countID]; got != 20 {
		t.Errorf("restored slayer_count = %d, want 20", got)
	}
	if got := sess.varbits[superiorID]; got != 1 {
		t.Errorf("restored superior toggle = %d, want 1", got)
	}
	if got := sess.varbits[longerID]; got != 1 {
		t.Errorf("restored longer-revenants toggle = %d, want 1", got)
	}
	if _, ok := sess.varps[superiorID]; ok {
		t.Errorf("restore sent phantom varp %d for superior toggle", superiorID)
	}
	if _, ok := sess.varps[longerID]; ok {
		t.Errorf("restore sent phantom varp %d for longer-revenants toggle", longerID)
	}
}

// TestRestoreLegacyToggleVarbitSnapshot checks that saves
// written by the old flat Go snapshot (toggle varbit id as
// a numeric key) still restore the toggle as a varbit.
func TestRestoreLegacyToggleVarbitSnapshot(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("alice")
	countID, _ := s.tables.VarpID("slayer_count")
	superiorID, _ := s.tables.VarbitID("slayer_toggleoff_superiormobs")
	setAttr(p, "slayer:varps", map[string]any{
		strconv.Itoa(countID):    float64(20),
		strconv.Itoa(superiorID): float64(1),
	})
	s.restore(p)
	if got := sess.varps[countID]; got != 20 {
		t.Errorf("restored slayer_count = %d, want 20", got)
	}
	if got := sess.varbits[superiorID]; got != 1 {
		t.Errorf("restored superior toggle = %d, want 1", got)
	}
	if _, ok := sess.varps[superiorID]; ok {
		t.Errorf("restore sent phantom varp %d for legacy superior toggle", superiorID)
	}
}

// TestBraceletChargesLoadedShape checks the charges read
// back from a loaded (float64) value instead of resetting
// to full.
func TestBraceletChargesLoadedShape(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("alice")
	setAttr(p, slaughterChargesAttribute, float64(17))
	if got := s.braceletCharges(p, slaughterChargesAttribute); got != 17 {
		t.Errorf("charges from a loaded value = %d, want 17", got)
	}
	setAttr(p, slaughterChargesAttribute, 17)
	if got := s.braceletCharges(p, slaughterChargesAttribute); got != 17 {
		t.Errorf("charges from an in-memory value = %d, want 17", got)
	}
}
