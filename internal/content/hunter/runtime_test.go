package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Runtime tests: the tick fan-out runs clean over the stubs,
// cleanup drops the player, npcRoute raises the range only
// for Catch clicks on the fishing spot / falconry prey, and
// releaseLine answers only the caught-creature items.

func TestHunterTickRunsStubs(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Tick")
	s.players[p] = true
	s.tick = 49
	s.hunterTick()
	if s.tick != 50 {
		t.Errorf("tick: got %d, want 50", s.tick)
	}
	if !s.players[p] {
		t.Errorf("tick dropped the tracked player")
	}
}

func TestCleanupDropsPlayer(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Clean")
	setHunterLevel(p, 50)
	if !s.begin(p, 5, -1, func() {}, nil) {
		t.Fatalf("begin: got false, want true")
	}
	s.cleanup(p)
	if _, ok := s.actions[p]; ok {
		t.Errorf("cleanup left the action behind")
	}
	if s.players[p] {
		t.Errorf("cleanup left the player tracked")
	}
}

func TestNpcRouteRange(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Route")
	setHunterLevel(p, 50)
	spot := game.NewNPC(tables.AerialFishingSpot, game.Location{X: 3200, Y: 3200, Z: 0})
	// The "Catch" click is whichever menu index carries it.
	catchClick := 0
	if def := tables.defs.GetNpc(tables.AerialFishingSpot); def != nil {
		for i, action := range def.Actions {
			if action == "Catch" {
				catchClick = i + 1
			}
		}
	}
	if catchClick == 0 {
		t.Fatalf("fishing spot %d has no Catch action", tables.AerialFishingSpot)
	}
	event := &plugins.NpcRouteEvent{
		Player: p, NPC: spot, NpcID: tables.AerialFishingSpot,
		ClickType: catchClick, Range: 1,
	}
	s.npcRoute(event)
	if event.Range != 9 {
		t.Errorf("fishing spot route range: got %d, want 9", event.Range)
	}
	// A falconry prey NPC gets range 8.
	var preyID int
	for id := range tables.FalconryByNPC {
		preyID = id
		break
	}
	preyCatch := 0
	if def := tables.defs.GetNpc(preyID); def != nil {
		for i, action := range def.Actions {
			if action == "Catch" {
				preyCatch = i + 1
			}
		}
	}
	if preyCatch == 0 {
		t.Fatalf("falconry prey %d has no Catch action", preyID)
	}
	prey := game.NewNPC(preyID, game.Location{X: 3200, Y: 3200, Z: 0})
	event = &plugins.NpcRouteEvent{
		Player: p, NPC: prey, NpcID: preyID, ClickType: preyCatch, Range: 1,
	}
	s.npcRoute(event)
	if event.Range != 8 {
		t.Errorf("falconry prey route range: got %d, want 8", event.Range)
	}
	// A non-Catch click leaves the range alone. The fishing
	// spot's only action is Catch, so use Ceto's Pay option.
	cetoID := s.resolveNPCIDD("CETO")
	otherClick := 0
	if def := tables.defs.GetNpc(cetoID); def != nil {
		for i, action := range def.Actions {
			if action == "Pay" {
				otherClick = i + 1
			}
		}
	}
	if otherClick == 0 {
		t.Fatalf("Ceto %d has no Pay action", cetoID)
	}
	ceto := game.NewNPC(cetoID, game.Location{X: 3200, Y: 3200, Z: 0})
	event = &plugins.NpcRouteEvent{
		Player: p, NPC: ceto, NpcID: cetoID,
		ClickType: otherClick, Range: 1,
	}
	s.npcRoute(event)
	if event.Range != 1 {
		t.Errorf("non-Catch click route range: got %d, want 1", event.Range)
	}
}

func TestReleaseLine(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	// The ferret loot item has the ferret line.
	var ferretItem int
	for _, row := range tables.Creatures {
		if row.Key == "FERRET" {
			ferretItem = row.Loot[0].Item
		}
	}
	if line, ok := s.releaseLine(ferretItem); !ok || line != "You release the ferret and it runs away." {
		t.Errorf("ferret release line: got %q/%v", line, ok)
	}
	// The adult tecu salamander item takes the salamander line.
	tecu := -1
	for id, line := range tables.ReleaseLines {
		if line == "You release the salamander and it darts away." {
			tecu = id
			break
		}
	}
	if tecu < 0 {
		t.Fatalf("no salamander release line in tables")
	}
	if line, ok := s.releaseLine(tecu); !ok || line != "You release the salamander and it darts away." {
		t.Errorf("salamander release line: got %q/%v", line, ok)
	}
	// An unrelated item has no line.
	if _, ok := s.releaseLine(123456); ok {
		t.Errorf("unrelated item has a release line")
	}
	// Release takes the item out of the inventory.
	p := newTestPlayer("Rel")
	p.Inventory().Adds(ferretItem, 1)
	if !s.release(p, ferretItem) {
		t.Errorf("release: got false, want true")
	}
	if p.Inventory().Contains(ferretItem) {
		t.Errorf("release left the item behind")
	}
	if s.release(p, ferretItem) {
		t.Errorf("second release: got true, want false")
	}
}

func TestOnPlayerLoginTracks(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Login")
	s.onPlayerLogin(&plugins.PlayerLoginEvent{Player: p})
	if !s.players[p] {
		t.Errorf("login did not track the player")
	}
}
