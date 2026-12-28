package quests

// Phase 87 batch 2 tests: The Lost Tribe and Wanted! —
// start gates, progression, completion/rewards/journals,
// and bespoke legs (witness, dig, symbol book, dark
// warning, pickpocket/chest/crate, treaty; squire, orb
// buy/make, Daquarius knight, mage essence, Canifis hunt,
// trail advance/clues, knight summon/death, finale hat).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p87b2Line(p *game.Player, npcID int, speaker, text string) *game.NpcDialogueLineEvent {
	return &game.NpcDialogueLineEvent{
		Player: p, NPCID: npcID, Text: text,
		Step:  definition.DialogueStep{Speaker: speaker, HasSpeaker: true},
		Pages: []game.TranscriptPageRef{{Page: ltPage}},
	}
}

func p87b2Action(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{
		Player: p, NPCID: npcID, StepID: stepID,
		Pages: []game.TranscriptPageRef{{Page: ltPage}},
	}
}

// ---- The Lost Tribe ----

func TestLostTribeFlow(t *testing.T) {
	h := newHarness(t)
	q := h.rt.lostTribe
	if q == nil || q.quest == nil {
		t.Fatal("the lost tribe not registered")
	}
	q.random = func() float64 { return 0.5 } // witness: Bob
	p, session := newTestPlayer("lostTribeFlow")
	clock := &p87Clock{}
	start := func() *game.NpcDialogueHookEvent {
		event := &game.NpcDialogueHookEvent{Player: p, NPCID: ltSigmundID, Hook: ltStartHook}
		q.handleStartHook(event)
		return event
	}
	// Skill gate first.
	if event := start(); !event.End {
		t.Fatal("start without skills not ended")
	}
	for _, want := range []string{
		"You need a Mining level of at least 17 to start this quest.",
		"You need a Agility level of at least 13 to start this quest.",
		"You need a Thieving level of at least 13 to start this quest.",
	} {
		if !session.hasMessage(want) {
			t.Fatalf("missing %q in %v", want, session.messages)
		}
	}
	p.Skills().SetMaxLevel(game.SkillMining, 17)
	p.Skills().SetCurrentLevel(game.SkillMining, 17, true)
	p.Skills().SetMaxLevel(game.SkillAgility, 13)
	p.Skills().SetMaxLevel(game.SkillThieving, 13)
	p.Skills().SetCurrentLevel(game.SkillThieving, 13, true)
	// Quest gate.
	if event := start(); !event.End {
		t.Fatal("start without prereqs not ended")
	}
	if !session.hasMessage("You must complete Goblin Diplomacy to start this quest.") ||
		!session.hasMessage("You must complete Rune Mysteries to start this quest.") {
		t.Fatalf("prereq messages missing: %v", session.messages)
	}
	p86Complete(t, h, p, "goblin_diplomacy")
	p86Complete(t, h, p, "rune_mysteries")
	start()
	p86Stage(t, q.quest, p, ltStageAskPeople, "started")
	if witness := q.witnessOf(p); witness == nil || witness.name != "Bob" {
		t.Fatalf("witness = %+v, want Bob", witness)
	}
	// Witness rumour -> stage 2; Duke permission -> 3.
	event := p87b2Line(p, 10619, "NPC", "A goblin! If you can convince the Duke, look.")
	q.handleDialogueLine(event)
	if event.SpeakerName == nil || *event.SpeakerName != "Bob" {
		t.Fatalf("witness speaker not filled: %+v", event.SpeakerName)
	}
	event.Before()
	p86Stage(t, q.quest, p, ltStageTellDuke, "witness told")
	event = p87b2Line(p, ltDukeHoracioID, "Duke Horacio",
		"Hmm, very well. I give you permission to investigate.")
	q.handleDialogueLine(event)
	event.Before()
	p86Stage(t, q.quest, p, ltStageDig, "permission")
	// Dig the rubble.
	p81Give(p, 1265, 1) // bronze pickaxe
	dig := p87ItemOnObject(p, 1265, ltRubbleID,
		game.Location{X: ltCellarOuterX, Y: ltCellarWallY, Z: 0})
	q.digRubble(dig)
	if !dig.Handled {
		t.Fatal("dig not handled")
	}
	clock.ticks(h, ltDigTicks)
	p86Stage(t, q.quest, p, ltStageFindBrooch, "dug")
	// Brooch spawns on the ground in the tunnel; picking
	// it up advances to showing the Duke.
	p81Give(p, ltBroochItemID, 1)
	q.handleGroundItemPickup(&plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: ltBroochItemID,
	})
	p86Stage(t, q.quest, p, ltStageShowBrooch, "brooch picked")
	// Duke -> Reldo -> book.
	event = p87b2Line(p, ltDukeHoracioID, "Duke Horacio",
		"Take it to the librarian in Varrock.")
	q.handleDialogueLine(event)
	event.Before()
	p86Stage(t, q.quest, p, ltStageFindReldo, "to reldo")
	event = p87b2Line(p, ltReldoID, "Reldo",
		"There is a book about ancient goblin tribes here.")
	q.handleDialogueLine(event)
	event.Before()
	p86Stage(t, q.quest, p, ltStageFindBook, "to book")
	// Take the book, read to the last spread -> generals.
	q.handleDialogueAction(p87b2Action(p, ltReldoID, ltTakeBookActionID))
	if !p81Has(p, ltGoblinSymbolBookID, 1) || !q.hasBit(p, ltBitBookmark) {
		t.Fatal("symbol book not taken")
	}
	if !q.readSymbolBook(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ltGoblinSymbolBookID,
	}) {
		t.Fatal("symbol book read not handled")
	}
	for i := 0; i < len(ltSymbolBookSpreads); i++ {
		q.turnSymbolBookPage(&plugins.InterfaceActionClickEvent{
			Player: p, ButtonID: (ltSymbolBookGroup << 16) | ltSymbolBookRight,
		})
	}
	p86Stage(t, q.quest, p, ltStageFindGenerals, "book finished")
	// Generals teach emotes.
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 669, StepID: ltEmotesTaughtMsgID, Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: ltPage}},
	})
	if !p81Flag(p, ltEmotesTaughtAttr) {
		t.Fatal("emotes not taught")
	}
	if got := q.nativeProgress(ltStageFindGenerals, p); got != 7 {
		t.Fatalf("native progress stage8 taught = %d, want 7", got)
	}
	// Mistag contact -> stage 9.
	event = p87b2Line(p, 5328, "Mistag",
		"We blocked up our tunnel behind us, but it collapsed.")
	q.handleDialogueLine(event)
	event.Before()
	p86Stage(t, q.quest, p, ltStageMistag, "mistag met")
	if q.contact(p) != 1 {
		t.Fatalf("contact = %d, want 1", q.contact(p))
	}
	// Duke silverware line -> contact 2.
	event = p87b2Line(p, ltDukeHoracioID, "Duke Horacio",
		"Unless it is returned, I cannot sign.")
	q.handleDialogueLine(event)
	event.Before()
	if q.contact(p) != 2 {
		t.Fatalf("contact = %d, want 2", q.contact(p))
	}
	// Pickpocket Sigmund -> key.
	if !q.pickpocketSigmund(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ltSigmundID,
	}) {
		t.Fatal("pickpocket not handled")
	}
	q.handleDialogueAction(p87b2Action(p, ltSigmundID, ltPickpocketActionID))
	if !p81Has(p, ltKeyItemID, 1) {
		t.Fatal("key not stolen")
	}
	// Chest -> HAM robes.
	chest := p87Object(p, ltSigmundChestID,
		game.Location{X: 3209, Y: 3217, Z: 1}, "Search")
	q.handleObjectInteraction(chest)
	if !chest.Handled {
		t.Fatal("chest not handled")
	}
	q.handleDialogueAction(p87b2Action(p, ltSigmundID, ltRobesFoundActionID))
	if q.ham(p) != 1 || p81Has(p, ltKeyItemID, 1) ||
		!p81Has(p, 4298, 1) || !p81Has(p, 4300, 1) || !p81Has(p, 4302, 1) {
		t.Fatalf("robes: ham=%d key=%v", q.ham(p), p81Has(p, ltKeyItemID, 1))
	}
	// Crate -> silverware.
	crate := p87Object(p, ltHamCrateID,
		game.Location{X: 3152, Y: 9645, Z: 0}, "Search")
	q.handleObjectInteraction(crate)
	if !crate.Handled {
		t.Fatal("crate not handled")
	}
	q.handleDialogueAction(p87b2Action(p, ltSigmundID, ltSilverwareActionID))
	if q.ham(p) != 2 || !p81Has(p, ltSilverwareItemID, 1) {
		t.Fatal("silverware not taken")
	}
	// Treaty signed -> stage 10.
	q.handleDialogueAction(p87b2Action(p, ltDukeHoracioID, ltTreatySignedID))
	p86Stage(t, q.quest, p, ltStageTreaty, "treaty signed")
	if !p81Has(p, ltPeaceTreatyItemID, 1) || p81Has(p, ltSilverwareItemID, 1) {
		t.Fatal("treaty exchange wrong")
	}
	// Kazgar escort -> 11, deliver -> complete + rewards.
	q.handleDialogueAction(p87b2Action(p, 5328, ltKazgarEscortID))
	p86Stage(t, q.quest, p, ltStageEscorted, "escorted")
	qpBefore := p81Attr(p, wnQuestPointsAttr)
	miningBefore := p.Skills().Experience(game.SkillMining)
	q.completeTreaty(p)
	p86Stage(t, q.quest, p, ltStageComplete, "complete")
	if p81Has(p, ltPeaceTreatyItemID, 1) {
		t.Fatal("treaty not consumed")
	}
	if !p81Has(p, ltRingOfLifeItemID, 1) {
		t.Fatal("ring of life reward missing")
	}
	if got := p81Attr(p, wnQuestPointsAttr); got != qpBefore+1 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+1)
	}
	if got := p.Skills().Experience(game.SkillMining); got < miningBefore+ltRewardMiningXP {
		t.Fatalf("mining xp = %v, want +%d", got, ltRewardMiningXP)
	}
	if got := q.nativeProgress(ltStageComplete, p); got != 11 {
		t.Fatalf("native complete = %d, want 11", got)
	}
	journal := q.journal(p, q.quest, ltStageComplete, nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal: %v", journal)
	}
	// Brooch -> mining helmet exchange post-complete.
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 5328, ItemID: ltBroochItemID,
	})
	if p81Has(p, ltBroochItemID, 1) || !p81Has(p, ltMiningHelmetItemID, 1) ||
		!q.hasBit(p, ltBitReturnedBrooch) {
		t.Fatal("brooch helmet exchange failed")
	}
}

func TestLostTribeCellarAndJournal(t *testing.T) {
	h := newHarness(t)
	q := h.rt.lostTribe
	p, session := newTestPlayer("lostTribeCellar")
	clock := &p87Clock{}
	// Journal stage 0 names requirements.
	journal := q.journal(p, q.quest, 0, nil)
	joined := strings.Join(journal, "\n")
	for _, want := range []string{"Sigmund", "Goblin Diplomacy", "17 Mining"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("stage0 journal lacks %q: %v", want, journal)
		}
	}
	// Dark warning without a light source.
	hole := p87Object(p, ltHoleID,
		game.Location{X: ltCellarOuterX, Y: ltCellarWallY, Z: 0}, "Squeeze-through")
	q.handleObjectInteraction(hole)
	if !hole.Handled {
		t.Fatal("hole not handled")
	}
	if _, pending := q.pendingWarning[p]; !pending {
		t.Fatal("dark warning not pending")
	}
	if session.varbitStat[ltDarkWarningVarbit] != 1 {
		t.Fatalf("dark warning varbit = %d", session.varbitStat[ltDarkWarningVarbit])
	}
	// Yes -> cross to the inner side.
	q.warningClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (ltDarkWarningGroup << 16) | ltDarkWarningYes,
	})
	clock.ticks(h, 3)
	if loc := p.Location(); loc.X != ltCellarInnerX || loc.Y != ltCellarWallY {
		t.Fatalf("crossed to %v", loc)
	}
	// With a lit candle, no warning.
	p81Give(p, 33, 1)
	p81Move(p, game.Location{X: ltCellarOuterX, Y: ltCellarWallY, Z: 0})
	q.handleObjectInteraction(p87Object(p, ltHoleID,
		game.Location{X: ltCellarOuterX, Y: ltCellarWallY, Z: 0}, "Squeeze-through"))
	if _, pending := q.pendingWarning[p]; pending {
		t.Fatal("warning shown despite light source")
	}
	clock.ticks(h, 3)
	if loc := p.Location(); loc.X != ltCellarInnerX {
		t.Fatalf("lit cross to %v", loc)
	}
	// Native progress mapping spot checks.
	q.quest.SetStage(p, ltStageDig)
	if got := q.nativeProgress(ltStageDig, p); got != 3 {
		t.Fatalf("native dig = %d", got)
	}
	q.quest.SetStage(p, ltStageMistag)
	q.setContact(p, 1)
	if got := q.nativeProgress(ltStageMistag, p); got != 8 {
		t.Fatalf("native mistag contact1 = %d", got)
	}
	q.setContact(p, 2)
	if got := q.nativeProgress(ltStageMistag, p); got != 9 {
		t.Fatalf("native mistag contact2 = %d", got)
	}
}

// ---- Wanted! ----

func p87b2WantedReady(t *testing.T, h *harness, p *game.Player) {
	t.Helper()
	p.SetAttribute(wnQuestPointsAttr, wnRequiredQP)
	p86Complete(t, h, p, "the_lost_tribe")
	p86Complete(t, h, p, "recruitment_drive")
	p86Complete(t, h, p, "priest_in_peril")
}

func TestWantedFlow(t *testing.T) {
	h := newHarness(t)
	q := h.rt.wanted
	if q == nil || q.quest == nil {
		t.Fatal("wanted not registered")
	}
	q.random = func() float64 { return 0 } // first random mission: Musa Point (5)
	p, session := newTestPlayer("wantedFlow")
	clock := &p87Clock{}
	hook := func() {
		q.handleStartHook(&game.NpcDialogueHookEvent{
			Player: p, NPCID: wnTiffyID, Hook: wnStartHook,
		})
	}
	hook()
	p86Stage(t, q.quest, p, 0, "no requirements")
	p.SetAttribute(wnQuestPointsAttr, wnRequiredQP)
	hook()
	p86Stage(t, q.quest, p, 0, "qp only")
	p87b2WantedReady(t, h, p)
	hook()
	p86Stage(t, q.quest, p, wnStageStarted, "started")
	if got := q.wireStage(wnStageStarted, p); got != 1 {
		t.Fatalf("wire at start = %d, want override 1", got)
	}
	// Squire accepted.
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnAmikID, Option: "Yes please!",
	})
	p86Stage(t, q.quest, p, wnStageDeclined, "squire answered")
	if !q.squireJoke(p) || q.wireStage(wnStageDeclined, p) != 3 {
		t.Fatal("squire joke/wire wrong")
	}
	// Tiffy crisis (side effect stage -> 3, joke cleared).
	if variant := q.tiffyVariant(p); variant != wnVTiffySquireFix {
		t.Fatalf("tiffy variant = %q", variant)
	}
	p86Stage(t, q.quest, p, wnStageCrisis, "crisis")
	if q.squireJoke(p) {
		t.Fatal("squire joke not cleared")
	}
	// Deputised.
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnAmikID, Option: "Sure, I'll help you.",
	})
	p86Stage(t, q.quest, p, wnStageMission, "deputised")
	// Orb: buy path.
	p81Give(p, wnCoinsItemID, wnOrbPriceCoins)
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnTiffyID, Option: "Buy one.",
	})
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnTiffyID, Option: "Yes.",
	})
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnTiffyID, Option: "Yes, please.",
	})
	p86Stage(t, q.quest, p, wnStageCommOrb, "orb bought")
	if !p81Has(p, wnCommOrbItemID, 1) || p81Has(p, wnCoinsItemID, 1) {
		t.Fatal("orb purchase exchange wrong")
	}
	// Contact Savant.
	q.handleContact(p)
	p86Stage(t, q.quest, p, wnStageContacted, "savant contacted")
	// Daquarius refuses, kill a black knight, learn fur clue.
	if variant := q.daquariusVariant(p); variant != wnVDaquarius {
		t.Fatalf("daquarius variant = %q", variant)
	}
	p86Stage(t, q.quest, p, wnStageDaquarius, "daquarius refuses")
	knight := game.NewNPC(516, p.Location())
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: knight, NpcID: 516,
	})
	if !q.blackKnightDead(p) {
		t.Fatal("black knight kill not recorded")
	}
	if variant := q.daquariusVariant(p); variant != wnVDaquariusAfter {
		t.Fatalf("daquarius after variant = %q", variant)
	}
	p86Stage(t, q.quest, p, wnStageFur, "fur clue")
	// Mage: choice -> deal, essence price, Savant line -> east.
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnVarrockMageID, Option: "Solus Dellagar.",
		Pages: []game.TranscriptPageRef{{Page: wnPage}},
	})
	p86Stage(t, q.quest, p, wnStageMageDeal, "mage deal")
	p81Give(p, wnPureEssenceID, wnEssencePrice)
	q.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: wnVarrockMageID,
		Text: "I have your essences right here, take them.",
	})
	if !q.magePaid(p) || p81Has(p, wnPureEssenceID, 1) {
		t.Fatal("essence price not taken")
	}
	q.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: wnVarrockMageID,
		Text: "Wow, that's some good thinking there.",
	})
	p86Stage(t, q.quest, p, wnStageEast, "solus east")
	// Scan in Canifis begins the hunt.
	p81Move(p, game.Location{X: 3489, Y: 3482, Z: 0})
	q.handleScan(p)
	p86Stage(t, q.quest, p, wnStageHunt, "hunt begun")
	if q.position(p) != 1 || q.destination(p) != 1 {
		t.Fatalf("hunt state pos=%d dest=%d", q.position(p), q.destination(p))
	}
	clock.ticks(h, 2) // Savant call
	// Scan finds Solus at Canifis: advance at tick 29 to
	// Musa Point (random 0), clue banana.
	q.handleScan(p)
	if !q.scenes.active(p) {
		t.Fatal("canifis scene not active")
	}
	clock.ticks(h, 30)
	if q.position(p) != 2 || q.destination(p) != 5 {
		t.Fatalf("after canifis pos=%d dest=%d", q.position(p), q.destination(p))
	}
	if !p81Has(p, 1963, 1) {
		t.Fatal("banana clue missing")
	}
	if !q.missionComplete(p, 1) {
		t.Fatal("canifis mission not complete")
	}
	clock.ticks(h, 100) // scene ends at 115
	if q.scenes.active(p) {
		t.Fatal("canifis scene still active")
	}
	// Failed scan elsewhere.
	q.handleScan(p)
	clock.ticks(h, 3)
	// Musa Point scan -> Champions' Guild, blue cape clue.
	p81Move(p, game.Location{X: 2916, Y: 3160, Z: 0})
	q.handleScan(p)
	clock.ticks(h, 122)
	if q.position(p) != 3 || q.destination(p) != 2 {
		t.Fatalf("after musa pos=%d dest=%d", q.position(p), q.destination(p))
	}
	if !p81Has(p, 1021, 1) {
		t.Fatal("blue cape clue missing")
	}
	// Journal hunt lines.
	journal := strings.Join(q.journal(p, q.quest, wnStageHunt, nil), "\n")
	if !strings.Contains(journal, "Champions' Guild") ||
		!strings.Contains(journal, "<str>- Scan for Solus at Canifis</str>") {
		t.Fatalf("hunt journal: %s", journal)
	}
	_ = session
}

func TestWantedOrbMakeAndTrailEnd(t *testing.T) {
	h := newHarness(t)
	q := h.rt.wanted
	q.random = func() float64 { return 0 }
	p, _ := newTestPlayer("wantedMake")
	clock := &p87Clock{}
	p87b2WantedReady(t, h, p)
	q.quest.SetStage(p, wnStageMission)
	// Make path consumes components.
	p81Give(p, wnLawRuneItemID, 1)
	p81Give(p, wnEnchantedGemID, 1)
	p81Give(p, wnMoltenGlassID, 1)
	if got := q.commOrbComponents(p); got != 3 {
		t.Fatalf("components = %d", got)
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnTiffyID, Option: "Have one made.",
	})
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: wnTiffyID, Option: "Yes.",
	})
	p86Stage(t, q.quest, p, wnStageCommOrb, "orb made")
	if !p81Has(p, wnCommOrbItemID, 1) || q.commOrbComponents(p) != 0 {
		t.Fatal("make exchange wrong")
	}
	// Replacement orb is free at later stages.
	p81Delete(p, wnCommOrbItemID, 1)
	q.quest.SetStage(p, wnStageFur)
	q.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: wnTiffyID, Text: "Here, take another one.",
	})
	if !p81Has(p, wnCommOrbItemID, 1) {
		t.Fatal("replacement orb missing")
	}
	// Position 6: scan summons knight; its death advances
	// to the essence mine with noted pure essence clue.
	q.quest.SetStage(p, wnStageHunt)
	q.setPosition(p, 6)
	q.setDestination(p, 5) // Musa Point
	q.setCompletedMask(p, 0)
	p81Move(p, game.Location{X: 2916, Y: 3160, Z: 0})
	q.handleScan(p)
	clock.ticks(h, 30) // scene off 25 + summon
	knight := q.knight[p]
	if knight == nil {
		t.Fatal("summoned knight missing")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: knight, NpcID: wnSummonedKnightID})
	if q.position(p) != 7 || q.destination(p) != 4 {
		t.Fatalf("after knight pos=%d dest=%d", q.position(p), q.destination(p))
	}
	if got := p.Inventory().GetAmount(wnNotedPureID); got != 20 {
		t.Fatalf("noted pure clue = %d", got)
	}
	clock.ticks(h, 45)
	// Finale: open directly (essence claim leg below),
	// Solus death -> hat + stage 12, Amik hand-in.
	exit := game.Location{X: 3253, Y: 3401, Z: 0}
	q.scenes.openFinale(p, exit)
	if !q.scenes.active(p) {
		t.Fatal("finale not active")
	}
	clock.ticks(h, 120)
	solus := q.solus[p]
	if solus == nil {
		t.Fatal("finale solus not registered for fight")
	}
	qpBefore := p81Attr(p, wnQuestPointsAttr)
	slayerBefore := p.Skills().Experience(game.SkillSlayer)
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: solus, NpcID: wnSolusAttackableID})
	clock.ticks(h, 20)
	p86Stage(t, q.quest, p, wnStageDefeated, "solus defeated")
	if !p81Has(p, wnSolusHatItemID, 1) {
		t.Fatal("solus hat missing")
	}
	if loc := p.Location(); loc != exit {
		t.Fatalf("finale exit = %v, want %v", loc, exit)
	}
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: wnAmikID, StepID: wnAmikCompleteID,
	})
	p86Stage(t, q.quest, p, wnStageComplete, "complete")
	if p81Has(p, wnSolusHatItemID, 1) {
		t.Fatal("hat not handed in")
	}
	if got := p81Attr(p, wnQuestPointsAttr); got != qpBefore+1 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+1)
	}
	if got := p.Skills().Experience(game.SkillSlayer); got < slayerBefore+wnRewardSlayerXP {
		t.Fatalf("slayer xp = %v", got)
	}
	if got := q.wireStage(wnStageComplete, p); got != 11 {
		t.Fatalf("wire complete = %d", got)
	}
	journal := q.journal(p, q.quest, wnStageComplete, nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal: %v", journal)
	}
	// Contact after completion.
	q.handleContact(p)
}

func TestWantedEssenceClaimAndEquipmentGate(t *testing.T) {
	h := newHarness(t)
	q := h.rt.wanted
	p, session := newTestPlayer("wantedClaim")
	p87b2WantedReady(t, h, p)
	q.quest.SetStage(p, wnStageHunt)
	q.setPosition(p, 7)
	q.setDestination(p, 4)
	type claim struct {
		Player *game.Player
		From   [3]int
		Steps  map[int]func()
		Land   func()
	}
	c := &claim{Player: p, From: [3]int{3253, 3401, 0}}
	q.handleEssenceTeleport(c)
	if c.Land == nil || c.Steps[1] == nil {
		t.Fatal("essence teleport not claimed")
	}
	c.Steps[1]()
	c.Land()
	if !q.scenes.active(p) {
		t.Fatal("finale not opened by claim land")
	}
	q.scenes.abort(p) // finale abort is a no-op upstream
	// Equipment gate: white knight item refused pre-quest.
	if _, ok := equipmentRequirements[6609]; !ok {
		t.Fatal("white knight equipment row missing")
	}
	if equipmentRequirements[6609].questKey != "wanted" {
		t.Fatalf("equipment row = %+v", equipmentRequirements[6609])
	}
	_ = session
}
