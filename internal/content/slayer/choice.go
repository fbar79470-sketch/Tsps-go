package slayer

// Choice (Choice.Slayer.js): Mortimer's task choice (rsprox
// captures; Wiki: Mortimer). Instead of assigning, he rolls
// two tasks (three after 50 of his tasks), each with one
// modifier, into the slayer_choose_* varbits and opens
// slayer_task_choice, which the cache's own script draws
// from them. Closing it keeps the roll: he offers the same
// tasks until one is picked. Picking sets the task with its
// modifier (Tasks.assignChosen), clears the roll and has
// Mortimer say the task ("slayer:task-chosen", answered by
// Masters.Slayer.js).
//
// Tasks: his slayer_master_task rows the player could get
// (Tasks.eligible), by weight, no task twice in one roll.
// Modifiers: one of the row's (slayer_master_task.modifier)
// that the player has done enough Mortimer tasks for
// (slayer_modifiers.requirement), its value a multiple of 5
// in the row's range (Wiki). Which modifier is ours:
// uniform; no capture shows how live picks.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// choiceCount is the choices Mortimer rolls (CHOICES).
	choiceCount = 3
	// choiceSlotStep is each choice's slot on
	// slayer_task_choice:content (0, 10, 20).
	choiceSlotStep = 10
	// choiceValueStep is the modifier value step (5).
	choiceValueStep = 5
	// choicePickEvents are the if_setevents on each offered
	// slot: PAUSEBUTTON and OP1, as live sends.
	choicePickEvents = (1 << 0) | (1 << 1)
	// choiceNPCAttribute is the Mortimer NPC the player
	// clicked, so the line after the pick comes from him
	// (not saved).
	choiceNPCAttribute = "slayer:choice-npc"
)

// choiceVarbitName is slayer_choose_task_<n>[_<field>].
func choiceVarbitName(n int, field string) string {
	name := fmt.Sprintf("slayer_choose_task_%d", n)
	if field != "" {
		name += "_" + field
	}
	return name
}

// mortimerCompleted is the Mortimer tasks completed.
func (s *shared) mortimerCompleted(p *game.Player) int {
	return s.varp(p, "slayer_mortimer_tasks_completed")
}

// choicePending reports whether a roll is waiting for the
// player to pick.
func (s *shared) choicePending(p *game.Player) bool {
	return s.varbit(p, "slayer_choose_rolled_master") != 0
}

// steppedValue is a multiple of 5 in min..max (the range
// itself when none fits).
func steppedValue(min, max int, random func() float64) int {
	low := (min + choiceValueStep - 1) / choiceValueStep * choiceValueStep
	high := max / choiceValueStep * choiceValueStep
	if low > high {
		return min
	}
	return low + choiceValueStep*int(random()*float64((high-low)/choiceValueStep+1))
}

// rollModifier is one of the row's modifiers the player has
// unlocked, with its value; nil when none is. The rolled
// value is carried in Min and Max, the live-modifier
// convention (state.modifier): setTask writes Max to
// slayer_modifier_value and adds Max for a quantity
// modifier.
func (s *shared) rollModifier(p *game.Player, entry *MasterTaskRow) *ModifierRange {
	if entry == nil || s.tables == nil {
		return nil
	}
	done := s.mortimerCompleted(p)
	var unlocked []ModifierRange
	for _, mod := range entry.Modifiers {
		row, ok := s.tables.Modifiers[mod.ID]
		requirement := 0
		if ok && row != nil {
			requirement = row.Requirement
		}
		if requirement <= done {
			unlocked = append(unlocked, mod)
		}
	}
	if len(unlocked) == 0 {
		return nil
	}
	picked := unlocked[int(s.float()*float64(len(unlocked)))]
	value := steppedValue(picked.Min, picked.Max, s.float)
	return &ModifierRange{
		ID:       picked.ID,
		Min:      value,
		Max:      value,
		Negative: picked.Negative,
	}
}

// choiceRoll is one rolled choice: its entry, its boss id
// (0 when not a boss task) and its modifier.
type choiceRoll struct {
	entry    *MasterTaskRow
	bossID   int
	modifier *ModifierRange
}

// rollChoices rolls the master's choices into the varbits;
// returns how many it could offer.
func (s *shared) rollChoices(p *game.Player, master *Master) int {
	if s.tables == nil || master == nil {
		return 0
	}
	blocked := make(map[int]bool)
	for _, id := range s.blockedTaskIDs(p, master) {
		blocked[id] = true
	}
	var pool []*MasterTaskRow
	for _, entry := range master.Tasks {
		if s.eligible(p, master, entry, blocked) {
			pool = append(pool, entry)
		}
	}
	count := choiceCount - 1
	if s.mortimerCompleted(p) >= thirdChoiceTasks {
		count = choiceCount
	}
	var choices []*choiceRoll
	for len(choices) < count && len(pool) > 0 {
		entry := s.weightedPick(pool)
		if entry == nil {
			break
		}
		for i, e := range pool {
			if e == entry {
				pool = append(pool[:i], pool[i+1:]...)
				break
			}
		}
		bossID := 0
		if entry.Task != nil && entry.Task.ID == bossTaskID {
			bossID = s.rollBoss(p, nil, master)
		}
		choices = append(choices, &choiceRoll{entry: entry, bossID: bossID, modifier: s.rollModifier(p, entry)})
	}
	if len(choices) == 0 {
		return 0
	}
	values := map[string]int{"slayer_choose_rolled_master": master.ID}
	for n := 1; n <= choiceCount; n++ {
		var c *choiceRoll
		if n-1 < len(choices) {
			c = choices[n-1]
		}
		taskID, bossID, modID, modValue, modNegative := 0, 0, 0, 0, 0
		if c != nil {
			taskID = c.entry.Task.ID
			bossID = c.bossID
			if c.modifier != nil {
				modID = c.modifier.ID
				modValue = c.modifier.Max
				modNegative = 0
				if c.modifier.Negative {
					modNegative = 1
				}
			}
		}
		values[choiceVarbitName(n, "")] = taskID
		values[choiceVarbitName(n, "boss_id")] = bossID
		values[choiceVarbitName(n, "modifier_id")] = modID
		values[choiceVarbitName(n, "modifier_value")] = modValue
		values[choiceVarbitName(n, "modifier_negative")] = modNegative
	}
	s.setVarbits(p, values)
	return len(choices)
}

// setVarbits sets several named varbits at once and
// snapshots state (State.update).
func (s *shared) setVarbits(p *game.Player, values map[string]int) {
	for name, value := range values {
		if id, ok := s.tables.VarbitID(name); ok {
			s.setVarbit(p, id, value)
		}
	}
	s.save(p)
}

// choice returns the rolled choice n (1-3), or nil.
func (s *shared) choice(p *game.Player, n int) *choiceRoll {
	taskID := s.varbit(p, choiceVarbitName(n, ""))
	if taskID == 0 {
		return nil
	}
	roll := &choiceRoll{bossID: s.varbit(p, choiceVarbitName(n, "boss_id"))}
	if modID := s.varbit(p, choiceVarbitName(n, "modifier_id")); modID != 0 {
		value := s.varbit(p, choiceVarbitName(n, "modifier_value"))
		roll.modifier = &ModifierRange{
			ID:       modID,
			Min:      value,
			Max:      value,
			Negative: s.varbit(p, choiceVarbitName(n, "modifier_negative")) == 1,
		}
	}
	return roll
}

// choiceTaskID returns the rolled choice's task id, or 0.
func (s *shared) choiceTaskID(p *game.Player, n int) int {
	return s.varbit(p, choiceVarbitName(n, ""))
}

// clearChoiceRoll clears the roll (Choice.clearRoll).
func (s *shared) clearChoiceRoll(p *game.Player) {
	values := map[string]int{"slayer_choose_rolled_master": 0}
	for n := 1; n <= choiceCount; n++ {
		for _, field := range []string{"", "boss_id", "modifier_id", "modifier_value", "modifier_negative"} {
			values[choiceVarbitName(n, field)] = 0
		}
	}
	s.setVarbits(p, values)
}

// choiceContentUID is slayer_task_choice:content's uid, or 0.
func (s *shared) choiceContentUID() int {
	if s.tables == nil {
		return 0
	}
	uid, ok := s.tables.ComponentIDs["slayer_task_choice:content"]
	if !ok {
		return 0
	}
	return uid
}

// choiceCloseUID is slayer_task_choice:close_button's uid, or 0.
func (s *shared) choiceCloseUID() int {
	if s.tables == nil {
		return 0
	}
	uid, ok := s.tables.ComponentIDs["slayer_task_choice:close_button"]
	if !ok {
		return 0
	}
	return uid
}

// choiceSender is the session surface Choice needs.
type choiceSender interface {
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceRemoval()
}

func choiceSenderOf(p *game.Player) choiceSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, ok := p.Session.(choiceSender)
	if !ok {
		return nil
	}
	return sender
}

// openChoice opens the choice for a player without a task:
// the waiting roll, or a new one. Returns false when the
// master has nothing to offer.
func (s *shared) openChoice(p *game.Player, master *Master, npcID int) bool {
	if p == nil || master == nil {
		return false
	}
	if !s.choicePending(p) && s.rollChoices(p, master) == 0 {
		return false
	}
	setAttr(p, choiceNPCAttribute, npcID)
	content := s.choiceContentUID()
	if content == 0 {
		return false
	}
	sender := choiceSenderOf(p)
	if sender == nil {
		return false
	}
	sender.SendInterface(content >> 16)
	for n := 1; n <= choiceCount; n++ {
		if s.choiceTaskID(p, n) == 0 {
			continue
		}
		slot := (n - 1) * choiceSlotStep
		sender.SendInterfaceFlagsRange(content, slot, slot, choicePickEvents)
	}
	return true
}

// pickChoice handles a click on an offered task
// (resume_pausebutton, its slot 0/10/20).
func (s *shared) pickChoice(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	slot := event.Action
	if event.HasSlot {
		slot = event.Slot
	}
	if slot%choiceSlotStep != 0 {
		return
	}
	n := slot/choiceSlotStep + 1
	if n < 1 || n > choiceCount {
		return
	}
	chosen := s.choice(p, n)
	master := s.tables.Masters[s.varbit(p, "slayer_choose_rolled_master")]
	if master == nil || chosen == nil {
		return
	}
	taskID := s.choiceTaskID(p, n)
	var entry *MasterTaskRow
	for _, row := range master.Tasks {
		if row.Task != nil && row.Task.ID == taskID {
			entry = row
			break
		}
	}
	if entry == nil || s.current(p).Row != nil {
		return
	}
	chosen.entry = entry
	s.assignChosen(p, master, entry, chosen.bossID, chosen.modifier)
	s.clearChoiceRoll(p)
	if sender := choiceSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	npcID := 0
	if v, ok := attr(p, choiceNPCAttribute).(int); ok {
		npcID = v
	}
	s.ask("slayer:task-chosen", &SlayerTaskChosenEvent{Player: p, Task: s.current(p), MasterID: master.ID, NPCID: npcID})
}

// closeChoice closes the choice interface.
func (s *shared) closeChoice(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if sender := choiceSenderOf(event.Player); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// pickChoiceWhileOpen answers a pick only while Mortimer's
// choice is open (Wiki: you pick in person): the rolled
// choices stay in varbits, so a button packet with the
// interface closed claimed one, modifier and all, anywhere.
// As Rewards' whileOpen.
func (s *shared) pickChoiceWhileOpen(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	if event.Player.GetInterfaceId() != s.choiceContentUID()>>16 {
		return true
	}
	s.pickChoice(event)
	return true
}

// registerChoice wires Choice.
func (s *shared) registerChoice() {
	if content := s.choiceContentUID(); content != 0 {
		s.api.OnInterfaceActionButton([]int{content}, s.pickChoiceWhileOpen)
	}
	if closeUID := s.choiceCloseUID(); closeUID != 0 {
		s.api.OnInterfaceActionButton([]int{closeUID}, func(event *plugins.InterfaceActionClickEvent) bool {
			s.closeChoice(event)
			return true
		})
	}
}
