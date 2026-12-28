package quests

// Phase 85 batch 3 tests: Nature Spirit, Plague City,
// Biohazard — start gates, stage progression, completion
// and rewards, journals, and each quest's bespoke leg
// (swamp gate, mirror/journal, pouch fill/reveal, ghast
// rot + three kills; berries to mask, water/dig/rope, cure
// mixing, mask rule, scroll; Plague-complete gate, feed/
// pigeons, distillator exchange, couriers/refund, Guidor
// secret, gate locks, gear kept on).

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// p85FoodDefs marks meat pies edible (the ghast rot leg).
type p85FoodDefs struct{ fakeItemDefs }

func (p85FoodDefs) InventoryActions(id int) []string {
	if id == meatPieItemID || id == applePieItemID {
		return []string{"Eat"}
	}
	return nil
}

func (p85FoodDefs) GroundActions(id int) []string { return nil }
func (p85FoodDefs) ShiftClickIndex(id int) int    { return -1 }

func p85CompleteQuest(t *testing.T, h *harness, p *game.Player, key string) {
	t.Helper()
	q := h.rt.questByKey(key)
	if q == nil {
		t.Fatalf("quest %s not registered", key)
	}
	q.SetStage(p, q.Def().completionValue())
}

func p85Stage(t *testing.T, q *Quest, p *game.Player, want int, what string) {
	t.Helper()
	if got := q.GetStage(p); got != want {
		t.Fatalf("%s: stage = %d, want %d", what, got, want)
	}
}

// ---- Nature Spirit ----

func TestNatureSpiritFlow(t *testing.T) {
	h := newHarness(t)
	n := &natureSpirit{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("nature_spirit"),
		spawned:      map[*game.Player]map[*game.NPC]bool{},
		visible:      map[*game.NPC]natureReveal{},
		gateApproach: map[*game.Player]game.Location{},
		ghastNext:    map[*game.Player]int{},
		bloomWait:    map[*game.Player]bool{},
		pouchWait:    map[*game.Player]bool{},
	}
	if n.quest == nil {
		t.Fatal("nature_spirit not registered")
	}
	p, session := newTestPlayer("natureflow")
	p.SetItemDefinitions(p85FoodDefs{})

	// Start gate: both prerequisites required.
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: drezelNPCID, Hook: natureStartHook,
	}
	n.handleStartHook(hook)
	p85Stage(t, n.quest, p, 0, "start without prereqs")
	p85CompleteQuest(t, h, p, "the_restless_ghost")
	n.handleStartHook(hook)
	p85Stage(t, n.quest, p, 0, "start with one prereq")
	p85CompleteQuest(t, h, p, "priest_in_peril")
	n.handleStartHook(hook)
	p85Stage(t, n.quest, p, natureStageStarted, "start with prereqs")
	if !p85JournalHas(natureJournal(p, n.quest, natureStageStarted, nil),
		"Enter Mort Myre swamp and find <col=800000>Filliman Tarlock</col>.") {
		t.Fatal("journal at start")
	}

	// Drezel's food hand-over.
	n.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: drezelNPCID, StepID: natureFoodMessageID, Kind: "message",
	})
	if !p81Has(p, meatPieItemID, 3) || !p81Has(p, applePieItemID, 3) {
		t.Fatal("Drezel food not given")
	}

	// Swamp gate: entry records stage 10; a stranger is
	// refused with the notice.
	game.MovePlayerTo(p, game.Location{X: 3443, Y: 3459, Z: 0})
	gate := &doors.DoorToggleEvent{
		Player: p, ObjectID: swampGateObjectID1,
		Location: game.Location{X: 3443, Y: 3458, Z: 0},
	}
	n.handleSwampGate(gate)
	p85Stage(t, n.quest, p, natureStageSwamp, "swamp entry")
	stranger, strangerSession := newTestPlayer("naturestranger")
	game.MovePlayerTo(stranger, game.Location{X: 3443, Y: 3459, Z: 0})
	refused := &doors.DoorToggleEvent{
		Player: stranger, ObjectID: swampGateObjectID2,
		Location: game.Location{X: 3444, Y: 3458, Z: 0},
	}
	n.handleSwampGate(refused)
	if !refused.Handled || !strangerSession.hasMessage(natureSwampGateNotice) {
		t.Fatal("swamp gate did not refuse stranger")
	}

	// Mirror line, then journal hand-over.
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(ghostspeakAmuletItemID, 1))
	p85Give(p, mirrorItemID, 1)
	n.quest.SetStage(p, natureStageSpoken)
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: fillimanNPCID, Text: "It must be a sign...",
	}
	n.handleLine(line)
	if line.After == nil {
		t.Fatal("mirror line set no After")
	}
	line.After()
	p85Stage(t, n.quest, p, natureStageMirror, "mirror shown")
	p85Give(p, journalItemID, 1)
	n.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: fillimanNPCID, StepID: natureJournalGivenID, Kind: "message",
	})
	p85Stage(t, n.quest, p, natureStageJournal, "journal given")
	if p81Has(p, journalItemID, 1) {
		t.Fatal("journal not taken")
	}

	// Druidic spell line.
	spellLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: fillimanNPCID,
		Text: "It is required if you're to cast this druid spell.",
	}
	n.handleLine(spellLine)
	spellLine.After()
	p85Stage(t, n.quest, p, natureStageSpell, "spell received")
	if !p81Has(p, druidicSpellItemID, 1) {
		t.Fatal("druidic spell not given")
	}

	// Sickle blessing and pouch hand-over.
	n.quest.SetStage(p, natureStageTransform)
	p85Give(p, silverSickleItemID, 1)
	n.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: natureSpiritNPCID, StepID: natureSickleMessageID, Kind: "message",
	})
	p85Stage(t, n.quest, p, natureStageSickle, "sickle blessed")
	if !p81Has(p, silverSickleBItemID, 1) || p81Has(p, silverSickleItemID, 1) {
		t.Fatal("sickle not blessed")
	}
	n.quest.SetStage(p, natureStageBloom)
	n.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: natureSpiritNPCID, StepID: naturePouchMessageID, Kind: "message",
	})
	p85Stage(t, n.quest, p, natureStagePouch, "pouch given")
	if !p81Has(p, druidPouchItemID, 1) {
		t.Fatal("pouch not given")
	}

	// Pouch fill: pear 3 + stem 2 + fungus 1 = 6 charges.
	p85Give(p, mortMyrePearItemID, 1)
	p85Give(p, mortMyreStemItemID, 1)
	p85Give(p, mortMyreFungusItemID, 1)
	if !n.fillPouch(p, mortMyrePearItemID) {
		t.Fatal("fillPouch refused")
	}
	if got := p.Inventory().GetAmount(druidPouchFilledItemID); got != 6 {
		t.Fatalf("pouch charges = %d, want 6", got)
	}
	if p81Has(p, druidPouchItemID, 1) {
		t.Fatal("empty pouch kept after fill")
	}

	// Ghast rot: no pouch charge spent when the roll misses;
	// a hit with a filled pouch reveals instead of rotting.
	game.MovePlayerTo(p, game.Location{X: 3450, Y: 3350, Z: 0})
	ghast := game.NewNPC(ghastNPCID, game.Location{X: 3452, Y: 3350, Z: 0})
	rolls := []float64{0.99, 0.99, 0.1}
	n.randFloat = func() float64 {
		if len(rolls) == 0 {
			return 0.99
		}
		v := rolls[0]
		rolls = rolls[1:]
		return v
	}
	n.ghastAttack(p, ghast) // delay roll, miss roll 0.99? no: 0.99 >= 0.7 hit
	if got := p.Inventory().GetAmount(druidPouchFilledItemID); got != 5 {
		t.Fatalf("pouch charges after reveal = %d, want 5", got)
	}
	if !p81Has(p, meatPieItemID, 3) {
		t.Fatal("food rotted despite pouch reveal")
	}
	if n.visibleGhastFor(p, ghast) == nil {
		t.Fatal("ghast not revealed")
	}

	// Rot leg: empty the pouch, then a hit rots one pie.
	p.Inventory().DeleteNumber(druidPouchFilledItemID, 5)
	p85Give(p, druidPouchItemID, 1)
	rolls = []float64{0.5, 0.99}
	n.ghastAttack(p, game.NewNPC(ghastNPCID, game.Location{X: 3452, Y: 3350, Z: 0}))
	if !p81Has(p, rottenFoodItemID, 1) {
		t.Fatal("ghast did not rot food")
	}
	_ = session

	// Three revealed-ghast kills, then completion + reward.
	for i, want := range []int{95, 100, natureStageGhast3} {
		visible := n.spawnVisibleGhast(p,
			game.NewNPC(ghastNPCID, game.Location{X: 3452, Y: 3350, Z: 0}))
		n.handleGhastDeath(&plugins.NpcDeathEvent{Killer: p, NPC: visible, NpcID: ghastVisibleNPCID})
		p85Stage(t, n.quest, p, want, "ghast kill")
		_ = i
	}
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	n.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: natureSpiritNPCID, StepID: natureCompleteAction,
	})
	if !n.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)) - qpBefore; got != 2 {
		t.Fatalf("quest points gained = %d, want 2", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got < 3000 {
		t.Fatalf("crafting xp = %d, want >= 3000", got)
	}
	if got := p.Skills().Experience(game.SkillDefence); got < 2000 {
		t.Fatalf("defence xp = %d, want >= 2000", got)
	}
	if !p85JournalHas(natureJournal(p, n.quest, natureStageComplete, nil),
		"<col=ff0000>QUEST COMPLETE!</col>") {
		t.Fatal("journal at complete")
	}
}

// ---- Plague City ----

func TestPlagueCityFlow(t *testing.T) {
	h := newHarness(t)
	q := &plagueCity{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("plague_city"),
		scenes:       NewQuestScenes(h.rt.api, SceneOptions{RecoveryAttribute: plagueSceneExitAttr}),
		pendingDoors: map[*game.Player]plugins.GameObject{},
		digging:      map[*game.Player]bool{},
	}
	if q.quest == nil {
		t.Fatal("plague_city not registered")
	}
	p, _ := newTestPlayer("plagueflow")

	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: edmondNPCID, Hook: plagueStartHook,
	})
	p85Stage(t, q.quest, p, plagueStageBerries, "start")

	// Berries to Alrena for the gas mask.
	p85Give(p, dwellberriesItemID, 1)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4249, StepID: "Br9tOd", Kind: "message",
	})
	p85Stage(t, q.quest, p, plagueStageGasMask, "mask")
	if !p81Has(p, gasMaskItemID, 1) || p81Has(p, dwellberriesItemID, 1) {
		t.Fatal("mask exchange failed")
	}

	// Four buckets of water soften the mud, then dig.
	q.quest.SetStage(p, plagueStageSoften)
	for i := 0; i < 4; i++ {
		p85Give(p, bucketOfWaterItemID, 1)
		q.pourWater(p)
	}
	p85Stage(t, q.quest, p, plagueStageWater4, "water x4")
	q.digTunnel(p)
	h.processTicks(3)
	p85Stage(t, q.quest, p, plagueStageTunnel, "dig")
	if p.Location() != plagueSewerLanding {
		t.Fatalf("after dig at %v, want sewer", p.Location())
	}

	// Rope needs the grill checked first.
	p85Give(p, ropeItemID, 1)
	q.tieRope(p)
	p85Stage(t, q.quest, p, plagueStageTunnel, "rope before grill check")
	p.SetAttribute(plagueGrillCheckedAttr, true)
	q.tieRope(p)
	p85Stage(t, q.quest, p, plagueStageRope, "rope tied")
	if p81Has(p, ropeItemID, 1) {
		t.Fatal("rope not consumed")
	}

	// Book return to Ted.
	q.quest.SetStage(p, plagueStagePicture)
	p85Give(p, plagueBookItemID, 1)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tedRehnisonNPCID, StepID: "zQse1w", Kind: "message",
	})
	p85Stage(t, q.quest, p, plagueStageBook, "book returned")

	// Hangover cure mixing.
	p85Give(p, chocolateDustItemID, 1)
	p85Give(p, bucketOfMilkItemID, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: chocolateDustItemID, UsedWithItemID: bucketOfMilkItemID,
	})
	if !p81Has(p, chocolateyMilkItemID, 1) {
		t.Fatal("chocolatey milk not mixed")
	}
	p85Give(p, snapeGrassItemID, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: snapeGrassItemID, UsedWithItemID: chocolateyMilkItemID,
	})
	if !p81Has(p, hangoverCureItemID, 1) {
		t.Fatal("hangover cure not mixed")
	}

	// Bravek: note, cure, warrant.
	q.quest.SetStage(p, plagueStageClerk)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4252, StepID: "nxSgWb", Kind: "message",
	})
	p85Stage(t, q.quest, p, plagueStageCure, "note given")
	if !p81Has(p, scruffyNoteItemID, 1) {
		t.Fatal("scruffy note not given")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4252, StepID: "Z2OftI", Kind: "message",
	})
	p85Stage(t, q.quest, p, plagueStageWarrant, "cure given")
	if p81Has(p, hangoverCureItemID, 1) {
		t.Fatal("cure not consumed")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4252, StepID: "Pn2ogc", Kind: "message",
	})
	if !p81Has(p, warrantItemID, 1) {
		t.Fatal("warrant not given")
	}

	// Mask rule: worn in West Ardougne it stays on until
	// Biohazard starts.
	game.MovePlayerTo(p, game.Location{X: 2500, Y: 3300, Z: 0})
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(gasMaskItemID, 1))
	unequip := &plugins.CanUnequipEvent{Player: p, Slot: game.HeadSlot, Item: game.NewItem(gasMaskItemID, 1)}
	q.keepMaskOnUnequip(unequip)
	if unequip.Allow == nil || *unequip.Allow {
		t.Fatal("mask unequip allowed in West Ardougne")
	}
	bio := h.rt.questByKey("biohazard")
	bio.SetStage(p, bioStageStarted)
	unequip2 := &plugins.CanUnequipEvent{Player: p, Slot: game.HeadSlot, Item: game.NewItem(gasMaskItemID, 1)}
	q.keepMaskOnUnequip(unequip2)
	if unequip2.Allow != nil && !*unequip2.Allow {
		t.Fatal("plague mask rule still active after Biohazard started")
	}
	bio.SetStage(p, 0)

	// Completion at Edmond takes the quest items.
	q.quest.SetStage(p, plagueStageFreed)
	p85Give(p, smallKeyItemID, 1)
	p85Give(p, pictureItemID, 1)
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: edmondNPCID, StepID: plagueCompleteAction,
	})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)) - qpBefore; got != 1 {
		t.Fatalf("quest points gained = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillMining); got < 2425 {
		t.Fatalf("mining xp = %d, want >= 2425", got)
	}
	for _, itemID := range []int{warrantItemID, smallKeyItemID, scruffyNoteItemID, pictureItemID} {
		if p81Has(p, itemID, 1) {
			t.Fatalf("completion kept item %d", itemID)
		}
	}
	if !p85JournalHas(plagueJournal(p, q.quest, plagueStageComplete, nil),
		"<col=ff0000>QUEST COMPLETE!</col>") {
		t.Fatal("journal at complete")
	}

	// Scroll: read teaches the teleport, second read ashes.
	p85Give(p, ardougneScrollItemID, 2)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == ardougneScrollItemID {
			slot = i
			break
		}
	}
	if slot < 0 {
		t.Fatal("scroll not in inventory")
	}
	if !q.readScroll(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ardougneScrollItemID, Slot: slot,
	}) {
		t.Fatal("readScroll refused")
	}
	p85Stage(t, q.quest, p, plagueStageScroll, "scroll read")
	slot = -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == ardougneScrollItemID {
			slot = i
			break
		}
	}
	if slot < 0 {
		t.Fatal("second scroll missing")
	}
	q.readScroll(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ardougneScrollItemID, Slot: slot,
	})
	if !p81Has(p, ashesItemID, 1) {
		t.Fatal("second scroll did not become ashes")
	}
}

// ---- Biohazard ----

func TestBiohazardFlow(t *testing.T) {
	h := newHarness(t)
	b := &biohazard{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("biohazard"),
		pendingDoors: map[*game.Player]*bioPendingDoor{},
		passingDoors: map[*game.Player]bool{},
		ladderScenes: map[*game.Player]*bioLadderScene{},
		squeezing:    map[*game.Player]bool{},
	}
	if b.quest == nil {
		t.Fatal("biohazard not registered")
	}
	p, session := newTestPlayer("bioflow")

	// Start gate: Plague City must be complete; Elena's
	// variant yields to Plague City until then.
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: 1102, Hook: biohazardStartHook,
	}
	b.handleStartHook(hook)
	p85Stage(t, b.quest, p, 0, "start before Plague City")
	if got := b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 1102}); got != nil {
		t.Fatal("Elena variant claimed before Plague City complete")
	}
	p85CompleteQuest(t, h, p, "plague_city")
	b.handleStartHook(hook)
	p85Stage(t, b.quest, p, bioStageStarted, "start")

	// Jerico advances on talk; bird feed line gives feed.
	b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: jericoNPCID})
	p85Stage(t, b.quest, p, bioStageJerico, "jerico talk")
	b.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: jericoNPCID,
		Text:  "Mmm, bird feed! Now what could I do with that?",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	if !p81Has(p, birdFeedItemID, 1) {
		t.Fatal("bird feed not given")
	}

	// Feed throw, then pigeons beside the watchtower.
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: jericoNPCID, StepID: "K9XBDO", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStageFeed, "feed thrown")
	p85Give(p, pigeonCageItemID, 1)
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: jericoNPCID, StepID: "NoNFvc", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStagePigeons, "pigeons released")
	if !p81Has(p, pigeonCageEmptyItemID, 1) || p81Has(p, pigeonCageItemID, 1) {
		t.Fatal("cage not emptied")
	}

	// Ladder climb westbound crosses the wall (stage 5).
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 8804, StepID: "vosgpt", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	h.processTicks(1)
	p85Stage(t, b.quest, p, bioStageClimbed, "wall climbed")
	if p.Location() != bioWestLanding {
		t.Fatalf("after climb at %v, want west landing", p.Location())
	}

	// Rotten apple in the stew, crate distillator.
	p85Give(p, rottenAppleItemID, 1)
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hqDoorMournerNPCID, StepID: "fCdVDF", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStageStew, "stew poisoned")
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: sickestMournerNPCID, StepID: "A6Q5pT", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStageDistillator, "distillator found")
	if !p81Has(p, distillatorItemID, 1) {
		t.Fatal("distillator not given")
	}

	// Sickest mourner drops: key removed from the table,
	// handed over on death.
	roll := &npcdrops.RollEvent{
		Killer: p, NpcID: sickestMournerNPCID,
		Drops: []npcdrops.Drop{{ItemID: mournerKeyItemID, Amount: 1}, {ItemID: coinsItemID, Amount: 5}},
	}
	b.keepKeyForQuest(roll)
	for _, drop := range roll.Drops {
		if drop.ItemID == mournerKeyItemID {
			t.Fatal("key left in drop table")
		}
	}
	b.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: game.NewNPC(sickestMournerNPCID, p.Location()),
		NpcID: sickestMournerNPCID,
	})
	if !p81Has(p, mournerKeyItemID, 1) {
		t.Fatal("key not handed over on death")
	}

	// Elena exchange: distillator for sample + vials.
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 1102, StepID: "Vpxjql", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStageGiven, "distillator given")
	for _, itemID := range []int{plagueSampleItemID, etheneaItemID, liquidHoneyItemID, sulphuricBrolineItemID} {
		if !p81Has(p, itemID, 1) {
			t.Fatalf("Elena did not give item %d", itemID)
		}
	}
	if p81Has(p, distillatorItemID, 1) {
		t.Fatal("distillator kept")
	}

	// Chemist talk advances and gives touch paper.
	b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: chemistNPCID})
	p85Stage(t, b.quest, p, bioStageChemist, "chemist talk")
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: chemistNPCID, StepID: "CQkuOd", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	if !p81Has(p, touchPaperItemID, 1) {
		t.Fatal("touch paper not given")
	}

	// Courier hand-off and return; wrong-vial refund once.
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 1103, StepID: "x", Kind: "message",
		Text:  "You give him the vial of ethenea.",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	if p81Has(p, etheneaItemID, 1) {
		t.Fatal("ethenea not handed to courier")
	}
	if !b.hasElenaLoan(p) {
		t.Fatal("loan not recognised with courier vial")
	}
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 1104, StepID: "y", Kind: "message",
		Text:  "He gives you the vial of ethenea.",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	if !p81Has(p, etheneaItemID, 1) {
		t.Fatal("ethenea not returned by courier")
	}
	// Chancy refund: record a wrong vial, refund 10 once.
	given := b.givenVials(p)
	given["chancy"] = etheneaItemID
	b.saveGivenVials(p, given)
	coinsBefore := p.Inventory().GetAmount(coinsItemID)
	for i := 0; i < 2; i++ {
		b.handleAction(&game.NpcDialogueActionEvent{
			Player: p, NPCID: 1106, StepID: "dzf0rc", Kind: "message",
			Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
		})
	}
	if got := p.Inventory().GetAmount(coinsItemID) - coinsBefore; got != 10 {
		t.Fatalf("chancy refund = %d coins, want 10 once", got)
	}
	given = b.givenVials(p)
	delete(given, "chancy")
	b.saveGivenVials(p, given)

	// Guidor secret consumes the evidence.
	p.Equipment().SetItem(game.BodySlot, game.NewItem(priestGownTopItemID, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(priestGownBottomItemID, 1))
	b.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: guidorNPCID,
		Text:  "This result can only mean one thing: there is no plague!",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	p85Stage(t, b.quest, p, bioStageSecret, "guidor secret")
	for _, itemID := range []int{plagueSampleItemID, etheneaItemID, liquidHoneyItemID, sulphuricBrolineItemID, touchPaperItemID} {
		if p81Has(p, itemID, 1) {
			t.Fatalf("evidence item %d kept", itemID)
		}
	}

	// Elena report, then King Lathas completion.
	b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 1102})
	p85Stage(t, b.quest, p, bioStageReported, "elena report")
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 8046, StepID: biohazardCompleteAction, Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: biohazardPage}},
	})
	if !b.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)) - qpBefore; got != 3 {
		t.Fatalf("quest points gained = %d, want 3", got)
	}
	if got := p.Skills().Experience(game.SkillThieving); got < 1250 {
		t.Fatalf("thieving xp = %d, want >= 1250", got)
	}
	if p81Has(p, mournerKeyItemID, 1) {
		t.Fatal("mourner key kept after completion")
	}
	if !p85JournalHas(biohazardJournal(p, b.quest, bioStageComplete, nil),
		"<col=ff0000>QUEST COMPLETE!</col>") {
		t.Fatal("journal at complete")
	}
	_ = session
}

func TestBiohazardGatesAndGear(t *testing.T) {
	h := newHarness(t)
	b := &biohazard{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("biohazard"),
		pendingDoors: map[*game.Player]*bioPendingDoor{},
		passingDoors: map[*game.Player]bool{},
		ladderScenes: map[*game.Player]*bioLadderScene{},
		squeezing:    map[*game.Player]bool{},
	}
	p, session := newTestPlayer("biogates")
	b.quest.SetStage(p, bioStageClimbed)

	// Wall gate blocked before completion.
	wall := &doors.DoorToggleEvent{
		Player: p, ObjectID: 8738,
		Object:   game.NewGameObject(8738, game.Location{X: 2557, Y: 3299, Z: 0}, 0, 0, nil),
		Location: game.Location{X: 2557, Y: 3299, Z: 0},
	}
	b.handleDoorToggle(wall)
	if !wall.Handled || !session.hasMessage("The guards will not let you into West Ardougne until you have exposed the plague plot.") {
		t.Fatal("wall gate not blocked")
	}
	// Camp gate locked before completion.
	camp := &doors.DoorToggleEvent{
		Player: p, ObjectID: 2039,
		Object:   game.NewGameObject(2039, game.Location{X: 2517, Y: 3356, Z: 0}, 0, 0, nil),
		Location: game.Location{X: 2517, Y: 3356, Z: 0},
	}
	b.handleDoorToggle(camp)
	if !camp.Handled || !session.hasMessage(bioCampLockedMessage) {
		t.Fatal("camp gate not locked")
	}
	// After completion both pass.
	b.quest.SetStage(p, bioStageComplete)
	wall2 := &doors.DoorToggleEvent{
		Player: p, ObjectID: 8738,
		Object:   game.NewGameObject(8738, game.Location{X: 2557, Y: 3299, Z: 0}, 0, 0, nil),
		Location: game.Location{X: 2557, Y: 3299, Z: 0},
	}
	b.handleDoorToggle(wall2)
	if wall2.Handled {
		t.Fatal("wall gate blocked after completion")
	}

	// Gear kept on: gas mask in West Ardougne, gown in HQ.
	b.quest.SetStage(p, bioStageStew)
	game.MovePlayerTo(p, game.Location{X: 2500, Y: 3300, Z: 0})
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(gasMaskItemID, 1))
	unequip := &plugins.CanUnequipEvent{Player: p, Slot: game.HeadSlot, Item: game.NewItem(gasMaskItemID, 1)}
	b.refuseUnequip(unequip)
	if unequip.Allow == nil || *unequip.Allow {
		t.Fatal("gas mask unequip allowed in West Ardougne")
	}
	game.MovePlayerTo(p, game.Location{X: 2550, Y: 3324, Z: 0})
	p.Equipment().SetItem(game.BodySlot, game.NewItem(medicalGownItemID, 1))
	gown := &plugins.CanUnequipEvent{Player: p, Slot: game.BodySlot, Item: game.NewItem(medicalGownItemID, 1)}
	b.refuseUnequip(gown)
	if gown.Allow == nil || *gown.Allow {
		t.Fatal("medical gown unequip allowed in HQ")
	}
}
