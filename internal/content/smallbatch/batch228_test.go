package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 228: aegis/precision pacts, Fight Pits
// scoreboard, Barbarian Assault scoreboard.

func TestLeaguePactAegisPrecision228(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase228pact")
	target := game.NewPlayer("phase228target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillDefence, game.SkillAttack} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactAegis228(event) != 0 || pactPrecision228(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "aegis"); refusal != "" {
		t.Fatalf("aegis pact refused: %s", refusal)
	}
	if got := pactAegis228(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillDefence) != 100 {
		t.Fatalf("aegis boost = %d, defence = %d", got,
			p.Skills().CurrentLevel(game.SkillDefence))
	}
	if pactPrecision228(event) != 0 {
		t.Fatal("precision fired under the aegis pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillDefence,
		99+pactBoostCap228, true)
	if pactAegis228(event) != 0 {
		t.Fatal("aegis past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillDefence, 120, true)
	if pactAegis228(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillDefence) != 120 {
		t.Fatal("aegis lowered a higher boost")
	}
	if pactAegis228(hit225(p, target, 0)) != 0 {
		t.Fatal("aegis from a zero hit")
	}

	if refusal := leagueSetPact223(p, "precision"); refusal != "" {
		t.Fatalf("precision pact refused: %s", refusal)
	}
	if got := pactPrecision228(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillAttack) != 100 {
		t.Fatalf("precision boost = %d, attack = %d", got,
			p.Skills().CurrentLevel(game.SkillAttack))
	}
	if pactPrecision228(hit225(p, target, 0)) != 0 {
		t.Fatal("precision from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "aegis") ||
		!strings.Contains(refusal, "precision") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestFightPitsScoreboard228(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{TzhaarFightPitsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	// Isolate the shared round state.
	fightPits194.Lock()
	savedChampion := fightPits194.champion
	savedParticipants := fightPits194.participants
	savedActive := fightPits194.active
	fightPits194.champion = "Phase228Champ"
	fightPits194.participants = map[*game.Player]bool{}
	fightPits194.active = true
	fightPits194.Unlock()
	defer func() {
		fightPits194.Lock()
		fightPits194.champion = savedChampion
		fightPits194.participants = savedParticipants
		fightPits194.active = savedActive
		fightPits194.Unlock()
	}()

	a := game.NewPlayer("phase228pitsa",
		game.Location{X: 2399, Y: 5167})
	b := game.NewPlayer("phase228pitsb",
		game.Location{X: 2399, Y: 5167})
	a.SetAttribute(fightPitsWinsAttr228, 2)
	fightPits194.Lock()
	fightPits194.participants[a] = true
	fightPits194.participants[b] = true
	fightPits194.Unlock()

	board := fightPitsScoreboard228(a)
	if board["champion"] != "Phase228Champ" ||
		board["participants"] != 2 || board["active"] != true ||
		board["inside"] != true || board["wins"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := fightPitsScoreboardLine228(a)
	if !strings.Contains(line, "champion Phase228Champ") ||
		!strings.Contains(line, "2 participant(s) fighting") ||
		!strings.Contains(line, "Your wins: 2") ||
		!strings.Contains(line, "in the round") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Logout mid-round crowns the lone survivor and
	// counts the win; the ghost is gone.
	if got := fightPitsLogout228(b); got != 1 {
		t.Fatalf("logout remaining = %d", got)
	}
	if attrInt194(a, fightPitsWinsAttr228) != 3 {
		t.Fatal("champion crown did not count a win")
	}
	board = fightPitsScoreboard228(a)
	if board["participants"] != 0 || board["active"] != false ||
		board["inside"] != false {
		t.Fatalf("round not reset after crown: %v", board)
	}
	if fightPitsLogout228(b) != -1 ||
		fightPitsLogout228(nil) != -1 {
		t.Fatal("repeat/nil logout not inert")
	}
	// An emptied waiting round deactivates, no crown.
	fightPits194.Lock()
	fightPits194.participants[b] = true
	fightPits194.active = false
	fightPits194.Unlock()
	if got := fightPitsLogout228(b); got != 0 {
		t.Fatalf("solo logout remaining = %d", got)
	}
	if attrInt194(b, fightPitsWinsAttr228) != 0 {
		t.Fatal("solo entrant crowned")
	}
}

func TestBarbarianAssaultScoreboard228(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{BarbarianAssaultPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase228ba",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("barbarian-assault:role", "healer")
	p.SetAttribute("barbarian-assault:wave", 4)
	p.SetAttribute("barbarian-assault:queen-kills", 1)
	baAddPoints197(p, "attacker", 30)
	baAddPoints197(p, "healer", 45)
	p.SetAttribute("barbarian-assault:level-healer", 3)

	board := baScoreboard228(p)
	points, _ := board["points"].(map[string]int)
	levels, _ := board["levels"].(map[string]int)
	if board["role"] != "healer" || board["wave"] != 4 ||
		board["queenKills"] != 1 ||
		board["totalPoints"] != 75 ||
		points["attacker"] != 30 || points["healer"] != 45 ||
		points["defender"] != 0 ||
		levels["healer"] != 3 || levels["attacker"] != 1 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := baScoreboardLine228(p)
	if !strings.Contains(line, "healer 45 (level 3)") ||
		!strings.Contains(line, "Total 75 honour points") ||
		!strings.Contains(line, "1 queen kill(s)") ||
		!strings.Contains(line, "You are the healer on wave 4") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// A fresh player: zeroed points, level 1 roles, no
	// current game; nil is inert.
	fresh := game.NewPlayer("phase228bafresh",
		game.Location{X: 3222, Y: 3218})
	board = baScoreboard228(fresh)
	if board["totalPoints"] != 0 || board["role"] != "" ||
		board["wave"] != 0 {
		t.Fatalf("fresh scoreboard = %v", board)
	}
	if baScoreboard228(nil)["totalPoints"] != 0 {
		t.Fatal("nil scoreboard not inert")
	}
}
