// Vampyre Slayer tests: the Morgan/Harlow variant
// matrix, start + warning, beer/stake hand-overs, the
// garlic cupboard, and Count Draynor regeneration and
// completion.
package quests

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeCountDefinition gives Count Draynor a real
// hitpoints maximum (the DEFAULT definition reads 10,
// below the 20-point regeneration heal).
type fakeCountDefinition struct{}

func (fakeCountDefinition) Size() int                       { return 1 }
func (fakeCountDefinition) IsAggressive() bool              { return true }
func (fakeCountDefinition) BuildsAggressionTolerance() bool { return true }
func (fakeCountDefinition) CombatFollowDistance() int       { return 7 }
func (fakeCountDefinition) AggressionRange(float64) int     { return 5 }
func (fakeCountDefinition) HuntRange() int                  { return 3 }
func (fakeCountDefinition) CombatLevel() int                { return 43 }
func (fakeCountDefinition) Respawn() int                    { return 25 }
func (fakeCountDefinition) Hitpoints() int                  { return 40 }
func (fakeCountDefinition) AttackType() definition.CombatType {
	return definition.CombatTypeMelee
}

func vampyreOf(h *harness) *vampyreSlayer {
	return &vampyreSlayer{rt: h.rt, quest: h.rt.questByKey("vampyre_slayer")}
}

type fakeQuestObjectDef struct {
	id           int
	interactions []string
}

func (d *fakeQuestObjectDef) ID() int                   { return d.id }
func (d *fakeQuestObjectDef) Name() string              { return "Cupboard" }
func (d *fakeQuestObjectDef) SizeX() int                { return 1 }
func (d *fakeQuestObjectDef) SizeY() int                { return 1 }
func (d *fakeQuestObjectDef) BlockingMask() int         { return 0 }
func (d *fakeQuestObjectDef) Interactions() []string    { return d.interactions }
func (d *fakeQuestObjectDef) IsClippedDecoration() bool { return false }

func TestVampyreVariantMatrix(t *testing.T) {
	h := newHarness(t)
	v := vampyreOf(h)
	p, _ := newTestPlayer("vampvariant")
	morgan := func() *plugins.NpcDialogueVariantChoice {
		return v.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 16274})
	}
	harlow := func() *plugins.NpcDialogueVariantChoice {
		return v.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 16277})
	}
	if got := morgan(); got == nil || got.Variant != "starting-off" {
		t.Fatalf("morgan stage 0 = %+v", got)
	}
	if got := harlow(); got == nil || got.Page != "Dr Harlow" {
		t.Fatalf("harlow stage 0 = %+v", got)
	}
	v.quest.SetStage(p, vampyreStageStarted)
	if got := morgan(); got == nil || got.Variant != "starting-off-talking-to-morgan-again" {
		t.Fatalf("morgan stage 1 = %+v", got)
	}
	if got := harlow(); got == nil || got.Variant != "dr-harlow" {
		t.Fatalf("harlow stage 1 = %+v", got)
	}
	v.quest.SetStage(p, vampyreStageHarlow)
	if got := morgan(); got == nil || got.Variant != "dr-harlow-returning-to-morgan" {
		t.Fatalf("morgan stage 2 no garlic = %+v", got)
	}
	p.Inventory().Add(game.NewItem(garlicItemID, 1), true)
	if got := morgan(); got == nil || got.Variant != "starting-off-talking-to-morgan-again" {
		t.Fatalf("morgan stage 2 garlic = %+v", got)
	}
	if got := harlow(); got == nil || got.Variant != "dr-harlow-talking-to-him-again" {
		t.Fatalf("harlow stage 2 no stake = %+v", got)
	}
	p.Inventory().Add(game.NewItem(stakeItemID, 1), true)
	if got := harlow(); got == nil || got.Variant != "dr-harlow-talking-to-dr-harlow-after-getting-the-stake" {
		t.Fatalf("harlow stage 2 stake = %+v", got)
	}
	v.quest.SetStage(p, vampyreStageComplete)
	if got := morgan(); got == nil || got.Page != "Morgan" || got.Variant != "after-vampyre-slayer-first-time" {
		t.Fatalf("morgan complete first = %+v", got)
	}
	if got := morgan(); got == nil || got.Variant != "after-vampyre-slayer-subsequent-times" {
		t.Fatalf("morgan complete subsequent = %+v", got)
	}
	if got := harlow(); got == nil || got.Page != "Dr Harlow" || got.Variant != "standard-dialogue" {
		t.Fatalf("harlow complete = %+v", got)
	}
}

func TestVampyreStartBeerStake(t *testing.T) {
	h := newHarness(t)
	v := vampyreOf(h)
	p, session := newTestPlayer("vampstart")

	// Low combat warning on the start menu.
	menu := &game.NpcDialogueMenuEvent{Player: p, NPCID: 3479, Prompt: "Start the Vampyre Slayer quest?"}
	v.warnBeforeStart(menu)
	if menu.Warning == "" {
		t.Fatal("no low-combat warning")
	}

	v.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3479, Hook: vampyreStartHook})
	if got := v.quest.GetStage(p); got != vampyreStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := session.GetVarp(vampyreVarp); got != vampyreStageStarted {
		t.Fatalf("varp 178 = %d, want 1", got)
	}
	if !session.hasMessage(vampyreStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}

	// Harlow's beer-request line advances to stage 2.
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: 3480, Text: "Huh? No, I don't think ssho. Now, buy ush a beer."}
	v.handleLine(line)
	if line.After == nil {
		t.Fatal("beer line set no After")
	}
	line.After()
	if got := v.quest.GetStage(p); got != vampyreStageHarlow {
		t.Fatalf("stage = %d, want 2", got)
	}

	// Beer hand-over consumes the beer.
	p.Inventory().Add(game.NewItem(beerItemID, 1), true)
	beer := &game.NpcDialogueActionEvent{Player: p, NPCID: 3480, StepID: vampyreBeerMessageID}
	v.handleAction(beer)
	if got := p.Inventory().GetAmount(beerItemID); got != 0 {
		t.Fatalf("beer left = %d, want 0", got)
	}
	if beer.Box == nil || len(beer.Box.Items) != 1 || beer.Box.Items[0] != beerItemID {
		t.Fatalf("beer box = %+v", beer.Box)
	}

	// Stake hand-over, once.
	stake := &game.NpcDialogueActionEvent{Player: p, NPCID: 3480, StepID: "jJK9QV"}
	v.handleAction(stake)
	if got := p.Inventory().GetAmount(stakeItemID); got != 1 {
		t.Fatalf("stake = %d, want 1", got)
	}
	if !vampyreAttrBool(p, vampyreStakeReceivedAttribute) {
		t.Fatal("stake-received not flagged")
	}
	again := &game.NpcDialogueActionEvent{Player: p, NPCID: 3480, StepID: "Za1uIb"}
	v.handleAction(again)
	if !again.Handled || p.Inventory().GetAmount(stakeItemID) != 1 {
		t.Fatalf("second stake handled=%v amount=%d", again.Handled, p.Inventory().GetAmount(stakeItemID))
	}

	// Conditions.
	ask := func(text string) *bool {
		return v.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 3480},
			Text:               text,
		})
	}
	if got := ask("If the player has the stake:"); got == nil || !*got {
		t.Fatalf("has stake = %v", got)
	}
	if got := ask("If the player does not have a beer:"); got == nil || !*got {
		t.Fatalf("no beer = %v", got)
	}
	if got := ask("combat level less than 20"); got == nil || *got {
		t.Fatalf("combat condition = %v, want false", got)
	}
}

func TestVampyreGarlicCupboard(t *testing.T) {
	h := newHarness(t)
	v := vampyreOf(h)
	p, session := newTestPlayer("vampgarlic")
	event := &plugins.ObjectInteractionEvent{
		Player: p, Object: fakeObject{id: garlicCupboardOpenID},
		Definition: &fakeQuestObjectDef{id: garlicCupboardOpenID, interactions: []string{"Search", "Close"}},
		ObjectID:   garlicCupboardOpenID, ClickType: 1,
	}
	v.useGarlicCupboard(event)
	if !event.Handled {
		t.Fatal("search not handled")
	}
	if got := p.Inventory().GetAmount(garlicItemID); got != 1 {
		t.Fatalf("garlic = %d, want 1", got)
	}
	if !session.hasMessage("The cupboard contains garlic. You take a clove.") {
		t.Fatalf("garlic message missing: %v", session.messages)
	}
	other := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 9999, ClickType: 1,
		Definition: &fakeQuestObjectDef{id: 9999, interactions: []string{"Search"}},
	}
	v.useGarlicCupboard(other)
	if other.Handled {
		t.Fatal("foreign object handled")
	}
}

func TestVampyreCountRegenerationAndKill(t *testing.T) {
	h := newHarness(t)
	v := vampyreOf(h)
	p, session := newTestPlayer("vampcount")
	v.quest.SetStage(p, vampyreStageHarlow)
	count := game.NewNPC(countDraynorNPCID, game.Location{X: 2952, Y: 3452, Z: 0})
	count.SetRegistered(true)
	count.SetDefinition(fakeCountDefinition{})
	p.GetCombat() // bind the player combat identity
	count.GetCombat().AddDamage(&p.Mobile, 10)
	count.SetHitpoints(0)

	// No stake/hammer: regenerates to 20, death prevented.
	event := &plugins.NpcBeforeDeathEvent{NPC: count}
	v.handleNpcBeforeDeath(event)
	if !event.PreventDeath {
		t.Fatal("death not prevented without stake")
	}
	if got := count.CurrentHitpoints(); got != vampyreRegenerateHP {
		t.Fatalf("regenerated HP = %d, want 20", got)
	}
	if !session.hasMessage("<col=ff3045>The vampyre seems to regenerate!") {
		t.Fatalf("regenerate message missing: %v", session.messages)
	}

	// Stake without hammer: still regenerates, extra line.
	p.Inventory().Add(game.NewItem(stakeItemID, 1), true)
	count.SetHitpoints(0)
	event = &plugins.NpcBeforeDeathEvent{NPC: count}
	v.handleNpcBeforeDeath(event)
	if !event.PreventDeath || !session.hasMessage("<col=ff3045>You're unable to push the stake far enough in!") {
		t.Fatalf("stake-only prevented=%v messages=%v", event.PreventDeath, session.messages)
	}

	// Stake + hammer: death proceeds, hammering message
	// next tick, death completes and consumes the stake.
	p.Inventory().Add(game.NewItem(hammerItemID, 1), true)
	count.SetHitpoints(0)
	event = &plugins.NpcBeforeDeathEvent{NPC: count}
	v.handleNpcBeforeDeath(event)
	if event.PreventDeath {
		t.Fatal("death prevented with stake and hammer")
	}
	h.tasks.Process(1)
	if !session.hasMessage("<col=ff3045>You hammer the stake into the vampyre's chest!") {
		t.Fatalf("hammer message missing: %v", session.messages)
	}
	v.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: count, NpcID: countDraynorNPCID})
	if !v.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := session.GetVarp(vampyreVarp); got != vampyreStageComplete {
		t.Fatalf("varp 178 = %d, want 3", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 3 {
		t.Fatalf("quest points = %d, want 3", got)
	}
	if got := p.Inventory().GetAmount(stakeItemID); got != 0 {
		t.Fatalf("stake left = %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillAttack); got < vampyreAttackXP {
		t.Fatalf("attack XP = %d, want >= 4825", got)
	}
	lines := v.journal(p, v.quest, vampyreStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}
