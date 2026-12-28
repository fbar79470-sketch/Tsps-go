package dwarfcannon

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	game.SessionPort
	messages    []string
	varps       map[int]int
	varbits     map[int]int
	sounds      []int
	objectAnims []int
	packets     [][]byte
}

func newFakeSession() *fakeSession {
	return &fakeSession{varps: map[int]int{}, varbits: map[int]int{}}
}
func (s *fakeSession) SendGameMessage(m string) { s.messages = append(s.messages, m) }
func (s *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	s.messages = append(s.messages, m)
}
func (s *fakeSession) SendVarp(id, v int)     { s.varps[id] = v }
func (s *fakeSession) SendVarbit(id, v int)   { s.varbits[id] = v }
func (s *fakeSession) GetVarbit(id int) int   { return s.varbits[id] }
func (s *fakeSession) SendSound(id, _, _ int) { s.sounds = append(s.sounds, id) }
func (s *fakeSession) SendObjectAnimation(_, _, _, _, _, _, anim int) {
	s.objectAnims = append(s.objectAnims, anim)
}
func (s *fakeSession) SendPacket(p []byte)              { s.packets = append(s.packets, p) }
func (s *fakeSession) SendDestination(_, _ int)         {}
func (s *fakeSession) SendInterfaceRemoval()            {}
func (s *fakeSession) SendGraphic(_, _, _, _, _, _ int) {}
func (s *fakeSession) SendProjectile(_, _ game.Location, _, _, _ int, _, _ float64, _, _, _, _, _ int) {
}
func (s *fakeSession) SendItems(_, _ int, _ []struct {
	uid, itemID, amount int
}) {
}
func (s *fakeSession) hasMessage(m string) bool {
	for _, got := range s.messages {
		if got == m {
			return true
		}
	}
	return false
}

type fakeObjects struct {
	locs map[game.Location]*game.GameObject
}

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	if go_, ok := obj.(*game.GameObject); ok {
		f.locs[obj.Location()] = go_
	}
}
func (f *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	if f.locs[obj.Location()] == obj {
		delete(f.locs, obj.Location())
	}
}
func (f *fakeObjects) At(loc game.Location) *game.GameObject { return f.locs[loc] }

type fakeClipping struct{ solid game.Location }

func (f fakeClipping) GetClipping(x, y, z int) int32 {
	if x == f.solid.X && y == f.solid.Y && z == f.solid.Z {
		return game.BlockedMask
	}
	return 0
}
func (f fakeClipping) Blocked(loc game.Location) bool { return loc == f.solid }

type testDefs struct{}

func (testDefs) IsStackable(id int) bool {
	return id == steelBallItem || id == graniteBallItem || id == coinsItem
}
func (testDefs) IsNoted(int) bool          { return false }
func (testDefs) WeightGrams(int) int       { return 0 }
func (testDefs) EquipmentSlot(int) int     { return -1 }
func (testDefs) IsDoubleHanded(int) bool   { return false }
func (testDefs) Requirements(int) []int    { return nil }
func (testDefs) CombatRequirement(int) int { return 0 }
func (testDefs) IsTradeable(int) bool      { return true }
func (testDefs) IsSellable(int) bool       { return true }
func (testDefs) IsDropable(int) bool       { return true }
func (testDefs) UnNote(id int) int         { return id }
func (testDefs) Note(int) int              { return -1 }
func (testDefs) Name(int) string           { return "" }
func (testDefs) PlaceholderID(int) int     { return -1 }

type harness struct {
	s       *shared
	tasks   *game.TaskManager
	cycle   int64
	objects *fakeObjects
	players []*game.Player
	npcs    []*game.NPC
	events  []string
	caTier  string
	quest   int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		tasks:   game.NewTaskManager(),
		objects: &fakeObjects{locs: map[game.Location]*game.GameObject{}},
	}
	h.s = &shared{
		cannons:   map[string]*cannon{},
		randFloat: func() float64 { return 0.5 },
		emit: func(name string, payload any) {
			h.events = append(h.events, name)
			switch req := payload.(type) {
			case *caTierRequest:
				if req.Tier == h.caTier {
					req.Unlocked = true
				}
			case *game.QuestStageRequest:
				req.Stage = h.quest
				req.Answered = true
			}
		},
	}
	oldTasks, oldCycle, oldPlayers, oldNPCs := seamTasks, seamCycle, seamPlayers, seamNPCs
	oldRegions, oldBoat, oldInfo, oldObjects := seamRegions, seamBoat, seamNPCInfo, seamObjects
	seamTasks = h.tasks
	seamCycle = func() int64 { return h.cycle }
	seamPlayers = func() []*game.Player { return h.players }
	seamNPCs = func() []*game.NPC { return h.npcs }
	seamRegions, seamBoat = nil, nil
	seamObjects = h.objects
	seamNPCInfo = func(id int, _ *game.Player) (string, []string) {
		if id == 999 {
			return "Sand crab", []string{"Attack"}
		}
		return "Goblin", []string{"Attack"}
	}
	t.Cleanup(func() {
		seamTasks, seamCycle, seamPlayers, seamNPCs = oldTasks, oldCycle, oldPlayers, oldNPCs
		seamRegions, seamBoat, seamNPCInfo, seamObjects = oldRegions, oldBoat, oldInfo, oldObjects
	})
	return h
}

func (h *harness) tick() {
	h.cycle++
	h.tasks.Process(h.cycle)
}

func (h *harness) player(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetRegistered(true)
	p.SetItemDefinitions(testDefs{})
	sess := newFakeSession()
	p.Session = sess
	h.players = append(h.players, p)
	return p, sess
}

func giveParts(p *game.Player, k *kind) {
	for _, part := range k.parts {
		p.Inventory().Adds(part, 1)
	}
}

// setUpWhole drives a full setup at loc with balls.
func (h *harness) setUpWhole(t *testing.T, p *game.Player, k *kind, balls int) *cannon {
	t.Helper()
	giveParts(p, k)
	if balls > 0 {
		p.Inventory().Adds(steelBallItem, balls)
	}
	if !h.s.setUp(p, k.parts[0]) {
		t.Fatal("setUp not claimed")
	}
	for i := 0; i < 12; i++ {
		h.tick()
	}
	c := h.s.cannonOf(p)
	if c == nil || c.stage != 4 {
		t.Fatalf("cannon not whole: %+v", c)
	}
	return c
}

var centre = game.Location{X: 3260, Y: 3260, Z: 0}

// TestCannonSetupSequence mirrors the captured setup:
// busy, base at tick 2, run-off south, stand/barrels/
// furnace, auto-load, vars.
func TestCannonSetupSequence(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("setup", centre)
	giveParts(p, kinds["plain"])
	p.Inventory().Adds(steelBallItem, 100)
	h.s.setUp(p, 6)
	if sess.varbits[varbitBusy] != 1 {
		t.Fatal("busy varbit not set")
	}
	h.tick()
	if h.s.cannonOf(p) != nil {
		t.Fatal("base landed early")
	}
	h.tick() // base
	c := h.s.cannonOf(p)
	if c == nil || c.stage != 1 {
		t.Fatalf("after base: %+v", c)
	}
	if p.Location() != (game.Location{X: 3259, Y: 3258, Z: 0}) {
		t.Fatalf("run-off tile = %v, want south of SW", p.Location())
	}
	if obj := h.objects.At(c.sw); obj == nil || obj.ID() != 7 {
		t.Fatalf("base loc = %+v", obj)
	}
	h.tick()
	h.tick() // stand
	if c.stage != 2 || h.objects.At(c.sw).ID() != 8 {
		t.Fatalf("stand: stage %d loc %d", c.stage, h.objects.At(c.sw).ID())
	}
	h.tick()
	h.tick()
	h.tick() // barrels
	if c.stage != 3 || h.objects.At(c.sw).ID() != 9 {
		t.Fatalf("barrels: stage %d", c.stage)
	}
	h.tick()
	h.tick()
	h.tick() // furnace
	if c.stage != 4 || h.objects.At(c.sw).ID() != 6 {
		t.Fatalf("furnace: stage %d loc %d", c.stage, h.objects.At(c.sw).ID())
	}
	h.tick() // auto-load
	if c.balls() != 30 || p.Inventory().GetAmount(steelBallItem) != 70 {
		t.Fatalf("loaded %d, inventory %d", c.balls(),
			p.Inventory().GetAmount(steelBallItem))
	}
	for _, msg := range partMessages {
		if !sess.hasMessage(msg) {
			t.Fatalf("missing %q in %v", msg, sess.messages)
		}
	}
	if !sess.hasMessage("You load the cannon with 30 cannonballs.") {
		t.Fatal("load message missing")
	}
	if sess.varbits[varbitWorld] != 45 || sess.varps[varpStage] != 4 ||
		sess.varps[varpBalls] != 30 ||
		sess.varps[varpOwned] != packCoord(c.sw) {
		t.Fatalf("vars: world %d stage %d balls %d owned %d",
			sess.varbits[varbitWorld], sess.varps[varpStage],
			sess.varps[varpBalls], sess.varps[varpOwned])
	}
	setUpEvent := false
	for _, e := range h.events {
		if e == "dwarf-cannon:set-up" {
			setUpEvent = true
		}
	}
	if !setUpEvent {
		t.Fatal("set-up event not emitted")
	}
	// A second cannon is refused.
	giveParts(p, kinds["plain"])
	h.s.setUp(p, 6)
	if !sess.hasMessage(msgOneOnly) {
		t.Fatal("second cannon not refused")
	}
}

// TestCannonSetupRefusals: mixed parts, restriction,
// obstruction.
func TestCannonSetupRefusals(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("refuse", centre)
	p.Inventory().Adds(6, 1)
	p.Inventory().Adds(26522, 1) // ornament stand, mixed
	p.Inventory().Adds(10, 1)
	p.Inventory().Adds(12, 1)
	h.s.setUp(p, 6)
	if !sess.hasMessage(msgParts) {
		t.Fatal("mixed parts not refused")
	}
	// Grand Exchange restriction.
	ge, geSess := h.player("ge", game.Location{X: 3165, Y: 3490, Z: 0})
	giveParts(ge, kinds["plain"])
	h.s.setUp(ge, 6)
	if !geSess.hasMessage("The Grand Exchange staff prefer not to have heavy artillery operated around their premises.") {
		t.Fatalf("GE restriction: %v", geSess.messages)
	}
	// Obstructed footprint (region seam with a solid tile).
	seamRegions = fakeClipping{solid: centre}
	h.s.setUp(p, 6) // still mixed parts first
	p.Inventory().Delete(26522, 1)
	p.Inventory().Adds(8, 1)
	h.s.setUp(p, 6)
	if !sess.hasMessage(msgSpace) {
		t.Fatalf("obstruction: %v", sess.messages)
	}
}

// TestCannonFiring: flag next tick, shoot north, ball
// consumed, hit lands, Ranged XP, rotation, out of ammo.
func TestCannonFiring(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("fire", centre)
	c := h.setUpWhole(t, p, kinds["plain"], 30)
	npc := game.NewNPC(1, centre.Transform(0, 2))
	npc.SetRegistered(true)
	npc.Hitpoints = 100
	h.npcs = append(h.npcs, npc)
	h.s.rollAccuracy = func(*game.Player, *game.NPC, game.CombatType) bool { return true }
	h.s.randFloat = func() float64 { return 0.5 } // 15 of 0..30
	h.s.fire(p, c.sw)
	h.tick() // flag
	if sess.varps[varpFiring] != firingFlag {
		t.Fatalf("firing flag = %d", sess.varps[varpFiring])
	}
	h.tick() // shoot north, turn NE
	if c.balls() != 29 {
		t.Fatalf("balls = %d, want 29", c.balls())
	}
	if c.direction != 1 {
		t.Fatalf("direction = %d, want NE", c.direction)
	}
	foundFire, foundTurn := false, false
	for _, anim := range sess.objectAnims {
		if anim == 506 {
			foundFire = true
		}
		if anim == 515 {
			foundTurn = true
		}
	}
	if !foundFire || !foundTurn {
		t.Fatalf("anims = %v, want fire 506 + turn 515", sess.objectAnims)
	}
	// Hit lands next tick via the hit queue.
	rangedXP := p.Skills().Experience(game.SkillRanged)
	hpXP := p.Skills().Experience(game.SkillHitpoints)
	npc.GetCombat().ProcessHitQueue(h.cycle + 1)
	if npc.CurrentHitpoints() != 85 {
		t.Fatalf("npc hp = %d, want 85", npc.CurrentHitpoints())
	}
	// XP pays on resolution through the hook.
	hit := game.NewPendingHitConfig(&p.Mobile, &npc.Mobile,
		cannonballMethod{}, game.PendingHitConfig{})
	hit.SetTotalDamage(15)
	h.s.payExperience(&plugins.CombatHitResolvedEvent{Hit: hit})
	if got := p.Skills().Experience(game.SkillRanged) - rangedXP; got != 30 {
		t.Fatalf("ranged xp = %v, want 30", got)
	}
	if p.Skills().Experience(game.SkillHitpoints) != hpXP {
		t.Fatal("hitpoints xp should not pay")
	}
	// Out of ammo: one ball left, shoot it, red line.
	c.steel = 1
	c.direction = 0
	h.s.fire(p, c.sw) // already firing: no-op top-up
	h.tick()
	if c.balls() != 0 || c.firing {
		t.Fatalf("after last ball: balls %d firing %v", c.balls(), c.firing)
	}
	if !sess.hasMessage("<col=ef1020>Your cannon is out of ammo.</col>") {
		t.Fatal("out-of-ammo line missing")
	}
}

// TestCannonTargeting: zones diagram, immune NPC,
// singles foe.
func TestCannonTargeting(t *testing.T) {
	// Wiki double-shot diagram, north row first.
	want := [7][7]int{
		{1, 1, 2, 1, 2, 1, 1},
		{1, 1, 2, 1, 2, 1, 1},
		{2, 2, 1, 0, 1, 2, 2},
		{1, 1, 0, 0, 0, 1, 1},
		{2, 2, 1, 0, 1, 2, 2},
		{1, 1, 2, 1, 2, 1, 1},
		{1, 1, 2, 1, 2, 1, 1},
	}
	for row := 0; row < 7; row++ {
		dy := 3 - row
		for col := 0; col < 7; col++ {
			dx := col - 3
			count := 0
			for dir := 0; dir < 8; dir++ {
				if inZone(dir, dx, dy) {
					count++
				}
			}
			if count != want[row][col] {
				t.Fatalf("zone count (%d,%d) = %d, want %d",
					dx, dy, count, want[row][col])
			}
		}
	}
	if !inZone(0, 0, 2) || !inZone(5, -3, -3) {
		t.Fatal("captured zone examples")
	}

	h := newHarness(t)
	p, _ := h.player("target", centre)
	c := h.setUpWhole(t, p, kinds["plain"], 30)
	crab := game.NewNPC(999, centre.Transform(0, 2)) // Sand crab
	crab.SetRegistered(true)
	crab.Hitpoints = 100
	h.npcs = append(h.npcs, crab)
	if h.s.findTarget(c, 0) != nil {
		t.Fatal("sand crab should be immune")
	}
	goblin := game.NewNPC(1, centre.Transform(1, 3))
	goblin.SetRegistered(true)
	goblin.Hitpoints = 100
	h.npcs = append(h.npcs, goblin)
	if h.s.findTarget(c, 0) != goblin {
		t.Fatal("goblin should be targeted")
	}
	// Singles: owner's other foe blocks the goblin.
	foe := game.NewNPC(2, centre.Transform(0, -5))
	foe.SetRegistered(true)
	foe.Hitpoints = 100
	h.npcs = append(h.npcs, foe)
	p.GetCombat().SetUnderAttack(&foe.Mobile)
	if h.s.canTarget(p, goblin) {
		t.Fatal("singles foe should block")
	}
	if !h.s.canTarget(p, foe) {
		t.Fatal("the foe itself should be targetable")
	}
}

// TestCannonAmmo: granite first, empty, load-x, capacity.
func TestCannonAmmo(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("ammo", centre)
	c := h.setUpWhole(t, p, kinds["plain"], 0)
	p.Inventory().Adds(graniteBallItem, 10)
	p.Inventory().Adds(steelBallItem, 100)
	if loaded := h.s.loadFromInventory(c, 30); loaded != 10 || c.granite != 10 || c.steel != 0 {
		t.Fatalf("granite-first load: %d g%d s%d", loaded, c.granite, c.steel)
	}
	if !sess.hasMessage("You load the cannon with 10 granite cannonballs.") {
		t.Fatal("granite load message")
	}
	// Empty returns both types.
	c.steel = 5
	h.s.empty(p, c.sw)
	if c.balls() != 0 ||
		!sess.hasMessage("You unload your cannon and receive Steel cannonball x 5.") ||
		!sess.hasMessage("You unload your cannon and receive Granite cannonball x 10.") {
		t.Fatalf("empty: %v", sess.messages)
	}
	// Load X: prompt, set, load that many.
	h.s.loadX(p, c.sw)
	if len(sess.packets) == 0 {
		t.Fatal("load-x prompt not sent")
	}
	p.GetEnteredAmountAction().Execute(7)
	if attrInt(p.GetAttribute(loadXAttr)) != 7 || sess.varbits[varbitLoadX] != 7 {
		t.Fatal("load-x amount not stored")
	}
	// Granite in inventory blocks steel: 10 granite load.
	h.s.loadX(p, c.sw)
	if c.granite != 7 {
		t.Fatalf("load-x loaded granite %d, want 7", c.granite)
	}
	// Capacity tiers.
	h.caTier = "Elite"
	if h.s.capacity(p) != 60 {
		t.Fatal("elite capacity")
	}
	h.caTier = "Medium"
	if h.s.capacity(p) != 35 {
		t.Fatal("medium capacity")
	}
	h.caTier = ""
	if h.s.capacity(p) != 30 {
		t.Fatal("base capacity")
	}
	// Empty with no space is atomic.
	c.steel, c.granite = 30, 0
	p.Inventory().Delete(steelBallItem, p.Inventory().GetAmount(steelBallItem))
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(6, 1)
	}
	h.s.empty(p, c.sw)
	if c.steel != 30 || !sess.hasMessage(msgNoSpace) {
		t.Fatal("empty should refuse without space, balls kept")
	}
}

// TestCannonPickupDecayRepair: pickup, break, repair,
// lose, reclaim, recovered ammo.
func TestCannonPickupDecayRepair(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("decay", centre)
	c := h.setUpWhole(t, p, kinds["plain"], 30)
	// Someone else's cannon.
	other, otherSess := h.player("other", centre.Transform(5, 0))
	h.s.pickUp(other, c.sw)
	if !otherSess.hasMessage(msgNotYours) || h.s.cannonOf(p) == nil {
		t.Fatal("other's pick-up not refused")
	}
	// Break and repair.
	c.age = breakTicks - 1
	h.tick()
	if !c.broken || h.objects.At(c.sw).ID() != 14916 ||
		!sess.hasMessage(msgBroken) {
		t.Fatal("cannon did not break")
	}
	h.s.repair(p, c.sw)
	if c.broken || c.age != 0 || h.objects.At(c.sw).ID() != 6 ||
		!sess.hasMessage(msgRepaired) {
		t.Fatal("repair failed")
	}
	// Lose: lost attribute with ammo, vars cleared.
	c.age = loseTicks - 1
	h.tick()
	if h.s.cannonOf(p) != nil || h.objects.At(c.sw) != nil {
		t.Fatal("cannon not lost")
	}
	if !sess.hasMessage(msgDecayed) || sess.varps[varpOwnedTemp] != -1 {
		t.Fatal("decayed message/vars")
	}
	k, stage, steel, _, ok := lostCannon(p)
	if !ok || k.name != "plain" || stage != 4 || steel != 30 {
		t.Fatalf("lost = %v %d %d %v", k, stage, steel, ok)
	}
	// Reclaim: parts back, recovered ammo seeds next setup.
	h.s.reclaim(p)
	if p.GetAttribute(lostAttr) != nil {
		t.Fatal("lost not cleared")
	}
	for _, part := range kinds["plain"].parts {
		if !p.Inventory().Contains(part) {
			t.Fatalf("part %d not reclaimed", part)
		}
	}
	c2 := h.setUpWholeNoParts(t, p)
	if c2.balls() != 30 {
		t.Fatalf("recovered ammo loaded %d, want 30", c2.balls())
	}
	// Pick-up returns parts + balls, vars cleared.
	h.s.pickUp(p, c2.sw)
	if h.s.cannonOf(p) != nil || !sess.hasMessage(msgPickUp) ||
		p.Inventory().GetAmount(steelBallItem) != 30 {
		t.Fatal("pick-up failed")
	}
	for _, part := range kinds["plain"].parts {
		if !p.Inventory().Contains(part) {
			t.Fatalf("part %d not returned", part)
		}
	}
	if sess.varps[varpStage] != 0 || sess.varps[varpBalls] != 0 {
		t.Fatal("vars not cleared on pick-up")
	}
}

func (h *harness) setUpWholeNoParts(t *testing.T, p *game.Player) *cannon {
	t.Helper()
	if !h.s.setUp(p, 6) {
		t.Fatal("setUp not claimed")
	}
	for i := 0; i < 12; i++ {
		h.tick()
	}
	c := h.s.cannonOf(p)
	if c == nil || c.stage != 4 {
		t.Fatalf("cannon not whole: %+v", c)
	}
	return c
}

// TestCannonLogoutLogin: mid-setup stall, reattach,
// saved-state loss.
func TestCannonLogoutLogin(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("logout", centre)
	giveParts(p, kinds["plain"])
	h.s.setUp(p, 6)
	h.tick()
	h.tick() // base
	c := h.s.cannonOf(p)
	h.s.detach(p)
	for i := 0; i < 6; i++ {
		h.tick()
	}
	if c.stage != 1 {
		t.Fatalf("setup advanced while logged out: stage %d", c.stage)
	}
	h.s.reattach(p)
	if c.player != p || sess.varps[varpStage] != 1 {
		t.Fatal("reattach failed")
	}
	// Saved state with no live cannon: lost on login.
	p2, sess2 := h.player("hop", centre)
	p2.SetAttribute(stateAttr, map[string]any{
		"kind": "ornament", "x": 1, "y": 2, "z": 0,
		"stage": float64(3), "steel": float64(4),
	})
	h.s.reattach(p2)
	k, stage, steel, _, ok := lostCannon(p2)
	if !ok || k.name != "ornament" || stage != 3 || steel != 4 {
		t.Fatalf("world-hop lost = %v %d %d %v", k, stage, steel, ok)
	}
	if !sess2.hasMessage(msgDecayed) {
		t.Fatal("decayed message on login")
	}
}

// TestNulodionSaleAndOrnament: sale conditions/payment,
// kit apply/dismantle, ornament setup locs.
func TestNulodionSaleAndOrnament(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("buy", centre)
	cond := func(text string) *bool {
		return h.s.nulodionCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: nulodionNPC,
			},
			Text: text,
		})
	}
	if got := cond("If the player does not have at least 750,000 coins:"); got == nil || !*got {
		t.Fatal("no-coins condition")
	}
	p.Inventory().Adds(coinsItem, cannonPrice)
	if got := cond("If the player has at least 750,000 coins and enough inventory space:"); got == nil || !*got {
		t.Fatal("coins+space condition")
	}
	h.s.sell(p)
	if p.Inventory().GetAmount(coinsItem) != 0 {
		t.Fatal("coins not taken")
	}
	for _, item := range []int{6, 8, 10, 12, ammoMouldItem, manualItem} {
		if !p.Inventory().Contains(item) {
			t.Fatalf("sale item %d missing", item)
		}
	}
	// No second sale without payment.
	h.s.sell(p)
	if p.Inventory().GetAmount(6) != 1 {
		t.Fatal("duplicate sale")
	}
	// Ornament kit on each part, dismantle back.
	for i, part := range kinds["plain"].parts {
		p.Inventory().Adds(ornamentKitItem, 1)
		ev := &plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: ornamentKitItem, UsedWithItemID: part,
		}
		if !h.s.applyKit(ev) ||
			!p.Inventory().Contains(kinds["ornament"].parts[i]) {
			t.Fatalf("kit on part %d failed", part)
		}
	}
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == 26520 {
			slot = i
		}
	}
	if !h.s.dismantle(p, 26520, slot) ||
		!p.Inventory().Contains(6) ||
		!p.Inventory().Contains(ornamentKitItem) {
		t.Fatal("dismantle failed")
	}
	// Ornament setup uses ornament locs.
	p2, _ := h.player("orn", centre.Transform(10, 0))
	c := h.setUpWhole(t, p2, kinds["ornament"], 0)
	if h.objects.At(c.sw).ID() != 43027 {
		t.Fatalf("ornament loc = %d", h.objects.At(c.sw).ID())
	}
}

// TestRestrictions: table shape + sample tiles + quest gate.
func TestRestrictions(t *testing.T) {
	if len(restrictions) != 72 {
		t.Fatalf("restrictions = %d, want 72", len(restrictions))
	}
	for _, r := range restrictions {
		if r.name == "" || r.message == "" {
			t.Fatalf("restriction missing name/message: %+v", r)
		}
		for _, area := range r.areas {
			if len(area.points) < 3 {
				t.Fatalf("%s area with %d points", r.name, len(area.points))
			}
		}
	}
	h := newHarness(t)
	p, _ := h.player("restr", centre)
	at := func(x, y, z int) string {
		return h.s.restrictionAt(p, game.Location{X: x, Y: y, Z: z})
	}
	if at(3260, 3260, 0) != "" {
		t.Fatal("centre should be allowed")
	}
	if at(3165, 3490, 0) == "" {
		t.Fatal("Grand Exchange should restrict")
	}
	if at(3200, 10100, 0) != restrictionDefault {
		t.Fatal("Revenant Caves default message")
	}
	if at(3295, 10203, 1) == "" || at(3295, 10203, 0) != "" {
		t.Fatal("Vet'ion plane check")
	}
	if at(3495, 3475, 0) == "" || at(3495, 3467, 0) != "" {
		t.Fatal("Hair of the Dog boundary")
	}
	// Tower of Magic quest gate.
	h.quest = 5
	if at(1589, 3819, 0) == "" {
		t.Fatal("Tower of Magic during quest should restrict")
	}
	h.quest = 14
	if at(1589, 3819, 0) != "" {
		t.Fatal("Tower of Magic after quest should allow")
	}
}

// TestAccuracyStyle: ranged/powered-staff/melee picks.
type fakeMethod struct {
	game.BaseCombatMethod
	typ     game.CombatType
	powered bool
}

func (m fakeMethod) Type() game.CombatType { return m.typ }
func (m fakeMethod) Hits(_, _ *game.Mobile) []*game.PendingHit {
	return nil
}
func (m fakeMethod) PoweredStaff() bool { return m.powered }

func TestAccuracyStyle(t *testing.T) {
	if accuracyStyle(fakeMethod{typ: game.CombatTypeRanged}, 0, 999) != game.CombatTypeRanged {
		t.Fatal("ranged weapon")
	}
	if accuracyStyle(fakeMethod{typ: game.CombatTypeMagic, powered: true}, 200, 100) != game.CombatTypeRanged {
		t.Fatal("powered staff higher ranged")
	}
	if accuracyStyle(fakeMethod{typ: game.CombatTypeMagic, powered: true}, 100, 200) != game.CombatTypeMelee {
		t.Fatal("powered staff higher melee")
	}
	if accuracyStyle(fakeMethod{typ: game.CombatTypeMagic}, 999, 0) != game.CombatTypeMelee {
		t.Fatal("other magic is melee")
	}
}
