package sailing

import "osrs-go-server/internal/game"

// Phase 215 gap fix: port-task completion never emitted
// sailing:port-task-completed, the hook Prying Times
// counts its delivery task (600) on; only the quest's
// one-tick re-check covered the stage. Courier completion
// and bounty hand-in both emit it now.

// portTaskCompleted215 emits sailing:port-task-completed
// {player, task:{id, name, type}} for a finished task.
func (s *shared) portTaskCompleted215(p *game.Player,
	task *PortTaskRow) {
	if s == nil || s.emit == nil || p == nil || task == nil {
		return
	}
	s.emit("sailing:port-task-completed", map[string]any{
		"player": p,
		"task": map[string]any{
			"id":   task.ID,
			"name": task.Name,
			"type": task.Type,
		},
	})
}
