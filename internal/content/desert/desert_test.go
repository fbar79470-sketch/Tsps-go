package desert

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	typed    []string
	sounds   []int
	varbits  [][2]int
}

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendVarbit(id, v int)              { f.varbits = append(f.varbits, [2]int{id, v}) }
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.typed = append(f.typed, m)
}
func (f *fakeSession) SendSoundEffect(id, _, _, _ int) { f.sounds = append(f.sounds, id) }

type fakeDef struct {
	id   int
	name string
}

func (d fakeDef) ID() int                   { return d.id }
func (d fakeDef) Name() string              { return d.name }
func (d fakeDef) SizeX() int                { return 1 }
func (d fakeDef) SizeY() int                { return 1 }
func (d fakeDef) BlockingMask() int         { return 0 }
func (d fakeDef) Interactions() []string    { return []string{"Cut"} }
func (d fakeDef) IsClippedDecoration() bool { return false }

type fakeObjects struct {
	at map[game.Location]plugins.GameObject
}

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) { f.at[obj.Location()] = obj }
func (f *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	if f.at[obj.Location()] == obj {
		delete(f.at, obj.Location())
	}
}
func (f *fakeObjects) ReplaceInPlace(out, in plugins.GameObject) {
	f.Deregister(out, true)
	f.Register(in, true)
}
func (f *fakeObjects) ObjectsAt(loc game.Location) []plugins.GameObject {
	if o := f.at[loc]; o != nil {
		return []plugins.GameObject{o}
	}
	return nil
}
func (f *fakeObjects) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return f.ObjectsAt(loc)
}
func (f *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject { return nil }
func (f *fakeObjects) Exists(_ int, loc game.Location) bool          { return f.at[loc] != nil }
func (f *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	if o := f.at[loc]; o != nil && o.ID() == id {
		return o
	}
	return nil
}
func (f *fakeObjects) Find(_ *game.Player, id int, loc game.Location) plugins.GameObject {
	return f.Get(id, loc)
}
func (f *fakeObjects) StillStands(_ *game.Player, id int, loc game.Location, _ plugins.GameObject) bool {
	return f.Get(id, loc) != nil
}
func (f *fakeObjects) ExistsObject(obj plugins.GameObject) bool {
	return obj != nil && f.at[obj.Location()] == obj
}
func (f *fakeObjects) Definition(id int, _ *game.Player) plugins.ObjectDefinition {
	return fakeDef{id: id, name: "Fountain"}
}
func (f *fakeObjects) RemovePluginObjects() int             { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject { return nil }

type fakeItemDefs struct {
	names      map[int]string
	bonuses    map[int][]float64
	categories map[int]int
}

func (f fakeItemDefs) IsStackable(int) bool      { return false }
func (f fakeItemDefs) IsNoted(int) bool          { return false }
func (f fakeItemDefs) WeightGrams(int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (f fakeItemDefs) Requirements(int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(int) int { return 0 }
func (f fakeItemDefs) IsTradeable(int) bool      { return false }
func (f fakeItemDefs) IsSellable(int) bool       { return false }
func (f fakeItemDefs) IsDropable(int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int         { return id }
func (f fakeItemDefs) PlaceholderID(int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string    { return f.names[id] }
func (f fakeItemDefs) IsMembersItem(int) bool    { return false }
func (f fakeItemDefs) ItemBonuses(id int) []float64 {
	return f.bonuses[id]
}
func (f fakeItemDefs) ItemCategory(id int) int {
	if c, ok := f.categories[id]; ok {
		return c
	}
	return -1
}

type harness struct {
	hub     *plugins.Hub
	tm      *game.TaskManager
	objects *fakeObjects
	cycle   int64
	emits   []string
	diary   []DiaryTaskEvent
	filled  []WaterFilledEvent
}

func setup(t *testing.T, randVal float64) *harness {
	t.Helper()
	h := &harness{tm: game.NewTaskManager(), objects: &fakeObjects{at: map[game.Location]plugins.GameObject{}}}
	h.hub = plugins.NewHub([]plugins.Plugin{WaterskinsPlugin, DesertHeatPlugin, WaterSourcesPlugin},
		plugins.HubOptions{MembersWorld: true})
	h.hub.SetTaskManager(h.tm)
	h.hub.Load()
	if len(h.hub.Loaded()) != 3 {
		t.Fatalf("loaded = %v", h.hub.Loaded())
	}
	origRand, origObjects, origEmit := instance.rand, instance.objects, instance.emit
	origTasks := instance.tasks
	instance.rand = func() float64 { return randVal }
	instance.objects = h.objects
	instance.tasks = h.tm
	instance.nearHeat = map[*game.Player]bool{}
	instance.timers = map[*game.Player]int{}
	instance.sentInterval = map[*game.Player]int{}
	instance.taskStarted = false
	instance.emit = func(name string, payload any) {
		h.emits = append(h.emits, name)
		switch p := payload.(type) {
		case DiaryTaskEvent:
			h.diary = append(h.diary, p)
		case WaterFilledEvent:
			h.filled = append(h.filled, p)
		}
		if origEmit != nil {
			origEmit(name, payload)
		}
	}
	t.Cleanup(func() {
		instance.rand, instance.objects, instance.emit = origRand, origObjects, origEmit
		instance.tasks = origTasks
		instance.nearHeat = map[*game.Player]bool{}
		instance.timers = map[*game.Player]int{}
		instance.sentInterval = map[*game.Player]int{}
		instance.taskStarted = false
	})
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tm.Process(h.cycle)
	}
}

func playerAt(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc)
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{
		names: map[int]string{
			4587: "Dragon scimitar", 2001: "Desert top", 2002: "Rune platebody",
			2003: "Circlet of water",
		},
		bonuses:    map[int][]float64{4587: {8, 67, -2, 0, 0}},
		categories: map[int]int{2002: 7},
	})
	s := &fakeSession{}
	p.Session = s
	return p, s
}

func give(p *game.Player, ids ...int) {
	for _, id := range ids {
		p.Inventory().Adds(id, 1)
	}
}

func TestCutCactusSuccess(t *testing.T) {
	h := setup(t, 0) // roll always succeeds
	p, s := playerAt(game.Location{X: 3200, Y: 3000})
	give(p, knifeID, waterskins[2], waterskins[0])
	at := game.Location{X: 3201, Y: 3000}
	obj := game.NewGameObject(2670, at, 10, 0, nil)
	h.objects.at[at] = obj
	if !h.hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeDef{id: 2670, name: "Kharidian cactus (Healthy)"},
		ObjectID: 2670, ClickType: 1, Option: "Cut", HasOption: true, Location: at,
	}) {
		t.Fatal("cut not handled")
	}
	h.tick(1)
	// Emptiest skin (0) topped to 1; the (2) untouched.
	if got := p.Inventory().GetAmount(waterskins[1]); got != 1 {
		t.Errorf("waterskin(1) count = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(waterskins[0]); got != 0 {
		t.Errorf("waterskin(0) count = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(waterskins[2]); got != 1 {
		t.Errorf("waterskin(2) count = %d, want 1", got)
	}
	if dry := h.objects.at[at]; dry == nil || dry.ID() != 2671 {
		t.Errorf("cactus after cut = %v, want dry 2671", dry)
	}
	if len(h.diary) != 1 || h.diary[0].Diary != "desert" {
		t.Errorf("diary emits = %v", h.diary)
	}
	joined := strings.Join(s.typed, "|")
	if !strings.Contains(joined, "You top up your skin with water from the cactus.") {
		t.Errorf("typed = %v", s.typed)
	}
	// Regrow after 100 ticks.
	h.tick(100)
	if back := h.objects.at[at]; back == nil || back.ID() != 2670 {
		t.Errorf("cactus after regrow = %v, want 2670", back)
	}
}

func TestCutCactusRefusalAndFail(t *testing.T) {
	h := setup(t, 0.999) // roll always fails
	p, s := playerAt(game.Location{X: 3200, Y: 3000})
	give(p, waterskins[0])
	at := game.Location{X: 3201, Y: 3000}
	obj := game.NewGameObject(44029, at, 10, 0, nil)
	h.objects.at[at] = obj
	click := func() bool {
		return h.hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, Object: obj, Definition: fakeDef{id: 44029, name: "Kharidian cactus (Healthy)"},
			ObjectID: 44029, ClickType: 1, Option: "Cut", HasOption: true, Location: at,
		})
	}
	if !click() {
		t.Fatal("refusal click not handled")
	}
	if len(s.messages) != 1 || !strings.Contains(s.messages[0], "knife or other slashing weapon") {
		t.Fatalf("messages = %v", s.messages)
	}
	// Wielded slashing weapon passes the gate; the roll fails.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(4587, 1))
	if !click() {
		t.Fatal("weapon click not handled")
	}
	h.tick(1)
	if dry := h.objects.at[at]; dry == nil || dry.ID() != 44030 {
		t.Errorf("cactus after failed cut = %v, want dry 44030", dry)
	}
	if got := p.Inventory().GetAmount(waterskins[0]); got != 1 {
		t.Errorf("skin filled on fail: waterskin(0) = %d", got)
	}
	if !strings.Contains(strings.Join(s.typed, "|"), "You fail to cut the cactus correctly") {
		t.Errorf("typed = %v", s.typed)
	}
}

func TestPourIntoSkin(t *testing.T) {
	h := setup(t, 0)
	p, s := playerAt(game.Location{X: 3200, Y: 3000})
	give(p, 1929, waterskins[1]) // bucket of water, waterskin(1)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 1929, UsedItemSlot: 0,
		UsedWithItemID: waterskins[1], UsedWithItemSlot: 1,
	}
	h.hub.EmitItemOnItem(ev)
	if !ev.Handled {
		t.Fatal("pour not handled")
	}
	if got := p.Inventory().ItemAt(1).ID(); got != waterskins[4] {
		t.Errorf("skin = %d, want waterskin(4) %d (1+4 capped)", got, waterskins[4])
	}
	if got := p.Inventory().ItemAt(0).ID(); got != 1925 {
		t.Errorf("container = %d, want empty bucket 1925", got)
	}
	if len(s.messages) != 1 || s.messages[0] != "You fill the waterskin." {
		t.Errorf("messages = %v", s.messages)
	}
	// Full skin falls through unhandled.
	give(p, 227)
	ev2 := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: waterskins[4], UsedItemSlot: 1,
		UsedWithItemID: 227, UsedWithItemSlot: 2,
	}
	h.hub.EmitItemOnItem(ev2)
	if ev2.Handled {
		t.Error("pour into full skin handled, want fallthrough")
	}
}

func TestWaterSourceFill(t *testing.T) {
	h := setup(t, 0)
	h.hub.SetObjectDefinitionResolver(func(id int, _ *game.Player) plugins.ObjectDefinition {
		return fakeDef{id: id, name: "Fountain"}
	})
	p, s := playerAt(game.Location{X: 3200, Y: 3200})
	give(p, 1935, 1935, waterskins[2])
	at := game.Location{X: 3201, Y: 3200}
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: game.NewGameObject(153, at, 10, 0, nil), ObjectID: 153, ItemID: 1935, ItemSlot: 0, Location: at,
	}
	if !h.hub.EmitItemOnObject(ev) || !ev.Handled {
		t.Fatal("fountain fill not handled")
	}
	if got := p.Inventory().GetAmount(1937); got != 1 {
		t.Fatalf("jugs of water after first tick = %d, want 1", got)
	}
	h.tick(1)
	if got := p.Inventory().GetAmount(1937); got != 2 {
		t.Errorf("jugs of water after second tick = %d, want 2", got)
	}
	if !strings.Contains(strings.Join(s.typed, "|"), "You fill the jug from the fountain.") {
		t.Errorf("typed = %v", s.typed)
	}
	if len(h.filled) != 1 || h.filled[0].Name != "fountain" || h.filled[0].FilledID != 1937 {
		t.Errorf("filled emits = %+v", h.filled)
	}
	// Waterskin refills straight to 4.
	ev2 := &plugins.ItemOnObjectEvent{
		Player: p, Object: game.NewGameObject(153, at, 10, 0, nil), ObjectID: 153, ItemID: waterskins[2], ItemSlot: 2, Location: at,
	}
	h.hub.EmitItemOnObject(ev2)
	if got := p.Inventory().GetAmount(waterskins[4]); got != 1 {
		t.Errorf("waterskin(4) = %d, want 1", got)
	}
}

func TestWaterSourcePumpAndNonSource(t *testing.T) {
	h := setup(t, 0)
	name := "Waterpump"
	h.hub.SetObjectDefinitionResolver(func(id int, _ *game.Player) plugins.ObjectDefinition {
		return fakeDef{id: id, name: name}
	})
	p, s := playerAt(game.Location{X: 3200, Y: 3200})
	give(p, 1925)
	ev := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(954, game.Location{X: 3201, Y: 3200}, 10, 0, nil), ObjectID: 954, ItemID: 1925, Location: game.Location{X: 3201, Y: 3200}}
	h.hub.EmitItemOnObject(ev)
	if !strings.Contains(strings.Join(s.typed, "|"), "You fill the bucket.") {
		t.Errorf("typed = %v, want bare pump message", s.typed)
	}
	name = "Anvil"
	give(p, 1925)
	ev2 := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(2097, game.Location{X: 3201, Y: 3200}, 10, 0, nil), ObjectID: 2097, ItemID: 1925, Location: game.Location{X: 3201, Y: 3200}}
	h.hub.EmitItemOnObject(ev2)
	if ev2.Handled {
		t.Error("anvil handled as water source")
	}
}

func TestInHeat(t *testing.T) {
	cases := []struct {
		loc  game.Location
		want bool
	}{
		{game.Location{X: 3200, Y: 3000}, true},        // open desert
		{game.Location{X: 3400, Y: 2900}, false},       // Nardah
		{game.Location{X: 3350, Y: 2980}, false},       // Pollnivneach
		{game.Location{X: 3300, Y: 3116}, false},       // north strip gap
		{game.Location{X: 3400, Y: 3116}, true},        // north strip east
		{game.Location{X: 3200, Y: 3120}, true},        // north strip west
		{game.Location{X: 3360, Y: 2840, Z: 1}, true},  // upper box
		{game.Location{X: 3360, Y: 2840}, true},        // also in main box
		{game.Location{X: 3044, Y: 4696, Z: 2}, true},  // deep box
		{game.Location{X: 3044, Y: 4696}, false},       // deep box plane 0
		{game.Location{X: 3400, Y: 2900, Z: 1}, false}, // town plane 1, no heat box
		{game.Location{X: 3222, Y: 3218}, false},       // Lumbridge
	}
	for _, c := range cases {
		if got := inHeat(c.loc); got != c.want {
			t.Errorf("inHeat(%v) = %v, want %v", c.loc, got, c.want)
		}
	}
}

func TestHeatInterval(t *testing.T) {
	setup(t, 0)
	p, _ := playerAt(game.Location{X: 3200, Y: 3000})
	if got := heatInterval(p); got != 150 {
		t.Errorf("naked interval = %d, want 150", got)
	}
	p.Equipment().Set(game.BodySlot, game.NewItem(2002, 1)) // category 7 torso
	if got := heatInterval(p); got != 110 {
		t.Errorf("armour interval = %d, want 110", got)
	}
	p.Equipment().Set(game.BodySlot, game.NewItem(2001, 1)) // Desert top +20
	if got := heatInterval(p); got != 170 {
		t.Errorf("resistant interval = %d, want 170", got)
	}
}

func TestHeatStrikeDrink(t *testing.T) {
	h := setup(t, 0)
	p, s := playerAt(game.Location{X: 3200, Y: 3000})
	give(p, waterskins[3], waterskins[1])
	instance.followHeat(p)
	instance.heatTick() // starts timer
	if len(s.varbits) != 1 || s.varbits[0] != [2]int{13137, 150} {
		t.Fatalf("varbits = %v, want [[13137 150]]", s.varbits)
	}
	instance.timers[p] = 1
	instance.heatTick() // strikes
	// Emptiest with water (1) drunk to (0); (3) untouched.
	if got := p.Inventory().GetAmount(waterskins[0]); got != 1 {
		t.Errorf("waterskin(0) = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(waterskins[3]); got != 1 {
		t.Errorf("waterskin(3) = %d, want 1", got)
	}
	if !strings.Contains(strings.Join(s.typed, "|"), "You take a drink of water.") {
		t.Errorf("typed = %v", s.typed)
	}
	if instance.timers[p] != 150 {
		t.Errorf("timer after strike = %d, want restarted 150", instance.timers[p])
	}
	if len(s.varbits) != 1 {
		t.Errorf("varbit resent unchanged: %v", s.varbits)
	}
	_ = h
}

func TestHeatStrikeThirstAmuletChocIceBusy(t *testing.T) {
	setup(t, 0.5)
	// Thirst: nothing carried.
	p, s := playerAt(game.Location{X: 3200, Y: 3000})
	instance.followHeat(p)
	instance.timers[p] = 1
	instance.heatTick()
	if !strings.Contains(strings.Join(s.messages, "|"), "You should get a waterskin") {
		t.Errorf("messages = %v", s.messages)
	}
	if !strings.Contains(strings.Join(s.typed, "|"), "dying of thirst") {
		t.Errorf("typed = %v", s.typed)
	}
	// Desert amulet 4 shrugs it off.
	p2, s2 := playerAt(game.Location{X: 3200, Y: 3000})
	p2.Equipment().Set(game.AmuletSlot, game.NewItem(desertAmulet4ID, 1))
	instance.followHeat(p2)
	instance.timers[p2] = 1
	instance.heatTick()
	if len(s2.messages) != 0 || len(s2.typed) != 0 {
		t.Errorf("amulet strike messages = %v typed = %v", s2.messages, s2.typed)
	}
	// Choc-ice eaten, healing 7.
	p3, s3 := playerAt(game.Location{X: 3200, Y: 3000})
	give(p3, chocIceID)
	p3.Skills().SetCurrentLevel(game.SkillHitpoints, 5, true)
	instance.followHeat(p3)
	instance.timers[p3] = 1
	instance.heatTick()
	if got := p3.Inventory().GetAmount(chocIceID); got != 0 {
		t.Errorf("choc-ice left = %d, want eaten", got)
	}
	if hp := p3.Skills().CurrentLevel(game.SkillHitpoints); hp != 10 {
		t.Errorf("hp = %d, want 10 (5+7 capped at max)", hp)
	}
	if !strings.Contains(strings.Join(s3.typed, "|"), "You eat a choc ice.") {
		t.Errorf("typed = %v", s3.typed)
	}
	// Busy holds the strike.
	p4, s4 := playerAt(game.Location{X: 3200, Y: 3000})
	p4.SetStatus(game.PlayerStatusBanking)
	instance.followHeat(p4)
	instance.timers[p4] = 1
	instance.heatTick()
	if instance.timers[p4] != 0 {
		t.Errorf("busy timer = %d, want held at 0", instance.timers[p4])
	}
	if len(s4.messages) != 0 {
		t.Errorf("busy strike messages = %v", s4.messages)
	}
	p4.SetStatus(game.PlayerStatusNone)
	instance.heatTick()
	if len(s4.messages) == 0 {
		t.Error("strike did not land after busy cleared")
	}
}

func TestAdvanceTime(t *testing.T) {
	setup(t, 0)
	p, _ := playerAt(game.Location{X: 3200, Y: 3000})
	instance.followHeat(p)
	instance.timers[p] = 100
	req := &struct {
		Player    *game.Player
		Ms        int64
		HandledBy []string
	}{Player: p, Ms: 60000}
	instance.advanceTime(req)
	if instance.timers[p] != 1 {
		t.Errorf("timer = %d, want 1 (100 - 100 ticks, floored)", instance.timers[p])
	}
	if len(req.HandledBy) != 1 || req.HandledBy[0] != "DesertHeat" {
		t.Errorf("handledBy = %v", req.HandledBy)
	}
}

func TestCutChance(t *testing.T) {
	if got := cutChance(1); got != 0.12 {
		t.Errorf("cutChance(1) = %v, want 0.12", got)
	}
	if got := cutChance(99); got < 0.989 || got > 0.991 {
		t.Errorf("cutChance(99) = %v, want ~0.99", got)
	}
	if got := cutChance(200); got != cutChance(99) {
		t.Errorf("cutChance(200) = %v, want clamped to cutChance(99)", got)
	}
}
