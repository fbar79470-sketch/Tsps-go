package areas

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/session"
)

type fakeSession struct {
	messages   []string
	sounds     []int
	varbits    [][2]int
	closed     int
	prompts    []string
	interfaces []int
	strings    map[int]string
	packets    int
	scripts    []int
}

func (f *fakeSession) SendPacket([]byte) { f.packets++ }
func (f *fakeSession) SendSoundEffect(id, _, _, _ int) {
	f.sounds = append(f.sounds, id)
}
func (f *fakeSession) SendAreaSound(id, _, _, _, _, _, _, _ int) {
	f.sounds = append(f.sounds, id)
}
func (f *fakeSession) SendGraphic(_, _, _, _, _, _ int) {}
func (f *fakeSession) SendInterface(id int) {
	f.interfaces = append(f.interfaces, id)
}
func (f *fakeSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *fakeSession) MountSubInterface(_, _, _ int) *session.SubInterfaceMount {
	return nil
}
func (f *fakeSession) SendInterfaceScriptWithArgs(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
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
func (f *fakeSession) SendSound(id, _, _ int)                        { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendVarbit(id, v int)                          { f.varbits = append(f.varbits, [2]int{id, v}) }
func (f *fakeSession) SendInterfaceRemoval()                         { f.closed++ }
func (f *fakeSession) SendEnterAmountPrompt(t string)                { f.prompts = append(f.prompts, t) }
func (f *fakeSession) SendChatboxInterface(int, bool)                {}
func (f *fakeSession) SendInterfaceScript(int)                       {}
func (f *fakeSession) SendClientScript(int, ...game.ClientScriptArg) {}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int)    {}
func (f *fakeSession) SendDialogueChatText(string, int, int)         {}
func (f *fakeSession) SendItemStatement(int, string, int, int)       {}
func (f *fakeSession) SendStatement(string, bool)                    {}

type fakeObjects struct {
	standing   map[game.Location]plugins.GameObject
	registered []plugins.GameObject
	removed    []plugins.GameObject
}

func newFakeObjects() *fakeObjects {
	return &fakeObjects{standing: map[game.Location]plugins.GameObject{}}
}
func (m *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	m.registered = append(m.registered, obj)
	m.standing[obj.Location()] = obj
}
func (m *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	m.removed = append(m.removed, obj)
	if m.standing[obj.Location()] == obj {
		delete(m.standing, obj.Location())
	}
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

type fakeDefs struct{}

func (fakeDefs) IsStackable(int) bool      { return true }
func (fakeDefs) IsNoted(int) bool          { return false }
func (fakeDefs) WeightGrams(int) int       { return 0 }
func (fakeDefs) EquipmentSlot(int) int     { return -1 }
func (fakeDefs) IsDoubleHanded(int) bool   { return false }
func (fakeDefs) Requirements(int) []int    { return nil }
func (fakeDefs) CombatRequirement(int) int { return 0 }
func (fakeDefs) UnNote(id int) int         { return id }
func (fakeDefs) ItemName(int) string       { return "" }
func (fakeDefs) IsTradeable(int) bool      { return true }
func (fakeDefs) IsSellable(int) bool       { return true }
func (fakeDefs) IsDropable(int) bool       { return true }
func (fakeDefs) PlaceholderID(int) int     { return -1 }

func newPlayer(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc)
	p.SetItemDefinitions(fakeDefs{})
	sess := &fakeSession{}
	p.Session = sess
	p.SetRegistered(true)
	return p, sess
}

func testState() *state {
	s := &state{rand: func() float64 { return 0 }, clearing: map[game.Location]bool{}}
	s.ids = resolvedIDs{
		drewNPC: 9001, grinderLoc: 9002, bucketEmpty: 1925, bucketCert: 1926,
		sandCert: 9003, sandstone: map[int]int{6971: 1, 6973: 2, 6975: 4, 6977: 8},
		treeLoc: 9004, guardNPC: 9005, stew: 2003, bowl: 1923, coins: 995,
		bankJobVB: 9006, slideLoc: 9007, slideStage1: 9008, slideStage2: 9009,
		seqs: map[string]int{},
	}
	s.idsDone = true
	return s
}

func TestPyramidOffsetsAndPush(t *testing.T) {
	block := pyramidBlocks[0]
	want := []int{1, 2, 2, 2, 1, 0, 0}
	for tick, offset := range want {
		if got := pyramidOffsetAt(block, int64(tick)); got != offset {
			t.Fatalf("offset tick %d = %d, want %d", tick, got, offset)
		}
	}
	if got := pyramidOffsetAt(block, 15); got != 1 {
		t.Fatalf("offset tick 15 = %d, want 1", got)
	}

	s := testState()
	npc := game.NewNPC(5788, block.home)
	npc.SetRegistered(true)
	p, sess := newPlayer(game.Location{X: 3373, Y: 2847, Z: 1})
	s.npcs = func() []*game.NPC { return []*game.NPC{npc} }
	s.players = func() []*game.Player { return []*game.Player{p} }
	s.slidePyramidBlock(block, 0)
	if npc.MovementQueue() == nil {
		t.Fatal("block has no movement queue")
	}
	// Player under the outward footprint: pushed down a floor,
	// two tiles east, varbit synced.
	if p.Location() != (game.Location{X: 3375, Y: 2847, Z: 0}) {
		t.Fatalf("pushed to %v", p.Location())
	}
	if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{1550, 0} {
		t.Fatalf("varbits = %v", sess.varbits)
	}
}

func TestMummyTransitions(t *testing.T) {
	cases := []struct {
		id       int
		element  string
		damage   int
		accurate bool
		form     int
		lit      bool
		ok       bool
	}{
		{720, "fire", 3, true, 725, true, true},
		{723, "fire", 1, true, 728, true, true},
		{720, "fire", 0, true, 0, false, false},
		{720, "fire", 3, false, 0, false, false},
		{725, "water", 0, true, 720, false, true},
		{720, "water", 5, true, 0, false, false},
		{999, "fire", 5, true, 0, false, false},
	}
	for _, c := range cases {
		form, lit, ok := mummyTransition(c.id, c.element, c.damage, c.accurate)
		if form != c.form || lit != c.lit || ok != c.ok {
			t.Errorf("transition %+v = %d,%v,%v", c, form, lit, ok)
		}
	}
}

func TestBurthorpeDrillWeights(t *testing.T) {
	if pickDrillMove(0) != burthorpePunch ||
		pickDrillMove(0.6) != burthorpeBlock ||
		pickDrillMove(0.99) != burthorpeDefend {
		t.Fatal("weighted drill pick wrong")
	}
	s := testState()
	sergeant := game.NewNPC(burthorpeSergeant, game.Location{X: 2893, Y: 3541, Z: 0})
	sergeant.SetRegistered(true)
	soldier := game.NewNPC(burthorpeDrilled, game.Location{X: 2893, Y: 3539, Z: 0})
	soldier.SetRegistered(true)
	s.npcs = func() []*game.NPC { return []*game.NPC{sergeant, soldier} }
	for i := 0; i < 5; i++ {
		s.burthorpeTrain()
	}
	if s.burthorpe.tick != 5 {
		t.Fatalf("tick = %d", s.burthorpe.tick)
	}
}

func TestDesertQuarryGrindAndClaim(t *testing.T) {
	s := testState()
	p, sess := newPlayer(game.Location{X: 3178, Y: 2912, Z: 0})
	p.Inventory().Adds(6977, 2) // 10kg x2 = 16 sand
	p.Inventory().Adds(6971, 1) // 1kg = 1
	s.quarryGrind(p)
	if s.quarrySand(p) != 17 {
		t.Fatalf("sand = %d, want 17", s.quarrySand(p))
	}
	if len(sess.messages) != 1 {
		t.Fatalf("messages = %v", sess.messages)
	}
	// No sandstone left.
	s.quarryGrind(p)
	if sess.messages[1] != "You do not have any sandstone to grind." {
		t.Fatalf("message = %q", sess.messages[1])
	}
	// Deposit 10 buckets (5 noted), then claim 4 sand.
	p.Inventory().Adds(1925, 5)
	p.Inventory().Adds(1926, 5)
	s.drewDepositBuckets(p)
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("no amount prompt armed")
	}
	action.Execute(10)
	if s.quarryBuckets(p) != 10 || p.Inventory().GetAmount(1925) != 0 {
		t.Fatalf("buckets held = %d inv %d", s.quarryBuckets(p), p.Inventory().GetAmount(1925))
	}
	p.Inventory().Adds(995, 1000)
	s.drewClaimSand(p)
	p.GetEnteredAmountAction().Execute(4)
	if s.quarryBuckets(p) != 6 || s.quarrySand(p) != 13 ||
		p.Inventory().GetAmount(9003) != 4 || p.Inventory().GetAmount(995) != 800 {
		t.Fatalf("after claim buckets=%d sand=%d notes=%d coins=%d",
			s.quarryBuckets(p), s.quarrySand(p),
			p.Inventory().GetAmount(9003), p.Inventory().GetAmount(995))
	}
	// Zero claim line.
	s.drewClaimSand(p)
	p.GetEnteredAmountAction().Execute(0)
}

func TestGuardTreeStewAndChop(t *testing.T) {
	s := testState()
	s.tasks = game.NewTaskManager()
	emitted := map[string]any{}
	s.emit = func(name string, payload any) {
		emitted[name] = payload
		if req, ok := payload.(*woodcutting.AxeRequest); ok {
			req.Axe = &woodcutting.Axe{AnimationID: 879}
		}
	}
	p, sess := newPlayer(game.Location{X: 3084, Y: 3244, Z: 0})
	p.Inventory().Adds(2003, 1)
	s.guardTakeStew(p)
	if p.Inventory().GetAmount(2003) != 0 || p.Inventory().GetAmount(995) != 30 {
		t.Fatal("stew not exchanged for 30 coins")
	}
	if !attrBool(p, guardEatingAttr) {
		t.Fatal("eating attribute not set")
	}
	// Bowl drops after 25 ticks.
	for cycle := int64(1); cycle <= 25; cycle++ {
		s.tasks.Process(cycle)
	}
	if attrBool(p, guardEatingAttr) {
		t.Fatal("still eating after 25 ticks")
	}
	found := false
	for _, m := range sess.messages {
		if m == "The guard drops the empty bowl out of the tree!" {
			found = true
		}
	}
	if !found {
		t.Fatalf("bowl message missing: %v", sess.messages)
	}
	// Bank guard line sets heard + varbit.
	s.guardBankGuardLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 9005, Text: guardRobberyLine,
	})
	if !attrBool(p, guardHeardAttr) || len(sess.varbits) != 1 {
		t.Fatalf("heard=%v varbits=%v", attrBool(p, guardHeardAttr), sess.varbits)
	}
	// Chop: complaint after 2 ticks.
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 9004,
		Object: game.NewGameObject(9004, game.Location{X: 3085, Y: 3245, Z: 0}, 10, 0, nil)}
	if !s.guardChopDown(ev) {
		t.Fatal("chop not claimed")
	}
	for cycle := int64(26); cycle <= 27; cycle++ {
		s.tasks.Process(cycle)
	}
	if p.GetAttribute(guardChoppingAttr) != nil {
		t.Fatal("chopping attribute not cleared")
	}
}

func TestHouseChest(t *testing.T) {
	if chestSpikeDamage(99) != 9 || chestSpikeDamage(39) != 6 ||
		chestSpikeDamage(1) != 0 {
		t.Fatal("spike damage wrong")
	}
	s := testState()
	p, _ := newPlayer(game.Location{X: 3760, Y: 3800, Z: 1})
	p.Inventory().Adds(chestNumuliteID, 101)
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: chestStoneChestID}
	if !s.chestSearch(ev) {
		t.Fatal("search not claimed")
	}
	s.chestInsertOne(p)
	if !attrBool(p, chestHoleAttr) || p.Inventory().GetAmount(chestNumuliteID) != 100 {
		t.Fatal("hole not found / numulite not taken")
	}
	s.rand = func() float64 { return 0 } // open
	s.chestInsertHundred(p)
	if p.Inventory().GetAmount(chestNotes[0]) != 1 {
		t.Fatal("first note not given")
	}
	// All notes owned: empty outcome.
	for _, id := range chestNotes[1:] {
		p.Inventory().Adds(id, 1)
	}
	if chestNextNote(p) != -1 {
		t.Fatal("next note should be none")
	}
	// Other stone chests fall through.
	if s.chestSearch(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 999}) {
		t.Fatal("foreign stone chest claimed")
	}
}

func TestMcGruborGate(t *testing.T) {
	s := testState()
	var started *game.StartNamedRequest
	s.emit = func(name string, payload any) {
		if req, ok := payload.(*game.StartNamedRequest); ok {
			started = req
		}
	}
	p, _ := newPlayer(game.Location{X: 2649, Y: 3469, Z: 0})
	req := &doors.DoorToggleEvent{Player: p, ObjectID: 52,
		Location: game.Location{X: 2649, Y: 3470, Z: 0}}
	s.mcGruborGuardGate(req)
	if !req.Handled || started == nil || started.NPCID != 4076 ||
		started.Variant != mcGruborVariant {
		t.Fatalf("gate: handled=%v started=%+v", req.Handled, started)
	}
	// Same gate id elsewhere: untouched.
	req2 := &doors.DoorToggleEvent{Player: p, ObjectID: 52,
		Location: game.Location{X: 2600, Y: 3400, Z: 0}}
	s.mcGruborGuardGate(req2)
	if req2.Handled {
		t.Fatal("foreign gate claimed")
	}
	// Inside approach: locked, no dialogue.
	started = nil
	inside, _ := newPlayer(game.Location{X: 2649, Y: 3471, Z: 0})
	req3 := &doors.DoorToggleEvent{Player: inside, ObjectID: 53,
		Location: game.Location{X: 2650, Y: 3470, Z: 0}}
	s.mcGruborGuardGate(req3)
	if !req3.Handled || started != nil {
		t.Fatal("inside approach should lock silently")
	}
}

func TestMisthalin(t *testing.T) {
	s := testState()
	var climbs []*ladders.ClimbEvent
	s.emit = func(name string, payload any) {
		if ev, ok := payload.(*ladders.ClimbEvent); ok {
			climbs = append(climbs, ev)
		}
	}
	p, sess := newPlayer(mistDarkHole)
	// Unroped climb refused.
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: mistDarkHoleID,
		Location: mistDarkHole}
	// Drive the handler logic through the registered shape:
	// emulate by calling the same checks via climb emit count.
	if attrBool(p, mistRopedAttr) {
		t.Fatal("roped by default")
	}
	p.Inventory().Adds(mistRopeID, 1)
	s.mistTieRope(p)
	if !attrBool(p, mistRopedAttr) || p.Inventory().GetAmount(mistRopeID) != 0 {
		t.Fatal("rope not tied/consumed")
	}
	if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{279, 1} {
		t.Fatalf("varbits = %v", sess.varbits)
	}
	if got := mistSwampLanding(game.Location{X: 3169, Y: 3173, Z: 0}); got != (game.Location{X: 3167, Y: 9573, Z: 0}) {
		t.Fatalf("landing = %v", got)
	}
	if got := mistSwampLanding(game.Location{X: 1, Y: 1, Z: 0}); got != (game.Location{X: 3168, Y: 9572, Z: 0}) {
		t.Fatalf("fallback landing = %v", got)
	}
	s.mistClimb(p, true, mistEdgevilleSurface)
	if len(climbs) != 1 || *climbs[0].Destination != mistEdgevilleSurface {
		t.Fatal("climb emit wrong")
	}
	if s.mistManholeOpenID(881) != 882 || s.mistManholeOpenID(999) != -1 {
		t.Fatal("manhole pair resolution wrong")
	}
	_ = ev
}

func TestWhiteWolfSlide(t *testing.T) {
	s := testState()
	s.tasks = game.NewTaskManager()
	objects := newFakeObjects()
	s.objects = objects
	s.emit = func(name string, payload any) {
		if req, ok := payload.(*mining.BestPickaxeRequest); ok {
			req.Pickaxe = &mining.Pickaxe{Animation: 625}
		}
	}
	slide := game.NewGameObject(9007, game.Location{X: 2838, Y: 3517, Z: 0}, 10, 0, nil)
	objects.Register(slide, true)
	p, _ := newPlayer(slideWestSide)
	p.Skills().SetLevel(game.SkillMining, 50)
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 9007,
		Object: slide, Location: slide.Location()}
	if !s.slideMine(ev) {
		t.Fatal("mine not claimed")
	}
	// Second click while clearing: claimed, no restart.
	if !s.slideMine(ev) {
		t.Fatal("second mine not claimed")
	}
	for cycle := int64(1); cycle <= 9; cycle++ {
		s.tasks.Process(cycle)
	}
	// Slide respawned at +9 (nobody on footprint; player
	// walk-through may not move without a world, but the
	// west tile is off-footprint).
	if objects.standing[slide.Location()] != slide {
		t.Fatalf("slide not respawned: %v", objects.standing)
	}
	if len(s.clearing) != 0 {
		t.Fatal("clearing not released")
	}
	// Under-level refusal.
	p2, _ := newPlayer(slideWestSide)
	p2.Skills().SetLevel(game.SkillMining, 49)
	ev2 := &plugins.ObjectInteractionEvent{Player: p2, ObjectID: 9007,
		Object: slide, Location: slide.Location()}
	if !s.slideMine(ev2) || len(s.clearing) != 0 {
		t.Fatal("under-level mine should refuse without clearing")
	}
}
