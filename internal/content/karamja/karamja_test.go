package karamja

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	varbits  [][2]int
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
func (f *fakeSession) SendVarbit(id, v int) { f.varbits = append(f.varbits, [2]int{id, v}) }

type fakeDefs struct{}

func (fakeDefs) IsStackable(id int) bool   { return id == coinsID }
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

type fakeObject struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o *fakeObject) ID() int                 { return o.id }
func (o *fakeObject) Location() game.Location { return o.loc }
func (o *fakeObject) Type() int               { return o.typ }
func (o *fakeObject) Face() int               { return o.face }

type fakeObjects struct {
	live map[game.Location]plugins.GameObject
}

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.live[obj.Location()] = obj
}
func (f *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	if f.live[obj.Location()] == obj {
		delete(f.live, obj.Location())
	}
}
func (f *fakeObjects) ReplaceInPlace(_, in plugins.GameObject) { f.Register(in, true) }
func (f *fakeObjects) ObjectsAt(loc game.Location) []plugins.GameObject {
	if o := f.live[loc]; o != nil {
		return []plugins.GameObject{o}
	}
	return nil
}
func (f *fakeObjects) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return f.ObjectsAt(loc)
}
func (f *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject { return nil }
func (f *fakeObjects) Exists(_ int, loc game.Location) bool          { return f.live[loc] != nil }
func (f *fakeObjects) Find(_ *game.Player, id int, loc game.Location) plugins.GameObject {
	return f.Get(id, loc)
}
func (f *fakeObjects) StillStands(_ *game.Player, id int, loc game.Location, _ plugins.GameObject) bool {
	return f.Get(id, loc) != nil
}
func (f *fakeObjects) ExistsObject(obj plugins.GameObject) bool {
	return obj != nil && f.Get(obj.ID(), obj.Location()) == obj
}
func (f *fakeObjects) Definition(int, *game.Player) plugins.ObjectDefinition { return nil }
func (f *fakeObjects) RemovePluginObjects() int                              { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject                  { return nil }
func (f *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	if o := f.live[loc]; o != nil && o.ID() == id {
		return o
	}
	return nil
}

type harness struct {
	s        *state
	p        *game.Player
	sess     *fakeSession
	objects  *fakeObjects
	cycle    int64
	variants []string
	axeTier  map[int]int // item id -> tier, -1 absent
	cutEv    []*VinesCutEvent
	climbs   []*ladders.ClimbEvent
}

func newHarness(at game.Location) *harness {
	h := &harness{objects: &fakeObjects{live: map[game.Location]plugins.GameObject{}}, axeTier: map[int]int{}}
	h.s = &state{
		rand:     func() float64 { return 0 },
		entering: map[*game.Player]bool{},
		passes:   map[*game.Player]*pass{},
		objects:  h.objects,
	}
	h.s.tasks = game.NewTaskManager()
	h.s.emit = func(name string, payload any) {
		switch name {
		case plugins.NpcDialogueStartEventName:
			h.variants = append(h.variants, payload.(*game.StartNamedRequest).Variant)
		case "woodcutting:axe":
			req := payload.(*woodcutting.AxeRequest)
			if tier, ok := h.axeTier[*req.ItemID]; ok {
				req.Axe = &woodcutting.Axe{ID: *req.ItemID, Tier: tier, AnimationID: 879}
			}
		case "brimhaven-dungeon:vines-cut":
			h.cutEv = append(h.cutEv, payload.(*VinesCutEvent))
		case "ladders:climbUp":
			h.climbs = append(h.climbs, payload.(*ladders.ClimbEvent))
		}
	}
	h.p = game.NewPlayer("dreads0", at)
	h.p.SetRegistered(true)
	h.p.SetItemDefinitions(fakeDefs{})
	h.p.Skills().SetLevel(game.SkillHitpoints, 10)
	h.sess = &fakeSession{}
	h.p.Session = h.sess
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.s.tasks.Process(h.cycle)
	}
}

func (h *harness) give(id, amount int) {
	slot := h.p.Inventory().GetEmptySlot()
	h.p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func (h *harness) said(text string) bool {
	for _, m := range h.sess.messages {
		if m == text {
			return true
		}
	}
	return false
}

func objEvent(p *game.Player, id int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{Player: p, ObjectID: id, Location: loc}
}

func TestVolcanoRocksAndCave(t *testing.T) {
	h := newHarness(game.Location{X: 2855, Y: 3168})
	if !h.s.climbDownRocks(objEvent(h.p, 1, game.Location{X: rocksX, Y: rocksY})) {
		t.Fatal("rocks refused")
	}
	if h.p.Location() != (game.Location{X: 2855, Y: 9568}) {
		t.Fatalf("west landing %v", h.p.Location())
	}
	h.p.SetLocation(game.Location{X: 2858, Y: 3168})
	h.s.climbDownRocks(objEvent(h.p, 1, game.Location{X: rocksX, Y: rocksY}))
	if h.p.Location() != (game.Location{X: 2858, Y: 9568}) {
		t.Fatalf("east landing %v", h.p.Location())
	}
	if h.s.climbDownRocks(objEvent(h.p, 1, game.Location{X: 2857, Y: 3168})) {
		t.Fatal("wrong tile claimed")
	}
	if !h.s.enterTzhaar(objEvent(h.p, 1, game.Location{X: caveX, Y: caveY})) ||
		h.p.Location() != (game.Location{X: 2480, Y: 5175}) {
		t.Fatalf("tzhaar %v", h.p.Location())
	}
}

func TestRopeClaim(t *testing.T) {
	h := newHarness(game.Location{X: 2858, Y: 9568})
	req := &ladders.ClimbClaimEvent{Player: h.p, Object: &fakeObject{id: 1, loc: game.Location{X: ropeX, Y: ropeY}}}
	h.s.claimClimbingRope(req)
	if !req.Handled || len(h.climbs) != 1 || *h.climbs[0].Destination != (game.Location{X: 2858, Y: 3168}) {
		t.Fatalf("claim handled=%v climbs=%v", req.Handled, h.climbs)
	}
	req2 := &ladders.ClimbClaimEvent{Player: h.p, Object: &fakeObject{id: 1, loc: game.Location{X: 2856, Y: 9570}}}
	h.s.claimClimbingRope(req2)
	if req2.Handled {
		t.Fatal("wrong rope claimed")
	}
}

func TestPayVariantsAndConditions(t *testing.T) {
	h := newHarness(game.Location{X: 2744, Y: 3152})
	if got := h.s.payVariant(h.p); got != payVariants.poor {
		t.Fatalf("poor variant %s", got)
	}
	h.give(coinsID, 875)
	if got := h.s.payVariant(h.p); got != payVariants.once {
		t.Fatalf("once variant %s", got)
	}
	h.give(coinsID, 1000000)
	if got := h.s.payVariant(h.p); got != payVariants.menu {
		t.Fatalf("menu variant %s", got)
	}
	h.p.SetAttribute(entryPaidAttribute, true)
	if got := h.s.payVariant(h.p); got != payVariants.paid {
		t.Fatalf("paid variant %s", got)
	}
	h.p.SetAttribute(permanentAttribute, true)
	if got := h.s.payVariant(h.p); got != payVariants.permanent {
		t.Fatalf("permanent variant %s", got)
	}
	conds := h.s.conditions(h.p)
	if !conds["If the entry cost has already been paid, or if the player has paid for permanent access:"] ||
		conds["If the entry cost has not been paid:"] ||
		!conds["If the player has at least 1,000,000 coins:"] {
		t.Fatalf("conditions %v", conds)
	}
}

func TestDialoguePayments(t *testing.T) {
	h := newHarness(game.Location{X: 2744, Y: 3152})
	h.give(coinsID, 1000)
	ev := &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: sanibochName, Kind: "message", Text: payOnceMessage}
	h.s.dialogueAction(ev)
	if coins(h.p) != 125 || !hasPaidEntry(h.p) || ev.Box == nil || len(ev.Box.Items) != 1 {
		t.Fatalf("once pay coins=%d paid=%v box=%v", coins(h.p), hasPaidEntry(h.p), ev.Box)
	}
	// Already covered: nothing more taken.
	ev2 := &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: sanibochName, Kind: "message", Text: payOnceMessage}
	h.s.dialogueAction(ev2)
	if coins(h.p) != 125 || !ev2.Handled {
		t.Fatalf("covered leg coins=%d handled=%v", coins(h.p), ev2.Handled)
	}
	// Permanent without the coins: poor variant instead.
	ev3 := &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: sanibochName, Kind: "message", Text: payPermMessage}
	h.s.dialogueAction(ev3)
	if !ev3.Handled || len(h.variants) != 1 || h.variants[0] != payVariants.poor {
		t.Fatalf("poor leg handled=%v variants=%v", ev3.Handled, h.variants)
	}
	h.give(coinsID, 1000000)
	ev4 := &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: sanibochName, Kind: "message", Text: payPermMessage}
	h.s.dialogueAction(ev4)
	if !hasPermanent(h.p) || hasPaidEntry(h.p) {
		t.Fatal("permanent pay did not stick / clear entry-paid")
	}
}

func TestPayOnceOnYes(t *testing.T) {
	steps := []definition.DialogueStep{
		{Type: "choice", Options: []definition.DialogueOptionStep{{Text: "Yes"}, {Text: "No"}}},
	}
	out := payOnceOnYes(steps)
	yes := out[0].Options[0].Steps
	if len(yes) != 2 || yes[0].Text != payOnceMessage || yes[1].NPCText != thanksOnce {
		t.Fatalf("yes steps %+v", yes)
	}
	if len(steps[0].Options[0].Steps) != 0 {
		t.Fatal("input mutated")
	}
}

func TestEnterConsumesOnceFee(t *testing.T) {
	h := newHarness(game.Location{X: 2744, Y: 3152})
	entrance := objEvent(h.p, 999, game.Location{X: 2744, Y: 3153})
	if !h.s.enter(entrance) || len(h.variants) != 1 || h.variants[0] != payVariants.poor {
		t.Fatalf("unpaid enter variants=%v", h.variants)
	}
	h.p.SetAttribute(entryPaidAttribute, true)
	if !h.s.enter(entrance) {
		t.Fatal("paid enter refused")
	}
	h.tick(1)
	if h.p.Location() != (game.Location{X: insideX, Y: insideY}) || hasPaidEntry(h.p) {
		t.Fatalf("inside %v paid=%v", h.p.Location(), hasPaidEntry(h.p))
	}
	// Permanent access is not consumed.
	h.p.SetLocation(game.Location{X: 2744, Y: 3152})
	h.p.SetAttribute(permanentAttribute, true)
	h.s.enter(entrance)
	h.tick(1)
	if h.p.Location() != (game.Location{X: insideX, Y: insideY}) || !hasPermanent(h.p) {
		t.Fatalf("permanent inside %v", h.p.Location())
	}
}

func TestExitTeleport(t *testing.T) {
	h := newHarness(game.Location{X: exitX, Y: exitY - 1})
	if !h.s.exitDungeon(objEvent(h.p, exitLocID, game.Location{X: exitX, Y: exitY})) ||
		h.p.Location() != (game.Location{X: exitToX, Y: exitToY}) {
		t.Fatalf("exit %v", h.p.Location())
	}
	if h.s.exitDungeon(objEvent(h.p, exitLocID, game.Location{X: exitX, Y: exitY + 1})) {
		t.Fatal("wrong exit tile claimed")
	}
}

func TestVinesInwardAndOutward(t *testing.T) {
	v := vines[0]
	h := newHarness(v.outer)
	h.objects.live[v.at] = &fakeObject{id: 555, loc: v.at, typ: 10}
	ev := objEvent(h.p, 555, v.at)
	if !h.s.chopDown(ev) || !h.said(noAxeMessage) {
		t.Fatalf("no-axe leg messages=%v", h.sess.messages)
	}
	h.give(1351, 1) // bronze axe stand-in
	h.axeTier[1351] = 0
	h.p.Skills().SetLevel(game.SkillWoodcutting, 5)
	if !h.s.chopDown(ev) || !h.said("You need a Woodcutting level of 10 to chop through these vines.") {
		t.Fatalf("level leg messages=%v", h.sess.messages)
	}
	h.p.Skills().SetLevel(game.SkillWoodcutting, 10)
	if !h.s.chopDown(ev) || !h.said(tryMessage) {
		t.Fatalf("try leg messages=%v", h.sess.messages)
	}
	h.tick(2) // first roll, rand 0 = success
	if !h.said(successMessage) || len(h.cutEv) != 1 || !h.cutEv[0].Inward {
		t.Fatalf("success leg messages=%v cut=%v", h.sess.messages, h.cutEv)
	}
	if h.objects.live[v.at] != nil {
		t.Fatal("vine not deregistered")
	}
	h.tick(1) // regrow
	if h.objects.live[v.at] == nil {
		t.Fatal("vine did not regrow")
	}
	// Outward by hand: no axe or level needed.
	h2 := newHarness(v.inner)
	h2.objects.live[v.at] = &fakeObject{id: 555, loc: v.at, typ: 10}
	if !h2.s.chopDown(objEvent(h2.p, 555, v.at)) {
		t.Fatal("outward refused")
	}
	h2.tick(2)
	if !h2.said(successMessage) || len(h2.cutEv) != 1 || h2.cutEv[0].Inward {
		t.Fatalf("outward leg messages=%v cut=%v", h2.sess.messages, h2.cutEv)
	}
	// Neither side: claimed, nothing happens.
	h3 := newHarness(game.Location{X: 2700, Y: 9564})
	h3.objects.live[v.at] = &fakeObject{id: 555, loc: v.at, typ: 10}
	if !h3.s.chopDown(objEvent(h3.p, 555, v.at)) || len(h3.sess.messages) != 0 {
		t.Fatal("off-side leg acted")
	}
}

func TestCutChance(t *testing.T) {
	axe := &woodcutting.Axe{Tier: 0}
	if got := cutChance(1, axe); got != 65.0/256 {
		t.Fatalf("level1 tier0 %v", got)
	}
	if got := cutChance(99, axe); got != 201.0/256 {
		t.Fatalf("level99 tier0 %v", got)
	}
	if got := cutChance(99, &woodcutting.Axe{Tier: 99}); got != 1 {
		t.Fatalf("capped tier %v", got)
	}
}
