package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestRoyalTroubleRegisteredAndGate(t *testing.T) {
	env := newP161aEnv(t)
	q := env.royal
	quest := env.rt.questByKey("royal_trouble")
	if quest == nil || quest.Def().QuestPoints != 1 {
		t.Fatalf("quest = %v, want registered with 1 QP", quest)
	}
	p, session := p161aPlayer("rtr-gate")
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: 5447, Hook: rtrStartHook,
	}
	q.handleStartHook(hook)
	if q.stage(p) != 0 {
		t.Fatalf("stage = %d without Throne complete, want 0", q.stage(p))
	}
	_ = session
	env.completeStub(p, "throne_of_miscellania")
	q.handleStartHook(hook)
	if q.stage(p) != rtrStageStarted {
		t.Fatalf("stage = %d, want started", q.stage(p))
	}
}

func TestRoyalTroubleInvestigationProgression(t *testing.T) {
	env := newP161aEnv(t)
	q := env.royal
	p, _ := p161aPlayer("rtr-progress")
	q.quest.SetStage(p, rtrStagePartner)
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rtrVargasNPC, Option: "Right away, your Majesty.",
	})
	if q.misc(p) != rtrMiscInvestigate {
		t.Fatalf("misc = %d, want investigate", q.misc(p))
	}
	q.advanceMisc(p, rtrMiscReported)
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rtrSigridNPC, Option: "Of course, it's my duty.",
	})
	if q.etc(p) != rtrEtcSigrid {
		t.Fatalf("etc = %d, want Sigrid investigation", q.etc(p))
	}
	// Advance-only helpers never regress.
	q.advanceMisc(p, rtrMiscInvestigate)
	if q.misc(p) != rtrMiscReported {
		t.Fatalf("misc regressed to %d", q.misc(p))
	}
}

func TestRoyalTroubleSnakeSlayerGateAndDeath(t *testing.T) {
	env := newP161aEnv(t)
	q := env.royal
	p, session := p161aPlayer("rtr-snake")
	q.quest.SetStage(p, rtrStagePartner)
	q.setMisc(p, rtrMiscKids)
	p161aSetSkill(p, game.SkillSlayer, 1)
	snake := game.NewNPC(rtrSnakeNPC, game.Location{X: 2600, Y: 10000})
	snake.SetRegistered(true)
	p.GetCombat()
	snake.GetCombat()
	event := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &snake.Mobile}
	q.canAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("snake attack allowed below 40 Slayer")
	}
	if !session.hasMessage("You need a higher Slayer level to know how to wound this monster.") {
		t.Fatalf("messages = %v, want Slayer refusal", session.messages)
	}
	p161aSetSkill(p, game.SkillSlayer, 40)
	event = &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &snake.Mobile}
	q.canAttack(event)
	if event.Allow != nil && !*event.Allow {
		t.Fatal("snake attack denied at 40 Slayer")
	}
	if q.bosses == nil {
		q.bosses = map[*game.Player]*game.NPC{}
	}
	q.bosses[p] = snake
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: snake, NpcID: rtrSnakeNPC,
	})
	if q.misc(p) != rtrMiscBoss {
		t.Fatalf("misc = %d, want boss stage after snake death", q.misc(p))
	}
}

func TestRoyalTroubleJournal(t *testing.T) {
	env := newP161aEnv(t)
	q := env.royal
	p, _ := p161aPlayer("rtr-journal")
	for _, stage := range []int{0, rtrStageStarted, rtrStagePartner, rtrStageComplete} {
		if lines := q.buildJournal(p, q.quest, stage, nil); len(lines) == 0 {
			t.Fatalf("journal empty at stage %d", stage)
		}
	}
}
