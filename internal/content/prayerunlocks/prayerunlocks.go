// Prayers that Prayer level alone does not unlock
// (PrayerUnlocks.plugin.js, 314 lines, upstream commit
// bfd81e3): Chivalry and Piety behind King's Ransom (the
// Knight Waves activity is unimplemented upstream too,
// so quest completion stands in for it), Preserve /
// Rigour / Augury behind their prayer scrolls, and the
// Deadeye / Mystic Vigour scrolls upgrading Eagle Eye /
// Mystic Might in-slot. The lock gate rides the
// onPrayerDisabled hub family (internal/plugins/prayer.go),
// consulted by core before every level check, so a lock
// refusal beats a level refusal exactly as TS's canUse
// orders them (PrayerHandler.ts:320-329).
//
// THE KING'S RANSOM GATE FAILS OPEN, deliberately and
// TS-faithfully: kingsRansomComplete treats an
// unanswered quest:is-complete query as complete
// ("Disabled or unavailable quests impose no
// requirement", PrayerUnlocks.plugin.js:104-110), so
// Chivalry and Piety are usable until a quest system
// answers kings_ransom false. See QuestCompleteQuery
// (events.go) for the producer obligation this creates.
//
// RESIDUALS (recorded, not silent):
//   - (a) The upgrade-learned feedback skips
//     sendTab(5) (PrayerUnlocks.plugin.js:246): Go has
//     no tab-send seam. Cosmetic only — the animation,
//     graphic, sound and item box all play.
//   - (b) Zeal is out of scope: it is Fractured Archive
//     content upstream (bookPrayer substitution + Horn
//     of Bran unlock), not PrayerUnlocks. The gate
//     returns no opinion for Zeal, which stays
//     unreachable (buttonId -1, no Go bookPrayer); the
//     onPrayerDisabled family serves it later.
//   - (c) No Go producer answers prayer:unlocks-bypass,
//     prayer:sync-unlocks, ironman:mode-changed or
//     quest:stage-changed yet (PvP mode, Last Man
//     Standing, Duel Arena, the Grimoire, ironman modes
//     and quests are unported). The queries and
//     handlers are wired anyway, as TS wires them, so
//     each starts working the moment its producer
//     lands.
package prayerunlocks

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Messages (PrayerUnlocks.plugin.js:41-63). The scroll
// lines are the OSRS Wiki transcripts (Transcript:
// Dexterous / Arcane / Torn prayer scroll); the lock
// lines are upstream's own wording.
const (
	// ScrollIntro is the Read confirm prompt's title
	// (SCROLL_INTRO, PrayerUnlocks.plugin.js:45-47).
	ScrollIntro = "You can make out some faded words on the ancient parchment. " +
		"It appears to be an archaic invocation of the gods! Would you like to absorb its power? " +
		"This will consume the scroll."
	// AlreadyLearnedMessage is the re-read line for a
	// learnt scroll (ALREADY_LEARNED,
	// PrayerUnlocks.plugin.js:55-56).
	AlreadyLearnedMessage = "You can make out some faded words on the ancient parchment. " +
		"It appears to be an archaic invocation of the gods. However there's nothing more for you to learn."
	// PrayerLockedMessage refuses a locked scroll
	// prayer (PRAYER_LOCKED, PrayerUnlocks.plugin.js:60).
	PrayerLockedMessage = "You have not unlocked that prayer."
	// kingsRansomLockedPrefix heads the King's Ransom
	// refusal (KINGS_RANSOM_LOCKED,
	// PrayerUnlocks.plugin.js:61): the prayer's name and
	// a period follow.
	kingsRansomLockedPrefix = "Complete King's Ransom to unlock"
	// busyMessage refuses a scroll Read mid-modal
	// (PrayerUnlocks.plugin.js:258).
	busyMessage = "You cannot do that right now."
	// learnedColour wraps each word of an upgrade's
	// name in the learned item box (LEARNED_COLOUR,
	// PrayerUnlocks.plugin.js:54).
	learnedColour = "<col=7f0000>"
	// ScrollLearnedSound is the upgrade Learn synth
	// (SCROLL_LEARNED_SOUND, PrayerUnlocks.plugin.js:50;
	// rsprox 235/03398.txt [479]/[736]).
	ScrollLearnedSound = 2655
)

// scrollItemNames is the Read registration order
// (SCROLL_ITEM_NAMES, PrayerUnlocks.plugin.js:279-282).
// The names are the cache display names; the noted
// forms share them but carry no Read action, and
// scrollFor's exact-id lookup refuses them a second
// time, so noted scrolls stay unreadable (parity).
var scrollItemNames = []string{
	"Dexterous prayer scroll",
	"Arcane prayer scroll",
	"Torn prayer scroll",
	"Deadeye prayer scroll",
	"Mystic vigour prayer scroll",
}

// prayerUnlocks is the plugin's per-registration state:
// the TS module-level state (api) as struct fields, per
// the Phase 21 race fix. One instance serves the
// registered Plugin value; tests build their own with
// newPrayerUnlocks.
type prayerUnlocks struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the cache-resolved rows. Nil until
	// the coordinator installs them (SetTables, before
	// hub Load); nil reads the no-cache default tables
	// (defaultTables), so the gate never degrades.
	tables *Tables
}

// newPrayerUnlocks builds a prayerUnlocks instance.
func newPrayerUnlocks() *prayerUnlocks { return &prayerUnlocks{} }

// shared is the instance behind Plugin; SetTables
// operates on it.
var shared = newPrayerUnlocks()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the
// registered Plugin value. cmd/server calls it before
// hub Load; it defaults to nil (the default tables).
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// Plugin is the registered PrayerUnlocks plugin value.
var Plugin = shared.plugin()

func (u *prayerUnlocks) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "PrayerUnlocks",
		Description: "Gates prayers that need more than a level: Chivalry and Piety via King's Ransom, and Rigour, Augury and Preserve via scrolls; Deadeye and Mystic Vigour scrolls upgrade Eagle Eye and Mystic Might.",
		Members:     true,
		Register: func(api *plugins.Api) {
			u.api = api
			u.emit = api.EmitCustomEvent
			u.register(api)
		},
	}
}

// register wires the hooks (PrayerUnlocks.plugin.js
// register, in its order: persisted attributes, the
// login sync, the lock gate, the custom events, then
// the scroll Read actions). Attach-only, per the TS
// register shape.
func (u *prayerUnlocks) register(api *plugins.Api) {
	api.PersistAttribute(PreserveUnlockedAttribute, false)
	api.PersistAttribute(RigourUnlockedAttribute, false)
	api.PersistAttribute(AuguryUnlockedAttribute, false)
	api.PersistAttribute(DeadeyeUnlockedAttribute, false)
	api.PersistAttribute(MysticVigourUnlockedAttribute, false)
	api.OnPlayerLogin(u.onLogin)
	api.OnPrayerDisabled(u.prayerRequirements)
	api.OnCustomEvent(UnlockEventName, u.unlockPrayer)
	api.OnCustomEvent(SyncUnlocksEventName, u.syncUnlocksEvent)
	api.OnCustomEvent(IronmanModeChangedEventName, u.syncUnlocksEvent)
	api.OnCustomEvent(QuestStageChangedEventName, u.kingsRansomStageChanged)
	for _, name := range scrollItemNames {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Read": u.readScroll,
		}, nil)
	}
	u.registerScoreboard243(api)
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured
// emit func; a nil emit (before Register) drops the
// emit, which is the no-answer default for every query
// (the prayer precedent).
func (u *prayerUnlocks) emitEvent(name string, payload any) {
	if u == nil || u.emit == nil {
		return
	}
	u.emit(name, payload)
}

// tablesOrDefault returns the installed tables, or the
// no-cache default tables when none are installed.
func (u *prayerUnlocks) tablesOrDefault() *Tables {
	if u != nil && u.tables != nil {
		return u.tables
	}
	return defaultTables()
}

// scrolls returns the scroll rows in TS order.
func (u *prayerUnlocks) scrolls() []ScrollRow { return u.tablesOrDefault().Scrolls }

// scrollFor returns the scroll row for an exact item
// id, or nil (TS scrollFor).
func (u *prayerUnlocks) scrollFor(itemID int) *ScrollRow {
	return u.tablesOrDefault().ScrollFor(itemID)
}

// lockingScroll returns the scroll that locks prayer
// until read, or nil (TS lockingScroll).
func (u *prayerUnlocks) lockingScroll(prayer int) *ScrollRow {
	return u.tablesOrDefault().LockingScroll(prayer)
}

// attrTrue reports whether the player's attribute is
// strictly true (TS getAttribute(...) === true).
func attrTrue(player *game.Player, attribute string) bool {
	return player != nil && player.GetAttribute(attribute) == true
}

// prayerLevel reads the player's max Prayer level (the
// read gate reads the max, PrayerUnlocks.plugin.js:210).
func prayerLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillPrayer)
}

// ---- the queries (TS kingsRansomComplete /
// unlocksBypassed / scrollUnlocked /
// knightWavesUnlocked) ----

// kingsRansomComplete asks quest:is-complete whether
// King's Ransom is done, FAILING OPEN: only an answered
// false refuses (TS request.complete !== false,
// PrayerUnlocks.plugin.js:105-110 — "Disabled or
// unavailable quests impose no requirement"). See
// QuestCompleteQuery.
func (u *prayerUnlocks) kingsRansomComplete(player *game.Player) bool {
	request := &QuestCompleteQuery{Player: player, Key: KingsRansomKey}
	u.emitEvent(QuestIsCompleteEventName, request)
	return !(request.Answered && !request.Complete)
}

// unlocksBypassed asks prayer:unlocks-bypass whether a
// mode or minigame hands this prayer out (TS
// unlocksBypassed, PrayerUnlocks.plugin.js:112-117).
// The bypass is never persisted.
func (u *prayerUnlocks) unlocksBypassed(player *game.Player, prayer int) bool {
	event := &UnlocksBypassRequest{Player: player, Prayer: prayer}
	u.emitEvent(UnlocksBypassEventName, event)
	return event.Bypass
}

// scrollUnlocked reports the effective unlock state the
// server honours: the earned attribute, or — for
// locking scrolls only — a live bypass (TS
// scrollUnlocked, PrayerUnlocks.plugin.js:119-125). An
// upgrade is only ever the scroll read: core reads the
// attribute alone, so the book never shows a Deadeye
// the server does not apply.
func (u *prayerUnlocks) scrollUnlocked(player *game.Player, scroll *ScrollRow) bool {
	if scroll == nil {
		return false
	}
	if attrTrue(player, scroll.Attribute) {
		return true
	}
	return !scroll.Upgrades && u.unlocksBypassed(player, scroll.Prayer)
}

// knightWavesUnlocked reports whether Chivalry and
// Piety show as unlocked: King's Ransom complete, or a
// bypass on either prayer (the varbit is shared, so a
// bypass on either reveals both — TS
// knightWavesUnlocked, PrayerUnlocks.plugin.js:128-132).
func (u *prayerUnlocks) knightWavesUnlocked(player *game.Player) bool {
	return u.kingsRansomComplete(player) ||
		u.unlocksBypassed(player, game.PrayerChivalry) ||
		u.unlocksBypassed(player, game.PrayerPiety)
}

// ---- sync (TS sendUnlock / sendKnightWaves /
// syncUnlocks / deactivateLocked) ----

// sendUnlock sends one scroll's client unlock varbit
// for its effective state (TS sendUnlock).
func (u *prayerUnlocks) sendUnlock(player *game.Player, scroll *ScrollRow) {
	if scroll == nil {
		return
	}
	value := 0
	if u.scrollUnlocked(player, scroll) {
		value = 1
	}
	game.SendVarbit(player, scroll.Varbit, value)
}

// sendKnightWaves sends the shared Knight Waves varbit:
// 8 (complete) or 0 (TS sendKnightWaves).
func (u *prayerUnlocks) sendKnightWaves(player *game.Player) {
	value := 0
	if u.knightWavesUnlocked(player) {
		value = KnightWavesComplete
	}
	game.SendVarbit(player, u.tablesOrDefault().KnightWavesVarbit, value)
}

// syncUnlocks re-sends every client unlock flag for the
// player's effective state and deactivates any prayer
// whose unlock went away (TS syncUnlocks,
// PrayerUnlocks.plugin.js:142-146).
func (u *prayerUnlocks) syncUnlocks(player *game.Player) {
	if player == nil {
		return
	}
	u.sendKnightWaves(player)
	for _, scroll := range u.scrolls() {
		row := scroll
		u.sendUnlock(player, &row)
	}
	u.deactivateLocked(player)
}

// deactivateLocked turns off any active gated prayer the
// gate now refuses — an unlock that just went away (a
// relic reset, becoming an Ironman) does not stay on
// (TS deactivateLocked, PrayerUnlocks.plugin.js:
// 149-158). The requirement logic runs directly, not
// the full CanUsePrayer level checks, exactly as TS
// re-runs prayerRequirements on a fresh event.
func (u *prayerUnlocks) deactivateLocked(player *game.Player) {
	if player == nil {
		return
	}
	for _, prayer := range []int{
		game.PrayerChivalry, game.PrayerPiety,
		game.PrayerRigour, game.PrayerAugury, game.PrayerPreserve,
	} {
		if !game.PrayerActive(&player.Mobile, prayer) {
			continue
		}
		event := &plugins.PrayerDisabledEvent{Player: player, Prayer: prayer}
		u.prayerRequirements(event)
		if event.Disabled != nil && *event.Disabled {
			game.DeactivatePrayer(player, prayer)
		}
	}
}

// onLogin syncs the unlock flags at login (TS
// onPlayerLogin(syncUnlocks)).
func (u *prayerUnlocks) onLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	u.syncUnlocks(event.Player)
}

// syncUnlocksEvent answers prayer:sync-unlocks and
// ironman:mode-changed with a full sync.
func (u *prayerUnlocks) syncUnlocksEvent(payload any) {
	event, ok := payload.(*SyncUnlocksEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	u.syncUnlocks(event.Player)
}

// kingsRansomStageChanged re-sends the Knight Waves
// varbit when King's Ransom moves (TS
// kingsRansomStageChanged, PrayerUnlocks.plugin.js:
// 161-164): the quest stands in for the Knight Waves,
// so its stage drives the varbit. Varbit only — TS
// does not deactivate here.
func (u *prayerUnlocks) kingsRansomStageChanged(payload any) {
	event, ok := payload.(*QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key != KingsRansomKey {
		return
	}
	u.sendKnightWaves(event.Player)
}

// ---- the lock gate (TS prayerRequirements) ----

// prayerRequirements is the onPrayerDisabled gate (TS
// prayerRequirements, PrayerUnlocks.plugin.js:166-188):
// Chivalry/Piety need King's Ransom, the scroll prayers
// need their scroll read. Everything else — including
// Zeal and the upgrade slots, which stay usable — gets
// no opinion (Disabled left nil), as do bots (their
// loadouts already assume the unlocks) and bypassed
// prayers (minigames that hand everyone the prayers).
func (u *prayerUnlocks) prayerRequirements(event *plugins.PrayerDisabledEvent) {
	if event == nil || event.Player == nil {
		return
	}
	knightPrayer := event.Prayer == game.PrayerChivalry || event.Prayer == game.PrayerPiety
	var scroll *ScrollRow
	if !knightPrayer {
		scroll = u.lockingScroll(event.Prayer)
	}
	if !knightPrayer && scroll == nil {
		return
	}
	if event.Player.IsPlayerBot() {
		return
	}
	if u.unlocksBypassed(event.Player, event.Prayer) {
		return
	}
	if knightPrayer {
		if u.kingsRansomComplete(event.Player) {
			return
		}
		event.Message = kingsRansomLockedPrefix + " " + game.PrayerName(event.Prayer) + "."
		event.Disabled = plugins.BoolPtr(true)
		return
	}
	if !attrTrue(event.Player, scroll.Attribute) {
		event.Message = PrayerLockedMessage
		event.Disabled = plugins.BoolPtr(true)
	}
}

// unlockPrayer answers prayer:unlock (TS unlockPrayer,
// PrayerUnlocks.plugin.js:191-196): grant a locking
// scroll prayer without the scroll — set the attribute
// and send its varbit, with no message. Upgrades and
// ungated prayers are ignored.
func (u *prayerUnlocks) unlockPrayer(payload any) {
	event, ok := payload.(*UnlockPrayerRequest)
	if !ok || event == nil || event.Player == nil {
		return
	}
	scroll := u.lockingScroll(event.Prayer)
	if scroll == nil {
		return
	}
	event.Player.SetAttribute(scroll.Attribute, true)
	u.sendUnlock(event.Player, scroll)
}

// ---- scroll reading (TS belowReadLevel / learnScroll /
// showLearned / readScroll) ----

// belowReadLevel reports whether the player lacks the
// Prayer level an upgrade scroll needs to be read (TS
// belowReadLevel, PrayerUnlocks.plugin.js:203-206:
// reading below it, the slot would ask for a level the
// player lacks and Eagle Eye would be lost). The max
// level counts.
func belowReadLevel(player *game.Player, scroll *ScrollRow) bool {
	return scroll != nil && scroll.ReadLevel > 0 && prayerLevel(player) < scroll.ReadLevel
}

// readLevelMessage is the below-read-level refusal (TS
// readLevelMessage, PrayerUnlocks.plugin.js:209-211;
// upstream's own wording — the Wiki gives the
// requirement, not the refusal).
func readLevelMessage(scroll *ScrollRow) string {
	return "You need a Prayer level of at least " + strconv.Itoa(scroll.ReadLevel) + " to learn " + scroll.Name + "."
}

// learnScroll consumes the scroll and teaches its
// prayer (TS learnScroll, PrayerUnlocks.plugin.js:
// 213-233): silent when already learnt, the read-level
// refusal when the level dropped since the prompt, a
// silent return when the scroll left the inventory.
// Upgrades also light their slot's upgrade varbit when
// the slot is already on (core SyncPrayerUpgrade).
func (u *prayerUnlocks) learnScroll(player *game.Player, scroll *ScrollRow) {
	if player == nil || scroll == nil {
		return
	}
	if attrTrue(player, scroll.Attribute) {
		return
	}
	if belowReadLevel(player, scroll) {
		player.SendMessage(readLevelMessage(scroll))
		return
	}
	if player.Inventory() == nil || !player.Inventory().Contains(scroll.ItemID) {
		return
	}
	player.Inventory().DeleteNumber(scroll.ItemID, 1)
	player.SetAttribute(scroll.Attribute, true)
	u.sendUnlock(player, scroll)
	if scroll.Upgrades {
		game.SyncPrayerUpgrade(player, scroll.Prayer)
	}
	if scroll.Upgrades {
		u.showLearned(player, scroll)
	} else {
		player.SendMessage("You study the scroll and learn a new prayer: " + scroll.Name)
	}
	u.emitEvent(ScrollReadEventName, &ScrollReadEvent{Player: player, ItemID: scroll.ItemID})
}

// showLearned plays an upgrade's learned feedback (TS
// showLearned, PrayerUnlocks.plugin.js:240-252; rsprox
// 235/03398.txt [479]/[736]): the read animation and
// graphic, synth 2655, then the learned line — each
// name word in dark red — in an item box of the scroll.
// TS also sends the prayer tab (sendTab(5)); Go has no
// tab-send seam, so that step is skipped (residual
// (a)).
func (u *prayerUnlocks) showLearned(player *game.Player, scroll *ScrollRow) {
	name := learnedColour + strings.ReplaceAll(scroll.Name, " ", " "+learnedColour)
	line := "You study the scroll and learn a new prayer: " + name + "</col>"
	player.PerformAnimation(scroll.Seq, 0)
	player.PerformGraphic(scroll.Spotanim, 0, 0)
	game.SendSoundEffect(player, ScrollLearnedSound, 1, 0, 1)
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewItemStatementDialogue(0, scroll.ItemID, line)))
	}
}

// readScroll is the scrolls' Read action (TS readScroll,
// PrayerUnlocks.plugin.js:254-277): an unknown item id
// (a noted scroll, whose id matches no row) falls
// through unclaimed; busy, already-learnt and
// below-read-level are claimed refusals; otherwise the
// Learn/Cancel confirm prompt shows. The click is
// claimed once a scroll row matches, whether or not
// the prompt could be shown, exactly as TS returns true
// after its sendMultiChatboxPrompt call.
func (u *prayerUnlocks) readScroll(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	scroll := u.scrollFor(event.ItemID)
	if scroll == nil {
		return false
	}
	player := event.Player
	if game.PlayerBusy(player) {
		player.SendMessage(busyMessage)
		return true
	}
	if attrTrue(player, scroll.Attribute) {
		player.SendMessage(AlreadyLearnedMessage)
		return true
	}
	if belowReadLevel(player, scroll) {
		player.SendMessage(readLevelMessage(scroll))
		return true
	}
	learned := *scroll
	if u.api != nil {
		u.api.SendMultiChatboxPrompt(player, ScrollIntro,
			"Learn "+scroll.PromptLabel, plugins.PromptCallback(func(*game.Player, int, string) {
				u.learnScroll(player, &learned)
			}),
			"Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}),
		)
	}
	return true
}
