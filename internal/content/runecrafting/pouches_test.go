package runecrafting

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pouch tests: fill/check/empty, the kind lock, the level
// gate, decay, and the needle stitch. Live legs (client
// visible) are in PHASE59_PLAN.md §7.

func pouchByKey(t *testing.T, s *shared, key string) *PouchDef {
	t.Helper()
	for i := range s.tables.Pouches {
		if s.tables.Pouches[i].Key == key {
			return &s.tables.Pouches[i]
		}
	}
	t.Fatalf("no pouch with key %q", key)
	return nil
}

func pouchAction(p *game.Player, itemID int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{Player: p, ItemID: itemID}
}

func TestPouchFillCheckEmpty(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Poucher")
	setRunecraftLevel(p, 1)
	small := pouchByKey(t, s, "small")
	p.Inventory().Adds(small.ItemID, 1)
	p.Inventory().Adds(s.tables.PureEssence, 5)
	if !s.fillPouch(pouchAction(p, small.ItemID)) {
		t.Fatal("fill was not handled")
	}
	state := s.stateOf(p, small)
	if state.Amount != small.Capacity {
		t.Errorf("pouch amount: got %d, want %d (capacity)", state.Amount, small.Capacity)
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 5-small.Capacity {
		t.Errorf("pure essence left: got %d, want %d", got, 5-small.Capacity)
	}
	// Check reports the count in words.
	s.checkPouch(pouchAction(p, small.ItemID))
	// The message goes to p's session; find it there.
	msgs := p.Session.(*fakeSession).messages
	found := false
	for _, m := range msgs {
		if strings.Contains(m, "pure essences in this pouch") {
			found = true
		}
	}
	if !found {
		t.Errorf("check message missing, got %v", msgs)
	}
	if !s.emptyPouch(pouchAction(p, small.ItemID)) {
		t.Fatal("empty was not handled")
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 5 {
		t.Errorf("pure essence after empty: got %d, want 5", got)
	}
	if state := s.stateOf(p, small); state.Amount != 0 {
		t.Errorf("pouch amount after empty: got %d, want 0", state.Amount)
	}
}

func TestPouchKindLock(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Poucher")
	setRunecraftLevel(p, 1)
	small := pouchByKey(t, s, "small")
	p.Inventory().Adds(small.ItemID, 1)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	s.fillPouch(pouchAction(p, small.ItemID))
	// Now only rune essence is held: the pouch holds pure,
	// so it refuses with the kind-lock line.
	p.Inventory().DeleteNumber(s.tables.PureEssence, p.Inventory().GetAmount(s.tables.PureEssence))
	p.Inventory().Adds(s.tables.RuneEssence, 5)
	s.fillPouch(pouchAction(p, small.ItemID))
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "you can fill it only with more pure essence") {
			found = true
		}
	}
	if !found {
		t.Errorf("kind-lock message missing, got %v", sess.messages)
	}
	if got := p.Inventory().GetAmount(s.tables.RuneEssence); got != 5 {
		t.Errorf("rune essence spent through the lock: got %d left, want 5", got)
	}
}

func TestPouchLevelGate(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Poucher")
	setRunecraftLevel(p, 1)
	medium := pouchByKey(t, s, "medium")
	p.Inventory().Adds(medium.ItemID, 1)
	p.Inventory().Adds(s.tables.PureEssence, 3)
	if !s.fillPouch(pouchAction(p, medium.ItemID)) {
		t.Fatal("fill was not handled")
	}
	if len(sess.messages) == 0 || !strings.Contains(sess.messages[0], "Runecrafting level of at least") {
		t.Errorf("level-gate message: got %v", sess.messages)
	}
	if state := s.stateOf(p, medium); state.Amount != 0 {
		t.Errorf("pouch filled through the gate: got %d, want 0", state.Amount)
	}
}

func TestPouchDecay(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Poucher")
	// The small pouch never degrades (no degraded form in
	// TS); the medium pouch decays after 270 stored.
	setRunecraftLevel(p, 25)
	medium := pouchByKey(t, s, "medium")
	p.Inventory().Adds(medium.ItemID, 1)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	// One fill short of the decay threshold.
	s.savePouch(p, medium, pouchState{Amount: 0, Type: 0, Decay: medium.DecaysAfter - 1})
	if !s.fillPouch(pouchAction(p, medium.ItemID)) {
		t.Fatal("fill was not handled")
	}
	if got := p.Inventory().GetAmount(medium.ItemID); got != 0 {
		t.Errorf("intact pouch left: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(medium.DegradedID); got != 1 {
		t.Errorf("degraded pouch: got %d, want 1", got)
	}
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "decayed through use") {
			found = true
		}
	}
	if !found {
		t.Errorf("decay message missing, got %v", sess.messages)
	}
}

func TestStitch(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Stitcher")
	setRunecraftLevel(p, 25)
	p.Skills().SetCurrentLevel(game.SkillCrafting, 56, true)
	p.Skills().SetMaxLevel(game.SkillCrafting, 56)
	for _, key := range []string{"small", "medium", "large", "giant"} {
		def := pouchByKey(t, s, key)
		p.Inventory().Adds(def.ItemID, 1)
	}
	colossal := pouchByKey(t, s, "colossal")
	if !s.stitch(&plugins.PluginItemOnItemEvent{Player: p}) {
		t.Fatal("stitch was not handled")
	}
	if got := p.Inventory().GetAmount(colossal.ItemID); got != 1 {
		t.Errorf("colossal pouch: got %d, want 1", got)
	}
	for _, key := range []string{"small", "medium", "large", "giant"} {
		def := pouchByKey(t, s, key)
		if got := p.Inventory().GetAmount(def.ItemID); got != 0 {
			t.Errorf("%s pouch left: got %d, want 0", key, got)
		}
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != 1000 {
		t.Errorf("crafting XP: got %d, want 1000", got)
	}
}

func TestStitchLevelGate(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Stitcher")
	setRunecraftLevel(p, 25)
	p.Skills().SetCurrentLevel(game.SkillCrafting, 1, true)
	p.Skills().SetMaxLevel(game.SkillCrafting, 1)
	for _, key := range []string{"small", "medium", "large", "giant"} {
		def := pouchByKey(t, s, key)
		p.Inventory().Adds(def.ItemID, 1)
	}
	if !s.stitch(&plugins.PluginItemOnItemEvent{Player: p}) {
		t.Fatal("stitch was not handled")
	}
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "56 Crafting") {
			found = true
		}
	}
	if !found {
		t.Errorf("stitch level message missing, got %v", sess.messages)
	}
	colossal := pouchByKey(t, s, "colossal")
	if got := p.Inventory().GetAmount(colossal.ItemID); got != 0 {
		t.Errorf("colossal pouch through the gate: got %d, want 0", got)
	}
}
