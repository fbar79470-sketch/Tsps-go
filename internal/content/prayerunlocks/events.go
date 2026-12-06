// Custom events: the prayer:* unlock family from
// PrayerUnlocks.plugin.js, plus the quest queries it
// asks. Payload types are exported so the producers and
// consumers that land later (a quest system, PvP-mode /
// Last Man Standing bypasses, the ironman mode switch)
// can construct and answer them.
package prayerunlocks

import (
	"tsps-go/internal/game"
)

// Event names (PrayerUnlocks.plugin.js register + emit
// sites).
const (
	// QuestIsCompleteEventName is "quest:is-complete"
	// (PrayerUnlocks.plugin.js:107): the King's Ransom
	// completion query. See QuestCompleteQuery for the
	// fail-open reading.
	QuestIsCompleteEventName = "quest:is-complete"
	// QuestStageChangedEventName is
	// "quest:stage-changed" (PrayerUnlocks.plugin.js
	// register): a quest stage moved; a kings_ransom
	// stage re-sends the Knight Waves varbit.
	QuestStageChangedEventName = "quest:stage-changed"
	// UnlocksBypassEventName is "prayer:unlocks-bypass"
	// (PrayerUnlocks.plugin.js:114): a mode or minigame
	// that hands the prayers out answers Bypass true.
	// No Go answerer exists yet (PvP mode, Last Man
	// Standing, Duel Arena and the Grimoire are
	// unported); the query is emitted anyway, as TS
	// emits it.
	UnlocksBypassEventName = "prayer:unlocks-bypass"
	// UnlockEventName is "prayer:unlock"
	// (PrayerUnlocks.plugin.js register): the admin
	// command grants a scroll prayer.
	UnlockEventName = "prayer:unlock"
	// SyncUnlocksEventName is "prayer:sync-unlocks"
	// (PrayerUnlocks.plugin.js register): a bypass just
	// started or ended, so re-send the client flags.
	SyncUnlocksEventName = "prayer:sync-unlocks"
	// IronmanModeChangedEventName is
	// "ironman:mode-changed" (PrayerUnlocks.plugin.js
	// register): the account type decides PvP mode's
	// bypass, so re-send the flags too.
	IronmanModeChangedEventName = "ironman:mode-changed"
	// ScrollReadEventName is "prayer:scroll-read"
	// (PrayerUnlocks.plugin.js:232): a prayer scroll
	// read, its prayer learnt. No Go consumer yet;
	// emitted anyway, as TS emits it.
	ScrollReadEventName = "prayer:scroll-read"
)

// QuestCompleteQuery is the "quest:is-complete" payload
// PrayerUnlocks asks with (PrayerUnlocks.plugin.js:
// 105-110: { player, key, complete: null }). It is
// TRI-STATE: a quest producer answers by setting
// Answered (and Complete); an unanswered query reads as
// complete — "Disabled or unavailable quests impose no
// requirement, as with quest equipment" (TS :104) — so
// the King's Ransom gate FAILS OPEN until a quest system
// answers kings_ransom false. That is a deliberate
// TS-faithful choice (contrast the fail-closed
// game.QuestCompleteRequest / fletching QuestStateRequest
// shapes, whose plain Complete bool cannot tell
// "answered no" from "unanswered").
//
// When a quest system is ported, its producer must
// answer THIS query type too (or the shapes should be
// merged into one shared tri-state type) — answering
// only the fail-closed shapes would leave Chivalry and
// Piety fail-open forever. The slayer questStateQuery
// precedent records the same obligation.
type QuestCompleteQuery struct {
	Player *game.Player
	// Key is the quest key ("kings_ransom").
	Key string
	// Answered reports whether a producer answered.
	Answered bool
	// Complete is the producer's answer; meaningful
	// only when Answered is true.
	Complete bool
}

// QuestStageChangedEvent is the "quest:stage-changed"
// payload (PrayerUnlocks.plugin.js kingsRansomStageChanged:
// { player, key }).
type QuestStageChangedEvent struct {
	Player *game.Player
	// Key is the quest whose stage changed.
	Key string
}

// UnlocksBypassRequest is the "prayer:unlocks-bypass"
// payload (PrayerUnlocks.plugin.js:113-117: { player,
// prayer, bypass: false }): a mode or minigame that
// hands the prayers out answers by setting Bypass true.
// The bypass is never persisted: it only changes the
// effective state while it applies, and it never counts
// for the Deadeye / Mystic Vigour upgrades (the book
// never shows an upgrade the server does not apply).
type UnlocksBypassRequest struct {
	Player *game.Player
	// Prayer is the prayer id being asked about.
	Prayer int
	// Bypass is the answer: true hands the prayer out.
	Bypass bool
}

// UnlockPrayerRequest is the "prayer:unlock" payload
// (PrayerUnlocks.plugin.js unlockPrayer: { player,
// prayer }): grant a scroll prayer without the scroll.
// Only locking scrolls answer (Preserve / Rigour /
// Augury); any other prayer id — including the upgrade
// slots and the admin command's invalid-argument -1 —
// is ignored.
type UnlockPrayerRequest struct {
	Player *game.Player
	// Prayer is the prayer id to unlock.
	Prayer int
}

// SyncUnlocksEvent is the "prayer:sync-unlocks" and
// "ironman:mode-changed" payload (PrayerUnlocks.plugin.js
// syncUnlocks: { player }): re-send the client unlock
// flags for the player's new effective state, and
// deactivate any prayer whose unlock went away.
type SyncUnlocksEvent struct {
	Player *game.Player
}

// ScrollReadEvent is the "prayer:scroll-read" payload
// (PrayerUnlocks.plugin.js:232: { player, itemId }): a
// prayer scroll read, its prayer learnt.
type ScrollReadEvent struct {
	Player *game.Player
	// ItemID is the scroll item id read.
	ItemID int
}
