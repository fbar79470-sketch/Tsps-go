package interfaces

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Grouping panel (Layout/Rows/Panel.Grouping.js), custom
// interface 30020.

const groupingGroupID = 30020

func groupingUID(component int) int { return (groupingGroupID << 16) | component }

func buildGroupingInterface() map[string]any {
	group := createWidgetGroup(groupingGroupID)
	text := func(x, y, width, height int, overrides map[string]any) map[string]any {
		base := map[string]any{
			"type": typeText, "rawX": x, "rawY": y, "rawWidth": width, "rawHeight": height,
			"width": width, "height": height, "text": "", "fontId": 494,
			"textColor": 0xe8ded0, "textShadowed": true,
		}
		for key, value := range overrides {
			base[key] = value
		}
		return base
	}
	box := func(x, y, width, height int, overrides map[string]any) map[string]any {
		base := map[string]any{
			"type": typeRectangle, "rawX": x, "rawY": y, "rawWidth": width, "rawHeight": height,
			"width": width, "height": height, "filled": true, "color": 0x211b16, "opacity": 32,
		}
		for key, value := range overrides {
			base[key] = value
		}
		return base
	}
	root := group.add(0, -1, map[string]any{
		"rawWidth": 18, "rawHeight": 18, "widthMode": 1, "heightMode": 1,
		"width": 494, "height": 316, "xPositionMode": 1, "yPositionMode": 1,
	})
	group.add(1, root, map[string]any{"widthMode": 1, "heightMode": 1, "width": 494, "height": 316})
	for index := 0; index < 3; index++ {
		x := 18 + index*88
		group.add(20+index, root, box(x, 32, 84, 20, map[string]any{
			"color": 0x2b241b, "mouseOverColor": 0x3a3125, "actions": []any{"Open"}, "flags": flagOp1,
		}))
		group.add(30+index, root, text(x, 32, 84, 20, map[string]any{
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
	group.add(5, root, map[string]any{"type": typeText, "hidden": true, "isHidden": true})
	group.add(18, root, map[string]any{"type": typeText, "hidden": true, "isHidden": true})
	list := group.add(6, root, map[string]any{
		"rawX": 18, "rawY": 96, "rawWidth": 258, "rawHeight": 204,
		"width": 258, "height": 204, "scrollWidth": 258, "scrollHeight": 204,
	})
	group.add(7, root, map[string]any{
		"rawX": 276, "rawY": 96, "rawWidth": 16, "rawHeight": 204,
		"width": 16, "height": 204, "noClickThrough": true,
	})
	for slot := 0; slot < 10; slot++ {
		group.add(40+slot, list, box(0, 0, 256, 18, map[string]any{"mouseOverColor": 0x3a3125}))
		group.add(60+slot, list, text(6, 0, 246, 18, map[string]any{
			"yTextAlignment": 1, "actions": []any{"Select"}, "flags": flagOp1,
		}))
	}
	group.add(8, root, box(298, 32, 178, 268, nil))
	group.add(9, root, text(304, 36, 166, 20, map[string]any{
		"fontId": 496, "textColor": 0xff981f, "yTextAlignment": 1,
	}))
	group.add(10, root, text(304, 56, 166, 16, map[string]any{"textColor": 0xb8ab94, "yTextAlignment": 1}))
	group.add(11, root, text(304, 76, 166, 16, nil))
	group.add(12, root, text(304, 92, 166, 16, nil))
	group.add(13, root, text(304, 114, 166, 146, nil))
	for index, button := range []int{14, 16} {
		buttonX := 304 + index*86
		group.add(button, root, box(buttonX, 270, 80, 24, map[string]any{
			"color": 0x3b2f20, "mouseOverColor": 0x54432c, "actions": []any{"Select"},
			"flags": flagOp1, "hidden": true, "isHidden": true,
		}))
		group.add(button+1, root, text(buttonX, 270, 80, 24, map[string]any{
			"textColor": 0xffd27f, "xTextAlignment": 1, "yTextAlignment": 1,
			"actions": []any{"Select"}, "flags": flagOp1, "hidden": true, "isHidden": true,
		}))
	}
	definition := group.definition()
	definition["search"] = map[string]any{
		"inputComponent": 3, "backgroundComponent": 2, "dataComponent": 5,
		"maxLength": 12, "placeholder": "<col=8f7f66>Search names...</col>", "caret": "|",
		"textTemplate": "%s", "focusColor": 0x3a3125, "blurColor": 0x2b241b,
	}
	definition["list"] = map[string]any{
		"viewComponent": 6, "scrollbarComponent": 7, "slotCount": 10, "columns": 1,
		"rowHeight": 20, "textOnly": true, "backgroundStart": 40, "iconStart": 60,
		"itemLabel": "%name<col=9f9f9f>%detail</col>", "headerLabel": "<col=ff981f>%name</col>",
		"clickable": true,
		"select": map[string]any{
			"op": 1,
			"texts": map[string]any{
				"title": 9, "subtitle": 10, "info": 11, "info2": 12,
				"description": 13, "primary": 15, "secondary": 17,
			},
			"showComponents": []any{14, 15, 16, 17},
		},
	}
	definition["status"] = map[string]any{
		"component": 4, "matches": "%total listed", "empty": "Nothing to show here.",
	}
	definition["tabs"] = map[string]any{
		"components":      []any{20, 21, 22},
		"labelComponents": []any{30, 31, 32},
		"labels":          []any{"Group", "Invites", "Find"},
		"activeTemplate":  "<col=ffffff>%s</col>", "inactiveTemplate": "<col=ffd27f>%s</col>",
		"layoutComponent": 18, "clearQuery": true,
	}
	return definition
}

type groupRowEntry struct {
	kind    string
	account int64
	groupID int
}

type groupRow struct {
	header string
	entry  *groupRowEntry
	name   string
	detail string
	panel  map[string]any
}

func groupActionsFor(me *groupIdentity, entry *groupRowEntry, now int64) []string {
	if entry == nil {
		return nil
	}
	group := groupOf(me.profile, me.account)
	leads := group != nil && group.leader == me.account
	switch entry.kind {
	case "create":
		if group == nil {
			return []string{"Create"}
		}
	case "member":
		if group == nil || !group.members[entry.account] {
			return nil
		}
		if entry.account == me.account {
			if leads {
				return []string{"Leave", "Disband"}
			}
			return []string{"Leave"}
		}
		if leads {
			return []string{"Promote", "Kick"}
		}
	case "invited":
		if leads && groupInvitationStands(group, entry.account, now) {
			return []string{"Withdraw"}
		}
	case "invitation":
		if inviting := groupByID(entry.groupID); inviting != nil &&
			groupInvitationStands(inviting, me.account, now) {
			return []string{"Accept", "Decline"}
		}
	case "player":
		if group == nil || leads {
			return []string{"Invite"}
		}
	}
	return nil
}

func groupPanelFields(me *groupIdentity, entry *groupRowEntry, fields map[string]any, now int64) map[string]any {
	panel := map[string]any{
		"title": "", "subtitle": "", "info": "", "info2": "", "description": "",
		"primary": "", "secondary": "",
	}
	for key, value := range fields {
		panel[key] = value
	}
	actions := groupActionsFor(me, entry, now)
	if len(actions) > 0 {
		panel["primary"] = actions[0]
	}
	if len(actions) > 1 {
		panel["secondary"] = actions[1]
	}
	return panel
}

func groupTabs(viewer *game.Player, me *groupIdentity, now int64) [][]groupRow {
	group := groupOf(me.profile, me.account)
	var groupRows []groupRow
	if group == nil {
		entry := &groupRowEntry{kind: "create"}
		groupRows = []groupRow{{
			entry: entry, name: "Form a group",
			panel: groupPanelFields(me, entry, map[string]any{
				"title": "No group", "subtitle": fmt.Sprintf("Up to %d players", groupMemberCap),
				"description": "Form a group and invite players from the Find tab. They join from their own Invites tab.",
			}, now),
		}}
	} else {
		groupRows = []groupRow{{header: fmt.Sprintf("Members (%d/%d)", len(group.members), groupMemberCap)}}
		leads := group.leader == me.account
		for _, account := range groupOrdered(group) {
			you := account == me.account
			leader := account == group.leader
			online := groupIsPresent(group.profile, account)
			flags := []string{}
			if leader {
				flags = append(flags, "leader")
			}
			if you {
				flags = append(flags, "you")
			}
			if !online {
				flags = append(flags, "offline")
			}
			description := ""
			if you {
				if leads {
					description = "You lead this group. Leaving hands the lead to the longest-serving member; disbanding ends the group for everyone."
				} else {
					description = "Leaving takes you out of the group. Only the leader can invite, promote or remove members."
				}
			} else if leads {
				description = "Promote makes them the leader; they must be online. Kick removes them from the group."
			}
			entry := &groupRowEntry{kind: "member", account: account}
			detail := ""
			if len(flags) > 0 {
				detail = " (" + strings.Join(flags, ", ") + ")"
			}
			subtitle := "Member"
			if leader {
				subtitle = "Leader"
			}
			info := "<col=ff5f5f>Offline</col>"
			if online {
				info = "<col=00ff00>Online</col>"
			}
			groupRows = append(groupRows, groupRow{
				entry: entry, name: groupNameOf(account), detail: detail,
				panel: groupPanelFields(me, entry, map[string]any{
					"title": groupNameOf(account), "subtitle": subtitle, "info": info,
					"info2":       fmt.Sprintf("Group: %d/%d", len(group.members), groupMemberCap),
					"description": description,
				}, now),
			})
		}
		invited := []groupRow{}
		for account := range group.invites {
			if !groupInvitationStands(group, account, now) {
				continue
			}
			entry := &groupRowEntry{kind: "invited", account: account}
			minutes := max(1, int(math.Ceil(float64(group.invites[account]-now)/60000)))
			invited = append(invited, groupRow{
				entry: entry, name: groupNameOf(account), detail: " (invited)",
				panel: groupPanelFields(me, entry, map[string]any{
					"title": groupNameOf(account), "subtitle": "Invited",
					"info":        fmt.Sprintf("Lapses in %d min", minutes),
					"description": "Waiting for them to accept. The invitation lapses if either of you logs out.",
				}, now),
			})
		}
		if len(invited) > 0 {
			groupRows = append(groupRows, groupRow{header: "Invited"})
			groupRows = append(groupRows, invited...)
		}
	}
	invitationRows := []groupRow{}
	for _, inviting := range groupInvitationsFor(me.profile, me.account, now) {
		entry := &groupRowEntry{kind: "invitation", groupID: inviting.id}
		names := []string{}
		for _, account := range groupOrdered(inviting) {
			names = append(names, groupNameOf(account))
		}
		info2 := ""
		if len(names) > 3 {
			info2 = fmt.Sprintf("and %d more", len(names)-3)
		}
		shown := names
		if len(shown) > 3 {
			shown = shown[:3]
		}
		invitationRows = append(invitationRows, groupRow{
			entry:  entry,
			name:   groupNameOf(inviting.leader) + "'s group",
			detail: fmt.Sprintf(" (%d/%d)", len(inviting.members), groupMemberCap),
			panel: groupPanelFields(me, entry, map[string]any{
				"title":    groupNameOf(inviting.leader) + "'s group",
				"subtitle": fmt.Sprintf("%d/%d members", len(inviting.members), groupMemberCap),
				"info":     strings.Join(shown, ", "), "info2": info2,
				"description": "Accepting joins this group and turns down your other invitations.",
			}, now),
		})
	}
	findRows := []groupRow{}
	if group == nil || group.leader == me.account {
		type candidate struct {
			player   *game.Player
			account  int64
			distance int
		}
		candidates := []candidate{}
		here := viewer.Location()
		for _, other := range shared.players() {
			if other == viewer || other.IsPlayerBot() {
				continue
			}
			them := groupIdentify(other)
			if them == nil || them.profile != me.profile ||
				!groupIsPresent(them.profile, them.account) {
				continue
			}
			if (group != nil && group.members[them.account]) ||
				viewer.Relations().HasIgnore(them.account) {
				continue
			}
			if !other.Relations().IsVisibleTo(viewer) || other.Relations().HasIgnore(me.account) {
				continue
			}
			if theirs := groupOf(them.profile, them.account); theirs != nil && len(theirs.members) > 1 {
				continue
			}
			distance := math.MaxInt32
			if other.Location().Z == here.Z {
				distance = here.Distance(other.Location())
			}
			candidates = append(candidates, candidate{other, them.account, distance})
		}
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].distance < candidates[j].distance
		})
		if len(candidates) > 100 {
			candidates = candidates[:100]
		}
		for _, found := range candidates {
			entry := &groupRowEntry{kind: "player", account: found.account}
			level := 0
			if skills := found.player.Skills(); skills != nil {
				level = skills.CombatLevel()
			}
			description := "Inviting forms a group, with you as its leader."
			if group != nil {
				description = "Invite them to your group."
			}
			findRows = append(findRows, groupRow{
				entry: entry, name: groupNameOf(found.account),
				detail: fmt.Sprintf(" (level-%d)", level),
				panel: groupPanelFields(me, entry, map[string]any{
					"title":       groupNameOf(found.account),
					"subtitle":    fmt.Sprintf("Combat level %d", level),
					"description": description,
				}, now),
			})
		}
	}
	return [][]groupRow{groupRows, invitationRows, findRows}
}

type groupPanelView struct {
	ids      map[string]int
	entries  map[int]*groupRowEntry
	nextID   int
	selected int
	hasSel   bool
}

var groupPanelViews = map[*game.Player]*groupPanelView{}

func groupViewOf(p *game.Player) *groupPanelView {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	view := groupPanelViews[p]
	if view == nil {
		view = &groupPanelView{ids: map[string]int{}, entries: map[int]*groupRowEntry{}, nextID: 1}
		groupPanelViews[p] = view
	}
	return view
}

func groupPanelSend(p *game.Player, active *int) {
	me := groupIdentify(p)
	if me == nil {
		return
	}
	view := groupViewOf(p)
	catalog := []map[string]any{}
	tabs := []any{}
	for _, rows := range groupTabs(p, me, time.Now().UnixMilli()) {
		tab := []any{}
		for _, row := range rows {
			if row.header != "" {
				tab = append(tab, map[string]any{"header": row.header})
				continue
			}
			key := fmt.Sprintf("%s:%d:%d", row.entry.kind, row.entry.account, row.entry.groupID)
			shared.mu.Lock()
			id, ok := view.ids[key]
			if !ok {
				id = view.nextID
				view.nextID++
				view.ids[key] = id
			}
			view.entries[id] = row.entry
			shared.mu.Unlock()
			catalog = append(catalog, map[string]any{
				"id": id, "name": row.name, "detail": row.detail, "panel": row.panel,
			})
			tab = append(tab, id)
		}
		tabs = append(tabs, tab)
	}
	layout := map[string]any{"tabs": tabs}
	if active != nil {
		layout["active"] = *active
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	catalogJSON, _ := json.Marshal(catalog)
	layoutJSON, _ := json.Marshal(layout)
	s.SendString(string(catalogJSON), groupingUID(5))
	s.SendString(string(layoutJSON), groupingUID(18))
}

func groupShowButtons(p *game.Player, actions []string) {
	s := senderOf(p)
	if s == nil {
		return
	}
	for index, button := range []int{14, 16} {
		hidden := index >= len(actions) || actions[index] == ""
		s.SendInterfaceDisplayState(groupingUID(button), hidden)
		s.SendInterfaceDisplayState(groupingUID(button+1), hidden)
	}
}

func groupShowEmptyPanel(p *game.Player) {
	groupShowButtons(p, nil)
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendString("Grouping", groupingUID(9))
	s.SendString("", groupingUID(10))
	s.SendString("", groupingUID(11))
	s.SendString("", groupingUID(12))
	s.SendString("Select a row to see what you can do. A group is a leader and up to four members; only the leader invites.", groupingUID(13))
}

func groupPanelOpen(p *game.Player) bool {
	me := groupIdentify(p)
	if me == nil {
		return true
	}
	tab := 0
	if groupOf(me.profile, me.account) == nil &&
		len(groupInvitationsFor(me.profile, me.account, time.Now().UnixMilli())) > 0 {
		tab = 1
	}
	p.SetInterfaceId(groupingGroupID)
	mountWithOptions(p, mainModalUID, groupingGroupID, 0, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: 227, Args: []protocol.ScriptArg{
			protocol.ScriptArgInt(groupingUID(1)), protocol.ScriptArgString("Grouping"),
		}}},
	})
	view := groupViewOf(p)
	shared.mu.Lock()
	view.hasSel = false
	shared.mu.Unlock()
	groupPanelSend(p, &tab)
	groupShowEmptyPanel(p)
	return true
}

func groupPanelRefresh(players []*game.Player) {
	for _, player := range players {
		if player.GetInterfaceId() != groupingGroupID {
			continue
		}
		groupPanelSend(player, nil)
		me := groupIdentify(player)
		view := groupViewOf(player)
		var actions []string
		if me != nil && view.hasSel {
			actions = groupActionsFor(me, view.entries[view.selected], time.Now().UnixMilli())
		}
		if len(actions) > 0 {
			groupShowButtons(player, actions)
		} else {
			shared.mu.Lock()
			view.hasSel = false
			shared.mu.Unlock()
			groupShowEmptyPanel(player)
		}
	}
}

func groupPerform(p *game.Player, entry *groupRowEntry, action string) bool {
	switch action {
	case "Create":
		return groupCreate(p)
	case "Leave":
		return groupLeave(p)
	case "Disband":
		return groupDisband(p)
	case "Promote":
		return groupPromote(p, entry.account, true)
	case "Kick":
		return groupKick(p, entry.account, true)
	case "Withdraw":
		return groupWithdraw(p, entry.account, true)
	case "Accept":
		return groupAccept(p, groupByID(entry.groupID))
	case "Decline":
		return groupDecline(p, groupByID(entry.groupID))
	case "Invite":
		return groupInvite(p, entry.account, true)
	}
	return false
}

func groupTypedAccount(name string) (int64, bool) {
	if ref := typedAccount(name); ref != nil {
		return ref.encoded, true
	}
	return 0, false
}

func groupInvitationFrom(p *game.Player, name string) *playerGroup {
	me := groupIdentify(p)
	if me == nil {
		return nil
	}
	invitations := groupInvitationsFor(me.profile, me.account, time.Now().UnixMilli())
	if name == "" {
		if len(invitations) == 0 {
			return nil
		}
		return invitations[len(invitations)-1]
	}
	account, ok := groupTypedAccount(name)
	if !ok {
		return nil
	}
	for _, group := range invitations {
		if group.members[account] {
			return group
		}
	}
	return nil
}

func groupDescribe(p *game.Player) bool {
	me := groupIdentify(p)
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		return groupTell(p, groupMsgNotIn)
	}
	members := []string{}
	for _, account := range groupOrdered(group) {
		text := groupNameOf(account)
		if group.leader == account {
			text += " (leader)"
		}
		if !groupIsPresent(group.profile, account) {
			text += " (offline)"
		}
		members = append(members, text)
	}
	now := time.Now().UnixMilli()
	invited := []string{}
	for account := range group.invites {
		if group.invites[account] > now {
			invited = append(invited, groupNameOf(account))
		}
	}
	line := fmt.Sprintf("Group (%d/%d): %s.", len(group.members), groupMemberCap, strings.Join(members, ", "))
	if len(invited) > 0 {
		line += " Invited: " + strings.Join(invited, ", ") + "."
	}
	groupTell(p, line)
	if tooBig := groupTooBigFor(group); len(tooBig) > 0 {
		groupTell(p, "Too many players for: "+strings.Join(tooBig, ", ")+".")
	}
	return true
}

// GroupingPlugin is Grouping.plugin.js.
var GroupingPlugin = plugins.Plugin{
	Name:        "Grouping",
	Description: "Player groups of up to five with their own chat-channel, and the Grouping tab's activity chat-channels: ::group to form, invite, accept, promote, kick, leave or disband, kept across logins.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		registerMatchmaking225(api)
		api.PersistAttribute(groupAttr, 0)
		api.PersistAttribute(groupRoleAttr, "")
		api.RegisterCustomInterface(buildGroupingInterface())
		api.RegisterCommand("group", func(event *game.CommandEvent) bool {
			p := event.Player
			word, name := "", ""
			if len(event.Parts) > 1 {
				word = strings.ToLower(event.Parts[1])
			}
			if len(event.Parts) > 2 {
				name = strings.TrimSpace(strings.Join(event.Parts[2:], " "))
			}
			account, hasAccount := groupTypedAccount(name)
			switch word {
			case "":
				groupPanelOpen(p)
			case "create":
				groupCreate(p)
			case "invite":
				groupInvite(p, account, hasAccount)
			case "accept":
				groupAccept(p, groupInvitationFrom(p, name))
			case "decline":
				groupDecline(p, groupInvitationFrom(p, name))
			case "withdraw":
				groupWithdraw(p, account, hasAccount)
			case "promote":
				groupPromote(p, account, hasAccount)
			case "kick":
				groupKick(p, account, hasAccount)
			case "leave":
				groupLeave(p)
			case "disband":
				groupDisband(p)
			case "info":
				groupDescribe(p)
			case "chat":
				groupSwitchToChannel(p)
			case "matchmake":
				// Phase 225: queue for an activity; a full
				// queue forms the group (phase225.go).
				queued, matched, position, refusal :=
					matchmake225(p, name, 0)
				switch {
				case refusal != "":
					groupTell(p, refusal)
				case matched:
					// matchForm225 already told the group.
				case queued:
					groupTell(p, fmt.Sprintf(
						"You are queued for %s (position %d). ::group unqueue to leave the queue.",
						name, position))
				}
			case "unqueue":
				if matchDequeue225(p) {
					groupTell(p, "You leave the matchmaking queue.")
				} else {
					groupTell(p, "You aren't in a matchmaking queue.")
				}
			default:
				groupTell(p, "Use ::group, or ::group invite/accept/decline/withdraw/promote/kick <name>, matchmake <activity>, unqueue, leave, disband, info or chat.")
			}
			return true
		}, 0, "Form or run a group (invite, accept, decline, promote, kick, matchmake, unqueue, leave, disband, info, chat)")
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			groupRegisterAllChannels()
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) { groupLogin(event.Player) })
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) { groupLogout(event.Player) })
		api.OnObjectInteractionNamed("Group storage", map[string]plugins.ObjectInteractionHandler{
			"Open": func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				me := groupIdentify(p)
				var group *playerGroup
				if me != nil {
					group = groupOf(me.profile, me.account)
				}
				if group == nil {
					groupTell(p, "You need to be in a group to use group storage.")
					return true
				}
				request := map[string]any{
					"player": p, "group": groupSnapshot(group), "handled": false,
				}
				api.EmitCustomEvent("grouping:storage", request)
				if request["handled"] != true {
					groupTell(p, "Group storage isn't available on this world.")
				}
				return true
			},
		})
		api.OnCustomEvent("friends-chat:joined", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			channelKey, _ := m["channelKey"].(string)
			if p := payloadPlayer(payload); p != nil {
				groupOnChannelJoined(p, channelKey, m["rejoin"] == true)
			}
		})
		api.OnCustomEvent("grouping:open", func(payload any) {
			if p := payloadPlayer(payload); p != nil {
				groupPanelOpen(p)
			}
		})
		api.OnCustomEvent("grouping:get", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			// Phase 221: lapsed removals land before the
			// snapshot is read.
			groupSweepRemovals(groupNow())
			me := groupIdentify(payloadPlayer(payload))
			var group *playerGroup
			if me != nil {
				group = groupOf(me.profile, me.account)
			}
			m["group"] = groupSnapshot(group)
			if group != nil {
				m["role"] = groupRoleOf(group, me.account)
			} else {
				m["role"] = ""
			}
		})
		// The GroupIronman event surface (batch8_a emits).
		groupTarget := func(m map[string]any) (int64, bool) {
			switch target := m["target"].(type) {
			case string:
				return groupTypedAccount(target)
			case *game.Player:
				if me := groupIdentify(target); me != nil {
					return me.account, true
				}
			}
			return 0, false
		}
		api.OnCustomEvent("grouping:create", func(payload any) {
			if m := payloadMap(payload); m != nil {
				m["created"] = groupCreate(payloadPlayer(payload))
			}
		})
		api.OnCustomEvent("grouping:rename", func(payload any) {
			if m := payloadMap(payload); m != nil {
				name, _ := m["name"].(string)
				m["renamed"] = groupRenameEvent(payloadPlayer(payload), name)
			}
		})
		api.OnCustomEvent("grouping:kick", func(payload any) {
			if m := payloadMap(payload); m != nil {
				account, has := groupTarget(m)
				m["kicked"] = groupKickEvent(payloadPlayer(payload), account, has)
			}
		})
		api.OnCustomEvent("grouping:unkick", func(payload any) {
			if m := payloadMap(payload); m != nil {
				account, has := groupTarget(m)
				m["unkicked"] = groupUnkickEvent(payloadPlayer(payload), account, has)
			}
		})
		api.OnCustomEvent("grouping:promote", func(payload any) {
			if m := payloadMap(payload); m != nil {
				account, has := groupTarget(m)
				m["promoted"] = groupPromoteEvent(payloadPlayer(payload), account, has)
			}
		})
		api.OnCustomEvent("grouping:cancel-step-down", func(payload any) {
			if m := payloadMap(payload); m != nil {
				m["cancelled"] = groupCancelStepDownEvent(payloadPlayer(payload))
			}
		})
		api.OnCustomEvent("grouping:leave", func(payload any) {
			if m := payloadMap(payload); m != nil {
				m["left"] = groupLeaveEvent(payloadPlayer(payload))
			}
		})
		api.OnCustomEvent("grouping:stay", func(payload any) {
			if m := payloadMap(payload); m != nil {
				m["staying"] = groupStayEvent(payloadPlayer(payload))
			}
		})
		api.OnCustomEvent("grouping:disband", func(payload any) {
			if m := payloadMap(payload); m != nil {
				m["disbanded"] = groupDisband(payloadPlayer(payload))
			}
		})
		api.OnCustomEvent("grouping:of-account", func(payload any) {
			if m := payloadMap(payload); m != nil {
				name, _ := m["name"].(string)
				m["groups"] = groupOfAccount(name)
			}
		})
		api.OnCustomEvent("grouping:invite", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			p := payloadPlayer(payload)
			var account int64
			var hasAccount bool
			switch target := m["target"].(type) {
			case string:
				account, hasAccount = groupTypedAccount(target)
			case *game.Player:
				if me := groupIdentify(target); me != nil {
					account, hasAccount = me.account, true
				}
			}
			m["invited"] = groupInvite(p, account, hasAccount)
		})
		api.OnCustomEvent("grouping:activity", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			name, _ := m["name"].(string)
			maxSize, ok := attrInt(m["maxSize"])
			if name != "" && ok && maxSize > 0 {
				shared.mu.Lock()
				groupActivities[name] = maxSize
				shared.mu.Unlock()
			}
		})
		api.OnCustomEvent("grouping:members", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			p := payloadPlayer(payload)
			me := groupIdentify(p)
			var group *playerGroup
			if me != nil {
				group = groupOf(me.profile, me.account)
			}
			var maxSize *int
			if value, ok := attrInt(m["maxSize"]); ok {
				maxSize = &value
			} else if activity, _ := m["activity"].(string); activity != "" {
				shared.mu.Lock()
				if value, ok := groupActivities[activity]; ok {
					maxSize = &value
				}
				shared.mu.Unlock()
			}
			if maxSize != nil {
				m["max"] = *maxSize
			} else {
				m["max"] = nil
			}
			if group == nil {
				members := []*game.Player{}
				if p != nil {
					members = append(members, p)
				}
				m["groupId"] = 0
				m["leader"] = nil
				m["isLeader"] = false
				m["members"] = members
				m["size"] = 1
				m["fits"] = true
				return
			}
			online := []*game.Player{}
			for _, account := range groupOrdered(group) {
				if player := groupOnlinePlayer(group.profile, account); player != nil {
					online = append(online, player)
				}
			}
			fits := maxSize == nil || len(group.members) <= *maxSize
			m["groupId"] = group.id
			m["leader"] = groupOnlinePlayer(group.profile, group.leader)
			m["isLeader"] = me != nil && group.leader == me.account
			m["members"] = online
			m["size"] = len(group.members)
			m["fits"] = fits
			if !fits {
				activity, _ := m["activity"].(string)
				if activity == "" {
					activity = "That activity"
				}
				m["message"] = fmt.Sprintf("Your group has %d players; %s takes at most %d.",
					len(group.members), activity, *maxSize)
			}
		})
		api.OnCustomEvent("grouping:same-group", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			other, _ := m["other"].(*game.Player)
			mine := groupIdentify(payloadPlayer(payload))
			theirs := groupIdentify(other)
			var mineGroup, theirsGroup *playerGroup
			if mine != nil {
				mineGroup = groupOf(mine.profile, mine.account)
			}
			if theirs != nil {
				theirsGroup = groupOf(theirs.profile, theirs.account)
			}
			m["same"] = mineGroup != nil && mineGroup == theirsGroup
		})
		tabUIDs := []int{groupingUID(20), groupingUID(21), groupingUID(22)}
		api.OnInterfaceActionButton(tabUIDs, func(event *plugins.InterfaceActionClickEvent) bool {
			if event.Player.GetInterfaceId() != groupingGroupID {
				return false
			}
			groupPanelSend(event.Player, nil)
			return true
		})
		rowUIDs := []int{}
		for slot := 0; slot < 10; slot++ {
			rowUIDs = append(rowUIDs, groupingUID(60+slot), groupingUID(40+slot))
		}
		api.OnInterfaceActionButton(rowUIDs, func(event *plugins.InterfaceActionClickEvent) bool {
			p := event.Player
			if p.GetInterfaceId() != groupingGroupID {
				return false
			}
			me := groupIdentify(p)
			view := groupViewOf(p)
			entry := view.entries[event.Slot]
			if me == nil || entry == nil {
				return true
			}
			shared.mu.Lock()
			view.selected = event.Slot
			view.hasSel = true
			shared.mu.Unlock()
			groupShowButtons(p, groupActionsFor(me, entry, time.Now().UnixMilli()))
			return true
		})
		for index, button := range []int{14, 16} {
			index := index
			api.OnInterfaceActionButton([]int{groupingUID(button), groupingUID(button + 1)},
				func(event *plugins.InterfaceActionClickEvent) bool {
					p := event.Player
					if p.GetInterfaceId() != groupingGroupID {
						return false
					}
					me := groupIdentify(p)
					view := groupViewOf(p)
					if me != nil && view.hasSel {
						if entry := view.entries[view.selected]; entry != nil {
							actions := groupActionsFor(me, entry, time.Now().UnixMilli())
							if index < len(actions) {
								groupPerform(p, entry, actions[index])
							}
						}
					}
					return true
				})
		}
	},
}
