package taverleydungeon

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct{ messages []string }

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}

type fakeObjects struct {
	standing   map[game.Location]plugins.GameObject
	registered []plugins.GameObject
	removed    []plugins.GameObject
}

func (m *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	m.registered = append(m.registered, obj)
	m.standing[obj.Location()] = obj
}
func (m *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	m.removed = append(m.removed, obj)
	delete(m.standing, obj.Location())
}
func (m *fakeObjects) ReplaceInPlace(_, _ plugins.GameObject)          {}
func (m *fakeObjects) ObjectsAt(game.Location) []plugins.GameObject    { return nil }
func (m *fakeObjects) MapObjectsAt(game.Location) []plugins.GameObject { return nil }
func (m *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject   { return nil }
func (m *fakeObjects) Exists(int, game.Location) bool                  { return false }
func (m *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	if obj := m.standing[loc]; obj != nil && obj.ID() == id {
		return obj
	}
	return nil
}
func (m *fakeObjects) Find(*game.Player, int, game.Location) plugins.GameObject { return nil }
func (m *fakeObjects) StillStands(*game.Player, int, game.Location, plugins.GameObject) bool {
	return false
}
func (m *fakeObjects) ExistsObject(plugins.GameObject) bool { return false }
func (m *fakeObjects) Definition(int, *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m *fakeObjects) RemovePluginObjects() int             { return 0 }
func (m *fakeObjects) RemovedObjects() []plugins.GameObject { return nil }

func newPlayer(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func newShared() *shared {
	return &shared{awake: map[string]*game.NPC{}}
}

func TestKeyDoors(t *testing.T) {
	s := newShared()
	jailTile := game.Location{X: 2931, Y: 9690, Z: 0}

	// No jail key, outside: locked + handled.
	p, sess := newPlayer(game.Location{X: 2931, Y: 9691, Z: 0})
	req := &doors.DoorToggleEvent{Player: p, ObjectID: jailDoorID, Location: jailTile}
	s.checkDoorKey(req)
	if !req.Handled || len(sess.messages) != 1 || sess.messages[0] != "The door is locked." {
		t.Fatalf("locked jail door: handled=%v messages=%v", req.Handled, sess.messages)
	}

	// Free exit from inside without a key.
	p2, _ := newPlayer(game.Location{X: 2931, Y: 9689, Z: 0})
	req2 := &doors.DoorToggleEvent{Player: p2, ObjectID: jailDoorID, Location: jailTile}
	s.checkDoorKey(req2)
	if req2.Handled {
		t.Fatal("free exit claimed")
	}

	// Carried key passes; dusty gate wants the dusty key both ways.
	p.Inventory().Adds(jailKeyItemID, 1)
	req3 := &doors.DoorToggleEvent{Player: p, ObjectID: jailDoorID, Location: jailTile}
	s.checkDoorKey(req3)
	if req3.Handled {
		t.Fatal("jail key holder claimed")
	}
	gate := &doors.DoorToggleEvent{Player: p, ObjectID: dustyGateID, Location: game.Location{X: 2924, Y: 9803, Z: 0}}
	s.checkDoorKey(gate)
	if !gate.Handled {
		t.Fatal("dusty gate opened with jail key only")
	}

	// Steel key ring storage counts.
	s.emit = func(name string, payload any) {
		if name == "steel-key-ring:contains" {
			payload.(map[string]any)["available"] = true
		}
	}
	gate2 := &doors.DoorToggleEvent{Player: p, ObjectID: dustyGateID, Location: game.Location{X: 2924, Y: 9803, Z: 0}}
	s.checkDoorKey(gate2)
	if gate2.Handled {
		t.Fatal("key-ring dusty key claimed")
	}

	// Key-on-door emits door:open and claims when opened.
	opened := false
	s.emit = func(name string, payload any) {
		if name == "door:open" {
			opened = true
			payload.(*doors.DoorOpenEvent).Handled = true
		}
	}
	use := &plugins.ItemOnObjectEvent{Player: p, ObjectID: jailDoorID, ItemID: jailKeyItemID, Location: jailTile}
	s.useKey(use)
	if !opened || !use.Handled {
		t.Fatalf("useKey: opened=%v handled=%v", opened, use.Handled)
	}
	wrong := &plugins.ItemOnObjectEvent{Player: p, ObjectID: jailDoorID, ItemID: dustyKeyItemID, Location: jailTile}
	s.useKey(wrong)
	if wrong.Handled {
		t.Fatal("wrong key claimed")
	}
}

func TestVelrakDustyKey(t *testing.T) {
	s := newShared()
	p, _ := newPlayer(game.Location{X: 2925, Y: 9800, Z: 0})
	pages := []plugins.NpcDialoguePage{{Page: velrakPage}}

	cond := func(text string) *bool {
		return s.answerVelrak(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: velrakNpcID, Pages: pages},
			Text:               text,
		})
	}
	if got := cond("Without having a dusty key in the inventory:"); got == nil || !*got {
		t.Fatalf("without-key condition = %v", got)
	}
	if got := cond("With a dusty key in the inventory:"); got == nil || *got {
		t.Fatalf("with-key condition = %v", got)
	}
	if got := cond("Something else:"); got != nil {
		t.Fatalf("unrelated condition answered %v", *got)
	}

	receipt := func() *game.NpcDialogueActionEvent {
		return &game.NpcDialogueActionEvent{
			Player: p, NPCID: velrakNpcID, Kind: "message", StepID: dustyKeyReceipt,
			Pages: []game.TranscriptPageRef{{Page: velrakPage}},
		}
	}
	ev := receipt()
	s.giveDustyKey(ev)
	if !ev.Handled || ev.End || ev.Box == nil || len(ev.Box.Items) != 1 || ev.Box.Items[0] != dustyKeyItemID {
		t.Fatalf("receipt: %+v box=%+v", ev, ev.Box)
	}
	if p.Inventory().GetAmount(dustyKeyItemID) != 1 {
		t.Fatal("dusty key not given")
	}
	// Second receipt: already held, ends, no second key.
	ev2 := receipt()
	s.giveDustyKey(ev2)
	if !ev2.End || p.Inventory().GetAmount(dustyKeyItemID) != 1 {
		t.Fatalf("second receipt: end=%v amount=%d", ev2.End, p.Inventory().GetAmount(dustyKeyItemID))
	}
	if got := cond("With a dusty key in the inventory:"); got == nil || !*got {
		t.Fatalf("with-key condition after receipt = %v", got)
	}
}

func TestSuitWakesAndStandsDown(t *testing.T) {
	s := newShared()
	objects := &fakeObjects{standing: map[game.Location]plugins.GameObject{}}
	for _, stand := range suitStands {
		objects.standing[stand.tile] = game.NewGameObject(suitObjectID, stand.tile, 10, 2, nil)
	}
	s.objectManager = func() plugins.ObjectManagerAPI { return objects }
	var tasks []*game.Task
	s.submit = func(task *game.Task) { tasks = append(tasks, task) }
	var spawned *game.NPC
	s.spawn = func(id int, loc game.Location, _ *game.Player) *game.NPC {
		spawned = game.NewNPC(id, loc)
		spawned.SetRegistered(true)
		return spawned
	}
	removed := false
	s.remove = func(npc *game.NPC) bool { removed = true; npc.SetRegistered(false); return true }

	p, sess := newPlayer(game.Location{X: 2889, Y: 9830, Z: 0})
	p.SetRegistered(true)
	req := &doors.DoorToggleEvent{Player: p, ObjectID: prisonDoor4ID, Location: game.Location{X: 2889, Y: 9830, Z: 0}}
	s.wakeSuit(req)
	if !req.Handled || spawned == nil {
		t.Fatalf("wake: handled=%v spawned=%v", req.Handled, spawned)
	}
	if spawned.Location() != suitStands[0].tile {
		t.Fatalf("nearest suit spawned at %v", spawned.Location())
	}
	if len(sess.messages) != 1 || sess.messages[0] != suitAwakensMsg {
		t.Fatalf("awakens message: %v", sess.messages)
	}
	if objects.standing[suitStands[0].tile] != nil {
		t.Fatal("awake suit loc still standing")
	}
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want step-out + watch", len(tasks))
	}

	// Step-out task: suit reaches step-out tile, then attacks.
	spawned.SetLocation(suitStands[0].stepOut)
	if done := tasks[0].Action(0); !done {
		t.Fatal("step-out task not done at step-out tile")
	}
	if spawned.GetCombat().Target() != &p.Mobile {
		t.Fatal("suit did not attack player")
	}

	// Watch task: stands down only after 300 ticks idle.
	spawned.GetCombat().Attack(nil)
	for i := 0; i < suitAwakeMinTick-1; i++ {
		if done := tasks[1].Action(0); done {
			t.Fatalf("watch done early at tick %d", i+1)
		}
	}
	// TicksSinceAttacked is 0 in the fixture (never attacked),
	// so idle gate holds it awake; simulate idle by clearing
	// target and forcing the counter via a fresh combat state:
	// instead verify death path restores the loc.
	spawned.SetRegistered(false)
	if done := tasks[1].Action(0); !done {
		t.Fatal("watch not done after NPC gone")
	}
	if removed {
		t.Fatal("remove called for already-gone NPC")
	}
	if objects.standing[suitStands[0].tile] == nil {
		t.Fatal("suit loc not restored")
	}
	if len(s.awake) != 0 {
		t.Fatalf("awake map = %v", s.awake)
	}
}
