package settings

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
)

// Colour rows + picker (Settings.plugin.js:187-232, 830-860).

const (
	colourModalUID          = (allSettingsInterfaceID << 16) | 9
	colourInterfaceID       = 288
	colourScript            = 4185
	colourPalette           = (colourInterfaceID << 16) | 11
	colourPaletteLast       = 152
	colourCustom            = (colourInterfaceID << 16) | 8
	colourCustomLast        = 4
	colourModalOpenedVarbit = 12284
	overlayType             = 1
	cancelColour            = 2147483647
)

// colourSettings: setting id -> {varp, default colour}.
var colourSettings = map[int][2]int{
	87: {2992, 0x0000ff}, 89: {2993, 0x7f0000}, 92: {2994, 0x2020ef}, 94: {2995, 0x000000},
	97: {2996, 0x7f0000}, 99: {2997, 0x7f0000}, 101: {2998, 0x7f007f}, 103: {2999, 0x7e3200},
	105: {3060, 0x007a00}, 193: {3191, 0x7f0000}, 196: {3192, 0x000000}, 198: {3193, 0x000000},
	434: {4697, 0x006600},
	88:  {3000, 0x9090ff}, 90: {3001, 0xbf2020}, 93: {3002, 0x4040ff}, 95: {3003, 0xffffff},
	98: {3004, 0xef5050}, 100: {3005, 0x7f0000}, 102: {3006, 0xdf20ff}, 104: {3007, 0xff20df},
	106: {3061, 0x00d300}, 194: {3194, 0x7f0000}, 197: {3195, 0xffffff}, 199: {3196, 0xffffff},
	435: {4698, 0xffff00},
	91:  {3008, 0x00ffff}, 96: {3009, 0xffff00},
	224: {3410, 0xff0000}, 225: {3409, 0xffff00}, 226: {3411, 901389}, 227: {3412, 10461087},
	485: {5235, 0xff0000}, 486: {5236, 901389}, 487: {5401, 3991270}, 488: {5237, 10461087},
}

var colourResets = map[int][]int{
	107: {2992, 2993, 2994, 2995, 2996, 2997, 2998, 2999, 3060, 3191, 3192, 3193, 4697},
	108: {3000, 3001, 3002, 3003, 3004, 3005, 3006, 3007, 3061, 3194, 3195, 3196, 4698},
	109: {3008, 3009},
	228: {3409, 3410, 3411, 3412},
	489: {5235, 5236, 5401, 5237},
}

var (
	pendingColoursMu sync.Mutex
	pendingColours   = map[*game.Player]*game.EnteredAmountAction{}
)

func takePendingColour(p *game.Player) *game.EnteredAmountAction {
	pendingColoursMu.Lock()
	defer pendingColoursMu.Unlock()
	action := pendingColours[p]
	delete(pendingColours, p)
	return action
}

func openColour(p *game.Player, settingID int) bool {
	s := senderOf(p)
	if s == nil {
		return true
	}
	entry := colourSettings[settingID]
	varp, defaultColour := entry[0], entry[1]
	stored := s.GetVarp(varp)
	s.SendVarbit(colourModalOpenedVarbit, 1)
	s.SendSubInterface(colourModalUID, colourInterfaceID, overlayType)
	s.SendInterfaceFlagsRange(colourPalette, 0, colourPaletteLast, transmitOp1)
	s.SendInterfaceFlagsRange(colourCustom, 0, colourCustomLast, transmitOp1)
	colour := defaultColour
	if stored > 0 {
		colour = stored - 1
	}
	s.SendClientScript(colourScript, game.ClientScriptInt(colourModalUID), game.ClientScriptInt(colour))
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{
		AcceptsZero: true, AcceptsNegative: true,
		Execute: func(value int) {
			pendingColoursMu.Lock()
			current := pendingColours[p]
			if current == action {
				delete(pendingColours, p)
			}
			pendingColoursMu.Unlock()
			if current != action {
				return
			}
			if armed := p.GetEnteredAmountAction(); armed != nil && armed != action {
				return
			}
			s.SendVarbit(colourModalOpenedVarbit, 0)
			s.CloseSubInterface(colourModalUID)
			if value == cancelColour || value < -1 || value > 0xffffff {
				return
			}
			setSettingVar(p, fmt.Sprintf("varp:%d", varp), value+1)
			selectSetting(p, 0)
		},
	}
	pendingColoursMu.Lock()
	pendingColours[p] = action
	pendingColoursMu.Unlock()
	p.SetEnteredAmountAction(action)
	return true
}
