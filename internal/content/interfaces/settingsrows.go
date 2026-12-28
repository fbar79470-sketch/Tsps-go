package interfaces

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- AlchemyWarningThreshold.plugin.js (30 lines) ---

const (
	alchThresholdSetting = 66
	alchThresholdMax     = 2147483647
	alchThresholdPrompt  = "Set value threshold for alchemy warnings:"
)

// AlchemyWarningThresholdPlugin is the AlchemyWarningThreshold entry.
var AlchemyWarningThresholdPlugin = plugins.Plugin{
	Name:        "AlchemyWarningThreshold",
	Description: "Settings option for the item value above which casting Alchemy asks first.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, _ bool) bool {
				if settingID != alchThresholdSetting {
					return false
				}
				shared.promptSetting(p, alchThresholdSetting, alchThresholdPrompt, alchThresholdMax)
				return true
			}))
	},
}

// --- AntiDragDelay.plugin.js (54 lines) ---

const (
	antiDragSetting = 236
	antiDragStepMs  = 20
	antiDragMaxMs   = 5000
	antiDragPrompt  = "Enter the Anti Drag delay in milliseconds (max 5000):"
)

// antiDragDelaySteps is delaySteps: milliseconds rounded to
// the varbit's 20 ms steps, capped at 5000 ms.
func antiDragDelaySteps(ms int) int {
	clamped := clampInt(ms, 0, antiDragMaxMs)
	return int(math.Round(float64(clamped) / antiDragStepMs))
}

// AntiDragDelayPlugin is the AntiDragDelay entry.
var AntiDragDelayPlugin = plugins.Plugin{
	Name:        "AntiDragDelay",
	Description: "Settings option for the Anti Drag delay, asked as a number of milliseconds.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, handled bool) bool {
				if handled || settingID != antiDragSetting {
					return false
				}
				promptNumber(p, antiDragPrompt, func(amount int) {
					shared.emit("settings:set", map[string]any{
						"player": p, "settingId": antiDragSetting,
						"value": antiDragDelaySteps(amount),
					})
				}, func() {})
				return true
			}))
	},
}

// --- MaxHitThreshold.plugin.js (53 lines) ---

const (
	maxHitSetting   = 280
	maxHitVarbit    = 14195
	maxHitMax       = 511
	maxHitPrompt    = "Enter the lowest max hit to show a max hit hitsplat for:"
	maxHitAttribute = "settings.max-hit-hitsplat-threshold"
)

func setMaxHitThreshold(p *game.Player, value int) {
	clamped := clampInt(value, 0, maxHitMax)
	p.SetAttribute(maxHitAttribute, clamped)
	sendVarbit(p, maxHitVarbit, clamped)
}

// MaxHitThresholdPlugin is the MaxHitThreshold entry.
var MaxHitThresholdPlugin = plugins.Plugin{
	Name:        "MaxHitThreshold",
	Description: "Settings option for the lowest damage that shows a max hit hitsplat.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(maxHitAttribute)
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, _ bool) bool {
				if settingID != maxHitSetting {
					return false
				}
				promptNumber(p, maxHitPrompt, func(amount int) {
					setMaxHitThreshold(p, amount)
				}, nil)
				return true
			}))
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			if value, ok := attrInt(e.Player.GetAttribute(maxHitAttribute)); ok && value > 0 {
				sendVarbit(e.Player, maxHitVarbit, value)
			}
		})
	},
}

// --- RunAutoEnable.plugin.js (91 lines) ---

const (
	runAutoSetting   = 389
	runAutoVarbit    = 11031
	runAutoOptionRun = 173
	runAutoMax       = 100
	runAutoPrompt    = "Set energy threshold for auto-enabling run mode:"
	runAutoAttribute = "settings.run-auto-enable"
	// Recovery adds at most 1% a tick; on the tick run runs
	// out it often already has.
	runRanOutAtMost = 1.0
)

type runState struct {
	running  bool
	depleted bool
}

func runThreshold(p *game.Player) int {
	value, _ := attrInt(p.GetAttribute(runAutoAttribute))
	return value
}

func setRunThreshold(p *game.Player, value int) {
	clamped := clampInt(value, 0, runAutoMax)
	p.SetAttribute(runAutoAttribute, clamped)
	sendVarbit(p, runAutoVarbit, clamped)
}

// runAutoProcess is RunAutoEnable.process, each tick after
// energy has been restored.
func (s *state) runAutoProcess(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	running := p.IsRunning()
	energy := p.GetRunEnergy()
	s.mu.Lock()
	was, seen := s.runStates[p]
	if !seen {
		was = runState{running: running}
	}
	s.mu.Unlock()
	depleted := was.depleted
	if running {
		depleted = false
	} else if was.running && energy <= runRanOutAtMost {
		depleted = true
	}
	limit := runThreshold(p)
	if depleted && !running && limit > 0 && energy >= float64(limit) {
		p.SetRunning(true)
		p.SendVarp(runAutoOptionRun, 1)
		// sendRunStatus: the run-energy orb refresh.
		p.SendRunEnergy(p.GetRunEnergyUnits(), true, p.GetWeightKg(), 0)
		s.mu.Lock()
		s.runStates[p] = runState{running: true}
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.runStates[p] = runState{running: running, depleted: depleted}
	s.mu.Unlock()
}

// RunAutoEnablePlugin is the RunAutoEnable entry.
var RunAutoEnablePlugin = plugins.Plugin{
	Name:        "RunAutoEnable",
	Description: "Settings option to turn run back on by itself once energy recovers to a chosen threshold after running out.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(runAutoAttribute)
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, _ bool) bool {
				if settingID != runAutoSetting {
					return false
				}
				promptNumber(p, runAutoPrompt, func(amount int) {
					setRunThreshold(p, amount)
				}, nil)
				return true
			}))
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			if value := runThreshold(e.Player); value > 0 {
				sendVarbit(e.Player, runAutoVarbit, value)
			}
		})
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			shared.runAutoProcess(e.Player)
		})
	},
}

// --- CameraShake.plugin.js (69 lines) ---

type cameraEffect struct {
	masterVarbit int
	settingID    int // 0 for the master rows themselves
	varbit       int // 0 when only the master gates it
}

const (
	cameraCombatMaster      = 16106 // option_camera_effect_combat_disabled
	cameraAtmosphericMaster = 16110 // option_camera_effect_atmospherics_disabled
)

// cameraEffects is EFFECTS, keyed by effect name.
var cameraEffects = map[string]cameraEffect{
	"combat":           {masterVarbit: cameraCombatMaster},
	"atmospheric":      {masterVarbit: cameraAtmosphericMaster},
	"doom":             {masterVarbit: cameraCombatMaster, settingID: 445, varbit: 17776},
	"shamans":          {masterVarbit: cameraCombatMaster, settingID: 427, varbit: 16107},
	"olm":              {masterVarbit: cameraCombatMaster, settingID: 428, varbit: 16108},
	"apeAtollRockfall": {masterVarbit: cameraCombatMaster, settingID: 429, varbit: 16109},
	"babaYaga":         {masterVarbit: cameraAtmosphericMaster, settingID: 281, varbit: 14197},
	"trawler":          {masterVarbit: cameraAtmosphericMaster, settingID: 282, varbit: 4814},
	"barrows":          {masterVarbit: cameraAtmosphericMaster, settingID: 283, varbit: 14198},
}

// CameraShakeAllowed is CameraShake.allowed: whether the
// player's settings allow this effect's shake. An unknown
// effect is a programming error, as upstream throws.
func CameraShakeAllowed(p *game.Player, effect string) bool {
	entry, ok := cameraEffects[effect]
	if !ok {
		panic("interfaces: unknown camera shake effect: " + effect)
	}
	if getVarbit(p, entry.masterVarbit) == 1 {
		return false
	}
	return entry.varbit == 0 || getVarbit(p, entry.varbit) != 1
}

// SendCameraShake is CameraShake.send: sends the shake if the
// player's settings allow the effect; a shake with no
// amplitude stops one and is always sent. Named gap: existing
// Go shake callers send through the session directly and do
// not pass through here yet.
func SendCameraShake(p *game.Player, effect string, slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	stopping := randomAmplitude == 0 && sineAmplitude == 0
	if CameraShakeAllowed(p, effect) || stopping {
		if s := senderOf(p); s != nil {
			s.SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency)
		}
	}
}

// CameraShakePlugin is the CameraShake entry.
var CameraShakePlugin = plugins.Plugin{
	Name:        "CameraShake",
	Description: "Camera shake effects, sent only when the player's combat and atmospheric camera shake settings allow them.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, _ bool) bool {
				// A sub-row clicked while its master is off
				// stays as it is, as the client shows it locked.
				for _, entry := range cameraEffects {
					if entry.settingID == settingID && entry.settingID != 0 {
						return getVarbit(p, entry.masterVarbit) == 1
					}
				}
				return false
			}))
	},
}

// --- AcceptAid.plugin.js (76 lines) ---

const (
	acceptAidAttribute = "accept-aid"
	acceptAidButtonUID = (116 << 16) | 29 // settings_side:acceptaid
	acceptAidVarbit    = "option_acceptaid"
	ironmenRefused     = "Ironmen do not accept aid."
	acceptAidSetting   = 59
)

func (s *state) isIron(p *game.Player) bool {
	query := map[string]any{"player": p, "mode": "none"}
	s.emit("ironman:mode", query)
	mode, _ := query["mode"].(string)
	return mode != "" && mode != "none"
}

func acceptsAid(p *game.Player) bool {
	return p.GetAttribute(acceptAidAttribute) != false
}

func (s *state) setAcceptAid(p *game.Player, on bool) {
	p.SetAttribute(acceptAidAttribute, on)
	if varbit, ok := s.varbitID(acceptAidVarbit); ok {
		value := 0
		if on {
			value = 1
		}
		sendVarbit(p, varbit, value)
	}
}

// toggleAcceptAid is the side-panel click: the client has
// already flipped its own copy, so the server's value is sent
// back either way.
func (s *state) toggleAcceptAid(p *game.Player) bool {
	if s.isIron(p) {
		s.setAcceptAid(p, false)
		p.SendMessage(ironmenRefused)
		return true
	}
	s.setAcceptAid(p, !acceptsAid(p))
	return true
}

func (s *state) syncAcceptAid(p *game.Player) {
	s.setAcceptAid(p, !s.isIron(p) && acceptsAid(p))
}

func playerOf(payload any) *game.Player {
	switch event := payload.(type) {
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	case *game.Player:
		return event
	}
	return nil
}

// AcceptAidPlugin is the AcceptAid entry.
var AcceptAidPlugin = plugins.Plugin{
	Name:        "AcceptAid",
	Description: "The Accept Aid setting that controls whether Lunar spells, cures and shared boosts can affect the player, refused for Ironmen.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(acceptAidAttribute, true)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			shared.syncAcceptAid(e.Player)
		})
		api.OnCustomEvent("ironman:mode-changed", func(payload any) {
			if p := playerOf(payload); p != nil {
				shared.syncAcceptAid(p)
			}
		})
		button := acceptAidButtonUID
		if id, ok := shared.componentID("settings_side:acceptaid"); ok {
			button = id
		}
		api.OnInterfaceActionButton([]int{button}, func(e *plugins.InterfaceActionClickEvent) bool {
			return shared.toggleAcceptAid(e.Player)
		})
		api.OnCustomEvent("settings:setting-clicked", settingClicked(
			func(p *game.Player, settingID int, _ bool) bool {
				if settingID != acceptAidSetting {
					return false
				}
				return shared.toggleAcceptAid(p)
			}))
	},
}

// --- TabFilters.plugin.js (91 lines) ---

const (
	prayerFilterMenu  = (541 << 16) | 42  // prayerbook:filtermenu
	magicFilterMenu   = (218 << 16) | 206 // magic_spellbook:filtermenu
	magicLackLevelRow = 3
	prayerFiltersAttr = "tab-filters:prayer"
	magicFiltersAttr  = "tab-filters:magic"
)

var prayerFilterVarbits = []int{6574, 6575, 6576, 6577, 6578}
var magicFilterVarbits = []int{6605, 6609, 6606, 6607, 6608, 12137, 6548}

type tabFilterMenu struct {
	attribute string
	varbits   []int
}

var tabFilterMenus = map[int]tabFilterMenu{
	prayerFilterMenu: {prayerFiltersAttr, prayerFilterVarbits},
	magicFilterMenu:  {magicFiltersAttr, magicFilterVarbits},
}

func tabFilters(p *game.Player, menu tabFilterMenu) int {
	value, _ := attrInt(p.GetAttribute(menu.attribute))
	return value
}

func setTabFilterRow(p *game.Player, menu tabFilterMenu, row int, on bool) {
	bit := 1 << uint(row)
	value := tabFilters(p, menu)
	if on {
		value |= bit
	} else {
		value &^= bit
	}
	p.SetAttribute(menu.attribute, value)
	send := 0
	if on {
		send = 1
	}
	sendVarbit(p, menu.varbits[row], send)
}

func toggleTabFilter(e *plugins.InterfaceActionClickEvent) bool {
	menu, ok := tabFilterMenus[e.ButtonID]
	if !ok || !e.HasSlot || e.Slot < 0 || e.Slot >= len(menu.varbits) {
		return false
	}
	setTabFilterRow(e.Player, menu, e.Slot, tabFilters(e.Player, menu)&(1<<uint(e.Slot)) == 0)
	return true
}

func restoreTabFilters(p *game.Player) {
	for _, menu := range tabFilterMenus {
		value := tabFilters(p, menu)
		for row, varbit := range menu.varbits {
			if value&(1<<uint(row)) != 0 {
				sendVarbit(p, varbit, 1)
			}
		}
	}
}

// TabFiltersPlugin is the TabFilters entry.
var TabFiltersPlugin = plugins.Plugin{
	Name:        "TabFilters",
	Description: "Prayer and spellbook filter menus that hide prayers or spells, saved per player, with unusable spells hidden for new accounts.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(prayerFiltersAttr, 0)
		api.PersistAttribute(magicFiltersAttr, 0)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			restoreTabFilters(e.Player)
		})
		api.OnInterfaceActionButton([]int{prayerFilterMenu, magicFilterMenu}, toggleTabFilter)
		api.OnCustomEvent("tutorial:started", func(payload any) {
			if p := playerOf(payload); p != nil {
				setTabFilterRow(p, tabFilterMenus[magicFilterMenu], magicLackLevelRow, true)
			}
		})
		api.OnCustomEvent("tutorial:completed", func(payload any) {
			if p := playerOf(payload); p != nil {
				setTabFilterRow(p, tabFilterMenus[magicFilterMenu], magicLackLevelRow, false)
			}
		})
	},
}
