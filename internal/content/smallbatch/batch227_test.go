package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 227: LMS alive registry/win, fury/ward pacts,
// Clan Wars scoreboard.

func TestLMSAliveWin227(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LastManStandingPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	lmsReset227()
	defer lmsReset227()
	a := game.NewPlayer("phase227lmsa", game.Location{X: 3222, Y: 3218})
	b := game.NewPlayer("phase227lmsb", game.Location{X: 3223, Y: 3218})
	c := game.NewPlayer("phase227lmsc", game.Location{X: 3224, Y: 3218})
	for _, p := range []*game.Player{a, b, c} {
		p.SetAttribute("last-man-standing:inside", true)
	}
	if lmsJoin227(a) != 1 || lmsJoin227(b) != 2 ||
		lmsJoin227(c) != 3 || lmsJoin227(a) != 3 {
		t.Fatal("alive count wrong (rejoin must be idempotent)")
	}
	board := lmsScoreboard227(a)
	if board["alive"] != 3 || board["inside"] != true {
		t.Fatalf("scoreboard = %v", board)
	}
	if line := lmsScoreboardLine227(a); !strings.Contains(
		line, "3 fighter(s) alive") ||
		!strings.Contains(line, "in the game") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if !lmsCommand227(a, "score") || lmsCommand227(a, "") {
		t.Fatal("::lms score routing wrong")
	}
	// First defeat: two remain, no winner yet.
	lmsDefeated227(nil, c)
	if attrInt194(a, "last-man-standing:wins") != 0 ||
		lmsScoreboard227(a)["alive"] != 2 {
		t.Fatal("winner crowned with two alive")
	}
	// Second defeat: a is last standing and wins.
	lmsDefeated227(nil, b)
	if attrInt194(a, "last-man-standing:wins") != 1 ||
		attrInt194(a, "last-man-standing:points") !=
			lmsWinPoints227 {
		t.Fatalf("winner wins/points = %d/%d",
			attrInt194(a, "last-man-standing:wins"),
			attrInt194(a, "last-man-standing:points"))
	}
	if attrBool194(a, "last-man-standing:inside") ||
		lmsScoreboard227(a)["alive"] != 0 {
		t.Fatal("registry not reset after win")
	}
	// A solo entrant who leaves wins nothing.
	solo := game.NewPlayer("phase227lmssolo",
		game.Location{X: 3222, Y: 3218})
	solo.SetAttribute("last-man-standing:inside", true)
	lmsJoin227(solo)
	lmsDefeated227(nil, solo)
	if attrInt194(solo, "last-man-standing:wins") != 0 ||
		lmsScoreboard227(solo)["alive"] != 0 {
		t.Fatal("solo entrant won")
	}
	// Leaving twice / nil are inert.
	lmsDefeated227(nil, solo)
	lmsDefeated227(nil, nil)
	if lmsJoin227(nil) != 0 || lmsLeave227(nil) != nil {
		t.Fatal("nil fighter not inert")
	}
}

func TestLeaguePactFuryWard227(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase227pact")
	target := game.NewPlayer("phase227target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	p.Skills().SetLevel(game.SkillStrength, 99)
	p.Skills().SetCurrentLevel(game.SkillStrength, 99, true)
	event := hit225(p, target, 40)

	if pactFury227(event) != 0 || pactWard227(event) {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "fury"); refusal != "" {
		t.Fatalf("fury pact refused: %s", refusal)
	}
	if got := pactFury227(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillStrength) != 100 {
		t.Fatalf("fury boost = %d, strength = %d", got,
			p.Skills().CurrentLevel(game.SkillStrength))
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillStrength,
		99+pactFuryCap227, true)
	if pactFury227(event) != 0 {
		t.Fatal("fury past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillStrength, 120, true)
	if pactFury227(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillStrength) != 120 {
		t.Fatal("fury lowered a higher boost")
	}
	if pactFury227(hit225(p, target, 0)) != 0 {
		t.Fatal("fury from a zero hit")
	}

	if refusal := leagueSetPact223(p, "ward"); refusal != "" {
		t.Fatalf("ward pact refused: %s", refusal)
	}
	if p.GetCombat().PoisonClock().IsVenomImmune() {
		t.Fatal("venom immune before ward")
	}
	if !pactWard227(event) ||
		!p.GetCombat().PoisonClock().IsVenomImmune() {
		t.Fatal("ward granted no venom protection")
	}
	if pactWard227(hit225(p, target, 0)) {
		t.Fatal("ward from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "fury") ||
		!strings.Contains(refusal, "ward") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestClanWarsScoreboard227(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{ClanWarsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	// Isolate the shared battle state.
	clanWars199.mu.Lock()
	savedMembers, savedWins := clanWars199.members, clanWars199.wins
	clanWars199.members = map[string]map[string]bool{}
	clanWars199.wins = map[string]int{}
	clanWars199.mu.Unlock()
	defer func() {
		clanWars199.mu.Lock()
		clanWars199.members, clanWars199.wins =
			savedMembers, savedWins
		clanWars199.mu.Unlock()
	}()

	p := game.NewPlayer("phase227cw", game.Location{X: 3222, Y: 3218})
	p.SetAttribute("clans:own", "Alpha227")
	p.SetAttribute("clan-wars:inside", true)
	p.SetAttribute("clan-wars:wins", 2)
	clanWars199.join("Alpha227", p.Username)
	clanWars199.join("Alpha227", "ally227")
	clanWars199.join("Beta227", "foe227")
	clanWars199.mu.Lock()
	clanWars199.wins["Alpha227"] = 3
	clanWars199.mu.Unlock()

	board := clanWarsScoreboard227(p)
	if board["clans"] != 2 || board["totalFighting"] != 3 ||
		board["leader"] != "Alpha227" ||
		board["fighting"] != 2 || board["clanWins"] != 3 ||
		board["wins"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := clanWarsScoreboardLine227(p)
	if !strings.Contains(line, "Alpha227 leads") ||
		!strings.Contains(line, "your wins: 2") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if !clanWarsCommand227(p, "score") ||
		clanWarsCommand227(p, "") {
		t.Fatal("::clanwars score routing wrong")
	}
	// Level battle: no leader.
	clanWars199.join("Beta227", "foe227b")
	if got := clanWarsScoreboard227(p)["leader"]; got != "" {
		t.Fatalf("tied leader = %v", got)
	}
	// Logout removes the ghost fighter.
	if got := clanWarsLogout227(p); got != 1 {
		t.Fatalf("logout remaining = %d", got)
	}
	if attrBool194(p, "clan-wars:inside") ||
		clanWarsScoreboard227(p)["fighting"] != 1 {
		t.Fatal("ghost fighter remains after logout")
	}
	if clanWarsLogout227(p) != -1 || clanWarsLogout227(nil) != -1 {
		t.Fatal("repeat/nil logout not inert")
	}
}
