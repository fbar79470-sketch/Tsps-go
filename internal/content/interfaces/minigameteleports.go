package interfaces

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// MinigameTeleports (MinigameTeleports.plugin.js).

type minigameEntry struct {
	X            int            `json:"x"`
	Y            int            `json:"y"`
	Members      bool           `json:"members"`
	GroupingName string         `json:"groupingName"`
	Skills       map[string]int `json:"skills"`
	Combat       int            `json:"combat"`
	Quests       []string       `json:"quests"`
	Visited      []string       `json:"visited"`
	Prompt       string         `json:"prompt"`
	Choices      []struct {
		Option string `json:"option"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
	} `json:"choices"`
}

var minigamesData struct {
	Minigames map[string]*minigameEntry `json:"minigames"`
}
var minigamesOK = decodeData(minigameTeleportsJSON, &minigamesData)

var skillByUpperName = map[string]int{
	"ATTACK": game.SkillAttack, "DEFENCE": game.SkillDefence,
	"STRENGTH": game.SkillStrength, "HITPOINTS": game.SkillHitpoints,
	"RANGED": game.SkillRanged, "PRAYER": game.SkillPrayer,
	"MAGIC": game.SkillMagic, "COOKING": game.SkillCooking,
	"WOODCUTTING": game.SkillWoodcutting, "FLETCHING": game.SkillFletching,
	"FISHING": game.SkillFishing, "FIREMAKING": game.SkillFiremaking,
	"CRAFTING": game.SkillCrafting, "SMITHING": game.SkillSmithing,
	"MINING": game.SkillMining, "HERBLORE": game.SkillHerblore,
	"AGILITY": game.SkillAgility, "THIEVING": game.SkillThieving,
	"SLAYER": game.SkillSlayer, "FARMING": game.SkillFarming,
	"RUNECRAFTING": game.SkillRunecrafting, "CONSTRUCTION": game.SkillConstruction,
	"HUNTER": game.SkillHunter, "SAILING": game.SkillSailing,
}

func minigameRefusal(p *game.Player, entry *minigameEntry) string {
	if entry.Members && !shared.isMembersWorld() {
		return "You need to be on a members' world to go there."
	}
	for skillName, level := range entry.Skills {
		skill, ok := skillByUpperName[skillName]
		if !ok || p.Skills() == nil {
			continue
		}
		if p.Skills().MaxLevel(skill) < level {
			name := skillName[:1] + strings.ToLower(skillName[1:])
			return fmt.Sprintf("You need a %s level of %d to go there.", name, level)
		}
	}
	if entry.Combat > 0 && p.Skills() != nil && p.Skills().CombatLevel() < entry.Combat {
		return fmt.Sprintf("You need a combat level of %d to go there.", entry.Combat)
	}
	for _, questName := range entry.Quests {
		request := &game.QuestStateRequest{Player: p, Key: questName}
		shared.emit("quest:is-complete", request)
		if !request.Complete {
			return "You need to complete " + questName + " to go there."
		}
	}
	if garden := minigamesData.Minigames["Sorceress's Garden"]; garden != nil &&
		(entry == garden || entry.GroupingName == garden.GroupingName && garden.GroupingName != "") {
		status := map[string]any{"player": p, "unlocked": false}
		shared.emit("sorceress-s-garden:osman-help-status", status)
		if status["unlocked"] != true {
			return "You need to speak to Osman to go there."
		}
	}
	for _, place := range entry.Visited {
		attribute := map[string]string{
			"Keldagrim":  "minigame-teleport:visited-keldagrim",
			"Tithe Farm": "minigame-teleport:visited-tithe-farm",
		}[place]
		if attribute == "" || p.GetAttribute(attribute) != true {
			return "You need to have visited " + place + " to go there."
		}
	}
	return ""
}

func minigameMinutesLeft(lastMinute int) int {
	if lastMinute <= 0 {
		return 0
	}
	left := 20 - (dateMinutes() - lastMinute)
	if left < 0 {
		return 0
	}
	return left
}

func minigameCanStart(p *game.Player) bool {
	last, _ := attrInt(p.GetAttribute("minigame-teleport:last-minute"))
	if left := minigameMinutesLeft(last); left > 0 {
		p.SendMessage(fmt.Sprintf(
			"You must wait another %d minutes before you can use the minigame teleports.", left))
		return false
	}
	return game.CheckTeleportReqs(p, p.Location(), 0, "")
}

func minigameTeleportTo(api *plugins.Api, p *game.Player, x, y int, name string) {
	destination := game.Location{X: x, Y: y, Z: 0}
	if !game.CheckTeleportReqs(p, destination, 0, "") {
		sendVarbit(p, busyVarbit, 0)
		return
	}
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		startHomeTeleport(p, destination, func() {
			minute := dateMinutes()
			p.SetAttribute("minigame-teleport:last-minute", minute)
			if s := senderOf(p); s != nil {
				s.SendVarp(888, minute)
			}
			if name != "" {
				api.EmitCustomEvent("minigame-teleport:arrived", map[string]any{
					"player": p, "minigame": name,
				})
			}
		})
	}, 20, game.TeleportConfirmOptions{
		Refused: func() { sendVarbit(p, busyVarbit, 0) },
	})
}

func minigameAt(childID int) string {
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs == nil {
		return ""
	}
	components, err := defs.GetEnumValues(5924)
	if err != nil {
		return ""
	}
	rows, err := defs.GetEnumValues(5923)
	if err != nil {
		return ""
	}
	component := (951 << 16) | (childID & 0xffff)
	for position, value := range components {
		if number, ok := attrInt(value); !ok || number != component {
			continue
		}
		rowID, ok := attrInt(rows[position])
		if !ok {
			return ""
		}
		row, err := defs.GetDbRow(rowID)
		if err != nil || row == nil {
			return ""
		}
		if values := row.Columns[1]; len(values) > 0 {
			if name, ok := values[0].(string); ok {
				return name
			}
		}
		return ""
	}
	return ""
}

func groupingActivityName(slot int) string {
	if slot <= 0 {
		return ""
	}
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs == nil {
		return ""
	}
	values, err := defs.GetEnumValues(848)
	if err != nil {
		return ""
	}
	name, _ := values[slot].(string)
	return name
}

// MinigameTeleportsPlugin is MinigameTeleports.plugin.js.
var MinigameTeleportsPlugin = plugins.Plugin{
	Name:        "MinigameTeleports",
	Description: "Minigame Teleport spell: opens the minigame list, checks requirements, plays the home teleport cast and applies the 20-minute cooldown.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute("minigame-teleport:visited-keldagrim")
		api.PersistAttribute("minigame-teleport:visited-tithe-farm")
		api.PersistAttribute("minigame-teleport:last-minute")
		api.OnCustomEvent("keldagrim:entered-city", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				p.SetAttribute("minigame-teleport:visited-keldagrim", true)
			}
		})
		api.OnCustomEvent("tithe-farm:entered", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				p.SetAttribute("minigame-teleport:visited-tithe-farm", true)
			}
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			shared.mu.Lock()
			defs := shared.defs
			shared.mu.Unlock()
			if defs == nil {
				return
			}
			itemID := -1
			if event.HasItemID {
				itemID = event.ItemID
			}
			name, _ := defs.GetSpellName(event.ButtonID, itemID)
			if name == "" && event.HasGroupID && event.HasChildID {
				name, _ = defs.GetSpellName((event.GroupID<<16)|(event.ChildID&0xffff), itemID)
			}
			if !strings.EqualFold(name, "minigame teleport") {
				return
			}
			event.Handled = true
			p := event.Player
			if !minigameCanStart(p) {
				return
			}
			if s := senderOf(p); s != nil {
				s.SendVarbit(busyVarbit, 1)
				s.SendInterface(951)
			}
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			grouping := event.GroupID == 76 && event.ChildID == 32
			if event.GroupID != 951 && !grouping {
				return
			}
			if grouping {
				opID := event.Action
				if event.HasOpID {
					opID = event.OpID
				}
				if opID != 1 {
					return
				}
			}
			var entry *minigameEntry
			entryName := ""
			if grouping {
				activity := groupingActivityName(event.Slot)
				for label, candidate := range minigamesData.Minigames {
					if label == activity || (candidate.GroupingName != "" && candidate.GroupingName == activity) {
						entry, entryName = candidate, label
					}
				}
				if entry == nil {
					if event.Slot == 0 || activity != "" {
						event.Handled = true
						event.Player.SendMessage("That activity doesn't have a teleport.")
					}
					return
				}
			} else {
				entryName = minigameAt(event.ChildID)
				entry = minigamesData.Minigames[entryName]
				if entry == nil {
					return
				}
			}
			event.Handled = true
			p := event.Player
			if grouping && !minigameCanStart(p) {
				return
			}
			if s := senderOf(p); s != nil {
				s.SendInterfaceRemoval()
			}
			if why := minigameRefusal(p, entry); why != "" {
				p.SendMessage(why)
				return
			}
			if len(entry.Choices) == 0 {
				minigameTeleportTo(api, p, entry.X, entry.Y, entryName)
				return
			}
			sendVarbit(p, busyVarbit, 1)
			pairs := []any{}
			for _, choice := range entry.Choices {
				choice := choice
				pairs = append(pairs, choice.Option, func() {
					minigameTeleportTo(api, p, choice.X, choice.Y, "")
				})
			}
			pairs = append(pairs, "Cancel", func() { sendVarbit(p, busyVarbit, 0) })
			api.SendMultiChatboxPrompt(p, entry.Prompt, pairs...)
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			if interfaceID, _ := attrInt(m["interfaceId"]); interfaceID == 951 {
				if p := payloadPlayer(payload); p != nil {
					sendVarbit(p, busyVarbit, 0)
				}
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if minute, _ := attrInt(event.Player.GetAttribute("minigame-teleport:last-minute")); minute > 0 {
				if s := senderOf(event.Player); s != nil {
					s.SendVarp(888, minute)
				}
			}
		})
	},
}
