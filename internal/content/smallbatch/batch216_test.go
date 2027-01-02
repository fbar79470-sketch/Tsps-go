package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 216: barehand-unlocked answerer, random-event NPC
// completion/dismiss, foundry process cooling and heating.

type barehandReq216 struct {
	Player  *game.Player
	Allowed bool
}

func TestBarehand216(t *testing.T) {
	p := game.NewPlayer("phase216bare",
		game.Location{X: 3222, Y: 3218})
	req := &barehandReq216{Player: p}
	barehandAnswer216(req)
	if req.Allowed {
		t.Fatal("untaught barehand allowed")
	}
	p.SetAttribute("barbarian-training:fishing", true)
	barehandAnswer216(req)
	if !req.Allowed {
		t.Fatal("taught barehand refused")
	}
	m := map[string]any{"player": p}
	barehandAnswer216(m)
	if m["allowed"] != true {
		t.Fatalf("map answer = %v", m)
	}
	// Through the hub: BarbarianTraining answers Fishing's
	// query name.
	hub := plugins.NewHub(
		[]plugins.Plugin{BarbarianTrainingPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("BarbarianTraining")
	req2 := &barehandReq216{Player: p}
	api.EmitCustomEvent("fishing:barehand-unlocked", req2)
	if !req2.Allowed {
		t.Fatal("hub barehand answer refused")
	}
}

func TestRandom216(t *testing.T) {
	if randomEventKind216("Genie") != "genie" ||
		randomEventKind216("Sergeant Damien") != "drill-demon" ||
		randomEventKind216("Strange plant") != "" ||
		randomEventKind216("Dr Jekyll") != "" ||
		randomEventKind216("Goblin") != "" ||
		randomEventKind216("") != "" {
		t.Fatal("random kind table wrong")
	}
	p := game.NewPlayer("phase216rand",
		game.Location{X: 3222, Y: 3218})
	// Not active: no completion, no reward count.
	if completeRandom216(p, "genie") ||
		attrInt194(p, "random-events:completed") != 0 {
		t.Fatal("inactive event completed")
	}
	// Active but a different kind: still nothing.
	p.SetAttribute("random-events:active", true)
	p.SetAttribute("random-events:active-kind", "mime")
	if completeRandom216(p, "genie") ||
		dismissRandom216(p, "genie") {
		t.Fatal("wrong-kind event completed/dismissed")
	}
	// Dismiss clears without reward.
	if !dismissRandom216(p, "mime") ||
		attrBool194(p, "random-events:active") ||
		attrInt194(p, "random-events:completed") != 0 {
		t.Fatal("dismiss wrong")
	}
	// Completion through the hub clears active (the
	// RandomEvents completed listener) and counts once.
	hub := plugins.NewHub(
		[]plugins.Plugin{RandomEventsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p.SetAttribute("random-events:active", true)
	p.SetAttribute("random-events:active-kind", "genie")
	if !completeRandom216(p, "genie") {
		t.Fatal("active genie did not complete")
	}
	if attrBool194(p, "random-events:active") ||
		attrInt194(p, "random-events:completed") != 1 {
		t.Fatal("completion did not clear/count")
	}
}

func TestFoundry216(t *testing.T) {
	p := game.NewPlayer("phase216foundry",
		game.Location{X: 3368, Y: 11483})
	// No preform: process and heat do nothing.
	p.SetAttribute(foundryTempAttr216, 50)
	if foundryProcess216(p) != 50 || foundryHeat216(p, 30) {
		t.Fatal("no-preform foundry moved")
	}
	p.SetAttribute("giants-foundry:preform-tier", 3)
	// Nine ticks hold, the tenth cools one point.
	for i := 0; i < 9; i++ {
		foundryProcess216(p)
	}
	if attrInt194(p, foundryTempAttr216) != 50 {
		t.Fatal("cooled before ten ticks")
	}
	if foundryProcess216(p) != 49 {
		t.Fatal("tenth tick did not cool")
	}
	// Leave resets the counter, keeps the preform.
	for i := 0; i < 9; i++ {
		foundryProcess216(p)
	}
	foundryLeave216(p)
	for i := 0; i < 9; i++ {
		foundryProcess216(p)
	}
	if attrInt194(p, foundryTempAttr216) != 49 ||
		attrInt194(p, "giants-foundry:preform-tier") != 3 {
		t.Fatal("leave did not reset counter / keep preform")
	}
	// Lava/waterfall deltas clamp to 0-100.
	if !foundryHeat216(p, 30) ||
		attrInt194(p, foundryTempAttr216) != 79 ||
		foundryTempOK215(79) {
		t.Fatal("lava heat wrong")
	}
	foundryHeat216(p, 30)
	if attrInt194(p, foundryTempAttr216) != 100 {
		t.Fatal("heat not clamped at 100")
	}
	foundryHeat216(p, -30)
	foundryHeat216(p, -30)
	foundryHeat216(p, -30)
	foundryHeat216(p, -30)
	if attrInt194(p, foundryTempAttr216) != 0 {
		t.Fatal("cool not clamped at 0")
	}
	// Process/leave through the hub (typed payload shape
	// Sleeping Giants emits).
	hub := plugins.NewHub(
		[]plugins.Plugin{GiantsFoundryPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	api := instance.api("GiantsFoundry")
	p.SetAttribute(foundryTempAttr216, 50)
	p.SetAttribute(foundryTicksAttr216, 9)
	type playerEvent struct{ Player *game.Player }
	api.EmitCustomEvent("giants-foundry:process",
		&playerEvent{Player: p})
	if attrInt194(p, foundryTempAttr216) != 49 {
		t.Fatal("hub process did not cool")
	}
	p.SetAttribute(foundryTicksAttr216, 9)
	api.EmitCustomEvent("giants-foundry:leave",
		&playerEvent{Player: p})
	if attrInt194(p, foundryTicksAttr216) != 0 {
		t.Fatal("hub leave did not reset")
	}
}
