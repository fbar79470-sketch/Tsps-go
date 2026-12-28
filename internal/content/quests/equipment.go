package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Quest-gated equipment (Equipment.Quests.js, 83 lines +
// data/quest-equipment.json transcribed): items worn or
// wielded only after their quest. Only rows whose quest
// is registered in Go are transcribed — Dragon Slayer I,
// Monkey Madness I, Lost City, Death Plateau (climbing
// boots), Desert Treasure I (ancient staff), Elemental
// Workshop I (elemental shield), Heroes' Quest
// (dragon battleaxe and mace) and The Fremennik Trials
// (the Fremennik helms, blade, shield and armour sets)
// Recruitment Drive (initiate sallet, hauberk and
// cuisse) and Wanted! (white knight armour) — because
// upstream fails open for
// a quest the server does not have, so the remaining rows
// arrive with their quests. The refusal is live OSRS's
// two lines; pluginConfig quests:equipment-requirements
// false disables the check; player bots are exempt.

const equipmentRequirementsConfig = "quests:equipment-requirements"

type equipmentRequirement struct {
	questKey  string
	questName string
	message   string
}

var equipmentRequirements = func() map[int]equipmentRequirement {
	rows := []struct {
		key, name string
		items     []int
	}{
		{"dragon_slayer_i", "Dragon Slayer I", []int{
			1127, 2615, 2623, 23209, 23212, 23215, 23218, 23221,
			3481, 2661, 2653, 2669, 12470, 12480, 12460,
			24037, 21892, 22242, 1135, 7370, 7372, 23264,
		}},
		{"monkey_madness_i", "Monkey Madness I", []int{4587, 20000}},
		{"lost_city", "Lost City", []int{1305, 1215, 1231, 5680, 5698}},
		{"death_plateau", "Death Plateau", []int{3105, 23413}},
		{"desert_treasure_i", "Desert Treasure I", []int{4675}},
		{"elemental_workshop_i", "Elemental Workshop I", []int{2890}},
		{"heroes_quest", "Heroes' Quest", []int{1377, 1434}},
		{"fremennik_trials", "The Fremennik Trials", []int{
			3749, 3751, 3755, 3753, 3748, 3757, 3758,
			6128, 6129, 6130, 6137, 6139, 6141,
			6131, 6133, 6135,
		}},
		{"recruitment_drive", "Recruitment Drive", []int{
			5574, 5575, 5576,
		}},
		{"wanted", "Wanted!", []int{
			6609, 6589, 6587, 6591, 6593, 6595, 6597, 6599,
			6607, 6601, 6603, 6611, 6605, 6613, 6619, 6615,
			6623, 6629, 6633, 6621, 6617, 6625, 6627, 6631,
		}},
	}
	out := make(map[int]equipmentRequirement)
	for _, row := range rows {
		for _, itemID := range row.items {
			out[itemID] = equipmentRequirement{questKey: row.key, questName: row.name}
		}
	}
	return out
}()

// CanEquipRequest is the "quest:can-equip" query payload.
type CanEquipRequest struct {
	Player   *game.Player
	ItemID   int
	Allow    bool
	Messages []string
}

func (rt *runtime) equipmentVerb(p *game.Player, itemID int) string {
	if src, ok := p.ItemDefinitions().(game.ItemActionSource); ok && src != nil {
		for _, action := range src.InventoryActions(itemID) {
			if action == "Wield" {
				return "wield"
			}
		}
	}
	return "wear"
}

func (rt *runtime) checkEquipment(request *CanEquipRequest) {
	if request == nil || request.Player == nil {
		return
	}
	if rt.api != nil &&
		rt.api.GetPluginConfig(equipmentRequirementsConfig, true) == false {
		return
	}
	entry, ok := equipmentRequirements[request.ItemID]
	if !ok || request.Player.IsPlayerBot() {
		return
	}
	quest := rt.byKey[entry.questKey]
	if quest == nil || quest.IsComplete(request.Player) {
		return
	}
	request.Allow = false
	if entry.message != "" {
		request.Messages = []string{entry.message}
		return
	}
	request.Messages = []string{
		"You have not earned the right to " + rt.equipmentVerb(request.Player, request.ItemID) + " this yet.",
		"You need to complete the " + entry.questName + " quest first.",
	}
}

func (rt *runtime) registerEquipmentGate(api *plugins.Api) {
	api.OnCanEquip(func(event *plugins.CanEquipEvent) {
		if event == nil || event.Player == nil {
			return
		}
		request := &CanEquipRequest{
			Player: event.Player, ItemID: event.Item.ID(), Allow: true,
		}
		rt.checkEquipment(request)
		if request.Allow {
			return
		}
		allow := false
		event.Allow = &allow
		for _, message := range request.Messages {
			event.Player.SendMessage(message)
		}
	})
	api.OnCustomEvent("quest:can-equip", func(payload any) {
		switch request := payload.(type) {
		case *CanEquipRequest:
			rt.checkEquipment(request)
		case map[string]any:
			p, _ := request["player"].(*game.Player)
			itemID := attrInt(request["itemId"])
			if item, ok := request["item"].(game.Item); ok {
				itemID = item.ID()
			}
			check := &CanEquipRequest{Player: p, ItemID: itemID, Allow: true}
			rt.checkEquipment(check)
			request["allow"] = check.Allow
			request["messages"] = check.Messages
		}
	})
}
