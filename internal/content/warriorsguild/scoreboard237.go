package warriorsguild

// Phase 237 gap fix: Warriors' Guild scoreboard.
//
// The token ledger, keg ledger, defender tier and
// basement unlock were tracked with no scoreboard, and
// claiming tokens zeroed the ledger with no lifetime
// record of earning them. ::warriors /
// warriors-guild:scoreboard now report the standing, and
// crediting tokens counts a lifetime tokens-earned total
// (the amount actually credited, multiplier included).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const tokensEarnedAttr237 = "warriors-guild:tokens-earned"

// noteTokensEarned237 records a token credit: amount more
// lifetime tokens earned, a total claiming cannot erase.
// No such counter existed before.
func noteTokensEarned237(p *game.Player, amount int) {
	if p == nil || amount <= 0 {
		return
	}
	p.SetAttribute(tokensEarnedAttr237,
		attrInt(p, tokensEarnedAttr237)+amount)
}

// defenderName237 names a defender tier: "" for none,
// the metal for bronze..rune, "dragon" at the top.
func defenderName237(tier int) string {
	switch {
	case tier < 0:
		return ""
	case tier < len(defenderMetals):
		return defenderMetals[tier]
	default:
		return "dragon"
	}
}

// scoreboard237 is the scoreboard snapshot: tokens held
// in the staff ledger and carried, lifetime tokens
// earned, unclaimed keg tokens, the best defender tier
// earned and the next one up, basement standing, and how
// many more carried tokens cyclopes entry needs.
func scoreboard237(p *game.Player) map[string]any {
	board := map[string]any{
		"tokensLedger": 0, "tokensCarried": 0,
		"tokensEarned": 0, "kegTokens": 0,
		"defenderTier": -1, "defender": "",
		"nextDefender": "bronze", "basementUnlocked": false,
		"entryTokensNeeded": entryTokens,
	}
	if p == nil {
		return board
	}
	board["tokensLedger"] = ledger(p)
	carried := tokensCarried(p)
	board["tokensCarried"] = carried
	board["tokensEarned"] = attrInt(p, tokensEarnedAttr237)
	board["kegTokens"] = attrInt(p, kegLedgerAttr)
	tier := earnedTier(p)
	board["defenderTier"] = tier
	board["defender"] = defenderName237(tier)
	board["nextDefender"] = defenderName237(tier + 1)
	if tier >= dragonTier {
		board["nextDefender"] = ""
	}
	board["basementUnlocked"] = basementUnlocked(p)
	if carried >= entryTokens {
		board["entryTokensNeeded"] = 0
	} else {
		board["entryTokensNeeded"] = entryTokens - carried
	}
	return board
}

// scoreboardLine237 renders the scoreboard.
func scoreboardLine237(p *game.Player) string {
	board := scoreboard237(p)
	line := fmt.Sprintf(
		"Warriors' Guild: %d token(s) with the staff, %d "+
			"carried (%d earned lifetime).",
		board["tokensLedger"], board["tokensCarried"],
		board["tokensEarned"])
	if keg, _ := board["kegTokens"].(int); keg > 0 {
		line += fmt.Sprintf(" %d keg token(s) unclaimed.", keg)
	}
	if defender, _ := board["defender"].(string); defender != "" {
		line += fmt.Sprintf(" Best defender: %s.", defender)
	}
	if next, _ := board["nextDefender"].(string); next != "" {
		line += fmt.Sprintf(" Next defender: %s.", next)
	}
	if needed, _ := board["entryTokensNeeded"].(int); needed > 0 {
		line += fmt.Sprintf(
			" Cyclopes entry needs %d more token(s).", needed)
	} else {
		line += " Cyclopes entry covered."
	}
	return line
}

func (g *guild) registerScoreboard237(api *plugins.Api) {
	api.PersistAttribute(tokensEarnedAttr237, 0)
	api.RegisterCommand("warriors",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine237(event.Player))
			return true
		}, game.RightsNone, "Warriors' Guild scoreboard")
	// warriors-guild:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("warriors-guild:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range scoreboard237(p) {
				req[key] = value
			}
		})
}
