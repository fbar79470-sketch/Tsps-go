package settings

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Volume sliders/mute, reset volume, minimenu spacing
// (Settings.plugin.js:74-96, 232-250, 913-1010).

const (
	settingsSideGroup      = 116
	welcomePlayButton      = (378 << 16) | 72
	resetVolumeSetting     = 468
	defaultVolume          = 100
	unmutedDefaultVolume   = 100
	minimenuSpacingSetting = 393
	minimenuSpacingValue   = 394
	resetMinimenuSetting   = 395
	minimenuSpacingScript  = 7460
	maxMinimenuSpacing     = 100
	minimenuSpacingPrompt  = "Enter the minimenu spacing (0-100):"
	floaterChatboxVarbit   = 16075
	chatboxBusyVarbit      = 12393
)

var volumeSliderVarps = map[int]int{
	(116 << 16) | 95:  3796,
	(116 << 16) | 109: 168,
	(116 << 16) | 123: 169,
	(116 << 16) | 137: 872,
}

type volumeMute struct{ volumeVarp, savedVarp, shift, bits int }

var volumeMuteButtons = map[int]volumeMute{
	(116 << 16) | 96:  {3796, 3797, 0, 8},
	(116 << 16) | 110: {168, 3109, 0, 8},
	(116 << 16) | 124: {169, 3109, 8, 7},
	(116 << 16) | 138: {872, 3109, 15, 7},
}

var allSettingsVolumeVarps = map[int]int{319: 3796, 30: 168, 31: 169, 32: 872}

// readIntArgs decodes zigzag-varint script-trigger arguments.
func readIntArgs(argsData []byte) []int {
	values := []int{}
	value, shift := 0, uint(0)
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		shift += 7
		if b&0x80 == 0 {
			values = append(values, (value>>1)^-(value&1))
			value, shift = 0, 0
		}
	}
	return values
}

func releaseAllSettingsVolume(p *game.Player, argsData []byte) bool {
	args := readIntArgs(argsData)
	if len(args) < 2 {
		return false
	}
	varpID, ok := allSettingsVolumeVarps[args[0]]
	if !ok {
		return false
	}
	p.ApplyAudioSettingFromClient(varpID, args[1])
	return true
}

func releaseVolumeSlider(e *plugins.InterfaceActionClickEvent) bool {
	if !e.ScriptTrigger {
		return false
	}
	args := readIntArgs(e.ArgsData)
	if len(args) < 1 {
		return false
	}
	e.Player.ApplyAudioSettingFromClient(volumeSliderVarps[e.ButtonID], args[0])
	return true
}

func toggleMute(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	mute, ok := volumeMuteButtons[e.ButtonID]
	settings := p.GetAudioSettings()
	if !ok || settings == nil {
		return false
	}
	mask := ((1 << mute.bits) - 1) << mute.shift
	packed := settings[mute.savedVarp]
	volume := settings[mute.volumeVarp]
	if volume > 0 {
		p.SetAudioSetting(mute.savedVarp, (packed&^mask)|(volume<<mute.shift))
		p.SendVarp(mute.savedVarp, p.GetAudioSettings()[mute.savedVarp])
		p.ApplyAudioSettingFromClient(mute.volumeVarp, 0)
	} else {
		restored := (packed & mask) >> mute.shift
		if restored == 0 {
			restored = unmutedDefaultVolume
		}
		p.ApplyAudioSettingFromClient(mute.volumeVarp, restored)
	}
	p.SendVarp(mute.volumeVarp, p.GetAudioSettings()[mute.volumeVarp])
	return true
}

func enableVolumeSliders(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	for slider := range volumeSliderVarps {
		s.SendInterfaceFlagsRange(slider, -1, -1, transmitTrigger)
	}
}

func setMinimenuSpacing(p *game.Player, value int) {
	spacing := value
	if spacing < 0 {
		spacing = 0
	}
	if spacing > maxMinimenuSpacing {
		spacing = maxMinimenuSpacing
	}
	row, _ := rowFor(minimenuSpacingSetting)
	setSettingVar(p, varKey(row), spacing)
	if s := senderOf(p); s != nil {
		s.SendClientScript(minimenuSpacingScript, game.ClientScriptInt(spacing))
	}
}

func askMinimenuSpacing(p *game.Player) bool {
	s := senderOf(p)
	if s == nil {
		return true
	}
	s.SendVarbit(floaterChatboxVarbit, 1)
	s.SendVarbit(chatboxBusyVarbit, 1)
	closed := func() {
		s.SendVarbit(floaterChatboxVarbit, 0)
		s.SendVarbit(chatboxBusyVarbit, 0)
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			setMinimenuSpacing(p, amount)
			closed()
		},
		Cancel: closed,
	})
	s.SendClientScript(108, game.ClientScriptString(minimenuSpacingPrompt))
	return true
}

func registerVolume(api *plugins.Api) {
	sliders := []int{}
	for id := range volumeSliderVarps {
		sliders = append(sliders, id)
	}
	api.OnInterfaceActionButton(sliders, releaseVolumeSlider)
	mutes := []int{}
	for id := range volumeMuteButtons {
		mutes = append(mutes, id)
	}
	api.OnInterfaceActionButton(mutes, toggleMute)
	// TS enables slider triggers on login (queueMicrotask), on the
	// welcome Play button, and when the settings tab mounts. Go's
	// bootstrap-complete is the post-mount login point.
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p, ok := payload.(*game.Player); ok {
			enableVolumeSliders(p)
		}
	})
	api.OnInterfaceActionButton([]int{welcomePlayButton}, func(e *plugins.InterfaceActionClickEvent) bool {
		enableVolumeSliders(e.Player)
		return false
	})
	api.OnCustomEvent("gameframe:tab-mounted", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		if group, _ := attrInt(m["group"]); group == settingsSideGroup {
			if p, ok := m["player"].(*game.Player); ok {
				enableVolumeSliders(p)
			}
		}
	})
}
