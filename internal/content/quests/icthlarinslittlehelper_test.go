package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestIcthlarinsLittleHelperRegisteredAndGate(t *testing.T) {
	env := newP161aEnv(t)
	q := env.ilh
	quest := env.rt.questByKey("ictlharins_little_helper")
	if quest == nil || quest.Def().QuestPoints != 2 {
		t.Fatalf("quest = %v, want registered with 2 QP", quest)
	}
	p, session := p161aPlayer("ilh-gate")
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: 4193, Hook: ilhStartHook,
	}
	q.handleStartHook(hook)
	if q.stage(p) != 0 {
		t.Fatalf("stage = %d without Gertrude's Cat, want 0", q.stage(p))
	}
	if !session.hasMessage("You must complete Gertrude's Cat to start this quest.") {
		t.Fatalf("messages = %v, want prerequisite refusal", session.messages)
	}
	env.completeStub(p, "gertrudes_cat")
	q.handleStartHook(hook)
	if q.stage(p) != ilhStageStarted {
		t.Fatalf("stage = %d, want started", q.stage(p))
	}
}

func TestIcthlarinsLittleHelperRiddleWrongAnswer(t *testing.T) {
	env := newP161aEnv(t)
	q := env.ilh
	p, _ := p161aPlayer("ilh-riddle")
	q.quest.SetStage(p, ilhStageSphinx)
	choice := func(option string) {
		q.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: 2637, Option: option,
		})
	}
	choice("7.")
	if !q.hasBit(p, ilhBitWrongPending) {
		t.Fatal("wrong answer did not set pending bit")
	}
	choice("Totally positive.")
	if q.hasBit(p, ilhBitWrongPending) && q.hasCat(p) {
		t.Fatal("cat should be lost after confirming wrong answer")
	}
	choice("9.")
	if !q.hasBit(p, ilhBitRiddleAnswered) {
		t.Fatal("correct answer bit not set")
	}
}

func TestIcthlarinsLittleHelperJarSelection(t *testing.T) {
	env := newP161aEnv(t)
	q := env.ilh
	p, _ := p161aPlayer("ilh-jar")
	// Highest current stat picks the jar; ties go to the
	// earliest (liver/Het).
	p161aSetSkill(p, game.SkillMagic, 50)
	q.rememberJar(p)
	if got := q.chosenJar(p).key; got != ilhJars[3].key {
		t.Fatalf("jar = %q, want %q (magic)", got, ilhJars[3].key)
	}
	p2, _ := p161aPlayer("ilh-jar-tie")
	q.rememberJar(p2)
	if got := q.chosenJar(p2).key; got != ilhJars[0].key {
		t.Fatalf("tie jar = %q, want %q", got, ilhJars[0].key)
	}
}

func TestIcthlarinsLittleHelperJournal(t *testing.T) {
	env := newP161aEnv(t)
	q := env.ilh
	p, _ := p161aPlayer("ilh-journal")
	for _, stage := range []int{0, ilhStageStarted, ilhStageSphinx,
		ilhStagePrepare, ilhStageFight, ilhStageComplete} {
		if lines := q.buildJournal(p, q.quest, stage, nil); len(lines) == 0 {
			t.Fatalf("journal empty at stage %d", stage)
		}
	}
	_ = plugins.NpcInteractionEvent{}
}
