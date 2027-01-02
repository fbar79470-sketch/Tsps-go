package admincommands

import (
	"testing"

	"osrs-go-server/internal/content/teleportdest"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 218: ::tele asks adminpanel:teleport-destinations
// (map + typed contributor shapes) and teleports to the
// match; coordinates still work.
func TestTeleCatalogue218(t *testing.T) {
	var api *plugins.Api
	contributors := plugins.Plugin{
		Name: "TeleContributors218",
		Register: func(a *plugins.Api) {
			api = a
			a.OnCustomEvent(
				"adminpanel:teleport-destinations",
				func(payload any) {
					switch req := payload.(type) {
					case map[string]any:
						list, _ := req["list"].([]any)
						req["list"] = append(list,
							map[string]any{
								"path": []string{
									"Jewellery", "Ring of life"},
								"key":  "ardougne",
								"name": "Ardougne marketplace",
								"tile": [3]int{2662, 3305, 0},
							},
							map[string]any{
								"path": []string{"Items", "Sphere"},
								"key":  "goblin-village",
								"name": "Goblin Village",
								"location": game.Location{
									X: 2955, Y: 3507},
							})
					case *teleportdest.Request:
						req.List = append(req.List,
							teleportdest.Destination{
								Path: []string{
									"Items", "Calcified moth"},
								Key:  "cam-torum",
								Name: "Cam Torum",
								Tile: game.Location{
									X: 1439, Y: 9550, Z: 1},
							})
					}
				})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{Plugin, contributors},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	if api == nil {
		t.Fatal("contributors api not captured")
	}
	p := game.NewPlayer("phase218tele",
		game.Location{X: 3222, Y: 3218})
	dests := collectTeleDests218(api, p)
	if len(dests) != 3 {
		t.Fatalf("catalogue = %v, want 3 merged", dests)
	}
	tele := func(parts ...string) {
		teleCommand(api, &game.CommandEvent{
			Player: p, Parts: parts})
	}
	tele("tele", "cam", "torum")
	if p.Location() != (game.Location{X: 1439, Y: 9550, Z: 1}) {
		t.Fatalf("typed match location = %v", p.Location())
	}
	tele("tele", "ardougne")
	if p.Location() != (game.Location{X: 2662, Y: 3305}) {
		t.Fatalf("map match location = %v", p.Location())
	}
	tele("tele", "nowhere-real")
	if p.Location() != (game.Location{X: 2662, Y: 3305}) {
		t.Fatalf("miss moved player to %v", p.Location())
	}
	tele("tele", "3200", "3200", "2")
	if p.Location() != (game.Location{X: 3200, Y: 3200, Z: 2}) {
		t.Fatalf("coordinate tele = %v", p.Location())
	}
}
