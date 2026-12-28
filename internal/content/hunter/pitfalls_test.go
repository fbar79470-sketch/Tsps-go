package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pitfalls tests: the pure geometry (schedule / heading /
// crossing / full value), tease gating and chase, and the
// same-pit refusal.

func TestPitCatchSchedule(t *testing.T) {
	cases := []struct {
		tiles int
		want  []int
	}{
		{0, nil},
		{1, []int{6}},
		{2, []int{5, 6}},
		{3, []int{3, 5, 6}},
		{4, []int{3, 5, 7, 8}},
	}
	for _, c := range cases {
		got := pitCatchSchedule(c.tiles)
		if len(got) != len(c.want) {
			t.Errorf("catchSchedule(%d): got %v, want %v", c.tiles, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("catchSchedule(%d): got %v, want %v", c.tiles, got, c.want)
			}
		}
	}
}

func pitBaseObject(t *testing.T, s *shared) *game.GameObject {
	t.Helper()
	// A pit base is a "Pit" loc whose transforms start at
	// PIT_4 (19227): loc 19253 is the first such 2x2 base
	// (verified against the rev-242 cache). PIT_4 itself
	// is the 1x1 transformed state, not the base.
	return game.NewGameObject(19253, game.Location{X: 3200, Y: 3200, Z: 0}, 10, 0, nil)
}

func TestPitHeadingBeyondCrossing(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	base := pitBaseObject(t, s)
	x0, y0, x1, y1, _ := s.pitFootprint(base)
	if x1-x0 != 1 || y1-y0 != 1 {
		t.Fatalf("pit footprint: got (%d,%d)-(%d,%d), want a 2x2", x0, y0, x1, y1)
	}
	from := game.Location{X: 3200, Y: 3198, Z: 0}
	if got := s.pitHeading(base, from); got != 0 {
		t.Errorf("heading from the north: got %d, want 0", got)
	}
	beyond := s.pitBeyond(base, from, 0)
	if beyond != (game.Location{X: 3200, Y: 3202, Z: 0}) {
		t.Errorf("beyond north: got %v, want (3200,3202,0)", beyond)
	}
	edge, baseLoc, landing := s.pitCrossing(base, 0, 1)
	if edge != (game.Location{X: 3200, Y: 3199, Z: 0}) || baseLoc != (game.Location{X: 3200, Y: 3200, Z: 0}) ||
		landing != (game.Location{X: 3200, Y: 3202, Z: 0}) {
		t.Errorf("crossing north size 1: got edge %v base %v landing %v", edge, baseLoc, landing)
	}
	if got := pitFullValue(base, 2); got != 3 {
		t.Errorf("full value with the rotation: got %d, want 3", got)
	}
	if got := pitFullValue(base, 0); got != 4 {
		t.Errorf("full value against the rotation: got %d, want 4", got)
	}
}

func larupiaNPC(t *testing.T, s *shared) *game.NPC {
	t.Helper()
	npc := game.NewNPC(s.creatureNPCID("SPINED_LARUPIA"), game.Location{X: 3200, Y: 3201, Z: 0})
	npc.SetRegistered(true)
	npc.Visible = true
	npc.Hitpoints = 10
	return npc
}

func TestPitfallTeaseNoStick(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Tease")
	setHunterLevel(p, 31)
	npc := larupiaNPC(t, s)
	if !s.pitfallTease(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()}) {
		t.Errorf("tease without a stick: got false, want true (claimed with the refusal)")
	}
	if len(s.pitfallState.teased) != 0 {
		t.Errorf("tease without a stick started a chase")
	}
}

func TestPitfallTeaseStartsChase(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Tease2")
	setHunterLevel(p, 31)
	p.Inventory().Adds(s.hunterItemID("TEASING_STICK"), 1)
	npc := larupiaNPC(t, s)
	if !s.pitfallTease(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()}) {
		t.Fatalf("tease: got false")
	}
	s.tick++
	s.processActions()
	if s.pitfallState.teased[npc] == nil {
		t.Fatalf("tease did not start a chase")
	}
	if !s.reserved[npc] {
		t.Errorf("teased NPC is not reserved")
	}
	if npc.FollowingPlayer() != p {
		t.Errorf("teased NPC is not following the player")
	}
	// The chase expires at its due tick.
	s.tick = s.pitfallState.teased[npc].due
	s.processPitfalls()
	if s.pitfallState.teased[npc] != nil {
		t.Errorf("chase did not expire at its due tick")
	}
	if s.reserved[npc] {
		t.Errorf("expired chase left the reservation behind")
	}
}

func TestPitfallJumpSamePitRefusal(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Jump")
	setHunterLevel(p, 31)
	npc := larupiaNPC(t, s)
	creature := tables.CreatureByNPC[npc.ContentID()]
	base := pitBaseObject(t, s)
	trap := &hunterTrap{player: p, kind: "pit", base: base, state: "idle"}
	state := &pitTease{player: p, npc: npc, creature: creature, due: s.tick + pitChaseTicks, attack: s.tick + pitBiteFirst}
	s.ensurePitfallState()
	s.pitfallState.teased[npc] = state
	s.pitfallState.lastPit[npc] = base
	s.pitJumpWith(state, p, trap, 0, s.tick)
	if len(s.pitfallState.later) != 1 {
		t.Fatalf("same-pit jump: got %d later entries, want 1 (the refusal)", len(s.pitfallState.later))
	}
	if _, ok := s.pitfallState.runs[npc]; ok {
		t.Errorf("same-pit jump started a run")
	}
	s.tick += pitRefusalTicks
	s.processPitfalls()
	if len(s.pitfallState.later) != 0 {
		t.Errorf("refusal did not fire at its due tick")
	}
}

func TestPitfallBuildGate(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Build")
	setHunterLevel(p, 31)
	other := game.NewGameObject(s.hunterLocID("PIT_5"), p.Location(), 10, 0, nil)
	if s.pitfallBuild(&plugins.ObjectInteractionEvent{Player: p, Object: other, ObjectID: other.ID()}) {
		t.Errorf("pitfallBuild on a non-pit base: got true, want false")
	}
}
