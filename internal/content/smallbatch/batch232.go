package smallbatch

// Phase 232 gap fixes: delver/forager Demonic Pacts, the
// Fishing Trawler scoreboard and the Shades of Mort'ton
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper pacts existed (Phases
//     223-231); ::league pact refused the rest, and the
//     gathering skills had no boost pact beside the
//     combat-adjacent stats. Delver (Mining) and forager
//     (Woodcutting) join them on the same landed-hit seam.
//   - Fishing Trawler tracked contribution points, the
//     at-sea flag and the banked dock-net reward with no
//     scoreboard, and a logout mid-voyage left the at-sea
//     flag and points set for the next session (sea
//     actions still paid out ashore). ::trawler /
//     fishing-trawler:scoreboard now report the standing
//     and logout ends the voyage, banking the catch share
//     exactly as the gangplank return does; the trawler
//     sea scene remains a named gap.
//   - Shades of Mort'ton tracked lit pyres with no
//     scoreboard, and catacomb chest loot was untracked.
//     ::shades / shades-of-mortton:scoreboard now report
//     pyres lit, chests opened and chest coins found (the
//     chest counters are persisted by the chest handler);
//     the catacombs scene remains a named gap.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Delver / forager pacts -------------------------------------------------

// pactDelver232 is the delver pact: Mining +1 per landed
// hit, capped like aegis/precision (Phase 228), so it tops
// current Mining up to at most max+5 and never lowers a
// higher boost.
func pactDelver232(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "delver", game.SkillMining)
}

// pactForager232 is the forager pact: Woodcutting +1 per
// landed hit.
func pactForager232(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "forager", game.SkillWoodcutting)
}

func registerLeaguePacts232(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactDelver232(event)
			pactForager232(event)
		})
}

// --- Fishing Trawler scoreboard ---------------------------------------------

// trawlerSharePoints232 is the contribution a voyage needs
// for a share of the catch (the trawler plugin's own
// gangplank-return minimum).
const trawlerSharePoints232 = 50

// trawlerFish232 is the fish count a banked dock-net
// reward pays out (the trawler plugin's own net table).
func trawlerFish232(reward int) int {
	if reward <= 0 {
		return 0
	}
	return 5 + reward/25
}

// trawlerScoreboard232 is the scoreboard snapshot: the
// asking player's contribution points and whether a voyage
// is running, whether the points already earn a catch
// share, the banked dock-net reward and the fish waiting
// in the net.
func trawlerScoreboard232(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "atSea": false, "shareEarned": false,
		"reward": 0, "fishInNet": 0,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, "fishing-trawler:points")
	reward := attrInt194(p, "fishing-trawler:reward")
	board["points"] = points
	board["atSea"] = attrBool194(p, "fishing-trawler:at-sea")
	board["shareEarned"] = points >= trawlerSharePoints232
	board["reward"] = reward
	board["fishInNet"] = trawlerFish232(reward)
	return board
}

// trawlerScoreboardLine232 renders the scoreboard.
func trawlerScoreboardLine232(p *game.Player) string {
	board := trawlerScoreboard232(p)
	line := fmt.Sprintf(
		"Fishing Trawler: %d fish waiting in the dock net.",
		board["fishInNet"])
	if atSea, _ := board["atSea"].(bool); atSea {
		share := "not yet a catch share"
		if earned, _ := board["shareEarned"].(bool); earned {
			share = "a catch share earned"
		}
		line += fmt.Sprintf(
			" At sea: %d contribution point(s), %s (%d needed).",
			board["points"], share, trawlerSharePoints232)
	}
	return line
}

// trawlerLogout232 ends a voyage on logout so no ghost
// at-sea flag or points survive the session; a voyage that
// earned its share banks the dock-net reward exactly as
// the gangplank return does, and an already-banked reward
// stands. True when a voyage was active.
func trawlerLogout232(p *game.Player) bool {
	if p == nil || !attrBool194(p, "fishing-trawler:at-sea") {
		return false
	}
	points := attrInt194(p, "fishing-trawler:points")
	p.SetAttribute("fishing-trawler:at-sea", false)
	p.SetAttribute("fishing-trawler:points", 0)
	if points >= trawlerSharePoints232 {
		p.SetAttribute("fishing-trawler:reward", points)
	}
	return true
}

func registerFishingTrawler232(api *plugins.Api) {
	api.RegisterCommand("trawler",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				trawlerScoreboardLine232(event.Player))
			return true
		}, game.RightsNone, "Fishing Trawler scoreboard")
	// fishing-trawler:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("fishing-trawler:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range trawlerScoreboard232(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			trawlerLogout232(event.Player)
		}
	})
}

// --- Shades of Mort'ton scoreboard ------------------------------------------

const (
	shadesChestsAttr232     = "shades-of-mortton:chests-opened"
	shadesChestCoinsAttr232 = "shades-of-mortton:chest-coins"
)

// shadesChestOpened232 records a catacomb chest opening:
// the chest count and the coins it paid.
func shadesChestOpened232(p *game.Player, coins int) {
	if p == nil {
		return
	}
	p.SetAttribute(shadesChestsAttr232,
		attrInt194(p, shadesChestsAttr232)+1)
	p.SetAttribute(shadesChestCoinsAttr232,
		attrInt194(p, shadesChestCoinsAttr232)+coins)
}

// shadesScoreboard232 is the scoreboard snapshot: the
// asking player's lit funeral pyres, catacomb chests
// opened and chest coins found.
func shadesScoreboard232(p *game.Player) map[string]any {
	board := map[string]any{
		"pyresLit": 0, "chestsOpened": 0, "chestCoins": 0,
	}
	if p == nil {
		return board
	}
	board["pyresLit"] = attrInt194(p,
		"shades-of-mortton:pyres-lit")
	board["chestsOpened"] = attrInt194(p, shadesChestsAttr232)
	board["chestCoins"] = attrInt194(p, shadesChestCoinsAttr232)
	return board
}

// shadesScoreboardLine232 renders the scoreboard for chat.
func shadesScoreboardLine232(p *game.Player) string {
	board := shadesScoreboard232(p)
	return fmt.Sprintf(
		"Shades of Mort'ton: %d funeral pyre(s) lit, "+
			"%d catacomb chest(s) opened for %d coin(s).",
		board["pyresLit"], board["chestsOpened"],
		board["chestCoins"])
}

func registerShades232(api *plugins.Api) {
	api.PersistAttribute(shadesChestsAttr232, 0)
	api.PersistAttribute(shadesChestCoinsAttr232, 0)
	api.RegisterCommand("shades",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				shadesScoreboardLine232(event.Player))
			return true
		}, game.RightsNone, "Shades of Mort'ton scoreboard")
	// shades-of-mortton:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("shades-of-mortton:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range shadesScoreboard232(p) {
				req[key] = value
			}
		})
}
