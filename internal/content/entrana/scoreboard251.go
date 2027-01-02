package entrana

// Phase 251 gap fix: Entrana scoreboard.
//
// Ferry crossings left no record — whether the monks
// would admit the player right now, and why not, was
// visible only in the boarding dialogue, and refusals
// were gone without a trace. ::entrana /
// entrana:scoreboard now report the standing anywhere;
// a completed boarding, a return trip and a refused
// boarding count lifetime. Read-only otherwise (the
// live admission search is the same one the monks run).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime Entrana totals (Phase 251).
const (
	boardingsAttr251   = "entrana:boardings"
	returnsAttr251     = "entrana:returns"
	refusalsAttr251    = "entrana:refusals"
	lastRefusalAttr251 = "entrana:last-refusal"
)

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

// recordRefusal251 counts one refused boarding with its
// reason (saradomin/gear/jar/supply).
func recordRefusal251(p *game.Player, reason string) {
	bump251(p, refusalsAttr251)
	if p != nil {
		p.SetAttribute(lastRefusalAttr251, reason)
	}
}

// entranaScoreboard251 is the scoreboard snapshot:
// lifetime boardings/returns/refusals, whether the
// monks would admit the player now, and session
// boarding state. Read-only.
func (e *entrana) entranaScoreboard251(p *game.Player) map[string]any {
	board := map[string]any{
		"boardings": 0, "returns": 0, "refusals": 0,
		"lastRefusalReason": "", "boarded": false,
		"admissible": true, "refusalReason": "",
		"carriedItems": 0,
	}
	if p == nil {
		return board
	}
	board["boardings"] = attr251(p, boardingsAttr251)
	board["returns"] = attr251(p, returnsAttr251)
	board["refusals"] = attr251(p, refusalsAttr251)
	if last, ok := p.GetAttribute(lastRefusalAttr251).(string); ok {
		board["lastRefusalReason"] = last
	}
	board["boarded"] = e.boarded[p]
	allowed, reason := e.admission(p)
	board["admissible"] = allowed
	board["refusalReason"] = reason
	carried := 0
	if inv := p.Inventory(); inv != nil {
		carried += len(inv.GetValidItems())
	}
	if eq := p.Equipment(); eq != nil {
		carried += len(eq.GetValidItems())
	}
	board["carriedItems"] = carried
	return board
}

// entranaScoreboardLine251 renders the scoreboard.
func (e *entrana) entranaScoreboardLine251(p *game.Player) string {
	board := e.entranaScoreboard251(p)
	standing := "the monks would admit you now"
	if reason, _ := board["refusalReason"].(string); reason != "" {
		standing = fmt.Sprintf(
			"the monks would refuse you now (%s)", reason)
	}
	return fmt.Sprintf(
		"Entrana: %d boarding(s), %d return(s), "+
			"%d refusal(s) lifetime; %s.",
		board["boardings"], board["returns"],
		board["refusals"], standing)
}

func (e *entrana) registerEntranaScoreboard251(api *plugins.Api) {
	for _, key := range []string{
		boardingsAttr251, returnsAttr251, refusalsAttr251,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastRefusalAttr251, "")
	api.RegisterCommand("entrana",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				e.entranaScoreboardLine251(event.Player))
			return true
		}, game.RightsNone, "Entrana scoreboard")
	// entrana:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("entrana:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range e.entranaScoreboard251(p) {
				req[key] = value
			}
		})
}
