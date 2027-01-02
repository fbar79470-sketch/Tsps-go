package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 209: diary answerers set Answered (Herblore and
// Ectofuntus diary asks require it).

type diaryAnswered209 struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
	Answered bool
}

func TestDiaryAnswered209(t *testing.T) {
	s := testState(t)
	p, _ := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})

	typed := &diaryAnswered209{Player: p, Diary: "lumbridge", Tier: "easy"}
	s.onDiaryIsComplete(typed)
	if !typed.Answered {
		t.Fatal("typed diary:is-complete not Answered")
	}
	m := map[string]any{"player": p, "diary": "lumbridge", "tier": "easy"}
	s.onDiaryIsComplete(m)
	if m["answered"] != true {
		t.Fatalf("map diary:is-complete answered = %v", m["answered"])
	}
	started := map[string]any{"player": p, "diary": "lumbridge"}
	s.onDiaryIsStarted(started)
	if started["answered"] != true {
		t.Fatalf("diary:is-started answered = %v", started["answered"])
	}
	// Invalid input stays unanswered.
	bad := map[string]any{"player": p, "diary": "nope", "tier": "easy"}
	s.onDiaryIsComplete(bad)
	if _, set := bad["answered"]; set {
		t.Fatal("invalid diary ask was Answered")
	}
}
