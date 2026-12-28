package combatachievements

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
)

const (
	completedAttribute = "combat-achievements:completed"
	claimedAttribute   = "combat-achievements:claimed"
	killsAttribute     = "combat-achievements:kills"
	viewAttribute      = "combat-achievements:view"

	popupSettingVarbit   = 12455
	failureSettingVarbit = 12454
	refailureVarbit      = 12457
	popupTitle           = "Combat Task Completed!"
	popupColour          = 14733725
	taskNameColour       = "0cc919"
)

// attrInts reads an int-list attribute across save shapes
// ([]int in memory, []any of float64 after JSON reload).
func attrInts(p *game.Player, key string) []int {
	switch v := p.GetAttribute(key).(type) {
	case []int:
		return append([]int(nil), v...)
	case []any:
		out := make([]int, len(v))
		for i, each := range v {
			out[i] = anyInt(each)
		}
		return out
	}
	return nil
}

func anyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func (s *state) words(p *game.Player) []int {
	stored := attrInts(p, completedAttribute)
	out := make([]int, len(taskVarps))
	copy(out, stored)
	return out
}

func (s *state) isComplete(p *game.Player, taskID int) bool {
	if taskID < 0 || taskID>>5 >= len(taskVarps) {
		return false
	}
	return (s.words(p)[taskID>>5]>>(taskID&31))&1 == 1
}

func (s *state) completedTasks(p *game.Player) []*task {
	var out []*task
	for _, t := range s.load().tasks {
		if s.isComplete(p, t.id) {
			out = append(out, t)
		}
	}
	return out
}

func (s *state) points(p *game.Player) int {
	total := 0
	for _, t := range s.completedTasks(p) {
		total += t.points()
	}
	return total
}

func (s *state) claimedTiers(p *game.Player) map[int]bool {
	out := map[int]bool{}
	for _, n := range attrInts(p, claimedAttribute) {
		out[n] = true
	}
	return out
}

// tierStatus: 0 locked, 1 unlocked, 2 claimed.
func (s *state) tierStatus(p *game.Player, tr *tier) int {
	if s.claimedTiers(p)[tr.tier] {
		return 2
	}
	if s.points(p) >= tr.threshold {
		return 1
	}
	return 0
}

func (s *state) claimableTiers(p *game.Player) []*tier {
	var out []*tier
	for _, tr := range s.load().tiers {
		if s.tierStatus(p, tr) == 1 {
			out = append(out, tr)
		}
	}
	return out
}

func (s *state) setClaimed(p *game.Player, tr *tier) {
	claimed := s.claimedTiers(p)
	claimed[tr.tier] = true
	var list []int
	for n := 1; n <= 6; n++ {
		if claimed[n] {
			list = append(list, n)
		}
	}
	p.SetAttribute(claimedAttribute, list)
	if send := senderOf(p); send != nil {
		send.SendVarbit(tierStatusVarbits[tr.index], 2)
		send.SendVarbit(tierLampVarbits[tr.index], 1)
	}
}

func (s *state) tierCount(p *game.Player, tr *tier) int {
	n := 0
	for _, t := range tr.tasks {
		if s.isComplete(p, t.id) {
			n++
		}
	}
	return n
}

func (s *state) monsterCount(p *game.Player, m *monster) int {
	n := 0
	for _, t := range m.tasks {
		if s.isComplete(p, t.id) {
			n++
		}
	}
	return n
}

// sendAll is Progress.sendAll (login; onlySet as captured).
func (s *state) sendAll(p *game.Player, onlySet bool) {
	send := senderOf(p)
	if send == nil {
		return
	}
	sendVarbit := func(id, value int) {
		if !onlySet || value != 0 {
			send.SendVarbit(id, value)
		}
	}
	d := s.load()
	total := s.points(p)
	words := s.words(p)
	for i, varp := range taskVarps {
		if !onlySet || words[i] != 0 {
			p.SendVarp(varp, words[i])
		}
	}
	claimed := s.claimedTiers(p)
	for _, tr := range d.tiers {
		sendVarbit(tierStatusVarbits[tr.index], s.tierStatus(p, tr))
		lamp := 0
		if claimed[tr.tier] {
			lamp = 1
		}
		sendVarbit(tierLampVarbits[tr.index], lamp)
		sendVarbit(tierCompletedVarbits[tr.index], s.tierCount(p, tr))
	}
	for _, m := range d.monsters {
		if m.tasksVarbit >= 0 {
			sendVarbit(m.tasksVarbit, s.monsterCount(p, m))
		}
	}
	sendVarbit(pointsVarbit, total)
	for _, tr := range d.tiers {
		send.SendVarbit(tierThresholdVarbits[tr.index], tr.threshold)
	}
}

func (s *state) sendCounts(p *game.Player) {
	send := senderOf(p)
	if send == nil {
		return
	}
	d := s.load()
	send.SendVarbit(pointsVarbit, s.points(p))
	for _, tr := range d.tiers {
		send.SendVarbit(tierCompletedVarbits[tr.index], s.tierCount(p, tr))
	}
	for _, m := range d.monsters {
		if m.tasksVarbit >= 0 {
			send.SendVarbit(m.tasksVarbit, s.monsterCount(p, m))
		}
	}
}

func pointsText(t *task) string {
	if t.points() == 1 {
		return "1 point"
	}
	return fmt.Sprintf("%d points", t.points())
}

func (s *state) announceFailure(p *game.Player, taskName, reason string) bool {
	send := senderOf(p)
	if send == nil || send.GetVarbit(failureSettingVarbit) != 1 {
		return false
	}
	t := s.load().taskNamed(taskName)
	if t != nil && s.isComplete(p, t.id) && send.GetVarbit(refailureVarbit) != 1 {
		return false
	}
	name := taskName
	if t != nil {
		name = t.name
	}
	p.SendMessage(fmt.Sprintf("You have failed <col=%s>%s</col>: %s", taskNameColour, name, reason))
	return true
}

// complete finishes a task (Progress.complete). Silent skips
// messages/popup (retroactive login completions).
func (s *state) complete(p *game.Player, t *task, silent bool) bool {
	if p == nil || t == nil || t.id < 0 || t.id>>5 >= len(taskVarps) || s.isComplete(p, t.id) {
		return false
	}
	d := s.load()
	before := s.points(p)
	words := s.words(p)
	words[t.id>>5] |= 1 << (t.id & 31)
	p.SetAttribute(completedAttribute, words)
	after := before + t.points()
	claimed := s.claimedTiers(p)
	var unlocked []*tier
	for _, tr := range d.tiers {
		if before < tr.threshold && after >= tr.threshold && !claimed[tr.tier] {
			unlocked = append(unlocked, tr)
		}
	}
	if send := senderOf(p); send != nil {
		p.SendVarp(taskVarps[t.id>>5], words[t.id>>5])
		tr := d.tiers[t.tier-1]
		send.SendVarbit(tierCompletedVarbits[tr.index], s.tierCount(p, tr))
		send.SendVarbit(pointsVarbit, after)
		if t.monster != nil && t.monster.tasksVarbit >= 0 {
			send.SendVarbit(t.monster.tasksVarbit, s.monsterCount(p, t.monster))
		}
		for _, tr := range unlocked {
			send.SendVarbit(tierStatusVarbits[tr.index], 1)
		}
	}
	if !silent {
		tierName := strings.ToLower(d.tiers[t.tier-1].name)
		article := "a"
		if len(tierName) > 0 && strings.ContainsRune("aeiou", rune(tierName[0])) {
			article = "an"
		}
		p.SendMessage(fmt.Sprintf("CA_ID:%d|Congratulations, you've completed %s %s combat task: <col=%s>%s</col> (%s).",
			t.id, article, tierName, taskNameColour, t.name, pointsText(t)))
		for _, tr := range unlocked {
			p.SendMessage(fmt.Sprintf("You've completed enough Combat Achievement tasks to unlock %s Tier rewards! You can now claim your rewards from Ghommal.", tr.name))
		}
		if send := senderOf(p); send == nil || send.GetVarbit(popupSettingVarbit) != 1 {
			s.emit("notification:show", map[string]any{
				"player": p, "title": popupTitle,
				"text":   fmt.Sprintf("Task Completed: <col=ffffff>%s</col> (%s)", t.name, pointsText(t)),
				"colour": popupColour,
				"jingle": map[string]any{"id": 76, "length": 4974},
			})
		}
	}
	s.emit("combat-achievements:completed", map[string]any{
		"player": p, "silent": silent,
		"task": map[string]any{"id": t.id, "name": t.name, "tier": t.tier},
	})
	return true
}

func (s *state) resetProgress(p *game.Player) {
	p.SetAttribute(completedAttribute, make([]int, len(taskVarps)))
	p.SetAttribute(claimedAttribute, []int{})
	s.sendAll(p, false)
}
