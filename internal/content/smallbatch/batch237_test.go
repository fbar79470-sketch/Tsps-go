package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 237: pyre/fletcher pacts, Temple Trekking
// scoreboard.

func TestLeaguePactPyreFletcher237(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase237pact")
	target := game.NewPlayer("phase237target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillFiremaking, game.SkillFletching} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactPyre237(event) != 0 || pactFletcher237(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "pyre"); refusal != "" {
		t.Fatalf("pyre pact refused: %s", refusal)
	}
	if got := pactPyre237(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillFiremaking) != 100 {
		t.Fatalf("pyre boost = %d, firemaking = %d", got,
			p.Skills().CurrentLevel(game.SkillFiremaking))
	}
	if pactFletcher237(event) != 0 {
		t.Fatal("fletcher fired under the pyre pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillFiremaking,
		99+pactBoostCap228, true)
	if pactPyre237(event) != 0 {
		t.Fatal("pyre past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillFiremaking, 120, true)
	if pactPyre237(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillFiremaking) != 120 {
		t.Fatal("pyre lowered a higher boost")
	}
	if pactPyre237(hit225(p, target, 0)) != 0 {
		t.Fatal("pyre from a zero hit")
	}

	if refusal := leagueSetPact223(p, "fletcher"); refusal != "" {
		t.Fatalf("fletcher pact refused: %s", refusal)
	}
	if got := pactFletcher237(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillFletching) != 100 {
		t.Fatalf("fletcher boost = %d, fletching = %d", got,
			p.Skills().CurrentLevel(game.SkillFletching))
	}
	if pactFletcher237(hit225(p, target, 0)) != 0 {
		t.Fatal("fletcher from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "pyre") ||
		!strings.Contains(refusal, "fletcher") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestTrekScoreboard237(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{TempleTrekkingPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase237trek",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("temple-trekking:trips", 12)
	p.SetAttribute("temple-trekking:follower", "Pazuzu")
	p.SetAttribute("temple-trekking:difficulty", "hard")
	p.SetAttribute("temple-trekking:events", 3)
	p.SetAttribute("temple-trekking:points", 1500)
	p.SetAttribute("temple-trekking:token-points", 2400)
	// Finishing treks counts lifetime points earned; the
	// counter never moved before.
	trekPointsEarned237(p, 2400)
	trekPointsEarned237(p, 325)
	trekPointsEarned237(p, 0)

	board := trekScoreboard237(p)
	if board["trips"] != 12 ||
		board["pointsEarned"] != 2725 ||
		board["escorting"] != true ||
		board["follower"] != "Pazuzu" ||
		board["difficulty"] != "hard" ||
		board["events"] != 3 ||
		board["points"] != 1500 ||
		board["tokenPoints"] != 2400 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := trekScoreboardLine237(p)
	if !strings.Contains(line, "12 trip(s)") ||
		!strings.Contains(line, "2725 trek point(s) earned lifetime") ||
		!strings.Contains(line, "Escorting Pazuzu (hard)") ||
		!strings.Contains(line, "Reward token worth 2400") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Between treks the escort fields clear but the
	// lifetime total stands.
	p.SetAttribute("temple-trekking:follower", nil)
	p.SetAttribute("temple-trekking:difficulty", "")
	p.SetAttribute("temple-trekking:points", 0)
	p.SetAttribute("temple-trekking:token-points", 0)
	if board := trekScoreboard237(p); board["escorting"] != false ||
		board["pointsEarned"] != 2725 {
		t.Fatalf("idle scoreboard = %v", board)
	}
	trekPointsEarned237(nil, 10)
	if board := trekScoreboard237(nil); board["trips"] != 0 ||
		board["escorting"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
