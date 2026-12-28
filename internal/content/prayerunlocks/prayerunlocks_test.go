// PrayerUnlocks behaviour tests (fixtures only, no
// live server), mirroring the upstream _test exports:
// kingsRansomComplete, prayerRequirements, readScroll,
// learnScroll, syncUnlocks, unlockPrayer,
// kingsRansomStageChanged, unlocksBypassed,
// scrollUnlocked, knightWavesUnlocked.
package prayerunlocks

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

type soundSend struct {
	soundID, loopType, delay, volume int
}

type varbitSend struct {
	id, value int
}

type itemSend struct {
	uid, itemID, zoom int
}

type typedMessage struct {
	chatType int
	message  string
}

// fakeSession is a DialogueSender + ChatMessageSender +
// SoundSender + varbit sender recording everything the
// plugin sends (the prayer fakeSession precedent,
// extended with varbit/string/item recording).
type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	typed     []typedMessage
	sounds    []soundSend
	varbits   []varbitSend
	strings   []string
	items     []itemSend
}

func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundSend{soundID, loopType, delay, volume})
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, varbitSend{id, value})
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(text string, uid int)                { s.strings = append(s.strings, text) }
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, zoom int) {
	s.items = append(s.items, itemSend{uid, itemID, zoom})
}
func (s *fakeSession) SendInterfaceScript(int) {}
func (s *fakeSession) SendInterfaceRemoval()   { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool {
	return groupID == s.chatboxID
}
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if m == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) varbitValue(id int) (int, bool) {
	value, ok := 0, false
	for _, send := range s.varbits {
		if send.id == id {
			value, ok = send.value, true
		}
	}
	return value, ok
}

func (s *fakeSession) varbitSends(id int) []int {
	var out []int
	for _, send := range s.varbits {
		if send.id == id {
			out = append(out, send.value)
		}
	}
	return out
}

func (s *fakeSession) hasSound(want soundSend) bool {
	for _, got := range s.sounds {
		if got == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasString(want string) bool {
	for _, got := range s.strings {
		if got == want {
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

func countItem(p *game.Player, id int) int {
	n := 0
	for _, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			n += item.Amount()
		}
	}
	return n
}

type emittedEvent struct {
	name    string
	payload any
}

// harness is one loaded hub holding a PrayerUnlocks
// instance over fixture tables, with controllable
// quest/bypass answerers and a recording emit wrapper.
type harness struct {
	u       *prayerUnlocks
	hub     *plugins.Hub
	prompts *game.MultiChatboxPrompt
	emitted []emittedEvent

	// questAnswer answers quest:is-complete when set
	// (nil = unanswered).
	questAnswer func(*QuestCompleteQuery)
	// bypassAnswer answers prayer:unlocks-bypass when
	// set (nil = no bypass).
	bypassAnswer func(*UnlocksBypassRequest)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{}
	h.u = newPrayerUnlocks()
	h.u.tables = loadFixtureTables(t)
	questAnswerer := plugins.Plugin{
		Name: "QuestAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent(QuestIsCompleteEventName, func(payload any) {
				if q, ok := payload.(*QuestCompleteQuery); ok && h.questAnswer != nil {
					h.questAnswer(q)
				}
			})
		},
	}
	bypassAnswerer := plugins.Plugin{
		Name: "BypassAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent(UnlocksBypassEventName, func(payload any) {
				if q, ok := payload.(*UnlocksBypassRequest); ok && h.bypassAnswer != nil {
					h.bypassAnswer(q)
				}
			})
		},
	}
	h.hub = plugins.NewHub(
		[]plugins.Plugin{h.u.plugin(), questAnswerer, bypassAnswerer},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	h.prompts = game.NewMultiChatboxPrompt(nil)
	h.hub.SetMultiChatboxPrompt(h.prompts)
	h.hub.Load()
	orig := h.u.emit
	h.u.emit = func(name string, payload any) {
		h.emitted = append(h.emitted, emittedEvent{name: name, payload: payload})
		if orig != nil {
			orig(name, payload)
		}
	}
	return h
}

func (h *harness) findEmitted(name string) []any {
	var out []any
	for _, ev := range h.emitted {
		if ev.name == name {
			out = append(out, ev.payload)
		}
	}
	return out
}

// answerKR installs a King's Ransom answer.
func (h *harness) answerKR(complete bool) {
	h.questAnswer = func(q *QuestCompleteQuery) {
		if q.Key == KingsRansomKey {
			q.Answered = true
			q.Complete = complete
		}
	}
}

// bypassAll installs a bypass for every prayer.
func (h *harness) bypassAll() {
	h.bypassAnswer = func(q *UnlocksBypassRequest) { q.Bypass = true }
}

// bypassOnly installs a bypass for one prayer.
func (h *harness) bypassOnly(prayer int) {
	h.bypassAnswer = func(q *UnlocksBypassRequest) {
		if q.Prayer == prayer {
			q.Bypass = true
		}
	}
}

func gateEvent(p *game.Player, prayer int) *plugins.PrayerDisabledEvent {
	return &plugins.PrayerDisabledEvent{Player: p, Prayer: prayer}
}

func readEvent(p *game.Player, itemID int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{
		Player:      p,
		InterfaceID: game.InventoryInterfaceID,
		ItemID:      itemID,
		Slot:        0,
		ClickType:   1,
	}
}

func scrollRow(t *testing.T, h *harness, itemID int) *ScrollRow {
	t.Helper()
	row := h.u.scrollFor(itemID)
	if row == nil {
		t.Fatalf("scrollFor(%d) = nil", itemID)
	}
	return row
}

// ---- metadata / persistence ----

func TestPluginMetadata(t *testing.T) {
	if Plugin.Name != "PrayerUnlocks" {
		t.Errorf("Plugin.Name = %q, want %q", Plugin.Name, "PrayerUnlocks")
	}
	if !Plugin.Members {
		t.Error("Plugin.Members = false, want true (members: true upstream)")
	}
	want := "Gates prayers that need more than a level: Chivalry and Piety via King's Ransom, and Rigour, Augury and Preserve via scrolls; Deadeye and Mystic Vigour scrolls upgrade Eagle Eye and Mystic Might."
	if Plugin.Description != want {
		t.Errorf("Plugin.Description = %q, want %q", Plugin.Description, want)
	}
}

func TestPersistenceRegistration(t *testing.T) {
	_ = newHarness(t)
	// All five unlock attributes persist with a false
	// default. The deadeye/mystic-vigour registrations
	// are load-bearing: the core seed registers only
	// the first three keys, so without this plugin's
	// PersistAttribute calls the upgrade unlocks would
	// not survive a relogin.
	for _, key := range []string{
		PreserveUnlockedAttribute, RigourUnlockedAttribute, AuguryUnlockedAttribute,
		DeadeyeUnlockedAttribute, MysticVigourUnlockedAttribute,
	} {
		got, ok := persist.AttributeDefaultJSON(key)
		if !ok || got != "false" {
			t.Errorf("AttributeDefaultJSON(%q) = (%q, %v), want (\"false\", true)", key, got, ok)
		}
	}
}

// ---- kingsRansomComplete (fail-open) ----

func TestKingsRansomComplete(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")

	// Unanswered → complete (fail-open, TS :105-110).
	if !h.u.kingsRansomComplete(p) {
		t.Error("unanswered kingsRansomComplete = false, want true (fail-open)")
	}
	// The query carries the kings_ransom key.
	queries := h.findEmitted(QuestIsCompleteEventName)
	if len(queries) != 1 {
		t.Fatalf("quest:is-complete emits = %d, want 1", len(queries))
	}
	if q, ok := queries[0].(*QuestCompleteQuery); !ok || q.Key != "kings_ransom" || q.Player != p {
		t.Errorf("query = %#v, want kings_ransom for the player", queries[0])
	}

	h.answerKR(false)
	if h.u.kingsRansomComplete(p) {
		t.Error("answered-false kingsRansomComplete = true, want false")
	}
	h.answerKR(true)
	if !h.u.kingsRansomComplete(p) {
		t.Error("answered-true kingsRansomComplete = false, want true")
	}
	// An answer for another quest does not answer KR.
	h.questAnswer = func(q *QuestCompleteQuery) {
		if q.Key == "some_other_quest" {
			q.Answered = true
			q.Complete = false
		}
	}
	if !h.u.kingsRansomComplete(p) {
		t.Error("other-quest answer leaked into kingsRansomComplete, want fail-open true")
	}
}

// ---- the lock gate ----

func TestGateLockedScrollPrayers(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")
	for _, tc := range []struct {
		prayer    int
		attribute string
	}{
		{game.PrayerPreserve, PreserveUnlockedAttribute},
		{game.PrayerRigour, RigourUnlockedAttribute},
		{game.PrayerAugury, AuguryUnlockedAttribute},
	} {
		ev := gateEvent(p, tc.prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled == nil || !*ev.Disabled {
			t.Errorf("prayer %d locked: Disabled = %v, want true", tc.prayer, ev.Disabled)
		}
		if ev.Message != "You have not unlocked that prayer." {
			t.Errorf("prayer %d locked: Message = %q", tc.prayer, ev.Message)
		}
		if ev.MessageBox {
			t.Errorf("prayer %d locked: MessageBox = true, want chatbox", tc.prayer)
		}
		// Learnt → no opinion (core level checks decide).
		p.SetAttribute(tc.attribute, true)
		ev = gateEvent(p, tc.prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled != nil {
			t.Errorf("prayer %d learnt: Disabled = %v, want nil (no opinion)", tc.prayer, *ev.Disabled)
		}
		p.SetAttribute(tc.attribute, false)
	}
	// A non-true attribute value does not unlock (TS
	// === true).
	p.SetAttribute(RigourUnlockedAttribute, "yes")
	ev := gateEvent(p, game.PrayerRigour)
	h.u.prayerRequirements(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Error("rigour with non-true attribute: want disabled")
	}
}

func TestGateKnightPrayers(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")

	// Fail-open: unanswered KR leaves both usable.
	for _, prayer := range []int{game.PrayerChivalry, game.PrayerPiety} {
		ev := gateEvent(p, prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled != nil {
			t.Errorf("prayer %d unanswered KR: Disabled = %v, want nil (fail-open)", prayer, *ev.Disabled)
		}
	}

	h.answerKR(false)
	ev := gateEvent(p, game.PrayerChivalry)
	h.u.prayerRequirements(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Fatal("Chivalry with KR incomplete: want disabled")
	}
	if ev.Message != "Complete King's Ransom to unlock Chivalry." {
		t.Errorf("Chivalry message = %q", ev.Message)
	}
	ev = gateEvent(p, game.PrayerPiety)
	h.u.prayerRequirements(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Fatal("Piety with KR incomplete: want disabled")
	}
	if ev.Message != "Complete King's Ransom to unlock Piety." {
		t.Errorf("Piety message = %q", ev.Message)
	}

	h.answerKR(true)
	ev = gateEvent(p, game.PrayerPiety)
	h.u.prayerRequirements(ev)
	if ev.Disabled != nil {
		t.Error("Piety with KR complete: want no opinion")
	}
}

func TestGateExemptions(t *testing.T) {
	h := newHarness(t)
	h.answerKR(false)
	p, _ := newTestPlayer("alice")

	// Non-scroll, non-knight prayers: no opinion,
	// including Zeal (never gated here) and the
	// upgrade slots (usable without their upgrades).
	for _, prayer := range []int{
		game.PrayerThickSkin, game.PrayerProtectFromMelee, game.PrayerProtectItem,
		game.PrayerEagleEye, game.PrayerMysticMight, game.PrayerZeal, game.PrayerSmite,
	} {
		ev := gateEvent(p, prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled != nil {
			t.Errorf("prayer %d (%s): Disabled = %v, want nil", prayer, game.PrayerName(prayer), *ev.Disabled)
		}
	}

	// Bots are exempt: loadouts assume the unlocks.
	p.IsBot = true
	for _, prayer := range []int{game.PrayerRigour, game.PrayerChivalry} {
		ev := gateEvent(p, prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled != nil {
			t.Errorf("bot prayer %d: Disabled = %v, want nil", prayer, *ev.Disabled)
		}
	}
	p.IsBot = false

	// A bypass exempts both gate halves.
	h.bypassAll()
	for _, prayer := range []int{game.PrayerRigour, game.PrayerChivalry, game.PrayerPreserve} {
		ev := gateEvent(p, prayer)
		h.u.prayerRequirements(ev)
		if ev.Disabled != nil {
			t.Errorf("bypassed prayer %d: Disabled = %v, want nil", prayer, *ev.Disabled)
		}
	}
	// A bypass for one prayer does not exempt another.
	h.bypassOnly(game.PrayerRigour)
	ev := gateEvent(p, game.PrayerAugury)
	h.u.prayerRequirements(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Error("Augury with Rigour-only bypass: want disabled")
	}
}

func TestGateViaHubEmit(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")
	disabled, message, messageBox := h.hub.EmitPrayerDisabled(p, game.PrayerRigour)
	if !disabled || message != "You have not unlocked that prayer." || messageBox {
		t.Errorf("EmitPrayerDisabled(locked Rigour) = (%v, %q, %v)", disabled, message, messageBox)
	}
	p.SetAttribute(RigourUnlockedAttribute, true)
	disabled, message, _ = h.hub.EmitPrayerDisabled(p, game.PrayerRigour)
	if disabled || message != "" {
		t.Errorf("EmitPrayerDisabled(learnt Rigour) = (%v, %q), want allowed", disabled, message)
	}
}

func TestGateThroughActivatePrayer(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 99)

	prev := game.Hooks.PrayerDisabled
	game.Hooks.PrayerDisabled = h.hub.EmitPrayerDisabled
	t.Cleanup(func() { game.Hooks.PrayerDisabled = prev })

	// Locked: activation refused with the lock message
	// (lock beats the level checks — Prayer 99 here).
	if game.ActivatePrayer(p, game.PrayerRigour) {
		t.Fatal("ActivatePrayer(locked Rigour) = true, want refused")
	}
	if !sess.hasMessage("You have not unlocked that prayer.") {
		t.Errorf("messages = %q, want the lock line", sess.messages)
	}
	if game.PrayerActive(&p.Mobile, game.PrayerRigour) {
		t.Error("Rigour active after refused activation")
	}
	// Learnt: activation succeeds.
	p.SetAttribute(RigourUnlockedAttribute, true)
	if !game.ActivatePrayer(p, game.PrayerRigour) {
		t.Fatal("ActivatePrayer(learnt Rigour) = false, want active")
	}
	if !game.PrayerActive(&p.Mobile, game.PrayerRigour) {
		t.Error("Rigour inactive after activation")
	}
	// Chivalry fail-open through the same seam.
	if !game.ActivatePrayer(p, game.PrayerChivalry) {
		t.Error("ActivatePrayer(Chivalry, KR unanswered) = false, want fail-open active")
	}
}

// ---- bypass / unlock queries ----

func TestScrollUnlockedBypassRules(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")
	rigour := scrollRow(t, h, 21034)
	deadeye := scrollRow(t, h, 30626)

	if h.u.scrollUnlocked(p, rigour) {
		t.Error("locked Rigour scrollUnlocked = true")
	}
	h.bypassAll()
	if !h.u.scrollUnlocked(p, rigour) {
		t.Error("bypassed Rigour scrollUnlocked = false, want true")
	}
	// A bypass never counts for an upgrade.
	if h.u.scrollUnlocked(p, deadeye) {
		t.Error("bypassed Deadeye scrollUnlocked = true, want false (upgrades are scroll-only)")
	}
	// The earned attribute counts for both.
	h.bypassAnswer = nil
	p.SetAttribute(DeadeyeUnlockedAttribute, true)
	if !h.u.scrollUnlocked(p, deadeye) {
		t.Error("learnt Deadeye scrollUnlocked = false")
	}
	if h.u.unlocksBypassed(p, game.PrayerRigour) {
		t.Error("unlocksBypassed with no answerer = true")
	}
}

func TestKnightWavesUnlocked(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")

	// Fail-open default.
	if !h.u.knightWavesUnlocked(p) {
		t.Error("unanswered KR: knightWavesUnlocked = false, want true")
	}
	h.u.sendKnightWaves(p)
	if v, ok := sess.varbitValue(3909); !ok || v != 8 {
		t.Errorf("varbit 3909 = %d (sent %v), want 8", v, ok)
	}

	h.answerKR(false)
	if h.u.knightWavesUnlocked(p) {
		t.Error("KR incomplete, no bypass: knightWavesUnlocked = true")
	}
	h.u.sendKnightWaves(p)
	if v, _ := sess.varbitValue(3909); v != 0 {
		t.Errorf("varbit 3909 = %d, want 0", v)
	}
	// A bypass on either prayer reveals both.
	h.bypassOnly(game.PrayerPiety)
	if !h.u.knightWavesUnlocked(p) {
		t.Error("Piety bypass: knightWavesUnlocked = false, want true (shared varbit)")
	}
	h.bypassOnly(game.PrayerChivalry)
	if !h.u.knightWavesUnlocked(p) {
		t.Error("Chivalry bypass: knightWavesUnlocked = false, want true")
	}
	h.bypassOnly(game.PrayerRigour)
	if h.u.knightWavesUnlocked(p) {
		t.Error("Rigour bypass: knightWavesUnlocked = true, want false")
	}
}

// ---- sync ----

func TestSyncUnlocksOnLogin(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	h.hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: "alice"})

	// Fresh player: Knight Waves revealed (fail-open),
	// every scroll varbit 0.
	want := map[int]int{3909: 8, 5451: 0, 5452: 0, 5453: 0, 16097: 0, 16098: 0}
	for id, value := range want {
		if got, ok := sess.varbitValue(id); !ok || got != value {
			t.Errorf("varbit %d = %d (sent %v), want %d", id, got, ok, value)
		}
	}

	// Learnt scrolls sync 1 (persistence across relogin
	// is the attribute; login re-sends it).
	p.SetAttribute(RigourUnlockedAttribute, true)
	p.SetAttribute(DeadeyeUnlockedAttribute, true)
	sess.varbits = nil
	h.hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: "alice"})
	if got, _ := sess.varbitValue(5451); got != 1 {
		t.Errorf("varbit 5451 = %d, want 1", got)
	}
	if got, _ := sess.varbitValue(16097); got != 1 {
		t.Errorf("varbit 16097 = %d, want 1", got)
	}
	if got, _ := sess.varbitValue(5452); got != 0 {
		t.Errorf("varbit 5452 = %d, want 0", got)
	}
}

func TestSyncUnlocksEvents(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")

	h.hub.EmitCustomEvent(SyncUnlocksEventName, &SyncUnlocksEvent{Player: p})
	if _, ok := sess.varbitValue(5451); !ok {
		t.Error("prayer:sync-unlocks sent no scroll varbits")
	}
	sess.varbits = nil
	h.hub.EmitCustomEvent(IronmanModeChangedEventName, &SyncUnlocksEvent{Player: p})
	if _, ok := sess.varbitValue(5451); !ok {
		t.Error("ironman:mode-changed sent no scroll varbits")
	}

	// quest:stage-changed for kings_ransom re-sends
	// only the Knight Waves varbit.
	sess.varbits = nil
	h.hub.EmitCustomEvent(QuestStageChangedEventName, &QuestStageChangedEvent{Player: p, Key: "kings_ransom"})
	if len(sess.varbits) != 1 || sess.varbits[0].id != 3909 {
		t.Errorf("kings_ransom stage change varbits = %v, want only 3909", sess.varbits)
	}
	// Another quest's stage change sends nothing.
	sess.varbits = nil
	h.hub.EmitCustomEvent(QuestStageChangedEventName, &QuestStageChangedEvent{Player: p, Key: "cooks_assistant"})
	if len(sess.varbits) != 0 {
		t.Errorf("other stage change varbits = %v, want none", sess.varbits)
	}
}

func TestDeactivateLocked(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 99)

	// Learnt Rigour activates and survives a sync.
	p.SetAttribute(RigourUnlockedAttribute, true)
	if !game.ActivatePrayer(p, game.PrayerRigour) {
		t.Fatal("ActivatePrayer(Rigour) = false")
	}
	h.u.syncUnlocks(p)
	if !game.PrayerActive(&p.Mobile, game.PrayerRigour) {
		t.Error("learnt Rigour deactivated by sync")
	}
	// Unlock lost (attribute cleared): sync turns it off.
	p.SetAttribute(RigourUnlockedAttribute, false)
	h.u.syncUnlocks(p)
	if game.PrayerActive(&p.Mobile, game.PrayerRigour) {
		t.Error("Rigour stayed on after its unlock went away")
	}
	if got, _ := sess.varbitValue(5451); got != 0 {
		t.Errorf("varbit 5451 = %d, want 0", got)
	}

	// Bypass loss: bypass on → active; bypass off →
	// sync deactivates.
	h.bypassAll()
	if !game.ActivatePrayer(p, game.PrayerAugury) {
		t.Fatal("ActivatePrayer(Augury) = false")
	}
	h.u.syncUnlocks(p)
	if !game.PrayerActive(&p.Mobile, game.PrayerAugury) {
		t.Error("bypassed Augury deactivated while bypass holds")
	}
	h.bypassAnswer = nil
	h.u.syncUnlocks(p)
	if game.PrayerActive(&p.Mobile, game.PrayerAugury) {
		t.Error("Augury stayed on after bypass loss")
	}

	// Knight prayer: KR answered false deactivates.
	if !game.ActivatePrayer(p, game.PrayerChivalry) {
		t.Fatal("ActivatePrayer(Chivalry) = false")
	}
	h.answerKR(false)
	h.u.syncUnlocks(p)
	if game.PrayerActive(&p.Mobile, game.PrayerChivalry) {
		t.Error("Chivalry stayed on with KR incomplete")
	}
	// A bot's prayers are never deactivated by the gate.
	p.IsBot = true
	if !game.ActivatePrayer(p, game.PrayerPreserve) {
		t.Fatal("ActivatePrayer(Preserve) = false")
	}
	h.u.syncUnlocks(p)
	if !game.PrayerActive(&p.Mobile, game.PrayerPreserve) {
		t.Error("bot Preserve deactivated by sync, want exempt")
	}
}

// ---- scroll reading ----

func TestReadScrollFallThrough(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	// Noted ids and unknown ids claim nothing.
	for _, id := range []int{21035, 21048, 21080, 995, 0} {
		if h.u.readScroll(readEvent(p, id)) {
			t.Errorf("readScroll(%d) = true, want fall-through", id)
		}
	}
	if len(sess.messages) != 0 {
		t.Errorf("messages = %q, want none", sess.messages)
	}
	if _, _, ok := h.prompts.GetPending(p); ok {
		t.Error("a prompt is pending after fall-through reads")
	}
}

func TestReadScrollBusy(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	give(p, 21034, 1)
	p.NeedsPlacement = true
	if !h.u.readScroll(readEvent(p, 21034)) {
		t.Fatal("readScroll(busy) = false, want claimed")
	}
	if !sess.hasMessage("You cannot do that right now.") {
		t.Errorf("messages = %q, want the busy line", sess.messages)
	}
	if _, _, ok := h.prompts.GetPending(p); ok {
		t.Error("prompt shown while busy")
	}
	if countItem(p, 21034) != 1 {
		t.Error("scroll consumed while busy")
	}
}

func TestReadScrollAlreadyLearned(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	give(p, 21034, 1)
	p.SetAttribute(RigourUnlockedAttribute, true)
	if !h.u.readScroll(readEvent(p, 21034)) {
		t.Fatal("readScroll(learnt) = false, want claimed")
	}
	if !sess.hasMessage(AlreadyLearnedMessage) {
		t.Errorf("messages = %q, want the already-learnt line", sess.messages)
	}
	if countItem(p, 21034) != 1 {
		t.Error("learnt scroll consumed on re-read")
	}
	if _, _, ok := h.prompts.GetPending(p); ok {
		t.Error("prompt shown for a learnt scroll")
	}
}

func TestReadScrollLevels(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	give(p, 30626, 1)
	give(p, 30627, 1)

	// Deadeye at 61: refused; at 62: prompt.
	setLevel(p, game.SkillPrayer, 61)
	if !h.u.readScroll(readEvent(p, 30626)) {
		t.Fatal("readScroll(Deadeye 61) = false, want claimed refusal")
	}
	if !sess.hasMessage("You need a Prayer level of at least 62 to learn Deadeye.") {
		t.Errorf("messages = %q, want the Deadeye level line", sess.messages)
	}
	if _, _, ok := h.prompts.GetPending(p); ok {
		t.Error("prompt shown below the Deadeye read level")
	}
	setLevel(p, game.SkillPrayer, 62)
	if !h.u.readScroll(readEvent(p, 30626)) {
		t.Fatal("readScroll(Deadeye 62) = false")
	}
	if _, _, ok := h.prompts.GetPending(p); !ok {
		t.Error("no prompt at Deadeye read level 62")
	}

	// Mystic Vigour at 62: refused (63 needed); the
	// message names "Mystic Vigour" (capital V).
	sess.messages = nil
	if !h.u.readScroll(readEvent(p, 30627)) {
		t.Fatal("readScroll(Mystic 62) = false, want claimed refusal")
	}
	if !sess.hasMessage("You need a Prayer level of at least 63 to learn Mystic Vigour.") {
		t.Errorf("messages = %q, want the Mystic Vigour level line", sess.messages)
	}
	setLevel(p, game.SkillPrayer, 63)
	if !h.u.readScroll(readEvent(p, 30627)) {
		t.Fatal("readScroll(Mystic 63) = false")
	}
	if _, _, ok := h.prompts.GetPending(p); !ok {
		t.Error("no prompt at Mystic Vigour read level 63")
	}
	// Locking scrolls have no read level: Prayer 1
	// still prompts (the prayer's own level gate is
	// core's, at activation).
	setLevel(p, game.SkillPrayer, 1)
	give(p, 21047, 1)
	if !h.u.readScroll(readEvent(p, 21047)) {
		t.Fatal("readScroll(Preserve at Prayer 1) = false")
	}
	if _, _, ok := h.prompts.GetPending(p); !ok {
		t.Error("no prompt for a locking scroll at Prayer 1")
	}
}

func TestReadScrollPromptLabels(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 99)
	for _, tc := range []struct {
		itemID int
		label  string
	}{
		{21047, "Learn Preserve"},
		{21034, "Learn Rigour"},
		{21079, "Learn Augury"},
		{30626, "Learn Deadeye"},
		{30627, "Learn Mystic vigour"},
	} {
		give(p, tc.itemID, 1)
		if !h.u.readScroll(readEvent(p, tc.itemID)) {
			t.Fatalf("readScroll(%d) = false", tc.itemID)
		}
		title, options, ok := h.prompts.GetPending(p)
		if !ok {
			t.Fatalf("readScroll(%d): no pending prompt", tc.itemID)
		}
		if title != ScrollIntro {
			t.Errorf("readScroll(%d) title = %q, want the scroll intro", tc.itemID, title)
		}
		if len(options) != 2 || options[0] != tc.label || options[1] != "Cancel" {
			t.Errorf("readScroll(%d) options = %q, want [%q Cancel]", tc.itemID, options, tc.label)
		}
		// Cancel the prompt for the next scroll.
		if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
			t.Fatalf("cancel click for %d not consumed", tc.itemID)
		}
	}
}

func TestReadScrollCancel(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	give(p, 21034, 1)
	if !h.u.readScroll(readEvent(p, 21034)) {
		t.Fatal("readScroll = false")
	}
	if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("cancel click not consumed")
	}
	if countItem(p, 21034) != 1 {
		t.Error("scroll consumed on Cancel")
	}
	if attrTrue(p, RigourUnlockedAttribute) {
		t.Error("Rigour learnt on Cancel")
	}
	if len(sess.messages) != 0 {
		t.Errorf("messages = %q, want none on Cancel", sess.messages)
	}
	if len(h.findEmitted(ScrollReadEventName)) != 0 {
		t.Error("prayer:scroll-read emitted on Cancel")
	}
}

func TestPromptLearnFlow(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	give(p, 21034, 1)
	if !h.u.readScroll(readEvent(p, 21034)) {
		t.Fatal("readScroll = false")
	}
	if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("Learn click not consumed")
	}
	if countItem(p, 21034) != 0 {
		t.Error("scroll not consumed on Learn")
	}
	if !attrTrue(p, RigourUnlockedAttribute) {
		t.Error("Rigour not learnt on Learn")
	}
	if got, _ := sess.varbitValue(5451); got != 1 {
		t.Errorf("varbit 5451 = %d, want 1", got)
	}
	if !sess.hasMessage("You study the scroll and learn a new prayer: Rigour") {
		t.Errorf("messages = %q, want the Rigour learned line (no period)", sess.messages)
	}
}

// ---- learnScroll ----

func TestLearnScrollLocking(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		itemID    int
		attribute string
		varbit    int
		line      string
	}{
		{21047, PreserveUnlockedAttribute, 5453, "You study the scroll and learn a new prayer: Preserve"},
		{21034, RigourUnlockedAttribute, 5451, "You study the scroll and learn a new prayer: Rigour"},
		{21079, AuguryUnlockedAttribute, 5452, "You study the scroll and learn a new prayer: Augury"},
	} {
		p, sess := newTestPlayer("alice")
		give(p, tc.itemID, 2)
		h.u.learnScroll(p, scrollRow(t, h, tc.itemID))
		if countItem(p, tc.itemID) != 1 {
			t.Errorf("item %d: count = %d, want 1 (one consumed)", tc.itemID, countItem(p, tc.itemID))
		}
		if !attrTrue(p, tc.attribute) {
			t.Errorf("item %d: attribute %s not set", tc.itemID, tc.attribute)
		}
		if got, _ := sess.varbitValue(tc.varbit); got != 1 {
			t.Errorf("item %d: varbit %d = %d, want 1", tc.itemID, tc.varbit, got)
		}
		if !sess.hasMessage(tc.line) {
			t.Errorf("item %d: messages = %q, want %q", tc.itemID, sess.messages, tc.line)
		}
		reads := h.findEmitted(ScrollReadEventName)
		found := false
		for _, payload := range reads {
			if ev, ok := payload.(*ScrollReadEvent); ok && ev.ItemID == tc.itemID && ev.Player == p {
				found = true
			}
		}
		if !found {
			t.Errorf("item %d: no prayer:scroll-read emit", tc.itemID)
		}
	}
}

func TestLearnScrollGuards(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	rigour := scrollRow(t, h, 21034)
	deadeye := scrollRow(t, h, 30626)

	// Already learnt: silent no-op.
	give(p, 21034, 1)
	p.SetAttribute(RigourUnlockedAttribute, true)
	h.u.learnScroll(p, rigour)
	if countItem(p, 21034) != 1 || len(sess.messages) != 0 {
		t.Errorf("learnt learnScroll consumed/messaged: count %d messages %q", countItem(p, 21034), sess.messages)
	}
	p.SetAttribute(RigourUnlockedAttribute, false)

	// Scroll absent: silent no-op.
	h.u.learnScroll(p, scrollRow(t, h, 21079))
	if attrTrue(p, AuguryUnlockedAttribute) {
		t.Error("Augury learnt without the scroll")
	}

	// Level dropped since the prompt: refusal, no
	// consume.
	give(p, 30626, 1)
	setLevel(p, game.SkillPrayer, 61)
	h.u.learnScroll(p, deadeye)
	if !sess.hasMessage("You need a Prayer level of at least 62 to learn Deadeye.") {
		t.Errorf("messages = %q, want the level refusal at learn time", sess.messages)
	}
	if countItem(p, 30626) != 1 || attrTrue(p, DeadeyeUnlockedAttribute) {
		t.Error("Deadeye learnt below its read level")
	}
}

func TestLearnScrollUpgradeDeadeye(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 62)
	give(p, 30626, 1)
	h.u.learnScroll(p, scrollRow(t, h, 30626))

	if countItem(p, 30626) != 0 {
		t.Error("Deadeye scroll not consumed")
	}
	if !attrTrue(p, DeadeyeUnlockedAttribute) {
		t.Error("Deadeye attribute not set")
	}
	if got, _ := sess.varbitValue(16097); got != 1 {
		t.Errorf("varbit 16097 = %d, want 1", got)
	}
	if p.Animation() == nil || p.Animation().ID != 12019 {
		t.Errorf("animation = %v, want seq 12019", p.Animation())
	}
	if p.Graphic() == nil || p.Graphic().ID != 3228 {
		t.Errorf("graphic = %v, want spotanim 3228", p.Graphic())
	}
	if !sess.hasSound(soundSend{2655, 1, 0, 1}) {
		t.Errorf("sounds = %v, want synth 2655 (1,0,1)", sess.sounds)
	}
	wantLine := "You study the scroll and learn a new prayer: <col=7f0000>Deadeye</col>"
	if !sess.hasString(wantLine) {
		t.Errorf("item box strings = %q, want %q", sess.strings, wantLine)
	}
	foundItem := false
	for _, item := range sess.items {
		if item.itemID == 30626 {
			foundItem = true
		}
	}
	if !foundItem {
		t.Errorf("item box items = %v, want the Deadeye scroll shown", sess.items)
	}
	// No chatbox learned line for upgrades (the box
	// carries it; sendBoxChatLine puts it in typed
	// mesbox chat, not game messages).
	if sess.hasMessage("You study the scroll and learn a new prayer: Deadeye") {
		t.Error("upgrade learn sent the locking chat line")
	}
	// Slot inactive: no upgrade glow varbit.
	if _, ok := sess.varbitValue(16090); ok {
		t.Error("varbit 16090 sent with Eagle Eye inactive")
	}
}

func TestLearnScrollUpgradeSyncsActiveSlot(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillPrayer, 63)
	give(p, 30627, 1)
	if !game.ActivatePrayer(p, game.PrayerMysticMight) {
		t.Fatal("ActivatePrayer(Mystic Might) = false")
	}
	sess.varbits = nil
	h.u.learnScroll(p, scrollRow(t, h, 30627))
	// The learnt upgrade lights its glow varbit over
	// the active slot (core SyncPrayerUpgrade).
	if got, ok := sess.varbitValue(16091); !ok || got != 1 {
		t.Errorf("varbit 16091 = %d (sent %v), want 1", got, ok)
	}
	if p.Animation() == nil || p.Animation().ID != 12020 {
		t.Errorf("animation = %v, want seq 12020", p.Animation())
	}
	if p.Graphic() == nil || p.Graphic().ID != 3229 {
		t.Errorf("graphic = %v, want spotanim 3229", p.Graphic())
	}
	wantLine := "You study the scroll and learn a new prayer: <col=7f0000>Mystic <col=7f0000>Vigour</col>"
	if !sess.hasString(wantLine) {
		t.Errorf("item box strings = %q, want %q", sess.strings, wantLine)
	}
	if !game.IsMysticVigour(&p.Mobile) {
		t.Error("IsMysticVigour = false with the slot on and the scroll learnt")
	}
}

// ---- prayer:unlock ----

func TestUnlockPrayerEvent(t *testing.T) {
	h := newHarness(t)
	p, sess := newTestPlayer("alice")

	h.hub.EmitCustomEvent(UnlockEventName, &UnlockPrayerRequest{Player: p, Prayer: game.PrayerRigour})
	if !attrTrue(p, RigourUnlockedAttribute) {
		t.Error("prayer:unlock did not grant Rigour")
	}
	if got, _ := sess.varbitValue(5451); got != 1 {
		t.Errorf("varbit 5451 = %d, want 1", got)
	}
	if len(sess.messages) != 0 {
		t.Errorf("messages = %q, want none (unlock is silent)", sess.messages)
	}

	// Upgrades, knight prayers, ungated prayers and
	// invalid ids are ignored.
	for _, prayer := range []int{game.PrayerEagleEye, game.PrayerMysticMight, game.PrayerChivalry, game.PrayerThickSkin, -1, 99} {
		h.hub.EmitCustomEvent(UnlockEventName, &UnlockPrayerRequest{Player: p, Prayer: prayer})
	}
	if attrTrue(p, DeadeyeUnlockedAttribute) || attrTrue(p, MysticVigourUnlockedAttribute) {
		t.Error("prayer:unlock granted an upgrade")
	}
	// Preserve/Augury grant too.
	h.hub.EmitCustomEvent(UnlockEventName, &UnlockPrayerRequest{Player: p, Prayer: game.PrayerPreserve})
	h.hub.EmitCustomEvent(UnlockEventName, &UnlockPrayerRequest{Player: p, Prayer: game.PrayerAugury})
	if !attrTrue(p, PreserveUnlockedAttribute) || !attrTrue(p, AuguryUnlockedAttribute) {
		t.Error("prayer:unlock did not grant Preserve/Augury")
	}
}

// ---- named Read matching through the hub ----

func TestNamedReadMatching(t *testing.T) {
	h := newHarness(t)
	h.hub.SetItemResolver(func(id int) (string, bool) {
		switch id {
		case 21034:
			return "Dexterous prayer scroll", false
		case 21035:
			return "Dexterous prayer scroll", true
		}
		return "", false
	})
	h.hub.SetItemActionsResolver(func(id int) []string {
		if id == 21035 {
			return []string{"", "", "", "", "Drop"}
		}
		return []string{"Read", "", "", "", "Drop"}
	})
	p, _ := newTestPlayer("alice")
	give(p, 21034, 1)
	give(p, 21035, 1)

	// The unnoted scroll's Read claims and prompts.
	if !h.hub.EmitItemAction(readEvent(p, 21034)) {
		t.Fatal("EmitItemAction(21034 Read) unclaimed")
	}
	if _, _, ok := h.prompts.GetPending(p); !ok {
		t.Error("no prompt after the named Read")
	}
	// The noted form shares the name but has no Read
	// action: the click falls through.
	if h.hub.EmitItemAction(readEvent(p, 21035)) {
		t.Error("EmitItemAction(21035) claimed, want noted fall-through")
	}
}

// ---- no-cache defaults ----

func TestDefaultTablesGate(t *testing.T) {
	// An instance with no installed tables (NoCache)
	// still gates, syncs and reads by exact id through
	// the cited constants.
	u := newPrayerUnlocks()
	p, sess := newTestPlayer("alice")
	ev := gateEvent(p, game.PrayerRigour)
	u.prayerRequirements(ev)
	if ev.Disabled == nil || !*ev.Disabled {
		t.Error("default-tables gate left locked Rigour usable")
	}
	u.syncUnlocks(p)
	if got, _ := sess.varbitValue(5451); got != 0 {
		t.Errorf("varbit 5451 = %d, want 0", got)
	}
	if got, _ := sess.varbitValue(3909); got != 8 {
		t.Errorf("varbit 3909 = %d, want 8 (fail-open)", got)
	}
	if u.scrollFor(21034) == nil || u.scrollFor(21035) != nil {
		t.Error("default scrollFor broke exact-id parity")
	}
	if !strings.Contains(ScrollIntro, "absorb its power") {
		t.Error("ScrollIntro drifted")
	}
}
