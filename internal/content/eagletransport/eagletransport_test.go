package eagletransport

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The ids are the cache ids upstream's
// eagle-transport.test.cjs pins (peak eagles 1487-1489,
// far eagles 1491-1493, boulder 1496, cave/vine locs,
// rope 954, vine varbit 3109, desert varbit 3088, lasso
// seq 2910); the guide-item ids are stand-ins, as
// production resolves them from the cache by gameval
// name.
const (
	testCane  = 10001
	testStick = 10002
)

func testIDs() resolvedIDs {
	ids := unresolvedIDs()
	ids.peakEagle["desert"] = 1487
	ids.peakEagle["jungle"] = 1488
	ids.peakEagle["polar"] = 1489
	ids.farEagle["desert"] = 1491
	ids.farEagle["jungle"] = 1492
	ids.farEagle["polar"] = 1493
	ids.boulder = 1496
	ids.enter["jungle"] = 19753
	ids.exit["jungle"] = 19759
	ids.enter["polar"] = 19762
	ids.exit["polar"] = 19764
	ids.enter["desert"] = 19798
	ids.exit["desert"] = 19791
	ids.vine = 19993
	ids.rope = 954
	ids.guides = []int{testCane, testStick}
	ids.vineVB = 3109
	ids.desertVB = 3088
	ids.lasso = 2910
	return ids
}

type fakeSession struct {
	game.SessionPort
	open     bool
	messages []string
	varbits  map[int]int
	mounts   int
	closed   []int
	scripts  []int
}

func (f *fakeSession) IsOpen() bool             { return f.open }
func (f *fakeSession) SendPacket([]byte)        {}
func (f *fakeSession) SendDestination(int, int) {}
func (f *fakeSession) SendVarp(int, int)        {}
func (f *fakeSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *fakeSession) SendSubInterface(int, int, int) { f.mounts++ }
func (f *fakeSession) CloseSubInterface(uid int) {
	f.closed = append(f.closed, uid)
}
func (f *fakeSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) SendInterfaceRemoval()              {}
func (f *fakeSession) SendInterface(int)                  {}
func (f *fakeSession) SendString(string, int)             {}
func (f *fakeSession) SendChatboxInterface(int)           {}
func (f *fakeSession) SendItemOnInterfaces(int, int, int) {}

type harness struct {
	s         *state
	tasks     *game.TaskManager
	cycle     int64
	questDone bool
	spawned   []*game.NPC
	removed   []*game.NPC
	arrived   []*ArrivedEvent
	diary     []*DiaryTaskEvent
}

func newHarness() *harness {
	h := &harness{cycle: 1000, questDone: true}
	h.tasks = game.NewTaskManager()
	ids := testIDs()
	h.s = &state{
		tasks:    h.tasks,
		idsFixed: &ids,
		trips:    map[*game.Player]*trip{},
		owned:    map[*game.Player][]*game.NPC{},
		home:     map[*game.NPC]string{},
	}
	h.s.cycleFn = func() int64 { return h.cycle }
	h.s.emit = func(name string, payload any) {
		switch name {
		case "quest:is-complete":
			req := payload.(*game.QuestStateRequest)
			req.Answered = true
			req.Complete = h.questDone && req.Key == eaglesPeakQuest
		case "eagle-transport:arrived":
			h.arrived = append(h.arrived, payload.(*ArrivedEvent))
		case "diary:task":
			h.diary = append(h.diary, payload.(*DiaryTaskEvent))
		}
	}
	h.s.spawnNPC = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetOwner(owner)
		h.spawned = append(h.spawned, npc)
		return npc
	}
	h.s.removeNPC = func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		return true
	}
	return h
}

// flush ticks the task manager until scheduled travel
// settles (arrival + the 2-tick fade cleanup).
func (h *harness) flush() {
	for i := 0; i < 10; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

func (h *harness) playerAt(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("eagle", loc)
	p.SetRegistered(true)
	sess := &fakeSession{open: true}
	p.Session = sess
	p.Inventory().SetItem(0, game.NewItem(954, 1))
	return p, sess
}

func npcAt(id int, loc game.Location) *game.NPC {
	return game.NewNPC(id, loc)
}

func TestOwnedEaglesInFarEyrie(t *testing.T) {
	h := newHarness()
	p, _ := h.playerAt(game.Location{X: 3425, Y: 9569, Z: 0})
	h.s.showEagles(p, "desert")
	if len(h.spawned) != 2 {
		t.Fatalf("spawned %d eagles, want 2", len(h.spawned))
	}
	for _, npc := range h.spawned {
		if npc.ContentID() != 1487 || !npc.IsOwnerOnly() || npc.Owner() != p {
			t.Errorf("owned eagle id %d ownerOnly %v owner %v",
				npc.ContentID(), npc.IsOwnerOnly(), npc.Owner())
		}
	}
	if h.spawned[0].Location() != (game.Location{X: 3422, Y: 9568, Z: 0}) ||
		h.spawned[1].Location() != (game.Location{X: 3428, Y: 9565, Z: 0}) {
		t.Errorf("eagle tiles %v %v", h.spawned[0].Location(), h.spawned[1].Location())
	}
	to, key, ok := h.s.destination(h.spawned[0])
	if !ok || to != peakArrive || key != "peak" {
		t.Errorf("owned eagle destination %v %q %v, want Peak", to, key, ok)
	}
	h.s.removeEagles(p)
	if len(h.removed) != 2 {
		t.Errorf("removed %d, want 2", len(h.removed))
	}
	h.questDone = false
	h.s.showEagles(p, "desert")
	if len(h.spawned) != 2 {
		t.Errorf("spawned %d before quest done, want still 2", len(h.spawned))
	}
}

func TestHubFlights(t *testing.T) {
	cases := []struct {
		eagle *game.NPC
		to    game.Location
	}{
		{npcAt(1487, game.Location{X: 2019, Y: 4957, Z: 3}), game.Location{X: 3425, Y: 9569, Z: 0}},
		{npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3}), game.Location{X: 2520, Y: 9325, Z: 0}},
		{npcAt(1489, game.Location{X: 2026, Y: 4963, Z: 3}), game.Location{X: 2724, Y: 10214, Z: 0}},
		{npcAt(1491, game.Location{X: 3422, Y: 9568, Z: 0}), peakArrive},
		{npcAt(1492, game.Location{X: 2516, Y: 9322, Z: 0}), peakArrive},
		{npcAt(1493, game.Location{X: 2727, Y: 10217, Z: 0}), peakArrive},
	}
	for _, c := range cases {
		h := newHarness()
		p, sess := h.playerAt(peakArrive)
		if !h.s.fly(p, c.eagle) {
			t.Fatalf("fly on %d not claimed", c.eagle.ContentID())
		}
		if len(sess.messages) == 0 || sess.messages[len(sess.messages)-1] != lassoText {
			t.Errorf("lasso message %v", sess.messages)
		}
		if !p.MovementQueue().IsMovementBlocked() {
			t.Error("movement not blocked mid-flight")
		}
		h.flush()
		if p.Location() != c.to {
			t.Errorf("landed %v, want %v", p.Location(), c.to)
		}
		if p.MovementQueue().IsMovementBlocked() {
			t.Error("movement still blocked after flight")
		}
		if p.Inventory().GetAmount(954) != 1 {
			t.Error("rope not kept")
		}
	}
	h := newHarness()
	if _, _, ok := h.s.destination(npcAt(1487, game.Location{X: 3200, Y: 3200, Z: 0})); ok {
		t.Error("a Desert eagle elsewhere read as the Peak's")
	}
}

func TestQuestAndRopeGates(t *testing.T) {
	h := newHarness()
	p, _ := h.playerAt(peakArrive)
	eagle := npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3})
	h.questDone = false
	if !h.s.fly(p, eagle) {
		t.Fatal("quest refusal not claimed")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Error("quest refusal message box not shown")
	}
	h.flush()
	if p.Location() != peakArrive {
		t.Error("flew without the quest")
	}

	h.questDone = true
	noRope, sess := h.playerAt(peakArrive)
	noRope.Inventory().SetItem(0, game.NewItem(-1, 0))
	if !h.s.fly(noRope, eagle) {
		t.Fatal("rope refusal not claimed")
	}
	if len(sess.messages) == 0 || sess.messages[len(sess.messages)-1] != noRopeText {
		t.Errorf("no-rope message %v", sess.messages)
	}
	h.flush()
	if noRope.Location() != peakArrive {
		t.Error("flew without a rope")
	}

	// A rope used on the eagle works too; elsewhere not.
	used := &plugins.PluginItemOnNpcEvent{
		Player: p, ItemID: 954,
		Target: npcAt(1489, game.Location{X: 2026, Y: 4963, Z: 3}),
	}
	h.s.ropeOnEagle(used)
	if !used.Handled {
		t.Error("rope on eagle not handled")
	}
	h.flush()
	if p.Location() != (game.Location{X: 2724, Y: 10214, Z: 0}) {
		t.Errorf("rope flight landed %v", p.Location())
	}
	elsewhere := &plugins.PluginItemOnNpcEvent{
		Player: p, ItemID: 954, Target: npcAt(1, game.Location{}),
	}
	h.s.ropeOnEagle(elsewhere)
	if elsewhere.Handled {
		t.Error("rope on other npc handled")
	}
}

func TestSecondClickAndDeathMidFlight(t *testing.T) {
	h := newHarness()
	p, sess := h.playerAt(peakArrive)
	eagle := npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3})
	h.s.fly(p, eagle)
	h.s.fly(p, eagle)
	if len(sess.messages) != 1 {
		t.Errorf("second click messaged: %v", sess.messages)
	}
	// Dying on the way is left to the death: no move, and
	// the death keeps movement blocked.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, false)
	h.flush()
	if p.Location() != peakArrive {
		t.Errorf("dead traveller moved to %v", p.Location())
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Error("death movement block released")
	}
	if h.s.travelling(p) {
		t.Error("trip not cancelled")
	}
}

func TestCancelOnLogoutAndStaleArrival(t *testing.T) {
	h := newHarness()
	p, sess := h.playerAt(peakArrive)
	h.s.travel(p, eyrieByKey("jungle").arrive, flightTicks, nil)
	// Logout cancels: living traveller unblocked, overlay
	// closed, and the stale arrival cannot move them or
	// cancel a new trip.
	h.s.cancelTravel(p)
	if p.MovementQueue().IsMovementBlocked() {
		t.Error("logout kept movement blocked")
	}
	if len(sess.closed) != 1 || sess.closed[0] != overlayUID {
		t.Errorf("overlay closes %v", sess.closed)
	}
	h.s.travel(p, eyrieByKey("desert").arrive, flightTicks, nil)
	h.flush()
	if p.Location() != eyrieByKey("desert").arrive {
		t.Errorf("landed %v, want desert eyrie", p.Location())
	}
}

func TestDisconnectedCannotArrive(t *testing.T) {
	h := newHarness()
	p, sess := h.playerAt(peakArrive)
	h.s.travel(p, eyrieByKey("jungle").arrive, flightTicks, nil)
	sess.open = false
	h.flush()
	if p.Location() != peakArrive {
		t.Errorf("disconnected traveller moved to %v", p.Location())
	}
	if h.s.travelling(p) {
		t.Error("trip not cancelled on disconnect")
	}
}

func TestCaves(t *testing.T) {
	cases := []struct {
		enter, exit     int
		inside, outside game.Location
	}{
		{19798, 19791, game.Location{X: 3420, Y: 9562, Z: 0}, game.Location{X: 3405, Y: 3159, Z: 0}},
		{19753, 19759, game.Location{X: 2525, Y: 9324, Z: 0}, game.Location{X: 2513, Y: 2926, Z: 0}},
		{19762, 19764, game.Location{X: 2708, Y: 10206, Z: 0}, game.Location{X: 2744, Y: 3830, Z: 1}},
	}
	for _, c := range cases {
		h := newHarness()
		p, _ := h.playerAt(peakArrive)
		if !h.s.enterCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: c.enter}) {
			t.Fatalf("enter %d not claimed", c.enter)
		}
		h.flush()
		if p.Location() != c.inside {
			t.Errorf("cave in landed %v, want %v", p.Location(), c.inside)
		}
		if !h.s.exitCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: c.exit}) {
			t.Fatalf("exit %d not claimed", c.exit)
		}
		h.flush()
		if p.Location() != c.outside {
			t.Errorf("cave out landed %v, want %v", p.Location(), c.outside)
		}
	}
	h := newHarness()
	p, _ := h.playerAt(peakArrive)
	if h.s.enterCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 1}) {
		t.Error("other cave claimed")
	}
}

func TestVineGrowth(t *testing.T) {
	h := newHarness()
	p, sess := h.playerAt(game.Location{X: 2513, Y: 2926, Z: 0})
	climb := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 19993}
	if !h.s.climbVine(climb) {
		t.Fatal("climb not claimed")
	}
	if sess.messages[len(sess.messages)-1] != vineNotReadyText {
		t.Errorf("climb refusal %v", sess.messages)
	}
	p.Inventory().SetItem(1, game.NewItem(testCane, 1))
	use := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 19993, ItemID: testCane}
	h.s.guideVine(use)
	if !use.Handled {
		t.Fatal("guide not handled")
	}
	if p.Inventory().GetAmount(testCane) != 0 {
		t.Error("cane not stuck in the ground")
	}
	if sess.varbits[3109] != 1 {
		t.Errorf("vine varbit %d, want 1 guided", sess.varbits[3109])
	}
	again := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 19993, ItemID: testStick}
	h.s.guideVine(again)
	if sess.messages[len(sess.messages)-1] != vineAlreadyText {
		t.Errorf("already-guided message %v", sess.messages)
	}
	h.cycle += vineGrowingTicks
	h.s.tendVine(p)
	if sess.varbits[3109] != 2 {
		t.Errorf("vine varbit %d, want 2 growing", sess.varbits[3109])
	}
	// Banked as it goes.
	h.cycle += 60
	h.s.tendVine(p)
	state, _ := vineState(p)
	if grown, _ := attrNumber(state["grown"]); grown < vineGrowingTicks+50 {
		t.Errorf("banked grown %d", grown)
	}
	// Logout banks; no growth while logged out.
	h.cycle += 1000
	h.s.vineLogout(p)
	h.cycle += 100000
	h.s.vineLogin(p)
	if h.s.vineStage(p) != 2 {
		t.Errorf("stage %d after relogin, want 2", h.s.vineStage(p))
	}
	h.cycle += vineTallTicks
	h.s.tendVine(p)
	if sess.varbits[3109] != 3 {
		t.Errorf("vine varbit %d, want 3 tall", sess.varbits[3109])
	}
	if sess.messages[len(sess.messages)-1] != vineGrownText {
		t.Errorf("grown message %v", sess.messages)
	}
	said := len(sess.messages)
	h.s.tendVine(p)
	if len(sess.messages) != said {
		t.Error("grown line said twice")
	}
	h.s.climbVine(climb)
	h.flush()
	if p.Location() != (game.Location{X: 2525, Y: 9324, Z: 0}) {
		t.Errorf("vine climb landed %v", p.Location())
	}
}

func TestVineGuideBeforeQuest(t *testing.T) {
	h := newHarness()
	h.questDone = false
	p, _ := h.playerAt(game.Location{X: 2513, Y: 2926, Z: 0})
	p.Inventory().SetItem(1, game.NewItem(testStick, 1))
	use := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 19993, ItemID: testStick}
	h.s.guideVine(use)
	if !use.Handled {
		t.Fatal("guide not claimed before quest")
	}
	if p.Inventory().GetAmount(testStick) != 1 {
		t.Error("item consumed before quest complete")
	}
	if _, ok := vineState(p); ok {
		t.Error("growth saved before quest complete")
	}
}

func TestBoulder(t *testing.T) {
	h := newHarness()
	push := func(p *game.Player, id int) bool {
		return h.s.pushBoulder(&plugins.NpcInteractionEvent{Player: p, NpcID: id})
	}
	weak, weakSess := h.playerAt(boulderSouth)
	weak.Skills().SetCurrentLevel(game.SkillStrength, 44, false)
	if !push(weak, 1496) {
		t.Fatal("weak push not claimed")
	}
	if weakSess.messages[len(weakSess.messages)-1] != boulderWeakText {
		t.Errorf("weak message %v", weakSess.messages)
	}
	h.flush()
	if weak.Location() != boulderSouth {
		t.Error("weak player squeezed past")
	}

	p, sess := h.playerAt(boulderSouth)
	p.Skills().SetCurrentLevel(game.SkillStrength, 45, false)
	push(p, 1496)
	h.flush()
	if p.Location() != boulderNorth {
		t.Errorf("push landed %v, want north", p.Location())
	}
	if sess.varbits[3088] != 1 {
		t.Errorf("desert varbit %d, want 1", sess.varbits[3088])
	}
	if p.GetAttribute(desertAttribute) != true {
		t.Error("unblocked attribute not set")
	}
	push(p, 1496)
	h.flush()
	if p.Location() != boulderSouth {
		t.Errorf("push back landed %v, want south", p.Location())
	}
	if push(p, 1) {
		t.Error("other npc claimed as boulder")
	}
	// Login resends the unblocked varbit.
	sess.varbits[3088] = 0
	h.s.vineLogin(p)
	if sess.varbits[3088] != 1 {
		t.Errorf("login desert varbit %d, want 1", sess.varbits[3088])
	}
}

type fakeRegionSource struct{ ids []int }

func (f fakeRegionSource) RegionIDs() []int { return f.ids }
func (f fakeRegionSource) RegionData(int) ([]byte, []byte, bool) {
	return nil, nil, false
}

func TestBoulderClipping(t *testing.T) {
	h := newHarness()
	source := fakeRegionSource{ids: []int{game.RegionIDForTile(3419, 9564)}}
	regions := game.NewRegionManager(source, nil, false)
	h.s.regions = regions
	h.s.clipBoulder()
	for _, tile := range boulderTiles {
		if clip := regions.GetClipping(tile[0], tile[1], 0); clip&game.ClipBlockedTile == 0 {
			t.Errorf("tile %v clip %d, want blocked", tile, clip)
		}
	}
}

func TestArrivalEvents(t *testing.T) {
	for _, c := range []struct {
		eagle  *game.NPC
		eyrie  string
		desert bool
	}{
		{npcAt(1487, game.Location{X: 2019, Y: 4957, Z: 3}), "desert", true},
		{npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3}), "jungle", false},
	} {
		h := newHarness()
		p, _ := h.playerAt(peakArrive)
		h.s.fly(p, c.eagle)
		if len(h.arrived) != 0 || len(h.diary) != 0 {
			t.Error("starting a flight awarded something")
		}
		h.flush()
		if len(h.arrived) != 1 || h.arrived[0].Eyrie != c.eyrie ||
			h.arrived[0].Player != p || h.arrived[0].To != p.Location() {
			t.Errorf("arrived events %+v", h.arrived)
		}
		if c.desert {
			if len(h.diary) != 1 || h.diary[0].Diary != "desert" ||
				h.diary[0].Task != "travel-to-the-desert-via-eagle" {
				t.Errorf("diary events %+v", h.diary)
			}
		} else if len(h.diary) != 0 {
			t.Errorf("diary events %+v, want none", h.diary)
		}
	}
}

func TestUnresolvedIDsFailClosed(t *testing.T) {
	h := newHarness()
	ids := unresolvedIDs()
	h.s.idsFixed = &ids
	p, _ := h.playerAt(peakArrive)
	if h.s.fly(p, npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3})) {
		t.Error("flight claimed with unresolved ids")
	}
	if h.s.enterCave(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 19798}) {
		t.Error("cave claimed with unresolved ids")
	}
	h.s.showEagles(p, "desert")
	if len(h.spawned) != 0 {
		t.Error("eagles spawned with unresolved ids")
	}
}
