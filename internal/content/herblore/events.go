// Custom-event payloads and answerers: the Events.js
// answerers (herblore:clean, herblore:unfinished,
// herblore:herbs) plus the query payloads Herblore asks
// through the hub (quest:is-complete / quest:is-started /
// quest:get-stage, diary:is-complete, skillcape:has-perk,
// skills:level-boost, skills:actions-per-cycle,
// herblore:unlocked, herblore:mix / herblore:made /
// skills:produced).
//
// Payload shapes follow Common.Herblore.js exactly (the
// field names are TS's, so a future quest/diary/skillcape
// producer answers the same shape). Tri-state queries
// carry an Answered flag (the slayer questStateQuery
// precedent): a plain bool cannot tell "answered no" from
// "unanswered", and Herblore must treat the two
// differently (an unanswered quest does not block; an
// unanswered diary does not boost). Requests with a
// defaulted value (skills:level-boost's boost 0,
// skills:actions-per-cycle's actions 1,
// skillcape:has-perk's result false) need no Answered
// flag: the default IS the unanswered answer.
package herblore

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- answerers (Events.Herblore.js) ----

// HerbloreCleanEvent is the payload for herblore:clean
// (Common.Herblore.js answerClean, :102): the grimy
// herb id, and the answer fields — the clean herb id, its
// required Herblore level and its cleaning XP in tenths.
// Clean is 0 when the id is not a grimy herb. This is a
// lookup (Zahur); it does not clean anything.
type HerbloreCleanEvent struct {
	Player   *game.Player
	GrimyID  int
	Clean    int
	Level    int
	XPTenths int
}

// HerbloreUnfinishedEvent is the payload for
// herblore:unfinished (Common.Herblore.js
// answerUnfinished, :111): the clean herb id, the base
// id (0 for the default vial of water), and the answer
// field — the unfinished potion id, or 0 when the herb
// makes none with this base.
type HerbloreUnfinishedEvent struct {
	Player *game.Player
	HerbID int
	BaseID int
	Potion int
}

// HerbInfo is one entry of the herblore:herbs answer: a
// herb row (grimy id, clean id, level, XP in tenths).
type HerbInfo struct {
	GrimyID  int
	CleanID  int
	Level    int
	XPTenths int
}

// HerbloreHerbsEvent is the payload for herblore:herbs
// (Common.Herblore.js answerHerbs, :213): every herb
// Herblore knows, for content that finds herbs (a league
// relic). It is the whole table, not the player's held
// herbs.
type HerbloreHerbsEvent struct {
	Player *game.Player
	Herbs  []HerbInfo
}

// ---- queries Herblore asks ----

// questStateRequest is the "quest:is-complete" /
// "quest:is-started" query (Common.Herblore.js questDone,
// :136: { player, key, complete: null, started: null },
// answered with the matching one). An unanswered quest
// does not block.
type questStateRequest = game.QuestStateRequest

// questStageRequest is the "quest:get-stage" query
// (Common.Herblore.js questStage, :156: { player, key,
// stage: null }): an unanswered query reads stage 0.
type questStageRequest = game.QuestStageRequest

// diaryCompleteRequest is the "diary:is-complete" query
// (Grinding.Herblore.js amount, :16: { player, diary,
// tier, complete: false }): an unanswered query does not
// boost.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
	Answered bool
}

// skillcapePerkRequest is the "skillcape:has-perk" query
// (Common.Herblore.js wearsHerbloreCape, :169:
// { player, skill: "HERBLORE", result: false }): an
// unanswered query means no perk. It aliases the shared
// game payload (Phase 206): SkillCapes answers that type
// (and the map shape), so a local struct read false
// forever.
type skillcapePerkRequest = game.SkillcapePerkRequest

// levelBoostRequest is the "skills:level-boost" query
// (Common.Herblore.js level, :119: { player, skill,
// boost: 0 }): an unanswered query means no boost.
type levelBoostRequest struct {
	Player *game.Player
	Skill  int
	Boost  int
}

// actionsPerCycleRequest is the "skills:actions-per-cycle"
// query (Common.Herblore.js actionsPerCycle, :126:
// { player, skill, kind, recipe, actions: 1 }): an
// unanswered query means one action per cycle.
type actionsPerCycleRequest struct {
	Player  *game.Player
	Skill   int
	Kind    string
	Recipe  *RecipeRow
	Actions int
}

// herbloreUnlockRequest is the "herblore:unlocked" query
// (Common.Herblore.js unlocked, :149: { player, unlock,
// allowed: null }): an unanswered query allows the mix.
// The full unlock string is asked (":started" included).
type herbloreUnlockRequest struct {
	Player   *game.Player
	Unlock   string
	Allowed  bool
	Answered bool
}

// HerbloreMixEvent is the "herblore:mix" emit
// (Mixing.Herblore.js makeOne, :41): the player, the
// recipe, the product id, the mutable consume/returns
// copies, and the Stop flag a consumer sets to stop the
// batch after this potion.
type HerbloreMixEvent struct {
	Player    *game.Player
	Recipe    *RecipeRow
	ProductID int
	Consume   []Ingredient
	Returns   []Ingredient
	Stop      bool
	// ExtraDose marks an amulet-of-chemistry extra dose
	// (Phase 191 supporting seam); AlchemistExtraDose is
	// the alchemist's amulet's pending charge token.
	ExtraDose          bool
	AlchemistExtraDose any
}

// HerbloreMadeEvent is the "herblore:made" emit
// (Mixing.Herblore.js makeOne, :41): the player, the
// product item id, and the mix event it came from (whose
// Stop flag ends the batch after this potion).
type HerbloreMadeEvent struct {
	Player *game.Player
	ItemID int
	Mix    *HerbloreMixEvent
}

// SkillsProducedEvent is the "skills:produced" emit
// (Mixing.Herblore.js makeOne, :41; Cleaning.Herblore.js clean, :11): the
// player, the skill, the product item id, the amount, the
// XP in tenths, and the kind ("mix" or "clean").
type SkillsProducedEvent struct {
	Player   *game.Player
	Skill    int
	ItemID   int
	Amount   int
	XPTenths int
	Kind     string
}

// registerAnswerers wires the three Events.Herblore.js
// answerers (herblore:clean, herblore:unfinished,
// herblore:herbs) to their named methods (the cooking
// answerRawXP precedent: the methods are unit-testable
// directly).
func (h *herblore) registerAnswerers(api *plugins.Api) {
	api.OnCustomEvent("herblore:clean", h.answerClean)
	api.OnCustomEvent("herblore:unfinished", h.answerUnfinished)
	api.OnCustomEvent("herblore:herbs", h.answerHerbs)
}

// answerClean answers herblore:clean (Common.Herblore.js
// answerClean, :102): the clean herb id, its required
// Herblore level and its cleaning XP in tenths. A wrong
// payload type, a nil payload or a nil player is ignored.
func (h *herblore) answerClean(payload any) {
	ev, ok := payload.(*HerbloreCleanEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	if row := h.herbFor(ev.GrimyID); row != nil {
		ev.Clean = row.CleanID
		ev.Level = row.Level
		ev.XPTenths = row.XPTenths
	}
}

// answerUnfinished answers herblore:unfinished
// (Common.Herblore.js answerUnfinished, :111): the
// unfinished potion id, or 0 when the herb makes none with
// this base.
func (h *herblore) answerUnfinished(payload any) {
	ev, ok := payload.(*HerbloreUnfinishedEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	ev.Potion = h.unfinishedFor(ev.HerbID, ev.BaseID)
}

// answerHerbs answers herblore:herbs (Common.Herblore.js
// answerHerbs, :213): every herb Herblore knows.
func (h *herblore) answerHerbs(payload any) {
	ev, ok := payload.(*HerbloreHerbsEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	ev.Herbs = h.allHerbs()
}

// unfinishedFor returns the unfinished potion id for a clean
// herb and a base id (Common.Herblore.js answerUnfinished,
// :122-129): the base defaults to a vial of water when the
// caller passes 0; 0 when the herb makes none with this
// base (the coconut-milk unfinished potions are not
// indexed, see tables.go).
func (h *herblore) unfinishedFor(herbID, baseID int) int {
	t := h.tablesOrNil()
	if t == nil {
		return 0
	}
	if baseID == 0 {
		baseID = t.VialWaterID
	}
	byBase, ok := t.UnfinishedByHerb[herbID]
	if !ok {
		return 0
	}
	row, ok := byBase[baseID]
	if !ok || row == nil {
		return 0
	}
	return row.ProductID
}

// allHerbs returns every herb Herblore knows
// (Common.Herblore.js answerHerbs, :213), in table
// order.
func (h *herblore) allHerbs() []HerbInfo {
	t := h.tablesOrNil()
	if t == nil {
		return nil
	}
	out := make([]HerbInfo, 0, len(t.Herbs))
	for _, row := range t.Herbs {
		out = append(out, HerbInfo{GrimyID: row.GrimyID, CleanID: row.CleanID, Level: row.Level, XPTenths: row.XPTenths})
	}
	return out
}
