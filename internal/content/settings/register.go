package settings

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Plugin is the registered Settings plugin (register() in TS, same
// order: XP drops, volume, keybinds, All Settings, layout, panel).
var Plugin = plugins.Plugin{
	Name:        "Settings",
	Description: "All Settings browser, keybindings panel and game client layout dropdown, saving the chosen settings and XP drop options per player.",
	Register: func(api *plugins.Api) {
		pluginAPI = api
		api.PersistAttribute(xpDropsEnabledAttribute)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { syncXpDrops(e.Player) })
		api.PersistAttribute(xpDropsSetupAttribute)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { restoreXpDropsSetup(e.Player) })
		api.OnCustomEvent("player:varp-transmit", func(payload any) {
			m, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := m["player"].(*game.Player)
			varpID, _ := attrInt(m["varpId"])
			value, _ := attrInt(m["value"])
			if p == nil {
				return
			}
			handled := saveTransmittedSettings(p, varpID, value)
			if transmitXpDropsSetup(p, varpID, value) {
				handled = true
			}
			if handled {
				m["handled"] = true
			}
		})
		dropdownIDs := []int{}
		for id := range xpDropsSetupDropdowns {
			dropdownIDs = append(dropdownIDs, id)
		}
		api.OnInterfaceActionButton(dropdownIDs, chooseXpDropsSetupRow)
		api.OnInterfaceActionClick(chooseXpDropsSetupSkill)
		api.OnInterfaceActionClick(xpDropsTrackerFieldClick)
		registerVolume(api)
		if orbIDs := xpDropsOrbIDs(); len(orbIDs) > 0 {
			api.OnInterfaceActionButton(orbIDs, clickXpDrops)
		}
		registerKeybinds(api)

		api.OnInterfaceActionButton([]int{allSettingsSideButton},
			func(e *plugins.InterfaceActionClickEvent) bool { return openAllSettings(e.Player) })
		api.OnInterfaceActionButton([]int{allSettingsCloseButton},
			func(e *plugins.InterfaceActionClickEvent) bool {
				if s := senderOf(e.Player); s != nil {
					s.SendInterfaceRemoval()
				}
				return true
			})

		api.PersistAttribute(SettingsValuesAttribute)
		api.PersistAttribute(questListShowMigratedAttribute, false)
		api.PersistAttribute(gravestoneMigratedAttribute, false)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { restoreSettings(e.Player) })
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { sendMouseoverText(e.Player) })
		api.OnInterfaceActionButton([]int{allSettingsCategories},
			func(e *plugins.InterfaceActionClickEvent) bool {
				if e.HasSlot {
					showCategory(e.Player, e.Slot)
				}
				return false
			})
		api.OnInterfaceActionButton([]int{allSettingsSearchBar},
			func(e *plugins.InterfaceActionClickEvent) bool { return startSettingsSearch(e.Player) })
		api.OnInterfaceActionButton([]int{questListSettingsButton},
			func(e *plugins.InterfaceActionClickEvent) bool { return openQuestSettings(e.Player) })
		api.OnCustomEvent("interface:closed", endSettingsSearch)
		api.OnCustomEvent("settings:set", setSettingValue)
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != resetVolumeSetting {
					return false
				}
				for _, varpID := range allSettingsVolumeVarps {
					p.ApplyAudioSettingFromClient(varpID, defaultVolume)
					p.SendVarp(varpID, defaultVolume)
				}
				return true
			}))
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != resetMinimenuSetting {
					return false
				}
				setMinimenuSpacing(p, 0)
				return true
			}))
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != minimenuSpacingValue {
					return false
				}
				return askMinimenuSpacing(p)
			}))
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != escClosesSetting {
					return false
				}
				return toggleEscCloses(p)
			}))
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != restoreKeybindsSetting {
					return false
				}
				return restoreDefaultKeybindings(p)
			}))
		api.OnCustomEvent("settings:setting-clicked", settingClickedHandler(
			func(p *game.Player, settingID int) bool {
				if settingID != showDataOrbsSetting {
					return false
				}
				if !toggleSetting(p, showDataOrbsSetting) {
					return false
				}
				showDataOrbs(p)
				return true
			}))
		api.OnInterfaceActionButton([]int{allSettingsSettings}, clickSetting)
		api.OnInterfaceActionButton([]int{allSettingsDropdown}, clickDropdownOption)
		api.OnInterfaceActionButton([]int{allSettingsDropdownClose},
			func(e *plugins.InterfaceActionClickEvent) bool {
				selectSetting(e.Player, 0)
				return true
			})

		registerLayout(api)

		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			syncPlayerKeybindings(e.Player)
			if option, ok := worldGameframeOptions[worldGameframe]; ok {
				selectGameframeOption(e.Player, option)
			}
			syncGameframeVarbit(e.Player)
		})

		api.RegisterCommand("keybinds", func(e *game.CommandEvent) bool {
			return openKeybindings(e.Player)
		}, game.RightsNone, "Open keybindings")
		api.RegisterCommand("settings", func(e *game.CommandEvent) bool {
			return openAllSettings(e.Player)
		}, game.RightsNone, "Open settings")
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			takePendingColour(e.Player)
			recentMu.Lock()
			delete(recent, e.Player)
			recentMu.Unlock()
		})
	},
}

func init() {
	plugins.Register(Plugin)
}
