package interfaces

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ActivityAdviser (ActivityAdviser.plugin.js).

var adviserShown = map[*game.Player]bool{}

var adviserOrbButtons = map[int]bool{
	(160 << 16) | 4: true, (895 << 16) | 49: true,
	(897 << 16) | 46: true, (898 << 16) | 52: true,
}

func adviserSerialise(rows [][3]int) string {
	cells := []string{}
	for _, row := range rows {
		cells = append(cells, fmt.Sprint(row[0]), fmt.Sprint(row[1]), fmt.Sprint(row[2]), "0", "0")
	}
	parts := append([]string{fmt.Sprint(len(cells) + 2), fmt.Sprint(len(rows)), "5"}, cells...)
	return strings.Join(parts, "||")
}

func adviserIncludesMembers(p *game.Player) bool {
	return p.GetAttribute("activity-adviser:include-members") != false
}

func adviserSend(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	rows, _ := quests.AdviserSuggestions(p, adviserIncludesMembers(p))
	available, targets := 0, 0
	for _, row := range rows {
		if row[0] == 2 {
			targets++
		} else {
			available++
		}
	}
	total := 0
	if p.Skills() != nil {
		total = p.Skills().TotalLevel()
	}
	varbitOf := func(id int) int {
		if reader, ok := any(s).(interface{ GetVarbit(int) int }); ok {
			return reader.GetVarbit(id)
		}
		return 0
	}
	s.SendVarbit(14153, 0)
	s.SendVarbit(14154, available)
	s.SendVarbit(14155, targets)
	s.SendVarbit(14156, total)
	s.SendVarbit(14157, varbitOf(6347))
	s.SendVarbit(14158, varbitOf(13987))
	s.SendVarbit(14163, varbitOf(14162))
	s.SendWidgetScript(2493, []protocol.ScriptArg{protocol.ScriptArgString(adviserSerialise(rows))})
}

func adviserOpen(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendSubInterface((161<<16)|18, 372, 1)
	shared.mu.Lock()
	adviserShown[p] = true
	shared.mu.Unlock()
	s.SendInterfaceFlagsRange((372<<16)|14, 0, 1, flagOp1)
	s.SendInterfaceFlagsRange((372<<16)|15, 0, 0, flagOp1)
	_, ids := quests.AdviserSuggestions(p, adviserIncludesMembers(p))
	maxID := 0
	for _, id := range ids {
		if id > maxID {
			maxID = id
		}
	}
	s.SendInterfaceFlagsRange((372<<16)|18, 0, maxID, flagOp1)
	adviserSend(p)
}

func adviserClosed(p *game.Player) {
	shared.mu.Lock()
	shown := adviserShown[p]
	delete(adviserShown, p)
	shared.mu.Unlock()
	if !shown {
		return
	}
	if s := senderOf(p); s != nil {
		s.SendWidgetScript(6378, nil)
	}
}

// ActivityAdviserPlugin is ActivityAdviser.plugin.js.
var ActivityAdviserPlugin = plugins.Plugin{
	Name:        "ActivityAdviser",
	Description: "The Activity Adviser: the minimap button opens its quest suggestions, built from the cache quest table.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute("activity-adviser:include-members", true)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			value := 0
			if adviserIncludesMembers(event.Player) {
				value = 1
			}
			sendVarbit(event.Player, 5367, value)
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			p := event.Player
			uid := (event.GroupID << 16) | (event.ChildID & 0xffff)
			if adviserOrbButtons[uid] {
				event.Handled = true
				if s := senderOf(p); s != nil && s.IsSubInterfaceOpen(372) {
					s.CloseSubInterface((161 << 16) | 18)
					adviserClosed(p)
				} else {
					adviserOpen(p)
				}
				return
			}
			if event.GroupID != 372 {
				return
			}
			if s := senderOf(p); s == nil || !s.IsSubInterfaceOpen(372) {
				return
			}
			switch event.ChildID {
			case 4:
				if s := senderOf(p); s != nil {
					s.CloseSubInterface((161 << 16) | 18)
				}
				adviserClosed(p)
			case 14:
				if event.Slot != 0 && event.Slot != 1 {
					return
				}
				include := event.Slot == 0
				p.SetAttribute("activity-adviser:include-members", include)
				value := 0
				if include {
					value = 1
				}
				sendVarbit(p, 5367, value)
				adviserSend(p)
			case 15:
				adviserSend(p)
			case 18:
				if quests.HasQuestJournal(event.Slot) {
					quests.OpenQuestJournal(p, event.Slot)
				}
			default:
				return
			}
			event.Handled = true
		})
		api.OnCustomEvent("interface:opened", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			target, _ := attrInt(m["targetUid"])
			group, _ := attrInt(m["groupId"])
			if target == (161<<16)|18 && group != 372 {
				if p := payloadPlayer(payload); p != nil {
					adviserClosed(p)
				}
			}
		})
	},
}
