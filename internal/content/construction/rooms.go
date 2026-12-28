package construction

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Room choose/build/remove/move + the house viewer: the Go
// port of the room flow in House.Construction.js
// (:663-900 room list/menu/preview/build/remove, :1106-1280
// viewer) and Instance.Construction.js (the room rules live
// in instance.go).

// viewerRoomScript populates one viewer room row
// (House.Construction.js VIEWER_ROOM_SCRIPT = 1376).
const viewerRoomScript = 1376

// viewerGridScript populates the viewer grid
// (House.Construction.js VIEWER_GRID_SCRIPT = 1382).
const viewerGridScript = 1382

// cantAffordRoom is the chat line when the player cannot
// afford a room (House.Construction.js CANT_AFFORD_ROOM).
const cantAffordRoom = "You can't afford to build that room."

// pendingRoomMenu is a room list opened from a door or the
// viewer (House.Construction.js pendingRoomMenus).
type pendingRoomMenu struct {
	house  *House
	target RoomPosition
	viewer bool
}

// houseViewer is one open house-viewer session
// (House.Construction.js houseViewers): the built rooms in
// display order, the rotation, the mode ("move"/"rotate"/""),
// the selected room, the move destination, and the room
// being added.
type houseViewer struct {
	house       *House
	rooms       []RoomPosition
	rotation    int
	mode        string
	selected    *RoomPosition
	destination *RoomPosition
	moving      *RoomPosition
	newRoom     *Room
}

// ---------------------------------------------------------------------------
// Rebuild (House.Construction.js :649-680)
// ---------------------------------------------------------------------------

// saveHouse persists the owner's house save
// (House.Construction.js saveHouse).
func (s *shared) saveHouse(house *House) {
	if house == nil || house.Owner == nil {
		return
	}
	house.Owner.SetAttribute(HOUSE_ATTRIBUTE, house.Save)
	s.emitEvent("persistence:save", map[string]any{"player": house.Owner, "reason": "construction"})
}

// rebuildHouse rebuilds the house in place: the save is
// persisted, a player standing outside any room is moved to
// the entry, the instance is rebuilt, and the options sync
// (House.Construction.js rebuildHouse :649-656).
func (s *shared) rebuildHouse(p *game.Player, house *House) {
	if p == nil || house == nil {
		return
	}
	s.saveHouse(house)
	inst := s.houseInstance(house)
	if inst == nil {
		p.SendMessage("Unable to rebuild your house.")
		return
	}
	if pos, ok := inst.getRoomPositionAt(p.Location()); !ok || inst.getRoom(pos) == nil {
		game.MovePlayerTo(p, inst.getEntryLocation())
	}
	inst.rebuild()
	s.syncHouseOptions(p)
}

// rebuildRooms rebuilds the house behind the loading screen:
// the screen and the house style's loading jingle at once,
// the new house a tick later, and the screen closes the tick
// after, when `then` runs (House.Construction.js rebuildRooms
// :663-680).
func (s *shared) rebuildRooms(p *game.Player, house *House, then func()) {
	if p == nil || house == nil {
		return
	}
	if s.loading[p] {
		s.rebuildHouse(p, house)
		if then != nil {
			then()
		}
		return
	}
	sendInterfaceRemoval(p)
	s.showHouseLoading(p, false, house.Save)
	s.loadHouse(p, map[int]func(){
		1: func() { s.rebuildHouse(p, house) },
		2: func() {
			s.hideHouseLoading(p)
			if houseFor(p) == house && isBuildingMode(p) && then != nil {
				then()
			}
		},
	}, func() { s.rebuildHouse(p, house) })
}

// ---------------------------------------------------------------------------
// Room list (House.Construction.js :682-730)
// ---------------------------------------------------------------------------

// chooseRoom opens the room list for a door target
// (House.Construction.js chooseRoom :684-690).
func (s *shared) chooseRoom(p *game.Player, house *House, target RoomPosition) {
	if p == nil || house == nil || houseFor(p) != house || !isBuildingMode(p) {
		return
	}
	s.pendingRooms[p] = &pendingRoomMenu{house: house, target: target, viewer: p.GetInterfaceId() == s.extraIDs().viewerInterface}
	s.sendRoomList(p)
}

// sendRoomList shows the room-creation interface
// (House.Construction.js sendRoomList :692-695).
func (s *shared) sendRoomList(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	sendInterface(p, s.extraIDs().roomCreationIface)
	sendInterfaceFlagsRange(p, (s.extraIDs().roomCreationIface<<16)|4, 1, 29, 1)
}

// selectRoomFromInterface handles a pick on the room list
// (House.Construction.js selectRoomFromInterface :697-717):
// on the upper floor the action ids 7/9 are one higher.
// Too few coins is a chat line and the list stays open.
func (s *shared) selectRoomFromInterface(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	iface := s.extraIDs().roomCreationIface
	if event.GroupID != iface || event.ChildID != 4 {
		return false
	}
	pending, ok := s.pendingRooms[event.Player]
	if !ok || pending == nil {
		return false
	}
	if event.Player.GetInterfaceId() != iface || houseFor(event.Player) != pending.house || !isBuildingMode(event.Player) {
		return true
	}
	id := event.Action
	if pending.target.Floor == 2 && (event.Action == 7 || event.Action == 9) {
		id = event.Action + 1
	}
	var room *Room
	for i := range s.tables.Rooms {
		if s.tables.Rooms[i].ID == id {
			room = s.tables.Rooms[i]
			break
		}
	}
	if room == nil {
		event.Player.SendMessage("That room is not available yet.")
		return true
	}
	inst := s.houseInstance(pending.house)
	if inst == nil {
		return true
	}
	if copy := inst.getOnlyCopy(room); copy != nil {
		delete(s.pendingRooms, event.Player)
		s.offerRoomMove(event.Player, pending.house, pending.target, room, *copy, pending.viewer)
		return true
	}
	if inst.canPlaceRoom(room, pending.target, constructionLevel(event.Player)) == nil &&
		event.Player.Inventory().GetAmount(s.tables.CoinsID) < room.Cost {
		event.Player.SendMessage(cantAffordRoom)
		s.sendRoomList(event.Player)
		return true
	}
	delete(s.pendingRooms, event.Player)
	if pending.viewer {
		s.previewRoom(event.Player, pending.house, pending.target, room)
	} else {
		s.roomMenu(event.Player, pending.house, pending.target, room, s.startingRotation(inst, pending.target, room), nil)
	}
	return true
}

// startingRotation turns a room so one of its doorways meets
// a neighbour's (House.Construction.js startingRotation
// :720-723).
func (s *shared) startingRotation(inst *PlayerHouseInstance, target RoomPosition, room *Room) int {
	doors := inst.templateDoorMask(room.Key)
	adjacent := inst.getAdjacentDoorMask(target)
	for turn := 0; turn < 4; turn++ {
		if rotatedDoors(doors, turn)&adjacent != 0 {
			return turn
		}
	}
	return 0
}

// rotatedDoors turns a doorway mask by a rotation
// (House.Construction.js rotatedDoors :797-799).
func rotatedDoors(doors, rotation int) int {
	rotation &= 3
	return ((doors << rotation) | (doors >> (4 - rotation))) & 15
}

// roomMenu shows the chatbox room menu: Rotate clockwise /
// Rotate anticlockwise / Build / Cancel (Build / Cancel for
// a one-door room), with the room previewed in place
// (House.Construction.js roomMenu :732-750). With `moving`
// (the one copy of a room the house may only have one of)
// Build moves that room here instead, for free.
func (s *shared) roomMenu(p *game.Player, house *House, target RoomPosition, room *Room, rotation int, moving *RoomPosition) {
	if p == nil || house == nil || room == nil || houseFor(p) != house || !isBuildingMode(p) {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	var problem any
	if moving != nil {
		problem = inst.canMoveRoom(*moving, target, maxConstructionLevel(p))
	} else {
		problem = s.roomProblem(p, inst, target, room)
	}
	sendInterfaceRemoval(p)
	if problem != nil {
		refuse(p, problem)
		return
	}
	s.showRoomPreview(p, inst.previewObjects(room.Key, target, rotation))
	viewer := &houseViewer{house: house, destination: &target, newRoom: room, rotation: rotation, moving: moving}
	build := func() {
		s.clearRoomPreview(p)
		s.buildRoom(p, viewer, false)
	}
	cancel := func() { s.clearRoomPreview(p) }
	doors := inst.templateDoorMask(room.Key)
	if doors&(doors-1) == 0 {
		s.api.SendMultiChatboxPrompt(p, "Select an option",
			"Build", plugins.PromptCallback(func(player *game.Player, index int, label string) { build() }),
			"Cancel", plugins.PromptCallback(func(player *game.Player, index int, label string) { cancel() }))
		return
	}
	s.api.SendMultiChatboxPrompt(p, "Select an option",
		"Rotate clockwise", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.roomMenu(player, house, target, room, (rotation+1)&3, moving)
		}),
		"Rotate anticlockwise", plugins.PromptCallback(func(player *game.Player, index int, label string) {
			s.roomMenu(player, house, target, room, (rotation+3)&3, moving)
		}),
		"Build", plugins.PromptCallback(func(player *game.Player, index int, label string) { build() }),
		"Cancel", plugins.PromptCallback(func(player *game.Player, index int, label string) { cancel() }))
}

// roomProblem returns the refusal for building a room, or
// nil (House.Construction.js roomProblem :752-756): the
// placement rules, then the coins.
func (s *shared) roomProblem(p *game.Player, inst *PlayerHouseInstance, target RoomPosition, room *Room) any {
	if problem := inst.canPlaceRoom(room, target, constructionLevel(p)); problem != nil {
		return problem
	}
	if p.Inventory().GetAmount(s.tables.CoinsID) < room.Cost {
		return cantAffordRoom
	}
	return nil
}

// offerRoomMove offers to move the one copy of a room here
// (House.Construction.js offerRoomMove :762-781).
func (s *shared) offerRoomMove(p *game.Player, house *House, target RoomPosition, room *Room, copy RoomPosition, fromViewer bool) {
	if p == nil || house == nil || room == nil {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	sendInterfaceRemoval(p)
	if problem := inst.canMoveRoom(copy, target, maxConstructionLevel(p)); problem != nil {
		text := ""
		switch problem := problem.(type) {
		case string:
			text = problem
		case msgBox:
			text = problem.text
		}
		refuse(p, messageBox(fmt.Sprintf("You already have one of those rooms. %s", text)))
		return
	}
	menagerie := room.Key == "MENAGERIE_INDOORS" || room.Key == "MENAGERIE_OUTDOORS"
	existing := roomDef(inst.getRoom(copy))
	title := "You can only build one of those rooms."
	moveLabel := "Move the room here."
	if menagerie {
		title = "You can only build one menagerie."
		moveLabel = "Move your menagerie here."
	}
	s.api.SendMultiChatboxPrompt(p, title,
		moveLabel, plugins.PromptCallback(func(player *game.Player, index int, label string) {
			if !fromViewer {
				s.roomMenu(player, house, target, existing, s.startingRotation(inst, target, existing), &copy)
				return
			}
			s.openHouseViewer(player)
			viewer := s.viewers[player]
			if viewer == nil {
				return
			}
			viewer.selected = &copy
			viewer.destination = &target
			viewer.mode = "rotate"
			viewer.rotation = s.startingRotation(inst, target, existing)
			s.syncViewerSelection(player, viewer)
		}),
		"Cancel.", plugins.PromptCallback(func(player *game.Player, index int, label string) {}))
}

// showRoomPreview shows preview locs to a player
// (House.Construction.js showRoomPreview :783-787).
func (s *shared) showRoomPreview(p *game.Player, objects []*game.GameObject) {
	if p == nil {
		return
	}
	s.clearRoomPreview(p)
	s.roomPreviews[p] = objects
	for _, obj := range objects {
		sendLocAdd(p, obj.ID(), obj.Location(), obj.Type(), obj.Face())
	}
}

// clearRoomPreview removes a player's preview locs
// (House.Construction.js clearRoomPreview :789-794).
func (s *shared) clearRoomPreview(p *game.Player) {
	if p == nil {
		return
	}
	objects := s.roomPreviews[p]
	if objects == nil {
		return
	}
	delete(s.roomPreviews, p)
	for _, obj := range objects {
		sendLocDel(p, obj.Location(), obj.Type(), obj.Face())
	}
}

// previewRoom opens the viewer with a new room placed at its
// destination, to be turned and built with Done
// (House.Construction.js previewRoom :807-820).
func (s *shared) previewRoom(p *game.Player, house *House, target RoomPosition, room *Room) {
	if p == nil || house == nil || room == nil || houseFor(p) != house || !isBuildingMode(p) {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	if problem := s.roomProblem(p, inst, target, room); problem != nil {
		sendInterfaceRemoval(p)
		refuse(p, problem)
		return
	}
	rotation := s.startingRotation(inst, target, room)
	sendInterface(p, s.extraIDs().viewerInterface)
	viewer := &houseViewer{house: house, rotation: rotation, mode: "rotate", destination: &target, newRoom: room}
	s.viewers[p] = viewer
	s.refreshHouseViewer(p, viewer)
}

// buildRoom builds (or moves) a room, takes the coins, and
// rebuilds the house (House.Construction.js buildRoom
// :822-842).
func (s *shared) buildRoom(p *game.Player, viewer *houseViewer, reopenViewer bool) {
	if p == nil || viewer == nil || viewer.house == nil || viewer.destination == nil {
		return
	}
	house := viewer.house
	if houseFor(p) != house || !isBuildingMode(p) {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	if viewer.moving != nil {
		if !inst.moveRoom(*viewer.moving, *viewer.destination, viewer.rotation, maxConstructionLevel(p)) {
			refuse(p, inst.canMoveRoom(*viewer.moving, *viewer.destination, maxConstructionLevel(p)))
			return
		}
	} else {
		if viewer.newRoom == nil {
			return
		}
		if problem := s.roomProblem(p, inst, *viewer.destination, viewer.newRoom); problem != nil {
			refuse(p, problem)
			return
		}
		p.Inventory().Delete(s.tables.CoinsID, viewer.newRoom.Cost)
		refreshInventory(p)
		inst.placeRoom(*viewer.destination, viewer.newRoom, viewer.rotation)
	}
	then := func() {}
	if reopenViewer {
		then = func() { s.openHouseViewer(p) }
	}
	s.rebuildRooms(p, house, then)
}

// removeRoomPrompt asks to remove a room, warning first when
// another slice says its loss costs something
// (House.Construction.js removeRoomPrompt :844-878): "Remove
// the parlour?" with Yes / No; the Yes says "Room deleted!".
func (s *shared) removeRoomPrompt(p *game.Player, house *House, target RoomPosition, onNo func(), onRemoved func()) {
	if p == nil || house == nil {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	room := inst.getRoom(target)
	if room == nil || s.loading[p] {
		return
	}
	if problem := inst.canRemoveRoom(target); problem != nil {
		refuse(p, problem)
		return
	}
	def := roomDef(room)
	name := room.Key()
	if def != nil {
		name = def.Name
	}
	confirm := func() {
		s.api.SendMultiChatboxPrompt(p, fmt.Sprintf("Remove the %s?", name),
			"Yes", plugins.PromptCallback(func(player *game.Player, index int, label string) {
				// RoomAt returns a fresh wrapper per call,
				// so identity is the room key, not the
				// pointer (TS compares the stored object).
				current := inst.getRoom(target)
				if houseFor(player) != house || !isBuildingMode(player) || current == nil || current.Key() != room.Key() {
					return
				}
				if problem := inst.canRemoveRoom(target); problem != nil {
					refuse(player, problem)
					return
				}
				inst.removeRoom(target)
				s.emitEvent("construction:room-removed", RoomRemovedEvent{Player: player, House: house, Room: room})
				player.SendMessage("Room deleted!")
				s.rebuildRooms(player, house, onRemoved)
			}),
			"No", plugins.PromptCallback(func(player *game.Player, index int, label string) {
				if onNo != nil {
					onNo()
				}
			}))
	}
	removal := RoomRemovingEvent{Player: p, House: house, Position: target, Room: room}
	s.emitEvent("construction:room-removing", &removal)
	if removal.Warning != "" {
		warn(p, removal.Warning, confirm)
		return
	}
	confirm()
}

// openRoomDoor builds on a door hotspot: a new room through
// an empty doorway, else removing the room beyond it
// (House.Construction.js openRoomDoor :880-900). A shared
// doorway belongs to two rooms; the one to remove is the one
// the player isn't in.
func (s *shared) openRoomDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	house := houseFor(p)
	if house == nil || !isBuildingMode(p) {
		return false
	}
	if s.loading[p] {
		return true
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return false
	}
	target, ok := inst.getDoorTarget(event.Location)
	if !ok {
		return false
	}
	if inst.getRoom(target) == nil {
		s.chooseRoom(p, house, target)
		return true
	}
	doorRoom, _ := inst.getRoomPositionAt(event.Location)
	playerLoc := p.Location()
	if event.SourceLocation != nil {
		playerLoc = *event.SourceLocation
	}
	playerRoom, _ := inst.getRoomPositionAt(playerLoc)
	inTarget := playerRoom == target
	remove := target
	if inTarget && inst.getRoom(doorRoom) != nil {
		remove = doorRoom
	}
	s.removeRoomPrompt(p, house, remove, nil, nil)
	return true
}

// ---------------------------------------------------------------------------
// House viewer (House.Construction.js :1106-1280)
// ---------------------------------------------------------------------------

// openHouseViewer opens the layout viewer (building mode
// only; House.Construction.js openHouseViewer :1106-1116).
func (s *shared) openHouseViewer(p *game.Player) {
	if p == nil {
		return
	}
	house := houseFor(p)
	if house == nil || house.Owner != p || !house.BuildingMode {
		p.SendMessage("The layout viewer is only for building mode.")
		return
	}
	sendInterface(p, s.extraIDs().viewerInterface)
	viewer := &houseViewer{house: house, rotation: 0}
	s.viewers[p] = viewer
	s.refreshHouseViewer(p, viewer)
}

// refreshHouseViewer repopulates the viewer: one packed row
// per built room (script 1376), the grid script (1382), and
// the button flags (House.Construction.js refreshHouseViewer
// :1118-1150).
func (s *shared) refreshHouseViewer(p *game.Player, viewer *houseViewer) {
	if p == nil || viewer == nil || viewer.house == nil || !s.tablesOK() {
		return
	}
	inst := s.houseInstance(viewer.house)
	if inst == nil {
		return
	}
	iface := s.extraIDs().viewerInterface
	viewer.rooms = nil
	for plane := 0; plane < 3; plane++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				pos := RoomPosition{Floor: plane, X: x, Y: y}
				room := inst.getRoom(pos)
				if room == nil {
					continue
				}
				def := roomDef(room)
				if def == nil {
					continue
				}
				viewer.rooms = append(viewer.rooms, pos)
				index := len(viewer.rooms)
				packed := int64(x | (y << 3) | (plane << 6) | (room.Rotation() << 8) | (def.ID << 10))
				rows := []int{}
				for _, buildableKey := range room.FurnitureMap() {
					if buildable := s.tables.BuildableByKey[buildableKey]; buildable != nil && buildable.MenuRowID != 0 {
						rows = append(rows, buildable.MenuRowID)
					}
				}
				for slot, choices := range s.tables.ViewerFurniture[def.ID] {
					found := -1
					for i, row := range rows {
						if containsInt(choices, row) {
							found = i
							break
						}
					}
					if found < 0 {
						continue
					}
					value := indexOfInt(choices, rows[found]) + 1
					rows = append(rows[:found], rows[found+1:]...)
					packed |= int64(value) << int64(15+slot*5)
				}
				// Script 1376 carries bit 31 of the first
				// word in bit 30 of the second word.
				low := int(packed & 0x7fffffff)
				high := int((packed >> 32) | (((packed >> 31) & 1) << 30))
				sendClientScript(p, viewerRoomScript, game.ClientScriptInt(index), game.ClientScriptInt(s.tables.RoomRowByID[def.ID]), game.ClientScriptInt(0), game.ClientScriptInt(low), game.ClientScriptInt(high), game.ClientScriptInt(0))
				sendInterfaceFlags(p, (iface<<16)|(index+5), 1<<1)
			}
		}
	}
	// The cache uses a 9x9 click grid on each of three floors
	// and hides unused room slots itself.
	sendClientScript(p, viewerGridScript, game.ClientScriptInt(len(viewer.rooms)), game.ClientScriptInt(0), game.ClientScriptInt((2<<28)|(7<<14)|7), game.ClientScriptInt(p.Location().Z))
	sendInterfaceFlagsRange(p, (iface<<16)|5, 0, 242, (1<<1)|(1<<6))
	for _, child := range []int{63, 64, 65, 66, 67, 68, 69} {
		sendInterfaceFlags(p, (iface<<16)|child, 1<<1)
	}
	sendInterfaceFlags(p, (iface<<16)|46, 1<<2)
	s.syncViewerSelection(p, viewer)
}

// syncViewerSelection syncs the viewer varbits for the
// selected room / destination
// (House.Construction.js syncViewerSelection :1152-1169).
func (s *shared) syncViewerSelection(p *game.Player, viewer *houseViewer) {
	if p == nil || viewer == nil || viewer.house == nil {
		return
	}
	if viewer.newRoom != nil {
		s.syncRoomPreview(p, viewer)
		return
	}
	extra := s.extraIDs()
	inst := s.houseInstance(viewer.house)
	selectedRoom := (*RoomSave)(nil)
	if viewer.selected != nil && inst != nil {
		selectedRoom = inst.getRoom(*viewer.selected)
	}
	selectedIndex := 0
	if viewer.selected != nil {
		for i, pos := range viewer.rooms {
			if pos == *viewer.selected {
				selectedIndex = i + 1
				break
			}
		}
	}
	roomID := 0
	if selectedRoom != nil {
		if def := roomDef(selectedRoom); def != nil {
			roomID = def.ID
		}
	}
	sendVarbit(p, extra.viewerSelectedRoom, selectedIndex)
	sendVarbit(p, extra.viewerType, roomID)
	sendVarbit(p, extra.viewerRotation, viewer.rotation)
	sendVarbit(p, extra.viewerRotating, boolToInt(viewer.mode == "rotate"))
	destination := 0
	if viewer.destination != nil {
		destination = viewer.destination.Floor*81 + viewer.destination.Y*9 + viewer.destination.X + 1
	} else if viewer.mode == "move" {
		destination = 244
	}
	sendVarbit(p, extra.viewerDestination, destination)
	selectedDoors := 0
	adjacentDoors := 0
	if inst != nil {
		if viewer.selected != nil {
			selectedDoors = inst.getRoomDoorMask(*viewer.selected)
		}
		if viewer.destination != nil {
			adjacentDoors = inst.getAdjacentDoorMask(*viewer.destination)
		} else if viewer.selected != nil {
			adjacentDoors = inst.getAdjacentDoorMask(*viewer.selected)
		}
	}
	sendVarbit(p, extra.viewerSelectedDoor, selectedDoors)
	sendVarbit(p, extra.viewerAdjacentDoor, adjacentDoors)
	if viewer.destination != nil && selectedRoom != nil {
		packed := viewer.destination.X | (viewer.destination.Y << 3) | (viewer.destination.Floor << 6) | (viewer.rotation << 8) | (roomID << 10)
		sendClientScript(p, viewerRoomScript, game.ClientScriptInt(-1), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(packed), game.ClientScriptInt(0), game.ClientScriptInt(0))
	}
}

// syncRoomPreview syncs the viewer varbits for the room
// being added, drawn at its destination
// (House.Construction.js syncRoomPreview :1171-1184).
func (s *shared) syncRoomPreview(p *game.Player, viewer *houseViewer) {
	if p == nil || viewer == nil || viewer.newRoom == nil || viewer.destination == nil {
		return
	}
	extra := s.extraIDs()
	inst := s.houseInstance(viewer.house)
	sendVarbit(p, extra.viewerSelectedRoom, len(viewer.rooms)+1)
	sendVarbit(p, extra.viewerType, viewer.newRoom.ID)
	sendVarbit(p, extra.viewerRotation, viewer.rotation)
	sendVarbit(p, extra.viewerRotating, 1)
	sendVarbit(p, extra.viewerDestination, viewer.destination.Floor*81+viewer.destination.Y*9+viewer.destination.X+1)
	sendVarbit(p, extra.viewerSelectedDoor, inst.templateDoorMask(viewer.newRoom.Key))
	sendVarbit(p, extra.viewerAdjacentDoor, inst.getAdjacentDoorMask(*viewer.destination))
	packed := viewer.destination.X | (viewer.destination.Y << 3) | (viewer.destination.Floor << 6) | (viewer.rotation << 8) | (viewer.newRoom.ID << 10)
	sendClientScript(p, viewerRoomScript, game.ClientScriptInt(-1), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(packed), game.ClientScriptInt(0), game.ClientScriptInt(0))
}

// handleRoomPreview handles Clockwise / Anticlockwise /
// Done / Cancel while a new room is shown
// (House.Construction.js handleRoomPreview :1186-1193).
func (s *shared) handleRoomPreview(p *game.Player, viewer *houseViewer, childID int) {
	if p == nil || viewer == nil {
		return
	}
	switch childID {
	case 65:
		viewer.rotation = (viewer.rotation + 1) & 3
	case 66:
		viewer.rotation = (viewer.rotation + 3) & 3
	case 69:
		s.buildRoom(p, viewer, true)
		return
	case 68:
		s.openHouseViewer(p)
		return
	}
	s.syncRoomPreview(p, viewer)
}

// handleHouseViewer handles clicks on the house viewer
// (House.Construction.js handleHouseViewer :1194-1280).
func (s *shared) handleHouseViewer(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	iface := s.extraIDs().viewerInterface
	if event.GroupID != iface {
		return false
	}
	viewer := s.viewers[event.Player]
	if viewer == nil || event.Player.GetInterfaceId() != iface || houseFor(event.Player) != viewer.house || !isBuildingMode(event.Player) {
		return true
	}
	p := event.Player
	inst := s.houseInstance(viewer.house)
	if inst == nil {
		return true
	}
	if event.ChildID == 46 && event.Action == 2 {
		sendInterfaceRemoval(p)
		game.MovePlayerTo(p, inst.getEntryLocation())
		delete(s.viewers, p)
		return true
	}
	if event.ChildID == 5 && event.HasSlot && event.Slot >= 0 && event.Slot < 243 {
		slot := event.Slot
		target := RoomPosition{X: slot % 9, Y: (slot / 9) % 9, Floor: slot / 81}
		if target.X >= 8 || target.Y >= 8 {
			return true
		}
		if event.Action == 6 && viewer.mode == "" {
			s.chooseRoom(p, viewer.house, target)
		} else if event.Action == 1 && viewer.mode == "move" && viewer.selected != nil {
			if problem := inst.canMoveRoom(*viewer.selected, target, maxConstructionLevel(p)); problem != nil {
				refuse(p, problem)
			} else {
				viewer.destination = &target
				viewer.mode = "rotate"
				s.syncViewerSelection(p, viewer)
			}
		}
		return true
	}
	if event.Action != 1 {
		return true
	}
	if viewer.newRoom != nil {
		s.handleRoomPreview(p, viewer, event.ChildID)
		return true
	}
	if event.ChildID >= 6 && event.ChildID <= 43 && viewer.mode == "" {
		if idx := event.ChildID - 6; idx < len(viewer.rooms) {
			selected := viewer.rooms[idx]
			viewer.selected = &selected
			if room := inst.getRoom(selected); room != nil {
				viewer.rotation = room.Rotation()
			}
		}
	} else if viewer.selected != nil && inst.getRoom(*viewer.selected) != nil {
		switch event.ChildID {
		case 63:
			if viewer.mode == "" {
				viewer.mode = "move"
			}
		case 64:
			if viewer.mode == "" {
				viewer.mode = "rotate"
			}
		case 65:
			if viewer.mode == "rotate" {
				viewer.rotation = (viewer.rotation + 1) & 3
			}
		case 66:
			if viewer.mode == "rotate" {
				viewer.rotation = (viewer.rotation + 3) & 3
			}
		case 68:
			viewer.mode = ""
			viewer.destination = nil
			viewer.rotation = inst.getRoom(*viewer.selected).Rotation()
		case 69:
			if viewer.mode == "rotate" {
				if viewer.destination != nil {
					if problem := inst.canMoveRoom(*viewer.selected, *viewer.destination, maxConstructionLevel(p)); problem != nil {
						refuse(p, problem)
						s.syncViewerSelection(p, viewer)
						return true
					}
					inst.moveRoom(*viewer.selected, *viewer.destination, viewer.rotation, maxConstructionLevel(p))
				} else {
					inst.rotateRoom(*viewer.selected, viewer.rotation)
				}
				s.rebuildRooms(p, viewer.house, func() { s.openHouseViewer(p) })
				return true
			}
		case 67:
			if viewer.mode == "" {
				s.removeRoomPrompt(p, viewer.house, *viewer.selected, func() { s.openHouseViewer(p) }, func() { s.openHouseViewer(p) })
			}
		}
	}
	s.syncViewerSelection(p, viewer)
	return true
}

// registerRooms registers the room + viewer hooks
// (House.Construction.js attach, the room half: door
// hotspots open a room door on first/fifth click,
// :1961-1962). The coordinator wires register() to call this
// at merge; it is not called from anywhere in this slice.
func (s *shared) registerRooms(api *plugins.Api) {
	// Without tables (NoCache mode) there are no door-hotspot
	// ids to bind (the registerServants precedent).
	var doorHotspotIDs []int
	if s.tables != nil {
		for id := range s.tables.RoomDoorHotspotIDs {
			doorHotspotIDs = append(doorHotspotIDs, id)
		}
	}
	// Empty id lists are an invalid registration (the hub logs
	// a warning and skips them), so bind only when there are
	// ids — in NoCache mode there are none.
	if len(doorHotspotIDs) > 0 {
		api.OnObjectFirstClick(doorHotspotIDs, s.openRoomDoor)
		api.OnObjectFifthClick(doorHotspotIDs, s.openRoomDoor)
	}
}
