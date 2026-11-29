package thieving

import (
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Event payload types for the thieving custom events
// (Pickpocket.Thieving.js emits, Blackjacking.Thieving.js
// consumes, and the equipment / quest / diary queries other
// content answers — or, in Go, does not yet answer).

// PickpocketTargetRequest is the "thieving:pickpocket-target"
// emit (Pickpocket.Thieving.js:500-504): the click event plus
// the resolved target and the mutables content may set —
// unconscious (Blackjacking makes an unconscious target
// pickpocketable), alwaysSucceeds (a league fragment),
// pouchLimit, chanceBonus and painless. Handlers receive a
// pointer so their writes are visible to the emitter.
type PickpocketTargetRequest struct {
	Player         *game.Player
	NPC            *game.NPC
	NpcID          int
	ClickType      int
	Location       game.Location
	DefinitionName string
	Action         string
	Target         *targetRow
	Unconscious    bool
	AlwaysSucceeds bool
	PouchLimit     int
	ChanceBonus    int
	Painless       bool
	// OnAttempt runs when the attempt is admitted (Blackjacking
	// decrements the unconscious target's remaining count).
	OnAttempt func()
}

// ThievingDoneEvent is the "thieving:done" emit
// (Pickpocket.Thieving.js:463-464): the player, the kind
// ("pickpocket"), the NPC, whether the attempt succeeded, and
// Again — set only by a consumer (a league relic that keeps
// pickpocketing). With no consumers Again stays false and
// there is no auto-repeat in vanilla.
type ThievingDoneEvent struct {
	Player    *game.Player
	Kind      string
	NPC       *game.NPC
	Succeeded bool
	Again     bool
}

// ThievingLootRequest is the "thieving:loot" emit (succeed,
// Pickpocket.Thieving.js:366-367): content may change the
// loot before it is handed over, or multiply it. Handlers
// receive a pointer so their writes are visible to the
// emitter.
type ThievingLootRequest struct {
	Player     *game.Player
	NPC        *game.NPC
	Target     string
	Loot       []rolledLoot
	Multiplier int
}

// LootTrackerAddRequest is the "loot-tracker:add-npc" emit
// (succeed, Pickpocket.Thieving.js:376): the loot as it
// landed, one entry per success. No Go consumers exist yet.
type LootTrackerAddRequest struct {
	Player *game.Player
	NpcID  int
	Items  [][2]int
}

// ThievingSuccessEvent is the "thieving:success" emit
// (succeed, Pickpocket.Thieving.js:380, and
// Stalls.Thieving.js finishTheft): the player, the skill,
// the pet roll base, the method, and the target. A stall
// success also carries the stall, the item id, and the tile.
// No Go consumers exist yet.
type ThievingSuccessEvent struct {
	Player   *game.Player
	Skill    int
	PetBase  int
	Method   string
	Target   string
	Stall    string
	ItemID   int
	Location game.Location
}

// DepleteStallRequest is the "thieving:deplete-stall" emit
// (finishTheft, Stalls.Thieving.js:446-450): content may keep
// the stall stocked by setting Handled (TS: handled: true
// skips depletion).
type DepleteStallRequest struct {
	Player  *game.Player
	Object  plugins.GameObject
	Handled bool
}

// TreasureTrailsCanReceiveRequest is the
// "treasure-trails:can-receive" query (the SoulChest clue,
// SoulChest.Thieving.js:96-100): whether the player may
// hold another clue of the tier. Refused defaults false —
// no Go answerer exists, so a clue is always receivable.
type TreasureTrailsCanReceiveRequest struct {
	Player  *game.Player
	Tier    string
	Refused bool
}

// TreasureTrailsMissedClueRequest is the
// "treasure-trails:missed-clue" emit (the SoulChest clue,
// SoulChest.Thieving.js:101-103): a clue the player could
// not hold. No Go consumers exist yet.
type TreasureTrailsMissedClueRequest struct {
	Player *game.Player
	Tier   string
}

// TreasureTrailsClueItemRequest is the
// "treasure-trails:clue-item" award (the SoulChest clue,
// SoulChest.Thieving.js:104-106): the item id and whether
// it is a scroll box. The caller sets the scroll id and
// Box false; a consumer may change either (a box after
// X Marks the Spot). No Go answerers exist yet.
type TreasureTrailsClueItemRequest struct {
	Player *game.Player
	ItemID int
	Box    bool
}

// ChestOpenedEvent is the "chest:opened" emit (the SoulChest
// loot, SoulChest.Thieving.js:121): the player and the
// closed chest's object id. No Go consumers exist yet.
type ChestOpenedEvent struct {
	Player   *game.Player
	ObjectID int
}

// DiaryTaskRequest is the "diary:task" emit (the Dorgesh
// loot tick, DorgeshKaanRichChest.Thieving.js:135): the
// player, the diary, and the task. No Go consumers exist yet.
type DiaryTaskRequest struct {
	Player *game.Player
	Diary  string
	Task   string
}

// GreegreeFormRequest is the "greegree:form" query (Ape Atoll
// monkey-form check, Stalls.Thieving.js:410-414): the player's
// current greegree form, "" when none. No Go answerer exists,
// so it reads false (fail-open).
type GreegreeFormRequest struct {
	Player *game.Player
	Form   string
}

// ThievingLootEvent is the "thieving:loot" shape the loot
// roll emits for observers (Pickpocket.Thieving.js giveLoot /
// Stalls.Thieving.js finishTheft): the player and the items
// granted. No Go consumers exist yet.
type ThievingLootEvent struct {
	Player *game.Player
	Items  []game.Item
}

// QuestStateRequest is the "quest:is-complete" /
// "quest:is-started" query (the cooking QuestStateRequest
// shape, internal/content/cooking/types.go:110-121): content
// answers Started / Complete; both default false, so an
// unanswered query FAILS CLOSED. Answered records whether any
// handler claimed the query, so the caller can tell an
// explicit "not complete" from "no quest system" — the
// pickpocket fallback needs the distinction (questComplete,
// Pickpocket.Thieving.js:103-107: an unanswered query falls
// back to the quest.<key>.stage attribute).
type QuestStateRequest struct {
	Player   *game.Player
	Key      string
	Started  bool
	Complete bool
	Answered bool
}

// QuestStageRequest is the "quest:get-stage" query
// (Blackjacking.Thieving.js ready): the quest's stage, 0 when
// unanswered — The Feud is never far enough along.
type QuestStageRequest struct {
	Player *game.Player
	Key    string
	Stage  int
}

// DiaryCompleteRequest is the "diary:is-complete" query (the
// cooking DiaryCompleteRequest shape,
// internal/content/cooking/types.go:98-108): Complete defaults
// false, so an unanswered query reads the diary as incomplete.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// The doors package owns the "door:open" payload shape (its
// consumer type-asserts doors.DoorOpenEvent); thieving emits
// that type directly — see openThroughDoors in ardougne.go.

// CoinPouchOpenedEvent is the "coin-pouch:opened" emit (open,
// CoinPouch.Thieving.js:46-48): the coins the pouch(es)
// actually paid and how many opened. No Go consumers exist
// yet.
type CoinPouchOpenedEvent struct {
	Player  *game.Player
	Coins   int
	All     bool
	Pouches int
}

// BlackjackKnockoutEvent is the "thieving:blackjack-knockout"
// emit (knockOut, Blackjacking.Thieving.js:157): the player
// and the NPC id. No Go consumers exist yet.
type BlackjackKnockoutEvent struct {
	Player *game.Player
	NpcID  int
}

// RetributionTriggerRequest is the "retribution:trigger" query
// (Pickpocket.Thieving.js stunDeathSkipsRetribution): the hit
// about to trigger retribution and whether it is allowed. A
// hit the pickpocket stun created must not trigger it. No Go
// emitter exists, so the handler only ever runs if a future
// retribution system emits it.
type RetributionTriggerRequest struct {
	Hit   *game.HitDamage
	Allow bool
}

// addRogueSetText answers "equipment:effects"
// (addRogueSetText, Pickpocket.Thieving.js:566-571): the full
// rogue set appends set-text enum 22. There is NO producer in
// Go (game.EquipmentEffectsEventName), so the handler never
// runs until EquipmentStats lands — but the answer is firable
// as written.
func (s *shared) addRogueSetText(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	for i, slot := range rogueSlots {
		if wornName(req.Player, slot) != roguePieces[i] {
			return
		}
	}
	req.SetTexts = append(req.SetTexts, rogueSetText)
}

// stunDeathSkipsRetribution answers "retribution:trigger"
// (stunDeathSkipsRetribution, Pickpocket.Thieving.js:560-562):
// a hit the pickpocket stun created does not trigger
// retribution.
func (s *shared) stunDeathSkipsRetribution(payload any) {
	req, ok := payload.(*RetributionTriggerRequest)
	if !ok || req == nil || req.Hit == nil {
		return
	}
	if _, isStunHit := s.stunHits[req.Hit]; isStunHit {
		req.Allow = false
	}
}
