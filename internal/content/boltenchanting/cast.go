// BoltEnchanting casting: the onSpellCast handler, the
// menu, one cast, and the set loop's start
// (Cast.BoltEnchanting.js castBoltEnchantments / choicesFor
// / openMenu / startEnchanting / castOnce / hasRoom), plus
// the local Spell.canCast restatement the gem spells pay
// through (Spell.ts:195-289; the lunar/arceuus precedent —
// Go registers no utility spell for these rows).
package boltenchanting

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- the handler ----

// castBoltEnchantments is the onSpellCast handler
// (Cast.BoltEnchanting.js:146-164): only the Crossbow Bolt
// Enchantments entry claims the cast, and only on the
// standard book does it proceed (the claim stands either
// way, as TS sets handled before the book check). It stops
// any running set loop, refuses with no bolts carried or
// with every carried bolt above the player's Magic level,
// and otherwise opens the menu.
func (b *bolter) castBoltEnchantments(event *plugins.SpellCastEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if strings.ToLower(strings.TrimSpace(event.SpellName)) != strings.ToLower(spellName) {
		return
	}
	event.Handled = true
	player := event.Player
	if player.Spellbook() != game.SpellbookNormal {
		return
	}
	b.stopEnchanting(player)
	if !b.anyBoltsCarried(player) {
		player.SendMessage(noBoltsMessage)
		return
	}
	choices := b.choicesFor(player)
	if len(choices) == 0 {
		// Bolts carried, but the Magic level is short of
		// every one of them: name the lowest.
		lowest := b.lowestCarriedLevel(player)
		player.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", lowest))
		return
	}
	b.openMenu(player, choices)
}

// carried is the bolts of this recipe the player holds
// (Cast.BoltEnchanting.js:78-80).
func carried(player *game.Player, recipe *boltRecipe) int {
	if player == nil || recipe == nil || player.Inventory() == nil {
		return 0
	}
	return player.Inventory().GetAmount(recipe.inputID)
}

// anyBoltsCarried reports whether any recipe's bolts are
// carried (Cast.BoltEnchanting.js:153).
func (b *bolter) anyBoltsCarried(player *game.Player) bool {
	for _, recipe := range boltRecipes {
		if carried(player, recipe) > 0 {
			return true
		}
	}
	return false
}

// choicesFor is the recipes whose bolts are carried and
// whose level the player has (Cast.BoltEnchanting.js:
// 131-135), in recipe order.
func (b *bolter) choicesFor(player *game.Player) []*boltRecipe {
	if player == nil || player.Skills() == nil {
		return nil
	}
	magic := player.Skills().CurrentLevel(game.SkillMagic)
	var choices []*boltRecipe
	for _, recipe := range boltRecipes {
		if carried(player, recipe) > 0 && recipe.level <= magic {
			choices = append(choices, recipe)
		}
	}
	return choices
}

// lowestCarriedLevel is the lowest level among the
// recipes whose bolts are carried (the empty-choices
// refusal's level, Cast.BoltEnchanting.js:159-161). The
// caller has established at least one is carried.
func (b *bolter) lowestCarriedLevel(player *game.Player) int {
	lowest := 0
	for _, recipe := range boltRecipes {
		if carried(player, recipe) > 0 && (lowest == 0 || recipe.level < lowest) {
			lowest = recipe.level
		}
	}
	return lowest
}

// openMenu opens the skillmulti menu of enchantable bolts
// (Cast.BoltEnchanting.js:137-144): the output ids in
// choice order, mode 3, at most 10 sets; choosing one
// starts its set loop. A session without the
// CreationMenuSender opens nothing (the fletching
// openMenu shape).
func (b *bolter) openMenu(player *game.Player, choices []*boltRecipe) {
	if player == nil || len(choices) == 0 {
		return
	}
	outputIDs := make([]int, 0, len(choices))
	for _, recipe := range choices {
		outputIDs = append(outputIDs, recipe.outputID)
	}
	maxAmount := maxSets
	menu := game.NewCreationMenu(menuTitle, outputIDs, func(outputID, amount int) {
		if recipe := recipeForOutput(outputID); recipe != nil {
			b.startEnchanting(player, recipe, amount)
		}
	}, game.CreationMenuOptions{MaxAmount: &maxAmount, Mode: menuMode})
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

// ---- the set loop ----

// startEnchanting casts sets sets of one recipe: the first
// now, the second after 2 ticks, then every 3
// (Cast.BoltEnchanting.js:111-130). It stops any running
// loop first; a failed first cast starts nothing.
func (b *bolter) startEnchanting(player *game.Player, recipe *boltRecipe, sets int) {
	if player == nil || recipe == nil {
		return
	}
	b.stopEnchanting(player)
	remaining := sets
	if remaining < 0 {
		remaining = 0
	}
	if remaining > maxSets {
		remaining = maxSets
	}
	if remaining <= 0 || !b.castOnce(player, recipe) {
		return
	}
	remaining--
	if remaining <= 0 {
		return
	}
	b.sessions[player] = &boltSession{
		recipe:     recipe,
		remaining:  remaining,
		nextCastAt: b.now() + secondCastTicks,
	}
	b.ensureTask()
}

// hasRoom reports whether the enchanted bolts of this cast
// have somewhere to go once the plain ones are taken
// (Cast.BoltEnchanting.js:82-85): an existing enchanted
// stack, every carried bolt taken (freeing its slot), or
// a free slot.
func hasRoom(player *game.Player, recipe *boltRecipe, count int) bool {
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	return inv.Contains(recipe.outputID) || carried(player, recipe) <= count || inv.GetFreeSlots() > 0
}

// castOnce enchants up to ten bolts: its runes and XP.
// False when it could not be cast (Cast.BoltEnchanting.js:
// 88-109): no bolts, the members refusal, the free
// canCast probe (level/runes, messages sent), the room
// refusal, then the consuming cast.
func (b *bolter) castOnce(player *game.Player, recipe *boltRecipe) bool {
	if player == nil || recipe == nil {
		return false
	}
	held := carried(player, recipe)
	if held <= 0 {
		return false
	}
	if !b.membersAllowed(player) {
		return false
	}
	if !b.checkOnly(player, recipe.gem) {
		return false
	}
	count := held
	if count > boltsPerCast {
		count = boltsPerCast
	}
	if !hasRoom(player, recipe, count) {
		player.SendMessage(inventorySpaceMessage)
		return false
	}
	if !b.pay(player, recipe.gem) {
		return false
	}
	inv := player.Inventory()
	inv.DeleteNumber(recipe.inputID, count)
	inv.Adds(recipe.outputID, count)
	inv.RefreshItems()
	player.PerformAnimation(castAnimation, 0)
	player.PerformGraphic(castGraphic, 0, 0)
	game.SendSound(player, game.NewSound(castSound, 1, 0, 0))
	// A spam (filterable) line, as live sends it.
	player.SendTypedMessage(spamChatType, successMessage, "")
	addMagicXP(player, recipe.gem.xp)
	// Phase 248: a successful cast counts lifetime
	// (XP as granted, truncated per cast).
	player.SetAttribute(boltsAttr248,
		attr248(player, boltsAttr248)+count)
	player.SetAttribute(castsAttr248,
		attr248(player, castsAttr248)+1)
	player.SetAttribute(xpEarnedAttr248,
		attr248(player, xpEarnedAttr248)+int(recipe.gem.xp))
	player.SetAttribute(lastGemAttr248, recipe.gem.gem)
	player.SetAttribute(lastInputAttr248, recipe.inputID)
	player.SetAttribute(lastOutputAttr248, recipe.outputID)
	return true
}

// membersAllowed is the members-spell gate (TS: BoltSpell.
// members is true, enforced on free worlds by
// FreeToPlay's disableMembersSpell through the
// onSpellDisabled hook inside canCast — no such hook
// exists in Go yet, so the package gates it directly, the
// enchantjewellery precedent). A members spell on a free
// world refuses with FreeToPlay's line.
func (b *bolter) membersAllowed(player *game.Player) bool {
	if b.isMembersWorld() {
		return true
	}
	player.SendMessage("You need to be on a members' world to cast this spell.")
	return false
}

// isMembersWorld reports whether this world is a members
// world.
func (b *bolter) isMembersWorld() bool {
	if b == nil {
		return true
	}
	return b.membersWorld
}

// addMagicXP grants Magic XP, truncating floats at the
// call site (the enchantjewellery precedent; residual
// (a): 17.5 -> 17).
func addMagicXP(player *game.Player, xp float64) {
	if player == nil || xp <= 0 {
		return
	}
	if skills := player.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMagic, int(xp))
	}
}

// ---- the pay path (Spell.canCast, Spell.ts:195-289) ----

// checkOnly is Spell.canCast with consume=false: the
// Magic level, the onSpellDisabled gate, the spellbook,
// and the rune availability (inventory or rune source).
// Refusals send their reason, except the disabled and
// wrong-book refusals, which are silent (TS order); each
// refusal resets the cast state as TS does.
func (b *bolter) checkOnly(player *game.Player, gem *gemRow) bool {
	if player == nil || gem == nil || player.Skills() == nil {
		return false
	}
	combat := player.GetCombat()
	if player.Skills().CurrentLevel(game.SkillMagic) < gem.level {
		player.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", gem.level))
		if combat != nil {
			combat.Reset()
		}
		return false
	}
	if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(player, game.SpellbookNormal, spellWidgetID, nil) {
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	if player.Spellbook() != game.SpellbookNormal {
		game.SetAutocast(player, nil)
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	items := b.itemsToConsume(player, gem)
	if shortfall := runeShortfall(player, items); len(shortfall) > 0 && !checkSpellRuneSource(player, shortfall) {
		player.SendMessage(b.missingItemsMessage(player, shortfall))
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	return true
}

// pay is Spell.canCast with consume=true: the checks
// re-run, the rune-saving event, the rune spend
// (inventory, then the rune source for the shortfall),
// endSpellbookSwap, and the cast-committed event. Bolt
// spells stamp no shared delay and no cooldown. False
// when the cast cannot be paid.
func (b *bolter) pay(player *game.Player, gem *gemRow) bool {
	if player == nil || gem == nil {
		return false
	}
	if !b.checkOnly(player, gem) {
		return false
	}
	items := b.itemsToConsume(player, gem)
	shortfall := runeShortfall(player, items)
	// Plugins (staff of the dead, Kodai wand) may negate
	// the rune cost (Spell.ts:258-260, the
	// "magic:rune-saving" event; offensive is false — a
	// bolt enchant has no maximumHit).
	saving := &game.MagicRuneSavingPayload{Player: player, Offensive: false}
	b.emitEvent("magic:rune-saving", saving)
	if saving.Saved {
		if saving.Message != "" {
			player.SendMessage(saving.Message)
		}
	} else {
		if inv := player.Inventory(); inv != nil {
			for _, item := range items {
				inv.Deletes(item)
			}
		}
		if len(shortfall) > 0 {
			consumeSpellRuneSource(player, shortfall)
		}
	}
	// A cast whose runes a weapon saved is still the
	// swap's one spell (Spell.ts:270, endSpellbookSwap).
	endSpellbookSwap(player)
	b.emitCastCommitted(player, gem, saving.Saved)
	return true
}

// emitCastCommitted emits "magic:cast-committed" for a
// paid cast (Spell.ts:283-286): the player, the spell
// (the gem row), the cast context, and whether the runes
// were saved.
func (b *bolter) emitCastCommitted(player *game.Player, gem *gemRow, runesSaved bool) {
	b.emitEvent("magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: player,
		Spell:  gem,
		Context: &game.SpellCastContext{
			Spell: gem,
			Tick:  b.now(),
			Data:  map[string]any{},
		},
		RunesSaved: runesSaved,
	})
}

// spellbookSwapAttribute is the lunar:spellbook-swap flag
// (Spell.ts:17-24): the cycle the swap expires at. The
// Lunar package and the game package read the same key,
// so the value must be cleared here too.
const spellbookSwapAttribute = "lunar:spellbook-swap"

// endSpellbookSwap is Spell.endSpellbookSwap (Spell.ts:
// 17-24): every cast that pays (or is spared) its runes
// ends the Spellbook Swap — clear the flag and restore
// the Lunar book (ChangeSpellbook with bypass).
func endSpellbookSwap(player *game.Player) {
	if player == nil || player.GetAttribute(spellbookSwapAttribute) == nil {
		return
	}
	player.SetAttribute(spellbookSwapAttribute, nil)
	game.ChangeSpellbook(player, game.SpellbookLunar, true, nil)
}

// itemsToConsume is Spell.itemsToConsume (Spell.ts:
// 118-137): the whole-cost bypass first (RuneID 0, the
// hub's whole-cost sentinel), then the per-rune bypass,
// then the magic:spell-cost event with the paid/covered
// split. It returns the event's Items: hooks may replace
// the list.
func (b *bolter) itemsToConsume(player *game.Player, gem *gemRow) []game.Item {
	if player == nil || gem == nil || len(gem.runes) == 0 {
		return nil
	}
	if game.Hooks.SpellRuneBypass != nil &&
		game.Hooks.SpellRuneBypass(player, game.SpellbookNormal, spellWidgetID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, rune := range gem.runes {
		item := game.NewItem(rune[0], rune[1])
		bypassed := game.Hooks.SpellRuneBypass != nil &&
			game.Hooks.SpellRuneBypass(player, game.SpellbookNormal, spellWidgetID, rune[0])
		if bypassed {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: player, Spell: gem, Items: paid, Covered: covered}
	b.emitEvent("magic:spell-cost", cost)
	return cost.Items
}

// runeShortfall is Spell.inventoryShortfall (Spell.ts:
// 168-184): the part of items the inventory cannot fully
// supply, aggregated per item, in items order.
func runeShortfall(player *game.Player, items []game.Item) []game.Item {
	required := make(map[int]int)
	var order []int
	for _, item := range items {
		if !item.IsValid() {
			continue
		}
		if _, ok := required[item.ID()]; !ok {
			order = append(order, item.ID())
		}
		required[item.ID()] += item.Amount()
	}
	var missing []game.Item
	var inv *game.Inventory
	if player != nil {
		inv = player.Inventory()
	}
	for _, id := range order {
		have := 0
		if inv != nil {
			have = inv.GetAmount(id)
		}
		if short := required[id] - have; short > 0 {
			missing = append(missing, game.NewItem(id, short))
		}
	}
	return missing
}

// checkSpellRuneSource is PluginManager.checkSpellRuneSource
// through the CombatHooks seam: the first source that can
// supply every missing item answers true. Nil (no source
// wired) is false.
func checkSpellRuneSource(player *game.Player, items []game.Item) bool {
	if len(items) == 0 || game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(player, items)
}

// consumeSpellRuneSource is PluginManager.
// consumeSpellRuneSource through the CombatHooks seam.
// Nil is a no-op.
func consumeSpellRuneSource(player *game.Player, items []game.Item) {
	if len(items) == 0 || game.Hooks.ConsumeSpellRuneSource == nil {
		return
	}
	game.Hooks.ConsumeSpellRuneSource(player, items)
}

// missingItemsMessage is Spell.missingItemsMessage
// (Spell.ts:139-156): the first shortfall item no rune
// source covers (else the first shortfall item), a rune
// by its name in title case and plural, anything else in
// lower case and plural. An unnamed shortfall reads the
// generic line.
func (b *bolter) missingItemsMessage(player *game.Player, shortfall []game.Item) string {
	if len(shortfall) == 0 {
		return "You do not have the required items to cast this spell."
	}
	first := shortfall[0]
	for _, item := range shortfall {
		if !checkSpellRuneSource(player, []game.Item{item}) {
			first = item
			break
		}
	}
	name := ""
	if player != nil {
		name = player.ItemName(first.ID())
	}
	if name == "" {
		return "You do not have the required items to cast this spell."
	}
	var plural string
	if strings.HasSuffix(strings.ToLower(name), "rune") {
		plural = titleCaseWords(name) + "s"
	} else {
		plural = strings.ToLower(name) + "s"
	}
	return fmt.Sprintf("You do not have enough %s to cast this spell.", plural)
}

// titleCaseWords uppercases the first letter of each word
// (TS: name.replace(/\b\w/g, ...), Spell.ts:153; the
// Lunar restatement).
func titleCaseWords(s string) string {
	var out []rune
	boundary := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if boundary {
				if r >= 'a' && r <= 'z' {
					r -= 'a' - 'A'
				}
				out = append(out, r)
			} else {
				out = append(out, r)
			}
			boundary = false
		} else {
			out = append(out, r)
			boundary = true
		}
	}
	return string(out)
}
