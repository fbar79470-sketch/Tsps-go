package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 224: leech/sparing pacts, melee/magic charge
// sparing, league region travel.

func leaguePlayer224(name string) *game.Player {
	p := game.NewPlayer(name, game.Location{X: 3222, Y: 3218})
	p.Profile = "league"
	return p
}

func TestLeaguePactLeech224(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase224leech")
	setHP(p, 99, 50)
	target := game.NewPlayer("phase224target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()

	dmg := 40
	hit := game.NewPendingHitConfig(&p.Mobile, &target.Mobile,
		game.MeleeMethod, game.PendingHitConfig{Damage: &dmg, StatusDamage: true})
	event := &plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, Hit: hit}

	// No pact: no heal. Leech pact: a tenth of 40.
	if pactLeech224(event) != 0 {
		t.Fatal("leech without a pact")
	}
	if refusal := leagueSetPact223(p, "leech"); refusal != "" {
		t.Fatalf("leech pact refused: %s", refusal)
	}
	if got := pactLeech224(event); got != 4 ||
		p.Skills().CurrentLevel(game.SkillHitpoints) != 54 {
		t.Fatalf("leech heal = %d, hp = %d", got,
			p.Skills().CurrentLevel(game.SkillHitpoints))
	}
	// Capped at max, overheal never lowered.
	setHP(p, 99, 98)
	if got := pactLeech224(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillHitpoints) != 99 {
		t.Fatalf("capped leech = %d, hp = %d", got,
			p.Skills().CurrentLevel(game.SkillHitpoints))
	}
	setHP(p, 99, 110)
	if pactLeech224(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillHitpoints) != 110 {
		t.Fatal("overheal lowered by leech")
	}
	if pactLeechHeal224(0) != 0 || pactLeechHeal224(5) != 1 ||
		pactLeechHeal224(25) != 2 {
		t.Fatal("leech heal table wrong")
	}
}

func TestLeaguePactSparing224(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	old := randFloat224
	defer func() { randFloat224 = old }()
	randFloat224 = func() float64 { return 0 }
	p := leaguePlayer224("phase224sparing")

	// No pact: melee charge never spared.
	req := map[string]any{"player": p, "itemId": 19675, "skip": false}
	answerMeleeCharge224(req)
	if req["skip"] != false {
		t.Fatal("charge spared without a pact")
	}
	if refusal := leagueSetPact223(p, "sparing"); refusal != "" {
		t.Fatalf("sparing pact refused: %s", refusal)
	}
	// Arclight (melee) and sanguinesti (magic) spare at roll 0.
	for _, itemID := range []int{19675, 22323} {
		req = map[string]any{"player": p, "itemId": itemID, "skip": false}
		answerMeleeCharge224(req)
		if req["skip"] != true {
			t.Fatalf("item %d charge not spared at roll 0", itemID)
		}
	}
	// Ava's ranged weapons are excluded (Phase 223 owns them).
	req = map[string]any{"player": p, "itemId": 27610, "skip": false}
	answerMeleeCharge224(req)
	if req["skip"] != false {
		t.Fatal("venator charge spared by sparing pact")
	}
	// A failed roll spends the charge.
	randFloat224 = func() float64 { return 0.99 }
	req = map[string]any{"player": p, "itemId": 19675, "skip": false}
	answerMeleeCharge224(req)
	if req["skip"] != false {
		t.Fatal("charge spared on a failed roll")
	}
	// The hub route answers too (one roll per ask pair).
	randFloat224 = func() float64 { return 0 }
	req = map[string]any{"player": p, "itemId": 19675, "skip": false}
	hub.EmitCustomEvent("combat:melee-charge", req)
	if req["skip"] != true {
		t.Fatal("hub melee-charge answer missing")
	}
}

func TestLeagueTravel224(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase224travel")

	// Starter region travels; locked region refuses in place.
	if refusal := leagueTravel224(nil, p, "Karamja"); refusal != "" {
		t.Fatalf("starter travel refused: %s", refusal)
	}
	if p.Location() != leagueCapitals224["Karamja"] {
		t.Fatalf("travel landed at %v", p.Location())
	}
	before := p.Location()
	if refusal := leagueTravel224(nil, p, "Asgarnia"); !strings.Contains(refusal, "locked") {
		t.Fatalf("locked travel refusal = %q", refusal)
	}
	if p.Location() != before {
		t.Fatal("locked travel still moved the player")
	}
	// Unlock (points gate, Phase 222), then travel works.
	p.SetAttribute("league:points", 500)
	if refusal := leagueUnlockRegion222(p, "Asgarnia"); refusal != "" {
		t.Fatalf("unlock refused: %s", refusal)
	}
	if refusal := leagueTravel224(nil, p, "asgarnia"); refusal != "" {
		t.Fatalf("unlocked travel refused: %s", refusal)
	}
	if p.Location() != leagueCapitals224["Asgarnia"] {
		t.Fatalf("travel landed at %v", p.Location())
	}
	if refusal := leagueTravel224(nil, p, "Nowhere"); !strings.Contains(refusal, "Unknown") {
		t.Fatalf("unknown travel refusal = %q", refusal)
	}
	plain := game.NewPlayer("phase224plain",
		game.Location{X: 3222, Y: 3218})
	if leagueTravel224(nil, plain, "Misthalin") == "" {
		t.Fatal("non-league travel accepted")
	}
	// Every region has a capital tile.
	for _, region := range leagueRegions199 {
		if _, ok := leagueCapitals224[region]; !ok {
			t.Fatalf("no capital for %s", region)
		}
	}
}
