package pickable

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	typed    []string
	sounds   []int
	varbits  [][2]int
	packets  int
}

func (f *fakeSession) SendPacket([]byte)                                    { f.packets++ }
func (f *fakeSession) SendVarbit(id, v int)                                 { f.varbits = append(f.varbits, [2]int{id, v}) }
func (f *fakeSession) SendRunEnergy(int, bool, int, int)                    {}
func (f *fakeSession) SendDestination(int, int)                             {}
func (f *fakeSession) SendVarp(int, int)                                    {}
func (f *fakeSession) FlushTick(int64) error                                { return nil }
func (f *fakeSession) Close(int, string)                                    {}
func (f *fakeSession) IsOpen() bool                                         { return true }
func (f *fakeSession) SendGameMessage(m string)                             { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string)              { f.typed = append(f.typed, m) }
func (f *fakeSession) SendSoundEffect(id, _, _, _ int)                      { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {}

type fakeDef struct {
	id   int
	name string
	acts []string
}

func (d fakeDef) ID() int           { return d.id }
func (d fakeDef) Name() string      { return d.name }
func (d fakeDef) SizeX() int        { return 1 }
func (d fakeDef) SizeY() int        { return 1 }
func (d fakeDef) BlockingMask() int { return 0 }
func (d fakeDef) Interactions() []string {
	if d.acts != nil {
		return d.acts
	}
	return []string{"Pick"}
}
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
func (f *fakeObjects) MapObjectsAt(loc game.Location) []plugins.GameObject { return f.ObjectsAt(loc) }
func (f *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject       { return nil }
func (f *fakeObjects) Exists(_ int, loc game.Location) bool                { return f.at[loc] != nil }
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
	return fakeDef{id: id, name: "Hopper"}
}
func (f *fakeObjects) RemovePluginObjects() int             { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject { return nil }

type fakeItemDefs struct{ names map[int]string }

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

type harness struct {
	hub     *plugins.Hub
	tm      *game.TaskManager
	objects *fakeObjects
	cycle   int64
	events  []map[string]any
}

func setup(t *testing.T, randVal float64) *harness {
	t.Helper()
	h := &harness{tm: game.NewTaskManager(), objects: &fakeObjects{at: map[game.Location]plugins.GameObject{}}}
	h.hub = plugins.NewHub([]plugins.Plugin{Plugin, WindmillPlugin}, plugins.HubOptions{MembersWorld: true})
	h.hub.SetTaskManager(h.tm)
	h.hub.Load()
	if len(h.hub.Loaded()) != 2 {
		t.Fatalf("loaded = %v", h.hub.Loaded())
	}
	origRand, origObjects, origEmit := instance.rand, instance.objects, instance.emit
	instance.rand = func() float64 { return randVal }
	instance.objects = h.objects
	instance.picked = map[string]bool{}
	instance.emit = func(name string, payload any) {
		if name == "world:picked" {
			if m, ok := payload.(map[string]any); ok {
				h.events = append(h.events, m)
			}
		}
		if origEmit != nil {
			origEmit(name, payload)
		}
	}
	t.Cleanup(func() {
		instance.rand, instance.objects, instance.emit = origRand, origObjects, origEmit
		instance.picked = map[string]bool{}
	})
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tm.Process(h.cycle)
	}
}

func player() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3140, Y: 3290})
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{names: map[int]string{
		1059: "Leather gloves", 1061: "Leather vambraces", 11140: "Regen bracelet",
		10075: "Beekeeper's gloves", 11137: "Combat bracelet", 7462: "Barrows gloves (t)",
	}})
	s := &fakeSession{}
	p.Session = s
	return p, s
}

func (h *harness) click(p *game.Player, id int, name string, at game.Location) bool {
	obj := game.NewGameObject(id, at, 10, 0, nil)
	if h.objects.at[at] == nil {
		h.objects.at[at] = obj
	} else {
		obj = h.objects.at[at].(*game.GameObject)
	}
	return h.hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeDef{id: id, name: name},
		ObjectID: id, ClickType: 1, Option: "pick", HasOption: true, Location: at,
	})
}

func TestPickFlaxDepletesAndRespawns(t *testing.T) {
	h := setup(t, 0) // rand 0 < 3/16: depletes
	p, s := player()
	at := game.Location{X: 2742, Y: 3443}
	if !h.click(p, 2646, "Flax", at) {
		t.Fatal("flax pick not claimed")
	}
	// Second click same tick: tile claimed, no double pick.
	if !h.click(p, 2646, "Flax", at) {
		t.Fatal("second click not claimed")
	}
	h.tick(1)
	if p.Inventory().GetAmount(1779) != 1 {
		t.Fatalf("flax = %d, want 1", p.Inventory().GetAmount(1779))
	}
	if len(s.typed) != 1 || s.typed[0] != "You pick some flax." {
		t.Fatalf("typed = %v", s.typed)
	}
	if len(h.events) != 1 || h.events[0]["itemId"] != 1779 || h.events[0]["plant"] != "Flax" {
		t.Fatalf("events = %v", h.events)
	}
	if h.objects.at[at] != nil {
		t.Fatal("flax not depleted")
	}
	h.tick(8) // respawn 10 from pick start: removal at +1, back at +10
	if h.objects.at[at] != nil {
		t.Fatal("flax respawned early")
	}
	h.tick(1)
	if h.objects.at[at] == nil || h.objects.at[at].ID() != 2646 {
		t.Fatal("flax did not respawn")
	}
}

func TestPickFlaxNoDeplete(t *testing.T) {
	h := setup(t, 0.99)
	p, _ := player()
	at := game.Location{X: 2742, Y: 3443}
	h.click(p, 2646, "Flax", at)
	h.tick(1)
	if p.Inventory().GetAmount(1779) != 1 || h.objects.at[at] == nil {
		t.Fatal("flax should remain standing")
	}
	// Tile freed: can pick again immediately.
	h.click(p, 2646, "Flax", at)
	h.tick(1)
	if p.Inventory().GetAmount(1779) != 2 {
		t.Fatalf("flax = %d, want 2", p.Inventory().GetAmount(1779))
	}
}

func TestPickAllRows(t *testing.T) {
	cases := []struct {
		name string
		id   int
		item int
	}{
		{"Wheat", 15506, 1947}, {"Potato", 312, 1942}, {"Onion", 3366, 1957},
		{"Cabbage", 1161, 1965}, {"Sweetcorn", 51829, 5986}, {"Flax", 2646, 1779},
	}
	for _, c := range cases {
		h := setup(t, 0)
		p, _ := player()
		at := game.Location{X: 3000, Y: 3000}
		if !h.click(p, c.id, c.name, at) {
			t.Fatalf("%s not claimed", c.name)
		}
		h.tick(1)
		if p.Inventory().GetAmount(c.item) != 1 {
			t.Fatalf("%s item %d = %d", c.name, c.item, p.Inventory().GetAmount(c.item))
		}
		if c.name == "Sweetcorn" {
			if h.objects.at[at] == nil || h.objects.at[at].ID() != 51831 {
				t.Fatalf("sweetcorn empty swap = %v", h.objects.at[at])
			}
			h.tick(19)
			if h.objects.at[at] == nil || h.objects.at[at].ID() != 51829 {
				t.Fatal("sweetcorn did not respawn")
			}
		} else if h.objects.at[at] != nil {
			t.Fatalf("%s not depleted", c.name)
		}
	}
}

func TestPickFullInventory(t *testing.T) {
	h := setup(t, 0)
	p, s := player()
	for i := 0; i < 28; i++ {
		p.Inventory().Adds(1942, 1)
	}
	at := game.Location{X: 3143, Y: 3290}
	if !h.click(p, 312, "Potato", at) {
		t.Fatal("not claimed")
	}
	if len(s.messages) != 1 || s.messages[0] != fullMessage {
		t.Fatalf("messages = %v", s.messages)
	}
	h.tick(2)
	if h.objects.at[at] == nil {
		t.Fatal("potato depleted despite full inventory")
	}
}

func TestNettlesStingAndGloves(t *testing.T) {
	h := setup(t, 0)
	p, s := player()
	at := game.Location{X: 3090, Y: 3420}
	h.click(p, 15507, "Nettles", at)
	h.tick(1)
	if len(s.messages) != 0 {
		t.Fatalf("sting before second tick: %v", s.messages)
	}
	h.tick(1)
	if p.Inventory().GetAmount(4241) != 0 {
		t.Fatal("nettles given without gloves")
	}
	if len(s.messages) != 1 || s.messages[0] != stungMessage {
		t.Fatalf("messages = %v", s.messages)
	}
	// With gloves: picked after two ticks (spam line, pick
	// sound at the start too), depletes, back 15 ticks after
	// the pick started.
	p.Equipment().Set(game.HandsSlot, game.NewItem(1059, 1))
	h.click(p, 15507, "Nettles", at)
	if len(s.sounds) == 0 || s.sounds[len(s.sounds)-1] != pickSound {
		t.Fatalf("start sound = %v", s.sounds)
	}
	h.tick(2)
	if p.Inventory().GetAmount(4241) != 1 {
		t.Fatal("nettles not given with gloves")
	}
	if len(s.typed) != 1 || s.typed[0] != "You pick a handful of nettles." {
		t.Fatalf("typed = %v", s.typed)
	}
	if h.objects.at[at] != nil {
		t.Fatal("nettles not depleted")
	}
	h.tick(12)
	if h.objects.at[at] != nil {
		t.Fatal("nettles respawned early")
	}
	h.tick(1)
	if h.objects.at[at] == nil {
		t.Fatal("nettles did not respawn")
	}
}

func TestWearsGlovesRule(t *testing.T) {
	rule := byName["Nettles"].needsGloves
	cases := []struct {
		id   int
		want bool
	}{
		{1059, true}, {1061, true}, {11140, true}, {7462, true},
		{10075, false}, {11137, false}, {-1, false},
	}
	for _, c := range cases {
		p, _ := player()
		if c.id > 0 {
			p.Equipment().Set(game.HandsSlot, game.NewItem(c.id, 1))
		}
		if got := wearsGloves(p, rule); got != c.want {
			t.Fatalf("hands %d wearsGloves = %v, want %v", c.id, got, c.want)
		}
	}
}

func TestRespawnTicksRange(t *testing.T) {
	s := &shared{rand: func() float64 { return 0 }}
	if got := s.respawnTicks(byName["Cabbage"]); got != 40 {
		t.Fatalf("cabbage min = %d", got)
	}
	s.rand = func() float64 { return 0.999 }
	if got := s.respawnTicks(byName["Cabbage"]); got != 80 {
		t.Fatalf("cabbage max = %d", got)
	}
	if got := s.respawnTicks(byName["Wheat"]); got != 20 {
		t.Fatalf("wheat = %d", got)
	}
}
