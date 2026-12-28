// Common query helpers: the Common.Herblore.js lookups
// (herbFor, recipesWith, repeatMessage, hasItemIngredients,
// meetsQuest, meetsUnlock, canMix) in Go form.
package herblore

import (
	"osrs-go-server/internal/game"
)

// presetRefusal is the refusal when only preset
// (restricted) copies keep the inventory from a recipe
// (Common.Herblore.js PRESET_REFUSAL): "Preset items
// cannot be used for this."
const presetRefusal = "Preset items cannot be used for this."

// herbFor returns the herb row for a grimy item id, or nil
// (Common.Herblore.js herbFor, :70-73).
func (h *herblore) herbFor(grimyID int) *HerbRow {
	if t := h.tablesOrNil(); t != nil {
		return t.HerbFor(grimyID)
	}
	return nil
}

// grindFor returns the grind row for an item id, or nil
// (Common.Herblore.js grindFor, :76-79).
func (h *herblore) grindFor(itemID int) *GrindRow {
	if t := h.tablesOrNil(); t != nil {
		return t.GrindFor(itemID)
	}
	return nil
}

// recipesWith returns every recipe taking both items, in
// data order (Common.Herblore.js recipesWith, :82-88).
func (h *herblore) recipesWith(firstID, secondID int) []*RecipeRow {
	if t := h.tablesOrNil(); t != nil {
		return t.RecipesWith(firstID, secondID)
	}
	return nil
}

// repeatMessage returns the refusal when a recipe's last
// ingredient is used again on its product, or ""
// (Common.Herblore.js repeatMessage, :90-100).
func (h *herblore) repeatMessage(firstID, secondID int) string {
	if t := h.tablesOrNil(); t != nil {
		return t.RepeatMessage(firstID, secondID)
	}
	return ""
}

// hasItemIngredients reports whether the player holds every
// ingredient of the recipe (Common.Herblore.js
// hasItemIngredients, :102-106): each ingredient id present
// at least count times.
func (h *herblore) hasItemIngredients(player *game.Player, row *RecipeRow) bool {
	if player == nil || row == nil {
		return false
	}
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	for _, ing := range row.Ingredients {
		if ing.ID == 0 {
			return false
		}
		if inv.GetAmount(ing.ID) < ing.Count {
			return false
		}
	}
	return true
}

// meetsQuest reports whether the recipe's quest requirement
// is met (Common.Herblore.js questDone, :136): a plain
// key needs the quest complete, a "key:started" key needs it
// started; an unanswered query does not block (the "world
// without the quest system" behaviour).
func (h *herblore) meetsQuest(player *game.Player, row *RecipeRow) bool {
	if row == nil || row.Quest == "" {
		return true
	}
	key, startedOnly := splitSuffix(row.Quest)
	if startedOnly {
		return h.questStarted(player, key)
	}
	return h.questCompleted(player, key)
}

// splitSuffix splits a "name:started" requirement into its
// name and whether the suffix is "started".
func splitSuffix(value string) (string, bool) {
	for i := 0; i < len(value); i++ {
		if value[i] == ':' {
			return value[:i], value[i+1:] == "started"
		}
	}
	return value, false
}

// meetsQuestStage reports whether the recipe's quest-stage
// requirement is met (Common.Herblore.js meetsQuestStage,
// :120-131): the quest stage must be at least the row's.
// An unanswered quest:get-stage reads 0, so a stage-gated
// recipe (Guthix balance, 280) can never be chosen until a
// quest system exists.
func (h *herblore) meetsQuestStage(player *game.Player, row *RecipeRow) bool {
	if row == nil || !row.HasQuestStage {
		return true
	}
	stage, _ := h.questStage(player, row.QuestKey)
	return stage >= row.QuestStage
}

// meetsUnlock reports whether the recipe's
// herblore:unlocked requirement is met
// (Common.Herblore.js meetsUnlock, :133-141 — which calls
// Common.unlocked with the full unlock string, ":started"
// included): an unanswered herblore:unlocked allows the
// mix (Barbarian Training is unported).
func (h *herblore) meetsUnlock(player *game.Player, row *RecipeRow) bool {
	if row == nil || row.Unlock == "" {
		return true
	}
	return h.hasUnlock(player, row.Unlock)
}

// canMix reports whether the player may mix the recipe
// (Mixing.Herblore.js chooseRecipe, :105): the quest gate, the
// stage gate and the unlock gate, all met.
func (h *herblore) canMix(player *game.Player, row *RecipeRow) bool {
	return h.meetsQuest(player, row) && h.meetsQuestStage(player, row) && h.meetsUnlock(player, row)
}

// emitMix emits herblore:mix (Mixing.Herblore.js makeOne,
// :74-79) so other plugins can watch a mix start and change
// what is taken or produced; the payload's Stop flag lets a
// consumer stop the batch.
func (h *herblore) emitMix(player *game.Player, candidate *mixCandidate) *HerbloreMixEvent {
	ev := &HerbloreMixEvent{
		Player:    player,
		Recipe:    candidate.row,
		ProductID: candidate.row.ProductID,
		Consume:   append([]Ingredient(nil), candidate.ingredients...),
		Returns:   append([]Ingredient(nil), candidate.row.Returns...),
	}
	h.ask("herblore:mix", ev)
	return ev
}

// emitMade emits herblore:made after a mix step
// (Mixing.Herblore.js makeOne, :41).
func (h *herblore) emitMade(player *game.Player, mix *HerbloreMixEvent) {
	h.ask("herblore:made", &HerbloreMadeEvent{Player: player, ItemID: mix.ProductID, Mix: mix})
}

// emitProduced emits skills:produced after a mix step
// (Mixing.Herblore.js makeOne, :41; Cleaning.Herblore.js clean, :11).
func (h *herblore) emitProduced(player *game.Player, productID, amount, xpTenths int, kind string) {
	h.ask("skills:produced", &SkillsProducedEvent{Player: player, Skill: herbloreSkill, ItemID: productID, Amount: amount, XPTenths: xpTenths, Kind: kind})
}
