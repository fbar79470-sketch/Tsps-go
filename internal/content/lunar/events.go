// Lunar custom-event payloads (LunarSpells.ts emits).
// Names are verbatim; payloads are pointers so hooks mutate
// the answer fields in place, as TS plugins mutate the event
// object (the game.MagicSpellCostPayload precedent).
package lunar

import (
	"tsps-go/internal/game"
)

// QuestStateRequest is the "quest:is-complete" query
// (LunarSpells.ts refuseBeforeDreamMentor / SpellbookLocks
// lockingQuest): content answers Complete; it defaults false,
// so an unanswered query FAILS CLOSED (no quest:is-complete
// answers exist in Go). The fletching/cooking QuestStateRequest
// shape, restated here so this package does not import them.
type QuestStateRequest struct {
	Player   *game.Player
	Key      string
	Started  bool
	Complete bool
}

// WaterContainersRequest is the "magic:water-containers"
// payload (LunarSpells.ts castHumidify): the player and the
// empty->filled vessel map. Farming adds seedlings and
// part-filled watering cans by mutating Containers.
type WaterContainersRequest struct {
	Player     *game.Player
	Containers map[int]int
}

// HumidifiedEvent is the "magic:humidified" payload
// (LunarSpells.ts castHumidify): the player whose vessels
// were filled.
type HumidifiedEvent struct {
	Player *game.Player
}

// CookingSuccessEvent is the "cooking:success" payload
// (LunarSpells.ts castBakePie): the player, the skill, the raw
// and baked item ids, the amount, and the location.
type CookingSuccessEvent struct {
	Player   *game.Player
	Skill    int
	RawID    int
	ItemID   int
	Amount   int
	Location game.Location
}

// NPCContactRequest is the "magic:npc-contact" payload
// (LunarSpells.ts openNpcContact): the player and the slayer
// masters on offer. Content may extend Contacts.
type NPCContactRequest struct {
	Player   *game.Player
	Contacts []string
}

// NPCContactSelectedEvent is the "magic:npc-contact-selected"
// payload (LunarSpells.ts openNpcContact): the player and the
// contact picked. A handler sets Handled to claim the contact;
// unhandled, the player is told they contact the master.
type NPCContactSelectedEvent struct {
	Player  *game.Player
	Name    string
	Handled bool
}

// PotionShareRequest is the "potions:share" payload
// (LunarSpells.ts castPotionShare): the player, the inventory
// slot, the kind ("restore" or "boost"), and the players within
// 2 tiles who accept aid. The potions owner answers by setting
// Valid and Apply; unanswered, the cast refuses with Message
// (default "You can't share that potion.").
type PotionShareRequest struct {
	Player  *game.Player
	Slot    int
	Kind    string
	Targets []*game.Player
	Valid   bool
	Message string
	Apply   func()
}

// PlankMakeEvent is the "magic:plank-make" payload
// (LunarSpells.ts castPlankMake): the player, the log turned
// into a plank, and the plank made.
type PlankMakeEvent struct {
	Player  *game.Player
	LogID   int
	PlankID int
}

// PlankMakeEndEvent is the "magic:plank-make-end" payload
// (LunarSpells.ts castPlankMake): the player's Plank Make
// repeat ended (out of logs, out of coins, or stopped).
type PlankMakeEndEvent struct {
	Player *game.Player
}

// MonsterExamineEvent is the "magic:monster-examine" payload
// (LunarSpells.ts handleNpcTarget): the player and the NPC
// examined.
type MonsterExamineEvent struct {
	Player *game.Player
	NPC    *game.NPC
}
