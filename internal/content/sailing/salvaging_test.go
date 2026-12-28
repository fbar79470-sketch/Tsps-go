package sailing

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// stubSeaRandom replaces mathRandFloat64 with a scripted
// sequence (the last value repeats).
func stubSeaRandom(t *testing.T, values ...float64) {
	t.Helper()
	old := mathRandFloat64
	at := 0
	mathRandFloat64 = func() float64 {
		value := values[min(at, len(values)-1)]
		at++
		return value
	}
	t.Cleanup(func() { mathRandFloat64 = old })
}

// resetSalvageState clears the slice state between tests
// (the plugin is a package singleton).
func resetSalvageState(s *shared) {
	s.salvageState.wrecks = nil
	s.salvageState.tick = 0
	s.salvageState.started = false
	s.salvageState.sessions = map[*game.Player]*salvageSession{}
}

func TestSuccessChance(t *testing.T) {
	if got := successChance(50, 100, 1); got != 51.0/256 {
		t.Fatalf("level 1 = %v, want 51/256", got)
	}
	if got := successChance(50, 100, 99); got != 101.0/256 {
		t.Fatalf("level 99 = %v, want 101/256", got)
	}
	if got := successChance(50, 100, 0); got != 51.0/256 {
		t.Fatalf("level 0 clamps to 1: %v", got)
	}
	if got := successChance(50, 100, 120); got != 101.0/256 {
		t.Fatalf("level 120 clamps to 99: %v", got)
	}
	// Midpoint: 1 + floor(50*49/98 + 100*49/98 + 0.5) = 76.
	if got := successChance(50, 100, 50); got != 76.0/256 {
		t.Fatalf("level 50 = %v, want 76/256", got)
	}
}

func TestRollLootSeeded(t *testing.T) {
	salvage := SalvageRow{
		Name: "Test salvage", Level: 1, XP: 10, Total: 100,
		PreRolls: []SalvagePreRollRow{
			{Item: 1001, Name: "Rare", Min: 1, Max: 3, OneIn: 10, CollectionLog: true, UnlessOwned: []int{2001}},
			{Item: 1002, Name: "Common pre", Min: 2, Max: 2, OneIn: 2},
		},
		Table: []SalvageRollRow{
			{Item: 995, Name: "Coins", Min: 100, Max: 200, Weight: 60},
			{Item: 0, Name: "Gem drop table", Weight: 10},
			{Item: 1003, Name: "Nothing much", Min: 1, Max: 1, Weight: 30},
		},
	}
	seq := func(values ...float64) func() float64 {
		at := 0
		return func() float64 {
			value := values[min(at, len(values)-1)]
			at++
			return value
		}
	}
	ownsNone := func([]int) bool { return false }

	// A pre-roll clue wins before everything.
	if loot := rollLoot(1, salvage, seq(0.0), ownsNone, 100); loot == nil || !loot.clue {
		t.Fatalf("clue pre-roll = %+v", loot)
	}
	// First pre-roll hits: amount 1 + floor(0.99*3) = 3.
	loot := rollLoot(1, salvage, seq(0.05, 0.99), ownsNone, 0)
	if loot == nil || loot.item != 1001 || loot.amount != 3 || !loot.collectionLog {
		t.Fatalf("pre-roll find = %+v", loot)
	}
	// unlessOwned skips the first pre-roll; the second hits.
	loot = rollLoot(1, salvage, seq(0.4), func(ids []int) bool { return len(ids) == 1 && ids[0] == 2001 }, 0)
	if loot == nil || loot.item != 1002 || loot.amount != 2 {
		t.Fatalf("unlessOwned skip = %+v", loot)
	}
	// Main table: roll 65 lands on the gem line (60..69).
	loot = rollLoot(1, salvage, seq(0.9, 0.9, 0.65), ownsNone, 0)
	if loot == nil || loot.table != "gem" || loot.empty == nil || loot.empty.item != 995 {
		t.Fatalf("shared line = %+v", loot)
	}
	// Main table: roll 10 lands on coins, amount 100+floor(0.5*101).
	loot = rollLoot(1, salvage, seq(0.9, 0.9, 0.10, 0.5), ownsNone, 0)
	if loot == nil || loot.item != 995 || loot.amount != 150 {
		t.Fatalf("coins = %+v", loot)
	}
}

func TestRollLootRealTables(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	opulent, ok := s.tables.Salvage.Salvage["32861"]
	if !ok {
		t.Fatal("opulent salvage missing")
	}
	// Walk the table to the Dragon cannonball line and
	// check the dropped collectionLog flag is restored.
	found := false
	roll := 0
	for _, line := range opulent.Table {
		if line.Item == 31916 {
			found = true
			mid := float64(roll+line.Weight/2) / float64(opulent.Total)
			loot := rollLoot(32861, opulent, func() float64 { return mid }, func([]int) bool { return true }, 0)
			// Pre-rolls may intervene with a constant random;
			// owns=true skips unlessOwned ones only. Accept a
			// pre-roll find, else require the collection log.
			if loot != nil && loot.item == 31916 && !loot.collectionLog {
				t.Fatalf("dragon cannonball lost its collection log flag: %+v", loot)
			}
		}
		roll += line.Weight
	}
	if !found {
		t.Fatal("dragon cannonball line missing from opulent salvage")
	}
	// Every shared line resolves to a known table.
	for _, line := range opulent.Table {
		if line.Item == 0 {
			if _, ok := salvageSharedTables[line.Name]; !ok {
				t.Fatalf("shared line %q has no table mapping", line.Name)
			}
		}
	}
}

func TestWreckLifecycle(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	resetSalvageState(s)
	var placed []int
	oldAdd := s.addObject
	s.addObject = func(obj *game.GameObject, playerUpdate bool) {
		placed = append(placed, obj.ID())
	}
	t.Cleanup(func() { s.addObject = oldAdd })
	stubSeaRandom(t, 0.0)
	s.startWrecks()

	wantRaised := 0
	for _, site := range s.tables.Salvage.Sites {
		wantRaised += site.Active
	}
	raised := 0
	var first *wreck
	for _, w := range s.salvageState.wrecks {
		if w.raised {
			raised++
			if first == nil {
				first = w
			}
		}
	}
	if raised != wantRaised {
		t.Fatalf("raised = %d, want %d", raised, wantRaised)
	}
	if len(placed) != wantRaised {
		t.Fatalf("placed %d active forms, want %d", len(placed), wantRaised)
	}

	// Despawn: the wreck sinks at its timer, its generation
	// bumps (crew view too), and a replacement rises.
	s.wreckStartDespawn(first)
	if first.sinksAt < 0 {
		t.Fatal("despawn did not start")
	}
	for s.salvageState.tick < first.sinksAt {
		s.wreckTick()
	}
	if first.raised {
		t.Fatal("wreck still raised at its sink tick")
	}
	if first.generation != 1 || first.crewView.Generation != 1 {
		t.Fatalf("generation = %d/%d, want 1/1", first.generation, first.crewView.Generation)
	}
	raisedAfter := 0
	for _, w := range s.salvageState.wrecks {
		if w.raised {
			raisedAfter++
		}
	}
	s.wreckTick() // replacement rises
	raisedNow := 0
	for _, w := range s.salvageState.wrecks {
		if w.raised {
			raisedNow++
		}
	}
	if raisedNow != raisedAfter+1 {
		t.Fatalf("raised after rise = %d, want %d", raisedNow, raisedAfter+1)
	}
	// Settle clears after two ticks.
	s.wreckTick()
	s.wreckTick()
	for _, w := range s.salvageState.wrecks {
		if w.settlesAt >= 0 && s.salvageState.tick >= w.settlesAt {
			t.Fatalf("wreck at %d,%d never settled", w.x, w.y)
		}
	}
}

// salvageTestBoat boards a raft and returns it with its
// hook loc.
func salvageTestBoat(t *testing.T, s *shared, core *game.Sailing, p *game.Player) (*game.Boat, game.BoatDeckLoc) {
	t.Helper()
	if _, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := core.ActiveBoat(p)
	// Ensure a salvaging hook is built: find a hotspot
	// allowing one and set it before boarding.
	hookRow := s.tables.facilityNamed("bronze salvaging hook")
	if hookRow != 0 {
		for _, spot := range s.tables.hotspotsOf(owned.Type) {
			for _, allowed := range spot.Allowed {
				if allowed == hookRow {
					s.tables.setFacility(owned, spot.ID, hookRow)
				}
			}
		}
	}
	if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := core.InstanceAboard(p)
	spec, ok := s.boatManager().GetSpec(boat)
	if !ok {
		t.Fatal("no spec")
	}
	for _, loc := range spec.Locs {
		if loc.Shape != 10 {
			continue
		}
		if obj := s.tables.defs.GetObject(loc.ID); obj != nil && s.hookTierOf(obj.Name) >= 0 {
			return boat, loc
		}
	}
	t.Fatal("no salvaging hook on the raft")
	return nil, game.BoatDeckLoc{}
}

func TestSalvageSessionReelsAndSinks(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	resetSalvageState(s)
	p, session := newSailingTestPlayer("salvager")
	setSailingLevel(p, 99)
	boat, hook := salvageTestBoat(t, s, core, p)

	// A raised small wreck two tiles off the hook.
	atX, atY, atLevel := hookTile(boat, hook)
	w := &wreck{
		site: 0, typ: "small", x: atX + 2, y: atY, z: atLevel, raised: true,
		sinksAt: -1, risesAt: -1, settlesAt: -1,
	}
	w.crewView = &crewWreck{Type: "small", X: w.x, Y: w.y, Z: w.z}
	s.salvageState.wrecks = []*wreck{w}

	stubSeaRandom(t, 0.0) // every roll succeeds
	row := s.wreckRow(w)
	salvageSession := &salvageSession{
		boat: boat, hook: hook, wreck: w, tier: 0,
		anims: s.hookAnims(hook.ID), generation: w.generation, hotspot: -1,
	}
	s.beginSalvage(p, salvageSession, func() { s.salvageTick(p, salvageSession) })
	for i := 0; i < settleTicks; i++ {
		s.tasks.Process(int64(i + 1))
	}
	if got := p.Inventory().GetAmount(row.Salvage); got != 1 {
		t.Fatalf("salvage reeled = %d, want 1 (messages %v)", got, session.messages)
	}
	if xp := sailingXP(p); xp <= 0 {
		t.Fatalf("no Sailing XP for the reel-in")
	}

	// The wreck sinks: the next tick ends the session with
	// the sunk message.
	w.generation++
	s.tasks.Process(settleTicks + 1)
	if s.salvageState.sessions[p] != nil {
		t.Fatal("session survived the sink")
	}
	if !messagesContain(session, msgSunk) {
		t.Fatalf("sunk message missing: %v", session.messages)
	}
}

func TestInspectWreck(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	resetSalvageState(s)
	p, _ := newSailingTestPlayer("inspector")
	w := &wreck{site: 0, typ: "small", x: 3100, y: 3000, z: 0, raised: true, sinksAt: -1, risesAt: -1, settlesAt: -1}
	w.crewView = &crewWreck{Type: "small", X: w.x, Y: w.y, Z: w.z}
	s.salvageState.wrecks = []*wreck{w}
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: s.wreckRow(w).Active, ClickType: 1,
		Location: game.Location{X: w.x, Y: w.y, Z: w.z},
	}
	s.inspectWreck(event)
	if !event.Handled {
		t.Fatal("inspect not handled")
	}
	// A sunken wreck's inspect falls through.
	w.raised = false
	event.Handled = false
	s.inspectWreck(event)
	if event.Handled {
		t.Fatal("sunken wreck inspect handled")
	}
}

func TestSortSalvage(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	resetSalvageState(s)
	p, session := newSailingTestPlayer("sorter")
	setSailingLevel(p, 99)

	// The lowest-id salvage in the data.
	next := s.nextSalvage(p)
	if next != nil {
		t.Fatal("nextSalvage with an empty inventory")
	}
	salvageID := 0
	for id := range s.tables.Salvage.Salvage {
		parsed := 0
		for _, ch := range id {
			parsed = parsed*10 + int(ch-'0')
		}
		if salvageID == 0 || parsed < salvageID {
			salvageID = parsed
		}
	}
	p.Inventory().AddItem(game.NewItem(salvageID, 1))

	stubSeaRandom(t, 0.5)
	event := &plugins.ObjectInteractionEvent{Player: p}
	if !s.sortSalvage(event) {
		t.Fatal("sort not handled")
	}
	if !messagesContain(session, msgSortBegin) {
		t.Fatalf("sort begin missing: %v", session.messages)
	}
	for i := 0; i < sortTicks; i++ {
		s.tasks.Process(int64(i + 1))
	}
	if got := p.Inventory().GetAmount(salvageID); got != 0 {
		t.Fatalf("salvage left = %d, want 0", got)
	}
	if xp := sailingXP(p); xp <= 0 {
		t.Fatal("no Sailing XP for sorting")
	}
	if s.salvageState.sessions[p] != nil {
		t.Fatal("sort session survived the last salvage")
	}
	found := false
	for _, message := range session.messages {
		if strings.Contains(message, "You sort through the") {
			found = true
		}
	}
	if !found {
		t.Fatalf("find line missing: %v", session.messages)
	}
}
