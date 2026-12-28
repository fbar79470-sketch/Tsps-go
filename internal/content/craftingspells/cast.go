// CraftingSpells casting: the shared spell row and the
// local Spell.canCast restatement both units pay through
// (ChargeOrbs.CraftingSpells.js ChargeOrbSpell /
// Lunar.CraftingSpells.js LunarCraftingSpell, over
// Spell.ts:195-289; the lunar/arceuus precedent — Go
// registers no utility spell for these rows).
package craftingspells

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
)

// rune ids (ItemIdentifiers.ts).
const (
	runeFire   = 554
	runeWater  = 555
	runeAir    = 556
	runeEarth  = 557
	runeNature = 561
	runeCosmic = 564
	runeAstral = 9075
)

// craftSpell is one spell row: the cache spell name, the
// spell widget id the onSpellDisabled gate sees (TS
// spellId(): getSpellByName(name).widgetId), the Magic
// level, the base Magic XP, the rune cost, the spellbook,
// and the per-spell cast cooldown (Lunar.CraftingSpells.js
// getCastCooldown: "" / 0 when the spell has none — every
// Charge Orb and Superglass Make). The unit fields ride
// along: orb/obelisk/spotanim for Charge Orbs,
// conversions/batch/craftingXp/noneMessage or the
// Superglass materials for the Lunar spells.
type craftSpell struct {
	name          string
	spellID       int
	level         int
	xp            int
	runes         [][2]int
	book          game.Spellbook
	cooldownAttr  string
	cooldownTicks int
	spotanim      int

	// Charge Orbs (crafting-spells.json chargeOrbs.spells).
	orbID   int
	obelisk string

	// Lunar conversions (crafting-spells.json lunar.spells).
	batch       int
	craftingXp  int
	conversions [][2]int
	noneMessage string

	// Superglass Make materials.
	sandID  int
	glassID int
	ash     []ashRow
}

// ashRow is one Superglass ash (crafting-spells.json
// Superglass Make ash): the item, the buckets of sand one
// matches, and the second-glass chance per sand.
type ashRow struct {
	itemID      int
	sand        int
	bonusChance float64
}

// ---- the pay path (Spell.canCast, Spell.ts:195-289) ----

// checkOnly is Spell.canCast with consume=false: the
// Magic level, the onSpellDisabled gate, the spellbook,
// and the rune availability (inventory or rune source).
// Refusals send their reason, except the disabled and
// wrong-book refusals, which are silent (TS order); each
// refusal resets the cast state as TS does.
func (c *crafter) checkOnly(player *game.Player, spell *craftSpell) bool {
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
	if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(player, spell.book, spell.spellID, nil) {
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	if player.Spellbook() != spell.book {
		game.SetAutocast(player, nil)
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	items := c.itemsToConsume(player, spell)
	if shortfall := runeShortfall(player, items); len(shortfall) > 0 && !checkSpellRuneSource(player, shortfall) {
		player.SendMessage(c.missingItemsMessage(player, shortfall))
		if combat != nil {
			combat.SetCastSpell(nil)
			combat.Reset()
		}
		return false
	}
	return true
}

// pay is Spell.canCast with consume=true: the checks
// re-run, the silent cooldown gate (Spell.ts:253-256),
// the rune-saving event, the rune spend (inventory, then
// the rune source for the shortfall), endSpellbookSwap,
// the cooldown stamp, and the cast-committed event. These
// spells stamp no shared cast delay (the base Spell's
// usesSharedCastDelay is false). False when the cast
// cannot be paid.
func (c *crafter) pay(player *game.Player, spell *craftSpell) bool {
	if player == nil || spell == nil {
		return false
	}
	if !c.checkOnly(player, spell) {
		return false
	}
	if spell.cooldownAttr != "" && attrCycle(player, spell.cooldownAttr) > c.now() {
		return false
	}
	items := c.itemsToConsume(player, spell)
	shortfall := runeShortfall(player, items)
	// Plugins (staff of the dead, Kodai wand) may negate
	// the rune cost (Spell.ts:258-260, the
	// "magic:rune-saving" event; offensive is false —
	// these spells have no maximumHit).
	saving := &game.MagicRuneSavingPayload{Player: player, Offensive: false}
	c.emitEvent("magic:rune-saving", saving)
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
	if spell.cooldownAttr != "" {
		player.SetAttribute(spell.cooldownAttr, c.now()+int64(spell.cooldownTicks))
	}
	c.emitCastCommitted(player, spell, saving.Saved)
	return true
}

// emitCastCommitted emits "magic:cast-committed" for a
// paid cast (Spell.ts:283-286): the player, the spell,
// the cast context, and whether the runes were saved.
func (c *crafter) emitCastCommitted(player *game.Player, spell *craftSpell, runesSaved bool) {
	c.emitEvent("magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: player,
		Spell:  spell,
		Context: &game.SpellCastContext{
			Spell: spell,
			Tick:  c.now(),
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
func (c *crafter) itemsToConsume(player *game.Player, spell *craftSpell) []game.Item {
	if player == nil || spell == nil || len(spell.runes) == 0 {
		return nil
	}
	if game.Hooks.SpellRuneBypass != nil &&
		game.Hooks.SpellRuneBypass(player, spell.book, spell.spellID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, rune := range spell.runes {
		item := game.NewItem(rune[0], rune[1])
		bypassed := game.Hooks.SpellRuneBypass != nil &&
			game.Hooks.SpellRuneBypass(player, spell.book, spell.spellID, rune[0])
		if bypassed {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: player, Spell: spell, Items: paid, Covered: covered}
	c.emitEvent("magic:spell-cost", cost)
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
func (c *crafter) missingItemsMessage(player *game.Player, shortfall []game.Item) string {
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

// attrCycle reads a cycle-valued player attribute as an
// int64: 0 when absent or of another shape (the Lunar
// attrCycle shape, restated).
func attrCycle(player *game.Player, key string) int64 {
	if player == nil {
		return 0
	}
	switch v := player.GetAttribute(key).(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// membersAllowed is the members-spell gate (TS: every
// spell here carries members = true, enforced on free
// worlds by FreeToPlay's disableMembersSpell through the
// onSpellDisabled hook inside canCast — no such hook
// exists in Go yet, so the package gates it directly,
// the enchantjewellery precedent). A members spell on a
// free world refuses with FreeToPlay's line.
func (c *crafter) membersAllowed(player *game.Player) bool {
	if c.isMembersWorld() {
		return true
	}
	player.SendMessage("You need to be on a members' world to cast this spell.")
	return false
}

// isMembersWorld reports whether this world is a members
// world.
func (c *crafter) isMembersWorld() bool {
	if c == nil {
		return true
	}
	return c.membersWorld
}

// addXP grants XP in a skill (whole XP; every XP value
// in this plugin is an integer in the data).
func addXP(player *game.Player, skill, xp int) {
	if player == nil || xp <= 0 {
		return
	}
	if skills := player.Skills(); skills != nil {
		skills.AddExperiences(skill, xp)
	}
}

// spellKey normalizes a spell name for the by-name maps
// (TS: name.trim().toLowerCase()).
func spellKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
