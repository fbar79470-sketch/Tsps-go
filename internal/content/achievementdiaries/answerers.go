package achievementdiaries

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
)

// The diary:* answerers (AchievementDiaries.plugin.js). Each
// validates its input and leaves the answer untouched on
// invalid input, exactly as TS: a caller reading its default
// gets the fail-closed answer.

func (s *state) diaryAndPlayer(payload any) (*game.Player, *Diary, bool) {
	player := payloadPlayer(payload)
	key, ok := payloadString(payload, "Diary")
	if player == nil || !ok {
		return nil, nil, false
	}
	t := s.tablesOrNil()
	if t == nil {
		return nil, nil, false
	}
	diary := t.ByKey[key]
	if diary == nil {
		return nil, nil, false
	}
	return player, diary, true
}

// onDiaryTask answers diary:task: complete the task, write
// back `completed`.
func (s *state) onDiaryTask(payload any) {
	player, diary, ok := s.diaryAndPlayer(payload)
	if !ok {
		return
	}
	task, ok := payloadString(payload, "Task")
	if !ok {
		return
	}
	setPayloadField(payload, "Completed", s.completeTask(player, diary.Key, task))
	setPayloadField(payload, "Answered", true)
}

func (s *state) onDiaryIsComplete(payload any) {
	player, diary, ok := s.diaryAndPlayer(payload)
	if !ok {
		return
	}
	tier, ok := payloadString(payload, "Tier")
	if !ok || diary.Tiers[tier] == nil {
		return
	}
	setPayloadField(payload, "Complete", s.isTierComplete(player, diary, tier))
	setPayloadField(payload, "Answered", true)
}

func (s *state) onDiaryIsStarted(payload any) {
	player, diary, ok := s.diaryAndPlayer(payload)
	if !ok {
		return
	}
	setPayloadField(payload, "Started", s.isStarted(player, diary))
	setPayloadField(payload, "Answered", true)
}

func (s *state) onDiaryHasTask(payload any) {
	player, diary, ok := s.diaryAndPlayer(payload)
	if !ok {
		return
	}
	task, ok := payloadString(payload, "Task")
	if !ok {
		return
	}
	setPayloadField(payload, "Done", s.hasTask(player, diary.Key, task))
	setPayloadField(payload, "Answered", true)
}

func (s *state) onDiaryIsRewardClaimed(payload any) {
	player, diary, ok := s.diaryAndPlayer(payload)
	if !ok {
		return
	}
	tier, ok := payloadString(payload, "Tier")
	if !ok || diary.Tiers[tier] == nil {
		return
	}
	setPayloadField(payload, "Claimed", s.isRewardClaimed(player, diary.Key, tier))
	setPayloadField(payload, "Answered", true)
}

func (s *state) onDiaryAllComplete(payload any) {
	player := payloadPlayer(payload)
	if player == nil || s.tablesOrNil() == nil {
		return
	}
	setPayloadField(payload, "Complete", s.allComplete(player))
	setPayloadField(payload, "Answered", true)
}

// Gap fix (Phase 209): answerers also set Answered;
// Herblore/Ectofuntus diary asks require it and read
// false forever without it.
//
// onDiaryTokkul doubles a TokKul amount for a player who has
// completed the Karamja elite diary.
func (s *state) onDiaryTokkul(payload any) {
	player := payloadPlayer(payload)
	amount, ok := payloadInt(payload, "Amount")
	if player == nil || !ok {
		return
	}
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	if s.isTierComplete(player, t.ByKey["karamja"], "elite") {
		setPayloadField(payload, "Amount", amount*2)
	}
}

// --- ::diary -----------------------------------------------------------

const diaryCommandUsage = "Usage: ::diary <name> [easy|medium|hard|elite|all] [complete|reset]"

// diaryCommand is the ::diary administrator command.
func (s *state) diaryCommand(event *game.CommandEvent) bool {
	player := event.Player
	t := s.tablesOrNil()
	if t == nil || len(event.Parts) < 2 {
		player.SendMessage(diaryCommandUsage)
		return true
	}
	args := make([]string, len(event.Parts)-1)
	for i, part := range event.Parts[1:] {
		args[i] = strings.ToLower(part)
	}
	// The trailing tier/action words peel off the name.
	action := ""
	tier := ""
	if last := strings.ToLower(args[len(args)-1]); last == "complete" || last == "reset" {
		action = last
		args = args[:len(args)-1]
	}
	if len(args) > 0 {
		if last := strings.ToLower(args[len(args)-1]); last == "all" || isTierName(last) {
			tier = last
			args = args[:len(args)-1]
		}
	}
	name := strings.Join(args, " ")
	if name == "" {
		player.SendMessage(diaryCommandUsage)
		return true
	}
	diary, matches := findDiary(t, normaliseName(name))
	if diary == nil {
		if len(matches) == 0 {
			player.SendMessage(fmt.Sprintf("No diary matches %q.", name))
		} else {
			names := make([]string, len(matches))
			for i, match := range matches {
				names[i] = match.Name
			}
			player.SendMessage(fmt.Sprintf("%q matches %s.", name, strings.Join(names, ", ")))
		}
		return true
	}
	if action == "" {
		player.SendMessage(s.describeDiary(player, diary))
		return true
	}
	if tier == "" {
		player.SendMessage(diaryCommandUsage)
		return true
	}
	tierNames := Tiers
	if tier != "all" {
		tierNames = []string{tier}
	}
	if action == "complete" {
		for _, tierName := range tierNames {
			for _, task := range diary.Tiers[tierName].Tasks {
				s.completeTask(player, diary.Key, task.Key)
			}
		}
	} else {
		s.resetTiers(player, diary, tierNames)
	}
	player.SendMessage(s.describeDiary(player, diary))
	return true
}

func isTierName(name string) bool {
	for _, tier := range Tiers {
		if tier == name {
			return true
		}
	}
	return false
}

// findDiary: exact key or normalised name first, then a unique
// substring of the normalised name.
func findDiary(t *Tables, name string) (*Diary, []*Diary) {
	for _, diary := range t.Diaries {
		if diary.Key == name || normaliseName(diary.Name) == name {
			return diary, nil
		}
	}
	var matches []*Diary
	for _, diary := range t.Diaries {
		if strings.Contains(normaliseName(diary.Name), name) {
			matches = append(matches, diary)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return nil, matches
}

func (s *state) describeDiary(player *game.Player, diary *Diary) string {
	parts := make([]string, len(Tiers))
	for i, tierName := range Tiers {
		parts[i] = fmt.Sprintf("%s %d/%d", tierName,
			s.tierDoneCount(player, diary, tierName), len(diary.Tiers[tierName].Tasks))
	}
	return diary.Name + ": " + strings.Join(parts, ", ") + "."
}
