// CraftingSpells Charge Orbs: Charge Water, Earth, Fire
// and Air Orb, cast on the matching obelisk
// (ChargeOrbs.CraftingSpells.js, 118 lines; data in
// data/crafting-spells.json chargeOrbs, lines 140-223):
// an unpowered orb, 3 cosmic runes and 30 of the
// element's runes become the charged orb. Casting repeats
// every 6 ticks while the player has orbs and runes and
// stays put. While Guthix Sleeps' own orb puzzle handles
// its tile first upstream through hook order — the
// onSpellOnObject registration wrapper skips handled
// events, so whichever plugin claims first wins, as in TS.
//
// Item ids are the ItemIdentifiers.ts values the JSON's
// names resolve to; spell widget ids are the cache's
// (getSpellByName(name).widgetId, ChargeOrbs.
// CraftingSpells.js:33-35). Both probe-verified against
// the real rev-242 cache (2026-12-06): the cache's
// GetSpellRequirements agrees with every level and rune
// row below (it also lists the unpowered orb, which TS
// deliberately keeps out of the rune cost — the orb is
// spent by chargeOnce, so staves and rune pouches never
// stand in for it, lines 28-30).
package craftingspells

import (
	"osrs-go-server/internal/content/crafting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Charge Orb constants (ChargeOrbs.CraftingSpells.js:
// 10-14; crafting-spells.json:142-145).
const (
	// lastChargeAttribute is LAST_CHARGE_ATTRIBUTE
	// (line 12): the process cycle of the player's last
	// charged orb (not saved).
	lastChargeAttribute = "crafting-spells:last-charge"
	// chargeCastTicks is CAST_TICKS (line 14): a cast
	// within 3 ticks of the last charge does nothing.
	chargeCastTicks = 3
	// chargeSeq is chargeOrbs.seq (crafting-spells.json:
	// 142): human_castchargeorb.
	chargeSeq = 726
	// chargeIntervalTicks is chargeOrbs.intervalTicks
	// (crafting-spells.json:144): the repeat interval.
	chargeIntervalTicks = 6
	// unpoweredOrbID is chargeOrbs.orb
	// (crafting-spells.json:145): UNPOWERED_ORB.
	unpoweredOrbID = 567
	// chargeGraphicHeight is GraphicHeight.HIGH (100),
	// the height chargeOnce passes for the spotanim
	// (ChargeOrbs.CraftingSpells.js:60).
	chargeGraphicHeight = 100
	// noOrbMessage is the unpowered-orb refusal
	// (ChargeOrbs.CraftingSpells.js:109; TS notes the
	// live text is not captured).
	noOrbMessage = "You need an unpowered orb to cast this spell."
)

// obeliskLocIDs maps the four obelisk loc ids to their
// cache names (probe-verified 2026-12-06: each name has
// exactly one loc in rev 242). The tables-resolved name
// lookup (LoadFromCache) is the primary path; this map is
// the no-tables fallback and the Load validation target.
var obeliskLocIDs = map[int]string{
	2150: "Obelisk of Earth",
	2151: "Obelisk of Water",
	2152: "Obelisk of Air",
	2153: "Obelisk of Fire",
}

// orbSpells is the transcribed chargeOrbs.spells array
// (crafting-spells.json:147-223), in file order.
var orbSpells = []craftSpell{
	// crafting-spells.json:147-166 — Charge Water Orb.
	{name: "Charge Water Orb", spellID: 14286896, level: 56, xp: 66,
		runes: [][2]int{{runeCosmic, 3}, {runeWater, 30}}, book: game.SpellbookNormal,
		spotanim: 149, orbID: 571, obelisk: "Obelisk of Water"}, // WATER_ORB, chargewaterorb_casting
	// crafting-spells.json:166-185 — Charge Earth Orb.
	{name: "Charge Earth Orb", spellID: 14286900, level: 60, xp: 70,
		runes: [][2]int{{runeCosmic, 3}, {runeEarth, 30}}, book: game.SpellbookNormal,
		spotanim: 151, orbID: 575, obelisk: "Obelisk of Earth"}, // EARTH_ORB, chargeearthorb_casting
	// crafting-spells.json:185-204 — Charge Fire Orb.
	{name: "Charge Fire Orb", spellID: 14286907, level: 63, xp: 73,
		runes: [][2]int{{runeCosmic, 3}, {runeFire, 30}}, book: game.SpellbookNormal,
		spotanim: 152, orbID: 569, obelisk: "Obelisk of Fire"}, // FIRE_ORB, chargefireorb_casting
	// crafting-spells.json:204-223 — Charge Air Orb.
	{name: "Charge Air Orb", spellID: 14286910, level: 66, xp: 76,
		runes: [][2]int{{runeCosmic, 3}, {runeAir, 30}}, book: game.SpellbookNormal,
		spotanim: 150, orbID: 573, obelisk: "Obelisk of Air"}, // AIR_ORB, chargewindorb_casting
}

// orbSpellByName is the spells map (ChargeOrbs.
// CraftingSpells.js:39), keyed by the lower-cased spell
// name.
var orbSpellByName = func() map[string]*craftSpell {
	out := make(map[string]*craftSpell, len(orbSpells))
	for i := range orbSpells {
		out[spellKey(orbSpells[i].name)] = &orbSpells[i]
	}
	return out
}()

// orbSpellFor resolves a Charge Orb spell by name, or
// nil.
func orbSpellFor(name string) *craftSpell {
	return orbSpellByName[spellKey(name)]
}

// orbSpellForWidget resolves a Charge Orb spell by its
// widget id: the full widget uid, or the uid rebuilt
// from the event's widget group and child (the
// ResolveClientCombatSpellID shape).
func orbSpellForWidget(spellWidget, spellChild int) *craftSpell {
	rebuilt := ((spellWidget >> 16) << 16) | (spellChild & 0xffff)
	for i := range orbSpells {
		if orbSpells[i].spellID == spellWidget || orbSpells[i].spellID == rebuilt {
			return &orbSpells[i]
		}
	}
	return nil
}

// resolveOrbSpell resolves the event's spell
// (ChargeOrbs.CraftingSpells.js:96: getSpellName(
// event.spellWidget, event.spellItemId)): through the
// installed tables' cache when present, else by widget
// id.
func (c *crafter) resolveOrbSpell(event *plugins.SpellOnObjectEvent) *craftSpell {
	if c != nil && c.tables != nil && c.tables.defs != nil {
		if name, ok := c.tables.defs.GetSpellName(event.SpellWidget, event.SpellItemID); ok {
			return orbSpellFor(name)
		}
	}
	return orbSpellForWidget(event.SpellWidget, event.SpellChild)
}

// objectName resolves the clicked object's cache name
// (ChargeOrbs.CraftingSpells.js:98:
// event.object.getDefinition().getName()): through the
// installed tables' cache when present, else the
// transcribed obelisk loc ids.
func (c *crafter) objectName(event *plugins.SpellOnObjectEvent) string {
	if c != nil && c.tables != nil && c.tables.defs != nil {
		if def := c.tables.defs.GetObject(event.ObjectID); def != nil {
			return def.Name
		}
	}
	return obeliskLocIDs[event.ObjectID]
}

// stopCharging ends a player's orb loop
// (ChargeOrbs.CraftingSpells.js:52-54 stopCharging).
func (c *crafter) stopCharging(player *game.Player) {
	if player == nil {
		return
	}
	delete(c.charging, player)
}

// chargeOnce charges one orb: false when the player can
// no longer cast it (ChargeOrbs.CraftingSpells.js:57-67).
// The runes pay through the consuming cast; the orb
// itself is spent here, after the visuals.
func (c *crafter) chargeOnce(player *game.Player, spell *craftSpell) bool {
	if player == nil || spell == nil || player.Inventory() == nil {
		return false
	}
	if !player.Inventory().Contains(unpoweredOrbID) {
		return false
	}
	if !c.membersAllowed(player) {
		return false
	}
	if !c.pay(player, spell) {
		return false
	}
	player.PerformAnimation(chargeSeq, 0)
	player.PerformGraphic(spell.spotanim, chargeGraphicHeight, 0)
	player.Inventory().DeleteNumber(unpoweredOrbID, 1)
	player.Inventory().AddItem(game.NewItem(spell.orbID, 1))
	addXP(player, game.SkillMagic, spell.xp)
	recordCast249(player, spell, true, 1, 0)
	player.SetAttribute(lastChargeAttribute, c.now())
	c.emitEvent(crafting.CraftingMadeEventName, &crafting.CraftingMadeEvent{Player: player, ItemID: spell.orbID})
	return true
}

// startCharging charges the first orb now and repeats
// every 6 ticks (ChargeOrbs.CraftingSpells.js:69-93): it
// stops any running loop first; a failed first cast
// starts nothing.
func (c *crafter) startCharging(player *game.Player, spell *craftSpell) {
	if player == nil || spell == nil {
		return
	}
	c.stopCharging(player)
	if !c.chargeOnce(player, spell) {
		return
	}
	c.charging[player] = &chargeSession{
		spell:         spell,
		nextCastAt:    c.now() + chargeIntervalTicks,
		startLocation: player.Location(),
	}
	c.ensureTask()
}

// chargeOrb is the onSpellOnObject handler
// (ChargeOrbs.CraftingSpells.js:95-113): only a Charge
// Orb spell on its matching obelisk claims the cast. A
// cast within 3 ticks of the last charge does nothing
// (the running loop carries on); without an unpowered
// orb the cast refuses with its line.
func (c *crafter) chargeOrb(event *plugins.SpellOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	spell := c.resolveOrbSpell(event)
	if spell == nil {
		return
	}
	if c.objectName(event) != spell.obelisk {
		return
	}
	event.Handled = true
	player := event.Player
	if last, ok := player.GetAttribute(lastChargeAttribute).(int64); ok && c.now()-last < chargeCastTicks {
		return
	}
	if player.Inventory() == nil || !player.Inventory().Contains(unpoweredOrbID) {
		player.SendMessage(noOrbMessage)
		return
	}
	c.startCharging(player, spell)
}
