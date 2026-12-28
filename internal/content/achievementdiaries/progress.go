package achievementdiaries

import (
	"sort"
	"strings"

	"osrs-go-server/internal/game"
)

// Attribute keys (Progress.AchievementDiaries.js).
const (
	tasksAttribute   = "achievement-diaries:tasks"
	rewardsAttribute = "achievement-diaries:rewards"
)

// wildernessAnyCompleteVarbit is ANY_COMPLETE_VARBITS.wilderness:
// a bitmask, bit per tier in Tiers order.
const wildernessAnyCompleteVarbit = 4470

// sender is the session surface this package sends through (the
// equipmentstats precedent: assert on p.Session).
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendString(text string, uid int)
	SendClientScript(id int, args ...game.ClientScriptArg)
	SendInterface(id int)
	SendSubInterface(targetUID, groupID, typ int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendSound(id, volume, delay int)
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func sendVarbit(p *game.Player, id, value int) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

// --- stored progress --------------------------------------------------

// The stored shape is map[string][]string: diary key to task
// keys (tasks) or tier names (rewards). Attributes round-trip
// through JSON, so reads normalise map[string]any / []any as
// well as the in-memory shape (the TS readStored validation:
// valid values only, deduplicated).

func stringList(value any) []string {
	switch v := value.(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := []string{}
		for _, entry := range v {
			if text, ok := entry.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

func storedMap(value any) map[string][]string {
	out := map[string][]string{}
	switch v := value.(type) {
	case map[string][]string:
		for key, list := range v {
			out[key] = append([]string(nil), list...)
		}
	case map[string]any:
		for key, list := range v {
			out[key] = stringList(list)
		}
	}
	return out
}

// readStored validates one stored map against the tables: known
// diaries only, values filtered to the diary's tasks (tasks) or
// tier names (rewards), deduplicated, empty entries dropped.
func (s *state) readStored(value any, rewards bool) map[string][]string {
	t := s.tablesOrNil()
	out := map[string][]string{}
	if t == nil {
		return out
	}
	for key, list := range storedMap(value) {
		diary := t.ByKey[key]
		if diary == nil {
			continue
		}
		seen := map[string]bool{}
		valid := []string{}
		for _, entry := range list {
			if seen[entry] {
				continue
			}
			if rewards {
				if diary.Tiers[entry] == nil {
					continue
				}
			} else if diary.tierOfTask(entry) == "" {
				continue
			}
			seen[entry] = true
			valid = append(valid, entry)
		}
		if len(valid) > 0 {
			out[key] = valid
		}
	}
	return out
}

// storedTasks / storedRewards read the player's validated maps.
func (s *state) storedTasks(p *game.Player) map[string][]string {
	return s.readStored(p.GetAttribute(tasksAttribute), false)
}

func (s *state) storedRewards(p *game.Player) map[string][]string {
	return s.readStored(p.GetAttribute(rewardsAttribute), true)
}

// writeStored writes one map back; an empty map is stored as an
// empty object (TS writeStored always sets the object).
func writeStored(p *game.Player, attribute string, value map[string][]string) {
	if value == nil {
		value = map[string][]string{}
	}
	p.SetAttribute(attribute, value)
}

// migrateLegacy folds the legacy per-diary attributes
// (diary.<key>.tasks / diary.<key>.rewards) into the stored
// maps and clears them (migrateLegacyProgress, on login).
func (s *state) migrateLegacy(p *game.Player) {
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	tasks := s.storedTasks(p)
	rewards := s.storedRewards(p)
	changed := false
	for _, diary := range t.Diaries {
		for _, legacy := range []struct {
			attribute string
			into      map[string][]string
			rewards   bool
		}{
			{"diary." + diary.Key + ".tasks", tasks, false},
			{"diary." + diary.Key + ".rewards", rewards, true},
		} {
			value := p.GetAttribute(legacy.attribute)
			if value == nil {
				continue
			}
			changed = true
			merged := s.readStored(map[string]any{diary.Key: value}, legacy.rewards)[diary.Key]
			existing := legacy.into[diary.Key]
			seen := map[string]bool{}
			for _, entry := range existing {
				seen[entry] = true
			}
			for _, entry := range merged {
				if !seen[entry] {
					existing = append(existing, entry)
					seen[entry] = true
				}
			}
			if len(existing) > 0 {
				legacy.into[diary.Key] = existing
			}
			p.SetAttribute(legacy.attribute, nil)
		}
	}
	if changed {
		writeStored(p, tasksAttribute, tasks)
		writeStored(p, rewardsAttribute, rewards)
	}
}

// --- queries -----------------------------------------------------------

func (s *state) doneTasks(p *game.Player, diaryKey string) map[string]bool {
	done := map[string]bool{}
	for _, task := range s.storedTasks(p)[diaryKey] {
		done[task] = true
	}
	return done
}

func (s *state) hasTask(p *game.Player, diaryKey, taskKey string) bool {
	for _, task := range s.storedTasks(p)[diaryKey] {
		if task == taskKey {
			return true
		}
	}
	return false
}

func (s *state) tierDoneCount(p *game.Player, diary *Diary, tierName string) int {
	done := s.doneTasks(p, diary.Key)
	count := 0
	for _, task := range diary.Tiers[tierName].Tasks {
		if done[task.Key] {
			count++
		}
	}
	return count
}

func (s *state) isTierComplete(p *game.Player, diary *Diary, tierName string) bool {
	tier := diary.Tiers[tierName]
	return tier != nil && s.tierDoneCount(p, diary, tierName) >= len(tier.Tasks)
}

func (s *state) isStarted(p *game.Player, diary *Diary) bool {
	return len(s.storedTasks(p)[diary.Key]) > 0
}

func (s *state) isRewardClaimed(p *game.Player, diaryKey, tierName string) bool {
	for _, tier := range s.storedRewards(p)[diaryKey] {
		if tier == tierName {
			return true
		}
	}
	return false
}

func (s *state) allComplete(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	for _, diary := range t.Diaries {
		for _, tierName := range Tiers {
			if !s.isTierComplete(p, diary, tierName) {
				return false
			}
		}
	}
	return true
}

// --- varbits -----------------------------------------------------------

// sendDiary sends one diary's varbits. onlySet (the login
// restore) sends just the non-zero values; the full form (reset)
// also sends the zeros (sendDiary).
func (s *state) sendDiary(p *game.Player, diary *Diary, onlySet bool) {
	send := func(id, value int) {
		if onlySet && value == 0 {
			return
		}
		sendVarbit(p, id, value)
	}
	started := 0
	if s.isStarted(p, diary) {
		started = 1
	}
	send(diary.StartedVarbit, started)
	for _, tierName := range Tiers {
		tier := diary.Tiers[tierName]
		send(tier.CountVarbit, s.tierDoneCount(p, diary, tierName))
		complete := 0
		if s.isTierComplete(p, diary, tierName) {
			complete = tier.completeValue()
		}
		send(tier.CompleteVarbit, complete)
		claimed := 0
		if s.isRewardClaimed(p, diary.Key, tierName) {
			claimed = 1
		}
		send(tier.RewardVarbit, claimed)
	}
	if diary.Key == "wilderness" {
		send(wildernessAnyCompleteVarbit, s.wildernessMask(p, diary))
	}
}

func (s *state) wildernessMask(p *game.Player, diary *Diary) int {
	mask := 0
	for i, tierName := range Tiers {
		if s.isTierComplete(p, diary, tierName) {
			mask |= 1 << i
		}
	}
	return mask
}

// restoreProgress is the login hook: migrate legacy progress,
// then send every diary's set varbits.
func (s *state) restoreProgress(p *game.Player) {
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	s.migrateLegacy(p)
	for _, diary := range t.Diaries {
		s.sendDiary(p, diary, true)
	}
}

// --- completion --------------------------------------------------------

// generation / advanceGeneration track tierGenerations: a reset
// or a newer completion invalidates a pending announce.
func (s *state) generation(p *game.Player, diaryKey, tierName string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generations[p][diaryKey+":"+tierName]
}

func (s *state) advanceGeneration(p *game.Player, diaryKey, tierName string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	byTier := s.generations[p]
	if byTier == nil {
		byTier = map[string]int{}
		s.generations[p] = byTier
	}
	byTier[diaryKey+":"+tierName]++
	return byTier[diaryKey+":"+tierName]
}

// completeTask is completeTask: store, message, count varbit,
// and on tier completion the delayed announce. Returns whether
// the task newly completed.
func (s *state) completeTask(p *game.Player, diaryKey, taskKey string) bool {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return false
	}
	diary := t.ByKey[diaryKey]
	if diary == nil {
		return false
	}
	tierName := diary.tierOfTask(taskKey)
	if tierName == "" || s.hasTask(p, diaryKey, taskKey) {
		return false
	}
	tasks := s.storedTasks(p)
	wasStarted := len(tasks[diaryKey]) > 0
	tasks[diaryKey] = append(tasks[diaryKey], taskKey)
	writeStored(p, tasksAttribute, tasks)

	article := "a"
	if tierName == "easy" || tierName == "elite" {
		article = "an"
	}
	p.SendMessage("<col=dc143c>Well done! You have completed " + article + " " + tierName +
		" task in the " + diary.Name + " area. Your Achievement Diary has been updated.</col>")
	tier := diary.Tiers[tierName]
	sendVarbit(p, tier.CountVarbit, s.tierDoneCount(p, diary, tierName))
	if !wasStarted {
		sendVarbit(p, diary.StartedVarbit, 1)
	}

	if s.isTierComplete(p, diary, tierName) {
		s.emit("persistence:save", map[string]any{"player": p, "reason": "diary-tier-completion"})
		generation := s.advanceGeneration(p, diaryKey, tierName)
		s.schedule(3, func() { s.announceTier(p, diary, tierName, generation) })
	}
	s.emit("diary:task-completed", map[string]any{
		"player": p, "diary": diaryKey, "task": taskKey, "tier": tierName,
	})
	return true
}

// announceTier is the delayed tier-completion announce.
func (s *state) announceTier(p *game.Player, diary *Diary, tierName string, generation int) {
	if !p.IsRegistered() || s.generation(p, diary.Key, tierName) != generation {
		return
	}
	if !s.isTierComplete(p, diary, tierName) {
		return
	}
	tier := diary.Tiers[tierName]
	sendVarbit(p, tier.CompleteVarbit, tier.completeValue())
	if diary.Key == "wilderness" {
		sendVarbit(p, wildernessAnyCompleteVarbit, s.wildernessMask(p, diary))
	}
	s.emit("diary:tier-complete", map[string]any{
		"player": p, "diary": diary.Name, "tier": tierName,
	})
	if s.isRewardClaimed(p, diary.Key, tierName) {
		return
	}
	if p.GetDialogueManager().IsActive() {
		return
	}
	if s.api != nil {
		if prompts := s.api.MultiChatboxPrompt(); prompts != nil {
			if _, _, pending := prompts.GetPending(p); pending {
				return
			}
		}
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0,
		"Congratulations! You have completed all of the "+tierName+" tasks in the "+
			diary.Name+" area. Speak to "+diary.NPCAt+" to claim your reward."))
	chain.Add(game.NewEndDialogue(1))
	p.GetDialogueManager().StartDialogues(chain)
}

// notifyTaskProgress emits diary:task-progressed for a valid,
// unfinished task on a registered player.
func (s *state) notifyTaskProgress(p *game.Player, diaryKey, taskKey string) {
	t := s.tablesOrNil()
	if t == nil || p == nil || !p.IsRegistered() {
		return
	}
	diary := t.ByKey[diaryKey]
	if diary == nil || diary.tierOfTask(taskKey) == "" || s.hasTask(p, diaryKey, taskKey) {
		return
	}
	s.emit("diary:task-progressed", map[string]any{
		"player": p, "diary": diaryKey, "task": taskKey,
	})
}

// claimTier stores a claimed tier, saves, and sends the reward
// varbit (claimTier).
func (s *state) claimTier(p *game.Player, diary *Diary, tierName string) {
	rewards := s.storedRewards(p)
	if !s.isRewardClaimed(p, diary.Key, tierName) {
		rewards[diary.Key] = append(rewards[diary.Key], tierName)
		writeStored(p, rewardsAttribute, rewards)
	}
	s.emit("persistence:save", map[string]any{"player": p, "reason": "diary-tier-reward"})
	sendVarbit(p, diary.Tiers[tierName].RewardVarbit, 1)
}

// resetTiers removes the tiers' tasks and rewards, advances
// their announce generations, and resends the diary in full
// (resetTiers).
func (s *state) resetTiers(p *game.Player, diary *Diary, tierNames []string) {
	reset := map[string]bool{}
	for _, tierName := range tierNames {
		reset[tierName] = true
		s.advanceGeneration(p, diary.Key, tierName)
	}
	tasks := s.storedTasks(p)
	kept := []string{}
	for _, task := range tasks[diary.Key] {
		if !reset[diary.tierOfTask(task)] {
			kept = append(kept, task)
		}
	}
	if len(kept) > 0 {
		tasks[diary.Key] = kept
	} else {
		delete(tasks, diary.Key)
	}
	writeStored(p, tasksAttribute, tasks)

	rewards := s.storedRewards(p)
	keptRewards := []string{}
	for _, tier := range rewards[diary.Key] {
		if !reset[tier] {
			keptRewards = append(keptRewards, tier)
		}
	}
	if len(keptRewards) > 0 {
		rewards[diary.Key] = keptRewards
	} else {
		delete(rewards, diary.Key)
	}
	writeStored(p, rewardsAttribute, rewards)
	s.sendDiary(p, diary, false)
}

// schedule runs fn after delay ticks through the hub task
// manager; with no manager (unit tests, no hub) it runs inline
// only when scheduleInline is set by tests.
var scheduleInline = false

func (s *state) schedule(delay int, fn func()) {
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			manager.Schedule(game.NewTask(delay, func(int64) bool {
				fn()
				return true
			}))
			return
		}
	}
	if scheduleInline {
		fn()
	}
}

func (s *state) emit(name string, payload any) {
	if s.emitHook != nil {
		s.emitHook(name, payload)
		return
	}
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// sortedKeys is a small helper for deterministic test output.
func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// normaliseName is the ::diary name normalisation: lowercase,
// non-alphanumerics to spaces, trimmed, runs collapsed.
func normaliseName(name string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}
