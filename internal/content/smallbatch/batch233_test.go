package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 233: angler/trapper pacts, Wintertodt scoreboard,
// Guardians of the Rift scoreboard.

func TestLeaguePactAnglerTrapper233(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase233pact")
	target := game.NewPlayer("phase233target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillFishing, game.SkillHunter} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactAngler233(event) != 0 ||
		pactTrapper233(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "angler"); refusal != "" {
		t.Fatalf("angler pact refused: %s", refusal)
	}
	if got := pactAngler233(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillFishing) != 100 {
		t.Fatalf("angler boost = %d, fishing = %d", got,
			p.Skills().CurrentLevel(game.SkillFishing))
	}
	if pactTrapper233(event) != 0 {
		t.Fatal("trapper fired under the angler pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillFishing,
		99+pactBoostCap228, true)
	if pactAngler233(event) != 0 {
		t.Fatal("angler past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillFishing, 120, true)
	if pactAngler233(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillFishing) != 120 {
		t.Fatal("angler lowered a higher boost")
	}
	if pactAngler233(hit225(p, target, 0)) != 0 {
		t.Fatal("angler from a zero hit")
	}

	if refusal := leagueSetPact223(p, "trapper"); refusal != "" {
		t.Fatalf("trapper pact refused: %s", refusal)
	}
	if got := pactTrapper233(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillHunter) != 100 {
		t.Fatalf("trapper boost = %d, hunter = %d", got,
			p.Skills().CurrentLevel(game.SkillHunter))
	}
	if pactTrapper233(hit225(p, target, 0)) != 0 {
		t.Fatal("trapper from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "angler") ||
		!strings.Contains(refusal, "trapper") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestWintertodtScoreboard233(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{WintertodtPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase233wintertodt",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("wintertodt:inside", true)
	p.SetAttribute(wintertodtPointsAttr199, 750)
	p.SetAttribute("wintertodt:kills", 3)
	p.SetAttribute(wintertodtWarmthAttr217, 60)
	p.SetAttribute(wintertodtTicksAttr217, 4)

	board := wintertodtScoreboard233(p)
	if board["points"] != 750 || board["kills"] != 3 ||
		board["inside"] != true || board["warmth"] != 60 ||
		board["crates"] != 1 || board["pointsToCrate"] != 250 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := wintertodtScoreboardLine233(p)
	if !strings.Contains(line, "750 point(s)") ||
		!strings.Contains(line, "3 subdue(s)") ||
		!strings.Contains(line, "warmth 60/100") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Below the first crate the board says so.
	p.SetAttribute(wintertodtPointsAttr199, 125)
	if board := wintertodtScoreboard233(p); board["crates"] != 0 ||
		board["pointsToCrate"] != 375 {
		t.Fatalf("scoreboard below crate = %v", board)
	}
	p.SetAttribute(wintertodtPointsAttr199, 750)
	// Logout inside ends the round like the doors exit;
	// points and kills stand.
	if !wintertodtLogout233(p) ||
		attrBool194(p, "wintertodt:inside") ||
		attrInt194(p, wintertodtWarmthAttr217) != 0 ||
		attrInt194(p, wintertodtTicksAttr217) != 0 ||
		attrInt194(p, wintertodtPointsAttr199) != 750 ||
		attrInt194(p, "wintertodt:kills") != 3 {
		t.Fatal("logout kept the ghost round or lost points")
	}
	if wintertodtLogout233(p) {
		t.Fatal("logout ended a round that was not active")
	}
	if board := wintertodtScoreboard233(nil); board["points"] != 0 ||
		board["inside"] != false || board["crates"] != 0 ||
		board["pointsToCrate"] != 500 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestGotrScoreboard233(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{GuardiansOfTheRiftPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase233gotr",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute(gotrPointsAttr199, 250)
	// Entering counts a game; the counter never moved
	// before.
	gotrEntered233(p)
	gotrEntered233(p)

	board := gotrScoreboard233(p)
	if board["points"] != 250 || board["games"] != 2 ||
		board["inside"] != true ||
		board["searchesAffordable"] != 2 ||
		board["amuletObtained"] != false ||
		board["ownsAmulet"] != false {
		t.Fatalf("scoreboard = %v", board)
	}
	line := gotrScoreboardLine233(p)
	if !strings.Contains(line, "250 point(s)") ||
		!strings.Contains(line, "2 game(s) joined") ||
		!strings.Contains(line, "Inside the Temple of the Eye") {
		t.Fatalf("scoreboard line = %q", line)
	}
	p.SetAttribute("guardians-of-the-rift:amulet-obtained", true)
	if board := gotrScoreboard233(p); board["amuletObtained"] != true {
		t.Fatalf("amulet flag = %v", board)
	}
	// Logout inside clears the ghost flag; points/games
	// stand.
	if !gotrLogout233(p) ||
		attrBool194(p, "guardians-of-the-rift:inside") ||
		attrInt194(p, gotrPointsAttr199) != 250 ||
		attrInt194(p, gotrGamesAttr233) != 2 {
		t.Fatal("logout kept the ghost flag or lost points")
	}
	if gotrLogout233(p) {
		t.Fatal("logout cleared a flag that was not set")
	}
	gotrEntered233(nil)
	if board := gotrScoreboard233(nil); board["points"] != 0 ||
		board["games"] != 0 || board["inside"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
