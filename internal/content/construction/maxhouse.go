package construction

import (
	"encoding/json"
	"fmt"

	"osrs-go-server/internal/game"
)

// ::maxhouse / ::restorehouse: the Go port of
// MaxHouse.Construction.js (160 lines).
//
// The layout (one of every room, each with the best piece
// on every space) is ported in full. setUp's portal / nexus
// / cape-hanger / trophy parts depend on Slice C1/C2
// (Portals, Nexus, Trophies): they are stubbed with gap
// comments below, and maxHouse still sets the prize — the
// only part that needs no other slice. Levels, room counts
// and the house size are ignored, as in TS.

const backupAttribute = "construction:house-backup"

// groundRooms is the ground-floor room list
// (MaxHouse.Construction.js GROUND_ROOMS).
var groundRooms = []string{
	"PARLOUR", "KITCHEN", "DINING_ROOM", "SKILL_HALL_UP", "QUEST_HALL_UP", "THRONE_ROOM", "WORKSHOP", "BEDROOM", "STUDY",
	"COSTUME_ROOM", "CHAPEL", "PORTAL_CHAMBER", "PORTAL_NEXUS", "GAMES_ROOM", "COMBAT_ROOM", "MENAGERIE_INDOORS",
	"ACHIEVEMENT_GALLERY", "FORMAL_GARDEN", "SUPERIOR_GARDEN",
}

// basementRooms is the dungeon room list
// (MaxHouse.Construction.js BASEMENT_ROOMS).
var basementRooms = []string{"DUNGEON_CORRIDOR", "DUNGEON_JUNCTION", "TREASURE_ROOM"}

// maxPicks is the forced furniture pick per room/hotspot
// (MaxHouse.Construction.js PICKS): the garden keeps its
// exit portal.
var maxPicks = map[string]map[string]string{
	"GARDEN": {"CENTERPIECE": "EXIT_PORTAL"},
}

// maxPortalDestinations and maxNexusDestinations are the
// portal/nexus set-up lists (MaxHouse.Construction.js
// PORTAL_DESTINATIONS / NEXUS_DESTINATIONS). They are
// recorded here for Slice C1/C2, which owns Portals/Nexus;
// setUp below does not apply them yet.
var maxPortalDestinations = []string{"varrock teleport", "camelot teleport", "ardougne teleport"}

var maxNexusDestinations = []string{"varrock teleport", "lumbridge teleport", "falador teleport", "camelot teleport", "ardougne teleport", "watchtower teleport", "trollheim teleport", "kharyrll teleport"}

// maxPrize is the prize chest amount set by setUp
// (MaxHouse.Construction.js PRIZE).
const maxPrize = 100000

// maxOffsets are the doorway edges: north, east, south,
// west (MaxHouse.Construction.js OFFSETS).
var maxOffsets = [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}

// rotatedDoorsMax rotates a 4-bit door mask by rotation
// (MaxHouse.Construction.js rotated).
func rotatedDoorsMax(doors, rotation int) int {
	return ((doors << rotation) | (doors >> (4 - rotation))) & 15
}

// bestPiece is the highest-level piece a space takes (the
// top of an upgrade chain saves as itself)
// (MaxHouse.Construction.js bestPiece).
func (s *shared) bestPiece(roomKey, hotspotKey string) string {
	if forced, ok := maxPicks[roomKey]; ok {
		if pick, ok := forced[hotspotKey]; ok {
			return pick
		}
	}
	choices := s.hotspotChoices(hotspotKey)
	if len(choices) == 0 {
		return ""
	}
	best := choices[0]
	for _, choice := range choices[1:] {
		if choice.Level >= best.Level {
			best = choice
		}
	}
	if best.SavesAs != "" {
		return best.SavesAs
	}
	return best.Key
}

// maxFurnished returns the best piece on every space of a
// room (MaxHouse.Construction.js furnished).
func (s *shared) maxFurnished(roomKey string) map[string]string {
	furniture := map[string]string{}
	def := s.tables.RoomByKey[roomKey]
	if def == nil {
		return furniture
	}
	seen := map[string]bool{}
	for _, hotspotKey := range def.Hotspots {
		if hotspotKey == "EMPTY" || seen[hotspotKey] {
			continue
		}
		seen[hotspotKey] = true
		if piece := s.bestPiece(roomKey, hotspotKey); piece != "" {
			furniture[hotspotKey] = piece
		}
	}
	return furniture
}

// maxLayout lays out the rooms; doorway masks come from
// the house style's room templates
// (MaxHouse.Construction.js layout). The ground floor
// grows from the garden (with its exit portal), each room
// turned so most of its doorways meet its neighbours';
// the halls' upper halves stand over them, the dungeon
// stairs under the skill hall and the oubliette under the
// throne room, and the rest of the dungeon grows from the
// stairs.
func (s *shared) maxLayout(save map[string]any) [3][8][8]*RoomSave {
	var rooms [3][8][8]*RoomSave
	inst := &PlayerHouseInstance{house: &House{Save: save}}
	doorsOf := func(roomKey string) int {
		return inst.templateDoorMask(roomKey)
	}
	put := func(plane, x, y int, roomKey string, rotation int) {
		furniture := map[string]any{}
		for hotspotKey, piece := range s.maxFurnished(roomKey) {
			furniture[hotspotKey] = piece
		}
		rooms[plane][x][y] = &RoomSave{m: map[string]any{
			"roomKey":   roomKey,
			"rotation":  rotation,
			"furniture": furniture,
		}}
	}
	grow := func(plane int, roomKey string) (x, y, rotation int, placed bool) {
		doors := doorsOf(roomKey)
		var best *struct{ x, y, rotation, met, distance int }
		for gx := 0; gx < 8; gx++ {
			for gy := 0; gy < 8; gy++ {
				if rooms[plane][gx][gy] != nil {
					continue
				}
				for rotation := 0; rotation < 4; rotation++ {
					met := 0
					for edge, off := range maxOffsets {
						nx, ny := gx+off[0], gy+off[1]
						if nx < 0 || nx >= 8 || ny < 0 || ny >= 8 {
							continue
						}
						neighbour := rooms[plane][nx][ny]
						if neighbour == nil || rotatedDoorsMax(doors, rotation)&(1<<edge) == 0 {
							continue
						}
						if rotatedDoorsMax(doorsOf(neighbour.Key()), neighbour.Rotation())&(1<<((edge+2)&3)) != 0 {
							met++
						}
					}
					distance := absInt(gx-3) + absInt(gy-3) // TS: |x-3.5|+|y-3.5|; integer grid, same ordering
					if met > 0 && (best == nil || met > best.met || (met == best.met && distance < best.distance)) {
						best = &struct{ x, y, rotation, met, distance int }{gx, gy, rotation, met, distance}
					}
				}
			}
		}
		if best == nil {
			return 0, 0, 0, false
		}
		put(plane, best.x, best.y, roomKey, best.rotation)
		return best.x, best.y, best.rotation, true
	}
	put(1, 4, 4, "GARDEN", 0)
	type placedRoom struct{ x, y, rotation int }
	placed := map[string]placedRoom{}
	for _, roomKey := range groundRooms {
		if x, y, rotation, ok := grow(1, roomKey); ok {
			placed[roomKey] = placedRoom{x, y, rotation}
		}
	}
	for _, pair := range [][2]string{{"SKILL_HALL_UP", "SKILL_HALL_DOWN"}, {"QUEST_HALL_UP", "QUEST_HALL_DOWN"}} {
		if at, ok := placed[pair[0]]; ok {
			put(2, at.x, at.y, pair[1], at.rotation)
		}
	}
	if hall, ok := placed["SKILL_HALL_UP"]; ok {
		put(0, hall.x, hall.y, "DUNGEON_STAIRS", hall.rotation)
	}
	if throne, ok := placed["THRONE_ROOM"]; ok {
		put(0, throne.x, throne.y, "OUBLIETTE", throne.rotation)
	}
	for _, roomKey := range basementRooms {
		grow(0, roomKey)
	}
	return rooms
}

// maxSetUp applies the furniture that needs more than
// building: directed portals, the nexus, the hanger,
// trophies (MaxHouse.Construction.js setUp). GAP (Slice
// C1/C2): Portals/Nexus/Trophies are not ported yet, so
// the portal frames, nexus slots, cape hanger and trophy
// displays are left as plain best pieces here; only the
// prize chest (a plain save value) is set. The destination
// lists above are kept for the slices that own them.
func (s *shared) maxSetUp(p *game.Player, inst *PlayerHouseInstance) {
	if inst == nil || inst.house == nil {
		return
	}
	inst.house.Save["prize"] = maxPrize
}

// maxHouse is ::maxhouse: replaces the house with one of
// every room, each with the best piece on every space, for
// testing (MaxHouse.Construction.js maxHouse). The old
// house is kept for ::restorehouse.
func (s *shared) maxHouse(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	current := houseStateFor(p)
	if p.GetAttribute(backupAttribute) == nil {
		raw, err := json.Marshal(current)
		if err == nil {
			var copy map[string]any
			if json.Unmarshal(raw, &copy) == nil {
				p.SetAttribute(backupAttribute, copy)
			}
		}
	}
	s.releaseHouse(p, false)
	raw, err := json.Marshal(current)
	if err != nil {
		p.SendMessage("Couldn't load the new house.")
		return true
	}
	var save map[string]any
	if json.Unmarshal(raw, &save) != nil {
		p.SendMessage("Couldn't load the new house.")
		return true
	}
	save["owned"] = true
	save["locked"] = false
	rooms := s.maxLayout(save)
	save["rooms"] = roomsToSave(rooms)
	delete(save, "prize")
	delete(save, "treasure")
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	if !s.enterHouse(p, false, nil, "::maxhouse") {
		p.SendMessage("Couldn't load the new house.")
		return true
	}
	if house := houseFor(p); house != nil {
		if inst := s.instanceFor(p); inst != nil {
			s.maxSetUp(p, inst)
		}
		s.rebuildHouse(p, house)
	}
	count := 0
	for plane := 0; plane < 3; plane++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				if rooms[plane][x][y] != nil {
					count++
				}
			}
		}
	}
	p.SendMessage(fmt.Sprintf("Your house now has %d rooms, all furnished. ::restorehouse brings the old one back.", count))
	return true
}

// restoreHouse is ::restorehouse: brings back the house
// ::maxhouse replaced (MaxHouse.Construction.js
// restoreHouse).
func (s *shared) restoreHouse(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	backup := p.GetAttribute(backupAttribute)
	if backup == nil {
		p.SendMessage("There is no saved house to restore.")
		return true
	}
	s.releaseHouse(p, true)
	p.SetAttribute(HOUSE_ATTRIBUTE, backup)
	p.SetAttribute(backupAttribute, nil)
	s.syncHouseOptions(p)
	p.SendMessage("Your old house is back. Enter it at your house portal.")
	return true
}

// roomsToSave converts a [3][8][8]*RoomSave grid to the
// map-backed form the save layer stores
// (state.go SetRoomAt shape: rooms[floor][x][y] as
// map[string]any with roomKey/rotation/furniture).
func roomsToSave(rooms [3][8][8]*RoomSave) []any {
	out := make([]any, 3)
	for plane := 0; plane < 3; plane++ {
		xs := make([]any, 8)
		for x := 0; x < 8; x++ {
			ys := make([]any, 8)
			for y := 0; y < 8; y++ {
				if rooms[plane][x][y] != nil {
					ys[y] = rooms[plane][x][y].Raw()
				}
			}
			xs[x] = ys
		}
		out[plane] = xs
	}
	return out
}
