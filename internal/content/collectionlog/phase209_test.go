package collectionlog

import "testing"

// Phase 209: collection-log:kill-count answers the named
// category's tally (Group Ironman restrictions ask).

func TestKillCount209(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	zulrah := s.load().categoriesNamed("Zulrah")[0]
	s.addCategoryCount(p, zulrah, 7)

	m := map[string]any{"player": p, "category": "Zulrah", "count": 0}
	s.onKillCount(m)
	if m["count"] != 7 {
		t.Fatalf("kill-count = %v, want 7", m["count"])
	}
	unknown := map[string]any{"player": p, "category": "Nope", "count": 0}
	s.onKillCount(unknown)
	if unknown["count"] != 0 {
		t.Fatalf("unknown category count = %v", unknown["count"])
	}
}
