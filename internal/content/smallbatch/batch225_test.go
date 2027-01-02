package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 225: siphon/momentum pacts, Trouble Brewing
// scoreboard.

func hit225(p, target *game.Player, dmg int) *plugins.CombatHitResolvedEvent {
	hit := game.NewPendingHitConfig(&p.Mobile, &target.Mobile,
		game.MeleeMethod, game.PendingHitConfig{Damage: &dmg, StatusDamage: true})
	return &plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, Hit: hit}
}

func TestLeaguePactSiphonMomentum225(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase225pact")
	target := game.NewPlayer("phase225target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	p.Skills().SetLevel(game.SkillPrayer, 99)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 50, true)

	event := hit225(p, target, 40)
	if pactSiphon225(event) != 0 || pactMomentum225(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "siphon"); refusal != "" {
		t.Fatalf("siphon pact refused: %s", refusal)
	}
	if got := pactSiphon225(event); got != 4 ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 54 {
		t.Fatalf("siphon restore = %d, prayer = %d", got,
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
	// Capped at max Prayer, overheal never lowered.
	p.Skills().SetCurrentLevel(game.SkillPrayer, 98, true)
	if got := pactSiphon225(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 99 {
		t.Fatalf("capped siphon = %d, prayer = %d", got,
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
	p.Skills().SetCurrentLevel(game.SkillPrayer, 110, true)
	if pactSiphon225(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillPrayer) != 110 {
		t.Fatal("overheal lowered by siphon")
	}
	if pactSiphonRestore225(0) != 0 || pactSiphonRestore225(5) != 1 ||
		pactSiphonRestore225(25) != 2 {
		t.Fatal("siphon restore table wrong")
	}

	if refusal := leagueSetPact223(p, "momentum"); refusal != "" {
		t.Fatalf("momentum pact refused: %s", refusal)
	}
	p.GetCombat().SetSpecialPercentage(50)
	if got := pactMomentum225(event); got != pactMomentumGain225 ||
		p.GetCombat().SpecialPercentage() != 55 {
		t.Fatalf("momentum gain = %d, special = %d", got,
			p.GetCombat().SpecialPercentage())
	}
	p.GetCombat().SetSpecialPercentage(98)
	if got := pactMomentum225(event); got != 2 ||
		p.GetCombat().SpecialPercentage() != 100 {
		t.Fatalf("capped momentum = %d, special = %d", got,
			p.GetCombat().SpecialPercentage())
	}
	if pactMomentum225(hit225(p, target, 0)) != 0 {
		t.Fatal("momentum from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); !strings.Contains(refusal, "siphon") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestTroubleScoreboard225(t *testing.T) {
	troubleResetScore221()
	defer troubleResetScore221()
	hub := plugins.NewHub([]plugins.Plugin{TroubleBrewingPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	red := game.NewPlayer("phase225red", game.Location{X: 3812, Y: 3027})
	blue := game.NewPlayer("phase225blue", game.Location{X: 3812, Y: 3027})
	troubleJoin218(red, "red")
	troubleJoin218(blue, "blue")
	troubleBrewScore221("red")
	troubleBrewScore221("red")
	troubleBrewScore221("blue")
	red.SetAttribute(troubleBrewsAttr218, 2)

	board := troubleScoreboard225(red)
	if board["red"] != 2 || board["blue"] != 1 ||
		board["redPlayers"] != 1 || board["bluePlayers"] != 1 ||
		board["leader"] != "red" || board["team"] != "red" ||
		board["brews"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := troubleScoreboardLine225(red)
	for _, want := range []string{"red 2", "blue 1", "red team leads", "red team with 2 brew"} {
		if !strings.Contains(line, want) {
			t.Fatalf("scoreboard line %q missing %q", line, want)
		}
	}
	// The hub query fills the same snapshot.
	req := map[string]any{"player": blue}
	hub.EmitCustomEvent("trouble-brewing:scoreboard", req)
	if req["leader"] != "red" || req["team"] != "blue" {
		t.Fatalf("scoreboard query = %v", req)
	}
	// Level scores name no leader.
	troubleBrewScore221("blue")
	if board := troubleScoreboard225(nil); board["leader"] != "" ||
		board["team"] != "" {
		t.Fatalf("level scoreboard = %v", board)
	}
	if line := troubleScoreboardLine225(nil); !strings.Contains(line, "level") {
		t.Fatalf("level line = %q", line)
	}
}
