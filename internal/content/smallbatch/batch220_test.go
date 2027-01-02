package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 220: Wilderness per-boss tallies, Ket-Rak Jad
// guard, Moons camps-open camp rest.

func TestWildyTallies220(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{WildernessBossesPlugin,
		capture209(&events, &payloads, "combat-achievements:kill")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.apis["WildernessBosses"]
	p := game.NewPlayer("phase220wildy",
		game.Location{X: 3222, Y: 3218})
	if !wildyKill220(api, p, "Callisto") ||
		!wildyKill220(api, p, "Artio") ||
		!wildyKill220(api, p, "Scorpia") {
		t.Fatal("wildy kill refused")
	}
	if wildyKill220(api, p, "Goblin") {
		t.Fatal("non-boss counted")
	}
	if attrInt194(p, "wilderness-bosses:kills") != 3 ||
		attrInt194(p, wildyAttr220("Callisto")) != 1 ||
		attrInt194(p, wildyAttr220("Artio")) != 1 ||
		attrInt194(p, wildyAttr220("Scorpia")) != 1 {
		t.Fatal("tallies wrong")
	}
	// CA: Callisto group syncs 1 then 2; Scorpia silent.
	if len(payloads) != 2 ||
		payloads[0]["monster"] != "Callisto" ||
		payloads[0]["count"] != 1 ||
		payloads[1]["count"] != 2 {
		t.Fatalf("ca payloads = %v", payloads)
	}
	// Restore answerer fills group totals, never lowers.
	counts := map[string]any{"Callisto": 5}
	answerWildyKillCount220(map[string]any{
		"player": p, "counts": counts})
	if counts["Callisto"] != 5 {
		t.Fatalf("restore lowered count: %v", counts)
	}
	counts = map[string]any{}
	answerWildyKillCount220(map[string]any{
		"player": p, "counts": counts})
	if counts["Callisto"] != 2 {
		t.Fatalf("restore counts = %v", counts)
	}
	if _, ok := counts["Venenatis"]; ok {
		t.Fatalf("zero group restored: %v", counts)
	}
}

func TestKetRakJad220(t *testing.T) {
	for name, want := range map[string]bool{
		"JalTok-Jad": true, "TzTok-Jad": true,
		"Ket-Zek": false, "": false, "Goblin": false,
	} {
		if got := ketRakJad220(name); got != want {
			t.Errorf("ketRakJad220(%q) = %v, want %v",
				name, got, want)
		}
	}
}

func TestMoonsCamp220(t *testing.T) {
	closed := plugins.Plugin{
		Name: "Capture220Camps",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("moons-of-peril:camps-open",
				func(payload any) {
					if req, ok := payload.(map[string]any); ok {
						req["open"] = false
					}
				})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{MoonsOfPerilPlugin, closed},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.apis["MoonsOfPeril"]
	p := game.NewPlayer("phase220camp",
		game.Location{X: 1400, Y: 9600})
	p.SetRunEnergy(10)
	if moonsCamp220(api, p) {
		t.Fatal("camp rested while camps shut")
	}
	if p.GetRunEnergy() != 10 {
		t.Fatalf("run energy = %v, want 10", p.GetRunEnergy())
	}
	// Outside Neypotzli refuses before asking.
	p.SetLocation(game.Location{X: 3222, Y: 3218})
	if moonsCamp220(api, p) {
		t.Fatal("camp rested outside Neypotzli")
	}
	// Unanswered camps-open stays allowed.
	hub2 := plugins.NewHub([]plugins.Plugin{MoonsOfPerilPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub2.Load()
	p.SetLocation(game.Location{X: 1400, Y: 9600})
	if !moonsCamp220(instance.apis["MoonsOfPeril"], p) {
		t.Fatal("unanswered camps-open refused")
	}
	if p.GetRunEnergy() != 100 {
		t.Fatalf("run energy = %v, want 100", p.GetRunEnergy())
	}
}
