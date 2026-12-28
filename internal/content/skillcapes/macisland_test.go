package skillcapes

// Tests for MacIsland: the 99 gates, axe/pickaxe queries, the
// loc swaps, the raft/boat crossings, and the boulder.

import (
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// laterQueue records delayed actions and runs them on demand, in
// scheduling order (new actions scheduled while draining run too).
type laterQueue struct {
	pending []struct {
		ticks  int
		action func()
	}
	scheduled []int
}

func (q *laterQueue) later(_ *game.Player, ticks int, action func()) {
	q.pending = append(q.pending, struct {
		ticks  int
		action func()
	}{ticks, action})
	q.scheduled = append(q.scheduled, ticks)
}

func (q *laterQueue) drain() {
	for len(q.pending) > 0 {
		next := q.pending[0]
		q.pending = q.pending[1:]
		next.action()
	}
}

// fakeObjectManager records register/deregister calls.
type fakeObjectManager struct {
	registered   []plugins.GameObject
	deregistered []plugins.GameObject
}

func (f *fakeObjectManager) Register(obj plugins.GameObject, _ bool) {
	f.registered = append(f.registered, obj)
}
func (f *fakeObjectManager) Deregister(obj plugins.GameObject, _ bool) {
	f.deregistered = append(f.deregistered, obj)
}
func (f *fakeObjectManager) ReplaceInPlace(_, _ plugins.GameObject)          {}
func (f *fakeObjectManager) ObjectsAt(game.Location) []plugins.GameObject    { return nil }
func (f *fakeObjectManager) MapObjectsAt(game.Location) []plugins.GameObject { return nil }
func (f *fakeObjectManager) ObjectsInRegion(int, int) []plugins.GameObject   { return nil }
func (f *fakeObjectManager) Exists(int, game.Location) bool                  { return false }
func (f *fakeObjectManager) Get(int, game.Location) plugins.GameObject       { return nil }
func (f *fakeObjectManager) Find(*game.Player, int, game.Location) plugins.GameObject {
	return nil
}
func (f *fakeObjectManager) StillStands(*game.Player, int, game.Location, plugins.GameObject) bool {
	return false
}
func (f *fakeObjectManager) ExistsObject(plugins.GameObject) bool { return false }
func (f *fakeObjectManager) Definition(int, *game.Player) plugins.ObjectDefinition {
	return nil
}
func (f *fakeObjectManager) RemovePluginObjects() int             { return 0 }
func (f *fakeObjectManager) RemovedObjects() []plugins.GameObject { return nil }

// testMacUnit builds a macUnit with a later queue, a fake object
// manager, captured prompts/boxes, and per-skill levels.
func testMacUnit(levels map[string]int) (*macUnit, *laterQueue, *fakeObjectManager, *promptCapture, *[]string) {
	u := newMacUnit(&state{})
	queue := &laterQueue{}
	objects := &fakeObjectManager{}
	prompts := &promptCapture{}
	boxes := &[]string{}
	u.later = queue.later
	u.objects = func() plugins.ObjectManagerAPI { return objects }
	u.prompt = prompts.prompt
	u.levelFn = func(_ *game.Player, skillKey string) int { return levels[skillKey] }
	u.boxFn = func(_ *game.Player, text string) { *boxes = append(*boxes, text) }
	return u, queue, objects, prompts, boxes
}

func all99() map[string]int {
	return map[string]int{
		"WOODCUTTING": 99, "MINING": 99, "STRENGTH": 99,
		"CRAFTING": 99, "CONSTRUCTION": 99,
	}
}

func objectEvent(p *game.Player, id int, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player:    p,
		Object:    game.NewGameObject(id, game.Location{X: 2800, Y: 3550, Z: 0}, 10, 0, nil),
		ObjectID:  id,
		ClickType: 1,
		Option:    option,
		HasOption: option != "",
		Location:  game.Location{X: 2800, Y: 3550, Z: 0},
	}
}

func TestMacChopEvergreen(t *testing.T) {
	p := newCapeTestPlayer()

	// No 99 Woodcutting: claimed, refused, no swap.
	u, queue, objects, _, _ := testMacUnit(map[string]int{"WOODCUTTING": 98})
	if !u.macChopEvergreen(objectEvent(p, macEvergreenLoc, "Chop down")) {
		t.Fatal("chop click not claimed")
	}
	queue.drain()
	if len(objects.registered) != 0 {
		t.Fatal("tree swapped without 99 Woodcutting")
	}

	// 99 but no axe answering: the message box, no swap.
	u, queue, objects, _, boxes := testMacUnit(all99())
	u.s.emit = func(name string, payload any) {} // nobody answers woodcutting:axe
	if !u.macChopEvergreen(objectEvent(p, macEvergreenLoc, "Chop down")) {
		t.Fatal("chop click not claimed")
	}
	if len(*boxes) != 1 || (*boxes)[0] != macNoAxe {
		t.Fatalf("boxes = %v, want the no-axe box", *boxes)
	}
	queue.drain()
	if len(objects.registered) != 0 {
		t.Fatal("tree swapped without an axe")
	}

	// 99 with an axe: stump after 2 ticks, tree back after 10 more.
	u, queue, objects, _, _ = testMacUnit(all99())
	u.s.emit = func(name string, payload any) {
		if req, ok := payload.(*woodcutting.AxeRequest); ok {
			req.Axe = &woodcutting.Axe{AnimationID: 879}
		}
	}
	ev := objectEvent(p, macEvergreenLoc, "Chop down")
	if !u.macChopEvergreen(ev) {
		t.Fatal("chop click not claimed")
	}
	if len(queue.scheduled) != 1 || queue.scheduled[0] != macObstacleTicks {
		t.Fatalf("scheduled = %v, want one %d-tick delay", queue.scheduled, macObstacleTicks)
	}
	queue.drain()
	if len(objects.deregistered) != 2 || len(objects.registered) != 2 {
		t.Fatalf("deregistered %d registered %d, want the swap and the restore",
			len(objects.deregistered), len(objects.registered))
	}
	if objects.registered[0].ID() != macStumpLoc {
		t.Fatalf("swapped in loc %d, want stump %d", objects.registered[0].ID(), macStumpLoc)
	}
	if objects.registered[1].ID() != macEvergreenLoc {
		t.Fatalf("restored loc %d, want evergreen %d", objects.registered[1].ID(), macEvergreenLoc)
	}
	if len(queue.scheduled) != 2 || queue.scheduled[1] != macStumpTicks {
		t.Fatalf("scheduled = %v, want the %d-tick stump restore", queue.scheduled, macStumpTicks)
	}
}

func TestMacMineRockslide(t *testing.T) {
	p := newCapeTestPlayer()
	u, queue, objects, _, boxes := testMacUnit(all99())
	u.s.emit = func(name string, payload any) {
		if req, ok := payload.(*mining.BestPickaxeRequest); ok {
			req.Pickaxe = &mining.Pickaxe{Animation: 626}
		}
	}
	if !u.macMineRockslide(objectEvent(p, macRockslideLoc, "Mine")) {
		t.Fatal("mine click not claimed")
	}
	if len(queue.scheduled) != 1 || queue.scheduled[0] != macObstacleTicks+1 {
		t.Fatalf("scheduled = %v, want one %d-tick delay", queue.scheduled, macObstacleTicks+1)
	}
	queue.drain()
	if len(objects.registered) != 2 || objects.registered[0].ID() != macMinedRockslideLoc ||
		objects.registered[1].ID() != macRockslideLoc {
		t.Fatalf("registered = %v, want mined rockslide then the rockslide back", objects.registered)
	}

	// No pickaxe: the box, no swap.
	u, queue, objects, _, boxes = testMacUnit(all99())
	u.s.emit = func(name string, payload any) {}
	u.macMineRockslide(objectEvent(p, macRockslideLoc, "Mine"))
	if len(*boxes) != 1 || (*boxes)[0] != macNoPickaxe {
		t.Fatalf("boxes = %v, want the no-pickaxe box", *boxes)
	}
	queue.drain()
	if len(objects.registered) != 0 {
		t.Fatal("rockslide swapped without a pickaxe")
	}
}

func TestMacPushBoulder(t *testing.T) {
	p := newCapeTestPlayer()
	npc := game.NewNPC(macBoulderNPC, game.Location{X: 2801, Y: 3550, Z: 0})
	ev := &plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: macBoulderNPC, ClickType: 1}

	u, _, _, _, _ := testMacUnit(map[string]int{"STRENGTH": 50})
	if !u.macPushBoulder(ev) {
		t.Fatal("boulder click not claimed without 99 Strength")
	}
	u, _, _, _, _ = testMacUnit(all99())
	if !u.macPushBoulder(ev) {
		t.Fatal("boulder click not claimed with 99 Strength")
	}
}

func TestMacOldLogAndBoat(t *testing.T) {
	p := newCapeTestPlayer()
	u, queue, _, prompts, _ := testMacUnit(all99())

	// Make-raft then Board: the crossing lands on the island beach
	// after the raft delay, movement unblocked at the end.
	if !u.macOldLog(objectEvent(p, macLogLoc, "Make-raft")) {
		t.Fatal("make-raft not claimed")
	}
	if !u.macOldLog(objectEvent(p, macLogLoc, "Board")) {
		t.Fatal("board not claimed")
	}
	if len(queue.scheduled) != 1 || queue.scheduled[0] != macRaftMoveTicks {
		t.Fatalf("scheduled = %v, want the %d-tick raft ride", queue.scheduled, macRaftMoveTicks)
	}
	queue.drain()
	if got := p.Location(); got != macIslandBeach {
		t.Fatalf("location = %v, want island beach %v", got, macIslandBeach)
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement still blocked after the crossing")
	}

	// An unknown log option falls through.
	if u.macOldLog(objectEvent(p, macLogLoc, "Examine")) {
		t.Fatal("claimed an unknown log option")
	}

	// Missing a 99: make-raft refused but claimed.
	u2, _, _, _, _ := testMacUnit(map[string]int{"CRAFTING": 99, "CONSTRUCTION": 1})
	if !u2.macOldLog(objectEvent(p, macLogLoc, "Make-raft")) {
		t.Fatal("make-raft refusal not claimed")
	}

	// The row boat asks, and Yes rows back to the far shore.
	if !u.macRowBoat(objectEvent(p, macBoatLoc, "Board")) {
		t.Fatal("boat click not claimed")
	}
	if prompts.title != "Do you want to leave the island?" {
		t.Fatalf("prompt = %q, want the leave question", prompts.title)
	}
	prompts.pick(t, "Yes")
	queue.drain()
	if got := p.Location(); got != macFarShore {
		t.Fatalf("location = %v, want far shore %v", got, macFarShore)
	}

	// No: stays put.
	u.macRowBoat(objectEvent(p, macBoatLoc, "Board"))
	prompts.pick(t, "No")
	queue.drain()
	if got := p.Location(); got != macFarShore {
		t.Fatalf("location = %v after No, want unchanged %v", got, macFarShore)
	}
}
