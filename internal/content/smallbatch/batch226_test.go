package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 226: locked league region walking gate, swift/greed
// pacts, Soul Wars souls scoreboard.

func TestLeagueRegionClassifier226(t *testing.T) {
	// Every travel capital classifies as its own region.
	for region, capital := range leagueCapitals224 {
		if got := leagueRegionAt226(capital); got != region {
			t.Fatalf("capital %v classified %q, want %q",
				capital, got, region)
		}
	}
	// Underground and unclassified tiles stay open.
	if got := leagueRegionAt226(game.Location{X: 3222, Y: 3218, Z: 1}); got != "" {
		t.Fatalf("underground classified %q", got)
	}
	if got := leagueRegionAt226(game.Location{X: 1000, Y: 1000}); got != "" {
		t.Fatalf("unclassified tile classified %q", got)
	}
}

func TestLeagueBorder226(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase226border")
	// Crossing from Misthalin (starter) into locked
	// Asgarnia is blocked and puts the player back.
	prev := game.Location{X: 3085, Y: 3300}
	next := game.Location{X: 3075, Y: 3300}
	p.SetLocation(next)
	event := &plugins.PlayerMapSquareChangeEvent{
		Player: p, Previous: prev, Location: next}
	if !leagueBorder226(nil, event) {
		t.Fatal("locked crossing not blocked")
	}
	if p.Location() != prev {
		t.Fatalf("blocked player at %v, want %v", p.Location(), prev)
	}
	// Unlock Asgarnia (points gate) and the crossing opens.
	p.SetAttribute("league:points", 10000)
	if refusal := leagueUnlockRegion222(p, "Asgarnia"); refusal != "" {
		t.Fatalf("unlock refused: %s", refusal)
	}
	p.SetLocation(next)
	if leagueBorder226(nil, event) {
		t.Fatal("unlocked crossing blocked")
	}
	// Already inside locked ground is never trapped:
	// Kandarin -> Asgarnia is open for a fresh character
	// even though both are locked for them.
	fresh := leaguePlayer224("phase226trapped")
	inside := &plugins.PlayerMapSquareChangeEvent{
		Player:   fresh,
		Previous: game.Location{X: 2662, Y: 3305}, // Kandarin
		Location: game.Location{X: 2965, Y: 3380}, // Asgarnia
	}
	if leagueBorder226(nil, inside) {
		t.Fatal("player inside locked ground trapped")
	}
	// Non-league characters are never gated.
	plain := game.NewPlayer("phase226plain", next)
	plainEvent := &plugins.PlayerMapSquareChangeEvent{
		Player: plain, Previous: prev, Location: next}
	if leagueBorder226(nil, plainEvent) {
		t.Fatal("non-league crossing blocked")
	}
	if leagueBorder226(nil, nil) {
		t.Fatal("nil event blocked")
	}
}

func TestLeaguePactSwiftGreed226(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase226pact")
	target := game.NewPlayer("phase226target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	event := hit225(p, target, 40)

	p.SetRunEnergy(50)
	if pactSwift226(event) != 0 || pactGreed226(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "swift"); refusal != "" {
		t.Fatalf("swift pact refused: %s", refusal)
	}
	if got := pactSwift226(event); got != pactSwiftGain226 ||
		p.GetRunEnergy() != 55 {
		t.Fatalf("swift gain = %d, energy = %v", got, p.GetRunEnergy())
	}
	p.SetRunEnergy(98)
	if got := pactSwift226(event); got != 2 || p.GetRunEnergy() != 100 {
		t.Fatalf("capped swift = %d, energy = %v", got, p.GetRunEnergy())
	}
	if pactSwift226(hit225(p, target, 0)) != 0 {
		t.Fatal("swift from a zero hit")
	}

	if refusal := leagueSetPact223(p, "greed"); refusal != "" {
		t.Fatalf("greed pact refused: %s", refusal)
	}
	before := coins194(p)
	if got := pactGreed226(event); got != 4 ||
		coins194(p) != before+4 {
		t.Fatalf("greed payout = %d, coins = %d", got, coins194(p))
	}
	if pactGreedCoins226(0) != 0 || pactGreedCoins226(5) != 1 ||
		pactGreedCoins226(25) != 2 {
		t.Fatal("greed coin table wrong")
	}
	if refusal := leagueSetPact223(p, "bogus"); !strings.Contains(refusal, "greed") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestSoulWarsScoreboard226(t *testing.T) {
	soulWarsReset226()
	defer soulWarsReset226()
	hub := plugins.NewHub([]plugins.Plugin{SoulWarsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	red := game.NewPlayer("phase226red", game.Location{X: 1890, Y: 3160})
	blue := game.NewPlayer("phase226blue", game.Location{X: 1890, Y: 3160})
	for p, team := range map[*game.Player]string{red: "red", blue: "blue"} {
		p.SetAttribute("soul-wars:team", team)
		p.SetAttribute("soul-wars:inside", true)
		soulWarsJoin226(p, team)
	}
	if got := soulWarsOffer226(red); got != 1 {
		t.Fatalf("red souls = %d", got)
	}
	soulWarsOffer226(red)
	soulWarsOffer226(blue)
	// Outside players cannot offer.
	outside := game.NewPlayer("phase226outside",
		game.Location{X: 3222, Y: 3218})
	if soulWarsOffer226(outside) != -1 {
		t.Fatal("outside offer accepted")
	}

	board := soulWarsScoreboard226(red)
	if board["red"] != 2 || board["blue"] != 1 ||
		board["redPlayers"] != 1 || board["bluePlayers"] != 1 ||
		board["leader"] != "red" || board["team"] != "red" {
		t.Fatalf("scoreboard = %v", board)
	}
	line := soulWarsScoreboardLine226(blue)
	for _, want := range []string{"red 2 soul", "blue 1 soul",
		"red team leads", "blue team"} {
		if !strings.Contains(line, want) {
			t.Fatalf("scoreboard line %q missing %q", line, want)
		}
	}
	// The hub query fills the same snapshot, and the offer
	// event accepts for an inside player.
	req := map[string]any{"player": blue}
	hub.EmitCustomEvent("soul-wars:scoreboard", req)
	if req["leader"] != "red" || req["team"] != "blue" {
		t.Fatalf("scoreboard query = %v", req)
	}
	offer := map[string]any{"player": blue}
	hub.EmitCustomEvent("soul-wars:offer-soul", offer)
	if offer["accepted"] != true || offer["blue"] != 2 {
		t.Fatalf("offer event = %v", offer)
	}
	if board := soulWarsScoreboard226(nil); board["leader"] != "" {
		t.Fatalf("level scoreboard = %v", board)
	}
	// Rejoining moves the registration; the last leave
	// resets the souls score.
	soulWarsJoin226(blue, "red")
	if board := soulWarsScoreboard226(nil); board["redPlayers"] != 2 ||
		board["bluePlayers"] != 0 {
		t.Fatalf("rejoin counts = %v", board)
	}
	soulWarsLeave226(red)
	soulWarsLeave226(blue)
	if board := soulWarsScoreboard226(nil); board["red"] != 0 ||
		board["redPlayers"] != 0 {
		t.Fatalf("reset scoreboard = %v", board)
	}
}
