package interfaces

import (
	"encoding/json"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Commands (Commands.plugin.js): searchable command list,
// custom interface 30004.

const commandsGroupID = 30004

func buildCommandsInterface() map[string]any {
	group := createWidgetGroup(commandsGroupID)
	uid := group.uid
	root := group.add(0, -1, map[string]any{
		"rawWidth": 18, "rawHeight": 18, "widthMode": 1, "heightMode": 1,
		"width": 494, "height": 316, "xPositionMode": 1, "yPositionMode": 1,
	})
	group.add(1, root, map[string]any{"widthMode": 1, "heightMode": 1, "width": 494, "height": 316})
	group.add(4, root, map[string]any{
		"type": typeRectangle, "rawX": 18, "rawY": 32, "rawWidth": 442, "rawHeight": 24,
		"width": 442, "height": 24, "filled": true, "color": 0x2b241b, "mouseOverColor": 0x3a3125,
		"actions": []any{"Search"}, "flags": flagOp1,
	})
	group.add(5, root, map[string]any{
		"type": typeText, "rawX": 24, "rawY": 32, "rawWidth": 430, "rawHeight": 24,
		"width": 430, "height": 24, "fontId": 494, "textColor": 0xe8ded0, "textShadowed": true,
		"yTextAlignment": 1, "actions": []any{"Search"}, "flags": flagOp1,
	})
	group.add(6, root, map[string]any{
		"type": typeText, "rawX": 18, "rawY": 58, "rawWidth": 442, "rawHeight": 16,
		"width": 442, "height": 16, "fontId": 494, "textColor": 0xffd27f,
	})
	group.add(7, root, map[string]any{"type": typeText, "hidden": true, "isHidden": true})
	list := group.add(2, root, map[string]any{
		"rawX": 18, "rawY": 78, "rawWidth": 442, "rawHeight": 222,
		"width": 442, "height": 222, "scrollWidth": 442, "scrollHeight": 222,
	})
	group.add(3, root, map[string]any{
		"rawX": 464, "rawY": 78, "rawWidth": 16, "rawHeight": 222,
		"width": 16, "height": 222, "noClickThrough": true,
	})
	for row := 0; row < 16; row++ {
		group.add(30+row, list, map[string]any{
			"rawY": row * 16, "rawWidth": 442, "rawHeight": 16, "width": 442, "height": 16,
		})
		group.add(10+row, list, map[string]any{
			"type": typeText, "rawY": row * 16, "rawWidth": 442, "rawHeight": 16,
			"width": 442, "height": 16, "text": "", "fontId": 494, "textColor": 0xe8ded0,
			"textShadowed": true, "yTextAlignment": 1,
		})
	}
	definition := group.definition()
	definition["search"] = map[string]any{
		"inputComponent": 5, "backgroundComponent": 4, "dataComponent": 7,
		"maxLength": 60, "placeholder": "Search commands...", "caret": "|",
		"textTemplate": "Search: %s", "focusColor": 0x3a3125, "blurColor": 0x2b241b,
	}
	definition["list"] = map[string]any{
		"viewComponent": 2, "scrollbarComponent": 3, "slotCount": 16, "columns": 1,
		"rowHeight": 16, "iconStart": 10, "backgroundStart": 30,
		"itemLabel": "%name", "textOnly": true,
	}
	definition["status"] = map[string]any{
		"component": 6, "matches": "Commands: %total", "empty": "No matching commands.",
	}
	_ = uid
	return definition
}

func openCommands(api *plugins.Api, p *game.Player, parts []string) bool {
	s := senderOf(p)
	if s == nil {
		return true
	}
	rows := []map[string]any{}
	for index, registered := range api.GetRegisteredCommands(p) {
		name := "::" + registered.Command
		if registered.Description != "" {
			name += " - " + registered.Description
		}
		rows = append(rows, map[string]any{"id": index + 1, "name": name})
	}
	p.SetInterfaceId(commandsGroupID)
	mountWithOptions(p, mainModalUID, commandsGroupID, 0, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: 227, Args: []protocol.ScriptArg{
			protocol.ScriptArgInt((commandsGroupID << 16) | 1),
			protocol.ScriptArgString("Commands"),
		}}},
	})
	encoded, _ := json.Marshal(rows)
	s.SendString(string(encoded), (commandsGroupID<<16)|7)
	search := ""
	if len(parts) > 1 {
		search = strings.Join(parts[1:], " ")
	}
	if len(search) > 60 {
		search = search[:60]
	}
	s.SendString(search, (commandsGroupID<<16)|5)
	return true
}

// CommandsPlugin is Commands.plugin.js.
var CommandsPlugin = plugins.Plugin{
	Name:        "Commands",
	Description: "A searchable in-game list of the commands available to the player, opened with ::commands.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.RegisterCustomInterface(buildCommandsInterface())
		api.RegisterCommand("commands", func(event *game.CommandEvent) bool {
			return openCommands(api, event.Player, event.Parts)
		}, 0, "Search available commands (Ctrl+/, optional search text)")
		api.OnCustomEvent("commands:open", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			parts, _ := m["parts"].([]string)
			openCommands(api, payloadPlayer(payload), parts)
		})
	},
}
