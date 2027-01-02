package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 230: devotion/endurance pacts, Pyramid Plunder
// scoreboard, Volcanic Mine scoreboard.

func TestLeaguePactDevotionEndurance230(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase230pact")
	target := game.NewPlayer("phase230target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillPrayer, game.SkillAgility} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactDevotion230(event) != 0 ||
		pactEndurance230(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "devotion"); refusal != "" {
		t.Fatalf("devotion pact refused: %s", refusal)
	}
	if got := pactDevotion230(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 100 {
		t.Fatalf("devotion boost = %d, prayer = %d", got,
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
	if pactEndurance230(event) != 0 {
		t.Fatal("endurance fired under the devotion pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillPrayer,
		99+pactBoostCap228, true)
	if pactDevotion230(event) != 0 {
		t.Fatal("devotion past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillPrayer, 120, true)
	if pactDevotion230(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 120 {
		t.Fatal("devotion lowered a higher boost")
	}
	if pactDevotion230(hit225(p, target, 0)) != 0 {
		t.Fatal("devotion from a zero hit")
	}

	if refusal := leagueSetPact223(p, "endurance"); refusal != "" {
		t.Fatalf("endurance pact refused: %s", refusal)
	}
	if got := pactEndurance230(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillAgility) != 100 {
		t.Fatalf("endurance boost = %d, agility = %d", got,
			p.Skills().CurrentLevel(game.SkillAgility))
	}
	if pactEndurance230(hit225(p, target, 0)) != 0 {
		t.Fatal("endurance from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "devotion") ||
		!strings.Contains(refusal, "endurance") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestPyramidPlunderScoreboard230(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{PyramidPlunderPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase230pyramid",
		game.Location{X: 3222, Y: 3218})
	p.Skills().SetLevel(game.SkillThieving, 65)
	p.SetAttribute("pyramid-plunder:run", 3)
	p.SetAttribute("pyramid-plunder:played", 7)
	p.SetAttribute("pyramid-plunder:grand-gold-chests", 4)

	board := pyramidScoreboard230(p)
	if board["room"] != 3 || board["inRun"] != true ||
		board["played"] != 7 ||
		board["grandGoldChests"] != 4 ||
		board["deepestRoom"] != 5 ||
		board["nextRoomLevel"] != 71 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := pyramidScoreboardLine230(p)
	if !strings.Contains(line, "7 run(s)") ||
		!strings.Contains(line, "4 grand gold chest(s)") ||
		!strings.Contains(line, "deepest room 5 of 8") ||
		!strings.Contains(line, "in room 3") ||
		!strings.Contains(line, "71 Thieving") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Logout mid-run clears the ghost run room; a second
	// logout is inert and the counters stand.
	if !pyramidLogout230(p) ||
		attrInt194(p, "pyramid-plunder:run") != 0 {
		t.Fatal("logout kept the ghost run")
	}
	if pyramidLogout230(p) {
		t.Fatal("logout cleared a run that was not active")
	}
	board = pyramidScoreboard230(p)
	if board["inRun"] != false || board["played"] != 7 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	// Every room open: no next-room level.
	p.Skills().SetLevel(game.SkillThieving, 99)
	board = pyramidScoreboard230(p)
	if board["deepestRoom"] != 8 ||
		board["nextRoomLevel"] != 0 {
		t.Fatalf("maxed scoreboard = %v", board)
	}
	if board := pyramidScoreboard230(nil); board["room"] != 0 ||
		board["nextRoomLevel"] != 21 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestVolcanicMineScoreboard230(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{VolcanicMinePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase230volcanic",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("volcanic-mine:points", 120)
	p.SetAttribute("volcanic-mine:throws", 9)
	p.SetAttribute("volcanic-mine:larger-vessel", true)
	defer volcanicLeave230(p)

	if volcanicWork230(p, 15) {
		t.Fatal("work counted outside the mine")
	}
	volcanicEnter230(p)
	if !volcanicWork230(p, 15) ||
		!volcanicWork230(p, 5) {
		t.Fatal("work refused inside the mine")
	}
	board := volcanicScoreboard230(p)
	if board["points"] != 120 ||
		board["sessionPoints"] != 20 ||
		board["inside"] != true ||
		board["throws"] != 9 ||
		board["largerVessel"] != true ||
		board["throwCap"] != volcanicCap196 {
		t.Fatalf("scoreboard = %v", board)
	}
	if inside, _ := board["playersInside"].(int); inside < 1 {
		t.Fatalf("playersInside = %v", board["playersInside"])
	}
	line := volcanicScoreboardLine230(p)
	if !strings.Contains(line, "120 banked point(s)") ||
		!strings.Contains(line, "9 throw(s)") ||
		!strings.Contains(line, "20 session point(s)") ||
		!strings.Contains(line, "Larger vessel") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Logout banks the session points and clears the
	// ghost session; a second logout is inert.
	if got := volcanicLogout230(p); got != 20 ||
		attrInt194(p, "volcanic-mine:points") != 140 {
		t.Fatalf("logout banked = %d, points = %d", got,
			attrInt194(p, "volcanic-mine:points"))
	}
	if volcanicLogout230(p) != -1 {
		t.Fatal("logout banked a session that was not active")
	}
	board = volcanicScoreboard230(p)
	if board["inside"] != false ||
		board["sessionPoints"] != 0 ||
		board["points"] != 140 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	if board := volcanicScoreboard230(nil); board["points"] != 0 ||
		board["inside"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
