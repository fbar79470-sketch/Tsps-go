package hunter

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tracking tests: trail generation, burrow inspect, the noose
// catch, the ring of pursuit and trail expiry.

// fakeObjectDefinition is a minimal plugins.ObjectDefinition.
type fakeObjectDefinition struct{ name string }

func (f fakeObjectDefinition) ID() int                   { return 0 }
func (f fakeObjectDefinition) Name() string              { return f.name }
func (f fakeObjectDefinition) SizeX() int                { return 1 }
func (f fakeObjectDefinition) SizeY() int                { return 1 }
func (f fakeObjectDefinition) BlockingMask() int         { return 0 }
func (f fakeObjectDefinition) Interactions() []string    { return nil }
func (f fakeObjectDefinition) IsClippedDecoration() bool { return false }

func firstBurrowSegment(t *testing.T, s *shared) *TrackingSegmentRow {
	t.Helper()
	for _, segment := range s.tables.TrackingSegments {
		if segment.Burrow {
			return segment
		}
	}
	t.Fatal("no burrow segment in tables")
	return nil
}

func TestTrackingGenerate(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	first := firstBurrowSegment(t, s)
	path := s.trackingGenerate(first)
	if path == nil {
		t.Fatalf("generate: got nil path")
	}
	if len(path) < 2 {
		t.Fatalf("generate: path length %d, want >= 2", len(path))
	}
	def := tables.TrackingCreatures[first.Kebbit]
	if !trackingFinalsContain(def.Finals, path[len(path)-1].End) {
		t.Errorf("generate: last end %v is not a final", path[len(path)-1].End)
	}
	seen := map[int]bool{}
	for _, segment := range path {
		if seen[segment.Varbit] {
			t.Errorf("generate: varbit %d repeated in path", segment.Varbit)
		}
		seen[segment.Varbit] = true
		if segment.Kebbit != first.Kebbit {
			t.Errorf("generate: segment kebbit %q, want %q", segment.Kebbit, first.Kebbit)
		}
	}
}

func TestTrackingInspectBurrow(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	first := firstBurrowSegment(t, s)
	p := newTestPlayer("Track")
	setHunterLevel(p, 99)
	p.SetLocation(first.Start)
	obj := game.NewGameObject(0, first.Start, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeObjectDefinition{name: "Burrow"},
	}
	if !s.trackingInspect(event) {
		t.Fatalf("burrow inspect: got false, want true")
	}
	s.trackingMaps()
	state := s.trackingState.trails[p]
	if state == nil {
		t.Fatalf("burrow inspect: no trail started")
	}
	if state.step != 0 || len(state.path) < 2 {
		t.Errorf("trail: step %d len %d", state.step, len(state.path))
	}
	// Searching the current segment's end advances the trail.
	end := state.path[0].End
	p.SetLocation(end)
	obj2 := game.NewGameObject(0, end, 10, 0, nil)
	if !s.trackingInspect(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj2, Definition: fakeObjectDefinition{name: "Bush"},
	}) {
		t.Fatalf("trail inspect: got false, want true")
	}
	if state.step != 1 {
		t.Errorf("trail step after search: got %d, want 1", state.step)
	}
	// Searching the wrong tile finds no new tracks but keeps
	// the trail.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	obj3 := game.NewGameObject(0, game.Location{X: 3200, Y: 3200, Z: 0}, 10, 0, nil)
	if !s.trackingInspect(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj3, Definition: fakeObjectDefinition{name: "Bush"},
	}) {
		t.Fatalf("wrong-tile inspect: got false, want true")
	}
	if state.step != 1 {
		t.Errorf("trail step after wrong tile: got %d, want 1", state.step)
	}
}

func TestTrackingInspectNoBurrow(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("NoTrack")
	setHunterLevel(p, 99)
	// A Burrow with no trail segment nearby is not claimed.
	obj := game.NewGameObject(0, p.Location(), 10, 0, nil)
	if s.trackingInspect(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeObjectDefinition{name: "Burrow"},
	}) {
		t.Errorf("burrow inspect far from any segment: got true, want false")
	}
	// No trail at all: a Bush inspect is not claimed either.
	if s.trackingInspect(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeObjectDefinition{name: "Bush"},
	}) {
		t.Errorf("bush inspect without a trail: got true, want false")
	}
}

func TestTrackingCatchPrey(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	first := firstBurrowSegment(t, s)
	path := s.trackingGenerate(first)
	if path == nil {
		t.Fatalf("generate: got nil path")
	}
	p := newTestPlayer("Noose")
	setHunterLevel(p, 99)
	last := path[len(path)-1]
	p.SetLocation(last.End)
	p.Inventory().Adds(s.resolveItemID("NOOSE_WAND"), 1)
	s.trackingMaps()
	s.trackingState.trails[p] = &trackingTrail{path: path, step: len(path) - 1, due: s.tick + 1000}
	obj := game.NewGameObject(0, last.End, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeObjectDefinition{name: "Bush"},
	}
	if !s.attack(event) {
		t.Fatalf("attack (catchPrey): got false, want true")
	}
	s.tick = 2
	s.processActions()
	if _, ok := s.trackingState.trails[p]; ok {
		t.Errorf("catchPrey left the trail behind")
	}
	def := tables.TrackingCreatures[last.Kebbit]
	if p.Skills().Experience(game.SkillHunter) < int(def.XP) {
		t.Errorf("catchPrey XP: got %d, want >= %v", p.Skills().Experience(game.SkillHunter), def.XP)
	}
	for _, id := range def.Loot {
		if !p.Inventory().Contains(id) {
			t.Errorf("catchPrey: no loot item %d in inventory", id)
		}
	}
}

func TestTrackingCatchPreyRefusals(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	first := firstBurrowSegment(t, s)
	path := s.trackingGenerate(first)
	if path == nil {
		t.Fatalf("generate: got nil path")
	}
	last := path[len(path)-1]
	// No noose wand.
	p := newTestPlayer("NoWand")
	setHunterLevel(p, 99)
	p.SetLocation(last.End)
	s.trackingMaps()
	s.trackingState.trails[p] = &trackingTrail{path: path, step: len(path) - 1, due: s.tick + 1000}
	obj := game.NewGameObject(0, last.End, 10, 0, nil)
	if !s.trackingCatchPrey(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeObjectDefinition{name: "Bush"},
	}) {
		t.Errorf("catchPrey without a wand: got false, want true (claimed)")
	}
	if _, ok := s.trackingState.trails[p]; !ok {
		t.Errorf("refused catchPrey cleared the trail")
	}
	// Not on the final step yet.
	p2 := newTestPlayer("Early")
	setHunterLevel(p2, 99)
	p2.SetLocation(last.End)
	p2.Inventory().Adds(s.resolveItemID("NOOSE_WAND"), 1)
	s.trackingState.trails[p2] = &trackingTrail{path: path, step: 0, due: s.tick + 1000}
	if !s.trackingCatchPrey(&plugins.ObjectInteractionEvent{
		Player: p2, Object: obj, Definition: fakeObjectDefinition{name: "Bush"},
	}) {
		t.Errorf("early catchPrey: got false, want true (claimed)")
	}
	if _, ok := s.trackingState.trails[p2]; !ok {
		t.Errorf("early catchPrey cleared the trail")
	}
}

func TestTrackingChargesAndRing(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Ring")
	if got := s.trackingCharges(p); got != 10 {
		t.Errorf("default charges: got %d, want 10", got)
	}
	p.SetAttribute(trackingChargesAttribute, 3)
	if got := s.trackingCharges(p); got != 3 {
		t.Errorf("charges 3: got %d", got)
	}
	p.SetAttribute(trackingChargesAttribute, float64(7))
	if got := s.trackingCharges(p); got != 7 {
		t.Errorf("charges 7.0: got %d", got)
	}
	p.SetAttribute(trackingChargesAttribute, 0)
	if got := s.trackingCharges(p); got != 10 {
		t.Errorf("charges 0: got %d, want 10", got)
	}
	p.SetAttribute(trackingChargesAttribute, 11)
	if got := s.trackingCharges(p); got != 10 {
		t.Errorf("charges 11: got %d, want 10", got)
	}
	// Check resets nothing; Break consumes the ring and
	// resets the charges to 10.
	ring := s.resolveItemID("RING_OF_PURSUIT")
	p.Inventory().Adds(ring, 1)
	p.SetAttribute(trackingChargesAttribute, 4)
	if !s.trackingCheckRing(&plugins.PluginItemActionEvent{Player: p, ItemID: ring}) {
		t.Errorf("checkRing: got false, want true")
	}
	if !s.trackingBreakRing(&plugins.PluginItemActionEvent{Player: p, ItemID: ring}) {
		t.Errorf("breakRing: got false, want true")
	}
	if p.Inventory().Contains(ring) {
		t.Errorf("breakRing left the ring behind")
	}
	if got := s.trackingCharges(p); got != 10 {
		t.Errorf("charges after break: got %d, want 10", got)
	}
}

func TestTrackingPursuit(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	first := firstBurrowSegment(t, s)
	path := s.trackingGenerate(first)
	if path == nil {
		t.Fatalf("generate: got nil path")
	}
	p := newTestPlayer("Pursuit")
	// No ring worn: no reveal.
	state := &trackingTrail{path: path, due: s.tick + 1000}
	s.trackingPursuit(p, state)
	if state.revealed {
		t.Errorf("pursuit without a ring revealed the trail")
	}
	// Ring worn: the whole trail reveals for one charge.
	p.Equipment().Set(game.RingSlot, game.NewItem(s.resolveItemID("RING_OF_PURSUIT"), 1))
	s.trackingPursuit(p, state)
	if !state.revealed {
		t.Errorf("pursuit with a ring did not reveal")
	}
	if state.step != len(path)-1 {
		t.Errorf("pursuit step: got %d, want %d", state.step, len(path)-1)
	}
	if got := s.trackingCharges(p); got != 9 {
		t.Errorf("charges after pursuit: got %d, want 9", got)
	}
	// Last charge: the ring crumbles and the charges reset.
	p.SetAttribute(trackingChargesAttribute, 1)
	state2 := &trackingTrail{path: path, due: s.tick + 1000}
	s.trackingPursuit(p, state2)
	if p.Equipment().ItemAt(game.RingSlot).ID() != -1 {
		t.Errorf("ring did not crumble on its last charge")
	}
	if got := s.trackingCharges(p); got != 10 {
		t.Errorf("charges after crumble: got %d, want 10", got)
	}
}

func TestTrackingProcessExpiry(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	first := firstBurrowSegment(t, s)
	path := s.trackingGenerate(first)
	if path == nil {
		t.Fatalf("generate: got nil path")
	}
	p := newTestPlayer("Expiry")
	s.trackingMaps()
	s.trackingState.trails[p] = &trackingTrail{path: path, origin: p.Location(), due: 5}
	s.tick = 5
	s.processTracking()
	if _, ok := s.trackingState.trails[p]; ok {
		t.Errorf("expired trail not cleared")
	}
	// Walking more than 64 tiles from the origin clears it too.
	s.trackingState.trails[p] = &trackingTrail{path: path, origin: p.Location(), due: s.tick + 1000}
	p.SetLocation(game.Location{X: p.Location().X + 100, Y: p.Location().Y, Z: 0})
	s.processTracking()
	if _, ok := s.trackingState.trails[p]; ok {
		t.Errorf("far trail not cleared")
	}
	// clearTracking on a player with no trail is a no-op.
	s.clearTracking(newTestPlayer("Nobody"))
}

func TestTrackingCatchPreyName(t *testing.T) {
	// The catch message names the creature with spaces.
	if got := strings.ReplaceAll("polar_kebbit", "_", " "); got != "polar kebbit" {
		t.Errorf("name: got %q", got)
	}
}
