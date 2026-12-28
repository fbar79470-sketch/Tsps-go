// Prayer behaviour tests (fixtures only, no live server).
package prayer

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// ---- fixtures ----

type typedMessage struct {
	chatType int
	message  string
}

// fakeSession is a minimal DialogueSender + ChatMessageSender
// + SoundSender for the prompt and message tests: it embeds
// the (nil) SessionPort interface to satisfy the
// Player.Session field type and records the chatbox group so
// the prompt registry's ownership check sees group 219
// mounted (the ladders fakeSession precedent).
type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	typed     []typedMessage
	sounds    []int
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(string, int)                         {}
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)             {}
func (s *fakeSession) SendInterfaceScript(int)                        {}
func (s *fakeSession) SendInterfaceRemoval()                          { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasTyped(chatType int, want string) bool {
	for _, m := range s.typed {
		if m.chatType == chatType && strings.Contains(m.message, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasSound(id int) bool {
	for _, got := range s.sounds {
		if got == id {
			return true
		}
	}
	return false
}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillPrayer, 1)
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func give(p *game.Player, id, amount int) {
	for i := 0; i < amount; i++ {
		p.Inventory().Add(game.NewItem(id, 1), true)
	}
}

func slotOf(p *game.Player, id int) int {
	for i, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			return i
		}
	}
	return -1
}

func countItem(p *game.Player, id int) int {
	n := 0
	for _, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			n += item.Amount()
		}
	}
	return n
}

func prayerXP(p *game.Player) int { return p.Skills().Experience(game.SkillPrayer) }

type emittedEvent struct {
	name    string
	payload any
}

// emittedList is the recorded custom-event stream.
type emittedList []emittedEvent

func (e *emittedList) find(name string) []any {
	var out []any
	for _, ev := range *e {
		if ev.name == name {
			out = append(out, ev.payload)
		}
	}
	return out
}

// newTestPrayer builds an instance over fixture tables with
// a capturing emit func.
func newTestPrayer(t *testing.T) (*prayer, *emittedList) {
	t.Helper()
	var emitted emittedList
	pr := newPrayer()
	pr.tables = loadFixtureTables(t)
	pr.emit = func(name string, payload any) {
		emitted = append(emitted, emittedEvent{name: name, payload: payload})
	}
	return pr, &emitted
}

// withCycle installs a controllable world cycle for the
// click-delay stopwatch and restores it afterwards (the
// forcemovement_test.go precedent).
func withCycle(t *testing.T, cycle *int64) {
	t.Helper()
	game.SetCombatCycleSource(func() int64 { return *cycle })
	t.Cleanup(func() { game.SetCombatCycleSource(nil) })
}

// TestAwardFloatEpsilon pins gap 36(m) at the bury award:
// a scale product a float hair below a whole tenth
// (1600 x 1.025 = 1639.999...) must pay 164 XP, not 163
// (TS SkillManager's +1e-6 sanitize epsilon).
func TestAwardFloatEpsilon(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	scale := float64(41) / float64(40) // 1.025 at runtime
	if got := int(float64(1600) * scale); got != 1639 {
		t.Fatalf("precondition: int(1600*1.025) = %d, want 1639 (the undershoot)", got)
	}
	before := p.Skills().Experience(game.SkillPrayer)
	pr.award(p, 526, 1600, 0, scale)
	if got := p.Skills().Experience(game.SkillPrayer); got != before+164 {
		t.Fatalf("Prayer XP = %d, want %d", got, before+164)
	}
}

func buryEvent(p *game.Player, itemID, slot int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{
		Player:      p,
		InterfaceID: game.InventoryInterfaceID,
		ItemID:      itemID,
		Slot:        slot,
		ClickType:   1,
	}
}

// newTestHub builds a hub holding the prayer instance (and
// any extra plugins), with the given plugin config,
// TaskManager, and prompt registry installed, and loads it.
func newTestHub(t *testing.T, pr *prayer, cfg map[string]any, tasks *game.TaskManager, prompts *game.MultiChatboxPrompt, extra ...plugins.Plugin) *plugins.Hub {
	t.Helper()
	all := append([]plugins.Plugin{pr.plugin()}, extra...)
	hub := plugins.NewHub(all, plugins.HubOptions{
		Logger:       log.New(io.Discard, "", 0),
		PluginConfig: cfg,
	})
	if tasks != nil {
		hub.SetTaskManager(tasks)
	}
	if prompts != nil {
		hub.SetMultiChatboxPrompt(prompts)
	}
	hub.Load()
	return hub
}

// fakeObjectDef is a plugins.ObjectDefinition naming one object.
type fakeObjectDef struct {
	id           int
	name         string
	interactions []string
}

func (d fakeObjectDef) ID() int                { return d.id }
func (d fakeObjectDef) Name() string           { return d.name }
func (d fakeObjectDef) SizeX() int             { return 1 }
func (d fakeObjectDef) SizeY() int             { return 1 }
func (d fakeObjectDef) BlockingMask() int      { return 0 }
func (d fakeObjectDef) Interactions() []string { return d.interactions }

func (d fakeObjectDef) IsClippedDecoration() bool { return false }

func objectEvent(p *game.Player, name string, interactions []string, objectID int, clickType int, loc game.Location) *plugins.ObjectInteractionEvent {
	obj := game.NewGameObject(objectID, loc, 10, 0, nil)
	return &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     obj,
		Definition: fakeObjectDef{id: objectID, name: name, interactions: interactions},
		ObjectID:   objectID,
		ClickType:  clickType,
		Location:   loc,
	}
}

func TestPluginMetadata(t *testing.T) {
	if Plugin.Name != "Prayer" {
		t.Errorf("Plugin.Name = %q, want %q", Plugin.Name, "Prayer")
	}
	want := "Burying bones and scattering demonic ashes for Prayer XP, with events other plugins use to bury, offer or restore prayer."
	if Plugin.Description != want {
		t.Errorf("Plugin.Description = %q, want %q", Plugin.Description, want)
	}
}

// ---- bury once ----

func TestBuryOnceTickOrder(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	tasks := game.NewTaskManager()
	pr.tasks = tasks
	p, sess := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 1)

	if !pr.buryBone(buryEvent(p, bones, slotOf(p, bones))) {
		t.Fatal("buryBone(bones) = false, want true (claimed)")
	}
	// Click tick: dig message + XP + bone consumed +
	// animation + sound; the bury message is NOT yet sent.
	if countItem(p, bones) != 0 {
		t.Errorf("bones after click = %d, want 0", countItem(p, bones))
	}
	if prayerXP(p) != 4 {
		t.Errorf("prayer XP after click = %d, want 4", prayerXP(p))
	}
	if !sess.hasTyped(spamChatType, DigMessage) {
		t.Errorf("typed messages = %v, want the dig line", sess.typed)
	}
	if sess.hasTyped(spamChatType, BuryMessage) {
		t.Errorf("typed messages = %v, want no bury line yet", sess.typed)
	}
	if p.Animation() == nil || p.Animation().ID != BuryAnimation {
		t.Errorf("animation = %v, want %d", p.Animation(), BuryAnimation)
	}
	if !sess.hasSound(2738) {
		t.Errorf("sounds = %v, want 2738 (BURY_BONES)", sess.sounds)
	}
	buried := emitted.find(BuriedEventName)
	if len(buried) != 1 {
		t.Fatalf("prayer:buried emits = %d, want 1", len(buried))
	}
	if ev, ok := buried[0].(*BuriedEvent); !ok || ev.ItemID != bones {
		t.Errorf("prayer:buried payload = %#v, want item %d", buried[0], bones)
	}
	// Next tick: the bury message arrives, exactly once.
	tasks.Process(1)
	if !sess.hasTyped(spamChatType, BuryMessage) {
		t.Errorf("typed messages after tick = %v, want the bury line", sess.typed)
	}
	n := 0
	for _, m := range sess.typed {
		if m.message == BuryMessage {
			n++
		}
	}
	if n != 1 {
		t.Errorf("bury lines = %d, want 1", n)
	}
	tasks.Process(2)
	n = 0
	for _, m := range sess.typed {
		if m.message == BuryMessage {
			n++
		}
	}
	if n != 1 {
		t.Errorf("bury lines after a second tick = %d, want 1", n)
	}
}

func TestBuryOnceClickDelay(t *testing.T) {
	pr, _ := newTestPrayer(t)
	cycle := int64(0)
	withCycle(t, &cycle)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 2)

	if !pr.buryBone(buryEvent(p, bones, slotOf(p, bones))) {
		t.Fatal("first bury = false")
	}
	if countItem(p, bones) != 1 {
		t.Fatalf("bones after first bury = %d, want 1", countItem(p, bones))
	}
	// Same cycle: the delay swallows the click (claimed,
	// nothing consumed).
	if !pr.buryBone(buryEvent(p, bones, slotOf(p, bones))) {
		t.Error("second bury same cycle = false, want true (claimed but delayed)")
	}
	if countItem(p, bones) != 1 || prayerXP(p) != 4 {
		t.Errorf("after delayed click: bones %d xp %d, want 1/4", countItem(p, bones), prayerXP(p))
	}
	// Two ticks (1200 ms) later the click lands.
	cycle = 2
	if !pr.buryBone(buryEvent(p, bones, slotOf(p, bones))) {
		t.Fatal("bury after delay = false")
	}
	if countItem(p, bones) != 0 || prayerXP(p) != 8 {
		t.Errorf("after delayed bury: bones %d xp %d, want 0/8", countItem(p, bones), prayerXP(p))
	}
}

func TestBuryLevelGate(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 69)
	superior := fixtureID("dragon_bones_superior")
	give(p, superior, 1)

	if !pr.buryBone(buryEvent(p, superior, slotOf(p, superior))) {
		t.Fatal("bury superior at 69 = false, want true (claimed refusal)")
	}
	if !sess.hasMessage("You need a Prayer level of 70 to bury these bones.") {
		t.Errorf("messages = %v, want the level-gate line", sess.messages)
	}
	if countItem(p, superior) != 1 || prayerXP(p) != 0 {
		t.Errorf("after refusal: bones %d xp %d, want 1/0", countItem(p, superior), prayerXP(p))
	}
	// At 70 the same bone buries.
	setLevel(p, game.SkillPrayer, 70)
	if !pr.buryBone(buryEvent(p, superior, slotOf(p, superior))) {
		t.Fatal("bury superior at 70 = false")
	}
	if countItem(p, superior) != 0 || prayerXP(p) != 150 {
		t.Errorf("after bury at 70: bones %d xp %d, want 0/150", countItem(p, superior), prayerXP(p))
	}
}

func TestBuryStaleSlotAndNonBone(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 1)
	// Slot 0 holds bones; claiming slot 1 (empty) for the
	// same id is claimed but consumes nothing.
	if !pr.buryBone(buryEvent(p, bones, 1)) {
		t.Error("bury with a stale slot = false, want true (claimed)")
	}
	if countItem(p, bones) != 1 || prayerXP(p) != 0 {
		t.Errorf("after stale-slot click: bones %d xp %d, want 1/0", countItem(p, bones), prayerXP(p))
	}
	// A non-bone falls through to the next handler.
	if pr.buryBone(buryEvent(p, 1234, 0)) {
		t.Error("buryBone(unknown item) = true, want false")
	}
	// Ground-only bones never bury from the inventory.
	bull := fixtureID("bull_bones")
	give(p, bull, 1)
	if pr.buryBone(buryEvent(p, bull, slotOf(p, bull))) {
		t.Error("buryBone(bull bones in inventory) = true, want false")
	}
	if countItem(p, bull) != 1 {
		t.Errorf("bull bones after inventory click = %d, want 1", countItem(p, bull))
	}
}

func TestNilTablesNoPanic(t *testing.T) {
	pr := newPrayer()
	p, _ := newTestPlayer("alice")
	if pr.buryBone(buryEvent(p, 526, 0)) {
		t.Error("buryBone with nil tables = true, want false")
	}
	if pr.scatterAshes(buryEvent(p, 2578, 0)) {
		t.Error("scatterAshes with nil tables = true, want false")
	}
	req := &BoneRequest{ItemID: 526}
	pr.boneRequest(req)
	if req.Bone != nil {
		t.Errorf("boneRequest with nil tables = %+v, want nil", req.Bone)
	}
}

// ---- scatter ----

func TestScatterAshesSameTick(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, sess := newTestPlayer("alice")
	ashes := fixtureID("fiendish_ashes")
	give(p, ashes, 1)

	if !pr.scatterAshes(buryEvent(p, ashes, slotOf(p, ashes))) {
		t.Fatal("scatterAshes(fiendish) = false, want true")
	}
	if countItem(p, ashes) != 0 {
		t.Errorf("ashes after scatter = %d, want 0", countItem(p, ashes))
	}
	if prayerXP(p) != 10 {
		t.Errorf("prayer XP after scatter = %d, want 10", prayerXP(p))
	}
	// Same-tick resolution: message, animation and sound
	// all arrive on the click's tick.
	if !sess.hasTyped(spamChatType, ScatterMessage) {
		t.Errorf("typed messages = %v, want the scatter line", sess.typed)
	}
	if p.Animation() == nil || p.Animation().ID != ScatterAnimation {
		t.Errorf("animation = %v, want %d", p.Animation(), ScatterAnimation)
	}
	if !sess.hasSound(ScatterSoundID) {
		t.Errorf("sounds = %v, want %d", sess.sounds, ScatterSoundID)
	}
	// Bones do not scatter; ashes do not bury.
	if pr.scatterAshes(buryEvent(p, fixtureID("bones"), 0)) {
		t.Error("scatterAshes(bones) = true, want false")
	}
	if pr.buryBone(buryEvent(p, ashes, 0)) {
		t.Error("buryBone(ashes) = true, want false")
	}
}

func TestScatterClickDelay(t *testing.T) {
	pr, _ := newTestPrayer(t)
	cycle := int64(0)
	withCycle(t, &cycle)
	p, _ := newTestPlayer("alice")
	ashes := fixtureID("fiendish_ashes")
	give(p, ashes, 2)
	if !pr.scatterAshes(buryEvent(p, ashes, slotOf(p, ashes))) {
		t.Fatal("first scatter = false")
	}
	if !pr.scatterAshes(buryEvent(p, ashes, slotOf(p, ashes))) {
		t.Error("second scatter same cycle = false, want true (claimed but delayed)")
	}
	if countItem(p, ashes) != 1 {
		t.Errorf("ashes after delayed scatter = %d, want 1", countItem(p, ashes))
	}
}

// ---- sequential burial ----

func TestSequentialBurialThroughHub(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, map[string]any{SequentialBuryingConfig: true}, nil, nil)
	p, sess := newTestPlayer("alice")
	bones := fixtureID("bones")
	big := fixtureID("big_bones")
	give(p, bones, 3)
	give(p, big, 1)
	// Slot order: bones, bones, bones, big bones.
	if !hub.EmitItemAction(buryEvent(p, bones, 0)) {
		t.Fatal("EmitItemAction(bury) = false, want the click claimed")
	}
	if pr.sessions[p] == nil {
		t.Fatal("no burial session after a sequential bury click")
	}
	if p.Animation() == nil || p.Animation().ID != BuryAnimation {
		t.Errorf("animation after click = %v, want %d", p.Animation(), BuryAnimation)
	}
	// Tick 1: nothing resolves yet (first burial at +2).
	pr.processTick(1)
	if prayerXP(p) != 0 || countItem(p, bones) != 3 {
		t.Errorf("after tick 1: xp %d bones %d, want 0/3", prayerXP(p), countItem(p, bones))
	}
	// Ticks 2, 4, 6, 8 resolve the four bones in slot order.
	for _, want := range []struct {
		tick int64
		xp   int
		bone int
		big  int
	}{
		{2, 4, 2, 1},
		{4, 8, 1, 1},
		{6, 12, 0, 1},
		{8, 27, 0, 0},
	} {
		pr.processTick(want.tick)
		if prayerXP(p) != want.xp || countItem(p, bones) != want.bone || countItem(p, big) != want.big {
			t.Errorf("after tick %d: xp %d bones %d big %d, want %d/%d/%d",
				want.tick, prayerXP(p), countItem(p, bones), countItem(p, big),
				want.xp, want.bone, want.big)
		}
	}
	if pr.sessions[p] != nil {
		t.Error("session still present after the last bone")
	}
	if p.GetSkill() != nil {
		t.Error("skill slot still set after the last bone")
	}
	// Both messages per bone, on the resolving ticks.
	n := 0
	for _, m := range sess.typed {
		if m.message == BuryMessage {
			n++
		}
	}
	if n != 4 {
		t.Errorf("bury lines = %d, want 4", n)
	}
}

func TestSequentialBurialOffByDefault(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 3)
	if !hub.EmitItemAction(buryEvent(p, bones, 0)) {
		t.Fatal("EmitItemAction(bury) = false")
	}
	if pr.sessions[p] != nil {
		t.Error("a session started with sequential burying off")
	}
	if countItem(p, bones) != 2 || prayerXP(p) != 4 {
		t.Errorf("after one default bury: bones %d xp %d, want 2/4", countItem(p, bones), prayerXP(p))
	}
}

func TestSequentialWalkAwayStops(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 2)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if pr.sessions[p] == nil {
		t.Fatal("no session after the sequential click")
	}
	// Walk away before the first burial resolves.
	p.MovementQueue().AddCheckpoint(game.Location{X: 3201, Y: 3200, Z: 0})
	pr.processTick(2)
	if pr.sessions[p] != nil {
		t.Error("session still present after walking away")
	}
	if p.GetSkill() != nil {
		t.Error("skill slot still set after walking away")
	}
	if p.Animation() == nil || p.Animation().ID != game.ResetAnimationID {
		t.Errorf("animation after stop = %v, want the reset animation", p.Animation())
	}
	if countItem(p, bones) != 2 || prayerXP(p) != 0 {
		t.Errorf("after walk-away: bones %d xp %d, want 2/0 (the bone is kept)", countItem(p, bones), prayerXP(p))
	}
}

func TestSequentialDeathStops(t *testing.T) {
	pr, _ := newTestPrayer(t)
	cycle := int64(0)
	withCycle(t, &cycle)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 2)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if pr.sessions[p] == nil {
		t.Fatal("no session after the sequential click")
	}
	// Death (hitpoints 0) stops the burial on the next tick.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	pr.processTick(2)
	if pr.sessions[p] != nil {
		t.Error("session still present after death")
	}
	if countItem(p, bones) != 2 {
		t.Errorf("bones after death stop = %d, want 2", countItem(p, bones))
	}
	// The death hook stops it directly too.
	cycle = 2
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if pr.sessions[p] == nil {
		t.Fatal("no session after the second sequential click")
	}
	pr.stopBurialOnDeath(&plugins.PlayerDeathEvent{Player: p})
	if pr.sessions[p] != nil {
		t.Error("session still present after the death hook")
	}
}

func TestStopBurialOnLogoutDisconnect(t *testing.T) {
	pr, _ := newTestPrayer(t)
	cycle := int64(0)
	withCycle(t, &cycle)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 1)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	pr.stopBurialOnLogout(&plugins.PlayerLogoutEvent{Player: p, Username: "alice"})
	if pr.sessions[p] != nil {
		t.Error("session still present after logout")
	}
	cycle = 2
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	pr.stopBurialOnDisconnect(&plugins.PlayerDisconnectEvent{Player: p, Username: "alice"})
	if pr.sessions[p] != nil {
		t.Error("session still present after disconnect")
	}
}

func TestInterruptBurialForItem(t *testing.T) {
	pr, _ := newTestPrayer(t)
	cycle := int64(0)
	withCycle(t, &cycle)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 1)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	start := func() {
		cycle += 2
		pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
		if pr.sessions[p] == nil {
			t.Fatal("no session after the sequential click")
		}
	}
	start()
	pr.interruptBurialForItem(&plugins.CanUseItemEvent{Player: p, Action: "action"})
	if pr.sessions[p] != nil {
		t.Error("session still present after an item use")
	}
	start()
	pr.interruptBurialForItem(&plugins.CanUseItemEvent{Player: p, Action: "bonus"})
	if pr.sessions[p] == nil {
		t.Error("session stopped by a bonus action (merely calculating bonuses)")
	}
}

func TestLevelUpPauseHoldsSession(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 2)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	sess := pr.sessions[p]
	if sess == nil {
		t.Fatal("no session after the sequential click")
	}
	var resume func()
	payload := &skillactions.LevelUpPopupOpenedPayload{
		Player: p,
		Skill:  game.SkillPrayer,
		Pause: func(action any, resumeFn, cancel func()) {
			resume = resumeFn
		},
	}
	pr.pauseBurial(payload)
	if !sess.levelUpPaused {
		t.Fatal("session not paused by the level-up popup")
	}
	// A paused session resolves nothing.
	pr.processTick(2)
	if prayerXP(p) != 0 || countItem(p, bones) != 2 {
		t.Errorf("while paused: xp %d bones %d, want 0/2", prayerXP(p), countItem(p, bones))
	}
	if resume == nil {
		t.Fatal("no resume registered with the pop-up")
	}
	resume()
	if sess.levelUpPaused {
		t.Fatal("session still paused after resume")
	}
	// The resume re-animates; the next tick resolves.
	if p.Animation() == nil || p.Animation().ID != BuryAnimation {
		t.Errorf("animation after resume = %v, want %d", p.Animation(), BuryAnimation)
	}
	pr.processTick(2)
	if prayerXP(p) != 4 || countItem(p, bones) != 1 {
		t.Errorf("after resume + tick: xp %d bones %d, want 4/1", prayerXP(p), countItem(p, bones))
	}
}

func TestLevelUpPauseWithoutPopupStops(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	bones := fixtureID("bones")
	give(p, bones, 1)
	pr.sequentialOverride = func() *bool { b := true; return &b }()
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if pr.sessions[p] == nil {
		t.Fatal("no session after the sequential click")
	}
	// No Pause on the event: no pop-up is holding the
	// action, so it ends.
	pr.pauseBurial(&skillactions.LevelUpPopupOpenedPayload{Player: p, Skill: game.SkillPrayer})
	if pr.sessions[p] != nil {
		t.Error("session still present after a pauseless level-up event")
	}
}

// ---- prayer:bury / prayer:bone / prayer:bone-restore ----

func TestPrayerBuryContract(t *testing.T) {
	bones := fixtureID("bones")
	dorgesh := fixtureID("dorgesh_construction_bone")
	ashes := fixtureID("fiendish_ashes")
	cases := []struct {
		name    string
		req     *BuryRequest
		wantXP  int
		handled bool
	}{
		{"bone scale 1", &BuryRequest{ItemID: bones, Scale: 1}, 4, true},
		{"bone scale 0 defaults to 1", &BuryRequest{ItemID: bones}, 4, true},
		{"bone scale 2", &BuryRequest{ItemID: bones, Scale: 2}, 9, true},
		{"crushed bone", &BuryRequest{ItemID: bones, Crushed: true, Scale: 1}, 4, true},
		{"crushed no-crush bone skipped", &BuryRequest{ItemID: dorgesh, Crushed: true, Scale: 1}, 0, false},
		{"uncrushed no-crush bone", &BuryRequest{ItemID: dorgesh, Scale: 1}, 15, true},
		{"ashes via fallback", &BuryRequest{ItemID: ashes, Scale: 1}, 10, true},
		{"ashes flag takes ashes", &BuryRequest{ItemID: ashes, Ashes: true, Scale: 1}, 10, true},
		{"ashes flag refuses bones", &BuryRequest{ItemID: bones, Ashes: true, Scale: 1}, 0, false},
		{"crushed ashes skipped", &BuryRequest{ItemID: ashes, Crushed: true, Scale: 1}, 0, false},
		{"unknown item", &BuryRequest{ItemID: 1234, Scale: 1}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pr, _ := newTestPrayer(t)
			p, _ := newTestPlayer("alice")
			req := tc.req
			req.Player = p
			pr.buryRequest(req)
			if req.Handled != tc.handled {
				t.Errorf("Handled = %v, want %v", req.Handled, tc.handled)
			}
			if prayerXP(p) != tc.wantXP {
				t.Errorf("prayer XP = %d, want %d", prayerXP(p), tc.wantXP)
			}
		})
	}
}

func TestPrayerBoneRestoreStaysZero(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	// Current Prayer below max: a plain burial restores
	// NOTHING with no subscriber.
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 5, true)
	bones := fixtureID("bones")
	give(p, bones, 1)
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if p.Skills().CurrentLevel(game.SkillPrayer) != 5 {
		t.Errorf("current Prayer after a plain burial = %d, want 5 (no default restore)",
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
	restores := emitted.find(BoneRestoreEventName)
	if len(restores) != 1 {
		t.Fatalf("prayer:bone-restore emits = %d, want 1", len(restores))
	}
	ev, ok := restores[0].(*BoneRestoreRequest)
	if !ok || ev.Points != 1 || ev.Restore != 0 {
		t.Errorf("prayer:bone-restore payload = %#v, want points 1 restore 0", restores[0])
	}
}

func TestPrayerBoneRestoreSubscriber(t *testing.T) {
	pr, _ := newTestPrayer(t)
	// A subscriber (the Catacombs, a dragonbone necklace)
	// sets Restore once.
	pr.emit = func(name string, payload any) {
		if req, ok := payload.(*BoneRestoreRequest); ok {
			req.Restore = req.Points
		}
	}
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 5, true)
	bones := fixtureID("bones")
	give(p, bones, 1)
	pr.buryBone(buryEvent(p, bones, slotOf(p, bones)))
	if p.Skills().CurrentLevel(game.SkillPrayer) != 6 {
		t.Errorf("current Prayer after a subscribed burial = %d, want 6",
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
}

func TestPrayerBoneContract(t *testing.T) {
	pr, _ := newTestPrayer(t)
	bones := fixtureID("bones")
	req := &BoneRequest{ItemID: bones}
	pr.boneRequest(req)
	if req.Bone == nil || req.Bone.XPTenths != 45 {
		t.Errorf("prayer:bone(bones) = %+v, want the 45-tenths row", req.Bone)
	}
	groundOnly := &BoneRequest{ItemID: fixtureID("bull_bones")}
	pr.boneRequest(groundOnly)
	if groundOnly.Bone != nil {
		t.Errorf("prayer:bone(bull bones) = %+v, want nil (ground-only)", groundOnly.Bone)
	}
	ashes := &BoneRequest{ItemID: fixtureID("fiendish_ashes")}
	pr.boneRequest(ashes)
	if ashes.Bone != nil {
		t.Errorf("prayer:bone(ashes) = %+v, want nil", ashes.Bone)
	}
	unknown := &BoneRequest{ItemID: 1234}
	pr.boneRequest(unknown)
	if unknown.Bone != nil {
		t.Errorf("prayer:bone(unknown) = %+v, want nil", unknown.Bone)
	}
}

// ---- ground-only bones ----

func groundItem(id int, loc game.Location) *game.ItemOnGround {
	return &game.ItemOnGround{ItemID: id, Position: loc}
}

func TestGroundPickupRefusal(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, sess := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	ev := &plugins.GroundItemPickupEvent{
		Player: p, GroundItem: groundItem(bull, loc),
		GroundItemID: bull, ClickType: 1, Location: loc,
	}
	if !hub.EmitGroundItemPickup(ev) {
		t.Error("EmitGroundItemPickup(bull bones) = false, want claimed")
	}
	if !sess.hasMessage(GroundPickupRefusal) {
		t.Errorf("messages = %v, want the backpack refusal", sess.messages)
	}
	// Ordinary bones pick up normally.
	bones := fixtureID("bones")
	ev2 := &plugins.GroundItemPickupEvent{
		Player: p, GroundItem: groundItem(bones, loc),
		GroundItemID: bones, ClickType: 1, Location: loc,
	}
	if hub.EmitGroundItemPickup(ev2) {
		t.Error("EmitGroundItemPickup(bones) = true, want unclaimed")
	}
}

func TestGroundClickPromptAndBury(t *testing.T) {
	pr, _ := newTestPrayer(t)
	prompts := game.NewMultiChatboxPrompt(nil)
	hub := newTestHub(t, pr, nil, nil, prompts)
	p, sess := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	stack := groundItem(bull, loc)
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: stack,
		GroundItemID: bull, ClickType: 3, Location: loc,
	}
	if !hub.EmitGroundItemClick(ev) {
		t.Fatal("EmitGroundItemClick(bull bones, 3) = false, want claimed")
	}
	title, options, ok := prompts.GetPending(p)
	if !ok {
		t.Fatal("no confirm prompt pending after the ground bury click")
	}
	if title != BuryConfirmation {
		t.Errorf("prompt title = %q, want %q", title, BuryConfirmation)
	}
	want := []string{"Yes", "No", "Yes, don't ask me again"}
	if len(options) != len(want) {
		t.Fatalf("prompt options = %v, want %v", options, want)
	}
	for i := range want {
		if options[i] != want[i] {
			t.Errorf("prompt option %d = %q, want %q", i, options[i], want[i])
		}
	}
	// "Yes" buries: XP granted, stack marked for removal.
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("picking Yes did not consume the prompt")
	}
	if prayerXP(p) != 40 {
		t.Errorf("prayer XP after Yes = %d, want 40", prayerXP(p))
	}
	if !stack.PendingRemoval {
		t.Error("ground stack not marked PendingRemoval after Yes")
	}
	if p.Animation() == nil || p.Animation().ID != BuryAnimation {
		t.Errorf("animation = %v, want %d", p.Animation(), BuryAnimation)
	}
	if !sess.hasSound(2738) {
		t.Errorf("sounds = %v, want 2738 (BURY_BONES)", sess.sounds)
	}
	// "No" buries nothing.
	stack2 := groundItem(bull, loc)
	ev2 := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: stack2,
		GroundItemID: bull, ClickType: 3, Location: loc,
	}
	if !hub.EmitGroundItemClick(ev2) {
		t.Fatal("second EmitGroundItemClick = false")
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("picking No did not consume the prompt")
	}
	if prayerXP(p) != 40 {
		t.Errorf("prayer XP after No = %d, want 40", prayerXP(p))
	}
	if stack2.PendingRemoval {
		t.Error("ground stack marked PendingRemoval after No")
	}
}

func TestGroundClickDontAskAgain(t *testing.T) {
	pr, _ := newTestPrayer(t)
	prompts := game.NewMultiChatboxPrompt(nil)
	hub := newTestHub(t, pr, nil, nil, prompts)
	p, _ := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	stack := groundItem(bull, loc)
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: stack,
		GroundItemID: bull, ClickType: 3, Location: loc,
	}
	if !hub.EmitGroundItemClick(ev) {
		t.Fatal("EmitGroundItemClick = false")
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 3, 219) {
		t.Fatal("picking 'don't ask again' did not consume the prompt")
	}
	if p.GetAttribute(BuryWithoutAskingAttribute) != true {
		t.Error("bury-without-asking attribute not set after 'don't ask again'")
	}
	if prayerXP(p) != 40 || !stack.PendingRemoval {
		t.Errorf("after 'don't ask again': xp %d pendingRemoval %v, want 40/true", prayerXP(p), stack.PendingRemoval)
	}
	// A later click buries at once, with no prompt.
	stack2 := groundItem(bull, loc)
	ev2 := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: stack2,
		GroundItemID: bull, ClickType: 3, Location: loc,
	}
	if !hub.EmitGroundItemClick(ev2) {
		t.Fatal("second EmitGroundItemClick = false")
	}
	if _, _, ok := prompts.GetPending(p); ok {
		t.Error("a prompt is pending even though 'don't ask again' was set")
	}
	if prayerXP(p) != 80 || !stack2.PendingRemoval {
		t.Errorf("after the direct bury: xp %d pendingRemoval %v, want 80/true", prayerXP(p), stack2.PendingRemoval)
	}
}

// TestGroundBuryUsesDeregisterSeam pins the coordinator's
// integration seam: with a deregister func installed (production
// installs GroundItemManager.Deregister), a ground bury removes
// the stack through it — the DELETE fan-out — instead of the
// PendingRemoval fallback. The fake deregister deliberately does
// NOT mark PendingRemoval, so the test proves the seam path was
// taken rather than the fallback.
func TestGroundBuryUsesDeregisterSeam(t *testing.T) {
	pr, _ := newTestPrayer(t)
	prompts := game.NewMultiChatboxPrompt(nil)
	hub := newTestHub(t, pr, nil, nil, prompts)
	p, _ := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	stack := groundItem(bull, loc)
	var deregistered []*game.ItemOnGround
	pr.deregisterGroundItem = func(item *game.ItemOnGround) {
		deregistered = append(deregistered, item)
	}
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: stack,
		GroundItemID: bull, ClickType: 3, Location: loc,
	}
	if !hub.EmitGroundItemClick(ev) {
		t.Fatal("EmitGroundItemClick = false")
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("picking Yes did not consume the prompt")
	}
	if len(deregistered) != 1 || deregistered[0] != stack {
		t.Errorf("deregistered = %v, want [the ground stack]", deregistered)
	}
	if stack.PendingRemoval {
		t.Error("stack marked PendingRemoval even though the deregister seam ran")
	}
	if prayerXP(p) != 40 {
		t.Errorf("prayer XP after Yes = %d, want 40", prayerXP(p))
	}
}

func TestGroundClickWrongTypeOrItem(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, _ := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	// Wrong click type: no hook is registered for it.
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: groundItem(bull, loc),
		GroundItemID: bull, ClickType: 2, Location: loc,
	}
	if hub.EmitGroundItemClick(ev) {
		t.Error("EmitGroundItemClick(bull bones, 2) = true, want unclaimed")
	}
	// Ordinary bones at click type 3: no hook registered.
	bones := fixtureID("bones")
	ev2 := &plugins.GroundItemClickEvent{
		Player: p, GroundItem: groundItem(bones, loc),
		GroundItemID: bones, ClickType: 3, Location: loc,
	}
	if hub.EmitGroundItemClick(ev2) {
		t.Error("EmitGroundItemClick(bones, 3) = true, want unclaimed")
	}
}

func TestGroundTakeRefusal(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, _ := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	ev := &listeners.GroundItemsTakeEvent{
		Player: p, GroundItem: groundItem(bull, loc),
		Source: "pickup", ItemID: bull, Amount: 1, Allow: true,
	}
	hub.EmitCustomEvent(GroundItemsTakeEventName, ev)
	if ev.Allow {
		t.Error("ground-items:take(bull bones).Allow = true, want false")
	}
	bones := fixtureID("bones")
	ev2 := &listeners.GroundItemsTakeEvent{
		Player: p, GroundItem: groundItem(bones, loc),
		Source: "pickup", ItemID: bones, Amount: 1, Allow: true,
	}
	hub.EmitCustomEvent(GroundItemsTakeEventName, ev2)
	if !ev2.Allow {
		t.Error("ground-items:take(bones).Allow = false, want true")
	}
	// The telegrab source refuses too.
	ev3 := &listeners.GroundItemsTakeEvent{
		Player: p, GroundItem: groundItem(bull, loc),
		Source: "telegrab", ItemID: bull, Amount: 1, Allow: true,
	}
	hub.EmitCustomEvent(GroundItemsTakeEventName, ev3)
	if ev3.Allow {
		t.Error("ground-items:take(bull bones, telegrab).Allow = true, want false")
	}
}

func TestTelegrabRefusal(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, _ := newTestPlayer("alice")
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	bull := fixtureID("bull_bones")
	ev := &listeners.TelekineticGrabCheckEvent{
		Player: p, GroundItem: groundItem(bull, loc), Allow: true,
	}
	hub.EmitCustomEvent(TelegrabCheckEventName, ev)
	if ev.Allow {
		t.Error("magic:can-telekinetic-grab(bull bones).Allow = true, want false")
	}
	bones := fixtureID("bones")
	ev2 := &listeners.TelekineticGrabCheckEvent{
		Player: p, GroundItem: groundItem(bones, loc), Allow: true,
	}
	hub.EmitCustomEvent(TelegrabCheckEventName, ev2)
	if !ev2.Allow {
		t.Error("magic:can-telekinetic-grab(bones).Allow = false, want true")
	}
}

// ---- altars ----

func TestAltarRecharge(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, loc)
	if !pr.prayerAltar(ev) {
		t.Fatal("prayerAltar = false, want true (handled)")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 10 {
		t.Errorf("current Prayer after recharge = %d, want 10", p.Skills().CurrentLevel(game.SkillPrayer))
	}
	if !sess.hasTyped(spamChatType, RechargeMessage) {
		t.Errorf("typed messages = %v, want the recharge line", sess.typed)
	}
	if p.Animation() == nil || p.Animation().ID != AltarAnimation {
		t.Errorf("animation = %v, want %d", p.Animation(), AltarAnimation)
	}
	if !sess.hasSound(2674) {
		t.Errorf("sounds = %v, want 2674 (PRAYER_RECHARGE)", sess.sounds)
	}
	prayed := emitted.find(AltarPrayedEventName)
	if len(prayed) != 1 {
		t.Fatalf("altar:prayed emits = %d, want 1", len(prayed))
	}
	if ev, ok := prayed[0].(*AltarPrayedEvent); !ok || ev.ObjectID != 409 {
		t.Errorf("altar:prayed payload = %#v, want object 409", prayed[0])
	}
	restored := emitted.find(AltarsPrayedEventName)
	if len(restored) != 1 {
		t.Fatalf("altars:prayed emits = %d, want 1", len(restored))
	}
	if ev, ok := restored[0].(*AltarsPrayedEvent); !ok || ev.Restored != 9 {
		t.Errorf("altars:prayed payload = %#v, want restored 9", restored[0])
	}
	atAltar := emitted.find(PrayerRestoredAtAltarEventName)
	if len(atAltar) != 1 {
		t.Fatalf("prayer:restored-at-altar emits = %d, want 1", len(atAltar))
	}
	if ev, ok := atAltar[0].(*PrayerRestoredAtAltarEvent); !ok || ev.PrayerBefore != 1 || ev.PrayerAfter != 10 {
		t.Errorf("prayer:restored-at-altar payload = %#v, want before 1 after 10", atAltar[0])
	}
}

func TestAltarFullMessage(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, loc)
	if !pr.prayerAltar(ev) {
		t.Fatal("prayerAltar at full Prayer = false, want true")
	}
	if !sess.hasMessage(FullPrayerMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, FullPrayerMessage)
	}
	if sess.hasSound(2674) {
		t.Errorf("sounds = %v, want no recharge sound at full Prayer", sess.sounds)
	}
	if len(emitted.find(AltarPrayedEventName)) != 0 {
		t.Error("altar:prayed emitted at full Prayer, want none (nothing restored)")
	}
}

func TestAltarDeadGuardAndJaldraocht(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	// Dead: falls through unhandled.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, loc)
	if pr.prayerAltar(ev) {
		t.Error("prayerAltar while dead = true, want false (fall through)")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 1 {
		t.Errorf("Prayer after the dead pray = %d, want 1", p.Skills().CurrentLevel(game.SkillPrayer))
	}
	// Alive again: the Jaldraocht altar falls through to
	// the Magic follow-up.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	evJ := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 6552, 1, loc)
	if pr.prayerAltar(evJ) {
		t.Error("prayerAltar(Jaldraocht) = true, want false (Magic follow-up)")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 1 {
		t.Errorf("Prayer after Jaldraocht = %d, want 1 (no recharge)", p.Skills().CurrentLevel(game.SkillPrayer))
	}
}

func TestShrineFullMessage(t *testing.T) {
	pr, _ := newTestPrayer(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	ev := objectEvent(p, "Shrine", []string{"Pray-at", "", "", "", ""}, 1234, 1, loc)
	if !pr.prayAtShrine(ev) {
		t.Fatal("prayAtShrine at full Prayer = false, want true")
	}
	if !sess.hasMessage(FullPrayerPointsMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, FullPrayerPointsMessage)
	}
}

func TestChaosAltarDiary(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	west := game.Location{X: 2947, Y: 3820, Z: 0}
	ev := objectEvent(p, "Chaos altar", []string{"Pray-at", "", "", "", ""}, 61, 1, west)
	if !pr.prayAtChaosAltar(ev) {
		t.Fatal("prayAtChaosAltar = false, want true")
	}
	tasks := emitted.find(DiaryTaskEventName)
	if len(tasks) != 1 {
		t.Fatalf("diary:task emits = %d, want 1", len(tasks))
	}
	if ev, ok := tasks[0].(*DiaryTaskEvent); !ok || ev.Diary != "wilderness" ||
		ev.Task != "pray-at-the-chaos-altar-in-western-wilderness" {
		t.Errorf("diary:task payload = %#v, want the wilderness chaos task", tasks[0])
	}
	// Elsewhere: no diary task.
	*emitted = (*emitted)[:0]
	other := game.Location{X: 3200, Y: 3200, Z: 0}
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	ev2 := objectEvent(p, "Chaos altar", []string{"Pray-at", "", "", "", ""}, 61, 1, other)
	if !pr.prayAtChaosAltar(ev2) {
		t.Fatal("prayAtChaosAltar elsewhere = false, want true")
	}
	if len(emitted.find(DiaryTaskEventName)) != 0 {
		t.Error("diary:task emitted away from the Western Chaos Altar")
	}
	// The Yanille trapdoor altar (id 412) falls through.
	ev3 := objectEvent(p, "Chaos altar", []string{"Pray-at", "", "", "", ""}, 412, 1, west)
	if pr.prayAtChaosAltar(ev3) {
		t.Error("prayAtChaosAltar(412) = true, want false (fall through)")
	}
}

func TestVarrockDiaryNeedsSmite(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 52)
	palace := game.Location{X: 3208, Y: 3494, Z: 1}
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, palace)
	// Full Prayer, no Smite: no diary task.
	if !pr.prayerAltar(ev) {
		t.Fatal("prayerAltar at full Prayer = false")
	}
	if len(emitted.find(DiaryTaskEventName)) != 0 {
		t.Error("diary:task emitted without Smite active")
	}
	// With Smite active the task fires even at full Prayer.
	if !game.ActivatePrayer(p, game.PrayerSmite) {
		t.Fatal("ActivatePrayer(Smite) = false")
	}
	if !pr.prayerAltar(ev) {
		t.Fatal("prayerAltar with Smite = false")
	}
	tasks := emitted.find(DiaryTaskEventName)
	if len(tasks) != 1 {
		t.Fatalf("diary:task emits = %d, want 1", len(tasks))
	}
	if ev, ok := tasks[0].(*DiaryTaskEvent); !ok || ev.Diary != "varrock" ||
		ev.Task != "pray-at-the-altar-in-varrock-palace-with-smite-a" {
		t.Errorf("diary:task payload = %#v, want the Varrock Palace task", tasks[0])
	}
}

func TestArdougneAndKourendDiary(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	church := game.Location{X: 2617, Y: 3309, Z: 0}
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, church)
	if !pr.prayerAltar(ev) {
		t.Fatal("prayerAltar(Ardougne) = false")
	}
	tasks := emitted.find(DiaryTaskEventName)
	if len(tasks) != 1 {
		t.Fatalf("diary:task emits = %d, want 1 (Ardougne)", len(tasks))
	}
	if ev, ok := tasks[0].(*DiaryTaskEvent); !ok || ev.Diary != "ardougne" ||
		ev.Task != "use-the-altar-in-east-ardougne-s-church" {
		t.Errorf("diary:task payload = %#v, want the Ardougne task", tasks[0])
	}
	*emitted = (*emitted)[:0]
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	castle := game.Location{X: 1617, Y: 3672, Z: 2}
	ev2 := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 18258, 1, castle)
	if !pr.prayerAltar(ev2) {
		t.Fatal("prayerAltar(Kourend) = false")
	}
	tasks = emitted.find(DiaryTaskEventName)
	if len(tasks) != 1 {
		t.Fatalf("diary:task emits = %d, want 1 (Kourend)", len(tasks))
	}
	if ev, ok := tasks[0].(*DiaryTaskEvent); !ok || ev.Diary != "kourend" ||
		ev.Task != "pray-at-the-altar-in-kourend-castle" {
		t.Errorf("diary:task payload = %#v, want the Kourend task", tasks[0])
	}
}

func TestNatureAltar(t *testing.T) {
	pr, emitted := newTestPrayer(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	ev := objectEvent(p, "Altar of nature", []string{"Pray-at", "", "", "", ""}, 3521, 1, loc)
	if !pr.natureAltar(ev) {
		t.Fatal("natureAltar = false, want true")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 10 {
		t.Errorf("current Prayer after nature altar = %d, want 10", p.Skills().CurrentLevel(game.SkillPrayer))
	}
	if len(emitted.find(AltarNatureEventName)) != 1 {
		t.Error("altar:nature not emitted after restoring below max")
	}
	// The quest's own answer skips the recharge.
	*emitted = (*emitted)[:0]
	pr.emit = func(name string, payload any) {
		*emitted = append(*emitted, emittedEvent{name: name, payload: payload})
		if req, ok := payload.(*NatureQuestPrayerRequest); ok {
			req.Handled = true
		}
	}
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	if !pr.natureAltar(ev) {
		t.Fatal("natureAltar (quest-handled) = false, want true")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 1 {
		t.Errorf("current Prayer after quest-handled nature altar = %d, want 1 (no recharge)",
			p.Skills().CurrentLevel(game.SkillPrayer))
	}
	if len(emitted.find(AltarNatureEventName)) != 0 {
		t.Error("altar:nature emitted when the quest handled the pray")
	}
	// Dead: answered here so Nature Spirit's own hook cannot restore.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	if !pr.natureAltar(ev) {
		t.Error("natureAltar while dead = false, want true (answered here)")
	}
}

func TestAltarRegistrationsThroughHub(t *testing.T) {
	pr, _ := newTestPrayer(t)
	hub := newTestHub(t, pr, nil, nil, nil)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 10)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	// "Altar" Pray-at (click type 1).
	ev := objectEvent(p, "Altar", []string{"Pray-at", "Pray", "", "", ""}, 409, 1, loc)
	if !hub.EmitObjectInteraction(ev) {
		t.Fatal("EmitObjectInteraction(Altar Pray-at) = false, want claimed")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 10 {
		t.Errorf("current Prayer after Pray-at = %d, want 10", p.Skills().CurrentLevel(game.SkillPrayer))
	}
	// "Shrine of Ralos" Bask (click type 1).
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	ev2 := objectEvent(p, "Shrine of Ralos", []string{"Bask", "", "", "", ""}, 1234, 1, loc)
	if !hub.EmitObjectInteraction(ev2) {
		t.Fatal("EmitObjectInteraction(Shrine of Ralos Bask) = false, want claimed")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 10 {
		t.Errorf("current Prayer after Bask = %d, want 10", p.Skills().CurrentLevel(game.SkillPrayer))
	}
	// An unregistered option falls through.
	p.Skills().SetCurrentLevel(game.SkillPrayer, 1, true)
	ev3 := objectEvent(p, "Altar", []string{"Examine", "Pray", "", "", ""}, 409, 1, loc)
	if hub.EmitObjectInteraction(ev3) {
		t.Error("EmitObjectInteraction(Altar Examine) = true, want unclaimed")
	}
}
