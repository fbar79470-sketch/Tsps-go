package agility

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
)

// Phase 246: Agility scoreboard.

func TestAgilityScoreboard246(t *testing.T) {
	s := markTestShared(t)
	p, _ := newTestPlayer("phase246agility")
	board := s.agilityScoreboard246(p)
	if board["totalLaps"] != 0 || board["coursesLapped"] != 0 ||
		board["marksHeld"] != 0 || board["marksCollected"] != 0 ||
		board["markCooldownMinutesLeft"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	setLaps(p, map[string]int{"draynor": 12, "canifis": 30, "seers": 30})
	p.Inventory().Adds(11849, 7)
	p.Bank(0).Adds(11849, 40)
	p.SetAttribute(attrMarkCooldown, s.clockMinute()+2)
	board = s.agilityScoreboard246(p)
	if board["totalLaps"] != 72 || board["coursesLapped"] != 3 ||
		board["bestCourse"] != "canifis" || board["bestCourseLaps"] != 30 ||
		board["marksHeld"] != 7 || board["marksBanked"] != 40 ||
		board["markCooldownMinutesLeft"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	// A credited course mark counts lifetime; a dropped
	// (public) mark counts nothing.
	var tile game.Location
	for _, c := range s.tables.Courses {
		if c != nil && c.Marks != nil && len(c.Marks.Tiles) > 0 {
			tile = c.Marks.Tiles[0]
			break
		}
	}
	stack := game.NewItemOnGround(game.GroundItemSeenByPlayer,
		p.Username, tile, 11849, 1, nil, false, -1, false, nil)
	stack.SetDespawnDelay(markDespawnTicks)
	s.emit = func(string, any) {}
	s.creditMarkTaken(&listeners.GroundItemsTakenEvent{
		Player: p, GroundItem: stack, Source: "pickup",
		ItemID: 11849, Amount: 1,
	})
	dropped := game.NewItemOnGround(game.GroundItemSeenByEveryone,
		"", tile, 11849, 1, nil, true, -1, false, nil)
	s.creditMarkTaken(&listeners.GroundItemsTakenEvent{
		Player: p, GroundItem: dropped, Source: "pickup",
		ItemID: 11849, Amount: 1,
	})
	if board = s.agilityScoreboard246(p); board["marksCollected"] != 1 {
		t.Fatalf("marksCollected = %v, want 1", board["marksCollected"])
	}
	line := s.agilityScoreboardLine246(p)
	if !strings.Contains(line, "72 lap(s)") ||
		!strings.Contains(line, "best course canifis") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.agilityScoreboard246(nil); board["totalLaps"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
