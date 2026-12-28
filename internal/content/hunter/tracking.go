package hunter

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tracking.Hunter.js — tracking: 5 pursuit species, noose
// wand, ring of pursuit (10 persisted charges), trail varbits.
// Trail coordinates/varbits adapted from GregHib/void
// (BSD-3-Clause); trail generation and handlers are local
// implementations. Citations are line numbers in
// Tracking.Hunter.js.

// Tracking constants (Tracking.Hunter.js:9-13).
const (
	// trackingTrailTicks is the trail's 300-tick lifetime
	// (Tracking.Hunter.js inspect / catchPrey: due H.tick + 300).
	trackingTrailTicks = 300
	// trackingMaxCharges is the ring of pursuit's 10 charges.
	trackingMaxCharges = 10
)

// trackingObjectNames is the Hunter.plugin.js object list
// wired to Runtime.inspect / Runtime.attack.
var trackingObjectNames = []string{
	"Burrow", "Bush", "Plant", "Snow drift", "Disturbed sand",
	"Tunnel", "Hollow log", "Cactus", "Rockslide", "Jungle plant",
	"Rock", "Mushroom", "Smelly mushroom", "Muddy patch",
	"Seaweed", "Driftwood",
}

// trackingTrail is one Tracking.Hunter.js trails entry:
// { path, step, area, origin, due } plus the pursuit
// reveal flag.
type trackingTrail struct {
	path     []*TrackingSegmentRow
	step     int
	area     *game.PrivateArea
	origin   game.Location
	due      int64
	revealed bool
}

// trackingMaps lazily initialises the tracking maps.
func (s *shared) trackingMaps() {
	if s.trackingState == nil {
		s.trackingState = &trackingState{}
	}
	if s.trackingState.trails == nil {
		s.trackingState.trails = map[*game.Player]*trackingTrail{}
	}
}

// registerTracking wires the Tracking hooks
// (Hunter.plugin.js: the Burrow/Bush/... object actions and
// the Ring of pursuit item actions).
//
// NOTE: "Rock", "Bush" and "Tunnel" are also owned by Workers
// B/D ("Rock" {Trap: Dungeon.rock}, "Bush" {Rustle},
// "Tunnel" {Enter, Pay: Ceto}); addObjectByName keeps separate
// hook entries per registration, so this registers the
// Inspect/Search/Attack map independently — it does not merge.
func (s *shared) registerTracking(api *plugins.Api) {
	s.trackingMaps()
	for _, name := range trackingObjectNames {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Inspect": s.inspect,
			"Search":  s.inspect,
			"Attack":  s.attack,
		})
	}
	api.OnItemActionNamed("Ring of pursuit", map[string]plugins.ItemActionHandler{
		"Check": s.trackingCheckRing,
		"Break": s.trackingBreakRing,
	}, nil)
}

// processTracking advances the tracking states on the Hunter
// tick (Tracking.Hunter.js process).
func (s *shared) processTracking() {
	s.trackingMaps()
	for p, state := range s.trackingState.trails {
		if s.tick >= state.due || state.area != p.PrivateArea() || distance(state.origin, p.Location()) > 64 {
			s.clearTracking(p)
		}
	}
}

// clearTracking is Tracking.Hunter.js clear: clears a player's
// trail varbits and drops the trail. It is also the cleanup
// step the runtime calls on logout / disconnect / death.
func (s *shared) clearTracking(p *game.Player) {
	if p == nil {
		return
	}
	s.trackingMaps()
	state := s.trackingState.trails[p]
	if state == nil {
		return
	}
	for _, segment := range state.path {
		hunterSendVarbit(p, segment.Varbit, 0)
	}
	delete(s.trackingState.trails, p)
}

// trackingNear is Tracking.Hunter.js near: same plane, Chebyshev
// within range.
func trackingNear(a, b game.Location, rng int) bool {
	if a.Z != b.Z {
		return false
	}
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	return dx <= rng
}

// trackingGenerate is Tracking.Hunter.js generate.
func (s *shared) trackingGenerate(first *TrackingSegmentRow) []*TrackingSegmentRow {
	if first == nil || !s.tablesOK() {
		return nil
	}
	def := s.tables.TrackingCreatures[first.Kebbit]
	if def == nil {
		return nil
	}
	var original []*TrackingSegmentRow
	for _, segment := range s.tables.TrackingSegments {
		if segment.Kebbit != first.Kebbit {
			continue
		}
		if !segment.Burrow || first.Kebbit == "polar_kebbit" {
			original = append(original, segment)
		}
	}
	pool := append([]*TrackingSegmentRow{}, original...)
	for _, segment := range original {
		reversed := *segment
		reversed.Start, reversed.End = segment.End, segment.Start
		reversed.Inverted = !segment.Inverted
		reversed.Burrow = false
		pool = append(pool, &reversed)
	}
	path := []*TrackingSegmentRow{first}
	var finalPath []*TrackingSegmentRow
	if trackingFinalsContain(def.Finals, first.End) {
		finalPath = append([]*TrackingSegmentRow{}, path...)
	}
	for i := 0; i < 12; i++ {
		previous := path[len(path)-1]
		var possible []*TrackingSegmentRow
		for _, segment := range pool {
			used := false
			for _, step := range path {
				if step.Varbit == segment.Varbit {
					used = true
					break
				}
			}
			if used {
				continue
			}
			if previous.Tunnel {
				if segment.Tunnel && trackingNear(segment.Start, previous.End, 5) && segment.Start != previous.End {
					possible = append(possible, segment)
				}
			} else if segment.Start == previous.End {
				possible = append(possible, segment)
			}
		}
		if len(possible) == 0 {
			break
		}
		path = append(path, possible[roll(0, len(possible)-1)])
		if trackingFinalsContain(def.Finals, path[len(path)-1].End) {
			finalPath = append([]*TrackingSegmentRow{}, path...)
			if len(path) >= def.Limit+1 {
				break
			}
		}
	}
	return finalPath
}

func trackingFinalsContain(finals []game.Location, at game.Location) bool {
	for _, f := range finals {
		if f == at {
			return true
		}
	}
	return false
}

// trackingNearbyObject is nearbyObject for an object-interaction
// event's object (a plugins.GameObject interface in Go; the
// concrete value is a *game.GameObject — the firemaking
// assertion precedent). Unassertable objects fail closed.
func (s *shared) trackingNearbyObject(p *game.Player, obj plugins.GameObject) bool {
	concrete, ok := obj.(*game.GameObject)
	if !ok || concrete == nil {
		return false
	}
	return s.nearbyObject(p, concrete)
}

// trackingInspect is Tracking.Hunter.js inspect, the Tracking
// step of the inspect dispatch (Runtime.Hunter.js inspect).
func (s *shared) trackingInspect(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	position := event.Object.Location()
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if name == "Burrow" {
		var starts []*TrackingSegmentRow
		for _, segment := range s.tables.TrackingSegments {
			if segment.Burrow && trackingNear(segment.Start, position, 2) {
				starts = append(starts, segment)
			}
		}
		if len(starts) == 0 {
			return false
		}
		creature := s.tables.TrackingCreatures[starts[0].Kebbit]
		if creature == nil {
			return false
		}
		if !s.trackingNearbyObject(p, event.Object) || !requireLevel(p, creature.Level, game.SkillHunter) {
			return true
		}
		s.clearTracking(p)
		var path []*TrackingSegmentRow
		for i := 0; i < 10 && path == nil; i++ {
			path = s.trackingGenerate(starts[roll(0, len(starts)-1)])
		}
		if path == nil {
			p.SendMessage("You find no tracks here.")
			return true
		}
		s.trackingMaps()
		state := &trackingTrail{path: path, area: p.PrivateArea(), origin: event.Object.Location(), due: s.tick + trackingTrailTicks}
		s.trackingState.trails[p] = state
		s.players[p] = true
		hunterSendVarbit(p, path[0].Varbit, trackingVarbitValue(path[0].Inverted))
		s.trackingPursuit(p, state)
		p.SendMessage("You discover tracks. Search along the trail to follow them.")
		return true
	}
	s.trackingMaps()
	state := s.trackingState.trails[p]
	if state == nil || !s.trackingNearbyObject(p, event.Object) {
		return false
	}
	s.trackingPursuit(p, state)
	// The visible tracks lead to the object at the current
	// segment's end; searching it reveals the next one.
	current := state.path[state.step]
	var next *TrackingSegmentRow
	if state.step+1 < len(state.path) {
		next = state.path[state.step+1]
	}
	trigger := current.End
	if current.Trigger != nil {
		trigger = *current.Trigger
	}
	if trigger != position && current.End != position {
		p.SendMessage("You find no new tracks here.")
	} else if next != nil {
		state.step++
		state.due = s.tick + trackingTrailTicks
		hunterSendVarbit(p, next.Varbit, trackingVarbitValue(next.Inverted))
		p.SendMessage("You find more tracks.")
	} else {
		p.SendMessage("Something is moving here. Use your noose wand to catch it.")
	}
	return true
}

// trackingVarbitValue is the shown-track varbit value:
// 5 when inverted, 4 otherwise.
func trackingVarbitValue(inverted bool) int {
	if inverted {
		return 5
	}
	return 4
}

// trackingCatchPrey is Tracking.Hunter.js catchPrey, the
// Tracking step of the attack dispatch (Runtime.Hunter.js
// attack).
func (s *shared) trackingCatchPrey(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	s.trackingMaps()
	state := s.trackingState.trails[p]
	if state == nil {
		return false
	}
	if !s.trackingNearbyObject(p, event.Object) {
		return true
	}
	last := state.path[len(state.path)-1]
	noose := s.resolveItemID("NOOSE_WAND")
	if !s.hasTool(p, noose) {
		p.SendMessage("You need a noose wand.")
		return true
	}
	if state.step != len(state.path)-1 || last.End != event.Object.Location() {
		p.SendMessage("You fail to find the creature here.")
		return true
	}
	def := s.tables.TrackingCreatures[last.Kebbit]
	if def == nil {
		return true
	}
	if !requireLevel(p, def.Level, game.SkillHunter) {
		return true
	}
	rewards := make([]itemAmount, 0, len(def.Loot))
	for _, id := range def.Loot {
		rewards = append(rewards, itemAmount{ID: id, Amount: 1})
	}
	if !s.catchExchange(p, nil, rewards, false) {
		p.Inventory().Full()
		return true
	}
	s.begin(p, 2, animNoose, func() {
		if s.trackingState.trails[p] != state || !requireLevel(p, def.Level, game.SkillHunter) ||
			!s.hasTool(p, noose) || !s.catchExchange(p, nil, rewards, true) {
			return
		}
		s.clearTracking(p)
		npcID := s.resolveNPCID(strings.ToUpper(last.Kebbit))
		s.xp(p, def.XP, "tracking", npcID, map[string]any{"creature": strings.ToUpper(last.Kebbit)})
		p.SendMessage(fmt.Sprintf("You catch a %s!", strings.ReplaceAll(last.Kebbit, "_", " ")))
	}, nil)
	return true
}

// trackingCharges is Tracking.Hunter.js charges: the persisted
// ring charges, 1..10, defaulting to 10.
func (s *shared) trackingCharges(p *game.Player) int {
	if p == nil {
		return trackingMaxCharges
	}
	switch n := p.GetAttribute(trackingChargesAttribute).(type) {
	case int:
		if n > 0 && n <= trackingMaxCharges {
			return n
		}
	case int64:
		if n > 0 && n <= trackingMaxCharges {
			return int(n)
		}
	case float64:
		if n > 0 && n <= trackingMaxCharges {
			return int(n)
		}
	}
	return trackingMaxCharges
}

// trackingPursuit is Tracking.Hunter.js pursuit: a worn ring of
// pursuit reveals the whole trail at the cost of one charge.
func (s *shared) trackingPursuit(p *game.Player, state *trackingTrail) {
	if p == nil || state == nil || state.revealed {
		return
	}
	if p.Equipment().ItemAt(game.RingSlot).ID() != s.resolveItemID("RING_OF_PURSUIT") {
		return
	}
	state.revealed = true
	state.step = len(state.path) - 1
	for _, segment := range state.path {
		hunterSendVarbit(p, segment.Varbit, trackingVarbitValue(segment.Inverted))
	}
	left := s.trackingCharges(p) - 1
	stored := left
	if stored == 0 {
		stored = trackingMaxCharges
	}
	p.SetAttribute(trackingChargesAttribute, stored)
	if left == 0 {
		p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
		p.Equipment().RefreshItems()
		p.Flags = p.Flags.Set(game.FlagAppearance)
		p.SendMessage("Your ring of pursuit crumbles to dust.")
	} else {
		p.SendMessage(fmt.Sprintf("Your ring reveals the entire trail. It has %d charges remaining.", left))
	}
}

// trackingCheckRing is Tracking.Hunter.js checkRing.
func (s *shared) trackingCheckRing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage(fmt.Sprintf("Your ring of pursuit has %d charges remaining.", s.trackingCharges(event.Player)))
	return true
}

// trackingBreakRing is Tracking.Hunter.js breakRing.
func (s *shared) trackingBreakRing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if s.exchange(event.Player, []itemAmount{{ID: event.ItemID, Amount: 1}}, nil, true) {
		event.Player.SetAttribute(trackingChargesAttribute, trackingMaxCharges)
		event.Player.SendMessage("You break the ring of pursuit.")
	}
	return true
}
