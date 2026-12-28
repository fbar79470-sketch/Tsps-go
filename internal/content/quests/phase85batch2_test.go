package quests

// Phase 85 batch 2 tests: Alfred Grimhand's Barcrawl, Horror
// from the Deep, Enter the Abyss, Merlin's Crystal — start
// gates, stage progression, completion and rewards, journals,
// and each quest's bespoke leg (signature mask + gate +
// auto-smash, mother weakness/phase cycle, Abyss readings +
// gate flip, crate/Mordred/Excalibur).

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// p85NamedDefs adds item names to the fake definitions (the
// wall sword/arrow and worn-god-item name matches).
type p85NamedDefs struct {
	fakeItemDefs
	names map[int]string
}

func (d p85NamedDefs) ItemName(id int) string { return d.names[id] }

// p85Drive advances a hand-built dialogue chain to its end,
// taking choices (0-based) in order.
func p85Drive(t *testing.T, p *game.Player, choices ...int) {
	t.Helper()
	manager := p.GetDialogueManager()
	next := 0
	for i := 0; i < 200; i++ {
		current := manager.GetCurrent()
		if current == nil {
			return
		}
		if _, isChoice := current.(*game.OptionDialogue); isChoice {
			choice := 0
			if next < len(choices) {
				choice = choices[next]
				next++
			}
			manager.HandleOption(game.DialogueOption(choice + 1))
			continue
		}
		manager.Advance()
	}
	t.Fatal("dialogue chain did not end")
}

func p85Talk(npcID int) *plugins.NpcInteractionEvent {
	return &plugins.NpcInteractionEvent{NpcID: npcID, Action: "Talk-to", ClickType: 1}
}

// ---- Barcrawl ----

func TestBarcrawlFlow(t *testing.T) {
	h := newHarness(t)
	b := &barcrawl{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("alfred-grimhands-barcrawl")}
	if b.quest == nil {
		t.Fatal("barcrawl not registered")
	}
	p, session := newTestPlayer("barcrawlflow")
	p85Give(p, coinsItemID, 208)

	// The gate blocks west of it before the crawl.
	game.MovePlayerTo(p, game.Location{X: 2545, Y: 3569, Z: 0})
	gate := &doors.DoorToggleEvent{
		Player: p, ObjectID: 2115,
		Object:   game.NewGameObject(2115, game.Location{X: 2545, Y: 3569, Z: 0}, 0, 0, nil),
		Location: game.Location{X: 2545, Y: 3569, Z: 0},
	}
	b.handleGateToggle(gate)
	if !gate.Handled || !session.hasMessage("You need to complete Alfred Grimhand's Barcrawl to enter.") {
		t.Fatal("gate did not block pre-crawl")
	}

	// Start: gate choice, then the barbarian claim.
	event := p85Talk(barcrawlGuardPreNPCID)
	event.Player = p
	if !b.handleNpcInteraction(event) {
		t.Fatal("guard talk not claimed")
	}
	p85Drive(t, p, 0, 1)
	if got := b.quest.GetStage(p); got != 1 {
		t.Fatalf("stage = %d, want 1", got)
	}
	if !p81Has(p, barcrawlCardItemID, 1) {
		t.Fatal("card not given")
	}
	if session.GetVarp(barcrawlVarp) != 1 || session.GetVarbit(barcrawlProgressVarbit) != 1 {
		t.Fatalf("varp/varbit = %d/%d, want 1/1",
			session.GetVarp(barcrawlVarp), session.GetVarbit(barcrawlProgressVarbit))
	}

	// All ten bars sign, 208 coins in total.
	for i := range barcrawlBars {
		bar := &barcrawlBars[i]
		talk := p85Talk(bar.npcs[0])
		talk.Player = p
		talk.DefinitionName = "Bartender"
		if !b.handleNpcInteraction(talk) {
			t.Fatalf("%s talk not claimed", bar.name)
		}
		p85Drive(t, p)
		if !b.isSigned(p, bar) {
			t.Fatalf("%s not signed", bar.name)
		}
		if got := b.signedCount(p); got != i+1 {
			t.Fatalf("signed = %d, want %d", got, i+1)
		}
		// A signed bar is not intercepted again.
		again := p85Talk(bar.npcs[0])
		again.Player = p
		if b.handleNpcInteraction(again) {
			t.Fatalf("%s re-intercepted after signing", bar.name)
		}
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != 0 {
		t.Fatalf("coins left = %d, want 0 (208 spent)", got)
	}
	if !session.hasMessage("Bartender giggles and signs your card.") {
		t.Fatal("rising sun signed message missing")
	}

	// Card read lists the bars signed.
	if !b.readCard(&plugins.PluginItemActionEvent{Player: p, ItemID: barcrawlCardItemID, Option: "Read"}) {
		t.Fatal("card read not claimed")
	}
	p85Drive(t, p)

	// Hand in: silent completion, auto-smash accepted.
	event = p85Talk(barcrawlGuardPreNPCID)
	event.Player = p
	b.handleNpcInteraction(event)
	p85Drive(t, p, 0)
	if !b.quest.IsComplete(p) {
		t.Fatal("barcrawl not complete")
	}
	if p81Has(p, barcrawlCardItemID, 1) {
		t.Fatal("card not consumed")
	}
	if !p81Flag(p, barcrawlAutoSmashAttr) || session.GetVarbit(barcrawlAutoSmashVarbit) != 1 {
		t.Fatal("auto-smash not turned on")
	}
	if session.GetVarp(barcrawlVarp) != 2 || session.GetVarbit(barcrawlProgressVarbit) != 2 {
		t.Fatal("completion varp/varbit not 2")
	}
	if got := session.GetVarp(questPointsVarp); got != 0 {
		t.Fatalf("quest points = %d, want 0", got)
	}
	if !session.hasMessage("Vial smashing is now turned on.") {
		t.Fatal("auto-smash message missing")
	}

	// The gate passes now; the setting toggles.
	gate.Handled = false
	b.handleGateToggle(gate)
	if gate.Handled {
		t.Fatal("gate still blocks after completion")
	}
	payload := map[string]any{"player": p, "settingId": 380, "handled": false}
	b.autoSmashSettingClicked(payload)
	if payload["handled"] != true || p81Flag(p, barcrawlAutoSmashAttr) {
		t.Fatal("setting did not toggle auto-smash off")
	}
	// Toggle-vials on the post-crawl guard.
	toggle := &plugins.NpcInteractionEvent{Player: p, NpcID: barcrawlGuardPostNPCID, Action: "Toggle-vials"}
	if !b.handleNpcInteraction(toggle) || !p81Flag(p, barcrawlAutoSmashAttr) {
		t.Fatal("toggle-vials did not turn auto-smash on")
	}
}

func TestBarcrawlLostCardAndDecline(t *testing.T) {
	h := newHarness(t)
	b := &barcrawl{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("alfred-grimhands-barcrawl")}
	p, session := newTestPlayer("barcrawllost")

	// Locked setting before completion.
	payload := map[string]any{"player": p, "settingId": 380, "handled": false}
	b.autoSmashSettingClicked(payload)
	if !session.hasMessage(barcrawlAutoSmashLocked) {
		t.Fatal("locked setting message missing")
	}

	// Mid-crawl, card lost: restart resets the mask.
	b.quest.SetStage(p, 1)
	p.SetAttribute(barcrawlBarsAttr, 0b111)
	event := p85Talk(barcrawlGuardPreNPCID)
	event.Player = p
	b.handleNpcInteraction(event)
	p85Drive(t, p)
	if b.barMask(p) != 0 || !p81Has(p, barcrawlCardItemID, 1) {
		t.Fatalf("restart mask/card = %d/%v", b.barMask(p), p81Has(p, barcrawlCardItemID, 1))
	}

	// Broke at a bar: decline line, no signature.
	talk := p85Talk(barcrawlBars[0].npcs[0])
	talk.Player = p
	if !b.handleNpcInteraction(talk) {
		t.Fatal("bar talk not claimed")
	}
	p85Drive(t, p)
	if b.isSigned(p, &barcrawlBars[0]) {
		t.Fatal("signed without paying")
	}
}

// ---- Horror from the Deep ----

type p85FakeSpell struct{ id int }

func (s *p85FakeSpell) SpellID() int                    { return s.id }
func (s *p85FakeSpell) MaximumHit() int                 { return 0 }
func (s *p85FakeSpell) BaseExperience() int             { return 0 }
func (s *p85FakeSpell) SplashExperience() int           { return 0 }
func (s *p85FakeSpell) AttackSpeed() int                { return 0 }
func (s *p85FakeSpell) HitDelay() int                   { return -1 }
func (s *p85FakeSpell) CanCast(*game.Player, bool) bool { return true }
func (s *p85FakeSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s *p85FakeSpell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s *p85FakeSpell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s *p85FakeSpell) SpellRadius() int                                 { return 0 }

func TestHorrorFlow(t *testing.T) {
	h := newHarness(t)
	hr := &horror{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("horror_from_the_deep"),
		bosses: map[*game.Player]*game.NPC{}, mothers: map[*game.Player]*horrorMotherState{},
	}
	if hr.quest == nil {
		t.Fatal("horror not registered")
	}
	p, session := newTestPlayer("horrorflow")
	p.SetItemDefinitions(p85NamedDefs{names: map[int]string{
		882: "Bronze arrow", 1277: "Bronze sword",
	}})

	// Start gates: Agility, then Barcrawl.
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: larrissaNPCID, Hook: horrorStartHook}
	hr.handleStartHook(hook)
	if hr.quest.GetStage(p) != 0 || !hook.End ||
		!session.hasMessage("You need an Agility level of at least 35 to start this quest.") {
		t.Fatal("agility gate did not refuse")
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 35)
	p.Skills().SetCurrentLevel(game.SkillAgility, 35, true)
	hook.End = false
	hr.handleStartHook(hook)
	if hr.quest.GetStage(p) != 0 ||
		!session.hasMessage("You need to complete Alfred Grimhand's Barcrawl to start this quest.") {
		t.Fatal("barcrawl gate did not refuse")
	}
	h.rt.questByKey("alfred-grimhands-barcrawl").SetStage(p, 2)
	hr.handleStartHook(hook)
	if got := hr.quest.GetStage(p); got != 1 {
		t.Fatalf("stage = %d, want 1", got)
	}

	// Gunnjorn gives the key.
	if got := hr.gunnjornVariant(p); got != "getting-the-key" {
		t.Fatalf("gunnjorn variant = %q", got)
	}
	hr.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gunnjornNPCID, StepID: "Wh6Z8x"})
	if !p81Has(p, lighthouseKeyItemID, 1) || session.GetVarbit(38) != 1 {
		t.Fatal("key not given / varbit 38 not set")
	}

	// Bridge halves.
	p85Give(p, plankItemID, 2)
	p85Give(p, dsSteelNailsItemID, 60)
	p85Give(p, hammerItemID, 1)
	for _, bridgeID := range []int{brokenBridgeID, brokenBridge2ID} {
		event := &plugins.ItemOnObjectEvent{Player: p, ObjectID: bridgeID, ItemID: plankItemID}
		hr.handleItemOnObject(event)
		if !event.Handled {
			t.Fatal("bridge plank not handled")
		}
	}
	if !hr.bridgesFixed(p) || session.GetVarbit(36) != 1 || session.GetVarbit(37) != 1 {
		t.Fatal("bridge not fixed / varbits not set")
	}
	if !session.hasMessage("You have now made a makeshift walkway over the bridge.") {
		t.Fatal("bridge message missing")
	}

	// Lighthouse door: unlock, then cross to stage 2.
	game.MovePlayerTo(p, game.Location{X: 2509, Y: 3635, Z: 0})
	door := &plugins.ObjectInteractionEvent{Player: p, ObjectID: lighthouseDoorID, Location: horrorDoorTile}
	hr.handleObjectInteraction(door)
	if p81Has(p, lighthouseKeyItemID, 1) || hr.quest.GetStage(p) != 1 {
		t.Fatal("door unlock consumed key / stage moved early")
	}
	door.Handled = false
	hr.handleObjectInteraction(door)
	if hr.quest.GetStage(p) != 2 || p.Location().Y != 3636 {
		t.Fatalf("entered stage/loc = %d/%v", hr.quest.GetStage(p), p.Location())
	}

	// Bookcase hands over the three books once.
	hr.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: horrorBookcaseID})
	for _, book := range []int{horrorManualItemID, horrorDiaryItemID, horrorJournalItemID} {
		if !p81Has(p, book, 1) {
			t.Fatalf("book %d not given", book)
		}
	}
	hr.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: horrorBookcaseID})
	if !session.hasMessage("There is nothing else of interest here.") {
		t.Fatal("bookcase empty message missing")
	}

	// Ladders refuse before the repair.
	ladder := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: ironLadderID,
		Object: game.NewGameObject(ironLadderID, game.Location{X: 2510, Y: 3645, Z: 0}, 0, 0, nil),
	}
	hr.handleLadderClaim(ladder)
	if !ladder.Handled || !session.hasMessage("You must fix the lighthouse before any ships crash!") {
		t.Fatal("ladder did not refuse pre-repair")
	}

	// Lighting mechanism: tar, glass, light -> stage 4.
	p85Give(p, swampTarItemID, 1)
	p85Give(p, moltenGlassItemID, 1)
	p85Give(p, tinderboxItemID, 1)
	for _, itemID := range []int{swampTarItemID, moltenGlassItemID, tinderboxItemID} {
		hr.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 4587, ItemID: itemID})
	}
	if hr.quest.GetStage(p) != 4 {
		t.Fatalf("stage = %d, want 4 repaired", hr.quest.GetStage(p))
	}
	if !session.hasMessage("You have managed to repair the lighthouse torch!") {
		t.Fatal("repaired message missing")
	}

	// Strange wall: four runes, arrow and sword by name.
	for _, itemID := range []int{556, 555, 557, 554, 882, 1277} {
		p85Give(p, itemID, 1)
		hr.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 4543, ItemID: itemID})
		if p81Has(p, itemID, 1) {
			t.Fatalf("wall item %d not consumed", itemID)
		}
	}
	if !hr.wallComplete(p) || session.GetVarbit(35) != 1 {
		t.Fatal("wall not complete / basement door varbit not set")
	}
	if !session.hasMessage("You hear the sound of something moving within the wall.") {
		t.Fatal("wall complete message missing")
	}

	// Dagannoth jr spawn and death -> stage 5.
	hr.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: jossikDungeonNPCID, StepID: horrorSpawnJrActionID})
	jr := hr.bosses[p]
	if jr == nil || jr.ID != dagannothJrNPCID {
		t.Fatal("dagannoth jr not spawned")
	}
	hr.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: jr, NpcID: dagannothJrNPCID})
	if hr.quest.GetStage(p) != 5 {
		t.Fatalf("stage = %d, want 5", hr.quest.GetStage(p))
	}

	// Mother: white/air phase gates melee, passes air magic.
	hr.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: jossikDungeonNPCID, StepID: horrorSpawnMotherAction})
	mother := hr.bosses[p]
	if mother == nil || mother.ContentID() != 983 {
		t.Fatalf("mother spawn/content = %v", mother)
	}
	_ = p.GetCombat()
	_ = mother.GetCombat()
	melee := game.NewHitDamage(10, game.HitMaskRed)
	hr.motherHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &mother.Mobile,
		CombatType: plugins.CombatTypeMelee, Damage: melee,
	})
	if melee.Damage() != 0 {
		t.Fatalf("melee damage = %d, want 0 in air phase", melee.Damage())
	}
	air := game.NewHitDamage(10, game.HitMaskRed)
	pending := game.NewPendingHit(&p.Mobile, &mother.Mobile, nil, 0)
	pending.SetSpell(&p85FakeSpell{id: 1152})
	hr.motherHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &mother.Mobile,
		CombatType: plugins.CombatTypeMagic, Hit: pending, Damage: air,
	})
	if air.Damage() != 10 {
		t.Fatalf("air damage = %d, want 10", air.Damage())
	}

	// Phase cycle after 30 ticks: blue/water.
	h.processTicks(30)
	if mother.ContentID() != 984 {
		t.Fatalf("mother form = %d, want 984 blue", mother.ContentID())
	}
	if !session.hasMessage("The Dagannoth changes to blue...") {
		t.Fatal("phase change message missing")
	}

	// Mother death completes: 2 QP, XP, casket, teleport out.
	hr.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: mother, NpcID: dagannothMotherID})
	if !hr.quest.IsComplete(p) {
		t.Fatal("horror not complete")
	}
	if got := session.GetVarp(questPointsVarp); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	for _, skill := range []int{game.SkillMagic, game.SkillStrength, game.SkillRanged} {
		if got := p.Skills().Experience(skill); got < 4662 {
			t.Fatalf("skill %d XP = %d, want >= 4662", skill, got)
		}
	}
	if !p81Has(p, rustyCasketItemID, 1) {
		t.Fatal("rusty casket reward missing")
	}
	if p.Location() != (game.Location{X: 2514, Y: 3627, Z: 0}) {
		t.Fatalf("post-kill location = %v", p.Location())
	}
	journal := horrorJournal(p, hr.quest, hr.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}

	// God-book exchange consumes the casket once.
	hr.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: jossikNPCID, StepID: "wZLOyL"})
	if p81Has(p, rustyCasketItemID, 1) || !p81Has(p, 3839, 1) {
		t.Fatal("god book exchange failed")
	}
	hr.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: jossikNPCID, StepID: "UDtF8K"})
	if p81Has(p, 3841, 1) {
		t.Fatal("second god book given")
	}
}

// ---- Enter the Abyss ----

func TestEnterTheAbyssFlow(t *testing.T) {
	h := newHarness(t)
	a := &enterTheAbyss{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("enter_the_abyss")}
	if a.quest == nil {
		t.Fatal("enter_the_abyss not registered")
	}
	p, session := newTestPlayer("abyssflow")

	// Wilderness mage falls through before Rune Mysteries.
	if a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2580, Action: "Talk-to"}) {
		t.Fatal("wilderness mage claimed pre-Rune-Mysteries")
	}
	h.rt.questByKey("rune_mysteries").SetStage(p, 6)
	if !a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2580, Action: "Talk-to"}) {
		t.Fatal("wilderness mage not claimed")
	}
	p85Drive(t, p)
	if a.quest.GetStage(p) != 1 {
		t.Fatalf("stage = %d, want 1 meet", a.quest.GetStage(p))
	}

	// Varrock intro -> explanation -> share -> offer -> deal.
	if !a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2582, Action: "Talk-to"}) {
		t.Fatal("varrock mage not claimed")
	}
	p85Drive(t, p, 0, 0, 0, 0, 0)
	if a.quest.GetStage(p) != 2 {
		t.Fatalf("stage = %d, want 2 collecting", a.quest.GetStage(p))
	}
	if !p81Has(p, abyssOrbEmptyItemID, 1) {
		t.Fatal("scrying orb not given")
	}

	// Readings from three distinct wizards.
	land := func(fromX, fromY int) {
		a.handleTeleportLanded(&game.TeleportLandedPayload{
			Player: p,
			From:   game.Location{X: fromX, Y: fromY, Z: 0},
			To:     game.Location{X: 2913, Y: 4832, Z: 0},
		})
	}
	land(3253, 3402) // Aubury
	land(3253, 3402) // duplicate: no second reading
	if a.readingCount(p) != 1 || session.GetVarbit(2315) != 1 {
		t.Fatalf("readings = %d, want 1", a.readingCount(p))
	}
	land(3103, 9571) // Sedridor
	if a.quest.GetStage(p) != 2 {
		t.Fatal("stage moved before three readings")
	}
	land(2683, 3326) // Cromperty
	if a.quest.GetStage(p) != 3 {
		t.Fatalf("stage = %d, want 3 ready", a.quest.GetStage(p))
	}
	if !p81Has(p, abyssOrbFullItemID, 1) || p81Has(p, abyssOrbEmptyItemID, 1) {
		t.Fatal("orb not charged")
	}
	journal := a.journal(p, a.quest, a.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "scrying orb") {
		t.Fatalf("ready journal = %v", journal)
	}

	// Hand in: complete, XP, book + pouch, Abyss gate flips.
	if !a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2582, Action: "Talk-to"}) {
		t.Fatal("hand-in talk not claimed")
	}
	p85Drive(t, p)
	if !a.quest.IsComplete(p) {
		t.Fatal("abyss not complete")
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got < 1000 {
		t.Fatalf("runecraft XP = %d, want >= 1000", got)
	}
	if !p81Has(p, abyssalBookItemID, 1) || !p81Has(p, smallPouchItemID, 1) {
		t.Fatal("book/pouch reward missing")
	}
	request := &game.QuestStateRequest{Player: p, Key: "enter_the_abyss"}
	h.rt.answerIsComplete(request)
	if !request.Answered || !request.Complete {
		t.Fatal("quest:is-complete does not answer enter_the_abyss")
	}

	// The book opens.
	if !a.readAbyssalBook(&plugins.PluginItemActionEvent{Player: p, ItemID: abyssalBookItemID, Option: "Read"}) {
		t.Fatal("book read not claimed")
	}
	if book := h.rt.bookOf(p); book == nil || book.title != "Abyssal Research Notes" {
		t.Fatalf("open book = %+v", book)
	}
}

func TestEnterTheAbyssPendingAndGodItem(t *testing.T) {
	h := newHarness(t)
	a := &enterTheAbyss{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("enter_the_abyss")}
	p, session := newTestPlayer("abyspending")
	p.SetItemDefinitions(p85NamedDefs{names: map[int]string{
		5509: "Small pouch", 5520: "Abyssal book", 9999: "Saradomin cape",
	}})

	// Full bag at hand-in: book fits the orb's slot, pouch pends.
	a.quest.SetStage(p, abyssStageReady)
	p.SetAttribute(abyssReadingsAttr, []any{"aubury", "wizardstower", "cromperty"})
	p85Give(p, abyssOrbFullItemID, 1)
	for i := 0; i < 27; i++ {
		p85Give(p, 1000+i, 1)
	}
	a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2582, Action: "Talk-to"})
	p85Drive(t, p)
	if !a.quest.IsComplete(p) || !p81Has(p, abyssalBookItemID, 1) || p81Has(p, smallPouchItemID, 1) {
		t.Fatal("pending reward shape wrong")
	}
	if !session.hasMessage("Speak to the Mage of Zamorak again when you have some free space.") {
		t.Fatal("pending message missing")
	}
	p81Delete(p, 1000, 1)
	if !a.talkToMage(&plugins.NpcInteractionEvent{Player: p, NpcID: 2582, Action: "Talk-to"}) {
		t.Fatal("pending talk not claimed")
	}
	p85Drive(t, p)
	if !p81Has(p, smallPouchItemID, 1) ||
		!session.hasMessage("The Mage of Zamorak hands you the small pouch.") {
		t.Fatal("pending pouch not handed over")
	}

	// Worn Saradomin item silences the Wilderness mage.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(9999, 1))
	if got := a.wornGodItem(p); got != "saradomin" {
		t.Fatalf("worn god item = %q", got)
	}
}

// ---- Merlin's Crystal ----

func TestMerlinsCrystalFlow(t *testing.T) {
	h := newHarness(t)
	m := &merlinsCrystal{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("merlins_crystal"),
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	if m.quest == nil {
		t.Fatal("merlins_crystal not registered")
	}
	p, session := newTestPlayer("merlinflow")

	// Arthur variant + start hook.
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: 3531}
	if got := m.selectVariant(ctx); got == nil || got.Variant != "starting-off" {
		t.Fatalf("arthur variant = %+v", got)
	}
	m.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3531, Hook: merlinStartHook})
	if m.quest.GetStage(p) != 1 {
		t.Fatalf("stage = %d, want 1", m.quest.GetStage(p))
	}
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 3520, Option: "Do you know how Merlin got trapped?",
	})
	if m.quest.GetStage(p) != 2 {
		t.Fatalf("stage = %d, want 2 gawain", m.quest.GetStage(p))
	}
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 3519, Option: "Any ideas on how to get into Morgan Le Faye's stronghold?",
	})
	if m.quest.GetStage(p) != 3 {
		t.Fatalf("stage = %d, want 3 lancelot", m.quest.GetStage(p))
	}

	// Crate ride into the keep.
	if !m.hideInCatherbyCrate(&plugins.ObjectInteractionEvent{Player: p, ObjectID: catherbyCrateObjectID}) {
		t.Fatal("crate hide not claimed")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: arheinNPCID, StepID: merlinCrateStepID})
	if p.Location() != merlinCrateArrival {
		t.Fatalf("crate arrival = %v", p.Location())
	}

	// Mordred death spawns Morgan; her agreement is stage 4.
	m.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: mordredNPCID})
	if m.tracked[p]["morgan"] == nil {
		t.Fatal("morgan not spawned")
	}
	h.processTicks(1)
	m.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: morganNPCID, Option: "Ok then."})
	if m.quest.GetStage(p) != 4 || m.tracked[p]["morgan"] != nil {
		t.Fatal("morgan agreement stage/removal wrong")
	}

	// Lady of the Lake test: beggar, bread, Excalibur.
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: ladyOfLakeNPCID, Option: "I seek the sword Excalibur.",
	})
	if m.tracked[p]["beggar"] == nil {
		t.Fatal("beggar not spawned")
	}
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: jewellersDoorObjectID, ClickType: 1,
		Object:   game.NewGameObject(jewellersDoorObjectID, merlinJewellersDoor, 0, 0, nil),
		Location: merlinJewellersDoor,
	}
	m.enterJewelleryShop(door)
	if !door.Handled {
		t.Fatal("jewellers door not claimed during test")
	}
	p85Give(p, breadItemID, 1)
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: beggarNPCID, StepID: "emEYqa"})
	if p81Has(p, breadItemID, 1) {
		t.Fatal("bread not consumed")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: ladyOfLakeNPCID, StepID: "4DJqdx"})
	if !p81Has(p, excaliburItemID, 1) || m.tracked[p]["beggar"] != nil {
		t.Fatal("excalibur gift wrong")
	}

	// Beehive: sting, repellent, wax, candle trade, lighting.
	p85Give(p, bucketItemID, 1)
	m.takeFromHive(&plugins.ObjectInteractionEvent{Player: p, ObjectID: beehiveObjectID})
	if !session.hasMessage("Bees fly out of the hive and sting you!") || p81Has(p, bucketOfWaxItemID, 1) {
		t.Fatal("beehive sting leg wrong")
	}
	m.repellentOnHive(&plugins.ItemOnObjectEvent{Player: p, ObjectID: beehiveObjectID})
	m.bucketOnHive(&plugins.ItemOnObjectEvent{Player: p, ObjectID: beehiveObjectID, ItemID: bucketItemID})
	if !p81Has(p, bucketOfWaxItemID, 1) {
		t.Fatal("wax not collected")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: candleMakerNPCID, StepID: merlinCandleActionID})
	if !p81Has(p, blackCandleItemID, 1) || p81Has(p, bucketOfWaxItemID, 1) {
		t.Fatal("candle trade wrong")
	}
	m.lightBlackCandle(&plugins.PluginItemOnItemEvent{Player: p})
	if !p81Has(p, litBlackCandleItemID, 1) {
		t.Fatal("candle not lit")
	}

	// Chaos altar teaches the incantation; ritual summons.
	if !m.checkChaosAltar(&plugins.ObjectInteractionEvent{Player: p, ObjectID: chaosAltarObjectID}) {
		t.Fatal("altar check not claimed")
	}
	p85Give(p, batBonesItemID, 1)
	game.MovePlayerTo(p, merlinRitualTile)
	drop := &plugins.ItemDropEvent{Player: p, ItemID: batBonesItemID}
	m.batBonesOnCircle(drop)
	if !drop.Handled || p81Has(p, batBonesItemID, 1) || m.tracked[p]["thrantax"] == nil {
		t.Fatal("ritual summon wrong")
	}

	// Wrong incantation destroys the candle; correct binds.
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: thrantaxNPCID, Option: "Snarthtrick Candanto Termon",
	})
	if p81Has(p, litBlackCandleItemID, 1) || m.quest.GetStage(p) != 4 {
		t.Fatal("wrong incantation leg wrong")
	}
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: thrantaxNPCID, Option: "Snarthon Candtrick Termanto",
	})
	if m.quest.GetStage(p) != 5 || m.tracked[p]["thrantax"] != nil {
		t.Fatal("binding leg wrong")
	}

	// Smash, shatter, report: complete with 6 QP + XP.
	if !m.smashGiantCrystal(&plugins.ObjectInteractionEvent{Player: p, ObjectID: giantCrystalObjectID}) {
		t.Fatal("crystal smash not claimed")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: merlinNPCID, StepID: merlinShatterActionID})
	if m.quest.GetStage(p) != 6 {
		t.Fatalf("stage = %d, want 6 freed", m.quest.GetStage(p))
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 3531, StepID: merlinCompleteAction})
	if !m.quest.IsComplete(p) {
		t.Fatal("merlin not complete")
	}
	if got := session.GetVarp(questPointsVarp); got != 6 {
		t.Fatalf("quest points = %d, want 6", got)
	}
	if got := p.Skills().Experience(game.SkillFiremaking); got < 1000 {
		t.Fatalf("firemaking XP = %d, want >= 1000", got)
	}
	journal := merlinJournal(p, m.quest, m.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}

	// Upstream quest-equipment.json has no Excalibur row, so
	// the gate does not refuse it (plan discrepancy noted).
	request := &CanEquipRequest{Player: p, ItemID: excaliburItemID, Allow: true}
	h.rt.checkEquipment(request)
	if !request.Allow {
		t.Fatal("excalibur gated despite no upstream row")
	}
}

func TestMerlinsCrystalConditionsAndReclaim(t *testing.T) {
	h := newHarness(t)
	m := &merlinsCrystal{
		rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("merlins_crystal"),
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	p, _ := newTestPlayer("merlincond")
	m.quest.SetStage(p, merlinStageMorgan)

	cond := func(text string) bool {
		answer := m.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: ladyOfLakeNPCID},
			Text:               text,
		})
		return answer != nil && *answer
	}
	if !cond("If the player does not have Excalibur in their bank or inventory:") {
		t.Fatal("no-excalibur condition false")
	}
	if !cond("If the player doesn't have Excalibur:") {
		t.Fatal("plain no-excalibur condition false")
	}
	p85Give(p, hammerItemID, 1)
	if cond("If the player doesn't have Excalibur:") ||
		!cond("If the player doesn't have Excalibur but has a hammer:") {
		t.Fatal("hammer branch conditions wrong")
	}
	if !cond("If the player does not have at least 500 coins:") {
		t.Fatal("coins condition wrong")
	}

	// Reclaim for 500 coins once lost.
	p85Give(p, coinsItemID, 500)
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: ladyOfLakeNPCID, StepID: merlinReclaimActionID})
	if !p81Has(p, excaliburItemID, 1) || p81Has(p, coinsItemID, 1) {
		t.Fatal("excalibur reclaim wrong")
	}
	if !cond("If the player has Excalibur in their bank or inventory:") {
		t.Fatal("has-excalibur condition false")
	}
	if !cond("If the player has Excalibur but doesn't have Thrantax's spell:") {
		t.Fatal("unbound excalibur condition false")
	}
}
