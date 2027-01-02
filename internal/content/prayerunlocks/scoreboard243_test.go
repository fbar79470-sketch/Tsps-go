package prayerunlocks

import (
	"strings"
	"testing"
)

// Phase 243: Prayer unlocks scoreboard.

func TestPrayerUnlocksScoreboard243(t *testing.T) {
	u := newPrayerUnlocks()
	// Answer King's Ransom incomplete and no bypass, so
	// the board reads earned unlocks only.
	u.emit = func(name string, payload any) {
		if query, ok := payload.(*QuestCompleteQuery); ok {
			query.Answered = true
			query.Complete = false
		}
	}
	p, _ := newTestPlayer("phase243prayer")
	board := u.scoreboard243(p)
	if board["scrollsUnlocked"] != 0 ||
		board["scrollsTotal"] != 5 ||
		board["lockingTotal"] != 3 ||
		board["upgradesTotal"] != 2 ||
		board["knightWaves"] != false ||
		board["gatedUnlocked"] != 0 ||
		board["gatedTotal"] != 7 ||
		board["rigour"] != false {
		t.Fatalf("empty scoreboard = %v", board)
	}
	p.SetAttribute(RigourUnlockedAttribute, true)
	p.SetAttribute(DeadeyeUnlockedAttribute, true)
	board = u.scoreboard243(p)
	if board["scrollsUnlocked"] != 2 ||
		board["lockingUnlocked"] != 1 ||
		board["upgradesUnlocked"] != 1 ||
		board["rigour"] != true ||
		board["deadeye"] != true ||
		board["mysticvigour"] != false ||
		board["gatedUnlocked"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := u.scoreboardLine243(p)
	if !strings.Contains(line, "2 of 7 gated prayer(s) unlocked") ||
		!strings.Contains(line, "Knight Waves Chivalry/Piety locked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := u.scoreboard243(nil); board["gatedUnlocked"] != 0 ||
		board["gatedTotal"] != 7 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
