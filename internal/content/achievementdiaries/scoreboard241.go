package achievementdiaries

// Phase 241 gap fix: Achievement Diaries scoreboard.
//
// Task/tier progress was visible only in the diary journal
// (and the admin ::diary command); no player scoreboard
// reported the totals across all twelve diaries.
// ::diaries / diary:scoreboard now report tasks, tiers and
// diaries completed and rewards claimed anywhere.
// Read-only: progress is derived from the stored task and
// reward records, so no lifetime counter is needed.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard241 is the scoreboard snapshot: tasks, tiers
// and diaries completed against their totals, per-tier-name
// completed counts, and rewards claimed. Read-only.
func (s *state) scoreboard241(p *game.Player) map[string]any {
	board := map[string]any{
		"tasksCompleted": 0, "tasksTotal": 0,
		"tiersCompleted": 0, "tiersTotal": 0,
		"diariesCompleted": 0, "diariesTotal": 0,
		"rewardsClaimed": 0,
	}
	for _, tierName := range Tiers {
		board[tierName+"TiersCompleted"] = 0
	}
	tables := s.tablesOrNil()
	if tables == nil {
		return board
	}
	board["diariesTotal"] = len(tables.Diaries)
	for _, diary := range tables.Diaries {
		diaryDone := true
		for _, tierName := range Tiers {
			tier := diary.Tiers[tierName]
			if tier == nil {
				diaryDone = false
				continue
			}
			board["tiersTotal"] = board["tiersTotal"].(int) + 1
			board["tasksTotal"] = board["tasksTotal"].(int) +
				len(tier.Tasks)
			if p == nil {
				diaryDone = false
				continue
			}
			board["tasksCompleted"] =
				board["tasksCompleted"].(int) +
					s.tierDoneCount(p, diary, tierName)
			if s.isTierComplete(p, diary, tierName) {
				board["tiersCompleted"] =
					board["tiersCompleted"].(int) + 1
				key := tierName + "TiersCompleted"
				board[key] = board[key].(int) + 1
			} else {
				diaryDone = false
			}
			if s.isRewardClaimed(p, diary.Key, tierName) {
				board["rewardsClaimed"] =
					board["rewardsClaimed"].(int) + 1
			}
		}
		if p != nil && diaryDone {
			board["diariesCompleted"] =
				board["diariesCompleted"].(int) + 1
		}
	}
	return board
}

// scoreboardLine241 renders the scoreboard.
func (s *state) scoreboardLine241(p *game.Player) string {
	board := s.scoreboard241(p)
	return fmt.Sprintf(
		"Achievement Diaries: %d of %d task(s), %d of %d "+
			"tier(s) (easy %d, medium %d, hard %d, elite %d), "+
			"%d of %d diaries complete; %d reward(s) claimed.",
		board["tasksCompleted"], board["tasksTotal"],
		board["tiersCompleted"], board["tiersTotal"],
		board["easyTiersCompleted"], board["mediumTiersCompleted"],
		board["hardTiersCompleted"], board["eliteTiersCompleted"],
		board["diariesCompleted"], board["diariesTotal"],
		board["rewardsClaimed"])
}

func (s *state) registerScoreboard241(api *plugins.Api) {
	api.RegisterCommand("diaries",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine241(event.Player))
			return true
		}, game.RightsNone, "Achievement Diaries scoreboard")
	// diary:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	api.OnCustomEvent("diary:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard241(p) {
				req[key] = value
			}
		})
}
