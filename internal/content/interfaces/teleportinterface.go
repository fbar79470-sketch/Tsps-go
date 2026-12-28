package interfaces

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// TeleportInterface (TeleportInterface.plugin.js +
// teleportinterface/Layout|Destinations).

const teleportsGroupID = 30007

type teleportDestination struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Tab         any    `json:"tab"`
	Group       string `json:"group"`
	Tile        []int  `json:"tile"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Terms       string `json:"terms"`
	Type        string `json:"type"`
	KC          string `json:"kc"`
	Live        string `json:"live"`
	Arrival     string `json:"arrival"`
	Admission   string `json:"admission"`
	Unavailable string `json:"unavailable"`
	id          int
	tabs        []string
}

var teleportsData struct {
	Tabs []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"tabs"`
	Destinations []*teleportDestination `json:"destinations"`
}
var teleportsOK = func() bool {
	if !decodeData(teleportsJSON, &teleportsData) {
		return false
	}
	for index, entry := range teleportsData.Destinations {
		entry.id = index + 1
		switch tab := entry.Tab.(type) {
		case string:
			entry.tabs = []string{tab}
		case []any:
			for _, value := range tab {
				if name, ok := value.(string); ok {
					entry.tabs = append(entry.tabs, name)
				}
			}
		}
		if entry.Type == "" {
			entry.Type = "NORMAL"
		}
	}
	return true
}()

func teleportTabOrder() []string {
	order := []string{}
	for _, tab := range teleportsData.Tabs {
		order = append(order, tab.Key)
	}
	return order
}

func teleportTabLabel(key string) string {
	for _, tab := range teleportsData.Tabs {
		if tab.Key == key {
			return tab.Label
		}
	}
	return key
}

func teleportByID(id int) *teleportDestination {
	for _, entry := range teleportsData.Destinations {
		if entry.id == id {
			return entry
		}
	}
	return nil
}

func teleportByKey(key string) *teleportDestination {
	for _, entry := range teleportsData.Destinations {
		if entry.Key == key {
			return entry
		}
	}
	return nil
}

func teleportIconID(entry *teleportDestination) int {
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs == nil {
		return -1
	}
	if id, ok, err := defs.GetObjId(entry.Icon); err == nil && ok {
		return id
	}
	return -1
}

func teleportLevelAt(tile []int) int {
	if len(tile) < 2 {
		return 0
	}
	z := 0
	if len(tile) > 2 {
		z = tile[2]
	}
	shared.mu.Lock()
	fn := shared.wildernessLevel
	shared.mu.Unlock()
	if fn == nil {
		return 0
	}
	return fn(game.Location{X: tile[0], Y: tile[1], Z: z})
}

func teleportPanelText(api *plugins.Api, p *game.Player, entry *teleportDestination, favourites []string) map[string]any {
	info, info2 := "", ""
	lines := []string{}
	if level := teleportLevelAt(entry.Tile); level > 0 && len(entry.Tile) >= 2 {
		z := 0
		if len(entry.Tile) > 2 {
			z = entry.Tile[2]
		}
		multi := ""
		if func() bool {
			shared.mu.Lock()
			fn := shared.wildernessMulti
			shared.mu.Unlock()
			return fn != nil && fn(game.Location{X: entry.Tile[0], Y: entry.Tile[1], Z: z})
		}() {
			multi = ", multi-combat"
		}
		lines = append(lines, fmt.Sprintf("<col=ff5f5f>Level %d Wilderness%s</col>", level, multi))
	}
	if entry.KC != "" {
		request := map[string]any{"player": p, "monster": entry.KC}
		api.EmitCustomEvent("combat-achievements:count", request)
		total, _ := attrInt(request["total"])
		lines = append(lines, fmt.Sprintf("Kill count: <col=ffffff>%d</col>", total))
	}
	if len(lines) > 0 {
		info = lines[0]
	}
	if len(lines) > 1 {
		info2 = lines[1]
	}
	subtitle := entry.Group
	if subtitle == "" && len(entry.tabs) > 0 {
		subtitle = teleportTabLabel(entry.tabs[0])
	}
	favourite := "Favourite"
	for _, key := range favourites {
		if key == entry.Key {
			favourite = "Unfavourite"
		}
	}
	return map[string]any{
		"title": entry.Name, "subtitle": subtitle, "info": info, "info2": info2,
		"description": entry.Description, "favourite": favourite,
	}
}

func teleportGrouped(entries []*teleportDestination, headerOf func(*teleportDestination) string) []any {
	order := []string{}
	sections := map[string][]*teleportDestination{}
	for _, entry := range entries {
		header := headerOf(entry)
		if _, seen := sections[header]; !seen {
			order = append(order, header)
		}
		sections[header] = append(sections[header], entry)
	}
	layout := []any{}
	for _, header := range order {
		layout = append(layout, map[string]any{"header": header})
		members := sections[header]
		sort.SliceStable(members, func(i, j int) bool { return members[i].Name < members[j].Name })
		for _, entry := range members {
			layout = append(layout, entry.id)
		}
	}
	return layout
}

func teleportLayouts(favourites, recent []string) []any {
	layouts := []any{}
	for _, tab := range teleportTabOrder() {
		switch tab {
		case "saved":
			layout := []any{}
			known := func(keys []string) []*teleportDestination {
				found := []*teleportDestination{}
				for _, key := range keys {
					if entry := teleportByKey(key); entry != nil {
						found = append(found, entry)
					}
				}
				return found
			}
			if favs := known(favourites); len(favs) > 0 {
				sort.SliceStable(favs, func(i, j int) bool { return favs[i].Name < favs[j].Name })
				layout = append(layout, map[string]any{"header": "Favourites"})
				for _, entry := range favs {
					layout = append(layout, entry.id)
				}
			}
			if recents := known(recent); len(recents) > 0 {
				layout = append(layout, map[string]any{"header": "Recent"})
				for _, entry := range recents {
					layout = append(layout, entry.id)
				}
			}
			layouts = append(layouts, layout)
		case "all":
			layouts = append(layouts, teleportGrouped(teleportsData.Destinations, func(entry *teleportDestination) string {
				if len(entry.tabs) > 0 {
					return teleportTabLabel(entry.tabs[0])
				}
				return ""
			}))
		default:
			filtered := []*teleportDestination{}
			for _, entry := range teleportsData.Destinations {
				for _, entryTab := range entry.tabs {
					if entryTab == tab {
						filtered = append(filtered, entry)
					}
				}
			}
			layouts = append(layouts, teleportGrouped(filtered, func(entry *teleportDestination) string {
				if entry.Group != "" {
					return entry.Group
				}
				return teleportTabLabel(tab)
			}))
		}
	}
	return layouts
}

func stringListAttr(p *game.Player, key string) []string {
	switch value := p.GetAttribute(key).(type) {
	case []string:
		return append([]string{}, value...)
	case []any:
		list := []string{}
		for _, item := range value {
			if text, ok := item.(string); ok {
				list = append(list, text)
			}
		}
		return list
	}
	return []string{}
}

func teleportSendRows(api *plugins.Api, p *game.Player, active string, hasActive bool) {
	s := senderOf(p)
	if s == nil {
		return
	}
	favourites := stringListAttr(p, "teleports:favourites")
	rows := []map[string]any{}
	for _, entry := range teleportsData.Destinations {
		detail := ""
		if level := teleportLevelAt(entry.Tile); level > 0 {
			detail = fmt.Sprintf(" Lvl %d", level)
		}
		rows = append(rows, map[string]any{
			"id": entry.id, "name": entry.Name, "icon": teleportIconID(entry),
			"detail": detail, "terms": entry.Terms,
			"panel": teleportPanelText(api, p, entry, favourites),
		})
	}
	parts := [][]map[string]any{{}}
	bytesUsed := 2
	for _, row := range rows {
		encoded, _ := json.Marshal(row)
		size := len(encoded) + 1
		if bytesUsed+size > 40000 && len(parts[len(parts)-1]) > 0 {
			parts = append(parts, []map[string]any{})
			bytesUsed = 2
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], row)
		bytesUsed += size
	}
	for index, component := range []int{5, 100, 101} {
		part := []map[string]any{}
		if index < len(parts) {
			part = parts[index]
		}
		encoded, _ := json.Marshal(part)
		s.SendString(string(encoded), (teleportsGroupID<<16)|component)
	}
	layout := map[string]any{"tabs": teleportLayouts(favourites, stringListAttr(p, "teleports:recent"))}
	if hasActive {
		for index, tab := range teleportTabOrder() {
			if tab == active {
				layout["active"] = index
			}
		}
	}
	encoded, _ := json.Marshal(layout)
	s.SendString(string(encoded), (teleportsGroupID<<16)|19)
}

func buildTeleportsInterface() map[string]any {
	group := createWidgetGroup(teleportsGroupID)
	text := func(x, y, width, height int, overrides map[string]any) map[string]any {
		widget := map[string]any{
			"type": typeText, "rawX": x, "rawY": y, "rawWidth": width, "rawHeight": height,
			"width": width, "height": height, "text": "", "fontId": 494,
			"textColor": 0xe8ded0, "textShadowed": true,
		}
		for key, value := range overrides {
			widget[key] = value
		}
		return widget
	}
	box := func(x, y, width, height int, overrides map[string]any) map[string]any {
		widget := map[string]any{
			"type": typeRectangle, "rawX": x, "rawY": y, "rawWidth": width, "rawHeight": height,
			"width": width, "height": height, "filled": true, "color": 0x211b16, "opacity": 32,
		}
		for key, value := range overrides {
			widget[key] = value
		}
		return widget
	}
	root := group.add(0, -1, map[string]any{
		"rawWidth": 18, "rawHeight": 18, "widthMode": 1, "heightMode": 1,
		"width": 494, "height": 316, "xPositionMode": 1, "yPositionMode": 1,
	})
	group.add(1, root, map[string]any{"widthMode": 1, "heightMode": 1, "width": 494, "height": 316})
	labels := []string{}
	for _, tab := range teleportsData.Tabs {
		labels = append(labels, tab.Label)
	}
	for index := 0; index < 7; index++ {
		x := 18 + index*64
		group.add(20+index, root, box(x, 32, 60, 20, map[string]any{
			"color": 0x2b241b, "mouseOverColor": 0x3a3125, "actions": []any{"Open"}, "flags": flagOp1,
		}))
		group.add(30+index, root, text(x, 32, 60, 20, map[string]any{
			"textColor": 0xffd27f, "xTextAlignment": 1, "yTextAlignment": 1,
		}))
	}
	group.add(2, root, box(18, 56, 274, 20, map[string]any{
		"color": 0x2b241b, "mouseOverColor": 0x3a3125, "actions": []any{"Search"}, "flags": flagOp1,
	}))
	group.add(3, root, text(24, 56, 262, 20, map[string]any{
		"yTextAlignment": 1, "actions": []any{"Search"}, "flags": flagOp1,
	}))
	group.add(4, root, text(18, 78, 274, 16, map[string]any{"textColor": 0xffd27f, "yTextAlignment": 1}))
	for _, component := range []int{5, 100, 101, 19} {
		group.add(component, root, map[string]any{"type": typeText, "hidden": true, "isHidden": true})
	}
	list := group.add(6, root, map[string]any{
		"rawX": 18, "rawY": 96, "rawWidth": 258, "rawHeight": 204,
		"width": 258, "height": 204, "scrollWidth": 258, "scrollHeight": 204,
	})
	group.add(7, root, map[string]any{
		"rawX": 276, "rawY": 96, "rawWidth": 16, "rawHeight": 204,
		"width": 16, "height": 204, "noClickThrough": true,
	})
	for slot := 0; slot < 10; slot++ {
		group.add(40+slot, list, box(0, 0, 256, 24, map[string]any{"mouseOverColor": 0x3a3125}))
		group.add(60+slot, list, map[string]any{
			"type": typeGraphic, "rawX": 3, "rawY": 0, "rawWidth": 24, "rawHeight": 22,
			"width": 24, "height": 22, "itemQuantityMode": 0,
		})
		group.add(80+slot, list, text(32, 0, 220, 24, map[string]any{
			"yTextAlignment": 1, "actions": []any{"Select", "Teleport", "Favourite"},
			"flags": flagOp1 | flagOp2 | flagOp3,
		}))
	}
	group.add(8, root, box(298, 56, 178, 244, nil))
	group.add(9, root, map[string]any{
		"type": typeGraphic, "rawX": 304, "rawY": 62, "rawWidth": 36, "rawHeight": 32,
		"width": 36, "height": 32, "itemQuantityMode": 0,
	})
	group.add(10, root, text(344, 60, 126, 20, map[string]any{"fontId": 496, "textColor": 0xff981f, "yTextAlignment": 1}))
	group.add(11, root, text(344, 78, 126, 16, map[string]any{"textColor": 0xb8ab94, "yTextAlignment": 1}))
	group.add(12, root, text(304, 100, 166, 16, nil))
	group.add(13, root, text(304, 116, 166, 16, nil))
	group.add(14, root, text(304, 136, 166, 124, nil))
	group.add(15, root, box(304, 270, 80, 24, map[string]any{
		"color": 0x3b2f20, "mouseOverColor": 0x54432c, "actions": []any{"Teleport"}, "flags": flagOp1,
	}))
	group.add(16, root, text(304, 270, 80, 24, map[string]any{
		"text": "Teleport", "textColor": 0xffd27f, "xTextAlignment": 1, "yTextAlignment": 1,
	}))
	group.add(17, root, box(390, 270, 80, 24, map[string]any{
		"color": 0x3b2f20, "mouseOverColor": 0x54432c, "actions": []any{"Favourite"}, "flags": flagOp1,
	}))
	group.add(18, root, text(390, 270, 80, 24, map[string]any{
		"text": "Favourite", "textColor": 0xffd27f, "xTextAlignment": 1, "yTextAlignment": 1,
	}))
	definition := group.definition()
	definition["search"] = map[string]any{
		"inputComponent": 3, "backgroundComponent": 2, "dataComponent": 5,
		"extraDataComponents": []any{100, 101}, "maxLength": 40,
		"placeholder": "<col=8f7f66>Search destinations...</col>", "caret": "|",
		"textTemplate": "%s", "focusColor": 0x3a3125, "blurColor": 0x2b241b,
	}
	definition["list"] = map[string]any{
		"viewComponent": 6, "scrollbarComponent": 7, "slotCount": 10, "columns": 1,
		"rowHeight": 26, "backgroundStart": 40, "iconStart": 60, "iconBaseY": 1,
		"labelStart": 80, "itemLabel": "%name<col=ff5f5f>%detail</col>",
		"headerLabel": "<col=ff981f>%name</col>", "clickable": true,
		"select": map[string]any{
			"op": 1,
			"texts": map[string]any{
				"title": 10, "subtitle": 11, "info": 12, "info2": 13,
				"description": 14, "favourite": 18,
			},
			"iconComponent":  9,
			"showComponents": []any{15, 16, 17, 18},
		},
	}
	definition["status"] = map[string]any{
		"component": 4, "matches": "Destinations: %total", "empty": "No destinations.",
	}
	tabComponents := []any{}
	labelComponents := []any{}
	labelValues := []any{}
	for index, label := range labels {
		tabComponents = append(tabComponents, 20+index)
		labelComponents = append(labelComponents, 30+index)
		labelValues = append(labelValues, label)
	}
	definition["tabs"] = map[string]any{
		"components": tabComponents, "labelComponents": labelComponents, "labels": labelValues,
		"activeTemplate": "<col=ffffff>%s</col>", "inactiveTemplate": "<col=ffd27f>%s</col>",
		"layoutComponent": 19, "clearQuery": true,
	}
	return definition
}

func teleportTypeOf(name string) game.TeleportType {
	switch strings.ToUpper(name) {
	case "ANCIENT":
		return game.TeleportTypeAncient
	case "LUNAR":
		return game.TeleportTypeLunar
	case "ARCEUUS":
		return game.TeleportTypeArceuus
	}
	return game.TeleportTypeNormal
}

func teleportGo(api *plugins.Api, p *game.Player, entry *teleportDestination, tile []int) {
	if len(tile) < 2 {
		return
	}
	z := 0
	if len(tile) > 2 {
		z = tile[2]
	}
	destination := game.Location{X: tile[0], Y: tile[1], Z: z}
	if !game.CheckTeleportReqs(p, destination, 0, "") {
		return
	}
	if entry.Admission != "" {
		request := map[string]any{"player": p, "allowed": false, "reason": nil, "handled": false}
		api.EmitCustomEvent(entry.Admission, request)
		if request["handled"] != true {
			p.SendMessage("You can't go there right now.")
			return
		}
		if request["allowed"] == false {
			if entry.Admission == "entrana:check-items" {
				p.SendMessage("You cannot take weapons, armour or other forbidden items to Entrana.")
			} else {
				p.SendMessage("You can't go there right now.")
			}
			return
		}
	}
	if entry.Arrival != "" {
		api.EmitCustomEvent(entry.Arrival, map[string]any{"player": p})
	}
	recent := []string{entry.Key}
	for _, key := range stringListAttr(p, "teleports:recent") {
		if key != entry.Key && len(recent) < 5 {
			recent = append(recent, key)
		}
	}
	p.SetAttribute("teleports:recent", recent)
	game.Teleport(p, destination, teleportTypeOf(entry.Type), nil, nil)
}

func teleportTo(api *plugins.Api, p *game.Player, entry *teleportDestination) {
	if s := senderOf(p); s != nil {
		s.SendInterfaceRemoval()
	}
	tile := entry.Tile
	if entry.Live != "" {
		request := map[string]any{"player": p}
		api.EmitCustomEvent(entry.Live, request)
		if value, present := request["tile"]; present {
			switch live := value.(type) {
			case []int:
				tile = live
			case []any:
				tile = nil
				for _, item := range live {
					if number, ok := attrInt(item); ok {
						tile = append(tile, number)
					}
				}
			case game.Location:
				tile = []int{live.X, live.Y, live.Z}
			case nil:
				tile = nil
			}
		}
	}
	if len(tile) < 2 {
		message := entry.Unavailable
		if message == "" {
			message = "You can't teleport there right now."
		}
		p.SendMessage(message)
		return
	}
	level := teleportLevelAt(tile)
	if entry.Live == "" {
		level = teleportLevelAt(entry.Tile)
	}
	if level > 0 && p.GetAttribute("teleports:skip-wilderness-warning") != true {
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
			if s := senderOf(p); s != nil {
				s.SendInterfaceRemoval()
			}
			if int(option) == 3 {
				p.SetAttribute("teleports:skip-wilderness-warning", true)
			}
			if int(option) == 1 || int(option) == 3 {
				teleportGo(api, p, entry, tile)
			}
		}), "Yes.", "No.", "Yes, and don't ask again.").SetTitle(
			fmt.Sprintf("Teleport into level %d Wilderness?", level)))
		if manager := p.GetDialogueManager(); manager != nil {
			manager.StartDialogues(chain)
		}
		return
	}
	teleportGo(api, p, entry, tile)
}

func openTeleports(api *plugins.Api, p *game.Player, parts []string) bool {
	if p == nil {
		return true
	}
	if len(parts) > 1 && strings.EqualFold(parts[1], "last") {
		recent := stringListAttr(p, "teleports:recent")
		if len(recent) > 0 {
			if entry := teleportByKey(recent[0]); entry != nil {
				teleportTo(api, p, entry)
				return true
			}
		}
		p.SendMessage("You haven't teleported with ::teleports yet.")
		return true
	}
	query := ""
	if len(parts) > 1 {
		query = strings.Join(parts[1:], " ")
	}
	s := senderOf(p)
	if s == nil {
		return true
	}
	p.SetInterfaceId(teleportsGroupID)
	mountWithOptions(p, mainModalUID, teleportsGroupID, 0, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: 227, Args: []protocol.ScriptArg{
			protocol.ScriptArgInt((teleportsGroupID << 16) | 1),
			protocol.ScriptArgString("Server Teleports"),
		}}},
	})
	p.SetAttribute("teleports:selected", nil)
	tab, _ := p.GetAttribute("teleports:tab").(string)
	valid := false
	for _, candidate := range teleportTabOrder() {
		if candidate == tab {
			valid = true
		}
	}
	if query != "" || !valid {
		tab = "all"
	}
	p.SetAttribute("teleports:tab", tab)
	teleportSendRows(api, p, tab, true)
	search := query
	if len(search) > 40 {
		search = search[:40]
	}
	s.SendString(search, (teleportsGroupID<<16)|3)
	for _, component := range []int{15, 16, 17, 18} {
		s.SendInterfaceDisplayState((teleportsGroupID<<16)|component, true)
	}
	s.ClearItemOnInterface((teleportsGroupID << 16) | 9)
	s.SendString("Teleports", (teleportsGroupID<<16)|10)
	s.SendString("", (teleportsGroupID<<16)|11)
	s.SendString("", (teleportsGroupID<<16)|12)
	s.SendString("", (teleportsGroupID<<16)|13)
	s.SendString("Select a destination to see where it goes. Right-click one to teleport straight there or keep it as a favourite.",
		(teleportsGroupID<<16)|14)
	return true
}

// TeleportInterfacePlugin is TeleportInterface.plugin.js.
var TeleportInterfacePlugin = plugins.Plugin{
	Name:        "TeleportInterface",
	Description: "Adds the ::teleports command, a searchable teleport list with tabs, favourites, recent teleports and a Wilderness warning.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.RegisterCustomInterface(buildTeleportsInterface())
		api.PersistAttribute("teleports:favourites", []string{})
		api.PersistAttribute("teleports:recent", []string{})
		api.PersistAttribute("teleports:skip-wilderness-warning", false)
		api.RegisterCommand("teleports", func(event *game.CommandEvent) bool {
			return openTeleports(api, event.Player, event.Parts)
		}, 0, "Browse teleport destinations (Ctrl+;, optional search text, or 'last')")
		api.OnCustomEvent("teleports:open", func(payload any) {
			m := payloadMap(payload)
			parts, _ := m["parts"].([]string)
			openTeleports(api, payloadPlayer(payload), parts)
		})
		tabUIDs := []int{}
		for index := 0; index < 7; index++ {
			tabUIDs = append(tabUIDs, (teleportsGroupID<<16)|(20+index))
		}
		api.OnInterfaceActionButton(tabUIDs, func(event *plugins.InterfaceActionClickEvent) bool {
			if event.Player.GetInterfaceId() != teleportsGroupID {
				return false
			}
			index := (event.ButtonID & 0xffff) - 20
			if order := teleportTabOrder(); index >= 0 && index < len(order) {
				event.Player.SetAttribute("teleports:tab", order[index])
			}
			return true
		})
		rowUIDs := []int{}
		for slot := 0; slot < 10; slot++ {
			rowUIDs = append(rowUIDs, (teleportsGroupID<<16)|(80+slot))
		}
		api.OnInterfaceActionButton(rowUIDs, func(event *plugins.InterfaceActionClickEvent) bool {
			p := event.Player
			if p.GetInterfaceId() != teleportsGroupID {
				return false
			}
			entry := teleportByID(event.Slot)
			if entry == nil {
				return true
			}
			switch event.OpID {
			case 2:
				teleportTo(api, p, entry)
			case 3:
				favourites := stringListAttr(p, "teleports:favourites")
				kept := []string{}
				for _, key := range favourites {
					if key != entry.Key {
						kept = append(kept, key)
					}
				}
				if len(kept) == len(favourites) {
					kept = append(kept, entry.Key)
				}
				p.SetAttribute("teleports:favourites", kept)
				teleportSendRows(api, p, "", false)
			default:
				p.SetAttribute("teleports:selected", entry.Key)
			}
			return true
		})
		selected := func(p *game.Player) *teleportDestination {
			if p.GetInterfaceId() != teleportsGroupID {
				return nil
			}
			key, _ := p.GetAttribute("teleports:selected").(string)
			return teleportByKey(key)
		}
		api.OnInterfaceActionButton([]int{(teleportsGroupID << 16) | 15, (teleportsGroupID << 16) | 16},
			func(event *plugins.InterfaceActionClickEvent) bool {
				if entry := selected(event.Player); entry != nil {
					teleportTo(api, event.Player, entry)
				}
				return true
			})
		api.OnInterfaceActionButton([]int{(teleportsGroupID << 16) | 17, (teleportsGroupID << 16) | 18},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				if entry := selected(p); entry != nil {
					favourites := stringListAttr(p, "teleports:favourites")
					kept := []string{}
					for _, key := range favourites {
						if key != entry.Key {
							kept = append(kept, key)
						}
					}
					if len(kept) == len(favourites) {
						kept = append(kept, entry.Key)
					}
					p.SetAttribute("teleports:favourites", kept)
					teleportSendRows(api, p, "", false)
				}
				return true
			})
	},
}
