package quests

// Phase 164 worker B tests: Ratcatchers, King's Ransom
// and Mourning's End Part I, registered directly on a
// fresh runtime (quests.go wiring is the coordinator's).
// Prerequisite quests are stubs with completion value
// 100.

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p164bVariant(h *questTestHarness) string {
	if len(h.starts) == 0 {
		return ""
	}
	return h.starts[len(h.starts)-1].Variant
}

func p164bGive(p *game.Player, itemID, amount int) {
	p.Inventory().Adds(itemID, amount)
}

func TestRatcatchersFullRun(t *testing.T) {
	var r *ratcatchersQuest
	h := newQuestTestHarness(t,
		[]string{"gertrudes_cat", "ictlharins_little_helper",
			"giant_dwarf", "a_tail_of_two_cats"},
		func(rt *runtime, api *plugins.Api) {
			r = registerRatcatchers(rt, api)
		})
	h.rt.npcName = func(id int, p *game.Player) string {
		if id == 9999 || ratcManorUpperRatFlags[id] != 0 {
			return "Rat"
		}
		return ""
	}
	p, _ := newTestPlayer("ratctest")

	// Gertrude refuses until the prerequisites are done.
	if r.talkToGertrude(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ratcGertrudeNPC}) {
		t.Fatal("Gertrude offered Ratcatchers without prerequisites")
	}
	h.completeDummy(t, p, "gertrudes_cat")
	h.completeDummy(t, p, "ictlharins_little_helper")
	h.rt.questByKey("giant_dwarf").SetStage(p, 1)
	if !r.talkToGertrude(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ratcGertrudeNPC}) {
		t.Fatal("Gertrude did not offer Ratcatchers")
	}
	if got := p164bVariant(h); got != "talking-to-gertrude" {
		t.Fatalf("start variant = %q", got)
	}
	r.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: ratcGertrudeNPC, Hook: ratcStartHook})
	if r.stage(p) != ratcStageStarted {
		t.Fatalf("stage after hook = %d", r.stage(p))
	}

	// Sisters: sniff, then 8 sewer rats.
	if got := questTestVariant(r.selectVariant(
		&plugins.NpcDialogueContext{Player: p, NpcID: ratcGrimesquitNPC})); got != "grimesquit-phingspet-after-speaking-with-gertrude" {
		t.Fatalf("sisters variant = %q", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "y8ZblR"})
	if r.stage(p) != ratcStageSistersTask {
		t.Fatalf("stage after sniff = %d", r.stage(p))
	}
	p164bGive(p, 1561, 1) // pet cat
	for i := 0; i < ratcRatsToCatch; i++ {
		r.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NpcID: 9999,
			Location: game.Location{X: 3200, Y: 9850, Z: 0},
		})
	}
	if r.ratsCaught(p) != ratcRatsToCatch {
		t.Fatalf("rats caught = %d", r.ratsCaught(p))
	}
	if got := r.stageVarbitValue(ratcStageSistersTask, p); got != 15 {
		t.Fatalf("sisters varbit at 8 rats = %d, want 15", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "VYB0Uo"})
	if r.stage(p) != ratcStageRatsCaught || !p81Has(p, ratcRatPoleItem, 1) {
		t.Fatalf("rat pole stage/item = %d/%v",
			r.stage(p), p81Has(p, ratcRatPoleItem, 1))
	}

	// Jimmy: directions, mansion, six rats.
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "9yRU1Y"})
	if r.stage(p) != ratcStageJimmyTask || !p81Has(p, ratcDirectionsItem, 1) {
		t.Fatal("directions not given")
	}
	if !r.readDirections(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ratcDirectionsItem}) {
		t.Fatal("directions read not claimed")
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "3XEhOl"})
	if r.stage(p) != ratcStageAtManor || p.Location() != ratcMansionArrival {
		t.Fatalf("manor arrival = stage %d at %v", r.stage(p), p.Location())
	}
	for _, npcID := range []int{
		ratcMansionRatNWNPC, ratcMansionRatSE2NPC, ratcMansionRatSE1NPC,
		9999, 9999, 9999,
	} {
		r.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NpcID: npcID,
			Location: game.Location{X: 2850, Y: 5095, Z: 1},
		})
	}
	if r.stage(p) != ratcStageManorCleared {
		t.Fatalf("stage after mansion rats = %d", r.stage(p))
	}
	if flags := p81Attr(p, ratcManorUpperAttr); flags != 0x7 {
		t.Fatalf("upper rat flags = %d, want 7", flags)
	}
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJimmyNPC,
		Text: "Go and see Hooknosed Jack, tell him to look out for you.",
	})
	if r.stage(p) != ratcStageJimmyTold {
		t.Fatalf("stage after Jimmy = %d", r.stage(p))
	}

	// Jack: poison the four holes, cure Pox, King Rat.
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJackNPC, Text: "Get to it, no slacking!"})
	if r.stage(p) != ratcStageJackTask {
		t.Fatalf("stage after Jack task = %d", r.stage(p))
	}
	p164bGive(p, ratcVialItem, 1)
	p164bGive(p, ratcKwuarmItem, 1)
	p164bGive(p, ratcRedSpidersEggsItem, 1)
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "YtwZ2O"})
	if !p81Has(p, ratcRatPoisonItem, 1) {
		t.Fatal("Jack did not mix rat poison")
	}
	for hole := range ratcWarehouseHoleBits {
		p164bGive(p, ratcCheeseItem, 1)
		r.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: ratcRatPoisonItem,
			UsedWithItemID: ratcCheeseItem,
		})
		if !p81Has(p, ratcPoisonedCheeseItem, 1) {
			t.Fatal("cheese not poisoned")
		}
		r.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: ratcPoisonedCheeseItem, ObjectID: hole,
		})
	}
	if r.stage(p) != ratcStageHoles {
		t.Fatalf("stage after holes = %d", r.stage(p))
	}
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJackNPC, Text: "Go quickly."})
	if r.stage(p) != ratcStagePox {
		t.Fatalf("stage after Pox news = %d", r.stage(p))
	}
	p164bGive(p, ratcBucketOfMilkItem, 1)
	p164bGive(p, ratcUnicornDustItem, 1)
	p164bGive(p, ratcMarrentillItem, 1)
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "MJKZu1"})
	if r.stage(p) != ratcStageAntipoison ||
		!p81Has(p, ratcCatAntipoisonItem, 1) {
		t.Fatal("cat antipoison not mixed")
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "RCYv7q"})
	if r.stage(p) != ratcStageJackTold {
		t.Fatalf("stage after antipoison hand-in = %d", r.stage(p))
	}
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 1561, ObjectID: ratcKingRatHoleObj})
	if got := p164bVariant(h); got !=
		"hooknosed-jack-fighting-the-king-rat-using-the-cat-on-the-hole-in-wall" {
		t.Fatalf("king rat variant = %q", got)
	}
	r.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: ratcKingRatNPC,
		Option: "Be careful in there, cat!"})
	if r.stage(p) != ratcStageKingRat {
		t.Fatalf("stage after King Rat = %d", r.stage(p))
	}
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJackNPC,
		Text: "Now seek out Smokin' Joe in Keldagrim."})
	if r.stage(p) != ratcStageJackTold2 {
		t.Fatalf("stage after Jack report = %d", r.stage(p))
	}

	// Smokin' Joe: smoke out the rats.
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJoeNPC, Text: "Great. I'll get to it."})
	if r.stage(p) != ratcStageJoeTask {
		t.Fatalf("stage after Joe task = %d", r.stage(p))
	}
	p164bGive(p, 6055, 1) // weeds
	p164bGive(p, 1931, 1) // pot
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 6055, UsedWithItemID: 1931})
	if !p81Has(p, ratcPotOfWeedsItem, 1) {
		t.Fatal("pot of weeds not made")
	}
	p164bGive(p, ratcTinderboxItem, 1)
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: ratcTinderboxItem,
		UsedWithItemID: ratcPotOfWeedsItem})
	if !p81Has(p, ratcSmoulderingPotItem, 1) {
		t.Fatal("pot not lit")
	}
	for i := 0; i < 2; i++ {
		r.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: ratcSmoulderingPotItem,
			ObjectID: ratcKeldagrimHole})
	}
	if r.stage(p) != ratcStageSmoked {
		t.Fatalf("stage after smoking = %d", r.stage(p))
	}
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcJoeNPC, Text: "Well, you've earned it."})
	if r.stage(p) != ratcStageJoeTold {
		t.Fatalf("stage after Joe report = %d", r.stage(p))
	}

	// Port Sarim: Felkrash, The Face, Ali, the charm.
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcFelkrashNPC, Text: "It was worth a shot."})
	if r.stage(p) != ratcStageFelkrashTask {
		t.Fatalf("stage after Felkrash = %d", r.stage(p))
	}
	r.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: ratcFaceNPC,
		Option: "I just don't think Felkrash was that impressive."})
	if r.stage(p) != ratcStageStory {
		t.Fatalf("stage after story = %d", r.stage(p))
	}
	p164bGive(p, ratcCoinsItem, 100)
	r.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: ratcAliNPC, Text: "Here, take these."})
	if r.stage(p) != ratcStageCharm ||
		!p81Has(p, ratcSnakeCharmItem, 1) ||
		!p81Has(p, ratcMusicScrollItem, 1) {
		t.Fatal("snake charmer tools not granted")
	}
	p.SetLocation(game.Location{X: 3025, Y: 3215, Z: 0})
	if !r.playSnakeCharm(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ratcSnakeCharmItem}) {
		t.Fatal("snake charm play not claimed")
	}
	if r.stage(p) != ratcStageCharmed {
		t.Fatalf("stage after charming = %d", r.stage(p))
	}
	p164bGive(p, 1567, 1) // overgrown cat
	xpBefore := p.Skills().Experience(game.SkillThieving)
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "3-zmem"})
	if !r.quest.IsComplete(p) {
		t.Fatal("quest not complete after wily-cat line")
	}
	if got := p.Skills().Experience(game.SkillThieving) - xpBefore; got != 4500 {
		t.Fatalf("thieving XP = %d, want 4500", got)
	}

	// Cat naming: open, arrow, enter, saved name.
	r.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ratcFelkrashNPC, StepID: "8JxRbr"})
	if r.naming[p] == nil {
		t.Fatal("naming interface did not open")
	}
	if !r.namingPress(&plugins.InterfaceActionClickEvent{
		Player: p, Action: 1,
		ButtonID: (ratcNamingGroup << 16) | 18}) {
		t.Fatal("naming arrow not claimed")
	}
	if !r.namingPress(&plugins.InterfaceActionClickEvent{
		Player: p, Action: 1,
		ButtonID: (ratcNamingGroup << 16) | ratcNamingEnter}) {
		t.Fatal("naming enter not claimed")
	}
	if name, _ := p.GetAttribute(ratcCatNameAttr).(string); name != "BAAAAA" {
		t.Fatalf("cat name = %q, want BAAAAA", name)
	}
}

func TestRatcatchersGates(t *testing.T) {
	var r *ratcatchersQuest
	h := newQuestTestHarness(t, nil,
		func(rt *runtime, api *plugins.Api) {
			r = registerRatcatchers(rt, api)
		})
	_ = h
	p, _ := newTestPlayer("ratcgate")

	// Rat Pits manholes refuse before their stages.
	type fakeObject struct{ loc game.Location }
	_ = fakeObject{}
	claim := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: ratcManholeObj,
		Object: ratcFakeObject{loc: game.Location{X: 3018, Y: 3232, Z: 0}},
	}
	r.guardRatPitManholes(claim)
	if !claim.Handled {
		t.Fatal("Port Sarim manhole not refused pre-quest")
	}
	p.SetAttribute(stageAttribute("ratcatchers"), ratcStageJoeTold)
	claim = &ladders.ClimbClaimEvent{
		Player: p, ObjectID: ratcManholeObj,
		Object: ratcFakeObject{loc: game.Location{X: 3018, Y: 3232, Z: 0}},
	}
	r.guardRatPitManholes(claim)
	if claim.Handled {
		t.Fatal("Port Sarim manhole refused after stage 17")
	}

	// Conditions answer only for quest speakers.
	answer := r.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: 9999},
		StepID: "69pSR8",
	})
	if answer != nil {
		t.Fatal("condition answered for a non-quest speaker")
	}
	answer = r.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: ratcGrimesquitNPC},
		StepID: "pLdpkw",
	})
	if answer == nil || !*answer {
		t.Fatal("zero-rats condition not true")
	}
}

type ratcFakeObject struct{ loc game.Location }

func (o ratcFakeObject) ID() int                 { return ratcManholeObj }
func (o ratcFakeObject) Location() game.Location { return o.loc }
func (o ratcFakeObject) Type() int               { return 10 }
func (o ratcFakeObject) Face() int               { return 0 }

func TestKingsRansomFullRun(t *testing.T) {
	var k *kingsRansomQuest
	h := newQuestTestHarness(t,
		[]string{"holy_grail", "one_small_favour",
			"murder_mystery", "black_knights_fortress"},
		func(rt *runtime, api *plugins.Api) {
			k = registerKingsRansom(rt, api)
		})
	p, _ := newTestPlayer("krtest")
	questTestSetLevel(p, game.SkillDefence, 65)
	questTestSetLevel(p, game.SkillMagic, 45)
	for _, key := range []string{
		"holy_grail", "one_small_favour",
		"murder_mystery", "black_knights_fortress",
	} {
		h.completeDummy(t, p, key)
	}
	talk := func(npcID int, loc game.Location) bool {
		return k.handleNpcTalk(&plugins.NpcInteractionEvent{
			Player: p, NpcID: npcID, Location: loc})
	}

	if !talk(krGossipNPC, game.Location{}) {
		t.Fatal("Gossip did not talk")
	}
	k.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: krGossipNPC, Hook: krStartHook})
	if k.stage(p) != krStageStarted {
		t.Fatalf("stage after hook = %d", k.stage(p))
	}
	if !talk(krMansionGuardNPC, game.Location{}) ||
		k.stage(p) != krStageInvestigate {
		t.Fatal("guard did not set the investigation")
	}
	// Break in through the window.
	p.SetLocation(game.Location{X: 2749, Y: 3577, Z: 0})
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: krWindowObj, Option: "Break",
		HasOption: true, Location: krWindowTile,
	}
	k.handleObjectInteraction(ev)
	if !ev.Handled || p.Location().X != 2747 {
		t.Fatalf("window break = handled %v at %v", ev.Handled, p.Location())
	}
	// Evidence to the guard.
	p164bGive(p, krAddressFormItem, 1)
	p164bGive(p, krScrapPaperItem, 1)
	p164bGive(p, krBlackHelmItem, 1)
	for _, option := range []string{
		"The Sinclairs have left",
		"This links the Sinclairs to Camelot",
		"Proof of foul play",
	} {
		k.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: krMansionGuardNPC, Option: option})
	}
	if k.stage(p) != krStageEvidence {
		t.Fatalf("stage after evidence = %d", k.stage(p))
	}
	for _, option := range []string{
		"Tell me about the family",
		"Tell me about the mansion",
		"Tell me about Anna Sinclair",
	} {
		k.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: krGossipNPC, Option: option})
	}
	if k.stage(p) != krStageHistory {
		t.Fatalf("stage after history = %d", k.stage(p))
	}
	if !talk(krCourtAnnaNPC, game.Location{}) ||
		k.stage(p) != krStageAnnaMet {
		t.Fatal("Anna meeting failed")
	}
	k.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: krCourtAnnaNPC,
		Option: "Okay, I guess I don't have much of a choice"})
	if k.stage(p) != krStageAttorney || !p81Has(p, krThreadItem, 1) {
		t.Fatal("attorney stage/thread missing")
	}
	// Trial: witness menu, four rebuttals, verdict.
	k.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: krProsecutorNPC, Option: "Butler"})
	if got := p164bVariant(h); got !=
		"trials-and-tribulations-talking-to-hobbes" {
		t.Fatalf("witness variant = %q", got)
	}
	for _, stepID := range []string{"JvkVp2", "Gxn2uM", "tEQvXa", "awFvrM"} {
		k.handleAction(&game.NpcDialogueActionEvent{
			Player: p, StepID: stepID})
	}
	if k.stage(p) != krStageVerdict {
		t.Fatalf("stage after rebuttals = %d", k.stage(p))
	}
	if k.trialAnnas[p] == nil {
		t.Fatal("trial Anna not spawned for the verdict")
	}
	if !talk(967, game.Location{}) || k.stage(p) != krStageStatue {
		t.Fatal("Anna cell talk failed")
	}
	// Statue, capture, jail.
	ev = &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: krStatueObj, Option: "Search",
		HasOption: true,
	}
	k.handleObjectInteraction(ev)
	if !ev.Handled {
		t.Fatal("statue search not claimed")
	}
	k.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "BqLxiV"})
	if k.stage(p) != krStageJail || p.Location() != krJailTile {
		t.Fatalf("jail = stage %d at %v", k.stage(p), p.Location())
	}
	if !talk(krJailMerlinNPC, game.Location{X: 1904, Y: 4275, Z: 0}) ||
		k.stage(p) != krStageMerlin {
		t.Fatal("jail Merlin talk failed")
	}
	ev = &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: krVentObj, Option: "Reach",
		HasOption: true,
	}
	k.handleObjectInteraction(ev)
	if !ev.Handled || k.stage(p) != krStageEscaped {
		t.Fatal("vent reach failed")
	}
	k.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "UWmusj"})
	if !p81Has(p, krLockpickItem, 1) {
		t.Fatal("Sir Kay lockpick hand-out missing")
	}
	p.SetLocation(game.Location{X: 1904, Y: 4274, Z: 0})
	ev = &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: krCellDoorObj, Option: "Open",
		HasOption: true, Location: krCellDoorTile,
	}
	k.handleObjectInteraction(ev)
	if !ev.Handled || k.stage(p) != krStageCellOpen {
		t.Fatalf("cell door = handled %v stage %d", ev.Handled, k.stage(p))
	}
	// Grail riddle: wrong box, then the eighth.
	ev = &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: krGrailTableObj, Option: "Search",
		HasOption: true,
	}
	k.handleObjectInteraction(ev)
	if !k.grailOpen[p] {
		t.Fatal("grail riddle did not open")
	}
	k.grailClick(&plugins.InterfaceActionClickEvent{
		Player:   p,
		ButtonID: (krGrailBoxGroupFallback << 16) | krGrailFirstBoxChild,
	})
	if got := p164bVariant(h); got != "prison-break-booby-trapped-box" {
		t.Fatalf("wrong box variant = %q", got)
	}
	k.openGrailRiddle(p)
	k.grailClick(&plugins.InterfaceActionClickEvent{
		Player: p,
		ButtonID: (krGrailBoxGroupFallback << 16) |
			(krGrailFirstBoxChild + krGrailCorrectBox - 1),
	})
	if got := p164bVariant(h); got !=
		"prison-break-solving-the-riddle-and-finding-the-grail" {
		t.Fatalf("correct box variant = %q", got)
	}
	k.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Sxgy3n"})
	if k.stage(p) != krStageGrail || !p81Has(p, krHolyGrailItem, 1) {
		t.Fatal("grail not recovered")
	}
	if !talk(krCrompertyNPC, game.Location{}) ||
		k.stage(p) != krStageCromperty {
		t.Fatal("Cromperty talk failed")
	}
	// Fortress: black-armour gate on the ladder.
	p.SetLocation(game.Location{X: 3016, Y: 3519, Z: 0})
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: krLadderDownObj}
	k.handleLadderClaim(claim)
	if !claim.Handled || p.Location().X != 3016 {
		t.Fatal("ladder gate did not refuse without black armour")
	}
	p.Equipment().Set(game.HeadSlot, game.NewItem(krBlackFullHelm, 1))
	p.Equipment().Set(game.BodySlot, game.NewItem(krBlackPlatebody, 1))
	p.Equipment().Set(game.LegSlot, game.NewItem(1077, 1))
	claim = &ladders.ClimbClaimEvent{Player: p, ObjectID: krLadderDownObj}
	k.handleLadderClaim(claim)
	if p.Location() != krBasementTile {
		t.Fatalf("basement arrival = %v", p.Location())
	}
	p164bGive(p, krAnimateRockItem, 1)
	p164bGive(p, 6981, 1) // granite (2kg)
	if !k.freeArthur(p) || k.stage(p) != krStageFreed {
		t.Fatal("Arthur not freed")
	}
	p164bGive(p, krBronzeMedItem, 1)
	p164bGive(p, krIronChainItem, 1)
	if !talk(krBasementArthur, krBasementTile) || !k.disguiseGiven(p) {
		t.Fatal("disguise hand-over failed")
	}
	if got := k.quest.VarbitValue(krStageFreed, p); got != 85 {
		t.Fatalf("disguised varbit = %d, want 85", got)
	}
	if !talk(krArthurNPC, game.Location{X: 2757, Y: 3514, Z: 0}) {
		t.Fatal("Camelot Arthur talk failed")
	}
	defBefore := p.Skills().Experience(game.SkillDefence)
	k.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "hRG18k"})
	if !k.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillDefence) - defBefore; got != 33000 {
		t.Fatalf("defence XP = %d, want 33000", got)
	}
	if !p81Has(p, krAntiqueLampItem, 1) {
		t.Fatal("antique lamp reward missing")
	}
	// Lamp rub through xpreward.
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == krAntiqueLampItem {
			slot = i
		}
	}
	k.rubLamp(&plugins.PluginItemActionEvent{
		Player: p, ItemID: krAntiqueLampItem, Slot: slot})
	if h.xpReward == nil || h.xpReward.MinLevel != krLampMinLevel {
		t.Fatal("lamp xpreward request missing")
	}
	magicBefore := p.Skills().Experience(game.SkillMagic)
	if text := h.xpReward.OnConfirm(game.SkillMagic, "Magic"); text == nil {
		t.Fatal("lamp confirm refused")
	}
	if got := p.Skills().Experience(game.SkillMagic) - magicBefore; got != krLampXP {
		t.Fatalf("lamp XP = %d, want %d", got, krLampXP)
	}
	if p81Has(p, krAntiqueLampItem, 1) {
		t.Fatal("lamp not consumed")
	}
}

func TestKingsRansomGates(t *testing.T) {
	var k *kingsRansomQuest
	newQuestTestHarness(t, nil,
		func(rt *runtime, api *plugins.Api) {
			k = registerKingsRansom(rt, api)
		})
	p, session := newTestPlayer("krgate")
	// No skills, no prerequisite quests: hook refuses.
	k.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: krGossipNPC, Hook: krStartHook})
	if k.stage(p) != 0 {
		t.Fatal("quest started without requirements")
	}
	if !session.hasMessage(
		"You need a Defence level of at least 65 to start this quest.") {
		t.Fatal("defence requirement message missing")
	}
	// Gossip stays with Murder Mystery pre-completion.
	if k.handleNpcTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: krGossipNPC}) {
		t.Fatal("Gossip claimed before Murder Mystery")
	}
	// Condition answers.
	answer := k.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p},
		StepID:             "s73elp",
	})
	if answer == nil || !*answer {
		t.Fatal("lost scrap paper condition not true")
	}
}

func TestMourningsEndPartIFullRun(t *testing.T) {
	var m *mourningsEndPartI
	h := newQuestTestHarness(t,
		[]string{"roving_elves", "big_chompy_bird_hunting", "sheep_herder"},
		func(rt *runtime, api *plugins.Api) {
			m = registerMourningsEndPartI(rt, api)
		})
	p, _ := newTestPlayer("me1test")
	questTestSetLevel(p, game.SkillRanged, 60)
	questTestSetLevel(p, game.SkillThieving, 50)
	for _, key := range []string{
		"roving_elves", "big_chompy_bird_hunting", "sheep_herder",
	} {
		h.completeDummy(t, p, key)
	}

	if got := questTestVariant(m.selectVariant(
		&plugins.NpcDialogueContext{Player: p, NpcID: me1ElunedChathead})); got != "in-need-of-your-skills" {
		t.Fatalf("Eluned variant = %q", got)
	}
	m.handleHook(&game.NpcDialogueHookEvent{
		Player: p, Hook: me1StartHook})
	if m.stage(p) != me1StageStarted {
		t.Fatalf("stage after hook = %d", m.stage(p))
	}
	for cycle := int64(1); cycle <= 3; cycle++ {
		h.rt.tasks.Process(cycle)
	}
	if got := p164bVariant(h); got != "in-need-of-your-skills" {
		t.Fatalf("deferred Eluned variant = %q", got)
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "qEuEsp"})
	if !p81Has(p, me1TeleportCrystal4, 1) {
		t.Fatal("teleport crystal not given")
	}
	// Kill the Arandar mourner, clean and repair the outfit.
	m.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: me1ArandarMourner})
	if m.stage(p) != me1StageDisguise {
		t.Fatalf("stage after mourner kill = %d", m.stage(p))
	}
	p164bGive(p, me1BloodyTopItem, 1)
	p164bGive(p, me1TegidsSoapItem, 1)
	p164bGive(p, me1BucketWaterItem, 1)
	m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: me1TegidsSoapItem,
		UsedWithItemID: me1BloodyTopItem})
	if m.stage(p) != me1StageCleaned || !me1HasCleanTop(p) {
		t.Fatal("top not cleaned")
	}
	p164bGive(p, me1RippedTrousers, 1)
	p164bGive(p, me1SilkItem, 2)
	p164bGive(p, me1BearFurItem, 1)
	if !m.handItemToOronwen(p, me1SilkItem) ||
		!m.handItemToOronwen(p, me1SilkItem) ||
		!m.handItemToOronwen(p, me1BearFurItem) {
		t.Fatal("Oronwen hand-ins refused")
	}
	if m.stage(p) != me1StageTrousers || !me1HasFixedTrousers(p) {
		t.Fatal("trousers not repaired")
	}
	// Report to Arianwyn, infiltrate the HQ.
	if !m.talkToArianwyn(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9014, Action: "Talk-to"}) ||
		m.stage(p) != me1StageReported {
		t.Fatal("Arianwyn report failed")
	}
	for slot, itemID := range map[int]int{
		game.HeadSlot: me1GasMaskItem, game.CapeSlot: me1MournerCloak,
		game.BodySlot: me1MournerTopItem, game.LegSlot: me1MournerTrousers,
		game.HandsSlot: me1MournerGloves, game.FeetSlot: me1MournerBoots,
	} {
		p.Equipment().Set(slot, game.NewItem(itemID, 1))
	}
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: me1TrapdoorObj}
	m.handleObjectInteraction(ev)
	if !ev.Handled || p.Location() != me1HQBasement {
		t.Fatalf("HQ entry = handled %v at %v", ev.Handled, p.Location())
	}
	if !m.talkToEssyllt(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9016, Action: "Talk-to"}) {
		t.Fatal("Essyllt recruit talk failed")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "HpLBIl"})
	if m.stage(p) != me1StageRecruit ||
		!p81Has(p, me1BrokenDevice, 1) ||
		!p81Has(p, me1TarnishedKey, 1) {
		t.Fatal("recruit hand-out missing")
	}
	if m.gnome[p] == nil {
		t.Fatal("torture gnome not spawned")
	}
	// Gnome bargain and release.
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: me1GnomeChathead,
		Option: "How about toad crunchies and being tickled?"})
	p164bGive(p, me1FeatherItem, 1)
	p164bGive(p, 2217, 1) // toad crunchies
	p164bGive(p, me1MagicLogsItem, 1)
	p164bGive(p, me1LeatherItem, 1)
	if !m.gnomeItem(p, me1FeatherItem) {
		t.Fatal("feather tickle refused")
	}
	if !m.releaseGnome(p) {
		t.Fatal("gnome release refused")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "t1l8Is"})
	if m.stage(p) != me1StageFixed || !p81Has(p, me1FixedDevice, 1) {
		t.Fatal("device not fixed")
	}
	// Dye the four flocks.
	flocks := []struct {
		dye, bellows, sheep int
	}{
		{me1RedDyeItem, me1RedBellows, 3986},
		{me1GreenDyeItem, me1GreenBellows, 3987},
		{me1BlueDyeItem, me1BlueBellows, 3988},
		{me1YellowDyeItem, me1YellowBellows, 3989},
	}
	for _, flock := range flocks {
		p164bGive(p, flock.dye, 1)
		p164bGive(p, me1OgreBellowsItem, 1)
		m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: flock.dye,
			UsedWithItemID: me1OgreBellowsItem})
		if !p81Has(p, flock.bellows, 1) {
			t.Fatalf("bellows %d not dyed", flock.bellows)
		}
		m.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
			Player: p, ItemID: flock.bellows, NpcID: me1SwampToadNPC})
		toad := me1ToadByBellows[flock.bellows]
		if !p81Has(p, toad, 1) {
			t.Fatalf("toad %d not filled", toad)
		}
		m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: toad, UsedWithItemID: me1FixedDevice})
		if me1LoadedColour(p) == "" {
			t.Fatal("device not loaded")
		}
		m.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
			Player: p, ItemID: me1FixedDevice, NpcID: flock.sheep})
	}
	if m.stage(p) != me1StageSheep {
		t.Fatalf("stage after sheep = %d", m.stage(p))
	}
	// Orders, Elena, toxin, stores, plan, report.
	if !m.talkToEssyllt(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9016, Action: "Talk-to"}) ||
		m.stage(p) != me1StageOrders {
		t.Fatal("Essyllt orders failed")
	}
	if !m.talkToElena(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 4257}) || m.stage(p) != me1StageElena {
		t.Fatal("Elena talk failed")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "im129e"})
	if !p81Has(p, me1SieveItem, 1) {
		t.Fatal("sieve not given")
	}
	p164bGive(p, me1BarrelItem, 1)
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: me1BarrelItem, ObjectID: me1ApplePileObj})
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: me1RottenApplesItem, ObjectID: me1ApplePressObj})
	if !p81Has(p, me1AppleBarrelItem, 1) {
		t.Fatal("apple barrel not pressed")
	}
	p164bGive(p, me1BarrelNaphtha, 1)
	m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: me1BarrelNaphtha,
		UsedWithItemID: me1AppleBarrelItem})
	m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: me1SieveItem,
		UsedWithItemID: me1NaphthaMixItem})
	if !p81Has(p, me1ToxicNaphthaItem, 1) {
		t.Fatal("toxic naphtha not sieved")
	}
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: me1ToxicNaphthaItem, ObjectID: 26181})
	if m.stage(p) != me1StageToxin ||
		p81Count(p, me1ToxicPowderItem) != 2 {
		t.Fatal("toxic powder not made")
	}
	for _, store := range []int{37330, 37331} {
		m.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: me1ToxicPowderItem, ObjectID: store})
	}
	if m.stage(p) != me1StageStores {
		t.Fatalf("stage after stores = %d", m.stage(p))
	}
	if !m.talkToEssyllt(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9016, Action: "Talk-to"}) ||
		m.stage(p) != me1StagePlan {
		t.Fatal("Essyllt plan failed")
	}
	if !m.talkToArianwyn(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9014, Action: "Talk-to"}) {
		t.Fatal("final Arianwyn talk failed")
	}
	if got := p164bVariant(h); got !=
		"the-mourners-plan-reporting-back-to-arianwyn" {
		t.Fatalf("final variant = %q", got)
	}
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "GT5Pn9"})
	if !m.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillThieving) - thievingBefore; got != 40000 {
		t.Fatalf("thieving XP = %d, want 40000", got)
	}
	if m.gnome[p] != nil {
		t.Fatal("gnome not removed after completion")
	}
}

func TestMourningsEndPartIGates(t *testing.T) {
	var m *mourningsEndPartI
	newQuestTestHarness(t, nil,
		func(rt *runtime, api *plugins.Api) {
			m = registerMourningsEndPartI(rt, api)
		})
	p, session := newTestPlayer("me1gate")
	m.handleHook(&game.NpcDialogueHookEvent{
		Player: p, Hook: me1StartHook})
	if m.stage(p) != 0 {
		t.Fatal("quest started without requirements")
	}
	if !session.hasMessage(
		"You do not meet all of the requirements to start Mourning's End Part I.") {
		t.Fatal("requirements message missing")
	}
	// Start-requirements query answers.
	request := map[string]any{"player": p}
	m.answerStartRequirements(request)
	if request["started"] != false ||
		request["meetsRequirements"] != false {
		t.Fatalf("start requirements = %v", request)
	}
	// Empty device cannot be wielded while loading is
	// possible; loaded or out of stage it can.
	p.SetAttribute(stageAttribute("mournings_end_part_i"), me1StageFixed)
	equip := &plugins.CanEquipEvent{
		Player: p, Item: game.NewItem(me1FixedDevice, 1)}
	m.canEquipDevice(equip)
	if equip.Allow == nil || *equip.Allow {
		t.Fatal("empty device equip not refused")
	}
	p.SetAttribute(me1LoadedAttr, "red")
	equip = &plugins.CanEquipEvent{
		Player: p, Item: game.NewItem(me1FixedDevice, 1)}
	m.canEquipDevice(equip)
	if equip.Allow != nil {
		t.Fatal("loaded device equip refused")
	}
	// HQ trapdoor refuses without the full disguise.
	p.SetAttribute(stageAttribute("mournings_end_part_i"), me1StageReported)
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: me1TrapdoorObj}
	m.handleObjectInteraction(ev)
	if !ev.Handled || p.Location() == me1HQBasement {
		t.Fatal("HQ entry allowed without disguise")
	}
	// Arianwyn falls through once complete (ME2 claims).
	p.SetAttribute(stageAttribute("mournings_end_part_i"), me1StageComplete)
	if m.talkToArianwyn(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 9014, Action: "Talk-to"}) {
		t.Fatal("Arianwyn claimed after ME1 completion")
	}
}
