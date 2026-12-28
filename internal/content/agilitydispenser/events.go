package agilitydispenser

import (
	"osrs-go-server/internal/game"
)

// events.go — the custom-event payloads the dispenser
// emits (AgilityDispenser.plugin.js rollClue and tag).
// Neither the treasure-trails nor the looting-bag system
// exists in Go yet, so every emit lands unanswered and
// the dispenser takes TS's no-answer fallbacks: a clue is
// refused only when the player already carries the
// medium scroll, and a paid Tag answers the "no-bag"
// message box (the Phase 66 scope boundary).

const (
	// TreasureTrailsCanReceiveEventName is
	// "treasure-trails:can-receive"
	// (AgilityDispenser.plugin.js:139): content answers
	// whether the player may hold another clue of the
	// tier (one per tier, banked ones count).
	TreasureTrailsCanReceiveEventName = "treasure-trails:can-receive"
	// TreasureTrailsMissedClueEventName is
	// "treasure-trails:missed-clue"
	// (AgilityDispenser.plugin.js:141): a rolled clue
	// the player could not hold.
	TreasureTrailsMissedClueEventName = "treasure-trails:missed-clue"
	// TreasureTrailsClueItemEventName is
	// "treasure-trails:clue-item"
	// (AgilityDispenser.plugin.js:146): content resolves
	// what the clue award hands over (a scroll box after
	// X Marks the Spot).
	TreasureTrailsClueItemEventName = "treasure-trails:clue-item"
	// LootingBagStoreEventName is "looting-bag:store"
	// (AgilityDispenser.plugin.js:161, 174): the bag
	// checks (Check) and then stores the Tag loot.
	LootingBagStoreEventName = "looting-bag:store"
)

// TreasureTrailsCanReceiveRequest is the
// "treasure-trails:can-receive" query
// (AgilityDispenser.plugin.js:138): Allowed starts nil
// (TS's allowed: null); a handler sets it true or false.
// Only an explicit false refuses the clue outright (with
// a missed-clue emit); nil takes the dispenser's own
// fallback — a carried medium scroll blocks the award.
type TreasureTrailsCanReceiveRequest struct {
	Player  *game.Player
	Tier    string
	Allowed *bool
}

// TreasureTrailsMissedClueEvent is the
// "treasure-trails:missed-clue" emit
// (AgilityDispenser.plugin.js:141).
type TreasureTrailsMissedClueEvent struct {
	Player *game.Player
	Tier   string
}

// TreasureTrailsClueItemRequest is the
// "treasure-trails:clue-item" award
// (AgilityDispenser.plugin.js:145): ItemID starts as the
// medium scroll and Box false; a handler may resolve
// either to the scroll box.
type TreasureTrailsClueItemRequest struct {
	Player *game.Player
	ItemID int
	Box    bool
}

// LootItem is one {id, amount} pair of a looting-bag
// store (AgilityDispenser.plugin.js:66 rollReward's loot
// entries).
type LootItem struct {
	ID     int
	Amount int
}

// LootingBagStoreRequest is the "looting-bag:store"
// payload (AgilityDispenser.plugin.js:160, 174). With
// Check set, the bag only answers Result ("stored" when
// the loot would fit, "no-bag" with no open bag, "full"
// without room) and stores nothing; without it, the bag
// stores Items. Result starts "no-bag", TS's default, so
// an unanswered store refuses the claim exactly as TS
// does without the LootingBag plugin.
type LootingBagStoreRequest struct {
	Player *game.Player
	Items  []LootItem
	Check  bool
	Result string
}
