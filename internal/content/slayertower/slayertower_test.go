package slayertower

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	sounds   []int
	varbits  map[int]int
	subs     []int
	closed   []int
	messages []string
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
func (f *fakeSession) SendSound(id, volume, delay int) { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) SendSubInterface(targetUID, groupID, typ int) {
	f.subs = append(f.subs, groupID)
}
func (f *fakeSession) CloseSubInterface(targetUID int) { f.closed = append(f.closed, targetUID) }

type swapCall struct {
	op            string
	id, typ, face int
	loc           game.Location
}

type fakeObjectManager struct {
	calls      []swapCall
	registered []plugins.GameObject
	seeded     map[game.Location][]plugins.GameObject
}

func newFakeObjectManager() *fakeObjectManager {
	return &fakeObjectManager{seeded: map[game.Location][]plugins.GameObject{}}
}

func (m *fakeObjectManager) seed(obj plugins.GameObject) {
	m.seeded[obj.Location()] = append(m.seeded[obj.Location()], obj)
}

func (m *fakeObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.calls = append(m.calls, swapCall{"register", obj.ID(), obj.Type(), obj.Face(), obj.Location()})
	m.registered = append(m.registered, obj)
}

func (m *fakeObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	m.calls = append(m.calls, swapCall{"deregister", obj.ID(), obj.Type(), obj.Face(), obj.Location()})
}

func (m *fakeObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m *fakeObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject {
	return nil
}
func (m *fakeObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return m.seeded[loc]
}
func (m *fakeObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m *fakeObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m *fakeObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range m.seeded[loc] {
		if obj.ID() == id {
			return obj
		}
	}
	for _, obj := range m.registered {
		if obj.ID() == id && obj.Location() == loc {
			return obj
		}
	}
	return nil
}
func (m *fakeObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return m.Get(id, loc)
}
func (m *fakeObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return m.Get(id, loc) != nil
}
func (m *fakeObjectManager) ExistsObject(obj plugins.GameObject) bool {
	return obj != nil && m.Get(obj.ID(), obj.Location()) == obj
}
func (m *fakeObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m *fakeObjectManager) RemovePluginObjects() int             { return 0 }
func (m *fakeObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func (m *fakeObjectManager) has(op string, id int, loc game.Location, typ, face int) bool {
	for _, c := range m.calls {
		if c.op == op && c.id == id && c.loc == loc && c.typ == typ && c.face == face {
			return true
		}
	}
	return false
}

type emitted struct {
	name    string
	payload any
}

// setup loads the plugin on a hub with a fake object manager
// and captures emits (answering the cape query from capePerk).
func setup(t *testing.T) (*fakeObjectManager, *[]emitted, *bool) {
	t.Helper()
	events := &[]emitted{}
	capePerk := new(bool)
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	om := newFakeObjectManager()
	hub.SetObjectManager(om)
	hub.Load()
	if len(hub.Loaded()) != 1 {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	origEmit := instance.emit
	instance.emit = func(name string, payload any) {
		*events = append(*events, emitted{name, payload})
		if req, ok := payload.(*game.SkillcapePerkRequest); ok {
			req.Result = *capePerk
		}
	}
	instance.entranceOpen = false
	instance.shownDark = map[*game.Player]bool{}
	t.Cleanup(func() {
		instance.emit = origEmit
		instance.entranceOpen = false
		instance.shownDark = map[*game.Player]bool{}
	})
	return om, events, capePerk
}

func newPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3428, Y: 3534, Z: 0})
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func doorEvent(p *game.Player, id int, loc game.Location, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc, Option: option, HasOption: true,
	}
}

func TestEntranceDoorSwingsBothLeavesAndStatues(t *testing.T) {
	om, _, _ := setup(t)
	p, sess := newPlayer("door")
	om.seed(game.NewGameObject(closedLeafWest, game.Location{X: 3428, Y: 3535, Z: 0}, 0, 1, nil))
	om.seed(game.NewGameObject(closedLeafEast, game.Location{X: 3429, Y: 3535, Z: 0}, 0, 1, nil))

	ev := doorEvent(p, closedLeafEast, game.Location{X: 3429, Y: 3535, Z: 0}, "open")
	instance.handleDoor(ev)
	if !ev.Handled || !instance.entranceOpen {
		t.Fatalf("open: handled=%v open=%v", ev.Handled, instance.entranceOpen)
	}
	for _, want := range []swapCall{
		{"deregister", closedLeafWest, 0, 1, game.Location{X: 3428, Y: 3535, Z: 0}},
		{"deregister", closedLeafEast, 0, 1, game.Location{X: 3429, Y: 3535, Z: 0}},
		{"register", openLeafWest, 0, 0, game.Location{X: 3428, Y: 3536, Z: 0}},
		{"register", openLeafEast, 0, 2, game.Location{X: 3429, Y: 3536, Z: 0}},
		{"register", statueOpen, 10, 2, game.Location{X: 3426, Y: 3534, Z: 0}},
		{"register", statueOpen, 10, 2, game.Location{X: 3430, Y: 3534, Z: 0}},
	} {
		if !om.has(want.op, want.id, want.loc, want.typ, want.face) {
			t.Errorf("missing %s %d at %v type %d face %d (calls %v)", want.op, want.id, want.loc, want.typ, want.face, om.calls)
		}
	}
	if len(sess.sounds) != 3 || sess.sounds[0] != 46 || sess.sounds[1] != 2717 {
		t.Errorf("open sounds = %v", sess.sounds)
	}

	// Redundant open claims without re-swinging.
	calls := len(om.calls)
	ev = doorEvent(p, closedLeafWest, game.Location{X: 3428, Y: 3535, Z: 0}, "open")
	instance.handleDoor(ev)
	if !ev.Handled || len(om.calls) != calls {
		t.Errorf("redundant open: handled=%v calls %d->%d", ev.Handled, calls, len(om.calls))
	}

	// Close from either open leaf reverses all four.
	ev = doorEvent(p, openLeafWest, game.Location{X: 3428, Y: 3536, Z: 0}, "close")
	instance.handleDoor(ev)
	if !ev.Handled || instance.entranceOpen {
		t.Fatalf("close: handled=%v open=%v", ev.Handled, instance.entranceOpen)
	}
	for _, want := range []swapCall{
		{"deregister", openLeafWest, 0, 0, game.Location{X: 3428, Y: 3536, Z: 0}},
		{"deregister", openLeafEast, 0, 2, game.Location{X: 3429, Y: 3536, Z: 0}},
		{"register", closedLeafWest, 0, 1, game.Location{X: 3428, Y: 3535, Z: 0}},
		{"register", closedLeafEast, 0, 1, game.Location{X: 3429, Y: 3535, Z: 0}},
		{"register", statueClosed, 10, 2, game.Location{X: 3426, Y: 3534, Z: 0}},
		{"register", statueClosed, 10, 2, game.Location{X: 3430, Y: 3534, Z: 0}},
	} {
		if !om.has(want.op, want.id, want.loc, want.typ, want.face) {
			t.Errorf("missing %s %d at %v (calls %v)", want.op, want.id, want.loc, om.calls)
		}
	}
	if got := sess.sounds[len(sess.sounds)-3:]; got[0] != 60 || got[1] != 2718 || got[2] != 2718 {
		t.Errorf("close sounds = %v", got)
	}
}

func TestEntranceDoorIgnoresOtherDoors(t *testing.T) {
	_, _, _ = setup(t)
	p, _ := newPlayer("other")
	for _, ev := range []*plugins.ObjectInteractionEvent{
		doorEvent(p, closedLeafWest, game.Location{X: 3200, Y: 3200, Z: 0}, "open"),
		doorEvent(p, 1530, game.Location{X: 3428, Y: 3535, Z: 0}, "open"),
		doorEvent(p, closedLeafWest, game.Location{X: 3428, Y: 3535, Z: 1}, "open"),
		doorEvent(p, closedLeafWest, game.Location{X: 3428, Y: 3535, Z: 0}, "close"),
		doorEvent(p, openLeafWest, game.Location{X: 3428, Y: 3536, Z: 0}, "open"),
	} {
		instance.handleDoor(ev)
		if ev.Handled {
			t.Errorf("claimed %+v", ev)
		}
	}
}

func TestBasementLadderClaim(t *testing.T) {
	_, events, _ := setup(t)
	p, _ := newPlayer("ladder")

	top := &ladders.ClimbClaimEvent{Player: p, ObjectID: ladderTop}
	instance.claimBasementLadder(top)
	if !top.Handled || len(*events) != 1 {
		t.Fatalf("top: handled=%v events=%v", top.Handled, *events)
	}
	climb, ok := (*events)[0].payload.(*ladders.ClimbEvent)
	if (*events)[0].name != "ladders:climbUp" || !ok ||
		climb.Destination == nil || *climb.Destination != basementLanding {
		t.Errorf("top climb = %+v", (*events)[0])
	}

	bottom := &ladders.ClimbClaimEvent{Player: p, ObjectID: ladderBottom}
	instance.claimBasementLadder(bottom)
	if !bottom.Handled || len(*events) != 2 {
		t.Fatalf("bottom: handled=%v events=%v", bottom.Handled, *events)
	}
	climb = (*events)[1].payload.(*ladders.ClimbEvent)
	if climb.Destination == nil || *climb.Destination != basementExit {
		t.Errorf("bottom destination = %v", climb.Destination)
	}

	other := &ladders.ClimbClaimEvent{Player: p, ObjectID: 16683}
	instance.claimBasementLadder(other)
	if other.Handled || len(*events) != 2 {
		t.Errorf("other ladder claimed: handled=%v events=%d", other.Handled, len(*events))
	}
}

func TestBasementDarknessOverlay(t *testing.T) {
	_, _, capePerk := setup(t)
	p, sess := newPlayer("dark")
	area := instance.basementArea()
	if area.GetName() != "Slayer Tower basement" {
		t.Errorf("area name = %q", area.GetName())
	}

	// Enter without a light: dark overlay on.
	area.PostEnterHook(p)
	if sess.varbits[darknessVarbit] != 1 || len(sess.subs) != 1 || sess.subs[0] != darknessOverlay {
		t.Fatalf("enter dark: varbits=%v subs=%v", sess.varbits, sess.subs)
	}
	// Process with no change sends nothing.
	area.ProcessHook(p)
	if len(sess.subs) != 1 || len(sess.closed) != 0 {
		t.Errorf("process unchanged resent: subs=%v closed=%v", sess.subs, sess.closed)
	}
	// Lighting a carried source lifts the dim on process.
	p.Inventory().Adds(594, 1) // Lit torch
	area.ProcessHook(p)
	if sess.varbits[darknessVarbit] != 0 || len(sess.closed) != 1 ||
		sess.closed[0] != overlayAtmosphereUID {
		t.Errorf("lit: varbits=%v closed=%v", sess.varbits, sess.closed)
	}
	// Leaving (not logout) clears; state forgotten.
	area.PostLeaveHook(p, false)
	if _, seen := instance.shownDark[p]; seen {
		t.Errorf("shownDark kept after leave")
	}

	// Enter lit: no overlay, varbit 0 sent once.
	p2, sess2 := newPlayer("lit")
	p2.Equipment().Set(game.HeadSlot, game.NewItem(5013, 1)) // Mining helmet
	area.PostEnterHook(p2)
	if sess2.varbits[darknessVarbit] != 0 || len(sess2.subs) != 0 {
		t.Errorf("enter lit: varbits=%v subs=%v", sess2.varbits, sess2.subs)
	}
	// Logout leave sends nothing.
	closed := len(sess2.closed)
	area.PostLeaveHook(p2, true)
	if len(sess2.closed) != closed {
		t.Errorf("logout leave sent close")
	}

	// Firemaking cape perk counts as a light source.
	*capePerk = true
	p3, sess3 := newPlayer("cape")
	area.PostEnterHook(p3)
	if sess3.varbits[darknessVarbit] != 0 || len(sess3.subs) != 0 {
		t.Errorf("cape: varbits=%v subs=%v", sess3.varbits, sess3.subs)
	}
}

func TestHasLightSourceSets(t *testing.T) {
	_, _, _ = setup(t)
	cases := []struct {
		name  string
		give  func(p *game.Player)
		light bool
	}{
		{"none", func(p *game.Player) {}, false},
		{"carried lit lantern", func(p *game.Player) { p.Inventory().Adds(4550, 1) }, true},
		{"carried unlit lantern", func(p *game.Player) { p.Inventory().Adds(4548, 1) }, false},
		{"equipped carried-set", func(p *game.Player) {
			p.Equipment().Set(game.WeaponSlot, game.NewItem(594, 1))
		}, true},
		{"equipped abyssal lantern", func(p *game.Player) {
			p.Equipment().Set(game.ShieldSlot, game.NewItem(26849, 1))
		}, true},
		{"inventory abyssal lantern does not light", func(p *game.Player) {
			p.Inventory().Adds(26849, 1)
		}, false},
		{"inventory mining helmet does not light", func(p *game.Player) {
			p.Inventory().Adds(5013, 1)
		}, false},
	}
	for _, c := range cases {
		p, _ := newPlayer(c.name)
		c.give(p)
		if got := instance.hasLightSource(p); got != c.light {
			t.Errorf("%s: hasLightSource = %v, want %v", c.name, got, c.light)
		}
	}
}
