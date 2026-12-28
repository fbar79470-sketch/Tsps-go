package interfaces

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// FriendsList (FriendsList.plugin.js).

// FriendsListPlugin is FriendsList.plugin.js.
var FriendsListPlugin = plugins.Plugin{
	Name:        "FriendsList",
	Description: "Friends list and friends chat: private messages, chat filters and friends-chat channels.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("friends:send-private-message", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			senderPlayer, _ := m["sender"].(*game.Player)
			recipient, _ := m["recipient"].(*game.Player)
			text, _ := m["text"].(string)
			if senderPlayer == nil || recipient == nil || !fcAllowChat(senderPlayer, text) {
				return
			}
			m["sent"] = fcDeliverPrivateMessage(senderPlayer, recipient, text)
		})
		api.OnCustomEvent("friends-chat:system-channel", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			key, _ := m["key"].(string)
			if key == "" {
				return
			}
			if channel, ok := m["channel"].(map[string]any); ok && channel != nil {
				fcRegisterSystemChannel(key, channel)
			} else {
				fcRemoveSystemChannel(key)
			}
		})
		api.OnCustomEvent("friends-chat:channel", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			if key, _ := m["key"].(string); key != "" {
				m["channel"] = fcChannelByKey(key)
			} else if p := payloadPlayer(payload); p != nil {
				m["channel"] = fcChannelOf(p)
			}
			m["ranks"] = friendsChatRanks
		})
		api.OnCustomEvent("friends-chat:join", func(payload any) {
			m := payloadMap(payload)
			p := payloadPlayer(payload)
			if m == nil || p == nil {
				return
			}
			owner, _ := m["owner"].(string)
			m["joined"] = fcJoin(p, owner, m["notify"] != false, false)
		})
		api.OnCustomEvent("friends-chat:leave", func(payload any) {
			m := payloadMap(payload)
			if p := payloadPlayer(payload); p != nil {
				fcLeave(p, m == nil || m["notify"] != false)
			}
		})
		api.OnCustomEvent("display-names:changed", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				fcOnDisplayNameChanged(p)
			}
		})
		api.PersistAttribute(chatFiltersAttr)
		api.PersistAttribute(friendsPanelAttr, 0)
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				fcRestorePanel(p)
			}
		})
		api.OnCustomEvent("gameframe:ready", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				fcRestorePanel(p)
			}
		})
		api.OnCustomEvent("gameframe:tab-mounted", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			if group, _ := attrInt(m["group"]); group == 429 {
				if p := payloadPlayer(payload); p != nil {
					fcRestorePanel(p)
				}
			}
		})
		api.OnCanAttack(func(event *plugins.CanAttackEvent) {
			if event.Allow != nil || event.Attacker == nil || event.Target == nil {
				return
			}
			attacker := event.Attacker.AsPlayer()
			if attacker == nil || !attacker.IsPlayerBot() {
				return
			}
			target := event.Target.AsPlayer()
			if target == nil || attacker == target {
				return
			}
			channel := attacker.GetAttribute(clanChatAttr)
			if channel != nil && channel == target.GetAttribute(clanChatAttr) {
				event.Allow = plugins.BoolPtr(false)
			}
		})
		api.RegisterCommand("worlds", worldsCommand, game.RightsNone, "List worlds")
		api.RegisterCommand("hop", hopCommand, game.RightsNone, "Hop to another world")
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			fcOnLogin(event.Player)
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			fcOnLogout(event.Player)
		})
		api.OnSocialPacket(func(event *plugins.SocialPacketEvent) {
			p := event.Player
			packet := event.Packet
			switch packet.Kind {
			case game.SocialPacketFriendsChatAction:
				switch packet.Action {
				case "join":
					fcRequestJoin(p, packet.Name)
				case "leave":
					fcLeave(p, true)
				case "kick":
					fcKick(p, packet.Name)
				case "add_friend", "remove_friend", "set_friend_rank", "add_ignore", "remove_ignore":
					fcHandleRelationAction(p, packet.Action, packet.Name, packet.Rank)
				}
			case game.SocialPacketPrivateMessage:
				if recipient, text, delivered := fcHandlePrivateMessage(p, packet.Recipient, packet.Text); delivered {
					api.EmitCustomEvent("friends:private-message", map[string]any{
						"sender": p, "recipient": recipient, "text": text,
					})
				}
			case game.SocialPacketChatFilter:
				fcSetChatFilters(p, packet.PublicMode, packet.PrivateMode, packet.TradeMode)
			case game.SocialPacketChat:
				if packet.MessageType != "friends_chat" {
					return
				}
				fcHandleChat(p, packet.Text)
			default:
				return
			}
			event.Handled = true
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			opID := event.Action
			if event.HasOpID {
				opID = event.OpID
			}
			option := ""
			if event.HasOption {
				option = event.Option
			}
			if fcHandleWidgetAction(event.Player, event.GroupID, event.ChildID, option, opID) {
				event.Handled = true
			}
		})
	},
}
