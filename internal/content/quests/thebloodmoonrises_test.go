package quests

import (
	"testing"

	"osrs-go-server/internal/game"
)

func p170cBloodReady(env *p170cEnv, p *game.Player) {
	env.completeStub(p, "sins_of_the_father")
	env.completeStub(p, "a_night_at_the_theatre")
	for _, req := range bmrRequiredSkills {
		p.Skills().SetMaxLevel(req.skill, req.level)
	}
}

func TestBloodMoonRegistration(t *testing.T) {
	env := newP170cEnv(t)
	def := env.blood.quest.Def()
	if def.Key != "the_blood_moon_rises" || def.VarpID != 5618 ||
		def.VarbitID != 15464 || def.QuestPoints != 4 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 10 || *def.CompletionValue != 110 {
		t.Fatalf("started/completion = %d/%d", *def.StartedValue, *def.CompletionValue)
	}
	if def.RewardItemID == nil || *def.RewardItemID != bmrTomeItem {
		t.Fatalf("reward item = %v", def.RewardItemID)
	}
	p, _ := newTestPlayer("bloodreg")
	if journal := def.BuildJournal(p, env.blood.quest, 0, nil); len(journal) == 0 {
		t.Fatal("empty journal at stage 0")
	}
	if got := env.blood.nativeStage(bmrStageComplete, p); got != 178 {
		t.Fatalf("nativeStage(complete) = %d, want 178", got)
	}
	if got := env.blood.nativeStage(bmrStageStarted, p); got != 2 {
		t.Fatalf("nativeStage(started) = %d, want 2", got)
	}
}

func TestBloodMoonStartGateAndStages(t *testing.T) {
	env := newP170cEnv(t)
	p, _ := newTestPlayer("bloodstart")
	env.blood.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: bmrStartHook})
	if env.blood.stage(p) != 0 {
		t.Fatalf("started without requirements, stage %d", env.blood.stage(p))
	}
	p170cBloodReady(env, p)
	env.blood.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: bmrStartHook})
	if env.blood.stage(p) != bmrStageStarted {
		t.Fatalf("stage = %d, want %d", env.blood.stage(p), bmrStageStarted)
	}
	// ACTION_STAGE advances, never backwards.
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "gzCVlH"})
	if env.blood.stage(p) != bmrStageSlepe {
		t.Fatalf("stage = %d, want Slepe %d", env.blood.stage(p), bmrStageSlepe)
	}
	env.blood.advance(p, bmrStageStarted)
	if env.blood.stage(p) != bmrStageSlepe {
		t.Fatal("advance went backwards")
	}
	if chapter := env.blood.chapter(bmrStageCastle); chapter != "escape-from-castle-drakan" {
		t.Fatalf("castle chapter = %q", chapter)
	}
}

func TestBloodMoonCastleExitGate(t *testing.T) {
	env := newP170cEnv(t)
	p, _ := newTestPlayer("bloodcastle")
	env.blood.quest.SetStage(p, bmrStageCastle)
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "XqVfhB"})
	if env.blood.stage(p) != bmrStageCastle {
		t.Fatal("left castle without throne key")
	}
	p.SetAttribute(bmrThroneAttr, map[string]any{"keyClaimed": true})
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "XqVfhB"})
	if env.blood.stage(p) != bmrStageCastle {
		t.Fatal("left castle without destroying blood stockpile")
	}
	p.SetAttribute(bmrRefinerAttr, map[string]any{"destroyed": true})
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "XqVfhB"})
	if env.blood.stage(p) != bmrStageEscape {
		t.Fatalf("stage = %d, want escape %d", env.blood.stage(p), bmrStageEscape)
	}
}

func TestBloodMoonSiegeGateAndComplete(t *testing.T) {
	env := newP170cEnv(t)
	p, _ := newTestPlayer("bloodsiege")
	env.blood.quest.SetStage(p, bmrStagePreparations)
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Sut83Q"})
	if env.blood.stage(p) != bmrStagePreparations {
		t.Fatal("siege started without preparations")
	}
	prep := map[string]any{}
	for _, field := range []string{
		"introComplete", "stewFed", "safalaanAnswered", "preparationsDiscussed",
		"flail", "stakes", "stakesConversationComplete", "veliafFirstTalkComplete",
		"vanesculaTalkComplete", "veliafFollowupComplete", "sugadintiReady",
	} {
		prep[field] = true
	}
	p.SetAttribute(bmrPrepAttr, prep)
	p81Give(p, bmrHallowedFlail, 1)
	p81Give(p, bmrBlisterStakes, 1)
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Sut83Q"})
	if env.blood.stage(p) != bmrStageSiege {
		t.Fatalf("stage = %d, want siege %d", env.blood.stage(p), bmrStageSiege)
	}
	// Completion needs the final stage + Drakan defeated.
	env.blood.quest.SetStage(p, bmrStageFinal)
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "BzMe5D"})
	if env.blood.quest.IsComplete(p) {
		t.Fatal("completed without defeating Drakan")
	}
	p.SetAttribute(bmrDrakanDoneAttr, true)
	env.blood.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "BzMe5D"})
	if !env.blood.quest.IsComplete(p) {
		t.Fatal("not complete after final action")
	}
	if !p81Has(p, bmrTomeItem, 1) {
		t.Fatal("tome reward not given")
	}
}
