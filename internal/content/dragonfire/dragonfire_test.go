package dragonfire

// Dragonfire tests: the resolve tiers (shield, prayer,
// resisted, full burn, antifire, super antifire, metallic
// prayer-ignoring), the status-apply immunity seam, the
// protection lifecycle (warn/expire/relog rebuild), and
// message routing.

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeSession records game and typed messages.
type fakeSession struct {
	game.SessionPort
	messages []string
	typed    []typedMessage
}

type typedMessage struct {
	chatType int
	message  string
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }

func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if m == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) countMessage(want string) int {
	n := 0
	for _, m := range s.messages {
		if m == want {
			n++
		}
	}
	return n
}

// stubDefs answers item names and noted-ness; every other
// definition read panics through the nil embed, which is
// fine: the gear check reads only these two.
type stubDefs struct {
	game.ItemDefinitionSource
	names map[int]string
	noted map[int]bool
}

func (s stubDefs) ItemName(id int) string { return s.names[id] }
func (s stubDefs) IsNoted(id int) bool    { return s.noted[id] }

// testPlayer builds a registered player with a fake
// session and stub item definitions.
func testPlayer(t *testing.T, name string) (*game.Player, *fakeSession) {
	t.Helper()
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	sess := &fakeSession{}
	p.Session = sess
	p.SetItemDefinitions(stubDefs{
		names: map[int]string{
			1540:  "Anti-dragon shield",
			11283: "Dragonfire shield",
			22002: "Dragonfire ward",
			21633: "Ancient wyvern shield",
			11710: "Wooden shield",
		},
		noted: map[int]bool{1541: true},
	})
	skills := p.Skills()
	skills.SetMaxLevel(game.SkillPrayer, 99)
	skills.SetCurrentLevel(game.SkillPrayer, 99, false)
	return p, sess
}

// forceAccuracy pins the Magic accuracy roll's outcome.
func forceAccuracy(t *testing.T, accurate bool) {
	t.Helper()
	game.Hooks.ModifyAccuracyOutcome = func(a, target *game.Mobile, rolled bool) *bool {
		return &accurate
	}
	t.Cleanup(func() { game.Hooks.ModifyAccuracyOutcome = nil })
}

// setupClock installs a fake clock and a max-roll rand.
func setupClock(t *testing.T) *int64 {
	t.Helper()
	nowMs := int64(1_000_000)
	SetClock(func() int64 { return nowMs })
	SetRand(func() float64 { return 0.999 })
	game.SetCombatCycleSource(func() int64 { return 100 })
	t.Cleanup(func() {
		SetClock(nil)
		SetRand(nil)
		game.SetCombatCycleSource(nil)
	})
	return &nowMs
}

func wearShield(p *game.Player, id int) {
	p.Equipment().Set(game.ShieldSlot, game.NewItem(id, 1))
}

func messagesOf(result Result) []string {
	var out []string
	for _, m := range result.Messages {
		out = append(out, m.Text)
	}
	return out
}

func hasText(result Result, want string) bool {
	for _, m := range result.Messages {
		if m.Text == want {
			return true
		}
	}
	return false
}

// TestResolveTiers: every protection layer at a max roll.
func TestResolveTiers(t *testing.T) {
	setupClock(t)
	attacker := &game.NewNPC(260, game.Location{X: 3201, Y: 3200, Z: 0}).Mobile

	// Super antifire: no damage, its line.
	p, _ := testPlayer(t, "alice")
	SetProtection(p, TierSuperAntifire, 180, "super antifire potion")
	result := Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 0 || !result.Accurate || !hasText(result, SuperAntifireMessage) {
		t.Errorf("super antifire = %+v, want 0 damage with its line", result)
	}

	// Shield: max 5.
	p, _ = testPlayer(t, "bob")
	wearShield(p, 1540)
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 5 || !hasText(result, ShieldMessage) {
		t.Errorf("shield = %+v, want 5 with the shield line", result)
	}
	// A noted shield does not protect.
	p.SetItemDefinitions(stubDefs{names: map[int]string{1541: "Anti-dragon shield"}, noted: map[int]bool{1541: true}})
	wearShield(p, 1541)
	forceAccuracy(t, false)
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 50 || !hasText(result, FullBurnMessage) {
		t.Errorf("noted shield = %+v, want the full burn", result)
	}

	// Protect from Magic: max 10; metallic fire ignores it.
	p, _ = testPlayer(t, "carol")
	if !game.ActivatePrayer(p, game.PrayerProtectFromMagic) {
		t.Fatal("Protect from Magic did not activate")
	}
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 10 || !hasText(result, PrayerMessage) {
		t.Errorf("prayer = %+v, want 10 with the prayer line", result)
	}
	result = Resolve(attacker, p, ResolveOptions{PrayerProtects: false, PrayerProtectsSet: true})
	if result.Damage != 50 || !hasText(result, FullBurnMessage) {
		t.Errorf("metallic vs prayer = %+v, want the full burn", result)
	}

	// Resisted: a won accuracy roll caps at 30.
	forceAccuracy(t, true)
	p, _ = testPlayer(t, "dave")
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 30 || !result.Accurate || !hasText(result, ResistMessage) {
		t.Errorf("resisted = %+v, want 30 with the resist line", result)
	}
	// A lower maxHit caps the resisted range too.
	result = Resolve(attacker, p, ResolveOptions{MaxHit: 20, MaxHitSet: true})
	if result.Damage != 20 {
		t.Errorf("resisted maxHit 20 = %d, want 20", result.Damage)
	}

	// Antifire subtracts 15 after the roll.
	SetProtection(p, TierAntifire, 360, "antifire potion")
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 15 || !hasText(result, AntifireMessage) {
		t.Errorf("antifire resisted = %+v, want 15 with the antifire line", result)
	}
	forceAccuracy(t, false)
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 35 {
		t.Errorf("antifire full burn = %d, want 35", result.Damage)
	}
	// Shield + antifire floors at 0.
	wearShield(p, 1540)
	result = Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 0 {
		t.Errorf("shield+antifire = %d, want 0", result.Damage)
	}
}

// TestStatusApplyImmunity: content answering
// "combat:status-apply" with Allow=false makes the tier
// full protection, silently; breath listeners may append
// lines.
func TestStatusApplyImmunity(t *testing.T) {
	setupClock(t)
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "DragonfireTest",
		Register: func(api *plugins.Api) {
			Init(api)
			api.OnCustomEvent(StatusApplyEventName, func(payload any) {
				if req, ok := payload.(*StatusApplyRequest); ok {
					req.Allow = false
				}
			})
			api.OnCustomEvent(BreathEventName, func(payload any) {
				if ev, ok := payload.(*BreathEvent); ok {
					ev.Messages = append(ev.Messages, Message{Text: "Absorbed.", Spam: true})
				}
			})
		},
	}}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.Load()
	t.Cleanup(func() {
		mu.Lock()
		emitFn = nil
		mu.Unlock()
	})

	p, _ := testPlayer(t, "alice")
	if got := Tier(p); got != TierSuperAntifire {
		t.Errorf("Tier = %d, want %d under status-apply immunity", got, TierSuperAntifire)
	}
	attacker := &game.NewNPC(260, game.Location{X: 3201, Y: 3200, Z: 0}).Mobile
	result := Resolve(attacker, p, ResolveOptions{})
	if result.Damage != 0 {
		t.Errorf("damage = %d, want 0", result.Damage)
	}
	if hasText(result, SuperAntifireMessage) {
		t.Error("content-granted immunity sent the potion's line")
	}
	if !hasText(result, "Absorbed.") {
		t.Errorf("messages = %v, want the breath listener's line", messagesOf(result))
	}
}

// TestProtectionLifecycle: warn once at the tier's
// window, expire with the line, and rebuild after a
// relog from the fire timer + persisted tier.
func TestProtectionLifecycle(t *testing.T) {
	nowMs := setupClock(t)
	p, sess := testPlayer(t, "alice")
	if !SetProtection(p, TierAntifire, 360, "antifire potion") {
		t.Fatal("SetProtection failed")
	}
	if got := PotionTier(p); got != TierAntifire {
		t.Errorf("PotionTier = %d, want %d", got, TierAntifire)
	}
	if got := p.GetCombat().FireImmunityTimer().SecondsRemaining(); got <= 350 || got > 360 {
		t.Errorf("fire timer = %d, want (350,360]", got)
	}
	// Warning at 30 ticks (18s) out, once.
	*nowMs += 360*1000 - 18000
	Process(p)
	Process(p)
	if got := sess.countMessage("<col=7f007f>Your antifire potion is about to expire.</col>"); got != 1 {
		t.Errorf("warnings = %d, want 1", got)
	}
	// A read on the expiry tick (a dragon attack) sees no
	// protection but sends nothing and clears nothing; the
	// player's tick then expires it with its line, once.
	*nowMs += 18000
	if got := PotionTier(p); got != TierNone {
		t.Errorf("PotionTier at expiry = %d, want %d", got, TierNone)
	}
	if sess.hasMessage("<col=7f007f>Your antifire potion has expired.</col>") {
		t.Error("expiry read sent the expiry line")
	}
	Process(p)
	Process(p)
	if got := sess.countMessage("<col=7f007f>Your antifire potion has expired.</col>"); got != 1 {
		t.Errorf("expiry lines = %d, want 1", got)
	}
	if !sess.hasMessage("<col=7f007f>Your antifire potion has expired.</col>") {
		t.Errorf("messages = %v, want the expiry line", sess.messages)
	}
	if got := PotionTier(p); got != TierNone {
		t.Errorf("PotionTier = %d, want %d after expiry", got, TierNone)
	}

	// Super antifire warns 20 ticks (12s) out.
	p2, sess2 := testPlayer(t, "bob")
	SetProtection(p2, TierSuperAntifire, 180, "super antifire potion")
	*nowMs += 180*1000 - 12000
	Process(p2)
	if !sess2.hasMessage("<col=7f007f>Your super antifire potion is about to expire.</col>") {
		t.Errorf("messages = %v, want the super warning", sess2.messages)
	}

	// Relog rebuild: live state gone, persisted tier and
	// fire timer remain.
	p3, _ := testPlayer(t, "carol")
	SetProtection(p3, TierSuperAntifire, 180, "super antifire potion")
	p3.SetAttribute(AttrState, nil)
	if got := PotionTier(p3); got != TierSuperAntifire {
		t.Errorf("peeked PotionTier = %d, want %d", got, TierSuperAntifire)
	}
	if readState(p3) != nil {
		t.Error("peek rebuilt the state; only the tick may")
	}
	Process(p3)
	st := readState(p3)
	if st == nil || st.label != "super antifire potion" {
		t.Errorf("rebuilt state = %+v, want the saved label", st)
	}
	if st.endsAt <= *nowMs || st.endsAt > *nowMs+180*1000 {
		t.Errorf("rebuilt endsAt = %d, want within (now, now+180s]", st.endsAt)
	}
}

// TestSendMessages: spam rides type 105, the rest are
// game messages.
func TestSendMessages(t *testing.T) {
	p, sess := testPlayer(t, "alice")
	SendMessages(p, []Message{
		{Text: ResistMessage},
		{Text: ShieldMessage, Spam: true},
	})
	if !sess.hasMessage(ResistMessage) {
		t.Errorf("messages = %v, want the resist line", sess.messages)
	}
	if len(sess.typed) != 1 || sess.typed[0].chatType != 105 || sess.typed[0].message != ShieldMessage {
		t.Errorf("typed = %v, want the shield line at 105", sess.typed)
	}
}

// TestHasDragonProtectionGear: the shield name set.
func TestHasDragonProtectionGear(t *testing.T) {
	p, _ := testPlayer(t, "alice")
	if HasDragonProtectionGear(p) {
		t.Error("empty shield slot reported gear")
	}
	for _, id := range []int{1540, 11283, 22002, 21633} {
		wearShield(p, id)
		if !HasDragonProtectionGear(p) {
			t.Errorf("shield %d not recognized", id)
		}
	}
	wearShield(p, 11710)
	if HasDragonProtectionGear(p) {
		t.Error("wooden shield reported as dragon protection")
	}
}
