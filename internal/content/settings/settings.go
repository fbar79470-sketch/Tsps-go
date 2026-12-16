// Package settings is the Go port of the attack-options slice of
// the Settings plugin (server/plugins/interface/Settings.plugin.js):
// Settings > Controls' "Player 'Attack' options" and "NPC 'Attack'
// options" dropdowns on the settings side panel (116:38 / 116:39).
//
// TS behaviour (Settings.plugin.js:126-131, 796-806, 1287-1288):
// the dropdowns are All Settings rows 55 and 56, backed by varps
// 1107 (player) and 1306 (npc) in data/settings.json. An option row
// sits at slot option+1 (live sends op1 on slots 1..5 player,
// 1..4 npc); choosing one runs chooseSettingOption, which validates
// the option against the dropdown's option count and then
// setSettingVar: sendConfig(varp, option) plus remembering
// "varp:<id>": option in the persisted "settings:values" attribute
// (Settings.plugin.js:484-488, 515-536). On login restoreSettings
// re-sends every saved setting var (Settings.plugin.js:540-551);
// rows 55/56 have no non-zero default, so nothing is sent for a
// player who never chose.
//
// The login bootstrap already sends the dropdowns' op1 widget flags
// (protocol.AttackPriorityPlayerButtonsUID /
// AttackPriorityNPCButtonsUID, gameframeFlagEntries), so clicks
// reached the server but no handler was registered and the choice
// neither applied nor persisted — the bug Tyler reported
// 2026-12-16. This package registers the two button handlers, the
// settings:values persistence, and the login restore for these two
// varps. The rest of the Settings plugin (All Settings browser,
// keybindings, volume, layout) is not ported yet; when it lands it
// should absorb this package and restore every saved key, not just
// these two.
package settings

import (
	"fmt"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
	"tsps-go/internal/protocol"
)

// Varp ids for All Settings rows 55/56 (data/settings.json).
const (
	PlayerAttackOptionsVarp = 1107
	NPCAttackOptionsVarp    = 1306
)

// Dropdown option counts: player slots 1..5, npc slots 1..4
// (Settings.plugin.js:128-129; bootstrap flag ranges in
// protocol.gameframeFlagEntries).
const (
	playerAttackOptionCount = 5
	npcAttackOptionCount    = 4
)

// SettingsValuesAttribute is the persisted attribute holding chosen
// setting vars ({"varp:<id>": value, "varbit:<id>": value}),
// SETTINGS_VALUES_ATTRIBUTE in Settings.plugin.js:169.
const SettingsValuesAttribute = "settings:values"

// savedSettings returns the player's saved setting vars, or an
// empty map (savedSettings, Settings.plugin.js:470-473). The map is
// the live attribute value; callers that mutate must copy first, as
// TS spreads into a new object.
func savedSettings(p *game.Player) map[string]any {
	if saved, ok := p.GetAttribute(SettingsValuesAttribute).(map[string]any); ok && saved != nil {
		return saved
	}
	return map[string]any{}
}

// setSettingVar sends a setting varp and remembers it for the next
// login (setSettingVar, Settings.plugin.js:484-488).
func setSettingVar(p *game.Player, varp, value int) {
	p.SendVarp(varp, value)
	next := make(map[string]any, len(savedSettings(p))+1)
	for key, saved := range savedSettings(p) {
		next[key] = saved
	}
	next[fmt.Sprintf("varp:%d", varp)] = value
	p.SetAttribute(SettingsValuesAttribute, next)
}

// chooseAttackOption applies a dropdown choice: slot-1 is the
// option index, validated against the option count
// (choosePlayerAttackOption / chooseNpcAttackOption +
// chooseSettingOption, Settings.plugin.js:515-536). False falls
// through, as in TS.
func chooseAttackOption(e *plugins.InterfaceActionClickEvent, varp, optionCount int) bool {
	if e == nil || e.Player == nil || !e.HasSlot {
		return false
	}
	option := e.Slot - 1
	if option < 0 || option >= optionCount {
		return false
	}
	setSettingVar(e.Player, varp, option)
	return true
}

// restoreAttackOptions re-sends the saved attack-option varps on
// login (the rows 55/56 slice of restoreSettings,
// Settings.plugin.js:540-551). Saved values come back from the
// character JSON as float64; TS checks Number.isInteger.
func restoreAttackOptions(p *game.Player) {
	saved := savedSettings(p)
	for _, varp := range []int{PlayerAttackOptionsVarp, NPCAttackOptionsVarp} {
		switch value := saved[fmt.Sprintf("varp:%d", varp)].(type) {
		case int:
			setSettingVar(p, varp, value)
		case float64:
			if value == float64(int(value)) {
				setSettingVar(p, varp, int(value))
			}
		}
	}
}

// Plugin is the registered Settings attack-options plugin value.
var Plugin = plugins.Plugin{
	Name:        "Settings",
	Description: "Settings > Controls player/NPC attack-options dropdowns: applies, persists and restores varps 1107/1306.",
	Register: func(api *plugins.Api) {
		api.PersistAttribute(SettingsValuesAttribute)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { restoreAttackOptions(e.Player) })
		api.OnInterfaceActionButton(
			[]int{protocol.AttackPriorityPlayerButtonsUID},
			func(e *plugins.InterfaceActionClickEvent) bool {
				return chooseAttackOption(e, PlayerAttackOptionsVarp, playerAttackOptionCount)
			})
		api.OnInterfaceActionButton(
			[]int{protocol.AttackPriorityNPCButtonsUID},
			func(e *plugins.InterfaceActionClickEvent) bool {
				return chooseAttackOption(e, NPCAttackOptionsVarp, npcAttackOptionCount)
			})
	},
}

func init() {
	plugins.Register(Plugin)
}
