package smallbatch

// Phase 230 gap fixes: devotion/endurance Demonic Pacts,
// the Pyramid Plunder scoreboard and the Volcanic Mine
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery pacts existed
//     (Phases 223-229); ::league pact refused the rest, and
//     Prayer/Agility had no boost pact beside the five
//     combat stats. Devotion (Prayer) and endurance
//     (Agility) join them on the same landed-hit seam.
//   - Pyramid Plunder tracked run room/plays/grand gold
//     chests with no scoreboard, and a logout mid-run left
//     the persisted run room set for the next session.
//     ::pyramid / pyramid-plunder:scoreboard now report
//     the standing and logout clears the run; the
//     timed-room scene remains a named gap.
//   - Volcanic Mine tracked banked points/throws/larger
//     vessel with no scoreboard; the in-mine session lived
//     in a plugin closure (unreportable) and a logout
//     inside left a ghost session entry. The session
//     registry is package-level now, ::volcanic /
//     volcanic-mine:scoreboard report banked and in-mine
//     standing, and logout banks the session points; the
//     vent/boulder scene remains a named gap.

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Devotion / endurance pacts ---------------------------------------------

// pactDevotion230 is the devotion pact: Prayer +1 per
// landed hit, capped like aegis/precision (Phase 228).
func pactDevotion230(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "devotion", game.SkillPrayer)
}

// pactEndurance230 is the endurance pact: Agility +1 per
// landed hit.
func pactEndurance230(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "endurance", game.SkillAgility)
}

func registerLeaguePacts230(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactDevotion230(event)
			pactEndurance230(event)
		})
}

// --- Pyramid Plunder scoreboard ---------------------------------------------

// pyramidScoreboard230 is the scoreboard snapshot: the
// asking player's current run room (0 when not in a run),
// plays, grand gold chests searched, the deepest room
// their Thieving opens and the level the next room needs
// (0 when every room is open).
func pyramidScoreboard230(p *game.Player) map[string]any {
	board := map[string]any{
		"room": 0, "inRun": false, "played": 0,
		"grandGoldChests": 0, "deepestRoom": 0,
		"nextRoomLevel": pyramidRooms196[0].level,
	}
	if p == nil {
		return board
	}
	room := attrInt194(p, "pyramid-plunder:run")
	if room < 0 {
		room = 0
	}
	if room > len(pyramidRooms196) {
		room = len(pyramidRooms196)
	}
	deepest := pyramidRoomFor196(
		skillLevel194(p, game.SkillThieving))
	board["room"] = room
	board["inRun"] = room > 0
	board["played"] = attrInt194(p, "pyramid-plunder:played")
	board["grandGoldChests"] = attrInt194(p,
		"pyramid-plunder:grand-gold-chests")
	board["deepestRoom"] = deepest
	if deepest >= len(pyramidRooms196) {
		board["nextRoomLevel"] = 0
	} else {
		board["nextRoomLevel"] = pyramidRooms196[deepest].level
	}
	return board
}

// pyramidScoreboardLine230 renders the scoreboard for chat.
func pyramidScoreboardLine230(p *game.Player) string {
	board := pyramidScoreboard230(p)
	line := fmt.Sprintf(
		"Pyramid Plunder: %d run(s), %d grand gold chest(s), deepest room %d of %d.",
		board["played"], board["grandGoldChests"],
		board["deepestRoom"], len(pyramidRooms196))
	if inRun, _ := board["inRun"].(bool); inRun {
		line += fmt.Sprintf(" You are in room %d.",
			board["room"])
	}
	if next, _ := board["nextRoomLevel"].(int); next > 0 {
		line += fmt.Sprintf(
			" Next room needs %d Thieving.", next)
	}
	return line
}

// pyramidLogout230 ends a run on logout so no ghost run
// room survives the session. True when a run was active.
func pyramidLogout230(p *game.Player) bool {
	if p == nil ||
		attrInt194(p, "pyramid-plunder:run") <= 0 {
		return false
	}
	p.SetAttribute("pyramid-plunder:run", 0)
	return true
}

func registerPyramidPlunder230(api *plugins.Api) {
	api.RegisterCommand("pyramid",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				pyramidScoreboardLine230(event.Player))
			return true
		}, game.RightsNone, "Pyramid Plunder scoreboard")
	// pyramid-plunder:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("pyramid-plunder:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range pyramidScoreboard230(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			pyramidLogout230(event.Player)
		}
	})
}

// --- Volcanic Mine scoreboard -----------------------------------------------

// volcanicMine230 is the in-mine session registry: session
// points per player inside, package-level (Phase 230) so
// the scoreboard can report it; it lived in the
// VolcanicMine plugin closure before, unreportable and
// ghosted across logout.
var volcanicMine230 = struct {
	sync.Mutex
	inside map[*game.Player]int
}{inside: map[*game.Player]int{}}

// volcanicEnter230 starts (or restarts) a mine session.
func volcanicEnter230(p *game.Player) {
	volcanicMine230.Lock()
	volcanicMine230.inside[p] = 0
	volcanicMine230.Unlock()
}

// volcanicWork230 adds session points; false when the
// player is not inside.
func volcanicWork230(p *game.Player, points int) bool {
	volcanicMine230.Lock()
	defer volcanicMine230.Unlock()
	if _, in := volcanicMine230.inside[p]; !in {
		return false
	}
	volcanicMine230.inside[p] += points
	return true
}

// volcanicLeave230 ends a session, returning its points.
func volcanicLeave230(p *game.Player) (int, bool) {
	volcanicMine230.Lock()
	defer volcanicMine230.Unlock()
	points, in := volcanicMine230.inside[p]
	delete(volcanicMine230.inside, p)
	return points, in
}

// volcanicScoreboard230 is the scoreboard snapshot: the
// asking player's banked points, in-mine session points
// and standing, players inside, throws, larger-vessel
// flag and the per-game throw cap.
func volcanicScoreboard230(p *game.Player) map[string]any {
	volcanicMine230.Lock()
	board := map[string]any{
		"points": 0, "sessionPoints": 0, "inside": false,
		"playersInside": len(volcanicMine230.inside),
		"throws":        0, "largerVessel": false,
		"throwCap": volcanicCap196,
	}
	if p != nil {
		if points, in := volcanicMine230.inside[p]; in {
			board["sessionPoints"] = points
			board["inside"] = true
		}
	}
	volcanicMine230.Unlock()
	if p != nil {
		board["points"] = attrInt194(p, "volcanic-mine:points")
		board["throws"] = attrInt194(p, "volcanic-mine:throws")
		board["largerVessel"] = attrBool194(p,
			"volcanic-mine:larger-vessel")
	}
	return board
}

// volcanicScoreboardLine230 renders the scoreboard.
func volcanicScoreboardLine230(p *game.Player) string {
	board := volcanicScoreboard230(p)
	line := fmt.Sprintf(
		"Volcanic Mine: %d banked point(s), %d throw(s), %d player(s) inside.",
		board["points"], board["throws"],
		board["playersInside"])
	if inside, _ := board["inside"].(bool); inside {
		line += fmt.Sprintf(
			" You are inside with %d session point(s).",
			board["sessionPoints"])
	}
	if larger, _ := board["largerVessel"].(bool); larger {
		line += " Larger vessel unlocked."
	}
	return line
}

// volcanicLogout230 banks the session points on logout
// (no exit XP) and clears the session so no ghost entry
// survives. Returns the banked points, or -1 when the
// player was not inside.
func volcanicLogout230(p *game.Player) int {
	if p == nil {
		return -1
	}
	points, in := volcanicLeave230(p)
	if !in {
		return -1
	}
	p.SetAttribute("volcanic-mine:points",
		attrInt194(p, "volcanic-mine:points")+points)
	return points
}

func registerVolcanicMine230(api *plugins.Api) {
	api.RegisterCommand("volcanic",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				volcanicScoreboardLine230(event.Player))
			return true
		}, game.RightsNone, "Volcanic Mine scoreboard")
	// volcanic-mine:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("volcanic-mine:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range volcanicScoreboard230(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			volcanicLogout230(event.Player)
		}
	})
}
