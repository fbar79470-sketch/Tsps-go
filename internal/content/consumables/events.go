package consumables

// The custom-event payloads the consumables emit and
// answer. Names are verbatim from the TS plugins; payloads
// are pointers so handlers mutate the answer fields in
// place, as TS plugins mutate the event object (the
// game payload precedent).

import (
	"encoding/json"

	"osrs-go-server/internal/game"
)

// FoodEatenEvent is the "food:eaten" payload
// (Food.plugin.js:401-417): the player, the item eaten,
// the Hitpoints before, the item's meta, Heal (what it
// healed — nothing at full health) and Restores (what the
// food restores).
type FoodEatenEvent struct {
	Player          *game.Player
	ItemID          int
	HitpointsBefore int
	Meta            map[string]json.RawMessage
	Heal            int
	Restores        int
}

// FoodDelayedHealEvent is the "food:delayed-heal" payload
// (Food.plugin.js:241): a hunter meat's completed second
// heal. It is not another bite (diaries/counters count
// food:eaten).
type FoodDelayedHealEvent struct {
	Player          *game.Player
	ItemID          int
	HitpointsBefore int
	Heal            int
	Restores        int
}

// FoodAreaRequest is the "food:area" payload
// (Food.plugin.js:281-286): the area's owner may give its
// own refusal by setting Inside and Message. Unanswered,
// the food refuses with the default message (fail-closed,
// as TS without the area plugin).
type FoodAreaRequest struct {
	Player  *game.Player
	Area    string
	Inside  bool
	Message string
}

// PotionsAreaRequest is the "potions:area" payload
// (Potions.plugin.js inArea): the area's plugin answers by
// setting Inside. Unanswered, the potion refuses
// (fail-closed).
type PotionsAreaRequest struct {
	Player *game.Player
	Area   string
	Inside bool
}

// PotionsValidateDrinkRequest is the
// "potions:validate-drink" payload
// (Potions.plugin.js drinkPermissionRefusal): content
// unlocks answer by clearing Allowed (Message overrides
// the refusal line).
type PotionsValidateDrinkRequest struct {
	Player  *game.Player
	ItemID  int
	Allowed bool
	Message string
}

// PotionsStaminaEffectRequest is the
// "potions:stamina-effect" payload
// (Potions.plugin.js applyStaminaRequest): a ring of
// endurance doubles DurationMs by mutating the payload
// and spends Charges, unless RingDoubles is false.
type PotionsStaminaEffectRequest struct {
	Player      *game.Player
	Energy      float64
	DurationMs  int64
	Charges     int
	RingDoubles bool
}

// ApplyStaminaRequest is the "potions:apply-stamina"
// payload (Food.plugin.js applyStats /
// Potions.plugin.js applyStaminaRequest): a stamina
// effect from something other than a stamina potion. The
// fields mirror applyStaminaRequest's defaults; a zero
// DurationMs/Charges takes the defaults (2 minutes, 1
// charge) and RingDoubles defaults true unless
// NoRingDouble is set — Go bools cannot carry TS's
// undefined, so the food emit (energy 20 only) sets just
// Player and Energy.
type ApplyStaminaRequest struct {
	Player       *game.Player
	Energy       float64
	DurationMs   int64
	Charges      int
	NoRingDouble bool
}

// PotionsDrunkEvent is the "potions:drunk" payload
// (Potions.plugin.js handlePotionDrink): the player, the
// item drunk, the potion's name, and the item's meta.
type PotionsDrunkEvent struct {
	Player *game.Player
	ItemID int
	Name   string
	Meta   map[string]json.RawMessage
}

// SkillcapePerkRequest is the "skillcape:has-perk" payload
// (Potions.plugin.js hasPrayerRestoreBonus): the player,
// the skill ("PRAYER"), whether inventory capes count,
// and the answer. It aliases the shared game payload
// (Phase 206): SkillCapes answers that type (and the map
// shape), so a local struct read false forever.
type SkillcapePerkRequest = game.SkillcapePerkRequest

// BoostDecayRequest is the "stats:boost-decay" payload
// (Potions.plugin.js processBoostDecay /
// sendBoostDrainTimer): an area (Rogues' Den) holds
// temporary boosts by clearing Allowed; the cycle resumes
// on leaving.
type BoostDecayRequest struct {
	Player  *game.Player
	Allowed bool
}

// BoostHeldRequest is the "stats:boost-held" payload
// (Potions.plugin.js timedEffectSkillIndexes): other
// items can hold a boost (the saturated heart's Magic) by
// adding their skill index to Held.
type BoostHeldRequest struct {
	Player *game.Player
	Held   map[int]bool
}

// DoseFamilyRequest is the "potions:dose-family" payload
// (Potions.plugin.js answerDoseFamily): an unnoted
// potion's family for decanting. Family stays nil for
// anything else.
type DoseFamilyRequest struct {
	ItemID int
	Family *DoseFamilyInfo
}

// DoseFamilyInfo is a dose family as the answer carries
// it: ByDose[0] is the empty vessel.
type DoseFamilyInfo struct {
	ByDose []int
	Doses  int
	Max    int
}

// RegisterCopyRequest is the "potions:register-copy"
// payload (Potions.plugin.js registerCopy): a minigame's
// own copies of a potion's doses, drunk as the potion
// called Name, each dose leading to the copy's next and
// the last to EmptyItemID (the potion's own vessel when
// EmptyItemID is 0). Registered reports whether the copy
// was taken.
type RegisterCopyRequest struct {
	Name        string
	Chain       []int
	EmptyItemID int
	Registered  bool
}

// RegisterRequest is the "potions:register" payload
// (Potions.plugin.js registerContentPotion): content
// plugins register their drinks here to share dose
// handling, cooldowns and permissions. Effect is the
// drink's effect. Registered reports whether the drink
// was taken.
type RegisterRequest struct {
	Name          string
	Chains        [][]int
	Effect        func(player *game.Player)
	CanUse        func(player *game.Player) bool
	CanUseMessage string
	// CanUseMessageFunc is the dynamic refusal line
	// (Phase 189: SurgePotion's remaining wait); it wins
	// over CanUseMessage when set.
	CanUseMessageFunc      func(player *game.Player) string
	Area                   string
	RequiresFoodPermission bool
	Shareable              *bool // nil = shareable (TS shareable !== false)
	EmptyItemID            *int  // nil = vial; -1 = nothing left
	DrinkAnimation         int   // 0 = the potion swig
	DrinkMessages          func(itemID int) []DrinkLine
	Registered             bool
}

// DrinkLine is one custom drink line: a spam line, or a
// game message when Game is true (the house cup of tea's
// first line).
type DrinkLine struct {
	Text string
	Game bool
}

// ParasiteOrbRequest is the
// "nightmare:parasite-orb-eligible" payload
// (Potions.plugin.js cureFromHealthOrb): the Nightmare
// parasite answers Active. Unanswered, the orb cures
// poison only.
type ParasiteOrbRequest struct {
	Player *game.Player
	Active bool
}

// CureFromOrbRequest is the "poison:cure-from-orb"
// payload (Potions.plugin.js cureFromHealthOrb): the
// fallback when no cure potion is carried; a handler
// sets Handled to claim the cure.
type CureFromOrbRequest struct {
	Player  *game.Player
	Handled bool
}
