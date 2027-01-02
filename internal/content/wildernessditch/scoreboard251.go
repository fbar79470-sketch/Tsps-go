package wildernessditch

// Phase 251 gap fix: Wilderness Ditch scoreboard.
//
// Ditch jumps left no record — crossings by direction
// and clicks swallowed by the two guards (active
// ForceMovement, 250 ms click delay) were gone without
// a trace. ::ditch / wilderness-ditch:scoreboard now
// report the standing anywhere; a jump that actually
// schedules counts lifetime by direction, a guarded
// click counts as blocked. Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime ditch totals (Phase 251).
const (
	crossingsAttr251  = "wilderness-ditch:crossings"
	northboundAttr251 = "wilderness-ditch:northbound"
	southboundAttr251 = "wilderness-ditch:southbound"
	eastboundAttr251  = "wilderness-ditch:eastbound"
	westboundAttr251  = "wilderness-ditch:westbound"
	blockedAttr251    = "wilderness-ditch:blocked"
	lastDirAttr251    = "wilderness-ditch:last-direction"
)

var directionNames251 = []string{
	"north", "east", "south", "west",
}

func attr251(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump251(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr251(p, key)+1)
	}
}

// recordCrossing251 counts one scheduled jump by its
// facing direction (0 north, 1 east, 2 south, 3 west).
func recordCrossing251(p *game.Player, direction int) {
	bump251(p, crossingsAttr251)
	switch direction {
	case 0:
		bump251(p, northboundAttr251)
	case 1:
		bump251(p, eastboundAttr251)
	case 2:
		bump251(p, southboundAttr251)
	case 3:
		bump251(p, westboundAttr251)
	}
	if p != nil && direction >= 0 &&
		direction < len(directionNames251) {
		p.SetAttribute(lastDirAttr251,
			directionNames251[direction])
	}
}

// ditchScoreboard251 is the scoreboard snapshot:
// lifetime crossings by direction, blocked clicks, and
// whether the player stands north of the ditch line or
// is mid-jump. Read-only.
func ditchScoreboard251(p *game.Player) map[string]any {
	board := map[string]any{
		"crossings": 0, "northbound": 0, "southbound": 0,
		"eastbound": 0, "westbound": 0, "blocked": 0,
		"lastDirection": "", "northOfDitch": false,
		"forceMoving": false, "clickDelayReady": true,
	}
	if p == nil {
		return board
	}
	board["crossings"] = attr251(p, crossingsAttr251)
	board["northbound"] = attr251(p, northboundAttr251)
	board["southbound"] = attr251(p, southboundAttr251)
	board["eastbound"] = attr251(p, eastboundAttr251)
	board["westbound"] = attr251(p, westboundAttr251)
	board["blocked"] = attr251(p, blockedAttr251)
	if last, ok := p.GetAttribute(lastDirAttr251).(string); ok {
		board["lastDirection"] = last
	}
	board["northOfDitch"] = p.Location().Y >= defaultThresholdY
	board["forceMoving"] = p.ForceMovement() != nil
	board["clickDelayReady"] = p.ClickDelayElapsed(clickDelayMs)
	return board
}

// ditchScoreboardLine251 renders the scoreboard.
func ditchScoreboardLine251(p *game.Player) string {
	board := ditchScoreboard251(p)
	side := "south of the ditch"
	if north, _ := board["northOfDitch"].(bool); north {
		side = "north of the ditch"
	}
	return fmt.Sprintf(
		"Wilderness Ditch: %d crossing(s) lifetime "+
			"(%d north, %d south); you stand %s.",
		board["crossings"], board["northbound"],
		board["southbound"], side)
}

func registerDitchScoreboard251(api *plugins.Api) {
	for _, key := range []string{
		crossingsAttr251, northboundAttr251,
		southboundAttr251, eastboundAttr251,
		westboundAttr251, blockedAttr251,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastDirAttr251, "")
	api.RegisterCommand("ditch",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				ditchScoreboardLine251(event.Player))
			return true
		}, game.RightsNone, "Wilderness Ditch scoreboard")
	// wilderness-ditch:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("wilderness-ditch:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range ditchScoreboard251(p) {
				req[key] = value
			}
		})
}
