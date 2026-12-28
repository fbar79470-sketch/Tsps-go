package quests

// Phase 86 batch 1 tests: In Search of the Myreque,
// Shilo Village, Heroes' Quest, Scorpion Catcher —
// start gates, stage progression, completion and
// rewards, journals, and each quest's bespoke leg
// (boat/bridge/quiz/hellhound; mound/fissure/crafting/
// tomb doors/Nazastarool/Yanni/cart/gate/bridge; gang
// routes/proofs/guild door/equipment gate; cage catches/
// secret wall/battlestaff enchanting).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p86Variant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	if choice.HasPage {
		return choice.Page + "/" + choice.Variant
	}
	return choice.Variant
}

func p86Stage(t *testing.T, q *Quest, p *game.Player, want int, what string) {
	t.Helper()
	if got := q.GetStage(p); got != want {
		t.Fatalf("%s: stage = %d, want %d", what, got, want)
	}
}

func p86Complete(t *testing.T, h *harness, p *game.Player, key string) {
	t.Helper()
	q := h.rt.questByKey(key)
	if q == nil {
		t.Fatalf("quest %s not registered", key)
	}
	q.SetStage(p, q.Def().completionValue())
}

// ---- Scorpion Catcher ----

func TestScorpionCatcherFlow(t *testing.T) {
	h := newHarness(t)
	s := &scorpionCatcher{
		rt: h.rt, api: h.rt.api,
		quest:      h.rt.questByKey("scorpion_catcher"),
		enchanting: map[*game.Player]bool{},
	}
	if s.quest == nil {
		t.Fatal("scorpion_catcher not registered")
	}
	p, session := newTestPlayer("scorpionflow")

	// Start gate: Barcrawl incomplete selects the
	// without-requirements variant; complete, the other.
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: thormacNPCID}
	if got := p86Variant(s.selectVariant(ctx)); got !=
		"Scorpion Catcher/starting-off-without-the-requirements" {
		t.Fatalf("Thormac variant without Barcrawl = %s", got)
	}
	p86Complete(t, h, p, "alfred-grimhands-barcrawl")
	if got := p86Variant(s.selectVariant(ctx)); got !=
		"Scorpion Catcher/starting-off-with-the-requirements" {
		t.Fatalf("Thormac variant with Barcrawl = %s", got)
	}
	s.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: thormacNPCID, Hook: scorpionStartHook,
	})
	p86Stage(t, s.quest, p, scorpionStageStarted, "start hook")
	if !p81Has(p, scorpionEmptyCageItemID, 1) {
		t.Fatal("empty cage not given at start")
	}
	if !p85JournalHas(scorpionJournal(p, s.quest, 1, nil),
		"ask a <col=800000>Seer</col>") {
		t.Fatal("journal at stage 1")
	}

	// Catches before the first hint are refused.
	s.onCageOnScorpion(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 5228, ItemID: scorpionEmptyCageItemID,
	})
	if !session.hasMessage("You do not know where this scorpion belongs.") {
		t.Fatal("early catch not refused")
	}

	// Seer first hint, then catches in any order.
	s.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: seerNPCID, Option: seerFirstOption,
	})
	p86Stage(t, s.quest, p, scorpionStageFirstHint, "first hint")
	catch := func(npcID, cage int) {
		s.onCageOnScorpion(&plugins.PluginItemOnNpcEvent{
			Player: p, NpcID: npcID, ItemID: cage,
		})
	}
	catch(5230, 456) // third first
	if !p81Has(p, 462, 1) {
		t.Fatal("third scorpion not in cage 462")
	}
	catch(5230, 462) // already caught
	if !session.hasMessage("You've already caught this scorpion.") {
		t.Fatal("double catch not refused")
	}
	catch(5228, 462)
	if !p81Has(p, 459, 1) {
		t.Fatal("first+third cage 459 missing")
	}
	// Peksa replays his quest variant in progress.
	if !s.handlePeksa(&plugins.NpcInteractionEvent{
		Player: p, NpcID: peksaNPCID, Action: "Talk-to",
	}) {
		t.Fatal("Peksa not claimed in progress")
	}
	// Pick-up stings.
	if !s.handleScorpionInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 5229, Action: "Pick-up",
		Actions: []string{"Pick-up"},
	}) || !session.hasMessage("The scorpion stings you!") {
		t.Fatal("pick-up sting missing")
	}
	catch(5229, 459)
	if !s.ownsFullCage(p) {
		t.Fatal("full cage missing after three catches")
	}

	// Secret wall crosses once the hint is known.
	game.MovePlayerTo(p, game.Location{X: 2983, Y: 9798, Z: 0})
	wall := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: secretWallObjectID,
		Location: game.Location{X: 2983, Y: 9799, Z: 0},
	}
	s.handleSecretWall(wall)
	if !wall.Handled || p.Location().Y != 9800 {
		t.Fatalf("secret wall crossing = %v at %v", wall.Handled, p.Location())
	}

	// Completion: full cage taken, QP, Strength XP, the
	// varp 76 wire value 6, journal complete.
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: thormacNPCID, StepID: scorpionCompleteActionID,
	})
	p86Stage(t, s.quest, p, scorpionStageComplete, "completion")
	if s.ownsFullCage(p) {
		t.Fatal("full cage not taken on completion")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != qpBefore+1 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+1)
	}
	if got := p.Skills().Experience(game.SkillStrength); got != 6625 {
		t.Fatalf("Strength XP = %d, want 6625", got)
	}
	if session.varpState[scorpionVarp] != scorpionWireComplete {
		t.Fatalf("varp 76 = %d, want 6", session.varpState[scorpionVarp])
	}
	if !p85JournalHas(scorpionJournal(p, s.quest, 4, nil), "QUEST COMPLETE!") {
		t.Fatal("journal complete")
	}

	// Battlestaff enchanting: open, pay, convert; the
	// ornamented steam staff rides the steam button.
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: thormacNPCID,
		Action: "open_interface", Target: thormacEnchantTarget,
	})
	h.processTicks(1)
	opened := false
	for _, id := range session.interfaces {
		if id == thormacEnchantInterface {
			opened = true
		}
	}
	if !opened {
		t.Fatal("enchant interface 332 not opened")
	}
	click := func(child int) {
		s.handleEnchantClick(&plugins.InterfaceActionClickEvent{
			Player: p, GroupID: thormacEnchantInterface,
			HasGroupID: true, ChildID: child,
		})
	}
	p85Give(p, 1397, 1) // air battlestaff
	click(4)
	if !session.hasMessage("You do not have enough coins to pay for that.") {
		t.Fatal("enchant without coins not refused")
	}
	p85Give(p, coinsItemID, 80000)
	click(4)
	if !p81Has(p, 1405, 1) || p81Has(p, 1397, 1) {
		t.Fatal("air battlestaff not enchanted to mystic air staff")
	}
	p85Give(p, 12795, 1) // ornamented steam battlestaff
	click(10)
	if !p81Has(p, 12796, 1) {
		t.Fatal("ornamented steam staff not enchanted")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != 0 {
		t.Fatalf("coins after two enchants = %d, want 0", got)
	}
	// Closing the interface ends the service.
	s.handleInterfaceClosed(game.InterfaceClosedEvent{
		Player: p, InterfaceID: thormacEnchantInterface,
	})
	p85Give(p, 1393, 1)
	p85Give(p, coinsItemID, 40000)
	click(7)
	if p81Has(p, 1401, 1) {
		t.Fatal("enchant ran after interface closed")
	}
}

// ---- Heroes' Quest ----

func p86HeroesReady(t *testing.T, h *harness, p *game.Player) {
	t.Helper()
	p.SetAttribute(questPointsAttribute, heroesRequiredQP)
	for _, key := range heroesRequiredQuests {
		p86Complete(t, h, p, key)
	}
	for _, req := range heroesRequiredSkills {
		p.Skills().SetMaxLevel(req.skill, req.level)
		p.Skills().SetCurrentLevel(req.skill, req.level, true)
	}
}

func TestHeroesQuestFlow(t *testing.T) {
	h := newHarness(t)
	heroes := &heroesQuest{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("heroes_quest")}
	if heroes.quest == nil {
		t.Fatal("heroes_quest not registered")
	}
	p, session := newTestPlayer("heroesflow")

	// Start gate: nothing met, no start, skill lines sent.
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: 4923, Hook: heroesStartHook,
	}
	heroes.handleStartHook(hook)
	p86Stage(t, heroes.quest, p, 0, "start without requirements")
	if !session.hasMessage("You need a Cooking level of at least 53 to start this quest.") {
		t.Fatal("skill requirement line missing")
	}
	if answer := heroes.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 4923},
		Text:               "If the player does not meet the quest requirements to start:",
	}); answer == nil || !*answer {
		t.Fatal("requirements condition not answered true")
	}
	p86HeroesReady(t, h, p)
	heroes.handleStartHook(hook)
	p86Stage(t, heroes.quest, p, heroesStageStarted, "start with requirements")

	// Phoenix route.
	p.SetAttribute(shieldGangAttr, gangPhoenix)
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: stravenNPCID}
	if got := p86Variant(heroes.selectVariant(ctx)); !strings.HasSuffix(got,
		"master-thieves-armband-phoenix-gang-talking-to-straven") {
		t.Fatalf("Straven variant = %s", got)
	}
	p86Stage(t, heroes.quest, p, heroesStagePhoenixStrav, "Straven")
	heroes.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: alfonseNPCID, Option: "Do you sell Gherkins?",
	})
	p86Stage(t, heroes.quest, p, heroesStagePhoenixAlf, "Alfonse")
	heroes.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: charlieNPCID,
		Option: "I want to steal Scarface Pete's candlesticks.",
	})
	p86Stage(t, heroes.quest, p, heroesStagePhoenixChar, "Charlie")
	heroes.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: gripNPCID})
	p86Stage(t, heroes.quest, p, heroesStagePhoenixGrip, "Grip death")
	if !p81Has(p, gripsKeyringItemID, 1) {
		t.Fatal("Grip keyring not given")
	}
	heroes.handleChestItem(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 2632, ItemID: gripsKeyringItemID,
	})
	if !p81Has(p, petesCandlestickID, 1) {
		t.Fatal("candlestick not taken from chest")
	}
	heroes.selectVariant(ctx)
	p86Stage(t, heroes.quest, p, heroesStagePhoenixArm, "candlestick hand-in")
	if !p81Has(p, thievesArmbandID, 1) || p81Has(p, petesCandlestickID, 1) {
		t.Fatal("armband exchange wrong")
	}

	// Gerrant slime, blamish oil, oily rod, cooked eel.
	if !heroes.handleGerrant(&plugins.NpcInteractionEvent{
		Player: p, NpcID: gerrantNPCID, Action: "Talk-to",
	}) {
		t.Fatal("Gerrant not claimed")
	}
	heroes.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: gerrantNPCID, StepID: heroesSlimeAction,
	})
	if !p81Has(p, blamishSlimeItemID, 1) {
		t.Fatal("blamish slime not given")
	}
	p85Give(p, harralanderUnfID, 1)
	p.Skills().SetCurrentLevel(game.SkillHerblore, 24, true)
	heroes.handleSlimeOnPotion(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: blamishSlimeItemID, UsedWithItemID: harralanderUnfID,
	})
	if p81Has(p, blamishOilItemID, 1) {
		t.Fatal("blamish oil made under 25 Herblore")
	}
	p.Skills().SetCurrentLevel(game.SkillHerblore, 25, true)
	heroes.handleSlimeOnPotion(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: harralanderUnfID, UsedWithItemID: blamishSlimeItemID,
	})
	if !p81Has(p, blamishOilItemID, 1) {
		t.Fatal("blamish oil not made")
	}
	p85Give(p, fishingRodItemID, 1)
	heroes.handleOilOnRod(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: blamishOilItemID, UsedWithItemID: fishingRodItemID,
	})
	if !p81Has(p, oilyRodItemID, 1) {
		t.Fatal("oily rod not made")
	}
	p85Give(p, rawLavaEelItemID, 1)
	heroes.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: rawLavaEelItemID, Option: "Cook",
	})
	if !p81Has(p, cookedLavaEelItemID, 1) {
		t.Fatal("lava eel not cooked")
	}

	// Ice Queen gloves and firebird feather.
	heroes.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: iceQueenNPCID})
	heroes.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: firebirdNPCID})
	if !p81Has(p, iceGlovesItemID, 1) || !p81Has(p, fireFeatherItemID, 1) {
		t.Fatal("gloves/feather drops missing")
	}

	// Guild door refuses entry before completion, allows
	// leaving from inside.
	game.MovePlayerTo(p, game.Location{X: 2903, Y: 3510, Z: 0})
	door := &doors.DoorToggleEvent{Player: p, ObjectID: 2624}
	heroes.guardGuildDoor(door)
	if !door.Handled {
		t.Fatal("guild door did not refuse entry")
	}
	game.MovePlayerTo(p, game.Location{X: 2900, Y: 3510, Z: 0})
	door = &doors.DoorToggleEvent{Player: p, ObjectID: 2624}
	heroes.guardGuildDoor(door)
	if door.Handled {
		t.Fatal("guild door refused leaving")
	}

	// Equipment gate: dragon battleaxe refused, then the
	// three proofs complete the quest and it opens.
	equip := &CanEquipRequest{Player: p, ItemID: 1377, Allow: true}
	h.rt.checkEquipment(equip)
	if equip.Allow {
		t.Fatal("dragon battleaxe allowed before Heroes' Quest")
	}
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	heroes.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4923, StepID: heroesCompleteAction,
	})
	p86Stage(t, heroes.quest, p, heroesStageComplete, "completion")
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != qpBefore+1 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+1)
	}
	if got := p.Skills().Experience(game.SkillAttack); got != 3075 {
		t.Fatalf("Attack XP = %d, want 3075", got)
	}
	if !p81Has(p, thievesArmbandID, 1) {
		t.Fatal("armband reward not returned")
	}
	equip = &CanEquipRequest{Player: p, ItemID: 1434, Allow: true}
	h.rt.checkEquipment(equip)
	if !equip.Allow {
		t.Fatal("dragon mace refused after Heroes' Quest")
	}
	if !p85JournalHas(heroesJournal(p, heroes.quest, heroesStageComplete, nil),
		"QUEST COMPLETE!") {
		t.Fatal("journal complete")
	}
}

func TestHeroesQuestBlackArmRoute(t *testing.T) {
	h := newHarness(t)
	heroes := &heroesQuest{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("heroes_quest")}
	p, _ := newTestPlayer("heroesblack")
	p86HeroesReady(t, h, p)
	p.SetAttribute(shieldGangAttr, gangBlackArm)
	heroes.quest.SetStage(p, heroesStageStarted)

	heroes.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: katrineNPCID,
		Option: "Is there any way I can get the rank of master thief?",
	})
	p86Stage(t, heroes.quest, p, heroesStageBlackKatrine, "Katrine")
	heroes.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: gruborNPCID, Option: "Four leaved clover.",
	})
	p86Stage(t, heroes.quest, p, heroesStageBlackHQ, "Grubor")
	heroes.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: trobertNPCID,
		Option: "I volunteer to undertake that mission!",
	})
	p86Stage(t, heroes.quest, p, heroesStageBlackPapers, "Trobert")
	if !p81Has(p, idPapersItemID, 1) {
		t.Fatal("ID papers not given")
	}
	// Black armour condition answers.
	for _, id := range heroesBlackArmour {
		p.Equipment().Add(game.NewItem(id, 1), true)
	}
	answer := heroes.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: garvNPCID},
		Text:               "If the player is wearing black armour:",
	})
	if answer == nil || !*answer {
		t.Fatal("black armour condition false")
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: garvNPCID, Text: "You'd better come in then, Hartigen.",
	}
	heroes.handleLine(line)
	if line.After == nil {
		t.Fatal("Garv line After not set")
	}
	line.After()
	p86Stage(t, heroes.quest, p, heroesStageBlackMansion, "Garv")
	heroes.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: gripNPCID, StepID: heroesPapersMessageID,
	})
	p86Stage(t, heroes.quest, p, heroesStageBlackGrip, "papers to Grip")
	if p81Has(p, idPapersItemID, 1) {
		t.Fatal("ID papers not taken by Grip")
	}
	heroes.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: gripNPCID})
	if !p81Has(p, gripsKeyringItemID, 1) {
		t.Fatal("Grip keyring not given (Black Arm)")
	}
	heroes.handleChestItem(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 2633, ItemID: gripsKeyringItemID,
	})
	p86Stage(t, heroes.quest, p, heroesStageBlackCandle, "chest")
	heroes.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: katrineNPCID})
	p86Stage(t, heroes.quest, p, heroesStageBlackArm, "Katrine hand-in")
	if !p81Has(p, thievesArmbandID, 1) {
		t.Fatal("armband not given (Black Arm)")
	}
}

// ---- In Search of the Myreque ----

func TestInSearchOfTheMyrequeFlow(t *testing.T) {
	h := newHarness(t)
	m := &inSearchOfTheMyreque{
		rt: h.rt, api: h.rt.api,
		quest: h.rt.questByKey("in_search_of_the_myreque"),
		hound: map[*game.Player]*game.NPC{},
	}
	if m.quest == nil {
		t.Fatal("in_search_of_the_myreque not registered")
	}
	p, session := newTestPlayer("myrequeflow")

	// Start gates: Agility first, then Nature Spirit.
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: vanstromNPCID, Hook: myrequeStartHook,
	}
	m.handleStartHook(hook)
	if !hook.End || !session.hasMessage(
		"You need an Agility level of at least 25 to start this quest.") {
		t.Fatal("Agility gate not enforced")
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 25)
	hook.End = false
	m.handleStartHook(hook)
	if !hook.End || !session.hasMessage(
		"You must complete Nature Spirit to start this quest.") {
		t.Fatal("Nature Spirit gate not enforced")
	}
	p86Complete(t, h, p, "nature_spirit")
	hook.End = false
	m.handleStartHook(hook)
	p86Stage(t, m.quest, p, myrequeStageStarted, "start")

	// Weapons for the journal and the delivery.
	for _, weapon := range myrequeWeapons {
		p85Give(p, weapon.itemID, weapon.amount)
	}
	if !p85JournalHas(m.journal(p, m.quest, myrequeStageStarted, nil),
		"<str>2 x Steel shortsword</str>") {
		t.Fatal("journal weapons not struck through")
	}

	// Cyreg: refused, pouch persuades, planks, boat fare.
	m.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: cyregNPCID})
	p86Stage(t, m.quest, p, myrequeStageRefused, "Cyreg refused")
	p85Give(p, druidPouchItemIDs[0], 5)
	if answer := m.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: cyregNPCID},
		Text:               "If the player has a druid pouch:",
	}); answer == nil || !*answer {
		t.Fatal("druid pouch condition false")
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: myrequeShowPouchMessage,
	})
	p86Stage(t, m.quest, p, myrequeStagePersuaded, "pouch shown")
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: myrequePlanksMessage,
	})
	p86Stage(t, m.quest, p, myrequeStagePersuaded, "planks refused")
	p85Give(p, plankItemID, 6)
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: myrequePlanksMessage,
	})
	p86Stage(t, m.quest, p, myrequeStagePlanks, "planks given")
	boat := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: mortTonBoatObjectID,
		Location: game.Location{X: 3522, Y: 3285, Z: 0},
	}
	m.handleObjectInteraction(boat)
	p86Stage(t, m.quest, p, myrequeStagePlanks, "boat without fare")
	p85Give(p, coinsItemID, 10)
	m.handleObjectInteraction(boat)
	p86Stage(t, m.quest, p, myrequeStageHollows, "boat to Hollows")
	if p.Location() != (game.Location{X: 3498, Y: 3380, Z: 0}) {
		t.Fatalf("boat landing = %v", p.Location())
	}

	// Rope bridge: cross refused until repaired rung by
	// rung (plank + 75 nails each), then crosses.
	game.MovePlayerTo(p, game.Location{X: 3503, Y: 3425, Z: 0})
	bridge := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ropeBridgeObjectID,
		Location: game.Location{X: 3502, Y: 3428, Z: 0},
	}
	m.handleObjectInteraction(bridge)
	if !session.hasMessage(
		"This bridge looks pretty old. The wooden boards break apart beneath your feet.") {
		t.Fatal("unrepaired bridge not refused")
	}
	p85Give(p, hammerItemID, 1)
	p85Give(p, steelNailsItemID, 225)
	for _, objectID := range []int{26245, 26246, 26247} {
		m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID,
			Location: game.Location{X: 3502, Y: 3428, Z: 0},
		})
	}
	if !m.bridgeRepaired(p) {
		t.Fatal("bridge not repaired after three rungs")
	}
	if session.varbitStat[3928] != 7 {
		t.Fatalf("varbit 3928 = %d, want 7", session.varbitStat[3928])
	}
	m.handleObjectInteraction(bridge)
	if p.Location() != (game.Location{X: 3503, Y: 3431, Z: 0}) {
		t.Fatalf("bridge crossing landing = %v", p.Location())
	}

	// Curpile quiz: one correct answer passes.
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: curpileNPCID,
		Option: "I've come to help the Myreque. I've brought weapons.",
	})
	p86Stage(t, m.quest, p, myrequeStageQuestion, "questioned")
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: myrequeQuizStartAction,
	})
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: curpileNPCID, Option: "Dialogue 3",
	})
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: curpileNPCID, Option: "Veliaf Hurtz.",
	})
	if m.quizCorrect(p) != 1 {
		t.Fatalf("quiz correct = %d, want 1", m.quizCorrect(p))
	}
	m.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: myrequeQuizPassCondition,
	})
	p86Stage(t, m.quest, p, myrequeStageAnswered, "quiz passed")

	// Hideout entry, Veliaf, introductions, delivery.
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: surfaceDoorsObjectID,
		Location: game.Location{X: 3500, Y: 3435, Z: 0},
	})
	game.MovePlayerTo(p, game.Location{X: 3500, Y: 9812, Z: 0})
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: caveEntranceObjectID,
		Location: game.Location{X: 3501, Y: 9829, Z: 0},
	})
	p86Stage(t, m.quest, p, myrequeStageHideout, "entered hideout")
	m.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 5048})
	p86Stage(t, m.quest, p, myrequeStageMetVeliaf, "met Veliaf")
	for stepID := range myrequeFirstSpeakingFlags {
		if stepID == "a8YEIJ" {
			continue
		}
		m.handleCondition(&game.NpcDialogueConditionEvent{
			Player: p, StepID: stepID,
		})
	}
	p86Stage(t, m.quest, p, myrequeStageAccepted, "all members met")
	m.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: myrequeGiveWeaponsCond,
	})
	p86Stage(t, m.quest, p, myrequeStageDelivered, "weapons delivered")
	if m.hasAllWeapons(p) {
		t.Fatal("weapons not taken on delivery")
	}

	// Hellhound summon and kill.
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: myrequeSummonAction,
	})
	p86Stage(t, m.quest, p, myrequeStageSummoned, "hellhound summoned")
	spawned := false
	for _, npc := range h.spawned {
		if npc.ID == skeletonHellhoundID {
			spawned = true
		}
	}
	if !spawned {
		t.Fatal("skeleton hellhound not spawned")
	}
	m.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: skeletonHellhoundID,
	})
	p86Stage(t, m.quest, p, myrequeStageKilled, "hellhound killed")

	// Way out: Veliaf flag, fake wall, ladder, stranger.
	m.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "a8YEIJ",
	})
	p86Stage(t, m.quest, p, myrequeStageWayOut, "shown way out")
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: fakeWallObjectID,
		Location: game.Location{X: 3480, Y: 9840, Z: 0},
	})
	p86Stage(t, m.quest, p, myrequeStageBasement, "inn basement")
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tavernLadderObjectID,
		Location: game.Location{X: 3477, Y: 9845, Z: 0},
	})
	p86Stage(t, m.quest, p, myrequeStageEscaped, "escaped")
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	m.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: strangerNPCID, Text: "I definitely have!",
	})
	p86Stage(t, m.quest, p, myrequeStageComplete, "completion")
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != qpBefore+2 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+2)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 600 {
		t.Fatalf("Crafting XP = %d, want 600", got)
	}
	if !p85JournalHas(m.journal(p, m.quest, myrequeStageComplete, nil),
		"QUEST COMPLETE!") {
		t.Fatal("journal complete")
	}

	// Knockout returns the player to Mort'ton.
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "OGn3Rx",
	})
	if p.Location() != (game.Location{X: 3522, Y: 3285, Z: 0}) {
		t.Fatalf("knockout landing = %v", p.Location())
	}
}

// ---- Shilo Village ----

func newShiloForTest(h *harness) *shiloVillage {
	return &shiloVillage{
		rt: h.rt, api: h.rt.api,
		quest:        h.rt.questByKey("shilo_village"),
		nazastarool:  map[*game.Player]*game.NPC{},
		nazNarration: map[*game.Player]int{},
		pendingLight: map[*game.Player]int{},
		pendingPrism: map[*game.Player]pendingPrismSale{},
		moundObject:  map[*game.Player]*game.GameObject{},
		bridgeState:  map[*game.Player]*shiloBridgeState{},
		bridgeTick:   map[*game.Player]int64{},
	}
}

func TestShiloVillageFlow(t *testing.T) {
	h := newHarness(t)
	h.rt.gamevals = func(kind, name string) (int, bool) {
		if kind == "interface" {
			return 220, true
		}
		return 144179, true
	}
	s := newShiloForTest(h)
	if s.quest == nil {
		t.Fatal("shilo_village not registered")
	}
	p, session := newTestPlayer("shiloflow")

	// Mosol Rei start, wampum belt, Trufitus hand-over.
	if got := p86Variant(s.selectVariant(
		&plugins.NpcDialogueContext{Player: p, NpcID: 5340})); !strings.HasSuffix(
		got, "starting-out-talking-to-mosol-rei") {
		t.Fatalf("Mosol variant = %s", got)
	}
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: shiloActionWampum,
	})
	if !p81Has(p, wampumBeltItemID, 1) {
		t.Fatal("wampum belt not given")
	}
	if s.handleTrufitusTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: trufitusShiloNPCID, Action: "Talk-to",
	}) {
		t.Fatal("Trufitus claimed before Shilo started")
	}
	// Requirements condition: Jungle Potion + 45 HP.
	answer := s.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 5340},
		Text:               "If the player does not have all the requirements:",
	})
	if answer == nil || !*answer {
		t.Fatal("requirements condition should be true at start")
	}
	p.SetAttribute("quest.jungle_potion.stage", 12)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 45, true)
	answer = s.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 5340},
		Text:               "If the player does not have all the requirements:",
	})
	if answer == nil || *answer {
		t.Fatal("requirements condition should be false when met")
	}
	s.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: trufitusShiloNPCID, Hook: shiloStartHook,
	})
	p86Stage(t, s.quest, p, shiloStageStarted, "start")
	if p81Has(p, wampumBeltItemID, 1) {
		t.Fatal("wampum belt not taken at start")
	}
	if !s.handleTrufitusTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: trufitusShiloNPCID, Action: "Talk-to",
	}) {
		t.Fatal("Trufitus not claimed after Shilo started")
	}

	// Mound: look, search, dig, light, rope.
	obj := func(id, click int) {
		s.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: id, ClickType: click,
			Location: shiloMoundTile,
		})
	}
	obj(moundOfEarthObjectID, 1)
	p86Stage(t, s.quest, p, shiloStageFoundMound, "found mound")
	obj(moundOfEarthObjectID, 2)
	p86Stage(t, s.quest, p, shiloStageSearchedMound, "searched mound")
	p85Give(p, spadeItemID, 1)
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: spadeItemID, ObjectID: moundOfEarthObjectID,
	})
	p86Stage(t, s.quest, p, shiloStageDugMound, "dug mound")
	if s.ownedMoundObject(p) == nil ||
		s.ownedMoundObject(p).ID() != fissureObjectID {
		t.Fatal("fissure object not registered")
	}
	p85Give(p, 33, 1) // lit candle
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 33, ObjectID: fissureObjectID,
	})
	s.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: trufitusShiloNPCID, Option: "Yes",
	})
	p86Stage(t, s.quest, p, shiloStageLitMound, "lit mound")
	if p81Has(p, 33, 1) {
		t.Fatal("lit candle not consumed")
	}
	p85Give(p, ropeItemID, 1)
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: ropeItemID, ObjectID: fissureObjectID,
	})
	p86Stage(t, s.quest, p, shiloStageRopedMound, "roped mound")
	if s.ownedMoundObject(p).ID() != ropeFissureObjectID {
		t.Fatal("rope fissure object not swapped in")
	}

	// Ah Za Rhoon: enter, gallows corpse, bury, scrolls.
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: shiloActionEnterTemple,
	})
	p86Stage(t, s.quest, p, shiloStageEnteredTemple, "entered temple")
	if p.Location() != shiloAhZaRhoonTile {
		t.Fatalf("temple landing = %v", p.Location())
	}
	obj(ancientGallowsObjectID, 2)
	if !p81Has(p, zadimusCorpseItemID, 1) {
		t.Fatal("Zadimus corpse not taken from gallows")
	}
	s.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: zadimusCorpseItemID, Option: "Bury",
	})
	if !p81Has(p, zadimusCorpseItemID, 1) {
		t.Fatal("corpse buried in the wrong place")
	}
	game.MovePlayerTo(p, game.Location{X: 2800, Y: 3095, Z: 0})
	s.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: zadimusCorpseItemID, Option: "Bury",
	})
	if p81Has(p, zadimusCorpseItemID, 1) {
		t.Fatal("corpse not buried in the sacred zone")
	}
	obj(looseRocksObjectID, 2)
	obj(oldSacksObjectID, 2)
	if !p81Has(p, tatteredScrollItemID, 1) ||
		!p81Has(p, crumpledScrollItemID, 1) {
		t.Fatal("scrolls not found")
	}
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: shiloReadCrumpled,
	})
	if !s.mechTest(p, shiloMechReadCrumpled) {
		t.Fatal("crumpled scroll read bit not set")
	}
	h.processTicks(1)
	scrollOpened := false
	for _, id := range session.interfaces {
		if id == 220 {
			scrollOpened = true
		}
	}
	if !scrollOpened {
		t.Fatal("message scroll interface not opened")
	}
	p85Give(p, chiselItemID, 1)
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: chiselItemID, ObjectID: strangeStoneObjectID,
	})
	if !p81Has(p, stonePlaqueItemID, 1) {
		t.Fatal("stone plaque not cut")
	}
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: shiloActionBoneShard,
	})
	if !p81Has(p, boneShardItemID, 1) {
		t.Fatal("bone shard not given")
	}

	// Bervirius' tomb entry needs 32 Agility.
	s.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: trufitusShiloNPCID,
		Option: "I can think of nothing nicer",
	})
	p86Stage(t, s.quest, p, shiloStageEnteredTemple, "crawl refused")
	p.Skills().SetCurrentLevel(game.SkillAgility, 32, true)
	s.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: trufitusShiloNPCID,
		Option: "I can think of nothing nicer",
	})
	p86Stage(t, s.quest, p, shiloStageEnteredBerv, "entered Bervirius")
	obj(tombDolmenObjectID, 2)
	if !p81Has(p, swordPommelItemID, 1) ||
		!p81Has(p, locatingCrystalItemID, 1) ||
		!p81Has(p, berviriusNotesItemID, 1) {
		t.Fatal("dolmen items not given")
	}

	// Crafting chain: bone beads, Beads of the Dead,
	// bone key (after finding the bone lock).
	p.Skills().SetCurrentLevel(game.SkillCrafting, 20, true)
	s.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: chiselItemID, UsedWithItemID: swordPommelItemID,
	})
	if !p81Has(p, boneBeadsItemID, 1) {
		t.Fatal("bone beads not crafted")
	}
	p85Give(p, bronzeWireItemID, 1)
	s.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: bronzeWireItemID, UsedWithItemID: boneBeadsItemID,
	})
	if !p81Has(p, beadsOfTheDeadItemID, 1) {
		t.Fatal("Beads of the Dead not crafted")
	}
	obj(palmTreeObjectID, 2)
	if session.varbitStat[varbitTombDoors] != tombDoorsClosed {
		t.Fatalf("tomb doors varbit = %d, want closed",
			session.varbitStat[varbitTombDoors])
	}
	obj(2240, 2) // search carved doors
	if !s.mechTest(p, shiloMechFoundBoneDoor) {
		t.Fatal("bone door bit not set")
	}
	s.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: chiselItemID, UsedWithItemID: boneShardItemID,
	})
	if !p81Has(p, boneKeyItemID, 1) {
		t.Fatal("bone key not crafted")
	}
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: boneKeyItemID, ObjectID: 2240,
	})
	p86Stage(t, s.quest, p, shiloStageUnlockedTomb, "tomb unlocked")
	if session.varbitStat[varbitTombDoors] != tombDoorsOpen {
		t.Fatalf("tomb doors varbit = %d, want open",
			session.varbitStat[varbitTombDoors])
	}

	// Crystal glow tiers.
	p.Skills().SetCurrentLevel(game.SkillPrayer, 10, true)
	game.MovePlayerTo(p, game.Location{X: 2916, Y: 3092, Z: 0})
	s.activateCrystal(p)
	if !session.hasMessage("The crystal blazes brilliantly.") {
		t.Fatal("crystal tier at tomb centre wrong")
	}

	// Tomb rocks refuse without beads, walk with them.
	game.MovePlayerTo(p, shiloRocksTopTile)
	rocks := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tombRocksObjectID, ClickType: 1,
		Location: game.Location{X: 2929, Y: 9513, Z: 0},
	}
	s.handleObjectInteraction(rocks)
	if !session.hasMessage(
		"You can't bring yourself to climb down there without some protection.") {
		t.Fatal("rocks descent not refused without beads")
	}
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(beadsOfTheDeadItemID, 1))
	s.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 2255, ClickType: 1,
		Location: game.Location{X: 2929, Y: 9518, Z: 0},
	})
	p86Stage(t, s.quest, p, shiloStageEnteredBeads, "entered wearing beads")

	// Three bones unlock the tomb door.
	p85Give(p, bonesItemID, 3)
	for i := 0; i < 3; i++ {
		s.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: bonesItemID, ObjectID: 2246,
		})
	}
	p86Stage(t, s.quest, p, shiloStageUnlockedDoor, "bones placed")
	if s.bonesPlaced(p) != 3 {
		t.Fatalf("bones placed = %d, want 3", s.bonesPlaced(p))
	}

	// Nazastarool three forms.
	obj(tombDolmenRashObjectID, 2)
	if _, ok := s.nazNarration[p]; !ok {
		t.Fatal("Nazastarool narration not started")
	}
	for form := 0; form < 3; form++ {
		spawnStep := []string{shiloNazSpawn1, shiloNazSpawn2, shiloNazSpawn3}[form]
		s.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: spawnStep})
		if s.nazastarool[p] == nil {
			t.Fatalf("Nazastarool form %d not spawned", form)
		}
		s.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NpcID: nazastaroolForms[form],
		})
	}
	if !s.mechTest(p, shiloMechDefeated3) {
		t.Fatal("third form defeat bit not set")
	}
	// Corpse drop only from the ghost form.
	roll := &npcdrops.RollEvent{
		Killer: p, NpcID: nazastaroolForms[0],
		Drops: []npcdrops.Drop{{ItemID: rashiliyiaCorpseID, Amount: 1}},
	}
	s.handleNazastaroolDrops(roll)
	if len(roll.Drops) != 0 {
		t.Fatal("corpse drop kept for zombie form")
	}
	obj(tombDolmenRashObjectID, 2)
	p86Stage(t, s.quest, p, shiloStageRetrievedCorpse, "corpse taken")
	if !p81Has(p, rashiliyiaCorpseID, 1) {
		t.Fatal("Rashiliyia corpse not given")
	}

	// Completion on the dolmen.
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	s.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: rashiliyiaCorpseID, ObjectID: tombDolmenObjectID,
	})
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: shiloActionComplete,
	})
	p86Stage(t, s.quest, p, shiloStageComplete, "completion")
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != qpBefore+2 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+2)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 3875 {
		t.Fatalf("Crafting XP = %d, want 3875", got)
	}
	if !p85JournalHas(shiloJournal(p, s.quest, shiloStageComplete, nil),
		"QUEST COMPLETE!") {
		t.Fatal("journal complete")
	}

	// Yanni buys leftovers after completion; the prism
	// waits for Zogre Flesh Eaters (unported, fail
	// closed).
	coinsBefore := p.Inventory().GetAmount(coinsItemID)
	slot := p.Inventory().GetSlotForItemID(boneKeyItemID)
	s.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: yanniNPCID, ItemID: boneKeyItemID,
		Slot: slot, Item: game.NewItem(boneKeyItemID, 1),
	})
	if p81Has(p, boneKeyItemID, 1) ||
		p.Inventory().GetAmount(coinsItemID) != coinsBefore+100 {
		t.Fatal("Yanni bone key sale wrong")
	}
	p85Give(p, blackPrismItemID, 1)
	slot = p.Inventory().GetSlotForItemID(blackPrismItemID)
	sell := &plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: yanniNPCID, ItemID: blackPrismItemID,
		Slot: slot, Item: game.NewItem(blackPrismItemID, 1),
	}
	s.handleItemOnNpc(sell)
	if sell.Handled || !p81Has(p, blackPrismItemID, 1) {
		t.Fatal("prism sold before Zogre Flesh Eaters")
	}

	// Cart climb and Mosol follow after completion.
	game.MovePlayerTo(p, game.Location{X: 2880, Y: 2952, Z: 0})
	s.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: brokenCartObjectID, ClickType: 2,
		Location: game.Location{X: 2878, Y: 2951, Z: 0},
	})
	h.processTicks(1)
	if p.Location() != shiloCartInsideTile ||
		!session.hasMessage(shiloCartLine) {
		t.Fatalf("cart climb landing = %v", p.Location())
	}
	if !s.handleMosolFollow(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 8696, Action: "Follow",
	}) || p.Location() != shiloVillageInside {
		t.Fatal("Mosol follow wrong")
	}
}

func TestShiloBridgeRoll(t *testing.T) {
	h := newHarness(t)
	s := newShiloForTest(h)
	p, session := newTestPlayer("shilobridge")
	p.Skills().SetCurrentLevel(game.SkillAgility, 99, true)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, true)

	// Chance chart endpoints.
	if got := shiloBridgeChance(1); got <= 0 || got > 0.3 {
		t.Fatalf("bridge chance at 1 = %v", got)
	}
	if got := shiloBridgeChance(99); got < 0.97 || got > 1 {
		t.Fatalf("bridge chance at 99 = %v", got)
	}

	// Off the bridge nothing rolls.
	game.MovePlayerTo(p, game.Location{X: 2779, Y: 2980, Z: 0})
	s.rollOnBridge(p)
	if len(session.messages) != 0 {
		t.Fatal("bridge rolled off the bridge")
	}
	// On the bridge a roll is recorded; an immediate
	// second roll at the same tile is gated.
	game.MovePlayerTo(p, game.Location{X: 2779, Y: 2979, Z: 0})
	s.rollOnBridge(p)
	if s.bridgeState[p] == nil {
		t.Fatal("bridge roll not recorded")
	}
	messages := len(session.messages)
	s.rollOnBridge(p)
	if len(session.messages) != messages {
		t.Fatal("bridge rerolled inside 20 ticks / same tile")
	}
}
