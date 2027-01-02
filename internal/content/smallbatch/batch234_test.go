package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 234: pilferer/runesmith pacts, Rogues' Den
// scoreboard, Hallowed Sepulchre scoreboard.

func TestLeaguePactPilfererRunesmith234(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase234pact")
	target := game.NewPlayer("phase234target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillThieving, game.SkillRunecrafting} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactPilferer234(event) != 0 ||
		pactRunesmith234(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "pilferer"); refusal != "" {
		t.Fatalf("pilferer pact refused: %s", refusal)
	}
	if got := pactPilferer234(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillThieving) != 100 {
		t.Fatalf("pilferer boost = %d, thieving = %d", got,
			p.Skills().CurrentLevel(game.SkillThieving))
	}
	if pactRunesmith234(event) != 0 {
		t.Fatal("runesmith fired under the pilferer pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillThieving,
		99+pactBoostCap228, true)
	if pactPilferer234(event) != 0 {
		t.Fatal("pilferer past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillThieving, 120, true)
	if pactPilferer234(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillThieving) != 120 {
		t.Fatal("pilferer lowered a higher boost")
	}
	if pactPilferer234(hit225(p, target, 0)) != 0 {
		t.Fatal("pilferer from a zero hit")
	}

	if refusal := leagueSetPact223(p, "runesmith"); refusal != "" {
		t.Fatalf("runesmith pact refused: %s", refusal)
	}
	if got := pactRunesmith234(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillRunecrafting) != 100 {
		t.Fatalf("runesmith boost = %d, runecrafting = %d", got,
			p.Skills().CurrentLevel(game.SkillRunecrafting))
	}
	if pactRunesmith234(hit225(p, target, 0)) != 0 {
		t.Fatal("runesmith from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "pilferer") ||
		!strings.Contains(refusal, "runesmith") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestRoguesScoreboard234(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{RoguesDenPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase234rogues",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("rogues-den:pieces", 1|2)
	p.SetAttribute("rogues-den:lobby-safe-cracked", 7)
	p.SetAttribute("rogues-den:in-maze", true)
	// Cracking the wall safe counts a completion; the
	// counter never moved before.
	roguesMazeCompleted234(p)
	p.SetAttribute("rogues-den:in-maze", true)
	roguesMazeCompleted234(p)
	p.SetAttribute("rogues-den:in-maze", true)

	board := roguesScoreboard234(p)
	if board["piecesOwned"] != 2 ||
		board["nextPiece"] != "trousers" ||
		board["fullOutfit"] != false ||
		board["inMaze"] != true ||
		board["completions"] != 2 ||
		board["lobbySafeCracked"] != 7 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := roguesScoreboardLine234(p)
	if !strings.Contains(line, "2 maze completion(s)") ||
		!strings.Contains(line, "2/5 rogue outfit piece(s)") ||
		!strings.Contains(line, "Next crate piece: trousers") ||
		!strings.Contains(line, "In the maze") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Full outfit: no next piece.
	p.SetAttribute("rogues-den:pieces", 1|2|4|8|16)
	if board := roguesScoreboard234(p); board["piecesOwned"] != 5 ||
		board["fullOutfit"] != true ||
		board["nextPiece"] != "" {
		t.Fatalf("full outfit scoreboard = %v", board)
	}
	// Logout mid-maze clears the ghost flag; pieces and
	// counters stand.
	if !roguesLogout234(p) ||
		attrBool194(p, "rogues-den:in-maze") ||
		attrInt194(p, roguesCompletionsAttr234) != 2 ||
		attrInt194(p, "rogues-den:pieces") != 31 {
		t.Fatal("logout kept the ghost flag or lost counters")
	}
	if roguesLogout234(p) {
		t.Fatal("logout cleared a flag that was not set")
	}
	roguesMazeCompleted234(nil)
	if board := roguesScoreboard234(nil); board["piecesOwned"] != 0 ||
		board["inMaze"] != false || board["completions"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestSepulchreScoreboard234(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{HallowedSepulchrePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase234sepulchre",
		game.Location{X: 3222, Y: 3218})
	p.Skills().SetLevel(game.SkillAgility, 72)
	p.SetAttribute("hallowed-sepulchre:marks", 140)
	p.SetAttribute("hallowed-sepulchre:completions", 3)
	p.SetAttribute("hallowed-sepulchre:floor", 2)

	board := sepulchreScoreboard234(p)
	if board["marks"] != 140 || board["completions"] != 3 ||
		board["floor"] != 2 || board["inRun"] != true ||
		board["highestFloorUnlocked"] != 3 ||
		board["nextFloorAgility"] != 82 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := sepulchreScoreboardLine234(p)
	if !strings.Contains(line, "140 Hallowed mark(s)") ||
		!strings.Contains(line, "3 completion(s)") ||
		!strings.Contains(line, "Next floor needs 82 Agility") ||
		!strings.Contains(line, "On floor 2") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Every floor unlocked: no next-floor requirement.
	p.Skills().SetLevel(game.SkillAgility, 99)
	if board := sepulchreScoreboard234(p); board["highestFloorUnlocked"] != 5 ||
		board["nextFloorAgility"] != 0 {
		t.Fatalf("maxed scoreboard = %v", board)
	}
	// Logout mid-run clears the ghost floor; marks and
	// completions stand.
	if !sepulchreLogout234(p) ||
		attrInt194(p, "hallowed-sepulchre:floor") != 0 ||
		attrInt194(p, "hallowed-sepulchre:marks") != 140 ||
		attrInt194(p, "hallowed-sepulchre:completions") != 3 {
		t.Fatal("logout kept the ghost floor or lost marks")
	}
	if sepulchreLogout234(p) {
		t.Fatal("logout cleared a floor that was not set")
	}
	if board := sepulchreScoreboard234(nil); board["marks"] != 0 ||
		board["inRun"] != false || board["floor"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
