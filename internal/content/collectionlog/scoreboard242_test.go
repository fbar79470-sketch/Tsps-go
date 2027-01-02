package collectionlog

import (
	"strings"
	"testing"
)

// Phase 242: Collection Log scoreboard.

func TestCollectionScoreboard242(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	s.laterFunc = func(int, func()) {}

	board := s.scoreboard242(p)
	if board["slotsFilled"] != 0 || board["slotsTotal"] != 4 ||
		board["categoriesCompleted"] != 0 ||
		board["categoriesTotal"] != 3 ||
		board["totalObtained"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Both Zulrah items (one obtained twice) complete that
	// category; a category tally counts separately.
	s.obtain(p, 1001, 2, false, true)
	s.obtain(p, 1002, 1, false, true)
	s.addCategoryCount(p, s.load().categoriesNamed("Zulrah")[0], 7)
	board = s.scoreboard242(p)
	if board["slotsFilled"] != 2 ||
		board["categoriesCompleted"] != 1 ||
		board["totalObtained"] != 3 ||
		board["categoryCountsTotal"] != 7 ||
		board["recentItems"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine242(p)
	if !strings.Contains(line, "2 of 4 slot(s) filled") ||
		!strings.Contains(line, "1 of 3 categories complete") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard242(nil); board["slotsFilled"] != 0 ||
		board["slotsTotal"] != 4 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
