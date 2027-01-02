package craftingspells

// Phase 249 gap fix: Crafting Spells scoreboard.
//
// Charged orbs and Lunar conversions were visible only
// as the product in the inventory; casts, items made and
// Magic/Crafting XP earned left no record, and spell
// unlocks were spellbook-only. ::craftspells /
// crafting-spells:scoreboard now report the standing
// anywhere; a successful cast counts its items and
// granted XP into persisted lifetime totals (a refused
// or queued cast counts nothing until it lands).
// Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime crafting-spells totals (Phase 249).
const (
	castsAttr249      = "crafting-spells:casts"
	orbCastsAttr249   = "crafting-spells:orb-casts"
	lunarCastsAttr249 = "crafting-spells:lunar-casts"
	itemsMadeAttr249  = "crafting-spells:items-made"
	magicXPAttr249    = "crafting-spells:magic-xp-earned"
	craftingXPAttr249 = "crafting-spells:crafting-xp-earned"
	lastSpellAttr249  = "crafting-spells:last-spell"
)

func attr249(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	var n int
	switch v := p.GetAttribute(key).(type) {
	case int:
		n = v
	case int64:
		n = int(v)
	case float64:
		n = int(v)
	}
	if n < 0 {
		return 0
	}
	return n
}

// recordCast249 counts one successful cast lifetime: the
// cast by family, items made, and XP granted.
func recordCast249(p *game.Player, spell *craftSpell,
	orb bool, items, craftingXP int) {
	if p == nil || spell == nil {
		return
	}
	p.SetAttribute(castsAttr249, attr249(p, castsAttr249)+1)
	if orb {
		p.SetAttribute(orbCastsAttr249, attr249(p, orbCastsAttr249)+1)
	} else {
		p.SetAttribute(lunarCastsAttr249, attr249(p, lunarCastsAttr249)+1)
	}
	if items > 0 {
		p.SetAttribute(itemsMadeAttr249, attr249(p, itemsMadeAttr249)+items)
	}
	p.SetAttribute(magicXPAttr249, attr249(p, magicXPAttr249)+spell.xp)
	if craftingXP > 0 {
		p.SetAttribute(craftingXPAttr249,
			attr249(p, craftingXPAttr249)+craftingXP)
	}
	p.SetAttribute(lastSpellAttr249, spell.name)
}

// allSpells249 is every spell row in level order (the
// orb rows, then the Lunar rows).
func allSpells249() []*craftSpell {
	out := make([]*craftSpell, 0, len(orbSpells)+len(lunarSpells))
	for i := range orbSpells {
		out = append(out, &orbSpells[i])
	}
	for i := range lunarSpells {
		out = append(out, &lunarSpells[i])
	}
	return out
}

// craftScoreboard249 is the scoreboard snapshot: lifetime
// casts by family, items and XP, last spell, spells
// unlocked by Magic level with the next spell/level, and
// materials held. Read-only.
func (c *crafter) craftScoreboard249(p *game.Player) map[string]any {
	spells := allSpells249()
	board := map[string]any{
		"casts": 0, "orbCasts": 0, "lunarCasts": 0,
		"itemsMade": 0, "magicXpEarned": 0, "craftingXpEarned": 0,
		"lastSpell": "", "magicLevel": 0,
		"spellsUnlocked": 0, "spellsTotal": len(spells),
		"nextSpell": "", "nextSpellLevel": 0,
		"unpoweredOrbsHeld": 0, "chargedOrbsHeld": 0,
		"flaxHeld": 0, "hidesHeld": 0, "sandHeld": 0,
		"charging": false, "chargingSpell": "", "queuedSpell": "",
	}
	if p == nil {
		return board
	}
	board["casts"] = attr249(p, castsAttr249)
	board["orbCasts"] = attr249(p, orbCastsAttr249)
	board["lunarCasts"] = attr249(p, lunarCastsAttr249)
	board["itemsMade"] = attr249(p, itemsMadeAttr249)
	board["magicXpEarned"] = attr249(p, magicXPAttr249)
	board["craftingXpEarned"] = attr249(p, craftingXPAttr249)
	if s, ok := p.GetAttribute(lastSpellAttr249).(string); ok {
		board["lastSpell"] = s
	}
	magic := 0
	if skills := p.Skills(); skills != nil {
		magic = skills.CurrentLevel(game.SkillMagic)
	}
	board["magicLevel"] = magic
	unlocked := 0
	for _, spell := range spells {
		if spell.level <= magic {
			unlocked++
		} else if board["nextSpell"] == "" {
			board["nextSpell"] = spell.name
			board["nextSpellLevel"] = spell.level
		}
	}
	board["spellsUnlocked"] = unlocked
	if inv := p.Inventory(); inv != nil {
		board["unpoweredOrbsHeld"] = inv.GetAmount(unpoweredOrbID)
		charged := 0
		for i := range orbSpells {
			charged += inv.GetAmount(orbSpells[i].orbID)
		}
		board["chargedOrbsHeld"] = charged
		// Spin Flax input, Tan Leather inputs, Superglass sand.
		board["flaxHeld"] = inv.GetAmount(lunarSpells[0].conversions[0][0])
		hides := 0
		for _, pair := range lunarSpells[1].conversions {
			hides += inv.GetAmount(pair[0])
		}
		board["hidesHeld"] = hides
		board["sandHeld"] = inv.GetAmount(lunarSpells[2].sandID)
	}
	if session := c.charging[p]; session != nil && session.spell != nil {
		board["charging"] = true
		board["chargingSpell"] = session.spell.name
	}
	if queued := c.queued[p]; queued != nil && queued.spell != nil {
		board["queuedSpell"] = queued.spell.name
	}
	return board
}

// craftScoreboardLine249 renders the scoreboard.
func (c *crafter) craftScoreboardLine249(p *game.Player) string {
	board := c.craftScoreboard249(p)
	return fmt.Sprintf(
		"Crafting Spells: %d cast(s) lifetime, %d item(s) made; "+
			"%d of %d spell(s) unlocked.",
		board["casts"], board["itemsMade"],
		board["spellsUnlocked"], board["spellsTotal"])
}

func (c *crafter) registerCraftScoreboard249(api *plugins.Api) {
	api.PersistAttribute(castsAttr249, 0)
	api.PersistAttribute(orbCastsAttr249, 0)
	api.PersistAttribute(lunarCastsAttr249, 0)
	api.PersistAttribute(itemsMadeAttr249, 0)
	api.PersistAttribute(magicXPAttr249, 0)
	api.PersistAttribute(craftingXPAttr249, 0)
	api.PersistAttribute(lastSpellAttr249, "")
	api.RegisterCommand("craftspells",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				c.craftScoreboardLine249(event.Player))
			return true
		}, game.RightsNone, "Crafting Spells scoreboard")
	// crafting-spells:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("crafting-spells:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range c.craftScoreboard249(p) {
				req[key] = value
			}
		})
}
