package skillcapes

import "testing"

// Phase 252: a boost that raises a skill counts lifetime,
// refused boosts count nothing; the scoreboard reports
// 99s and capes carried/worn.
func TestSkillcapeScoreboard252(t *testing.T) {
	resetBoostState()
	s := newState()
	p, _ := capeTestPlayer("scoreboard252")
	board := s.skillcapeScoreboard252(p)
	if board["boosts"] != 0 || board["skillsAt99"] != 0 ||
		board["maxed"] != false {
		t.Fatalf("fresh board = %v", board)
	}
	mining := capeBySkill["MINING"]
	// Below 99: refused, counts nothing.
	setCapeSkill(p, "MINING", 98, 98)
	s.boostCape(p, mining)
	if board = s.skillcapeScoreboard252(p); board["boosts"] != 0 {
		t.Fatalf("refused boost counted: %v", board)
	}
	// 99: boost counts once; again above 99 counts nothing.
	setCapeSkill(p, "MINING", 99, 99)
	s.boostCape(p, mining)
	s.boostCape(p, mining)
	giveItem(p, mining.Cape, 1)
	giveItem(p, mining.Hood, 1)
	equipCape(p, mining.Trimmed)
	board = s.skillcapeScoreboard252(p)
	if board["boosts"] != 1 || board["lastBoostSkill"] != "MINING" ||
		board["skillsAt99"] != 1 || board["capesHeld"] != 2 ||
		board["capeSkillsHeld"] != 1 || board["hoodsHeld"] != 1 ||
		board["wornSkill"] != "MINING" || board["wornMaxCape"] != false {
		t.Fatalf("after boost board = %v", board)
	}
	if line := s.skillcapeScoreboardLine252(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := s.skillcapeScoreboard252(nil); nilBoard["boosts"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}
