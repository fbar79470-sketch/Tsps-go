package quests

// Phase 242 gap fix: Quests scoreboard.
//
// Quest progress was visible only in the quest list
// interface (and the admin ::quest command, one quest at
// a time); no player scoreboard reported the totals.
// ::quests / quest:scoreboard now report quests
// completed, in progress and not started, and quest
// points against the registered total anywhere.
// Read-only: derived from the stored stages and points.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard242 is the scoreboard snapshot: quests
// completed, started-but-unfinished and not started
// against the registered total, and the stored quest
// points against every registered quest's points summed.
// Read-only.
func (rt *runtime) scoreboard242(p *game.Player) map[string]any {
	board := map[string]any{
		"questsCompleted": 0, "questsTotal": len(rt.quests),
		"questsStarted": 0, "questsNotStarted": 0,
		"questPoints": 0, "questPointsTotal": 0,
	}
	for _, quest := range rt.quests {
		board["questPointsTotal"] =
			board["questPointsTotal"].(int) + quest.def.QuestPoints
		switch {
		case p != nil && quest.IsComplete(p):
			board["questsCompleted"] =
				board["questsCompleted"].(int) + 1
		case p != nil && quest.IsStarted(p):
			board["questsStarted"] =
				board["questsStarted"].(int) + 1
		default:
			board["questsNotStarted"] =
				board["questsNotStarted"].(int) + 1
		}
	}
	if p != nil {
		board["questPoints"] =
			attrInt(p.GetAttribute(questPointsAttribute))
	}
	return board
}

// scoreboardLine242 renders the scoreboard.
func (rt *runtime) scoreboardLine242(p *game.Player) string {
	board := rt.scoreboard242(p)
	return fmt.Sprintf(
		"Quests: %d of %d complete, %d in progress, %d not "+
			"started; %d of %d quest point(s).",
		board["questsCompleted"], board["questsTotal"],
		board["questsStarted"], board["questsNotStarted"],
		board["questPoints"], board["questPointsTotal"])
}

func (rt *runtime) registerScoreboard242(api *plugins.Api) {
	api.RegisterCommand("quests",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				rt.scoreboardLine242(event.Player))
			return true
		}, game.RightsNone, "Quests scoreboard")
	// quest:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	api.OnCustomEvent("quest:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range rt.scoreboard242(p) {
				req[key] = value
			}
		})
}
