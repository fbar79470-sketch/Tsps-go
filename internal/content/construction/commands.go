package construction

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Developer commands: the Go port of
// Commands.Construction.js (79 lines) + the command
// registrations in House.Construction.js attach :1955-1959
// (all DEVELOPER rank).

// spaceHotspotName matches hotspot loc names
// (Commands.Construction.js listHotspots: /space|hotspot/i).
var spaceHotspotName = regexp.MustCompile(`(?i)space|hotspot`)

// listHotspots is ::hotspots: every build hotspot of the
// room the player stands in, with its tile
// (Commands.Construction.js listHotspots :11-27).
func (s *shared) listHotspots(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	inst := s.instanceFor(p)
	if inst == nil {
		p.SendMessage("Stand in a room of a house first.")
		return true
	}
	pos, ok := inst.getRoomPositionAt(p.Location())
	if !ok {
		p.SendMessage("Stand in a room of a house first.")
		return true
	}
	room := inst.getRoom(pos)
	if room == nil {
		p.SendMessage("Stand in a room of a house first.")
		return true
	}
	p.SendMessage(fmt.Sprintf("%s at %d,%d plane %d, rotation %d:", room.Key(), pos.X, pos.Y, pos.Floor, room.Rotation()))
	for _, tile := range inst.hotspotTiles(pos) {
		name := ""
		if s.tablesOK() && s.tables.defs != nil {
			if def := s.tables.defs.GetObject(tile.id); def != nil {
				name = def.Name
			}
		}
		if !spaceHotspotName.MatchString(name) {
			continue
		}
		key := "(not in this room's hotspots)"
		if hotspot := s.tables.HotspotIn(room.Key(), tile.id); hotspot != nil {
			key = hotspot.Key
		}
		localX, localY := inst.rotatedFootprint(tile.localX, tile.localY, tile.id, tile.face, room.Rotation())
		corner := inst.roomCorner(pos)
		p.SendMessage(fmt.Sprintf("%s %d \"%s\" at %d %d %d", key, tile.id, name, corner.X+localX, corner.Y+localY, pos.Floor))
	}
	return true
}

// houseMaterials is ::housemats <furniture or room>: the
// materials, tools and coins to build it
// (Commands.Construction.js houseMaterials :30-68). An
// exact name or key wins; otherwise every match is listed
// until only one is left (up to 12 shown). A room gives its
// coins; furniture gives its hammer/saw (when missing) and
// materials — nails as steel nails, and an upgrade-source
// material prints "build that first".
func (s *shared) houseMaterials(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	query := ""
	if len(event.Parts) > 1 {
		query = strings.ToLower(strings.TrimSpace(strings.Join(event.Parts[1:], " ")))
	}
	if query == "" {
		p.SendMessage("Usage: ::housemats <furniture or room name>, e.g. ::housemats teak display")
		return true
	}
	key := strings.ToUpper(regexp.MustCompile(`[\s-]+`).ReplaceAllString(query, "_"))
	type entry struct {
		key   string
		name  string
		level int
		room  *Room
		piece *Buildable
	}
	var matches []entry
	exact := func(e entry) bool {
		return e.key == key || strings.ToLower(e.name) == query
	}
	substring := func(e entry) bool {
		return strings.Contains(strings.ToLower(e.name), query) || strings.Contains(e.key, key)
	}
	var buildables []entry
	for _, buildable := range s.tables.BuildableByKey {
		buildables = append(buildables, entry{key: buildable.Key, name: buildable.Name, level: buildable.Level, piece: buildable})
	}
	var rooms []entry
	for i := range s.tables.Rooms {
		rooms = append(rooms, entry{key: s.tables.Rooms[i].Key, name: s.tables.Rooms[i].Name, level: s.tables.Rooms[i].Level, room: s.tables.Rooms[i]})
	}
	var exactMatches []entry
	for _, e := range append(append([]entry{}, buildables...), rooms...) {
		if exact(e) {
			exactMatches = append(exactMatches, e)
		}
	}
	if len(exactMatches) > 0 {
		matches = exactMatches
	} else {
		for _, e := range append(append([]entry{}, buildables...), rooms...) {
			if substring(e) {
				matches = append(matches, e)
			}
		}
	}
	seen := map[string]bool{}
	var unique []entry
	for _, e := range matches {
		if seen[e.key] {
			continue
		}
		seen[e.key] = true
		unique = append(unique, e)
	}
	if len(unique) == 0 {
		p.SendMessage(fmt.Sprintf("Nothing called \"%s\" can be built.", query))
		return true
	}
	if len(unique) > 1 {
		p.SendMessage(fmt.Sprintf("%d matches, be more specific (or use the key):", len(unique)))
		for _, e := range unique[:minInt(len(unique), 12)] {
			p.SendMessage(fmt.Sprintf("- %s (%s, level %d)", e.name, e.key, e.level))
		}
		return true
	}
	target := unique[0]
	inventory := p.Inventory()
	if target.room != nil {
		inventory.Adds(s.tables.CoinsID, target.room.Cost)
		refreshInventory(p)
		p.SendMessage(fmt.Sprintf("Gave %s coins for %s (level %d).", formatCoins(target.room.Cost), target.room.Name, target.room.Level))
		return true
	}
	var given []string
	give := func(itemID, amount int) {
		inventory.Adds(itemID, amount)
		name := fmt.Sprintf("%d", itemID)
		if def := s.tables.defs.GetItem(itemID); def != nil {
			name = def.Name
		}
		given = append(given, fmt.Sprintf("%d x %s", amount, name))
	}
	for _, tool := range []int{s.tables.HammerID, s.tables.SawID} {
		if tool > 0 && !inventory.Contains(tool) {
			give(tool, 1)
		}
	}
	steelNails := 0
	for _, id := range s.tables.NailIDs {
		if def := s.tables.defs.GetItem(id); def != nil && strings.Contains(strings.ToLower(def.Name), "steel") {
			steelNails = id
			break
		}
	}
	for _, material := range target.piece.Materials {
		if material.ItemID != 0 {
			give(material.ItemID, material.Amount)
		} else if material.Source == "NAILS" {
			if steelNails > 0 {
				give(steelNails, material.Amount)
			}
		} else {
			name := material.Source
			if source := s.tables.BuildableByKey[material.Source]; source != nil {
				name = source.Name
			}
			p.SendMessage(fmt.Sprintf("It upgrades %s: build that first.", name))
		}
	}
	refreshInventory(p)
	needed := strings.Join(given, ", ")
	if needed == "" {
		needed = "nothing needed"
	}
	p.SendMessage(fmt.Sprintf("%s (level %d): %s.", target.piece.Name, target.piece.Level, needed))
	return true
}

// deleteHouse is ::deletehouse: forget the player's house,
// as if they had never bought one
// (Commands.Construction.js deleteHouse :70-77).
func (s *shared) deleteHouse(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	s.releaseHouse(p, true)
	p.SetAttribute(HOUSE_ATTRIBUTE, nil)
	houseStateFor(p) // saves a fresh, unowned house
	s.syncHouseOptions(p)
	p.SendMessage("Your house is gone. Speak to an Estate agent to buy a new one.")
	return true
}

// registerCommands registers the developer commands
// (House.Construction.js attach :1955-1959, the command
// half; ::house lives in registerHouse). The coordinator
// wires register() to call this at merge; it is not called
// from anywhere in this slice.
func (s *shared) registerCommands(api *plugins.Api) {
	api.PersistAttribute(backupAttribute, nil)
	api.RegisterCommand("hotspots", s.listHotspots, game.RightsDeveloper, "List the Construction hotspots in the room you stand in")
	api.RegisterCommand("housemats", s.houseMaterials, game.RightsDeveloper, "Spawn the materials to build a piece of furniture or a room")
	api.RegisterCommand("deletehouse", s.deleteHouse, game.RightsDeveloper, "Delete your house, so you have to buy a new one")
	api.RegisterCommand("maxhouse", s.maxHouse, game.RightsDeveloper, "Replace your house with one of every room, fully furnished (::restorehouse undoes it)")
	api.RegisterCommand("restorehouse", s.restoreHouse, game.RightsDeveloper, "Bring back the house ::maxhouse replaced")
}
