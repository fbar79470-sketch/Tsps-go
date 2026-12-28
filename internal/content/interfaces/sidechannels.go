package interfaces

import (
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// SideChannels (SideChannels.plugin.js): social tab bar.

type sideReplacement struct {
	group   int
	onMount func()
}

var (
	sideChatReplacements     = map[*game.Player]*sideReplacement{}
	sideClanReplacements     = map[*game.Player]*sideReplacement{}
	sideGroupingReplacements = map[*game.Player]*sideReplacement{}
)

var sideTabs = []struct{ button, group int }{
	{2, 7}, {3, 701}, {4, 702}, {5, 76},
}

func sideSelectedTab(p *game.Player) int {
	if tab, ok := attrInt(p.GetAttribute("side-channels:tab")); ok && tab >= 0 && tab < len(sideTabs) {
		return tab
	}
	return 0
}

func sideReplacementFor(p *game.Player, tab int) *sideReplacement {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	switch tab {
	case 0:
		return sideChatReplacements[p]
	case 1:
		return sideClanReplacements[p]
	case 3:
		return sideGroupingReplacements[p]
	}
	return nil
}

func sideMountSelected(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	tab := sideSelectedTab(p)
	replacement := sideReplacementFor(p, tab)
	group := sideTabs[tab].group
	if replacement != nil {
		group = replacement.group
	}
	s.SendVarbit(13071, tab)
	s.SendSubInterface((707<<16)|7, group, 1)
	if group == 76 {
		s.SendInterfaceFlagsRange((76<<16)|32, 0, 30, flagOp1)
		s.SendInterfaceFlagsRange((76<<16)|26, 0, 30, flagOp1)
	}
	if replacement != nil && replacement.onMount != nil {
		replacement.onMount()
	}
}

func sideRestore(p *game.Player) {
	shared.mu.Lock()
	_, hasReplacement := sideChatReplacements[p]
	shared.mu.Unlock()
	if sideSelectedTab(p) != 0 || hasReplacement {
		sideMountSelected(p)
	}
}

func sideReplace(p *game.Player, tab int, replacements map[*game.Player]*sideReplacement, payload map[string]any) {
	group, hasGroup := attrInt(payload["group"])
	shared.mu.Lock()
	if !hasGroup {
		delete(replacements, p)
	} else {
		onMount, _ := payload["onMount"].(func())
		replacements[p] = &sideReplacement{group: group, onMount: onMount}
	}
	shared.mu.Unlock()
	if hasGroup {
		p.SetAttribute("side-channels:tab", tab)
		if tab != 0 {
			if s := senderOf(p); s != nil {
				s.SendTab(7)
			}
		}
	}
	if sideSelectedTab(p) == tab {
		sideMountSelected(p)
	}
}

// SideChannelsPlugin is SideChannels.plugin.js.
var SideChannelsPlugin = plugins.Plugin{
	Name:        "SideChannels",
	Description: "Tab bar of the social tab, switching between chat channel, Your Clan and grouping, and remembering the chosen tab between logins.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute("side-channels:tab", 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			p := event.Player
			s := senderOf(p)
			if s == nil {
				return
			}
			entries := []any{}
			shared.mu.Lock()
			defs := shared.defs
			shared.mu.Unlock()
			if defs != nil {
				if values, err := defs.GetEnumValues(850); err == nil {
					keys := make([]int, 0, len(values))
					for key := range values {
						keys = append(keys, key)
					}
					sort.Ints(keys)
					for _, key := range keys {
						entries = append(entries, []any{key, -1})
					}
				}
			}
			s.SendContentData("grouping-tab", []protocol.ContentDataset{{
				Key: "enumOverrides",
				Rows: []any{map[string]any{
					"enumId": 850, "valueType": "I", "defaultValue": -1, "entries": entries,
				}},
			}})
			member := 0
			if shared.isMembersWorld() {
				member = 1
			}
			s.SendClientScript(828, game.ClientScriptInt(member))
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if !event.HasGroupID || event.GroupID != 707 {
				return
			}
			for tab, candidate := range sideTabs {
				if candidate.button == event.ChildID {
					event.Player.SetAttribute("side-channels:tab", tab)
					sideMountSelected(event.Player)
					event.Handled = true
					return
				}
			}
		})
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				sideRestore(p)
			}
		})
		api.OnCustomEvent("gameframe:ready", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				sideRestore(p)
			}
		})
		api.OnCustomEvent("gameframe:tab-mounted", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			if group, _ := attrInt(m["group"]); group == 707 {
				if p := payloadPlayer(payload); p != nil {
					sideRestore(p)
				}
			}
		})
		api.OnCustomEvent("side-channels:replace-chat-channel", func(payload any) {
			if m := payloadMap(payload); m != nil {
				if p := payloadPlayer(payload); p != nil {
					sideReplace(p, 0, sideChatReplacements, m)
				}
			}
		})
		api.OnCustomEvent("side-channels:replace-your-clan", func(payload any) {
			if m := payloadMap(payload); m != nil {
				if p := payloadPlayer(payload); p != nil {
					sideReplace(p, 1, sideClanReplacements, m)
				}
			}
		})
		api.OnCustomEvent("side-channels:replace-grouping", func(payload any) {
			if m := payloadMap(payload); m != nil {
				if p := payloadPlayer(payload); p != nil {
					sideReplace(p, 3, sideGroupingReplacements, m)
				}
			}
		})
	},
}
