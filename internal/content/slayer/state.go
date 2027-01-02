package slayer

// State (State.Slayer.js): the player's Slayer state, held in
// varps/varbits and a snapshot attribute.
//
// The task is varps slayer_count / slayer_target (+ boss id /
// area / original count / modifier); the streaks and points
// live in varbits; the unlock bits live in varps
// slayer_rewards_unlocks(+1,+2). State.save snapshots the
// non-zero persisted varps and the three toggle varbits into
// the `slayer:varps` attribute (the TS persistence model:
// varps are sent on login from the snapshot).

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Task is a live Slayer task: the cache task row plus its
// boss id (0 = not a boss task).
type Task struct {
	Row    *TaskRow
	BossID int
}

// Name returns the task's display name, or "" for no task.
func (t Task) Name() string {
	if t.Row == nil {
		return ""
	}
	return t.Row.DisplayName
}

// ID returns the task's id, or -1 for no task.
func (t Task) ID() int {
	if t.Row == nil {
		return -1
	}
	return t.Row.ID
}

// current reads the player's current task (State.Slayer.js:
// current, via Tasks.current: a zero count means no task;
// the Boss task reads its row from the boss table by the
// boss varbit).
func (s *shared) current(p *game.Player) Task {
	if s.tables == nil {
		return Task{}
	}
	if s.count(p) <= 0 {
		return Task{}
	}
	target := s.varp(p, "slayer_target")
	if target == 0 {
		return Task{}
	}
	bossID := s.varbit(p, "slayer_target_bossid")
	if target == bossTaskID {
		if row, ok := s.tables.Bosses[bossID]; ok && row != nil {
			return Task{Row: row, BossID: bossID}
		}
	}
	row := s.tables.TaskByID[target]
	if row == nil {
		return Task{}
	}
	return Task{Row: row, BossID: bossID}
}

// currentArea returns the player's current Konar area, or nil.
func (s *shared) currentArea(p *game.Player) *AreaRow {
	if s.tables == nil {
		return nil
	}
	return s.tables.AreaByID[s.varp(p, "slayer_area")]
}

// currentMaster returns the player's current master (the
// slayer_master varbit), or nil.
func (s *shared) currentMaster(p *game.Player) *Master {
	if s.tables == nil {
		return nil
	}
	return s.tables.Masters[s.varbit(p, "slayer_master")]
}

// currentMasterID returns the player's current master id.
func (s *shared) currentMasterID(p *game.Player) int {
	return s.varbit(p, "slayer_master")
}

// count returns the player's remaining kill count.
func (s *shared) count(p *game.Player) int { return s.varp(p, "slayer_count") }

// setTaskState installs a task (State.Slayer.js: setTask):
// target, count, original count, boss id and modifier; area
// only for Konar (cleared otherwise). A nil/empty task clears
// all of them. The task's XP total is NOT recomputed here (TS
// does not store it on the varps). It is the general helper;
// Tasks' assign path uses its own setTask (tasks.go), which
// also rolls the amount and emits slayer:task-assigned.
func (s *shared) setTaskState(p *game.Player, task Task, count int, masterID int, areaID int, modifier *ModifierRange) {
	if s.tables == nil {
		return
	}
	s.setVarpNamed(p, "slayer_target", task.ID())
	s.setVarpNamed(p, "slayer_count", count)
	s.setVarpNamed(p, "slayer_count_original", count)
	s.setVarbitNamed(p, "slayer_target_bossid", task.BossID)
	if masterID == konarID {
		s.setVarpNamed(p, "slayer_area", areaID)
	} else {
		s.setVarpNamed(p, "slayer_area", 0)
	}
	s.setVarbitNamed(p, "slayer_modifier_id", 0)
	s.setVarbitNamed(p, "slayer_modifier_value", 0)
	s.setVarbitNamed(p, "slayer_modifier_negative", 0)
	if modifier != nil {
		s.setVarbitNamed(p, "slayer_modifier_id", modifier.ID)
		s.setVarbitNamed(p, "slayer_modifier_value", modifier.Max)
		if modifier.Negative {
			s.setVarbitNamed(p, "slayer_modifier_negative", 1)
		}
	}
	s.setVarbitNamed(p, "slayer_master", masterID)
}

// clearTask clears the player's task (setTaskState with no task).
// The master varbit is NOT cleared (TS clear() leaves it:
// the last master is what ::slayertask defaults to).
func (s *shared) clearTask(p *game.Player) {
	s.setVarbitNamed(p, "slayer_target_bossid", 0)
	s.setVarbitNamed(p, "slayer_modifier_id", 0)
	s.setVarbitNamed(p, "slayer_modifier_value", 0)
	s.setVarbitNamed(p, "slayer_modifier_negative", 0)
	s.setVarpNamed(p, "slayer_count", 0)
	s.setVarpNamed(p, "slayer_target", 0)
	s.setVarpNamed(p, "slayer_count_original", 0)
	s.setVarpNamed(p, "slayer_area", 0)
}

// points returns the player's Slayer points.
func (s *shared) points(p *game.Player) int { return s.varbit(p, "slayer_points") }

// setPoints sets the player's Slayer points, capped at
// 131071 (17 bits), and saves the character (State.Slayer.js:
// setPoints emits persistence:save with reason
// "slayer-points"; there is no Go consumer — see gap 37).
func (s *shared) setPoints(p *game.Player, points int) {
	if points > slayerPointsCap {
		points = slayerPointsCap
	}
	if points < 0 {
		points = 0
	}
	s.setVarbitNamed(p, "slayer_points", points)
	s.ask("persistence:save", map[string]any{"player": p, "reason": "slayer-points"})
}

// grantPoints adds points (State.Slayer.js: grantPoints; the
// slayer:grant-points handler). A negative grant adds nothing
// (TS: Math.max(0, Math.floor(points))).
func (s *shared) grantPoints(p *game.Player, points int) {
	if points < 0 {
		points = 0
	}
	granted := points
	if room := slayerPointsCap - s.points(p); granted > room {
		granted = room
	}
	s.setPoints(p, s.points(p)+points)
	notePointsEarned240(p, granted)
}

// streak returns the player's task streak for a master: the
// wilderness streak for Krystilia, Mortimer's varp for
// Mortimer, else the standard streak varbit.
func (s *shared) streak(p *game.Player, masterID int) int {
	switch masterID {
	case krystiliaID:
		return s.varbit(p, "slayer_wilderness_tasks_completed")
	case mortimerID:
		return s.varp(p, "slayer_mortimer_tasks_completed")
	default:
		return s.varbit(p, "slayer_tasks_completed")
	}
}

// setStreak sets the player's task streak for a master.
func (s *shared) setStreak(p *game.Player, masterID, streak int) {
	switch masterID {
	case krystiliaID:
		s.setVarbitNamed(p, "slayer_wilderness_tasks_completed", streak)
	case mortimerID:
		s.setVarpNamed(p, "slayer_mortimer_tasks_completed", streak)
	default:
		s.setVarbitNamed(p, "slayer_tasks_completed", streak)
	}
}

// modifier returns the player's current task modifier, or nil.
func (s *shared) modifier(p *game.Player) *ModifierRange {
	id := s.varbit(p, "slayer_modifier_id")
	if id == 0 {
		return nil
	}
	value := s.varbit(p, "slayer_modifier_value")
	return &ModifierRange{ID: id, Min: value, Max: value, Negative: s.varbit(p, "slayer_modifier_negative") == 1}
}

// modifierName returns the modifier's cache name, or "".
func (s *shared) modifierName(p *game.Player) string {
	mod := s.modifier(p)
	if mod == nil || s.tables == nil {
		return ""
	}
	if row, ok := s.tables.Modifiers[mod.ID]; ok {
		return row.Name
	}
	return ""
}

// hasUnlock reports whether the player bought an unlock bit
// (State.Slayer.js: hasUnlock). The unlock is looked up by
// name in the cache table, then the bit is read from the
// three unlock varps. A negative bit (an unlock that removes
// a task) reads as bought when set.
func (s *shared) hasUnlock(p *game.Player, name string) bool {
	if s.tables == nil {
		return false
	}
	for _, row := range s.tables.Unlocks {
		if row.Name == name {
			bit := row.Bit
			if bit < 0 {
				bit = -bit
			}
			return s.unlockBit(p, bit)
		}
	}
	return false
}

// unlockBit reads one unlock bit (0-63) from the three
// unlock varps (State.Slayer.js: unlockBit).
func (s *shared) unlockBit(p *game.Player, bit int) bool {
	var value int
	switch {
	case bit < 32:
		value = s.varp(p, "slayer_rewards_unlocks")
	case bit < 64:
		value = s.varp(p, "slayer_rewards_unlocks1")
		bit -= 32
	default:
		value = s.varp(p, "slayer_rewards_unlocks2")
		bit -= 64
	}
	return value&(1<<uint(bit)) != 0
}

// setUnlockBit sets or clears one unlock bit in the three
// unlock varps (State.Slayer.js: setUnlockBit).
func (s *shared) setUnlockBit(p *game.Player, bit int, on bool) {
	var name string
	switch {
	case bit < 32:
		name = "slayer_rewards_unlocks"
	case bit < 64:
		name = "slayer_rewards_unlocks1"
		bit -= 32
	default:
		name = "slayer_rewards_unlocks2"
		bit -= 64
	}
	value := s.varp(p, name)
	if on {
		value |= 1 << uint(bit)
	} else {
		value &^= 1 << uint(bit)
	}
	s.setVarpNamed(p, name, value)
}

// hasUnlockEvent answers slayer:has-unlock (the fletching
// SlayerUnlockRequest precedent: another package asks whether
// the player bought an unlock by name).
func (s *shared) hasUnlockEvent(payload any) {
	req, ok := payload.(*SlayerUnlockEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	req.Unlocked = s.hasUnlock(req.Player, req.Name)
}

// unlockToggleVarbits are the varbits that hold "off" for
// the unlocks the Rewards screen can switch off again
// (Tasks.Slayer.js: TOGGLES): Bigger and Badder's superiors,
// Stop the Wyvern's fossil wyvern block, and the longer
// revenant tasks.
var unlockToggleVarbits = map[int]string{
	35: "slayer_toggleoff_superiormobs",
	43: "slayer_toggleoff_fossilwyvernblock",
	53: "slayer_toggleoff_longerrevenants",
}

// hasUnlockRow reports whether the player bought the unlock
// in a slayer_unlock row (Tasks.Slayer.js: hasUnlock).
func (s *shared) hasUnlockRow(p *game.Player, rowID int) bool {
	if s.tables == nil {
		return false
	}
	row, ok := s.tables.Unlocks[rowID]
	if !ok {
		return false
	}
	bit := row.Bit
	if bit < 0 {
		bit = -bit
	}
	return s.unlockBit(p, bit)
}

// unlockActive reports whether an unlock is bought and not
// switched off (Tasks.Slayer.js: unlockActive).
func (s *shared) unlockActive(p *game.Player, rowID int) bool {
	if !s.hasUnlockRow(p, rowID) {
		return false
	}
	row, ok := s.tables.Unlocks[rowID]
	if !ok {
		return false
	}
	bit := row.Bit
	if bit < 0 {
		bit = -bit
	}
	if toggle, ok := unlockToggleVarbits[bit]; ok {
		return s.varbit(p, toggle) != 1
	}
	return true
}

// blockedTaskIDs returns the ids of the tasks the player
// blocked with a master, in slot order (Tasks.Slayer.js:
// blockedTaskIds): slots 1-6 and "diary" are the per-master
// varbits slayer_blocked_<master.blocks>_<slot>, each holding
// the blocked task's id (0 = free). A varbit that does not
// resolve is skipped (TS: getVarbitId null → skip). NOTE:
// the slayer_rewards_blocked* varps are only persisted
// snapshots (State.Slayer.js: PERSISTED_VARPS); the block
// itself lives in these varbits.
func (s *shared) blockedTaskIDs(p *game.Player, master *Master) []int {
	if master == nil || s.tables == nil {
		return nil
	}
	var out []int
	for _, slot := range []string{"1", "2", "3", "4", "5", "6", "diary"} {
		name := fmt.Sprintf("slayer_blocked_%s_%s", master.Blocks, slot)
		id, ok := s.tables.VarbitID(name)
		if !ok {
			continue
		}
		if value := s.getVarbit(p, id); value > 0 {
			out = append(out, value)
		}
	}
	return out
}

// isBlocked reports whether a task id is blocked with a master.
func (s *shared) isBlocked(p *game.Player, master *Master, taskID int) bool {
	for _, id := range s.blockedTaskIDs(p, master) {
		if id == taskID {
			return true
		}
	}
	return false
}

// blockedSlotVarbit returns the varbit name for a block slot's
// varbit (slayer_blocked_<master.blocks>_<slot>), or "" when
// the master is unknown.
func (s *shared) blockedSlotVarbit(masterID int, slot string) string {
	master := s.tables.Masters[masterID]
	if master == nil {
		return ""
	}
	return fmt.Sprintf("slayer_blocked_%s_%s", master.Blocks, slot)
}

// questStateQuery is the slayer package's tri-state
// quest:is-started / quest:is-complete query. TS's
// meetsQuests treats an UNANSWERED quest as not blocking the
// task (answers.every(a => a == null) passes), while a
// false bool cannot tell "answered no" from "unanswered".
// Slayer needs the third state (unanswered), so it reads
// Answered on the shared tri-state game.QuestStateRequest
// (merged Phase 68, internal/game/quests.go): an
// unanswered query — the quest is unported — lets
// quest-gated tasks pass, exactly as TS does with no quest
// plugin. See gap 37.
type questStateQuery = game.QuestStateRequest

// hasQuestStarted asks quest:is-started (tri-state; see
// questStateQuery).
func (s *shared) hasQuestStarted(p *game.Player, key string) (bool, bool) {
	req := &questStateQuery{Player: p, Key: key}
	s.ask("quest:is-started", req)
	return req.Started, req.Answered
}

// hasQuestCompleted asks quest:is-complete (tri-state; see
// questStateQuery).
func (s *shared) hasQuestCompleted(p *game.Player, key string) (bool, bool) {
	req := &questStateQuery{Player: p, Key: key}
	s.ask("quest:is-complete", req)
	return req.Complete, req.Answered
}

// save snapshots the player's Slayer varps/varbits into the
// `slayer:varps` attribute (State.Slayer.js: save): every
// non-zero persisted varp under its decimal id, plus the
// three toggle varbits by NAME in the "varbits" sub-object.
// A varp that does not resolve is skipped (TS: persisted()
// filters nulls).
//
// The snapshot is a map[string]any, keyed by the decimal id:
// the persist layer's cloneAttribute rule rejects non-string
// map keys, so a map[int]int value would abort the whole
// player save (liveAttributes fails the rebuild), and a
// loaded value always decodes as map[string]any. This is the
// TS shape too (a plain JS object, string keys). The toggle
// varbits must not be flattened into numeric keys: restore
// would send them as varps, and the toggles would be lost
// on relogin (gap 37).
func (s *shared) save(p *game.Player) {
	if p == nil || s.tables == nil {
		return
	}
	snapshot := make(map[string]any)
	for _, id := range s.tables.PersistedVarpIDs {
		if value := s.getVarp(p, id); value != 0 {
			snapshot[strconv.Itoa(id)] = value
		}
	}
	varbits := make(map[string]any)
	for _, name := range persistedVarbits {
		if id, ok := s.tables.VarbitID(name); ok {
			if value := s.getVarbit(p, id); value != 0 {
				varbits[name] = value
			}
		}
	}
	if len(varbits) > 0 {
		snapshot["varbits"] = varbits
	}
	setAttr(p, "slayer:varps", snapshot)
}

// restore re-sends the `slayer:varps` snapshot on login
// (State.Slayer.js: restore) and clears the old attributes
// (slayer:task, slayer:points, slayer:streak).
//
// A loaded snapshot is map[string]any with float64 values
// (the save JSON decoded to `any`), including the nested
// "varbits" object. The older flat map[string]int and
// map[int]int shapes are accepted for saves written before
// the TS sub-object shape landed. Non-integer values are
// skipped, as TS skips non-integers.
func (s *shared) restore(p *game.Player) {
	if p == nil || s.tables == nil {
		return
	}
	numeric, varbits := snapshotParts(attr(p, "slayer:varps"))
	persistedVarpIDs := make(map[int]bool, len(s.tables.PersistedVarpIDs))
	for _, id := range s.tables.PersistedVarpIDs {
		persistedVarpIDs[id] = true
	}
	toggleVarbitIDs := make(map[int]bool, len(persistedVarbits))
	for _, name := range persistedVarbits {
		if id, ok := s.tables.VarbitID(name); ok {
			toggleVarbitIDs[id] = true
		}
	}
	for id, value := range numeric {
		// Legacy repair: flat snapshots written by the old
		// Go save stored toggle varbits under their numeric
		// varbit ids. Send those as varbits, not phantom
		// varps, unless the id is also a persisted varp.
		if toggleVarbitIDs[id] && !persistedVarpIDs[id] {
			s.setVarbit(p, id, value)
			continue
		}
		s.setVarp(p, id, value)
	}
	for name, value := range varbits {
		if id, ok := s.tables.VarbitID(name); ok {
			s.setVarbit(p, id, value)
		}
	}
	delAttr(p, "slayer:task")
	delAttr(p, "slayer:points")
	delAttr(p, "slayer:streak")
}

// snapshotParts parses a `slayer:varps` attribute value into
// numeric varp entries and named varbit entries, tolerating
// every shape the value can hold: the loaded map[string]any
// (float64 values, nested "varbits" object), the in-memory
// map[string]any written by save, and the legacy flat
// map[string]int / map[int]int shapes.
func snapshotParts(value any) (map[int]int, map[string]int) {
	numeric := make(map[int]int)
	varbits := make(map[string]int)
	switch snap := value.(type) {
	case map[string]any:
		for key, raw := range snap {
			if key == "varbits" {
				for name, n := range snapshotVarbitValues(raw) {
					varbits[name] = n
				}
				continue
			}
			id, err := strconv.Atoi(key)
			if err != nil {
				continue
			}
			if n, ok := snapshotInt(raw); ok {
				numeric[id] = n
			}
		}
	case map[string]int:
		for key, n := range snap {
			if id, err := strconv.Atoi(key); err == nil {
				numeric[id] = n
			}
		}
	case map[int]int:
		for id, n := range snap {
			numeric[id] = n
		}
	}
	return numeric, varbits
}

// snapshotVarps returns only the numeric entries of a
// snapshot. It remains for callers/tests that need the
// varp half of the parsed snapshot.
func snapshotVarps(value any) map[int]int {
	numeric, _ := snapshotParts(value)
	return numeric
}

func snapshotVarbitValues(value any) map[string]int {
	out := make(map[string]int)
	switch snap := value.(type) {
	case map[string]any:
		for name, raw := range snap {
			if n, ok := snapshotInt(raw); ok {
				out[name] = n
			}
		}
	case map[string]int:
		for name, n := range snap {
			out[name] = n
		}
	}
	return out
}

func snapshotInt(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	case float32:
		f := float64(n)
		if f == float64(int(f)) {
			return int(f), true
		}
	}
	return 0, false
}

// registerState wires State: the login restore, the
// slayer:has-unlock / slayer:grant-points / slayer:cancel-task
// handlers and the current-task answerer.
//
// The varps snapshot is owned save state (State.Slayer.js:129:
// api.persistAttribute(VARPS_ATTRIBUTE), no default) and must
// be registered: without registration the saver drops it and a
// task does not survive a relogin. Found live in the Phase 54
// assignment leg — the save held no slayer:varps after an
// assignment, and the task read back 0/0. (The bracelet
// charges register in registerBracelets, task XP and the
// previous task in registerTasks, the offered tasks in
// registerOffer.)
func (s *shared) registerState() {
	s.api.PersistAttribute("slayer:varps")
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		s.restore(event.Player)
	})
	s.api.OnCustomEvent("slayer:has-unlock", s.hasUnlockEvent)
	s.api.OnCustomEvent("slayer:grant-points", func(payload any) {
		req, ok := payload.(*SlayerGrantPointsEvent)
		if !ok || req == nil || req.Player == nil {
			return
		}
		s.grantPoints(req.Player, req.Points)
	})
	s.api.OnCustomEvent("slayer:cancel-task", func(payload any) {
		req, ok := payload.(*SlayerCancelTaskEvent)
		if !ok || req == nil || req.Player == nil {
			return
		}
		req.Cancelled = s.cancelTask(req.Player, req.Quiet)
	})
	s.api.OnCustomEvent("slayer:current-task", func(payload any) {
		req, ok := payload.(*SlayerCurrentTaskEvent)
		if !ok || req == nil || req.Player == nil {
			return
		}
		req.Current = s.current(req.Player)
	})
}

// cancelTask cancels the player's task for 30 points (100 for
// Mortimer — CANCEL_COST, Tasks.Slayer.js: cancelTask). It
// returns false with a message when there is no task, or
// when the player cannot afford it. quiet suppresses the
// "You have cancelled your task." message (the dev command
// and the master's cancel action use quiet).
func (s *shared) cancelTask(p *game.Player, quiet bool) bool {
	if s.current(p).Row == nil {
		if !quiet {
			s.message(p, "You don't have a task to cancel.")
		}
		return false
	}
	masterID := s.currentMasterID(p)
	cost := 30
	if masterID == mortimerID {
		cost = 100
	}
	if s.points(p) < cost {
		s.message(p, fmt.Sprintf("You need %d Slayer points to cancel your task.", cost))
		return false
	}
	s.setPoints(p, s.points(p)-cost)
	s.clearTask(p)
	if !quiet {
		s.message(p, "You have cancelled your task.")
	}
	return true
}

// taskXP returns the total Slayer XP a task pays: the sum of
// the hitpoints of the monsters that count for it, times the
// remaining count (Tasks.Slayer.js: taskXp). It is used for
// the completion message and the task list; the hitpoints
// come from the definition Store (the NPC's Slayer XP is its
// hitpoints — npcXp). When the Store has no hitpoints for a
// monster, that monster contributes 0.
func (s *shared) taskXP(p *game.Player, task Task, count int) int {
	if task.Row == nil || s.tables == nil {
		return 0
	}
	total := 0
	for id := 0; id < s.tables.defs.GetCounts().NPCs; id++ {
		name := s.tables.NPCName(id)
		if name == "" || !s.tables.NPCCountsFor(task.ID(), id, name) {
			continue
		}
		total += s.npcHitpointsByID(id)
	}
	return total * count
}

// npcHitpointsByID returns an NPC id's max hitpoints from the
// definition Store (via the SetNpcHitpoints seam), or 0.
func (s *shared) npcHitpointsByID(id int) int {
	return npcHitpoints(id)
}

// formatNumber formats an int with thousands separators
// (TS: toLocaleString("en-US")).
func formatNumber(n int) string {
	if n < 0 {
		return "-" + formatNumber(-n)
	}
	s := fmt.Sprintf("%d", n)
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	out = append([]string{s}, out...)
	return strings.Join(out, ",")
}
