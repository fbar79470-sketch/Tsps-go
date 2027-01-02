package smallbatch

// Phase 234 gap fixes: pilferer/runesmith Demonic Pacts,
// the Rogues' Den scoreboard and the Hallowed Sepulchre
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager/angler/
//     trapper pacts existed (Phases 223-233); ::league pact
//     refused the rest, and Thieving/Runecrafting had no
//     boost pact. Pilferer (Thieving) and runesmith
//     (Runecrafting) join them on the same landed-hit seam.
//   - Rogues' Den tracked the outfit-piece mask, the
//     persisted in-maze flag and lobby-safe cracks with no
//     scoreboard and no maze-completion counter, and a
//     logout mid-maze left the in-maze flag set (the wall
//     safe could be cracked next session without a run).
//     ::rogues / rogues-den:scoreboard now report the
//     standing, cracking the wall safe counts a completion
//     and logout clears the flag; the maze scene remains a
//     named gap.
//   - Hallowed Sepulchre tracked marks, completions and
//     the current floor with no scoreboard beyond a marks
//     line, and a logout mid-run left the floor set
//     (coffins outside still paid marks next session).
//     ::sepulchre / hallowed-sepulchre:scoreboard now
//     report the standing and logout clears the floor;
//     the floor scenes remain a named gap.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Pilferer / runesmith pacts ---------------------------------------------

// pactPilferer234 is the pilferer pact: Thieving +1 per
// landed hit, capped like aegis/precision (Phase 228), so
// it tops current Thieving up to at most max+5 and never
// lowers a higher boost.
func pactPilferer234(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "pilferer", game.SkillThieving)
}

// pactRunesmith234 is the runesmith pact: Runecrafting +1
// per landed hit.
func pactRunesmith234(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "runesmith",
		game.SkillRunecrafting)
}

func registerLeaguePacts234(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactPilferer234(event)
			pactRunesmith234(event)
		})
}

// --- Rogues' Den scoreboard -------------------------------------------------

const roguesCompletionsAttr234 = "rogues-den:maze-completions"

// roguesMazeCompleted234 records cracking the wall safe:
// the in-maze flag clears and one more completion counts.
// No completion counter existed before.
func roguesMazeCompleted234(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute("rogues-den:in-maze", false)
	p.SetAttribute(roguesCompletionsAttr234,
		attrInt194(p, roguesCompletionsAttr234)+1)
}

// roguesScoreboard234 is the scoreboard snapshot: the
// asking player's outfit pieces owned, the next piece a
// crate would give, whether the outfit is complete,
// whether a maze run is active, maze completions and
// lobby-safe cracks.
func roguesScoreboard234(p *game.Player) map[string]any {
	board := map[string]any{
		"piecesOwned": 0, "nextPiece": "", "fullOutfit": false,
		"inMaze": false, "completions": 0,
		"lobbySafeCracked": 0,
	}
	if p == nil {
		return board
	}
	mask := attrInt194(p, "rogues-den:pieces")
	owned := 0
	for _, piece := range roguePieces196 {
		if mask&piece.bit != 0 {
			owned++
		}
	}
	board["piecesOwned"] = owned
	if next := rogueNextPiece196(mask); next >= 0 {
		board["nextPiece"] = strings.ToLower(
			roguePieces196[next].label)
	} else {
		board["fullOutfit"] = true
	}
	board["inMaze"] = attrBool194(p, "rogues-den:in-maze")
	board["completions"] = attrInt194(p,
		roguesCompletionsAttr234)
	board["lobbySafeCracked"] = attrInt194(p,
		"rogues-den:lobby-safe-cracked")
	return board
}

// roguesScoreboardLine234 renders the scoreboard.
func roguesScoreboardLine234(p *game.Player) string {
	board := roguesScoreboard234(p)
	line := fmt.Sprintf(
		"Rogues' Den: %d maze completion(s), %d/%d rogue "+
			"outfit piece(s), %d lobby safe crack(s).",
		board["completions"], board["piecesOwned"],
		len(roguePieces196), board["lobbySafeCracked"])
	if full, _ := board["fullOutfit"].(bool); full {
		line += " Full outfit owned."
	} else {
		line += fmt.Sprintf(" Next crate piece: %s.",
			board["nextPiece"])
	}
	if inMaze, _ := board["inMaze"].(bool); inMaze {
		line += " In the maze."
	}
	return line
}

// roguesLogout234 ends a maze run on logout so no ghost
// in-maze flag survives the session (the wall safe needs
// a fresh run); pieces and counters stand. True when a
// run was active.
func roguesLogout234(p *game.Player) bool {
	if p == nil || !attrBool194(p, "rogues-den:in-maze") {
		return false
	}
	p.SetAttribute("rogues-den:in-maze", false)
	return true
}

func registerRogues234(api *plugins.Api) {
	api.PersistAttribute(roguesCompletionsAttr234, 0)
	api.RegisterCommand("rogues",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				roguesScoreboardLine234(event.Player))
			return true
		}, game.RightsNone, "Rogues' Den scoreboard")
	// rogues-den:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("rogues-den:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range roguesScoreboard234(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			roguesLogout234(event.Player)
		}
	})
}

// --- Hallowed Sepulchre scoreboard ------------------------------------------

// sepulchreScoreboard234 is the scoreboard snapshot: the
// asking player's marks, completions, current floor
// (0 outside a run), whether a run is active, the highest
// floor their Agility unlocks and the Agility the next
// floor needs (0 when every floor is unlocked).
func sepulchreScoreboard234(p *game.Player) map[string]any {
	board := map[string]any{
		"marks": 0, "completions": 0, "floor": 0,
		"inRun": false, "highestFloorUnlocked": 0,
		"nextFloorAgility": hallowedFloors197[0].agility,
	}
	if p == nil {
		return board
	}
	board["marks"] = attrInt194(p, "hallowed-sepulchre:marks")
	board["completions"] = attrInt194(p,
		"hallowed-sepulchre:completions")
	floor := attrInt194(p, "hallowed-sepulchre:floor")
	if floor < 0 || floor > len(hallowedFloors197) {
		floor = 0
	}
	board["floor"] = floor
	board["inRun"] = floor > 0
	unlocked := hallowedFloorFor197(
		skillLevel194(p, game.SkillAgility))
	board["highestFloorUnlocked"] = unlocked
	if unlocked >= len(hallowedFloors197) {
		board["nextFloorAgility"] = 0
	} else {
		board["nextFloorAgility"] =
			hallowedFloors197[unlocked].agility
	}
	return board
}

// sepulchreScoreboardLine234 renders the scoreboard.
func sepulchreScoreboardLine234(p *game.Player) string {
	board := sepulchreScoreboard234(p)
	line := fmt.Sprintf(
		"Hallowed Sepulchre: %d Hallowed mark(s), "+
			"%d completion(s), floor %d unlocked.",
		board["marks"], board["completions"],
		board["highestFloorUnlocked"])
	if next, _ := board["nextFloorAgility"].(int); next > 0 {
		line += fmt.Sprintf(" Next floor needs %d Agility.",
			next)
	}
	if inRun, _ := board["inRun"].(bool); inRun {
		line += fmt.Sprintf(" On floor %d.", board["floor"])
	}
	return line
}

// sepulchreLogout234 ends a run on logout so no ghost
// floor survives the session (coffins outside stop paying
// marks); marks and completions stand. True when a run
// was active.
func sepulchreLogout234(p *game.Player) bool {
	if p == nil ||
		attrInt194(p, "hallowed-sepulchre:floor") == 0 {
		return false
	}
	p.SetAttribute("hallowed-sepulchre:floor", 0)
	return true
}

func registerSepulchre234(api *plugins.Api) {
	api.RegisterCommand("sepulchre",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				sepulchreScoreboardLine234(event.Player))
			return true
		}, game.RightsNone, "Hallowed Sepulchre scoreboard")
	// hallowed-sepulchre:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("hallowed-sepulchre:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range sepulchreScoreboard234(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			sepulchreLogout234(event.Player)
		}
	})
}
