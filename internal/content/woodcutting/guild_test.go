package woodcutting

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- Guild fixtures ----

// newTestGuild builds the shared woodcutting instance's Guild
// unit over fixture tables, with a fake object world and a
// task manager the tests step by hand.
func newTestGuild(t *testing.T) (*woodcutting, *guildUnit, *fakeObjects, *[]emittedEvent, *game.TaskManager) {
	t.Helper()
	tables := loadFixtureTables(t)
	w, emitted := newTestWoodcutting(t, tables)
	objects := newFakeObjects()
	w.objects = objects
	tasks := game.NewTaskManager()
	w.tasks = tasks
	return w, w.guild, objects, emitted, tasks
}

// guildPlayer builds a registered player at (x, y) with the
// given Woodcutting level and a capturing session.
func guildPlayer(name string, x, y, wcLevel int) (*game.Player, *testSession) {
	p := newTestPlayer(name, x, y)
	setLevel(p, game.SkillWoodcutting, wcLevel)
	session := &testSession{}
	p.Session = session
	return p, session
}

// placeGatePair stands a gate pair's closed halves as map
// originals, the way the cache map places them.
func placeGatePair(objects *fakeObjects, pair *GatePair) {
	for _, half := range pair.Halves {
		objects.placeMapOriginal(game.NewGameObject(half.ID, game.Location{X: pair.X, Y: half.Y, Z: 0}, 0, 0, nil))
	}
}

// gateToggle builds the door:toggle request Doors emits for a
// click on the gate leaf id at (x, y).
func gateToggle(p *game.Player, id, x, y int) *doors.DoorToggleEvent {
	return &doors.DoorToggleEvent{
		Player:   p,
		ObjectID: id,
		Location: game.Location{X: x, Y: y, Z: 0},
	}
}

// stepGuildTicks advances the task manager n ticks.
func stepGuildTicks(tasks *game.TaskManager, cycle *int64, n int) {
	for i := 0; i < n; i++ {
		*cycle++
		tasks.Process(*cycle)
	}
}

// diaryEmits filters the captured emits to diary:task events.
func diaryEmits(emitted []emittedEvent) []*DiaryTaskEvent {
	var out []*DiaryTaskEvent
	for _, e := range emitted {
		if e.name != DiaryTaskEventName {
			continue
		}
		if event, ok := e.payload.(*DiaryTaskEvent); ok {
			out = append(out, event)
		}
	}
	return out
}

// TestGuildInsideOutline pins isInGuild (Guild.Woodcutting.js:
// isInGuild + GUILD_OUTLINE): the ray-casting outline test,
// plane ignored. The gate inside tiles read inside and the
// tiles just outside the gates read outside, so the boost
// starts exactly where the pass lands the player.
func TestGuildInsideOutline(t *testing.T) {
	cases := []struct {
		name string
		loc  game.Location
		want bool
	}{
		{"grounds centre", game.Location{X: 1600, Y: 3500, Z: 0}, true},
		{"south-west grounds", game.Location{X: 1570, Y: 3485, Z: 0}, true},
		{"north-east grounds", game.Location{X: 1640, Y: 3510, Z: 0}, true},
		{"east gate inside tile", game.Location{X: 1657, Y: 3505, Z: 0}, true},
		{"east gate outside tile", game.Location{X: 1658, Y: 3505, Z: 0}, false},
		{"west gate inside tile", game.Location{X: 1563, Y: 3488, Z: 0}, true},
		{"west gate outside tile", game.Location{X: 1562, Y: 3488, Z: 0}, false},
		{"south of the grounds", game.Location{X: 1600, Y: 3470, Z: 0}, false},
		{"north of the grounds", game.Location{X: 1600, Y: 3520, Z: 0}, false},
		{"redwood platform plane", game.Location{X: 1600, Y: 3500, Z: 2}, true},
		{"far away", game.Location{X: 3200, Y: 3200, Z: 0}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := guildInside(tc.loc); got != tc.want {
				t.Errorf("guildInside(%+v) = %v, want %v", tc.loc, got, tc.want)
			}
			p := newTestPlayer("alice", tc.loc.X, tc.loc.Y)
			p.SetLocation(tc.loc)
			if got := isInGuild(p); got != tc.want {
				t.Errorf("isInGuild at %+v = %v, want %v", tc.loc, got, tc.want)
			}
		})
	}
	if isInGuild(nil) {
		t.Error("isInGuild(nil) = true, want false")
	}
}

// TestGuildInvisibleBoost pins invisibleBoost: +7 inside the
// guild, 0 outside and for a nil player.
func TestGuildInvisibleBoost(t *testing.T) {
	inside := newTestPlayer("in", 1600, 3500)
	if got := invisibleBoost(inside); got != 7 {
		t.Errorf("invisibleBoost(inside) = %d, want 7", got)
	}
	outside := newTestPlayer("out", 1658, 3505)
	if got := invisibleBoost(outside); got != 0 {
		t.Errorf("invisibleBoost(outside) = %d, want 0", got)
	}
	if got := invisibleBoost(nil); got != 0 {
		t.Errorf("invisibleBoost(nil) = %d, want 0", got)
	}
}

// TestGuildGateLevelRefusal pins the entry level gate
// (guildGate): entering below 60 Woodcutting claims the
// click, sends the level line, and passes nobody; leaving is
// never refused.
func TestGuildGateLevelRefusal(t *testing.T) {
	_, g, objects, emitted, _ := newTestGuild(t)
	east := &Gates.Pairs[0]
	placeGatePair(objects, east)

	low, session := guildPlayer("low", 1658, 3504, 59)
	req := gateToggle(low, 28852, 1657, 3504)
	g.guildGate(req)
	if !req.Handled {
		t.Fatal("under-level entry: Handled = false, want true (the click is claimed)")
	}
	want := "You need a Woodcutting level of 60 to enter the Woodcutting Guild."
	if len(session.gameMessages) != 1 || session.gameMessages[0] != want {
		t.Errorf("messages = %v, want [%q]", session.gameMessages, want)
	}
	if got := diaryEmits(*emitted); len(got) != 0 {
		t.Errorf("diary emits = %v, want none on a refusal", got)
	}
	if g.isBusy(low) {
		t.Error("refused player reads busy, want no run started")
	}
	if loc := low.Location(); loc.X != 1658 || loc.Y != 3504 {
		t.Errorf("refused player moved to %+v, want (1658, 3504)", loc)
	}

	// Leaving at level 1 passes without the refusal.
	leaver, leaverSession := guildPlayer("leaver", 1657, 3504, 1)
	req = gateToggle(leaver, 28852, 1657, 3504)
	g.guildGate(req)
	if !req.Handled {
		t.Fatal("leaving: Handled = false, want true")
	}
	if len(leaverSession.gameMessages) != 0 {
		t.Errorf("leaving messages = %v, want none", leaverSession.gameMessages)
	}
	if !g.isBusy(leaver) {
		t.Error("leaving player is not mid-pass, want the run started")
	}
	if got := diaryEmits(*emitted); len(got) != 0 {
		t.Errorf("diary emits = %v, want none for leaving", got)
	}
}

// TestGuildGateNotOurs pins the claim boundary: a door:toggle
// for another door, or a gate id at a tile no pair covers, is
// left unhandled for Doors' generic swing.
func TestGuildGateNotOurs(t *testing.T) {
	_, g, _, _, _ := newTestGuild(t)
	p, _ := guildPlayer("alice", 1658, 3504, 99)

	other := gateToggle(p, 12345, 1657, 3504)
	g.guildGate(other)
	if other.Handled {
		t.Error("non-gate door claimed, want unhandled")
	}
	offTile := gateToggle(p, 28851, 1657, 3490)
	g.guildGate(offTile)
	if offTile.Handled {
		t.Error("gate id off the pair tiles claimed, want unhandled")
	}
	g.guildGate("not a toggle event")
	g.guildGate(nil)
}

// TestGuildGateBusyClaimed pins the busy claim: a player
// mid-run clicking the gate is claimed and left standing —
// no refusal line, no diary task, no second run.
func TestGuildGateBusyClaimed(t *testing.T) {
	_, g, objects, emitted, _ := newTestGuild(t)
	placeGatePair(objects, &Gates.Pairs[0])
	p, session := guildPlayer("alice", 1658, 3504, 99)
	p.SetAttribute(obstacleBusyAttribute, 1)

	req := gateToggle(p, 28852, 1657, 3504)
	g.guildGate(req)
	if !req.Handled {
		t.Fatal("busy click: Handled = false, want true")
	}
	if len(session.gameMessages) != 0 {
		t.Errorf("messages = %v, want none", session.gameMessages)
	}
	if got := diaryEmits(*emitted); len(got) != 0 {
		t.Errorf("diary emits = %v, want none", got)
	}
	if g.busy[p] != nil {
		t.Error("busy click started a guild run, want none")
	}
}

// TestGuildGateEntryEast pins the full east-gate pass
// (passGate): the diary task completes at once, the gates
// open a tick after the wait (invisible walls on the gate
// tiles, open leaves beside them, sound 62, the guard's
// welcome), the player steps in, and two ticks after opening
// the gates shut with the player unlocked inside.
func TestGuildGateEntryEast(t *testing.T) {
	_, g, objects, emitted, tasks := newTestGuild(t)
	east := &Gates.Pairs[0]
	placeGatePair(objects, east)

	p, session := guildPlayer("alice", 1658, 3505, 60)
	// The east gate's guard stands by the gate, in the
	// player's local NPCs through a real world update.
	world := game.NewWorld(game.Location{X: 1658, Y: 3505, Z: 0})
	// newTestPlayer pre-registers; the world queue must do the
	// real registration so region gating sees the player.
	p.SetRegistered(false)
	guard := game.NewNPC(Gates.Guard, game.Location{X: 1656, Y: 3506, Z: 0})
	guard.Visible = true
	world.QueueAddPlayer(p)
	world.QueueAddNPC(guard)
	world.Process()
	world.Process()
	world.RebuildUpdateBuckets()
	world.UpdateLocalNPCs(p, world.NearbyNPCsForUpdate(p))
	if len(p.LocalNPCs()) == 0 {
		t.Fatal("guard not in the player's local NPCs; the welcome cannot be observed")
	}

	req := gateToggle(p, 28851, 1657, 3505)
	g.guildGate(req)
	if !req.Handled {
		t.Fatal("entry click: Handled = false, want true")
	}
	diary := diaryEmits(*emitted)
	if len(diary) != 1 || diary[0].Player != p || diary[0].Diary != "kourend" || diary[0].Task != "enter-the-woodcutting-guild" {
		t.Fatalf("diary emits = %+v, want the enter task for alice", diary)
	}

	var cycle int64
	// Tick 1: the wait — gates still shut, player outside.
	stepGuildTicks(tasks, &cycle, 1)
	if objects.Get(28851, game.Location{X: 1657, Y: 3505, Z: 0}) == nil {
		t.Fatal("tick 1: closed gate already gone, want the wait tick first")
	}
	if loc := p.Location(); loc.X != 1658 {
		t.Fatalf("tick 1: player at %+v, want still outside (1658)", loc)
	}

	// Tick 2: the gates open.
	stepGuildTicks(tasks, &cycle, 1)
	for _, half := range east.Halves {
		if objects.Get(half.ID, game.Location{X: east.X, Y: half.Y, Z: 0}) != nil {
			t.Errorf("tick 2: closed leaf %d still stands at (%d, %d)", half.ID, east.X, half.Y)
		}
		wall := objects.Get(Gates.InvisibleWall, game.Location{X: east.X, Y: half.Y, Z: 0})
		if wall == nil || wall.Face() != Gates.Face {
			t.Errorf("tick 2: invisible wall at (%d, %d) = %v, want id %d face %d", east.X, half.Y, wall, Gates.InvisibleWall, Gates.Face)
		}
		leaf := objects.Get(Gates.Open[half.ID], game.Location{X: east.OpenX, Y: half.Y, Z: 0})
		if leaf == nil || leaf.Face() != Gates.OpenFace[half.ID] {
			t.Errorf("tick 2: open leaf at (%d, %d) = %v, want id %d face %d", east.OpenX, half.Y, leaf, Gates.Open[half.ID], Gates.OpenFace[half.ID])
		}
	}
	if len(session.sounds) != 1 || session.sounds[0] != Gates.Sound {
		t.Errorf("sounds = %v, want [%d]", session.sounds, Gates.Sound)
	}
	if chat := guard.GetForcedChat(); chat == nil || *chat != Gates.Welcome {
		t.Errorf("guard chat = %v, want %q", chat, Gates.Welcome)
	}
	if loc := p.Location(); loc.X != 1658 {
		t.Fatalf("tick 2: player at %+v, want still outside until the walk tick", loc)
	}

	// Tick 3: the player steps through.
	stepGuildTicks(tasks, &cycle, 1)
	if loc := p.Location(); loc.X != 1657 || loc.Y != 3505 {
		t.Fatalf("tick 3: player at %+v, want inside (1657, 3505)", loc)
	}
	if !isInGuild(p) {
		t.Error("tick 3: player inside the gate does not read in-guild")
	}

	// Tick 4: the run finishes and the gates shut.
	stepGuildTicks(tasks, &cycle, 1)
	if g.isBusy(p) {
		t.Error("tick 4: player still busy, want the run finished")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Error("tick 4: movement still blocked, want unlocked")
	}
	for _, half := range east.Halves {
		if objects.Get(half.ID, game.Location{X: east.X, Y: half.Y, Z: 0}) == nil {
			t.Errorf("tick 4: closed leaf %d not restored at (%d, %d)", half.ID, east.X, half.Y)
		}
		if objects.Get(Gates.InvisibleWall, game.Location{X: east.X, Y: half.Y, Z: 0}) != nil {
			t.Errorf("tick 4: invisible wall still stands at (%d, %d)", east.X, half.Y)
		}
		if objects.Get(Gates.Open[half.ID], game.Location{X: east.OpenX, Y: half.Y, Z: 0}) != nil {
			t.Errorf("tick 4: open leaf still stands at (%d, %d)", east.OpenX, half.Y)
		}
	}
}

// TestGuildGateExitWest pins the west-gate pass out: no diary
// task, the open leaves stand inside (openX 1563), and the
// player ends outside with the gates shut behind them.
func TestGuildGateExitWest(t *testing.T) {
	_, g, objects, emitted, tasks := newTestGuild(t)
	west := &Gates.Pairs[1]
	placeGatePair(objects, west)

	p, _ := guildPlayer("alice", 1563, 3488, 60)
	req := gateToggle(p, 28851, 1562, 3488)
	g.guildGate(req)
	if !req.Handled {
		t.Fatal("exit click: Handled = false, want true")
	}
	if got := diaryEmits(*emitted); len(got) != 0 {
		t.Errorf("diary emits = %v, want none for leaving", got)
	}

	var cycle int64
	stepGuildTicks(tasks, &cycle, 2)
	leaf := objects.Get(Gates.Open[28851], game.Location{X: west.OpenX, Y: 3488, Z: 0})
	if leaf == nil {
		t.Fatalf("tick 2: open leaf missing at (%d, 3488)", west.OpenX)
	}
	stepGuildTicks(tasks, &cycle, 2)
	if loc := p.Location(); loc.X != 1562 || loc.Y != 3488 {
		t.Errorf("after the pass: player at %+v, want outside (1562, 3488)", loc)
	}
	if isInGuild(p) {
		t.Error("after the pass: player outside still reads in-guild")
	}
	if objects.Get(28851, game.Location{X: 1562, Y: 3488, Z: 0}) == nil {
		t.Error("after the pass: closed west gate not restored")
	}
}

// TestGuildGateSecondPlayerQueued pins the openingGates
// guard: two players queue the same gate before the open
// step — only the first replaces the locs (one wall per
// tile), and both still step through.
func TestGuildGateSecondPlayerQueued(t *testing.T) {
	_, g, objects, _, tasks := newTestGuild(t)
	east := &Gates.Pairs[0]
	placeGatePair(objects, east)

	a, _ := guildPlayer("a", 1658, 3504, 60)
	b, _ := guildPlayer("b", 1658, 3505, 60)
	g.guildGate(gateToggle(a, 28852, 1657, 3504))
	g.guildGate(gateToggle(b, 28851, 1657, 3505))

	var cycle int64
	stepGuildTicks(tasks, &cycle, 2)
	walls := 0
	for _, obj := range objects.ObjectsAt(game.Location{X: 1657, Y: 3504, Z: 0}) {
		if obj.ID() == Gates.InvisibleWall {
			walls++
		}
	}
	if walls != 1 {
		t.Errorf("invisible walls at (1657, 3504) = %d, want exactly 1", walls)
	}
	stepGuildTicks(tasks, &cycle, 2)
	for _, p := range []*game.Player{a, b} {
		if loc := p.Location(); loc.X != 1657 {
			t.Errorf("player %s at %+v, want inside (1657)", p.Username, loc)
		}
		if g.isBusy(p) {
			t.Errorf("player %s still busy after the pass", p.Username)
		}
	}
}

// TestGuildCave pins enterCave: a tick later the player is in
// the Ent dungeon; an unregistered player stays put; another
// Cave object falls through.
func TestGuildCave(t *testing.T) {
	_, g, _, _, tasks := newTestGuild(t)
	p, _ := guildPlayer("alice", 1596, 3500, 60)

	if g.enterCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 12345}) {
		t.Fatal("wrong cave id claimed, want fall-through")
	}
	if !g.enterCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: Cave.ID}) {
		t.Fatal("cave Enter refused, want handled")
	}
	if loc := p.Location(); loc == Cave.To {
		t.Fatal("player already in the dungeon before the tick")
	}
	var cycle int64
	stepGuildTicks(tasks, &cycle, 1)
	if loc := p.Location(); loc != Cave.To {
		t.Errorf("after a tick: player at %+v, want %+v", loc, Cave.To)
	}

	gone, _ := guildPlayer("gone", 1596, 3500, 60)
	if !g.enterCave(&plugins.ObjectInteractionEvent{Player: gone, ObjectID: Cave.ID}) {
		t.Fatal("cave Enter refused for the second player")
	}
	gone.SetRegistered(false)
	stepGuildTicks(tasks, &cycle, 1)
	if loc := gone.Location(); loc == Cave.To {
		t.Error("unregistered player moved to the dungeon, want left behind")
	}
}

// TestGuildVine pins climbVine: a tick later the player is
// back on the guild grounds; another Vine object falls
// through.
func TestGuildVine(t *testing.T) {
	_, g, _, _, tasks := newTestGuild(t)
	p, _ := guildPlayer("alice", 1596, 9900, 60)

	if g.climbVine(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 12345}) {
		t.Fatal("wrong vine id claimed, want fall-through")
	}
	if !g.climbVine(&plugins.ObjectInteractionEvent{Player: p, ObjectID: Vine.ID}) {
		t.Fatal("vine Climb refused, want handled")
	}
	var cycle int64
	stepGuildTicks(tasks, &cycle, 1)
	if loc := p.Location(); loc != Vine.To {
		t.Errorf("after a tick: player at %+v, want %+v", loc, Vine.To)
	}
	if !isInGuild(p) {
		t.Error("vine landing does not read in-guild")
	}
}

// TestGuildRootStepOver pins stepOverRoot: the sound plays,
// the exact-move glides to the tile across the root (the
// player's tile reflected through the root's), lands a tick
// later, and unlocks. A busy player claims and stays; another
// Root object falls through.
func TestGuildRootStepOver(t *testing.T) {
	_, g, _, _, tasks := newTestGuild(t)
	p, session := guildPlayer("alice", 1600, 9900, 60)
	rootAt := game.Location{X: 1601, Y: 9900, Z: 0}

	if g.stepOverRoot(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 12345, Location: rootAt}) {
		t.Fatal("wrong root id claimed, want fall-through")
	}
	if !g.stepOverRoot(&plugins.ObjectInteractionEvent{Player: p, ObjectID: Roots.IDs[0], Location: rootAt}) {
		t.Fatal("root Step-over refused, want handled")
	}
	if len(session.sounds) != 1 || session.sounds[0] != Roots.Sound {
		t.Errorf("sounds = %v, want [%d]", session.sounds, Roots.Sound)
	}
	if !g.isBusy(p) {
		t.Fatal("player not busy during the step-over")
	}
	// Busy: a second click claims and does nothing.
	if !g.stepOverRoot(&plugins.ObjectInteractionEvent{Player: p, ObjectID: Roots.IDs[1], Location: rootAt}) {
		t.Fatal("busy root click fell through, want claimed")
	}
	if len(session.sounds) != 1 {
		t.Errorf("sounds after busy click = %v, want still one", session.sounds)
	}

	var cycle int64
	stepGuildTicks(tasks, &cycle, 1)
	fm := p.ForceMovement()
	if fm == nil {
		t.Fatal("tick 1: no ForceMovement installed")
	}
	if fm.Delta.X != 2 || fm.Delta.Y != 0 || fm.Speed != 15 || fm.ReverseSpeed != 30 || fm.Direction != 1 || fm.Animation != Roots.Anim {
		t.Errorf("ForceMovement = %+v, want delta (2,0) speed 15/30 east anim %d", fm, Roots.Anim)
	}
	if loc := p.Location(); loc.X != 1600 {
		t.Fatalf("tick 1: player at %+v, want still on the start tile", loc)
	}
	stepGuildTicks(tasks, &cycle, 1)
	if loc := p.Location(); loc.X != 1602 || loc.Y != 9900 {
		t.Errorf("tick 2: player at %+v, want across the root (1602, 9900)", loc)
	}
	if p.ForceMovement() != nil {
		t.Error("tick 2: ForceMovement not cleared after landing")
	}
	if g.isBusy(p) || p.MovementQueue().IsMovementBlocked() {
		t.Error("tick 2: player still locked after landing")
	}

	// Diagonal: the reflection carries both axes.
	q, _ := guildPlayer("bob", 1600, 9900, 60)
	if !g.stepOverRoot(&plugins.ObjectInteractionEvent{Player: q, ObjectID: Roots.IDs[1], Location: game.Location{X: 1601, Y: 9901, Z: 0}}) {
		t.Fatal("diagonal root Step-over refused")
	}
	stepGuildTicks(tasks, &cycle, 2)
	if loc := q.Location(); loc.X != 1602 || loc.Y != 9902 {
		t.Errorf("diagonal: player at %+v, want (1602, 9902)", loc)
	}
}

// TestGuildRedwoodClimb pins enterRedwood: the exit is the
// matching entrance on the other plane, and the player lands
// on the ring tile nearest where they stand — skipping a
// blocked nearest tile. No exit, or the plain carved
// redwood id, falls through.
func TestGuildRedwoodClimb(t *testing.T) {
	_, g, objects, _, _ := newTestGuild(t)
	objects.defs = map[int]plugins.ObjectDefinition{
		carvedRedwoodUpperID: fakeObjectDef{name: "Carved redwood", sizeX: 3, sizeY: 3},
		carvedRedwoodLowerID: fakeObjectDef{name: "Carved redwood", sizeX: 3, sizeY: 3},
	}
	objects.placeMapOriginal(game.NewGameObject(carvedRedwoodUpperID, game.Location{X: 1600, Y: 3500, Z: 2}, 10, 0, nil))
	objects.placeMapOriginal(game.NewGameObject(carvedRedwoodLowerID, game.Location{X: 1600, Y: 3500, Z: 1}, 10, 0, nil))

	p, _ := guildPlayer("alice", 1599, 3501, 60)
	p.SetLocation(game.Location{X: 1599, Y: 3501, Z: 1})
	click := &plugins.ObjectInteractionEvent{Player: p, ObjectID: carvedRedwoodLowerID, Location: game.Location{X: 1600, Y: 3500, Z: 1}}
	if !g.enterRedwood(click) {
		t.Fatal("redwood Enter refused, want handled")
	}
	if want := (game.Location{X: 1599, Y: 3501, Z: 2}); p.Location() != want {
		t.Errorf("climbed to %+v, want %+v (nearest ring tile)", p.Location(), want)
	}

	// Blocked nearest tile: the next ring tile in scan order
	// at the same distance wins.
	g.blocked = func(loc game.Location, area *game.PrivateArea) bool {
		return loc.X == 1599 && loc.Y == 3501
	}
	p.SetLocation(game.Location{X: 1599, Y: 3501, Z: 1})
	if !g.enterRedwood(click) {
		t.Fatal("redwood Enter refused with the nearest tile blocked")
	}
	if want := (game.Location{X: 1599, Y: 3500, Z: 2}); p.Location() != want {
		t.Errorf("climbed to %+v, want %+v (blocked nearest skipped)", p.Location(), want)
	}
	g.blocked = nil

	// Down: the upper entrance leads back to plane 1.
	p.SetLocation(game.Location{X: 1599, Y: 3501, Z: 2})
	down := &plugins.ObjectInteractionEvent{Player: p, ObjectID: carvedRedwoodUpperID, Location: game.Location{X: 1600, Y: 3500, Z: 2}}
	if !g.enterRedwood(down) {
		t.Fatal("redwood Enter (down) refused, want handled")
	}
	if want := (game.Location{X: 1599, Y: 3501, Z: 1}); p.Location() != want {
		t.Errorf("climbed down to %+v, want %+v", p.Location(), want)
	}

	// The plain carved redwood (29680) and a click with no
	// exit above fall through.
	if g.enterRedwood(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 29680, Location: game.Location{X: 1600, Y: 3500, Z: 1}}) {
		t.Error("plain carved redwood claimed, want fall-through")
	}
	if g.enterRedwood(&plugins.ObjectInteractionEvent{Player: p, ObjectID: carvedRedwoodLowerID, Location: game.Location{X: 1700, Y: 3500, Z: 1}}) {
		t.Error("redwood with no exit claimed, want fall-through")
	}
}

// TestGuildRedwoodDiary pins redwoodChopped: a redwood log
// on woodcutting:success completes "Chop some Redwood logs";
// any other log emits nothing.
func TestGuildRedwoodDiary(t *testing.T) {
	_, g, _, emitted, _ := newTestGuild(t)
	p, _ := guildPlayer("alice", 1600, 3500, 90)

	g.redwoodChopped(&WoodcuttingSuccessEvent{Player: p, LogID: 1511})
	if got := diaryEmits(*emitted); len(got) != 0 {
		t.Fatalf("ordinary log emitted %v, want none", got)
	}
	g.redwoodChopped(&WoodcuttingSuccessEvent{Player: p, LogID: Diary.RedwoodLog})
	got := diaryEmits(*emitted)
	if len(got) != 1 || got[0].Player != p || got[0].Diary != "kourend" || got[0].Task != "chop-some-redwood-logs" {
		t.Errorf("diary emits = %+v, want the redwood task for alice", got)
	}
	g.redwoodChopped("not a success event")
	g.redwoodChopped(nil)
}

// TestGuildBoostRollLog pins the boost reaching the chop
// roll: at a fixed random draw between the level-60 and
// level-67 chances, the same player misses outside the guild
// and hits inside it.
func TestGuildBoostRollLog(t *testing.T) {
	tables := loadFixtureTables(t)
	w, _ := newTestWoodcutting(t, tables)
	normal := treeByName(tables, "normal tree")
	bronze := axeByItem(tables, "bronze_axe")
	chance60 := calculateCutChance(60, normal, bronze)
	chance67 := calculateCutChance(67, normal, bronze)
	if chance67 <= chance60 {
		t.Fatalf("chance67 %v <= chance60 %v; the fixture cannot straddle the boost", chance67, chance60)
	}
	w.randFloat = func() float64 { return (chance60 + chance67) / 2 }

	p, _ := guildPlayer("alice", 3200, 3200, 60)
	if w.rollLog(p, normal, bronze, nil) {
		t.Error("outside the guild: roll hit at the straddle draw, want miss")
	}
	p.SetLocation(game.Location{X: 1600, Y: 3500, Z: 0})
	if !w.rollLog(p, normal, bronze, nil) {
		t.Error("inside the guild: roll missed at the straddle draw, want hit (+7 boost)")
	}
}

// TestGuildGroupBonusExclusion pins the group-bonus guild
// exclusion going live: two choppers on one oak inside the
// guild get no group bonus (the invisible boost replaces
// it), where the same pair outside gets +2.
func TestGuildGroupBonusExclusion(t *testing.T) {
	tables := loadFixtureTables(t)
	objects := newFakeObjects()
	w, _ := newTestWoodcutting(t, tables)
	w.objects = objects
	oak := treeByName(tables, "oak")
	bronze := axeByItem(tables, "bronze_axe")

	chopAt := func(name string, x, y int, obj *game.GameObject) *game.Player {
		p := newTestPlayer(name, x, y)
		setLevel(p, game.SkillWoodcutting, 99)
		p.Inventory().Adds(bronze.ID, 1)
		if !w.startWoodcutting(p, obj, oak) {
			t.Fatalf("startWoodcutting(%s) failed", name)
		}
		return p
	}

	guildOak := game.NewGameObject(oak.ObjectIDs[0], game.Location{X: 1601, Y: 3500, Z: 0}, 10, 0, nil)
	objects.Register(guildOak, true)
	a := chopAt("a", 1600, 3500, guildOak)
	b := chopAt("b", 1600, 3500, guildOak)
	if got := w.groupBonus(a, w.sessions[a]); got != 0 {
		t.Errorf("in-guild pair: bonus = %d, want 0 (guild exclusion)", got)
	}
	if got := w.groupBonus(b, w.sessions[b]); got != 0 {
		t.Errorf("in-guild pair (b): bonus = %d, want 0 (guild exclusion)", got)
	}
}
