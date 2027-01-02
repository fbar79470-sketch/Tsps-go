package godwars

// Phase 239 gap fix: God Wars Dungeon scoreboard.
//
// Essence was wiped on climbing down into the dungeon and
// spent at the boss doors, and the four generals' kill
// counts lived only in their varps, with no scoreboard and
// no lifetime record of essence earned. ::godwars /
// godwars:scoreboard now report the standing, and every
// follower kill that grants essence counts into a
// persisted lifetime total (the admin ::essence command
// sets essence directly and counts nothing).

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const essenceEarnedAttr239 = "godwars:essence-earned"

// noteEssence239 records one essence granted by a follower
// kill in the lifetime total the entry reset and the boss
// doors cannot erase. No such counter existed before.
func noteEssence239(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(essenceEarnedAttr239,
		attrNumber(p.GetAttribute(essenceEarnedAttr239))+1)
}

// scoreboard239 is the scoreboard snapshot: lifetime
// essence earned, each faction's general kills and current
// essence, Zaros essence, the kill total and the essence a
// boss door needs. Read-only.
func scoreboard239(p *game.Player) map[string]any {
	board := map[string]any{
		"essenceEarned": 0, "totalKills": 0,
		"ancientEssence":      0,
		"doorEssenceRequired": essenceRequired,
	}
	for _, f := range factions {
		board[f.key+"Kills"] = 0
		board[f.key+"Essence"] = 0
	}
	if p == nil {
		return board
	}
	board["essenceEarned"] = attrNumber(
		p.GetAttribute(essenceEarnedAttr239))
	total := 0
	for _, f := range factions {
		kills := attrNumber(p.GetAttribute(killsAttribute(f.key)))
		board[f.key+"Kills"] = kills
		board[f.key+"Essence"] = getEssence(p, f)
		total += kills
	}
	board["totalKills"] = total
	board["ancientEssence"] = getEssence(p, ancientGod)
	return board
}

// scoreboardLine239 renders the scoreboard.
func scoreboardLine239(p *game.Player) string {
	board := scoreboard239(p)
	var parts []string
	for _, f := range factions {
		parts = append(parts, fmt.Sprintf("%s %d kill(s), %d essence",
			f.name, board[f.key+"Kills"], board[f.key+"Essence"]))
	}
	return fmt.Sprintf(
		"God Wars: %d general kill(s) total, %d essence "+
			"earned lifetime (boss doors need %d). %s. "+
			"Zaros essence: %d.",
		board["totalKills"], board["essenceEarned"],
		board["doorEssenceRequired"],
		strings.Join(parts, "; "), board["ancientEssence"])
}

func registerScoreboard239(api *plugins.Api) {
	api.PersistAttribute(essenceEarnedAttr239, 0)
	api.RegisterCommand("godwars",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine239(event.Player))
			return true
		}, game.RightsNone, "God Wars Dungeon scoreboard")
	// godwars:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("godwars:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range scoreboard239(p) {
				req[key] = value
			}
		})
}
