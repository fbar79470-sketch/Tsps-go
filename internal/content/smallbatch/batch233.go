package smallbatch

// Phase 233 gap fixes: angler/trapper Demonic Pacts, the
// Wintertodt scoreboard and the Guardians of the Rift
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager pacts existed
//     (Phases 223-232); ::league pact refused the rest, and
//     Fishing/Hunter had no boost pact beside Mining and
//     Woodcutting. Angler (Fishing) and trapper (Hunter)
//     join them on the same landed-hit seam.
//   - Wintertodt tracked points, kills, warmth and the
//     inside flag with no scoreboard beyond a points/kills
//     line, and a logout inside left the inside flag,
//     warmth and cold ticks set for the next session (the
//     cold kept biting ashore). ::wintertodt /
//     wintertodt:scoreboard now report the standing and
//     logout ends the round like leaving through the
//     doors; the arena scene remains a named gap.
//   - Guardians of the Rift tracked points and a games
//     counter that nothing ever incremented, with no
//     scoreboard, and a logout inside left the inside flag
//     set (abyssal kills outside still paid points).
//     ::gotr / guardians-of-the-rift:scoreboard now report
//     the standing, entering counts a game and logout
//     clears the inside flag; the Temple of the Eye scene
//     remains a named gap.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Angler / trapper pacts -------------------------------------------------

// pactAngler233 is the angler pact: Fishing +1 per landed
// hit, capped like aegis/precision (Phase 228), so it tops
// current Fishing up to at most max+5 and never lowers a
// higher boost.
func pactAngler233(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "angler", game.SkillFishing)
}

// pactTrapper233 is the trapper pact: Hunter +1 per landed
// hit.
func pactTrapper233(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "trapper", game.SkillHunter)
}

func registerLeaguePacts233(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactAngler233(event)
			pactTrapper233(event)
		})
}

// --- Wintertodt scoreboard --------------------------------------------------

// wintertodtPointsToCrate233 is the points still needed
// for the next supply crate at the current points (the
// wintertodt plugin's own crate table: 500 points a
// crate).
func wintertodtPointsToCrate233(points int) int {
	if points < 500 {
		return 500 - points
	}
	return 500 - (points-500)%500
}

// wintertodtScoreboard233 is the scoreboard snapshot: the
// asking player's points, subdues, whether a round is
// running, current warmth, crates the points would pay
// on a subdue and points to the next crate.
func wintertodtScoreboard233(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "kills": 0, "inside": false,
		"warmth": 0, "crates": 0, "pointsToCrate": 500,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, wintertodtPointsAttr199)
	board["points"] = points
	board["kills"] = attrInt194(p, "wintertodt:kills")
	board["inside"] = attrBool194(p, "wintertodt:inside")
	board["warmth"] = attrInt194(p, wintertodtWarmthAttr217)
	board["crates"] = wintertodtCrates199(points)
	board["pointsToCrate"] = wintertodtPointsToCrate233(points)
	return board
}

// wintertodtScoreboardLine233 renders the scoreboard.
func wintertodtScoreboardLine233(p *game.Player) string {
	board := wintertodtScoreboard233(p)
	line := fmt.Sprintf(
		"Wintertodt: %d point(s), %d subdue(s), "+
			"%d supply crate(s) banked at these points "+
			"(%d point(s) to the next).",
		board["points"], board["kills"], board["crates"],
		board["pointsToCrate"])
	if inside, _ := board["inside"].(bool); inside {
		line += fmt.Sprintf(" Inside: warmth %d/%d.",
			board["warmth"], wintertodtMaxWarmth217)
	}
	return line
}

// wintertodtLogout233 ends a round on logout so no ghost
// inside flag, warmth or cold ticks survive the session,
// exactly as leaving through the Doors of Dinh does;
// points and kills stand. True when a round was active.
func wintertodtLogout233(p *game.Player) bool {
	if p == nil || !attrBool194(p, "wintertodt:inside") {
		return false
	}
	p.SetAttribute("wintertodt:inside", false)
	p.SetAttribute(wintertodtWarmthAttr217, 0)
	p.SetAttribute(wintertodtTicksAttr217, 0)
	return true
}

func registerWintertodt233(api *plugins.Api) {
	// wintertodt:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("wintertodt:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range wintertodtScoreboard233(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			wintertodtLogout233(event.Player)
		}
	})
}

// --- Guardians of the Rift scoreboard ---------------------------------------

const gotrGamesAttr233 = "guardians-of-the-rift:games"

// gotrSearchCost233 is the points one rift search costs
// (the Guardians plugin's own search price).
const gotrSearchCost233 = 100

// gotrEntered233 records entering the Temple of the Eye:
// the inside flag and one more game joined. The games
// counter was persisted but never incremented.
func gotrEntered233(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute("guardians-of-the-rift:inside", true)
	p.SetAttribute(gotrGamesAttr233,
		attrInt194(p, gotrGamesAttr233)+1)
}

// gotrAmuletObtained233 reports the obtained-Amulet-of-
// the-Eye flag from either the settings map or the plain
// attribute (the reclaim check's own sources).
func gotrAmuletObtained233(p *game.Player) bool {
	if p == nil {
		return false
	}
	settings, _ := p.GetAttribute(gotrSettingsAttr199).(map[string]any)
	if settings != nil &&
		attrNumber(settings["gotr_amulet_of_the_eye_obtained"]) == 1 {
		return true
	}
	return attrBool194(p, "guardians-of-the-rift:amulet-obtained")
}

// gotrScoreboard233 is the scoreboard snapshot: the asking
// player's points, games joined, whether they are inside,
// searches the points afford and the amulet flags.
func gotrScoreboard233(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "games": 0, "inside": false,
		"searchesAffordable": 0, "amuletObtained": false,
		"ownsAmulet": false,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, gotrPointsAttr199)
	board["points"] = points
	board["games"] = attrInt194(p, gotrGamesAttr233)
	board["inside"] = attrBool194(p, "guardians-of-the-rift:inside")
	if points > 0 {
		board["searchesAffordable"] = points / gotrSearchCost233
	}
	board["amuletObtained"] = gotrAmuletObtained233(p)
	board["ownsAmulet"] = gotrOwnsAmulet199(p)
	return board
}

// gotrScoreboardLine233 renders the scoreboard for chat.
func gotrScoreboardLine233(p *game.Player) string {
	board := gotrScoreboard233(p)
	line := fmt.Sprintf(
		"Guardians of the Rift: %d point(s), %d game(s) "+
			"joined, %d search(es) affordable "+
			"(::gotr search spends %d).",
		board["points"], board["games"],
		board["searchesAffordable"], gotrSearchCost233)
	if inside, _ := board["inside"].(bool); inside {
		line += " Inside the Temple of the Eye."
	}
	return line
}

// gotrLogout233 clears the inside flag on logout so
// abyssal kills outside stop paying points next session;
// points and games stand. True when inside.
func gotrLogout233(p *game.Player) bool {
	if p == nil || !attrBool194(p, "guardians-of-the-rift:inside") {
		return false
	}
	p.SetAttribute("guardians-of-the-rift:inside", false)
	return true
}

func registerGotr233(api *plugins.Api) {
	// guardians-of-the-rift:scoreboard {player, ...}:
	// fills the snapshot fields into the request map.
	api.OnCustomEvent("guardians-of-the-rift:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range gotrScoreboard233(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			gotrLogout233(event.Player)
		}
	})
}
