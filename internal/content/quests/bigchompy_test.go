package quests

// Phase 132 worker C: Big Chompy Bird Hunting tests —
// arrow hand-in, child shops, bellows/toad, bait hunt
// and demonstration, kill/pluck, ingredient order and
// cooking, completion, hats and post-quest kills.

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func bcFixture(t *testing.T) (*p132Fixture, *bigChompy) {
	t.Helper()
	var b *bigChompy
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		b = registerBigChompyBirdHunting(rt, api)
	})
	return f, b
}

func bcAction(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
}

// bcAttract forces the bait roll's success directly so
// the flow does not depend on the 1/5 roll.
func bcAttract(t *testing.T, b *bigChompy, p *game.Player) *game.NPC {
	t.Helper()
	b.hunt.mu.Lock()
	var bait *bcBait
	for _, candidate := range b.hunt.baits {
		if candidate.player == p {
			bait = candidate
		}
	}
	b.hunt.mu.Unlock()
	if bait == nil {
		t.Fatal("no bait placed for attract")
	}
	if !b.hunt.attract(bait) {
		t.Fatal("attract failed to land a chompy")
	}
	b.hunt.mu.Lock()
	defer b.hunt.mu.Unlock()
	for npc, state := range b.hunt.birds {
		if state.player == p {
			return npc
		}
	}
	t.Fatal("attracted bird not tracked")
	return nil
}

func TestBigChompyQuestFlow(t *testing.T) {
	f, b := bcFixture(t)
	if b.quest.Key() != "big_chompy_bird_hunting" || b.quest.Def().QuestPoints != 2 {
		t.Fatalf("def = %+v, want big_chompy_bird_hunting 2 QP", b.quest.Def())
	}
	p, session := newTestPlayer("chompyFlow")
	rantz := 14793

	if got := p132Variant(b.selectVariant, p, rantz); got != bcPage+"/starting-off" {
		t.Fatalf("rantz variant = %q", got)
	}
	b.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rantz, Hook: bcStartHook})
	p86Stage(t, b.quest, p, bcStageStarted, "start")

	// Child shops: Bugs' tools and Fycie's feathers.
	p81Give(p, coinsItemID, 100)
	b.handleAction(bcAction(p, 1472, bcBugsToolsMessageID))
	if !p81Has(p, bcKnifeID, 1) || !p81Has(p, bcChiselID, 1) {
		t.Fatal("bugs tools not bought")
	}
	b.handleAction(bcAction(p, bcFycieNPCID, bcFycieFeathersMessageID))
	if got := p.Inventory().GetAmount(bcFeatherID); got != bcFycieFeatherAmount {
		t.Fatalf("feathers = %d, want %d", got, bcFycieFeatherAmount)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != 40 {
		t.Fatalf("coins after shops = %d, want 40", got)
	}
	// Test inventory has no stackable definitions; free
	// the feather slots before the arrows.
	p81Delete(p, bcFeatherID, bcFycieFeatherAmount-1)

	// Six ogre arrows hand in.
	p81Give(p, bcOgreArrowID, 6)
	if got := p132Variant(b.selectVariant, p, rantz); !strings.HasSuffix(got, "six-or-more-ogre-arrows") {
		t.Fatalf("arrows variant = %q", got)
	}
	b.handleAction(bcAction(p, rantz, "pzg8li"))
	p86Stage(t, b.quest, p, bcStageGivenArrows, "arrows handed in")
	if p81Has(p, bcOgreArrowID, 1) {
		t.Fatal("arrows not taken")
	}

	// Asking how chompys come advances to the children.
	b.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rantz, Option: "How do we make the chompys come?"})
	p86Stage(t, b.quest, p, bcStageKidsExplainedToads, "kids explained")

	// Cave, chest bellows, fill, inflate, show.
	b.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: bcCaveEntranceID, Option: "enter", HasOption: true})
	if p.Location() != bcCaveInside {
		t.Fatalf("cave landing = %v", p.Location())
	}
	b.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: bcLockedChestID, Option: "open", HasOption: true})
	p86Stage(t, b.quest, p, bcStageBellowsTaken, "bellows taken")
	if !p81Has(p, bcBellowsID, 1) {
		t.Fatal("bellows not taken from the chest")
	}
	b.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: bcSwampBubblesID, ItemID: bcBellowsID})
	if !p81Has(p, bcBellows3ID, 1) {
		t.Fatal("bellows not filled at the bubbles")
	}
	toad := game.NewNPC(bcSwampToadNPCID, p.Location())
	toad.SetRegistered(true)
	b.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NPC: toad, NpcID: bcSwampToadNPCID, Action: "Inflate"})
	if !p81Has(p, bcBloatedToadID, 1) || !p81Has(p, bcBellows2ID, 1) {
		t.Fatal("toad not inflated / bellows not stepped down")
	}
	b.handleAction(bcAction(p, rantz, bcShowToadMessageID))
	p86Stage(t, b.quest, p, bcStageShownToad, "toad shown")

	// Drop the bait in the clearing: the demonstration
	// runs once a bird is attracted (drive the hunt tick
	// until it lands; 1/5 every 25 ticks).
	p.SetLocation(bcToadClearing)
	drop := &plugins.PluginItemActionEvent{
		Player: p, ItemID: bcBloatedToadID, Option: "Drop"}
	b.handleItemAction(drop)
	if !drop.Handled {
		t.Fatal("bait drop not handled")
	}
	p86Stage(t, b.quest, p, bcStageWaitingChompy, "bait placed")
	bcAttract(t, b, p)
	if !session.hasMessage("A chompy swoops down!") {
		t.Fatal("demonstration swoop message missing")
	}
	// Demonstration: wait, missed, settle.
	f.processTicks(bcHuntWaitTicks + bcHuntShotTicks + bcHuntSettleTicks + 2)
	p86Stage(t, b.quest, p, bcStageRantzMissed, "rantz missed")

	// Rantz hands over the bow.
	b.handleAction(bcAction(p, rantz, bcGiveBowMessageID))
	p86Stage(t, b.quest, p, bcStageGivenBow, "bow given")
	if !bcHasBow(p) {
		t.Fatal("ogre bow not given")
	}

	// Hunt for real: bait, attract, shoot rules, kill,
	// pluck.
	p81Give(p, bcBloatedToadID, 1)
	p81Give(p, bcOgreArrowID, 10)
	b.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: bcBloatedToadID, Option: "Drop"})
	bird := bcAttract(t, b, p)
	// Can-attack gate: wrong weapon refused, bow+arrows
	// allowed. Bind combatant identities first so the
	// event Mobiles resolve AsPlayer/AsNPC.
	p.GetCombat()
	bird.GetCombat()
	attack := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &bird.Mobile}
	b.handleCanAttack(attack)
	if attack.Allow == nil || *attack.Allow {
		t.Fatal("attack without the ogre bow was allowed")
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(bcOgreBowID, 1))
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(bcOgreArrowID, 10))
	attack = &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &bird.Mobile}
	b.handleCanAttack(attack)
	if attack.Allow != nil && !*attack.Allow {
		t.Fatal("attack with bow and arrows was refused")
	}
	bird.SetLocation(game.Location{X: p.Location().X + 1, Y: p.Location().Y, Z: 0})
	b.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: bird, NpcID: bcChompyNPCID, Location: bird.Location()})
	p86Stage(t, b.quest, p, bcStageKilledChompy, "chompy killed")
	if !b.hunt.hasCarcass(p) {
		t.Fatal("carcass not tracked after the kill")
	}
	b.hunt.mu.Lock()
	var carcass *game.NPC
	for npc := range b.hunt.carcasses {
		carcass = npc
	}
	b.hunt.mu.Unlock()
	carcass.SetOwner(p)
	// Fixture never processes placement/interface close.
	p.SetInterfaceId(0)
	p.NeedsPlacement = false
	p81Delete(p, bcOgreArrowID, 9) // free a slot (no stacking in fixtures)
	b.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NPC: carcass, NpcID: bcDeadChompyID, Action: "Pluck"})
	if !p81Has(p, bcRawChompyID, 1) {
		t.Fatal("raw chompy not plucked")
	}

	// Ingredient order from the three lines.
	b.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: rantz,
		Text: "Rantz wants potato. We are particular about our chompy yumms."})
	p86Stage(t, b.quest, p, bcStageToldToCook, "told to cook")
	b.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 1472, Text: "I want cabbage with mine!"})
	b.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: bcFycieNPCID, Text: "Tomato for me!"})
	if p81Attr(p, bcRantzIngredientKey) != bcPotatoID ||
		p81Attr(p, bcBugsIngredientKey) != bcCabbageID ||
		p81Attr(p, bcFycieIngredientKey) != bcTomatoID {
		t.Fatal("ingredient order not recorded")
	}

	// Cook without the ingredients: refusal names them.
	cook := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: bcSpitRoastID, ItemID: bcRawChompyID,
		Location: bcSpitRoastTile}
	b.handleItemOnObject(cook)
	if !session.hasMessage("Remember what the Ogre family wanted? Rantz wanted potato. Fycie wanted tomato. Bugs wanted cabbage.") {
		t.Fatal("cook refusal did not name the ingredients")
	}
	p81Give(p, bcPotatoID, 1)
	p81Give(p, bcCabbageID, 1)
	p81Give(p, bcTomatoID, 1)
	b.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: bcSpitRoastID, ItemID: bcRawChompyID,
		Location: bcSpitRoastTile})
	p86Stage(t, b.quest, p, bcStageChompyCooked, "chompy cooked")
	if !p81Has(p, bcSeasonedChompy, 1) {
		t.Fatal("seasoned chompy not cooked")
	}

	// Hand it in: complete with the three XP rewards.
	fletchingBefore := p.Skills().Experience(game.SkillFletching)
	b.handleAction(bcAction(p, rantz, bcCompleteActionID))
	p86Stage(t, b.quest, p, bcStageComplete, "completion")
	if p81Has(p, bcSeasonedChompy, 1) {
		t.Fatal("seasoned chompy not taken")
	}
	if got := p.Skills().Experience(game.SkillFletching) - fletchingBefore; got <= 0 {
		t.Fatalf("fletching xp gained = %d, want > 0", got)
	}
	if !p132JournalHas(b.journal(p, b.quest, bcStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal missing")
	}
}

func TestBigChompyHatsAndPostQuestKills(t *testing.T) {
	_, b := bcFixture(t)
	p, _ := newTestPlayer("chompyHats")
	b.quest.SetStage(p, bcStageComplete)
	p81Give(p, bcOgreBowID, 1)

	// 30 kills claim the ogre bowman hat by its line.
	p.SetAttribute(bcKillsKey, 30)
	if got := b.claimableHat(p); got < 0 || bcHats[got].label != "ogre bowman" {
		t.Fatalf("claimable hat = %v, want ogre bowman", got)
	}
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 14793,
		Text: "This is the hat for an ogre bowman."})
	if !p81Has(p, 2978, 1) {
		t.Fatal("ogre bowman hat not granted")
	}
	// Claiming again does nothing new.
	b.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 14793,
		Text: "This is the hat for an ogre bowman."})
	if got := p.Inventory().GetAmount(2978); got != 1 {
		t.Fatalf("hats held = %d, want 1", got)
	}
	if got, ok := p132Condition(b.answerCondition, p, 14793,
		"the player has already claimed all newly claimable hats", ""); !ok || !got {
		t.Fatalf("all-claimed condition = %v,%v", got, ok)
	}

	// Post-quest kill increments the counter and varp.
	bait := &bcBait{player: p, at: p.Location()}
	bird := game.NewNPC(bcChompyNPCID, p.Location())
	bird.SetRegistered(true)
	b.hunt.mu.Lock()
	b.hunt.birds[bird] = &bcBird{npc: bird, player: p, bait: bait}
	b.hunt.mu.Unlock()
	b.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: bird, NpcID: bcChompyNPCID, Location: p.Location()})
	if got := b.kills(p); got != 31 {
		t.Fatalf("kills = %d, want 31", got)
	}

	// Requirement condition reads the three skills.
	q, _ := newTestPlayer("chompyReqs")
	if got, ok := p132Condition(b.answerCondition, q, 14793,
		"the player is missing at least one requirement", "THE8iv"); !ok || !got {
		t.Fatalf("missing-requirement = %v,%v", got, ok)
	}
	q.Skills().SetMaxLevel(game.SkillRanged, 30)
	q.Skills().SetMaxLevel(game.SkillCooking, 30)
	q.Skills().SetMaxLevel(game.SkillFletching, 5)
	if got, ok := p132Condition(b.answerCondition, q, 14793,
		"the player is missing at least one requirement", "THE8iv"); !ok || got {
		t.Fatalf("requirements-met = %v,%v", got, ok)
	}
}

func TestBigChompyBaitLifecycle(t *testing.T) {
	f, b := bcFixture(t)
	p, session := newTestPlayer("chompyBait")
	b.quest.SetStage(p, bcStageShownToad)
	p.SetLocation(bcToadClearing)
	p81Give(p, bcBloatedToadID, 2)

	// Release frees one toad with the overhead.
	b.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: bcBloatedToadID, Option: "Release", Slot: 0})
	if got := p.Inventory().GetAmount(bcBloatedToadID); got != 1 {
		t.Fatalf("toads after release = %d, want 1", got)
	}

	// Place bait; a second at the same tile is refused
	// by the hunt (the drop handler consumes only on
	// success).
	b.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: bcBloatedToadID, Option: "Drop"})
	p86Stage(t, b.quest, p, bcStageWaitingChompy, "bait placed")
	p81Give(p, bcBloatedToadID, 1)
	if b.hunt.place(p) {
		t.Fatal("second bait at the same tile was placed")
	}
	if !session.hasMessage("There is a bloated toad already placed at this location.") {
		t.Fatal("duplicate bait message missing")
	}

	// Bait expiry returns the stage to shown-toad when
	// nothing was attracted (age it past the lifetime).
	b.hunt.mu.Lock()
	for _, bait := range b.hunt.baits {
		bait.age = bcBaitLifetime
		bait.attracted = true // keep the roll out of it
	}
	b.hunt.mu.Unlock()
	f.processTicks(2)
	p86Stage(t, b.quest, p, bcStageShownToad, "bait expired")

	// Login during the wait also resets to shown-toad.
	b.quest.SetStage(p, bcStageWaitingChompy)
	b.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	p86Stage(t, b.quest, p, bcStageShownToad, "login reset")
}
