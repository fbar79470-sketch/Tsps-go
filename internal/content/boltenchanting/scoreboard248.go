package boltenchanting

// Phase 248 gap fix: Bolt Enchanting scoreboard.
//
// Bolts enchanted were visible only as the product in the
// inventory; casts, bolts and Magic XP earned left no
// record, and gem unlocks were spellbook/menu-only.
// ::bolts / bolt-enchanting:scoreboard now report the
// standing anywhere; a successful cast counts its bolts
// and granted XP into persisted lifetime totals (a refused
// cast counts nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime bolt-enchanting totals (Phase 248).
const (
	boltsAttr248      = "bolt-enchanting:bolts-enchanted"
	castsAttr248      = "bolt-enchanting:casts"
	xpEarnedAttr248   = "bolt-enchanting:xp-earned"
	lastGemAttr248    = "bolt-enchanting:last-gem"
	lastInputAttr248  = "bolt-enchanting:last-input-id"
	lastOutputAttr248 = "bolt-enchanting:last-output-id"
)

func attr248(p *game.Player, key string) int {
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

func attrString248(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

// boltScoreboard248 is the scoreboard snapshot: lifetime
// bolts/casts/XP, last enchant, gems unlocked of ten with
// the next gem/level, and enchantable/enchanted bolts and
// cosmic runes held. Read-only.
func (b *bolter) boltScoreboard248(p *game.Player) map[string]any {
	board := map[string]any{
		"boltsEnchanted": 0, "casts": 0, "xpEarned": 0,
		"lastGem": "", "lastInputID": 0, "lastOutputID": 0,
		"magicLevel": 0, "gemsUnlocked": 0,
		"gemsTotal": len(gemRows), "recipesTotal": len(boltRecipes),
		"nextGem": "", "nextGemLevel": 0,
		"enchantableHeld": 0, "enchantedHeld": 0,
		"cosmicRunesHeld": 0,
		"enchanting":      false, "setsRemaining": 0,
	}
	if p == nil {
		return board
	}
	board["boltsEnchanted"] = attr248(p, boltsAttr248)
	board["casts"] = attr248(p, castsAttr248)
	board["xpEarned"] = attr248(p, xpEarnedAttr248)
	board["lastGem"] = attrString248(p, lastGemAttr248)
	board["lastInputID"] = attr248(p, lastInputAttr248)
	board["lastOutputID"] = attr248(p, lastOutputAttr248)
	magic := 0
	if skills := p.Skills(); skills != nil {
		magic = skills.CurrentLevel(game.SkillMagic)
	}
	board["magicLevel"] = magic
	unlocked := 0
	for i := range gemRows {
		if gemRows[i].level <= magic {
			unlocked++
		} else if board["nextGem"] == "" {
			board["nextGem"] = gemRows[i].gem
			board["nextGemLevel"] = gemRows[i].level
		}
	}
	board["gemsUnlocked"] = unlocked
	enchantable, enchanted := 0, 0
	if inv := p.Inventory(); inv != nil {
		for _, recipe := range boltRecipes {
			enchantable += inv.GetAmount(recipe.inputID)
			enchanted += inv.GetAmount(recipe.outputID)
		}
		board["cosmicRunesHeld"] = inv.GetAmount(runeCosmic)
	}
	board["enchantableHeld"] = enchantable
	board["enchantedHeld"] = enchanted
	if session := b.sessionFor(p); session != nil {
		board["enchanting"] = true
		board["setsRemaining"] = session.remaining
	}
	return board
}

// boltScoreboardLine248 renders the scoreboard.
func (b *bolter) boltScoreboardLine248(p *game.Player) string {
	board := b.boltScoreboard248(p)
	return fmt.Sprintf(
		"Bolt Enchanting: %d bolt(s) enchanted lifetime "+
			"in %d cast(s); %d of %d gem(s) unlocked.",
		board["boltsEnchanted"], board["casts"],
		board["gemsUnlocked"], board["gemsTotal"])
}

func (b *bolter) registerBoltScoreboard248(api *plugins.Api) {
	api.PersistAttribute(boltsAttr248, 0)
	api.PersistAttribute(castsAttr248, 0)
	api.PersistAttribute(xpEarnedAttr248, 0)
	api.PersistAttribute(lastGemAttr248, "")
	api.PersistAttribute(lastInputAttr248, 0)
	api.PersistAttribute(lastOutputAttr248, 0)
	api.RegisterCommand("bolts",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				b.boltScoreboardLine248(event.Player))
			return true
		}, game.RightsNone, "Bolt Enchanting scoreboard")
	// bolt-enchanting:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("bolt-enchanting:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range b.boltScoreboard248(p) {
				req[key] = value
			}
		})
}
