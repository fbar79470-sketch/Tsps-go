package quests

// Rag and Bone Man II tests (phase 133): the part I
// gate, wish-list variants, drop gate, vinegar and
// shared pot-boiler chain, hand-in, reward choice and
// the post-quest replacement/exchange branches.

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type rb2TestItemDefs struct{ fakeItemDefs }

func (rb2TestItemDefs) ItemName(id int) string {
	if id == 1511 {
		return "Logs"
	}
	return ""
}

func TestRagAndBoneManIIFlow(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.rag2
	p, session := newTestPlayer("rag2Flow")
	p.SetItemDefinitions(rb2TestItemDefs{})
	npc := game.NewNPC(rb2OddOldManNPCID, p.Location())
	npc.SetRegistered(true)

	// Wire values follow part I while II is unstarted.
	if got := quest.quest.VarpValue(0, p); got != 0 {
		t.Fatalf("wire unstarted/part I unstarted = %d, want 0", got)
	}
	p.SetAttribute(rb2PartIStageAttr, 1)
	if got := quest.quest.VarpValue(0, p); got != 1 {
		t.Fatalf("wire unstarted/part I started = %d, want 1", got)
	}
	// Talk-to is not claimed before part I completes.
	if quest.talkToOddOldMan(&plugins.NpcInteractionEvent{Player: p, NPC: npc}) {
		t.Fatal("talk claimed before part I complete")
	}
	if quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: rb2OddOldManNPCID}) != nil {
		t.Fatal("variant answered before part I complete")
	}
	p.SetAttribute(rb2PartIStageAttr, rb2PartIComplete)
	if got := quest.quest.VarpValue(0, p); got != rb2WireStarted {
		t.Fatalf("wire unstarted/part I complete = %d, want 4", got)
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 0, nil), "Rag and Bone Man I") {
		t.Fatal("stage 0 journal lacks the part I requirement")
	}
	// Drops are gated off before the quest starts.
	drop := &npcdrops.QuestItemEvent{Player: p, ItemID: rb2SpeciesList[0].dirty}
	quest.handleQuestItem(drop)
	if drop.Allowed == nil || *drop.Allowed {
		t.Fatal("dirty bone drops before the quest starts")
	}
	// Talking starts the quest on the start variant.
	if !quest.talkToOddOldMan(&plugins.NpcInteractionEvent{Player: p, NPC: npc}) {
		t.Fatal("talk not claimed after part I")
	}
	if quest.quest.GetStage(p) != rb2StageStarted {
		t.Fatalf("stage = %d, want started", quest.quest.GetStage(p))
	}
	if len(env.starts) != 1 || env.starts[0].Variant != rb2VariantStart ||
		env.starts[0].VariantPage != rb2Page {
		t.Fatalf("starts = %+v, want the start variant", env.starts)
	}
	if session.varpState[rb2Varp] != rb2WireStarted {
		t.Fatalf("varp = %d, want 4", session.varpState[rb2Varp])
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 1, nil), "Wolf bone") {
		t.Fatal("started journal lacks the wish list")
	}
	// Drops open for wanted species only.
	quest.handleQuestItem(drop)
	if drop.Allowed == nil || !*drop.Allowed {
		t.Fatal("dirty bone does not drop during the quest")
	}
	// Unclean bones select the unclean variant.
	wolf := rb2SpeciesList[0]
	p81Give(p, wolf.dirty, 1)
	p81Give(p, rb2PotOfVinegarID, 1)
	if got := quest.wishListVariant(p); got != rb2VariantUnclean {
		t.Fatalf("variant with dirty bone = %q, want unclean", got)
	}
	// Vinegar soak.
	soak := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: wolf.dirty, UsedWithItemID: rb2PotOfVinegarID}
	quest.handleItemOnItem(soak)
	if !soak.Handled || !p81Has(p, wolf.vinegar, 1) ||
		p81Has(p, wolf.dirty, 1) || p81Has(p, rb2PotOfVinegarID, 1) {
		t.Fatal("vinegar soak did not swap dirty + pot for the vinegar bone")
	}
	if !session.hasMessage(rb2VinegarMessage) {
		t.Fatal("vinegar message not sent")
	}
	// The shared pot-boiler: logs, bone, light, wait,
	// remove (part I's handlers serve the removal).
	boilerLoc := game.Location{X: 3360, Y: 3505, Z: 0}
	useOnBoiler := func(itemID int) *plugins.ItemOnObjectEvent {
		event := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: rbPotBoilerObjectID, ItemID: itemID, Location: boilerLoc}
		quest.handleItemOnObject(event)
		return event
	}
	if event := useOnBoiler(wolf.vinegar); !event.Handled ||
		!session.hasMessage("You need to add some logs to the pot-boiler first.") {
		t.Fatal("vinegar bone into empty boiler not refused")
	}
	p81Give(p, 1511, 1)
	env.rag1.handleItemOnBoiler(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rbPotBoilerObjectID, ItemID: 1511, Location: boilerLoc})
	if session.GetVarbit(rbBoilerVarbit) != rbBoilerLogs {
		t.Fatal("logs not loaded into the shared boiler")
	}
	if event := useOnBoiler(wolf.vinegar); !event.Handled || p81Has(p, wolf.vinegar, 1) {
		t.Fatal("vinegar bone not loaded into the shared boiler")
	}
	if session.GetVarbit(rbBoilerVarbit) != rbBoilerBone {
		t.Fatal("boiler varbit not at bone")
	}
	p81Give(p, rbTinderboxID, 1)
	env.rag1.handleItemOnBoiler(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rbPotBoilerObjectID, ItemID: rbTinderboxID, Location: boilerLoc})
	env.processTicks(rbBoilTicks + 2)
	if session.GetVarbit(rbBoilerVarbit) != rbBoilerReady {
		t.Fatalf("boiler varbit = %d, want ready", session.GetVarbit(rbBoilerVarbit))
	}
	remove := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: rbPotBoilerObjectID, Location: boilerLoc}
	if !env.rag1.removeBone(remove) || !p81Has(p, wolf.clean, 1) {
		t.Fatal("polished wolf bone not removed from the boiler")
	}
	// Hand-in variant and line consume the cleaned bone.
	if got := quest.wishListVariant(p); got != rb2VariantHandingIn {
		t.Fatalf("variant with cleaned bone = %q, want handing-in", got)
	}
	quest.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: rb2OddOldManNPCID, Text: rb2HandInLookLine})
	if !quest.hasBit(p, wolf.bit) || p81Has(p, wolf.clean, 1) {
		t.Fatal("hand-in line did not take the wolf bone")
	}
	// Its drop closes again.
	quest.handleQuestItem(drop)
	if drop.Allowed == nil || *drop.Allowed {
		t.Fatal("handed-in species still drops")
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 1, nil), "<str>Wolf bone</str>") {
		t.Fatal("journal does not strike the handed-in bone")
	}
	// Hand in the rest: the finishing variant, then the
	// both-rewards completion action.
	for i := 1; i < len(rb2SpeciesList); i++ {
		p81Give(p, rb2SpeciesList[i].clean, 1)
	}
	if got := quest.wishListVariant(p); got != rb2VariantFinishing {
		t.Fatalf("variant with the rest = %q, want finishing", got)
	}
	quest.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: rb2OddOldManNPCID, Text: rb2HandInLookLine})
	if !quest.allBonesHandedIn(p) {
		t.Fatal("not all bones handed in")
	}
	xpBefore := p.Skills().Experience(game.SkillPrayer)
	pointsBefore := p81Attr(p, questPointsAttribute)
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: rb2OddOldManNPCID, StepID: rb2BothActionID}
	quest.handleAction(action)
	if !action.Handled || !action.End || !quest.quest.IsComplete(p) {
		t.Fatal("both-rewards action did not complete")
	}
	if !p81Has(p, rb2RamSkullHelmID, 1) || !p81Has(p, rb2BonesackID, 1) {
		t.Fatal("both rewards not given")
	}
	if quest.rewards(p) != rb2RewardHelmBit|rb2RewardSackBit {
		t.Fatalf("reward bits = %d, want both", quest.rewards(p))
	}
	if got := p.Skills().Experience(game.SkillPrayer) - xpBefore; got != rb2PrayerXP {
		t.Fatalf("prayer xp = %d, want %d", got, rb2PrayerXP)
	}
	if p81Attr(p, questPointsAttribute) != pointsBefore+1 {
		t.Fatal("quest point not awarded")
	}
	if session.varpState[rb2Varp] != rb2WireComplete {
		t.Fatalf("varp = %d, want 6", session.varpState[rb2Varp])
	}
	// Post-quest talk replays the Odd Old Man page.
	if !quest.talkToOddOldMan(&plugins.NpcInteractionEvent{Player: p, NPC: npc}) {
		t.Fatal("post-quest talk not claimed")
	}
	last := env.starts[len(env.starts)-1]
	if last.Variant != rb2VariantPostQuest || last.VariantPage != rb2OddOldManPage {
		t.Fatalf("post-quest start = %s/%s", last.VariantPage, last.Variant)
	}
	// Login replay restores the shared varp at 6.
	session.varpState[rb2Varp] = 0
	env.rt.sendQuestVarps(p)
	if session.varpState[rb2Varp] != rb2WireComplete {
		t.Fatal("login replay did not restore varp 714 at 6")
	}
}

func TestRagAndBoneManIIRewards(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.rag2
	cond := func(p *game.Player, stepID string) (bool, bool) {
		got := quest.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rb2OddOldManNPCID},
			StepID:             stepID,
		})
		if got == nil {
			return false, false
		}
		return *got, true
	}

	// Helm-only completion, then exchange for the
	// bonesack, then a lost-bonesack replacement.
	p, _ := newTestPlayer("rag2Rewards")
	p.SetAttribute(rb2PartIStageAttr, rb2PartIComplete)
	quest.quest.SetStage(p, rb2StageStarted)
	p.SetAttribute(rb2BonesAttr, rb2AllBonesMask)
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: rb2OddOldManNPCID, StepID: rb2HelmActionID})
	if !quest.quest.IsComplete(p) || !p81Has(p, rb2RamSkullHelmID, 1) ||
		p81Has(p, rb2BonesackID, 1) {
		t.Fatal("helm-only completion wrong")
	}
	if got, ok := cond(p, rb2ExchangeHelmCondID); !ok || !got {
		t.Fatalf("exchange-helm condition = %v,%v, want true,true", got, ok)
	}
	if got, ok := cond(p, rb2ReplaceHelmCondID); !ok || got {
		t.Fatalf("replace-helm condition while owned = %v,%v, want false,true", got, ok)
	}
	// Asking for the bonesack as well grants it and
	// sets both bits; asking again does not duplicate.
	quest.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rb2OddOldManNPCID, Option: rb2BothBonesackOption})
	quest.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rb2OddOldManNPCID, Option: rb2BothBonesackOption})
	if p.Inventory().GetAmount(rb2BonesackID) != 1 ||
		quest.rewards(p) != rb2RewardHelmBit|rb2RewardSackBit {
		t.Fatal("both-bonesack choice wrong")
	}
	if got, ok := cond(p, rb2OwnsBothCondID); !ok || !got {
		t.Fatalf("owns-both condition = %v,%v, want true,true", got, ok)
	}
	// Lose the bonesack: replacement condition and
	// effect hand it back.
	p81Delete(p, rb2BonesackID, 1)
	if got, ok := cond(p, rb2ReplaceBonesackCondID); !ok || !got {
		t.Fatalf("replace-bonesack condition = %v,%v, want true,true", got, ok)
	}
	quest.handleConditionEffect(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: rb2OddOldManNPCID, StepID: rb2ReplaceBonesackCondID})
	if !p81Has(p, rb2BonesackID, 1) {
		t.Fatal("replacement bonesack not given")
	}

	// Bonesack-only completion, exchange from the bank.
	q, session := newTestPlayer("rag2Exchange")
	q.SetAttribute(rb2PartIStageAttr, rb2PartIComplete)
	quest.quest.SetStage(q, rb2StageStarted)
	q.SetAttribute(rb2BonesAttr, rb2AllBonesMask)
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: q, NPCID: rb2OddOldManNPCID, StepID: rb2BonesackActionID})
	if !p81Has(q, rb2BonesackID, 1) || quest.rewards(q) != rb2RewardSackBit {
		t.Fatal("bonesack-only completion wrong")
	}
	// Bank the bonesack, fill the inventory: the
	// exchange refuses for space and keeps the reward.
	p81Delete(q, rb2BonesackID, 1)
	q.Bank(0).Adds(rb2BonesackID, 1)
	for i := 0; i < 28; i++ {
		p81Give(q, 1000+i, 1)
	}
	quest.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: q, NPCID: rb2OddOldManNPCID, Option: rb2ExchangeBonesackOption})
	if !session.hasMessage(rb2ExchangeSpaceMessage) {
		t.Fatal("full-inventory exchange not refused")
	}
	if q.Bank(0).GetAmount(rb2BonesackID) != 1 || quest.rewards(q) != rb2RewardSackBit {
		t.Fatal("refused exchange lost the banked bonesack")
	}
	// Free a slot: the exchange removes from the bank.
	p81Delete(q, 1000, 1)
	quest.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: q, NPCID: rb2OddOldManNPCID, Option: rb2ExchangeBonesackOption})
	if q.Bank(0).GetAmount(rb2BonesackID) != 0 || !p81Has(q, rb2RamSkullHelmID, 1) ||
		quest.rewards(q) != rb2RewardHelmBit {
		t.Fatal("bank exchange did not swap bonesack for helm")
	}
	// The inventory-full finishing condition.
	if got, ok := cond(q, rb2InventoryFullCondID); !ok || !got {
		t.Fatalf("inventory-full condition = %v,%v, want true,true", got, ok)
	}
}
