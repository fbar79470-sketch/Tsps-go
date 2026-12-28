package interfaces

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Teleports (Teleports.plugin.js): legacy home/training/PvP/
// boss teleport buttons. PvP hotspot anchors come from
// PlayerBots' WildernessHotspotRegistry (unported): only
// varrock_ditch is enabled in upstream bot-sites.json
// (3243,3526); the other three options close the dialogue,
// exactly as a missing hotspot does upstream.

var bossTeleportDestinations = map[int]game.Location{
	28151: {X: 3290, Y: 3847}, 28152: {X: 3261, Y: 3927},
	28153: {X: 2979, Y: 3846}, 28154: {X: 2977, Y: 3702},
	28155: {X: 3010, Y: 3849}, 28156: {X: 3233, Y: 10341},
	28157: {X: 3320, Y: 3796}, 28158: {X: 3219, Y: 3788},
	28159: {X: 3077, Y: 9772},
}

var countDraynorDestination = game.Location{X: 3077, Y: 9772}

type teleportOption struct {
	label       string
	destination *game.Location
	nextPage    int
	hasNext     bool
	close       bool
	empty       bool
}

func locPtr(x, y int) *game.Location { return &game.Location{X: x, Y: y} }

func bossTeleportPages() [][]teleportOption {
	dest := func(id int) *game.Location {
		loc := bossTeleportDestinations[id]
		return &loc
	}
	return [][]teleportOption{
		{{label: "Callisto", destination: dest(28151)},
			{label: "Chaos Elemental", destination: dest(28152)},
			{label: "Chaos Fanatic", destination: dest(28153)},
			{label: "Crazy Archaeologist", destination: dest(28154)},
			{label: "More options", nextPage: 1, hasNext: true}},
		{{label: "KBD", destination: dest(28155)},
			{label: "Scorpia", destination: dest(28156)},
			{label: "Venenatis", destination: dest(28157)},
			{label: "Vet'ion", destination: dest(28158)},
			{label: "More options", nextPage: 2, hasNext: true}},
		{{label: "Count Draynor", destination: dest(28159)},
			{label: "Deranged Archaeologist", destination: locPtr(3682, 3718)},
			{label: "Elvarg", destination: locPtr(2845, 9636)},
			{label: "Vorkath", destination: locPtr(2272, 4052)},
			{label: "More options", nextPage: 3, hasNext: true}},
		{{label: "Araxxor", destination: locPtr(3658, 9816)},
			{label: "Royal Titans", destination: locPtr(2950, 9574)},
			{label: "Hueycoatl", destination: locPtr(1524, 3290)},
			{label: "Sarachnis", destination: locPtr(1842, 9913)},
			{label: "More options", nextPage: 4, hasNext: true}},
		{{label: "Back", nextPage: 3, hasNext: true},
			{label: "Close", close: true},
			{empty: true}, {empty: true}, {empty: true}},
	}
}

func pvpTeleportPages() [][]teleportOption {
	return [][]teleportOption{
		{{label: "Edge Ditch", empty: true},
			{label: "Varrock Ditch (F2P)", destination: locPtr(3243, 3526)},
			{label: "Revs Entrance", empty: true},
			{label: "Green Dragons", empty: true},
			{label: "More options", nextPage: 1, hasNext: true}},
		{{label: "Back", nextPage: 0, hasNext: true},
			{label: "Close", close: true},
			{empty: true}, {empty: true}, {empty: true}},
	}
}

func spellbookTeleportType(p *game.Player) game.TeleportType {
	switch p.Spellbook() {
	case game.SpellbookAncient:
		return game.TeleportTypeAncient
	case game.SpellbookLunar:
		return game.TeleportTypeLunar
	case game.SpellbookArceuus:
		return game.TeleportTypeArceuus
	}
	return game.TeleportTypeNormal
}

func legacyTeleport(p *game.Player, destination *game.Location) {
	if destination == nil || !game.CheckTeleportReqs(p, *destination, 0, "") {
		p.SetAttribute("count_draynor:pending_instance", false)
		return
	}
	p.SetAttribute("count_draynor:pending_instance", *destination == countDraynorDestination)
	game.Teleport(p, *destination, spellbookTeleportType(p), nil, nil)
}

func sendFiveOptionDialogue(p *game.Player, title string, options []teleportOption) {
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendString(title, 2493)
	for i := 0; i < 5; i++ {
		label := ""
		if i < len(options) {
			label = options[i].label
		}
		s.SendString(label, 2494+i)
	}
	s.SendChatboxInterface(2492, false)
}

func closeTeleportDialogue(p *game.Player) {
	p.SetAttribute("teleports:pvp_page", nil)
	p.SetAttribute("teleports:boss_page", nil)
	if s := senderOf(p); s != nil {
		s.SendInterfaceRemoval()
	}
}

func openTeleportDialogue(p *game.Player, boss bool, pageIndex int) {
	pages := pvpTeleportPages()
	title := "PvP hotspots"
	if boss {
		pages = bossTeleportPages()
		title = "Boss teleports"
	}
	if pageIndex < 0 || pageIndex >= len(pages) {
		pageIndex = 0
	}
	if boss {
		p.SetAttribute("teleports:boss_page", pageIndex)
		p.SetAttribute("teleports:pvp_page", nil)
	} else {
		p.SetAttribute("teleports:pvp_page", pageIndex)
		p.SetAttribute("teleports:boss_page", nil)
	}
	sendFiveOptionDialogue(p, title, pages[pageIndex])
}

var dialogueOptionButtonIDs = []int{2494, 2495, 2496, 2497, 2498, 2482, 2483, 2484, 2485}

func handleTeleportDialogueOption(p *game.Player, buttonID int, boss bool) bool {
	attribute := "teleports:pvp_page"
	pages := pvpTeleportPages()
	if boss {
		attribute = "teleports:boss_page"
		pages = bossTeleportPages()
	}
	pageIndex, ok := attrInt(p.GetAttribute(attribute))
	if !ok {
		return false
	}
	optionIndex := -1
	for index, id := range dialogueOptionButtonIDs {
		if id == buttonID {
			optionIndex = index
		}
	}
	if optionIndex < 0 {
		return false
	}
	if pageIndex < 0 || pageIndex >= len(pages) || optionIndex >= len(pages[pageIndex]) {
		closeTeleportDialogue(p)
		return true
	}
	option := pages[pageIndex][optionIndex]
	if option.hasNext {
		openTeleportDialogue(p, boss, option.nextPage)
		return true
	}
	if option.close || option.empty || option.destination == nil {
		closeTeleportDialogue(p)
		return true
	}
	destination := option.destination
	closeTeleportDialogue(p)
	legacyTeleport(p, destination)
	return true
}

func handleTeleportButton(p *game.Player, buttonID int) bool {
	if p == nil {
		return false
	}
	switch buttonID {
	case 19210, 21741: // home
		shared.mu.Lock()
		home := shared.defaultLocation
		shared.mu.Unlock()
		if home == nil {
			p.SetAttribute("count_draynor:pending_instance", false)
			return true
		}
		legacyTeleport(p, home)
		return true
	case 1170, 13053, 30083: // PvP menu
		openTeleportDialogue(p, false, 0)
		return true
	case 7455, 13087, 30138: // boss menu
		openTeleportDialogue(p, true, 0)
		return true
	case 1164, 13035, 30064: // training
		legacyTeleport(p, locPtr(2955, 3816))
		return true
	}
	for _, id := range dialogueOptionButtonIDs {
		if id == buttonID {
			if handleTeleportDialogueOption(p, buttonID, true) {
				return true
			}
			return handleTeleportDialogueOption(p, buttonID, false)
		}
	}
	if destination, ok := bossTeleportDestinations[buttonID]; ok {
		legacyTeleport(p, &destination)
		return true
	}
	return false
}

// TeleportsPlugin is Teleports.plugin.js.
var TeleportsPlugin = plugins.Plugin{
	Name:        "Teleports",
	Description: "Handles the home, training, PvP and boss teleport buttons and their dialogue menus, including boss instance destinations.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		ids := []int{
			19210, 21741, 1170, 13053, 30083, 7455, 13087, 30138,
			28151, 28152, 28153, 28154, 28155, 28156, 28157, 28158, 28159,
			1164, 13035, 30064,
		}
		ids = append(ids, dialogueOptionButtonIDs...)
		api.OnButton(ids, func(event *plugins.ButtonClickEvent) bool {
			return handleTeleportButton(event.Player, event.ButtonID)
		})
		api.OnInterfaceActionButton(ids, func(event *plugins.InterfaceActionClickEvent) bool {
			return handleTeleportButton(event.Player, event.ButtonID)
		})
	},
}
