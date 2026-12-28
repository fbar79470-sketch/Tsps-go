package construction

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 handler tests: a fake session capturing what
// content sends, real game.Player fixtures, and the shared
// driven directly (the runecrafting test shape). The fake is
// a copy of runecrafting's, plus the interface sender
// (SendInterface/CloseInterface), SendSubInterface and the
// interruptible-interface runtime the C1 handlers use.

// ---- fake session ----

type c1FakeSession struct {
	messages       []string
	varbits        map[int]int
	varps          map[int]int
	sounds         []c1SoundSent
	interfaces     []int
	closedIfaces   []int
	subInterfaces  []c1SubIface
	scripts        []int
	interfaceFlags []c1IfaceFlags
}

type c1SoundSent struct {
	id, loops, delay int
}

type c1SubIface struct {
	targetUID, groupID, typ int
}

type c1IfaceFlags struct {
	uid, fromSlot, toSlot, flags int
}

func (s *c1FakeSession) SendPacket(packet []byte) {}
func (s *c1FakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *c1FakeSession) SendDestination(x, y int) {}
func (s *c1FakeSession) SendVarp(id, value int) {
	if s.varps == nil {
		s.varps = make(map[int]int)
	}
	s.varps[id] = value
}
func (s *c1FakeSession) FlushTick(cycle int64) error   { return nil }
func (s *c1FakeSession) Close(code int, reason string) {}
func (s *c1FakeSession) IsOpen() bool                  { return true }
func (s *c1FakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *c1FakeSession) SendTypedGameMessage(chatType int, message, from string) {}
func (s *c1FakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *c1FakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *c1FakeSession) GetVarp(id int) int   { return s.varps[id] }
func (s *c1FakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, c1SoundSent{id: soundID, loops: loopType, delay: delay})
}
func (s *c1FakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *c1FakeSession) SendChatboxInterface(groupID int, unclamp bool) {
	s.interfaces = append(s.interfaces, groupID)
}
func (s *c1FakeSession) SendNpcHeadOnInterface(npcID, uid int)       {}
func (s *c1FakeSession) SendPlayerHeadOnInterface(uid int)           {}
func (s *c1FakeSession) SendInterfaceAnimation(uid, animationID int) {}
func (s *c1FakeSession) SendString(text string, uid int)             {}
func (s *c1FakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptID)
}
func (s *c1FakeSession) SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int) {
	s.interfaceFlags = append(s.interfaceFlags, c1IfaceFlags{uid: uid, fromSlot: fromSlot, toSlot: toSlot, flags: flags})
}
func (s *c1FakeSession) SendItemOnInterfaces(uid, itemID, amount int) {}
func (s *c1FakeSession) SendInterfaceScript(scriptID int)             {}
func (s *c1FakeSession) SendInterfaceRemoval()                        {}
func (s *c1FakeSession) IsChatboxInterface(groupID int) bool          { return false }
func (s *c1FakeSession) WithChatboxOwner(owner any, present func()) {
	if present != nil {
		present()
	}
}
func (s *c1FakeSession) SendInterface(id int) { s.interfaces = append(s.interfaces, id) }
func (s *c1FakeSession) CloseInterface(groupID int) {
	s.closedIfaces = append(s.closedIfaces, groupID)
}
func (s *c1FakeSession) SendSubInterface(targetUID, groupID, typ int) {
	s.subInterfaces = append(s.subInterfaces, c1SubIface{targetUID: targetUID, groupID: groupID, typ: typ})
}
func (s *c1FakeSession) CloseInterruptibleInterfaces()              {}
func (s *c1FakeSession) HasInterruptibleInterface(groupID int) bool { return false }

func (s *c1FakeSession) hasMessage(text string) bool {
	for _, m := range s.messages {
		if m == text {
			return true
		}
	}
	return false
}

// ---- fixtures ----

// c1ItemDefs is the fake item-definition source for C1
// tests (the cooking-test pattern): without definitions
// loaded, containers treat every item as non-stackable, so
// Adds fills one slot per item and Delete removes a whole
// stack. The stackable set covers the ids the C1 tests move
// in partial amounts: coins, platinum tokens, runes, nails.
type c1ItemDefs struct {
	stackable map[int]bool
}

func c1TestItemDefs() c1ItemDefs {
	stackable := map[int]bool{995: true, 13204: true}
	for _, id := range []int{554, 555, 556, 557, 558, 559, 560, 561, 562, 563, 564, 565, 566, 9075, 1539, 4819, 4820, 4821, 4822, 4823, 4824} {
		stackable[id] = true
	}
	return c1ItemDefs{stackable: stackable}
}

func (f c1ItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f c1ItemDefs) IsNoted(id int) bool          { return false }
func (f c1ItemDefs) WeightGrams(id int) int       { return 0 }
func (f c1ItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f c1ItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f c1ItemDefs) Requirements(id int) []int    { return nil }
func (f c1ItemDefs) CombatRequirement(id int) int { return 0 }
func (f c1ItemDefs) IsTradeable(id int) bool      { return false }
func (f c1ItemDefs) IsSellable(id int) bool       { return false }
func (f c1ItemDefs) IsDropable(id int) bool       { return false }
func (f c1ItemDefs) UnNote(id int) int            { return id }
func (f c1ItemDefs) PlaceholderID(id int) int     { return -1 }
func (f c1ItemDefs) ItemName(id int) string       { return "" }
func (f c1ItemDefs) IsMembersItem(id int) bool    { return false }

func c1TestPlayer(name string) (*game.Player, *c1FakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.SetItemDefinitions(c1TestItemDefs())
	sess := &c1FakeSession{}
	p.Session = sess
	return p, sess
}

func c1SetSkill(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

// c1Emits captures emitted custom events by name.
type c1Emits struct {
	names    []string
	payloads []any
}

func (e *c1Emits) emit(name string, payload any) {
	e.names = append(e.names, name)
	e.payloads = append(e.payloads, payload)
}

func (e *c1Emits) saw(name string) bool {
	for _, n := range e.names {
		if n == name {
			return true
		}
	}
	return false
}

func c1TestShared(t *testing.T) (*shared, *c1Emits) {
	t.Helper()
	tables, _ := c1LoadTables(t)
	emits := &c1Emits{}
	s := &shared{
		tables:  tables,
		members: true,
		tasks:   game.NewTaskManager(),
		emit:    emits.emit,
	}
	return s, emits
}

// c1LoadTables loads the tables against the real rev-242
// cache like loadRealTables, but keeps the store open until
// the test ends: the C1 units read enums lazily (trophies,
// bookcase, nexus, lectern), and those reads hit the store
// file after loadRealTables' deferred Close.
func c1LoadTables(t *testing.T) (*Tables, *cache.CacheDefinitions) {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	return tables, defs
}

// c1House builds a house save with one room at ground floor
// (1, 4, 4) holding the given furniture (hotspot ->
// buildable key), owned by owner, and makes it owner's
// active house.
func c1House(t *testing.T, s *shared, owner *game.Player, roomKey string, furniture map[string]string) *House {
	t.Helper()
	save := defaultHouse()
	room := SetRoomAt(save, 1, 4, 4, roomKey, 0)
	if room == nil {
		t.Fatalf("SetRoomAt returned nil")
	}
	for hotspot, key := range furniture {
		room.SetFurniture(hotspot, key)
	}
	house := &House{Save: save, Owner: owner}
	setActiveHouse(owner, house)
	t.Cleanup(func() { setActiveHouse(owner, nil) })
	return house
}

// c1ObjectID returns a buildable's first built loc id.
func c1ObjectID(s *shared, buildableKey string) int {
	b := s.tables.BuildableByKey[buildableKey]
	if b == nil || len(b.ObjectIDs) == 0 {
		return 0
	}
	return b.ObjectIDs[0]
}

func c1ObjEvent(p *game.Player, objectID int, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{Player: p, ObjectID: objectID, Option: option}
}

// c1ItemOnItem builds an item-on-item event for two inventory
// items, resolving their slots.
// c1Give puts an amount of an item into a player's
// inventory. With the test item definitions installed
// (c1TestItemDefs), Adds stacks stackables into one slot,
// so this is just Adds.
func c1Give(p *game.Player, itemID, amount int) {
	p.Inventory().Adds(itemID, amount)
}

func c1ItemOnObject(p *game.Player, itemID, objectID int) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{Player: p, ItemID: itemID, ObjectID: objectID}
}

func c1ItemOnItem(p *game.Player, usedID, withID int) *plugins.PluginItemOnItemEvent {
	slotOf := func(id int) int {
		for slot := 0; slot < p.Inventory().Capacity(); slot++ {
			if p.Inventory().ForSlot(slot).ID() == id {
				return slot
			}
		}
		return -1
	}
	return &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: usedID, UsedItemSlot: slotOf(usedID),
		UsedWithItemID: withID, UsedWithItemSlot: slotOf(withID),
	}
}

// c1InstallTeleport installs a test TaskManager as the
// TeleportTask scheduler (the game teleport_handler_test.go
// precedent) and returns it for ticking.
func c1InstallTeleport(t *testing.T) *game.TaskManager {
	t.Helper()
	tm := game.NewTaskManager()
	game.SetTeleportTaskSubmit(tm.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })
	return tm
}

// c1TickTeleports ticks a teleport TaskManager through the
// normal teleport's cycles.
func c1TickTeleports(tm *game.TaskManager, cycles int) {
	for i := 1; i <= cycles; i++ {
		tm.Process(int64(i))
	}
}

// ---- altars ----

func TestAltarBonus(t *testing.T) {
	cases := map[string]float64{
		"OAK_ALTAR": 1, "TEAK_ALTAR": 1.1, "CLOTH_ALTAR": 1.25,
		"MAHOGANY_ALTAR": 1.5, "LIMESTONE_ALTAR": 1.75,
		"MARBLE_ALTAR": 2, "GILDED_ALTAR": 2.5,
	}
	for key, want := range cases {
		got, ok := AltarBonus(key)
		if !ok || got != want {
			t.Errorf("AltarBonus(%s) = %v, %v; want %v, true", key, got, ok, want)
		}
	}
	if _, ok := AltarBonus("NOT_AN_ALTAR"); ok {
		t.Error("AltarBonus(NOT_AN_ALTAR) should not exist")
	}
}

func TestLightHouseBurner(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("Altar")
	c1SetSkill(p, game.SkillFiremaking, 30)
	house := c1House(t, s, p, "CHAPEL", map[string]string{"burner": "INCENSE_BURNER"})
	burnerID := c1ObjectID(s, "INCENSE_BURNER")
	if burnerID == 0 {
		t.Skip("INCENSE_BURNER has no loc id")
	}
	// No tinderbox / marrentill: refusal.
	if !s.lightHouseBurner(c1ObjEvent(p, burnerID, "Light")) {
		t.Fatal("lightHouseBurner should claim the burner")
	}
	if !sess.hasMessage("You need a tinderbox and a clean marrentill herb.") {
		t.Errorf("messages = %v; want the tinderbox refusal", sess.messages)
	}
	// With the materials: 50 Firemaking XP and the burner lit.
	p.Inventory().Adds(s.objID("tinderbox", "Tinderbox"), 1)
	p.Inventory().Adds(s.objID("marrentill", "Marrentill"), 1)
	before := p.Skills().Experience(game.SkillFiremaking)
	if !s.lightHouseBurner(c1ObjEvent(p, burnerID, "Light")) {
		t.Fatal("lightHouseBurner should claim the burner")
	}
	if got := p.Skills().Experience(game.SkillFiremaking) - before; got != 50 {
		t.Errorf("Firemaking XP gained = %d; want 50", got)
	}
	if got := s.litBurnerCount(house, RoomPosition{Floor: 1, X: 4, Y: 4}); got != 1 {
		t.Errorf("litBurnerCount = %d; want 1", got)
	}
}

func TestLightHouseBurnerLevelGate(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("AltarLow")
	c1SetSkill(p, game.SkillFiremaking, 29)
	c1House(t, s, p, "CHAPEL", map[string]string{"burner": "INCENSE_BURNER"})
	burnerID := c1ObjectID(s, "INCENSE_BURNER")
	if burnerID == 0 {
		t.Skip("INCENSE_BURNER has no loc id")
	}
	s.lightHouseBurner(c1ObjEvent(p, burnerID, "Light"))
	if !sess.hasMessage("You need Firemaking level 30 to light incense.") {
		t.Errorf("messages = %v; want the level refusal", sess.messages)
	}
}

// c1BurnerDefinition is a fake burner definition whose first
// interaction is the raw "Light" text.
type c1BurnerDefinition struct{ id int }

func (d c1BurnerDefinition) ID() int                   { return d.id }
func (d c1BurnerDefinition) Name() string              { return "Incense burner" }
func (d c1BurnerDefinition) SizeX() int                { return 1 }
func (d c1BurnerDefinition) SizeY() int                { return 1 }
func (d c1BurnerDefinition) BlockingMask() int         { return 0 }
func (d c1BurnerDefinition) Interactions() []string    { return []string{"Light", "", "", "", "Remove"} }
func (d c1BurnerDefinition) IsClippedDecoration() bool { return false }

// TestLightBurnerThroughHubEmit is the Phase 64 regression for
// the dead Light option: the emit fill-in lower-cases the
// event option ("light"), and the registered generic handler
// compared against "Light", so burner lighting never fired in
// production (the direct lightHouseBurner tests above bypass
// the option gate). The click must travel the real emit path.
func TestLightBurnerThroughHubEmit(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("AltarEmit")
	c1SetSkill(p, game.SkillFiremaking, 30)
	house := c1House(t, s, p, "CHAPEL", map[string]string{"burner": "INCENSE_BURNER"})
	burnerID := c1ObjectID(s, "INCENSE_BURNER")
	if burnerID == 0 {
		t.Skip("INCENSE_BURNER has no loc id")
	}
	p.Inventory().Adds(s.objID("tinderbox", "Tinderbox"), 1)
	p.Inventory().Adds(s.objID("marrentill", "Marrentill"), 1)
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "ConstructionAltarsTest",
		Register: func(api *plugins.Api) {
			s.registerAltars(api)
		},
	}}, plugins.HubOptions{})
	hub.Load()
	ev := &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     game.NewGameObject(burnerID, game.Location{X: 3200, Y: 3200, Z: 0}, 10, 0, nil),
		ObjectID:   burnerID,
		ClickType:  1,
		Definition: c1BurnerDefinition{id: burnerID},
		// The production listener lower-cases the option and
		// marks it present (objectaction.go), so the emit
		// fill-in never runs: the handler sees "light".
		Option:    "light",
		HasOption: true,
	}
	if !hub.EmitObjectInteraction(ev) {
		t.Fatal("EmitObjectInteraction did not claim the Light click")
	}
	if got := s.litBurnerCount(house, RoomPosition{Floor: 1, X: 4, Y: 4}); got != 1 {
		t.Errorf("litBurnerCount = %d; want 1", got)
	}
}

// TestLightBothChapelBurners is the Phase 64 regression for
// the merged-burner count: the chapel's two burners share
// the LAMP hotspot (two template placements), and the lit
// state was keyed by hotspot alone, so lighting both still
// counted one (TS keys litBurners by the furniture object,
// Altars.Construction.js:28, and counts per-location
// entries, :46-56). Both placements must count.
func TestLightBothChapelBurners(t *testing.T) {
	s, inst := testInstance(t)
	save := defaultHouse()
	room := SetRoomAt(save, 1, 4, 4, "CHAPEL", 0)
	if room == nil {
		t.Fatal("SetRoomAt(CHAPEL) returned nil")
	}
	room.SetFurniture("LAMP", "MARBLE_BURNER")
	house := &House{Save: save}
	inst.house = house
	if s.instances == nil {
		s.instances = map[*House]*PlayerHouseInstance{}
	}
	s.instances[house] = inst
	p, _ := c1TestPlayer("AltarTwoBurners")
	house.Owner = p
	setActiveHouse(p, house)
	t.Cleanup(func() { setActiveHouse(p, nil) })
	c1SetSkill(p, game.SkillFiremaking, 50)
	p.Inventory().Adds(s.objID("tinderbox", "Tinderbox"), 1)
	p.Inventory().Adds(s.objID("marrentill", "Marrentill"), 2)
	placements := inst.hotspotPlacements("CHAPEL", "LAMP")
	if len(placements) != 2 {
		t.Fatalf("LAMP placements = %d; want 2", len(placements))
	}
	pos := RoomPosition{Floor: 1, X: 4, Y: 4}
	for i, placement := range placements {
		rotX, rotY := inst.rotatedFootprint(placement.localX, placement.localY, placement.id, placement.face, 0)
		loc := game.Location{X: (pos.X+houseGridOffset)*8 + rotX, Y: (pos.Y+houseGridOffset)*8 + rotY, Z: 1}
		ev := &plugins.ObjectInteractionEvent{
			Player:   p,
			Object:   game.NewGameObject(13212, loc, 10, 0, nil),
			ObjectID: 13212,
			Location: loc,
			Option:   "light",
		}
		if !s.lightHouseBurner(ev) {
			t.Fatalf("lightHouseBurner(placement %d at %v) did not claim", i, loc)
		}
		if got := s.litBurnerCount(house, pos); got != i+1 {
			t.Errorf("litBurnerCount after %d light(s) = %d; want %d", i+1, got, i+1)
		}
	}
}

// TestOfferHouseBonesTypedRequest: the house altar emits
// the typed "bone-altars:offer" request (Phase 64), whose
// Blessing closure re-queries the house, the altar bonus
// and the lit burners per bone — scale 2.5/3.0/3.5 and the
// matching message at a gilded altar, nil once the player
// leaves the house. With no BoneAltars answerer the use
// falls through unhandled and the bones stay; an answerer
// setting Handled claims it.
func TestOfferHouseBonesTypedRequest(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("AltarBones")
	house := c1House(t, s, p, "CHAPEL", map[string]string{
		"altar": "GILDED_ALTAR", "burner1": "MARBLE_BURNER", "burner2": "MARBLE_BURNER",
	})
	altarID := c1ObjectID(s, "GILDED_ALTAR")
	if altarID == 0 {
		t.Skip("GILDED_ALTAR has no loc id")
	}
	bones := s.objID("bones", "Bones")
	p.Inventory().Adds(bones, 1)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	object := game.NewGameObject(altarID, loc, 10, 0, nil)
	ev := &plugins.ItemOnObjectEvent{Player: p, Object: object, ObjectID: altarID, ItemID: bones, Location: loc}
	if s.offerHouseBones(ev) {
		t.Error("offerHouseBones should not claim the use with no BoneAltars answerer")
	}
	if ev.Handled {
		t.Error("event should stay unhandled with no answerer")
	}
	if !emits.saw(prayer.BoneAltarsOfferEventName) {
		t.Fatal("offerHouseBones should emit bone-altars:offer")
	}
	if !p.Inventory().Contains(bones) {
		t.Error("bones should not be consumed when the offer falls through")
	}
	var request *prayer.BoneAltarsOfferRequest
	for _, payload := range emits.payloads {
		if req, ok := payload.(*prayer.BoneAltarsOfferRequest); ok {
			request = req
		}
	}
	if request == nil {
		t.Fatal("no *prayer.BoneAltarsOfferRequest emitted")
	}
	if request.Player != p || request.Object != object || request.ObjectID != altarID ||
		request.ItemID != bones || !request.Location.Equals(loc) {
		t.Errorf("request = %+v, want the player/object/id/item/location of the use", request)
	}
	if request.Altar == nil || request.Altar.Blessing == nil {
		t.Fatal("request altar/blessing should be set")
	}
	if request.Handled {
		t.Error("request should start unhandled")
	}
	bone := &prayer.BoneRow{Obj: "bones", XPTenths: 45}
	blessing := request.Altar.Blessing(bone)
	if blessing == nil || blessing.Scale != 2.5 || blessing.Message != "The gods accept your offering." {
		t.Errorf("blessing with no burners = %+v, want scale 2.5 + the accept line", blessing)
	}
	// One lit burner: 2.5 + 0.5, the pleased line.
	pos := RoomPosition{Floor: 1, X: 4, Y: 4}
	litBurners[house] = map[string]int64{furnitureKey(pos, "burner1"): 100}
	blessing = request.Altar.Blessing(bone)
	if blessing == nil || blessing.Scale != 3.0 || blessing.Message != "The gods are pleased with your offering." {
		t.Errorf("blessing with one burner = %+v, want scale 3.0 + the pleased line", blessing)
	}
	// Two lit burners: 2.5 + 1.0, the very-pleased line.
	litBurners[house][furnitureKey(pos, "burner2")] = 100
	blessing = request.Altar.Blessing(bone)
	if blessing == nil || blessing.Scale != 3.5 || blessing.Message != "The gods are very pleased with your offering." {
		t.Errorf("blessing with two burners = %+v, want scale 3.5 + the very-pleased line", blessing)
	}
	// Leaving the house ends the blessing.
	setActiveHouse(p, nil)
	if blessing := request.Altar.Blessing(bone); blessing != nil {
		t.Errorf("blessing after leaving = %+v, want nil (altar gone)", blessing)
	}
	setActiveHouse(p, house)
	// Removing the altar furniture ends the blessing too.
	house.RoomAt(1, 4, 4).SetFurniture("altar", "")
	if blessing := request.Altar.Blessing(bone); blessing != nil {
		t.Errorf("blessing after altar removal = %+v, want nil (altar gone)", blessing)
	}
	house.RoomAt(1, 4, 4).SetFurniture("altar", "GILDED_ALTAR")

	// Handled propagation: an answerer setting Handled
	// claims the use.
	s.emit = func(name string, payload any) {
		if req, ok := payload.(*prayer.BoneAltarsOfferRequest); ok {
			req.Handled = true
		}
	}
	ev2 := &plugins.ItemOnObjectEvent{Player: p, Object: object, ObjectID: altarID, ItemID: bones, Location: loc}
	if !s.offerHouseBones(ev2) || !ev2.Handled {
		t.Error("offerHouseBones should claim the use when BoneAltars handles it")
	}
	// Non-altar furniture never emits.
	emits.names = nil
	s.emit = emits.emit
	burnerID := c1ObjectID(s, "MARBLE_BURNER")
	ev3 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: burnerID, ItemID: bones, Location: loc}
	if s.offerHouseBones(ev3) {
		t.Error("offerHouseBones should not claim a burner use")
	}
	if emits.saw(prayer.BoneAltarsOfferEventName) {
		t.Error("a burner use should not emit bone-altars:offer")
	}
	// A player outside a house never emits.
	setActiveHouse(p, nil)
	ev4 := &plugins.ItemOnObjectEvent{Player: p, Object: object, ObjectID: altarID, ItemID: bones, Location: loc}
	if s.offerHouseBones(ev4) {
		t.Error("offerHouseBones should not claim a use outside a house")
	}
	if emits.saw(prayer.BoneAltarsOfferEventName) {
		t.Error("an outside-house use should not emit bone-altars:offer")
	}
}

func TestExpireHouseBurners(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("AltarExpire")
	house := c1House(t, s, p, "CHAPEL", map[string]string{"burner": "INCENSE_BURNER"})
	litBurners[house] = map[string]int64{"1,4,4:burner": 100}
	expireHouseBurners(house, 101)
	if _, ok := litBurners[house]; ok {
		t.Error("expired burners should be dropped")
	}
}
