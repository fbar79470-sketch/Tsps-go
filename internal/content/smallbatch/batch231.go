package smallbatch

// Phase 231 gap fixes: vitality/reaper Demonic Pacts, the
// Tempoross scoreboard and the Nightmare Zone scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance pacts existed (Phases 223-230); ::league
//     pact refused the rest, and Hitpoints/Slayer had no
//     boost pact beside the other combat-adjacent stats.
//     Vitality (Hitpoints) and reaper (Slayer) join them
//     on the same landed-hit seam.
//   - Tempoross tracked in-game points/energy and banked
//     permits/subdued count with no scoreboard, and a
//     logout mid-game left the in-game flag, points and
//     drained energy set for the next session. ::tempoross
//     / tempoross:scoreboard now report the standing and
//     logout ends the game; the cove scene remains a
//     named gap.
//   - Nightmare Zone tracked points/coffer and the dream
//     mode/kills with no scoreboard outside Dominic's
//     dialogue, waking left the dream-kill count stale,
//     and a logout mid-dream left the dream set for the
//     next session. ::nmz / nightmare-zone:scoreboard now
//     report the standing, waking and logout clear the
//     dream; the dream arena scene remains a named gap.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Vitality / reaper pacts ------------------------------------------------

// pactVitality231 is the vitality pact: Hitpoints +1 per
// landed hit, capped like aegis/precision (Phase 228), so
// it tops current Hitpoints up to at most max+5 and never
// lowers a higher boost.
func pactVitality231(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "vitality", game.SkillHitpoints)
}

// pactReaper231 is the reaper pact: Slayer +1 per landed
// hit.
func pactReaper231(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "reaper", game.SkillSlayer)
}

func registerLeaguePacts231(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactVitality231(event)
			pactReaper231(event)
		})
}

// --- Tempoross scoreboard ---------------------------------------------------

// temporossPermits231 is the permits a subdue pays for a
// points total (the Tempoross plugin's own table: one per
// 2,000 points, at least one).
func temporossPermits231(points int) int {
	if permits := points / 2000; permits > 1 {
		return permits
	}
	return 1
}

// temporossScoreboard231 is the scoreboard snapshot: the
// asking player's in-game points and Tempoross energy
// left, whether a game is running, banked reward permits,
// times subdued and the permits a subdue right now would
// pay (0 when no game is running).
func temporossScoreboard231(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "energy": 100, "inGame": false,
		"permits": 0, "subdued": 0, "permitsAtSubdue": 0,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, "tempoross:points")
	inGame := attrBool194(p, "tempoross:in-game")
	board["points"] = points
	board["inGame"] = inGame
	if inGame {
		board["energy"] = attrInt194(p, "tempoross:energy")
		board["permitsAtSubdue"] = temporossPermits231(points)
	}
	board["permits"] = attrInt194(p, "tempoross:permits")
	board["subdued"] = attrInt194(p, "tempoross:subdued")
	return board
}

// temporossScoreboardLine231 renders the scoreboard.
func temporossScoreboardLine231(p *game.Player) string {
	board := temporossScoreboard231(p)
	line := fmt.Sprintf(
		"Tempoross: subdued %d time(s), %d reward permit(s) banked.",
		board["subdued"], board["permits"])
	if inGame, _ := board["inGame"].(bool); inGame {
		line += fmt.Sprintf(
			" In game: %d point(s), energy %d%%, a subdue now pays %d permit(s).",
			board["points"], board["energy"],
			board["permitsAtSubdue"])
	}
	return line
}

// temporossLogout231 ends a game on logout so no ghost
// in-game flag, points or drained energy survives the
// session; banked permits and the subdued count stand.
// True when a game was active.
func temporossLogout231(p *game.Player) bool {
	if p == nil || !attrBool194(p, "tempoross:in-game") {
		return false
	}
	p.SetAttribute("tempoross:in-game", false)
	p.SetAttribute("tempoross:points", 0)
	p.SetAttribute("tempoross:energy", 100)
	return true
}

func registerTempoross231(api *plugins.Api) {
	api.RegisterCommand("tempoross",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				temporossScoreboardLine231(event.Player))
			return true
		}, game.RightsNone, "Tempoross scoreboard")
	// tempoross:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("tempoross:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range temporossScoreboard231(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			temporossLogout231(event.Player)
		}
	})
}

// --- Nightmare Zone scoreboard ----------------------------------------------

// nmzScoreboard231 is the scoreboard snapshot: the asking
// player's banked points, coffer coins, current dream
// mode ("" when awake) and its kill count, and how many
// headline imbues the banked points could pay for.
func nmzScoreboard231(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "coffer": 0, "dream": "",
		"inDream": false, "dreamKills": 0,
		"imbuesAffordable": 0,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, "nightmare-zone:points")
	dream, _ := p.GetAttribute("nightmare-zone:dream").(string)
	affordable := 0
	for _, imbue := range nmzImbues198 {
		if points >= imbue.price {
			affordable++
		}
	}
	board["points"] = points
	board["coffer"] = attrInt194(p, "nightmare-zone:coffer")
	board["dream"] = dream
	board["inDream"] = dream != ""
	if dream != "" {
		board["dreamKills"] = attrInt194(p,
			"nightmare-zone:dream-kills")
	}
	board["imbuesAffordable"] = affordable
	return board
}

// nmzScoreboardLine231 renders the scoreboard for chat.
func nmzScoreboardLine231(p *game.Player) string {
	board := nmzScoreboard231(p)
	line := fmt.Sprintf(
		"Nightmare Zone: %d point(s), %d coin(s) in the coffer, %d imbue(s) affordable.",
		board["points"], board["coffer"],
		board["imbuesAffordable"])
	if inDream, _ := board["inDream"].(bool); inDream {
		line += fmt.Sprintf(" Dreaming (%s): %d kill(s).",
			board["dream"], board["dreamKills"])
	}
	return line
}

// nmzLogout231 ends a dream on logout so no ghost dream
// or stale kill count survives the session; banked points
// and the coffer stand. True when a dream was active.
func nmzLogout231(p *game.Player) bool {
	if p == nil {
		return false
	}
	if dream, _ := p.GetAttribute(
		"nightmare-zone:dream").(string); dream == "" {
		return false
	}
	p.SetAttribute("nightmare-zone:dream", "")
	p.SetAttribute("nightmare-zone:dream-kills", 0)
	return true
}

func registerNightmareZone231(api *plugins.Api) {
	api.RegisterCommand("nmz",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				nmzScoreboardLine231(event.Player))
			return true
		}, game.RightsNone, "Nightmare Zone scoreboard")
	// nightmare-zone:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("nightmare-zone:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range nmzScoreboard231(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			nmzLogout231(event.Player)
		}
	})
}
