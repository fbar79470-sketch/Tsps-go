package slayer

// Checks (Checks.Slayer.js): checking the task.
//
// The enchanted gem's Check (and Activate, which talks to the
// master in OSRS and here gives the same answer), the slayer
// ring's Check option and its Rub > Check ("slayer:check"
// from Jewellery). Lines: Wiki, Enchanted gem; the streak
// line is captured.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const streakMessage = "<col=ef1020>You've completed </col>{streak} tasks <col=ef1020>in a row and currently have a total of </col>{points} points<col=ef1020>."
const noTaskMessage = "You need something new to hunt."

var slayerRings = []string{
	"Slayer ring (1)", "Slayer ring (2)", "Slayer ring (3)", "Slayer ring (4)",
	"Slayer ring (5)", "Slayer ring (6)", "Slayer ring (7)", "Slayer ring (8)",
	"Slayer ring (eternal)",
}

// taskLine is the task line, red but for the task and the
// count: "You're assigned to kill bloodveld; only 44 more to
// go."
func (s *shared) taskLine(p *game.Player) string {
	task := s.taskContextOf(p)
	if task.Task.Row == nil {
		return noTaskMessage
	}
	where := ""
	if task.Area != nil {
		where = " " + task.Area.Text
	}
	return fmt.Sprintf("<col=ef1020>You're assigned to kill </col>%s%s<col=ef1020>; only </col>%d<col=ef1020> more to go.", taskName(task.Task), where, task.Count)
}

// check sends the task line, the streak line, and the remote
// offer (Checks.Slayer.js: check).
func (s *shared) check(p *game.Player) {
	s.message(p, s.taskLine(p))
	streak := s.varbit(p, "slayer_tasks_completed")
	points := s.points(p)
	s.message(p, fill(streakMessage, map[string]string{
		"streak": fmt.Sprintf("%d", streak),
		"points": fmt.Sprintf("%d", points),
	}))
	s.remote(p)
}

// remote asks slayer:remote-task: content may let the gem,
// ring or helmet take a new task from the last master or
// cancel the current one from anywhere (a league relic). The
// cancel costs what the master's would (Rewards'
// slayer:cancel-task).
func (s *shared) remote(p *game.Player) {
	if s.tables == nil {
		return
	}
	req := &SlayerRemoteTaskEvent{Player: p, Allowed: false}
	s.ask("slayer:remote-task", req)
	if !req.Allowed {
		return
	}
	master := s.tables.Masters[s.varbit(p, "slayer_master")]
	task := s.taskContextOf(p)
	// Mortimer's tasks are a choice with modifiers, made in
	// person.
	if task.Task.Row == nil && (master == nil || master.ID == mortimerID) {
		return
	}
	first := ""
	if task.Task.Row != nil {
		first = "Cancel my task."
	} else {
		first = fmt.Sprintf("Get a new task from %s.", master.Names[0])
	}
	prompt := &remotePrompt{slayer: s, player: p, master: master, hasTask: task.Task.Row != nil}
	s.api.SendMultiChatboxPrompt(p, "Slayer task", first, plugins.PromptCallback(prompt.pickFirst), "Nothing.", plugins.PromptCallback(prompt.pickNothing))
}

// remotePrompt carries the remote menu's callbacks (the
// SendMultiChatboxPrompt pairs are label + callback).
type remotePrompt struct {
	slayer  *shared
	player  *game.Player
	master  *Master
	hasTask bool
}

func (r *remotePrompt) pickFirst(_ *game.Player, _ int, _ string) {
	p := r.player
	if r.hasTask {
		r.slayer.ask("slayer:cancel-task", &SlayerCancelTaskEvent{Player: p})
		return
	}
	assignment := &game.SlayerAssignmentEvent{Player: p, NPCName: r.master.Names[0], Master: r.master.Names[0]}
	r.slayer.ask("slayer:assignment", assignment)
	if assignment.Line != "" {
		r.slayer.message(p, strings.ReplaceAll(assignment.Line, "<br>", " "))
	}
}

func (r *remotePrompt) pickNothing(_ *game.Player, _ int, _ string) {}

// checkEvent answers slayer:check. The typed event and
// the map shape ({player, handled}, the slayer ring and
// helm askers) are both answered (Phase 206: the map
// askers' Check option did nothing).
func (s *shared) checkEvent(payload any) {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		if p == nil {
			return
		}
		s.check(p)
		m["handled"] = true
		return
	}
	req, ok := payload.(*SlayerCheckEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	s.check(req.Player)
	req.Handled = true
}

// registerChecks wires Checks.
func (s *shared) registerChecks() {
	gemCheck := func(event *plugins.PluginItemActionEvent) bool {
		s.check(event.Player)
		return true
	}
	s.api.OnItemActionNamed("Enchanted gem", map[string]plugins.ItemActionHandler{
		"Check":    gemCheck,
		"Activate": gemCheck,
	}, nil)
	for _, ring := range slayerRings {
		s.api.OnItemActionNamed(ring, map[string]plugins.ItemActionHandler{
			"Check": gemCheck,
		}, nil)
	}
	s.api.OnCustomEvent("slayer:check", s.checkEvent)
}
