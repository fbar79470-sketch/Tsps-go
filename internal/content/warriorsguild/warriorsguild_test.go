package warriorsguild

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	messages   []string
	varbits    [][2]int
	interfaces []int
	tabs       [][2]int
	closes     []int
	removals   int
	projectile int
	objAnims   []int
}

func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(int, int)                 {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 {}
func (s *fakeSender) IsOpen() bool                      { return true }
func (s *fakeSender) SendGameMessage(m string)          { s.messages = append(s.messages, m) }
func (s *fakeSender) SendTypedGameMessage(_ int, m, _ string) {
	s.messages = append(s.messages, m)
}
func (s *fakeSender) SendVarbit(id, value int) { s.varbits = append(s.varbits, [2]int{id, value}) }
func (s *fakeSender) SendInterface(id int)     { s.interfaces = append(s.interfaces, id) }
func (s *fakeSender) SendTabInterface(tab, iface int) {
	s.tabs = append(s.tabs, [2]int{tab, iface})
}
func (s *fakeSender) CloseSubInterface(uid int) { s.closes = append(s.closes, uid) }
func (s *fakeSender) SendInterfaceRemoval()     { s.removals++ }
func (s *fakeSender) SendProjectile(game.Location, game.Location, int, int, int, float64, float64, int, int, int, int, int) {
	s.projectile++
}
func (s *fakeSender) SendObjectAnimation(_, _, _, _, _, _, anim int) {
	s.objAnims = append(s.objAnims, anim)
}

// stackable tokens/shots for inventory adds.
type fixtureDefs struct{}

func (fixtureDefs) IsStackable(id int) bool {
	return id == tokenItem || id == 995
}
func (fixtureDefs) IsNoted(int) bool                   { return false }
func (fixtureDefs) WeightGrams(int) int                { return 0 }
func (fixtureDefs) EquipmentSlot(int) int              { return -1 }
func (fixtureDefs) IsDoubleHanded(int) bool            { return false }
func (fixtureDefs) Requirements(int) []int             { return nil }
func (fixtureDefs) CombatRequirement(int) int          { return 0 }
func (fixtureDefs) IsTradeable(int) bool               { return true }
func (fixtureDefs) IsSellable(int) bool                { return true }
func (fixtureDefs) IsDropable(int) bool                { return true }
func (fixtureDefs) UnNote(id int) int                  { return id }
func (fixtureDefs) PlaceholderID(int) int              { return -1 }
func (fixtureDefs) DeathComponents(int) []int          { return nil }
func (fixtureDefs) StandAnim(int) int                  { return -1 }
func (fixtureDefs) WalkAnim(int) int                   { return -1 }
func (fixtureDefs) RunAnim(int) int                    { return -1 }
func (fixtureDefs) InventoryActions(int) []string      { return nil }
func (fixtureDefs) GroundActions(int) []string         { return nil }
func (fixtureDefs) ShiftClickIndex(int) int            { return -1 }
func (fixtureDefs) ItemName(int) string                { return "" }
func (fixtureDefs) ItemExamine(int) string             { return "" }
func (fixtureDefs) ItemValue(int) int                  { return 0 }
func (fixtureDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (fixtureDefs) ItemHasGrandExchangeValue(int) bool { return false }
func (fixtureDefs) ItemGrandExchangeValue(int) int     { return 0 }
func (fixtureDefs) ItemHighAlchValue(int) int          { return 0 }
func (fixtureDefs) ItemHasHighAlchValue(int) bool      { return false }
func (fixtureDefs) ItemLowAlchValue(int) int           { return 0 }
func (fixtureDefs) ItemHasLowAlchValue(int) bool       { return false }
func (fixtureDefs) ItemBonuses(int) []float64          { return nil }
func (fixtureDefs) WeaponAttackSpeed(int) int          { return 0 }
func (fixtureDefs) WeaponAttackRange(int) int          { return 1 }
func (fixtureDefs) WeaponInterfaceName(int) string     { return "" }
func (fixtureDefs) WeaponAttackAnim(int, string) int   { return -1 }
func (fixtureDefs) WeaponBlockAnim(int) int            { return 424 }

type harness struct {
	g      *guild
	p      *game.Player
	s      *fakeSender
	tm     *game.TaskManager
	cycle  int64
	events []string
	// transcript variants played
	variants []string
	caEasy   bool
	caMedium bool
	cape     bool
	objects  *fakeObjects
}

type fakeObjects struct {
	registered   []int
	deregistered []int
	present      map[int]bool
}

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.registered = append(f.registered, obj.ID())
	f.present[obj.ID()] = true
}
func (f *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	f.deregistered = append(f.deregistered, obj.ID())
	delete(f.present, obj.ID())
}
func (f *fakeObjects) ReplaceInPlace(_, _ plugins.GameObject)       {}
func (f *fakeObjects) ObjectsAt(game.Location) []plugins.GameObject { return nil }
func (f *fakeObjects) MapObjectsAt(game.Location) []plugins.GameObject {
	return nil
}
func (f *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject { return nil }
func (f *fakeObjects) Exists(int, game.Location) bool                { return false }
func (f *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	if f.present[id] {
		return game.NewGameObject(id, loc, 10, 0, nil)
	}
	return nil
}
func (f *fakeObjects) Find(*game.Player, int, game.Location) plugins.GameObject { return nil }
func (f *fakeObjects) StillStands(*game.Player, int, game.Location, plugins.GameObject) bool {
	return false
}
func (f *fakeObjects) ExistsObject(plugins.GameObject) bool { return false }
func (f *fakeObjects) Definition(int, *game.Player) plugins.ObjectDefinition {
	return nil
}
func (f *fakeObjects) RemovePluginObjects() int             { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject { return nil }

func setup(t *testing.T) *harness {
	t.Helper()
	h := &harness{tm: game.NewTaskManager(), cycle: 1000,
		objects: &fakeObjects{present: map[int]bool{catapultObject: true}}}
	h.g = newGuild()
	h.g.staff = staffTable()
	h.g.tasks = h.tm
	h.g.objects = h.objects
	h.g.cycleFn = func() int64 { return h.cycle }
	h.g.emit = func(name string, payload any) {
		h.events = append(h.events, name)
		switch req := payload.(type) {
		case *caTierRequest:
			if req.Tier == "Easy" && h.caEasy {
				req.Claimed, req.CurrentThresholdMet = true, true
			}
			if req.Tier == "Medium" && h.caMedium {
				req.Claimed, req.CurrentThresholdMet = true, true
			}
		case *game.SkillcapePerkRequest:
			req.Result = h.cape
		case *game.StartNamedRequest:
			h.variants = append(h.variants, req.Variant)
			req.Handled = true
		}
	}
	h.p = game.NewPlayer("tester", game.Location{X: 2877, Y: 3546, Z: 0})
	h.s = &fakeSender{}
	h.p.Session = h.s
	h.p.SetItemDefinitions(fixtureDefs{})
	h.p.SetRegistered(true)
	h.g.players[h.p] = true
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.tm.Process(h.cycle)
		h.cycle++
	}
}

func (h *harness) setLevels(attack, strength int) {
	h.p.Skills().SetLevel(game.SkillAttack, attack)
	h.p.Skills().SetLevel(game.SkillStrength, strength)
}

func (h *harness) advanceDialogue() {
	for i := 0; i < 10 && h.p.GetDialogueManager().IsActive(); i++ {
		h.p.GetDialogueManager().Advance()
	}
}

func TestEntranceRequirement(t *testing.T) {
	h := setup(t)
	door := &plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2877, Y: 3546, Z: 0}}
	h.setLevels(60, 60)
	if !h.g.useEntranceDoor(door) {
		t.Fatal("door not claimed")
	}
	if h.p.ForceMovement() != nil {
		t.Fatal("unqualified player crossed")
	}
	h.advanceDialogue()
	h.setLevels(65, 65) // 130 combined
	h.g.useEntranceDoor(door)
	if h.p.ForceMovement() == nil {
		t.Fatal("130 combined should cross")
	}
	h.tick(3)
	if h.p.Location().X != 2876 {
		t.Fatalf("inside x=%d want 2876", h.p.Location().X)
	}
	// Leaving always allowed even if levels drop.
	h.setLevels(1, 1)
	h.g.useEntranceDoor(door)
	h.tick(3)
	if h.p.Location().X != 2877 {
		t.Fatalf("outside x=%d want 2877", h.p.Location().X)
	}
	// 99 in one.
	h.setLevels(99, 1)
	if !qualifies(h.p) {
		t.Fatal("99 attack qualifies")
	}
	h.setLevels(1, 99)
	if !qualifies(h.p) {
		t.Fatal("99 strength qualifies")
	}
}

func TestCreditMultiplierAndPayout(t *testing.T) {
	h := setup(t)
	h.g.credit(h.p, 10)
	if ledger(h.p) != 10 {
		t.Fatalf("ledger=%d want 10 (CA unported)", ledger(h.p))
	}
	h.caEasy = true
	h.g.credit(h.p, 10)
	if ledger(h.p) != 30 {
		t.Fatalf("ledger=%d want 30 (easy x2)", ledger(h.p))
	}
	h.caMedium = true
	h.g.credit(h.p, 10)
	if ledger(h.p) != 60 {
		t.Fatalf("ledger=%d want 60 (medium x3)", ledger(h.p))
	}
	// minigame:points emitted before each credit.
	points := 0
	for _, e := range h.events {
		if e == "minigame:points" {
			points++
		}
	}
	if points != 3 {
		t.Fatalf("minigame:points emits=%d want 3", points)
	}
	if !payOut(h.p) || h.p.Inventory().GetAmount(tokenItem) != 60 || ledger(h.p) != 0 {
		t.Fatal("payOut failed")
	}
	if payOut(h.p) {
		t.Fatal("empty ledger paid out")
	}
}

func TestClaimTokensDialogue(t *testing.T) {
	h := setup(t)
	ev := &plugins.NpcInteractionEvent{Player: h.p, NpcID: ajjatNPC}
	h.g.claimTokens(ev)
	h.advanceDialogue()
	if h.p.Inventory().GetAmount(tokenItem) != 0 {
		t.Fatal("tokens from empty ledger")
	}
	h.p.SetAttribute(ledgerAttr, 7)
	h.g.claimTokens(ev)
	h.advanceDialogue()
	if got := h.p.Inventory().GetAmount(tokenItem); got != 7 {
		t.Fatalf("claimed %d want 7", got)
	}
	// Full inventory, no token stack: refused, ledger kept.
	for i := 0; i < 28; i++ {
		h.p.Inventory().SetItem(i, game.NewItem(995, 1))
	}
	h.p.SetAttribute(ledgerAttr, 5)
	h.g.claimTokens(ev)
	h.advanceDialogue()
	if ledger(h.p) != 5 {
		t.Fatal("ledger lost on full inventory")
	}
}

func TestDialogueConditionsAndBlanks(t *testing.T) {
	h := setup(t)
	h.setLevels(70, 60)
	cond := func(npcID int, text string) *bool {
		return h.g.dialogueCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: h.p, NpcID: npcID}, Text: text})
	}
	if v := cond(ghommalSpawn, "If the player meets the requirements to enter the Warrior's Guild:"); v == nil || !*v {
		t.Fatal("ghommal spawn-id condition")
	}
	h.p.SetAttribute(ledgerAttr, 3)
	if v := cond(ajjatNPC, "If the player has tokens to claim:"); v == nil || !*v {
		t.Fatal("ajjat tokens condition")
	}
	if v := cond(jimmyNPC, "If the player has tokens to claim:"); v == nil || *v {
		t.Fatal("jimmy keg ledger separate")
	}
	line := &game.NpcDialogueLineEvent{Player: h.p, NPCID: ajjatNPC,
		Text: "You earned [number] token[s], [player name]. [Madam/Sir] [he/she] did it."}
	h.g.dialogueLine(line)
	if !strings.Contains(line.Text, "3 tokens") || !strings.Contains(line.Text, "tester") ||
		!strings.Contains(line.Text, "Sir he") {
		t.Fatalf("blanks not filled: %q", line.Text)
	}
	// Transcript action pays out.
	action := &game.NpcDialogueActionEvent{Player: h.p, NPCID: ajjatNPC, Text: "[amount] Warrior guild tokens"}
	h.g.dialogueAction(action)
	if !action.Handled || h.p.Inventory().GetAmount(tokenItem) != 3 {
		t.Fatal("transcript pay-out failed")
	}
}

func presetItem(id int) game.Item {
	return game.NewItemWithMeta(id, 1, map[string]json.RawMessage{
		game.ItemPresetMeta: json.RawMessage("true"),
	})
}

func TestAnimatorPresetRefusalAndPlainSet(t *testing.T) {
	h := setup(t)
	rune := armourSets[6]
	for i, id := range rune.pieces() {
		h.p.Inventory().SetItem(i, presetItem(id))
	}
	ev := &plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2851, Y: 3536, Z: 0}}
	h.g.useAnimator(ev)
	if len(h.s.messages) == 0 || h.s.messages[len(h.s.messages)-1] != presetText {
		t.Fatalf("preset refusal missing: %v", h.s.messages)
	}
	if h.g.animated[h.p] != nil {
		t.Fatal("preset set animated")
	}
	// Plain copies alongside: only plain consumed.
	for i, id := range rune.pieces() {
		h.p.Inventory().SetItem(3+i, game.NewItem(id, 1))
	}
	spawned := 0
	h.g.spawnNPC = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		spawned++
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	}
	h.g.useAnimator(ev)
	if h.g.animated[h.p] == nil {
		t.Fatal("plain set not animated")
	}
	for _, id := range rune.pieces() {
		if h.p.Inventory().GetAmount(id) != 1 {
			t.Fatalf("piece %d amount=%d want 1 (preset kept)", id, h.p.Inventory().GetAmount(id))
		}
	}
	h.advanceDialogue()
	h.tick(8)
	if spawned != 1 || h.g.animated[h.p].npc == nil {
		t.Fatal("animated armour not spawned")
	}
	// Second animate refused (plain set in hand; upstream's
	// preset check precedes the already-summoned check).
	for i, id := range rune.pieces() {
		h.p.Inventory().SetItem(6+i, game.NewItem(id, 1))
	}
	h.g.useAnimator(ev)
	if h.s.messages[len(h.s.messages)-1] != "You've already summoned an animated armour." {
		t.Fatalf("double summon message: %v", h.s.messages)
	}
	// Death by owner: state clears, Shanomi keeps nothing.
	npc := h.g.animated[h.p].npc
	h.g.armourKilled(&plugins.NpcDeathEvent{NPC: npc, Killer: h.p})
	if h.g.animated[h.p] != nil || len(lostSets(h.p)) != 0 {
		t.Fatal("killed armour left state/lost set")
	}
}

func TestAnimatorAbandonAndShanomiReturn(t *testing.T) {
	h := setup(t)
	bronze := armourSets[0]
	for i, id := range bronze.pieces() {
		h.p.Inventory().SetItem(i, game.NewItem(id, 1))
	}
	h.g.spawnNPC = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	}
	removed := 0
	h.g.removeNPC = func(*game.NPC) bool { removed++; return true }
	h.g.useAnimator(&plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2851, Y: 3536, Z: 0}})
	h.advanceDialogue()
	h.tick(7)
	// Lifetime expiry via player-process ticks.
	state := h.g.animated[h.p]
	state.ticks = armourLifetimeTicks - 1
	h.g.tickArmour(h.p)
	if h.g.animated[h.p] != nil || removed != 1 {
		t.Fatal("lifetime abandon failed")
	}
	sets := lostSets(h.p)
	if len(sets) != 1 || sets[0][0] != bronze.helm {
		t.Fatalf("lost sets=%v", sets)
	}
	// Shanomi variant + hand-back.
	if v := h.g.dialogueVariant(&plugins.NpcDialogueContext{Player: h.p, NpcID: shanomiNPC}); v == nil {
		t.Fatal("shanomi lost variant missing")
	}
	action := &game.NpcDialogueActionEvent{Player: h.p, NPCID: shanomiNPC, Text: "the set of lost armour"}
	h.g.dialogueAction(action)
	if !action.Handled || len(lostSets(h.p)) != 0 || h.p.Inventory().GetAmount(bronze.body) != 1 {
		t.Fatal("shanomi hand-back failed")
	}
}

func TestAnimatorWrongItemTranscript(t *testing.T) {
	h := setup(t)
	ev := &plugins.ItemOnObjectEvent{Player: h.p, ObjectID: magicalAnimatorObject, ItemID: 995}
	h.g.useItemOnAnimator(ev)
	if !ev.Handled || len(h.variants) != 1 || h.variants[0] != shanomiWrongItem {
		t.Fatalf("wrong item variant: %v handled=%v", h.variants, ev.Handled)
	}
}

func TestDummiesRound(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2856, Y: 3554, Z: 0})
	// Force accurate dummy (index 0), long round.
	h.g.randInt = func(min, max int) int {
		if max == len(dummies)-1 {
			return 0
		}
		return 10
	}
	h.g.tickDummies()
	if h.g.dummy == nil || h.g.dummy.id != 23958 {
		t.Fatal("dummy did not pop")
	}
	if !h.objects.present[23958] {
		t.Fatal("dummy loc not registered")
	}
	// Unarmed punch: accurate + crush. Right for accurate dummy.
	h.p.GetCombat().SetFightType(game.UnarmedPunch)
	before := h.p.Skills().Experience(game.SkillAttack)
	h.g.hitDummy(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 23958})
	h.tick(2)
	if ledger(h.p) != dummyTokens {
		t.Fatalf("ledger=%d want %d", ledger(h.p), dummyTokens)
	}
	if h.p.Skills().Experience(game.SkillAttack) <= before {
		t.Fatal("no attack xp")
	}
	// Second hit same round refused.
	h.g.hitDummy(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 23958})
	if h.s.messages[len(h.s.messages)-1] != "You already hit a dummy this turn." {
		t.Fatalf("double hit: %v", h.s.messages)
	}
	// Wrong style stuns: slash dummy vs accurate punch.
	h.g.dummy = &dummies[1]
	h.g.dummyTick = 10
	h.g.hitBy = map[*game.Player]bool{}
	h.g.hitDummy(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 23959})
	h.tick(2)
	if !h.p.GetTimers().Has(game.TimerKeyStun) {
		t.Fatal("wrong style did not stun")
	}
	// Scroll interfaces.
	h.g.viewScroll(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: scrollDummyObj})
	h.g.viewScroll(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: scrollCatObj})
	if len(h.s.interfaces) != 2 || h.s.interfaces[0] != 412 || h.s.interfaces[1] != 410 {
		t.Fatalf("scroll interfaces %v", h.s.interfaces)
	}
}

func TestCatapultBlockAndTabs(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(catapultTarget)
	// Claim shield.
	h.g.claimShield(&plugins.NpcInteractionEvent{Player: h.p, NpcID: gamfredNPC})
	h.advanceDialogue()
	if !h.p.Inventory().Contains(defensiveShield) {
		t.Fatal("shield not given")
	}
	// CanEquip off target refused; on target with weapon refused.
	h.p.SetLocation(game.Location{X: 2843, Y: 3545, Z: 1})
	ev := &plugins.CanEquipEvent{Player: h.p, Slot: game.ShieldSlot, Item: game.NewItem(defensiveShield, 1)}
	h.g.canEquip(ev)
	if ev.Allow == nil || *ev.Allow {
		t.Fatal("shield equip off target allowed")
	}
	h.p.SetLocation(catapultTarget)
	h.p.Equipment().SetItem(game.WeaponSlot, game.NewItem(4151, 1))
	ev.Allow = nil
	h.g.canEquip(ev)
	if ev.Allow == nil || *ev.Allow {
		t.Fatal("shield equip with weapon allowed")
	}
	h.p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))
	h.p.Equipment().SetItem(game.ShieldSlot, game.NewItem(defensiveShield, 1))
	h.g.watchShield(h.p)
	if !h.g.shielded[h.p] || len(h.s.closes) != 6 {
		t.Fatalf("styles tab not shown closes=%v", h.s.closes)
	}
	// Choose spiky-ball stance (button 6) and defend.
	h.g.chooseStance(&plugins.InterfaceActionClickEvent{Player: h.p, ButtonID: (411 << 16) | 6})
	h.g.defend(h.p, &catShots[0])
	if ledger(h.p) != 1 {
		t.Fatalf("catapult ledger=%d want 1", ledger(h.p))
	}
	// Wrong stance damages.
	h.g.defend(h.p, &catShots[1])
	if !strings.Contains(h.s.messages[len(h.s.messages)-1], "fail defending") {
		t.Fatalf("wrong stance: %v", h.s.messages)
	}
	// Step off: shield auto-unequips, tabs restore.
	h.p.SetLocation(game.Location{X: 2843, Y: 3545, Z: 1})
	h.g.watchShield(h.p)
	if holdsShield(h.p) || h.g.shielded[h.p] {
		t.Fatal("shield stayed on off target")
	}
	// Full cycle fires projectile.
	h.p.SetLocation(catapultTarget)
	h.g.catTick = 3
	h.g.fireCatapult()
	if h.s.projectile != 1 {
		t.Fatal("catapult projectile not sent")
	}
}

func TestShotPutFormulaAndThrow(t *testing.T) {
	if throwDistance(57) != 1 || throwDistance(58) != 2 || throwDistance(216) != 14 || throwDistance(999) != 14 {
		t.Fatal("distance thresholds")
	}
	power := throwPower(99, 100, throwStyles[0], true, 18)
	if power != 216 {
		t.Fatalf("power=%v want 216", power)
	}
	h := setup(t)
	h.setLevels(1, 99)
	lane := &shotLanes[0]
	h.p.SetLocation(lane.at)
	h.p.SetRunEnergy(100)
	h.p.SetAttribute(dustedAttr, true)
	var promptPairs []any
	h.g.prompt = func(p *game.Player, title string, pairs ...any) bool {
		promptPairs = pairs
		return true
	}
	h.g.randFloat = func() float64 { return 0 } // always lands, land message 0 via randInt below
	h.g.randInt = func(min, max int) int { return min }
	grounded := 0
	oldRegister := registerGroundItem
	registerGroundItem = func(*game.ItemOnGround) { grounded++ }
	defer func() { registerGroundItem = oldRegister }()
	h.g.takeShot(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: lane.pile})
	h.tick(2)
	if len(promptPairs) != 6 {
		t.Fatal("style prompt not offered")
	}
	promptPairs[1].(func())() // Standing throw
	h.tick(10)
	if ledger(h.p) != lane.tokens+14 {
		t.Fatalf("shot ledger=%d want %d", ledger(h.p), lane.tokens+14)
	}
	if grounded != 1 {
		t.Fatal("landed shot not grounded")
	}
	// Pickup refused.
	pickup := &plugins.GroundItemPickupEvent{Player: h.p, GroundItemID: shot18Item}
	h.g.keepShotsInRoom(pickup)
	if !pickup.Handled {
		t.Fatal("shot pickup allowed")
	}
	// Heavy door strength gate.
	h.setLevels(1, 49)
	door := &plugins.ObjectInteractionEvent{Player: h.p, ObjectID: heavyDoorNorth,
		Location: game.Location{X: 2860, Y: 3553, Z: 1}}
	h.p.SetLocation(game.Location{X: 2860, Y: 3553, Z: 1})
	h.g.pushHeavyDoor(door)
	if !strings.Contains(h.s.messages[len(h.s.messages)-1], "Strength level of 50") {
		t.Fatalf("heavy door gate: %v", h.s.messages)
	}
	// Ashes grind + dust.
	h.p.Inventory().SetItem(0, game.NewItem(ashesItem, 1))
	h.g.grindAshes(&plugins.PluginItemOnItemEvent{Player: h.p})
	if !h.p.Inventory().Contains(groundAshesItem) {
		t.Fatal("ashes not ground")
	}
	h.g.dustHands(&plugins.PluginItemActionEvent{Player: h.p})
	if h.p.GetAttribute(dustedAttr) != true {
		t.Fatal("hands not dusted")
	}
}

func TestKegsDoubleClickAndFall(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2870, Y: 3540, Z: 1})
	h.p.SetRunEnergy(100)
	h.g.randFloat = func() float64 { return 1 } // never falls by chance
	h.g.randInt = func(min, max int) int { return min }
	ev := &plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 15669}
	h.g.pickUpKeg(ev)
	h.g.pickUpKeg(ev) // double-click before pickup lands
	h.tick(3)
	state := h.g.balancing[h.p]
	if state == nil || state.kegs != 1 {
		t.Fatalf("kegs=%+v want 1", state)
	}
	if h.p.Equipment().ItemAt(game.HeadSlot).ID() != oneBarrelItem {
		t.Fatal("barrel head item missing")
	}
	// Head unequip blocked.
	unequip := &plugins.CanUnequipEvent{Player: h.p, Slot: game.HeadSlot}
	h.g.canUnequip(unequip)
	if unequip.Allow == nil || *unequip.Allow {
		t.Fatal("keg head unequip allowed")
	}
	// Second keg, then equip helmet drops stack and pays ledger.
	h.g.pickUpKeg(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 15670})
	h.tick(3)
	if h.g.balancing[h.p].kegs != 2 {
		t.Fatal("second keg not balanced")
	}
	h.g.canEquip(&plugins.CanEquipEvent{Player: h.p, Slot: game.HeadSlot, Item: game.NewItem(1163, 1)})
	if h.g.balancing[h.p] != nil {
		t.Fatal("stack did not fall on equip")
	}
	if attrInt(h.p, kegLedgerAttr) < 20 {
		t.Fatalf("keg ledger=%d want >=20", attrInt(h.p, kegLedgerAttr))
	}
	// Jimmy scribble moves keg ledger into main ledger.
	before := ledger(h.p)
	kegBefore := attrInt(h.p, kegLedgerAttr)
	h.g.dialogueAction(&game.NpcDialogueActionEvent{Player: h.p, NPCID: jimmyNPC,
		Text: "Jimmy scribbles the tokens in the ledger."})
	if ledger(h.p) != before+kegBefore || attrInt(h.p, kegLedgerAttr) != 0 {
		t.Fatal("jimmy ledger transfer failed")
	}
	// Helmet in pickup window keeps head slot.
	h.p.Equipment().SetItem(game.HeadSlot, game.NewItem(-1, 0))
	h.g.pickUpKeg(&plugins.ObjectInteractionEvent{Player: h.p, ObjectID: 15671})
	h.tick(1)
	h.p.Equipment().SetItem(game.HeadSlot, game.NewItem(1163, 1))
	h.tick(3)
	if h.p.Equipment().ItemAt(game.HeadSlot).ID() != 1163 || h.g.balancing[h.p] != nil {
		t.Fatal("helmet overwritten by keg")
	}
}

func TestCyclopesEntryDrainGrace(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2846, Y: 3540, Z: 2})
	door := &plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2847, Y: 3540, Z: 2}}
	// Not enough tokens.
	h.g.useTopDoor(door)
	if h.g.inside[h.p] != nil {
		t.Fatal("entered without tokens")
	}
	h.advanceDialogue()
	h.p.Inventory().SetItem(0, game.NewItem(tokenItem, 100))
	h.g.useTopDoor(door)
	state := h.g.inside[h.p]
	if state == nil || state.tier != 0 {
		t.Fatalf("room state=%+v want tier 0 (bronze next)", state)
	}
	if tokensCarried(h.p) != 90 {
		t.Fatalf("entry fee: tokens=%d want 90", tokensCarried(h.p))
	}
	h.tick(3) // cross door
	if h.p.Location().X != 2847 {
		t.Fatalf("not inside x=%d", h.p.Location().X)
	}
	// Arriving ticks then minute drain.
	for i := 0; i < 3; i++ {
		h.g.spendTime(h.p)
	}
	state.ticks = 99
	h.g.spendTime(h.p)
	if tokensCarried(h.p) != 80 {
		t.Fatalf("minute drain tokens=%d want 80", tokensCarried(h.p))
	}
	// Run out: grace minute then shown out.
	h.p.Inventory().DeleteNumber(tokenItem, 75) // 5 left
	state.ticks = 199
	h.g.spendTime(h.p)
	if state.graceTicks != minuteTicks {
		t.Fatalf("grace=%d want %d", state.graceTicks, minuteTicks)
	}
	for i := 0; i < minuteTicks+1; i++ {
		h.g.spendTime(h.p)
	}
	if h.g.inside[h.p] != nil || h.p.Location().X != 2846 {
		t.Fatalf("not shown out loc=%v inside=%v", h.p.Location(), h.g.inside[h.p])
	}
}

func TestCyclopesDefenderTierAndDrops(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2850, Y: 3540, Z: 2})
	h.p.Inventory().SetItem(0, game.NewItem(8848, 1)) // mithril owned
	h.p.Inventory().SetItem(1, game.NewItem(tokenItem, 200))
	h.p.SetLocation(game.Location{X: 2846, Y: 3540, Z: 2})
	h.g.useTopDoor(&plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2847, Y: 3540, Z: 2}})
	if h.g.inside[h.p].tier != 5 {
		t.Fatalf("tier=%d want 5 (adamant next)", h.g.inside[h.p].tier)
	}
	h.tick(3)
	h.g.randInt = func(min, max int) int { return 1 } // always drops
	npc := game.NewNPC(2463, game.Location{X: 2850, Y: 3540, Z: 2})
	event := &npcdrops.RollEvent{Killer: h.p, NPC: npc, NpcID: 2463,
		Drops: []npcdrops.Drop{{ItemID: 8844, Amount: 1}, {ItemID: 995, Amount: 10}}}
	h.g.dropDefenders(event)
	found := false
	for _, d := range event.Drops {
		if d.ItemID == 8849 {
			found = true
		}
		if d.ItemID == 8844 {
			t.Fatal("table defender not stripped")
		}
	}
	if !found {
		t.Fatalf("adamant defender not dropped: %v", event.Drops)
	}
	// Winning one does not advance tier until re-entry.
	h.p.Inventory().Adds(8849, 1)
	event2 := &npcdrops.RollEvent{Killer: h.p, NPC: npc, NpcID: 2463}
	h.g.dropDefenders(event2)
	if len(event2.Drops) != 1 || event2.Drops[0].ItemID != 8849 {
		t.Fatalf("tier advanced mid-room: %v", event2.Drops)
	}
	// Basement dragon defender.
	h.g.inside[h.p] = &roomState{room: "basement", tier: dragonTier, graceTicks: -1}
	h.p.SetLocation(game.Location{X: 2920, Y: 9968, Z: 0})
	bnpc := game.NewNPC(2137, game.Location{X: 2920, Y: 9968, Z: 0})
	bevent := &npcdrops.RollEvent{Killer: h.p, NPC: bnpc, NpcID: 2137,
		Drops: []npcdrops.Drop{{ItemID: dragonDefenderItem, Amount: 1}}}
	h.g.dropDefenders(bevent)
	if len(bevent.Drops) != 1 || bevent.Drops[0].ItemID != dragonDefenderItem {
		t.Fatalf("dragon defender: %v", bevent.Drops)
	}
	// Outside room: stripped, no roll.
	delete(h.g.inside, h.p)
	oevent := &npcdrops.RollEvent{Killer: h.p, NPC: bnpc, NpcID: 2137,
		Drops: []npcdrops.Drop{{ItemID: dragonDefenderItem, Amount: 1}}}
	h.g.dropDefenders(oevent)
	if len(oevent.Drops) != 0 {
		t.Fatal("defender dropped outside room")
	}
}

func TestBasementUnlockAndLadder(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2911, Y: 9968, Z: 0})
	door := &plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2911, Y: 9968, Z: 0}}
	h.g.useBasementDoor(door)
	h.advanceDialogue()
	if basementUnlocked(h.p) || h.g.inside[h.p] != nil {
		t.Fatal("basement entered without rune defender")
	}
	h.p.Inventory().SetItem(0, game.NewItem(8850, 1))
	h.p.Inventory().SetItem(1, game.NewItem(tokenItem, 100))
	h.g.useBasementDoor(door)
	if !basementUnlocked(h.p) || h.g.inside[h.p] == nil || h.g.inside[h.p].tier != dragonTier {
		t.Fatal("basement unlock/entry failed")
	}
	h.tick(3) // basement door glide
	// Ladder down/up.
	h.p.SetLocation(game.Location{X: 2833, Y: 3542, Z: 0})
	h.g.climbLadder(&plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2833, Y: 3542, Z: 0}})
	h.tick(2)
	if h.p.Location() != (game.Location{X: 2907, Y: 9968, Z: 0}) {
		t.Fatalf("ladder down loc=%v", h.p.Location())
	}
	h.g.climbLadder(&plugins.ObjectInteractionEvent{Player: h.p, Location: game.Location{X: 2906, Y: 9968, Z: 0}})
	h.tick(2)
	if h.p.Location() != (game.Location{X: 2834, Y: 3542, Z: 0}) {
		t.Fatalf("ladder up loc=%v", h.p.Location())
	}
	// Show defender to Kamfreena/Lorelai.
	h.g.showDefender(&plugins.PluginItemOnNpcEvent{Player: h.p, NpcID: kamfreenaNPC, ItemID: 8850})
	if earnedTier(h.p) != 6 {
		t.Fatal("kamfreena did not remember rune tier")
	}
}

func TestRoomRelogResumeAndTeleportIn(t *testing.T) {
	h := setup(t)
	h.p.SetLocation(game.Location{X: 2850, Y: 3540, Z: 2})
	h.p.Inventory().SetItem(0, game.NewItem(tokenItem, 50))
	// Teleported in: clock starts, no entry fee.
	h.g.spendTime(h.p)
	state := h.g.inside[h.p]
	if state == nil || tokensCarried(h.p) != 50 {
		t.Fatal("teleported-in state/fee wrong")
	}
	state.ticks = 40
	writeRoom(h.p, state)
	// Logout + login resumes same clock.
	h.g.leaveRooms(h.p)
	h.g.resumeRoom(h.p)
	if h.g.inside[h.p] == nil || h.g.inside[h.p].ticks != 40 {
		t.Fatalf("resume ticks=%+v", h.g.inside[h.p])
	}
	// Login inside with no saved state: shown out.
	delete(h.g.inside, h.p)
	h.p.SetAttribute(roomAttr, map[string]any{})
	h.g.resumeRoom(h.p)
	if h.p.Location().X != 2846 {
		t.Fatalf("no-state login not shown out loc=%v", h.p.Location())
	}
	// Corrupt state likewise.
	h.p.SetLocation(game.Location{X: 2850, Y: 3540, Z: 2})
	h.p.SetAttribute(roomAttr, map[string]any{"room": "top", "tier": 99, "ticks": 0, "graceTicks": -1})
	h.g.resumeRoom(h.p)
	if h.p.Location().X != 2846 {
		t.Fatal("corrupt state not shown out")
	}
}

func TestMeleeOnly(t *testing.T) {
	h := setup(t)
	npc := game.NewNPC(2463, game.Location{X: 2850, Y: 3540, Z: 2})
	npc.GetCombat() // binds combatant identity
	for _, ct := range []plugins.CombatType{plugins.CombatTypeRanged, plugins.CombatTypeMagic} {
		hit := game.NewHitDamage(20, game.HitMaskRed)
		h.g.meleeOnly(&plugins.CombatHitDamageEvent{Target: &npc.Mobile, CombatType: ct, Damage: hit})
		if hit.Damage() != 0 {
			t.Fatalf("combat type %d not zeroed", ct)
		}
	}
	hit := game.NewHitDamage(20, game.HitMaskRed)
	h.g.meleeOnly(&plugins.CombatHitDamageEvent{Target: &npc.Mobile, CombatType: plugins.CombatTypeMelee, Damage: hit})
	if hit.Damage() != 20 {
		t.Fatal("melee zeroed")
	}
	armour := game.NewNPC(2456, game.Location{})
	armour.GetCombat()
	hit2 := game.NewHitDamage(20, game.HitMaskRed)
	h.g.meleeOnly(&plugins.CombatHitDamageEvent{Target: &armour.Mobile, CombatType: plugins.CombatTypeMagic, Damage: hit2})
	if hit2.Damage() != 0 {
		t.Fatal("animated armour magic not zeroed")
	}
}

func TestChatter(t *testing.T) {
	h := setup(t)
	shanomi := game.NewNPC(shanomiNPC, game.Location{X: 2854, Y: 3541, Z: 0})
	kamfreena := game.NewNPC(kamfreenaNPC, game.Location{X: 2846, Y: 3539, Z: 2})
	h.g.npcNearFn = func(p *game.Player, ids ...int) *game.NPC {
		for _, id := range ids {
			if id == shanomiNPC {
				return shanomi
			}
			if id == kamfreenaNPC {
				return kamfreena
			}
		}
		return nil
	}
	for i := 0; i < 15; i++ {
		h.g.chatter()
	}
	if got := shanomi.GetForcedChat(); got == nil || *got != shanomiLines[0] {
		t.Fatalf("shanomi chatter=%v", got)
	}
	for i := 0; i < 35; i++ {
		h.g.chatter()
	}
	if kamfreena.GetForcedChat() == nil {
		t.Fatal("kamfreena chatter missing at tick 50")
	}
}

func TestShopsAlreadyBound(t *testing.T) {
	raw, err := os.ReadFile("../../../data/definitions/shops.json")
	if err != nil {
		t.Fatal(err)
	}
	var shops []struct {
		ID              int    `json:"id"`
		Name            string `json:"name"`
		OriginalStock   []any  `json:"originalStock"`
		NpcInteractions []struct {
			NpcIDs     []int `json:"npcIds"`
			OptionSlot int   `json:"optionSlot"`
		} `json:"npcInteractions"`
	}
	if err := json.Unmarshal(raw, &shops); err != nil {
		t.Fatal(err)
	}
	want := map[int]struct {
		name string
		npc  int
	}{
		1370: {"Warrior Guild Armoury", 2471},
		1371: {"Warrior Guild Food Shop", 2469},
		1372: {"Warrior Guild Potion Shop", 2470},
	}
	for _, shop := range shops {
		w, ok := want[shop.ID]
		if !ok {
			continue
		}
		if shop.Name != w.name || len(shop.OriginalStock) == 0 ||
			len(shop.NpcInteractions) != 1 || shop.NpcInteractions[0].NpcIDs[0] != w.npc ||
			shop.NpcInteractions[0].OptionSlot != 3 {
			t.Fatalf("shop %d binding wrong: %+v", shop.ID, shop)
		}
		delete(want, shop.ID)
	}
	if len(want) != 0 {
		t.Fatalf("guild shops missing: %v", want)
	}
}

func TestPluginShape(t *testing.T) {
	if Plugin.Name != "WarriorsGuild" || !Plugin.Members {
		t.Fatal("plugin name/members")
	}
}
