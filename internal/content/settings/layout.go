package settings

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Game client layout dropdown, data orbs, attack options, skull
// prevention (Settings.plugin.js:100-140, 747-810).

const (
	mobileClientAttribute   = "mobile-client"
	nativeClientAttribute   = "native-client"
	clientLayoutAttribute   = "client-layout-root"
	clientLayout317Attr     = "client-layout317"
	defaultGameframeRoot    = 161
	gameframe317Option      = 3
	gameframe317Fixed       = 4
	gameframe317Varp        = 7995
	gameframeStoneVarbit    = 4607
	gameClientLayoutSetting = 12
	showDataOrbsSetting     = 8
	playerAttackSetting     = 55
	npcAttackSetting        = 56
	skullPreventionSetting  = 206
	skullPreventionToggle   = (116 << 16) | 5
)

var gameframeLayoutRoots = []int{548, 164, 161, 161, 548}

var worldGameframeOptions = map[string]int{
	"modern-fixed": 0, "modern-resizable": 2,
	"317-resizable": gameframe317Option, "317-fixed": gameframe317Fixed,
}

func isMobileClient(p *game.Player) bool {
	return p.GetAttribute(mobileClientAttribute) == true
}

// gameframeRoot is resolveGameframeRoot over live attributes.
func gameframeRoot(p *game.Player) int {
	if isMobileClient(p) {
		return protocol.MobileGameframeRoot
	}
	if root, ok := attrInt(p.GetAttribute(clientLayoutAttribute)); ok {
		if root == 548 || root == 164 || root == 161 {
			return root
		}
	}
	return defaultGameframeRoot
}

func syncGameframeVarbit(p *game.Player) {
	root := gameframeRoot(p)
	layout317 := 0
	if !isMobileClient(p) && (root == 161 || root == 548) &&
		p.GetAttribute(clientLayout317Attr) == true {
		layout317 = 1
	}
	p.SendVarp(gameframe317Varp, layout317)
	stone := 1
	if root == 164 {
		stone = 0
	}
	if s := senderOf(p); s != nil {
		s.SendVarbit(gameframeStoneVarbit, stone)
	}
}

// selectGameframeOption records the layout choice; returns root.
func selectGameframeOption(p *game.Player, option int) (int, bool) {
	if isMobileClient(p) {
		return protocol.MobileGameframeRoot, true
	}
	if option < 0 || option >= len(gameframeLayoutRoots) {
		return 0, false
	}
	root := gameframeLayoutRoots[option]
	p.SetAttribute(clientLayoutAttribute, root)
	p.SetAttribute(clientLayout317Attr, option == gameframe317Option || option == gameframe317Fixed)
	return root, true
}

func dataOrbsHidden(p *game.Player) bool {
	if s := senderOf(p); s != nil {
		return s.GetVarbit(protocol.OrbsDisabledVarbit) == 1
	}
	return false
}

func sendGameframeLayout(p *game.Player, root int) {
	syncGameframeVarbit(p)
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendPacket(protocol.EncodeWidgetSetRoot(root))
	for _, packet := range protocol.EncodeGameframeFlags(root) {
		s.SendPacket(packet)
	}
	if !dataOrbsHidden(p) {
		s.SendSubInterface(orbsPaneUID, protocol.OrbsGroupFor(root), 1)
	}
}

func applyGameframeLayout(e *plugins.InterfaceActionClickEvent) bool {
	if !e.HasSlot {
		return false
	}
	root, ok := selectGameframeOption(e.Player, e.Slot-1)
	if !ok {
		return false
	}
	sendGameframeLayout(e.Player, root)
	return true
}

// chooseGameClientLayout is the settings:option-chosen handler.
func chooseGameClientLayout(payload any) {
	m, ok := payload.(map[string]any)
	if !ok || m["handled"] == true {
		return
	}
	p, _ := m["player"].(*game.Player)
	settingID, _ := attrInt(m["settingId"])
	option, _ := attrInt(m["option"])
	if p == nil || settingID != gameClientLayoutSetting {
		return
	}
	root, ok := selectGameframeOption(p, option)
	if !ok {
		return
	}
	m["handled"] = true
	sendGameframeLayout(p, root)
}

func showDataOrbs(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	if dataOrbsHidden(p) {
		s.CloseSubInterface(orbsPaneUID)
	} else {
		s.SendSubInterface(orbsPaneUID, protocol.OrbsGroupFor(gameframeRoot(p)), 1)
	}
}

// restoreDataOrbs is settings:restore-data-orbs.
func restoreDataOrbs(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	if p == nil {
		return
	}
	row, _ := rowFor(showDataOrbsSetting)
	key := varKey(row)
	value, chosen := attrInt(savedSettings(p)[key])
	if !chosen {
		value = row.defaultValue
	}
	sendSettingVar(p, key, value)
	showDataOrbs(p)
}

// receiveGameframeLayout is network:plugin-message gameframe:layout.
func receiveGameframeLayout(payload any) {
	m, ok := payload.(map[string]any)
	if !ok || m["channel"] != "gameframe:layout" {
		return
	}
	m["handled"] = true
	p, _ := m["player"].(*game.Player)
	data, _ := m["data"].(map[string]any)
	if p == nil || data == nil {
		return
	}
	mobile, isBool := data["mobile"].(bool)
	if !isBool || p.GetAttribute(nativeClientAttribute) == true {
		return
	}
	if isMobileClient(p) == mobile {
		return
	}
	if mobile {
		p.SetAttribute(mobileClientAttribute, true)
	} else {
		p.SetAttribute(mobileClientAttribute, nil)
	}
	sendGameframeLayout(p, gameframeRoot(p))
}

func registerLayout(api *plugins.Api) {
	api.PersistAttribute(clientLayoutAttribute, defaultGameframeRoot)
	api.PersistAttribute(clientLayout317Attr, false)
	api.OnInterfaceActionButton([]int{protocol.DisplaySettingsDropdownButtonsUID}, applyGameframeLayout)
	api.OnCustomEvent("network:plugin-message", receiveGameframeLayout)
	api.OnCustomEvent("settings:option-chosen", chooseGameClientLayout)
	api.OnCustomEvent("settings:restore-data-orbs", restoreDataOrbs)
	api.OnInterfaceActionButton([]int{protocol.AttackPriorityPlayerButtonsUID},
		func(e *plugins.InterfaceActionClickEvent) bool {
			return e.HasSlot && chooseSettingOption(e.Player, playerAttackSetting, e.Slot-1)
		})
	api.OnInterfaceActionButton([]int{protocol.AttackPriorityNPCButtonsUID},
		func(e *plugins.InterfaceActionClickEvent) bool {
			return e.HasSlot && chooseSettingOption(e.Player, npcAttackSetting, e.Slot-1)
		})
	api.OnInterfaceActionButton([]int{skullPreventionToggle},
		func(e *plugins.InterfaceActionClickEvent) bool {
			return toggleSetting(e.Player, skullPreventionSetting)
		})
}
