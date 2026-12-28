package slayer

// Dev (Dev.Slayer.js): developer commands.
//
// - ::completetask finishes the current task as if its last
//   kill had landed (points, streak and messages included).
// - ::slayerpoints <amount> sets the Slayer points.
// - ::clearunlocks locks every Rewards unlock and extension
//   again, and resets their toggles.
// - ::superior spawns the current task's superior beside the
//   player, unlock or not.
// - ::slayertask <amount> <task> sets a task outright
//   ("::slayertask 20 abyssal demons"), from Duradel unless
//   the player's last master is known.
// - ::mortimertasks <amount> sets how many Mortimer tasks the
//   player has done (his modifiers unlock at 15, 25 and 40,
//   a third choice at 50) and drops a waiting choice, so the
//   next one is rolled with the new count.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

// devCommand is one dev command's handler.
type devCommand struct {
	name        string
	description string
	handler     func(p *game.Player, event *game.CommandEvent) bool
}

// completeTaskCommand finishes the current task as if its
// last kill had landed.
func (s *shared) completeTaskCommand(p *game.Player, _ *game.CommandEvent) bool {
	task := s.taskContextOf(p)
	if task.Task.Row == nil {
		s.message(p, "You don't have a Slayer task.")
		return true
	}
	s.setVarpNamed(p, "slayer_count", 0)
	s.complete(p, task)
	return true
}

// setPointsCommand sets the Slayer points.
func (s *shared) setPointsCommand(p *game.Player, event *game.CommandEvent) bool {
	amount, err := strconv.Atoi(part(event, 1))
	if err != nil || amount < 0 {
		s.message(p, "Usage: ::slayerpoints <0-"+strconv.Itoa(slayerPointsCap)+">")
		return true
	}
	if amount > slayerPointsCap {
		amount = slayerPointsCap
	}
	s.setVarbitNamed(p, "slayer_points", amount)
	s.message(p, "Your Slayer points are now "+strconv.Itoa(s.varbit(p, "slayer_points"))+".")
	return true
}

// clearUnlocksCommand locks every Rewards unlock and
// extension again, and resets their toggles.
func (s *shared) clearUnlocksCommand(p *game.Player, _ *game.CommandEvent) bool {
	for _, name := range []string{"slayer_toggleoff_superiormobs", "slayer_toggleoff_fossilwyvernblock", "slayer_toggleoff_longerrevenants"} {
		if id := s.varbitID(name); id >= 0 {
			s.setVarbit(p, id, 0)
		}
	}
	for _, name := range rewardsUnlockVarps {
		if id := s.varpID(name); id >= 0 {
			s.setVarp(p, id, 0)
		}
	}
	s.save(p)
	s.message(p, "Your Slayer unlocks have been cleared.")
	return true
}

// spawnSuperiorCommand spawns the current task's superior
// beside the player, unlock or not.
func (s *shared) spawnSuperiorCommand(p *game.Player, _ *game.CommandEvent) bool {
	task := s.taskContextOf(p)
	if task.Task.Row == nil {
		s.message(p, "You don't have a Slayer task.")
		return true
	}
	if s.spawnForTask(p, task) == nil {
		s.message(p, "Your task has no superior monster.")
	}
	return true
}

// setTaskCommand sets a task outright, from Duradel unless
// the player's last master is known.
func (s *shared) setTaskCommand(p *game.Player, event *game.CommandEvent) bool {
	amount, err := strconv.Atoi(part(event, 1))
	name := ""
	if event != nil && len(event.Parts) > 2 {
		name = strings.ToLower(strings.TrimSpace(strings.Join(event.Parts[2:], " ")))
	}
	var task *TaskRow
	if s.tables != nil {
		for _, row := range s.tables.TaskByID {
			if strings.ToLower(row.Name) == name || strings.ToLower(row.DisplayName) == name {
				task = row
				break
			}
		}
	}
	if err != nil || amount <= 0 || task == nil {
		s.message(p, "Usage: ::slayertask <amount> <task name>, as ::slayertask 20 abyssal demons")
		return true
	}
	masterID := s.varbit(p, "slayer_master")
	if masterID == 0 {
		if duradel := s.masterForName("Duradel"); duradel != nil {
			masterID = duradel.ID
		}
	}
	s.setVarbitNamed(p, "slayer_master", masterID)
	s.setVarbitNamed(p, "slayer_target_bossid", 0)
	s.setVarpNamed(p, "slayer_count", amount)
	s.setVarpNamed(p, "slayer_count_original", amount)
	s.setVarpNamed(p, "slayer_target", task.ID)
	s.setVarpNamed(p, "slayer_area", 0)
	displayName := task.DisplayName
	if displayName == "" {
		displayName = task.Name
	}
	s.message(p, "Your task is now "+strconv.Itoa(amount)+" "+displayName+".")
	return true
}

// setMortimerTasksCommand sets how many Mortimer tasks the
// player has done and drops a waiting choice.
func (s *shared) setMortimerTasksCommand(p *game.Player, event *game.CommandEvent) bool {
	amount, err := strconv.Atoi(part(event, 1))
	if err != nil || amount < 0 {
		s.message(p, "Usage: ::mortimertasks <amount>")
		return true
	}
	s.setVarpNamed(p, "slayer_mortimer_tasks_completed", amount)
	if s.choicePending(p) {
		s.clearChoiceRoll(p)
	}
	s.message(p, "You have now completed "+strconv.Itoa(amount)+" Mortimer tasks.")
	return true
}

// part returns a command's part, or "".
func part(event *game.CommandEvent, index int) string {
	if event == nil || index < 0 || index >= len(event.Parts) {
		return ""
	}
	return event.Parts[index]
}

// registerDev wires Dev's commands (DEVELOPER rights).
func (s *shared) registerDev() {
	commands := []devCommand{
		{"completetask", "Complete the current Slayer task", s.completeTaskCommand},
		{"slayerpoints", "Set Slayer points: ::slayerpoints <amount>", s.setPointsCommand},
		{"clearunlocks", "Clear every Slayer Rewards unlock", s.clearUnlocksCommand},
		{"superior", "Spawn the current Slayer task's superior", s.spawnSuperiorCommand},
		{"slayertask", "Set a Slayer task: ::slayertask <amount> <task name>", s.setTaskCommand},
		{"mortimertasks", "Set Mortimer tasks completed: ::mortimertasks <amount>", s.setMortimerTasksCommand},
	}
	for _, cmd := range commands {
		handler := cmd.handler
		s.api.RegisterCommand(cmd.name, func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return handler(event.Player, event)
		}, game.RightsDeveloper, cmd.description)
	}
}
