package construction

import "osrs-go-server/internal/game"

// Cross-slice custom-event payloads. TS emits plain objects that
// listeners mutate in place (House.Construction.js:1328-1358,
// :1438, :1545-1549, :850-856, :1775); the Go forms are pointers
// to structs so a listener can answer by writing the field, the
// same mutation contract. Every payload here is shared between
// the slice that emits it and the slice that answers it — define
// new shared payloads here, never a second copy in a slice file.
// Emit-only events for other (mostly unported) systems —
// diary:task, bank-pin:guard, persistence:save, combat:clear-burn,
// pets:current, ironman:mode, bone-altars:offer, skillcape:operate,
// farming:use-water, shooting-stars:forecast — carry
// map[string]any payloads and need no struct.

// RoomPosition is a room-grid position: Floor 0 is the basement,
// 1 the ground floor, 2 the upper floor; X/Y are the 8x8 grid
// coordinates (Instance.Construction.js gridSize 8).
type RoomPosition struct {
	Floor int
	X     int
	Y     int
}

// StorageAmountRequest is the "storage:amount" payload
// (House.Construction.js:1328-1332): what a carried container
// (the plank sack) holds of a material. The listener answers by
// writing Amount.
type StorageAmountRequest struct {
	Player *game.Player
	ItemID int
	Amount int
}

// StorageTakeRequest is the "storage:take" payload
// (House.Construction.js:1335-1340): the amount still needed
// after the inventory is spent. The listener answers by writing
// Taken.
type StorageTakeRequest struct {
	Player *game.Player
	ItemID int
	Amount int
	Taken  int
}

// MaterialsRequest is the "construction:materials" payload
// (House.Construction.js:1346-1357): the build's materials as
// [itemID, amount] pairs. A listener may lower an amount, never
// raise it. Buildable is nil for a Mahogany Homes job.
type MaterialsRequest struct {
	Player    *game.Player
	Buildable *Buildable
	Materials [][2]int
}

// FurnitureBuiltEvent is the "construction:furniture-built"
// payload (House.Construction.js:1438).
type FurnitureBuiltEvent struct {
	Player    *game.Player
	Buildable *Buildable
}

// FurnitureRemovingEvent is the "construction:furniture-removing"
// payload (House.Construction.js:1549-1553): a piece whose
// removal costs the player something warns first — a listener
// sets Warning to the warning text.
type FurnitureRemovingEvent struct {
	Player    *game.Player
	House     *House
	Furniture *Buildable
	Location  game.Location
	Warning   string
}

// FurnitureRemovedEvent is the "construction:furniture-removed"
// payload (House.Construction.js:1545).
type FurnitureRemovedEvent struct {
	Player    *game.Player
	House     *House
	Furniture *Buildable
}

// RoomRemovingEvent is the "construction:room-removing" payload
// (House.Construction.js:856-860): a room whose loss may cut off
// a floor, or costs the player something, warns first — a
// listener sets Warning to the warning text.
type RoomRemovingEvent struct {
	Player   *game.Player
	House    *House
	Position RoomPosition
	Room     *RoomSave
	Warning  string
}

// RoomRemovedEvent is the "construction:room-removed" payload
// (House.Construction.js:850).
type RoomRemovedEvent struct {
	Player *game.Player
	House  *House
	Room   *RoomSave
}

// HouseEnteredEvent is the "poh:entered" payload
// (House.Construction.js:1775).
type HouseEnteredEvent struct {
	Player   *game.Player
	Location game.Location
}

// TabletMadeEvent is the "construction:tablet-made" payload
// (Lectern.Construction.js:229). Lectern is "arceuus" for a world
// lectern, "house" for a house lectern.
type TabletMadeEvent struct {
	Player  *game.Player
	ItemID  int
	Amount  int
	Lectern string
}

// PortalEvent is the "construction:portal" payload
// (Nexus.Construction.js:125). Destination is the spell name.
type PortalEvent struct {
	Player      *game.Player
	Destination string
}
