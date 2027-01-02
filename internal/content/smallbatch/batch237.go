package smallbatch

// Phase 237 gap fixes: pyre/fletcher Demonic Pacts and the
// Temple Trekking scoreboard (the Warriors' Guild
// scoreboard lands in its own package,
// warriorsguild/scoreboard237.go).
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager/angler/
//     trapper/pilferer/runesmith/alchemist/artisan/chef/
//     forger pacts existed (Phases 223-236); ::league pact
//     refused the rest, and Firemaking/Fletching had no
//     boost pact. Pyre (Firemaking) and fletcher
//     (Fletching) join them on the same landed-hit seam.
//     Farming/Construction still have none.
//   - Temple Trekking tracked trips, trek points and the
//     escorted follower with no scoreboard; finishing a
//     trek reset the points with no lifetime record, the
//     reward token's points were not persisted (a relog
//     before exchanging dropped the reward to the floor),
//     and starting a new escort never reset the persisted
//     points, so an abandoned trek's points ghosted into
//     the next one. ::trek / temple-trekking:scoreboard
//     now report the standing, finishing counts lifetime
//     points earned, token points persist, and a fresh
//     escort starts from zero points.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Pyre / fletcher pacts --------------------------------------------------

// pactPyre237 is the pyre pact: Firemaking +1 per landed
// hit, capped like aegis/precision (Phase 228), so it
// tops current Firemaking up to at most max+5 and never
// lowers a higher boost.
func pactPyre237(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "pyre", game.SkillFiremaking)
}

// pactFletcher237 is the fletcher pact: Fletching +1 per
// landed hit.
func pactFletcher237(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "fletcher", game.SkillFletching)
}

func registerLeaguePacts237(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactPyre237(event)
			pactFletcher237(event)
		})
}

// --- Temple Trekking scoreboard ---------------------------------------------

const trekPointsEarnedAttr237 = "temple-trekking:points-earned"

// trekPointsEarned237 records finishing a trek: points
// more lifetime trek points earned, a total the per-trek
// reset cannot erase. No such counter existed before.
func trekPointsEarned237(p *game.Player, points int) {
	if p == nil || points <= 0 {
		return
	}
	p.SetAttribute(trekPointsEarnedAttr237,
		attrInt194(p, trekPointsEarnedAttr237)+points)
}

// trekScoreboard237 is the scoreboard snapshot: the
// asking player's trips completed, lifetime points
// earned, and the escort in progress (follower,
// difficulty, events cleared, points banked this trek)
// plus the unexchanged reward token's points.
func trekScoreboard237(p *game.Player) map[string]any {
	board := map[string]any{
		"trips": 0, "pointsEarned": 0, "escorting": false,
		"follower": "", "difficulty": "", "events": 0,
		"points": 0, "tokenPoints": 0,
	}
	if p == nil {
		return board
	}
	board["trips"] = attrInt194(p, "temple-trekking:trips")
	board["pointsEarned"] = attrInt194(p,
		trekPointsEarnedAttr237)
	if follower, _ := p.GetAttribute(
		"temple-trekking:follower").(string); follower != "" {
		board["escorting"] = true
		board["follower"] = follower
	}
	if difficulty, _ := p.GetAttribute(
		"temple-trekking:difficulty").(string); difficulty != "" {
		board["difficulty"] = difficulty
	}
	board["events"] = attrInt194(p, "temple-trekking:events")
	board["points"] = attrInt194(p, "temple-trekking:points")
	board["tokenPoints"] = attrInt194(p,
		"temple-trekking:token-points")
	return board
}

// trekScoreboardLine237 renders the scoreboard.
func trekScoreboardLine237(p *game.Player) string {
	board := trekScoreboard237(p)
	line := fmt.Sprintf(
		"Temple Trekking: %d trip(s), %d trek point(s) "+
			"earned lifetime.",
		board["trips"], board["pointsEarned"])
	if escorting, _ := board["escorting"].(bool); escorting {
		line += fmt.Sprintf(
			" Escorting %s (%s): %d event(s), %d point(s).",
			board["follower"], board["difficulty"],
			board["events"], board["points"])
	}
	if token, _ := board["tokenPoints"].(int); token > 0 {
		line += fmt.Sprintf(
			" Reward token worth %d point(s) unexchanged.",
			token)
	}
	return line
}

func registerTrek237(api *plugins.Api) {
	api.PersistAttribute(trekPointsEarnedAttr237, 0)
	// The reward token's points survive a relog now;
	// before, exchanging after logging back in paid the
	// floor reward whatever the trek had earned.
	api.PersistAttribute("temple-trekking:token-points", 0)
	api.RegisterCommand("trek",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				trekScoreboardLine237(event.Player))
			return true
		}, game.RightsNone, "Temple Trekking scoreboard")
	// temple-trekking:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("temple-trekking:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range trekScoreboard237(p) {
				req[key] = value
			}
		})
}
