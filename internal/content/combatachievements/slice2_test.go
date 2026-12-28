package combatachievements

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- derived rules ---

func TestParseDerivedTime(t *testing.T) {
	cases := map[string]int{
		"54 seconds":              54,
		"1 minute":                60,
		"2 minutes":               120,
		"1 minute 45 seconds":     105,
		"1 minute and 30 seconds": 90,
		"1 minute, and 5 seconds": 65,
		"1:25":                    85,
		"1:00 minutes":            60,
		"":                        0,
	}
	for text, want := range cases {
		if got := parseDerivedTime(text); got != want {
			t.Errorf("parseDerivedTime(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestDerivedRuleFor(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	fight := &fightSummary{
		player: p, solo: true, ticks: 80, // 48 seconds
		dealt: []dealtHit{{typ: "MAGIC", damage: 10, weapon: -1}},
	}
	matching := []string{
		"Kill Vorkath in less than 54 seconds.",
		"Kill the Corporeal Beast in less than 1 minute, without a slayer task.",
		"Kill Skotizo without taking any damage.",
		"Kill Zulrah without taking any damage from her.",
		"Kill the Kalphite Queen with only magical attacks.",
		"Kill Bryophyta using only magical damage.",
		"Kill the Giant Mole solo.",
		"Kill Karil the Tainted using only special attacks.",
		"Kill the King Black Dragon without equipping any weapon.",
		"Kill the King Black Dragon with a stab weapon.",
		"Kill Vorkath with the Protect from Melee prayer activated.",
		"Kill Vorkath with the Protect from Missiles prayer active.",
	}
	for _, desc := range matching {
		if s.ruleFor(&task{description: desc}) == nil {
			t.Errorf("no derived rule for %q", desc)
		}
	}
	nonMatching := []string{
		"Kill Vorkath in less than 54 seconds without taking damage.",
		"Kill Vorkath 50 times.",
		"Kill Vorkath without taking any damage from the acid.",
		"Defeat Vorkath solo.",
		"Kill Vorkath with only ranged attacks.",
		"Kill Vorkath in less than 0 seconds.",
	}
	for _, desc := range nonMatching {
		if s.ruleFor(&task{description: desc}) != nil {
			t.Errorf("unexpected derived rule for %q", desc)
		}
	}
	// Timed rule reads the fight length; no-task asks slayer
	// (no api in tests: fail-closed, not on task).
	timed := s.ruleFor(&task{description: "Kill Vorkath in less than 54 seconds."})
	if !timed(fight, nil) {
		t.Fatal("48s fight should be within 54s")
	}
	fight.ticks = 90 // 54 seconds exactly: not less than
	if timed(fight, nil) {
		t.Fatal("54s fight should not be within 54s")
	}
	noTask := s.ruleFor(&task{description: "Kill Vorkath in less than 2 minutes, without a slayer task."})
	if !noTask(fight, nil) {
		t.Fatal("no-task timed rule should pass off task")
	}
	magic := s.ruleFor(&task{description: "Kill Vorkath with only magical attacks."})
	if !magic(fight, nil) {
		t.Fatal("magic-only rule should pass")
	}
}

func TestDeriveSkips(t *testing.T) {
	s := testState()
	d := s.load()
	kbd := d.monsterNamed("King Black Dragon")
	vorkath := &monster{key: 99, name: "Vorkath", tasksVarbit: -1, npcNames: []string{"Vorkath"}}
	barrows := d.monsterNamed("Barrows")
	add := func(id int, desc string, mon *monster, killCount int) {
		task := &task{id: id, name: desc, tier: 1, monster: mon, killCount: killCount, description: desc}
		d.tasks[id] = task
		mon.tasks = append(mon.tasks, task)
	}
	add(100, "Kill the King Black Dragon solo.", kbd, -1)
	add(101, "Kill Vorkath solo.", vorkath, -1)          // ownRules
	add(102, "Kill Barrows solo.", barrows, -1)          // counted by event
	add(103, "Kill the King Black Dragon solo.", kbd, 5) // kill-count task
	rules := s.derive()
	if len(rules) != 1 || rules[0].task.id != 100 || rules[0].npcName != "King Black Dragon" {
		t.Fatalf("derived rules = %+v, want only task 100 for KBD", rules)
	}
}

// --- fight predicates ---

func TestFightPredicates(t *testing.T) {
	p, _ := testPlayer()
	npc := game.NewNPC(50, game.Location{X: 1, Y: 1})
	other := game.NewNPC(51, game.Location{X: 2, Y: 2})
	fight := &fightSummary{
		player: p, npc: npc, npcName: "King Black Dragon", ticks: 100,
		dealt: []dealtHit{
			{typ: "MELEE", attackType: "stab", weapon: 123, damage: 0},
			{typ: "MELEE", attackType: "stab", weapon: 123, damage: 20, special: true},
		},
		hitsTaken: []takenHit{
			{npc: npc, npcName: "King Black Dragon", typ: "MELEE", damage: 5, onPrayer: true},
			{npc: other, npcName: "Black Dragon", typ: "MAGIC", damage: 7},
		},
		killingBlow: &killingBlow{prayers: map[int]bool{game.PrayerProtectFromMelee: true}},
		itemName:    func(id int) string { return "Verac's flail 100" },
	}
	if !fight.only("MELEE") || fight.only("MAGIC") {
		t.Fatal("only() wrong")
	}
	if !fight.onlyMelee() || !fight.onlyMelee("stab") || fight.onlyMelee("crush") {
		t.Fatal("onlyMelee() wrong")
	}
	if !fight.onlySpecials() {
		t.Fatal("onlySpecials should ignore the 0-damage hit")
	}
	if !fight.onlyWeapons(123) || fight.onlyWeapons(-1) || !fight.onlyWeaponsNamed("Verac's flail") {
		t.Fatal("onlyWeapons wrong")
	}
	if fight.damageTaken() != 5 || fight.damageTaken("Black Dragon") != 7 ||
		fight.damageTakenOfType("MAGIC") != 0 || fight.damageTakenOfType("MAGIC", "Black Dragon") != 7 ||
		fight.damageTakenOffPrayer() != 7 {
		t.Fatal("damageTaken wrong")
	}
	if !fight.prayedAtKill("PROTECT_FROM_MELEE") || fight.prayedAtKill("PROTECT_FROM_MAGIC") {
		t.Fatal("prayedAtKill wrong")
	}
	if fight.loweredDefenceLast() || fight.killedByVengeance() {
		t.Fatal("defence/vengeance should be false")
	}
	fight.loweredBy = p
	vengeance := (&game.HitDamage{}).SetOrigin(game.HitDamageOriginVengeance).SetSource(&p.Mobile)
	fight.finalDamage = vengeance
	if !fight.loweredDefenceLast() || !fight.killedByVengeance() {
		t.Fatal("defence/vengeance should be true")
	}
	if !fight.within(61) || fight.within(60) {
		t.Fatal("within wrong at 100 ticks")
	}
	empty := &fightSummary{}
	if empty.only("MELEE") || empty.onlyMelee() || empty.onlySpecials() || empty.onlyWeapons(-1) {
		t.Fatal("empty fight should pass no dealt predicate")
	}
}

// --- fight tracking flow ---

func fightTestState(tasks ...*task) (*state, *int64) {
	d := &dataSet{
		tasks: map[int]*task{}, byName: map[string]*task{},
		monsters: map[int]*monster{}, byMonster: map[string]*monster{},
		byNPCName: map[string]*monster{}, bossStructs: map[int]int{},
	}
	for i := 0; i < 6; i++ {
		d.tiers = append(d.tiers, &tier{tier: i + 1, index: i, threshold: 1 << 30})
	}
	for _, task := range tasks {
		d.tasks[task.id] = task
		d.byName[strings.ToLower(task.name)] = task
		if task.monster != nil {
			task.monster.tasks = append(task.monster.tasks, task)
		}
	}
	cycle := int64(1000)
	s := &state{data: d, cycleFunc: func() int64 { return cycle }}
	return s, &cycle
}

func dealtEvent(p *game.Player, npc *game.NPC, damage int) *plugins.PlayerDealtDamageEvent {
	// Typed GetCombat binds the combatant identities, as
	// world processing does before any real hit.
	p.GetCombat()
	npc.GetCombat()
	hit := game.NewPendingHit(&p.Mobile, &npc.Mobile, nil, 0)
	hit.SetTotalDamage(damage)
	return &plugins.PlayerDealtDamageEvent{Player: p, Target: &npc.Mobile, Hit: hit}
}

func takenEvent(p *game.Player, npc *game.NPC, damage int) *plugins.CombatHitResolvedEvent {
	p.GetCombat()
	npc.GetCombat()
	hit := game.NewPendingHit(&npc.Mobile, &p.Mobile, nil, 0)
	hit.SetTotalDamage(damage)
	return &plugins.CombatHitResolvedEvent{Attacker: &npc.Mobile, Target: &p.Mobile, Hit: hit}
}

func TestFightFlowDerivedTasks(t *testing.T) {
	kbd := &monster{key: 30, name: "King Black Dragon", tasksVarbit: -1, npcNames: []string{"King Black Dragon"}}
	speed := &task{id: 10, name: "KBD Speed", tier: 2, monster: kbd, killCount: -1,
		description: "Kill the King Black Dragon in less than 54 seconds."}
	perfect := &task{id: 11, name: "KBD Perfect", tier: 2, monster: kbd, killCount: -1,
		description: "Kill the King Black Dragon without taking any damage from him."}
	s, cycle := fightTestState(speed, perfect)
	s.npcNameFunc = func(*game.NPC) string { return "King Black Dragon" }

	p, _ := testPlayer()
	p.SetRegistered(true)
	npc := game.NewNPC(50, p.Location())
	npc.SetRegistered(true)
	s.onDealt(dealtEvent(p, npc, 20))
	s.onHitResolved(takenEvent(p, npc, 5))
	*cycle += 50 // 30 seconds
	s.fightNpcDeath(&plugins.NpcDeathEvent{Killer: p, Damagers: []*game.Player{p}, NPC: npc})
	if !s.isComplete(p, 10) {
		t.Fatal("speed task not completed")
	}
	if s.isComplete(p, 11) {
		t.Fatal("perfect task completed despite damage taken")
	}

	// Slow, untouched kill: perfect only.
	p2, _ := testPlayer()
	p2.SetRegistered(true)
	npc2 := game.NewNPC(50, p2.Location())
	npc2.SetRegistered(true)
	s.onDealt(dealtEvent(p2, npc2, 20))
	*cycle += 99 // still engaged at death (idle limit 100)
	s.fightNpcDeath(&plugins.NpcDeathEvent{Killer: p2, Damagers: []*game.Player{p2}, NPC: npc2})
	if s.isComplete(p2, 10) || !s.isComplete(p2, 11) {
		t.Fatal("slow untouched kill should complete perfect only")
	}

	// Idle past the limit: the fight was over.
	p3, _ := testPlayer()
	p3.SetRegistered(true)
	npc3 := game.NewNPC(50, p3.Location())
	npc3.SetRegistered(true)
	s.onDealt(dealtEvent(p3, npc3, 20))
	*cycle += idleTicks + 1
	s.fightNpcDeath(&plugins.NpcDeathEvent{Killer: p3, Damagers: []*game.Player{p3}, NPC: npc3})
	if s.isComplete(p3, 10) || s.isComplete(p3, 11) {
		t.Fatal("idle fight completed a task")
	}
}

func TestFightDefenceCredit(t *testing.T) {
	kbd := &monster{key: 30, name: "King Black Dragon", tasksVarbit: -1, npcNames: []string{"King Black Dragon"}}
	s, _ := fightTestState(&task{id: 10, name: "KBD Speed", tier: 2, monster: kbd, killCount: -1,
		description: "Kill the King Black Dragon in less than 54 seconds."})
	s.npcNameFunc = func(*game.NPC) string { return "King Black Dragon" }
	p, _ := testPlayer()
	p.SetRegistered(true)
	npc := game.NewNPC(50, p.Location())
	npc.SetRegistered(true)
	npc.SetMaxLevelBoost(game.SkillDefence, 79) // base Defence 80
	s.onDealt(dealtEvent(p, npc, 0))
	npc.SetDefenceLevel(70) // drained by the hit's effect
	hit := game.NewPendingHit(&p.Mobile, &npc.Mobile, nil, 0)
	s.onHitResolved(&plugins.CombatHitResolvedEvent{Attacker: &p.Mobile, Target: &npc.Mobile, Hit: hit})
	if seen := s.defence[npc]; seen == nil || seen.by != p {
		t.Fatalf("defence credit = %+v, want player", seen)
	}
}

func TestTaskUnitsDagannothKingsAndKaril(t *testing.T) {
	rapid := &task{id: 20, name: "Rapid Succession", tier: 3, killCount: -1}
	toppling := &task{id: 21, name: "Toppling the Diarchy", tier: 3, killCount: -1}
	justLikeThat := &task{id: 22, name: "Just Like That", tier: 2, killCount: -1}
	defence := &task{id: 23, name: "Defence? What Defence?", tier: 2, killCount: -1}
	s, _ := fightTestState(rapid, toppling, justLikeThat, defence)
	names := map[int]string{1: "Dagannoth Rex", 2: "Dagannoth Prime", 3: "Dagannoth Supreme", 4: "Karil the Tainted"}
	s.npcNameFunc = func(npc *game.NPC) string { return names[npc.ID] }
	s.registerTaskUnits()

	p, _ := testPlayer()
	p.SetRegistered(true)
	kill := func(id int) {
		npc := game.NewNPC(id, p.Location())
		npc.SetRegistered(true)
		s.onDealt(dealtEvent(p, npc, 30))
		s.fightNpcDeath(&plugins.NpcDeathEvent{Killer: p, Damagers: []*game.Player{p}, NPC: npc})
	}
	kill(1) // Rex
	if s.isComplete(p, 21) {
		t.Fatal("toppling completed on Rex alone")
	}
	kill(2) // Prime, same tick
	if !s.isComplete(p, 21) {
		t.Fatal("toppling not completed")
	}
	kill(3) // Supreme
	if !s.isComplete(p, 20) {
		t.Fatal("rapid succession not completed")
	}

	p.GetCombat().SetSpecialActivated(true)
	kill(4) // Karil, special melee
	if !s.isComplete(p, 22) {
		t.Fatal("just like that not completed")
	}
	if s.isComplete(p, 23) {
		t.Fatal("magic-only task completed by melee")
	}
}

// --- rewards ---

type fakeNPCDefinition struct{ name string }

func (f fakeNPCDefinition) ID() int            { return 1 }
func (f fakeNPCDefinition) Name() string       { return f.name }
func (f fakeNPCDefinition) Actions() []string  { return []string{"Talk-to"} }
func (f fakeNPCDefinition) Size() int          { return 1 }
func (f fakeNPCDefinition) IsAttackable() bool { return false }

func rewardPlayer(t *testing.T, s *state) (*game.Player, *fakeSession, *game.NPC) {
	t.Helper()
	p, fs := testPlayer()
	p.SetRegistered(true)
	p.NeedsPlacement = false
	// Unlock Easy (threshold 2 in testState).
	s.complete(p, s.load().taskNamed("Pray for Success"), true)
	s.complete(p, s.load().taskNamed("Barrows Novice"), true)
	npc := game.NewNPC(1, p.Location())
	npc.SetRegistered(true)
	return p, fs, npc
}

func talkTo(s *state, p *game.Player, npc *game.NPC) {
	s.rememberInteraction(&plugins.NpcInteractionEvent{
		Player: p, NPC: npc, ClickType: 1,
		DefinitionName: "Ghommal", Actions: []string{"Talk-to"},
	})
}

func TestRewardsClaimFlow(t *testing.T) {
	s := testState()
	p, _, npc := rewardPlayer(t, s)
	talkTo(s, p, npc)
	if s.rewardSessions[p] == nil {
		t.Fatal("no reward session after Talk-to")
	}
	context := &plugins.NpcDialogueContext{Player: p, NPC: npc, Definition: fakeNPCDefinition{"Ghommal"}}
	if choice := s.dialogueVariant(context); choice == nil || choice.Variant != rewardsVariant {
		t.Fatalf("variant = %+v, want %s", choice, rewardsVariant)
	}
	condition := func(text string) *bool {
		return s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: *context, Text: text,
		})
	}
	if answer := condition("If the player has completed the medium Combat Achievements:"); answer == nil || *answer {
		t.Fatal("medium condition should be false")
	}
	if answer := condition("If the player has completed the easy Combat Achievements:"); answer == nil || !*answer {
		t.Fatal("easy condition should be true")
	}
	if answer := condition("If the player doesn't have 2 inventory spaces:"); answer == nil || *answer {
		t.Fatal("space condition should be false with room")
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPC: npc, DefinitionName: "Ghommal", Text: "Yes please!",
	}
	s.dialogueLine(line)
	if line.After == nil {
		t.Fatal("claim line set no After")
	}
	line.After()
	if !s.claimedTiers(p)[1] {
		t.Fatal("easy tier not claimed")
	}
	if p.Inventory().GetSlotForItemID(111) < 0 || p.Inventory().GetSlotForItemID(222) < 0 {
		t.Fatal("lamp/hilt not in inventory")
	}
	// After the hand-out the lazy space branch stays false.
	if answer := condition("If the player doesn't have 2 inventory spaces:"); answer == nil || *answer {
		t.Fatal("space condition after grant should be false")
	}
	// Claimed: no variant next time.
	if choice := s.dialogueVariant(context); choice != nil {
		t.Fatal("variant offered after claiming")
	}
	// Claim is once-only: replaying After changes nothing.
	line.After()
	if got := p.Inventory().GetAmount(111); got != 1 {
		t.Fatalf("lamp amount = %d, want 1", got)
	}
}

func TestRewardsClaimNoSpaceAndMasterPenny(t *testing.T) {
	s := testState()
	// Master claimable at the same points, with its own items.
	master := s.load().tiers[4]
	master.threshold = 2
	master.lamp, master.hilt = 333, 444
	p, _, npc := rewardPlayer(t, s)
	// Fill the inventory: claim must refuse and hand nothing.
	for slot := 0; slot < game.InventoryCapacity; slot++ {
		p.Inventory().SetItem(slot, game.NewItem(1000+slot, 1))
	}
	talkTo(s, p, npc)
	context := &plugins.NpcDialogueContext{Player: p, NPC: npc, Definition: fakeNPCDefinition{"Ghommal"}}
	s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: *context,
		Text:               "If the player has completed the easy Combat Achievements:",
	})
	answer := s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: *context,
		Text:               "If the player doesn't have 2 inventory spaces:",
	})
	if answer == nil || !*answer {
		t.Fatal("space condition should be true when full")
	}
	line := &game.NpcDialogueLineEvent{Player: p, NPC: npc, DefinitionName: "Ghommal", Text: "Yes please!"}
	s.dialogueLine(line)
	line.After()
	if s.claimedTiers(p)[1] || p.Inventory().Contains(111) {
		t.Fatal("claim succeeded without space")
	}
	// Free space, claim Easy then Master (penny included).
	for slot := 0; slot < game.InventoryCapacity; slot++ {
		p.Inventory().SetItem(slot, game.NewItem(-1, 0))
	}
	talkTo(s, p, npc)
	s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: *context,
		Text:               "If the player has completed the easy Combat Achievements:",
	})
	line = &game.NpcDialogueLineEvent{Player: p, NPC: npc, DefinitionName: "Ghommal", Text: "Yes please!"}
	s.dialogueLine(line)
	line.After()
	talkTo(s, p, npc)
	s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: *context,
		Text:               "If the player has completed the master Combat Achievements:",
	})
	line = &game.NpcDialogueLineEvent{Player: p, NPC: npc, DefinitionName: "Ghommal", Text: "Yes please!"}
	s.dialogueLine(line)
	line.After()
	if !s.claimedTiers(p)[5] || !p.Inventory().Contains(luckyPennyItem) {
		t.Fatal("master claim/penny missing")
	}
	// Thrall duration doubles only once Master is claimed.
	payload := &game.ThrallDurationPayload{Player: p, Ticks: 99}
	s.thrallDuration(payload)
	if payload.Ticks != 198 {
		t.Fatalf("thrall ticks = %d, want 198", payload.Ticks)
	}
	p2, _ := testPlayer()
	payload = &game.ThrallDurationPayload{Player: p2, Ticks: 99}
	s.thrallDuration(payload)
	if payload.Ticks != 99 {
		t.Fatalf("unclaimed thrall ticks = %d, want 99", payload.Ticks)
	}
}

func TestRewardsLampRubAndGrant(t *testing.T) {
	s := testState()
	p, _, npc := rewardPlayer(t, s)
	talkTo(s, p, npc)
	context := &plugins.NpcDialogueContext{Player: p, NPC: npc, Definition: fakeNPCDefinition{"Ghommal"}}
	s.dialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: *context,
		Text:               "If the player has completed the easy Combat Achievements:",
	})
	line := &game.NpcDialogueLineEvent{Player: p, NPC: npc, DefinitionName: "Ghommal", Text: "Yes please!"}
	s.dialogueLine(line)
	line.After()
	slot := p.Inventory().GetSlotForItemID(111)
	if slot < 0 {
		t.Fatal("no lamp to rub")
	}
	// Unknown lamp item: not handled.
	if s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 9999, Slot: slot}) {
		t.Fatal("unknown lamp handled")
	}
	if !s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 111, Slot: slot}) {
		t.Fatal("lamp rub not handled")
	}
	request := s.pendingRub[p]
	if request == nil || request.experience != 5000 || request.minLevel != 20 {
		t.Fatalf("pending rub = %+v", request)
	}
	// Below the lamp's level: kept, no XP.
	skill := game.SkillRunecrafting
	if text := s.grantLamp(p, request, skill, "Runecraft"); text != nil {
		t.Fatal("grant below min level succeeded")
	}
	if !p.Inventory().Contains(111) {
		t.Fatal("lamp consumed on refused grant")
	}
	// At level: XP lands, lamp consumed, wish message.
	p.Skills().SetLevel(skill, 30)
	before := p.Skills().Experience(skill)
	s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 111, Slot: slot})
	request = s.pendingRub[p]
	text := s.grantLamp(p, request, skill, "Runecraft")
	if text == nil || !strings.Contains(*text, "awarded 5,000 Runecraft experience!") {
		t.Fatalf("grant text = %v", text)
	}
	if p.Skills().Experience(skill) <= before {
		t.Fatal("no XP granted")
	}
	if p.Inventory().Contains(111) {
		t.Fatal("lamp not consumed")
	}
	// Unclaimed tier's lamp: click claimed, nothing opens.
	s.load().tiers[1].lamp = 555
	p.Inventory().Add(game.NewItem(555, 1), false)
	slot = p.Inventory().GetSlotForItemID(555)
	if !s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 555, Slot: slot}) {
		t.Fatal("unclaimed lamp rub not handled")
	}
	if s.pendingRub[p] != nil {
		t.Fatal("unclaimed lamp opened xpreward")
	}
}
