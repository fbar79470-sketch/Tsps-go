package construction

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// The PlayerHouseInstance port: Instance.Construction.js
// (1,005 lines). A house is one 13x13-chunk
// TemplatedInstanceArea holding the 8x8x3 room grid
// (floor 0 basement / 1 ground / 2 upper), with the room
// templates copied in by buildPalette and the furniture,
// doors and hotspot ghosts drawn as registry objects on top.
//
// ALLOCATION DEVIATION (PHASE60_PLAN.md §1.4): TS allocates
// from a 16x16 grid at (6400,6400) with stride 112. Go uses
// the engine's templated-instance slot allocator
// (NewTemplatedInstanceArea(13,13), tiles at x>=8192, 420
// global slots), because the session's REBUILD_REGION path
// only works through TemplatedInstanceArea.BuildScenePalette.
// HOUSE_SIZE (104 tiles) and the 8x8x3 room grid are kept.

// HouseSize is the house allocation edge in tiles
// (Instance.Construction.js HOUSE_SIZE = 104).
const HouseSize = 104

// houseGridSize is the room grid edge
// (Instance.Construction.js, 8x8x3).
const houseGridSize = 8

// houseGridOffset centres the 8-room grid in the 13-chunk
// scene: (13-8)/2 = 2 (Instance.Construction.js buildPalette
// gridOffset).
const houseGridOffset = 2

// houseInstanceChunks is the TIA size in chunks.
const houseInstanceChunks = 13

// templateObject is one template loc a house cares about:
// a door hotspot, a style door hotspot, the dynamic window,
// or a hotspot / "Build"-action loc
// (Instance.Construction.js getTemplateObjects).
type templateObject struct {
	id           int
	sourceChunkX int
	sourceChunkY int
	localX       int
	localY       int
	typ          int
	face         int
}

// furnitureTarget is a hotspot click resolved to a build
// (Instance.Construction.js getFurnitureTarget).
type furnitureTarget struct {
	position       RoomPosition
	hotspotKey     string
	sourceObjectID int
	localX         int
	localY         int
	typ            int
	face           int
}

// furniturePlacement is a saved piece of furniture at one
// template placement (Instance.Construction.js
// getFurnitureAt / furnitureEntries). The Go save model
// (Slice A) records hotspotKey -> buildableKey per room, so
// a placement is derived from the template: the buildable
// built on the placement's hotspot.
type furniturePlacement struct {
	position       RoomPosition
	hotspotKey     string
	buildableKey   string
	sourceObjectID int
	localX         int
	localY         int
	typ            int
	face           int
}

// PlayerHouseInstance is one loaded house
// (Instance.Construction.js PlayerHouseInstance).
type PlayerHouseInstance struct {
	tia          *game.TemplatedInstanceArea
	house        *House
	buildingMode bool

	// furnitureObjects are the spawned furniture locs (nil
	// private area, registered in the world registry so
	// clicks resolve — see registerHouseObject).
	furnitureObjects []*game.GameObject
	// doorObjects are the spawned door locs.
	doorObjects []*game.GameObject
	// hotspotObjects are the hotspot ghosts, registered only
	// in building mode.
	hotspotObjects []*game.GameObject
	// extraObjects are the additional locs (addExtraObject).
	extraObjects []*game.GameObject
	// doorTargets maps "x:y:z" to the room position a door
	// leads to (Instance.Construction.js doorTargets).
	doorTargets map[string]RoomPosition
	// doors are the visible doors (Instance.Construction.js
	// visibleDoors).
	doors []*doorState
	// templateCache caches templateObjectsForStyle per style.
	templateCache map[int][]templateObject
}

// destroyed reports whether the instance is destroyed.
func (inst *PlayerHouseInstance) destroyed() bool {
	return inst == nil || inst.tia == nil || inst.tia.Destroyed()
}

// contains reports whether a tile is inside the instance.
func (inst *PlayerHouseInstance) contains(loc game.Location) bool {
	if inst == nil || inst.tia == nil {
		return false
	}
	return inst.tia.Contains(loc)
}

// players returns the players in the instance.
func (inst *PlayerHouseInstance) players() []*game.Player {
	if inst == nil || inst.tia == nil {
		return nil
	}
	return inst.tia.GetPlayers()
}

// baseX / baseY are the instance's base tile coordinates.
func (inst *PlayerHouseInstance) baseX() int {
	if inst == nil || inst.tia == nil {
		return 0
	}
	return inst.tia.GetBaseX()
}

func (inst *PlayerHouseInstance) baseY() int {
	if inst == nil || inst.tia == nil {
		return 0
	}
	return inst.tia.GetBaseY()
}

// styleIndex is the house save's style index.
func (inst *PlayerHouseInstance) styleIndex() int {
	if inst == nil || inst.house == nil || plugin == nil || !plugin.tablesOK() {
		return 0
	}
	return plugin.tables.HouseStyleIndex(inst.house.Save)
}

// allocateHouse allocates a house instance for a House
// (Instance.Construction.js allocateHouse :27-35). It
// panics only when the engine has no instance slot free
// (NewTemplatedInstanceArea panics then, as in TS); the
// caller (enterInstance) recovers that into a false return.
func (s *shared) allocateHouse(house *House) *PlayerHouseInstance {
	tia := game.NewTemplatedInstanceArea(houseInstanceChunks, houseInstanceChunks)
	inst := &PlayerHouseInstance{
		tia:           tia,
		house:         house,
		doorTargets:   map[string]RoomPosition{},
		templateCache: map[int][]templateObject{},
	}
	// Wrap the area's leave hook so leaving a house stands
	// the player up from a chair (House.Construction.js
	// leftHouse); the engine's own postLeave (destroy when
	// empty) still runs after.
	prev := tia.Area.PostLeaveHook
	tia.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if p := actor.AsPlayer(); p != nil {
			s.leftHouse(p)
		}
		if prev != nil {
			prev(actor, logout)
		}
	}
	s.instances[house] = inst
	inst.buildPalette()
	return inst
}

// enterInstance enters a player into their house instance,
// allocating and building it first when needed
// (Instance.Construction.js enterHouse + House.Construction.js
// enterHouse). It returns false when the instance could not
// be allocated.
func (s *shared) enterInstance(p *game.Player, house *House, buildingMode bool) (ok bool) {
	if p == nil || house == nil {
		return false
	}
	inst := s.instances[house]
	if inst == nil || inst.destroyed() {
		defer func() {
			if recovered := recover(); recovered != nil {
				ok = false
			}
		}()
		inst = s.allocateHouse(house)
	}
	inst.buildingMode = buildingMode
	house.BuildingMode = buildingMode
	if !inst.enter(p, buildingMode) {
		return false
	}
	setActiveHouse(p, house)
	return true
}

// enter puts a player into the instance at its entry tile
// (Instance.Construction.js enterHouse). Guests enter in
// normal mode; the owner enters in the mode they asked for.
func (inst *PlayerHouseInstance) enter(p *game.Player, buildingMode bool) bool {
	if inst == nil || inst.destroyed() || p == nil {
		return false
	}
	if buildingMode {
		inst.buildingMode = true
	}
	inst.tia.Enter(p)
	game.MovePlayerTo(p, inst.getEntryLocation())
	inst.rebuild()
	inst.refreshHotspots(p)
	inst.refreshDoors(p)
	inst.refreshFurniture(p)
	return true
}

// exit leaves the instance for a destination tile
// (Instance.Construction.js exitHouse).
func (inst *PlayerHouseInstance) exit(p *game.Player, dest game.Location) {
	if inst == nil || p == nil {
		return
	}
	if !inst.destroyed() {
		inst.tia.Leave(p, false)
	}
	game.MovePlayerTo(p, dest)
	setActiveHouse(p, nil)
}

// destroy destroys the instance, deregistering every spawned
// object first (Instance.Construction.js destroy).
func (inst *PlayerHouseInstance) destroy() {
	if inst == nil || inst.tia == nil {
		return
	}
	inst.clearFurniture()
	inst.clearDoors()
	inst.clearHotspots()
	for _, obj := range inst.extraObjects {
		inst.detachObject(obj)
	}
	inst.extraObjects = nil
	inst.tia.Destroy()
	if plugin != nil {
		delete(plugin.instances, inst.house)
	}
}

// getSceneCenter returns the scene centre tile: the middle
// of the 104-tile house (Instance.Construction.js
// getSceneCenter returns the centre chunk; the tile centre
// is base+52).
func (inst *PlayerHouseInstance) getSceneCenter() game.Location {
	return game.Location{
		X: inst.baseX() + 52,
		Y: inst.baseY() + 52,
		Z: 1,
	}
}

// getEntryLocation returns the entry tile: in front of the
// exit portal (it is 2x2, from its saved corner), else the
// scene centre (Instance.Construction.js getEntryLocation
// :523-534). The Go save model records no per-placement
// portal corner, so the centrepiece hotspot's first template
// placement stands in for it (its local (3,3) with the
// portal's front tile at localY-1).
func (inst *PlayerHouseInstance) getEntryLocation() game.Location {
	if inst == nil || inst.house == nil {
		return game.Location{}
	}
	for x := 0; x < houseGridSize; x++ {
		for y := 0; y < houseGridSize; y++ {
			pos := RoomPosition{Floor: 1, X: x, Y: y}
			room := inst.getRoom(pos)
			if room == nil || !hasExitPortal(room) {
				continue
			}
			localX, localY := 3, 2
			placements := inst.hotspotPlacements(room.Key(), "CENTERPIECE")
			if len(placements) == 0 {
				placements = inst.hotspotPlacements(room.Key(), "FORMAL_GARDEN_CENTERPIECE")
			}
			if len(placements) > 0 {
				localX, localY = placements[0].localX, placements[0].localY-1
			}
			rotatedX, rotatedY := rotateHotspot(localX, localY, room.Rotation())
			corner := inst.roomCorner(pos)
			return game.Location{X: corner.X + rotatedX, Y: corner.Y + rotatedY, Z: 1}
		}
	}
	return inst.getSceneCenter()
}

// spiritTreeLanding returns the spirit-tree landing tile:
// east of the tree footprint, on its south row
// (House.Construction.js spiritTreeLanding).
func (inst *PlayerHouseInstance) spiritTreeLanding() game.Location {
	if inst == nil || inst.house == nil {
		return game.Location{}
	}
	garden := inst.findRoom(func(pos RoomPosition) bool {
		room := inst.getRoom(pos)
		return room != nil && (room.Key() == "GARDEN" || room.Key() == "FORMAL_GARDEN") &&
			room.Furniture("CENTERPIECE") == "SPIRIT_TREE"
	})
	if garden == nil {
		return inst.getEntryLocation()
	}
	corner := inst.roomCorner(*garden)
	return game.Location{X: corner.X + 6, Y: corner.Y + 1, Z: garden.Floor}
}

// ---------------------------------------------------------------------------
// Palette (Instance.Construction.js buildPalette :143-180)
// ---------------------------------------------------------------------------

// buildPalette copies the room templates (and the blank /
// floor chunks for empty cells) into the instance
// (Instance.Construction.js buildPalette). A room's chunk is
// its template at sourceChunkX + floor(style/4)*8, plane
// style%4, rotated by the room's rotation. Roofs are NOT
// applied: TS's buildPalette has no roof step either (the
// roof chunks in template-chunks.json are unused by
// Instance.Construction.js).
func (inst *PlayerHouseInstance) buildPalette() {
	if inst == nil || inst.tia == nil || inst.house == nil || plugin == nil || !plugin.tablesOK() {
		return
	}
	style := inst.styleIndex()
	for plane := 0; plane < 4; plane++ {
		for x := -1; x <= 8; x++ {
			for y := -1; y <= 8; y++ {
				sceneX, sceneY := x+houseGridOffset, y+houseGridOffset
				if sceneX < 0 || sceneY < 0 || sceneX >= HouseSceneChunks || sceneY >= HouseSceneChunks {
					continue
				}
				withinGrid := x >= 0 && y >= 0 && x < houseGridSize && y < houseGridSize
				ring := x >= -1 && y >= -1 && x <= houseGridSize && y <= houseGridSize
				var room *RoomSave
				if withinGrid && plane < 3 {
					room = inst.getRoom(RoomPosition{Floor: plane, X: x, Y: y})
				}
				var chunk ChunkCoord
				var rotation int
				switch {
				case room != nil:
					def := plugin.tables.RoomByKey[room.Key()]
					if def == nil {
						continue
					}
					chunk = ChunkCoord{SourceChunkX: def.SourceChunkX + (style/4)*8, SourceChunkY: def.SourceChunkY}
					rotation = room.Rotation()
				case plane >= 2:
					if !ring {
						continue
					}
					chunk = templateChunksDoc.Blank
				case !withinGrid:
					continue
				case plane == 0:
					chunk = templateChunksDoc.BasementFloor
				default:
					chunk = templateChunksDoc.GroundFloor
				}
				inst.tia.SetChunk(plane, sceneX, sceneY, &game.TemplateChunk{
					SourceChunkX: chunk.SourceChunkX,
					SourceChunkY: chunk.SourceChunkY,
					SourcePlane:  style % 4,
					Rotation:     rotation,
				})
			}
		}
	}
}

// rebuild rebuilds the instance after a room/furniture
// change: the palette is re-copied and the furniture, doors
// and hotspots redrawn (Instance.Construction.js rebuild
// :467-475).
func (inst *PlayerHouseInstance) rebuild() {
	if inst == nil || inst.destroyed() {
		return
	}
	inst.buildPalette()
	inst.clearFurniture()
	inst.clearDoors()
	inst.clearHotspots()
	for _, p := range inst.players() {
		inst.refreshFurniture(p)
		inst.refreshDoors(p)
		inst.refreshHotspots(p)
	}
}

// applyTemplateCollision notes that template collision is
// engine-owned: the TIA's collision() already applies the
// template-loc clipping and the blocked tiles from the
// region settings (Instance.Construction.js
// applyTemplateCollision, BLOCKED_TILE 0x200000). There is
// nothing for Slice B to do here; furniture clipping after
// a build goes through RegionManager.AddObjectClippingInArea
// (registerFurnitureObject).
func (inst *PlayerHouseInstance) applyTemplateCollision() {}

// ---------------------------------------------------------------------------
// Room grid (Instance.Construction.js :182-430, :860-965)
// ---------------------------------------------------------------------------

// isRoomPosition reports whether a position is inside the
// 8x8x3 grid (Instance.Construction.js isRoomPosition).
func (inst *PlayerHouseInstance) isRoomPosition(pos RoomPosition) bool {
	return pos.Floor >= 0 && pos.Floor < 3 && pos.X >= 0 && pos.X < houseGridSize && pos.Y >= 0 && pos.Y < houseGridSize
}

// getRoom returns the room cell at a position, or nil
// (Instance.Construction.js getRoom).
func (inst *PlayerHouseInstance) getRoom(pos RoomPosition) *RoomSave {
	if inst == nil || inst.house == nil || !inst.isRoomPosition(pos) {
		return nil
	}
	return RoomAt(inst.house.Save, pos.Floor, pos.X, pos.Y)
}

// roomCorner returns the south-west tile of the room at a
// grid position (Instance.Construction.js roomCorner).
func (inst *PlayerHouseInstance) roomCorner(pos RoomPosition) game.Location {
	return game.Location{
		X: inst.baseX() + (pos.X+houseGridOffset)*8,
		Y: inst.baseY() + (pos.Y+houseGridOffset)*8,
		Z: pos.Floor,
	}
}

// getRoomPositionAt returns the grid position of a tile, or
// false (Instance.Construction.js getRoomPositionAt).
func (inst *PlayerHouseInstance) getRoomPositionAt(loc game.Location) (RoomPosition, bool) {
	pos := RoomPosition{
		X:     (loc.X-inst.baseX())/8 - houseGridOffset,
		Y:     (loc.Y-inst.baseY())/8 - houseGridOffset,
		Floor: loc.Z,
	}
	if !inst.isRoomPosition(pos) {
		return RoomPosition{}, false
	}
	return pos, true
}

// getRoomCount counts the built rooms
// (Instance.Construction.js getRoomCount).
func (inst *PlayerHouseInstance) getRoomCount() int {
	if inst == nil || inst.house == nil {
		return 0
	}
	return roomCount(inst.house.Save)
}

// getMaxRooms returns the room cap for a Construction level
// (Instance.Construction.js getMaxRooms :874-879:
// 99->38, 96->37, else 24, or 25+(level-26)/6 from 26).
func getMaxRooms(level int) int {
	if level >= 99 {
		return 38
	}
	if level >= 96 {
		return 37
	}
	if level >= 26 {
		return 25 + (level-26)/6
	}
	return 24
}

// fitsHouseDimensions reports whether adding `target` keeps
// the house within the length for a level
// (Instance.Construction.js fitsHouseDimensions :880-888:
// size = min(7, 3+level/15); the span must stay under it).
// `moving` is a room being moved away, excluded from the
// span.
func (inst *PlayerHouseInstance) fitsHouseDimensions(target RoomPosition, level int, moving *RoomPosition) bool {
	minX, maxX := target.X, target.X
	minY, maxY := target.Y, target.Y
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				pos := RoomPosition{Floor: floor, X: x, Y: y}
				if inst.getRoom(pos) == nil {
					continue
				}
				if moving != nil && *moving == pos {
					continue
				}
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	size := 3 + level/15
	if size > 7 {
		size = 7
	}
	return maxX-minX < size && maxY-minY < size
}

// hasRoom reports whether a room key is built anywhere
// (Instance.Construction.js hasRoom).
func (inst *PlayerHouseInstance) hasRoom(key string) bool {
	return inst.findRoom(func(pos RoomPosition) bool {
		room := inst.getRoom(pos)
		return room != nil && room.Key() == key
	}) != nil
}

// findRoom returns the first built room position matching
// `matches` (Instance.Construction.js findRoom).
func (inst *PlayerHouseInstance) findRoom(matches func(RoomPosition) bool) *RoomPosition {
	if inst == nil || inst.house == nil || matches == nil {
		return nil
	}
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				pos := RoomPosition{Floor: floor, X: x, Y: y}
				if inst.getRoom(pos) != nil && matches(pos) {
					return &pos
				}
			}
		}
	}
	return nil
}

// hasExitPortal reports whether a room has an exit portal
// (Instance.Construction.js hasExitPortal: the garden
// centrepiece, or any saved EXIT_PORTAL piece).
func hasExitPortal(room *RoomSave) bool {
	if room == nil {
		return false
	}
	if room.Furniture("CENTERPIECE") == "EXIT_PORTAL" || room.Furniture("FORMAL_GARDEN_CENTERPIECE") == "EXIT_PORTAL" {
		return true
	}
	for _, buildable := range room.FurnitureMap() {
		if buildable == "EXIT_PORTAL" {
			return true
		}
	}
	return false
}

// getExitPortalCount counts the rooms with an exit portal
// (Instance.Construction.js getExitPortalCount).
func (inst *PlayerHouseInstance) getExitPortalCount() int {
	count := 0
	if inst == nil || inst.house == nil {
		return 0
	}
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				if room := inst.getRoom(RoomPosition{Floor: floor, X: x, Y: y}); hasExitPortal(room) {
					count++
				}
			}
		}
	}
	return count
}

// canPlaceRoom returns the refusal for building `room` at
// `pos`, or "" (Instance.Construction.js canPlaceRoom
// :321-338). A msgBox refusal is returned as a msgBox value.
func (inst *PlayerHouseInstance) canPlaceRoom(room *Room, pos RoomPosition, constructionLevel int) any {
	if !inst.isRoomPosition(pos) {
		return "That room location is outside your house."
	}
	if inst.getRoom(pos) != nil {
		return "There is already a room there."
	}
	if !inst.fitsHouseDimensions(pos, constructionLevel, nil) {
		return messageBox("Your house is already the maximum length.")
	}
	if constructionLevel < room.Level {
		return fmt.Sprintf("You need Construction level %d to build a %s.", room.Level, room.Name)
	}
	if maxRooms := getMaxRooms(constructionLevel); inst.getRoomCount() >= maxRooms {
		return messageBox(fmt.Sprintf("You can only build %d rooms with your Construction level.", maxRooms))
	}
	if room.Basement && pos.Floor != 0 {
		return messageBox("That room can only be built underground.")
	}
	if room.Outdoors && pos.Floor != 1 {
		return messageBox("That room can only be built on ground level.")
	}
	if pos.Floor > 1 {
		below := inst.getRoom(RoomPosition{Floor: pos.Floor - 1, X: pos.X, Y: pos.Y})
		if below == nil {
			return messageBox("You can't build a room that would have no room to support it.")
		}
		if belowDef := plugin.tables.RoomByKey[below.Key()]; belowDef != nil && belowDef.Outdoors {
			return messageBox("You can't build a room that would have no room to support it.")
		}
	}
	if only := inst.getOnlyCopy(room); only != nil {
		return messageBox("You can only build one of those rooms.")
	}
	return nil
}

// getOnlyCopy returns the position of the room a house may
// only have one of (Instance.Construction.js getOnlyCopy:
// the menageries count as one; costume room / portal nexus
// are unique).
func (inst *PlayerHouseInstance) getOnlyCopy(room *Room) *RoomPosition {
	if room == nil {
		return nil
	}
	var keys []string
	switch room.Key {
	case "MENAGERIE_INDOORS", "MENAGERIE_OUTDOORS":
		keys = []string{"MENAGERIE_INDOORS", "MENAGERIE_OUTDOORS"}
	case "COSTUME_ROOM", "PORTAL_NEXUS":
		keys = []string{room.Key}
	}
	if len(keys) == 0 {
		return nil
	}
	return inst.findRoom(func(pos RoomPosition) bool {
		got := inst.getRoom(pos)
		if got == nil {
			return false
		}
		for _, key := range keys {
			if got.Key() == key {
				return true
			}
		}
		return false
	})
}

// setRoomCell writes a raw room cell (nil clears it) at a
// grid position.
func setRoomCell(save map[string]any, floor, x, y int, cell map[string]any) {
	if save == nil {
		return
	}
	floors, _ := save["rooms"].([]any)
	if floor < 0 || floor >= len(floors) {
		return
	}
	xs, _ := floors[floor].([]any)
	if x < 0 || x >= len(xs) {
		return
	}
	ys, _ := xs[x].([]any)
	if y < 0 || y >= len(ys) {
		return
	}
	ys[y] = cell
}

// placeRoom builds a room at a position
// (Instance.Construction.js placeRoom).
func (inst *PlayerHouseInstance) placeRoom(pos RoomPosition, room *Room, rotation int) {
	if inst == nil || inst.house == nil || room == nil || !inst.isRoomPosition(pos) {
		return
	}
	SetRoomAt(inst.house.Save, pos.Floor, pos.X, pos.Y, room.Key, rotation&3)
}

// rotateRoom rotates a room, returning the new rotation
// (Instance.Construction.js rotateRoom).
func (inst *PlayerHouseInstance) rotateRoom(pos RoomPosition, rotation int) int {
	room := inst.getRoom(pos)
	if room == nil {
		return 0
	}
	newRotation := rotation & 3
	raw := room.Raw()
	raw["rotation"] = newRotation
	return newRotation
}

// canMoveRoom returns the refusal for moving a room, or ""
// (Instance.Construction.js canMoveRoom :390-408).
func (inst *PlayerHouseInstance) canMoveRoom(from, to RoomPosition, maxLevel int) any {
	room := inst.getRoom(from)
	if room == nil {
		return "There is no room there."
	}
	if !inst.isRoomPosition(to) {
		return "That room location is outside your house."
	}
	if inst.getRoom(to) != nil {
		return "There is already a room there."
	}
	if !inst.fitsHouseDimensions(to, maxLevel, &from) {
		return messageBox("Your house is already the maximum length.")
	}
	if from.Floor == 1 && inst.getRoom(RoomPosition{Floor: 2, X: from.X, Y: from.Y}) != nil {
		return messageBox("That room is supporting something else, so it can't be moved.")
	}
	def := plugin.tables.RoomByKey[room.Key()]
	if def == nil {
		return "That room is not known."
	}
	if def.Basement && to.Floor != 0 {
		return messageBox("That room can only go underground.")
	}
	if def.Outdoors && to.Floor != 1 {
		return messageBox("That room can only go on ground level.")
	}
	if to.Floor == 2 {
		if from.Floor == 1 && from.X == to.X && from.Y == to.Y {
			return messageBox("You can't move it above itself. It would fall down.")
		}
		below := inst.getRoom(RoomPosition{Floor: 1, X: to.X, Y: to.Y})
		if below == nil {
			return messageBox("You can't build a room that would have no room to support it.")
		}
		if belowDef := plugin.tables.RoomByKey[below.Key()]; belowDef != nil && belowDef.Outdoors {
			return messageBox("You can't put it above that room.")
		}
	}
	return nil
}

// moveRoom moves a room (Instance.Construction.js moveRoom).
func (inst *PlayerHouseInstance) moveRoom(from, to RoomPosition, rotation int, maxLevel int) bool {
	if inst.canMoveRoom(from, to, maxLevel) != nil {
		return false
	}
	room := inst.getRoom(from)
	if room == nil {
		return false
	}
	raw := room.Raw()
	raw["rotation"] = rotation & 3
	setRoomCell(inst.house.Save, to.Floor, to.X, to.Y, raw)
	inst.removeRoom(from)
	return true
}

// canRemoveRoom returns the refusal for removing a room, or
// "" (Instance.Construction.js canRemoveRoom :417-429). The
// storage check degrades: no storage content exists in the
// Go save model yet (Slice D), so nothing is ever stored.
func (inst *PlayerHouseInstance) canRemoveRoom(pos RoomPosition) any {
	room := inst.getRoom(pos)
	if room == nil {
		return "There is no room there."
	}
	if pos.Floor == 1 && inst.getRoom(RoomPosition{Floor: 2, X: pos.X, Y: pos.Y}) != nil {
		return messageBox("You can't remove a room that is supporting another room.")
	}
	if (room.Key() == "GARDEN" || room.Key() == "FORMAL_GARDEN") && hasExitPortal(room) && inst.getExitPortalCount() == 1 {
		return messageBox("Your house must have at least one exit portal.")
	}
	return nil
}

// removeRoom removes a room (Instance.Construction.js
// removeRoom).
func (inst *PlayerHouseInstance) removeRoom(pos RoomPosition) {
	if inst == nil || inst.house == nil || !inst.isRoomPosition(pos) {
		return
	}
	setRoomCell(inst.house.Save, pos.Floor, pos.X, pos.Y, nil)
}

// ---------------------------------------------------------------------------
// Doors (Instance.Construction.js :357-389, :690-760)
// ---------------------------------------------------------------------------

// templateDoorMask returns a room type's doorways (bit per
// edge: north 0, east 1, south 2, west 3) before rotation
// (Instance.Construction.js templateDoorMask :363-376):
// outdoors rooms have all four; otherwise each door-hotspot
// placement in the template marks its edge (localX==0 ->
// west 3, localY==7 -> north 0, localX==7 -> east 1, else
// south 2).
func (inst *PlayerHouseInstance) templateDoorMask(roomKey string) int {
	if plugin == nil || !plugin.tablesOK() {
		return 0
	}
	def := plugin.tables.RoomByKey[roomKey]
	if def == nil {
		return 0
	}
	if def.Outdoors {
		return 15
	}
	style := inst.styleIndex()
	if style < 0 || style >= len(plugin.tables.Styles) {
		return 0
	}
	mask := 0
	for _, object := range inst.templateObjectsForStyle(style) {
		if !plugin.tables.RoomDoorHotspotIDs[object.id] && !containsInt(plugin.tables.Styles[style].DoorHotspots, object.id) {
			continue
		}
		if object.sourceChunkX != def.SourceChunkX || object.sourceChunkY != def.SourceChunkY {
			continue
		}
		edge := 2
		switch {
		case object.localX == 0:
			edge = 3
		case object.localY == 7:
			edge = 0
		case object.localX == 7:
			edge = 1
		}
		mask |= 1 << edge
	}
	return mask
}

// getRoomDoorMask returns a built room's doorway mask
// (Instance.Construction.js getRoomDoorMask).
func (inst *PlayerHouseInstance) getRoomDoorMask(pos RoomPosition) int {
	room := inst.getRoom(pos)
	if room == nil {
		return 0
	}
	return inst.templateDoorMask(room.Key())
}

// getAdjacentDoorMask returns the doorway mask of the rooms
// adjacent to a position, from that position's point of view
// (Instance.Construction.js getAdjacentDoorMask :378-388).
func (inst *PlayerHouseInstance) getAdjacentDoorMask(pos RoomPosition) int {
	offsets := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	mask := 0
	for edge, offset := range offsets {
		adjacent := RoomPosition{Floor: pos.Floor, X: pos.X + offset[0], Y: pos.Y + offset[1]}
		room := inst.getRoom(adjacent)
		doors := inst.getRoomDoorMask(adjacent)
		rotated := 0
		if room != nil {
			rot := room.Rotation() & 3
			rotated = ((doors << rot) | (doors >> (4 - rot))) & 15
		}
		if rotated&(1<<((edge+2)&3)) != 0 {
			mask |= 1 << edge
		}
	}
	return mask
}

// getDoorTargetFromEdge returns the room position a doorway
// on an edge leads to (Instance.Construction.js
// getDoorTargetFromEdge :914-921).
func (inst *PlayerHouseInstance) getDoorTargetFromEdge(x, y, plane, localX, localY int) (RoomPosition, bool) {
	var target RoomPosition
	switch {
	case localX == 0:
		target = RoomPosition{Floor: plane, X: x - 1, Y: y}
	case localX == 7:
		target = RoomPosition{Floor: plane, X: x + 1, Y: y}
	case localY == 0:
		target = RoomPosition{Floor: plane, X: x, Y: y - 1}
	case localY == 7:
		target = RoomPosition{Floor: plane, X: x, Y: y + 1}
	default:
		return RoomPosition{}, false
	}
	if !inst.isRoomPosition(target) {
		return RoomPosition{}, false
	}
	return target, true
}

// getDoorTargetAtLocation returns the room position a door
// at a tile leads to (Instance.Construction.js
// getDoorTargetAtLocation :923-934).
func (inst *PlayerHouseInstance) getDoorTargetAtLocation(loc game.Location) (RoomPosition, bool) {
	relativeX := loc.X - inst.baseX()
	relativeY := loc.Y - inst.baseY()
	x := relativeX/8 - houseGridOffset
	y := relativeY/8 - houseGridOffset
	plane := loc.Z
	if inst.getRoom(RoomPosition{Floor: plane, X: x, Y: y}) == nil {
		return RoomPosition{}, false
	}
	return inst.getDoorTargetFromEdge(x, y, plane, relativeX&7, relativeY&7)
}

// getDoorTarget returns the room position a door tile leads
// to (Instance.Construction.js getDoorTarget).
func (inst *PlayerHouseInstance) getDoorTarget(loc game.Location) (RoomPosition, bool) {
	key := fmt.Sprintf("%d:%d:%d", loc.X, loc.Y, loc.Z)
	if target, ok := inst.doorTargets[key]; ok {
		return target, true
	}
	return inst.getDoorTargetAtLocation(loc)
}

// doorState is one visible door (Instance.Construction.js
// refreshDoors/drawDoor: origin, face, style, side, open,
// and the spawned object).
type doorState struct {
	origin game.Location
	face   int
	style  int
	side   int
	open   bool
	object *game.GameObject
}

// visibleDoors are the doors drawn for the house.
func (inst *PlayerHouseInstance) visibleDoors() []*doorState {
	if inst == nil {
		return nil
	}
	return inst.doors
}

// refreshDoors redraws the visible doors
// (Instance.Construction.js refreshDoors :690-720): none in
// building mode or with doorMode 2 (no doors); otherwise one
// pair per doorway between two indoor rooms (the pair is
// kept once, from the room with the smaller x, then y).
func (inst *PlayerHouseInstance) refreshDoors(p *game.Player) {
	inst.clearDoors()
	if inst == nil || inst.destroyed() || inst.buildingMode {
		return
	}
	if inst.house == nil || numInt(inst.house.Save["doorMode"]) == 2 {
		return
	}
	if plugin == nil || !plugin.tablesOK() {
		return
	}
	style := inst.styleIndex()
	for plane := 0; plane < 3; plane++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				pos := RoomPosition{Floor: plane, X: x, Y: y}
				room := inst.getRoom(pos)
				def := roomDef(room)
				if room == nil || def == nil || def.Outdoors {
					continue
				}
				for _, hotspot := range inst.templateObjectsForStyle(style) {
					if !containsInt(plugin.tables.Styles[style].DoorHotspots, hotspot.id) {
						continue
					}
					if hotspot.sourceChunkX != def.SourceChunkX || hotspot.sourceChunkY != def.SourceChunkY {
						continue
					}
					localX, localY := rotateHotspot(hotspot.localX, hotspot.localY, room.Rotation())
					neighbor, ok := inst.getDoorTargetFromEdge(x, y, plane, localX, localY)
					var other *RoomSave
					if ok {
						other = inst.getRoom(neighbor)
					}
					otherDef := roomDef(other)
					if other != nil && otherDef != nil && !otherDef.Outdoors && (neighbor.X < x || neighbor.Y < y) {
						continue
					}
					origin := game.Location{
						X: inst.baseX() + (houseGridOffset+x)*8 + localX,
						Y: inst.baseY() + (houseGridOffset+y)*8 + localY,
						Z: plane,
					}
					side := indexOfInt(plugin.tables.Styles[style].DoorHotspots, hotspot.id)
					door := &doorState{
						origin: origin,
						face:   (hotspot.face + room.Rotation()) & 3,
						style:  style,
						side:   side,
						open:   numInt(inst.house.Save["doorMode"]) == 1,
					}
					inst.doors = append(inst.doors, door)
					inst.drawDoor(door)
				}
			}
		}
	}
}

// drawDoor spawns a door's loc, offset and turned when open
// (Instance.Construction.js drawDoor :722-732).
func (inst *PlayerHouseInstance) drawDoor(door *doorState) {
	if door == nil || plugin == nil || !plugin.tablesOK() {
		return
	}
	style := plugin.tables.Styles[door.style]
	offsets := [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}
	dx, dy := 0, 0
	if door.open {
		dx, dy = offsets[door.face][0], offsets[door.face][1]
	}
	face := door.face
	if door.open {
		turn := 1
		if door.side != 0 {
			turn = 3
		}
		face = (door.face + turn) & 3
	}
	idIndex := door.side
	if door.open {
		idIndex += 2
	}
	if idIndex < 0 || idIndex >= len(style.Doors) {
		return
	}
	loc := game.Location{X: door.origin.X + dx, Y: door.origin.Y + dy, Z: door.origin.Z}
	door.object = inst.registerHouseObject(style.Doors[idIndex], loc, 0, face, true)
}

// toggleDoor flips a door pair open/closed
// (Instance.Construction.js toggleDoor :734-758).
func (inst *PlayerHouseInstance) toggleDoor(id int, loc game.Location) bool {
	var clicked *doorState
	for _, door := range inst.doors {
		if door.object != nil && door.object.ID() == id && door.object.Location() == loc {
			clicked = door
			break
		}
	}
	if clicked == nil {
		return false
	}
	open := !clicked.open
	for _, door := range inst.doors {
		if door.face != clicked.face || door.style != clicked.style || door.origin.Z != clicked.origin.Z {
			continue
		}
		if absInt(door.origin.X-clicked.origin.X)+absInt(door.origin.Y-clicked.origin.Y) > 1 {
			continue
		}
		inst.detachObject(door.object)
		door.object = nil
		door.open = open
		inst.drawDoor(door)
	}
	return true
}

// setBuildingMode sets the instance's building mode
// (Instance.Construction.js, House.Construction.js
// toggleBuildingMode).
func (inst *PlayerHouseInstance) setBuildingMode(buildingMode bool) {
	if inst == nil {
		return
	}
	inst.buildingMode = buildingMode
	if inst.house != nil {
		inst.house.BuildingMode = buildingMode
	}
	inst.rebuild()
}

// ---------------------------------------------------------------------------
// Template objects (Instance.Construction.js getTemplateObjects
// :964-1005)
// ---------------------------------------------------------------------------

// templateObjectsForStyle returns the template locs a house
// cares about for a style, cached per instance
// (Instance.Construction.js getTemplateObjects): the regions
// of every room template plus the floor/blank/roof chunks,
// filtered to the style's plane, door hotspots, style door
// hotspots, the dynamic window, hotspot locs, and "Build"
// actions.
func (inst *PlayerHouseInstance) templateObjectsForStyle(style int) []templateObject {
	if inst == nil {
		return nil
	}
	if cached, ok := inst.templateCache[style]; ok {
		return cached
	}
	objects := []templateObject{}
	if plugin == nil || !plugin.tablesOK() || style < 0 || style >= len(plugin.tables.Styles) {
		return objects
	}
	chunkOffset := (style / 4) * 8
	regions := map[int]bool{}
	addChunk := func(chunk ChunkCoord) {
		regionID := ((chunk.SourceChunkX+chunkOffset)>>3)<<8 | (chunk.SourceChunkY >> 3)
		regions[regionID] = true
	}
	for _, room := range plugin.tables.Rooms {
		addChunk(ChunkCoord{SourceChunkX: room.SourceChunkX, SourceChunkY: room.SourceChunkY})
	}
	for _, chunk := range []ChunkCoord{
		templateChunksDoc.GroundFloor, templateChunksDoc.BasementFloor, templateChunksDoc.Blank,
		templateChunksDoc.RoofStraight, templateChunksDoc.RoofThreeWay, templateChunksDoc.RoofFourWay,
	} {
		addChunk(chunk)
	}
	defs := plugin.tables.defs
	for regionID := range regions {
		region := game.GetTemplateRegion(regionID)
		if region == nil {
			continue
		}
		for _, locs := range region.Chunks {
			for _, loc := range locs {
				if loc.Plane != style%4 {
					continue
				}
				if !plugin.tables.RoomDoorHotspotIDs[loc.ID] &&
					!containsInt(plugin.tables.Styles[style].DoorHotspots, loc.ID) &&
					loc.ID != plugin.extraIDs().dynamicWindow &&
					plugin.tables.HotspotByObjectID[loc.ID] == nil &&
					!hasBuildAction(defs, loc.ID) {
					continue
				}
				objects = append(objects, templateObject{
					id:           loc.ID,
					sourceChunkX: (regionID>>8)*8 + (loc.LocalX >> 3) - chunkOffset,
					sourceChunkY: (regionID&0xff)*8 + (loc.LocalY >> 3),
					localX:       loc.LocalX & 7,
					localY:       loc.LocalY & 7,
					typ:          loc.Type,
					face:         loc.Face,
				})
			}
		}
	}
	if inst.templateCache == nil {
		inst.templateCache = map[int][]templateObject{}
	}
	inst.templateCache[style] = objects
	return objects
}

// hasBuildAction reports whether a loc's definition has a
// "Build" action (Instance.Construction.js getTemplateObjects
// filter).
func hasBuildAction(defs *cache.CacheDefinitions, id int) bool {
	if defs == nil {
		return false
	}
	def := defs.GetObject(id)
	if def == nil {
		return false
	}
	for _, action := range def.Actions {
		if action == "Build" {
			return true
		}
	}
	return false
}

// isTemplateHotspot reports whether a loc id is a template
// hotspot: a door hotspot, a style door hotspot, a hotspot
// loc, or a "Build"-action loc
// (Instance.Construction.js isTemplateHotspot).
func (inst *PlayerHouseInstance) isTemplateHotspot(id int) bool {
	if plugin == nil || !plugin.tablesOK() {
		return false
	}
	style := inst.styleIndex()
	return plugin.tables.RoomDoorHotspotIDs[id] ||
		containsInt(plugin.tables.Styles[style].DoorHotspots, id) ||
		plugin.tables.HotspotByObjectID[id] != nil ||
		hasBuildAction(plugin.tables.defs, id)
}

// getTemplateObjects returns the template objects at a tile
// (Instance.Construction.js getTemplateObjects, the
// instance's view: the TIA's own placed locs).
func (inst *PlayerHouseInstance) getTemplateObjects(loc game.Location) []*game.GameObject {
	if inst == nil || inst.tia == nil {
		return nil
	}
	return inst.tia.GetTemplateObjects(loc)
}

// ---------------------------------------------------------------------------
// Furniture (Instance.Construction.js :182-320, :740-860)
// ---------------------------------------------------------------------------

// roomDef returns the room definition for a room cell, or nil.
func roomDef(room *RoomSave) *Room {
	if room == nil || plugin == nil || !plugin.tablesOK() {
		return nil
	}
	return plugin.tables.RoomByKey[room.Key()]
}

// rotatedFootprint returns the rotated footprint origin of a
// loc (Instance.Construction.js rotatedFootprint :951-959):
// the footprint turns with the loc's face and again with the
// room rotation.
func (inst *PlayerHouseInstance) rotatedFootprint(x, y, id, face, rotation int) (int, int) {
	width, height := 1, 1
	if plugin != nil && plugin.tablesOK() && plugin.tables.defs != nil {
		if def := plugin.tables.defs.GetObject(id); def != nil {
			width, height = def.SizeX, def.SizeY
		}
	}
	if face&1 != 0 {
		width, height = height, width
	}
	originX, originY := rotateHotspot(x, y, rotation)
	oppositeX, oppositeY := rotateHotspot(x+width-1, y+height-1, rotation)
	if oppositeX < originX {
		originX = oppositeX
	}
	if oppositeY < originY {
		originY = oppositeY
	}
	return originX, originY
}

// hotspotPlacements returns every template placement of a
// hotspot in a room type (Instance.Construction.js
// hotspotPlacements :235-241).
func (inst *PlayerHouseInstance) hotspotPlacements(roomKey, hotspotKey string) []templateObject {
	if plugin == nil || !plugin.tablesOK() {
		return nil
	}
	room := plugin.tables.RoomByKey[roomKey]
	if room == nil {
		return nil
	}
	var out []templateObject
	for _, object := range inst.templateObjectsForStyle(inst.styleIndex()) {
		if object.sourceChunkX != room.SourceChunkX || object.sourceChunkY != room.SourceChunkY {
			continue
		}
		if hotspot := plugin.tables.HotspotIn(roomKey, object.id); hotspot != nil && hotspot.Key == hotspotKey {
			out = append(out, object)
		}
	}
	return out
}

// furnitureObjectID returns the loc a placement of saved
// furniture draws: the buildable's loc for the placement's
// hotspot variant, or -1 where it draws nothing
// (Instance.Construction.js furnitureObjectId :792-797).
func (inst *PlayerHouseInstance) furnitureObjectID(room *RoomSave, hotspotKey string, buildable *Buildable, sourceObjectID int) int {
	if buildable == nil {
		return -1
	}
	hotspot := plugin.tables.HotspotByKey[hotspotKey]
	if hotspot == nil && room != nil {
		hotspot = plugin.tables.HotspotIn(room.Key(), sourceObjectID)
	}
	variant := -1
	if hotspot != nil {
		variant = indexOfInt(hotspot.ObjectIDs, sourceObjectID)
	}
	if variant >= 0 && variant < len(buildable.ObjectIDs) {
		return buildable.ObjectIDs[variant]
	}
	for _, id := range buildable.ObjectIDs {
		if id >= 0 {
			return id
		}
	}
	return -1
}

// furnishedWithoutLoc reports whether a template hotspot
// placement is furnished by a piece that draws no loc there
// (Instance.Construction.js furnishedWithoutLoc :799-803).
func (inst *PlayerHouseInstance) furnishedWithoutLoc(room *RoomSave, hotspot templateObject) bool {
	if room == nil || plugin == nil || !plugin.tablesOK() {
		return false
	}
	hotspotDef := plugin.tables.HotspotIn(room.Key(), hotspot.id)
	if hotspotDef == nil {
		return false
	}
	buildableKey := room.Furniture(hotspotDef.Key)
	if buildableKey == "" {
		return false
	}
	buildable := plugin.tables.BuildableByKey[buildableKey]
	return buildable != nil && inst.furnitureObjectID(room, hotspotDef.Key, buildable, hotspot.id) < 0
}

// getFurnitureTarget resolves a hotspot click to a build
// (Instance.Construction.js getFurnitureTarget :187-213).
func (inst *PlayerHouseInstance) getFurnitureTarget(loc game.Location, sourceObjectID int) *furnitureTarget {
	pos, ok := inst.getRoomPositionAt(loc)
	if !ok {
		return nil
	}
	room := inst.getRoom(pos)
	if room == nil {
		return nil
	}
	def := roomDef(room)
	if def == nil {
		return nil
	}
	hotspot := plugin.tables.HotspotIn(room.Key(), sourceObjectID)
	if hotspot == nil {
		return nil
	}
	for _, placement := range inst.templateObjectsForStyle(inst.styleIndex()) {
		if placement.id != sourceObjectID || placement.sourceChunkX != def.SourceChunkX || placement.sourceChunkY != def.SourceChunkY {
			continue
		}
		localX, localY := inst.rotatedFootprint(placement.localX, placement.localY, placement.id, placement.face, room.Rotation())
		if localX != (loc.X-inst.baseX())&7 || localY != (loc.Y-inst.baseY())&7 {
			continue
		}
		return &furnitureTarget{
			position:       pos,
			hotspotKey:     hotspot.Key,
			sourceObjectID: sourceObjectID,
			localX:         placement.localX,
			localY:         placement.localY,
			typ:            placement.typ,
			face:           placement.face,
		}
	}
	return nil
}

// getFurnitureAt returns the saved furniture at a tile
// (Instance.Construction.js getFurnitureAt :215-227).
func (inst *PlayerHouseInstance) getFurnitureAt(loc game.Location, objectID, typ int) *furniturePlacement {
	pos, ok := inst.getRoomPositionAt(loc)
	if !ok {
		return nil
	}
	room := inst.getRoom(pos)
	if room == nil {
		return nil
	}
	for hotspotKey, buildableKey := range room.FurnitureMap() {
		buildable := plugin.tables.BuildableByKey[buildableKey]
		if buildable == nil {
			continue
		}
		for _, placement := range inst.hotspotPlacements(room.Key(), hotspotKey) {
			localX, localY := inst.rotatedFootprint(placement.localX, placement.localY, placement.id, placement.face, room.Rotation())
			if localX != (loc.X-inst.baseX())&7 || localY != (loc.Y-inst.baseY())&7 {
				continue
			}
			if !containsInt(buildable.ObjectIDs, objectID) {
				continue
			}
			return &furniturePlacement{
				position:       pos,
				hotspotKey:     hotspotKey,
				buildableKey:   buildableKey,
				sourceObjectID: placement.id,
				localX:         placement.localX,
				localY:         placement.localY,
				typ:            typ,
				face:           placement.face,
			}
		}
	}
	return nil
}

// getFurnitureAtTarget returns the saved furniture for a
// target (Instance.Construction.js getFurnitureAtTarget).
func (inst *PlayerHouseInstance) getFurnitureAtTarget(target *furnitureTarget) *furniturePlacement {
	if target == nil {
		return nil
	}
	room := inst.getRoom(target.position)
	if room == nil {
		return nil
	}
	buildableKey := room.Furniture(target.hotspotKey)
	if buildableKey == "" {
		return nil
	}
	return &furniturePlacement{
		position:       target.position,
		hotspotKey:     target.hotspotKey,
		buildableKey:   buildableKey,
		sourceObjectID: target.sourceObjectID,
		localX:         target.localX,
		localY:         target.localY,
		typ:            target.typ,
		face:           target.face,
	}
}

// setFurniture saves a buildable on a hotspot
// (Instance.Construction.js setFurniture :244-268): the
// buildable's savesAs key is what is saved, and every
// placement of the hotspot is furnished. The Go save model
// records one buildable per hotspot, so the placement loop
// collapses to the single record.
func (inst *PlayerHouseInstance) setFurniture(target *furnitureTarget, buildable *Buildable) {
	if target == nil || buildable == nil {
		return
	}
	room := inst.getRoom(target.position)
	if room == nil {
		return
	}
	savedKey := buildable.SavesAs
	if savedKey == "" {
		savedKey = buildable.Key
	}
	room.SetFurniture(target.hotspotKey, savedKey)
}

// removeFurniture clears a hotspot's furniture
// (Instance.Construction.js removeFurniture :270-280).
func (inst *PlayerHouseInstance) removeFurniture(target *furnitureTarget) {
	if target == nil {
		return
	}
	room := inst.getRoom(target.position)
	if room == nil {
		return
	}
	room.SetFurniture(target.hotspotKey, "")
}

// canRemoveFurniture reports whether a piece may be removed
// (Instance.Construction.js canRemoveFurniture :270-280):
// the last exit portal may not go.
func (inst *PlayerHouseInstance) canRemoveFurniture(target *furnitureTarget) bool {
	if target == nil {
		return false
	}
	placement := inst.getFurnitureAtTarget(target)
	if placement == nil || placement.buildableKey != "EXIT_PORTAL" {
		return true
	}
	return inst.getExitPortalCount() > 1
}

// furnitureEntries returns every built piece with its room
// position and the world tile its placement draws on
// (Instance.Construction.js furnitureEntries :810-830).
func (inst *PlayerHouseInstance) furnitureEntries() []furniturePlacement {
	var entries []furniturePlacement
	if inst == nil || inst.house == nil || plugin == nil || !plugin.tablesOK() {
		return entries
	}
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				pos := RoomPosition{Floor: floor, X: x, Y: y}
				room := inst.getRoom(pos)
				if room == nil {
					continue
				}
				for hotspotKey, buildableKey := range room.FurnitureMap() {
					buildable := plugin.tables.BuildableByKey[buildableKey]
					if buildable == nil {
						continue
					}
					for _, placement := range inst.hotspotPlacements(room.Key(), hotspotKey) {
						objectID := inst.furnitureObjectID(room, hotspotKey, buildable, placement.id)
						if objectID < 0 {
							continue
						}
						localX, localY := inst.rotatedFootprint(placement.localX, placement.localY, placement.id, placement.face, room.Rotation())
						entries = append(entries, furniturePlacement{
							position:       pos,
							hotspotKey:     hotspotKey,
							buildableKey:   buildableKey,
							sourceObjectID: placement.id,
							localX:         localX,
							localY:         localY,
							typ:            placement.typ,
							face:           (placement.face + room.Rotation()) & 3,
						})
					}
				}
			}
		}
	}
	return entries
}

// hotspotTiles returns where each template hotspot of the
// room at a position lands (Instance.Construction.js
// hotspotTiles :536-562).
func (inst *PlayerHouseInstance) hotspotTiles(pos RoomPosition) []templateObject {
	room := inst.getRoom(pos)
	def := roomDef(room)
	if room == nil || def == nil {
		return nil
	}
	var out []templateObject
	for _, hotspot := range inst.templateObjectsForStyle(inst.styleIndex()) {
		if hotspot.sourceChunkX != def.SourceChunkX || hotspot.sourceChunkY != def.SourceChunkY {
			continue
		}
		out = append(out, hotspot)
	}
	return out
}

// previewObjects returns the preview locs for a room picked
// at a door (Instance.Construction.js previewObjects
// :565-591): doorways show as the preview wall (shape 0,
// facing their edge: west 0, north 1, east 2, south 3) and
// furniture spaces as their hotspot locs, turned with the
// room. Floor spaces (type 22) are not shown.
func (inst *PlayerHouseInstance) previewObjects(roomKey string, pos RoomPosition, rotation int) []*game.GameObject {
	def := plugin.tables.RoomByKey[roomKey]
	if def == nil || plugin == nil || !plugin.tablesOK() {
		return nil
	}
	style := inst.styleIndex()
	doorIDs := plugin.tables.Styles[style].DoorHotspots
	corner := inst.roomCorner(pos)
	var out []*game.GameObject
	for _, hotspot := range inst.templateObjectsForStyle(style) {
		if hotspot.sourceChunkX != def.SourceChunkX || hotspot.sourceChunkY != def.SourceChunkY || hotspot.typ == 22 {
			continue
		}
		localX, localY := inst.rotatedFootprint(hotspot.localX, hotspot.localY, hotspot.id, hotspot.face, rotation)
		loc := game.Location{X: corner.X + localX, Y: corner.Y + localY, Z: pos.Floor}
		isDoor := plugin.tables.RoomDoorHotspotIDs[hotspot.id] || containsInt(doorIDs, hotspot.id)
		if !isDoor && plugin.tables.HotspotIn(roomKey, hotspot.id) == nil {
			continue
		}
		if !isDoor {
			out = append(out, game.NewGameObject(hotspot.id, loc, hotspot.typ, (hotspot.face+rotation)&3, nil))
			continue
		}
		edge := 3
		switch {
		case localX == 0:
			edge = 0
		case localY == 7:
			edge = 1
		case localX == 7:
			edge = 2
		}
		out = append(out, game.NewGameObject(plugin.extraIDs().previewWall, loc, 0, edge, nil))
	}
	return out
}

// ---------------------------------------------------------------------------
// Refresh (Instance.Construction.js :600-690, :760-810)
// ---------------------------------------------------------------------------

// refreshHotspots redraws the hotspot ghosts and door targets
// for a player (Instance.Construction.js refreshHotspots
// :600-660): the dynamic window becomes the style's wall
// (indoors neighbour) or window; in normal mode — or where a
// piece draws no loc — the template ghost is removed from
// the client (encodeLocDel); in building mode the door
// hotspots become clickable door targets.
func (inst *PlayerHouseInstance) refreshHotspots(p *game.Player) {
	if inst == nil || inst.destroyed() || p == nil || plugin == nil || !plugin.tablesOK() {
		return
	}
	inst.clearHotspots()
	inst.doorTargets = map[string]RoomPosition{}
	buildingMode := inst.buildingMode
	for plane := 0; plane < 3; plane++ {
		for x := 0; x < houseGridSize; x++ {
			for y := 0; y < houseGridSize; y++ {
				pos := RoomPosition{Floor: plane, X: x, Y: y}
				room := inst.getRoom(pos)
				def := roomDef(room)
				if room == nil || def == nil {
					continue
				}
				for _, hotspot := range inst.templateObjectsForStyle(inst.styleIndex()) {
					if hotspot.sourceChunkX != def.SourceChunkX || hotspot.sourceChunkY != def.SourceChunkY {
						continue
					}
					localX, localY := inst.rotatedFootprint(hotspot.localX, hotspot.localY, hotspot.id, hotspot.face, room.Rotation())
					worldX := inst.baseX() + (houseGridOffset+x)*8 + localX
					worldY := inst.baseY() + (houseGridOffset+y)*8 + localY
					if hotspot.id == plugin.extraIDs().dynamicWindow {
						adjacent, ok := inst.getDoorTargetFromEdge(x, y, plane, localX, localY)
						neighbour := (*RoomSave)(nil)
						if ok {
							neighbour = inst.getRoom(adjacent)
						}
						neighbourDef := roomDef(neighbour)
						indoors := neighbour != nil && neighbourDef != nil && !neighbourDef.Outdoors
						style := plugin.tables.Styles[inst.styleIndex()]
						id := style.Window
						if indoors {
							id = style.Wall
						}
						sendLocAdd(p, id, game.Location{X: worldX, Y: worldY, Z: plane}, hotspot.typ, (hotspot.face+room.Rotation())&3)
						continue
					}
					if !buildingMode || inst.furnishedWithoutLoc(room, hotspot) {
						// Templates contain ghosts even when
						// building mode is off: remove them
						// before replaying built furniture at
						// the same tiles.
						sendLocDel(p, game.Location{X: worldX, Y: worldY, Z: plane}, hotspot.typ, (hotspot.face+room.Rotation())&3)
						continue
					}
					if !plugin.tables.RoomDoorHotspotIDs[hotspot.id] && !containsInt(plugin.tables.Styles[inst.styleIndex()].DoorHotspots, hotspot.id) {
						// A build hotspot, not a door: register
						// the ghost so clicks resolve. The
						// hotspotObjects comment promises ghosts
						// are registered in building mode; without
						// registration the click lookup misses
						// ("@red@Object with id ... does not
						// exist.") and no build menu can ever open
						// (live-found in Phase 60 verification:
						// the garden BIG_TREE ghost 15362 was
						// unclickable). The template already draws
						// the ghost, so no loc add is sent here —
						// registration only makes it clickable.
						// But never register a ghost for a hotspot
						// that already has furniture: the built
						// piece stands on the same tile, and
						// registering the ghost evicts it from the
						// object registry (same type, area and
						// owner), so the built piece — e.g. the
						// exit portal, or a chair to remove —
						// becomes unclickable (live-found: the
						// built chair 6752 vanished from Find).
						if def := plugin.tables.HotspotIn(room.Key(), hotspot.id); def != nil && room.Furniture(def.Key) != "" {
							continue
						}
						loc := game.Location{X: worldX, Y: worldY, Z: plane}
						obj := game.NewGameObject(hotspot.id, loc, hotspot.typ, (hotspot.face+room.Rotation())&3, nil)
						inst.hotspotObjects = append(inst.hotspotObjects, obj)
						inst.registerObject(obj)
						continue
					}
					target, ok := inst.getDoorTargetFromEdge(x, y, plane, localX, localY)
					if !ok {
						continue
					}
					loc := game.Location{X: worldX, Y: worldY, Z: plane}
					inst.doorTargets[fmt.Sprintf("%d:%d:%d", loc.X, loc.Y, loc.Z)] = target
					obj := game.NewGameObject(hotspot.id, loc, hotspot.typ, (hotspot.face+room.Rotation())&3, nil)
					inst.hotspotObjects = append(inst.hotspotObjects, obj)
					inst.registerObject(obj)
				}
			}
		}
	}
}

// refreshFurniture redraws the built furniture for a player
// (Instance.Construction.js refreshFurniture :760-810): the
// extra objects first, then every built piece (spawned once
// and shared — the first player to need them builds them).
func (inst *PlayerHouseInstance) refreshFurniture(p *game.Player) {
	if inst == nil || inst.destroyed() || p == nil {
		return
	}
	for _, obj := range inst.extraObjects {
		sendLocAdd(p, obj.ID(), obj.Location(), obj.Type(), obj.Face())
	}
	if len(inst.furnitureObjects) > 0 {
		for _, obj := range inst.furnitureObjects {
			sendLocAdd(p, obj.ID(), obj.Location(), obj.Type(), obj.Face())
		}
		return
	}
	for _, entry := range inst.furnitureEntries() {
		room := inst.getRoom(entry.position)
		if room == nil {
			continue
		}
		buildable := plugin.tables.BuildableByKey[entry.buildableKey]
		if buildable == nil {
			continue
		}
		objectID := inst.furnitureObjectID(room, entry.hotspotKey, buildable, entry.sourceObjectID)
		if objectID < 0 {
			continue
		}
		corner := inst.roomCorner(entry.position)
		loc := game.Location{X: corner.X + entry.localX, Y: corner.Y + entry.localY, Z: entry.position.Floor}
		obj := inst.registerHouseObject(objectID, loc, entry.typ, entry.face, true)
		inst.furnitureObjects = append(inst.furnitureObjects, obj)
	}
}

// clearFurniture deregisters and drops the spawned furniture
// (Instance.Construction.js clearFurniture).
func (inst *PlayerHouseInstance) clearFurniture() {
	if inst == nil {
		return
	}
	for _, obj := range inst.furnitureObjects {
		inst.detachObject(obj)
	}
	inst.furnitureObjects = nil
}

// clearDoors deregisters and drops the visible doors.
func (inst *PlayerHouseInstance) clearDoors() {
	if inst == nil {
		return
	}
	for _, door := range inst.doors {
		if door.object != nil {
			inst.detachObject(door.object)
			door.object = nil
		}
	}
	inst.doors = nil
}

// clearHotspots deregisters and drops the hotspot ghosts.
func (inst *PlayerHouseInstance) clearHotspots() {
	if inst == nil {
		return
	}
	for _, obj := range inst.hotspotObjects {
		inst.detachObject(obj)
	}
	inst.hotspotObjects = nil
}

// addExtraObject adds an additional loc to the house
// (Instance.Construction.js addExtraObject).
func (inst *PlayerHouseInstance) addExtraObject(obj *game.GameObject) {
	if inst == nil || obj == nil {
		return
	}
	inst.extraObjects = append(inst.extraObjects, obj)
	inst.registerObject(obj)
}

// removeExtraObject removes an additional loc
// (Instance.Construction.js removeExtraObject).
func (inst *PlayerHouseInstance) removeExtraObject(obj *game.GameObject) {
	if inst == nil || obj == nil {
		return
	}
	inst.detachObject(obj)
	for i, extra := range inst.extraObjects {
		if extra == obj {
			inst.extraObjects = append(inst.extraObjects[:i], inst.extraObjects[i+1:]...)
			break
		}
	}
}

// hideFurniture hides the built furniture from a player
// (Instance.Construction.js hideFurniture).
func (inst *PlayerHouseInstance) hideFurniture(p *game.Player) {
	if inst == nil || p == nil {
		return
	}
	for _, obj := range inst.furnitureObjects {
		sendLocDel(p, obj.Location(), obj.Type(), obj.Face())
	}
}

// showFurniture shows the built furniture to a player
// (Instance.Construction.js showFurniture).
func (inst *PlayerHouseInstance) showFurniture(p *game.Player) {
	if inst == nil || p == nil {
		return
	}
	for _, obj := range inst.furnitureObjects {
		sendLocAdd(p, obj.ID(), obj.Location(), obj.Type(), obj.Face())
	}
}

// redrawFurniture hides then shows the furniture to a player
// (Instance.Construction.js redrawFurniture).
func (inst *PlayerHouseInstance) redrawFurniture(p *game.Player) {
	inst.hideFurniture(p)
	inst.showFurniture(p)
}

// ---------------------------------------------------------------------------
// Object registration (the click-resolution design, see
// house.go's note and PHASE60_PLAN.md §2)
// ---------------------------------------------------------------------------

// registerHouseObject spawns a house loc: built with a nil
// private area (so the object registry's tile map — and
// therefore click resolution — sees it), attached to the
// instance (so it is destroyed with it), registered in the
// world registry (so clicks resolve and deltas reach
// players in the scene), and clipped on the instance grid
// when `clip` is set. The registry's own mapAdd also writes
// the loc's clipping onto the region grid (its area is nil);
// instance tiles live outside every loaded region, so that
// write is inert — the instance-grid clipping below is the
// one that matters.
func (inst *PlayerHouseInstance) registerHouseObject(id int, loc game.Location, typ, face int, clip bool) *game.GameObject {
	obj := game.NewGameObject(id, loc, typ, face, nil)
	inst.registerObject(obj)
	if clip && plugin != nil && plugin.regions != nil {
		plugin.regions.AddObjectClippingInArea(game.ObjectPlacement{
			ID: id, X: loc.X, Y: loc.Y, Level: loc.Z, Type: typ, Direction: face,
		}, inst.tia.PrivateArea)
	}
	return obj
}

// registerObject attaches an object to the instance and
// registers it in the world registry.
func (inst *PlayerHouseInstance) registerObject(obj *game.GameObject) {
	if inst == nil || obj == nil {
		return
	}
	inst.tia.AttachObject(obj)
	if plugin != nil && plugin.objects != nil {
		plugin.objects.Register(obj, true)
	}
}

// detachObject deregisters an object from the world registry,
// lifts its instance-grid clipping, and detaches it from the
// instance.
func (inst *PlayerHouseInstance) detachObject(obj *game.GameObject) {
	if inst == nil || obj == nil {
		return
	}
	if plugin != nil && plugin.objects != nil {
		plugin.objects.Deregister(obj, true)
	}
	if plugin != nil && plugin.regions != nil {
		plugin.regions.RemoveObjectClippingInArea(game.ObjectPlacement{
			ID: obj.ID(), X: obj.Location().X, Y: obj.Location().Y, Level: obj.Location().Z, Type: obj.Type(), Direction: obj.Face(),
		}, inst.tia.PrivateArea)
	}
	inst.tia.DetachObject(obj)
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func containsInt(list []int, value int) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func indexOfInt(list []int, value int) int {
	for i, item := range list {
		if item == value {
			return i
		}
	}
	return -1
}

func absInt(n int) int {
	if n < 0 {
		return -1 * n
	}
	return n
}
