package quests

// Eadgar's Ruse tests: requirement gates and prose
// conditions, the full playthrough (Sanfew, Burntmeat,
// parrot, rack, supplies, truth potion, fake man,
// storeroom, goutweed hand-in), the aviary/thistle item
// chains, and the post-quest goutweed exchange with its
// guarded menu options. Druidic Ritual and Troll
// Stronghold register alongside (the parent wires
// quests.go); the herb roll is answered directly.

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type erFireDefinition struct{ id int }

func (d erFireDefinition) ID() int                   { return d.id }
func (d erFireDefinition) Name() string              { return "Fire" }
func (d erFireDefinition) SizeX() int                { return 1 }
func (d erFireDefinition) SizeY() int                { return 1 }
func (d erFireDefinition) BlockingMask() int         { return 0 }
func (d erFireDefinition) Interactions() []string    { return nil }
func (d erFireDefinition) IsClippedDecoration() bool { return false }

type erObjectManager struct{ p132ObjectManager }

func (m erObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	if id == 9999 {
		return erFireDefinition{id: id}
	}
	return nil
}

func erFixture(t *testing.T) (*p132Fixture, *eadgarsRuse) {
	t.Helper()
	var e *eadgarsRuse
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		registerDruidic(rt, api)
		registerTrollStronghold(rt, api)
		e = registerEadgarsRuse(rt, api)
		api.OnCustomEvent("npc-drops:roll-table", func(payload any) {
			if request, ok := payload.(*npcdrops.RollTableEvent); ok {
				request.Drops = append(request.Drops,
					npcdrops.Drop{ItemID: 249, Amount: 1})
				request.Answered = true
			}
		})
	})
	f.hub.SetObjectManager(erObjectManager{p132ObjectManager{f: f}})
	return f, e
}

func erLine(e *eadgarsRuse, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	e.handleLine(event)
	return event
}

func erObject(e *eadgarsRuse, p *game.Player, objectID int) *plugins.ObjectInteractionEvent {
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objectID, ClickType: 1,
		Location: game.Location{X: 2800, Y: 3600, Z: 0},
	}
	e.handleObject(event)
	return event
}

func erQualify(f *p132Fixture, p *game.Player) {
	f.rt.questByKey("druidic_ritual").SetStage(p, erDruidicComplete)
	f.rt.questByKey("troll_stronghold").SetStage(p, erTrollComplete)
	p.Skills().SetMaxLevels(game.SkillHerblore, erHerbloreLevel, false)
	p.Skills().SetCurrentLevels(game.SkillHerblore, erHerbloreLevel)
}

func TestEadgarsRuseGatesAndConditions(t *testing.T) {
	f, e := erFixture(t)
	if e.quest.Key() != "eadgars_ruse" || e.quest.Def().VarpID != erVarpID ||
		e.quest.Def().QuestPoints != 1 {
		t.Fatalf("def = %+v", e.quest.Def())
	}
	p, sess := newTestPlayer("erGate")

	// Sanfew is Druidic Ritual's until that is finished;
	// Eadgar is Troll Stronghold's before this quest.
	if got := p132Variant(e.selectVariant, p, erSanfewID); got != "" {
		t.Fatalf("sanfew before druidic = %q, want none", got)
	}
	if got := p132Variant(e.selectVariant, p, erEadgarID); got != "" {
		t.Fatalf("eadgar before start = %q, want none", got)
	}
	cond := func(text string) (bool, bool) {
		return p132Condition(e.answerCondition, p, erSanfewID, text, "")
	}
	if got, ok := cond("If the player doesn't have the requirements for Eadgar's Ruse:"); !ok || !got {
		t.Fatalf("missing-req condition = %v,%v, want true,true", got, ok)
	}
	// Start hook refuses under 31 Herblore (max level).
	erQualify(f, p)
	p.Skills().SetMaxLevels(game.SkillHerblore, 30, false)
	e.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: erSanfewID, Hook: erStartHook})
	p86Stage(t, e.quest, p, 0, "under-level start")
	if !sess.hasMessage("You need a Herblore level of at least 31 to start this quest.") {
		t.Fatalf("herblore refusal missing: %v", sess.messages)
	}
	// Base requirements met, Herblore short: the
	// except-herblore branch; boosted current counts for
	// the prose gate but not the start hook.
	p.Skills().SetCurrentLevels(game.SkillHerblore, 31)
	if got, ok := cond("If the player has the requirements for Eadgar's Ruse except Herblore:"); !ok || got {
		t.Fatalf("except-herblore with boosted current = %v,%v, want false,true", got, ok)
	}
	if got, ok := cond("If the player has boosted Herblore:"); !ok || !got {
		t.Fatalf("boosted condition = %v,%v, want true,true", got, ok)
	}
	p.Skills().SetMaxLevels(game.SkillHerblore, 31, false)
	if got, ok := cond("If the player has the requirements for Eadgar's Ruse:"); !ok || !got {
		t.Fatalf("has-req condition = %v,%v, want true,true", got, ok)
	}
	if got := p132Variant(e.selectVariant, p, erSanfewID); got != "getting-started-talking-to-sanfew" {
		t.Fatalf("sanfew start variant = %q", got)
	}
	e.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: erSanfewID, Hook: erStartHook})
	p86Stage(t, e.quest, p, erStageStarted, "start")
	if sess.varpState[erVarpID] != erStageStarted {
		t.Fatalf("varp = %d, want %d", sess.varpState[erVarpID], erStageStarted)
	}
	// Conditions from other pages / NPCs are not ours.
	other := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: erSanfewID,
			Pages: []plugins.NpcDialoguePage{{Page: "Sanfew"}},
		},
		Text: "If the player has the requirements for Eadgar's Ruse:",
	}
	if e.answerCondition(other) != nil {
		t.Fatal("answered a condition from another page")
	}
	if got, ok := p132Condition(e.answerCondition, p, 9999,
		"If the player has the requirements for Eadgar's Ruse:", ""); ok {
		t.Fatalf("answered for a foreign NPC: %v", got)
	}
	if !p132JournalHas(e.journal(p, e.quest, 0, nil), "Level 31 Herblore") {
		t.Fatal("stage 0 journal lacks the Herblore requirement")
	}
	// Parroty Pete and guards always play their variants.
	if got := p132Variant(e.selectVariant, p, erParrotyPeteID); got != "visiting-ardougne-talking-to-parroty-pete" {
		t.Fatalf("pete variant = %q", got)
	}
	if got := p132Variant(e.selectVariant, p, 4150); got != "getting-the-goutweed-being-caught-by-a-goutweed-guard-troll" {
		t.Fatalf("guard variant = %q", got)
	}
}

func TestEadgarsRusePlaythrough(t *testing.T) {
	f, e := erFixture(t)
	p, sess := newTestPlayer("erPlay")
	erQualify(f, p)
	e.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: erSanfewID, Hook: erStartHook})

	// Eadgar's goutweed advice, then Burntmeat wants a
	// human (stage 25: Eadgar was asked first).
	if got := p132Variant(e.selectVariant, p, erEadgarID); got != "finding-eadgar-taking-to-eadgar-before-talking-to-burntmeat" {
		t.Fatalf("eadgar early variant = %q", got)
	}
	erLine(e, p, erEadgarID, "Goutweed is used as an ingredient in troll cooking, you know.")
	p86Stage(t, e.quest, p, erStageToldAboutCook, "told about cook")
	if got := p132Variant(e.selectVariant, p, erBurntmeatID); got != "finding-eadgar-talking-to-burntmeat" {
		t.Fatalf("burntmeat variant = %q", got)
	}
	erLine(e, p, erBurntmeatID, "Right. I'll just...go fetch that for you then. Bye!")
	p86Stage(t, e.quest, p, erStageCookSecond, "cook wants human")
	if got, ok := p132Condition(e.answerCondition, p, erEadgarID,
		"If the player talked to Eadgar before talking to Burntmeat:", ""); !ok || !got {
		t.Fatalf("talked-first condition = %v,%v", got, ok)
	}

	// Eadgar wants a parrot from the zoo.
	erLine(e, p, erEadgarID, "At the zoo, where else?")
	p86Stage(t, e.quest, p, erStageNeedsParrot, "needs parrot")

	// Parroty Pete's answers gate the alco-chunks.
	p81Give(p, erPineappleChunkID, 1)
	p81Give(p, 2015, 1) // vodka
	mix := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: erPineappleChunkID, UsedWithItemID: 2015}
	e.handleItemOnItem(mix)
	if !mix.Handled || !sess.hasMessage("Why would you want to do that?") {
		t.Fatal("alco-chunks made without Pete's answers")
	}
	e.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: erParrotyPeteID, Option: "When did you add it?"})
	e.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: erParrotyPeteID, Option: "What do you feed them?"})
	e.handleItemOnItem(mix)
	if !p81Has(p, erAlcoChunksID, 1) || p81Has(p, erPineappleChunkID, 1) {
		t.Fatal("alco-chunks not made")
	}
	// Hatch: alco-chunks catch the parrot (transcript
	// plays, receive action hands it over).
	hatch := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: erAviaryHatchID, ItemID: erAlcoChunksID}
	e.handleItemOnObject(hatch)
	if !hatch.Handled || p81Has(p, erAlcoChunksID, 1) {
		t.Fatal("alco-chunks not used on hatch")
	}
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "visiting-ardougne-using-alco-chunks-on-the-hatch" {
		t.Fatalf("hatch variant = %q", got)
	}
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: erParrotyPeteID, StepID: erReceiveParrotID})
	if !p81Has(p, erDrunkParrotID, 1) {
		t.Fatal("drunk parrot not received")
	}
	if got := p132Variant(e.selectVariant, p, erEadgarID); got != "preparing-the-fake-man-talking-to-eadgar-while-holding-the-parrot" {
		t.Fatalf("eadgar with parrot variant = %q", got)
	}
	erLine(e, p, erEadgarID, "That's the plan.")
	p86Stage(t, e.quest, p, erStagePlanExplained, "plan explained")

	// Hide the parrot under the rack; searching it plays
	// the parrot transcript.
	hide := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: erRackID, ItemID: erDrunkParrotID}
	e.handleItemOnObject(hide)
	if !hide.Handled || p81Has(p, erDrunkParrotID, 1) {
		t.Fatal("parrot not hidden")
	}
	p86Stage(t, e.quest, p, erStageParrotHidden, "parrot hidden")
	erObject(e, p, erRackID)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "preparing-the-fake-man-search-rack-after-putting-parrot-under-it" {
		t.Fatalf("rack search variant = %q", got)
	}
	erLine(e, p, erEadgarID, "I hid the parrot under the rack in the troll prison.")
	p86Stage(t, e.quest, p, erStageNeedsItems, "needs supplies")

	// Supplies in two trips: partial hand-in rewrites the
	// lines and consumes what is held.
	p81Give(p, 1511, 1) // logs
	p81Give(p, erRawChickenID, 2)
	held := erLine(e, p, erEadgarID, "I have [no/the] logs, [number] chickens...")
	if held.Text != "I have the logs, 2 chickens, no grain and no dirty clothes." {
		t.Fatalf("held-supplies line = %q", held.Text)
	}
	needed := erLine(e, p, erEadgarID, "You now need [no/the] logs...")
	if needed.Text != "You now need no logs, 3 chickens, 10 bundles of grain and the dirty clothes." {
		t.Fatalf("needed-supplies line = %q", needed.Text)
	}
	if e.suppliesReady(p) {
		t.Fatal("supplies ready after a partial hand-in")
	}
	// Tegid gives the dirty robe; laundry basket claimed
	// only while it is still needed.
	if got := p132Variant(e.selectVariant, p, erTegidID); got != "obtaining-the-robes-talking-to-tegid-about-the-robes" {
		t.Fatalf("tegid variant = %q", got)
	}
	erObject(e, p, erLaundryBasketID)
	if !sess.hasMessage("You search the laundry basket... It's full of dirty robes.") {
		t.Fatal("laundry basket message missing")
	}
	e.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: erTegidID, Option: "Sanfew won't be happy..."})
	if !p81Has(p, erDirtyRobeID, 1) {
		t.Fatal("dirty robe not given by Tegid")
	}
	p81Give(p, erRawChickenID, 3)
	p81Give(p, erGrainID, 10)
	if !e.suppliesReady(p) {
		t.Fatal("supplies not ready with everything held")
	}
	erLine(e, p, erEadgarID, "I have [no/the] logs...")
	erLine(e, p, erEadgarID, "Okay, I'll be back with that soon.")
	p86Stage(t, e.quest, p, erStageNeedsPotion, "needs potion")

	// Truth potion chain: thistle pick, dry, grind, mix.
	pick := &plugins.NpcInteractionEvent{Player: p, NpcID: erThistleID, ClickType: 1}
	if !e.handleNpcInteraction(pick) || !p81Has(p, erTrollThistleID, 1) {
		t.Fatal("thistle not picked")
	}
	p81Give(p, erRanarrUnfID, 1)
	early := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: erTrollThistleID, UsedWithItemID: erRanarrUnfID}
	e.handleItemOnItem(early)
	if !sess.hasMessage("I need to dry it over a fire first.") {
		t.Fatal("undried thistle refusal missing")
	}
	dry := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 9999, ItemID: erTrollThistleID}
	e.handleItemOnObject(dry)
	if !dry.Handled || !p81Has(p, erDriedThistleID, 1) {
		t.Fatal("thistle not dried over fire")
	}
	p81Give(p, erPestleMortarID, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: erDriedThistleID, UsedWithItemID: erPestleMortarID})
	if !p81Has(p, erGroundThistleID, 1) {
		t.Fatal("thistle not ground")
	}
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: erGroundThistleID, UsedWithItemID: erRanarrUnfID})
	if !p81Has(p, erTrollPotionID, 1) {
		t.Fatal("troll potion not made")
	}
	if got := p132Variant(e.selectVariant, p, erEadgarID); got != "returning-to-eadgar-with-supplies-talking-to-eadgar-with-the-troll-potion" {
		t.Fatalf("eadgar with potion variant = %q", got)
	}
	erLine(e, p, erEadgarID, "I've got the troll truth potion.")
	p86Stage(t, e.quest, p, erStageNeedsParrotBk, "needs parrot back")
	if p81Has(p, erTrollPotionID, 1) {
		t.Fatal("potion not handed over")
	}
	// Stage 85 has no Eadgar variant (transcript gap).
	if got := p132Variant(e.selectVariant, p, erEadgarID); got != "" {
		t.Fatalf("stage 85 eadgar variant = %q, want none", got)
	}

	// Fetch the parrot, swap it for the fake man.
	erObject(e, p, erRackID)
	p86Stage(t, e.quest, p, erStageGotParrotBack, "parrot retrieved")
	if !p81Has(p, erDrunkParrotID, 1) {
		t.Fatal("parrot not retrieved from rack")
	}
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: erEadgarID, StepID: erReceiveFakeManID})
	p86Stage(t, e.quest, p, erStageGotFakeMan, "fake man held")
	if p81Has(p, erDrunkParrotID, 1) || !p81Has(p, erFakeManID, 1) {
		t.Fatal("parrot/fake-man swap failed")
	}
	// Lost fake man is replaced by the condition branch.
	p81Delete(p, erFakeManID, 1)
	e.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: erEadgarID, StepID: erLostFakeManCond})
	if !p81Has(p, erFakeManID, 1) {
		t.Fatal("lost fake man not replaced")
	}

	// Fake man on Burntmeat, then the burnt meat reward.
	useFake := &plugins.PluginItemOnNpcEvent{
		Player: p, ItemID: erFakeManID, NpcID: erBurntmeatID}
	e.handleItemOnNpc(useFake)
	if !useFake.Handled {
		t.Fatal("fake man on Burntmeat unclaimed")
	}
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "returning-to-eadgar-with-supplies-talking-to-burntmeat-while-holding-the-fake-man" {
		t.Fatalf("burntmeat fake-man variant = %q", got)
	}
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: erBurntmeatID, StepID: erGiveFakeManID})
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: erBurntmeatID, StepID: erReceiveBurntID})
	p86Stage(t, e.quest, p, erStageGotBurntMeat, "burnt meat")
	if p81Has(p, erFakeManID, 1) || !p81Has(p, erBurntMeatID, 1) {
		t.Fatal("fake man / burnt meat swap failed")
	}

	// Storeroom: key from the drawers, unlock, goutweed.
	door := erObject(e, p, erStoreroomDoorID)
	if !door.Handled || !sess.hasMessage("You need to find the right key to open this door.") {
		t.Fatal("locked door refusal missing")
	}
	erObject(e, p, erKitchenDrawersID)
	if !p81Has(p, erStoreroomKeyID, 1) {
		t.Fatal("storeroom key not found")
	}
	erObject(e, p, erStoreroomDoorID)
	p86Stage(t, e.quest, p, erStageStoreroomOpen, "storeroom open")
	if p81Has(p, erStoreroomKeyID, 1) {
		t.Fatal("key not consumed")
	}
	// Unlocked door falls through to the Doors plugin.
	if erObject(e, p, erStoreroomDoorID).Handled {
		t.Fatal("unlocked door still claimed by the quest")
	}
	erObject(e, p, erGoutweedCrateID)
	if !p81Has(p, erGoutweedID, 1) {
		t.Fatal("goutweed not taken")
	}
	if got := p132Variant(e.selectVariant, p, erSanfewID); got != "getting-the-goutweed-talking-to-sanfew-after-getting-goutweed" {
		t.Fatalf("sanfew goutweed variant = %q", got)
	}

	// Hand-in completes: XP, QP, journal.
	xpBefore := p.Skills().Experience(game.SkillHerblore)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: erSanfewID, StepID: erCompleteActionID}
	e.handleAction(complete)
	if !complete.Handled || !complete.End || !e.quest.IsComplete(p) {
		t.Fatal("quest not completed")
	}
	if p81Has(p, erGoutweedID, 1) {
		t.Fatal("goutweed not handed in")
	}
	if got := p.Skills().Experience(game.SkillHerblore) - xpBefore; got != erTruthPotionXP {
		t.Fatalf("herblore xp = %d, want %d", got, erTruthPotionXP)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if sess.varpState[erVarpID] != erStageComplete {
		t.Fatalf("varp = %d, want %d", sess.varpState[erVarpID], erStageComplete)
	}
	lines := e.journal(p, e.quest, erStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestEadgarsRuseExchangeAndMenuGuard(t *testing.T) {
	f, e := erFixture(t)
	p, sess := newTestPlayer("erExchange")
	erQualify(f, p)
	e.quest.SetStage(p, erStageComplete)

	// Guarded Sanfew options replace the unguarded trade.
	f.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page != "Sanfew" {
			return nil
		}
		return &definition.TranscriptRecord{
			Variants: map[string][]definition.DialogueStep{
				erSanfewVariant: {{
					Type: "choice",
					Options: []definition.DialogueOptionStep{
						{Text: erGoutweedOption, Condition: "With goutweed in your inventory:"},
						{Text: "Never mind.", Condition: "Without goutweed in your inventory:"},
					},
				}},
			},
		}
	}
	menu := &game.NpcDialogueMenuEvent{
		Player: p, NPCID: erSanfewID,
		Options: []definition.DialogueOptionStep{
			{Text: "Hello."},
			{Text: erGoutweedOption},
			{Text: "Bye."},
		},
	}
	e.guardGoutweedOption(menu)
	if len(menu.Options) != 4 || menu.Options[1].Condition == "" ||
		menu.Options[2].Condition == "" {
		t.Fatalf("guarded menu = %+v", menu.Options)
	}

	// Exchange rolls the herb table and swaps the goutweed.
	p81Give(p, erGoutweedID, 1)
	e.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: erSanfewID, Option: erGoutweedOption})
	if p81Has(p, erGoutweedID, 1) || !p81Has(p, 249, 1) {
		t.Fatal("goutweed not exchanged for the rolled herb")
	}
	// Without goutweed the choice does nothing.
	e.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: erSanfewID, Option: erGoutweedOption})
	if got := erCount(p, 249); got != 1 {
		t.Fatalf("herbs = %d, want 1", got)
	}

	// Stew, parrot release, and the early potion refusals.
	stew := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: erTrollStewID, ItemID: 1511}
	e.handleItemOnObject(stew)
	if !stew.Handled || !sess.hasMessage("You decide to leave Eadgar's stew alone.") {
		t.Fatal("stew not refused")
	}
	p81Give(p, erDrunkParrotID, 1)
	if !e.releaseDrunkParrot(&plugins.PluginItemActionEvent{
		Player: p, ItemID: erDrunkParrotID}) {
		t.Fatal("parrot release unclaimed")
	}
	if p81Has(p, erDrunkParrotID, 1) ||
		!sess.hasMessage("You release the parrot, and it flies away.") {
		t.Fatal("parrot not released")
	}
	p2, sess2 := newTestPlayer("erEarlyPotion")
	p81Give(p2, erGroundThistleID, 1)
	p81Give(p2, erRanarrUnfID, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItemID: erGroundThistleID, UsedWithItemID: erRanarrUnfID})
	if p81Has(p2, erTrollPotionID, 1) ||
		!sess2.hasMessage("Hmmm...perhaps I shouldn't try and mix these together. It might have unpredictable results...") {
		t.Fatal("early potion mix not refused")
	}
	// Login just refreshes the quest list (no varbits of
	// its own beyond the runtime's varp replay).
	e.handleLogin(&plugins.PlayerLoginEvent{Player: p})
}
