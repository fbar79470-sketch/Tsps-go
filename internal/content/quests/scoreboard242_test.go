package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 242: Quests scoreboard.

func TestQuestsScoreboard242(t *testing.T) {
	rt := &runtime{quests: []*Quest{
		{def: QuestDef{Key: "alpha", Name: "Alpha", QuestPoints: 3}},
		{def: QuestDef{Key: "beta", Name: "Beta", QuestPoints: 5}},
		{def: QuestDef{Key: "gamma", Name: "Gamma", QuestPoints: 2}},
	}}
	p := game.NewPlayer("tester", game.Location{X: 3222, Y: 3218})

	board := rt.scoreboard242(p)
	if board["questsCompleted"] != 0 || board["questsTotal"] != 3 ||
		board["questsNotStarted"] != 3 ||
		board["questPointsTotal"] != 10 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Alpha complete (stage 2), beta started (stage 1).
	p.SetAttribute(stageAttribute("alpha"), 2)
	p.SetAttribute(stageAttribute("beta"), 1)
	p.SetAttribute(questPointsAttribute, 3)
	board = rt.scoreboard242(p)
	if board["questsCompleted"] != 1 ||
		board["questsStarted"] != 1 ||
		board["questsNotStarted"] != 1 ||
		board["questPoints"] != 3 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := rt.scoreboardLine242(p)
	if !strings.Contains(line, "1 of 3 complete") ||
		!strings.Contains(line, "3 of 10 quest point(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := rt.scoreboard242(nil); board["questsCompleted"] != 0 ||
		board["questsTotal"] != 3 ||
		board["questsNotStarted"] != 3 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
