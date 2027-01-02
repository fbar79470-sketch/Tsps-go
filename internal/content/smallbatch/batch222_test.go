package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 222: raid mode reward scaling, Moons camp
// supplies, league region gating.

func TestRaidRewardScaling222(t *testing.T) {
	for mode, want := range map[string]int{
		"": 60000, "entry": 30000, "challenge": 90000,
		"hard": 90000, "expert": 120000, "bogus": 60000,
	} {
		if got := raidScaledCoins222(60000, mode); got != want {
			t.Fatalf("coins mode %q = %d, want %d", mode, got, want)
		}
	}
	if got := raidScaledUnique222(0.1, "entry"); got != 0.05 {
		t.Fatalf("entry unique = %v", got)
	}
	if got := raidScaledUnique222(0.9, "expert"); got != 1 {
		t.Fatalf("expert unique not capped: %v", got)
	}

	old := randFloat199
	randFloat199 = func() float64 { return 0.99 } // no unique
	defer func() { randFloat199 = old }()
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{TheatreOfBloodPlugin,
		capture209(&events, &payloads, "tob:completed")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("TheatreOfBlood")
	p := game.NewPlayer("phase222tob", game.Location{X: 3222, Y: 3218})
	p.SetItemDefinitions(fakeDefs{})
	p.EmitCustomEvent = hub.EmitCustomEvent
	for _, tc := range []struct {
		tail  string
		coins int
		scale float64
	}{
		{"em", 37500, 0.5},
		{"hm", 37500 + 112500, 1.5},
	} {
		mode, _ := raidModeFor221(tob199, tc.tail)
		tob199.startMode221(api, p, mode)
		for range tob199.rooms {
			tob199.advance(api, p)
		}
		if coins194(p) != tc.coins {
			t.Fatalf("%s coins = %d, want %d",
				tc.tail, coins194(p), tc.coins)
		}
		last := payloads[len(payloads)-1]
		if last["rewardScale"] != tc.scale {
			t.Fatalf("%s payload = %v", tc.tail, last)
		}
	}
}

func TestMoonsSupplies222(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{MoonsOfPerilPlugin,
		capture209(&events, &payloads, "moons-of-peril:supplies")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("MoonsOfPeril")
	p := game.NewPlayer("phase222moons",
		game.Location{X: 1400, Y: 9600}) // Neypotzli
	p.EmitCustomEvent = hub.EmitCustomEvent
	p.Skills().DecreaseCurrentLevel(game.SkillHitpoints, 5, 1)
	if !moonsSupplies222(api, p) {
		t.Fatal("first supplies refused")
	}
	if p.Skills().CurrentLevel(game.SkillHitpoints) !=
		p.Skills().MaxLevel(game.SkillHitpoints) ||
		held194(p, 2434) != 1 || held194(p, 7946) != 2 {
		t.Fatal("supplies did not restore/hand over")
	}
	if moonsSupplies222(api, p) {
		t.Fatal("second claim in one cycle allowed")
	}
	p.SetAttribute("moons-of-peril:chests", 1)
	if !moonsSupplies222(api, p) || held194(p, 2434) != 2 {
		t.Fatal("claim after a chest refused")
	}
	if len(events) != 2 {
		t.Fatalf("supplies events = %v", events)
	}
	outside := game.NewPlayer("phase222outside",
		game.Location{X: 3222, Y: 3218})
	if moonsSupplies222(api, outside) {
		t.Fatal("supplies outside Neypotzli allowed")
	}
}

func TestLeagueRegionGating222(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase222league",
		game.Location{X: 3222, Y: 3218})
	p.Profile = "league"
	p.EmitCustomEvent = hub.EmitCustomEvent

	if !leagueRegionUnlocked222(p, "Misthalin") ||
		leagueRegionUnlocked222(p, "Asgarnia") ||
		leagueRegionUnlocked222(p, "Nowhere") {
		t.Fatal("starter/unknown region answers wrong")
	}
	if refusal := leagueUnlockRegion222(p, "Asgarnia"); !strings.Contains(refusal, "500") {
		t.Fatalf("free unlock not refused: %q", refusal)
	}
	if leagueRegionUnlocked222(p, "Asgarnia") {
		t.Fatal("refused unlock still granted")
	}
	p.SetAttribute("league:points", 500)
	if refusal := leagueUnlockRegion222(p, "asgarnia"); refusal != "" {
		t.Fatalf("gated unlock refused: %q", refusal)
	}
	// Points gate, not spent; next region costs more.
	if attrInt194(p, "league:points") != 500 {
		t.Fatal("unlock spent points")
	}
	if refusal := leagueUnlockRegion222(p, "Kandarin"); !strings.Contains(refusal, "1500") {
		t.Fatalf("second unlock threshold wrong: %q", refusal)
	}
	if refusal := leagueUnlockRegion222(p, "Asgarnia"); !strings.Contains(refusal, "already") {
		t.Fatalf("re-unlock refusal wrong: %q", refusal)
	}
	// The league:region answerer fills the query.
	req := map[string]any{"player": p, "region": "Asgarnia",
		"unlocked": false}
	hub.EmitCustomEvent("league:region", req)
	if req["unlocked"] != true {
		t.Fatalf("league:region answer = %v", req)
	}
	req = map[string]any{"player": p, "region": "Kandarin",
		"unlocked": true}
	hub.EmitCustomEvent("league:region", req)
	if req["unlocked"] != false {
		t.Fatalf("league:region locked answer = %v", req)
	}
}
