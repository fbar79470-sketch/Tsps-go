package settings

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Keybindings panel (121) + All Settings keybind rows
// (Settings.plugin.js:256-290, 610-745).

const (
	keybindingsInterfaceID     = 121
	keybindingsRestoreDefaults = (keybindingsInterfaceID << 16) | 104
	keybindingsEscToggle       = (keybindingsInterfaceID << 16) | 103
	keybindingsPopupContainer  = (keybindingsInterfaceID << 16) | 111

	escClosesVarbit         = 4681
	escClosesSetting        = 57
	escClosesVarp           = 1224
	restoreKeybindsSetting  = 58
	activeKeybindSlotVarbit = 4690

	keyNone     = 0
	maxKeyValue = 13
)

type tabKeybind struct {
	slot, varbit, defaultKey, buttonChild int
}

var tabVarbitMap = []tabKeybind{
	{1, 4675, 1, 9}, {2, 4676, 2, 16}, {3, 4677, 3, 23}, {4, 4678, 13, 30},
	{5, 4679, 4, 37}, {6, 4680, 5, 44}, {7, 4682, 6, 51}, {8, 4684, 8, 58},
	{9, 6517, 9, 65}, {10, 4689, 0, 72}, {11, 4686, 10, 79}, {12, 4687, 11, 86},
	{13, 4683, 7, 93}, {14, 4688, 12, 100},
}

var keybindVarbitBySetting = map[int]int{
	16: 4675, 17: 4680, 18: 4686, 19: 4676, 20: 4682, 21: 4687, 22: 4677,
	23: 4684, 24: 4683, 25: 4678, 26: 6517, 27: 4688, 28: 4679, 29: 4689,
}

func keybindAttribute(varbit int) string { return fmt.Sprintf("keybind_%d", varbit) }

func defaultKeyFor(varbit int) int {
	for _, tab := range tabVarbitMap {
		if tab.varbit == varbit {
			return tab.defaultKey
		}
	}
	return keyNone
}

func isTabVarbit(varbit int) bool {
	for _, tab := range tabVarbitMap {
		if tab.varbit == varbit {
			return true
		}
	}
	return false
}

func getKeybind(p *game.Player, varbit int) int {
	if value, ok := attrInt(p.GetAttribute(keybindAttribute(varbit))); ok {
		return value
	}
	return defaultKeyFor(varbit)
}

func setKeybind(p *game.Player, varbit, value int) {
	p.SetAttribute(keybindAttribute(varbit), value)
	if s := senderOf(p); s != nil {
		s.SendVarbit(varbit, value)
	} else {
		game.SendVarbit(p, varbit, value)
	}
}

// applyKeybind binds a key, clearing any other tab holding it.
func applyKeybind(p *game.Player, varbit, value int) bool {
	if !isTabVarbit(varbit) || value < keyNone || value > maxKeyValue {
		return false
	}
	if value > keyNone {
		for _, tab := range tabVarbitMap {
			if tab.varbit != varbit && getKeybind(p, tab.varbit) == value {
				setKeybind(p, tab.varbit, keyNone)
			}
		}
	}
	setKeybind(p, varbit, value)
	return true
}

func applyDefaultKeybindings(p *game.Player) {
	for _, tab := range tabVarbitMap {
		setKeybind(p, tab.varbit, tab.defaultKey)
	}
	setKeybind(p, escClosesVarbit, 1)
}

func restoreDefaultKeybindings(p *game.Player) bool {
	applyDefaultKeybindings(p)
	p.SendMessage("Keybindings restored to default.")
	return true
}

func getEscCloses(p *game.Player) int {
	if value, ok := attrInt(p.GetAttribute(keybindAttribute(escClosesVarbit))); ok {
		return value
	}
	return 1
}

// syncPlayerKeybindings is the login keybind sync.
func syncPlayerKeybindings(p *game.Player) {
	chosen := map[int]bool{}
	for _, tab := range tabVarbitMap {
		if key := getKeybind(p, tab.varbit); key != tab.defaultKey {
			chosen[key] = true
		}
	}
	for _, tab := range tabVarbitMap {
		key := getKeybind(p, tab.varbit)
		if key != keyNone && key == tab.defaultKey && chosen[key] {
			key = keyNone
		}
		setKeybind(p, tab.varbit, key)
	}
	setKeybind(p, escClosesVarbit, getEscCloses(p))
}

func toggleEscCloses(p *game.Player) bool {
	if refuseLockedSetting(p, escClosesSetting) {
		return true
	}
	if _, taken := takeTransmittedVarp(p, escClosesVarp); taken {
		return true
	}
	value := 1
	if getEscCloses(p) == 1 {
		value = 0
	}
	setKeybind(p, escClosesVarbit, value)
	return true
}

func openKeybindings(p *game.Player) bool {
	syncPlayerKeybindings(p)
	p.SetInterfaceId(keybindingsInterfaceID)
	if s := senderOf(p); s != nil {
		s.SendSubInterface(mainModalUID, keybindingsInterfaceID, 0)
		s.SendInterfaceFlagsRange(keybindingsPopupContainer, keyNone, maxKeyValue, transmitOp1)
	}
	return true
}

func registerKeybinds(api *plugins.Api) {
	for _, tab := range tabVarbitMap {
		api.PersistAttribute(keybindAttribute(tab.varbit), tab.defaultKey)
	}
	api.PersistAttribute(keybindAttribute(escClosesVarbit), 1)

	buttonIDs := []int{}
	slotByButton := map[int]int{}
	varbitBySlot := map[int]int{}
	for _, tab := range tabVarbitMap {
		button := (keybindingsInterfaceID << 16) | tab.buttonChild
		buttonIDs = append(buttonIDs, button)
		slotByButton[button] = tab.slot
		varbitBySlot[tab.slot] = tab.varbit
	}
	api.OnInterfaceActionButton(buttonIDs, func(e *plugins.InterfaceActionClickEvent) bool {
		if slot, ok := slotByButton[e.ButtonID]; ok {
			e.Player.SetAttribute("active-keybind-slot", slot)
			if s := senderOf(e.Player); s != nil {
				s.SendVarbit(activeKeybindSlotVarbit, slot)
			}
		}
		return false
	})
	api.OnInterfaceActionButton([]int{keybindingsPopupContainer}, func(e *plugins.InterfaceActionClickEvent) bool {
		slot, ok := attrInt(e.Player.GetAttribute("active-keybind-slot"))
		if !ok || slot == 0 {
			slot = 1
		}
		varbit, ok := varbitBySlot[slot]
		if !ok || !e.HasSlot {
			return false
		}
		return applyKeybind(e.Player, varbit, e.Slot)
	})
	api.OnInterfaceActionButton([]int{keybindingsEscToggle}, func(e *plugins.InterfaceActionClickEvent) bool {
		return toggleEscCloses(e.Player)
	})
	api.OnInterfaceActionButton([]int{keybindingsRestoreDefaults}, func(e *plugins.InterfaceActionClickEvent) bool {
		return restoreDefaultKeybindings(e.Player)
	})
}
