package shantaypass

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages   []string
	varbits    [][2]int
	interfaces []int
	display    [][2]int
	removals   int
	scripts    []int
	subs       [][2]int
	closedSubs []int
	objects    []string
	sounds     []int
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
func (f *fakeSession) SendVarbit(id, v int)    { f.varbits = append(f.varbits, [2]int{id, v}) }
func (f *fakeSession) SendInterface(id int)    { f.interfaces = append(f.interfaces, id) }
func (f *fakeSession) SendInterfaceRemoval()   { f.removals++ }
func (f *fakeSession) CloseSubInterface(u int) { f.closedSubs = append(f.closedSubs, u) }
func (f *fakeSession) SendSound(id, _, _ int)  { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendInterfaceDisplayState(uid int, hide bool) {
	h := 0
	if hide {
		h = 1
	}
	f.display = append(f.display, [2]int{uid, h})
}
func (f *fakeSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) SendSubInterface(uid, group, _ int) {
	f.subs = append(f.subs, [2]int{uid, group})
}
func (f *fakeSession) SendObject(id, x, y, _, _, face int) {
	f.objects = append(f.objects, "add")
	_ = [4]int{id, x, y, face}
}
func (f *fakeSession) SendObjectRemoval(x, y, _, _, face int) {
	f.objects = append(f.objects, "remove")
	_ = [3]int{x, y, face}
}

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

type harness struct {
	s        *state
	p        *game.Player
	sess     *fakeSession
	cycle    int64
	quests   map[string][2]bool // key -> started, complete
	diary    map[string]bool    // tier -> complete
	ironman  string
	variants []string
	diaryEv  []*DiaryTaskEvent
}

func newHarness(at game.Location) *harness {
	h := &harness{quests: map[string][2]bool{}, diary: map[string]bool{}, ironman: "none"}
	h.s = &state{rand: func() float64 { return 0.99 }, picking: map[*game.Player]*pickAttempt{}, membersWorld: true}
	h.s.tasks = game.NewTaskManager()
	h.s.emit = func(name string, payload any) {
		switch name {
		case "quest:is-complete":
			req := payload.(*game.QuestStateRequest)
			req.Complete = h.quests[req.Key][1]
		case "quest:is-started":
			req := payload.(*game.QuestStateRequest)
			req.Started = h.quests[req.Key][0]
		case "diary:is-complete":
			req := payload.(*DiaryCompleteRequest)
			req.Complete = h.diary[req.Tier]
		case "ironman:mode":
			payload.(map[string]any)["mode"] = h.ironman
		case "diary:task":
			h.diaryEv = append(h.diaryEv, payload.(*DiaryTaskEvent))
		case plugins.NpcDialogueStartEventName:
			h.variants = append(h.variants, payload.(*game.StartNamedRequest).Variant)
		}
	}
	h.p = game.NewPlayer("effendi", at)
	h.p.SetRegistered(true)
	h.p.SetItemDefinitions(fakeDefs{})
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

func TestCrossingFor(t *testing.T) {
	if c := crossingFor(game.Location{X: 3302, Y: 3117}); c == nil || !c.desert ||
		c.path != [2][2]int{{3302, 3116}, {3302, 3115}} {
		t.Errorf("southbound = %+v", c)
	}
	if c := crossingFor(game.Location{X: 3305, Y: 3115}); c == nil || c.desert ||
		c.path != [2][2]int{{3305, 3116}, {3305, 3117}} {
		t.Errorf("northbound = %+v", c)
	}
	for _, at := range []game.Location{
		{X: 3301, Y: 3117}, {X: 3306, Y: 3117}, {X: 3303, Y: 3116},
		{X: 3303, Y: 3118}, {X: 3303, Y: 3117, Z: 1},
	} {
		if crossingFor(at) != nil {
			t.Errorf("crossingFor(%v) != nil", at)
		}
	}
}

func TestGateSouthWithPass(t *testing.T) {
	h := newHarness(game.Location{X: 3303, Y: 3117})
	h.give(passID, 1)
	h.p.SetAttribute(warningsAttribute, warningOff)
	if !h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p}) {
		t.Fatal("goThrough refused")
	}
	h.tick(1) // cross -> first step onto the gate row
	if h.p.Location().Y != gateY {
		t.Fatalf("after tick 1 y = %d, want %d", h.p.Location().Y, gateY)
	}
	if h.p.Inventory().GetAmount(passID) != 0 || !h.said(passTakenMessage) {
		t.Fatal("pass not taken")
	}
	h.tick(1)
	if h.p.Location().Y != gateY-1 {
		t.Fatalf("after tick 2 y = %d", h.p.Location().Y)
	}
	h.tick(1)
	if q := h.p.MovementQueue(); q != nil && q.IsMovementBlocked() {
		t.Fatal("movement still blocked")
	}
}

func TestGateSouthNoPassAndEliteDiary(t *testing.T) {
	h := newHarness(game.Location{X: 3303, Y: 3117})
	h.p.SetAttribute(warningsAttribute, warningOff)
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(3)
	if h.p.Location().Y != 3117 {
		t.Fatalf("crossed without a pass: %v", h.p.Location())
	}
	h.diary["elite"] = true
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(3)
	if h.p.Location().Y != gateY-1 {
		t.Fatalf("elite diary did not cross: %v", h.p.Location())
	}
	if h.said(passTakenMessage) {
		t.Fatal("pass-taken message on elite diary crossing")
	}
}

func TestGateWarningFlow(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3117})
	h.give(passID, 1)
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(1)
	if len(h.sess.interfaces) != 1 || h.sess.interfaces[0] != warningInterface {
		t.Fatalf("interfaces = %v", h.sess.interfaces)
	}
	if warningsShown(h.p) != 1 || len(h.sess.varbits) != 1 || h.sess.varbits[0] != [2]int{warningVarbit, 1} {
		t.Fatalf("warnings = %d varbits = %v", warningsShown(h.p), h.sess.varbits)
	}
	// Stay out: no crossing.
	h.s.warningClick(&plugins.InterfaceActionClickEvent{
		Player: h.p, ButtonID: (warningInterface << 16) | warningStayOut})
	if h.p.Location().Y != 3117 || h.sess.removals != 1 {
		t.Fatal("stay-out crossed or did not close")
	}
	// Again, proceed this time.
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(1)
	h.s.warningClick(&plugins.InterfaceActionClickEvent{
		Player: h.p, ButtonID: (warningInterface << 16) | warningProceed})
	if h.p.Location().Y != gateY {
		t.Fatalf("proceed did not step: %v", h.p.Location())
	}
	h.tick(2)
	if h.p.Location().Y != gateY-1 {
		t.Fatalf("proceed did not cross: %v", h.p.Location())
	}
}

func TestGateWarningDontAsk(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3117})
	h.give(passID, 1)
	h.p.SetAttribute(warningsAttribute, warningOfferToggle)
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(1)
	if len(h.sess.display) != 1 || h.sess.display[0] != [2]int{warningDontAskLayer, 0} {
		t.Fatalf("display = %v", h.sess.display)
	}
	if warningsShown(h.p) != warningOfferToggle {
		t.Fatal("showing counted past the toggle offer")
	}
	h.s.warningClick(&plugins.InterfaceActionClickEvent{
		Player: h.p, ButtonID: (warningInterface << 16) | warningDontAsk})
	if warningsShown(h.p) != warningOff || !h.said(toggledOffMessage) {
		t.Fatal("don't-ask did not toggle off")
	}
	// Login restores the varbit.
	h.sess.varbits = nil
	h.s.restoreWarningVarbit(&plugins.PlayerLoginEvent{Player: h.p, Username: "effendi"})
	if len(h.sess.varbits) != 1 || h.sess.varbits[0] != [2]int{warningVarbit, warningOff} {
		t.Fatalf("login varbits = %v", h.sess.varbits)
	}
}

func TestGateNorthFreeAndRobesTask(t *testing.T) {
	h := newHarness(game.Location{X: 3303, Y: 3115})
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(3)
	if h.p.Location().Y != 3117 || len(h.sess.interfaces) != 0 {
		t.Fatalf("northbound = %v interfaces %v", h.p.Location(), h.sess.interfaces)
	}
	// South in desert robes emits the diary task.
	h.p.SetLocation(game.Location{X: 3303, Y: 3117})
	h.p.SetAttribute(warningsAttribute, warningOff)
	h.give(passID, 1)
	h.p.Equipment().Set(game.BodySlot, game.NewItem(desertShirtID, 1))
	h.p.Equipment().Set(game.LegSlot, game.NewItem(desertRobeID, 1))
	h.p.Equipment().Set(game.FeetSlot, game.NewItem(desertBootsID, 1))
	h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p})
	h.tick(3)
	if len(h.diaryEv) != 1 || h.diaryEv[0].Task != desertRobesTask {
		t.Fatalf("diary events = %v", h.diaryEv)
	}
}

func TestGuardPass(t *testing.T) {
	h := newHarness(game.Location{X: 3300, Y: 3120})
	h.give(passID, 1)
	h.p.SetAttribute(warningsAttribute, warningOff)
	if !h.s.passGuard(&plugins.NpcInteractionEvent{Player: h.p}) {
		t.Fatal("passGuard refused north of gate")
	}
	h.tick(10)
	if h.p.Location() != (game.Location{X: 3302, Y: gateY - 1}) {
		t.Fatalf("guard pass ended at %v", h.p.Location())
	}
	h.p.SetLocation(game.Location{X: 3303, Y: gateY - 1})
	if h.s.passGuard(&plugins.NpcInteractionEvent{Player: h.p}) {
		t.Fatal("passGuard accepted south of gate")
	}
}

func TestConditions(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112})
	h.give(coinsID, 5)
	h.p.Bank(0).SetItem(0, game.NewItem(coinsID, 7))
	c := h.s.conditions(h.p)
	checks := map[string]bool{
		"The first time talking to Shantay:":                                                 true,
		"Subsequent times talking to Shantay:":                                               false,
		"If the player has 5 coins:":                                                         true,
		"If the player has 5 coins in their bank:":                                           true,
		"If the player is on a Free-to-play world:":                                          false,
		"If the player is not on a Free-to-play world, has 5 coins and has inventory space:": true,
		"If the player has not completed The Tourist Trap:":                                  true,
		"If the player is not in trouble with Shantay:":                                      true,
	}
	for text, want := range checks {
		if c[text] != want {
			t.Errorf("condition %q = %v, want %v", text, c[text], want)
		}
	}
	h.ironman = "ultimate"
	if !h.s.conditions(h.p)["If the player does not have 5 coins in their bank, or they are an Ultimate Ironman:"] {
		t.Error("ultimate ironman bank condition false")
	}
	h.s.membersWorld = false
	c = h.s.conditions(h.p)
	if !c["If the player is on a Free-to-play world:"] ||
		c["If the player is not on a Free-to-play world, has 5 coins and has inventory space:"] {
		t.Error("free-to-play conditions wrong")
	}
}

func actionEvent(p *game.Player, kind, text string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, DefinitionName: shantayName, Kind: kind, Text: text}
}

func TestDialogueActions(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112})
	h.give(coinsID, 12)
	ev := actionEvent(h.p, "message", purchaseMessage)
	h.s.dialogueAction(ev)
	if coins(h.p) != 7 || h.p.Inventory().GetAmount(passID) != 1 ||
		ev.Box == nil || len(ev.Box.Items) != 1 || ev.Box.Items[0] != passID {
		t.Fatalf("purchase: coins %d pass %d box %+v", coins(h.p), h.p.Inventory().GetAmount(passID), ev.Box)
	}
	h.s.dialogueAction(actionEvent(h.p, "message", handOverMessage))
	if coins(h.p) != 2 {
		t.Fatalf("hand-over coins = %d", coins(h.p))
	}
	h.p.SetAttribute(jailedAttribute, true)
	h.s.dialogueAction(actionEvent(h.p, "message", unlockMessage))
	if boolAttr(h.p, jailedAttribute) {
		t.Fatal("unlock did not release")
	}
	// Bank opens a tick later.
	ev = &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: shantayName,
		Action: "open_interface", Target: "Bank"}
	h.s.dialogueAction(ev)
	if !ev.Handled || !ev.End {
		t.Fatal("bank action not handled/ended")
	}
	h.tick(1)
	if h.p.GetInterfaceId() != game.BankMainInterfaceID {
		t.Fatalf("interface = %d, bank not open", h.p.GetInterfaceId())
	}
}

func TestPurchaseFullInventory(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112})
	h.give(coinsID, 5)
	for h.p.Inventory().GetFreeSlots() > 0 {
		h.give(lockpickID, 1)
	}
	ev := actionEvent(h.p, "message", purchaseMessage)
	h.s.dialogueAction(ev)
	if !ev.End || coins(h.p) != 5 || !h.said("You cannot hold any more Shantay passes.") {
		t.Fatal("full-inventory purchase not refused")
	}
}

func TestDialogueLineAndBuyPass(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112})
	ev := &game.NpcDialogueLineEvent{Player: h.p, DefinitionName: shantayName, Text: introduction}
	ev.Step.NPCText = introduction
	h.s.dialogueLine(ev)
	if !boolAttr(h.p, metAttribute) {
		t.Fatal("introduction did not set met")
	}
	ev = &game.NpcDialogueLineEvent{Player: h.p, DefinitionName: shantayName,
		Text: "Guards arrest [him/her]!"}
	h.s.dialogueLine(ev)
	if strings.Contains(ev.Text, himOrHer) {
		t.Fatalf("pronoun not replaced: %q", ev.Text)
	}
	if !h.s.buyPass(&plugins.NpcInteractionEvent{Player: h.p}) ||
		len(h.variants) != 1 || h.variants[0] != "buy-pass-dialogue" {
		t.Fatalf("buy-pass variants = %v", h.variants)
	}
}

func TestJailLockUpAndDoor(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112})
	ev := actionEvent(h.p, "action", jailAction)
	h.s.dialogueAction(ev)
	if !ev.Handled || !boolAttr(h.p, jailedAttribute) {
		t.Fatal("jail action did not lock up")
	}
	h.tick(arrestDelay)
	if h.p.Location() != (game.Location{X: 3296, Y: 3124}) {
		t.Fatalf("cell tile = %v", h.p.Location())
	}
	if len(h.variants) != 1 || h.variants[0] != arrestedVariant {
		t.Fatalf("variants = %v", h.variants)
	}
	// Locked door from inside.
	door := &plugins.ObjectInteractionEvent{Player: h.p,
		Location: game.Location{X: prisonDoorX, Y: prisonDoorY}}
	if !h.s.openPrisonDoor(door) {
		t.Fatal("prison door refused")
	}
	h.tick(1)
	if h.p.Location().X != prisonDoorX || len(h.variants) != 2 || h.variants[1] != lockedVariant {
		t.Fatalf("locked door: at %v variants %v", h.p.Location(), h.variants)
	}
	// Released: step through, door swings and closes.
	h.s.release(h.p)
	h.s.openPrisonDoor(door)
	if h.p.Location().X != openPrisonDoorX {
		t.Fatalf("released step = %v", h.p.Location())
	}
	if len(h.sess.objects) != 3 || len(h.sess.sounds) == 0 {
		t.Fatalf("swing sends = %v sounds %v", h.sess.objects, h.sess.sounds)
	}
	h.tick(doorOpenTicks)
	if len(h.sess.objects) != 5 {
		t.Fatalf("door did not close: %v", h.sess.objects)
	}
	// Escaped players get the escaped variant instead.
	h.p.SetAttribute(escapedAttribute, true)
	h.s.openPrisonDoor(door)
	if h.variants[len(h.variants)-1] != escapedVariant {
		t.Fatalf("variants = %v", h.variants)
	}
}

func TestPortSarim(t *testing.T) {
	h := newHarness(game.Location{X: 3296, Y: 3124})
	ev := &game.NpcDialogueActionEvent{Player: h.p, DefinitionName: shantayName,
		Action: "teleport", Target: "Port Sarim jail"}
	h.s.dialogueAction(ev)
	if !ev.Handled || !boolAttr(h.p, prisonerAttribute) {
		t.Fatal("port sarim teleport not handled")
	}
	h.tick(2)
	if h.p.Location() != (game.Location{X: 3014, Y: 3180}) {
		t.Fatalf("port sarim tile = %v", h.p.Location())
	}
	if len(h.sess.subs) == 0 || h.sess.subs[0][1] != fadeOverlay {
		t.Fatalf("fade subs = %v", h.sess.subs)
	}
	door := &plugins.ObjectInteractionEvent{Player: h.p,
		Location: game.Location{X: portSarimDoorX, Y: portSarimDoorY}}
	if !h.s.openPortSarimDoor(door) || !h.said("The door seems to be fairly well locked.") {
		t.Fatal("port sarim open not refused")
	}
	// Pick with a lockpick and a sure roll.
	h.give(lockpickID, 1)
	h.s.rand = func() float64 { return 0 }
	xpBefore := h.p.Skills().Experience(game.SkillThieving)
	if !h.s.pickPortSarimLock(door) {
		t.Fatal("pick refused inside")
	}
	h.tick(1)
	if !h.said("You pick the lock on the prison door.") {
		t.Fatalf("messages = %v", h.sess.messages)
	}
	if got := h.p.Skills().Experience(game.SkillThieving) - xpBefore; got != pickLockXP {
		t.Fatalf("pick xp = %d", got)
	}
	h.tick(1)
	if h.p.Location().Y != portSarimDoorY {
		t.Fatalf("picked step = %v", h.p.Location())
	}
	// From outside, picking is refused.
	h.p.SetLocation(game.Location{X: 3014, Y: 3184})
	h.s.pickPortSarimLock(door)
	if !h.said("You simply cannot find a way to pick the lock from this side.") {
		t.Fatal("outside pick not refused")
	}
}

func TestPickLockRetriesAndSupersede(t *testing.T) {
	h := newHarness(game.Location{X: 3014, Y: 3181})
	door := &plugins.ObjectInteractionEvent{Player: h.p,
		Location: game.Location{X: portSarimDoorX, Y: portSarimDoorY}}
	h.s.pickPortSarimLock(door)
	h.s.pickPortSarimLock(door) // supersedes the first chain
	h.tick(1)
	attempts := 0
	for _, m := range h.sess.messages {
		if m == "You attempt to pick the lock on the door." {
			attempts++
		}
	}
	if attempts != 1 {
		t.Fatalf("attempts after supersede = %d", attempts)
	}
	h.tick(pickLockRetryTicks)
	attempts = 0
	for _, m := range h.sess.messages {
		if m == "You attempt to pick the lock on the door." {
			attempts++
		}
	}
	if attempts != 2 {
		t.Fatalf("attempts after retry window = %d", attempts)
	}
}

func TestPickChance(t *testing.T) {
	h := newHarness(game.Location{X: 3014, Y: 3181})
	if got := pickChance(h.p, 0); got != 0 {
		t.Errorf("level 1 first = %v", got)
	}
	if got := pickChance(h.p, 4); got != 0.82 {
		t.Errorf("level 1 ramped = %v", got)
	}
	h.p.Skills().SetCurrentLevel(game.SkillThieving, 99, false)
	if got := pickChance(h.p, 0); got != 0.39 {
		t.Errorf("level 99 first = %v", got)
	}
	h.give(lockpickID, 1)
	if got := pickChance(h.p, 0); got != 1.17 {
		t.Errorf("level 99 lockpick first = %v", got)
	}
}

func TestCellEscape(t *testing.T) {
	h := newHarness(game.Location{X: 3304, Y: 3112}) // outside the cell
	h.p.SetAttribute(jailedAttribute, true)
	area := cellArea("test", shantayCell, jailedAttribute)
	area.PostLeaveHook(h.p, true) // logout is not an escape
	if boolAttr(h.p, escapedAttribute) || !boolAttr(h.p, jailedAttribute) {
		t.Fatal("logout counted as escape")
	}
	area.PostLeaveHook(h.p, false)
	if !boolAttr(h.p, escapedAttribute) || boolAttr(h.p, jailedAttribute) {
		t.Fatal("leaving cell not an escape")
	}
	// Still inside: no escape.
	h2 := newHarness(game.Location{X: 3296, Y: 3124})
	h2.p.SetAttribute(jailedAttribute, true)
	area.PostLeaveHook(h2.p, false)
	if boolAttr(h2.p, escapedAttribute) {
		t.Fatal("inside counted as escape")
	}
}
