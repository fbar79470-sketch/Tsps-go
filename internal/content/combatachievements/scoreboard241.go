package combatachievements

// Phase 241 gap fix: Combat Achievements scoreboard.
//
// Points, per-tier task counts and tier claim state were
// visible only inside the CA interfaces (and the admin
// ::ca command); no player scoreboard reported the
// standing or what the next tier needs. ::achievements /
// combat-achievements:scoreboard now report it anywhere.
// Read-only: points are derived from completed tasks and
// never spent, so no lifetime counter is needed.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard241 is the scoreboard snapshot: points and
// tasks against their totals, per-tier completed counts,
// tiers claimed/claimable, and the next unclaimed tier's
// threshold. Read-only; asking assigns nothing.
func (s *state) scoreboard241(p *game.Player) map[string]any {
	data := s.load()
	board := map[string]any{
		"points": 0, "totalPoints": data.totalPoints,
		"tasksCompleted": 0, "tasksTotal": len(data.tasks),
		"tiersClaimed": 0, "tiersClaimable": 0,
		"nextTier": "", "nextTierThreshold": 0,
		"pointsToNextTier": 0,
	}
	for _, tr := range data.tiers {
		board[strings.ToLower(tr.name)+"Tasks"] = 0
		board[strings.ToLower(tr.name)+"TasksTotal"] = len(tr.tasks)
	}
	if p == nil {
		return board
	}
	points := s.points(p)
	board["points"] = points
	completed := s.completedTasks(p)
	board["tasksCompleted"] = len(completed)
	for _, t := range completed {
		for _, tr := range data.tiers {
			if tr.tier == t.tier {
				key := strings.ToLower(tr.name) + "Tasks"
				board[key] = board[key].(int) + 1
			}
		}
	}
	claimed := s.claimedTiers(p)
	board["tiersClaimed"] = len(claimed)
	board["tiersClaimable"] = len(s.claimableTiers(p))
	for _, tr := range data.tiers {
		if !claimed[tr.tier] {
			board["nextTier"] = tr.name
			board["nextTierThreshold"] = tr.threshold
			board["pointsToNextTier"] = max(0, tr.threshold-points)
			break
		}
	}
	return board
}

// scoreboardLine241 renders the scoreboard.
func (s *state) scoreboardLine241(p *game.Player) string {
	board := s.scoreboard241(p)
	line := fmt.Sprintf(
		"Combat Achievements: %d point(s) of %d over "+
			"%d of %d task(s); %d tier(s) claimed, %d claimable.",
		board["points"], board["totalPoints"],
		board["tasksCompleted"], board["tasksTotal"],
		board["tiersClaimed"], board["tiersClaimable"])
	if next, _ := board["nextTier"].(string); next != "" {
		line += fmt.Sprintf(" Next tier: %s at %d point(s) (%d to go).",
			next, board["nextTierThreshold"],
			board["pointsToNextTier"])
	}
	return line
}

func (s *state) registerScoreboard241(api *plugins.Api) {
	api.RegisterCommand("achievements",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine241(event.Player))
			return true
		}, game.RightsNone, "Combat Achievements scoreboard")
	// combat-achievements:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("combat-achievements:scoreboard",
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
