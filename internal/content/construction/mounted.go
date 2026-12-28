package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Mounted.Construction.js (185 lines): mounted
// heads / magic heads — the mounted amulet of glory, the
// mythical cape, Xeric's talisman and the digsite pendant.
//
// rsprox captures: the mounted talisman casts
// arceuus_necromancy_anim with xeric_teleport_spotanim and
// lands three ticks later, with no landing animation. Go has
// no custom TeleportType constructor (TeleportType is a fixed
// int enum), so the Xeric teleports use TeleportTypeNormal —
// the destination, unlock and diary-arrival behaviour are
// ported, the custom animation is not.
//
// Destinations, menu titles and labels are from rsprox
// captures (script 217 arguments). Tiles come from
// Teleports.Jewellery.js (the worn pieces' own destinations).

// lockedDestinationMessage is the quest-lock refusal
// (Teleports.Jewellery.js:9).
const lockedDestinationMessage = "You have not yet unlocked that destination."

// mountedDestination is one mounted amulet destination.
type mountedDestination struct {
	label  string
	option string // the left-click option name
	loc    string // the destination's loc gameval name
	tile   game.Location
	quest  string // quest key gating it, "" when none
	honour bool   // needs the ancient-tablet honour unlock
	diary  bool   // arriving here fires the Xeric diary event
}

// mountedAmulet is one mounted amulet.
type mountedAmulet struct {
	name          string
	baseLoc       string
	teleportTitle string
	configTitle   string
	xeric         bool
	destinations  []mountedDestination
}

var mountedAmulets = []mountedAmulet{
	{
		name: "Xeric's Talisman", baseLoc: "poh_amulet_xeric",
		teleportTitle: "Xeric's Talisman teleports", configTitle: "Xeric's Talisman left click",
		xeric: true,
		destinations: []mountedDestination{
			{label: "Xeric's Lookout", option: "Look out", loc: "poh_amulet_xeric_lookout", tile: game.Location{X: 1578, Y: 3529, Z: 0}},
			{label: "Xeric's Glade", option: "Glade", loc: "poh_amulet_xeric_glade", tile: game.Location{X: 1751, Y: 3566, Z: 0}},
			{label: "Xeric's Inferno", option: "Inferno", loc: "poh_amulet_xeric_inferno", tile: game.Location{X: 1505, Y: 3819, Z: 0}},
			{label: "Xeric's Heart", option: "Heart", loc: "poh_amulet_xeric_heart", tile: game.Location{X: 1642, Y: 3673, Z: 0}, diary: true},
			{label: "Xeric's Honour", option: "Honour", loc: "poh_amulet_xeric_honour", tile: game.Location{X: 1254, Y: 3563, Z: 0}, honour: true},
		},
	},
	{
		name: "Digsite Pendant", baseLoc: "poh_amulet_digsite",
		teleportTitle: "Digsite Pendant teleport", configTitle: "Digsite Pendant left click",
		destinations: []mountedDestination{
			{label: "Digsite", option: "Digsite", loc: "poh_amulet_dig_digsite", tile: game.Location{X: 3340, Y: 3445, Z: 0}},
			{label: "Fossil Island", option: "Fossil Island", loc: "poh_amulet_dig_fossil", tile: game.Location{X: 3763, Y: 3870, Z: 1}, quest: "bone_voyage"},
			{label: "Lithkren", option: "Lithkren", loc: "poh_amulet_dig_lithkren", tile: game.Location{X: 3547, Y: 10456, Z: 0}, quest: "dragon_slayer_ii"},
		},
	},
}

// mountedGloryDestinations are the mounted amulet of glory's
// destinations, in the amulet's order
// (Mounted.Construction.js destinationsOf("glory")).
var mountedGloryDestinations = []struct {
	label string
	tile  game.Location
}{
	{"Edgeville", game.Location{X: 3087, Y: 3496, Z: 0}},
	{"Karamja", game.Location{X: 2918, Y: 3176, Z: 0}},
	{"Draynor Village", game.Location{X: 3105, Y: 3251, Z: 0}},
	{"Al Kharid", game.Location{X: 3293, Y: 3163, Z: 0}},
}

// mountedMythsGuild is the mythical cape's destination
// (Mounted.Construction.js:12).
var mountedMythsGuild = game.Location{X: 2458, Y: 2850, Z: 0}

// mountedTeleport teleports a player in a house
// (Mounted.Construction.js:59-64). Wilderness and
// teleport:can-start checks run inside game.Teleport.
func (s *shared) mountedTeleport(p *game.Player, tile game.Location, onArrival func()) {
	game.Teleport(p, tile, game.TeleportTypeNormal, onArrival, nil)
}

// mountedAmuletOf returns the amulet for an event, when the
// player is in a house (Mounted.Construction.js:80-82).
func (s *shared) mountedAmuletOf(ev *plugins.ObjectInteractionEvent) *mountedAmulet {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil
	}
	// The clicked object is one of the amulet's locs (base or
	// a destination loc) — match by loc id.
	for i := range mountedAmulets {
		amulet := &mountedAmulets[i]
		if ev.ObjectID == s.locID(amulet.baseLoc) {
			return amulet
		}
		for _, dest := range amulet.destinations {
			if ev.ObjectID == s.locID(dest.loc) {
				return amulet
			}
		}
	}
	return nil
}

// destinationUnlocked checks a mounted destination's quest /
// honour lock (Mounted.Construction.js:102-120). Both queries
// are emit-only map payloads: with no producer the answer
// stays false and the locked message shows.
func (s *shared) destinationUnlocked(p *game.Player, dest mountedDestination) bool {
	if dest.honour {
		query := map[string]any{"player": p, "unlocked": false}
		s.emitEvent("xerics-talisman:honour-unlocked", query)
		if unlocked, _ := query["unlocked"].(bool); unlocked {
			return true
		}
	} else if dest.quest != "" {
		query := map[string]any{"player": p, "key": dest.quest, "complete": false}
		s.emitEvent("quest:is-complete", query)
		if complete, _ := query["complete"].(bool); complete {
			return true
		}
	} else {
		return true
	}
	say(p, lockedDestinationMessage)
	return false
}

// mountedArrival returns the arrival hook for a destination:
// arriving at Xeric's Heart fires the diary event a tick
// later (Mounted.Construction.js:86-100).
func (s *shared) mountedArrival(p *game.Player, dest mountedDestination) func() {
	if !dest.diary {
		return nil
	}
	return func() {
		s.schedule(1, func() {
			s.emitEvent("xerics-talisman:teleported", map[string]any{"player": p, "destination": "heart"})
		})
	}
}

// gloryTeleport teleports through a mounted amulet of glory
// (Mounted.Construction.js:66-71). Each op is a destination,
// in the amulet's order; the option name is the destination
// label.
func (s *shared) gloryTeleport(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	for _, dest := range mountedGloryDestinations {
		if ev.Option == dest.label {
			s.mountedTeleport(ev.Player, dest.tile, nil)
			return true
		}
	}
	return false
}

// mythicalCapeTeleport teleports through a mounted mythical
// cape (Mounted.Construction.js:73-78).
func (s *shared) mythicalCapeTeleport(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	s.mountedTeleport(ev.Player, mountedMythsGuild, nil)
	return true
}

// amuletTeleport teleports through a mounted amulet's
// configured left-click destination
// (Mounted.Construction.js:129-135).
func (s *shared) amuletTeleport(ev *plugins.ObjectInteractionEvent) bool {
	amulet := s.mountedAmuletOf(ev)
	if amulet == nil {
		return false
	}
	// The left-click option is the destination's option, or
	// the click landed on the destination's own loc.
	for _, dest := range amulet.destinations {
		if ev.Option == dest.option || ev.ObjectID == s.locID(dest.loc) {
			if s.destinationUnlocked(ev.Player, dest) {
				s.mountedTeleport(ev.Player, dest.tile, s.mountedArrival(ev.Player, dest))
			}
			return true
		}
	}
	return false
}

// amuletTeleportMenu opens an amulet's teleport menu
// (Mounted.Construction.js:137-146).
func (s *shared) amuletTeleportMenu(ev *plugins.ObjectInteractionEvent) bool {
	amulet := s.mountedAmuletOf(ev)
	if amulet == nil {
		return false
	}
	p := ev.Player
	pairs := make([]any, 0, (len(amulet.destinations)+1)*2)
	for _, dest := range amulet.destinations {
		dest := dest
		pairs = append(pairs, dest.label, func() {
			if s.destinationUnlocked(p, dest) {
				s.mountedTeleport(p, dest.tile, s.mountedArrival(p, dest))
			}
		})
	}
	pairs = append(pairs, "Nowhere", func() {})
	s.multiPrompt(p, amulet.teleportTitle, pairs...)
	return true
}

// amuletConfiguration configures an amulet's left-click
// destination (Mounted.Construction.js:148-168). The choice
// is stored in the house save's mounted-display extra state
// (furnitureKey -> loc id, 0 for Nowhere) for Slice B's
// instance to draw.
func (s *shared) amuletConfiguration(ev *plugins.ObjectInteractionEvent) bool {
	amulet := s.mountedAmuletOf(ev)
	if amulet == nil {
		return false
	}
	house := houseFor(ev.Player)
	if house == nil {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can change that.")
		return true
	}
	_, pos, _, _, hotspot := s.findFurniture(p, ev.ObjectID)
	if hotspot == "" {
		return false
	}
	pairs := make([]any, 0, (len(amulet.destinations)+1)*2)
	for _, dest := range amulet.destinations {
		dest := dest
		pairs = append(pairs, dest.label, func() {
			if houseFor(p) != house {
				return
			}
			extraMap(house.Save, "c1-mounted-display")[furnitureKey(pos, hotspot)] = s.locID(dest.loc)
		})
	}
	pairs = append(pairs, "Nowhere", func() {
		if houseFor(p) != house {
			return
		}
		extraMap(house.Save, "c1-mounted-display")[furnitureKey(pos, hotspot)] = 0
	})
	s.multiPrompt(p, amulet.configTitle, pairs...)
	return true
}

// useTabletOnMounted uses an ancient tablet on a mounted
// Xeric's talisman (Mounted.Construction.js:122-127). The
// unlock is the worn talisman's plugin's to answer.
func (s *shared) useTabletOnMounted(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	if s.mountedAmuletOf(&plugins.ObjectInteractionEvent{Player: ev.Player, ObjectID: ev.ObjectID}) == nil {
		return false
	}
	request := map[string]any{"player": ev.Player, "handled": false}
	s.emitEvent("xerics-talisman:unlock-honour", request)
	if handled, _ := request["handled"].(bool); handled {
		ev.Handled = true
		return true
	}
	return false
}

// registerMounted wires the mounted glory, mythical cape and
// amulets (Mounted.Construction.js attachMountedItems:177-183).
func (s *shared) registerMounted(api *plugins.Api) {
	gloryOptions := map[string]plugins.ObjectInteractionHandler{}
	for _, dest := range mountedGloryDestinations {
		gloryOptions[dest.label] = func(ev *plugins.ObjectInteractionEvent) bool {
			return s.gloryTeleport(ev)
		}
	}
	api.OnObjectInteractionNamed("Amulet of Glory", gloryOptions)
	api.OnObjectInteractionNamed("Mythical cape", map[string]plugins.ObjectInteractionHandler{
		"Teleport": func(ev *plugins.ObjectInteractionEvent) bool { return s.mythicalCapeTeleport(ev) },
	})
	for i := range mountedAmulets {
		amulet := &mountedAmulets[i]
		options := map[string]plugins.ObjectInteractionHandler{
			"Teleport menu": func(ev *plugins.ObjectInteractionEvent) bool { return s.amuletTeleportMenu(ev) },
			"Configuration": func(ev *plugins.ObjectInteractionEvent) bool { return s.amuletConfiguration(ev) },
		}
		for _, dest := range amulet.destinations {
			options[dest.option] = func(ev *plugins.ObjectInteractionEvent) bool {
				return s.amuletTeleport(ev)
			}
		}
		api.OnObjectInteractionNamed(amulet.name, options)
	}
	api.OnItemOnObjectNamed("Ancient tablet", "Xeric's Talisman", func(ev *plugins.ItemOnObjectEvent) bool {
		return s.useTabletOnMounted(ev)
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
