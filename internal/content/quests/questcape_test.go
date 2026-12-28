package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// QuestCape tests mirror upstream quest-cape.test.cjs:
// fail-closed eligibility, purchase, diary trim, can-use,
// equip/login removal, and the config/bot bypass shape.

func capeFixture() (*questCape, *runtime) {
	rt := newRuntime()
	rt.metadata = &Metadata{rows: []*Row{
		{SortName: "Animal Magnetism", Type: 0, QuestPoints: 1},
		{SortName: "Ascent of Arceuus, The", Type: 0, QuestPoints: 1},
		{SortName: "Recipe for Disaster", Type: 0, QuestPoints: 0, HasSubquests: 1},
		{SortName: "Bear Your Soul", Type: 1, QuestPoints: 1},
		{SortName: ".", Type: 0, QuestPoints: 1},
		{SortName: "Child Chapter", Type: 0, QuestPoints: 1, ParentQuest: []int{3}},
	}}
	for _, def := range []QuestDef{
		{Key: "animal_magnetism", Name: "Animal Magnetism"},
		{Key: "ascent_of_arceuus", Name: "The Ascent of Arceuus"},
		{Key: "recipe_for_disaster", Name: "Recipe for Disaster"},
	} {
		quest := &Quest{def: def, rt: rt}
		rt.quests = append(rt.quests, quest)
		rt.byKey[def.Key] = quest
	}
	return &questCape{rt: rt}, rt
}

func completeAllQuests(p *game.Player) {
	for _, key := range []string{"animal_magnetism", "ascent_of_arceuus", "recipe_for_disaster"} {
		p.SetAttribute(stageAttribute(key), 2)
	}
}

func TestQuestCapeCanonicalName(t *testing.T) {
	for name, want := range map[string]string{
		"Ascent of Arceuus, The": "ascentofarceuus",
		"The Ascent of Arceuus":  "ascentofarceuus",
		"Doric's Quest":          "doricsquest",
		"Perlious Moons":         "perilousmoons",
		"  Wanted!  ":            "wanted",
	} {
		if got := canonicalQuestName(name); got != want {
			t.Errorf("canonicalQuestName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestQuestCapeEligibilityFailsClosed(t *testing.T) {
	qc, rt := capeFixture()
	p, _ := newTestPlayer("cape")
	if qc.allQuestsComplete(p) {
		t.Fatal("eligible with no quests complete")
	}
	completeAllQuests(p)
	if !qc.allQuestsComplete(p) {
		t.Fatal("not eligible with catalogue complete")
	}
	// Missing registered quest closes the gate.
	removed := rt.quests[2]
	rt.quests = rt.quests[:2]
	if qc.allQuestsComplete(p) {
		t.Fatal("eligible with a quest unregistered")
	}
	rt.quests = append(rt.quests, removed)
	// Duplicate registered name closes the gate.
	rt.quests = append(rt.quests, &Quest{def: QuestDef{Key: "dup", Name: "The Ascent of Arceuus"}, rt: rt})
	if qc.allQuestsComplete(p) {
		t.Fatal("eligible with a duplicate quest")
	}
	rt.quests = rt.quests[:3]
	// No metadata (NoCache) closes the gate.
	rt.metadata = nil
	if qc.allQuestsComplete(p) {
		t.Fatal("eligible without the cache catalogue")
	}
}

func TestQuestCapePurchase(t *testing.T) {
	qc, _ := capeFixture()
	p, session := newTestPlayer("buyer")
	completeAllQuests(p)
	// Exactly the price: one free slot plus the freed coin
	// slot is the two spaces cape and hood need.
	for slot := 0; slot < 26; slot++ {
		p.Inventory().Adds(4151, 1)
	}
	p.Inventory().Adds(game.CoinsItemID, questCapePrice)
	qc.buyCape(p)
	if p.Inventory().GetAmount(game.CoinsItemID) != 0 ||
		p.Inventory().GetAmount(questPointCapeID) != 1 ||
		p.Inventory().GetAmount(questPointHoodID) != 1 {
		t.Fatalf("purchase failed: coins=%d cape=%d hood=%d",
			p.Inventory().GetAmount(game.CoinsItemID),
			p.Inventory().GetAmount(questPointCapeID),
			p.Inventory().GetAmount(questPointHoodID))
	}
	if len(session.messages) == 0 ||
		session.messages[len(session.messages)-1] != "The Wise Old Man sells you a Quest point cape and hood for 99,000 coins." {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestQuestCapePurchaseRefusals(t *testing.T) {
	qc, _ := capeFixture()
	// Ineligible: no coins taken.
	p, session := newTestPlayer("ineligible")
	p.Inventory().Adds(game.CoinsItemID, questCapePrice)
	qc.buyCape(p)
	if p.Inventory().GetAmount(game.CoinsItemID) != questCapePrice ||
		p.Inventory().GetAmount(questPointCapeID) != 0 {
		t.Fatal("ineligible purchase took coins or gave cape")
	}
	if session.messages[0] != "You need to complete every quest before I can sell you a Quest point cape." {
		t.Fatalf("message = %q", session.messages[0])
	}
	// Eligible but short on coins.
	p2, session2 := newTestPlayer("poor")
	completeAllQuests(p2)
	p2.Inventory().Adds(game.CoinsItemID, questCapePrice-1)
	qc.buyCape(p2)
	if session2.messages[0] != "You need 99,000 coins to buy a Quest point cape and hood." {
		t.Fatalf("message = %q", session2.messages[0])
	}
	// Eligible, rich, no space (coins not exactly the price).
	p3, session3 := newTestPlayer("full")
	completeAllQuests(p3)
	for slot := 0; slot < 27; slot++ {
		p3.Inventory().Adds(4151, 1)
	}
	p3.Inventory().Adds(game.CoinsItemID, questCapePrice+1)
	qc.buyCape(p3)
	if session3.messages[0] != "You need two free inventory spaces to buy the cape and hood." {
		t.Fatalf("message = %q", session3.messages[0])
	}
}

func TestQuestCapeSellerClaimsOnlyWhenEligible(t *testing.T) {
	qc, _ := capeFixture()
	p, session := newTestPlayer("talker")
	event := &plugins.NpcInteractionEvent{Player: p, DefinitionName: "Wise Old Man", Action: "Talk-to"}
	if qc.showCapePurchase(event) {
		t.Fatal("claimed Talk-to while ineligible")
	}
	completeAllQuests(p)
	var title string
	var pairs []any
	qc.promptFn = func(_ *game.Player, promptTitle string, promptPairs ...any) bool {
		title, pairs = promptTitle, promptPairs
		return true
	}
	if !qc.showCapePurchase(event) {
		t.Fatal("did not claim Talk-to while eligible")
	}
	if title != "Would you like to buy a Quest point cape and hood for 99,000 coins?" ||
		len(pairs) != 4 || pairs[0] != "Yes, please." || pairs[2] != "No, thanks." {
		t.Fatalf("prompt = %q %v", title, pairs)
	}
	if session.messages[0] != "The Quest point cape and hood cost 99,000 coins." {
		t.Fatalf("message = %q", session.messages[0])
	}
	pairs[3].(func())()
	if session.messages[len(session.messages)-1] != "Perhaps another time." {
		t.Fatalf("cancel message = %v", session.messages)
	}
}

func TestQuestCapeTrimFollowsDiaries(t *testing.T) {
	qc, _ := capeFixture()
	diaries := false
	qc.emitFn = func(name string, payload any) {
		if name == "diary:all-complete" {
			payload.(map[string]any)["complete"] = diaries
		}
	}
	p, session := newTestPlayer("trimmer")
	p.Inventory().Adds(questPointCapeID, 1)
	slot := p.Inventory().GetSlotForItemID(questPointCapeID)
	event := &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: questPointCapeID, Slot: slot, Option: "Trim",
	}
	if !qc.trimCape(event) || p.Inventory().ItemAt(slot).ID() != questPointCapeID {
		t.Fatal("trimmed without diaries complete")
	}
	if session.messages[0] != "You need to complete every Achievement Diary before trimming your Quest point cape." {
		t.Fatalf("message = %q", session.messages[0])
	}
	// Diaries complete trims even with quests incomplete.
	diaries = true
	if !qc.trimCape(event) || p.Inventory().ItemAt(slot).ID() != questPointCapeTID {
		t.Fatal("did not trim with diaries complete")
	}
	untrim := &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: questPointCapeTID, Slot: slot, Option: "Untrim",
	}
	if !qc.untrimCape(untrim) || p.Inventory().ItemAt(slot).ID() != questPointCapeID {
		t.Fatal("did not untrim with diaries complete")
	}
	diaries = false
	p.Inventory().SetItem(slot, game.NewItem(questPointCapeTID, 1))
	qc.untrimCape(untrim)
	if p.Inventory().ItemAt(slot).ID() != questPointCapeTID {
		t.Fatal("untrimmed without diaries complete")
	}
}

func TestQuestCapeCanUseAnswerer(t *testing.T) {
	qc, _ := capeFixture()
	p, _ := newTestPlayer("emote")
	request := &QuestCapeCanUseRequest{Player: p}
	qc.answerCapeRequirement(request)
	if request.CanUse {
		t.Fatal("can-use true while ineligible")
	}
	completeAllQuests(p)
	mapRequest := map[string]any{"player": p, "canUse": false}
	qc.answerCapeRequirement(mapRequest)
	if mapRequest["canUse"] != true {
		t.Fatal("can-use map form not answered true")
	}
	qc.answerCapeRequirement(&QuestCapeCanUseRequest{Player: p})
	request = &QuestCapeCanUseRequest{Player: p}
	qc.answerCapeRequirement(request)
	if !request.CanUse {
		t.Fatal("can-use false while eligible")
	}
}

func TestQuestCapeEquipGateAndBotBypass(t *testing.T) {
	qc, _ := capeFixture()
	p, session := newTestPlayer("wearer")
	event := &plugins.CanEquipEvent{Player: p, Slot: game.CapeSlot, Item: game.NewItem(questPointCapeID, 1)}
	qc.canEquip(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("equip allowed while ineligible")
	}
	if session.messages[0] != "You need to complete every quest before you can wear your Quest point cape." {
		t.Fatalf("message = %q", session.messages[0])
	}
	completeAllQuests(p)
	event.Allow = nil
	qc.canEquip(event)
	if event.Allow != nil {
		t.Fatal("equip refused while eligible")
	}
	// Bots keep an unearned cape without bypassing purchase.
	bot, _ := newTestPlayer("bot")
	bot.IsBot = true
	botEvent := &plugins.CanEquipEvent{Player: bot, Slot: game.CapeSlot, Item: game.NewItem(questPointCapeID, 1)}
	qc.canEquip(botEvent)
	if botEvent.Allow != nil {
		t.Fatal("bot equip refused")
	}
	if qc.allQuestsComplete(bot) {
		t.Fatal("bot eligible without quests")
	}
}

func TestQuestCapeLoginRemoval(t *testing.T) {
	qc, _ := capeFixture()
	// Unequip path: inventory has room.
	p, _ := newTestPlayer("login")
	p.Equipment().Set(game.CapeSlot, game.NewItem(questPointCapeID, 1))
	qc.removeInvalidCape(p)
	if p.Equipment().Get(game.CapeSlot).ID() == questPointCapeID {
		t.Fatal("unearned cape still worn after login")
	}
	if p.Inventory().GetAmount(questPointCapeID) != 1 {
		t.Fatal("cape not unequipped to inventory")
	}
	// Bank path: inventory full.
	p2, _ := newTestPlayer("banked")
	for slot := 0; slot < 28; slot++ {
		p2.Inventory().Adds(4151, 1)
	}
	p2.Equipment().Set(game.CapeSlot, game.NewItem(questPointCapeTID, 1))
	qc.removeInvalidCape(p2)
	if p2.Equipment().Get(game.CapeSlot).ID() == questPointCapeTID {
		t.Fatal("unearned cape still worn (bank path)")
	}
	banked := 0
	for tab := 0; tab < p2.BankCount(); tab++ {
		banked += p2.Bank(tab).GetAmount(questPointCapeTID)
	}
	if banked != 1 {
		t.Fatalf("banked cape count = %d", banked)
	}
	// Ultimate ironman: destroyed, never banked.
	p3, _ := newTestPlayer("ultimate")
	for slot := 0; slot < 28; slot++ {
		p3.Inventory().Adds(4151, 1)
	}
	p3.SetAttribute("ironman:mode", "ultimate")
	p3.Equipment().Set(game.CapeSlot, game.NewItem(questPointCapeID, 1))
	qc.removeInvalidCape(p3)
	if p3.Equipment().Get(game.CapeSlot).ID() == questPointCapeID {
		t.Fatal("unearned cape still worn (ultimate)")
	}
	for tab := 0; tab < p3.BankCount(); tab++ {
		if p3.Bank(tab).GetAmount(questPointCapeID) != 0 {
			t.Fatal("ultimate cape banked")
		}
	}
	// Eligible player keeps the cape.
	p4, _ := newTestPlayer("earned")
	completeAllQuests(p4)
	p4.Equipment().Set(game.CapeSlot, game.NewItem(questPointCapeID, 1))
	qc.removeInvalidCape(p4)
	if p4.Equipment().Get(game.CapeSlot).ID() != questPointCapeID {
		t.Fatal("earned cape removed at login")
	}
}

func TestQuestCapeTeleportAndCompletionMessage(t *testing.T) {
	qc, _ := capeFixture()
	p, session := newTestPlayer("porter")
	event := &plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.InventoryInterfaceID,
		ItemID: questPointCapeID, Option: "Teleport",
	}
	if !qc.teleport(event) {
		t.Fatal("teleport option not claimed")
	}
	if session.messages[0] != "You need to complete every quest before using your Quest point cape." {
		t.Fatalf("message = %q", session.messages[0])
	}
	qc.onQuestCompleted(&game.QuestCompletedEvent{Player: p, Key: "animal_magnetism"})
	if len(session.messages) != 1 {
		t.Fatalf("completion message while ineligible: %v", session.messages)
	}
	completeAllQuests(p)
	qc.onQuestCompleted(&game.QuestCompletedEvent{Player: p, Key: "recipe_for_disaster"})
	if session.messages[len(session.messages)-1] !=
		"You have completed every quest. Speak to the Wise Old Man to claim your Quest point cape." {
		t.Fatalf("messages = %v", session.messages)
	}
}
