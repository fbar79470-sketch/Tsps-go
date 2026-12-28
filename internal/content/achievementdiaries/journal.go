package achievementdiaries

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Journal scroll constants (Journal.AchievementDiaries.js).
const (
	areaTaskGroup    = 259
	areaTaskTaskbox  = 2
	journalScroll    = 741
	journalTitle     = 2
	journalFirstLine = 4
	journalClose     = 205
	mainModalUID     = (161 << 16) | 16
	pageposVarp      = 334
	busyVarbit       = 12393

	scriptJournalReset  = 6844
	scriptMainModalOpen = 2524
	scriptJournalShow   = 6845

	journalWrap = 60
)

var tierNames = map[string]string{
	"easy": "Easy", "medium": "Medium", "hard": "Hard", "elite": "Elite",
}

var colourPrefix = regexp.MustCompile(`^<col=[0-9a-f]{6}>`)

func wrapLine(text string) []string {
	var lines []string
	line := ""
	for _, word := range strings.Split(text, " ") {
		if line != "" && len(line)+1+len(word) > journalWrap {
			lines = append(lines, line)
			line = word
		} else if line != "" {
			line += " " + word
		} else {
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// journalLines builds the scroll's lines for one diary.
func (s *state) journalLines(p *game.Player, diary *Diary) []string {
	done := s.doneTasks(p, diary.Key)
	claimed := map[string]bool{}
	for _, tier := range s.storedRewards(p)[diary.Key] {
		claimed[tier] = true
	}
	lines := []string{"<col=ffff00>" + diary.Header}
	lines = append(lines, diary.AfterHeader...)
	for _, tierName := range Tiers {
		tier := diary.Tiers[tierName]
		colour := "ffff00"
		if s.isTierComplete(p, diary, tierName) {
			colour = "00ff00"
		}
		lines = append(lines, "<col="+colour+">"+tierNames[tierName])
		lines = append(lines, tier.JournalBefore...)
		for _, task := range tier.Tasks {
			finished := done[task.Key]
			for i, text := range task.Lines {
				suffix := ""
				if !finished && diary.OpenSuffix != "" && i == len(task.Lines)-1 {
					suffix = diary.OpenSuffix
				}
				prefix := "<col=000000>"
				if finished {
					prefix = "<str>"
				} else if colourPrefix.MatchString(text) {
					prefix = ""
				}
				lines = append(lines, prefix+text+suffix)
			}
		}
		if claimed[tierName] {
			npcAt := tier.NPCAt
			if npcAt == "" {
				npcAt = diary.NPCAt
			}
			for _, text := range wrapLine("If I ever lose my " + diary.ItemNoun +
				" I can speak to " + npcAt + ".") {
				lines = append(lines, "<col=000000>"+text)
			}
		}
		lines = append(lines, tier.JournalAfter...)
	}
	return lines
}

// openJournal writes and opens the scroll, in TS order.
func (s *state) openJournal(p *game.Player, diary *Diary) {
	send := senderOf(p)
	if send == nil {
		return
	}
	lines := s.journalLines(p, diary)
	send.SendVarp(pageposVarp, len(lines))
	send.SendVarbit(busyVarbit, 1)
	send.SendClientScript(scriptJournalReset)
	send.SendString("<col=800000>Achievement Diary - "+diary.Name, (journalScroll<<16)|journalTitle)
	for i, line := range lines {
		send.SendString(line, (journalScroll<<16)|(journalFirstLine+i))
	}
	send.SendClientScript(scriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(journalScroll)
	send.SendSubInterface(mainModalUID, journalScroll, 0)
	send.SendClientScript(scriptJournalShow, game.ClientScriptInt(1), game.ClientScriptInt(len(lines)))
}

func (s *state) journalClick(event *plugins.InterfaceActionClickEvent) {
	groupID, childID := event.GroupID, event.ChildID
	if !event.HasGroupID {
		groupID = event.ButtonID >> 16
	}
	if !event.HasChildID {
		childID = event.ButtonID & 0xffff
	}
	if groupID == journalScroll && childID == journalClose {
		if send := senderOf(event.Player); send != nil {
			send.SendInterfaceRemoval()
		}
		return
	}
	if groupID != areaTaskGroup || childID != areaTaskTaskbox {
		return
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	if op != 1 {
		return
	}
	t := s.tablesOrNil()
	if t == nil {
		return
	}
	if diary := t.ByIndex[event.Slot]; diary != nil {
		s.openJournal(event.Player, diary)
	}
}

// interfaceClosed clears the busy varbit when the journal (or
// the XP reward interface, in xpreward) closes. The payload is
// game.InterfaceClosedEvent, by value or pointer.
func (s *state) interfaceClosed(payload any) {
	player, interfaceID, ok := closedInterface(payload)
	if ok && interfaceID == journalScroll {
		sendVarbit(player, busyVarbit, 0)
	}
}

func closedInterface(payload any) (*game.Player, int, bool) {
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		return event.Player, event.InterfaceID, true
	case *game.InterfaceClosedEvent:
		if event != nil {
			return event.Player, event.InterfaceID, true
		}
	}
	player := payloadPlayer(payload)
	id, ok := payloadInt(payload, "InterfaceID")
	if !ok {
		id, ok = payloadInt(payload, "interfaceId")
	}
	return player, id, player != nil && ok
}
