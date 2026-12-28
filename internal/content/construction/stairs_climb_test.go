package construction

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// stairTestDef is the minimal ObjectDefinition stub for the
// staircase (mirrors nexusTestDef in nexus_test.go).
type stairTestDef struct {
	id   int
	name string
	acts []string
}

func (d stairTestDef) ID() int                   { return d.id }
func (d stairTestDef) Name() string              { return d.name }
func (d stairTestDef) SizeX() int                { return 2 }
func (d stairTestDef) SizeY() int                { return 2 }
func (d stairTestDef) BlockingMask() int         { return 30 }
func (d stairTestDef) Interactions() []string    { return d.acts }
func (d stairTestDef) IsClippedDecoration() bool { return false }

// Bug 11 regression (found live 2026-11-30): clicking
// Climb-down on a house staircase did nothing — no climb, no
// message. The emit returned handled=true, but the
// construction stairs handler never ran: the Ladders
// plugin's named "Staircase" handler runs first, asks
// claimedElsewhere, construction's claimHouseLadder claims
// the click (rightly — it owns the staircase), and the
// ladders handler returns true, claiming the event for
// itself; runHandledGate then stops and the construction
// handler that would actually climb never runs. A claimed
// climb must DEFER to the claimer, not swallow the event.
func TestHouseStaircaseClimbDown(t *testing.T) {
	// sharedRealTables (not the servant helper) installs the
	// template-region source refreshFurniture needs to place
	// the seeded staircase.
	tables, _ := sharedRealTables(t)
	oldTables := plugin.tables
	plugin.tables = tables
	t.Cleanup(func() { plugin.tables = oldTables })
	hub := plugins.NewHub([]plugins.Plugin{ladders.Plugin, Plugin}, plugins.HubOptions{MembersWorld: true})
	hub.Load()
	if len(hub.Loaded()) != 2 {
		t.Fatalf("loaded = %v, want [Ladders Construction]", hub.Loaded())
	}

	save := defaultHouse()
	save["owned"] = true
	save["doorMode"] = 1
	rooms := save["rooms"].([]any)
	cols := rooms[1].([]any)
	rows := cols[5].([]any)
	rows[5] = map[string]any{"roomKey": "SKILL_HALL_DOWN", "rotation": 0, "furniture": map[string]any{"SKILL_HALL_STAIRS_DOWN": "OAK_STAIRCASE_DOWN"}}

	p := game.NewPlayer("tester", game.Location{X: 2956, Y: 3226, Z: 0})
	house := &House{Save: save, Owner: p}
	inst := plugin.allocateHouse(house)
	t.Cleanup(func() { inst.destroy() })
	if !plugin.enterInstance(p, house, true) {
		t.Fatal("enterInstance failed")
	}
	t.Cleanup(func() { setActiveHouse(p, nil) })

	var stairLoc game.Location
	stairFound := false
	for _, o := range inst.furnitureObjects {
		if o.ID() == 13498 {
			stairLoc, stairFound = o.Location(), true
		}
	}
	if !stairFound {
		t.Fatal("no oak staircase furniture object in instance")
	}
	before := p.Location()
	if before.Z != 1 {
		t.Fatalf("player starts at %v, want plane 1", before)
	}
	def := stairTestDef{id: 13498, name: "Staircase", acts: []string{"Climb-down", "", "", "Remove-room", "Remove"}}
	ev := &plugins.ObjectInteractionEvent{
		Player:    p,
		Object:    game.NewGameObject(13498, stairLoc, 10, 0, nil),
		ObjectID:  13498,
		ClickType: 1,
		// The hub lowercases the option (live: "climb-down").
		Option:     "climb-down",
		HasOption:  true,
		Definition: def,
		Location:   stairLoc,
	}
	if !hub.EmitObjectInteraction(ev) {
		t.Fatal("emit unhandled: no handler claimed the staircase climb")
	}
	if got := p.Location(); got.Z != 0 {
		t.Errorf("after Climb-down: player at %v, want plane 0 (same x/y)", got)
	}
}
