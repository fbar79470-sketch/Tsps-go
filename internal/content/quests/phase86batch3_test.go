package quests

// Phase 86 batch 3 tests: Murder Mystery, Family Crest,
// Fight Arena, Clock Tower, Tribal Totem — start gates,
// stage progression, completion and rewards, journals,
// and each quest's bespoke leg (evidence/fingerprints/
// poison proof; fish/jewellery/Chronozon/gauntlets;
// armour chest/brew/arena boss chain/jail; cogs/trough/
// levers; label crate/combination door/trapped stairs/
// chest).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p86b3Variant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice, p *game.Player, npcID int) string {
	return p86Variant(selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
}

func p86b3Object(p *game.Player, objectID int, loc game.Location, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, Object: game.NewGameObject(objectID, loc, 10, 0, nil),
		Definition: bkfObjectDef{id: objectID, interactions: []string{option}},
		ObjectID:   objectID, ClickType: 1, Option: option, HasOption: true,
		Location: loc,
	}
}

func p86b3CountMessages(s *fakeSession, want string) int {
	count := 0
	for _, message := range s.messages {
		if message == want {
			count++
		}
	}
	return count
}

// ---- Murder Mystery ----

func TestMurderMysteryFlow(t *testing.T) {
	h := newHarness(t)
	m := &murderMystery{rt: h.rt, api: h.rt.api,
		quest: h.rt.questByKey("murder_mystery")}
	if m.quest == nil {
		t.Fatal("murder_mystery not registered")
	}
	p, session := newTestPlayer("murderflow")
	variant := func(npcID int) string {
		return p86b3Variant(m.selectVariant, p, npcID)
	}
	if got := variant(murderGuardID); got != "getting-started-talking-to-guard" {
		t.Fatalf("guard variant = %s", got)
	}
	if got := variant(4220); got != "before-starting-talking-to-anna-carol-mary-or-elizabeth" {
		t.Fatalf("Anna before variant = %s", got)
	}
	if got := variant(murderDonovanID); got != "before-starting-talking-to-donovan" {
		t.Fatalf("Donovan before variant = %s", got)
	}
	if got := variant(murderGossipID); got != "" {
		t.Fatalf("Gossip before variant = %s, want none", got)
	}
	if !p85JournalHas(murderJournal(p, m.quest, 0, nil), "Sinclair Mansion") {
		t.Fatal("journal at stage 0")
	}

	// Investigation is refused before the guard's say-so.
	blocked := p86b3Object(p, 26123, game.Location{X: 2740, Y: 3570}, "Investigate")
	m.handleObject(blocked)
	if !session.hasMessage("You need the guard's permission to investigate.") {
		t.Fatal("pre-start investigation not refused")
	}

	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: murderGuardMansionID, Hook: murderStartHook,
	})
	p86Stage(t, m.quest, p, murderStageStarted, "start hook")
	murdererID := p81Attr(p, murdererAttr)
	if murdererID < 1 || murdererID > 6 {
		t.Fatalf("murderer attr = %d", murdererID)
	}
	if session.varpState[murdererVarp] != murdererID {
		t.Fatalf("murderer varp = %d, want %d",
			session.varpState[murdererVarp], murdererID)
	}
	suspect := m.murdererOf(p)
	other := murderSuspects[murdererID%6]

	// Mansion ids play the page explicitly.
	var captured *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		captured = req
	}
	if !m.handleTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 6195, Action: "Talk-to",
	}) {
		t.Fatal("mansion Anna talk not claimed")
	}
	if captured == nil || captured.VariantPage != murderPage ||
		captured.Variant != "questioning-the-inhabitants-talking-to-anna" {
		t.Fatalf("mansion transcript = %+v", captured)
	}

	// Thread from the smashed window; breaking it is refused.
	breakEv := p86b3Object(p, 26110, game.Location{}, "Break")
	m.handleObject(breakEv)
	if !breakEv.Handled ||
		!session.hasMessage("You don't want to damage evidence!") {
		t.Fatal("window break not refused")
	}
	m.handleObject(p86b3Object(p, 26123, game.Location{}, "Investigate"))
	if !p81Has(p, suspect.thread, 1) ||
		p81Attr(p, murderEvidenceAttr)&murderEvidenceThread == 0 {
		t.Fatal("thread evidence not gathered")
	}
	// Guard-dog gate clue.
	m.handleObject(p86b3Object(p, 2664, game.Location{}, "Open"))
	if !session.hasMessage("As you approach the gate the guard dog starts barking loudly at you. There is no way an intruder could have committed the murder. It must have been someone the dog knew to get past it quietly.") {
		t.Fatal("gate clue missing")
	}

	// Silver belongings, flour and flypaper.
	m.handleObject(p86b3Object(p, suspect.barrelIDs[0], game.Location{}, "Search"))
	m.handleObject(p86b3Object(p, other.barrelIDs[1], game.Location{}, "Search"))
	if !p81Has(p, suspect.original, 1) || !p81Has(p, other.original, 1) {
		t.Fatal("silver belongings not found")
	}
	p85Give(p, murderPotItemID, 1)
	m.handleObject(p86b3Object(p, murderFlourBarrelObjectID, game.Location{}, "Search"))
	if !p81Has(p, murderPotOfFlourItemID, 1) {
		t.Fatal("flour not taken")
	}
	m.handleObject(p86b3Object(p, murderFlypaperSacksObjectID, game.Location{}, "Search"))
	if !p81Has(p, murderFlypaperItemID, 1) {
		t.Fatal("flypaper not taken")
	}

	recipe := func(a, b int) {
		ev := &plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: a, UsedWithItemID: b,
		}
		m.handleItemOnItem(ev)
		if !ev.Handled {
			t.Fatalf("recipe %d on %d not handled", a, b)
		}
	}
	// Dagger prints first, then the wrong suspect clears.
	p85Give(p, murderDaggerItemID, 1)
	recipe(murderPotOfFlourItemID, murderDaggerItemID)
	if !p81Has(p, murderDustedDaggerID, 1) || !p81Has(p, murderPotItemID, 1) {
		t.Fatal("dagger not dusted")
	}
	recipe(murderFlypaperItemID, murderDustedDaggerID)
	if !p81Has(p, murderUnknownPrintID, 1) || !p81Has(p, murderDaggerItemID, 1) {
		t.Fatal("unknown print not lifted")
	}
	dustAndLift := func(s murderSuspect) {
		p85Give(p, murderPotOfFlourItemID, 1)
		recipe(murderPotOfFlourItemID, s.original)
		if !p81Has(p, s.dusted, 1) {
			t.Fatalf("%s silver not dusted", s.name)
		}
		p85Give(p, murderFlypaperItemID, 1)
		recipe(murderFlypaperItemID, s.dusted)
		if !p81Has(p, s.print, 1) || !p81Has(p, s.original, 1) {
			t.Fatalf("%s print not lifted", s.name)
		}
	}
	dustAndLift(other)
	recipe(murderUnknownPrintID, other.print)
	if p81Has(p, other.print, 1) ||
		!session.hasMessage("The prints do not match. This clears "+other.name+".") {
		t.Fatal("wrong suspect not cleared")
	}
	dustAndLift(suspect)
	recipe(murderUnknownPrintID, suspect.print)
	if !p81Has(p, murderKillersPrintID, 1) ||
		p81Attr(p, murderEvidenceAttr)&murderEvidencePrints == 0 {
		t.Fatal("killer print evidence missing")
	}

	// Poison proof: salesman, alibi, untouched location.
	m.handlePoisonLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: murderPoisonSellerID,
		Text: "They all bought a bottle! In fact they bought the last of my supplies!",
	})
	if p81Attr(p, murderPoisonAttr) != murderPoisonSalesmanQ {
		t.Fatal("salesman questioning not recorded")
	}
	if got := variant(suspect.npcID); !strings.HasSuffix(got,
		"after-learning-about-the-poison") {
		t.Fatalf("suspect poison variant = %s", got)
	}
	m.handlePoisonLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: suspect.npcID,
		Text: "I used it to " + suspect.alibiEnd,
	})
	if p81Attr(p, murderPoisonAttr) != murderPoisonMurdererQ {
		t.Fatal("alibi not recorded")
	}
	m.handleObject(p86b3Object(p, other.poisonLocID, game.Location{}, "Investigate"))
	if !session.hasMessage("The " + other.poisonTarget +
		" shows clear traces of recently used poison.") {
		t.Fatal("other poison location traces missing")
	}
	m.handleObject(p86b3Object(p, suspect.poisonLocID, game.Location{}, "Investigate"))
	if p81Attr(p, murderPoisonAttr) != murderPoisonChecked ||
		!m.conclusiveEvidence(p) {
		t.Fatal("poison proof incomplete")
	}
	if got := variant(murderGuardID); got !=
		"presenting-the-evidence-talking-to-the-guard-with-all-evidence" {
		t.Fatalf("guard all-evidence variant = %s", got)
	}
	for _, text := range []string{
		"If the player has the thread evidence:",
		"If the player has poison evidence:",
		"If the player has fingerprint evidence:",
		"If " + suspect.name + " is the murderer:",
	} {
		answer := m.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: murderGuardID,
			},
			Text: text,
		})
		if answer == nil || !*answer {
			t.Fatalf("condition %q not answered true", text)
		}
	}
	if !p85JournalHas(murderJournal(p, m.quest, 1, nil),
		"<str>I proved one family member lied") {
		t.Fatal("journal poison line not struck")
	}

	// Completion: 2,000 coins, Crafting XP, evidence taken.
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: murderGuardID, StepID: murderCompleteAction,
	})
	p86Stage(t, m.quest, p, murderStageComplete, "completion")
	if got := p.Inventory().GetAmount(coinsItemID); got != 2000 {
		t.Fatalf("coins = %d, want 2000", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 1406 {
		t.Fatalf("Crafting XP = %d, want 1406", got)
	}
	if p81Has(p, suspect.thread, 1) || p81Has(p, murderKillersPrintID, 1) ||
		p81Has(p, murderDaggerItemID, 1) || p81Has(p, suspect.original, 1) {
		t.Fatal("evidence not confiscated")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 3 {
		t.Fatalf("quest points = %d, want 3", got)
	}
	if p81Attr(p, murdererAttr) != 0 || session.varpState[murdererVarp] != 0 {
		t.Fatal("murderer state not cleared")
	}
	if !p85JournalHas(murderJournal(p, m.quest, 2, nil), "Quest complete!") {
		t.Fatal("complete journal")
	}
}

// ---- Family Crest ----

func TestFamilyCrestFlow(t *testing.T) {
	h := newHarness(t)
	f := &familyCrest{rt: h.rt, api: h.rt.api,
		quest:    h.rt.questByKey("family_crest"),
		weakened: map[*game.Player]map[string]bool{}}
	if f.quest == nil {
		t.Fatal("family_crest not registered")
	}
	p, session := newTestPlayer("familyflow")
	variant := func(npcID int) string {
		return p86b3Variant(f.selectVariant, p, npcID)
	}
	if got := variant(4984); got != "Family Crest/starting-off-dimintheis" {
		t.Fatalf("Dimintheis variant = %s", got)
	}
	if got := variant(4317); got != "" {
		t.Fatalf("Caleb pre-start variant = %s, want none", got)
	}
	if !p85JournalHas(familyJournal(p, f.quest, 0, nil), "level 59 Magic") {
		t.Fatal("journal at stage 0")
	}

	// Start gate: all four skills named.
	f.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4984, Hook: familyStartHook,
	})
	p86Stage(t, f.quest, p, 0, "skill gate")
	for _, want := range []string{
		"You need a Magic level of at least 59 to start this quest.",
		"You need a Mining level of at least 40 to start this quest.",
		"You need a Smithing level of at least 40 to start this quest.",
		"You need a Crafting level of at least 40 to start this quest.",
	} {
		if !session.hasMessage(want) {
			t.Fatalf("missing gate message %q", want)
		}
	}
	p.Skills().SetMaxLevel(game.SkillMagic, 59)
	p.Skills().SetMaxLevel(game.SkillMining, 40)
	p.Skills().SetMaxLevel(game.SkillSmithing, 40)
	p.Skills().SetMaxLevel(game.SkillCrafting, 40)
	p.Skills().SetCurrentLevel(game.SkillMining, 40, true)
	f.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4984, Hook: familyStartHook,
	})
	p86Stage(t, f.quest, p, familyStageDimintheis, "start")

	choice := func(npcID int, option string) {
		f.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: npcID, Option: option,
		})
	}
	action := func(npcID int, stepID string) *game.NpcDialogueActionEvent {
		ev := &game.NpcDialogueActionEvent{
			Player: p, NPCID: npcID, StepID: stepID,
		}
		f.handleAction(ev)
		return ev
	}
	choice(4317, "Ok, I will get those for you.")
	p86Stage(t, f.quest, p, familyStageCaleb, "Caleb fish task")
	for _, fish := range familyFishIDs {
		p85Give(p, fish, 1)
	}
	action(4317, familyCalebFishMessageID)
	p86Stage(t, f.quest, p, familyStageCalebPiece, "fish exchange")
	if !p81Has(p, familyCalebCrestID, 1) {
		t.Fatal("Caleb crest piece missing")
	}
	choice(4317, "What happened to the rest of it?")
	p86Stage(t, f.quest, p, familyStageSeekingAvan, "brothers")
	choice(familyGemTraderNPCID, "Avan Fitzharmon")
	p86Stage(t, f.quest, p, familyStageGemTrader, "gem trader")
	choice(385, "I'm looking for a man named Avan.")
	p86Stage(t, f.quest, p, familyStageAvan, "Avan")
	choice(familyBootNPCID, "Tell me about the high quality gold.")
	p86Stage(t, f.quest, p, familyStageBoot, "Boot")

	// Perfect gold: pickaxe seam answered by a stand-in.
	origEmit := h.rt.emit
	h.rt.emit = func(name string, payload any) {
		if req, ok := payload.(*mining.BestPickaxeRequest); ok {
			req.Pickaxe = &mining.Pickaxe{ID: 1265}
			return
		}
		origEmit(name, payload)
	}
	rock := p86b3Object(p, familyGoldRocksObjectID,
		game.Location{X: 2700, Y: 9700, Z: 0}, "Mine")
	f.handleObject(rock)
	h.rt.emit = origEmit
	if !rock.Handled || !p81Has(p, familyPerfectGoldOreID, 1) {
		t.Fatal("perfect gold not mined")
	}

	p85Give(p, familyPerfectRingID, 1)
	p85Give(p, familyPerfectNecklaceID, 1)
	if got := variant(386); !strings.Contains(got, "has-the-jewellery") {
		t.Fatalf("Avan jewellery variant = %s", got)
	}
	action(386, familyAvanJewelleryID)
	p86Stage(t, f.quest, p, familyStageAvanPiece, "jewellery exchange")
	if !p81Has(p, familyAvanCrestID, 1) {
		t.Fatal("Avan crest piece missing")
	}
	action(5443, familyJohnathonIntroID)
	p86Stage(t, f.quest, p, familyStageJohnathon, "Johnathon intro")
	cure := &plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 5443, ItemID: 2446,
	}
	p85Give(p, 2446, 1)
	f.handleItemOnNpc(cure)
	p86Stage(t, f.quest, p, familyStageCured, "cure")
	if p81Has(p, 2446, 1) {
		t.Fatal("antipoison not consumed")
	}

	// Chronozon: three Blasts, still unkillable; fourth
	// lets him die and drops the third piece.
	chronozon := game.NewNPC(familyChronozonNPCID,
		game.Location{X: 2910, Y: 9810, Z: 0})
	chronozon.SetRegistered(true)
	_ = p.GetCombat()
	_ = chronozon.GetCombat()
	blast := func(spellID int) {
		pending := game.NewPendingHit(&p.Mobile, &chronozon.Mobile, nil, 0)
		pending.SetSpell(&p85FakeSpell{id: spellID})
		f.handleChronozonHit(&plugins.CombatHitDamageEvent{
			Attacker: &p.Mobile, Target: &chronozon.Mobile,
			CombatType: plugins.CombatTypeMagic, Hit: pending,
			Damage: game.NewHitDamage(10, game.HitMaskRed), Accurate: true,
		})
	}
	blast(1172)
	blast(1172) // duplicate element: no second message
	blast(1175)
	blast(1177)
	if got := p86b3CountMessages(session, "Chronozon weakens..."); got != 3 {
		t.Fatalf("weakening messages = %d, want 3", got)
	}
	chronozon.GetCombat().AddDamage(&p.Mobile, 50)
	chronozon.SetHitpoints(1)
	before := &plugins.NpcBeforeDeathEvent{NPC: chronozon}
	f.keepChronozonUp(before)
	if !before.PreventDeath {
		t.Fatal("Chronozon died before all four Blasts")
	}
	if chronozon.CurrentHitpoints() != chronozon.Definition().Hitpoints() {
		t.Fatalf("Chronozon HP = %d, want full %d",
			chronozon.CurrentHitpoints(), chronozon.Definition().Hitpoints())
	}
	blast(1181)
	chronozon.GetCombat().AddDamage(&p.Mobile, 50)
	before = &plugins.NpcBeforeDeathEvent{NPC: chronozon}
	f.keepChronozonUp(before)
	if before.PreventDeath {
		t.Fatal("Chronozon kept up after all four Blasts")
	}
	f.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: chronozon, NpcID: familyChronozonNPCID,
	})
	if !p81Has(p, familyJohnathonCrestID, 1) {
		t.Fatal("Johnathon crest piece missing")
	}

	// Assembly and completion.
	assemble := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: familyCalebCrestID,
		UsedWithItemID: familyAvanCrestID,
	}
	f.handleItemOnItem(assemble)
	if !assemble.Handled || !p81Has(p, familyCrestItemID, 1) {
		t.Fatal("crest not assembled")
	}
	if got := variant(4984); got !=
		"Family Crest/the-crest-reassembled-talking-to-dimintheis" {
		t.Fatalf("Dimintheis reassembled variant = %s", got)
	}
	action(4984, familyCompleteActionID)
	p86Stage(t, f.quest, p, familyStageComplete, "completion")
	if p81Has(p, familyCrestItemID, 1) ||
		!p81Has(p, familySteelGauntletsID, 1) {
		t.Fatal("crest/gauntlets reward wrong")
	}
	for _, skill := range []int{
		game.SkillMining, game.SkillSmithing, game.SkillCrafting,
	} {
		if got := p.Skills().Experience(skill); got != 2000 {
			t.Fatalf("skill %d XP = %d, want 2000", skill, got)
		}
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}

	// Gauntlets: free first imbue, paid change, refusal.
	if got := variant(4317); got !=
		"Family Crest/post-quest-dialogue-talking-to-caleb-after-the-quest" {
		t.Fatalf("Caleb post-quest variant = %s", got)
	}
	action(4317, "MOcYDq")
	if !p81Has(p, familyCookingGauntletsID, 1) ||
		p81Has(p, familySteelGauntletsID, 1) {
		t.Fatal("free imbue failed")
	}
	refused := action(386, "aGBezT")
	if !refused.Handled || !refused.End ||
		!session.hasMessage("You need 25,000 coins to change your gauntlets.") {
		t.Fatal("paid imbue without coins not refused")
	}
	p85Give(p, coinsItemID, familyGauntletCost)
	action(386, "aGBezT")
	if !p81Has(p, familyGoldsmithGauntlets, 1) ||
		p.Inventory().GetAmount(coinsItemID) != 0 {
		t.Fatal("paid imbue failed")
	}
	if !p85JournalHas(familyJournal(p, f.quest, 11, nil), "QUEST COMPLETE!") {
		t.Fatal("complete journal")
	}
}

// ---- Fight Arena ----

func TestFightArenaFlow(t *testing.T) {
	h := newHarness(t)
	f := &fightArena{rt: h.rt, api: h.rt.api,
		quest:   h.rt.questByKey("fight_arena"),
		general: map[*game.Player]*game.NPC{},
		beast:   map[*game.Player]*game.NPC{}}
	if f.quest == nil {
		t.Fatal("fight_arena not registered")
	}
	p, session := newTestPlayer("fightflow")
	variant := func(npcID int) string {
		return p86b3Variant(f.selectVariant, p, npcID)
	}
	if got := variant(12029); got != "getting-started-talking-to-lady-servil" {
		t.Fatalf("Lady Servil variant = %s", got)
	}
	if !p85JournalHas(fightJournal(p, f.quest, 0, nil), "no requirements") {
		t.Fatal("journal at stage 0")
	}
	// Armour chest locked before starting; arena door too.
	f.handleObject(p86b3Object(p, fightArmourChestObjectID, game.Location{}, "Search"))
	if !session.hasMessage("The chest is securely locked.") {
		t.Fatal("chest not locked pre-start")
	}
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: fightArenaDoorObjectID,
		Definition: bkfObjectDef{id: fightArenaDoorObjectID,
			interactions: []string{"Open"}},
		Location: fightArenaDoorTile, ClickType: 1,
	}
	f.handleDoorToggle(door)
	if !door.Handled || !session.hasMessage("The door is securely locked.") {
		t.Fatal("arena door not locked pre-fight")
	}

	f.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 12029, Hook: fightStartHook,
	})
	p86Stage(t, f.quest, p, fightStageStarted, "start")
	f.handleObject(p86b3Object(p, fightArmourChestObjectID, game.Location{}, "Search"))
	p86Stage(t, f.quest, p, fightStageArmour, "armour chest")
	if !fightHasHelmet(p) || !fightHasArmour(p) {
		t.Fatal("Khazard armour not stolen")
	}
	if got := variant(fightHeadGuardNPCID); !strings.Contains(got,
		"without-khazard-armour-equipped") {
		t.Fatalf("head guard unarmoured variant = %s", got)
	}
	p.Equipment().Set(game.HeadSlot, game.NewItem(fightKhazardHelmetID, 1))
	p.Equipment().Set(game.BodySlot, game.NewItem(fightKhazardArmourID, 1))
	p81Delete(p, fightKhazardHelmetID, 1)
	p81Delete(p, fightKhazardArmourID, 1)
	if got := variant(fightHeadGuardNPCID); got !=
		"entering-the-arena-talking-to-the-head-guard-with-khazard-armour-equipped" {
		t.Fatalf("head guard armoured variant = %s", got)
	}
	p86Stage(t, f.quest, p, fightStageToldBrew, "told of brew")

	// Barman branch plays directly; brew costs 5 coins.
	var captured *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		captured = req
	}
	if !f.handleBarmanTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: fightKhazardBarmanNPCID, Action: "Talk-to",
	}) {
		t.Fatal("barman talk not claimed")
	}
	if captured == nil || captured.VariantPage != fightPage ||
		!strings.Contains(captured.Variant, "khazard-barman") {
		t.Fatalf("barman transcript = %+v", captured)
	}
	action := func(stepID, kind string) *game.NpcDialogueActionEvent {
		ev := &game.NpcDialogueActionEvent{
			Player: p, StepID: stepID, Kind: kind,
		}
		f.handleAction(ev)
		return ev
	}
	p85Give(p, coinsItemID, 5)
	action(fightBarmanBrewMessageID, "message")
	if !p81Has(p, fightKhaliBrewID, 1) ||
		p.Inventory().GetAmount(coinsItemID) != 0 {
		t.Fatal("Khali brew not bought")
	}
	action(fightHandBrewMessageID, "message")
	p86Stage(t, f.quest, p, fightStageGivenBrew, "brew handed over")
	if !p81Has(p, fightKhazardCellKeysID, 1) || p81Has(p, fightKhaliBrewID, 1) {
		t.Fatal("cell keys/brew wrong")
	}

	// Keys on Sammy's cell: cutscene steps sliced from 4.
	captured = nil
	f.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: fightSammyCellDoorObjectID,
		ItemID: fightKhazardCellKeysID,
	})
	if captured == nil || captured.Variant != fightSammyFreedVariant ||
		captured.Select == nil {
		t.Fatalf("Sammy freed transcript = %+v", captured)
	}
	steps := make([]definition.DialogueStep, 6)
	if got := captured.Select(steps); len(got) != 2 {
		t.Fatalf("sliced steps = %d, want 2", len(got))
	}

	// Arena chain: ogre -> jail -> scorpion -> Bouncer ->
	// Khazard -> Lady Servil.
	action(fightFollowIntoArenaID, "")
	p86Stage(t, f.quest, p, fightStageOgreFight, "ogre fight")
	if p.Location() != fightArenaTile {
		t.Fatalf("player at %v, want arena %v", p.Location(), fightArenaTile)
	}
	if beast := f.beast[p]; beast == nil ||
		beast.ContentID() != fightKhazardOgreSpawnID {
		t.Fatal("ogre not spawned")
	}
	// Arena door open once the fight has started.
	door.Handled = false
	f.handleDoorToggle(door)
	if door.Handled {
		t.Fatal("arena door still locked mid-fight")
	}
	death := func(npcID int) {
		f.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: game.NewNPC(npcID, fightArenaTile), NpcID: npcID,
		})
	}
	death(fightKhazardOgreSpawnID)
	p86Stage(t, f.quest, p, fightStageDefeatedOgre, "ogre defeated")
	captured = nil
	h.processTicks(fightKhazardSceneDelayTicks)
	if captured == nil ||
		captured.Variant != "the-battles-upon-killing-the-khazard-ogre" {
		t.Fatalf("ogre scene = %+v", captured)
	}
	action(fightOgreDefeatJailID, "")
	p86Stage(t, f.quest, p, fightStageJail, "jailed")
	if p.Location() != fightJailTile {
		t.Fatalf("player at %v, want jail %v", p.Location(), fightJailTile)
	}
	if got := variant(fightHengradNPCID); got !=
		"the-battles-talking-to-hengrad-in-the-jail-cell" {
		t.Fatalf("Hengrad jail variant = %s", got)
	}
	action(fightArenaTeleportID, "")
	if beast := f.beast[p]; beast == nil ||
		beast.ContentID() != fightKhazardScorpionSpawnID {
		t.Fatal("scorpion not spawned")
	}
	death(fightKhazardScorpionSpawnID)
	p86Stage(t, f.quest, p, fightStageDefeatedScorpion, "scorpion defeated")
	h.processTicks(fightKhazardSceneDelayTicks)
	if beast := f.beast[p]; beast == nil ||
		beast.ContentID() != fightBouncerSpawnID {
		t.Fatal("Bouncer not spawned after scorpion scene")
	}
	death(fightBouncerSpawnID)
	p86Stage(t, f.quest, p, fightStageDefeatedBouncer, "Bouncer defeated")
	h.processTicks(fightKhazardSceneDelayTicks)
	if got := variant(fightGeneralKhazardSpawnID); got !=
		"the-battles-upon-killing-bouncer" {
		t.Fatalf("Khazard post-Bouncer variant = %s", got)
	}
	action(fightKhazardAttacksID, "")
	p86Stage(t, f.quest, p, fightStageFreedServils, "Khazard attacks")
	if f.general[p] == nil {
		t.Fatal("General Khazard not spawned")
	}
	death(fightGeneralKhazardSpawnID)
	p86Stage(t, f.quest, p, fightStageDefeatedKhazard, "Khazard defeated")
	h.processTicks(fightKhazardSceneDelayTicks)
	if !p85JournalHas(fightJournal(p, f.quest, 13, nil),
		"return to <col=800000>Lady Servil</col>") {
		t.Fatal("journal at stage 13")
	}
	action(fightCompleteDefeatedID, "")
	p86Stage(t, f.quest, p, fightStageCompleteDefeated, "complete (defeated)")
	if got := p.Inventory().GetAmount(coinsItemID); got != 1000 {
		t.Fatalf("coins = %d, want 1000", got)
	}
	if got := p.Skills().Experience(game.SkillAttack); got != 12175 {
		t.Fatalf("Attack XP = %d, want 12175", got)
	}
	if got := p.Skills().Experience(game.SkillThieving); got != 2175 {
		t.Fatalf("Thieving XP = %d, want 2175", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	if got := variant(12029); got !=
		"Lady Servil/standard-dialogue-after-fight-arena" {
		t.Fatalf("Lady Servil post variant = %s", got)
	}

	// Relog mid-fight respawns the required beast.
	p2, _ := newTestPlayer("fightrelog")
	f.quest.SetStage(p2, fightStageJail)
	f.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if beast := f.beast[p2]; beast == nil ||
		beast.ContentID() != fightKhazardScorpionSpawnID {
		t.Fatal("scorpion not restored on login")
	}
	f.handleLogout(&plugins.PlayerLogoutEvent{Player: p2})
	if f.beast[p2] != nil {
		t.Fatal("beast not removed on logout")
	}
}

// ---- Clock Tower ----

func TestClockTowerFlow(t *testing.T) {
	h := newHarness(t)
	c := &clockTower{rt: h.rt, api: h.rt.api,
		quest:           h.rt.questByKey("clock_tower"),
		whiteCogAction:  map[*game.Player]string{},
		ratGateLocation: map[*game.Player]game.Location{},
		blackCogGround:  map[*game.Player]*game.ItemOnGround{},
		dyingCageRats:   map[*game.NPC]bool{}}
	if c.quest == nil {
		t.Fatal("clock_tower not registered")
	}
	p, session := newTestPlayer("clockflow")
	variant := func() string {
		return p86b3Variant(c.selectVariant, p, clockKojoNPCID)
	}
	if got := variant(); got != "starting-out" {
		t.Fatalf("Kojo variant = %s", got)
	}
	// Watch route shares the NPC page pre-quest.
	p85Give(p, clockSextantID, 1)
	p85Give(p, clockChartID, 1)
	if got := variant(); got !=
		"Brother Kojo/with-a-chart-and-sextant-in-the-inventory" {
		t.Fatalf("watch variant = %s", got)
	}
	p81Delete(p, clockSextantID, 1)
	p81Delete(p, clockChartID, 1)

	// Cog pickup gated on starting.
	pickup := &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: clockRedCogID,
	}
	c.handleGroundItemPickup(pickup)
	if !pickup.Handled ||
		!session.hasMessage("You must speak to Brother Kojo to begin this quest.") {
		t.Fatal("pre-start cog pickup not refused")
	}
	c.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: clockKojoNPCID, Hook: clockStartHook,
	})
	p86Stage(t, c.quest, p, clockStageStarted, "start")
	if got := variant(); got != "starting-out-talking-to-brother-kojo-again" {
		t.Fatalf("Kojo again variant = %s", got)
	}
	if !p85JournalHas(c.journal(p, c.quest, 1, nil),
		"haven't placed the <col=800000>Blue Cog</col>") {
		t.Fatal("journal cog lines")
	}

	// One cog at a time; wrong spindle refuses.
	p85Give(p, clockRedCogID, 1)
	pickup = &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: clockBlueCogID,
	}
	c.handleGroundItemPickup(pickup)
	if !pickup.Handled || !session.hasMessage(
		"The cogs are too heavy to carry more than one at a time.") {
		t.Fatal("second cog not refused")
	}
	place := func(cogID, spindleID int) *plugins.ItemOnObjectEvent {
		ev := &plugins.ItemOnObjectEvent{
			Player: p, ItemID: cogID, ObjectID: spindleID,
		}
		c.handleItemOnObject(ev)
		return ev
	}
	if ev := place(clockRedCogID, 25); !ev.Handled ||
		!session.hasMessage("The cog doesn't seem to fit.") {
		t.Fatal("decoy spindle not refused")
	}
	place(clockRedCogID, 29)
	p86Stage(t, c.quest, p, clockStageOnePlaced, "red placed")
	if !c.hasBit(p, clockBitRed) {
		t.Fatal("red bit not set")
	}
	p85Give(p, clockBlueCogID, 1)
	place(clockBlueCogID, 32)
	p86Stage(t, c.quest, p, clockStageTwoPlaced, "blue placed")

	// Black cog: hot pickup plays the branch, water cools.
	var captured *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		captured = req
	}
	pickup = &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: clockBlackCogID,
		GroundItem: &game.ItemOnGround{},
	}
	c.handleGroundItemPickup(pickup)
	if !pickup.Handled || captured == nil ||
		captured.Variant != "black-cog" {
		t.Fatalf("hot black cog = handled %v, transcript %+v",
			pickup.Handled, captured)
	}
	p85Give(p, clockBucketOfWaterID, 1)
	c.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: clockKojoNPCID, StepID: clockBlackCogReceiveID,
	})
	if !p81Has(p, clockBlackCogID, 1) || !p81Has(p, clockBucketID, 1) ||
		!c.hasBit(p, clockBitCooled) {
		t.Fatal("black cog not cooled/received")
	}
	place(clockBlackCogID, 30)
	p86Stage(t, c.quest, p, clockStageThreePlaced, "black placed")

	// Lever, trough poison and the cage rats.
	lever := p86b3Object(p, 33, clockLeverTiles[33], "Pull")
	c.handleObject(lever)
	if !lever.Handled || !c.hasBit(p, clockBitLeverA) {
		t.Fatal("lever A not pulled")
	}
	p85Give(p, clockRatPoisonID, 1)
	leverUp := false
	c.leverUpOverride = func() bool { return leverUp }
	poison := &plugins.ItemOnObjectEvent{
		Player: p, ItemID: clockRatPoisonID,
		ObjectID: clockTroughObjectID, Location: clockTroughTile,
	}
	c.handleItemOnObject(poison)
	if !session.hasMessage("The rat cage is still closed. Pull the lever first.") ||
		!p81Has(p, clockRatPoisonID, 1) {
		t.Fatal("trough poison not gated on lever")
	}
	rat := game.NewNPC(3607, game.Location{X: 2586, Y: 9658, Z: 0})
	rat.SetRegistered(true)
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{rat} }
	leverUp = true
	captured = nil
	c.handleItemOnObject(poison)
	if p81Has(p, clockRatPoisonID, 1) ||
		!c.hasBit(p, clockBitRatsPoisoned) {
		t.Fatal("rats not poisoned")
	}
	if captured == nil || captured.Variant != "white-cog" {
		t.Fatalf("trough transcript = %+v", captured)
	}
	spawnedBefore := len(h.spawned)
	h.processTicks(2) // death ticks: rat removed
	if rat.IsRegistered() {
		t.Fatal("cage rat not removed after death ticks")
	}
	h.processTicks(clockRatRespawnTicks)
	if len(h.spawned) != spawnedBefore+1 ||
		h.spawned[len(h.spawned)-1].ContentID() != 3607 {
		t.Fatal("cage rat not respawned")
	}

	// Death-throes gate branch + condition answers.
	gate := p86b3Object(p, clockDeathGateObjectID,
		game.Location{X: 2588, Y: 9658, Z: 0}, "Open")
	captured = nil
	c.handleObject(gate)
	if !gate.Handled || captured == nil ||
		captured.Variant != "white-cog" {
		t.Fatal("gate branch not played")
	}
	answer := c.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: clockKojoNPCID,
		},
		Text: "Opening the door after poisoning the rats:",
	})
	if answer == nil || !*answer {
		t.Fatal("door-after-poison condition not true")
	}
	c.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: clockKojoNPCID,
		StepID: clockRatDoorAfterConditionID,
	})

	// White cog, completion, wire value.
	p85Give(p, clockWhiteCogID, 1)
	place(clockWhiteCogID, 31)
	p86Stage(t, c.quest, p, clockStageAllPlaced, "all placed")
	if got := variant(); got != "finishing-up" {
		t.Fatalf("Kojo finishing variant = %s", got)
	}
	c.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: clockKojoNPCID, StepID: clockCompleteActionID,
	})
	p86Stage(t, c.quest, p, clockStageComplete, "completion")
	if got := p.Inventory().GetAmount(coinsItemID); got != 500 {
		t.Fatalf("coins = %d, want 500", got)
	}
	if got := p.Skills().Experience(game.SkillFiremaking); got != 1000 {
		t.Fatalf("Firemaking XP = %d, want 1000", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := c.quest.VarpValue(clockStageComplete, p); got != clockWireComplete {
		t.Fatalf("wire varp = %d, want %d", got, clockWireComplete)
	}
	if got := variant(); got != "Brother Kojo/after-clock-tower" {
		t.Fatalf("Kojo post variant = %s", got)
	}
	// Watch hand-out.
	c.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: clockKojoNPCID, StepID: clockWatchReceiveID,
	})
	if !p81Has(p, clockWatchID, 1) {
		t.Fatal("watch not given")
	}
}

// ---- Tribal Totem ----

func TestTribalTotemFlow(t *testing.T) {
	h := newHarness(t)
	totem := &tribalTotem{rt: h.rt, api: h.rt.api,
		quest:         h.rt.questByKey("tribal_totem"),
		comboSessions: map[*game.Player]bool{}}
	if totem.quest == nil {
		t.Fatal("tribal_totem not registered")
	}
	p, session := newTestPlayer("tribalflow")
	variant := func(npcID int) string {
		return p86b3Variant(totem.selectVariant, p, npcID)
	}
	if got := variant(tribalKangaiMauNPCID); got !=
		"Tribal Totem/getting-started-talking-to-kangai-mau" {
		t.Fatalf("Kangai variant = %s", got)
	}
	if !p85JournalHas(tribalJournal(p, totem.quest, 0, nil),
		"level 21 <col=800000>Thieving</col>") {
		t.Fatal("journal at stage 0")
	}
	totem.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tribalKangaiMauNPCID, Hook: tribalStartHook,
	})
	p86Stage(t, totem.quest, p, 0, "thieving gate")
	if !session.hasMessage(
		"You need a Thieving level of at least 21 to start this quest.") {
		t.Fatal("thieving gate message missing")
	}
	p.Skills().SetMaxLevel(game.SkillThieving, 21)
	p.Skills().SetCurrentLevel(game.SkillThieving, 21, true)
	totem.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tribalKangaiMauNPCID, Hook: tribalStartHook,
	})
	p86Stage(t, totem.quest, p, tribalStageStarted, "start")

	// Label crate -> relabel -> delivery -> teleport in.
	totem.handleObject(p86b3Object(p, tribalLabelCrateID,
		tribalLabelCrateTile, "Investigate"))
	if !p81Has(p, tribalLabelItemID, 1) {
		t.Fatal("address label not taken")
	}
	totem.relabelCrate(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: tribalLabelItemID,
		ObjectID: tribalTeleportCrateID, Location: tribalTeleportCrateTile,
	})
	p86Stage(t, totem.quest, p, tribalStageCrate, "relabelled")
	if p81Has(p, tribalLabelItemID, 1) {
		t.Fatal("label not consumed")
	}
	if got := variant(tribalEmployeeNPCID); !strings.Contains(got,
		"after-using-the-address-label") {
		t.Fatalf("employee variant = %s", got)
	}
	totem.handleDeliveryChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: tribalEmployeeNPCID,
		Option: "Please deliver this crate for me.",
	})
	p86Stage(t, totem.quest, p, tribalStageDelivered, "delivered")
	totem.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 5314, StepID: tribalTeleportAction,
	})
	p86Stage(t, totem.quest, p, tribalStageInMansion, "teleported in")
	if p.Location() != tribalTeleportTile {
		t.Fatalf("player at %v, want mansion %v",
			p.Location(), tribalTeleportTile)
	}

	// Mansion front door locked from outside only.
	game.MovePlayerTo(p, game.Location{X: 2635, Y: 3320, Z: 0})
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: tribalMansionDoorID,
		Location: tribalMansionDoorTile, ClickType: 1,
	}
	totem.lockMansionDoor(door)
	if !door.Handled ||
		!session.hasMessage("This door is securely locked.") {
		t.Fatal("mansion door not locked from outside")
	}
	game.MovePlayerTo(p, tribalTeleportTile)
	door.Handled = false
	totem.lockMansionDoor(door)
	if door.Handled {
		t.Fatal("mansion door locked from inside")
	}

	// KURT combination door.
	combo := p86b3Object(p, tribalComboDoorID, tribalComboDoorTile, "Open")
	totem.handleObject(combo)
	if !combo.Handled {
		t.Fatal("combination door not claimed")
	}
	if len(session.interfaces) == 0 ||
		session.interfaces[len(session.interfaces)-1] != tribalComboInterface {
		t.Fatalf("combination interface not sent: %v", session.interfaces)
	}
	for _, varbit := range tribalComboVarbits {
		if session.varbitStat[varbit] != 1 {
			t.Fatalf("dial varbit %d = %d, want 1",
				varbit, session.varbitStat[varbit])
		}
	}
	button := func(id int) bool {
		return totem.handleComboButton(&plugins.InterfaceActionClickEvent{
			Player: p, ButtonID: id,
		})
	}
	if !button(0x0171003c) || session.varbitStat[tribalComboVarbits[0]] != 26 {
		t.Fatal("dial wrap-down failed")
	}
	if !button(0x01710048) || session.varbitStat[tribalComboVarbits[0]] != 1 {
		t.Fatal("dial wrap-up failed")
	}
	if !button(tribalComboEnterButton) ||
		!session.hasMessage("The combination is incorrect.") {
		t.Fatal("wrong combination not refused")
	}
	for index, varbit := range tribalComboVarbits {
		session.varbitStat[varbit] = tribalComboSolution[index]
	}
	if !button(tribalComboEnterButton) ||
		p.GetAttribute(tribalKurtUnlockedAttr) != true ||
		!session.hasMessage("The combination seems correct!") {
		t.Fatal("combination not accepted")
	}
	combo = p86b3Object(p, tribalComboDoorID, tribalComboDoorTile, "Open")
	totem.handleObject(combo)
	if combo.Handled {
		t.Fatal("unlocked combination door re-claimed")
	}

	// Trapped stairs: investigate, then climb safely.
	totem.handleObject(p86b3Object(p, tribalTrapStairsID,
		tribalTrapStairsTile, "Investigate"))
	if p81Attr(p, tribalStairsAttr) != 1 {
		t.Fatal("stairs trap not noted")
	}
	stairsObj := game.NewGameObject(tribalTrapStairsID,
		tribalTrapStairsTile, 10, 0, nil)
	claim := &ladders.ClimbClaimEvent{
		Player: p, Object: stairsObj, ObjectID: tribalTrapStairsID,
	}
	totem.claimTrapStairs(claim)
	if !claim.Handled || p.Location() == tribalSewerFallTile {
		t.Fatal("investigated stairs not claimed safely")
	}
	p2, session2 := newTestPlayer("tribaltrap")
	claim2 := &ladders.ClimbClaimEvent{
		Player: p2, Object: stairsObj, ObjectID: tribalTrapStairsID,
	}
	totem.claimTrapStairs(claim2)
	if !claim2.Handled || p2.Location() != tribalSewerFallTile ||
		!session2.hasMessage("You have fallen through a trap!") {
		t.Fatal("uninvestigated stairs did not drop the player")
	}

	// Guide book, chest, totem, completion.
	book := &plugins.PluginItemActionEvent{
		Player: p, ItemID: tribalGuideBookItemID, Option: "Read",
	}
	totem.readGuideBook(book)
	if !book.Handled || p81Attr(p, tribalGuideReadAttr) != 1 {
		t.Fatal("guide book not read")
	}
	totem.handleObject(p86b3Object(p, tribalChestID, tribalChestTile, "Open"))
	if !session.hasMessage("You open the chest.") {
		t.Fatal("chest not opened")
	}
	totem.handleObject(p86b3Object(p, tribalOpenChestID, tribalChestTile, "Search"))
	if !p81Has(p, tribalTotemItemID, 1) {
		t.Fatal("totem not taken")
	}
	totem.handleObject(p86b3Object(p, tribalOpenChestID, tribalChestTile, "Search"))
	if !session.hasMessage("The chest is empty.") {
		t.Fatal("second chest search not empty")
	}
	if got := variant(tribalKangaiMauNPCID); got !=
		"Tribal Totem/returning-back-to-kangai-mau" {
		t.Fatalf("Kangai returning variant = %s", got)
	}
	totem.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tribalKangaiMauNPCID,
		StepID: tribalCompleteAction,
	})
	p86Stage(t, totem.quest, p, tribalStageComplete, "completion")
	if p81Has(p, tribalTotemItemID, 1) {
		t.Fatal("totem not handed in")
	}
	if got := p.Inventory().GetAmount(tribalSwordfishItemID); got != 5 {
		t.Fatalf("swordfish = %d, want 5", got)
	}
	if got := p.Skills().Experience(game.SkillThieving); got != 1775 {
		t.Fatalf("Thieving XP = %d, want 1775", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := variant(tribalKangaiMauNPCID); got !=
		"Kangai Mau/standard-dialogue-after-the-completion-of-the-quest" {
		t.Fatalf("Kangai post variant = %s", got)
	}
	if !p85JournalHas(tribalJournal(p, totem.quest, 5, nil),
		"QUEST COMPLETE!") {
		t.Fatal("complete journal")
	}
}

// ---- registry ----

func TestPhase86Batch3Registered(t *testing.T) {
	h := newHarness(t)
	if got := len(h.rt.registeredQuests()); got != 193 {
		t.Fatalf("registered quests = %d, want 193", got)
	}
	points := 0
	for _, key := range []string{
		"murder_mystery", "family_crest", "fight_arena",
		"clock_tower", "tribal_totem",
	} {
		quest := h.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		points += quest.Def().QuestPoints
	}
	if points != 8 {
		t.Fatalf("batch quest points = %d, want 8", points)
	}
}
