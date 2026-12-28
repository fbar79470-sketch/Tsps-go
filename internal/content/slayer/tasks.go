package slayer

// Tasks (Tasks.Slayer.js): assigning, counting kills,
// completing, cancelling.
//
// Assignment: a master assigns from its slayer_master_task
// rows whose task the player has the Slayer, combat (unless
// combat checks are off, Krystilia never checks) and stat
// levels for, whose required unlock is bought, that no bought
// unlock removes, and that the player hasn't blocked. One is
// picked by weight, its amount from min..max, or the extension
// range with its unlock. The "Boss" task picks one of the boss
// tasks the player qualifies for. Konar picks one of the task's
// areas (varp slayer_area).
//
// A kill counts when the NPC counts for the task
// (Data.npcCountsFor); Konar's must be in her area,
// Krystilia's in the Wilderness. Slayer XP is the monster's
// hitpoints. The completion message's XP total is the
// slayer:task-xp attribute (whole XP; see the package header).
//
// Deviations (see also slayer.go):
//   - The TS killModifiers WeakMap is NOT ported: the drops
//     roll runs before Slayer's death handler (hub registration
//     order), so killBoost computes from the player's live
//     task. If a future reordering clears the task first, the
//     modifier would be lost.
//   - The Slayer cape perk (skillcape:has-perk) has no Go
//     handlers, so hasSlayerCape is always false: the cape
//     combat-bypass and the 10% task repeat never fire.
//   - clueChance cannot push a rule: TS pushes
//     { pattern: /^clue scroll/i, multiplier: boost }, but
//     Go's TertiaryChanceRule has no multiplier field — it
//     REPLACES the table rate with 1-in-OutOf, and the table
//     rate is not in the event. The handler is registered and
//     computes the boost, but pushes nothing; Mortimer's clue
//     modifier therefore does not affect clue scroll rolls
//     until a multiplier carrier is added to the rule.
//     Recorded as a gap-37 residual.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// taskXPAttribute is the Slayer XP gained on the current
	// task, for the completion message (TASK_XP_ATTRIBUTE).
	taskXPAttribute = "slayer:task-xp"
	// previousTaskAttribute is the last task assigned
	// (PREVIOUS_TASK_ATTRIBUTE), which a Slayer cape may
	// offer again.
	previousTaskAttribute = "slayer:previous-task"
	// capeRepeatChance is the 10% repeat chance with a Slayer
	// cape (CAPE_REPEAT_CHANCE).
	capeRepeatChance = 0.1
	// bossAmountMin/Max is the Boss task kill range
	// (BOSS_AMOUNT: 3-35).
	bossAmountMin = 3
	bossAmountMax = 35
)

const completeMessage = "<col=ef1020>You have completed your task! You killed</col> {amount} {name}<col=ef1020>. You gained</col> {xp} xp<col=ef1020>."
const freeTaskMessage = "<col=ef1020>You've completed </col>{streak} {tasks}<col=ef1020> and will need </col>{more} more<col=ef1020> before you start receiving Slayer points; return to a Slayer master.</col>"
const pointsMessage = "<col=ef1020>You've completed </col>{streak} tasks <col=ef1020>and received </col>{points} points<col=ef1020>, giving you a total of </col>{total}<col=ef1020>; return to a Slayer master.</col>"
const mortimerPointsMessage = "<col=ef1020>You've completed </col>{streak} Mortimer tasks<col=ef1020> and received </col>{points} points<col=ef1020>, giving you a total of </col>{total}<col=ef1020>; return to a Slayer master.</col>"
const mortimerNoPointsMessage = "<col=ef1020>You've completed </col>{streak} Mortimer tasks<col=ef1020>; return to a Slayer master.</col>"
const noPointsMasterMessage = "<col=ef1020>You've completed </col>{streak} tasks<col=ef1020>. You'll be eligible to earn reward points if you complete tasks from a more advanced Slayer Master."

// taskContext is a player's current task with its live
// details (Tasks.Slayer.js: current).
type taskContext struct {
	Task     Task
	TaskID   int // the slayer_task id (98 for a Boss task)
	Count    int
	Original int
	MasterID int
	Area     *AreaRow
	Modifier *ModifierRange
}

// taskContextOf builds the current task context.
func (s *shared) taskContextOf(p *game.Player) taskContext {
	task := s.current(p)
	return taskContext{
		Task:     task,
		TaskID:   s.varp(p, "slayer_target"),
		Count:    s.count(p),
		Original: s.varp(p, "slayer_count_original"),
		MasterID: s.currentMasterID(p),
		Area:     s.currentArea(p),
		Modifier: s.modifier(p),
	}
}

// taskName is the task's name as masters say it in "still
// hunting": lowercase (Tasks.Slayer.js: taskName).
func taskName(task Task) string {
	if task.Row == nil {
		return ""
	}
	if task.Row.Name != "" {
		return task.Row.Name
	}
	return strings.ToLower(task.Row.DisplayName)
}

// modifierBoost is 1 + the modifier's percentage when the
// task has this modifier (clue, superior, XP), else 1.
func modifierBoost(task taskContext, id int) float64 {
	if task.Modifier != nil && task.Modifier.ID == id {
		return 1 + float64(task.Modifier.Max)/100
	}
	return 1
}

// killBoost is the boost a modifier gives a kill of this NPC
// (clue scrolls, superior uniques): the task it was killed
// on, or the player's task if it counts for it. (TS reads a
// killModifiers WeakMap first; not ported — see the file
// header. The fallback is the live task.)
func (s *shared) killBoost(p *game.Player, npc *game.NPC, id int) float64 {
	task := s.taskContextOf(p)
	if s.countsFor(task, npc, p) {
		return modifierBoost(task, id)
	}
	return 1
}

// hasSlayerCape asks skillcape:has-perk for a worn Slayer
// cape (or max cape), or with inventory a carried one. It
// always returns false in Go: SkillCapes is not ported, so
// the event has no handlers (equipment_effects.go). Recorded
// as a deviation in slayer.go.
func (s *shared) hasSlayerCape(p *game.Player, inventory bool) bool {
	req := &game.SkillcapePerkRequest{Player: p, Skill: "SLAYER", Inventory: inventory}
	s.ask(game.SkillcapeHasPerkEventName, req)
	return req.Result
}

// clientSkill converts a cache client stat id to a game
// skill constant (Tasks.Slayer.js: meetsStats — the client's
// stat ids index Skill.values()). Construction/Hunter swap
// on the wire only: client id 21 is Hunter, 22 is
// Construction (skills.go); every other id is its own
// index.
func clientSkill(clientID int) int {
	switch clientID {
	case 21:
		return game.SkillHunter
	case 22:
		return game.SkillConstruction
	}
	return clientID
}

// meetsStats reports whether the player meets a task's stat
// requirements (Tasks.Slayer.js: meetsStats). Stat ids are
// the client's stat ids, which index Skill.values() — the
// game skill constants are in that order (Slayer is 18).
func meetsStats(p *game.Player, task *TaskRow) bool {
	if task == nil {
		return false
	}
	for _, req := range task.StatsAll {
		if maxSkillLevel(p, clientSkill(req.Skill)) < req.Level {
			return false
		}
	}
	if len(task.StatsAny) == 0 {
		return true
	}
	for _, req := range task.StatsAny {
		if maxSkillLevel(p, clientSkill(req.Skill)) >= req.Level {
			return true
		}
	}
	return false
}

// meetsQuests reports whether the player meets a task's quest
// gate (Tasks.Slayer.js: meetsQuests): any one complete, or
// only started for the ones the Wiki needs partly done. A
// quest no plugin answers for (not in Go yet) doesn't block
// the task: any true passes, all unanswered passes, otherwise
// it fails. See questStateQuery in state.go for why the query
// is tri-state.
func (s *shared) meetsQuests(p *game.Player, taskID int) bool {
	if s.tables == nil {
		return true
	}
	needs := s.tables.TaskQuests(taskID)
	if needs == nil {
		return true
	}
	anyAnswered := false
	for _, key := range needs.Any {
		var value, answered bool
		if needs.Started {
			value, answered = s.hasQuestStarted(p, key)
		} else {
			value, answered = s.hasQuestCompleted(p, key)
		}
		if answered {
			anyAnswered = true
			if value {
				return true
			}
		}
	}
	return !anyAnswered
}

// bossChoices returns the boss tasks the player has the levels
// for (their Slayer levels are stat requirements), and only
// the master's own when it has a list (Krystilia's Wilderness
// bosses).
func (s *shared) bossChoices(p *game.Player, master *Master) []int {
	if s.tables == nil {
		return nil
	}
	var own map[int]bool
	if master != nil && master.Bosses != nil {
		own = make(map[int]bool, len(master.Bosses))
		for _, id := range master.Bosses {
			own[id] = true
		}
	}
	var out []int
	for bossID, task := range s.tables.Bosses {
		if own != nil && !own[bossID] {
			continue
		}
		if meetsStats(p, task) {
			out = append(out, bossID)
		}
	}
	return out
}

// checksCombat reports whether the combat-level requirement
// applies (Tasks.Slayer.js: checksCombat): Krystilia never
// checks, nor when the player disabled combat checks, nor
// with a Slayer cape (always false in Go — see hasSlayerCape).
func (s *shared) checksCombat(p *game.Player, master *Master) bool {
	if master != nil && master.ID == krystiliaID {
		return false
	}
	if s.varbit(p, "combat_level_reqs_disabled") == 1 {
		return false
	}
	return !s.hasSlayerCape(p, false)
}

// eligible reports whether the player may get this row from
// this master (Tasks.Slayer.js: eligible).
func (s *shared) eligible(p *game.Player, master *Master, entry *MasterTaskRow, blocked map[int]bool) bool {
	if entry == nil || entry.Task == nil {
		return false
	}
	task := entry.Task
	if entry.HasUnlock && !s.hasUnlockRow(p, entry.UnlockRow) {
		return false
	}
	if task.HasBlockedByUnlock && s.unlockActive(p, task.BlockedByUnlockRow) {
		return false
	}
	if blocked[task.ID] {
		return false
	}
	if task.ID == bossTaskID {
		return len(s.bossChoices(p, master)) > 0
	}
	if maxSkillLevel(p, game.SkillSlayer) < s.tables.TaskLevel(task.ID) {
		return false
	}
	if s.checksCombat(p, master) && combatLevel(p) < task.MinCombat {
		return false
	}
	return meetsStats(p, task) && s.meetsQuests(p, task.ID)
}

// meetsMaster reports whether a player may get tasks from
// this master at all (Tasks.Slayer.js: meetsMaster): the
// master's combat and Slayer levels (a Slayer cape bypasses
// the combat level — always false in Go).
func (s *shared) meetsMaster(p *game.Player, master *Master) bool {
	if master == nil {
		return false
	}
	combat := combatLevel(p) >= master.Combat || s.hasSlayerCape(p, false)
	return combat && maxSkillLevel(p, game.SkillSlayer) >= master.Slayer
}

// weightedPick picks one entry by weight (Tasks.Slayer.js:
// weightedPick). A zero total falls through to the last
// entry, as TS does.
func (s *shared) weightedPick(entries []*MasterTaskRow) *MasterTaskRow {
	total := 0
	for _, entry := range entries {
		if entry.Weight > 0 {
			total += entry.Weight
		}
	}
	roll := int(s.float() * float64(total))
	for _, entry := range entries {
		weight := entry.Weight
		if weight < 0 {
			weight = 0
		}
		roll -= weight
		if roll < 0 {
			return entry
		}
	}
	return entries[len(entries)-1]
}

// between rolls an inclusive integer in [min, max].
func (s *shared) between(min, max int) int {
	if max <= min {
		return min
	}
	return min + int(s.float()*float64(max-min+1))
}

// rollBoss picks one of the boss tasks the player qualifies
// for from this master (and `allowed` lets through), by boss
// id (Tasks.Slayer.js: rollBoss). 0 when there is none.
func (s *shared) rollBoss(p *game.Player, allowed func(*TaskRow) bool, master *Master) int {
	bosses := s.bossChoices(p, master)
	if allowed != nil {
		var filtered []int
		for _, id := range bosses {
			if allowed(s.tables.Bosses[id]) {
				filtered = append(filtered, id)
			}
		}
		bosses = filtered
	}
	if len(bosses) == 0 {
		return 0
	}
	return bosses[int(s.float()*float64(len(bosses)))]
}

// rollAmount returns a task's amount: the boss range,
// min..max, or the extension range with its unlock
// (Tasks.Slayer.js: rollAmount).
func (s *shared) rollAmount(p *game.Player, entry *MasterTaskRow, bossID int) int {
	if bossID != 0 {
		return s.between(bossAmountMin, bossAmountMax)
	}
	extension := entry.Task.Extension
	extended := extension != nil && s.unlockActive(p, extension.UnlockRow)
	if extended && !extension.Additive {
		return s.between(extension.Min, extension.Max)
	}
	amount := s.between(entry.Min, entry.Max)
	if extended {
		amount += s.between(extension.Min, extension.Max)
	}
	return amount
}

// pickArea picks one of a task row's areas (Tasks.Slayer.js:
// pickArea), or nil.
func (s *shared) pickArea(entry *MasterTaskRow) *AreaRow {
	if s.tables == nil {
		return nil
	}
	var areas []*AreaRow
	for _, row := range entry.AreaRows {
		if area := s.tables.Areas[row]; area != nil {
			areas = append(areas, area)
		}
	}
	if len(areas) == 0 {
		return nil
	}
	return areas[int(s.float()*float64(len(areas)))]
}

// assignResult is the result of assign/assignPicked/
// assignChosen: the master's line, or a refusal.
type assignResult struct {
	Line    string
	Refused string
}

// assign gives the player a task from this master
// (Tasks.Slayer.js: assign). Returns { line } with the
// master's line, or { refused: line } when the master has
// nothing for them. The caller checks the existing task.
func (s *shared) assign(p *game.Player, master *Master) assignResult {
	if s.tables == nil || master == nil {
		return assignResult{Refused: "No Slayer data is loaded."}
	}
	blocked := make(map[int]bool)
	for _, id := range s.blockedTaskIDs(p, master) {
		blocked[id] = true
	}
	var choices []*MasterTaskRow
	for _, entry := range master.Tasks {
		if s.eligible(p, master, entry, blocked) {
			choices = append(choices, entry)
		}
	}
	if len(choices) == 0 {
		return assignResult{Refused: fmt.Sprintf("%s was unable to give you a Slayer task. Please try again later.", master.Names[0])}
	}
	var previous *MasterTaskRow
	if prev, ok := attrInt(p, previousTaskAttribute); ok {
		for _, entry := range choices {
			if entry.Task.ID == prev {
				previous = entry
				break
			}
		}
	}
	var entry *MasterTaskRow
	if previous != nil && s.hasSlayerCape(p, true) && s.float() < capeRepeatChance {
		entry = previous
	} else {
		entry = s.weightedPick(choices)
	}
	bossID := 0
	if entry.Task.ID == bossTaskID {
		bossID = s.rollBoss(p, nil, master)
	}
	return assignResult{Line: s.assignLine(p, master, entry, bossID, 0, nil)}
}

// assignLine sets the task (Konar's with one of its areas)
// and returns the master's line for it (Tasks.Slayer.js:
// assignLine). `amount` is a kill count the player chose
// (Offer); without it the count is rolled. `modifier` is a
// Mortimer modifier (Choice); without it there is none.
func (s *shared) assignLine(p *game.Player, master *Master, entry *MasterTaskRow, bossID int, amount int, modifier *ModifierRange) string {
	var area *AreaRow
	if master.Locations {
		area = s.pickArea(entry)
	}
	set := s.setTask(p, master, entry, bossID, area, modifier, amount)
	name := set.Task.Row.DisplayName
	if area != nil {
		return fmt.Sprintf("You are to bring balance to %d %s %s.", set.Amount, name, area.Text)
	}
	return fmt.Sprintf("Your new task is to kill %d %s.", set.Amount, name)
}

// assignPicked is a task the player picked from an offer,
// with the kill count they chose (Tasks.Slayer.js:
// assignPicked).
func (s *shared) assignPicked(p *game.Player, master *Master, entry *MasterTaskRow, bossID int, amount int) string {
	return s.assignLine(p, master, entry, bossID, amount, nil)
}

// assignChosen is Mortimer's chosen task: the row, its boss
// and its modifier (Tasks.Slayer.js: assignChosen).
func (s *shared) assignChosen(p *game.Player, master *Master, entry *MasterTaskRow, bossID int, modifier *ModifierRange) string {
	return s.assignLine(p, master, entry, bossID, 0, modifier)
}

// setTaskResult is what setTask set.
type setTaskResult struct {
	Task   Task
	Amount int
}

// setTask sets the task (Tasks.Slayer.js: setTask). A Mortimer
// modifier is set first; a quantity modifier then changes the
// count the base roll set (the original count stays the base
// roll).
func (s *shared) setTask(p *game.Player, master *Master, entry *MasterTaskRow, bossID int, area *AreaRow, modifier *ModifierRange, chosenAmount int) setTaskResult {
	setAttr(p, previousTaskAttribute, entry.Task.ID)
	task := entry.Task
	if bossID != 0 {
		if row, ok := s.tables.Bosses[bossID]; ok && row != nil {
			task = row
		}
	}
	base := chosenAmount
	if base <= 0 {
		base = s.rollAmount(p, entry, bossID)
	}
	if modifier != nil {
		s.setVarbitNamed(p, "slayer_modifier_id", modifier.ID)
		s.setVarbitNamed(p, "slayer_modifier_value", modifier.Max)
		negative := 0
		if modifier.Negative {
			negative = 1
		}
		s.setVarbitNamed(p, "slayer_modifier_negative", negative)
	} else {
		s.setVarbitNamed(p, "slayer_modifier_id", 0)
		s.setVarbitNamed(p, "slayer_modifier_value", 0)
		s.setVarbitNamed(p, "slayer_modifier_negative", 0)
	}
	s.setVarbitNamed(p, "slayer_master", master.ID)
	s.setVarbitNamed(p, "slayer_target_bossid", bossID)
	areaID := 0
	if area != nil {
		areaID = area.ID
	}
	s.setVarpNamed(p, "slayer_count_original", base)
	s.setVarpNamed(p, "slayer_count", base)
	s.setVarpNamed(p, "slayer_target", entry.Task.ID)
	s.setVarpNamed(p, "slayer_area", areaID)
	amount := base
	if modifier != nil && modifier.ID == modifierQuantity {
		amount = base + modifier.Max
		if modifier.Negative {
			amount = base - modifier.Max
		}
		if amount < 1 {
			amount = 1
		}
		s.setVarpNamed(p, "slayer_count", amount)
	}
	s.ask("slayer:task-assigned", &SlayerTaskAssignedEvent{Player: p, Task: Task{Row: task, BossID: bossID}, Master: master.ID})
	return setTaskResult{Task: Task{Row: task, BossID: bossID}, Amount: amount}
}

// stillHunting is the line a master says about the current
// task (Tasks.Slayer.js: stillHunting).
func (s *shared) stillHunting(p *game.Player, task taskContext) string {
	if task.Area != nil {
		return fmt.Sprintf("You're currently assigned to bring balance to %s %s; you have %d more to go. Your reward point tally is %d.", taskName(task.Task), task.Area.Text, task.Count, s.points(p))
	}
	return fmt.Sprintf("You're still hunting %s; you have %d to go. Come back when you've finished your task.", taskName(task.Task), task.Count)
}

// clear ends the current task without a reward (cancelling,
// Turael's replacement — Tasks.Slayer.js: clear). The master
// varbit is NOT cleared (TS leaves it: the last master is
// what ::slayertask defaults to).
func (s *shared) clear(p *game.Player) {
	delAttr(p, taskXPAttribute)
	s.setVarbitNamed(p, "slayer_target_bossid", 0)
	s.setVarbitNamed(p, "slayer_modifier_id", 0)
	s.setVarbitNamed(p, "slayer_modifier_value", 0)
	s.setVarbitNamed(p, "slayer_modifier_negative", 0)
	s.setVarpNamed(p, "slayer_count", 0)
	s.setVarpNamed(p, "slayer_target", 0)
	s.setVarpNamed(p, "slayer_count_original", 0)
	s.setVarpNamed(p, "slayer_area", 0)
}

// --- Kills ----------------------------------------------------

// countsForTarget reports whether a kill of this NPC (where
// it died) counts for the task (Tasks.Slayer.js:
// countsForTarget): the name/id match, Krystilia's in the
// Wilderness, and the Konar area match (with the
// slayer:task-area-match escape hatch for encounters).
func (s *shared) countsForTarget(task taskContext, id int, name string, loc game.Location, npc *game.NPC, p *game.Player) bool {
	if task.Task.Row == nil {
		return false
	}
	var matches bool
	if task.TaskID == bossTaskID {
		matches = s.tables.IsBossNPC(task.Task.BossID, name)
	} else {
		matches = s.tables.NPCCountsFor(task.TaskID, id, name)
	}
	if !matches {
		return false
	}
	if task.MasterID == krystiliaID && !s.inWilderness(loc) {
		return false
	}
	return s.matchesTaskArea(task, id, loc, npc, p)
}

// matchesTaskArea is the Konar area check with the
// slayer:task-area-match escape hatch (Tasks.Slayer.js:
// matchesTaskArea). The default is false for an NPC outside
// its task area; id-only or alternate-location queries keep
// the ordinary area result.
func (s *shared) matchesTaskArea(task taskContext, id int, loc game.Location, npc *game.NPC, p *game.Player) bool {
	if task.Area == nil || InArea(task.Area, loc.X, loc.Y) {
		return true
	}
	if npc == nil || npc.ContentID() != id {
		return false
	}
	actual := npc.Location()
	if actual.X != loc.X || actual.Y != loc.Y || actual.Z != loc.Z {
		return false
	}
	req := &SlayerTaskAreaMatchEvent{Player: p, NPC: npc, Area: task.Area, Location: loc, Allowed: false}
	s.ask("slayer:task-area-match", req)
	return req.Allowed
}

// countsFor reports whether a kill of this NPC counts for the
// player's task (Tasks.Slayer.js: countsFor): an encounter
// may exclude this exact NPC instance first
// (slayer:target-eligible).
func (s *shared) countsFor(task taskContext, npc *game.NPC, p *game.Player) bool {
	if npc == nil || task.Task.Row == nil {
		return false
	}
	req := &SlayerTaskEvent{Player: p, NPC: npc, NpcID: npc.ContentID(), Location: npc.Location(), Eligible: true}
	s.ask("slayer:target-eligible", req)
	if !req.Eligible {
		return false
	}
	return s.countsForTarget(task, npc.ContentID(), s.npcName(npc), npc.Location(), npc, p)
}

// alwaysOnTask reports whether a Slayer monster the player's
// task does not cover still counts as on task
// (slayer:always-on-task — a league relic). Task credit then
// gives the monster's Slayer XP and its superior, without
// counting down the task.
func (s *shared) alwaysOnTask(p *game.Player, npc *game.NPC, npcID int, name string) bool {
	if p == nil || s.tables == nil || !s.tables.IsTaskMonster(npcID, name) {
		return false
	}
	if npc != nil {
		req := &SlayerTaskEvent{Player: p, NPC: npc, NpcID: npc.ContentID(), Location: npc.Location(), Eligible: true}
		s.ask("slayer:target-eligible", req)
		if !req.Eligible {
			return false
		}
	}
	req := &SlayerTaskEvent{Player: p, NPC: npc, NpcID: npcID, Name: name, OnTask: false}
	s.ask("slayer:always-on-task", req)
	return req.OnTask
}

// onTaskEvent answers slayer:on-task: is this NPC the
// player's current assignment (or counted as one)? Either a
// live NPC or an NPC by id (a form it isn't in yet).
func (s *shared) onTaskEvent(payload any) {
	req, ok := payload.(*SlayerTaskEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	task := s.taskContextOf(req.Player)
	if req.HasNpcID {
		name := ""
		if s.tables != nil {
			name = s.tables.NPCName(req.NpcID)
		}
		loc := req.Location
		if req.NPC != nil {
			loc = req.NPC.Location()
		}
		req.OnTask = s.countsForTarget(task, req.NpcID, name, loc, req.NPC, req.Player) ||
			s.alwaysOnTask(req.Player, req.NPC, req.NpcID, name)
		return
	}
	if req.NPC == nil {
		req.OnTask = false
		return
	}
	req.OnTask = s.countsFor(task, req.NPC, req.Player) ||
		s.alwaysOnTask(req.Player, req.NPC, req.NPC.ContentID(), s.npcName(req.NPC))
}

// npcKilled is the OnNpcDeath handler (Tasks.Slayer.js:
// npcKilled). It runs after the drops roll (hub registration
// order — see the file header), while the current task is
// still live.
func (s *shared) npcKilled(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	player := event.Killer
	npc := event.NPC
	task := s.taskContextOf(player)
	if !s.countsFor(task, npc, player) {
		s.offTaskKill(player, npc)
		return
	}
	hitpoints := s.npcHitpoints(npc)
	kill := &SlayerTaskKillEvent{Player: player, NPC: npc, XP: hitpoints}
	s.ask("slayer:task-kill", kill)
	// Mortimer's Slayer XP modifier counts superiors too; the
	// Morytania Diary adds to a kill in the Slayer Tower.
	// kill.TaskXP is never set by any producer in TS (only
	// read with a ?? fallback); it is kept for shape
	// compatibility, so the completion message counts kill.XP
	// unless a future producer sets it.
	boost := modifierBoost(task, modifierXP) * s.diaryBoost(player, npc)
	s.addXPFloat(player, game.SkillSlayer, float64(kill.XP)*boost)
	taskXP := kill.XP
	if kill.TaskXP > 0 {
		taskXP = kill.TaskXP
	}
	s.addTaskXP(player, int(float64(taskXP)*boost+1e-6))
	if s.slaughterPreventsDecrement(player, npc) {
		return
	}
	remaining := task.Count - s.unlockKills(player, npc) - s.expeditiousExtraKills(player, npc)
	if remaining < 0 {
		remaining = 0
	}
	s.setVarpNamed(player, "slayer_count", remaining)
	if remaining > 0 {
		return
	}
	s.complete(player, task)
}

// unlockKills is how many kills a counted kill of this NPC
// is worth: Double Trouble makes a Dusk kill count as two
// (Tasks.Slayer.js: unlockKills), else one.
func (s *shared) unlockKills(p *game.Player, npc *game.NPC) int {
	if s.npcName(npc) == "Dusk" && s.hasUnlock(p, "Double Trouble") {
		return 2
	}
	return 1
}

// addTaskXP accumulates the task-XP attribute (whole XP).
func (s *shared) addTaskXP(p *game.Player, xp int) {
	total, _ := attrInt(p, taskXPAttribute)
	setAttr(p, taskXPAttribute, total+xp)
}

// offTaskKill is a kill counted as on task with no task
// covering it (slayer:always-on-task): its XP and superior,
// no count (Tasks.Slayer.js: offTaskKill).
func (s *shared) offTaskKill(p *game.Player, npc *game.NPC) {
	if !s.alwaysOnTask(p, npc, npc.ContentID(), s.npcName(npc)) {
		return
	}
	hitpoints := s.npcHitpoints(npc)
	kill := &SlayerTaskKillEvent{Player: p, NPC: npc, XP: hitpoints, OffTask: true}
	s.ask("slayer:task-kill", kill)
	s.addXPFloat(p, game.SkillSlayer, float64(kill.XP)*s.diaryBoost(p, npc))
}

// killedAmount is the task's amount: the original roll,
// changed by a quantity modifier (Tasks.Slayer.js:
// killedAmount).
func killedAmount(task taskContext) int {
	if task.Modifier != nil && task.Modifier.ID == modifierQuantity {
		amount := task.Original + task.Modifier.Max
		if task.Modifier.Negative {
			amount = task.Original - task.Modifier.Max
		}
		if amount < 1 {
			amount = 1
		}
		return amount
	}
	return task.Original
}

// basePoints is a master's points per task: the elite
// Western Provinces Diary raises Nieve's and Steve's to 15,
// the elite Kourend & Kebos Diary raises Konar's to 20;
// milestones multiply the raised points (Tasks.Slayer.js:
// basePoints).
func (s *shared) basePoints(p *game.Player, master *Master) int {
	if master == nil {
		return 0
	}
	var diary string
	var points int
	switch master.ID {
	case 6: // Nieve, Steve
		diary, points = "western", 15
	case konarID:
		diary, points = "kourend", 20
	default:
		return master.Points
	}
	req := &DiaryCompleteEvent{Player: p, Diary: diary, Tier: "elite"}
	s.ask("diary:is-complete", req)
	if req.Complete {
		return points
	}
	return master.Points
}

// complete finishes a task (Tasks.Slayer.js: complete).
func (s *shared) complete(p *game.Player, task taskContext) {
	master := s.tables.Masters[task.MasterID]
	xp, _ := attrInt(p, taskXPAttribute)
	s.message(p, fill(completeMessage, map[string]string{
		"amount": fmt.Sprintf("%d", killedAmount(task)),
		"name":   task.Task.Name(),
		"xp":     formatNumber(xp),
	}))
	s.clear(p)
	s.ask("slayer:task-completed", &SlayerTaskCompletedEvent{Player: p, Task: task.Task})
	if task.MasterID == mortimerID {
		s.completeMortimer(p, task.Modifier)
		return
	}
	streak := s.streak(p, task.MasterID) + 1
	s.setStreak(p, task.MasterID, streak)
	base := s.basePoints(p, master)
	if base == 0 {
		s.message(p, fill(noPointsMasterMessage, map[string]string{"streak": fmt.Sprintf("%d", streak)}))
		return
	}
	reward := s.taskReward(p, task.MasterID)
	if streak <= reward.FreeTasks {
		s.message(p, fill(freeTaskMessage, map[string]string{
			"streak": fmt.Sprintf("%d", streak),
			"tasks":  plural(streak, "task", "tasks"),
			"more":   fmt.Sprintf("%d", reward.FreeTasks+1-streak),
		}))
		return
	}
	points := int(float64(base) * float64(streakMultiplier(streak)) * float64(reward.Multiplier))
	s.grantPoints(p, points)
	s.message(p, fill(pointsMessage, map[string]string{
		"streak": fmt.Sprintf("%d", streak),
		"points": fmt.Sprintf("%d", points),
		"total":  fmt.Sprintf("%d", s.points(p)),
	}))
}

// completeMortimer is Mortimer's own streak: his tasks give
// only their points modifier, no multiplier
// (Tasks.Slayer.js: completeMortimer).
func (s *shared) completeMortimer(p *game.Player, modifier *ModifierRange) {
	streak := s.varp(p, "slayer_mortimer_tasks_completed") + 1
	s.setVarpNamed(p, "slayer_mortimer_tasks_completed", streak)
	if modifier == nil || modifier.ID != modifierPoints {
		s.message(p, fill(mortimerNoPointsMessage, map[string]string{"streak": fmt.Sprintf("%d", streak)}))
		return
	}
	points := int(float64(modifier.Max) * float64(s.taskReward(p, mortimerID).Multiplier))
	s.grantPoints(p, points)
	s.message(p, fill(mortimerPointsMessage, map[string]string{
		"streak": fmt.Sprintf("%d", streak),
		"points": fmt.Sprintf("%d", points),
		"total":  fmt.Sprintf("%d", s.points(p)),
	}))
}

// taskReward asks slayer:task-reward as a task completes
// (Tasks.Slayer.js: taskReward): plugins lower the tasks
// that pay nothing or multiply the points.
func (s *shared) taskReward(p *game.Player, masterID int) SlayerTaskRewardEvent {
	reward := SlayerTaskRewardEvent{Player: p, Master: "", FreeTasks: freeTasks, Multiplier: 1}
	if master := s.tables.Masters[masterID]; master != nil && len(master.Names) > 0 {
		reward.Master = master.Names[0]
	}
	s.ask("slayer:task-reward", &reward)
	return reward
}

// streakMultiplier returns the streak multiplier for a
// streak (Tasks.Slayer.js: multiplier): the first (largest)
// divisor the streak is a multiple of.
func streakMultiplier(streak int) int {
	for _, pair := range streakMultipliers {
		if streak%pair[0] == 0 {
			return pair[1]
		}
	}
	return 1
}

// fill replaces {key} placeholders in a message template
// (Tasks.Slayer.js: fill).
func fill(template string, values map[string]string) string {
	return strings.NewReplacer(mapToPairs(values)...).Replace(template)
}

func mapToPairs(values map[string]string) []string {
	pairs := make([]string, 0, len(values)*2)
	for k, v := range values {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return pairs
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// clueChance answers npc-drops:tertiary-chance: Mortimer's
// clue modifier makes clue scrolls more likely on task. See
// the file header: Go's TertiaryChanceRule has no multiplier
// carrier, so the boost is computed but no rule is pushed.
func (s *shared) clueChance(payload any) {
	req, ok := payload.(*npcdrops.TertiaryChanceEvent)
	if !ok || req == nil || req.Player == nil || req.NPC == nil {
		return
	}
	// Computed for the record (and for the gap list); there
	// is no multiplier field to put it in, so no rule is
	// pushed and the table rate stands.
	_ = s.killBoost(req.Player, req.NPC, modifierClues)
}

// leaveTaskAreaEvent answers slayer:leave-task-area: the
// player left a place where an NPC id is fought for good, so
// a task of that monster is cleared without resetting the
// streak (Tasks.Slayer.js: leaveTaskAreaEvent).
func (s *shared) leaveTaskAreaEvent(payload any) {
	req, ok := payload.(*SlayerLeaveTaskAreaEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	name := ""
	if s.tables != nil {
		name = s.tables.NPCName(req.NpcID)
	}
	task := s.taskContextOf(req.Player)
	if !s.countsForTarget(task, req.NpcID, name, game.Location{}, nil, req.Player) {
		return
	}
	s.clear(req.Player)
	message := req.Message
	if message == "" {
		message = "the area"
	}
	s.message(req.Player, fmt.Sprintf("You no longer have a slayer task as you left %s.", message))
}

// registerTasks wires Tasks: OnNpcDeath, slayer:on-task,
// slayer:current-task, slayer:has-unlock (in state.go),
// npc-drops:tertiary-chance and slayer:leave-task-area.
func (s *shared) registerTasks() {
	// The task-XP total and the previous task are owned save
	// state (Tasks.Slayer.js:592-593): the XP total with no
	// default, the previous task defaulting to 0, as TS
	// registers. Without registration both reset on relogin
	// (the XP total feeds the task-completion message; the
	// previous task feeds the 10% repeat-task roll).
	s.api.PersistAttribute(taskXPAttribute)
	s.api.PersistAttribute(previousTaskAttribute, 0)
	s.api.OnNpcDeath(s.npcKilled)
	s.api.OnCustomEvent("slayer:on-task", s.onTaskEvent)
	s.api.OnCustomEvent("slayer:current-task", func(payload any) {
		req, ok := payload.(*SlayerCurrentTaskEvent)
		if !ok || req == nil || req.Player == nil {
			return
		}
		req.Points = s.points(req.Player)
		task := s.taskContextOf(req.Player)
		if task.Task.Row == nil {
			return
		}
		req.Current = task.Task
		req.Count = task.Count
		req.MasterID = task.MasterID
		if task.Area != nil {
			req.Area = task.Area.Text
		}
		req.HasTask = true
	})
	s.api.OnCustomEvent("npc-drops:tertiary-chance", s.clueChance)
	s.api.OnCustomEvent("slayer:leave-task-area", s.leaveTaskAreaEvent)
}
