package sailing

import (
	"osrs-go-server/internal/game"
)

// Boat varbits: the varbits that describe each of a
// player's boats to the client (the boat selection
// interface and the sidepanel read them). Live OSRS sends
// them at login; ids and values from a live login capture
// and cache scripts 9013/9088. Port of
// BoatVarbits.Sailing.js.

const maxBoats = 5

// Boat slot 0's block starts at 19258
// (sailing_boat_1_owned); each slot is 38 ids on.
const firstBlock = 19258
const blockSize = 38

const (
	offsetOwned              = 0
	offsetType               = 1
	offsetPort               = 2
	offsetBottlePreviousPort = 3
	offsetFacilitiesUnalt    = 4
	offsetName               = 5 // three words: +5, +6, +7
	offsetKeel               = 8
	offsetHull               = 9
	offsetSail               = 10
	offsetSteering           = 11
	// sailing_boat_N_teleport_focus: which boats Summon and
	// Teleport to Boat can choose.
	offsetTeleportFocus = 12
	// sailing_boat_N_flag and _brazier, as captured.
	offsetFlag        = 13
	offsetBrazier     = 14
	offsetHotspot     = 15 // hotspot n: +15 + n
	offsetTrim        = 26
	offsetHotspotData = 27 // hotspot n's extra data: +27 + n
)

const storedHP = 19458    // + slot
const storedMaxHP = 19463 // + slot
const noPreviousPort = 255

// Hotspots 0-10 are in the block; a sloop's cannon spots 11
// and 12 at 20207 + 4 * slot on.
const blockHotspots = 11
const extraHotspots = 20207
const extraHotspotsSize = 4

// In that block, after the two hotspots, their extra data.
const extraHotspotData = 2
const maxHotspots = 13

// Special port values (cache script 8997): 255 bottled, 254
// capsized, 253 lost at sea. Port 0 is a real dock (Port
// Sarim), so a boat sunk by a teleport, Escape or death is
// "lost at sea", and one that went down at 0 hitpoints is
// "capsized".
const lostAtSea = 253
const capsizedPort = 254

// sailing_boarded_boat_last_dock, _last_standard_dock and
// _last_mooring_point: port ids, as captured.
const varbitLastDock = 19145
const varbitLastStandardDock = 19146
const varbitLastMooringPoint = 19147

func blockVarbit(slot, offset int) int {
	return firstBlock + blockSize*slot + offset
}

// hotspotVarbit returns the per-boat varbit holding what is
// built on a hotspot.
func hotspotVarbit(slot, hotspot int) int {
	if hotspot < blockHotspots {
		return blockVarbit(slot, offsetHotspot+hotspot)
	}
	return extraHotspots + extraHotspotsSize*slot + hotspot - blockHotspots
}

// hotspotDataVarbit returns the per-boat varbit holding a
// hotspot's extra data
// (sailing_boat_N_hotspot_M_extra_data): a keg's drink.
func hotspotDataVarbit(slot, hotspot int) int {
	if hotspot < blockHotspots {
		return blockVarbit(slot, offsetHotspotData+hotspot)
	}
	return extraHotspots + extraHotspotsSize*slot + extraHotspotData + hotspot - blockHotspots
}

// portOf returns the port a boat is at, for its port
// varbit: the dock's id, "lost at sea" or "capsized" when
// sunk. At sea it's the port it last docked at (captured:
// the Pandemonium's 1 while sailing to Port Sarim).
func (s *shared) portOf(boat *game.OwnedBoat) int {
	if boat.Location.Kind == game.BoatLocationSunk {
		if s.tables.isCapsized(boat) {
			return capsizedPort
		}
		return lostAtSea
	}
	if dock := s.dockByID(boat.Location.Dock); dock != nil {
		return dock.PortID
	}
	return 0
}

// slotVarbits returns the varbit values describing one boat
// slot (every value 0 for an empty slot).
func (s *shared) slotVarbits(slot int, boat *game.OwnedBoat) map[int]int {
	values := map[int]int{}
	set := func(offset, value int) { values[blockVarbit(slot, offset)] = value }
	var boatType *BoatTypeRow
	if boat != nil {
		if row, ok := s.boatType(boat.Type); ok {
			boatType = row
		}
	}
	owned := 0
	if boat != nil {
		owned = 1
	}
	set(offsetOwned, owned)
	typeID := 0
	if boatType != nil {
		typeID = boatType.TypeID
	}
	set(offsetType, typeID)
	port := 0
	if boat != nil {
		port = s.portOf(boat)
	}
	set(offsetPort, port)
	bottle := 0
	if boat != nil {
		bottle = noPreviousPort
	}
	set(offsetBottlePreviousPort, bottle)
	unaltered := 0
	if boat != nil && facilitiesUnaltered(boat) {
		unaltered = 1
	}
	set(offsetFacilitiesUnalt, unaltered)
	for word := 0; word < 3; word++ {
		value := 0
		if boat != nil {
			value = boat.Name[word]
		}
		set(offsetName+word, value)
	}
	var tiers partTierValues
	if boat != nil {
		tiers = partTiers(boat)
	}
	set(offsetKeel, tiers.Keel)
	set(offsetHull, tiers.Hull)
	set(offsetSail, tiers.Sail)
	set(offsetSteering, tiers.Steering)
	set(offsetTrim, tiers.Trim)
	set(offsetFlag, tiers.Flag)
	set(offsetBrazier, tiers.Brazier)
	focus := 0
	if boat != nil && boatType != nil {
		focus = s.tables.teleportFocusOf(boat)
	}
	set(offsetTeleportFocus, focus)
	var facilities []int
	if boat != nil && boatType != nil {
		facilities = s.tables.facilitiesOf(boat)
	}
	for hotspot := 0; hotspot < maxHotspots; hotspot++ {
		value := 0
		if hotspot < len(facilities) {
			value = facilities[hotspot]
		}
		values[hotspotVarbit(slot, hotspot)] = value
	}
	for hotspot := 0; hotspot < maxHotspots; hotspot++ {
		value := 0
		if boat != nil && hotspot < len(boat.HotspotData) {
			value = boat.HotspotData[hotspot]
		}
		values[hotspotDataVarbit(slot, hotspot)] = value
	}
	hitpoints := 0
	if boat != nil {
		hitpoints = s.tables.boatStats(boat).Hitpoints
	}
	damage := 0.0
	if boat != nil {
		damage = boat.Damage
	}
	stored := hitpoints - int(damage)
	if stored < 0 {
		stored = 0
	}
	values[storedHP+slot] = stored
	values[storedMaxHP+slot] = hitpoints
	return values
}

// sendBoatVarbits sends every boat slot's varbits, and the
// player's last dock, last port (not a mooring point) and
// last mooring point, as at login and after a boat changes.
func (s *shared) sendBoatVarbits(p *game.Player) {
	if p == nil {
		return
	}
	state := p.GetSailing()
	for slot := 0; slot < maxBoats; slot++ {
		var boat *game.OwnedBoat
		for i := range state.Boats {
			if state.Boats[i].Slot == slot {
				boat = &state.Boats[i]
				break
			}
		}
		for id, value := range s.slotVarbits(slot, boat) {
			sendVarbit(p, id, value)
		}
	}
	portIDOf := func(id *string) int {
		if id == nil {
			return 0
		}
		if dock := s.dockByID(*id); dock != nil {
			return dock.PortID
		}
		return 0
	}
	sendVarbit(p, varbitLastDock, portIDOf(state.LastDock))
	sendVarbit(p, varbitLastStandardDock, portIDOf(state.LastStandardDock))
	sendVarbit(p, varbitLastMooringPoint, portIDOf(state.LastMooringPoint))
}

// sendSlotVarbits sends one slot's varbits (the single-slot
// refresh several slices use after a boat changes).
func (s *shared) sendSlotVarbits(p *game.Player, slot int) {
	if p == nil {
		return
	}
	state := p.GetSailing()
	var boat *game.OwnedBoat
	for i := range state.Boats {
		if state.Boats[i].Slot == slot {
			boat = &state.Boats[i]
			break
		}
	}
	for id, value := range s.slotVarbits(slot, boat) {
		sendVarbit(p, id, value)
	}
}
