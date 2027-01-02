package enchantjewellery

// Phase 247 gap fix: Enchant Jewellery scoreboard.
//
// Pieces enchanted were visible only as the product in the
// inventory — casts, pieces and Magic XP earned from
// enchanting left no record, and which of the seven spells
// the player's Magic level unlocks was spellbook-only.
// ::enchant / enchant-jewellery:scoreboard now report the
// standing anywhere; a successful cast counts its pieces
// and granted XP into persisted lifetime totals (a refused
// cast counts nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime enchant totals (Phase 247).
const (
	piecesAttr247      = "enchant-jewellery:pieces"
	castsAttr247       = "enchant-jewellery:casts"
	xpEarnedAttr247    = "enchant-jewellery:xp-earned"
	lastSpellAttr247   = "enchant-jewellery:last-spell"
	lastItemAttr247    = "enchant-jewellery:last-item"
	lastProductAttr247 = "enchant-jewellery:last-product"
)

func attr247(p *game.Player, key string) int {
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

// enchantScoreboard247 is the scoreboard snapshot: lifetime
// pieces/casts/XP, last enchant, spells unlocked against
// the seven with the next spell and its level, enchantable
// pieces and cosmic runes held. Read-only.
func enchantScoreboard247(p *game.Player) map[string]any {
	board := map[string]any{
		"piecesEnchanted": 0, "casts": 0, "xpEarned": 0,
		"lastSpell": "", "lastItemID": 0, "lastProductID": 0,
		"magicLevel": 0, "spellsUnlocked": 0,
		"spellsTotal": len(enchantSpells),
		"nextSpell":   "", "nextSpellLevel": 0,
		"enchantableHeld": 0, "cosmicRunesHeld": 0,
	}
	if p == nil {
		return board
	}
	board["piecesEnchanted"] = attr247(p, piecesAttr247)
	board["casts"] = attr247(p, castsAttr247)
	board["xpEarned"] = attr247(p, xpEarnedAttr247)
	if last, ok := p.GetAttribute(lastSpellAttr247).(string); ok {
		board["lastSpell"] = last
	}
	board["lastItemID"] = attr247(p, lastItemAttr247)
	board["lastProductID"] = attr247(p, lastProductAttr247)
	level := 0
	if skills := p.Skills(); skills != nil {
		level = skills.CurrentLevel(game.SkillMagic)
	}
	board["magicLevel"] = level
	unlocked := 0
	for i := range enchantSpells {
		spell := &enchantSpells[i]
		if level >= spell.level {
			unlocked++
		} else if board["nextSpell"] == "" {
			board["nextSpell"] = spell.name
			board["nextSpellLevel"] = spell.level
		}
	}
	board["spellsUnlocked"] = unlocked
	if inv := p.Inventory(); inv != nil {
		held := 0
		seen := map[int]bool{}
		for i := range enchantSpells {
			for itemID := range enchantSpells[i].results() {
				if !seen[itemID] {
					seen[itemID] = true
					held += inv.GetAmount(itemID)
				}
			}
		}
		board["enchantableHeld"] = held
		board["cosmicRunesHeld"] = inv.GetAmount(runeCosmic)
	}
	return board
}

// enchantScoreboardLine247 renders the scoreboard.
func enchantScoreboardLine247(p *game.Player) string {
	board := enchantScoreboard247(p)
	return fmt.Sprintf(
		"Enchant Jewellery: %d piece(s) enchanted lifetime "+
			"in %d cast(s) (%d Magic XP); %d of %d spell(s) unlocked.",
		board["piecesEnchanted"], board["casts"],
		board["xpEarned"], board["spellsUnlocked"],
		board["spellsTotal"])
}

func registerEnchantScoreboard247(api *plugins.Api) {
	api.PersistAttribute(piecesAttr247, 0)
	api.PersistAttribute(castsAttr247, 0)
	api.PersistAttribute(xpEarnedAttr247, 0)
	api.PersistAttribute(lastSpellAttr247, "")
	api.PersistAttribute(lastItemAttr247, 0)
	api.PersistAttribute(lastProductAttr247, 0)
	api.RegisterCommand("enchant",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				enchantScoreboardLine247(event.Player))
			return true
		}, game.RightsNone, "Enchant Jewellery scoreboard")
	// enchant-jewellery:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("enchant-jewellery:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range enchantScoreboard247(p) {
				req[key] = value
			}
		})
}
