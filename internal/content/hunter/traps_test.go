package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

// Traps tests: lay -> idle -> collapse / dismantle, bait,
// build, ground activate, eligibility and rewards, against
// the real rev-242 tables.

func layTrap(t *testing.T, s *shared, p *game.Player, kind string) *hunterTrap {
	t.Helper()
	s.registerGroundItem = func(item *game.ItemOnGround) {}
	s.deregisterGroundItem = func(item *game.ItemOnGround) {}
	def := s.trapRow(kind)
	if def == nil || def.Item <= 0 {
		t.Fatalf("trap %s has no item", kind)
	}
	p.Inventory().Adds(def.Item, 1)
	if !s.trapActivate(&plugins.PluginItemActionEvent{Player: p, ItemID: def.Item}) {
		t.Fatalf("trapActivate %s: got false", kind)
	}
	// Lay takes def.LayTicks ticks (bird 3, box 2).
	for i := 0; i < 5 && len(s.trapState.traps) == 0; i++ {
		s.tick++
		s.processActions()
	}
	if len(s.trapState.traps) == 0 {
		t.Fatalf("trap %s never laid", kind)
	}
	for trap := range s.trapState.traps {
		return trap
	}
	return nil
}

func TestTrapLayBirdSnare(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Snare")
	setHunterLevel(p, 1)
	trap := layTrap(t, s, p, "bird")
	if trap.state != "idle" {
		t.Errorf("laid trap state: got %q, want idle", trap.state)
	}
	if len(trap.objects) == 0 {
		t.Errorf("laid trap has no locs")
	}
	if trap.objects[0].ID() != tables.Traps["bird"].Idle {
		t.Errorf("laid trap loc: got %d, want idle %d", trap.objects[0].ID(), tables.Traps["bird"].Idle)
	}
	// The snare left the inventory (it is on the floor / in the trap).
	if p.Inventory().Contains(tables.Traps["bird"].Item) {
		t.Errorf("snare still in the inventory after laying")
	}
}

func TestTrapLimitByLevel(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Limit")
	setHunterLevel(p, 1)
	if got := s.trapLimit(p, "bird"); got != 2 {
		t.Errorf("level 1 trap limit: got %d, want 2", got)
	}
	setHunterLevel(p, 99)
	if got := s.trapLimit(p, "bird"); got != 5 {
		t.Errorf("level 99 trap limit: got %d, want 5", got)
	}
	if got := s.trapLimit(p, "rabbit"); got != 5 {
		t.Errorf("level 99 rabbit limit: got %d, want 5", got)
	}
	if got := s.trapLimit(p, "deadfall"); got != 2 {
		t.Errorf("deadfall limit: got %d, want 2", got)
	}
}

func TestTrapCollapseReturnsSnare(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Collapse")
	setHunterLevel(p, 1)
	dropped := 0
	trap := layTrap(t, s, p, "bird")
	// layTrap installs a no-op ground-item seam; capture
	// drops only after the trap is laid.
	s.registerGroundItem = func(item *game.ItemOnGround) { dropped++ }
	s.tick = trap.expires
	s.processTraps()
	if len(s.trapState.traps) != 0 {
		t.Errorf("collapsed trap still laid")
	}
	if dropped == 0 {
		t.Errorf("collapse dropped nothing")
	}
}

func TestTrapDismantleReturnsSnare(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Dismantle")
	setHunterLevel(p, 1)
	trap := layTrap(t, s, p, "bird")
	if !s.trapDismantle(&plugins.ObjectInteractionEvent{Player: p, Object: trap.objects[0], ObjectID: trap.objects[0].ID()}) {
		t.Fatalf("dismantle: got false")
	}
	for i := 0; i < 4; i++ {
		s.tick++
		s.processActions()
	}
	if len(s.trapState.traps) != 0 {
		t.Errorf("dismantled trap still laid")
	}
	if !p.Inventory().Contains(tables.Traps["bird"].Item) {
		t.Errorf("dismantle did not return the snare")
	}
}

func TestTrapBaitAcceptAndReject(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Bait")
	setHunterLevel(p, 53)
	p.SetAttribute("quest.eagles_peak.stage", 6)
	trap := layTrap(t, s, p, "box")
	// A wrong bait is refused.
	bones := s.hunterItemID("BONES")
	p.Inventory().Adds(bones, 1)
	if !s.trapBait(&plugins.ItemOnObjectEvent{Player: p, Object: trap.objects[0], ObjectID: trap.objects[0].ID(), ItemID: bones}) {
		t.Fatalf("bait with wrong item: got false, want true (claimed)")
	}
	if trap.bait != nil {
		t.Errorf("wrong bait was accepted")
	}
	// The chinchompa bait is accepted.
	tomato := s.hunterItemID("SPICY_TOMATO")
	p.Inventory().Adds(tomato, 1)
	if !s.trapBait(&plugins.ItemOnObjectEvent{Player: p, Object: trap.objects[0], ObjectID: trap.objects[0].ID(), ItemID: tomato}) {
		t.Fatalf("bait with spicy tomato: got false")
	}
	if trap.bait == nil || trap.bait.id != tomato {
		t.Errorf("spicy tomato was not accepted as bait")
	}
	// A second bait is refused.
	if !s.trapBait(&plugins.ItemOnObjectEvent{Player: p, Object: trap.objects[0], ObjectID: trap.objects[0].ID(), ItemID: tomato}) {
		t.Fatalf("second bait: got false")
	}
	if trap.bait == nil || trap.bait.amount != 1 {
		t.Errorf("second bait changed the bait: %+v", trap.bait)
	}
}

func TestTrapBuildNetTrap(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Net")
	setHunterLevel(p, 47)
	p.Inventory().Adds(s.hunterItemID("ROPE"), 1)
	p.Inventory().Adds(s.hunterItemID("SMALL_FISHING_NET"), 1)
	treeID := tables.Traps["orange"].Tree
	tree := game.NewGameObject(treeID, p.Location(), 10, 0, nil)
	if !s.trapBuild(&plugins.ObjectInteractionEvent{Player: p, Object: tree, ObjectID: treeID}) {
		t.Fatalf("build on young tree: got false")
	}
	for i := 0; i < 4 && len(s.trapState.traps) == 0; i++ {
		s.tick++
		s.processActions()
	}
	if len(s.trapState.traps) == 0 {
		t.Fatalf("net trap never laid")
	}
	for trap := range s.trapState.traps {
		if trap.kind != "orange" {
			t.Errorf("built trap kind: got %q, want orange", trap.kind)
		}
		if len(trap.objects) != 2 {
			t.Errorf("idle net trap locs: got %d, want 2 (tree + net)", len(trap.objects))
		}
	}
}

func TestTrapGroundActivate(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Ground")
	setHunterLevel(p, 1)
	s.registerGroundItem = func(item *game.ItemOnGround) {}
	s.deregisterGroundItem = func(item *game.ItemOnGround) {}
	snare := tables.Traps["bird"].Item
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, p.Location(), snare, 1, nil, false, -1, false, nil)
	if !s.trapGroundActivate(&plugins.GroundItemClickEvent{Player: p, GroundItem: ground, GroundItemID: snare, ClickType: 4, Location: p.Location()}) {
		t.Fatalf("groundActivate: got false")
	}
	for i := 0; i < 5 && len(s.trapState.traps) == 0; i++ {
		s.tick++
		s.processActions()
	}
	if len(s.trapState.traps) == 0 {
		t.Errorf("ground snare never laid")
	}
}

func TestTrapEligiblePyreFoxSide(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Fox")
	setHunterLevel(p, 57)
	foxID := s.creatureNPCID("PYRE_FOX")
	fox := game.NewNPC(foxID, game.Location{X: 1999, Y: 3200, Z: 0})
	fox.SetRegistered(true)
	fox.Visible = true
	fox.Hitpoints = 10
	trap := &hunterTrap{player: p, kind: "deadfall", location: game.Location{X: 1999, Y: 3200, Z: 0}}
	creature := tables.CreatureByNPC[foxID]
	if !s.trapEligible(trap, fox, creature) {
		t.Errorf("pyre fox west of 2000: got ineligible, want eligible")
	}
	trap.location = game.Location{X: 2001, Y: 3200, Z: 0}
	fox.SetLocation(game.Location{X: 2001, Y: 3200, Z: 0})
	if s.trapEligible(trap, fox, creature) {
		t.Errorf("pyre fox east of 2000: got eligible, want ineligible")
	}
}

func TestTrapHeading(t *testing.T) {
	s := newShared(nil)
	trap := &hunterTrap{location: game.Location{X: 3200, Y: 3200, Z: 0}}
	trap.luredFrom = game.Location{X: 3200, Y: 3203, Z: 0}
	if got := s.trapHeading(trap); got != "n" {
		t.Errorf("heading north: got %q, want n", got)
	}
	trap.luredFrom = game.Location{X: 3197, Y: 3200, Z: 0}
	if got := s.trapHeading(trap); got != "w" {
		t.Errorf("heading west: got %q, want w", got)
	}
}

func TestCatchRewardsLarupiaFur(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Fur")
	setHunterLevel(p, 31)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0.999999 }
	defer func() { mathRandFloat64 = stub }()
	larupia := tables.CreatureByNPC[s.creatureNPCID("SPINED_LARUPIA")]
	trap := &hunterTrap{player: p, kind: "pit", creature: larupia}
	rewards := s.catchRewards(trap)
	raw := s.hunterItemID("RAW_LARUPIA")
	foundRaw := false
	for _, r := range rewards {
		if r.ID == raw {
			foundRaw = true
		}
	}
	if !foundRaw {
		t.Errorf("larupia rewards lack raw larupia: %v", rewards)
	}
	tatty := s.hunterItemID("TATTY_LARUPIA_FUR")
	if tatty <= 0 {
		t.Skip("tatty larupia fur does not resolve in this cache")
	}
	foundTatty := false
	for _, r := range rewards {
		if r.ID == tatty {
			foundTatty = true
		}
	}
	if !foundTatty {
		t.Errorf("high roll did not swap in tatty fur: %v", rewards)
	}
}

func TestTrapInvestigate(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Inv")
	setHunterLevel(p, 1)
	trap := layTrap(t, s, p, "bird")
	if !s.trapInvestigate(&plugins.ObjectInteractionEvent{Player: p, Object: trap.objects[0], ObjectID: trap.objects[0].ID()}) {
		t.Errorf("investigate: got false, want true")
	}
	// Another player's trap: investigate claims the click but
	// says nothing of use (owned() refuses).
	other := newTestPlayer("Other")
	if !s.trapInvestigate(&plugins.ObjectInteractionEvent{Player: other, Object: trap.objects[0], ObjectID: trap.objects[0].ID()}) {
		t.Errorf("investigate by non-owner: got false, want true")
	}
}

// TestTrapLureStepsNpcToTrap is the Phase 61 live regression:
// the trap lure used MovementQueue.RequestWalk, which is
// player-only and a no-op for NPCs, so a lured swift never
// walked to the snare and no trap ever caught live (the snare
// stayed idle for 65s with a swift in range). The lure now
// steps the NPC one tile per tick toward the trap (the
// drift-net step-towards precedent) and the attempt fires on
// arrival.
func TestTrapLureStepsNpcToTrap(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Lure")
	setHunterLevel(p, 1)
	trap := layTrap(t, s, p, "bird")
	// The player must step off the trap tile: a trap never
	// lures while its owner stands on it.
	p.SetLocation(game.Location{X: 3202, Y: 3200, Z: 0})
	swiftID := s.creatureNPCID("CRIMSON_SWIFT")
	swift := game.NewNPC(swiftID, game.Location{X: 3202, Y: 3200, Z: 0})
	swift.SetRegistered(true)
	swift.Visible = true
	swift.Hitpoints = 10
	s.npcsFunc = func() []*game.NPC { return []*game.NPC{swift} }
	trap.next = s.tick
	settled := ""
	for i := 0; i < 12 && settled == ""; i++ {
		s.tick++
		s.processTraps()
		switch trap.state {
		case "caught", "failed":
			settled = trap.state
		}
	}
	if settled == "" {
		t.Fatalf("trap state after 12 ticks: got %q, want caught or failed (lure never completed)", trap.state)
	}
	if swift.Location() != trap.location {
		t.Errorf("swift location: got %v, want trap tile %v (lure never walked it in)", swift.Location(), trap.location)
	}
}

// TestHunterRegistersQuestStages is the Phase 61 live
// regression: box traps refused to lay ("You need to learn
// how to use box traps from Nickolaus during Eagles' Peak.")
// despite a seeded Eagles' Peak stage 6, because
// applySaveAttributes only loads PersistAttribute-registered
// keys and the Hunter plugin had never registered the two
// quest stages it reads. Loading the plugin must register
// both (the runecrafting PersistAttribute precedent).
func TestHunterRegistersQuestStages(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	hub.Load()
	keys := persist.PersistentAttributeKeys()
	for _, want := range []string{"quest.eagles_peak.stage", "quest.bone_voyage.stage"} {
		found := false
		for _, k := range keys {
			if k == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("persistent attributes: missing %q (seeded quest stages must load at login)", want)
		}
	}
}
