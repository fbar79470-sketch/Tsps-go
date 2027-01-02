package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 218: gravedigger emote unlocks, Trouble Brewing
// brew/finish producer.

func TestGravedigger218(t *testing.T) {
	if randomEventKind216("Leo") != "gravedigger" {
		t.Fatal("Leo does not complete the gravedigger event")
	}
	unlocked := map[string]bool{}
	stub := plugins.Plugin{
		Name: "EmotesStub218",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("emotes:unlock",
				func(payload any) {
					req, _ := payload.(map[string]any)
					varbit, _ := req["varbit"].(string)
					if varbit != "" && !unlocked[varbit] {
						unlocked[varbit] = true
						req["unlocked"] = true
					}
				})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{RandomEventsPlugin, stub},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase218grave",
		game.Location{X: 3222, Y: 3218})
	complete := func() bool {
		p.SetAttribute("random-events:active", true)
		p.SetAttribute("random-events:active-kind",
			"gravedigger")
		return completeRandom216(p, "gravedigger")
	}
	if !complete() || !unlocked["emote_zombie_walk"] ||
		unlocked["emote_zombie_dance"] {
		t.Fatalf("first gravedigger unlock wrong: %v", unlocked)
	}
	if !complete() || !unlocked["emote_zombie_dance"] {
		t.Fatalf("second gravedigger unlock wrong: %v", unlocked)
	}
	complete()
	if len(unlocked) != 2 {
		t.Fatalf("extra unlocks: %v", unlocked)
	}
}

func TestTroubleBrewing218(t *testing.T) {
	completed := []map[string]any{}
	stub := plugins.Plugin{
		Name: "TroubleStub218",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("trouble-brewing:completed",
				func(payload any) {
					if req, ok := payload.(map[string]any); ok {
						completed = append(completed, req)
					}
				})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{TroubleBrewingPlugin, stub},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("TroubleBrewing")
	p := game.NewPlayer("phase218trouble",
		game.Location{X: 3812, Y: 3027})
	// No game: brew and finish refuse, nothing emitted.
	if troubleBrew218(p) || troubleFinish218(api, p) != -1 ||
		len(completed) != 0 {
		t.Fatal("brewed/finished outside a game")
	}
	troubleJoin218(p, "red")
	// Short ingredients: no brew, nothing consumed.
	if troubleBrew218(p) {
		t.Fatal("brewed without ingredients")
	}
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
	if !troubleBrew218(p) ||
		attrInt194(p, troubleBrewsAttr218) != 1 ||
		troubleHeldNamed218(p, "Bitternut") != 0 {
		t.Fatal("full set did not brew/consume")
	}
	if brews := troubleFinish218(api, p); brews != 1 {
		t.Fatalf("finish brews = %d, want 1", brews)
	}
	if len(completed) != 1 ||
		completed[0]["won"] != true ||
		completed[0]["brews"] != 1 {
		t.Fatalf("completed payload wrong: %v", completed)
	}
	// Pieces paid by the plugin listener; no double pay.
	if attrInt194(p, troublePiecesAttr) !=
		troubleReward195(true, 1) {
		t.Fatalf("pieces = %d", attrInt194(p, troublePiecesAttr))
	}
	if troubleFinish218(api, p) != -1 || len(completed) != 1 {
		t.Fatal("second finish paid again")
	}
	// A brewless game still completes, not won.
	troubleJoin218(p, "blue")
	if brews := troubleFinish218(api, p); brews != 0 ||
		len(completed) != 2 || completed[1]["won"] != false {
		t.Fatalf("brewless finish wrong: %v", completed)
	}
}
