package slayer

// Phase 240 gap fix: Slayer scoreboard.
//
// Points were spent in the Rewards shop and each master's
// streak reset on its own track, with no scoreboard and
// no lifetime record of points earned or tasks completed
// across masters. ::slayer / slayer:scoreboard now report
// the standing, and every grant and completed task counts
// into persisted lifetime totals spending and streak
// resets cannot erase. The admin ::slayerpoints set counts
// nothing (it writes setPoints directly).

import (
	"fmt"

	"osrs-go-server/internal/game"
)

const (
	pointsEarnedAttr240   = "slayer:points-earned"
	tasksCompletedAttr240 = "slayer:tasks-completed-lifetime"
)

func attrCount240(p *game.Player, key string) int {
	value, ok := attrInt(p, key)
	if !ok || value < 0 {
		return 0
	}
	return value
}

// notePointsEarned240 records points actually granted
// (already capped by the caller).
func notePointsEarned240(p *game.Player, granted int) {
	if p == nil || granted <= 0 {
		return
	}
	p.SetAttribute(pointsEarnedAttr240,
		attrCount240(p, pointsEarnedAttr240)+granted)
}

// noteTaskCompleted240 records one completed task,
// whichever master set it (Mortimer included).
func noteTaskCompleted240(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(tasksCompletedAttr240,
		attrCount240(p, tasksCompletedAttr240)+1)
}

// scoreboard240 is the scoreboard snapshot: points and
// cap, lifetime points earned and tasks completed, the
// three streaks, and the current task. Read-only; asking
// assigns nothing.
func (s *shared) scoreboard240(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "pointsCap": slayerPointsCap,
		"pointsEarned": 0, "tasksCompleted": 0,
		"streak": 0, "wildernessStreak": 0, "mortimerStreak": 0,
		"task": "", "taskRemaining": 0, "taskOriginal": 0,
		"master": "",
	}
	if p == nil {
		return board
	}
	board["points"] = s.points(p)
	board["pointsEarned"] = attrCount240(p, pointsEarnedAttr240)
	board["tasksCompleted"] = attrCount240(p, tasksCompletedAttr240)
	board["streak"] = s.streak(p, 0)
	board["wildernessStreak"] = s.streak(p, krystiliaID)
	board["mortimerStreak"] = s.streak(p, mortimerID)
	board["task"] = s.current(p).Name()
	board["taskRemaining"] = s.count(p)
	board["taskOriginal"] = s.varp(p, "slayer_count_original")
	if master := s.currentMaster(p); master != nil &&
		len(master.Names) > 0 {
		board["master"] = master.Names[0]
	}
	return board
}

// scoreboardLine240 renders the scoreboard.
func (s *shared) scoreboardLine240(p *game.Player) string {
	board := s.scoreboard240(p)
	line := fmt.Sprintf(
		"Slayer: %d point(s) of %d, %d earned lifetime over "+
			"%d task(s) completed; streak %d "+
			"(wilderness %d, Mortimer %d).",
		board["points"], board["pointsCap"],
		board["pointsEarned"], board["tasksCompleted"],
		board["streak"], board["wildernessStreak"],
		board["mortimerStreak"])
	if task, _ := board["task"].(string); task != "" {
		line += fmt.Sprintf(" Current task: %d of %d %s.",
			board["taskRemaining"], board["taskOriginal"], task)
	}
	return line
}

func (s *shared) registerScoreboard240() {
	s.api.PersistAttribute(pointsEarnedAttr240, 0)
	s.api.PersistAttribute(tasksCompletedAttr240, 0)
	s.api.RegisterCommand("slayer",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine240(event.Player))
			return true
		}, game.RightsNone, "Slayer scoreboard")
	// slayer:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	s.api.OnCustomEvent("slayer:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard240(p) {
				req[key] = value
			}
		})
}
