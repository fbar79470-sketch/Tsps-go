package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 215: Moons can-enter/killed seam, Giants' Foundry
// mould-access/tool-check seam and tool order.

func TestMoonsSeam215(t *testing.T) {
	if moonSlug215("Blood Moon") != "blood" ||
		moonSlug215("Blue Moon") != "blue" ||
		moonSlug215("Eclipse Moon") != "eclipse" ||
		moonSlug215("Zulrah") != "" {
		t.Fatal("moon slug table wrong")
	}
	p := game.NewPlayer("phase215moons",
		game.Location{X: 3222, Y: 3218})
	payload := moonsKilled215(p, "Blood Moon")
	if payload["player"] != p || payload["moon"] != "blood" {
		t.Fatalf("killed payload = %v", payload)
	}
	// Unanswered can-enter stays allowed; an explicit
	// false (Perilous Moons before the ritual) refuses.
	hub := plugins.NewHub([]plugins.Plugin{MoonsOfPerilPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("MoonsOfPeril")
	if api == nil || !moonsCanEnter215(api, p) {
		t.Fatal("unanswered can-enter refused")
	}
	// An explicit false (Perilous Moons before the
	// ritual, Sleeping Giants before the mould briefing)
	// refuses both asks.
	gate := plugins.Plugin{
		Name: "Phase215Gate",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("moons-of-peril:can-enter",
				func(payload any) {
					if req, ok := payload.(map[string]any); ok {
						req["canEnter"] = false
					}
				})
			api.OnCustomEvent("giants-foundry:mould-access",
				func(payload any) {
					if req, ok := payload.(map[string]any); ok {
						req["access"] = false
						req["allowed"] = false
					}
				})
		},
	}
	hub2 := plugins.NewHub(
		[]plugins.Plugin{MoonsOfPerilPlugin, gate},
		plugins.HubOptions{MembersWorld: true})
	hub2.Load()
	if moonsCanEnter215(instance.api("MoonsOfPeril"), p) {
		t.Fatal("can-enter refusal ignored")
	}
	hub3 := plugins.NewHub(
		[]plugins.Plugin{GiantsFoundryPlugin, gate},
		plugins.HubOptions{MembersWorld: true})
	hub3.Load()
	if foundryMouldAccess215(instance.api("GiantsFoundry"), p) {
		t.Fatal("mould-access refusal ignored")
	}
}

func TestFoundryToolOrder215(t *testing.T) {
	if foundryToolIndex215("Trip hammer") != 0 ||
		foundryToolIndex215("Grindstone") != 1 ||
		foundryToolIndex215("Polishing wheel") != 2 ||
		foundryToolIndex215("Anvil") != -1 {
		t.Fatal("foundry tool order wrong")
	}
	if !foundryTempOK215(40) || !foundryTempOK215(60) ||
		foundryTempOK215(39) || foundryTempOK215(61) {
		t.Fatal("foundry temperature band wrong")
	}
	p := game.NewPlayer("phase215foundry",
		game.Location{X: 3222, Y: 3218})
	// Grindstone while the hammer is required.
	check := foundryToolCheck215(p, 1, 0, 50)
	if check["rightTool"] != false ||
		check["rightTemperature"] != true ||
		check["requiredTool"] != 0 || check["tool"] != 1 ||
		check["stop"] != false {
		t.Fatalf("tool-check payload = %v", check)
	}
	check = foundryToolCheck215(p, 0, 0, 30)
	if check["rightTool"] != true ||
		check["rightTemperature"] != false ||
		check["temperature"] != 30 || check["minimum"] != 40 {
		t.Fatalf("cold tool-check payload = %v", check)
	}
	// Unanswered mould-access stays allowed.
	hub := plugins.NewHub([]plugins.Plugin{GiantsFoundryPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	if api := instance.api("GiantsFoundry"); api == nil ||
		!foundryMouldAccess215(api, p) {
		t.Fatal("unanswered mould-access refused")
	}
	// Commission seats tool stage 0; discard resets it.
	hub.EmitCustomEvent("giants-foundry:start-commission",
		map[string]any{"player": p})
	if attrInt194(p, "giants-foundry:preform-tier") == 0 ||
		attrInt194(p, "giants-foundry:tool-stage") != 0 {
		t.Fatal("commission did not seat preform at stage 0")
	}
	p.SetAttribute("giants-foundry:tool-stage", 2)
	hub.EmitCustomEvent("giants-foundry:discard-preform",
		map[string]any{"player": p})
	if attrInt194(p, "giants-foundry:preform-tier") != 0 ||
		attrInt194(p, "giants-foundry:tool-stage") != 0 {
		t.Fatal("discard did not reset preform/tool stage")
	}
}
