package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestDeathToTheDorgeshuunRegisteredAndGate(t *testing.T) {
	env := newP161aEnv(t)
	q := env.dorgesh
	quest := env.rt.questByKey("death_to_the_dorgeshuun")
	if quest == nil || quest.Def().QuestPoints != 1 {
		t.Fatalf("quest = %v, want registered with 1 QP", quest)
	}
	p, _ := p161aPlayer("dtd-gate")
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: 5328, Action: "Talk-to"}
	if q.talkMistag(event) {
		t.Fatal("Mistag talked without The Lost Tribe complete")
	}
	env.completeStub(p, "the_lost_tribe")
	if !q.talkMistag(event) || !event.Handled {
		t.Fatal("Mistag did not talk after The Lost Tribe")
	}
	q.handleDialogueHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 5328, Hook: dtdStartHook,
	})
	if q.stage(p) != dtdStageStarted {
		t.Fatalf("stage = %d, want started", q.stage(p))
	}
	if got := quest.VarbitValue(dtdStageTouring, p); got != 3 {
		t.Fatalf("wire stage for touring = %d, want 3", got)
	}
}

func TestDeathToTheDorgeshuunRobesAndTour(t *testing.T) {
	env := newP161aEnv(t)
	q := env.dorgesh
	p, _ := p161aPlayer("dtd-tour")
	q.quest.SetStage(p, dtdStageStarted)
	for _, pair := range dtdHamItems {
		p81Give(p, pair[0], 2)
	}
	if !q.hasTwoRobeSets(p) {
		t.Fatal("two robe sets not detected")
	}
	q.handleDialogueAction(&game.NpcDialogueActionEvent{Player: p, StepID: "ottYm8"})
	if q.stage(p) != dtdStageTouring {
		t.Fatalf("stage = %d, want touring", q.stage(p))
	}
	for _, pair := range dtdHamItems {
		if !p81Has(p, pair[0], 1) || p81Has(p, pair[0], 2) {
			t.Fatalf("robe item %d amount wrong after hand-in", pair[0])
		}
	}
	// Tour stops set their bits.
	duke := &plugins.NpcInteractionEvent{Player: p, NpcID: 4287, Action: "Talk-to"}
	q.talkDuke(duke)
	if !q.hasBit(p, dtdBitDuke) {
		t.Fatal("duke tour bit not set")
	}
	q.handleDialogueCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "1Ciw7b",
	})
	if q.stage(p) != dtdStageTourDone {
		t.Fatalf("stage = %d, want tour done", q.stage(p))
	}
}

func TestDeathToTheDorgeshuunGuardSniping(t *testing.T) {
	env := newP161aEnv(t)
	q := env.dorgesh
	p, _ := p161aPlayer("dtd-guards")
	q.quest.SetStage(p, dtdStageTrapdoor)
	for i := 0; i < 5; i++ {
		event := &plugins.NpcInteractionEvent{
			Player: p, NpcID: 4522 + i, Action: "Talk-to",
		}
		if !q.talkStoreGuard(event) {
			t.Fatalf("store guard %d talk not handled", i)
		}
	}
	if q.guardsKilled(p) != 5 {
		t.Fatalf("guards killed = %d, want 5", q.guardsKilled(p))
	}
}

func TestDeathToTheDorgeshuunCompletionJournal(t *testing.T) {
	env := newP161aEnv(t)
	q := env.dorgesh
	p, _ := p161aPlayer("dtd-journal")
	for _, stage := range []int{0, dtdStageStarted, dtdStageTouring,
		dtdStageInfiltrate, dtdStageJailed, dtdStageTears,
		dtdStageMill, dtdStageComplete} {
		if lines := q.buildJournal(p, q.quest, stage, nil); len(lines) == 0 {
			t.Fatalf("journal empty at stage %d", stage)
		}
	}
}
