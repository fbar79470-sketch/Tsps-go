// Potion mixing: using one ingredient on another
// (Mixing.Herblore.js).
package herblore

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// mixSound is the mixing sound with every step
	// (Common.Herblore.js: MIX_SOUND 2608; Sound.POTION_MIX's
	// 2611 is not it).
	mixSound = 2608
	// barbarianMakeXVarbit is settings_barbarian_potion_makex:
	// All Settings "Make-X barbarian potions" (off: one at a
	// time) (Mixing.Herblore.js: BARBARIAN_MAKEX_VARBIT, a
	// literal 5983 in TS).
	barbarianMakeXVarbit = 5983
	// makeMenuTitle / makeMenuMode are the skillmulti menu
	// for a plain mix (clientscript 2046's first argument 0).
	makeMenuTitle = "How many do you wish to make?"
	makeMenuMode  = 0
	// upgradeMenuTitle / upgradeMenuMode are the skillmulti
	// menu for a recipe with "menu": "upgrade" (amylase,
	// crushed crystal).
	upgradeMenuTitle = "How many would you like to upgrade?"
	upgradeMenuMode  = 15
	// superAntifireQuestMessage is the refusal for super
	// antifire before Dragon Slayer II.
	superAntifireQuestMessage = "You don't know how to make super antifire potions yet. Maybe someone can teach you."
)

// mixCandidate is a recipe the player may mix: the table
// row plus, for a Herblore-cape recipe, the grimy herb
// being cleaned on the way in and the ingredients with
// the clean herb id replaced by the grimy one
// (Mixing.Herblore.js capeRecipes, :122-134).
type mixCandidate struct {
	row         *RecipeRow
	cleaned     *HerbRow
	ingredients []Ingredient
}

// useItems handles item-on-item for mixing
// (Mixing.Herblore.js mix, :200): the repeat-message
// refusal, then the recipe lookup (cape recipes when no
// plain recipe matches). It claims the use when a recipe
// pair is found; other pairs fall through to the grinding
// and coconut handlers.
func (h *herblore) useItems(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if h.handlePair(event.Player, event.UsedItemID, event.UsedWithItemID) {
		event.Handled = true
	}
}

// handlePair is the pair handler for useItems
// (Mixing.Herblore.js mix, :200). It returns true when the
// pair was claimed.
func (h *herblore) handlePair(player *game.Player, firstID, secondID int) bool {
	if player == nil {
		return false
	}
	if msg := h.repeatMessage(firstID, secondID); msg != "" {
		h.message(player, msg)
		return true
	}
	found := h.recipesWith(firstID, secondID)
	var candidates []*mixCandidate
	if len(found) > 0 {
		for _, row := range found {
			candidates = append(candidates, &mixCandidate{row: row, ingredients: row.Ingredients})
		}
	} else {
		candidates = h.capeRecipes(player, firstID, secondID)
	}
	if len(candidates) == 0 {
		return false
	}
	if recipe := h.chooseRecipe(player, candidates); recipe != nil {
		h.offer(player, recipe)
	}
	return true
}

// chooseRecipe returns the recipe these two items make for
// this player, or nil after saying why not
// (Mixing.Herblore.js chooseRecipe, :105).
func (h *herblore) chooseRecipe(player *game.Player, candidates []*mixCandidate) *mixCandidate {
	if !h.canUseHerblore(player) {
		return nil
	}
	known := make([]*mixCandidate, 0, len(candidates))
	for _, c := range candidates {
		if h.canMix(player, c.row) {
			known = append(known, c)
		}
	}
	if len(known) == 0 {
		superAntifire := false
		for _, c := range candidates {
			if c.row.Quest == "dragon_slayer_ii" {
				superAntifire = true
				break
			}
		}
		if superAntifire {
			h.message(player, superAntifireQuestMessage)
		} else {
			h.message(player, "Nothing interesting happens.")
		}
		return nil
	}
	level := h.level(player)
	var able []*mixCandidate
	for _, c := range known {
		check := level
		if c.row.NonBoostable {
			check = h.baseLevel(player)
		}
		if check >= c.row.Level {
			able = append(able, c)
		}
	}
	if len(able) == 0 {
		lowest := known[0]
		if lowest.row.Upgrade {
			h.message(player, "You need level "+itoa(lowest.row.Level)+" Herblore to upgrade the potion.")
		} else {
			h.message(player, "You need a Herblore level of "+itoa(lowest.row.Level)+" to combine those.")
		}
		return nil
	}
	for _, c := range able {
		if h.hasIngredients(player, c) {
			return c
		}
	}
	// The right ingredients, but some only as preset copies:
	// refuse rather than turn them into plain ones. Go has
	// no restricted item meta, so onlyRestrictedShort is the
	// same as hasIngredients and this branch is dead — the
	// mesbox branch always runs.
	restrictedShort := false
	for _, c := range able {
		if h.onlyRestrictedShort(player, c) {
			restrictedShort = true
			break
		}
	}
	if restrictedShort {
		h.message(player, presetRefusal)
	} else {
		h.mesbox(player, h.missingIngredients(player, able[0]))
	}
	return nil
}

// hasIngredients reports whether the player holds every
// ingredient of the candidate (Mixing.Herblore.js
// hasIngredients, :15): each ingredient id present at
// least count times as unrestricted copies. Go has no
// restricted item meta, so plainAmount is GetAmount.
func (h *herblore) hasIngredients(player *game.Player, candidate *mixCandidate) bool {
	if player == nil || candidate == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	for _, ing := range candidate.ingredients {
		if ing.ID == 0 || ing.Count <= 0 {
			continue
		}
		if inv.GetAmount(ing.ID) < ing.Count {
			return false
		}
	}
	return true
}

// onlyRestrictedShort reports whether restricted copies
// are all that keeps the inventory from the recipe
// (Mixing.Herblore.js onlyRestrictedShort, :20): every
// ingredient id present at least count times, ignoring
// restrictions. Go has no restricted item meta, so this is
// the same as hasIngredients and never fires on its own.
func (h *herblore) onlyRestrictedShort(player *game.Player, candidate *mixCandidate) bool {
	return h.hasIngredients(player, candidate)
}

// missingIngredients renders what a recipe takes, when the
// player is short of something (Mixing.Herblore.js
// missingIngredients, :98): "You don't have the right
// ingredients: 1 x Guam leaf 1 x Vial of water".
func (h *herblore) missingIngredients(player *game.Player, candidate *mixCandidate) string {
	if candidate == nil {
		return "You don't have the right ingredients."
	}
	parts := make([]string, 0, len(candidate.ingredients))
	for _, ing := range candidate.ingredients {
		parts = append(parts, itoa(ing.Count)+" x "+player.ItemName(ing.ID))
	}
	return "You don't have the right ingredients: " + strings.Join(parts, " ")
}

// makeable returns how many of the recipe the inventory
// holds the ingredients for (Mixing.Herblore.js makeable,
// :176-178).
func (h *herblore) makeable(player *game.Player, candidate *mixCandidate) int {
	if player == nil || candidate == nil || player.Inventory() == nil {
		return 0
	}
	inv := player.Inventory()
	most := 0
	first := true
	for _, ing := range candidate.ingredients {
		if ing.ID == 0 || ing.Count <= 0 {
			continue
		}
		n := inv.GetAmount(ing.ID) / ing.Count
		if first || n < most {
			most = n
			first = false
		}
	}
	return most
}

// isBarbarianMix reports whether the recipe is a barbarian
// mix (Mixing.Herblore.js isBarbarianMix, :177): its
// unlock starts with "barbarian_herblore".
func (h *herblore) isBarbarianMix(row *RecipeRow) bool {
	return row != nil && strings.HasPrefix(row.Unlock, "barbarian_herblore")
}

// offer offers the recipe: at once when only one can be
// made (or a manual recipe, unless the barbarian Make-X
// setting is on), else through the skillmulti menu
// (Mixing.Herblore.js offer, :181).
func (h *herblore) offer(player *game.Player, candidate *mixCandidate) {
	most := h.makeable(player, candidate)
	barbarianMakeX := h.isBarbarianMix(candidate.row) && getVarbit(player, barbarianMakeXVarbit) == 1
	if (candidate.row.Manual && !barbarianMakeX) || most <= 1 {
		h.makeOne(player, candidate)
		return
	}
	upgrade := candidate.row.Menu == "upgrade"
	title, mode := makeMenuTitle, makeMenuMode
	shownID := candidate.row.ProductID
	if upgrade {
		title, mode = upgradeMenuTitle, upgradeMenuMode
		if len(candidate.ingredients) > 0 {
			shownID = candidate.ingredients[0].ID
		}
	}
	menu := game.NewCreationMenu(
		title,
		[]int{shownID},
		func(outputID, amount int) {
			h.start(player, candidate, minInt(amount, h.makeable(player, candidate)))
		},
		game.CreationMenuOptions{MaxAmount: &most, LastAmount: &most, Mode: mode},
	)
	if player.Session == nil {
		return
	}
	sender, ok := player.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := player.CreationMenuLastItem()
	sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
}

// start makes amount of the recipe (Mixing.Herblore.js
// start, :180-201): the animation and sound as the menu
// closes, the first potion a tick later and the next every
// ticks (1 for unfinished potions, 2 for most, 3 for
// forgotten brew and extended anti-venom+). A grimy herb
// the cape cleans starts at once and goes every tick (its
// recipes are unfinished potions, 1 tick), without the
// animation. Common.run's first step is the tick after the
// confirm, so a wait of 1 makes the first potion there.
func (h *herblore) start(player *game.Player, candidate *mixCandidate, amount int) {
	h.cancelTasks(player)
	remaining := amount
	if candidate.cleaned != nil {
		made := h.makeOne(player, candidate)
		remaining--
		if !made || remaining <= 0 {
			return
		}
	} else {
		t := h.tablesOrNil()
		if t != nil {
			animate(player, t.MixSeqID)
		}
		sound(player, mixSound)
	}
	wait := 1
	h.run(player, func(tick int64) bool {
		wait--
		if wait > 0 {
			return true
		}
		// Content may make several potions in the one cycle
		// ("skills:actions-per-cycle").
		actions := h.actionsPerCycle(player, "mix", candidate.row)
		for done := 0; done < actions; done++ {
			if !h.makeOne(player, candidate) {
				return false
			}
			remaining--
			if remaining <= 0 {
				return false
			}
		}
		wait = candidate.row.Ticks
		return remaining > 0
	})
}

// makeOne makes one potion: the ingredients go, the product
// (and any emptied vials) come, with XP
// (Mixing.Herblore.js makeOne, :41). A grimy herb the
// Herblore cape cleans on the way in says so and gives its
// cleaning XP, without the mixing animation or sound. It
// returns false when the batch must stop (no ingredients,
// or a herblore:made listener set stop).
func (h *herblore) makeOne(player *game.Player, candidate *mixCandidate) bool {
	if player == nil || candidate == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	if !h.hasIngredients(player, candidate) {
		return false
	}
	// Content may keep an ingredient or change the product
	// ("herblore:mix", a league relic's saved secondaries
	// and 4-dose potions, the amulet of chemistry's extra
	// dose); `stop`, set by a "herblore:made" listener, ends
	// the batch after this potion.
	mix := h.emitMix(player, candidate)
	// A listener may have changed what is taken: it still
	// has to be there as unrestricted copies.
	for _, ing := range mix.Consume {
		if ing.Count > 0 && inv.GetAmount(ing.ID) < ing.Count {
			return false
		}
	}
	for _, ing := range mix.Consume {
		if ing.Count > 0 {
			inv.Delete(ing.ID, ing.Count)
		}
	}
	inv.Adds(mix.ProductID, 1)
	for _, ret := range mix.Returns {
		if ret.Count > 0 {
			inv.Adds(ret.ID, ret.Count)
		}
	}
	if candidate.cleaned != nil {
		h.spam(player, "You clean the "+player.ItemName(candidate.cleaned.GrimyID)+".")
		h.grantXp(player, candidate.cleaned.XPTenths)
	} else {
		t := h.tablesOrNil()
		if t != nil {
			animate(player, t.MixSeqID)
		}
		sound(player, mixSound)
	}
	lastCount := 0
	if len(candidate.ingredients) > 0 {
		lastCount = candidate.ingredients[len(candidate.ingredients)-1].Count
	}
	h.spam(player, formatMessage(candidate.row.Message, lastCount, doses(player, candidate.row.ProductID)))
	h.grantXp(player, candidate.row.XPTenths)
	h.emitMade(player, mix)
	h.emitProduced(player, mix.ProductID, 1, candidate.row.XPTenths, "mix")
	// A "herblore:made" listener may end the batch after
	// this potion (an amulet of chemistry that crumbled, set
	// to stop).
	return !mix.Stop
}

// capeRecipes returns the unfinished-potion recipes a grimy
// herb makes while the Herblore cape is worn
// (Mixing.Herblore.js capeRecipes, :80): while the
// cape is equipped, grimy herbs can be used to create
// unfinished potions, if the player could clean them;
// these are the clean herb's unfinished-potion recipes
// taking the grimy herb instead. A grimy herb never
// finishes a potion. It returns the first qualifying
// ordering's recipes (possibly empty), as TS does.
func (h *herblore) capeRecipes(player *game.Player, firstID, secondID int) []*mixCandidate {
	t := h.tablesOrNil()
	if t == nil || player == nil {
		return nil
	}
	for _, pair := range [][2]int{{firstID, secondID}, {secondID, firstID}} {
		grimyID, otherID := pair[0], pair[1]
		herb := h.herbFor(grimyID)
		if herb == nil || h.level(player) < herb.Level || !h.hasSkillcapePerk(player) {
			continue
		}
		if otherID != t.VialWaterID && otherID != t.VialBloodID && otherID != t.VialCoconutMilkID {
			continue
		}
		var out []*mixCandidate
		for _, row := range h.recipesWith(herb.CleanID, otherID) {
			ings := append([]Ingredient(nil), row.Ingredients...)
			for i := range ings {
				if ings[i].ID == herb.CleanID {
					ings[i].ID = grimyID
				}
			}
			out = append(out, &mixCandidate{row: row, cleaned: herb, ingredients: ings})
		}
		return out
	}
	return nil
}
