package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dungeon tests: the bat table, catching a bat with and
// without a net, and the rock -> trap -> rustle chain.

func TestDungeonBatsTable(t *testing.T) {
	levels := []int{1, 15, 30, 45, 60, 75, 90}
	if len(dungeonBats) != 7 {
		t.Fatalf("dungeon bat table: got %d rows, want 7", len(dungeonBats))
	}
	// Resolution needs the real cache (the aliases resolve
	// through it); the old fallback maps made this pass with
	// nil tables, and they are gone now that aliases.go
	// covers every key (coordinator, Phase 61 integration).
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	for i, row := range dungeonBats {
		if row.level != levels[i] {
			t.Errorf("bat row %d: level %d, want %d", i, row.level, levels[i])
		}
		if s.hunterNPCID(row.npcKey) <= 0 || s.hunterItemID(row.itemKey) <= 0 {
			t.Errorf("bat row %d: %s / %s do not resolve", i, row.npcKey, row.itemKey)
		}
	}
}

func dungeonBatNPC(t *testing.T, s *shared, level int) *game.NPC {
	t.Helper()
	row := dungeonBats[0]
	for _, r := range dungeonBats {
		if r.level == level {
			row = r
		}
	}
	npc := game.NewNPC(s.hunterNPCID(row.npcKey), game.Location{X: 3200, Y: 3201, Z: 0})
	npc.SetRegistered(true)
	npc.Visible = true
	npc.Hitpoints = 10
	return npc
}

func TestDungeonCatchBatNoNet(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Bat")
	setHunterLevel(p, 1)
	npc := dungeonBatNPC(t, s, 1)
	if !s.dungeonCatchBat(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()}) {
		t.Errorf("catch without a net: got false, want true (claimed with the refusal)")
	}
	if p.Inventory().Contains(s.hunterItemID(dungeonBats[0].itemKey)) {
		t.Errorf("catch without a net gave a bat")
	}
}

func TestDungeonCatchBatWithNet(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Bat2")
	setHunterLevel(p, 1)
	p.Equipment().Set(game.WeaponSlot, game.NewItem(s.hunterItemID("BUTTERFLY_NET"), 1))
	npc := dungeonBatNPC(t, s, 1)
	if !s.dungeonCatchBat(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()}) {
		t.Fatalf("catch with a net: got false")
	}
	batItem := s.hunterItemID(dungeonBats[0].itemKey)
	for i := 0; i < 4 && !p.Inventory().Contains(batItem); i++ {
		s.tick++
		s.processActions()
	}
	if !p.Inventory().Contains(batItem) {
		t.Errorf("net catch did not give the raw bat")
	}
}

func TestDungeonRockThenRustle(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Lizard")
	setHunterLevel(p, 20)
	p.Inventory().Adds(s.hunterItemID("ROPE"), 1)
	rockID := s.hunterLocID("ROCK_167")
	if rockID <= 0 {
		t.Skip("ROCK_167 does not resolve in this cache")
	}
	rock := game.NewGameObject(rockID, p.Location(), 10, 0, nil)
	if !s.dungeonRock(&plugins.ObjectInteractionEvent{Player: p, Object: rock, ObjectID: rockID}) {
		t.Fatalf("rock: got false")
	}
	for i := 0; i < 4 && len(s.dungeonState.traps) == 0; i++ {
		s.tick++
		s.processActions()
	}
	trap, ok := s.dungeonState.traps[p]
	if !ok {
		t.Fatalf("rock did not set a trap")
	}
	if trap.object == nil || trap.object.ID() != s.hunterLocID("LIZARD_TRAP") {
		t.Errorf("set trap loc: got %v, want the lizard trap", trap.object)
	}
	// Rustle the bush beside the trap.
	bushID := s.hunterLocID("BUSH_63")
	if bushID <= 0 {
		t.Skip("BUSH_63 does not resolve in this cache")
	}
	bush := game.NewGameObject(bushID, game.Location{X: 3201, Y: 3201, Z: 0}, 10, 0, nil)
	if !s.dungeonRustle(&plugins.ObjectInteractionEvent{Player: p, Object: bush, ObjectID: bushID}) {
		t.Fatalf("rustle: got false")
	}
	for i := 0; i < 5 && len(s.dungeonState.traps) != 0; i++ {
		s.tick++
		s.processActions()
	}
	if len(s.dungeonState.traps) != 0 {
		t.Errorf("rustle did not consume the trap")
	}
	if !p.Inventory().Contains(s.hunterItemID("ROPE")) {
		t.Errorf("rustle did not return the rope")
	}
	if !p.Inventory().Contains(s.hunterItemID("RAW_MOSS_LIZARD")) {
		t.Errorf("rustle did not give the raw moss lizard")
	}
}

func TestDungeonUseRopeOnRock(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Rope")
	setHunterLevel(p, 20)
	rockID := s.hunterLocID("ROCK_167")
	if rockID <= 0 {
		t.Skip("ROCK_167 does not resolve in this cache")
	}
	rock := game.NewGameObject(rockID, p.Location(), 10, 0, nil)
	if !s.dungeonUse(&plugins.ItemOnObjectEvent{Player: p, Object: rock, ObjectID: rockID, ItemID: s.hunterItemID("ROPE")}) {
		t.Errorf("rope on a rock: got false, want true")
	}
	other := game.NewGameObject(s.hunterLocID("BUSH_63"), p.Location(), 10, 0, nil)
	if s.dungeonUse(&plugins.ItemOnObjectEvent{Player: p, Object: other, ObjectID: other.ID(), ItemID: s.hunterItemID("ROPE")}) {
		t.Errorf("rope on a bush: got true, want false")
	}
}
