package sailing

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
)

// Boat facilities: a boat's facility hotspots and what is
// built on them, read from the cache's sailing tables: each
// boat type's row (table 166, column 32) lists its hotspots
// as [template tile, a, b, hotspot row]; a hotspot row
// (table 175) lists the facilities it allows; a facility
// row (table 176) gives its loc, levels and materials. A
// boat stores, per hotspot, the facility's 1-based position
// in that list (0 = empty), which is also what the hotspot
// varbits hold. Port of BoatFacilities.Sailing.js.

const facilitiesTable = 176

// typeHotspots is table 166's hotspot column (31 before rev
// 241 added sail_pattern_option at 27).
const typeHotspots = 32
const hotspotFacilities = 2

// Facility row columns.
const (
	facilityNameCol         = 0
	facilityLocCol          = 6
	facilitySailingCol      = 12
	facilityConstructionCol = 13
	facilityMaterialsCol    = 17
	facilityStatsCol        = 20
	facilityCategoryCol     = 22
	facilityOverSideCol     = 23
)

// statCargoCapacity is a facility's stats row (table 164)
// cargo_capacity column.
const statCargoCapacity = 28
const hotspotTuple = 4
const locShape = 10

// hotspot is one facility hotspot of a boat type.
type hotspot struct {
	ID      int
	X, Y    int
	Level   int
	Side    int
	Allowed []int
}

// hotspotsOf returns a boat type's hotspots: where each sits
// on the deck (relative to the base-tier template, as the
// deck locs are), which side it's on (the tuple's a: 1
// west, 3 east, 0 the centre line) and the facility rows it
// allows.
func (t *Tables) hotspotsOf(boatType string) []hotspot {
	spec, ok := t.BoatByType[boatType]
	if !ok {
		return nil
	}
	flat := colInts(t.typeRow(boatType), typeHotspots)
	var hotspots []hotspot
	for at := 0; at+hotspotTuple <= len(flat); at += hotspotTuple {
		coord := flat[at]
		hotspots = append(hotspots, hotspot{
			ID:      at / hotspotTuple,
			X:       ((coord >> 14) & 0x3fff) - spec.TemplateChunkX*8,
			Y:       (coord & 0x3fff) - spec.TemplateChunkY*8,
			Level:   coord >> 28,
			Side:    flat[at+1],
			Allowed: colInts(t.dbRow(flat[at+3]), hotspotFacilities),
		})
	}
	return hotspots
}

// facilitiesOf returns what each hotspot holds, as
// positions in its allowed list. A boat whose facilities
// were never changed has its type's defaults (boats.json
// hotspots, as a new boat comes).
func (t *Tables) facilitiesOf(boat *game.OwnedBoat) []int {
	count := len(t.hotspotsOf(boat.Type))
	out := make([]int, count)
	if len(boat.Facilities) > 0 {
		copy(out, boat.Facilities)
		return out
	}
	defaults := t.BoatByType[boat.Type].Hotspots
	for i := range out {
		out[i] = defaults[i]
	}
	return out
}

// facilitiesUnaltered reports whether the boat still has
// the facilities it came with (the facilities_unaltered
// varbit).
func facilitiesUnaltered(boat *game.OwnedBoat) bool {
	return len(boat.Facilities) == 0
}

// facilityAt returns the facility row built on a hotspot,
// or 0 when it's empty (row ids are positive).
func (t *Tables) facilityAt(boat *game.OwnedBoat, hotspotID int) int {
	facilities := t.facilitiesOf(boat)
	if hotspotID < 0 || hotspotID >= len(facilities) {
		return 0
	}
	position := facilities[hotspotID]
	if position <= 0 {
		return 0
	}
	hotspots := t.hotspotsOf(boat.Type)
	if hotspotID >= len(hotspots) || position-1 >= len(hotspots[hotspotID].Allowed) {
		return 0
	}
	return hotspots[hotspotID].Allowed[position-1]
}

// setFacility builds (a facility row) or clears (0) a
// hotspot. A removed or replaced anchor or crystal
// extractor takes its state with it: the new one is
// raised, or switched off and empty.
func (t *Tables) setFacility(boat *game.OwnedBoat, hotspotID, facilityRow int) {
	before := t.facilityAt(boat, hotspotID)
	facilities := t.facilitiesOf(boat)
	allowed := t.hotspotsOf(boat.Type)[hotspotID].Allowed
	if facilityRow == 0 {
		facilities[hotspotID] = 0
	} else {
		facilities[hotspotID] = indexOf(allowed, facilityRow) + 1
	}
	boat.Facilities = facilities
	// What the old facility held (a keg's drink) goes with it.
	if hotspotID < len(boat.HotspotData) {
		boat.HotspotData[hotspotID] = 0
	}
	if before == 0 || before == facilityRow {
		return
	}
	loc, _ := colIntAt(t.dbRow(before), facilityLocCol, 0)
	if _, ok := anchorLowered[loc]; ok {
		boat.AnchorDown = false
	}
	if _, ok := extractorSwitchedOn[loc]; ok {
		boat.CrystalExtractorOn = false
		boat.CrystalMote = false
	}
}

func indexOf(values []int, wanted int) int {
	for i, value := range values {
		if value == wanted {
			return i
		}
	}
	return -1
}

// allows reports whether a hotspot allows a facility row.
func (t *Tables) allows(boat *game.OwnedBoat, hotspotID, facilityRow int) bool {
	hotspots := t.hotspotsOf(boat.Type)
	if hotspotID < 0 || hotspotID >= len(hotspots) {
		return false
	}
	return indexOf(hotspots[hotspotID].Allowed, facilityRow) >= 0
}

// hotspotAt returns the hotspot at a deck tile, or -1.
func (t *Tables) hotspotAt(boat *game.OwnedBoat, x, y int) int {
	for _, spot := range t.hotspotsOf(boat.Type) {
		if spot.X == x && spot.Y == y {
			return spot.ID
		}
	}
	return -1
}

// optionSlots returns how many customisation interface
// slots to enable for a hotspot: enough for its facilities
// and a heading for each category. OSRS enabled 0-8 on a
// sloop cannon spot and 0-12 on its range hotspot; this
// covers both.
func (t *Tables) optionSlots(boat *game.OwnedBoat, hotspotID int) int {
	hotspots := t.hotspotsOf(boat.Type)
	if hotspotID < 0 || hotspotID >= len(hotspots) {
		return 0
	}
	allowed := hotspots[hotspotID].Allowed
	categories := map[int]bool{}
	for _, row := range allowed {
		categories[t.dbRow(row).Int(facilityCategoryCol, 0)] = true
	}
	return len(allowed) + len(categories)
}

// facilityRequirements returns what building a facility
// needs: levels and materials as [item, count] pairs.
func (t *Tables) facilityRequirements(facilityRow int) buildRequirements {
	return requirementsFromRow(t.dbRow(facilityRow), facilitySailingCol, facilityConstructionCol, facilityMaterialsCol)
}

// facilityNamed returns the first facility row with a name
// (any case), such as "range" or "mithril salvaging hook".
func (t *Tables) facilityNamed(name string) int {
	if t.defs == nil {
		return 0
	}
	wanted := strings.ToLower(strings.TrimSpace(name))
	rows, err := t.defs.GetDbTableRows(facilitiesTable)
	if err != nil {
		return 0
	}
	for _, row := range rows {
		if strings.ToLower(row.String(facilityNameCol)) == wanted {
			return row.ID()
		}
	}
	return 0
}

var chumPattern = regexp.MustCompile(`(?i)chum`)

// rotationOf returns which way a loc on a hotspot faces. On
// the centre line, 0. On a side, facilities that work over
// it (those with column 23: cannons, hooks, nets, chum
// stations, wind catchers) face out, rotation side; the
// rest (a range, a keg) face in towards the deck, the
// opposite way. Placeholders face 1 on either side. As
// captured: a hook on a west hotspot at 1, a range on an
// east one at 1, cargo holds and the inoculation station
// on the centre line at 0. Chum stations and spreaders
// face in like a range although they work over the side
// (rsprox: every placement, 431 across both boats and both
// sides, at the side's opposite).
func (t *Tables) rotationOf(spot hotspot, facilityRow int) int {
	if spot.Side == 0 {
		return 0
	}
	if facilityRow == 0 {
		return 1
	}
	row := t.dbRow(facilityRow)
	overSide := row != nil && len(row.Column(facilityOverSideCol)) > 0
	name := ""
	if row != nil {
		name = row.String(facilityNameCol)
	}
	facesIn := !overSide || chumPattern.MatchString(name)
	if facesIn {
		return (spot.Side + 2) & 3
	}
	return spot.Side
}

// A built facility's op flags (loc_add_change): at sea its
// ops 1-4 and not Modify, in the shipyard only Modify
// (op5) (rsprox: the user's captures, every facility, both
// ways).
const (
	facilityOpsAtSea    = 0b1111
	facilityOpsShipyard = 0b10000
)

// The wind and gale catchers' switched-off locs and their
// switched-on ones (cache, rsprox 907).
var catcherSwitchedOn = map[int]int{59684: 59683, 59685: 59686}

// The anchors' raised locs (as built) and their lowered
// ones: 2x5 and 3x8 (cache).
var anchorLowered = map[int]int{59687: 59688, 59689: 59690}

// The crystal extractor as built (switched off) and
// switched on (cache).
var extractorSwitchedOn = map[int]int{59703: 59702}

// switchedLoc returns a built facility's loc as the boat
// left it: a wind or gale catcher switched on (in the
// shipyard too), and at sea an extractor switched on or an
// anchor down (their other locs have no Modify).
func switchedLoc(boat *game.OwnedBoat, id int, atSea bool) int {
	if boat.WindCatcherOn {
		if on, ok := catcherSwitchedOn[id]; ok {
			return on
		}
	}
	if !atSea {
		return id
	}
	if boat.AnchorDown {
		if down, ok := anchorLowered[id]; ok {
			return down
		}
	}
	if boat.CrystalExtractorOn {
		if on, ok := extractorSwitchedOn[id]; ok {
			return on
		}
	}
	return id
}

// kegEmpty is the empty keg's loc: a filled keg is the loc
// its drink (the hotspot's extra data) counts on from it.
const kegEmpty = 59691

// hotspotLocs returns the deck locs for a boat's hotspots:
// each facility's loc, blocking its tile when the loc is
// solid in the cache (a range or cargo hold, not a hook).
// With placeholders, as in the shipyard, empty hotspots
// show their "Facility hotspot" loc; at sea they show
// nothing.
func (t *Tables) hotspotLocs(boat *game.OwnedBoat, placeholders bool) []game.BoatDeckLoc {
	var placeholderIDs []int
	if placeholders {
		placeholderIDs = t.BoatByType[boat.Type].Placeholders
	}
	facilities := t.facilitiesOf(boat)
	var locs []game.BoatDeckLoc
	for _, spot := range t.hotspotsOf(boat.Type) {
		facility := 0
		if facilities[spot.ID] > 0 {
			facility = spot.Allowed[facilities[spot.ID]-1]
		}
		var id int
		var ok bool
		if facility != 0 {
			id, ok = colIntAt(t.dbRow(facility), facilityLocCol, 0)
		} else if spot.ID < len(placeholderIDs) {
			id, ok = placeholderIDs[spot.ID], true
		}
		if !ok {
			continue
		}
		id = switchedLoc(boat, id, !placeholders)
		if id == kegEmpty && spot.ID < len(boat.HotspotData) {
			id += boat.HotspotData[spot.ID]
		}
		blocks := false
		if t.defs != nil {
			if def := t.defs.GetObject(id); def != nil {
				blocks = def.ClipType != 0
			}
		}
		var opFlags *int
		if facility != 0 {
			if placeholders {
				opFlags = intPtr(facilityOpsShipyard)
			} else {
				opFlags = intPtr(facilityOpsAtSea)
			}
		}
		locs = append(locs, game.BoatDeckLoc{
			ID:       id,
			X:        spot.X,
			Y:        spot.Y,
			Level:    spot.Level,
			Shape:    locShape,
			Rotation: t.rotationOf(spot, facility),
			Blocks:   blocks,
			OpFlags:  opFlags,
		})
	}
	return locs
}

// teleportFocusOf returns a boat's teleport focus, as its
// sailing_boat_N_teleport_focus varbit holds it (rsprox: 1,
// or 2 once greater): 0 without one, 1 for a teleport
// focus, 2 for a greater teleport focus.
func (t *Tables) teleportFocusOf(boat *game.OwnedBoat) int {
	greater := t.facilityNamed("Greater teleport focus")
	focus := t.facilityNamed("Teleport focus")
	hasFocus := false
	for _, spot := range t.hotspotsOf(boat.Type) {
		built := t.facilityAt(boat, spot.ID)
		if built != 0 && built == greater {
			return 2
		}
		if built != 0 && built == focus {
			hasFocus = true
		}
	}
	if hasFocus {
		return 1
	}
	return 0
}

var cargoHoldPattern = regexp.MustCompile(`(?i)cargo hold$`)

// cargoCapacityOf returns how many slots the boat's cargo
// hold has: its built hold's stats row (each tier per boat
// size, a basic raft hold 20 up to a rosewood sloop hold
// 240). 0 without a hold.
func (t *Tables) cargoCapacityOf(boat *game.OwnedBoat) int {
	for _, spot := range t.hotspotsOf(boat.Type) {
		row := t.dbRow(t.facilityAt(boat, spot.ID))
		if row == nil {
			continue
		}
		statsID, ok := colIntAt(row, facilityStatsCol, 0)
		if !ok {
			continue
		}
		capacity, ok := colIntAt(t.dbRow(statsID), statCargoCapacity, 0)
		if ok && cargoHoldPattern.MatchString(row.String(facilityNameCol)) {
			return capacity
		}
	}
	return 0
}
