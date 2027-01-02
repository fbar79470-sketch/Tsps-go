package hunter

// Phase 244 gap fix: Hunter rumours scoreboard.
//
// Rumours completed, assignments held, guild outfit
// pieces and quetzal-whistle blueprint progress were
// visible only in guild dialogue and sack rewards; no
// player scoreboard reported the standing, and the
// distance to the 100/250-rumour torn-blueprint
// thresholds was never derived. ::rumours /
// hunter-rumours:scoreboard now report it anywhere.
// Read-only: derived from the persisted rumour state
// without allocating or defaulting it.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Torn-blueprint thresholds (rumourSackRewards): the
// torn enhanced blueprint at 100 rumours, the torn
// perfected one at 250.
const (
	rumourEnhancedThreshold  = 100
	rumourPerfectedThreshold = 250
	rumourOutfitPieces       = 4
)

// scoreboard244 is the scoreboard snapshot: rumours
// completed, assignments held across the six hunters,
// the active hunter, outfit pieces received, whistle
// blueprint state and rumours left to each torn-
// blueprint threshold. Read-only.
func (s *shared) scoreboard244(p *game.Player) map[string]any {
	board := map[string]any{
		"completed": 0, "assignments": 0,
		"activeHunter": "", "activeTier": "",
		"outfitPieces": 0, "outfitTotal": rumourOutfitPieces,
		"outfitComplete": false,
		"enhanced":       false, "perfected": false,
		"tornEnhanced": false, "tornPerfected": false,
		"rumoursToEnhanced":  rumourEnhancedThreshold,
		"rumoursToPerfected": rumourPerfectedThreshold,
	}
	if p == nil {
		return board
	}
	state, _ := p.GetAttribute(rumourAttribute).(map[string]any)
	if state == nil {
		return board
	}
	completed := attrInt(state["completed"])
	if completed < 0 {
		completed = 0
	}
	board["completed"] = completed
	if left := rumourEnhancedThreshold - completed; left > 0 {
		board["rumoursToEnhanced"] = left
	} else {
		board["rumoursToEnhanced"] = 0
	}
	if left := rumourPerfectedThreshold - completed; left > 0 {
		board["rumoursToPerfected"] = left
	} else {
		board["rumoursToPerfected"] = 0
	}
	assignments := 0
	for _, raw := range rumourAssignments(state) {
		if _, ok := raw.(map[string]any); ok {
			assignments++
		}
	}
	board["assignments"] = assignments
	if active := attrInt(state["active"]); state["active"] != nil &&
		active >= 0 && active < len(rumourHunterNames) {
		board["activeHunter"] = rumourHunterNames[active]
		if masters := s.rumourMasters(); active < len(masters) {
			board["activeTier"] = masters[active].tier
		}
	}
	outfit := attrInt(state["outfit"])
	if outfit < 0 {
		outfit = 0
	}
	board["outfitPieces"] = outfit
	board["outfitComplete"] = outfit >= rumourOutfitPieces
	board["enhanced"] = attrBool(state["enhanced"])
	board["perfected"] = attrBool(state["perfected"])
	board["tornEnhanced"] = attrBool(state["tornEnhanced"])
	board["tornPerfected"] = attrBool(state["tornPerfected"])
	return board
}

// scoreboardLine244 renders the scoreboard.
func (s *shared) scoreboardLine244(p *game.Player) string {
	board := s.scoreboard244(p)
	line := fmt.Sprintf(
		"Hunter rumours: %d completed, %d assignment(s) held, "+
			"%d guild outfit piece(s) received",
		board["completed"], board["assignments"],
		board["outfitPieces"])
	if hunter := board["activeHunter"].(string); hunter != "" {
		line += "; active rumour for " + hunter
	}
	if board["perfected"] == true {
		line += "; perfected quetzal whistle unlocked"
	} else if board["enhanced"] == true {
		line += "; enhanced quetzal whistle unlocked"
	}
	return line + "."
}

func (s *shared) registerScoreboard244(api *plugins.Api) {
	api.RegisterCommand("rumours",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine244(event.Player))
			return true
		}, game.RightsNone, "Hunter rumours scoreboard")
	// hunter-rumours:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("hunter-rumours:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard244(p) {
				req[key] = value
			}
		})
}
