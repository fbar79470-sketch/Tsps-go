package slayer

// Masters (Masters.Slayer.js): the Assignment option and the
// masters' Wiki transcripts (played by NpcDialogues). The
// transcripts' conditions ("If the player already has an
// assignment:") and stage directions (combat checking, the
// task tip, Turael's replacement) are answered here;
// Tasks.Slayer.js does the assigning.
//
// A master is recognised by its resolved cache name
// (Data.masterForNpcName), so multinpc forms (Nieve -> Steve,
// Duradel -> Kuradal) work without id lists.
//
// Mortimer offers a choice of tasks (Choice.Slayer.js) where
// the others assign: Assignment opens it straight away (as
// live does), and so does his transcript's "Slayer Task
// Choice" step. Transcripts can't wait on an interface, so
// after the pick the rest of that branch is played again from
// the step after the interface (the line for the task's
// modifier, then the tips/cancel menu). While a choice waits,
// the other masters refuse (Wiki).
//
// Where content offers a choice of tasks instead of the
// assignment (Offer.Slayer.js, a league relic), each
// assignment path (Assignment, the transcript's assignment
// step, Turael's replacement, a remote assignment) ends the
// talk and shows that choice.
//
// A new task is followed by the same menu at every master but
// Mortimer: "Got any tips for me?", "Can I cancel that task?
// (30 Points)" (only while the player can pay for it) and
// "Okay, great!" (Konar adds "Where is that area?" and closes
// with her own line). Talk-to's "I need another assignment."
// with no task plays that assignment for every master the
// same way, as the transcripts' own branches differ (some
// hold only the line, some no menu). There the master first
// says "Excellent, you're doing great." (not Konar or
// Krystilia, whose lines have their own form); Assignment
// gives only the task line.
//
// Deviations:
//   - TS catches Assignment by click slot (op3), so forms
//     whose definition drops the label still work. Go has no
//     plain onNpcInteraction(handler): Assignment is
//     registered per master name with the "Assignment"
//     option, so an unlabelled third option is not caught.
//   - TS defers the offered choice and the Rewards open with
//     queueMicrotask (after the talk closes; closing the talk
//     closes every interface). Go has no queueMicrotask and
//     no dialogue-end hook, so the offer opens immediately
//     from slayer:assignment (replacing the chatbox line; the
//     pick plays its own chain) and, from an action step,
//     through the action event's After (which runs when the
//     player continues past the step, as the talk ends).
//   - playSteps only plays when the transcript catalogue has
//     the master variant (Select runs only when
//     resolved.StepsPresent).

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// taskTipPattern matches the transcript's task-tip stage
// direction (Masters.Slayer.js: action).
var taskTipPattern = regexp.MustCompile(`provides the correspond\w* (Slayer )?(area|task tip)|provides the correspoding area`)

const (
	// replaceAttribute is set when the player accepts Turael's
	// offer to replace a task he wouldn't give.
	replaceAttribute = "slayer:replace-offered"
	// cancelAttribute is set when the player asks Mortimer to
	// cancel the task he just gave (the Wiki has no text
	// after it).
	cancelAttribute  = "slayer:cancel-asked"
	cancelOption     = "Can I cancel that task? (100 Points)"
	assignmentOption = "I need another assignment."
	// assignmentVariant is Turael's transcript variant holding
	// his assignment menu for later visits.
	assignmentVariant = "standard-dialogue-subsequent-visits-to-turael"
	choiceWaiting     = "Hmm... It appears as though Mortimer has provided you with a task choice, you must go to them in order to pick."
	// xpModifierLine is ours: the Wiki has no line for the
	// Slayer XP modifier.
	xpModifierLine     = "Your new task is to kill [amount] [task monster]. Creatures on this task will award increased Slayer experience."
	praise             = "Excellent, you're doing great."
	tipsOption         = "Got any tips for me?"
	cancelTaskOption   = "Can I cancel that task? (30 Points)"
	okayOption         = "Okay, great!"
	goodLuck           = "Good luck! Don't forget to come back when you need a new assignment."
	areaOption         = "Where is that area?"
	konarGoodLuck      = "Once the balance has been served, return to me."
	taskCancelled      = "Your task has been cancelled."
	wildernessTip      = "You've got to do the task in the Wilderness."
	cancelAction       = "slayer_cancel_task"
	steveMasterVariant = "standard-dialogue-slayer-master"
	equipmentShopName  = "Slayer Equipment (shop)"
)

// masterForName returns the master for a cache NPC name, or nil.
func (s *shared) masterForName(name string) *Master {
	if s.tables == nil || name == "" {
		return nil
	}
	return s.tables.MasterByName[name]
}

// onMastersList reports whether the current task is on this
// master's list (Turael's replacement offer).
func onMastersList(master *Master, task Task) bool {
	if master == nil || task.Row == nil {
		return false
	}
	for _, entry := range master.Tasks {
		if entry.Task != nil && entry.Task.ID == task.ID() {
			return true
		}
	}
	return false
}

// assignmentLine is the line a master says to "I need another
// assignment." (or the Assignment option).
func (s *shared) assignmentLine(p *game.Player, master *Master) string {
	task := s.current(p)
	if task.Row != nil {
		return s.stillHunting(p, s.taskContextOf(p))
	}
	if s.waitingElsewhere(p, master) {
		return choiceWaiting
	}
	if !s.meetsMaster(p, master) {
		return tooWeak(master)
	}
	result := s.assign(p, master)
	if result.Line != "" {
		return result.Line
	}
	return result.Refused
}

// tooWeak is ours: the Wiki has no line for a player below a
// master's requirements.
func tooWeak(master *Master) string {
	var needs []string
	if master.Combat > 0 {
		needs = append(needs, "a combat level of "+strconv.Itoa(master.Combat))
	}
	if master.Slayer > 1 {
		needs = append(needs, "a Slayer level of "+strconv.Itoa(master.Slayer))
	}
	return "You're not yet experienced enough for my tasks. Come back when you have " + strings.Join(needs, " and ") + "."
}

// waitingElsewhere reports whether another master's choice of
// tasks is waiting for the player.
func (s *shared) waitingElsewhere(p *game.Player, master *Master) bool {
	return s.choicePending(p) && s.varbit(p, "slayer_choose_rolled_master") != master.ID
}

// offersChoice reports whether content offers this player a
// choice of tasks from this master now: no task, no other
// master's choice waiting, the master's levels met
// (Offer.Slayer.js).
func (s *shared) offersChoice(p *game.Player, master *Master) bool {
	if s.current(p).Row != nil || s.waitingElsewhere(p, master) || !s.meetsMaster(p, master) {
		return false
	}
	return s.offerFor(p, master) != nil
}

// offerLater shows the offered choice once the talk has
// closed (closing it closes every interface, the menu
// included). See the file header: Go has no queueMicrotask,
// so the offer opens immediately.
func (s *shared) offerLater(p *game.Player, master *Master, npcID int) {
	s.openOffer(p, master, npcID)
}

// offerChoice is Mortimer's task choice, or his line when he
// has none to offer.
func (s *shared) offerChoice(p *game.Player, master *Master, npcID int) {
	if !s.meetsMaster(p, master) {
		s.say(p, npcID, tooWeak(master))
		return
	}
	if !s.openChoice(p, master, npcID) {
		s.say(p, npcID, master.Names[0]+" was unable to give you a Slayer task. Please try again later.")
	}
}

// say has an NPC say one line, then end the talk.
func (s *shared) say(p *game.Player, npcID int, text string) {
	if p == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewNpcDialogue(0, npcID, text))
	builder.Add(game.NewEndDialogue(1))
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// --- DialogueStep builders (the transcript step shapes) ---

func npcStep(text string) definition.DialogueStep {
	return definition.DialogueStep{NPCText: text, HasNPC: true}
}

func playerStep(text string) definition.DialogueStep {
	return definition.DialogueStep{PlayerText: text, HasPlayer: true}
}

func endStep() definition.DialogueStep {
	return definition.DialogueStep{Type: "end"}
}

func actionStep(action, target, text string) definition.DialogueStep {
	return definition.DialogueStep{Type: "action", Action: action, Target: target, Text: text, HasText: text != ""}
}

// assignmentClick is the Assignment option (op3). Caught by
// click slot in TS, so forms whose definition drops the label
// still work; a labelled slot must say "Assignment".
func (s *shared) assignmentClick(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ClickType != 3 {
		return false
	}
	if len(event.Actions) >= 3 {
		if label := event.Actions[2]; label != "" && label != "Assignment" {
			return false
		}
	}
	master := s.masterForName(event.DefinitionName)
	if master == nil {
		return false
	}
	event.Handled = true
	p := event.Player
	if master.ID == mortimerID && s.current(p).Row == nil {
		s.offerChoice(p, master, event.NpcID)
		return true
	}
	if !s.assignmentTalk(p, master) && s.offersChoice(p, master) {
		s.openOffer(p, master, event.NpcID)
		return true
	}
	if s.assignmentTalk(p, master) && s.playAssignmentBranch(event) {
		return true
	}
	if s.current(p).Row == nil && s.playSteps(p, master, event.NPC, event.NpcID, func() []definition.DialogueStep {
		return s.assignmentSteps(p, master, false)
	}) {
		return true
	}
	s.say(p, event.NpcID, s.assignmentLine(p, master))
	return true
}

// assignmentSteps is the master's answer to an assignment
// asked for with no task held, as transcript steps: the task
// line and the menu after it, or the refusal. Nil when
// content offers a choice of tasks instead (the caller shows
// it once the talk has closed).
func (s *shared) assignmentSteps(p *game.Player, master *Master, praiseFirst bool) []definition.DialogueStep {
	if s.waitingElsewhere(p, master) {
		return []definition.DialogueStep{npcStep(choiceWaiting), endStep()}
	}
	if !s.meetsMaster(p, master) {
		return []definition.DialogueStep{npcStep(tooWeak(master)), endStep()}
	}
	if s.offersChoice(p, master) {
		return nil
	}
	result := s.assign(p, master)
	if result.Line == "" {
		return []definition.DialogueStep{npcStep(result.Refused), endStep()}
	}
	line := result.Line
	if praiseFirst {
		line = praise + " " + line
	}
	return []definition.DialogueStep{npcStep(line), s.afterTaskMenu(p, master)}
}

// praises reports whether this master's Talk-to assignment
// starts with the praise (Konar and Krystilia word theirs
// apart).
func praises(master *Master) bool {
	return !master.Locations && !master.Wilderness
}

// okaySteps is "Okay, great!" and the master's closing line.
func okaySteps(master *Master) []definition.DialogueStep {
	goodbye := goodLuck
	if master.Locations {
		goodbye = konarGoodLuck
	}
	return []definition.DialogueStep{playerStep(okayOption), npcStep(goodbye), endStep()}
}

// afterTaskMenu is the menu after a new task; cancelling is
// offered only while the player can pay for it.
func (s *shared) afterTaskMenu(p *game.Player, master *Master) definition.DialogueStep {
	tip := actionStep("slayer_task_tip", master.Names[0], "")
	tips := []definition.DialogueStep{playerStep(tipsOption), tip}
	if master.Wilderness {
		tips = append(tips, npcStep(wildernessTip))
	}
	tips = append(tips, playerStep("Great, thanks!"), endStep())
	options := []definition.DialogueOptionStep{{Text: tipsOption, Steps: tips}}
	if s.varbit(p, "slayer_points") >= s.cancelPrice(p) {
		// Konar's transcript has the player ask; at the other
		// masters the master answers the option.
		var ask []definition.DialogueStep
		if master.Locations {
			ask = []definition.DialogueStep{playerStep("Can I cancel that task?")}
		}
		steps := append(append([]definition.DialogueStep{}, ask...), actionStep(cancelAction, master.Names[0], ""))
		options = append(options, definition.DialogueOptionStep{Text: cancelTaskOption, Steps: steps})
	}
	if master.Locations {
		areaSteps := []definition.DialogueStep{playerStep(areaOption), tip}
		areaSteps = append(areaSteps, okaySteps(master)...)
		options = append(options, definition.DialogueOptionStep{Text: areaOption, Steps: areaSteps})
	}
	options = append(options, definition.DialogueOptionStep{Text: okayOption, Steps: okaySteps(master)})
	return definition.DialogueStep{Type: "choice", Options: options}
}

// playSteps plays steps through the dialogue engine as this
// master's talk (menus and stage directions work as in the
// transcripts). `build` runs only once the talk can start;
// when it gives nil, the offered choice of tasks shows
// instead.
func (s *shared) playSteps(p *game.Player, master *Master, npc *game.NPC, npcID int, build func() []definition.DialogueStep) bool {
	offered := false
	request := &game.StartNamedRequest{
		Player:   p,
		NPC:      npc,
		NPCID:    npcID,
		HasNPCID: npcID != 0 || npc != nil,
		// The definition rides on the request: the playback
		// renders an NPC line's speaker from
		// event.DefinitionID, and TS's npc-dialogue:start
		// handler resolves it from npcId (NpcDialogues.
		// plugin.js:1380-1381). Without it every built step
		// speaks as NPC id 0 ("Tool Leprechaun") — found live
		// in the Phase 54 assignment leg. Same shape as the
		// offer path below and the bank's talkToBanker.
		DefinitionName: master.Names[0],
		DefinitionID:   npcID,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			built := build()
			if built == nil {
				offered = true
			}
			return built
		},
	}
	s.api.EmitCustomEvent(plugins.NpcDialogueStartEventName, request)
	if offered {
		s.openOffer(p, master, npcID)
		return true
	}
	return request.Handled
}

// assignmentTalk reports whether Assignment says more than
// the task line, as the transcript's "I need another
// assignment." branch does (rsprox captures): Turael and Aya
// on a task, with their short "You're still hunting ..., you
// have N to go." and the offer to replace a task they
// wouldn't give (1445, 2965), and Krystilia's warning before
// the first Wilderness task (3279, 3434).
func (s *shared) assignmentTalk(p *game.Player, master *Master) bool {
	task := s.current(p)
	if task.Row != nil {
		return master.ReplacesTasks
	}
	return master.Wilderness && s.varbit(p, "slayer_wilderness_tasks_completed") == 0 &&
		!s.waitingElsewhere(p, master) && s.meetsMaster(p, master)
}

// playAssignmentBranch plays that branch of the master's
// transcript, without the player asking.
func (s *shared) playAssignmentBranch(event *plugins.NpcInteractionEvent) bool {
	request := &game.StartNamedRequest{
		Player:   event.Player,
		NPC:      event.NPC,
		NPCID:    event.NpcID,
		HasNPCID: event.NpcID != 0 || event.NPC != nil,
		// Definition on the request, as in playSteps above:
		// the playback renders the speaker from
		// event.DefinitionID; without it the branch speaks as
		// NPC id 0 ("Tool Leprechaun").
		DefinitionName: event.DefinitionName,
		DefinitionID:   event.NpcID,
		Variant:        assignmentVariant,
		HasVariant:     true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			option := findOption(steps, assignmentOption)
			if option == nil {
				return nil
			}
			var out []definition.DialogueStep
			for i, step := range option.Steps {
				if i == 0 && step.HasPlayer {
					continue
				}
				out = append(out, step)
			}
			return out
		},
	}
	s.api.EmitCustomEvent(plugins.NpcDialogueStartEventName, request)
	return request.Handled
}

// assignmentEvent is "slayer:assignment": the transcript's
// assignment step; fills in the master's line.
func (s *shared) assignmentEvent(payload any) {
	request, ok := payload.(*game.SlayerAssignmentEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	master := s.masterForName(request.NPCName)
	if master == nil {
		master = s.masterForName(request.Master)
	}
	if master == nil {
		return
	}
	p := request.Player
	if s.current(p).Row != nil {
		return
	}
	if s.waitingElsewhere(p, master) {
		request.Line = choiceWaiting
		return
	}
	if !s.meetsMaster(p, master) {
		request.Line = tooWeak(master)
		return
	}
	// A remote assignment or a quest's: no line, the choice
	// follows.
	if s.offersChoice(p, master) {
		npcID := request.NPCID
		if npcID == 0 {
			npcID = request.DefinitionID
		}
		s.offerLater(p, master, npcID)
		return
	}
	result := s.assign(p, master)
	if result.Line != "" {
		request.Line = result.Line
	} else {
		request.Line = result.Refused
	}
}

// taskTipEvent is "slayer:task-tip": where to find the task
// (Konar: the area's hint).
func (s *shared) taskTipEvent(payload any) {
	request, ok := payload.(*game.SlayerTaskTipEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	p := request.Player
	task := s.taskContextOf(p)
	if task.Task.Row == nil {
		return
	}
	if task.Area != nil && task.Area.Hint != "" {
		request.Line = task.Area.Hint
		return
	}
	if area := s.firstAreaHint(task.TaskID); area != "" {
		request.Line = area
		return
	}
	request.Line = "You'll find " + taskName(task.Task) + " in many places; your enchanted gem can tell you how many are left."
}

// firstAreaHint is the first area hint any master gives for
// this task (only Konar's rows have areas).
func (s *shared) firstAreaHint(taskID int) string {
	if s.tables == nil {
		return ""
	}
	for _, master := range s.tables.Masters {
		for _, entry := range master.Tasks {
			if entry.Task == nil || entry.Task.ID != taskID || len(entry.AreaRows) == 0 {
				continue
			}
			if area, ok := s.tables.Areas[entry.AreaRows[0]]; ok && area != nil && area.Hint != "" {
				return area.Hint
			}
		}
	}
	return ""
}

// --- Transcript conditions and stage directions ---

type conditionAnswer struct {
	pattern *regexp.Regexp
	answer  func(s *shared, p *game.Player, master *Master, task taskContext) bool
}

// slayerConditions are the masters' transcript conditions
// (Masters.Slayer.js: CONDITIONS), compiled once.
var slayerConditions = []conditionAnswer{
	{regexp.MustCompile(`^If the player doesn't have an assignment yet:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool { return task.Task.Row == nil }},
	{regexp.MustCompile(`^If the player already has an assignment:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool { return task.Task.Row != nil }},
	{regexp.MustCompile(`^If the player already has an assignment, and they have become ineligible`), func(_ *shared, _ *game.Player, _ *Master, _ taskContext) bool { return false }},
	{regexp.MustCompile(`^If the player has a high combat level:`), func(_ *shared, _ *game.Player, _ *Master, _ taskContext) bool { return false }},
	{regexp.MustCompile(`^If the player has disabled combat checking:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.varbit(p, "combat_level_reqs_disabled") == 1
	}},
	{regexp.MustCompile(`^If the player has enabled combat checking:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.varbit(p, "combat_level_reqs_disabled") != 1
	}},
	{regexp.MustCompile(`^If the assignment isn't on \w+'s task list:`), func(_ *shared, _ *game.Player, master *Master, task taskContext) bool {
		return task.Task.Row != nil && !onMastersList(master, task.Task)
	}},
	{regexp.MustCompile(`^If the assignment is on \w+'s task list:`), func(_ *shared, _ *game.Player, master *Master, task taskContext) bool {
		return task.Task.Row != nil && onMastersList(master, task.Task)
	}},
	{regexp.MustCompile(`^If the player already has an assignment from Krystilia:`), func(_ *shared, _ *game.Player, master *Master, task taskContext) bool {
		return task.Task.Row != nil && task.MasterID == master.ID
	}},
	{regexp.MustCompile(`^If the player already has an assignment from another slayer master:`), func(_ *shared, _ *game.Player, master *Master, task taskContext) bool {
		return task.Task.Row != nil && task.MasterID != master.ID
	}},
	{regexp.MustCompile(`^If the player has not received a Wilderness assignment before and does not have a current assignment:`), func(s *shared, p *game.Player, _ *Master, task taskContext) bool {
		return task.Task.Row == nil && s.varbit(p, "slayer_wilderness_tasks_completed") == 0
	}},
	{regexp.MustCompile(`^If this is the first time talking to Mortimer:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.varbit(p, "mortimer_introduction") == 0
	}},
	{regexp.MustCompile(`^If the player has talked to Mortimer before:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.varbit(p, "mortimer_introduction") == 1
	}},
	{regexp.MustCompile(`^If the task selected has a quantity modifier:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool {
		return task.Modifier != nil && task.Modifier.ID == modifierQuantity
	}},
	{regexp.MustCompile(`^If the task selected has a Slayer Point modifier:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool {
		return task.Modifier != nil && task.Modifier.ID == modifierPoints
	}},
	{regexp.MustCompile(`^If the task selected has a clue scroll modifier:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool {
		return task.Modifier != nil && task.Modifier.ID == modifierClues
	}},
	{regexp.MustCompile(`^If the task selected has a superior unique chance modifier:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool {
		return task.Modifier != nil && task.Modifier.ID == modifierSuperiorUniques
	}},
	{regexp.MustCompile(`^If the task selected has a Slayer experience modifier:`), func(_ *shared, _ *game.Player, _ *Master, task taskContext) bool {
		return task.Modifier != nil && task.Modifier.ID == modifierXP
	}},
	{regexp.MustCompile(`^Less than 25 tasks completed:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool { return s.mortimerCompleted(p) < 25 }},
	{regexp.MustCompile(`^25-39 tasks completed:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.mortimerCompleted(p) >= 25 && s.mortimerCompleted(p) < 40
	}},
	{regexp.MustCompile(`^40-49 tasks completed:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool {
		return s.mortimerCompleted(p) >= 40 && s.mortimerCompleted(p) < 50
	}},
	{regexp.MustCompile(`^50\+ tasks completed:`), func(s *shared, p *game.Player, _ *Master, _ taskContext) bool { return s.mortimerCompleted(p) >= 50 }},
}

func (s *shared) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.Definition == nil {
		return nil
	}
	master := s.masterForName(event.Definition.Name())
	if master == nil {
		return nil
	}
	task := s.taskContextOf(event.Player)
	for _, cond := range slayerConditions {
		if cond.pattern.MatchString(event.Text) {
			answer := cond.answer(s, event.Player, master, task)
			return &answer
		}
	}
	return nil
}

// fillLine fills the transcripts' blanks ("[amount]", "[task
// monster]", "[task streak amount]", Mortimer's "[X]").
func (s *shared) fillLine(payload any) {
	request, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	text := request.Text
	if !strings.Contains(text, "[") {
		return
	}
	if !strings.Contains(text, "[amount]") && !strings.Contains(text, "[number]") && !strings.Contains(text, "[task monster]") &&
		!strings.Contains(text, "[monster]") && !strings.Contains(text, "[task streak amount]") && !strings.Contains(text, "[X]") {
		return
	}
	master := s.masterForName(request.DefinitionName)
	if master == nil {
		return
	}
	p := request.Player
	task := s.taskContextOf(p)
	streak := s.varbit(p, "slayer_tasks_completed")
	wildernessStreak := s.varbit(p, "slayer_wilderness_tasks_completed")
	// Turael's offer names both streaks (rsprox: "standard
	// task streak of 1 ... Wilderness task streak of 13").
	text = strings.ReplaceAll(text, "Wilderness task streak of [task streak amount]", "Wilderness task streak of "+strconv.Itoa(wildernessStreak))
	text = strings.ReplaceAll(text, "[task streak amount]", strconv.Itoa(streak))
	text = strings.ReplaceAll(text, "[X]", strconv.Itoa(s.mortimerCompleted(p)))
	text = strings.ReplaceAll(text, "[amount]", strconv.Itoa(task.Count))
	text = strings.ReplaceAll(text, "[number]", strconv.Itoa(task.Count))
	text = strings.ReplaceAll(text, "[task monster]", taskName(task.Task))
	text = strings.ReplaceAll(text, "[monster]", taskName(task.Task))
	request.Text = text
}

// chosenLine is Mortimer's line for the task just picked:
// "[number]" is the modifier's value and the monster keeps
// its capital letters (rsprox captures: "Your new task is to
// kill 183 Aberrant Spectres.").
func chosenLine(task taskContext, text string) string {
	modifierValue := 0
	if task.Modifier != nil {
		modifierValue = task.Modifier.Max
	}
	displayName := ""
	if task.Task.Row != nil {
		displayName = task.Task.Row.DisplayName
	}
	text = strings.ReplaceAll(text, "[amount]", strconv.Itoa(task.Count))
	text = strings.ReplaceAll(text, "[number]", strconv.Itoa(modifierValue))
	text = strings.ReplaceAll(text, "[task monster]", displayName)
	return text
}

func (s *shared) setCombatChecks(p *game.Player, on bool) {
	value := 1
	if on {
		value = 0
	}
	s.setVarbitNamed(p, "combat_level_reqs_disabled", value)
}

func (s *shared) dialogueAction(payload any) {
	request, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	master := s.masterForName(request.DefinitionName)
	if master == nil {
		return
	}
	p := request.Player
	text := request.Text
	if strings.Contains(text, "will now take the player's combat level into account") {
		s.setCombatChecks(p, true)
		request.Handled = true
		request.Steps = []definition.DialogueStep{}
		return
	}
	if strings.Contains(text, "will no longer take the player's combat level into account") {
		s.setCombatChecks(p, false)
		request.Handled = true
		request.Steps = []definition.DialogueStep{}
		return
	}
	if master.ID == mortimerID && s.mortimerAction(request, master) {
		return
	}
	if request.Action == "slayer_assignment" && s.current(p).Row == nil {
		request.Handled = true
		steps := s.assignmentSteps(p, master, praises(master) && strings.HasPrefix(text, praise))
		if steps != nil {
			request.Steps = steps
		} else {
			request.End = true
			npcID := request.NPCID
			if npcID == 0 {
				npcID = request.DefinitionID
			}
			request.After = func() { s.offerLater(p, master, npcID) }
		}
		return
	}
	if request.Action == cancelAction {
		cancel := &SlayerCancelTaskEvent{Player: p, Quiet: true}
		s.ask("slayer:cancel-task", cancel)
		request.Handled = true
		if cancel.Cancelled {
			steps := []definition.DialogueStep{npcStep(taskCancelled)}
			steps = append(steps, okaySteps(master)...)
			request.Steps = steps
		} else {
			request.Steps = []definition.DialogueStep{endStep()}
		}
		return
	}
	if request.Action == "open_shop" && request.Target == "Slayer Rewards" {
		// End the talk first: closing it closes every
		// interface, the Rewards one included.
		request.Handled = true
		request.End = true
		request.After = func() { s.openRewards(p, master.ID) }
		return
	}
	if taskTipPattern.MatchString(text) {
		tip := &game.SlayerTaskTipEvent{Player: p, Master: master.Names[0]}
		s.taskTipEvent(tip)
		request.Handled = true
		if tip.Line != "" {
			request.Steps = []definition.DialogueStep{npcStep(tip.Line)}
		} else {
			request.Steps = []definition.DialogueStep{}
		}
		return
	}
	// Turael's "Yes, please." to replacing a task he wouldn't
	// give (the Wiki has no text after it).
	if request.Step.Type == "missing" {
		if v, ok := attr(p, replaceAttribute).(int); ok && v == master.ID {
			delAttr(p, replaceAttribute)
			request.Handled = true
			line, ok := s.replaceTask(p, master)
			if ok && line != "" {
				if s.current(p).Row != nil {
					request.Steps = []definition.DialogueStep{npcStep(line), s.afterTaskMenu(p, master)}
				} else {
					request.Steps = []definition.DialogueStep{npcStep(line)}
				}
			} else {
				request.End = true
				npcID := request.NPCID
				if npcID == 0 {
					npcID = request.DefinitionID
				}
				request.After = func() { s.offerLater(p, master, npcID) }
			}
		}
	}
}

// mortimerAction is Mortimer's stage directions: the task
// choice (ends the talk; the pick plays the rest), the line
// for the picked task, the Slayer XP modifier's line and
// cancelling (the Wiki has neither).
func (s *shared) mortimerAction(request *game.NpcDialogueActionEvent, master *Master) bool {
	p := request.Player
	if request.Action == "open_interface" && request.Target == "Slayer Task Choice" {
		request.Handled = true
		request.End = true
		npcID := request.NPCID
		if npcID == 0 {
			npcID = request.DefinitionID
		}
		request.After = func() { s.offerChoice(p, master, npcID) }
		return true
	}
	task := s.taskContextOf(p)
	if request.Action == "slayer_assignment" && task.Task.Row != nil {
		request.Handled = true
		request.Steps = []definition.DialogueStep{npcStep(chosenLine(task, request.Text))}
		return true
	}
	if request.Step.Type != "missing" {
		return false
	}
	if _, ok := attr(p, cancelAttribute).(bool); ok {
		delAttr(p, cancelAttribute)
		request.Handled = true
		request.End = true
		request.After = func() { s.ask("slayer:cancel-task", &SlayerCancelTaskEvent{Player: p}) }
		return true
	}
	if task.Modifier != nil && task.Modifier.ID == modifierXP {
		request.Handled = true
		request.Steps = []definition.DialogueStep{npcStep(chosenLine(task, xpModifierLine))}
		return true
	}
	return false
}

// taskChosen is after a pick (Choice.Slayer.js): Mortimer's
// transcript from the step after the task choice, or just
// the task's line if the transcript can't be played.
func (s *shared) taskChosen(payload any) {
	event, ok := payload.(*SlayerTaskChosenEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	npcID := event.NPCID
	var master *Master
	if s.tables != nil {
		master = s.tables.Masters[event.MasterID]
	}
	masterName := ""
	if master != nil {
		masterName = master.Names[0]
	}
	request := &game.StartNamedRequest{
		Player:         p,
		NPCID:          npcID,
		HasNPCID:       npcID != 0,
		DefinitionName: masterName,
		DefinitionID:   npcID,
		Variant:        "standard-dialogue",
		HasVariant:     true,
		Select:         s.afterTaskChoice,
	}
	if npcID != 0 {
		s.api.EmitCustomEvent(plugins.NpcDialogueStartEventName, request)
	}
	if request.Handled {
		return
	}
	task := s.current(p)
	if task.Row != nil {
		p.SendMessage("Your new task is to kill " + strconv.Itoa(s.count(p)) + " " + task.Row.DisplayName + ".")
	}
}

// afterTaskChoice is the steps after "Slayer Task Choice" in
// the "I need another assignment." branch. Their "continue"
// jumps lead to the rewards menu in the Wiki's export, while
// live goes on to the tips/cancel menu, so they are left out.
func (s *shared) afterTaskChoice(steps []definition.DialogueStep) []definition.DialogueStep {
	option := findOption(steps, assignmentOption)
	if option == nil {
		return nil
	}
	var branch *definition.DialogueStep
	for i := range option.Steps {
		step := &option.Steps[i]
		if step.Type == "condition" && strings.Contains(step.Text, "doesn't have an assignment yet") {
			branch = step
			break
		}
	}
	if branch == nil {
		return nil
	}
	at := -1
	for i := range branch.Steps {
		if branch.Steps[i].Action == "open_interface" {
			at = i
			break
		}
	}
	if at < 0 {
		return nil
	}
	rest := branch.Steps[at+1:]
	var out []definition.DialogueStep
	for _, step := range rest {
		if step.Type == "condition" {
			var inner []definition.DialogueStep
			for _, s2 := range step.Steps {
				if s2.Type != "jump" {
					inner = append(inner, s2)
				}
			}
			step.Steps = inner
		}
		out = append(out, step)
	}
	return out
}

// findOption finds an option by its label, recursing into
// option branches and nested steps.
func findOption(steps []definition.DialogueStep, text string) *definition.DialogueOptionStep {
	for i := range steps {
		step := &steps[i]
		for j := range step.Options {
			option := &step.Options[j]
			if option.Text == text {
				return option
			}
			if deeper := findOption(option.Steps, text); deeper != nil {
				return deeper
			}
		}
		if nested := findOption(step.Steps, text); nested != nil {
			return nested
		}
	}
	return nil
}

// replaceTask replaces a task from another master's list;
// the standard streak resets (Wiki). Returns the line, or
// ("", false) when content offers a choice instead (the
// caller shows it).
func (s *shared) replaceTask(p *game.Player, master *Master) (string, bool) {
	s.clear(p)
	s.setVarbitNamed(p, "slayer_tasks_completed", 0)
	// Nil when content offers a choice instead (the caller
	// shows it).
	if s.offersChoice(p, master) {
		return "", false
	}
	result := s.assign(p, master)
	if result.Line != "" {
		return result.Line, true
	}
	return result.Refused, true
}

// dialogueChoice is "npc-dialogue:choice": Mortimer's
// introduction and cancel, Talk-to's assignment, Turael's
// replacement offer.
func (s *shared) dialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	master := s.masterForName(event.DefinitionName)
	if master != nil && master.ID == mortimerID {
		// His introduction ends at the first menu; the next
		// talk is the short greeting.
		if s.varbit(event.Player, "mortimer_introduction") == 0 {
			s.setVarbitNamed(event.Player, "mortimer_introduction", 1)
		}
		if event.Option == cancelOption {
			setAttr(event.Player, cancelAttribute, true)
		} else {
			delAttr(event.Player, cancelAttribute)
		}
		return
	}
	if master != nil && event.Option == assignmentOption && s.talkToAssignment(event, master) {
		return
	}
	if master == nil || !master.ReplacesTasks {
		return
	}
	offered := event.Option == "Yes, please." && s.current(event.Player).Row != nil
	if offered {
		setAttr(event.Player, replaceAttribute, master.ID)
	} else {
		delAttr(event.Player, replaceAttribute)
	}
}

// talkToAssignment is Talk-to's "I need another assignment."
// with no task: the player's line, then the assignment
// (dialogueAction answers its step). Krystilia's warning
// before a first Wilderness task stays her transcript's.
func (s *shared) talkToAssignment(event *game.NpcDialogueChoiceEvent, master *Master) bool {
	p := event.Player
	if s.current(p).Row != nil {
		return false
	}
	if master.Wilderness && s.varbit(p, "slayer_wilderness_tasks_completed") == 0 {
		return false
	}
	text := ""
	if praises(master) {
		text = praise
	}
	steps := []definition.DialogueStep{
		playerStep(assignmentOption),
		actionStep("slayer_assignment", master.Names[0], text),
	}
	npcID := event.NPCID
	if npcID == 0 {
		npcID = event.DefinitionID
	}
	if !s.playSteps(p, master, event.NPC, npcID, func() []definition.DialogueStep { return steps }) {
		return false
	}
	event.End = true
	return true
}

// dialogueVariant is Steve's Slayer-master form: it plays his
// master's talk; the wyvern-cave Steve keeps his own.
func (s *shared) dialogueVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil {
		return nil
	}
	id := event.NpcID
	if event.Definition != nil {
		id = event.Definition.ID()
	}
	if id == 0 {
		return nil
	}
	steveID, ok := s.tables.NPCIDs["slayer_master_steve"]
	if !ok || id != steveID {
		return nil
	}
	return plugins.DialogueVariant(steveMasterVariant)
}

// trade is Trade (op4): the equipment shop, for forms the
// shops.json binding misses (Nieve 1455).
func (s *shared) trade(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || s.masterForName(event.DefinitionName) == nil {
		return false
	}
	core := s.api.Core()
	if core == nil {
		return false
	}
	registry := core.ShopDefinition()
	manager := core.ShopManager()
	if registry == nil || manager == nil {
		return false
	}
	var shopID int
	found := 0
	for _, shop := range registry.All() {
		if shop.Name() == equipmentShopName {
			shopID = shop.ID()
			found++
		}
	}
	if found != 1 {
		return false
	}
	return manager.Open(event.Player, shopID, true)
}

// rewardsOption is Rewards (op5): the rewards interface
// (Rewards.Slayer.js).
func (s *shared) rewardsOption(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	master := s.masterForName(event.DefinitionName)
	if master == nil {
		return false
	}
	s.openRewards(event.Player, master.ID)
	return true
}

// registerMasters wires Masters.
func (s *shared) registerMasters() {
	s.api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Trade":   s.trade,
		"Rewards": s.rewardsOption,
	})
	if s.tables != nil {
		for name := range s.tables.MasterByName {
			s.api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
				"Assignment": s.assignmentClick,
			})
		}
	}
	s.api.OnNpcDialogueCondition(s.answerCondition)
	s.api.OnNpcDialogueVariant(s.dialogueVariant)
	s.api.OnCustomEvent("slayer:assignment", s.assignmentEvent)
	s.api.OnCustomEvent("slayer:task-tip", s.taskTipEvent)
	s.api.OnCustomEvent(plugins.NpcDialogueLineEventName, s.fillLine)
	s.api.OnCustomEvent(plugins.NpcDialogueActionEventName, s.dialogueAction)
	s.api.OnCustomEvent(plugins.NpcDialogueChoiceEventName, s.dialogueChoice)
	s.api.OnCustomEvent("slayer:task-chosen", s.taskChosen)
}
