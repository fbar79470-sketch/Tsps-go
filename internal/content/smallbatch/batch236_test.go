package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 236: chef/forger pacts, Giants' Foundry
// scoreboard.

func TestLeaguePactChefForger236(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase236pact")
	target := game.NewPlayer("phase236target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillCooking, game.SkillSmithing} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactChef236(event) != 0 || pactForger236(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "chef"); refusal != "" {
		t.Fatalf("chef pact refused: %s", refusal)
	}
	if got := pactChef236(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillCooking) != 100 {
		t.Fatalf("chef boost = %d, cooking = %d", got,
			p.Skills().CurrentLevel(game.SkillCooking))
	}
	if pactForger236(event) != 0 {
		t.Fatal("forger fired under the chef pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillCooking,
		99+pactBoostCap228, true)
	if pactChef236(event) != 0 {
		t.Fatal("chef past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillCooking, 120, true)
	if pactChef236(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillCooking) != 120 {
		t.Fatal("chef lowered a higher boost")
	}
	if pactChef236(hit225(p, target, 0)) != 0 {
		t.Fatal("chef from a zero hit")
	}

	if refusal := leagueSetPact223(p, "forger"); refusal != "" {
		t.Fatalf("forger pact refused: %s", refusal)
	}
	if got := pactForger236(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillSmithing) != 100 {
		t.Fatalf("forger boost = %d, smithing = %d", got,
			p.Skills().CurrentLevel(game.SkillSmithing))
	}
	if pactForger236(hit225(p, target, 0)) != 0 {
		t.Fatal("forger from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "chef") ||
		!strings.Contains(refusal, "forger") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestFoundryScoreboard236(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{GiantsFoundryPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase236foundry",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("giants-foundry:reputation", 1200)
	p.SetAttribute("giants-foundry:swords", 9)
	p.SetAttribute("giants-foundry:preform-tier", 3)
	p.SetAttribute("giants-foundry:tool-stage", 1)
	p.SetAttribute("giants-foundry:temperature", 55)
	// Handing in swords counts lifetime reputation earned;
	// the counter never moved before.
	foundryReputationEarned236(p, 80)
	foundryReputationEarned236(p, 95)
	foundryReputationEarned236(p, 0)

	board := foundryScoreboard236(p)
	if board["reputation"] != 1200 ||
		board["reputationEarned"] != 175 ||
		board["swords"] != 9 ||
		board["preformTier"] != 3 ||
		board["toolStage"] != 1 ||
		board["temperature"] != 55 ||
		board["bladeAffordable"] != false ||
		board["bladeReputationNeeded"] != 3800 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := foundryScoreboardLine236(p)
	if !strings.Contains(line, "1200 reputation held") ||
		!strings.Contains(line, "175 earned lifetime") ||
		!strings.Contains(line, "9 sword(s)") ||
		!strings.Contains(line, "Preform tier 3") ||
		!strings.Contains(line, "needs 3800 more") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Spending reputation does not erase the lifetime
	// total, and a full blade purse flips affordability.
	p.SetAttribute("giants-foundry:reputation", 5000)
	if board := foundryScoreboard236(p); board["reputationEarned"] != 175 ||
		board["bladeAffordable"] != true ||
		board["bladeReputationNeeded"] != 0 {
		t.Fatalf("blade scoreboard = %v", board)
	}
	foundryReputationEarned236(nil, 10)
	if board := foundryScoreboard236(nil); board["reputation"] != 0 ||
		board["swords"] != 0 ||
		board["bladeReputationNeeded"] != 5000 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
