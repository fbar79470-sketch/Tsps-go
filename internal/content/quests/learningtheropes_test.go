// Learning the Ropes tests: inert registration (no
// progress without tutorial content), the login resync
// mirror, the step-completion mirror, and the journal.
package quests

import (
	"testing"
)

func learningOf(h *harness) *learningRopes {
	return &learningRopes{rt: h.rt, quest: h.rt.questByKey("learning_the_ropes")}
}

func TestLearningRegisteredInert(t *testing.T) {
	h := newHarness(t)
	l := learningOf(h)
	if l.quest == nil {
		t.Fatal("learning_the_ropes not registered")
	}
	if got := len(h.rt.registeredQuests()); got != 108 {
		t.Fatalf("registered quests = %d, want 108", got)
	}
	p, session := newTestPlayer("learninginert")
	// No tutorial progress attribute: login resync is a
	// no-op and the quest stays unstarted.
	l.onLogin(p)
	if l.quest.IsStarted(p) || l.quest.IsComplete(p) {
		t.Fatal("quest progressed without tutorial content")
	}
	if got := l.quest.GetStage(p); got != 0 {
		t.Fatalf("stage = %d, want 0", got)
	}
	// Journal: not-started text and rewards shape.
	lines := learningJournal(p, l.quest, 0, nil)
	if len(lines) != 4 || lines[1] != "<col=800000>Quest Guide</col> on <col=800000>Tutorial Island</col>." {
		t.Fatalf("not-started journal = %v", lines)
	}
	if l.quest.def.VarpID != learningVarp || l.quest.def.QuestPoints != 1 ||
		len(l.quest.def.OtherRewards) != 4 {
		t.Fatalf("def = %+v", l.quest.def)
	}
	_ = session
}

func TestLearningLoginResyncMirror(t *testing.T) {
	h := newHarness(t)
	l := learningOf(h)
	p, session := newTestPlayer("learningresync")

	// Mid-tutorial progress mirrors into stage + varp 281.
	p.SetAttribute(learningProgressAttribute, 260)
	l.onLogin(p)
	if got := l.quest.GetStage(p); got != 260 {
		t.Fatalf("stage = %d, want 260", got)
	}
	if got := session.GetVarp(learningVarp); got != 260 {
		t.Fatalf("varp 281 = %d, want 260", got)
	}
	lines := learningJournal(p, l.quest, 260, nil)
	if lines[3] != "I should learn about <col=800000>Mining and Smithing</col> in the caves" {
		t.Fatalf("objective journal = %v", lines)
	}

	// Completed-before-quest-existed: quiet completion,
	// QP granted once, stage follows the step value.
	p2, session2 := newTestPlayer("learningdone")
	p2.SetAttribute(learningProgressAttribute, 1000)
	l.onLogin(p2)
	if !l.quest.IsComplete(p2) {
		t.Fatal("resynced quest not complete")
	}
	if got := l.quest.GetStage(p2); got != 1000 {
		t.Fatalf("stage = %d, want 1000", got)
	}
	if got := session2.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	l.onLogin(p2)
	if got := session2.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points after second login = %d, want 1", got)
	}
}

func TestLearningStepMirrorCompletion(t *testing.T) {
	h := newHarness(t)
	l := learningOf(h)
	p, session := newTestPlayer("learningstep")
	l.applyTutorialProgress(p, 1)
	if !l.quest.IsStarted(p) || l.quest.IsComplete(p) {
		t.Fatal("stage 1 should be started, not complete")
	}
	l.applyTutorialProgress(p, 650)
	if got := session.GetVarp(learningVarp); got != 650 {
		t.Fatalf("varp 281 = %d, want 650", got)
	}
	l.applyTutorialProgress(p, 671)
	if !l.quest.IsComplete(p) {
		t.Fatal("quest not complete at 671")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	// Stage still follows the step past completion.
	l.applyTutorialProgress(p, 1000)
	if got := l.quest.GetStage(p); got != 1000 {
		t.Fatalf("stage = %d, want 1000", got)
	}
	lines := learningJournal(p, l.quest, 1000, nil)
	found := false
	for _, line := range lines {
		if line == "<col=ff0000>QUEST COMPLETE!</col>" {
			found = true
		}
	}
	if !found {
		t.Fatalf("complete journal missing QUEST COMPLETE: %v", lines)
	}
}
