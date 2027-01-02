package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 231: vitality/reaper pacts, Tempoross scoreboard,
// Nightmare Zone scoreboard.

func TestLeaguePactVitalityReaper231(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase231pact")
	target := game.NewPlayer("phase231target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillHitpoints, game.SkillSlayer} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactVitality231(event) != 0 ||
		pactReaper231(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "vitality"); refusal != "" {
		t.Fatalf("vitality pact refused: %s", refusal)
	}
	if got := pactVitality231(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillHitpoints) != 100 {
		t.Fatalf("vitality boost = %d, hitpoints = %d", got,
			p.Skills().CurrentLevel(game.SkillHitpoints))
	}
	if pactReaper231(event) != 0 {
		t.Fatal("reaper fired under the vitality pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillHitpoints,
		99+pactBoostCap228, true)
	if pactVitality231(event) != 0 {
		t.Fatal("vitality past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 120, true)
	if pactVitality231(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillHitpoints) != 120 {
		t.Fatal("vitality lowered a higher boost")
	}
	if pactVitality231(hit225(p, target, 0)) != 0 {
		t.Fatal("vitality from a zero hit")
	}

	if refusal := leagueSetPact223(p, "reaper"); refusal != "" {
		t.Fatalf("reaper pact refused: %s", refusal)
	}
	if got := pactReaper231(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillSlayer) != 100 {
		t.Fatalf("reaper boost = %d, slayer = %d", got,
			p.Skills().CurrentLevel(game.SkillSlayer))
	}
	if pactReaper231(hit225(p, target, 0)) != 0 {
		t.Fatal("reaper from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "vitality") ||
		!strings.Contains(refusal, "reaper") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestTemporossScoreboard231(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{TemporossPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase231tempoross",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("tempoross:in-game", true)
	p.SetAttribute("tempoross:points", 4500)
	p.SetAttribute("tempoross:energy", 35)
	p.SetAttribute("tempoross:permits", 6)
	p.SetAttribute("tempoross:subdued", 11)

	board := temporossScoreboard231(p)
	if board["points"] != 4500 || board["energy"] != 35 ||
		board["inGame"] != true || board["permits"] != 6 ||
		board["subdued"] != 11 ||
		board["permitsAtSubdue"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := temporossScoreboardLine231(p)
	if !strings.Contains(line, "subdued 11 time(s)") ||
		!strings.Contains(line, "6 reward permit(s)") ||
		!strings.Contains(line, "4500 point(s)") ||
		!strings.Contains(line, "energy 35%") ||
		!strings.Contains(line, "pays 2 permit(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// A low-points game still pays the one-permit floor.
	p.SetAttribute("tempoross:points", 300)
	if board := temporossScoreboard231(p); board["permitsAtSubdue"] != 1 {
		t.Fatalf("permit floor = %v", board)
	}
	// Logout mid-game clears the ghost game; a second
	// logout is inert and the banked counters stand.
	if !temporossLogout231(p) ||
		attrBool194(p, "tempoross:in-game") ||
		attrInt194(p, "tempoross:points") != 0 ||
		attrInt194(p, "tempoross:energy") != 100 {
		t.Fatal("logout kept the ghost game")
	}
	if temporossLogout231(p) {
		t.Fatal("logout ended a game that was not active")
	}
	board = temporossScoreboard231(p)
	if board["inGame"] != false || board["permits"] != 6 ||
		board["subdued"] != 11 ||
		board["permitsAtSubdue"] != 0 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	if board := temporossScoreboard231(nil); board["points"] != 0 ||
		board["energy"] != 100 || board["inGame"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestNightmareZoneScoreboard231(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{NightmareZonePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase231nmz",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("nightmare-zone:points", 700000)
	p.SetAttribute("nightmare-zone:coffer", 42000)
	p.SetAttribute("nightmare-zone:dream", "rumble-hard")
	p.SetAttribute("nightmare-zone:dream-kills", 17)

	board := nmzScoreboard231(p)
	// 700k pays the seven 650k rings and the 300k holy symbol.
	if board["points"] != 700000 ||
		board["coffer"] != 42000 ||
		board["dream"] != "rumble-hard" ||
		board["inDream"] != true ||
		board["dreamKills"] != 17 ||
		board["imbuesAffordable"] != 8 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := nmzScoreboardLine231(p)
	if !strings.Contains(line, "700000 point(s)") ||
		!strings.Contains(line, "42000 coin(s)") ||
		!strings.Contains(line, "8 imbue(s) affordable") ||
		!strings.Contains(line, "Dreaming (rumble-hard): 17 kill(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Logout mid-dream clears the ghost dream and its
	// kills; a second logout is inert, points/coffer stand.
	if !nmzLogout231(p) ||
		attrInt194(p, "nightmare-zone:dream-kills") != 0 {
		t.Fatal("logout kept the ghost dream")
	}
	if nmzLogout231(p) {
		t.Fatal("logout ended a dream that was not active")
	}
	board = nmzScoreboard231(p)
	if board["inDream"] != false || board["dream"] != "" ||
		board["dreamKills"] != 0 ||
		board["points"] != 700000 ||
		board["coffer"] != 42000 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	if board := nmzScoreboard231(nil); board["points"] != 0 ||
		board["inDream"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
