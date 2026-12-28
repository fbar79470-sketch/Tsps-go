// Arceuus casting: the handleSpell route and the pay path
// (ArceuusSpells.handleSpell :277-312, ArceuusSelfSpell.cast
// :75-104, and Spell.canCast, Spell.ts:195-289).
package arceuus

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// handleSpellCast is the onSpellCast hook for Arceuus
// self-casts (the Lunar handleSpellCast shape): a claimed
// click is consumed; anything else falls through to the
// teleport and self-cast routes. A cast is claimed only on
// the Arceuus book: a same-named click on another book is
// not this plugin's (the book check Spell.canCast makes,
// moved to the claim so other routes keep their clicks).
func (a *arceuus) handleSpellCast(event *plugins.SpellCastEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if a.handleSpell(event.Player, event.SpellName) {
		event.Handled = true
	}
}

// handleSpell is ArceuusSpells.handleSpell
// (ArceuusSpells.ts:277-312): the name resolves, the
// handleSpell pre-checks run (remains, grimy herbs, run
// energy, and the Resurrect thrall gates —
// ArceuusSpells.ts:279-307, before the cast and so before
// the cooldown), then the cast. True when the name is an
// Arceuus self-cast on the Arceuus book (a cast attempt,
// refusals included); false for any other name or book, so
// the caller tries the next route. Teleport names are not
// here: the engine's teleport table claims them.
func (a *arceuus) handleSpell(player *game.Player, name string) bool {
	if player == nil {
		return false
	}
	spell := spellFor(name)
	if spell == nil {
		return false
	}
	if player.Spellbook() != game.SpellbookArceuus {
		return false
	}
	if spell.preCheck != nil {
		if msg := spell.preCheck(a, player); msg != "" {
			player.SendMessage(msg)
			return true
		}
	}
	a.cast(player, spell)
	return true
}

// cast is ArceuusSelfSpell.cast (ArceuusSpells.ts:75-104):
// the cooldown refusal (with the spell's message), the
// blocked refusal, the canCast check-then-pay pair, the
// animation/graphic/message, the effect, and the Magic XP.
// A cooldown without a message (the offerings) refuses
// silently, as TS does.
func (a *arceuus) cast(player *game.Player, spell *arceuusSpell) {
	if spell.cooldown != "" && attrCycle(player, spell.cooldown) > a.now() {
		if spell.cooldownMsg != nil {
			if msg := spell.cooldownMsg(a, player); msg != "" {
				player.SendMessage(msg)
			}
		}
		return
	}
	if spell.blocked != nil {
		if msg := spell.blocked(a, player); msg != "" {
			player.SendMessage(msg)
			return
		}
	}
	if !a.checkOnly(player, spell) || !a.pay(player, spell) {
		return
	}
	if spell.animation != 0 {
		player.PerformAnimation(spell.animation, 0)
	}
	if spell.graphic != 0 {
		player.PerformGraphic(spell.graphic, 0, 0)
	}
	if spell.message != "" {
		player.SendMessage(spell.message)
	}
	if spell.effect != nil {
		spell.effect(a, player)
	}
	addMagicXP(player, spell.xp)
}

// checkOnly is Spell.canCast with consume=false (Spell.ts:
// 195-245): the Magic level, the onSpellDisabled gate, the
// spellbook, and the rune availability (inventory or rune
// source). Refusals send their reason, except the disabled
// and wrong-book refusals, which are silent (TS order);
// each refusal resets the cast state as TS does.
func (a *arceuus) checkOnly(player *game.Player, spell *arceuusSpell) bool {
	if player == nil || spell == nil || player.Skills() == nil {
		return false
	}
	combat := player.GetCombat()
	if player.Skills().CurrentLevel(game.SkillMagic) < spell.level {
		player.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", spell.level))
		if combat != nil {
			combat.Reset()
		}
		return false
	}
	if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(player, game.SpellbookArceuus, spell.spellID, nil) {
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	if player.Spellbook() != game.SpellbookArceuus {
		game.SetAutocast(player, nil)
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	items := a.itemsToConsume(player, spell)
	if shortfall := a.runeShortfall(player, items); len(shortfall) > 0 && !a.checkSpellRuneSource(player, shortfall) {
		player.SendMessage(a.missingItemsMessage(player, shortfall))
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	return true
}

// sharedCastAttribute is Spell.NEXT_CAST_AT
// ("magic:next-cast-at", Spell.ts:50): the cycle a
// shared-delay spell may next be cast on. sharedCastDelayTicks
// is Spell.CAST_DELAY_TICKS (Spell.ts:51). Only the
// Resurrect thrall rows read and stamp them (SelfSpell.
// castDelay, ArceuusSpells.ts:73, 245-253); the engine's
// combat spells stamp the same attribute
// (combat_spells.go), so a thrall cast and a combat cast
// pace each other as TS paces them.
const (
	sharedCastAttribute  = "magic:next-cast-at"
	sharedCastDelayTicks = 1
)

// pay is Spell.canCast with consume=true (Spell.ts:248-289):
// the checks re-run, the silent shared-delay/cooldown gate,
// the rune-saving event, the rune spend (inventory, then
// the rune source for the shortfall), endSpellbookSwap, the
// shared-delay and cooldown stamps, and the cast-committed
// event. False when the cast cannot be paid.
func (a *arceuus) pay(player *game.Player, spell *arceuusSpell) bool {
	if player == nil || spell == nil {
		return false
	}
	if !a.checkOnly(player, spell) {
		return false
	}
	// The pay-time delay gate (Spell.ts:253-256): silent —
	// cast() already sent the spell's cooldown message, and
	// the shared cast delay never sends one.
	if spell.castDelay && attrCycle(player, sharedCastAttribute) > a.now() {
		return false
	}
	if spell.cooldown != "" && attrCycle(player, spell.cooldown) > a.now() {
		return false
	}
	items := a.itemsToConsume(player, spell)
	shortfall := a.runeShortfall(player, items)
	// Plugins (staff of the dead, Kodai wand) may negate
	// the rune cost (Spell.ts:258-260, the
	// "magic:rune-saving" event; offensive is false — an
	// Arceuus self-cast has no maximumHit).
	saving := &game.MagicRuneSavingPayload{Player: player, Offensive: false}
	a.emitEvent("magic:rune-saving", saving)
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
			a.consumeSpellRuneSource(player, shortfall)
		}
	}
	// A cast whose runes a weapon saved is still the
	// swap's one spell (Spell.ts:270, endSpellbookSwap).
	endSpellbookSwap(player)
	// The shared-delay stamp (Spell.ts:276-278), then the
	// cooldown stamp (Spell.ts:279-284): now + the spell's
	// ticks, on the paid cast only.
	if spell.castDelay {
		player.SetAttribute(sharedCastAttribute, a.now()+sharedCastDelayTicks)
	}
	if spell.cooldown != "" {
		player.SetAttribute(spell.cooldown, a.now()+spell.cooldownAt)
	}
	a.emitCastCommitted(player, spell, saving.Saved)
	return true
}

// emitCastCommitted emits "magic:cast-committed" for a paid
// cast (Spell.ts:283-286): the player, the spell, the cast
// context (tick = the last tick's cycle, residual (e)) and
// whether the runes were saved.
func (a *arceuus) emitCastCommitted(player *game.Player, spell *arceuusSpell, runesSaved bool) {
	a.emitEvent("magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: player,
		Spell:  spell,
		Context: &game.SpellCastContext{
			Spell: spell,
			Tick:  a.now(),
			Data:  map[string]any{},
		},
		RunesSaved: runesSaved,
	})
}

// endSpellbookSwap is Spell.endSpellbookSwap (Spell.ts:
// 17-24): every cast that pays (or is spared) its runes
// ends the Spellbook Swap — clear the flag and restore the
// Lunar book (ChangeSpellbook with bypass). The Lunar
// package's swap session reads the cleared flag at expiry
// and stops without re-changing the book (lunar
// sessions.go), so no session handling is needed here.
func endSpellbookSwap(player *game.Player) {
	if player == nil || player.GetAttribute(spellbookSwapAttribute) == nil {
		return
	}
	player.SetAttribute(spellbookSwapAttribute, nil)
	game.ChangeSpellbook(player, game.SpellbookLunar, true, nil)
}

// spellbookSwapAttribute is the lunar:spellbook-swap flag
// (Spell.ts:17-24): the cycle the swap expires at. The
// Lunar package and the game package read the same key, so
// the value must be cleared here too.
const spellbookSwapAttribute = "lunar:spellbook-swap"

// itemsToConsume is Spell.itemsToConsume (Spell.ts:118-137):
// the whole-cost bypass first (RuneID 0, the hub's
// whole-cost sentinel), then the per-rune bypass, then the
// magic:spell-cost event with the paid/covered split. It
// returns the event's Items: hooks may replace the list.
func (a *arceuus) itemsToConsume(player *game.Player, spell *arceuusSpell) []game.Item {
	if player == nil || spell == nil || len(spell.runes) == 0 {
		return nil
	}
	if game.Hooks.SpellRuneBypass != nil &&
		game.Hooks.SpellRuneBypass(player, game.SpellbookArceuus, spell.spellID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, rune := range spell.runes {
		item := game.NewItem(rune[0], rune[1])
		bypassed := game.Hooks.SpellRuneBypass != nil &&
			game.Hooks.SpellRuneBypass(player, game.SpellbookArceuus, spell.spellID, rune[0])
		if bypassed {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: player, Spell: spell, Items: paid, Covered: covered}
	a.emitEvent("magic:spell-cost", cost)
	return cost.Items
}

// runeShortfall is Spell.inventoryShortfall (Spell.ts:
// 168-184): the part of items the inventory cannot fully
// supply, aggregated per item, in items order.
func (a *arceuus) runeShortfall(player *game.Player, items []game.Item) []game.Item {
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
func (a *arceuus) checkSpellRuneSource(player *game.Player, items []game.Item) bool {
	if len(items) == 0 || game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(player, items)
}

// consumeSpellRuneSource is PluginManager.
// consumeSpellRuneSource through the CombatHooks seam. Nil
// is a no-op.
func (a *arceuus) consumeSpellRuneSource(player *game.Player, items []game.Item) {
	if len(items) == 0 || game.Hooks.ConsumeSpellRuneSource == nil {
		return
	}
	game.Hooks.ConsumeSpellRuneSource(player, items)
}

// missingItemsMessage is Spell.missingItemsMessage
// (Spell.ts:139-156): the first shortfall item no rune
// source covers (else the first shortfall item), a rune by
// its name in title case and plural, anything else in lower
// case and plural. An unnamed shortfall reads the generic
// line. The cache rune-order term (Spell.ts cacheRuneOrder)
// is not carried, as in Lunar's restatement.
func (a *arceuus) missingItemsMessage(player *game.Player, shortfall []game.Item) string {
	if len(shortfall) == 0 {
		return "You do not have the required items to cast this spell."
	}
	first := shortfall[0]
	for _, item := range shortfall {
		if !a.checkSpellRuneSource(player, []game.Item{item}) {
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
// (TS: name.replace(/\b\w/g, ...), Spell.ts:153; the Lunar
// restatement).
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
