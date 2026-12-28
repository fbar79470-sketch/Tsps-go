package hunter

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Catching tests: falconry hire/catch/retrieve, the equipment
// gate, butterflies, implings and the boost. Real tables come
// from loadRealTables (tables_test.go); rolls are seeded
// through mathRandFloat64 for determinism.

// catchingPlayer is newTestPlayer with coins marked stackable:
// the shared fakeItemDefs marks nothing stackable except red
// feathers, so a 500-coin stack would fill all 28 inventory
// slots one coin each and the hire fee could never be paid.
// Real coins (995) are stackable.
func catchingPlayer(name string) *game.Player {
	p := newTestPlayer(name)
	p.SetItemDefinitions(&fakeItemDefs{
		names: map[int]string{
			1001: "Bones", 1002: "Raw bird meat", 1003: "Red feather",
			1004: "Bird snare", 1005: "Box trap",
		},
		stackable: map[int]bool{1003: true, 995: true},
	})
	return p
}

// loadTablesWarmed is loadRealTables plus warming the
// interface gameval map while the seed-cache store is still
// open: loadRealTables closes the store on return, and the
// interface map — unlike the obj/npc/loc maps, which
// LoadFromCache warms — is only built on first use, so after
// the close it fails with "file already closed". Warming
// caches the map in the defs, so later GetInterfaceId calls
// work.
func loadTablesWarmed(t *testing.T) (*Tables, *cache.CacheDefinitions) {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	if _, _, err := defs.GetInterfaceId("ii_tracker"); err != nil {
		t.Fatalf("warm ii_tracker: %v", err)
	}
	if _, _, err := defs.GetInterfaceId("bank_deposit_imp"); err != nil {
		t.Fatalf("warm bank_deposit_imp: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	return tables, defs
}

func newCatchingShared(t *testing.T) *shared {
	t.Helper()
	tables, _ := loadRealTables(t)
	return newShared(tables)
}

func TestHunterItemIDsResolve(t *testing.T) {
	s := newCatchingShared(t)
	for _, key := range []string{
		"COINS", "BUTTERFLY_NET", "MAGIC_BUTTERFLY_NET", "BUTTERFLY_JAR",
		"IMPLING_JAR", "FALCONERS_GLOVE", "FALCONERS_GLOVE_2", "NOOSE_WAND",
		"RING_OF_PURSUIT", "MAGIC_BOX", "IMP_IN_A_BOX_2_", "IMP_IN_A_BOX_1_",
		"BONES", "GRUBBY_KEY", "ELVEN_SIGNET", "DRAGON_JAVELIN_TIPS",
		"STICK", "UNHOLY_SYMBOL_3", "LAMP",
		"CLUE_SCROLL_BEGINNER_", "CLUE_SCROLL_EASY_", "CLUE_SCROLL_MEDIUM_",
		"CLUE_SCROLL_HARD_", "CLUE_SCROLL_ELITE_", "SCROLL_BOX_BEGINNER_",
	} {
		if id := s.resolveItemID(key); id <= 0 {
			t.Errorf("resolveItemID(%q): got %d, want > 0", key, id)
		}
	}
	// POLAR_KEBBIT / COMMON_KEBBIT are deliberately absent:
	// TS NpcIdentifiers has no such entries either (Tracking
	// passes H.core.NpcIdentifiers[last.kebbit.toUpperCase()]
	// = undefined for them), so resolveNPCID returns -1 by
	// design and trackingCatchPrey carries -1 into xp.
	for _, key := range []string{"DARK_KEBBIT", "SPOTTED_KEBBIT", "DASHING_KEBBIT"} {
		if id := s.resolveNPCID(key); id <= 0 {
			t.Errorf("resolveNPCID(%q): got %d, want > 0", key, id)
		}
	}
}

func TestCatchingHireAndReturn(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Hire")
	setHunterLevel(p, 43)
	coins := s.resolveItemID("COINS")
	glove2 := s.resolveItemID("FALCONERS_GLOVE_2")
	p.Inventory().Adds(coins, 500)
	if !s.catchingHire(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatalf("hire: got false, want true")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != glove2 {
		t.Errorf("hire weapon: got %d, want glove %d", got, glove2)
	}
	if p.Inventory().GetAmount(coins) != 0 {
		t.Errorf("hire fee: coins left %d, want 0", p.Inventory().GetAmount(coins))
	}
	// Hiring again returns the falcon.
	if !s.catchingHire(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatalf("return: got false, want true")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != -1 {
		t.Errorf("return weapon: got %d, want -1 (empty)", got)
	}
}

func TestCatchingHireRefusals(t *testing.T) {
	s := newCatchingShared(t)
	coins := s.resolveItemID("COINS")
	// Too low a level.
	p := catchingPlayer("Low")
	setHunterLevel(p, 42)
	p.Inventory().Adds(coins, 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != -1 {
		t.Errorf("low level hire: weapon %d, want -1", got)
	}
	if p.Inventory().GetAmount(coins) != 500 {
		t.Errorf("low level hire: coins %d, want 500", p.Inventory().GetAmount(coins))
	}
	// Hands full.
	p2 := catchingPlayer("Full")
	setHunterLevel(p2, 43)
	p2.Inventory().Adds(coins, 500)
	p2.Equipment().Set(game.WeaponSlot, game.NewItem(s.resolveItemID("BONES"), 1))
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p2})
	if got := p2.Equipment().ItemAt(game.WeaponSlot).ID(); got == s.resolveItemID("FALCONERS_GLOVE_2") {
		t.Errorf("hands-full hire: got the falcon")
	}
	// No coins.
	p3 := catchingPlayer("Poor")
	setHunterLevel(p3, 43)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p3})
	if got := p3.Equipment().ItemAt(game.WeaponSlot).ID(); got != -1 {
		t.Errorf("no-coins hire: weapon %d, want -1", got)
	}
}

func TestCatchingEquipmentGate(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Gate")
	setHunterLevel(p, 43)
	p.Inventory().Adds(s.resolveItemID("COINS"), 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot, game.HandsSlot} {
		event := &plugins.CanEquipEvent{Player: p, Slot: slot}
		s.catchingEquipment(event)
		if event.Allow == nil || *event.Allow {
			t.Errorf("equip slot %d with falcon: Allow %v, want false", slot, event.Allow)
		}
		unequip := &plugins.CanUnequipEvent{Player: p, Slot: slot}
		s.catchingUnequip(unequip)
		if unequip.Allow == nil || *unequip.Allow {
			t.Errorf("unequip slot %d with falcon: Allow %v, want false", slot, unequip.Allow)
		}
	}
	// An unrelated slot is untouched.
	event := &plugins.CanEquipEvent{Player: p, Slot: game.AmuletSlot}
	s.catchingEquipment(event)
	if event.Allow != nil {
		t.Errorf("equip amulet slot with falcon: Allow %v, want nil", event.Allow)
	}
	// Without a falcon, nothing is gated.
	p2 := catchingPlayer("NoFalcon")
	event2 := &plugins.CanEquipEvent{Player: p2, Slot: game.WeaponSlot}
	s.catchingEquipment(event2)
	if event2.Allow != nil {
		t.Errorf("equip without falcon: Allow %v, want nil", event2.Allow)
	}
}

func TestCatchFalconNoSpawner(t *testing.T) {
	s := newCatchingShared(t)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	p := catchingPlayer("Falcon")
	setHunterLevel(p, 99)
	p.Inventory().Adds(s.resolveItemID("COINS"), 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	preyID := s.tables.Falconry[0].NPC
	prey := game.NewNPC(preyID, p.Location())
	prey.SetRegistered(true)
	prey.SetHitpoints(10)
	prey.Visible = true
	if !s.catchingCatchNpc(&plugins.NpcInteractionEvent{Player: p, NPC: prey, NpcID: preyID}) {
		t.Fatalf("catchNpc falconry: got false, want true")
	}
	// The 2-tick begin finishes on the next ticks; with no
	// spawner seam the falcon spawn fails and the glove is
	// restored to the falconer's glove.
	s.tick = 2
	s.processActions()
	if len(s.catchingState.falcons) != 0 {
		t.Errorf("falcon state after failed spawn: %d entries, want 0", len(s.catchingState.falcons))
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != s.resolveItemID("FALCONERS_GLOVE_2") {
		t.Errorf("glove after failed spawn: got %d, want glove2", got)
	}
}

func TestFalconRetrieve(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Retrieve")
	setHunterLevel(p, 99)
	p.Inventory().Adds(s.resolveItemID("COINS"), 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	def := s.tables.Falconry[0]
	falcon := game.NewNPC(def.Falcon, p.Location())
	falcon.SetRegistered(true)
	falcon.Visible = true
	s.catchingMaps()
	state := &falconState{falcon: falcon, player: p, def: def, due: s.tick + 1000}
	s.catchingState.falcons[p] = state
	s.catchingState.caught[falcon] = state
	// The wrong player cannot retrieve it.
	other := catchingPlayer("Other")
	other.SetLocation(p.Location())
	if !s.catchingRetrieve(&plugins.NpcInteractionEvent{Player: other, NPC: falcon}) {
		t.Errorf("wrong-player retrieve: got false, want true (claimed)")
	}
	if _, ok := s.catchingState.caught[falcon]; !ok {
		t.Errorf("wrong-player retrieve removed the falcon")
	}
	// The owner retrieves: bones + fur land, XP lands, the
	// falcon state clears and the glove returns.
	if !s.catchingRetrieve(&plugins.NpcInteractionEvent{Player: p, NPC: falcon}) {
		t.Fatalf("retrieve: got false, want true")
	}
	s.tick = 1
	s.processActions()
	if _, ok := s.catchingState.caught[falcon]; ok {
		t.Errorf("retrieve left the falcon state behind")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != s.resolveItemID("FALCONERS_GLOVE_2") {
		t.Errorf("glove after retrieve: got %d, want glove2", got)
	}
	if !p.Inventory().Contains(s.resolveItemID("BONES")) {
		t.Errorf("retrieve: no bones in inventory")
	}
	if !p.Inventory().Contains(def.Fur) {
		t.Errorf("retrieve: no fur in inventory")
	}
	if p.Skills().Experience(game.SkillHunter) < int(def.XP) {
		t.Errorf("retrieve XP: got %d, want >= %v", p.Skills().Experience(game.SkillHunter), def.XP)
	}
}

func TestFalconProcessExpiry(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Expiry")
	setHunterLevel(p, 99)
	p.Inventory().Adds(s.resolveItemID("COINS"), 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	def := s.tables.Falconry[0]
	falcon := game.NewNPC(def.Falcon, p.Location())
	falcon.SetRegistered(true)
	s.catchingMaps()
	s.catchingState.falcons[p] = &falconState{falcon: falcon, player: p, def: def, due: 5}
	s.catchingState.caught[falcon] = s.catchingState.falcons[p]
	// The expiry happens on the falconry grounds: a player
	// standing off them would have the glove stripped by the
	// grounds cleanup instead (processCatching's gloved
	// loop), so stand inside 2360-2399 x 3570-3620.
	p.SetLocation(game.Location{X: 2370, Y: 3590, Z: 0})
	s.tick = 5
	s.processCatching()
	if len(s.catchingState.falcons) != 0 {
		t.Errorf("expired falcon not removed")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot).ID(); got != s.resolveItemID("FALCONERS_GLOVE_2") {
		t.Errorf("glove after expiry: got %d, want glove2", got)
	}
}

// TestFalconProcessRegistrationGrace pins the live-found
// 2026-12-01 falconry bug: the Go spawner queues the falcon
// (QueueAddNPC, drained after the Hunter tick in the cycle),
// so at the spawn tick's processCatching the falcon is not
// registered yet and the state must survive; a falcon still
// unregistered after the grace is gone and is removed.
func TestFalconProcessRegistrationGrace(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Grace")
	setHunterLevel(p, 99)
	p.Inventory().Adds(s.resolveItemID("COINS"), 500)
	s.catchingHire(&plugins.NpcInteractionEvent{Player: p})
	def := s.tables.Falconry[0]
	falcon := game.NewNPC(def.Falcon, p.Location())
	// Deliberately NOT registered: the queued spawn has not
	// drained yet.
	s.catchingMaps()
	s.catchingState.falcons[p] = &falconState{falcon: falcon, player: p, def: def, due: 100, spawned: 10}
	s.catchingState.caught[falcon] = s.catchingState.falcons[p]
	p.SetLocation(game.Location{X: 2370, Y: 3590, Z: 0})
	s.tick = 10 // the spawn tick itself
	s.processCatching()
	if len(s.catchingState.falcons) != 1 {
		t.Fatalf("spawn-tick processCatching removed the pending falcon")
	}
	// Registration lands at the drain; the state then lives
	// until due.
	falcon.SetRegistered(true)
	s.tick = 50
	s.processCatching()
	if len(s.catchingState.falcons) != 1 {
		t.Fatalf("registered falcon removed before due")
	}
	// A falcon that never registers is removed once the
	// grace passes.
	falcon.SetRegistered(false)
	s.tick = 50
	s.processCatching()
	if len(s.catchingState.falcons) != 0 {
		t.Errorf("never-registered falcon kept past the grace")
	}
}

func TestButterflyRelease(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Release")
	def := s.tables.Butterflies[0] // ruby harvest
	p.Inventory().Adds(def.Jar, 1)
	if !s.catchingRelease(&plugins.PluginItemActionEvent{Player: p, ItemID: def.Jar}) {
		t.Fatalf("release: got false, want true")
	}
	if p.Inventory().Contains(def.Jar) {
		t.Errorf("release left the jar behind")
	}
	if !p.Inventory().Contains(s.resolveItemID("BUTTERFLY_JAR")) {
		t.Errorf("release did not return an empty butterfly jar")
	}
	if s.catchingRelease(&plugins.PluginItemActionEvent{Player: p, ItemID: 123456}) {
		t.Errorf("release of an unknown jar: got true, want false")
	}
}

func TestImplingLootJar(t *testing.T) {
	s := newCatchingShared(t)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	p := catchingPlayer("Loot")
	def := s.tables.ImplingByKey["BABY"]
	p.Inventory().Adds(def.Jar, 1)
	if !s.catchingLoot(&plugins.PluginItemActionEvent{Player: p, ItemID: def.Jar}) {
		t.Fatalf("loot: got false, want true")
	}
	if p.Inventory().Contains(def.Jar) {
		t.Errorf("loot left the jar behind")
	}
	// Seeded roll 0: the first BABY loot row (weight 10) is
	// drawn, and both clue rolls (1/50, 1/100) hit.
	first := s.tables.ImplingLoot["BABY"][0]
	if !p.Inventory().Contains(first.ItemID) {
		t.Errorf("loot: no %d (first BABY row) in inventory", first.ItemID)
	}
	if !p.Inventory().Contains(s.resolveItemID("CLUE_SCROLL_BEGINNER_")) {
		t.Errorf("loot: no beginner clue scroll in inventory")
	}
	if !p.Inventory().Contains(s.resolveItemID("CLUE_SCROLL_EASY_")) {
		t.Errorf("loot: no easy clue scroll in inventory")
	}
	// A second Loot click with no jar left claims the click
	// and changes nothing.
	if !s.catchingLoot(&plugins.PluginItemActionEvent{Player: p, ItemID: def.Jar}) {
		t.Errorf("second loot: got false, want true")
	}
}

func TestCatchImplingBarehanded(t *testing.T) {
	s := newCatchingShared(t)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	p := catchingPlayer("Catch")
	setHunterLevel(p, 99)
	def := s.tables.ImplingByKey["BABY"]
	npc := game.NewNPC(def.NPCs[0], p.Location())
	npc.SetRegistered(true)
	npc.SetHitpoints(10)
	npc.Visible = true
	if !s.catchingCatchNpc(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: def.NPCs[0]}) {
		t.Fatalf("catchNpc impling: got false, want true")
	}
	if p.Skills().Experience(game.SkillHunter) < int(def.XP) {
		t.Errorf("impling XP: got %d, want >= %v", p.Skills().Experience(game.SkillHunter), def.XP)
	}
	if _, ok := s.hidden[npc]; !ok {
		t.Errorf("caught impling was not hidden")
	}
	if !p.Inventory().Contains(s.tables.ImplingLoot["BABY"][0].ItemID) {
		t.Errorf("unjarred catch: no loot in inventory")
	}
}

func TestCatchingBoost(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Booster")
	target := catchingPlayer("Target")
	target.SetLocation(p.Location())
	target.Skills().SetMaxLevel(game.SkillAttack, 99)
	target.Skills().SetCurrentLevel(game.SkillAttack, 50, true)
	def := s.tables.Butterflies[0] // ruby harvest: Attack boost
	p.Inventory().Adds(def.Jar, 1)
	event := &plugins.PluginItemOnPlayerEvent{Player: p, Target: target, ItemID: def.Jar}
	s.catchingBoost(event)
	if !event.Handled {
		t.Errorf("boost: event not handled")
	}
	// boostSkill: +floor(99 * 0.15) + 4 = 18.
	if got := target.Skills().CurrentLevel(game.SkillAttack); got != 68 {
		t.Errorf("boosted Attack: got %d, want 68", got)
	}
	if p.Inventory().Contains(def.Jar) {
		t.Errorf("boost left the jar behind")
	}
	if !p.Inventory().Contains(s.resolveItemID("BUTTERFLY_JAR")) {
		t.Errorf("boost did not return an empty butterfly jar")
	}
	// Out of range: nothing happens, the jar stays.
	far := catchingPlayer("Far")
	far.SetLocation(game.Location{X: 3300, Y: 3300, Z: 0})
	p.Inventory().Adds(def.Jar, 1)
	s.catchingBoost(&plugins.PluginItemOnPlayerEvent{Player: p, Target: far, ItemID: def.Jar})
	if !p.Inventory().Contains(def.Jar) {
		t.Errorf("out-of-range boost consumed the jar")
	}
}

func TestMatthiasConditionAndAction(t *testing.T) {
	s := newCatchingShared(t)
	p := catchingPlayer("Matthias")
	coins := s.resolveItemID("COINS")
	cond := func(text string) *bool {
		return s.matthiasCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, Definition: fakeNPCDefinition{name: "Matthias"}},
			Text:               text,
		})
	}
	if got := cond("If the player hasn't invested in the Falconry area:"); got == nil || !*got {
		t.Errorf("not-invested condition: got %v, want true", got)
	}
	if got := cond("If the player has invested in the Falconry area already:"); got == nil || *got {
		t.Errorf("invested condition: got %v, want false", got)
	}
	if got := cond("If the player has 500,000 coins in their inventory:"); got == nil || *got {
		t.Errorf("has-coins condition: got %v, want false", got)
	}
	if got := cond("Something else entirely:"); got != nil {
		t.Errorf("unknown condition: got %v, want nil", got)
	}
	p.Inventory().Adds(coins, 500000)
	if got := cond("If the player has 500,000 coins in their inventory:"); got == nil || !*got {
		t.Errorf("has-coins condition with coins: got %v, want true", got)
	}
	event := &game.NpcDialogueActionEvent{Player: p, DefinitionName: "Matthias", Action: "give", Target: "500,000 coins"}
	s.matthiasAction(event)
	if !event.Handled {
		t.Errorf("matthias action: not handled")
	}
	if !s.matthiasInvested(p) {
		t.Errorf("matthias action: not invested")
	}
	if p.Inventory().GetAmount(coins) != 0 {
		t.Errorf("matthias action: coins left %d, want 0", p.Inventory().GetAmount(coins))
	}
	// A second give does nothing (already invested).
	event2 := &game.NpcDialogueActionEvent{Player: p, DefinitionName: "Matthias", Action: "give", Target: "500,000 coins"}
	s.matthiasAction(event2)
	if !s.matthiasInvested(p) {
		t.Errorf("second give: investment lost")
	}
}

// fakeNPCDefinition is a minimal plugins.NpcDefinition for
// dialogue-condition tests.
type fakeNPCDefinition struct{ name string }

func (f fakeNPCDefinition) ID() int            { return 0 }
func (f fakeNPCDefinition) Name() string       { return f.name }
func (f fakeNPCDefinition) Actions() []string  { return nil }
func (f fakeNPCDefinition) Size() int          { return 1 }
func (f fakeNPCDefinition) IsAttackable() bool { return false }
