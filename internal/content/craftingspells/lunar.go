// CraftingSpells Lunar spells: Spin Flax, Tan Leather
// and Superglass Make (Lunar.CraftingSpells.js, 194
// lines; data in data/crafting-spells.json lunar, lines
// 3-139): Lunar spells cast on nothing. Spin Flax spins
// up to five flax into bow strings, 15 Crafting XP each.
// Tan Leather tans up to five hides (hard Fremennik Diary
// required). Superglass Make turns every bucket of sand
// matched with soda ash, seaweed, swamp weed or giant
// seaweed (six sand each) into molten glass, 10 Crafting
// XP per sand, with a chance of a second glass; glass
// that does not fit drops. Lunar spells need 40 Defence.
//
// Item ids are the ItemIdentifiers.ts values the JSON's
// names resolve to; spell widget ids are the cache's
// (getSpellByName(name).widgetId, Lunar.CraftingSpells.js:
// 41-43). Both probe-verified against the real rev-242
// cache (2026-12-06): the cache's GetSpellRequirements
// agrees with every level and rune row below.
package craftingspells

import (
	"fmt"

	"osrs-go-server/internal/content/crafting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lunar constants (crafting-spells.json:4-5;
// Lunar.CraftingSpells.js:17).
const (
	// lunarDefenceLevel is lunar.defenceLevel
	// (crafting-spells.json:4): Lunar spells need 40
	// Defence (the max level, not boostable).
	lunarDefenceLevel = 40
	// lunarCastSeq is lunar.castSeq (crafting-spells.json:
	// 5): lunar_human_magic_summon2.
	lunarCastSeq = 4413
	// diaryMessage is Tan Leather's diary refusal
	// (Lunar.CraftingSpells.js:140).
	diaryMessage = "You need to complete the hard Fremennik Diary to cast this spell."
)

// SpellBatchRequest is the "magic:spell-batch" payload
// (Lunar.CraftingSpells.js convert, lines 62-67): content
// may convert more a cast (a league fragment's Spin
// Flax) by raising Batch. No Go consumer exists yet
// (residual (a)), so Batch stays the table value.
type SpellBatchRequest struct {
	Player    *game.Player
	SpellName string
	Batch     int
}

// lunarSpells is the transcribed lunar.spells table
// (crafting-spells.json:7-138), in file order. The cast
// cooldowns are Lunar.CraftingSpells.js:17 (Spin Flax 5
// ticks, Tan Leather 3; Superglass Make takes all the
// sand in one cast, so no gate) with the attribute
// getCastCooldown builds (lines 49-54).
var lunarSpells = []craftSpell{
	// crafting-spells.json:8-36 — Spin Flax.
	{name: "Spin Flax", spellID: 14286999, level: 76, xp: 75,
		runes: [][2]int{{runeAstral, 1}, {runeNature, 2}, {runeAir, 5}}, book: game.SpellbookLunar,
		cooldownAttr: "crafting-spells:next-cast-spin-flax", cooldownTicks: 5,
		spotanim: 728, batch: 5, craftingXp: 15,
		conversions: [][2]int{{1779, 1777}}, // FLAX -> BOW_STRING
		noneMessage: "You do not have any flax to spin."},
	// crafting-spells.json:37-90 — Tan Leather. Cowhide
	// makes soft leather; the Wiki's hard leather toggle
	// is not implemented upstream either.
	{name: "Tan Leather", spellID: 14286975, level: 78, xp: 81,
		runes: [][2]int{{runeAstral, 2}, {runeNature, 1}, {runeFire, 5}}, book: game.SpellbookLunar,
		cooldownAttr: "crafting-spells:next-cast-tan-leather", cooldownTicks: 3,
		spotanim: 322, batch: 5, craftingXp: 0,
		conversions: [][2]int{
			{1739, 1741}, // COWHIDE -> LEATHER
			{6287, 6289}, // SNAKE_HIDE -> SNAKESKIN
			{7801, 6289}, // SNAKE_HIDE_3 -> SNAKESKIN
			{1753, 1745}, // GREEN_DRAGONHIDE -> GREEN_DRAGON_LEATHER
			{1751, 2505}, // BLUE_DRAGONHIDE -> BLUE_DRAGON_LEATHER
			{1749, 2507}, // RED_DRAGONHIDE -> RED_DRAGON_LEATHER
			{1747, 2509}, // BLACK_DRAGONHIDE -> BLACK_DRAGON_LEATHER
		},
		noneMessage: "You do not have any hides to tan."},
	// crafting-spells.json:91-138 — Superglass Make. Each
	// ash matches its sand buckets of sand (giant seaweed
	// six); each sand gives a glass and 10 Crafting XP,
	// with bonusChance of a second.
	{name: "Superglass Make", spellID: 14286974, level: 77, xp: 78,
		runes: [][2]int{{runeAstral, 2}, {runeFire, 6}, {runeAir, 10}}, book: game.SpellbookLunar,
		spotanim: 729, craftingXp: 10,
		sandID: 1783, glassID: 1775, // BUCKET_OF_SAND, MOLTEN_GLASS
		ash: []ashRow{
			{itemID: 1781, sand: 1, bonusChance: 0.3},  // SODA_ASH
			{itemID: 401, sand: 1, bonusChance: 0.3},   // SEAWEED
			{itemID: 10978, sand: 1, bonusChance: 0.3}, // SWAMP_WEED
			{itemID: 21504, sand: 6, bonusChance: 0.6}, // GIANT_SEAWEED
		},
		noneMessage: "You need both bucket of sand and soda ash to make glass."},
}

// lunarSpellByName is the spells map (Lunar.
// CraftingSpells.js:57-58), keyed by the lower-cased
// spell name.
var lunarSpellByName = func() map[string]*craftSpell {
	out := make(map[string]*craftSpell, len(lunarSpells))
	for i := range lunarSpells {
		out[spellKey(lunarSpells[i].name)] = &lunarSpells[i]
	}
	return out
}()

// lunarSpellFor resolves a Lunar crafting spell by its
// event name, or nil.
func lunarSpellFor(name string) *craftSpell {
	return lunarSpellByName[spellKey(name)]
}

// conversionsMap is the spell's conversion lookup
// (Lunar.CraftingSpells.js:63).
func (s *craftSpell) conversionsMap() map[int]int {
	out := make(map[int]int, len(s.conversions))
	for _, pair := range s.conversions {
		out[pair[0]] = pair[1]
	}
	return out
}

// convert converts up to batch of the spell's inputs, in
// inventory slot order; the number converted
// (Lunar.CraftingSpells.js:62-76). Content may convert
// more a cast through "magic:spell-batch" (residual
// (a): unanswered in Go, so the table batch stands).
func (c *crafter) convert(player *game.Player, spell *craftSpell) int {
	conversions := spell.conversionsMap()
	request := &SpellBatchRequest{Player: player, SpellName: spell.name, Batch: spell.batch}
	c.emitEvent("magic:spell-batch", request)
	batch := spell.batch
	if request.Batch > 0 {
		batch = request.Batch
	}
	inv := player.Inventory()
	if inv == nil {
		return 0
	}
	converted := 0
	for slot, item := range inv.Items() {
		if converted >= batch {
			break
		}
		if !item.IsValid() {
			continue
		}
		result, ok := conversions[item.ID()]
		if !ok {
			continue
		}
		inv.SetItem(slot, game.NewItem(result, item.Amount()))
		converted++
	}
	return converted
}

// hasConvertible reports whether the player carries any
// of the spell's inputs (Lunar.CraftingSpells.js:78-80).
func hasConvertible(player *game.Player, spell *craftSpell) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	for _, pair := range spell.conversions {
		if player.Inventory().Contains(pair[0]) {
			return true
		}
	}
	return false
}

// spinOrTan is the Spin Flax / Tan Leather effect
// (Lunar.CraftingSpells.js:82-87): convert, then the
// per-piece Crafting XP where the spell pays it.
func (c *crafter) spinOrTan(player *game.Player, spell *craftSpell) (int, int) {
	converted := c.convert(player, spell)
	craftingXP := converted * spell.craftingXp
	if spell.craftingXp > 0 {
		addXP(player, game.SkillCrafting, craftingXP)
	}
	return converted, craftingXP
}

// hasGlassMaterials reports whether the player carries
// sand and any ash (Lunar.CraftingSpells.js:89-93).
func hasGlassMaterials(player *game.Player, spell *craftSpell) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	if !inv.Contains(spell.sandID) {
		return false
	}
	for _, ash := range spell.ash {
		if inv.Contains(ash.itemID) {
			return true
		}
	}
	return false
}

// superglass is the Superglass Make effect
// (Lunar.CraftingSpells.js:95-116): every ash matches its
// sand, each sand rolls for a second glass, the glass
// that does not fit drops, and the Crafting XP pays per
// sand used.
func (c *crafter) superglass(player *game.Player, spell *craftSpell) (int, int) {
	inv := player.Inventory()
	if inv == nil {
		return 0, 0
	}
	sand := inv.GetAmount(spell.sandID)
	glass := 0
	used := 0
	for _, ash := range spell.ash {
		for sand > 0 && inv.GetAmount(ash.itemID) > 0 {
			inv.DeleteNumber(ash.itemID, 1)
			matched := ash.sand
			if matched > sand {
				matched = sand
			}
			sand -= matched
			used += matched
			for i := 0; i < matched; i++ {
				if c.roll() < ash.bonusChance {
					glass += 2
				} else {
					glass++
				}
			}
		}
	}
	inv.DeleteNumber(spell.sandID, used)
	forceAdd(player, spell.glassID, glass)
	addXP(player, game.SkillCrafting, used*spell.craftingXp)
	return glass, used * spell.craftingXp
}

// forceAdd adds what fits of itemID/amount to the
// inventory and drops the rest on the ground under the
// player (the thieving forceAdd precedent for TS
// forceAdd; residual (d)).
func forceAdd(player *game.Player, itemID, amount int) {
	if player == nil || itemID <= 0 || amount <= 0 || player.Inventory() == nil {
		return
	}
	fit := player.Inventory().GetAddableAmount(game.NewItem(itemID, amount))
	if fit > 0 {
		player.Inventory().Add(game.NewItem(itemID, fit), true)
	}
	if fit < amount && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount-fit), player.Location(), player)
	}
}

// hasEffect reports whether the spell has work to do
// (Lunar.CraftingSpells.js EFFECTS.has, lines 118-122).
func hasEffect(player *game.Player, spell *craftSpell) bool {
	if spell.glassID != 0 {
		return hasGlassMaterials(player, spell)
	}
	return hasConvertible(player, spell)
}

// castEffect runs the spell's effect (EFFECTS.cast).
func (c *crafter) castEffect(player *game.Player, spell *craftSpell) (int, int) {
	if spell.glassID != 0 {
		return c.superglass(player, spell)
	}
	return c.spinOrTan(player, spell)
}

// ---- the handler ----

// castLunarCraftingSpell is the onSpellCast handler
// (Lunar.CraftingSpells.js:124-158): only the three
// Lunar crafting spells on the Lunar book claim the
// cast. The Defence gate, Tan Leather's diary gate
// (failing closed, residual (b)), the has-materials
// refusal, the cooldown queue, and the consuming cast
// run in TS order.
func (c *crafter) castLunarCraftingSpell(event *plugins.SpellCastEvent) {
	if event == nil || event.Player == nil {
		return
	}
	spell := lunarSpellFor(event.SpellName)
	if spell == nil || event.Player.Spellbook() != game.SpellbookLunar {
		return
	}
	event.Handled = true
	c.castLunar(event.Player, spell)
}

// castLunar is the handler body after the claim, shared
// with the queued-cast re-entry (Lunar.CraftingSpells.js:
// 124-158, 180-191).
func (c *crafter) castLunar(player *game.Player, spell *craftSpell) {
	if player == nil || spell == nil || player.Skills() == nil {
		return
	}
	if player.Skills().MaxLevel(game.SkillDefence) < lunarDefenceLevel {
		player.SendMessage(fmt.Sprintf("You need at least level %d Defence to cast Lunar spells.", lunarDefenceLevel))
		return
	}
	if spell.name == "Tan Leather" {
		// Completion is necessary; whether claiming the
		// reward is also required is not established
		// upstream. The query is unanswered in Go, so the
		// gate fails closed (residual (b)).
		diary := &crafting.DiaryCompleteRequest{Player: player, Diary: "fremennik", Tier: "hard"}
		c.emitEvent(crafting.DiaryCompleteEventName, diary)
		if !diary.Complete {
			player.SendMessage(diaryMessage)
			return
		}
	}
	if !hasEffect(player, spell) {
		player.SendMessage(spell.noneMessage)
		return
	}
	if !c.membersAllowed(player) {
		return
	}
	if wait := c.ticksUntilCast(player, spell); wait > 0 {
		if c.checkOnly(player, spell) {
			c.queueCast(player, spell, wait)
		}
		return
	}
	if !c.checkOnly(player, spell) || !c.pay(player, spell) {
		return
	}
	player.PerformAnimation(lunarCastSeq, 0)
	player.PerformGraphic(spell.spotanim, 0, 0)
	items, craftingXP := c.castEffect(player, spell)
	player.Inventory().RefreshItems()
	addXP(player, game.SkillMagic, spell.xp)
	recordCast249(player, spell, false, items, craftingXP)
}

// ticksUntilCast is the ticks until the spell's casting
// time from the last cast is over; 0 when it may be cast
// now (Lunar.CraftingSpells.js:160-165).
func (c *crafter) ticksUntilCast(player *game.Player, spell *craftSpell) int {
	if spell == nil || spell.cooldownAttr == "" {
		return 0
	}
	wait := attrCycle(player, spell.cooldownAttr) - c.now()
	if wait < 0 {
		return 0
	}
	return int(wait)
}

// queueCast casts spell once the current cast ends; a
// later click while one waits replaces it
// (Lunar.CraftingSpells.js:167-178). One waits at a time:
// the replacement rides the already-scheduled task, so it
// fires at the first cast's cooldown end, not its own.
func (c *crafter) queueCast(player *game.Player, spell *craftSpell, ticks int) {
	if player == nil || spell == nil {
		return
	}
	if waiting, ok := c.queued[player]; ok {
		waiting.spell = spell
		return
	}
	c.queued[player] = &queuedCast{spell: spell, castAt: c.now() + int64(ticks)}
	c.ensureTask()
}

// castQueued fires a waiting cast (Lunar.CraftingSpells.js:
// 180-191): a dialogue, menu or prompt opened while the
// cast waited drops it, as a queued alchemy is dropped.
func (c *crafter) castQueued(player *game.Player, spell *craftSpell) {
	if spell == nil || !playerAlive(player) {
		return
	}
	if dm := player.GetDialogueManager(); dm != nil && dm.IsActive() {
		return
	}
	if session, ok := player.Session.(interface{ HasInterruptibleInterface() bool }); ok && session.HasInterruptibleInterface() {
		return
	}
	if session, ok := player.Session.(interface{ HasInputPrompt() bool }); ok && session.HasInputPrompt() {
		return
	}
	c.castLunar(player, spell)
}
