package quests

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func dtVariant(q *desertTreasure, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

func dtCompletePrereqs(h *harness, p *game.Player) {
	for key, stage := range map[string]int{
		"the_dig_site": 9, "temple_of_ikov": 80, "the_tourist_trap": 30,
		"troll_stronghold": 50, "priest_in_peril": 60, "waterfall_quest": 10,
	} {
		h.rt.byKey[key].SetStage(p, stage)
	}
}

func dtSetSkills(p *game.Player) {
	lcSetLevel(p, game.SkillMagic, 50)
	lcSetLevel(p, game.SkillFiremaking, 50)
	lcSetLevel(p, game.SkillThieving, 53)
	lcSetLevel(p, game.SkillSlayer, 10)
}

// TestDesertTreasureQuest: prereq/skill gates, Terry
// yield, translation chain, Eblis materials, four
// diamonds, pyramid, completion reward + Ancient access.
func TestDesertTreasureQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.desertTreasure
	if q == nil {
		t.Fatal("Desert Treasure I not registered")
	}
	manager := game.NewGroundItemManager(game.GroundItemManagerConfig{})
	h.hub.SetItemOnGroundManager(manager)
	p, sess := newTestPlayer("dt")
	_ = p.GetCombat()

	// Gates: skills first in messages, prereqs block.
	if got := dtVariant(q, p, 684); got !=
		"/enchanting-the-mirrors-talking-to-asgarnia-without-the-required-quests" {
		t.Fatalf("Asgarnia gate variant = %s", got)
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 684, Hook: dtStartHook,
	})
	if q.stage(p) != 0 ||
		!sess.hasMessage("You need a Magic level of at least 50 to start this quest.") ||
		!sess.hasMessage("You need a Slayer level of at least 10 to start this quest.") {
		t.Fatal("skill gate failed")
	}
	dtSetSkills(p)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 684, Hook: dtStartHook,
	})
	if q.stage(p) != 0 {
		t.Fatal("prereq gate failed")
	}
	dtCompletePrereqs(h, p)
	if got := dtVariant(q, p, 684); got !=
		"/enchanting-the-mirrors-talking-to-asgarnia-with-the-required-quests" {
		t.Fatalf("Asgarnia ready variant = %s", got)
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 684, Hook: dtStartHook,
	})
	if q.stage(p) != dtStageStarted || sess.varbitStat[dtVarbit] != dtStageStarted {
		t.Fatalf("start: stage %d varbit %d", q.stage(p), sess.varbitStat[dtVarbit])
	}

	// Etchings -> Terry (Dig Site complete: DT answers,
	// Dig Site yields) -> translation -> Asgarnia.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 684, StepID: "n513zs",
	})
	if !p83Held(p, dtEtchingsItem, 1) {
		t.Fatal("etchings not given")
	}
	if got := dtVariant(q, p, dtTerryNPC); got !=
		"/enchanting-the-mirrors-talking-to-terry" {
		t.Fatalf("Terry DT variant = %s", got)
	}
	if got := h.rt.digSite.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dtTerryNPC,
	}); got != nil {
		t.Fatal("Dig Site Terry should yield to Desert Treasure")
	}
	q.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: dtTerryNPC, Text: "If the player has the etchings:",
	})
	if p83Held(p, dtEtchingsItem, 1) {
		t.Fatal("etchings not handed in")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dtTerryNPC, StepID: "4k_Mh4",
	})
	if q.stage(p) != dtStageTransRecv || !p83Held(p, dtTranslationItem, 1) {
		t.Fatal("translation not received")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 684, StepID: "SV5eWc",
	})
	if q.stage(p) != dtStageTransDel || p83Held(p, dtTranslationItem, 1) {
		t.Fatal("translation not delivered")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 684, Option: "Yes, I'll help him.",
	})
	if q.stage(p) != dtStageAgreed {
		t.Fatalf("stage = %d, want agreed", q.stage(p))
	}

	// Bartender brew, diamonds question, Eblis found.
	if got := dtVariant(q, p, dtBartenderNPC); got !=
		"/enchanting-the-mirrors-talking-to-the-bartender" {
		t.Fatalf("bartender variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dtBartenderNPC, StepID: "sRlaoo",
	})
	if q.stage(p) != dtStageBandits || !p83Held(p, dtBanditsBrew, 1) {
		t.Fatal("bandits stage failed")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: dtBartenderNPC,
		Option: "Tell me about the four diamonds.",
	})
	if q.stage(p) != dtStageAsked {
		t.Fatalf("stage = %d, want asked", q.stage(p))
	}
	if got := dtVariant(q, p, 688); got !=
		"/enchanting-the-mirrors-talking-to-eblis-after-asking-the-bartender-about-the-diamonds" ||
		q.stage(p) != dtStageEblis {
		t.Fatalf("Eblis found: variant %s stage %d", got, q.stage(p))
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 688, Option: "I will go get those for you.",
	})
	if q.stage(p) != dtStageMaterials {
		t.Fatalf("stage = %d, want materials", q.stage(p))
	}

	// Materials via item-on-NPC refusal, then variant
	// hand-in, mirrors, hunt.
	p.Inventory().DeleteNumber(dtBanditsBrew, 1)
	p.Inventory().Adds(1513, 12)
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 688, ItemID: 1513,
	})
	if !sess.hasMessage("Eblis still needs: 6 steel bars, 6 molten glass, Ashes, Charcoal, A blood rune, Bones.") {
		t.Fatal("Eblis missing-supplies message failed")
	}
	for _, entry := range dtEblisSupplies[1:] {
		p.Inventory().Adds(entry.itemID, entry.quantity)
	}
	if got := dtVariant(q, p, 688); got !=
		"/enchanting-the-mirrors-talking-to-eblis-after-giving-all-ingredients" ||
		q.stage(p) != dtStageMirrors || p83Held(p, 1513, 1) {
		t.Fatalf("materials hand-in: variant %s stage %d", got, q.stage(p))
	}
	if got := dtVariant(q, p, 688); got !=
		"/enchanting-the-mirrors-talking-to-eblis-at-the-mirrors" ||
		q.stage(p) != dtStageHunt {
		t.Fatalf("mirrors: variant %s stage %d", got, q.stage(p))
	}

	// --- Smoke diamond: well, torches, chest, gate, Fareed.
	q.handleObject(ttObject(p, dtSmokeyWellObject, game.Location{}))
	if p.Location() != dtSmokeLanding {
		t.Fatalf("smoke landing at %v", p.Location())
	}
	q.openBurntChest(p)
	if !sess.hasMessage("There seems to be no way to open this chest. The torches must all be lit.") {
		t.Fatal("burnt chest torch gate failed")
	}
	p.Inventory().Adds(dtTinderboxItem, 1)
	for _, torch := range dtTorchOrder {
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: torch, ItemID: dtTinderboxItem,
		})
	}
	if q.attr(p, dtTorchesAttr)&0xf != 0xf ||
		!sess.hasMessage("The path is lit, now claim the key...") {
		t.Fatal("torch lighting failed")
	}
	q.openBurntChest(p)
	if !p83Held(p, dtWarmKeyItem, 1) {
		t.Fatal("warm key not given")
	}
	p.SetLocation(game.Location{X: 3304, Y: 9375, Z: 0})
	toggle := &doors.DoorToggleEvent{Player: p, ObjectID: 6451}
	q.handleDoorToggle(toggle)
	if !toggle.Handled || p.Location().X != 3307 {
		t.Fatal("smoke gate toggle failed")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: dtFareedNPC})
	if !p83Held(p, dtSmokeDiamond, 1) ||
		q.attr(p, dtSmokeKilledAttr) != 1 {
		t.Fatal("Fareed smoke diamond failed")
	}
	// Lost smoke diamond reappears on zone/gate reclaim.
	p.Inventory().DeleteNumber(dtSmokeDiamond, 1)
	q.reclaimSmokeDiamond(p)
	if manager.GetGroundItem(p.Username, dtSmokeDiamond, dtSmokeRecoveryTile) == nil {
		t.Fatal("smoke diamond recovery ground item missing")
	}
	p.Inventory().Adds(dtSmokeDiamond, 1)

	// --- Shadow diamond: chest, Rasolo trade, ladder,
	// Damis split + death ground diamond.
	q.openSecureChest(p)
	if !sess.hasMessage("You need 53 Thieving and a lockpick to open this secure chest.") {
		t.Fatal("secure chest gate failed")
	}
	p.Inventory().Adds(dtLockpickItem, 1)
	q.openSecureChest(p)
	if !p83Held(p, dtGildedCross, 1) {
		t.Fatal("gilded cross not given")
	}
	if got := dtVariant(q, p, dtRasoloNPC); got !=
		"/shadow-diamond-returning-to-rasolo" ||
		!p83Held(p, dtRingItem, 1) || p83Held(p, dtGildedCross, 1) {
		t.Fatalf("Rasolo trade: variant %s", got)
	}
	q.handleObject(ttObject(p, dtShadowLadderObject, dtShadowLadderSurface))
	if !sess.hasMessage("You cannot see a ladder there.") {
		t.Fatal("shadow ladder ring gate failed")
	}
	p.Equipment().SetItem(game.RingSlot, game.NewItem(dtRingItem, 1))
	p.Inventory().DeleteNumber(dtRingItem, 1)
	q.handleObject(ttObject(p, dtShadowLadderObject, dtShadowLadderSurface))
	if p.Location() != dtShadowLanding {
		t.Fatalf("shadow landing at %v", p.Location())
	}
	damis := tsNPC(dtDamisNPC, 2745, 5115)
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{damis} }
	q.handleNpcBeforeDeath(&plugins.NpcBeforeDeathEvent{NPC: damis})
	if len(h.spawned) == 0 || h.spawned[len(h.spawned)-1].ID != dtDamis2NPC {
		t.Fatal("Damis second form not spawned")
	}
	damis2 := h.spawned[len(h.spawned)-1]
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{damis, damis2} }
	q.handleNpcBeforeDeath(&plugins.NpcBeforeDeathEvent{NPC: damis})
	spawnedBefore := len(h.spawned)
	q.handleNpcBeforeDeath(&plugins.NpcBeforeDeathEvent{NPC: damis})
	if len(h.spawned) != spawnedBefore {
		t.Fatal("Damis split should happen once")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: dtDamis2NPC, NPC: damis2,
	})
	if manager.GetGroundItem(p.Username, dtShadowDiamond, damis2.Location()) == nil {
		t.Fatal("shadow diamond ground drop missing")
	}
	p.Inventory().Adds(dtShadowDiamond, 1)

	// --- Ice diamond: sweet food, gate, ledge, trolls,
	// smash parents, Kamil, parents hand over.
	q.goThroughIceGate(p)
	if !sess.hasMessage("The bars are frozen tightly shut and a sturdy layer of ice prevents you from slipping through.") {
		t.Fatal("ice gate frozen refusal failed")
	}
	p.Inventory().Adds(1891, 1) // cake
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 696, ItemID: 1891,
	})
	if q.attr(p, dtIceSweetAttr) != 1 || p83Held(p, 1891, 1) {
		t.Fatal("sweet food hand-in failed")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 696, Option: "Yes, I'll help.",
	})
	if q.attr(p, dtIceAgreedAttr) != 1 {
		t.Fatal("ice agreed failed")
	}
	p.SetLocation(game.Location{X: 2835, Y: 3736, Z: 0})
	q.goThroughIceGate(p)
	if p.Location().X != 2843 {
		t.Fatal("ice gate crossing failed")
	}
	p.SetLocation(dtIceLedgeBottom)
	q.useIceLedge(p)
	if !sess.hasMessage("I don't think I'll make much headway along that icy slope without some spiked boots...") {
		t.Fatal("ice ledge boots gate failed")
	}
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(dtSpikedBootsItem, 1))
	q.useIceLedge(p)
	if p.Location() != dtIceLedgeLanding {
		t.Fatal("ice ledge climb failed")
	}
	for i := 0; i < 5; i++ {
		q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 698})
	}
	if q.attr(p, dtIceTrollsAttr) != 5 ||
		!sess.hasMessage("The cave entrance has thawed open!") {
		t.Fatal("ice troll thaw failed")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: dtKamilNPC})
	if q.attr(p, dtKamilKilledAttr) != 1 {
		t.Fatal("Kamil kill not recorded")
	}
	block1 := tsNPC(1969, 2830, 3811)
	block2 := tsNPC(1970, 2830, 3807)
	h.rt.npcsFunc = func() []*game.NPC { return nil }
	if !q.smashIceBlock(&plugins.NpcInteractionEvent{
		Player: p, NPC: block1, NpcID: 1969,
	}) || !q.smashIceBlock(&plugins.NpcInteractionEvent{
		Player: p, NPC: block2, NpcID: 1970,
	}) {
		t.Fatal("smash ice blocks failed")
	}
	if q.attr(p, dtIceParentsAttr)&3 != 3 || len(h.removed) < 2 {
		t.Fatal("ice parents freed state failed")
	}
	spawnedIDs := map[int]bool{}
	for _, npc := range h.spawned {
		spawnedIDs[npc.ID] = true
	}
	if !spawnedIDs[dtFatherNPC] || !spawnedIDs[dtMotherNPC] {
		t.Fatal("troll parents not spawned")
	}
	if got := dtVariant(q, p, dtFatherNPC); got !=
		"/ice-diamond-talking-to-the-troll-parents-after-freeing-them" ||
		!p83Held(p, dtIceDiamond, 1) {
		t.Fatalf("ice diamond hand-over: variant %s", got)
	}

	// --- Blood diamond: pot chain, Dessous, Malak.
	p.Inventory().Adds(dtSilverBarItem, 1)
	if got := dtVariant(q, p, dtRuantunNPC); got !=
		"/blood-diamond-talking-to-ruantun" || !p83Held(p, dtSilverPotItem, 1) {
		t.Fatalf("Ruantun pot: variant %s", got)
	}
	if got := dtVariant(q, p, 4062); got !=
		"/blood-diamond-talking-to-the-high-priest-with-a-silver-pot-of-your-own-blood" ||
		!p83Held(p, dtBlessedPotItem, 1) {
		t.Fatalf("High Priest bless: variant %s", got)
	}
	if got := dtVariant(q, p, dtMalakNPC); got !=
		"/blood-diamond-talking-to-malak-with-the-blessed-pot" ||
		!p83Held(p, dtBloodPotItem, 1) {
		t.Fatalf("Malak blood: variant %s", got)
	}
	p.Inventory().Adds(dtGarlicItem, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dtGarlicItem, UsedWithItemID: dtPestleItem,
	})
	if !p83Held(p, dtGarlicPowder, 1) {
		t.Fatal("garlic powder failed")
	}
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dtGarlicPowder, UsedWithItemID: dtBloodPotItem,
	})
	if !p83Held(p, dtGarlicPotItem, 1) {
		t.Fatal("garlic pot failed")
	}
	// Incomplete pot on tomb refused; spice completes it.
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dtDessousTombObject, ItemID: dtGarlicPotItem,
	})
	if !sess.hasMessage("There is nothing in the pot to pour onto the grave.") {
		t.Fatal("incomplete pot refusal failed")
	}
	p.Inventory().Adds(dtSpiceItem, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dtSpiceItem, UsedWithItemID: dtGarlicPotItem,
	})
	if !p83Held(p, dtCompletePotItem, 1) {
		t.Fatal("complete pot failed")
	}
	h.rt.npcsFunc = func() []*game.NPC { return nil }
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dtDessousTombObject, ItemID: dtCompletePotItem,
	})
	if p83Held(p, dtCompletePotItem, 1) ||
		h.spawned[len(h.spawned)-1].ID != dtDessousNPC {
		t.Fatal("Dessous spawn failed")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: dtDessousNPC})
	if q.attr(p, dtDessousKilledAtt) != 1 {
		t.Fatal("Dessous kill not recorded")
	}
	if got := dtVariant(q, p, dtMalakNPC); got !=
		"/blood-diamond-talking-to-malak-after-defeating-dessous" ||
		!p83Held(p, dtBloodDiamond, 1) {
		t.Fatalf("blood diamond claim: variant %s", got)
	}

	// --- Obelisks: wrong pillar, placement, mask/varbits.
	if !q.hasAllDiamonds(p) {
		t.Fatal("should hold all four diamonds")
	}
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 6482, ItemID: dtSmokeDiamond,
	})
	if !sess.hasMessage("The diamond does not fit this pillar.") {
		t.Fatal("wrong obelisk refusal failed")
	}
	for objectID, itemID := range dtObeliskDiamond {
		q.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: objectID, ItemID: itemID,
		})
	}
	if q.stage(p) != dtStagePlaced || q.placedMask(p) != 0xf ||
		sess.varbitStat[dtVarbitColumnFire] != 1 ||
		sess.varbitStat[dtVarbitColumnBlood] != 1 ||
		!sess.hasMessage("The force preventing access to the Pyramid has now vanished.") {
		t.Fatal("diamond placement failed")
	}

	// Pyramid entrance ladder + interior ladders + door.
	claim := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: dtPyramidLadderObject,
		Object: game.NewGameObject(dtPyramidLadderObject,
			game.Location{X: 3233, Y: 2897, Z: 0}, 10, 0, nil),
	}
	q.claimPyramidClimb(claim)
	if !claim.Handled || p.Location() != dtPyramidLanding ||
		q.stage(p) != dtStageEntered {
		t.Fatal("pyramid entrance claim failed")
	}
	q.handlePyramidObject(p, 6498, game.Location{X: 2909, Y: 4964, Z: 3})
	if p.Location() != (game.Location{X: 2844, Y: 4964, Z: 2}) {
		t.Fatal("pyramid ladder down failed")
	}
	q.handlePyramidObject(p, dtPyramidDoorObject, game.Location{X: 3234, Y: 9324, Z: 0})
	if p.Location() != dtPyramidDoorLanding {
		t.Fatal("pyramid door failed")
	}

	// Ancient altar locked before completion.
	if !q.ancientAltar(ttObject(p, 0, game.Location{})) ||
		!sess.hasMessage("You need to complete Desert Treasure I to use that spellbook.") ||
		p.Spellbook() != game.SpellbookNormal {
		t.Fatal("ancient altar lock failed")
	}
	// Ancient staff equip gate before completion.
	equipReq := &CanEquipRequest{Player: p, ItemID: dtAncientStaff, Allow: true}
	h.rt.checkEquipment(equipReq)
	if equipReq.Allow {
		t.Fatal("ancient staff equip gate failed")
	}

	// Completion: 3 QP, 20,000 Magic XP, ancient staff.
	magicBefore := p.Skills().Experience(game.SkillMagic)
	pointsBefore := attrInt(p.GetAttribute(questPointsAttribute))
	if got := dtVariant(q, p, 730); got !=
		"/the-ancient-pyramid-talking-to-azzanadra" {
		t.Fatalf("Azzanadra variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 730, StepID: dtCompleteStep,
	})
	if !q.quest.IsComplete(p) ||
		p.Skills().Experience(game.SkillMagic)-magicBefore != dtMagicXP ||
		attrInt(p.GetAttribute(questPointsAttribute))-pointsBefore != 3 ||
		!p83Held(p, dtAncientStaff, 1) {
		t.Fatal("completion reward failed")
	}

	// Ancient access after completion: altar toggle,
	// Jaldraocht toggle + prayer drain, equip gate open.
	q.ancientAltar(ttObject(p, 0, game.Location{}))
	if p.Spellbook() != game.SpellbookAncient {
		t.Fatal("ancient altar switch failed")
	}
	equipReq = &CanEquipRequest{Player: p, ItemID: dtAncientStaff, Allow: true}
	h.rt.checkEquipment(equipReq)
	if !equipReq.Allow {
		t.Fatal("ancient staff equip after DT failed")
	}
	p.Skills().SetCurrentLevels(game.SkillPrayer, 20)
	q.handleObject(ttObject(p, dtJaldraochtAltar, game.Location{}))
	if p.Spellbook() != game.SpellbookNormal ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 0 ||
		!sess.hasMessage("You feel a strange drain upon your memory...") {
		t.Fatal("Jaldraocht toggle off failed")
	}
	q.handleObject(ttObject(p, dtJaldraochtAltar, game.Location{}))
	if p.Spellbook() != game.SpellbookAncient ||
		!sess.hasMessage("You feel a strange wisdom fill your mind...") {
		t.Fatal("Jaldraocht toggle on failed")
	}
}

// TestDesertTreasureTerryYield: while The Dig Site is
// active Terry stays Dig Site's, even with DT started.
func TestDesertTreasureTerryYield(t *testing.T) {
	h := newHarness(t)
	q := h.rt.desertTreasure
	p, _ := newTestPlayer("terry")
	q.quest.SetStage(p, dtStageStarted)
	h.rt.byKey["the_dig_site"].SetStage(p, 4)
	if got := dtVariant(q, p, dtTerryNPC); got != "" {
		t.Fatalf("DT Terry should yield, got %s", got)
	}
	if got := h.rt.digSite.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dtTerryNPC,
	}); got == nil {
		t.Fatal("Dig Site Terry should answer while active")
	}
	// Pyramid entrance leaf passage route + open ticks.
	q.quest.SetStage(p, dtStagePlaced)
	p.SetLocation(game.Location{X: 3233, Y: 2898, Z: 0})
	route := &plugins.ObjectRouteEvent{
		Player: p, ObjectID: 6545, ClickType: 1,
		Object:         game.NewGameObject(6545, game.Location{X: 3233, Y: 2899, Z: 0}, 0, 0, nil),
		SourceLocation: p.Location(),
	}
	q.routePyramidEntrance(route)
	if route.Destination == nil || route.Destination.Y != 2898 {
		t.Fatalf("pyramid route destination = %v", route.Destination)
	}
	if !q.openPyramidEntrance(ttObject(p, 6545, game.Location{X: 3233, Y: 2899, Z: 0})) {
		t.Fatal("pyramid entrance open not claimed")
	}
	if q.passages[p] == nil {
		t.Fatal("pyramid passage not started")
	}
	q.cancelPyramidPassage(p)
	if q.passages[p] != nil {
		t.Fatal("pyramid passage cancel failed")
	}
	// Entrance refused before placement.
	p2, sess2 := newTestPlayer("pyramidgate")
	p2.SetLocation(game.Location{X: 3233, Y: 2898, Z: 0})
	q.openPyramidEntrance(ttObject(p2, 6545, game.Location{X: 3233, Y: 2899, Z: 0}))
	if !sess2.hasMessage("A powerful force prevents you from entering the pyramid.") {
		t.Fatal("pyramid entrance force gate failed")
	}
}
