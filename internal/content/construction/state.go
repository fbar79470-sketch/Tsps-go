package construction

import (
	"osrs-go-server/internal/game"
)

// House state: the per-player house save and the active-house
// registry (PHASE60_PLAN.md §4.1/§4.2 Slice A).
//
// The house save (construction:house) MUST be a map[string]any,
// never a Go struct: the persist layer rejects structs
// (persist/attributes.go: validateAttributeValue) and decodes
// loaded saves as map[string]any with float64 numbers — the
// farming precedent (internal/content/farming/farming.go).
// Numbers are stored as int in memory and read back through
// numInt, which tolerates both shapes.

// HOUSE_ATTRIBUTE is the persisted house-save attribute key
// (StorageState.Construction.js:3).
const HOUSE_ATTRIBUTE = "construction:house"

// DECORATIONS_ATTRIBUTE is the persisted holiday-decorations
// attribute key (StorageState.Construction.js:5).
const DECORATIONS_ATTRIBUTE = "construction:holiday-decorations"

// defaultHouse returns the default house save
// (StorageState.Construction.js createDefaultHouseSave /
// defaultHouse): a rooms grid [3][8][8] with the ground floor
// (rooms[1]) holding GARDEN at (4,4) with furniture
// {CENTERPIECE: "EXIT_PORTAL"} and PARLOUR at (4,5), plus
// owned: false and defaultBuildingMode: false.
func defaultHouse() map[string]any {
	rooms := make([]any, 3)
	for floor := range rooms {
		grid := make([]any, 8)
		for x := range grid {
			row := make([]any, 8)
			grid[x] = row
		}
		rooms[floor] = grid
	}
	ground := rooms[1].([]any)
	ground[4].([]any)[4] = map[string]any{
		"roomKey":   "GARDEN",
		"rotation":  0,
		"furniture": map[string]any{"CENTERPIECE": "EXIT_PORTAL"},
	}
	ground[4].([]any)[5] = map[string]any{
		"roomKey":   "PARLOUR",
		"rotation":  0,
		"furniture": map[string]any{},
	}
	return map[string]any{
		"rooms":               rooms,
		"owned":               false,
		"defaultBuildingMode": false,
	}
}

// createDefaultHouseSave returns the rooms grid alone
// (StorageState.Construction.js createDefaultHouseSave).
func createDefaultHouseSave() map[string]any {
	return map[string]any{"rooms": defaultHouse()["rooms"]}
}

// houseSaveFor returns the player's house save map, creating
// and storing the default when absent or malformed. The
// returned map is the live persisted value: mutating it
// mutates the save.
func houseSaveFor(p *game.Player) map[string]any {
	if p == nil {
		return nil
	}
	if raw := p.GetAttribute(HOUSE_ATTRIBUTE); raw != nil {
		if save, ok := raw.(map[string]any); ok && save != nil {
			if _, ok := save["rooms"].([]any); ok {
				return save
			}
		}
	}
	save := defaultHouse()
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	return save
}

// RoomAt returns the room cell at (floor, x, y) of a house save
// as a RoomSave, or nil when the cell is empty or out of range.
// The grid is [floor][x][y] (StorageState.Construction.js:
// rooms[1][4][4] is the ground-floor garden).
func RoomAt(save map[string]any, floor, x, y int) *RoomSave {
	if save == nil {
		return nil
	}
	floors, _ := save["rooms"].([]any)
	if floor < 0 || floor >= len(floors) {
		return nil
	}
	xs, _ := floors[floor].([]any)
	if x < 0 || x >= len(xs) {
		return nil
	}
	ys, _ := xs[x].([]any)
	if y < 0 || y >= len(ys) {
		return nil
	}
	cell, _ := ys[y].(map[string]any)
	if cell == nil {
		return nil
	}
	return &RoomSave{m: cell}
}

// SetRoomAt places a room cell at (floor, x, y) of a house save
// and returns it as a RoomSave, or nil when out of range.
func SetRoomAt(save map[string]any, floor, x, y int, roomKey string, rotation int) *RoomSave {
	if save == nil {
		return nil
	}
	floors, _ := save["rooms"].([]any)
	if floor < 0 || floor >= len(floors) {
		return nil
	}
	xs, _ := floors[floor].([]any)
	if x < 0 || x >= len(xs) {
		return nil
	}
	ys, _ := xs[x].([]any)
	if y < 0 || y >= len(ys) {
		return nil
	}
	cell := map[string]any{
		"roomKey":   roomKey,
		"rotation":  rotation,
		"furniture": map[string]any{},
	}
	ys[y] = cell
	return &RoomSave{m: cell}
}

// House methods over the save map.

// Owned reports whether the house is owned (the save's owned
// flag; a fresh default house is unowned).
func (h *House) Owned() bool {
	if h == nil || h.Save == nil {
		return false
	}
	owned, _ := h.Save["owned"].(bool)
	return owned
}

// Location returns the save's location id (0 when unset —
// Estate.houseLocation then defaults to the first location).
func (h *House) Location() int {
	if h == nil || h.Save == nil {
		return 0
	}
	return numInt(h.Save["location"])
}

// Style returns the save's style index (0 when unset).
func (h *House) Style() int {
	if h == nil || h.Save == nil {
		return 0
	}
	return numInt(h.Save["style"])
}

// DefaultBuildingMode reports the save's default-building-mode
// flag.
func (h *House) DefaultBuildingMode() bool {
	if h == nil || h.Save == nil {
		return false
	}
	mode, _ := h.Save["defaultBuildingMode"].(bool)
	return mode
}

// RoomAt returns the room cell at (floor, x, y) of this house.
func (h *House) RoomAt(floor, x, y int) *RoomSave {
	if h == nil {
		return nil
	}
	return RoomAt(h.Save, floor, x, y)
}

// ---------------------------------------------------------------------------
// Active-house registry (the cross-slice seam — PHASE60_PLAN.md
// §4.2): Slice B populates it on enter and clears it on exit;
// slices C/D read it. The registry maps a player to their
// runtime House (the save map plus the live owner /
// building-mode fields); it is not persisted.
// ---------------------------------------------------------------------------

// activeHouses is the per-player active-house registry
// (House.Construction.js activeHouses).
var activeHouses = map[*game.Player]*House{}

// houseFor returns the player's active house, or nil when the
// player is not in a house.
func houseFor(p *game.Player) *House {
	if p == nil {
		return nil
	}
	return activeHouses[p]
}

// setActiveHouse installs (or, with a nil house, clears) the
// player's active house.
func setActiveHouse(p *game.Player, house *House) {
	if p == nil {
		return
	}
	if house == nil {
		delete(activeHouses, p)
		return
	}
	activeHouses[p] = house
}

// isBuildingMode reports whether the player is in building mode
// in their own house (House.Construction.js:191-194: the active
// house's owner is the player and buildingMode is set).
func isBuildingMode(p *game.Player) bool {
	house := houseFor(p)
	return house != nil && house.Owner == p && house.BuildingMode
}
