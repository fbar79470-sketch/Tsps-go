package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- nexus ----

func TestNexusDestinations(t *testing.T) {
	s, _ := c1TestShared(t)
	dests := s.nexusDestinationsFor()
	if len(dests) == 0 {
		t.Fatal("nexus destinations should build from enum 1377")
	}
	for _, dest := range dests {
		if dest.name == "" || dest.spellName == "" {
			t.Errorf("nexus destination %d has no name", dest.id)
		}
		// Troll Stronghold and Weiss have no teleport spell
		// in the cache struct (no Magic level param); only
		// spell-backed destinations need a level.
		if _, ok := game.LookupTeleportSpell(dest.spellName); ok && dest.level <= 0 {
			t.Errorf("nexus destination %q has no Magic level", dest.name)
		}
	}
}

func TestNexusTiers(t *testing.T) {
	for key, want := range map[string]int{
		"MARBLE_PORTAL_NEXUS": 4, "GILDED_PORTAL_NEXUS": 8, "CRYSTALLINE_PORTAL_NEXUS": 41,
	} {
		tier, ok := nexusTiers[key]
		if !ok {
			t.Errorf("nexusTiers missing %s", key)
			continue
		}
		if tier.slots != want {
			t.Errorf("nexusTiers[%s].slots = %d; want %d", key, tier.slots, want)
		}
	}
}

func TestNexusTeleport(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("NexusTele")
	tm := c1InstallTeleport(t)
	c1House(t, s, p, "PORTAL_CHAMBER", map[string]string{"nexus": "MARBLE_PORTAL_NEXUS"})
	dests := s.nexusDestinationsFor()
	if len(dests) == 0 {
		t.Skip("no nexus destinations")
	}
	// Slot the first destination and left-click it.
	saveNexusState(p, nexusState{slots: []int{dests[0].id}, left: 1})
	nexusID := c1ObjectID(s, "MARBLE_PORTAL_NEXUS")
	if nexusID == 0 {
		t.Skip("MARBLE_PORTAL_NEXUS has no loc id")
	}
	if !s.nexusLeftClick(c1ObjEvent(p, nexusID, "Teleport")) {
		t.Fatal("nexusLeftClick should claim the nexus")
	}
	// The left-click waits 2 ticks (on the shared's task
	// manager) before teleporting (on the installed teleport
	// manager).
	for i := 1; i <= 6; i++ {
		s.tasks.Process(int64(i))
		tm.Process(int64(i))
	}
	if !emits.saw("construction:portal") {
		t.Errorf("emits = %v; want construction:portal", emits.names)
	}
}

// nexusTestDef is a minimal plugins.ObjectDefinition for the
// dispatch test below: the dispatch reads only Name (hook
// selection) and Interactions (the click-type slot).
type nexusTestDef struct {
	name    string
	actions []string
}

func (d nexusTestDef) ID() int                   { return 33408 }
func (d nexusTestDef) Name() string              { return d.name }
func (d nexusTestDef) SizeX() int                { return 2 }
func (d nexusTestDef) SizeY() int                { return 2 }
func (d nexusTestDef) BlockingMask() int         { return 0 }
func (d nexusTestDef) Interactions() []string    { return d.actions }
func (d nexusTestDef) IsClippedDecoration() bool { return false }

// TestNexusConfigureOptionName covers Bug 8 (Phase 60):
// the rev-242 cache action is "Configuration", but the
// nexus registered its configure handler under
// "Configure", so a third-option click on a nexus never
// reached nexusConfigure — no message, no interface.
// The click goes through the hub's named-hook dispatch
// (interactionAt resolves ClickType 3 to the cache
// action), with the actions copied from the real cache
// def, so the test fails if the registration drifts
// from the cache again.
func TestNexusConfigureOptionName(t *testing.T) {
	s, _ := c1TestShared(t)
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "NexusConfigureProbe",
		Register: func(api *plugins.Api) {
			s.registerNexus(api)
		},
	}}, plugins.HubOptions{})
	hub.Load()
	p, sess := c1TestPlayer("NexusCfg")
	house := c1House(t, s, p, "PORTAL_CHAMBER", map[string]string{"nexus": "MARBLE_PORTAL_NEXUS"})
	house.BuildingMode = true
	nexusID := c1ObjectID(s, "MARBLE_PORTAL_NEXUS")
	if nexusID == 0 {
		t.Skip("MARBLE_PORTAL_NEXUS has no loc id")
	}
	_, defs := c1LoadTables(t)
	locDef := defs.GetObject(nexusID)
	if locDef == nil {
		t.Fatalf("no loc def for nexus %d", nexusID)
	}
	if len(locDef.Actions) < 3 || locDef.Actions[2] != "Configuration" {
		t.Fatalf("nexus %d cache actions = %q, want [2] == \"Configuration\"", nexusID, locDef.Actions)
	}
	ev := &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     game.NewGameObject(nexusID, game.Location{X: 3200, Y: 3200, Z: 0}, 10, 0, nil),
		Definition: nexusTestDef{name: locDef.Name, actions: locDef.Actions},
		ObjectID:   nexusID,
		ClickType:  3,
	}
	if !hub.EmitObjectInteraction(ev) || !ev.Handled {
		t.Fatal("third-option click on the nexus was not handled (Configuration never reached nexusConfigure)")
	}
	if _, ok := nexusSessions.Load(p); !ok {
		t.Error("no nexus config session after the Configuration click")
	} else {
		nexusSessions.Delete(p)
	}
	if len(sess.interfaces) == 0 {
		t.Error("no interface opened by the Configuration click")
	}
}

// TestNexusDestinationRunes covers Bug 9 (Phase 60):
// the destination struct stores rune ids at params
// 664-667 and amounts at 668-671, paired by index; the
// old consecutive-pair reading charged phantom runes
// (e.g. 1000 of item 1000 for Varrock) and Confirm
// always refused with "You don't have enough runes to
// direct that destination."
func TestNexusDestinationRunes(t *testing.T) {
	s, _ := c1TestShared(t)
	dests := s.nexusDestinationsFor()
	if len(dests) == 0 {
		t.Fatal("nexus destinations should build from enum 1377")
	}
	varrock := dests[0]
	if varrock.name != "Varrock" {
		t.Fatalf("dests[0] = %q, want Varrock", varrock.name)
	}
	want := []game.Item{game.NewItem(563, 1000), game.NewItem(554, 1000), game.NewItem(556, 3000)}
	if len(varrock.runes) != len(want) {
		t.Fatalf("Varrock runes = %v, want %v", varrock.runes, want)
	}
	for i, w := range want {
		if varrock.runes[i].ID() != w.ID() || varrock.runes[i].Amount() != w.Amount() {
			t.Errorf("Varrock runes[%d] = id %d x%d, want id %d x%d", i, varrock.runes[i].ID(), varrock.runes[i].Amount(), w.ID(), w.Amount())
		}
	}
}
