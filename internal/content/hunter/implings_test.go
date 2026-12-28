package hunter

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Implings tests: the overworld spawn cycle, the tracker
// totals/list and the lucky loot roll.

func TestOverworldWeighted(t *testing.T) {
	stub := mathRandFloat64
	defer func() { mathRandFloat64 = stub }()
	mathRandFloat64 = func() float64 { return 0 }
	if got := overworldWeighted(map[string]int{"BABY": 10, "YOUNG": 10}); got != "BABY" {
		t.Errorf("weighted at 0: got %q, want BABY", got)
	}
	mathRandFloat64 = func() float64 { return 0.999999 }
	if got := overworldWeighted(map[string]int{"BABY": 10, "YOUNG": 10}); got != "YOUNG" {
		t.Errorf("weighted at 0.999999: got %q, want YOUNG", got)
	}
	if got := overworldWeighted(nil); got != "" {
		t.Errorf("weighted empty: got %q, want empty", got)
	}
}

func TestOverworldCaughtAndProcess(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	npc := game.NewNPC(tables.ImplingByKey["BABY"].NPCs[0], game.Location{X: 3200, Y: 3200, Z: 0})
	npc.SetRegistered(true)
	npc.Visible = false
	s.implingMaps()
	s.implingState.spawned[npc] = &overworldSpawn{visibleAt: 5}
	// Tick 2 is not a cycle tick (3000): the manifest fires.
	s.tick = 2
	s.processOverworld()
	if npc.Visible {
		t.Errorf("manifest fired early at tick 2")
	}
	s.tick = 5
	s.processOverworld()
	if !npc.Visible {
		t.Errorf("manifest did not fire at tick 5")
	}
	// A catch takes the spawn over: removed two ticks later,
	// not replaced until the next cycle.
	event := &ImplingCaughtEvent{Player: newTestPlayer("Caught"), NPC: npc, NpcID: tables.ImplingByKey["BABY"].NPCs[0]}
	s.overworldCaught(event)
	if !event.Handled {
		t.Errorf("overworld caught: not handled")
	}
	s.tick = 6
	s.processOverworld()
	if _, ok := s.implingState.spawned[npc]; !ok {
		t.Errorf("caught spawn removed early at tick 6")
	}
	s.tick = 7
	s.processOverworld()
	if _, ok := s.implingState.spawned[npc]; ok {
		t.Errorf("caught spawn not removed at tick 7")
	}
	// An unknown NPC's catch is not claimed.
	other := game.NewNPC(tables.ImplingByKey["YOUNG"].NPCs[0], game.Location{X: 3200, Y: 3200, Z: 0})
	event2 := &ImplingCaughtEvent{Player: newTestPlayer("Other"), NPC: other, NpcID: tables.ImplingByKey["YOUNG"].NPCs[0]}
	s.overworldCaught(event2)
	if event2.Handled {
		t.Errorf("unknown NPC catch: handled, want false")
	}
}

func TestOverworldClear(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	npc := game.NewNPC(tables.ImplingByKey["BABY"].NPCs[0], game.Location{X: 3200, Y: 3200, Z: 0})
	s.implingMaps()
	s.implingState.spawned[npc] = &overworldSpawn{visibleAt: 1}
	s.clearOverworld()
	if len(s.implingState.spawned) != 0 {
		t.Errorf("clear left %d spawns", len(s.implingState.spawned))
	}
}

func TestImplingTrackerTotals(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Tracker")
	p.SetAttribute(implingTotalsAttribute, map[string]any{
		"surface": []any{1.0, 2.0},
		"puro":    []any{3.0},
	})
	surface, puro := s.implingTotals(p)
	if surface[0] != 1 || surface[1] != 2 || puro[0] != 3 {
		t.Errorf("totals: surface %v puro %v", surface, puro)
	}
	baby := tables.ImplingByKey["BABY"].NPCs[0]
	s.implingTrackerCaught(&ImplingCaughtEvent{Player: p, NPC: game.NewNPC(baby, p.Location()), NpcID: baby})
	surface, _ = s.implingTotals(p)
	if surface[0] != 2 {
		t.Errorf("surface baby count after catch: got %d, want 2", surface[0])
	}
	s.implingTrackerCaught(&ImplingCaughtEvent{Player: p, NPC: game.NewNPC(baby, p.Location()), NpcID: baby, Puro: true})
	_, puro = s.implingTotals(p)
	if puro[0] != 4 {
		t.Errorf("puro baby count after catch: got %d, want 4", puro[0])
	}
	// An unknown NPC id is ignored.
	s.implingTrackerCaught(&ImplingCaughtEvent{Player: p, NpcID: 123456})
	surface, _ = s.implingTotals(p)
	if surface[0] != 2 {
		t.Errorf("unknown NPC catch changed totals")
	}
}

func TestTrackerList(t *testing.T) {
	counts := make([]int, len(trackerImplings))
	counts[0] = 7
	list := trackerList(counts, nil)
	if !strings.HasPrefix(list, "Baby:<br><col=ffffff>7|Young:<br><col=ffffff>0") {
		t.Errorf("surface list: got %q", list)
	}
	if strings.Count(list, "|") != len(trackerImplings)-1 {
		t.Errorf("surface list: %d separators, want %d", strings.Count(list, "|"), len(trackerImplings)-1)
	}
	puro := trackerList(counts, trackerPuroAbsent)
	if !strings.Contains(puro, "<col=a46c19>Crystal:<br><col=a49f99>-") {
		t.Errorf("puro list missing greyed crystal: got %q", puro)
	}
}

func TestLuckyLootRoll(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	rolled := s.luckyLootRoll()
	if len(rolled) != 1 {
		t.Fatalf("lucky roll: got %d items, want 1", len(rolled))
	}
	// Seeded roll 0: the first tier alphabetically ("easy")
	// and its first row, at its minimum amount.
	want := tables.LuckyLoot["easy"][0]
	if rolled[0].ID != want.ItemID {
		t.Errorf("lucky roll item: got %d, want %d (first easy row)", rolled[0].ID, want.ItemID)
	}
	if rolled[0].Amount != want.Min {
		t.Errorf("lucky roll amount: got %d, want %d", rolled[0].Amount, want.Min)
	}
	// The lucky-loot event answerer fills the request.
	req := &LuckyLootRequest{Player: newTestPlayer("Lucky")}
	s.luckyLootAnswer(req)
	if len(req.Rewards) != 1 {
		t.Errorf("lucky-loot answer: got %d rewards, want 1", len(req.Rewards))
	}
}

func TestImplingCheckTotalsNoSession(t *testing.T) {
	tables, _ := loadTablesWarmed(t)
	s := newShared(tables)
	p := newTestPlayer("Totals")
	// No session to render into: the click is still claimed.
	if !s.implingCheckTotals(&plugins.PluginItemActionEvent{Player: p, ItemID: s.resolveItemID("BUTTERFLY_NET")}) {
		t.Errorf("checkTotals without session: got false, want true")
	}
}
