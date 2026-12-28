package construction

import (
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Stairs.Construction.js (232 lines): staircases
// between the house's floors (room-to-room movement within
// the house).
//
// Rooms on different floors share X/Y and differ only in Z,
// so climbing is a MovePlayerTo with Z +/- 1. Building a
// room through a staircase needs Slice B's room placement
// (validation, door connections, materials) and fails closed
// here with the "cannot connect" message. The ladders:climb
// claim (a *ladders.ClimbClaimEvent) keeps the generic
// ladder handlers off house staircases.

// stair is one staircase buildable: which way it climbs,
// whether it is a ladder (the reach-for-ladder animation),
// and its paired buildable on the other floor.
type stair struct {
	up     bool
	ladder bool
	pair   string
}

// stairs maps staircase buildable keys to their direction.
var stairs = map[string]stair{
	"OAK_STAIRCASE_UP":        {up: true, pair: "OAK_STAIRCASE_DOWN"},
	"OAK_STAIRCASE_DOWN":      {up: false, pair: "OAK_STAIRCASE_UP"},
	"TEAK_STAIRCASE_UP":       {up: true, pair: "TEAK_STAIRCASE_DOWN"},
	"TEAK_STAIRCASE_DOWN":     {up: false, pair: "TEAK_STAIRCASE_UP"},
	"MARBLE_STAIRCASE_UP":     {up: true, pair: "MARBLE_STAIRCASE_DOWN"},
	"MARBLE_STAIRCASE_DOWN":   {up: false, pair: "MARBLE_STAIRCASE_UP"},
	"SPIRAL_STAIRCASE":        {up: true, pair: "SPIRAL_STAIRCASE"},
	"MARBLE_SPIRAL_STAIRCASE": {up: true, pair: "MARBLE_SPIRAL_STAIRCASE"},
	"DUNGEON_ENTRANCE":        {up: false, pair: "DUNGEON_STAIRS"},
	"OAK_TRAPDOOR":            {up: false, ladder: true, pair: "OAK_LADDER"},
	"TEAK_TRAPDOOR":           {up: false, ladder: true, pair: "TEAK_LADDER"},
	"MAHOGANY_TRAPDOOR":       {up: false, ladder: true, pair: "MAHOGANY_LADDER"},
	"OAK_LADDER":              {up: true, ladder: true, pair: "OAK_TRAPDOOR"},
	"TEAK_LADDER":             {up: true, ladder: true, pair: "TEAK_TRAPDOOR"},
	"MAHOGANY_LADDER":         {up: true, ladder: true, pair: "MAHOGANY_TRAPDOOR"},
}

// dungeonStaircases are the dungeon stair buildables
// (Stairs.Construction.js DUNGEON_STAIRCASES).
var dungeonStaircases = map[string]bool{
	"DUNGEON_STAIRS": true, "DUNGEON_ENTRANCE": true,
}

// roomAbove maps a room key to the room that sits above it
// (Stairs.Construction.js ROOM_ABOVE).
var roomAbove = map[string]string{
	"SKILL_HALL_UP":  "SKILL_HALL_DOWN",
	"QUEST_HALL_UP":  "QUEST_HALL_DOWN",
	"DUNGEON_STAIRS": "SKILL_HALL_DOWN",
	"OUBLIETTE":      "THRONE_ROOM",
}

// roomBelow maps a room key to the room that sits below it
// (Stairs.Construction.js ROOM_BELOW).
var roomBelow = map[string]string{
	"SKILL_HALL_DOWN": "SKILL_HALL_UP",
	"QUEST_HALL_DOWN": "QUEST_HALL_UP",
	"SKILL_HALL_UP":   "DUNGEON_STAIRS",
	"QUEST_HALL_UP":   "DUNGEON_STAIRS",
	"GARDEN":          "DUNGEON_STAIRS",
	"THRONE_ROOM":     "OUBLIETTE",
}

// stairAt returns the staircase an event clicked, when the
// player is in a house.
func (s *shared) stairAt(ev *plugins.ObjectInteractionEvent) (stair, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return stair{}, false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return stair{}, false
	}
	st, ok := stairs[b.Key]
	return st, ok
}

// climbStair climbs a staircase (Stairs.Construction.js:40-70).
// Ladders animate with human_reachforladder and move a tick
// later; staircases move at once.
func (s *shared) climbStair(ev *plugins.ObjectInteractionEvent) bool {
	st, ok := s.stairAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	loc := p.Location()
	target := game.Location{X: loc.X, Y: loc.Y, Z: loc.Z}
	if st.up {
		target.Z++
	} else {
		target.Z--
	}
	if st.ladder {
		p.PerformAnimation(s.seqID("human_reachforladder"), 0)
		s.schedule(1, func() {
			if houseFor(p) != nil {
				game.MovePlayerTo(p, target)
			}
		})
		return true
	}
	game.MovePlayerTo(p, target)
	return true
}

// buildRoomThroughStair refuses to build a room through a
// staircase (Stairs.Construction.js:72-110): room placement
// is Slice B's, so the build fails closed.
func (s *shared) buildRoomThroughStair(ev *plugins.ObjectInteractionEvent) bool {
	st, ok := s.stairAt(ev)
	if !ok {
		return false
	}
	_ = st
	p := ev.Player
	if !isBuildingMode(p) {
		return false
	}
	p.SendMessage("You cannot connect a room here.")
	return true
}

// stairRemovalWarning answers the room-removal warning for a
// staircase (Stairs.Construction.js BASEMENT_FROM_GROUND /
// BASEMENT_LEVEL / UPPER_FROM_GROUND).
func (s *shared) stairRemovalWarning(payload any) {
	ev, ok := payload.(*RoomRemovingEvent)
	if !ok || ev == nil || ev.Room == nil {
		return
	}
	hasStair := false
	hasDungeonStair := false
	for _, key := range ev.Room.FurnitureMap() {
		if _, isStair := stairs[key]; isStair {
			hasStair = true
		}
		if dungeonStaircases[key] {
			hasDungeonStair = true
		}
	}
	if !hasStair {
		return
	}
	switch ev.Position.Floor {
	case 0:
		if hasDungeonStair {
			ev.Warning = "Removing this room will remove the dungeon stairs."
		} else {
			ev.Warning = "Removing this room will remove the staircase."
		}
	case 1:
		if hasDungeonStair {
			ev.Warning = "Removing this room will remove the dungeon entrance."
		} else {
			ev.Warning = "Removing this room will remove the staircase to the upper floor."
		}
	default:
		ev.Warning = "Removing this room will remove the staircase."
	}
}

// claimHouseLadder claims a house staircase's ladder click
// (Stairs.Construction.js ladders:climb): the generic ladder
// handlers never run on house stairs.
func (s *shared) claimHouseLadder(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if houseFor(req.Player) == nil {
		return
	}
	b := s.buildableForObjectID(req.ObjectID)
	if b == nil {
		return
	}
	if _, isStair := stairs[b.Key]; isStair {
		req.Handled = true
	}
}

// registerStairs wires the staircases
// (Stairs.Construction.js attachStairs:112-232).
func (s *shared) registerStairs(api *plugins.Api) {
	// Before-hook: a house staircase's climb options are
	// owned by this plugin and must be claimed before the
	// normal handlers run. The Ladders plugin's named
	// "Staircase" handler runs first in the live load order
	// (this package imports ladders for the claim type, so
	// ladders' init — and registration — runs first) and its
	// climbDownOption returns true once construction claims
	// the click via ladders:climb, which stops the gate
	// before the generic handler below ever runs — the
	// click then does nothing at all (Bug 11, found live
	// 2026-11-30). Claiming here only for actual staircase
	// buildables in a house; anything else falls through
	// to the normal handlers.
	api.OnBeforeObjectInteraction(func(ev *plugins.ObjectInteractionEvent) {
		if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
			return
		}
		switch ev.Option {
		case "climb", "climb-up", "climb-down":
			if s.climbStair(ev) {
				ev.Handled = true
			}
		}
	})
	// Named by the staircase's display name; the generic
	// object handler below covers every staircase buildable
	// regardless of its display name.
	api.OnObjectInteraction(func(ev *plugins.ObjectInteractionEvent) {
		if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
			return
		}
		switch ev.Option {
		case "climb", "climb-up", "climb-down":
			if s.climbStair(ev) {
				ev.Handled = true
			}
		case "build":
			if s.buildRoomThroughStair(ev) {
				ev.Handled = true
			}
		}
	})
	api.OnCustomEvent("ladders:climb", func(payload any) {
		s.claimHouseLadder(payload)
	})
	api.OnCustomEvent("construction:room-removing", func(payload any) {
		s.stairRemovalWarning(payload)
	})
}
