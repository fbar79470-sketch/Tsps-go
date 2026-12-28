// Ghost disciple tests (Disciples.Ectofuntus.js):
// variant priority, the four conditions, the [number]
// line rewrites and the hand-overs.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func discipleContext(p *game.Player) *plugins.NpcDialogueContext {
	return &plugins.NpcDialogueContext{
		Player:     p,
		NpcID:      2988,
		Definition: fakeNpcDef{id: 2988, name: ghostDiscipleName},
	}
}

func wearAmulet(p *game.Player, id int) {
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(id, 1))
}

func TestDiscipleVariants(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("talker", game.Location{X: 3659, Y: 3522, Z: 0})

	// No ghostspeak: the wooo variant, even with tokens.
	e.setTokens(p, 10)
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != noGhostspeakVariant {
		t.Errorf("variant = %+v, want %q", got, noGhostspeakVariant)
	}
	// Amulet + tokens: claiming.
	wearAmulet(p, GhostspeakAmuletID)
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != claimVariant {
		t.Errorf("variant = %+v, want %q", got, claimVariant)
	}
	// Morytania legs 3 understand too.
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(-1, 0))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(MorytaniaLegs3ID, 1))
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != claimVariant {
		t.Errorf("legs variant = %+v, want %q", got, claimVariant)
	}
	// The 18651 legs do NOT understand (TS reads only
	// 13113-13115).
	p.Equipment().SetItem(game.LegSlot, game.NewItem(18651, 1))
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != noGhostspeakVariant {
		t.Errorf("18651 variant = %+v, want %q", got, noGhostspeakVariant)
	}
	// Understood, no tokens, diary unanswered: default.
	wearAmulet(p, GhostspeakAmulet2ID)
	e.setTokens(p, 0)
	if got := e.dialogueVariant(discipleContext(p)); got != nil {
		t.Errorf("variant = %+v, want nil (default)", got)
	}
	// Diary answered complete: the bonecrusher variant.
	e.diaryIsComplete = func(player *game.Player, diary, tier string) (bool, bool) {
		if diary != "morytania" || tier != "hard" {
			t.Errorf("diary query = %q/%q, want morytania/hard", diary, tier)
		}
		return true, true
	}
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != bonecrusherVariant {
		t.Errorf("diary variant = %+v, want %q", got, bonecrusherVariant)
	}
	// Tokens still outrank the diary variant.
	e.setTokens(p, 5)
	if got := e.dialogueVariant(discipleContext(p)); got == nil || got.Variant != claimVariant {
		t.Errorf("tokens+diary variant = %+v, want %q", got, claimVariant)
	}
	// Another NPC: no answer.
	other := discipleContext(p)
	other.Definition = fakeNpcDef{id: 1, name: "Man"}
	if got := e.dialogueVariant(other); got != nil {
		t.Errorf("other-npc variant = %+v, want nil", got)
	}
}

func conditionEvent(p *game.Player, text string) *plugins.NpcDialogueConditionEvent {
	return plugins.NewNpcDialogueConditionEvent(*discipleContext(p), text, "", false)
}

func TestDiscipleConditions(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("claimer", game.Location{X: 3659, Y: 3522, Z: 0})
	e.setTokens(p, 25)

	if got := e.dialogueCondition(conditionEvent(p, roomInventoryCondition)); got == nil || !*got {
		t.Errorf("room condition = %v, want true", got)
	}
	if got := e.dialogueCondition(conditionEvent(p, fullInventoryCondition)); got == nil || *got {
		t.Errorf("full condition = %v, want false", got)
	}
	// Fill the inventory: no room for the token stack.
	for i := 0; i < 28; i++ {
		give(p, PotID, 1)
	}
	if got := e.dialogueCondition(conditionEvent(p, fullInventoryCondition)); got == nil || !*got {
		t.Errorf("full-inventory condition = %v, want true", got)
	}
	if got := e.dialogueCondition(conditionEvent(p, roomInventoryCondition)); got == nil || *got {
		t.Errorf("room condition (full) = %v, want false", got)
	}
	// Unknown prose: no answer. Trimmed prose still
	// answers.
	if got := e.dialogueCondition(conditionEvent(p, "If the player is happy:")); got != nil {
		t.Errorf("unknown condition = %v, want nil", got)
	}
	if got := e.dialogueCondition(conditionEvent(p, "  "+fullInventoryCondition+"  ")); got == nil || !*got {
		t.Errorf("padded full condition = %v, want true", got)
	}
}

func TestDiscipleBonecrusherConditions(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("crusher", game.Location{X: 3659, Y: 3522, Z: 0})

	if got := e.dialogueCondition(conditionEvent(p, noBonecrusherCondition)); got == nil || !*got {
		t.Errorf("no-bonecrusher = %v, want true", got)
	}
	if got := e.dialogueCondition(conditionEvent(p, hasBonecrusherCondition)); got == nil || *got {
		t.Errorf("has-bonecrusher = %v, want false", got)
	}
	// In the bank counts as owned.
	p.Bank(0).Adds(BonecrusherID, 1)
	if got := e.dialogueCondition(conditionEvent(p, hasBonecrusherCondition)); got == nil || !*got {
		t.Errorf("has-bonecrusher (banked) = %v, want true", got)
	}
	if got := e.dialogueCondition(conditionEvent(p, noBonecrusherCondition)); got == nil || *got {
		t.Errorf("no-bonecrusher (banked) = %v, want false", got)
	}
	// Carried counts too.
	p2, _ := newTestPlayer("carrier", game.Location{X: 3659, Y: 3522, Z: 0})
	give(p2, BonecrusherID, 1)
	if got := e.dialogueCondition(conditionEvent(p2, hasBonecrusherCondition)); got == nil || !*got {
		t.Errorf("has-bonecrusher (carried) = %v, want true", got)
	}
}

func lineEvent(p *game.Player, text string) *game.NpcDialogueLineEvent {
	return &game.NpcDialogueLineEvent{
		Player:         p,
		NPCID:          2988,
		DefinitionName: ghostDiscipleName,
		DefinitionID:   2988,
		Text:           text,
	}
}

func TestDiscipleClaimLine(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("claimer", game.Location{X: 3659, Y: 3522, Z: 0})
	e.setTokens(p, 1000)

	ev := lineEvent(p, claimLine)
	e.dialogueLine(ev)
	if want := "Certainly, mortal. Here's 1,000 ectotokens."; ev.Text != want {
		t.Errorf("claim line = %q, want %q (en-GB grouping)", ev.Text, want)
	}
	if ev.Before == nil {
		t.Fatalf("claim line has no Before hand-over")
	}
	ev.Before()
	if got := countItem(p, EctoTokenID); got != 1000 {
		t.Errorf("tokens carried = %d, want 1000", got)
	}
	if got := e.tokens(p); got != 0 {
		t.Errorf("unclaimed = %d, want 0", got)
	}

	// The no-room line rewrites the number but arms no
	// hand-over.
	e.setTokens(p, 42)
	ev2 := lineEvent(p, noRoomLine)
	e.dialogueLine(ev2)
	if want := "I have 42 ectotokens waiting for you mortal, but you do not have room in your inventory for them."; ev2.Text != want {
		t.Errorf("no-room line = %q, want %q", ev2.Text, want)
	}
	if ev2.Before != nil {
		t.Errorf("no-room line armed a hand-over, want none")
	}

	// A claim with a full inventory hands nothing over
	// (claimTokens re-checks the room).
	p2, _ := newTestPlayer("full", game.Location{X: 3659, Y: 3522, Z: 0})
	e.setTokens(p2, 5)
	for i := 0; i < 28; i++ {
		give(p2, PotID, 1)
	}
	ev3 := lineEvent(p2, claimLine)
	e.dialogueLine(ev3)
	ev3.Before()
	if got := e.tokens(p2); got != 5 {
		t.Errorf("unclaimed after full claim = %d, want 5", got)
	}
}

func TestDiscipleBonecrusherLine(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("crusher", game.Location{X: 3659, Y: 3522, Z: 0})
	ev := lineEvent(p, bonecrusherLine)
	e.dialogueLine(ev)
	if ev.Before == nil {
		t.Fatalf("bonecrusher line has no Before hand-over")
	}
	ev.Before()
	if got := countItem(p, BonecrusherID); got != 1 {
		t.Errorf("bonecrushers = %d, want 1", got)
	}
	// Already owned: no second crusher.
	ev.Before()
	if got := countItem(p, BonecrusherID); got != 1 {
		t.Errorf("bonecrushers after repeat = %d, want 1", got)
	}
	// Another NPC's identical line is untouched.
	other := lineEvent(p, bonecrusherLine)
	other.DefinitionName = "Man"
	e.dialogueLine(other)
	if other.Before != nil {
		t.Errorf("other NPC line armed a hand-over")
	}
}

func TestFormatGrouped(t *testing.T) {
	for n, want := range map[int]string{
		0: "0", 5: "5", 42: "42", 100: "100", 1000: "1,000",
		12345: "12,345", 1000000: "1,000,000",
	} {
		if got := formatGrouped(n); got != want {
			t.Errorf("formatGrouped(%d) = %q, want %q", n, got, want)
		}
	}
}
