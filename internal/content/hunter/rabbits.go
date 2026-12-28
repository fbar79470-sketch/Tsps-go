package hunter

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rabbits.Hunter.js — rabbit snares + ferret flush.
// Citations are line numbers in Rabbits.Hunter.js.

// rabbitTravel is the rabbit-travel spotanim
// (Rabbits.Hunter.js:7).
const rabbitTravelGraphic = 943

// rabbitRun is one flushed rabbit running for a snare
// (Rabbits.Hunter.js flush, :36-55).
type rabbitRun struct {
	player *game.Player
	trap   *hunterTrap
	due    int64
}

// rabbitHoleGroups are the three rabbit-hole groups
// (Rabbits.Hunter.js flush, :29-31).
var rabbitHoleGroups = [][][2]int{
	{{2323, 3533}, {2328, 3524}, {2329, 3537}, {2336, 3525}, {2337, 3535}, {2339, 3530}},
	{{2308, 3633}, {2313, 3628}, {2314, 3639}, {2320, 3627}, {2322, 3638}, {2326, 3632}},
	{{2325, 3608}, {2328, 3612}, {2329, 3604}, {2334, 3605}, {2334, 3613}, {2338, 3608}},
}

// ensureRabbitState allocates the rabbit state maps.
func (s *shared) ensureRabbitState() {
	if s.rabbitState == nil {
		s.rabbitState = &rabbitState{}
	}
	if s.rabbitState.holes == nil {
		s.rabbitState.holes = map[*game.GameObject]int64{}
	}
	if s.rabbitState.runs == nil {
		s.rabbitState.runs = map[*rabbitRun]bool{}
	}
}

// registerRabbits wires the Rabbits hooks
// (Hunter.plugin.js:67): the "Rabbit hole" Flush action; the
// ferret-on-hole use rides the object-use dispatch
// (rabbitUse).
func (s *shared) registerRabbits(api *plugins.Api) {
	s.ensureRabbitState()
	api.OnObjectInteractionNamed("Rabbit hole", map[string]plugins.ObjectInteractionHandler{
		"Flush": s.rabbitFlush,
	})
}

// rabbitFlush is Rabbits.flush (Rabbits.Hunter.js:9-58).
func (s *shared) rabbitFlush(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if object.ID() != s.hunterLocID("RABBIT_HOLE") {
		return false
	}
	if !s.nearbyObject(p, object, 2) || !requireLevel(p, 27, game.SkillHunter) {
		return true
	}
	if !s.questComplete(p, "eagles_peak") {
		p.SendMessage("Complete Eagles' Peak before hunting rabbits.")
		return true
	}
	ferret := s.hunterItemID("FERRET")
	if !p.Inventory().Contains(ferret) {
		p.SendMessage("You need a ferret to flush this hole.")
		return true
	}
	s.ensureRabbitState()
	if _, ok := s.rabbitState.holes[object]; ok {
		p.SendMessage("There are no rabbits in this hole at the moment.")
		return true
	}
	s.begin(p, 2, animSmall, func() {
		if _, ok := s.rabbitState.holes[object]; ok {
			return
		}
		if !requireLevel(p, 27, game.SkillHunter) || !p.Inventory().Contains(ferret) {
			return
		}
		var group [][2]int
		for _, g := range rabbitHoleGroups {
			for _, tile := range g {
				if tile[0] == object.Location().X && tile[1] == object.Location().Y {
					group = g
				}
			}
		}
		if group == nil {
			return
		}
		source := roll(0, len(group)-1)
		destination := (source + roll(1, len(group)-1)) % len(group)
		sx, sy := group[source][0], group[source][1]
		ex, ey := group[destination][0], group[destination][1]
		path := [][2]int{}
		for x, y := sx, sy; x != ex || y != ey; {
			x += signInt(ex - x)
			y += signInt(ey - y)
			path = append(path, [2]int{x, y})
		}
		var trap *hunterTrap
		if s.trapState != nil {
			for t := range s.trapState.traps {
				if t.player != p || t.kind != "rabbit" || t.state != "idle" || t.area != object.PrivateArea() {
					continue
				}
				for _, tile := range path {
					if t.location.X == tile[0] && t.location.Y == tile[1] {
						trap = t
					}
				}
			}
		}
		s.rabbitState.holes[object] = s.tick + 20
		if mathRandFloat64() >= probability(190, 255, level(p, game.SkillHunter)) {
			s.exchange(p, []itemAmount{{ID: ferret, Amount: 1}}, nil, true)
			p.SendMessage("Your ferret escapes after flushing the rabbit.")
		}
		start := game.Location{X: sx, Y: sy, Z: object.Location().Z}
		end := game.Location{X: ex, Y: ey, Z: start.Z}
		if trap != nil {
			end = trap.location
		}
		ticks := maxInt(1, int(math.Ceil(distance(start, end)/2)))
		for _, viewer := range s.pitViewers(p, &hunterTrap{player: p, area: p.PrivateArea()}) {
			hunterSendProjectile(viewer, start, end, ticks*30, rabbitTravelGraphic)
		}
		if trap != nil {
			s.rabbitState.runs[&rabbitRun{player: p, trap: trap, due: s.tick + int64(ticks)}] = true
		} else {
			p.SendMessage("The rabbit runs between the holes and escapes your snares.")
		}
	}, nil)
	return true
}

// rabbitUse is Rabbits.use (Rabbits.Hunter.js:60-63), the
// ferret-on-hole step of the object-use dispatch.
func (s *shared) rabbitUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if event.ItemID != s.hunterItemID("FERRET") || event.ObjectID != s.hunterLocID("RABBIT_HOLE") {
		return false
	}
	s.rabbitFlush(&plugins.ObjectInteractionEvent{Player: event.Player, Object: event.Object, ObjectID: event.ObjectID})
	return true
}

// processRabbits is Rabbits.process (Rabbits.Hunter.js:65-77).
func (s *shared) processRabbits() {
	if s.rabbitState == nil {
		return
	}
	for object, due := range s.rabbitState.holes {
		if s.tick >= due {
			delete(s.rabbitState.holes, object)
		}
	}
	for run := range s.rabbitState.runs {
		if s.tick < run.due {
			continue
		}
		delete(s.rabbitState.runs, run)
		p, trap := run.player, run.trap
		if !active(p) || s.trapState == nil || !s.trapState.traps[trap] || trap.state != "idle" ||
			trap.area != p.PrivateArea() || level(p, game.SkillHunter) < 27 {
			continue
		}
		creature := &CreatureRow{
			Key: "RABBIT", NPC: s.hunterNPCID("RABBIT"), Trap: "rabbit", Level: 27, XP: 144,
			Caught: s.hunterLocID("RABBIT_SNARE_2"),
			Loot: []CreatureLootRow{
				{Item: s.hunterItemID("BONES"), Min: 1, Max: 1},
				{Item: s.hunterItemID("RAW_RABBIT"), Min: 1, Max: 1},
				{Item: s.hunterItemID("RABBIT_FOOT"), Min: 1, Max: 1},
			},
		}
		s.setTrapState(trap, "caught", creature, 0)
		p.SendMessage("Your ferret flushes a rabbit into your snare.")
	}
}

// shutdownRabbits is Rabbits.shutdown (Rabbits.Hunter.js:78).
func (s *shared) shutdownRabbits() {
	if s.rabbitState == nil {
		return
	}
	s.rabbitState.holes = map[*game.GameObject]int64{}
	s.rabbitState.runs = map[*rabbitRun]bool{}
}
