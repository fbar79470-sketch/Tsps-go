package hunter

import (
	"math"
	"testing"

	"osrs-go-server/internal/game"
)

// fakeItemDefs is a minimal ItemDefinitionSource (the slayer
// precedent): names + stackability only.
type fakeItemDefs struct {
	names     map[int]string
	stackable map[int]bool
}

func (s *fakeItemDefs) IsStackable(id int) bool      { return s.stackable[id] }
func (s *fakeItemDefs) IsNoted(id int) bool          { return false }
func (s *fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (s *fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (s *fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (s *fakeItemDefs) Requirements(id int) []int    { return nil }
func (s *fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (s *fakeItemDefs) IsTradeable(id int) bool      { return false }
func (s *fakeItemDefs) IsSellable(id int) bool       { return false }
func (s *fakeItemDefs) IsDropable(id int) bool       { return false }
func (s *fakeItemDefs) UnNote(id int) int            { return id }
func (s *fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (s *fakeItemDefs) ItemName(id int) string       { return s.names[id] }

var _ game.ItemDefinitionSource = (*fakeItemDefs)(nil)

func newTestPlayer(name string) *game.Player {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	p.SetItemDefinitions(&fakeItemDefs{
		names: map[int]string{
			1001: "Bones", 1002: "Raw bird meat", 1003: "Red feather",
			1004: "Bird snare", 1005: "Box trap",
		},
		stackable: map[int]bool{1003: true},
	})
	return p
}

func setHunterLevel(p *game.Player, level int) {
	p.Skills().SetCurrentLevel(game.SkillHunter, level, true)
	p.Skills().SetMaxLevel(game.SkillHunter, level)
}

// ---- probability ----

func TestProbability(t *testing.T) {
	cases := []struct {
		low, high, level int
		want             float64
	}{
		{100, 420, 1, 101.0 / 256},
		{100, 420, 99, 1}, // clamps at 1
		{-78, 228, 1, 0},  // clamps at 0
		{0, 256, 50, 129.0 / 256},
	}
	for _, c := range cases {
		if got := probability(c.low, c.high, c.level); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("probability(%d, %d, %d): got %v, want %v", c.low, c.high, c.level, got, c.want)
		}
	}
	// Spot check the falconry interpolation by hand:
	// floor(26 + (310-26)*42/98 + 0.5) = floor(26+121.7+0.5) = 148; (148+1)/256.
	if got := probability(26, 310, 43); math.Abs(got-149.0/256) > 1e-9 {
		t.Errorf("probability(26, 310, 43): got %v, want %v", got, 149.0/256)
	}
}

func TestRollBounds(t *testing.T) {
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0.999999 }
	defer func() { mathRandFloat64 = stub }()
	if got := roll(5, 10); got != 10 {
		t.Errorf("roll(5, 10) at 0.999999: got %d, want 10", got)
	}
	mathRandFloat64 = func() float64 { return 0 }
	if got := roll(5, 10); got != 5 {
		t.Errorf("roll(5, 10) at 0: got %d, want 5", got)
	}
}

// ---- exchange preflight ----

func TestSlotsAfterAndExchange(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Ex")
	// Inventory: 1 non-stackable snare (1004) + 5 stackable
	// feathers (1003, one slot).
	p.Inventory().Adds(1004, 1)
	p.Inventory().Adds(1003, 5)
	if got, ok := s.slotsAfter(p, nil, nil); !ok || got != 2 {
		t.Fatalf("slotsAfter baseline: got %d/%v, want 2/true", got, ok)
	}
	// Removing the snare frees its slot; adding 2 more
	// feathers stays in the same stack slot.
	if got, ok := s.slotsAfter(p,
		[]itemAmount{{ID: 1004, Amount: 1}},
		[]itemAmount{{ID: 1003, Amount: 2}}); !ok || got != 1 {
		t.Errorf("slotsAfter freed slot: got %d/%v, want 1/true", got, ok)
	}
	// A missing input fails the preflight.
	if _, ok := s.slotsAfter(p, []itemAmount{{ID: 1005, Amount: 1}}, nil); ok {
		t.Errorf("slotsAfter missing input: got ok, want false")
	}
	// A full inventory refuses a non-stackable add, and the
	// failed exchange commits nothing.
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(1005, 1)
	}
	before := len(p.Inventory().Items())
	if s.exchange(p, []itemAmount{{ID: 1004, Amount: 1}}, []itemAmount{{ID: 1005, Amount: 2}}, true) {
		t.Errorf("exchange over capacity: got true, want false")
	}
	if got := len(p.Inventory().Items()); got != before {
		t.Errorf("failed exchange changed the inventory: %d items, want %d", got, before)
	}
	// The same exchange succeeds once the snare is removed
	// first (its slot is freed by the input).
	if !s.exchange(p, []itemAmount{{ID: 1004, Amount: 1}}, []itemAmount{{ID: 1005, Amount: 1}}, true) {
		t.Errorf("exchange with freed slot: got false, want true")
	}
	if p.Inventory().Contains(1004) {
		t.Errorf("exchange left the removed snare behind")
	}
}

func TestCatchRefusalMessage(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Ref")
	// Fill the inventory, then ask for one more slot: the
	// refusal is a message, not a send — the test only
	// exercises the shortfall arithmetic via slotsAfter.
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(1005, 1)
	}
	slots, ok := s.slotsAfter(p, nil, []itemAmount{{ID: 1005, Amount: 1}})
	if !ok {
		t.Fatalf("slotsAfter: not ok")
	}
	if short := slots - p.Inventory().Capacity(); short != 1 {
		t.Errorf("shortfall: got %d, want 1", short)
	}
}

// ---- chance ----

func TestChanceLevelGate(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Gate")
	setHunterLevel(p, 10)
	creature := &CreatureRow{NPC: 1, Level: 20, Low: 100, High: 420}
	if s.chance(p, creature, 0, 20) {
		t.Errorf("chance below the level gate: got true, want false")
	}
}

// ---- begin / processActions ----

func TestBeginAndProcessActions(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Act")
	setHunterLevel(p, 50)
	finished := false
	if !s.begin(p, 3, animSet, func() { finished = true }, nil) {
		t.Fatalf("begin: got false, want true")
	}
	if s.begin(p, 3, animSet, func() {}, nil) {
		t.Errorf("second begin while busy: got true, want false")
	}
	// Two ticks in the action is still running.
	s.tick = 1
	s.processActions()
	if finished {
		t.Errorf("action finished early at tick %d", s.tick)
	}
	// Moving cancels it.
	p.SetLocation(game.Location{X: 3201, Y: 3200, Z: 0})
	s.processActions()
	if _, ok := s.actions[p]; ok {
		t.Errorf("move did not cancel the action")
	}
	if finished {
		t.Errorf("cancelled action ran its finish")
	}
	// A fresh action finishes at its due tick.
	finished = false
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	if !s.begin(p, 2, -1, func() { finished = true }, nil) {
		t.Fatalf("begin after cancel: got false, want true")
	}
	s.tick++
	s.processActions()
	if finished {
		t.Errorf("action finished a tick early")
	}
	s.tick++
	s.processActions()
	if !finished {
		t.Errorf("action did not finish at its due tick")
	}
	if _, ok := s.actions[p]; ok {
		t.Errorf("finished action left in the map")
	}
}

func TestBeginMidActionStep(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Step")
	setHunterLevel(p, 50)
	stepped := false
	finished := false
	if !s.begin(p, 4, -1, func() { finished = true }, nil, withStep(2, func() { stepped = true })) {
		t.Fatalf("begin: got false, want true")
	}
	s.tick = 1
	s.processActions()
	if stepped {
		t.Errorf("step ran a tick early")
	}
	s.tick = 2
	s.processActions()
	if !stepped {
		t.Errorf("step did not run at its due tick")
	}
	if finished {
		t.Errorf("action finished at the step tick")
	}
	s.tick = 4
	s.processActions()
	if !finished {
		t.Errorf("action did not finish at its due tick")
	}
}

func TestProcessActionsCombatCancel(t *testing.T) {
	s := newShared(nil)
	p := newTestPlayer("Combat")
	setHunterLevel(p, 50)
	if !s.begin(p, 5, -1, func() {}, nil) {
		t.Fatalf("begin: got false, want true")
	}
	// A combat target cancels the action.
	target := game.NewNPC(1, game.Location{X: 3200, Y: 3201, Z: 0})
	p.GetCombat().SetTarget(&target.Mobile)
	s.processActions()
	if _, ok := s.actions[p]; ok {
		t.Errorf("combat target did not cancel the action")
	}
}

// ---- hide / reveal ----

func TestHideRevealRoundTrip(t *testing.T) {
	s := newShared(nil)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	npc := game.NewNPC(1635, loc)
	npc.SetRegistered(true)
	npc.Visible = true
	npc.Hitpoints = 10
	if !s.available(npc) {
		t.Fatalf("fresh NPC not available")
	}
	s.reserve(npc)
	if s.available(npc) {
		t.Errorf("reserved NPC reads available")
	}
	s.releaseReservation(npc)
	s.hide(npc, 10, 0)
	if npc.Visible {
		t.Errorf("hidden NPC still visible")
	}
	if npc.GetCombat() == nil || !npc.GetCombat().Untargetable() {
		t.Errorf("hidden NPC not untargetable")
	}
	if s.available(npc) {
		t.Errorf("hidden NPC reads available")
	}
	// processHidden reveals at the due tick.
	s.tick = 10
	s.processHidden()
	if !npc.Visible {
		t.Errorf("NPC not revealed at its due tick")
	}
	if npc.Location() != loc {
		t.Errorf("revealed NPC at %v, want spawn %v", npc.Location(), loc)
	}
	if !s.available(npc) {
		t.Errorf("revealed NPC not available")
	}
}

func TestHideDelayedVanish(t *testing.T) {
	s := newShared(nil)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	npc := game.NewNPC(1635, loc)
	npc.SetRegistered(true)
	npc.Visible = true
	npc.Hitpoints = 10
	s.hide(npc, 10, 3)
	if !npc.Visible {
		t.Errorf("NPC vanished before its animation ticks")
	}
	s.tick = 3
	s.processHidden()
	if npc.Visible {
		t.Errorf("NPC still visible at its hideAt tick")
	}
}

// ---- distance / nearby ----

func TestDistance(t *testing.T) {
	a := game.Location{X: 3200, Y: 3200, Z: 0}
	b := game.Location{X: 3203, Y: 3201, Z: 0}
	if got := distance(a, b); got != 3 {
		t.Errorf("distance: got %v, want 3", got)
	}
	if got := distance(a, game.Location{X: 3200, Y: 3200, Z: 1}); !math.IsInf(got, 1) {
		t.Errorf("cross-plane distance: got %v, want +Inf", got)
	}
}

func TestRequireLevelMessage(t *testing.T) {
	p := newTestPlayer("Lvl")
	setHunterLevel(p, 10)
	if requireLevel(p, 20, game.SkillHunter) {
		t.Errorf("requireLevel below: got true, want false")
	}
	if !requireLevel(p, 10, game.SkillHunter) {
		t.Errorf("requireLevel at: got false, want true")
	}
}
