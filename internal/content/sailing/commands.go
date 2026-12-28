// Developer commands for testing sailing
// (Commands.Sailing.js): ::raft, ::skiff and ::sloop moor a
// new boat at The Pandemonium, and friends.
package sailing

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

var woodTiers = []string{"wooden", "oak", "teak", "mahogany", "camphor", "ironwood", "rosewood"}
var metalTiers = []string{"bronze", "iron", "steel", "mithril", "adamant", "rune", "dragon"}

var tierNames = map[string][]string{
	"hull": woodTiers, "sails": woodTiers, "keel": metalTiers, "helm": metalTiers,
}

var commandBoatTypes = []string{"raft", "skiff", "sloop"}

const commandBoatDock = "the_pandemonium"

var commandMoveModes = map[string]game.BoatMoveMode{
	"full":    game.BoatMoveModeFull,
	"half":    game.BoatMoveModeHalf,
	"reverse": game.BoatMoveModeReverse,
	"stop":    game.BoatMoveModeStopped,
}

// giveBoatOfType moors a new boat of a type for the player
// at The Pandemonium, with a random name
// (Commands.Sailing.js:36-44).
func (s *shared) giveBoatOfType(p *game.Player, boatType string) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat, ok := core.GiveBoat(p, boatType, commandBoatDock, s.randomBoatName())
	if ok {
		s.sendBoatVarbits(p)
		dockName := ""
		if dock := s.dockByID(commandBoatDock); dock != nil {
			dockName = dock.Name
		}
		p.SendMessage(fmt.Sprintf("The %s, a %s, is moored for you at %s (slot %d).", s.boatName(&boat), boatType, dockName, boat.Slot))
		return
	}
	p.SendMessage("You can't own another boat.")
}

func (s *shared) giveRaft(event *game.CommandEvent) bool {
	s.giveBoatOfType(event.Player, "raft")
	return true
}

func (s *shared) giveSkiff(event *game.CommandEvent) bool {
	s.giveBoatOfType(event.Player, "skiff")
	return true
}

func (s *shared) giveSloop(event *game.CommandEvent) bool {
	s.giveBoatOfType(event.Player, "sloop")
	return true
}

// toPandemonium teleports to The Pandemonium's gangplank
// (Commands.Sailing.js:58-61).
func (s *shared) toPandemonium(event *game.CommandEvent) bool {
	core := s.sailingCore()
	if core == nil {
		return true
	}
	if dock, ok := core.GetDock(commandBoatDock); ok {
		game.MovePlayerTo(event.Player, dock.Landing)
	}
	return true
}

// unlockSailingTools shows every tool in the cargo hold's
// tools compartment (Commands.Sailing.js:63-67).
func (s *shared) unlockSailingTools(event *game.CommandEvent) bool {
	event.Player.SetAttribute(attrToolsUnlocked, true)
	s.sendToolUnlocks(event.Player)
	event.Player.SendMessage("Every tool now shows in your cargo hold's tools compartment.")
	return true
}

const boatMatsUsage = "Usage: ::boatmats <hull|keel|sails|helm> <tier 0-6 or name> [raft|skiff|sloop], or ::boatmats facility <name>"

// spawnPartMaterials spawns what building a boat part or
// facility costs (Commands.Sailing.js:69-100).
func (s *shared) spawnPartMaterials(event *game.CommandEvent) bool {
	p := event.Player
	parts := event.Parts
	if len(parts) > 1 && parts[1] == "facility" {
		s.spawnFacilityMaterials(p, strings.Join(parts[2:], " "))
		return true
	}
	if s.tables == nil {
		p.SendMessage(boatMatsUsage)
		return true
	}
	part := ""
	if len(parts) > 1 {
		part = parts[1]
	}
	tierArg := ""
	if len(parts) > 2 {
		tierArg = strings.ToLower(parts[2])
	}
	tier := -1
	if names, isPart := tierNames[part]; isPart {
		if n, err := strconv.Atoi(tierArg); err == nil && tierArg != "" {
			tier = n
		} else {
			for i, name := range names {
				if name == tierArg {
					tier = i
					break
				}
			}
		}
	}
	boatType := ""
	if len(parts) > 3 {
		boatType = parts[3]
	} else if visited := s.visitedBoat(p); visited != nil {
		boatType = visited.Type
	} else if core := s.sailingCore(); core != nil {
		if active := core.ActiveBoat(p); active != nil {
			boatType = active.Type
		}
	}
	option := -1
	validType := false
	for _, candidate := range commandBoatTypes {
		if candidate == boatType {
			validType = true
		}
	}
	if validType && tier >= 0 {
		options := s.tables.partOptions(boatType, part)
		if tier < len(options) {
			option = options[tier]
		}
	}
	if option < 0 {
		p.SendMessage(boatMatsUsage)
		return true
	}
	requirements := s.tables.requirementsOf(part, option)
	for _, material := range requirements.Materials {
		p.Inventory().Adds(material[0], material[1])
	}
	p.SendMessage(fmt.Sprintf("Spawned the materials for a %s's %s (Sailing %d, Construction %d).", boatType, requirements.Name, requirements.Sailing, requirements.Construction))
	return true
}

func (s *shared) spawnFacilityMaterials(p *game.Player, name string) {
	if s.tables == nil || name == "" {
		p.SendMessage(boatMatsUsage)
		return
	}
	facility := s.tables.facilityNamed(name)
	if facility == 0 {
		p.SendMessage(boatMatsUsage)
		return
	}
	requirements := s.tables.facilityRequirements(facility)
	for _, material := range requirements.Materials {
		p.Inventory().Adds(material[0], material[1])
	}
	p.SendMessage(fmt.Sprintf("Spawned the materials for a %s (Sailing %d, Construction %d).", requirements.Name, requirements.Sailing, requirements.Construction))
}

// loadoutEntry is one ::maxboat preset entry: a facility
// name and how many the boat may have (Commands.Sailing.js
// LOADOUTS).
type loadoutEntry struct {
	name string
	max  int // -1: all it has room for
}

var anywhereFacilities = []loadoutEntry{{"Rosewood cargo hold", -1}, {"Inoculation station", -1}}

var loadouts = map[string][]loadoutEntry{
	"default": append([]loadoutEntry{
		{"Dragon cannon", -1}, {"Dragon salvaging hook", -1}, {"Greater teleport focus", 1}, {"Gale catcher", 1},
		{"Salvaging station", 1}, {"Range", 1}, {"Keg", 1}, {"Chum spreader", 1}, {"Bosun's workbench", 1},
		{"Crystal extractor", 1}, {"Fathom pearl", 1}, {"Ballistic attractor", 1}, {"Cotton trawling net", -1},
	}, anywhereFacilities...),
	"salvaging": append([]loadoutEntry{
		{"Dragon salvaging hook", -1}, {"Salvaging station", 2}, {"Greater teleport focus", 1},
		{"Gale catcher", 1}, {"Bosun's workbench", 1}, {"Crystal extractor", 1}, {"Range", 1}, {"Keg", 1}, {"Dragon cannon", -1},
		{"Chum spreader", -1},
	}, anywhereFacilities...),
	"combat": append([]loadoutEntry{
		{"Dragon cannon", -1}, {"Ballistic attractor", 1}, {"Greater teleport focus", 1}, {"Gale catcher", 1},
		{"Range", 1}, {"Keg", 1}, {"Bosun's workbench", 1}, {"Dragon salvaging hook", -1}, {"Chum spreader", -1},
	}, anywhereFacilities...),
	"fishing": append([]loadoutEntry{
		{"Cotton trawling net", -1}, {"Chum spreader", -1}, {"Greater teleport focus", 1}, {"Gale catcher", 1},
		{"Fathom pearl", 1}, {"Range", 1}, {"Keg", 1}, {"Dragon cannon", -1},
	}, anywhereFacilities...),
}

const maxBoatUsage = "Usage: ::maxboat [default|salvaging|combat|fishing]: every part at its best, and the preset's facilities"

// loadoutFacilities picks the facility rows a preset puts
// on each hotspot of a boat type, by hotspot id
// (Commands.Sailing.js:124-141).
func (s *shared) loadoutFacilities(boatType string, loadout []loadoutEntry) map[int]int {
	type wanted struct {
		name string
		left int
	}
	var entries []wanted
	for _, entry := range loadout {
		left := entry.max
		if left < 0 {
			left = 1 << 30
		}
		entries = append(entries, wanted{name: strings.ToLower(entry.name), left: left})
	}
	nameOf := func(row int) string {
		if s.tables == nil {
			return ""
		}
		if dbRow := s.tables.dbRow(row); dbRow != nil {
			return strings.ToLower(dbRow.String(facilityNameCol))
		}
		return ""
	}
	chosen := map[int]int{}
	hotspots := s.tables.hotspotsOf(boatType)
	sort.SliceStable(hotspots, func(i, j int) bool { return len(hotspots[i].Allowed) < len(hotspots[j].Allowed) })
	for _, spot := range hotspots {
		row := -1
		pick := -1
		for i := range entries {
			if entries[i].left <= 0 {
				continue
			}
			for _, candidate := range spot.Allowed {
				if nameOf(candidate) == entries[i].name {
					row = candidate
					pick = i
					break
				}
			}
			if pick >= 0 {
				break
			}
		}
		if pick >= 0 {
			entries[pick].left--
			chosen[spot.ID] = row
		} else if len(spot.Allowed) > 0 {
			chosen[spot.ID] = spot.Allowed[len(spot.Allowed)-1]
		}
	}
	return chosen
}

// maxBoat gives the boat being customised (else the active
// one) every part's best tier and the preset's facilities
// (Commands.Sailing.js:143-162).
func (s *shared) maxBoat(event *game.CommandEvent) bool {
	p := event.Player
	preset := "default"
	if len(event.Parts) > 1 {
		preset = strings.ToLower(event.Parts[1])
	}
	loadout, hasLoadout := loadouts[preset]
	boat := s.visitedBoat(p)
	core := s.sailingCore()
	if boat == nil && core != nil {
		boat = core.ActiveBoat(p)
	}
	if !hasLoadout || boat == nil {
		if boat != nil {
			p.SendMessage(maxBoatUsage)
		} else {
			p.SendMessage("You don't own a boat. Use ::raft, ::skiff or ::sloop.")
		}
		return true
	}
	if core != nil && core.InstanceAboard(p) != nil {
		p.SendMessage("Step off the boat first; it's rebuilt the next time you board.")
		return true
	}
	if s.tables == nil {
		return true
	}
	best := func(part string) int {
		options := s.tables.partOptions(boat.Type, part)
		if len(options) == 0 {
			return 0
		}
		return len(options) - 1
	}
	boat.Parts.Hull = best("hull")
	boat.Parts.Keel = best("keel")
	boat.Parts.Sails = best("sails")
	boat.Parts.Helm = best("helm")
	for hotspotID, row := range s.loadoutFacilities(boat.Type, loadout) {
		s.tables.setFacility(boat, hotspotID, row)
	}
	s.sendBoatVarbits(p)
	s.refreshShownBoat(p)
	p.SendMessage(fmt.Sprintf("%s has its best parts and the %s facilities.", s.boatName(boat), preset))
	return true
}

func (s *shared) describeBoatLocation(boat *game.OwnedBoat) string {
	where := "sunk"
	switch boat.Location.Kind {
	case game.BoatLocationDocked:
		where = "docked at " + boat.Location.Dock
	case game.BoatLocationAtSea:
		where = fmt.Sprintf("at sea (%d, %d)", boat.Location.FineX/128, boat.Location.FineY/128)
	}
	return fmt.Sprintf("Slot %d: %s \"%s\", %s", boat.Slot, boat.Type, s.boatName(boat), where)
}

// boatInfo shows your boats and sailing state
// (Commands.Sailing.js:170-182).
func (s *shared) boatInfo(event *game.CommandEvent) bool {
	p := event.Player
	state := p.GetSailing()
	if state == nil || len(state.Boats) == 0 {
		p.SendMessage("You don't own a boat. Use ::raft.")
		return true
	}
	for i := range state.Boats {
		line := s.describeBoatLocation(&state.Boats[i])
		if state.ActiveBoatSlot != nil && state.Boats[i].Slot == *state.ActiveBoatSlot {
			line += " (active)"
		}
		p.SendMessage(line)
	}
	if core := s.sailingCore(); core != nil {
		if aboard := core.InstanceAboard(p); aboard != nil {
			p.SendMessage(fmt.Sprintf("Aboard boat %d: angle %d, heading %d, mode %d.", aboard.EntityIndex, aboard.Angle, aboard.Heading, int(aboard.MoveMode)))
		}
	}
	return true
}

// sailMode sets the boat movement mode
// (Commands.Sailing.js:184-191).
func (s *shared) sailMode(event *game.CommandEvent) bool {
	core := s.sailingCore()
	var boat *game.Boat
	if core != nil {
		boat = core.InstanceAboard(event.Player)
	}
	mode, ok := game.BoatMoveModeStopped, false
	if len(event.Parts) > 1 {
		mode, ok = commandMoveModes[event.Parts[1]]
	}
	if boat == nil || !ok {
		event.Player.SendMessage("Usage (aboard): ::sailmode full|half|reverse|stop")
		return true
	}
	boat.MoveMode = mode
	return true
}

// headingCommand sets the boat heading
// (Commands.Sailing.js:193-201).
func (s *shared) headingCommand(event *game.CommandEvent) bool {
	core := s.sailingCore()
	var boat *game.Boat
	if core != nil {
		boat = core.InstanceAboard(event.Player)
	}
	packed := -1
	if len(event.Parts) > 1 {
		if n, err := strconv.Atoi(event.Parts[1]); err == nil {
			packed = n
		}
	}
	if boat == nil || packed < 0 || packed > 15 {
		event.Player.SendMessage("Usage (aboard): ::heading 0-15")
		return true
	}
	boat.Heading = game.PackedHeadingToAngle(packed)
	return true
}

// registerCommands wires the developer commands
// (Commands.Sailing.js:203-227).
func (s *shared) registerCommands() {
	s.api.RegisterCommand("raft", s.giveRaft, game.RightsDeveloper, "Moor a new raft at The Pandemonium")
	s.api.RegisterCommand("skiff", s.giveSkiff, game.RightsDeveloper, "Moor a new skiff at The Pandemonium")
	s.api.RegisterCommand("sloop", s.giveSloop, game.RightsDeveloper, "Moor a new sloop at The Pandemonium")
	s.api.PersistAttribute(attrToolsUnlocked)
	s.api.RegisterCommand("pandemonium", s.toPandemonium, game.RightsDeveloper, "Teleport to The Pandemonium")
	s.api.RegisterCommand("sailingtools", s.unlockSailingTools, game.RightsDeveloper, "Unlock cargo-hold tools")
	s.api.RegisterCommand("boatmats", s.spawnPartMaterials, game.RightsDeveloper, "Spawn boat-building materials")
	s.api.RegisterCommand("maxboat", s.maxBoat, game.RightsDeveloper, "Best parts and a facility preset on your boat: ::maxboat [default|salvaging|combat|fishing]")
	s.api.RegisterCommand("boatinfo", s.boatInfo, game.RightsDeveloper, "Show your boats and sailing state")
	s.api.RegisterCommand("sailmode", s.sailMode, game.RightsDeveloper, "Set boat movement mode")
	s.api.RegisterCommand("heading", s.headingCommand, game.RightsDeveloper, "Set boat heading")
	s.api.RegisterCommand("staticship", s.spawnStaticShipCommand, game.RightsDeveloper, "Spawn a static ship by id: ::staticship <id>")
}

// spawnStaticShipCommand spawns one static ship from the
// data file at its authored placement. Upstream the quest
// or plugin that owns the ship spawns it (StaticShipHooks
// boards "any spawned static ship"); no quest system
// exists in Go yet, so this developer command is the
// spawner for verification.
func (s *shared) spawnStaticShipCommand(event *game.CommandEvent) bool {
	p := event.Player
	if len(event.Parts) < 2 {
		p.SendMessage("Usage: ::staticship <id>")
		return true
	}
	id := event.Parts[1]
	if s.staticState.byID != nil && s.staticState.byID[id] != nil {
		p.SendMessage("That static ship is already spawned.")
		return true
	}
	ship := s.spawnStaticShip(id, nil, false, nil, nil, nil, 0, 0)
	if ship == nil {
		p.SendMessage("No static ship spawned for that id.")
		return true
	}
	p.SendMessage("Static ship spawned: " + id)
	return true
}
