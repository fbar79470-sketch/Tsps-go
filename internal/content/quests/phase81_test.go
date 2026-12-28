package quests

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p81VariantOf(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func p81Choice(p *game.Player, npcID int, option string) *game.NpcDialogueChoiceEvent {
	return &game.NpcDialogueChoiceEvent{Player: p, NPCID: npcID, Option: option}
}

func p81Action(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID, Kind: "message"}
}

// TestTreeGnomeVillageQuest: start, logs, trackers,
// ballista, chest orb, warlord, completion and reward.
func TestTreeGnomeVillageQuest(t *testing.T) {
	h := newHarness(t)
	tgv := h.rt.treeGnomeVillage
	if tgv == nil {
		t.Fatal("Tree Gnome Village not registered")
	}
	tgv.randCoordinate = func() int { return 2 } // coordinate three
	p, sess := newTestPlayer("tgv")

	if got := p81VariantOf(tgv.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: kingBolrenNPC,
	})); got != "Tree Gnome Village/tree-gnome-king" {
		t.Fatalf("Bolren start variant = %s", got)
	}
	tgv.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: kingBolrenNPC, Hook: tgvStartHook,
	})
	if tgv.stage(p) != tgvStageStarted {
		t.Fatalf("stage after start = %d", tgv.stage(p))
	}
	tgv.handleChoice(p81Choice(p, commanderMontaiNPC, "Ok, I'll gather some wood."))
	if tgv.stage(p) != tgvStageSpokenMontai {
		t.Fatalf("stage after Montai offer = %d", tgv.stage(p))
	}
	// Six logs hand-in through the condition step.
	p.Inventory().Adds(logsItemID, 6)
	tgv.handleConditionStep(&game.NpcDialogueConditionEvent{Player: p, NPCID: commanderMontaiNPC, StepID: tgvLogsHandIn})
	if tgv.stage(p) != tgvStageGivenLogs || p.Inventory().GetAmount(logsItemID) != 0 {
		t.Fatalf("after logs: stage %d logs %d", tgv.stage(p), p.Inventory().GetAmount(logsItemID))
	}
	if !sess.hasMessage("You give six loads of logs to Commander Montai.") {
		t.Fatal("logs message missing")
	}
	tgv.handleChoice(p81Choice(p, commanderMontaiNPC, "I'll try my best."))
	if tgv.stage(p) != tgvStageFindingTrackers || tgv.ballistaCoordinate(p) != 2 {
		t.Fatalf("tracker search: stage %d coord %d", tgv.stage(p), tgv.ballistaCoordinate(p))
	}
	// Ballista refuses before all trackers found.
	tgv.fireBallista(p)
	if !sess.hasMessage("You need the coordinates from all three tracker gnomes first.") {
		t.Fatal("ballista early refusal missing")
	}
	tgv.handleAction(p81Action(p, tracker1NPC, "eBZQ_A"))
	tgv.handleAction(p81Action(p, tracker2NPC, "8H1UCb"))
	// Tracker X condition parses the coordinate word.
	answer := tgv.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: tracker3NPC},
		StepID:             "FBaYjB",
		Text:               "the coordinate is three",
	})
	if answer == nil || !*answer {
		t.Fatal("tracker X coordinate answer wrong")
	}
	tgv.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: tracker3NPC, StepID: "FBaYjB",
	})
	if !tgv.allTrackersFound(p) {
		t.Fatal("trackers not all found")
	}
	// Wrong coordinate misses; right one hits and advances.
	tgv.ballistaLocs[p] = game.NewGameObject(tgvBallistaObject,
		game.Location{X: 2498, Y: 3248, Z: 0}, 10, 0, nil)
	tgv.handleChoice(p81Choice(p, commanderMontaiNPC, "0001"))
	miss := tgv.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: commanderMontaiNPC},
		StepID:             "wwt4fB",
	})
	if miss == nil || !*miss {
		t.Fatal("ballista miss answer wrong")
	}
	tgv.handleChoice(p81Choice(p, commanderMontaiNPC, "0003"))
	tgv.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: commanderMontaiNPC, StepID: "1G3SE7",
	})
	if tgv.stage(p) != tgvStageBallistaFired {
		t.Fatalf("stage after ballista = %d", tgv.stage(p))
	}
	tgv.handleAction(p81Action(p, commanderMontaiNPC, "8Wc7CR"))
	if len(sess.projectiles) == 0 || sess.projectiles[0].projectileID != tgvSpearSpotanim {
		t.Fatal("ballista spear projectile missing")
	}
	// Chest orb, hand-in, warlord, completion.
	tgv.handleAction(p81Action(p, khazardCommanderNPC, "PatYnA"))
	if tgv.stage(p) != tgvStageRetrievedOrb || !p81Has(p, orbOfProtectionItemID, 1) {
		t.Fatalf("after chest: stage %d orb %v", tgv.stage(p), p81Has(p, orbOfProtectionItemID, 1))
	}
	tgv.handleChoice(p81Choice(p, kingBolrenNPC, "I will find the warlord and bring back the orbs."))
	if tgv.stage(p) != tgvStageReturnedFirstOrb {
		t.Fatalf("stage after orb hand-in = %d", tgv.stage(p))
	}
	// Warlord fighter spawns on the threat line's After.
	talker := game.NewNPC(tgvWarlordSpawnID, game.Location{X: 2520, Y: 3250, Z: 0})
	talker.SetRegistered(true)
	line := &game.NpcDialogueLineEvent{
		Player: p, NPC: talker, NPCID: tgvWarlordSpawnID,
		Text: "Ha, you really think you stand a chance? I'll crush you.",
	}
	tgv.handleLine(line)
	if line.After == nil {
		t.Fatal("warlord threat has no After")
	}
	line.After()
	fighter := tgv.warlords[p]
	if fighter == nil || fighter.ID != tgvWarlordCombatID {
		t.Fatalf("warlord fighter = %v", fighter)
	}
	if sess.varbitStat[tgvVarbitWarlordFighting] != 1 {
		t.Fatal("warlord fighting varbit not sent")
	}
	attackBefore := p.Skills().Experience(game.SkillAttack)
	tgv.handleNpcDeath(&plugins.NpcDeathEvent{
		NPC: fighter, NpcID: tgvWarlordCombatID, Killer: p,
	})
	if tgv.stage(p) != tgvStageDefeatedWarlord {
		t.Fatalf("stage after warlord death = %d", tgv.stage(p))
	}
	// Orbs dropped; pick them up and complete.
	p.Inventory().Adds(orbsOfProtectionItemID, 1)
	tgv.handleAction(p81Action(p, kingBolrenNPC, tgvCompleteStep))
	if !tgv.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillAttack) - attackBefore; got != 11450 {
		t.Fatalf("attack XP reward = %v, want 11450", got)
	}
	if !p81Has(p, gnomeAmuletItemID, 1) {
		t.Fatal("gnome amulet reward missing")
	}
	// Post-quest amulet reclaim condition.
	p.Inventory().DeleteNumber(gnomeAmuletItemID, 1)
	reclaim := tgv.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: kingBolrenNPC},
		StepID:             "jhUV9W",
	})
	if reclaim == nil || !*reclaim {
		t.Fatal("amulet reclaim condition wrong")
	}
}

// TestGrandTreeQuest: start through demon, roots and
// completion, plus the shipyard password and pillars.
func TestGrandTreeQuest(t *testing.T) {
	h := newHarness(t)
	g := h.rt.grandTree
	if g == nil {
		t.Fatal("The Grand Tree not registered")
	}
	p, sess := newTestPlayer("grandtree")

	g.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 8019, Hook: gtStartHook,
	})
	if g.stage(p) != gtStageStarted ||
		!p81Has(p, barkSampleItemID, 1) || !p81Has(p, translationBookItemID, 1) {
		t.Fatalf("start: stage %d bark %v book %v", g.stage(p),
			p81Has(p, barkSampleItemID, 1), p81Has(p, translationBookItemID, 1))
	}
	g.handleAction(p81Action(p, 1422, "2lKQYT"))
	if g.stage(p) != gtStageToldHazelmere || !p81Has(p, hazelmeresScrollItemID, 1) {
		t.Fatalf("scroll: stage %d", g.stage(p))
	}
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8019, Text: "OK! I'll be back soon.",
	})
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 1425, Text: "Your type can't be trusted!",
	})
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8019, Text: "Certainly. He's on the top level of the tree.",
	})
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: charlieNPC, Text: "Good luck!",
	})
	if g.stage(p) != gtStageSpokePrisoner {
		t.Fatalf("stage at Charlie = %d", g.stage(p))
	}
	g.searchCupboard(p)
	if g.stage(p) != gtStageFoundJournal || !p81Has(p, gloughsJournalItemID, 1) {
		t.Fatalf("cupboard: stage %d", g.stage(p))
	}
	if !sess.hasMessage("You've found Glough's Journal!") {
		t.Fatal("journal message missing")
	}
	g.handleAction(p81Action(p, 8019, "pkr5F6"))
	if p.Location() != gtCell {
		t.Fatalf("arrest cell = %v", p.Location())
	}
	release := p81Action(p, 8019, "GdAMEV")
	g.handleAction(release)
	if g.stage(p) != gtStageReleased || p.Location() != gtRelease {
		t.Fatalf("release: stage %d at %v", g.stage(p), p.Location())
	}
	// Shipyard password: Ka + Lu + Min.
	for _, part := range []string{"Ka", "Lu", "Min"} {
		g.handleChoice(p81Choice(p, shipyardWorkerNPC, part))
	}
	if got, _ := p.GetAttribute(gtPasswordAttr).(string); got != gtGloughPassword {
		t.Fatalf("password = %q", got)
	}
	// Foreman office + lumber order.
	g.handleAction(p81Action(p, foremanNPC, "eQHe7h"))
	if p.Location() != gtShipyardOffice || g.officeForemen[p] == nil {
		t.Fatal("foreman office not spawned")
	}
	g.handleAction(p81Action(p, foremanNPC, "TXgXt3"))
	if g.stage(p) != gtStageLumberOrder || !p81Has(p, lumberOrderItemID, 1) {
		t.Fatalf("lumber order: stage %d", g.stage(p))
	}
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: charlieNPC, Text: "Okay, I'll see what I can find.",
	})
	if g.stage(p) != gtStageCharlieClue || p81Has(p, lumberOrderItemID, 1) {
		t.Fatalf("charlie clue: stage %d", g.stage(p))
	}
	g.handleAction(p81Action(p, anitaNPC, "XNT7yS"))
	g.openChest(p)
	if g.stage(p) != gtStageInvasionPlans || !p81Has(p, invasionPlansItemID, 1) {
		t.Fatalf("chest: stage %d", g.stage(p))
	}
	g.handleAction(p81Action(p, 8019, "QV47Iy"))
	if g.stage(p) != gtStageTwigs {
		t.Fatalf("twigs stage = %d", g.stage(p))
	}
	for i, pillar := range gtPillars {
		event := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: pillar, ItemID: gtTwigs[i],
			Location: game.Location{X: 2485 + i, Y: 3467, Z: 2},
		}
		if !g.handleItemOnObject(event) {
			t.Fatalf("pillar %d placement refused", i)
		}
	}
	if g.stage(p) != gtStageTrapdoor {
		t.Fatalf("trapdoor stage = %d", g.stage(p))
	}
	if !sess.hasMessage("With a grinding of machinery, a trapdoor snaps open!") {
		t.Fatal("trapdoor message missing")
	}
	// Demon scene: trapdoor, reveal, kill.
	g.useTrapdoor(p)
	if p.Location() != gtDemonEntrance {
		t.Fatalf("demon entrance = %v", p.Location())
	}
	g.demon.handleAction(p81Action(p, 1425, "TMpqrL"))
	state := g.demon.states[p]
	if state == nil || state.demon == nil || !state.fighting {
		t.Fatal("demon not spawned fighting")
	}
	g.demon.handleNpcDeath(&plugins.NpcDeathEvent{
		NPC: state.demon, NpcID: gtDemonNPC, Killer: p,
	})
	if g.stage(p) != gtStageDemonDefeated {
		t.Fatalf("demon defeated stage = %d", g.stage(p))
	}
	g.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8019, Text: "A reward will have to wait though, first the rock.",
	})
	if g.stage(p) != gtStageSearchingDaconia {
		t.Fatalf("searching stage = %d", g.stage(p))
	}
	g.searchRoots(p)
	if p81Has(p, daconiaRockItemID, 1) {
		t.Fatal("rock on first search")
	}
	g.searchRoots(p)
	if !p81Has(p, daconiaRockItemID, 1) {
		t.Fatal("no rock on second search")
	}
	attackBefore := p.Skills().Experience(game.SkillAttack)
	g.handleAction(p81Action(p, 8019, "PJWrB9"))
	if !g.quest.IsComplete(p) {
		t.Fatal("grand tree not complete")
	}
	if got := p.Skills().Experience(game.SkillAttack) - attackBefore; got != 18400 {
		t.Fatalf("attack XP = %v, want 18400", got)
	}
	// Narnode selector yields once complete (MM1 owns him).
	if choice := g.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 8019,
	}); choice != nil {
		t.Fatalf("Narnode variant after complete = %v", choice)
	}
}

// TestMonkeyMadnessQuest: prereq gate, chapter 1 chain,
// jail, amulet work, greegree exchange, zoo, demon,
// completion, training and the dragon scimitar gate.
func TestMonkeyMadnessQuest(t *testing.T) {
	h := newHarness(t)
	m := h.rt.monkeyMadness
	if m == nil {
		t.Fatal("Monkey Madness I not registered")
	}
	p, sess := newTestPlayer("monkey")

	// Prereqs gate the start.
	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 8019, Hook: mmStartHook,
	})
	if m.stage(p) != 0 {
		t.Fatal("started without prereqs")
	}
	if !sess.hasMessage("You need to have completed The Grand Tree and Tree Gnome Village before Narnode can ask for your help.") {
		t.Fatal("prereq refusal missing")
	}
	h.rt.grandTree.quest.SetStage(p, gtStageComplete)
	h.rt.treeGnomeVillage.quest.SetStage(p, tgvStageComplete)
	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 8019, Hook: mmStartHook,
	})
	if m.stage(p) != mmStageStarted {
		t.Fatalf("stage after start = %d", m.stage(p))
	}
	m.handleAction(p81Action(p, 8019, "AT80aC"))
	if !p81Has(p, gnomeRoyalSealItemID, 1) {
		t.Fatal("seal missing")
	}
	// Shipyard gate with seal steps through.
	p.SetLocation(game.Location{X: 2944, Y: 3041, Z: 0})
	m.enterShipyard(p, game.Location{X: 2945, Y: 3041, Z: 0})
	if p.Location().X != 2946 {
		t.Fatalf("shipyard step-through x = %d", p.Location().X)
	}
	m.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 1460,
		Text: "I shall personally see to the decommission. You should report to the King immediately.",
	})
	if m.stage(p) != mmStageShipyard {
		t.Fatalf("caranock stage = %d", m.stage(p))
	}
	m.handleAction(p81Action(p, 8019, "1b-5vN"))
	if m.stage(p) != mmStageOrders || !p81Has(p, narnodesOrdersItemID, 1) {
		t.Fatalf("orders: stage %d", m.stage(p))
	}
	m.handleAction(p81Action(p, 1444, "S_fRY7"))
	if m.stage(p) != mmStageDaero || m.daeroState(p) != 1 {
		t.Fatalf("daero: stage %d state %d", m.stage(p), m.daeroState(p))
	}
	m.handleAction(p81Action(p, 1444, "XnjEtK"))
	if p.Location() != mmHangarLanding {
		t.Fatalf("hangar landing = %v", p.Location())
	}
	// Puzzle board logic: solved, slide, scramble unsolved.
	board := mmSolvedBoard()
	if !mmBoardSolved(board) || !mmSlide(board, 23) || mmBoardSolved(board) {
		t.Fatal("puzzle slide logic wrong")
	}
	if !mmSlide(board, 24) || !mmBoardSolved(board) {
		t.Fatal("puzzle slide back wrong")
	}
	if mmBoardSolved(mmScramble()) {
		t.Fatal("scramble solved")
	}
	// Glough's fee path.
	p.Inventory().Adds(coinsItemID, mmGloughPrice)
	m.handleChoice(p81Choice(p, 1425, "Ok then. You win again, Glough."))
	if m.stage(p) != mmStageReinitialised {
		t.Fatalf("reinitialised stage = %d", m.stage(p))
	}
	m.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 1446, Text: "Yes, let's go.",
	})
	if m.stage(p) != mmStageCrashIsland || p.Location() != mmCrashLanding {
		t.Fatalf("crash island: stage %d at %v", m.stage(p), p.Location())
	}
	m.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 1453, Text: "As you wish.",
	})
	if m.stage(p) != mmStageAtoll || p.Location() != mmAtollLanding {
		t.Fatalf("atoll: stage %d at %v", m.stage(p), p.Location())
	}
	// Wire stage at chapter 2 is 3.
	if got := m.wireStage(m.stage(p), p); got != 3 {
		t.Fatalf("wire stage = %d, want 3", got)
	}
	// Jail: human in the west valley is caught, pick-lock out.
	if !m.guardedFrom(p) {
		t.Fatal("human not guarded at stage 7")
	}
	m.sendToJail(p)
	if p.Location() != mmJailCell || p81Attr(p, mmJailCountAttr) != 1 {
		t.Fatalf("jail: at %v count %d", p.Location(), p81Attr(p, mmJailCountAttr))
	}
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 4799, ClickType: 1, HasOption: true, Option: "Pick-lock",
	})
	if p.Location() != mmJailExit {
		t.Fatalf("jail exit = %v", p.Location())
	}
	// Amulet work: mould/dentures/bar -> enchanted bar ->
	// flame -> wool -> mspeak amulet.
	p81SetFlag(p, mmGarkorAskedAttr, true)
	p.Inventory().Adds(mamuletMouldItemID, 1)
	p.Inventory().Adds(monkeyDenturesItemID, 1)
	p.Inventory().Adds(goldBarItemID, 1)
	m.handleAction(p81Action(p, 7170, "1f0YD3"))
	m.handleAction(p81Action(p, 7170, "2VHtUj"))
	m.handleAction(p81Action(p, 7170, "FYkajk"))
	m.handleAction(p81Action(p, 7170, "URF9yW"))
	if !p81Has(p, enchantedBarItemID, 1) || !p81Has(p, mamuletMouldItemID, 1) {
		t.Fatal("enchanted bar/mould return missing")
	}
	if !m.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 4765, ItemID: enchantedBarItemID,
	}) || !p81Has(p, mspeakUnstrungItemID, 1) {
		t.Fatal("wall of flame unstrung amulet missing")
	}
	p.Inventory().Adds(ballOfWoolItemID, 1)
	m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: ballOfWoolItemID, UsedWithItemID: mspeakUnstrungItemID,
	})
	if !p81Has(p, mspeakAmuletItemID, 1) {
		t.Fatal("mspeak amulet missing")
	}
	// Child talisman + greegree exchange.
	p.Inventory().Adds(monkeyTalismanItemID, 1)
	p.Inventory().Adds(3183, 1) // monkey bones
	if !m.exchangeItem(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: mmZooknockExchangeNPC, ItemID: monkeyTalismanItemID,
	}) {
		t.Fatal("talisman offer refused")
	}
	if !m.exchangeItem(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: mmZooknockExchangeNPC, ItemID: 3183,
	}) {
		t.Fatal("remains offer refused")
	}
	commit := p81Action(p, mmZooknockExchangeNPC, "-wRWky")
	if !m.exchangeAction(commit) || !p81Has(p, karamjanGreegreeItemID, 1) {
		t.Fatal("greegree hand-back failed")
	}
	if p81Has(p, monkeyTalismanItemID, 1) || p81Has(p, 3183, 1) {
		t.Fatal("exchange inputs not consumed")
	}
	m.exchangeAction(p81Action(p, mmZooknockExchangeNPC, "qNLIG9"))
	if m.stage(p) != mmStageChapters {
		t.Fatalf("chapters stage = %d", m.stage(p))
	}
	// Monkey form passes the bamboo gate.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(karamjanGreegreeItemID, 1))
	if m.guardedFrom(p) {
		t.Fatal("monkey form guarded")
	}
	// Zoo capture, monkey, delivery.
	p.SetLocation(game.Location{X: 2600, Y: 3280, Z: 0})
	if !m.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 5235, Action: "Talk-to",
	}) || p.Location() != mmZooPen {
		t.Fatalf("zoo capture: at %v", p.Location())
	}
	choice := m.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 5279})
	if choice == nil || !p81Has(p, monkeyItemID, 1) {
		t.Fatal("zoo monkey not captured into backpack")
	}
	m.talkAwowogei(p) // first meeting
	m.talkAwowogei(p) // delivery
	if !p81Flag(p, mmMonkeyDeliveredAttr) || p81Has(p, monkeyItemID, 1) {
		t.Fatal("monkey delivery failed")
	}
	if got := m.wireStage(m.stage(p), p); got != 5 {
		t.Fatalf("wire stage delivered = %d, want 5", got)
	}
	// Sigil gate + arena + demon.
	m.handleAction(p81Action(p, 1434, "1ZViOR"))
	if !p81Has(p, squadSigilItemID, 1) {
		t.Fatal("sigil missing")
	}
	equip := &plugins.CanEquipEvent{Player: p, Item: game.NewItem(squadSigilItemID, 1)}
	m.handleCanEquip(equip)
	if equip.Allow == nil || *equip.Allow {
		t.Fatal("sigil equip not blocked")
	}
	m.handleAction(p81Action(p, 1434, "vEetSW"))
	if p.Location() != mmArenaPlayer || len(m.arena[p]) != 3 {
		t.Fatalf("arena: at %v npcs %d", p.Location(), len(m.arena[p]))
	}
	var demon *game.NPC
	for _, npc := range m.arena[p] {
		if npc.ID == mmJungleDemonNPC {
			demon = npc
		}
	}
	m.handleNpcDeath(&plugins.NpcDeathEvent{
		NPC: demon, NpcID: mmJungleDemonNPC, Killer: p,
	})
	if !p81Flag(p, mmDemonKilledAttr) {
		t.Fatal("demon killed flag missing")
	}
	if got := m.wireStage(m.stage(p), p); got != 6 {
		t.Fatalf("wire stage demon = %d, want 6", got)
	}
	coinsBefore := p.Inventory().GetAmount(coinsItemID)
	m.handleAction(p81Action(p, 8019, "iKXnuQ"))
	if !m.quest.IsComplete(p) {
		t.Fatal("monkey madness not complete")
	}
	if got := p.Inventory().GetAmount(coinsItemID) - coinsBefore; got < 9999 {
		t.Fatalf("coin reward = %d, want >= 9999 (+1 scroll coin)", got)
	}
	if p.Inventory().GetAmount(diamondItemID) != 3 {
		t.Fatalf("diamonds = %d, want 3", p.Inventory().GetAmount(diamondItemID))
	}
	// Dragon scimitar gate now passes; a fresh player is refused.
	request := &CanEquipRequest{Player: p, ItemID: 4587, Allow: true}
	h.rt.checkEquipment(request)
	if !request.Allow {
		t.Fatal("dragon scimitar refused after MM1")
	}
	fresh, _ := newTestPlayer("fresh")
	refused := &CanEquipRequest{Player: fresh, ItemID: 4587, Allow: true}
	h.rt.checkEquipment(refused)
	if refused.Allow || len(refused.Messages) != 2 ||
		refused.Messages[1] != "You need to complete the Monkey Madness I quest first." {
		t.Fatalf("dragon scimitar gate = %+v", refused)
	}
	// Rune platebody gate (Dragon Slayer I).
	plate := &CanEquipRequest{Player: fresh, ItemID: 1127, Allow: true}
	h.rt.checkEquipment(plate)
	if plate.Allow || plate.Messages[1] != "You need to complete the Dragon Slayer I quest first." {
		t.Fatalf("rune platebody gate = %+v", plate)
	}
	// Daero training once.
	strengthBefore := p.Skills().Experience(game.SkillStrength)
	m.handleAction(p81Action(p, 1444, "KpGxV1"))
	if m.stage(p) != mmStageTraining {
		t.Fatalf("training stage = %d", m.stage(p))
	}
	if got := p.Skills().Experience(game.SkillStrength) - strengthBefore; got != 35000 {
		t.Fatalf("strength training XP = %v", got)
	}
	m.handleAction(p81Action(p, 1444, "KpGxV1"))
	if !sess.hasMessage("Daero has already trained you.") {
		t.Fatal("training repeat refusal missing")
	}
}

var _ = definition.DialogueStep{}
