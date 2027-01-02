package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 213: byEvent CA completion emits (Tempoross,
// Hunllef, Fortis Colosseum, TzKal-Zuk, TzTok-Jad,
// TzHaar-Ket-Rak), Wilderness single variants, and the
// kill-count restore answerer.

func TestCACompletion213(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{TzhaarFightCavesPlugin,
		InfernoPlugin,
		capture209(&events, &payloads, "combat-achievements:kill")},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase213", game.Location{X: 3222, Y: 3218})
	p.EmitCustomEvent = hub.EmitCustomEvent

	// Fight Cave Jad wins count and sync.
	fightCaveFinish195(p, fightCaveFinalWave195, true)
	fightCaveFinish195(p, fightCaveFinalWave195, true)
	// A failed run does not emit.
	fightCaveFinish195(p, 10, false)
	// Inferno completion emits TzKal-Zuk; failure does not.
	infernoFinish196(p, infernoFinalWave196, true)
	infernoFinish196(p, 10, false)
	if len(payloads) != 3 {
		t.Fatalf("kill payloads = %v", payloads)
	}
	if payloads[0]["monster"] != "TzTok-Jad" ||
		payloads[0]["count"] != 1 || payloads[1]["count"] != 2 {
		t.Fatalf("jad payloads = %v", payloads[:2])
	}
	if payloads[2]["monster"] != "TzKal-Zuk" ||
		payloads[2]["count"] != 1 {
		t.Fatalf("zuk payload = %v", payloads[2])
	}
	if attrInt194(p, "tzhaar:fight-cave-completions") != 2 ||
		attrInt194(p, "inferno:completions") != 1 {
		t.Fatal("completion counters wrong")
	}

	// Direct completion emits carry the synced tally;
	// count 0 omits the sync key.
	api := instance.apis["TzhaarFightCaves"]
	caCompletion213(api, p, "Tempoross", 7)
	caCompletion213(api, p, gauntletMonster213(false), 3)
	caCompletion213(api, p, gauntletMonster213(true), 0)
	caCompletion213(api, p, "Fortis Colosseum", 2)
	caCompletion213(api, p, "TzHaar-Ket-Rak", 4)
	caCompletion213(api, nil, "Tempoross", 1)
	if len(payloads) != 8 {
		t.Fatalf("kill payloads = %v", payloads)
	}
	want := []struct {
		monster string
		count   int
	}{
		{"Tempoross", 7}, {"Crystalline Hunllef", 3},
		{"Corrupted Hunllef", 0}, {"Fortis Colosseum", 2},
		{"TzHaar-Ket-Rak", 4},
	}
	for i, w := range want {
		got := payloads[3+i]
		if got["monster"] != w.monster {
			t.Fatalf("payload %d = %v", 3+i, got)
		}
		if w.count == 0 {
			if _, synced := got["count"]; synced {
				t.Fatalf("payload %d synced a count: %v", 3+i, got)
			}
		} else if got["count"] != w.count {
			t.Fatalf("payload %d = %v", 3+i, got)
		}
	}

	// Wilderness single variants map to the group monster.
	wildernessCA212(api, p, "spindel")
	wildernessCA212(api, p, "calvar'ion")
	if len(payloads) != 10 ||
		payloads[8]["monster"] != "Venenatis" ||
		payloads[9]["monster"] != "Vet'ion" {
		t.Fatalf("wilderness payloads = %v", payloads[8:])
	}
}

func TestCAKillCountAnswerer213(t *testing.T) {
	var events []string
	var payloads []map[string]any
	hub := plugins.NewHub([]plugins.Plugin{TzhaarFightCavesPlugin,
		capture209(&events, &payloads)},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase213b", game.Location{X: 3222, Y: 3218})
	p.SetAttribute("zulrah:kills", 11)
	p.SetAttribute("tempoross:subdued", 5)
	p.SetAttribute("gauntlet:corrupted-completions", 2)
	p.SetAttribute("colosseum:sol-kills", 1)
	p.SetAttribute("wilderness-bosses:kills", 9)
	counts := map[string]any{"Zulrah": 20}
	hub.EmitCustomEvent("combat-achievements:kill-count",
		map[string]any{"player": p, "counts": counts,
			"exact": map[string]any{}})
	// Existing higher count is not lowered.
	if counts["Zulrah"] != 20 {
		t.Fatalf("zulrah count = %v", counts)
	}
	if counts["Tempoross"] != 5 ||
		counts["Corrupted Hunllef"] != 2 ||
		counts["Fortis Colosseum"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	// Zero tallies and the shared Wilderness counter stay out.
	if _, ok := counts["Crystalline Hunllef"]; ok {
		t.Fatalf("zero tally answered: %v", counts)
	}
	if _, ok := counts["Callisto"]; ok {
		t.Fatalf("shared wilderness tally answered: %v", counts)
	}
	// Malformed payloads are silent no-ops.
	answerCAKillCount213(nil)
	answerCAKillCount213(map[string]any{"player": p})
}
