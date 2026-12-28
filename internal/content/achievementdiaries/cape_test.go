package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// completeAllDiaries finishes every tier of every diary
// (test setup for the cape).
func completeAllDiaries(t *testing.T, s *state, p *game.Player) {
	t.Helper()
	for _, diary := range s.tables.Diaries {
		for _, tier := range Tiers {
			completeDiaryTier(t, s, p, diary.Key, tier)
		}
	}
	if !s.allComplete(p) {
		t.Fatal("allComplete false after completing every tier")
	}
}

func TestDiaryCapeVariantAndCondition(t *testing.T) {
	s := testState(t)
	fremennikEmit(s, nil, nil, nil, nil)
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: 5527}
	if choice := s.diaryCapeVariant(ctx); choice != nil {
		t.Fatal("cape variant before all diaries complete")
	}
	completeAllDiaries(t, s, p)
	choice := s.diaryCapeVariant(ctx)
	if choice == nil || choice.Variant != diaryCapeCompleteVariant {
		t.Fatalf("cape variant = %+v", choice)
	}
	p.Bank(0).Adds(19476, 1)
	choice = s.diaryCapeVariant(ctx)
	if choice == nil || choice.Variant != diaryCapeOwnedVariant {
		t.Fatalf("owned cape variant = %+v", choice)
	}
	// Conditions: coins and space branches.
	condition := func(stepID string) *bool {
		return s.diaryCapeCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: *ctx, StepID: stepID})
	}
	if answer := condition("rY_q1o"); answer == nil || !*answer {
		t.Fatal("not-enough-coins condition false with no coins")
	}
	p.Inventory().SetItem(0, game.NewItem(995, 99000))
	if answer := condition("AvsC0t"); answer == nil || !*answer {
		t.Fatal("coins+space condition false with coins and space")
	}
	if answer := condition("Q8V1Xr"); answer == nil || *answer {
		t.Fatal("coins+no-space condition true with space free")
	}
	if answer := condition("unknown-step"); answer != nil {
		t.Fatal("unknown condition step answered")
	}
	if answer := s.diaryCapeCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 1},
		StepID:             "AvsC0t"}); answer != nil {
		t.Fatal("condition answered for another NPC")
	}
}

// stackableCoins makes coins stack (no item definitions in
// tests otherwise, so DeleteNumber would take the stack).
type stackableCoins struct{ game.ItemDefinitionSource }

func (stackableCoins) IsStackable(id int) bool { return id == 995 }

func TestDiaryCapeSaleAndHood(t *testing.T) {
	s := testState(t)
	questCape := false
	s.emitHook = func(name string, payload any) {
		if name == "quest-cape:can-use" {
			if request, ok := payload.(map[string]any); ok {
				request["canUse"] = questCape
			}
		}
	}
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	p.SetItemDefinitions(stackableCoins{})
	completeAllDiaries(t, s, p)
	action := func(stepID string) map[string]any {
		payload := map[string]any{"player": p, "npcId": 5527,
			"kind": "message", "stepId": stepID}
		s.diaryCapeAction(payload)
		return payload
	}
	// No coins: sale refused, dialogue ended.
	if payload := action("TkdagW"); payload["end"] != true {
		t.Fatal("sale without coins not ended")
	}
	// Sale: coins taken, cape + hood given.
	p.Inventory().SetItem(0, game.NewItem(995, 100000))
	action("TkdagW")
	if got := p.Inventory().GetAmount(995); got != 1000 {
		t.Fatalf("coins after sale = %d, want 1000", got)
	}
	if !p.Inventory().Contains(19476) || !p.Inventory().Contains(13070) {
		t.Fatal("cape/hood not given")
	}
	// Receipt step is handled descriptively.
	receipt := map[string]any{"player": p, "npcId": 5527,
		"stepId": "IrG5Gq", "action": "receive"}
	s.diaryCapeAction(receipt)
	if receipt["handled"] != true {
		t.Fatal("receipt step not handled")
	}
	// Replacement hood while owning the cape.
	p.Inventory().DeleteNumber(13070, 1)
	action("wOENj7")
	if !p.Inventory().Contains(13070) {
		t.Fatal("replacement hood not given")
	}
	// Replacement cape is trimmed when the quest cape is usable.
	p.Inventory().SetItem(0, game.NewItem(995, 99000))
	questCape = true
	action("VYbFWp")
	if !p.Inventory().Contains(13069) {
		t.Fatal("trimmed replacement cape not given")
	}
	// Hood refused without owning a cape.
	p2 := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	completeAllDiaries(t, s, p2)
	payload := map[string]any{"player": p2, "npcId": 5527,
		"kind": "message", "stepId": "wOENj7"}
	s.diaryCapeAction(payload)
	if payload["end"] != true || p2.Inventory().Contains(13070) {
		t.Fatal("hood given without owning a cape")
	}
}
