package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 221: raid mode variants, Trouble Brewing team
// score.

func TestRaidModes221(t *testing.T) {
	// Mode resolution per raid; unknown tails and modes
	// on modeless cores refuse.
	for _, tc := range []struct {
		e    encounter199
		tail string
		key  string
	}{
		{cox199, "cm", "challenge"},
		{cox199, "challenge", "challenge"},
		{tob199, "em", "entry"},
		{tob199, "story", "entry"},
		{tob199, "hard", "hard"},
		{toa199, "xm", "expert"},
		{toa199, "entry", "entry"},
	} {
		mode, ok := raidModeFor221(tc.e, tc.tail)
		if !ok || mode.key != tc.key {
			t.Fatalf("raidModeFor221(%s,%q) = %v,%v",
				tc.e.label, tc.tail, mode, ok)
		}
	}
	if _, ok := raidModeFor221(cox199, "hard"); ok {
		t.Fatal("CoX accepted a ToB mode")
	}
	if _, ok := raidModeFor221(fractured199, "cm"); ok {
		t.Fatal("modeless core accepted a mode")
	}

	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{ChambersOfXericPlugin,
		capture209(&events, &payloads,
			"combat-achievements:kill",
			"chambers-of-xeric:completed")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.apis["ChambersOfXeric"]
	p := game.NewPlayer("phase221cox",
		game.Location{X: 3222, Y: 3218})
	p.EmitCustomEvent = hub.EmitCustomEvent
	mode, _ := raidModeFor221(cox199, "cm")
	cox199.startMode221(api, p, mode)
	if raidRunMode221(cox199, p) != "challenge" {
		t.Fatal("run mode not tracked")
	}
	for range cox199.rooms {
		if !cox199.advance(api, p) {
			t.Fatal("advance refused inside")
		}
	}
	if attrInt194(p, cox199.attr) != 1 ||
		attrInt194(p, raidModeAttr221(cox199, mode)) != 1 ||
		raidRunMode221(cox199, p) != "" {
		t.Fatal("mode completion not recorded/cleared")
	}
	// CA: base kill (killCount195) + mode kill synced.
	monsters := map[string]int{}
	completedMode := ""
	for i, name := range events {
		switch name {
		case "combat-achievements:kill":
			monster, _ := payloads[i]["monster"].(string)
			monsters[monster] = attrNumber(payloads[i]["count"])
		case "chambers-of-xeric:completed":
			completedMode, _ = payloads[i]["mode"].(string)
		}
	}
	if monsters["Chambers of Xeric"] != 1 ||
		monsters["Chambers of Xeric: Challenge Mode"] != 1 ||
		completedMode != "challenge" {
		t.Fatalf("ca/completed wrong: %v mode=%q",
			monsters, completedMode)
	}
	// Restore answerer fills the mode tally.
	counts := map[string]any{}
	answerCAKillCount213(map[string]any{
		"player": p, "counts": counts})
	if counts["Chambers of Xeric: Challenge Mode"] != 1 {
		t.Fatalf("restore counts = %v", counts)
	}
	// A normal run records no mode tally.
	cox199.start(api, p)
	for range cox199.rooms {
		cox199.advance(api, p)
	}
	if attrInt194(p, raidModeAttr221(cox199, mode)) != 1 {
		t.Fatal("normal run bumped the mode tally")
	}
}

func TestTroubleTeamScore221(t *testing.T) {
	troubleResetScore221()
	defer troubleResetScore221()
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{TroubleBrewingPlugin,
		capture209(&events, &payloads,
			"trouble-brewing:completed")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("TroubleBrewing")
	red := game.NewPlayer("phase221red",
		game.Location{X: 3812, Y: 3027})
	blue := game.NewPlayer("phase221blue",
		game.Location{X: 3812, Y: 3027})
	for _, p := range []*game.Player{red, blue} {
		p.SetItemDefinitions(fakeDefs{names: map[int]string{
			1: "Bitternut", 2: "Sweetgrubs",
			3: "Bucket of water", 4: "Coloured water",
			5: "Scrapey tree bark",
		}})
		for id, amount := range map[int]int{
			1: 1, 2: 1, 3: 5, 4: 3, 5: 1,
		} {
			p.Inventory().Adds(id, amount)
		}
	}
	troubleJoin218(red, "red")
	troubleJoin218(blue, "blue")
	if !troubleBrew218(red) {
		t.Fatal("red brew refused")
	}
	if troubleTeamScore221("red") != 1 ||
		troubleTeamScore221("blue") != 0 {
		t.Fatal("team score not shared")
	}
	// Blue finishes brewless but the game is not over:
	// red's score stands, blue loses (not a draw).
	if brews := troubleFinish218(api, blue); brews != 0 {
		t.Fatalf("blue brews = %d", brews)
	}
	if len(payloads) != 1 || payloads[0]["won"] != false ||
		payloads[0]["draw"] != false ||
		payloads[0]["teamScore"] != 0 ||
		payloads[0]["opposingScore"] != 1 {
		t.Fatalf("blue payload wrong: %v", payloads)
	}
	if troubleTeamScore221("red") != 1 {
		t.Fatal("score reset before the last finish")
	}
	// Red finishes last: wins, then scores reset.
	if brews := troubleFinish218(api, red); brews != 1 {
		t.Fatalf("red brews = %d", brews)
	}
	if len(payloads) != 2 || payloads[1]["won"] != true ||
		payloads[1]["teamScore"] != 1 ||
		payloads[1]["opposingScore"] != 0 {
		t.Fatalf("red payload wrong: %v", payloads)
	}
	if troubleTeamScore221("red") != 0 {
		t.Fatal("score not reset after the game")
	}
	// A level game draws: nobody brews.
	troubleJoin218(red, "red")
	if brews := troubleFinish218(api, red); brews != 0 ||
		payloads[2]["won"] != false ||
		payloads[2]["draw"] != true {
		t.Fatalf("draw payload wrong: %v", payloads)
	}
}
