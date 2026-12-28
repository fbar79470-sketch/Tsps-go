// Package dragonfire is the Go port of
// plugins/combat/DragonfireProtection.js (253 lines, commit
// bfd81e3): the antifire/super-antifire protection state the
// Potions content writes, its expiry warning and expiry
// lines, and the chromatic dragonfire damage resolution the
// Dragons combat method rolls against. It is a library, not
// an entry plugin: the Potions and Dragons plugins call Init
// from their Register, as TS calls
// initDragonfireProtectionCoreAccess from each plugin that
// uses the module.
//
// State shape (DragonfireProtection.js:1-10): the live state
// {tier, label, endsAt, warned} rides the non-persisted
// attribute "combat:dragonfire:protection"; the persisted
// attribute "combat:dragonfire:tier" carries {tier, label}
// so a relog rebuilds the state from the fire-immunity
// timer's seconds remaining (the timer pauses offline; the
// wall-clock end does not persist). Go attributes are
// JSON-shaped maps, so readers tolerate float64 numbers
// (the Slayer snapshot precedent) and writers re-set the
// whole map on mutation, where TS mutates the live object.
//
// The clock is injectable for tests: TS reads Date.now()
// directly; Go reads the package clock, which Init leaves
// at the wall clock and tests replace through SetClock.
package dragonfire

import (
	"math"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AttrState is ATTR_DRAGONFIRE_STATE: the live protection
// state (not persisted).
const AttrState = "combat:dragonfire:protection"

// AttrTier is ATTR_DRAGONFIRE_TIER: the persisted
// {tier, label} pair a relog rebuilds the state from.
const AttrTier = "combat:dragonfire:tier"

// Protection tiers (DragonfireProtectionTier,
// DragonfireProtection.js:12-16).
const (
	TierNone          = 0
	TierAntifire      = 1
	TierSuperAntifire = 2
)

// Expiry warnings come 30 ticks before an antifire potion
// ends and 20 before a super antifire (rsprox captures,
// DragonfireProtection.js:18-23); the line's colour is
// 7f007f.
var expiryWarningMs = map[int]int64{
	TierAntifire:      30 * 600,
	TierSuperAntifire: 20 * 600,
}

const expiryMessageColour = "7f007f"

// Damage table (Wiki Dragonfire, DragonfireProtection.js:
// 25-31): a shield or Protect from Magic sets the damage
// range before the roll, a won Magic accuracy roll caps it
// at 30, and an antifire potion subtracts 15 from the
// rolled damage.
const (
	shieldMaxHit      = 5
	prayerMaxHit      = 10
	resistedMaxHit    = 30
	antifireReduction = 15
)

// The breath lines (DragonfireProtection.js:33-38).
const (
	ResistMessage        = "You manage to resist some of the dragon fire!"
	FullBurnMessage      = "You're horribly burnt by the dragon fire!"
	ShieldMessage        = "Your shield absorbs most of the dragon fire!"
	PrayerMessage        = "Your prayers resist some of the dragon fire!"
	AntifireMessage      = "Your antifire potion helps to protect you from the dragon's breath!"
	SuperAntifireMessage = "Your super antifire potion completely protects you from the dragon fire!"
)

// BreathEventName is DRAGONFIRE_BREATH_EVENT
// ("combat:dragonfire-breath"): sent for every breath that
// reaches a player, so a worn shield can absorb it.
// Listeners may append lines to the payload's Messages.
const BreathEventName = "combat:dragonfire-breath"

// StatusApplyEventName is the "combat:status-apply" query
// the tier read consults: content that makes a player
// immune to dragonfire outright (a league relic) clears
// Allow, as for poison.
const StatusApplyEventName = "combat:status-apply"

// spamChatType is ChatType.SPAM (105), the filterable
// channel the layer lines ride (the prayer cluster's
// spamChatType precedent).
const spamChatType = 105

// Message is one breath line: text, and whether it rides
// the spam filter (DragonfireProtection.js game/spam).
type Message struct {
	Text string
	Spam bool
}

// BreathEvent is the "combat:dragonfire-breath" payload
// (DragonfireProtection.js:130-134): the attacker, the
// player, and the lines the protection layers produced.
// Handlers receive a pointer so appended Messages are
// visible to the emitter.
type BreathEvent struct {
	Attacker *game.Mobile
	Player   *game.Player
	Messages []Message
}

// StatusApplyRequest is the "combat:status-apply" payload
// (DragonfireProtection.js:140-144): the target, the status
// kind ("dragonfire"), and the allow answer, which starts
// true. Handlers receive a pointer so clearing Allow is
// visible to the emitter.
type StatusApplyRequest struct {
	Target *game.Player
	Kind   string
	Allow  bool
}

// ResolveOptions carries resolveChromaticDragonfireDamage's
// options: MaxHit (default 50) and PrayerProtects (false
// for metallic dragons, whose fire ignores Protect from
// Magic). PrayerProtectsSet distinguishes an explicit false
// from the TS default true.
type ResolveOptions struct {
	MaxHit            int
	MaxHitSet         bool
	PrayerProtects    bool
	PrayerProtectsSet bool
}

// Result is resolveChromaticDragonfireDamage's return: the
// damage, whether the accuracy roll (when one ran) was won,
// and the lines to send.
type Result struct {
	Damage   int
	Accurate bool
	Messages []Message
}

// state is the live protection state (the TS object behind
// AttrState).
type state struct {
	tier   int
	label  string
	endsAt int64 // wall-clock ms
	warned bool
}

var (
	mu     sync.RWMutex
	emitFn func(name string, payload any)
	nowFn  = func() int64 { return time.Now().UnixMilli() }
	randFn = rand.Float64
)

// Init is initDragonfireProtectionCoreAccess: called from
// each plugin that uses this module, before any dragonfire
// logic runs. It captures the emit surface and persists the
// tier attribute (with a nil default, as TS passes null).
func Init(api *plugins.Api) {
	if api == nil {
		return
	}
	mu.Lock()
	emitFn = api.EmitCustomEvent
	mu.Unlock()
	api.PersistAttribute(AttrTier, nil)
}

// SetClock replaces the wall clock (tests only); nil
// restores the wall clock.
func SetClock(fn func() int64) {
	mu.Lock()
	defer mu.Unlock()
	if fn == nil {
		nowFn = func() int64 { return time.Now().UnixMilli() }
		return
	}
	nowFn = fn
}

// SetRand replaces the damage-roll random source (tests
// only); nil restores the default.
func SetRand(fn func() float64) {
	mu.Lock()
	defer mu.Unlock()
	if fn == nil {
		randFn = rand.Float64
		return
	}
	randFn = fn
}

func now() int64 {
	mu.RLock()
	defer mu.RUnlock()
	return nowFn()
}

func emit(name string, payload any) {
	mu.RLock()
	fn := emitFn
	mu.RUnlock()
	if fn != nil {
		fn(name, payload)
	}
}

// attrInt reads a JSON-shaped number tolerantly: ints
// round-trip through saves as float64.
func attrInt(value any) (int64, bool) {
	switch n := value.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return int64(n), true
	case float32:
		return int64(n), true
	}
	return 0, false
}

func readState(player *game.Player) *state {
	raw, ok := player.GetAttribute(AttrState).(map[string]any)
	if !ok {
		return nil
	}
	st := &state{label: "antifire potion"}
	if tier, ok := attrInt(raw["tier"]); ok {
		st.tier = int(tier)
	}
	if label, ok := raw["label"].(string); ok && label != "" {
		st.label = label
	}
	if endsAt, ok := attrInt(raw["endsAt"]); ok {
		st.endsAt = endsAt
	}
	if warned, ok := raw["warned"].(bool); ok {
		st.warned = warned
	}
	return st
}

func writeState(player *game.Player, st *state) {
	player.SetAttribute(AttrState, map[string]any{
		"tier":   st.tier,
		"label":  st.label,
		"endsAt": st.endsAt,
		"warned": st.warned,
	})
}

// peekState is upstream readState: the current protection
// state read without side effects. A finished state reads
// as nil but is left for the player's tick (NormalizeState
// via Process) to clear with its expiry notice, so a dragon
// attack or a death handler on the expiry tick sends
// nothing and the player is still told exactly once. With
// no state, a running fire timer reads as the persisted
// tier (a plain antifire when no tier was saved), without
// rebuilding the state here.
func peekState(player *game.Player) *state {
	if player == nil {
		return nil
	}
	if st := readState(player); st != nil {
		if st.endsAt > 0 && now() >= st.endsAt {
			return nil
		}
		return st
	}
	timer := player.GetCombat().FireImmunityTimer()
	if timer == nil || timer.Finished() || timer.SecondsRemaining() <= 0 {
		return nil
	}
	st := &state{tier: TierAntifire, label: "antifire potion"}
	if saved, ok := player.GetAttribute(AttrTier).(map[string]any); ok {
		if tier, ok := attrInt(saved["tier"]); ok {
			st.tier = int(tier)
		}
		if label, ok := saved["label"].(string); ok && label != "" {
			st.label = label
		}
	}
	return st
}

// NormalizeState is normalizeState, the player's tick: it
// expires a finished state with its notice, or rebuilds
// the state from a running fire timer (a relog), and
// returns what is left. Readers use peekState instead.
func NormalizeState(player *game.Player) *state {
	if player == nil {
		return nil
	}
	st := readState(player)
	nowMs := now()
	if st != nil && st.endsAt > 0 && nowMs >= st.endsAt {
		ClearProtection(player)
		player.SendMessage("<col=" + expiryMessageColour + ">Your " + st.label + " has expired.</col>")
		return nil
	}
	if st != nil {
		return st
	}
	timer := player.GetCombat().FireImmunityTimer()
	if timer != nil && !timer.Finished() {
		if secondsRemaining := timer.SecondsRemaining(); secondsRemaining > 0 {
			fallback := &state{
				tier:   TierAntifire,
				label:  "antifire potion",
				endsAt: nowMs + int64(secondsRemaining)*1000,
			}
			if saved, ok := player.GetAttribute(AttrTier).(map[string]any); ok {
				if tier, ok := attrInt(saved["tier"]); ok {
					fallback.tier = int(tier)
				}
				if label, ok := saved["label"].(string); ok && label != "" {
					fallback.label = label
				}
			}
			writeState(player, fallback)
			return fallback
		}
	}
	return nil
}

// SetProtection is setDragonfireProtection: record the
// tier, label and wall-clock end, persist the tier pair,
// and start the fire-immunity timer. It reports whether
// the protection was set.
func SetProtection(player *game.Player, tier, seconds int, label string) bool {
	if player == nil || seconds <= 0 {
		return false
	}
	normalizedTier := tier
	if normalizedTier < TierNone {
		normalizedTier = TierNone
	}
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		trimmed = "antifire potion"
	}
	st := &state{
		tier:   normalizedTier,
		label:  trimmed,
		endsAt: now() + int64(seconds)*1000,
	}
	writeState(player, st)
	player.SetAttribute(AttrTier, map[string]any{"tier": st.tier, "label": st.label})
	player.GetCombat().StartFireImmunity(seconds)
	return true
}

// ClearProtection is clearDragonfireProtection: drop the
// state and the persisted tier, and stop the fire timer.
func ClearProtection(player *game.Player) {
	if player == nil {
		return
	}
	player.SetAttribute(AttrState, nil)
	player.SetAttribute(AttrTier, nil)
	player.GetCombat().StopFireImmunity()
}

// Process is processDragonfireProtection: the per-tick
// expiry warning (once, when the remaining time crosses
// the tier's warning window).
func Process(player *game.Player) {
	st := NormalizeState(player)
	if st == nil {
		return
	}
	remainingMs := st.endsAt - now()
	warningMs, ok := expiryWarningMs[st.tier]
	if !ok {
		warningMs = expiryWarningMs[TierAntifire]
	}
	if !st.warned && remainingMs <= warningMs {
		st.warned = true
		writeState(player, st)
		player.SendMessage("<col=" + expiryMessageColour + ">Your " + st.label + " is about to expire.</col>")
	}
}

// EmitBreath is emitDragonfireBreath: lets a worn shield
// absorb the breath; returns the payload with any lines a
// listener added. Exported for breaths resolved outside
// this package (the King Black Dragon's own table).
func EmitBreath(attacker *game.Mobile, player *game.Player, messages []Message) []Message {
	event := &BreathEvent{Attacker: attacker, Player: player, Messages: messages}
	emit(BreathEventName, event)
	return event.Messages
}

// Tier is getDragonfireProtectionTier: the player's
// protection tier — full protection when content makes
// them immune to dragonfire outright (a league relic
// answers "combat:status-apply" for it, as for poison),
// else their potion's tier.
func Tier(player *game.Player) int {
	if player == nil {
		return TierNone
	}
	status := &StatusApplyRequest{Target: player, Kind: "dragonfire", Allow: true}
	emit(StatusApplyEventName, status)
	if !status.Allow {
		return TierSuperAntifire
	}
	return PotionTier(player)
}

// PotionTier is getDragonfirePotionTier: the tier of the
// antifire potion the player has active, ignoring anything
// else that protects them.
func PotionTier(player *game.Player) int {
	if st := peekState(player); st != nil {
		return st.tier
	}
	return TierNone
}

// HasDragonProtectionGear is CombatEquipment.
// hasDragonProtectionGear (CombatEquipment.ts:14-18): a
// worn anti-dragon/dragonfire shield (matched by cache
// name, unnoted) protects like an anti-dragon shield.
func HasDragonProtectionGear(player *game.Player) bool {
	if player == nil {
		return false
	}
	shield := player.Equipment().ItemAt(game.ShieldSlot)
	if shield.ID() <= 0 {
		return false
	}
	if defs := player.ItemDefinitions(); defs != nil && defs.IsNoted(shield.ID()) {
		return false
	}
	switch player.ItemName(shield.ID()) {
	case "Anti-dragon shield", "Anti-dragon shield (nz)", "Dragonfire shield", "Dragonfire ward", "Ancient wyvern shield":
		return true
	}
	return false
}

// Resolve is resolveChromaticDragonfireDamage: regular
// (chromatic, brutal and metallic) dragonfire against a
// player. PrayerProtects false is metallic dragons, whose
// fire ignores Protect from Magic. It returns the damage
// and the messages to send, one per protection layer as
// live sends them.
func Resolve(attacker *game.Mobile, player *game.Player, options ResolveOptions) Result {
	maxHit := 50
	if options.MaxHitSet {
		maxHit = options.MaxHit
		if maxHit < 0 {
			maxHit = 0
		}
	}
	prayerProtects := true
	if options.PrayerProtectsSet {
		prayerProtects = options.PrayerProtects
	}
	tier := Tier(player)

	if tier >= TierSuperAntifire {
		// The potion's message is the potion's; an immunity
		// granted by content says nothing.
		var messages []Message
		if PotionTier(player) >= TierSuperAntifire {
			messages = []Message{{Text: SuperAntifireMessage, Spam: true}}
		}
		return Result{Damage: 0, Accurate: true, Messages: EmitBreath(attacker, player, messages)}
	}

	accurate := true
	var max int
	var messages []Message
	if HasDragonProtectionGear(player) {
		max = shieldMaxHit
		messages = append(messages, Message{Text: ShieldMessage, Spam: true})
	} else if prayerProtects && game.PrayerActive(&player.Mobile, game.PrayerProtectFromMagic) {
		max = prayerMaxHit
		messages = append(messages, Message{Text: PrayerMessage, Spam: true})
	} else {
		accurate = game.RollAccuracyMobiles(attacker, &player.Mobile, game.CombatTypeMagic)
		if accurate {
			max = resistedMaxHit
			if maxHit < max {
				max = maxHit
			}
			messages = append(messages, Message{Text: ResistMessage})
		} else {
			max = maxHit
			messages = append(messages, Message{Text: FullBurnMessage})
		}
	}

	mu.RLock()
	random := randFn
	mu.RUnlock()
	damage := int(random() * float64(max+1)) // Misc.randomInclusive(0, max)
	if damage > max {
		damage = max
	}
	if tier >= TierAntifire {
		damage -= antifireReduction
		if damage < 0 {
			damage = 0
		}
		messages = append(messages, Message{Text: AntifireMessage, Spam: true})
	}
	return Result{Damage: damage, Accurate: accurate, Messages: EmitBreath(attacker, player, messages)}
}

// SendMessages is sendDragonfireMessages: layer messages
// go to the spam filter, the rest are game messages.
func SendMessages(player *game.Player, messages []Message) {
	if player == nil {
		return
	}
	for _, message := range messages {
		if message.Spam {
			player.SendTypedMessage(spamChatType, message.Text, "")
		} else {
			player.SendMessage(message.Text)
		}
	}
}
