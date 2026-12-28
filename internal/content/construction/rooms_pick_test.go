package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Regression (live-found in Phase 60 verification):
// selectRoomFromInterface was defined but never called —
// nothing in handleHouseInterface's dispatch chain invoked
// it — so a pick on the room-creation list (212, child 4)
// fell through to the generic menu handler and did nothing.
// Rooms could never be built through the viewer: the grid
// cell opened the list, but the pick was silently dropped.
// The fix wires it into handleHouseInterface after the
// viewer handler.
func TestRoomListPickReachesSelectRoom(t *testing.T) {
	tables, _ := sharedRealTables(t)
	old := plugin
	plugin = newShared()
	SetTables(tables)
	t.Cleanup(func() { plugin = old })

	house := &House{Save: defaultHouse()}
	inst := plugin.allocateHouse(house)
	t.Cleanup(func() { inst.destroy() })
	p := game.NewPlayer("tester", game.Location{X: 2956, Y: 3226, Z: 0})
	house.Owner = p
	if !plugin.enterInstance(p, house, true) {
		t.Fatal("enterInstance in building mode failed")
	}
	t.Cleanup(func() { setActiveHouse(p, nil) })

	// The room list is open (interface 212) with a pending
	// viewer pick for a kitchen at (4,6) floor 1. The player
	// can afford it (level 5, 20,000 coins, set as one stack
	// — Adds would spread unstacked coins over the 28 slots).
	p.SetInterfaceId(plugin.extraIDs().roomCreationIface)
	p.Skills().SetLevel(game.SkillConstruction, 5)
	p.Inventory().SetItem(0, game.NewItem(plugin.tables.CoinsID, 20000))
	plugin.pendingRooms[p] = &pendingRoomMenu{
		house:  house,
		target: RoomPosition{Floor: 1, X: 4, Y: 6},
		viewer: true,
	}

	plugin.handleHouseInterface(&plugins.InterfaceActionClickEvent{
		Player:  p,
		GroupID: plugin.extraIDs().roomCreationIface,
		ChildID: 4,
		Action:  3, // KITCHEN room id
	})

	if _, ok := plugin.pendingRooms[p]; ok {
		t.Error("room-list pick: pendingRooms entry not consumed, want the pick handled")
	}
	viewer := plugin.viewers[p]
	if viewer == nil || viewer.newRoom == nil {
		t.Fatal("room-list pick: viewer not re-opened in rotate mode, want previewRoom to run")
	}
	if viewer.newRoom.Key != "KITCHEN" {
		t.Errorf("room-list pick: preview room key = %q, want KITCHEN", viewer.newRoom.Key)
	}
	if viewer.destination == nil || *viewer.destination != (RoomPosition{Floor: 1, X: 4, Y: 6}) {
		t.Errorf("room-list pick: preview destination = %+v, want (1,4,6)", viewer.destination)
	}
}
