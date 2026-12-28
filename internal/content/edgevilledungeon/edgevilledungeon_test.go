package edgevilledungeon

import (
	"testing"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	sounds   []int
}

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
func (f *fakeSession) SendSound(id, _, _ int) { f.sounds = append(f.sounds, id) }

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

func doorEvent(p *game.Player) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: doorID, Option: "open", Location: doorTile,
	}
}

func TestBrassKeyDoor(t *testing.T) {
	s := &shared{}
	runs := 0
	s.run = func(_ *game.Player, steps []agility.ObstacleStep) {
		runs++
		if len(steps) != 3 {
			t.Errorf("steps = %d, want 3", len(steps))
		}
	}

	// No key: locked, claimed, no run.
	p, sess := newPlayer(outsideTile)
	ev := doorEvent(p)
	s.openDoor(ev)
	if !ev.Handled || runs != 0 || len(sess.messages) != 1 || sess.messages[0] != lockedMsg {
		t.Fatalf("locked: handled=%v runs=%d messages=%v", ev.Handled, runs, sess.messages)
	}

	// Carried key: unlock message + sound, run starts, key kept.
	p.Inventory().Adds(brassKeyID, 1)
	ev = doorEvent(p)
	s.openDoor(ev)
	if !ev.Handled || runs != 1 || sess.messages[1] != unlockMsg ||
		len(sess.sounds) != 1 || sess.sounds[0] != unlockSound {
		t.Fatalf("unlock: handled=%v runs=%d messages=%v sounds=%v", ev.Handled, runs, sess.messages, sess.sounds)
	}
	if p.Inventory().GetAmount(brassKeyID) != 1 {
		t.Fatal("brass key consumed")
	}

	// Keyring-only key: keyring message.
	p2, sess2 := newPlayer(insideTile)
	s.emit = func(name string, payload any) {
		if name == "steel-key-ring:contains" {
			payload.(map[string]any)["available"] = true
		}
	}
	s.openDoor(doorEvent(p2))
	if runs != 2 || len(sess2.messages) != 1 || sess2.messages[0] != keyringUnlock {
		t.Fatalf("keyring: runs=%d messages=%v", runs, sess2.messages)
	}

	// Busy: claimed silently.
	s.busy = func(*game.Player) bool { return true }
	p3, sess3 := newPlayer(outsideTile)
	p3.Inventory().Adds(brassKeyID, 1)
	ev = doorEvent(p3)
	s.openDoor(ev)
	if !ev.Handled || runs != 2 || len(sess3.messages) != 0 {
		t.Fatalf("busy: handled=%v runs=%d messages=%v", ev.Handled, runs, sess3.messages)
	}
	s.busy = nil

	// Other doors/options fall through.
	ev = doorEvent(p3)
	ev.Location = game.Location{X: 3115, Y: 3451, Z: 0}
	s.openDoor(ev)
	if ev.Handled {
		t.Fatal("wrong tile claimed")
	}
	ev = doorEvent(p3)
	ev.Option = "close"
	s.openDoor(ev)
	if ev.Handled {
		t.Fatal("close claimed")
	}
}

func TestSwapOpenAndShut(t *testing.T) {
	objects := &fakeObjects{standing: map[game.Location]plugins.GameObject{}}
	var tasks []*game.Task
	s := &shared{
		objects: func() plugins.ObjectManagerAPI { return objects },
		submit:  func(task *game.Task) { tasks = append(tasks, task) },
	}
	p, sess := newPlayer(outsideTile)
	s.swapOpen(p)
	if len(objects.removed) != 1 || objects.removed[0].ID() != doorID {
		t.Fatalf("removed = %v", objects.removed)
	}
	if objects.Get(invisibleWallID, doorTile) == nil || objects.Get(openDoorID, openDoorTile) == nil {
		t.Fatal("wall/open leaf not placed")
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != openSound {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	if len(tasks) != 1 || tasks[0].Delay != shutTicks {
		t.Fatalf("tasks = %v", tasks)
	}
	// Shut: wall + open leaf gone, closed door back.
	if !tasks[0].Action(0) {
		t.Fatal("shut task not done")
	}
	if objects.Get(doorID, doorTile) == nil || objects.Get(openDoorID, openDoorTile) != nil {
		t.Fatal("door not restored")
	}
}

type namedDefinition struct{ name string }

func (d namedDefinition) Size() int                         { return 1 }
func (d namedDefinition) IsAggressive() bool                { return true }
func (d namedDefinition) BuildsAggressionTolerance() bool   { return false }
func (d namedDefinition) CombatFollowDistance() int         { return 10 }
func (d namedDefinition) AggressionRange(float64) int       { return 5 }
func (d namedDefinition) HuntRange() int                    { return 3 }
func (d namedDefinition) CombatLevel() int                  { return 51 }
func (d namedDefinition) Respawn() int                      { return 25 }
func (d namedDefinition) Hitpoints() int                    { return 40 }
func (d namedDefinition) AttackType() definition.CombatType { return definition.CombatTypeMelee }
func (d namedDefinition) Name() string                      { return d.name }

func TestEarthWarriorDiary(t *testing.T) {
	var emitted []*diaryTaskEvent
	s := &shared{emit: func(name string, payload any) {
		if name == "diary:task" {
			emitted = append(emitted, payload.(*diaryTaskEvent))
		}
	}}
	p, _ := newPlayer(game.Location{X: 3120, Y: 9990, Z: 0})
	kill := func(name string, loc game.Location) {
		npc := game.NewNPC(1, loc)
		npc.SetDefinition(namedDefinition{name})
		s.npcKilled(&plugins.NpcDeathEvent{Killer: p, NPC: npc})
	}
	kill("Earth warrior", game.Location{X: 3120, Y: 9990, Z: 0})
	kill("Earth warrior", game.Location{X: 3120, Y: 9900, Z: 0})
	kill("Hill Giant", game.Location{X: 3120, Y: 9990, Z: 0})
	if len(emitted) != 1 || emitted[0].Diary != "wilderness" ||
		emitted[0].Task != "kill-an-earth-warrior-in-the-wilderness-beneath" {
		t.Fatalf("emitted = %+v", emitted)
	}
}
