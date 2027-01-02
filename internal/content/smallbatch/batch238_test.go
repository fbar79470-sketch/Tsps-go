package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 238: grove/mason pacts.

func TestLeaguePactGroveMason238(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase238pact")
	target := game.NewPlayer("phase238target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillFarming, game.SkillConstruction} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactGrove238(event) != 0 || pactMason238(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "grove"); refusal != "" {
		t.Fatalf("grove pact refused: %s", refusal)
	}
	if got := pactGrove238(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillFarming) != 100 {
		t.Fatalf("grove boost = %d, farming = %d", got,
			p.Skills().CurrentLevel(game.SkillFarming))
	}
	if pactMason238(event) != 0 {
		t.Fatal("mason fired under the grove pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillFarming,
		99+pactBoostCap228, true)
	if pactGrove238(event) != 0 {
		t.Fatal("grove past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillFarming, 120, true)
	if pactGrove238(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillFarming) != 120 {
		t.Fatal("grove lowered a higher boost")
	}
	if pactGrove238(hit225(p, target, 0)) != 0 {
		t.Fatal("grove from a zero hit")
	}

	if refusal := leagueSetPact223(p, "mason"); refusal != "" {
		t.Fatalf("mason pact refused: %s", refusal)
	}
	if got := pactMason238(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillConstruction) != 100 {
		t.Fatalf("mason boost = %d, construction = %d", got,
			p.Skills().CurrentLevel(game.SkillConstruction))
	}
	if pactMason238(hit225(p, target, 0)) != 0 {
		t.Fatal("mason from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "grove") ||
		!strings.Contains(refusal, "mason") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}
