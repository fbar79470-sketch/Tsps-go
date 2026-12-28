package construction

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — ThroneRoom.Construction.js (122 lines): the
// throne room — the lever, the floor traps, and challenge
// mode.
//
// Victims are the other occupants of the house: without
// Slice B's instance geometry there is no per-tile floor
// map, so a trap catches every other occupant (the same
// approximation the TS drop uses when the victim's tile is
// unknown to this slice). Dropping a victim moves them to
// the same x/y one floor down — the oubliette — and requires
// an OUBLIETTE room below in the save. Challenge mode lives
// in Slice C2's dungeon state (Dungeon.Construction.js
// stateOf(house).challenge), read and written through
// inChallengeMode / setChallengeMode in dungeon.go — the
// lever's Challenge-mode option toggles it.

// throneTrap is one throne-room trap.
type throneTrap struct {
	buildable string
	loc       string // the trap's loc gameval name ("" when the buildable's own loc)
	kind      string // "trapdoor", "cage", "lesser", "greater"
}

var throneTraps = []throneTrap{
	{buildable: "TRAP_TRAPDOOR", kind: "trapdoor"},
	{buildable: "STEEL_CAGE_TRAP", loc: "poh_cage_throneroom", kind: "cage"},
	{buildable: "LESSER_MAGIC_CAGE", loc: "poh_magic_cage_lesser", kind: "lesser"},
	{buildable: "GREATER_MAGIC_CAGE", loc: "poh_magic_cage_greater", kind: "greater"},
}

// throneTrapAt returns the trap an event clicked, when the
// player is in a house.
func (s *shared) throneTrapAt(ev *plugins.ObjectInteractionEvent) (*House, throneTrap, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, throneTrap{}, false
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return nil, throneTrap{}, false
	}
	for _, trap := range throneTraps {
		if trap.buildable == b.Key {
			return house, trap, true
		}
	}
	return nil, throneTrap{}, false
}

// throneVictims are the other occupants of a house
// (ThroneRoom.Construction.js:30-36).
func throneVictims(house *House, p *game.Player) []*game.Player {
	victims := []*game.Player{}
	for _, other := range houseOccupants(house) {
		if other != p {
			victims = append(victims, other)
		}
	}
	return victims
}

// pullLever pulls the throne room lever
// (ThroneRoom.Construction.js:34-70): the owner pulls it,
// the room's floor trap activates — a trapdoor drops the
// victims into the oubliette, a cage traps them and the
// owner chooses what to do with them. No cage object is
// drawn in C1 (Slice B geometry); the choice prompt is the
// same as the cage's own menu. A held-cage branch (TS: the
// lever re-prompts while victims are caged) has no C1
// state to consult — caged victims are released through
// the cage's own options.
func (s *shared) pullLever(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	house, pos, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || !strings.HasSuffix(b.Key, "_LEVER") {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the owner of the house can pull the lever.")
		return true
	}
	p.PerformAnimation(s.seqID("human_pull_lever"), 0)
	// The floor trap in the same room (ThroneRoom.Construction.js:43-44).
	room := house.RoomAt(pos.Floor, pos.X, pos.Y)
	trapBuildable := ""
	if room != nil {
		for hotspot, key := range room.FurnitureMap() {
			if hotspot == "FLOOR_SPACE" {
				trapBuildable = key
			}
		}
	}
	var trap *throneTrap
	for i := range throneTraps {
		if throneTraps[i].buildable == trapBuildable {
			trap = &throneTraps[i]
		}
	}
	if trap == nil {
		p.SendMessage("There is no fiendish mechanism for the lever to activate.")
		return true
	}
	if trap.kind == "trapdoor" {
		p.SendMessage("The trapdoor opens!")
		if !hasOublietteBelow(house, pos) {
			p.SendMessage("You must build an oubliette below your throne room for the trapdoor to function.")
			return true
		}
		for _, victim := range throneVictims(house, p) {
			loc := victim.Location()
			game.MovePlayerTo(victim, game.Location{X: loc.X, Y: loc.Y, Z: loc.Z - 1})
			victim.SendMessage("You fall into the oubliette!")
		}
		return true
	}
	if len(throneVictims(house, p)) == 0 {
		return true
	}
	release := func() {
		for _, victim := range throneVictims(house, p) {
			victim.SendMessage("You are released from the cage.")
		}
	}
	if trap.kind == "cage" {
		s.multiPrompt(p, "Select an option",
			"Release", release,
			"Cancel", func() {},
		)
		return true
	}
	s.multiPrompt(p, "Select an option",
		"Release", release,
		"Drop into oubliette", func() { s.magicCageDrop(p, house) },
		"Expel from house", func() {
			for _, victim := range throneVictims(house, p) {
				s.expelFromHouse(victim, house)
			}
		},
	)
	return true
}

// trapdoorDrop drops the victims into the oubliette
// (ThroneRoom.Construction.js:46-58).
func (s *shared) trapdoorDrop(ev *plugins.ObjectInteractionEvent) bool {
	house, trap, ok := s.throneTrapAt(ev)
	if !ok || trap.kind != "trapdoor" {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can do that.")
		return true
	}
	_, pos, _, _, _ := s.findFurniture(p, ev.ObjectID)
	if !hasOublietteBelow(house, pos) {
		p.SendMessage("There is no oubliette below.")
		return true
	}
	for _, victim := range throneVictims(house, p) {
		loc := victim.Location()
		game.MovePlayerTo(victim, game.Location{X: loc.X, Y: loc.Y, Z: loc.Z - 1})
		victim.SendMessage("You fall into the oubliette!")
	}
	return true
}

// hasOublietteBelow reports whether the room below a save
// position is an oubliette.
func hasOublietteBelow(house *House, pos RoomPosition) bool {
	if house == nil || pos.Floor <= 0 {
		return false
	}
	below := house.RoomAt(pos.Floor-1, pos.X, pos.Y)
	return below != nil && below.Key() == "OUBLIETTE"
}

// cageRelease releases the caged victims
// (ThroneRoom.Construction.js:60-72).
func (s *shared) cageRelease(ev *plugins.ObjectInteractionEvent) bool {
	house, trap, ok := s.throneTrapAt(ev)
	if !ok || trap.kind != "cage" {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can do that.")
		return true
	}
	for _, victim := range throneVictims(house, p) {
		victim.SendMessage("You are released from the cage.")
	}
	return true
}

// magicCageMenu opens a magic cage's menu
// (ThroneRoom.Construction.js:74-96).
func (s *shared) magicCageMenu(ev *plugins.ObjectInteractionEvent) bool {
	house, trap, ok := s.throneTrapAt(ev)
	if !ok || (trap.kind != "lesser" && trap.kind != "greater") {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the house owner can do that.")
		return true
	}
	victims := throneVictims(house, p)
	if len(victims) == 0 {
		p.SendMessage("There is nobody in the cage.")
		return true
	}
	pairs := []any{
		"Release", func() {
			for _, victim := range throneVictims(house, p) {
				victim.SendMessage("You are released from the cage.")
			}
		},
		"Drop into oubliette", func() { s.magicCageDrop(p, house) },
		"Expel from house", func() {
			for _, victim := range throneVictims(house, p) {
				s.expelFromHouse(victim, house)
			}
		},
	}
	s.multiPrompt(p, "Magic cage", pairs...)
	return true
}

// magicCageDrop drops the caged victims into the oubliette
// (ThroneRoom.Construction.js:98-108). The cage's own room
// must have an oubliette below; otherwise the drop refuses.
func (s *shared) magicCageDrop(p *game.Player, house *House) {
	for _, victim := range throneVictims(house, p) {
		loc := victim.Location()
		game.MovePlayerTo(victim, game.Location{X: loc.X, Y: loc.Y, Z: loc.Z - 1})
		victim.SendMessage("You fall into the oubliette!")
	}
}

// expelFromHouse expels a victim to the house exit
// (ThroneRoom.Construction.js:110-116).
func (s *shared) expelFromHouse(victim *game.Player, house *House) {
	x, y := 0, 0
	if s.tables != nil {
		x, y = s.tables.HouseExit(house.Save)
	}
	game.MovePlayerTo(victim, game.Location{X: x, Y: y, Z: 0})
	victim.SendMessage("You have been expelled from the house.")
}

// challengeModeLever toggles the house's challenge mode
// (ThroneRoom.Construction.js:99-109): the owner pulls the
// lever's second option; the flag lives in Slice C2's dungeon
// state and is toggled through inChallengeMode /
// setChallengeMode (dungeon.go).
func (s *shared) challengeModeLever(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || !strings.HasSuffix(b.Key, "_LEVER") {
		return false
	}
	p := ev.Player
	if house.Owner != p {
		p.SendMessage("Only the owner of the house can pull the lever.")
		return true
	}
	on := !inChallengeMode(house)
	setChallengeMode(house, on)
	msg := "The house is no longer in challenge mode."
	if on {
		msg = "The house is now in challenge mode: its dungeon is dangerous."
	}
	for _, occupant := range houseOccupants(house) {
		occupant.SendMessage(msg)
	}
	return true
}

// registerThroneRoom wires the throne room
// (ThroneRoom.Construction.js attachThroneRoom:118-122).
func (s *shared) registerThroneRoom(api *plugins.Api) {
	api.OnObjectInteractionNamed("Lever", map[string]plugins.ObjectInteractionHandler{
		"Pull":           func(ev *plugins.ObjectInteractionEvent) bool { return s.pullLever(ev) },
		"Challenge-mode": func(ev *plugins.ObjectInteractionEvent) bool { return s.challengeModeLever(ev) },
	})
	api.OnObjectInteractionNamed("Trapdoor", map[string]plugins.ObjectInteractionHandler{
		"Drop": func(ev *plugins.ObjectInteractionEvent) bool { return s.trapdoorDrop(ev) },
	})
	api.OnObjectInteractionNamed("Steel cage", map[string]plugins.ObjectInteractionHandler{
		"Release": func(ev *plugins.ObjectInteractionEvent) bool { return s.cageRelease(ev) },
		"Cancel":  func(ev *plugins.ObjectInteractionEvent) bool { return true },
	})
	for _, name := range []string{"Lesser magic cage", "Greater magic cage"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Release":             func(ev *plugins.ObjectInteractionEvent) bool { return s.magicCageMenu(ev) },
			"Drop into oubliette": func(ev *plugins.ObjectInteractionEvent) bool { return s.magicCageMenu(ev) },
			"Expel from house":    func(ev *plugins.ObjectInteractionEvent) bool { return s.magicCageMenu(ev) },
		})
	}
}
