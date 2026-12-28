// Package settings is the Go port of the Settings plugin
// (server/plugins/interface/Settings.plugin.js, 1332 lines): the
// "All Settings" browser (134), the keybindings panel (121), the
// side panel's layout/attack-options dropdowns, volume sliders and
// mute buttons, colour rows, minimenu spacing, and the XP drops
// orb + setup. Tyler ordered the full port 2026-12-16 ("port all
// settings"), absorbing the attack-options slice landed earlier
// that day.
//
// data/settings.json (316 rows) is transcribed into rows.go, not
// imported verbatim (that needs Tyler's approval; SHA-256 in
// rows.go). The catalog order/types/option counts come from the
// cache (enum 422 -> category structs -> setting structs), injected
// via SetCacheDefinitions before hub Load, as other content tables.
//
// Gateway note: everything here is TS-faithful packets (varps,
// varbits, client scripts, flags). The Java gateway translates
// varp/varbit/script packets; script-trigger volume releases and
// varp transmits are native-client packets the gateway forwards
// as IF_TRIGGEROPLOCAL / varp transmit where rsprot supports them.
package settings

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// settingRow is one data/settings.json row (plus the quest rows TS
// merges over it). Exactly one of varbit/varp/options is set.
type settingRow struct {
	varbit       int
	hasVarbit    bool
	varp         int
	hasVarp      bool
	defaultValue int
	hasDefault   bool
	script       int
	hasScript    bool
	options      []optionVars
}

// optionVars is one dropdown option's var assignments.
type optionVars struct {
	varbits map[int]int
	varps   map[int]int
}

// questSettings are QUEST_SETTINGS: rows merged over settings.json.
var questSettings = map[int]int{
	214: 13772, 215: 13778, 216: 13779, 217: 13776, 218: 13775, 219: 13777,
	220: 13773, 221: 13774, 222: 13780, 223: 13781, 239: 13889, 240: 13890,
}

// rowFor returns the merged row for a setting id.
func rowFor(settingID int) (settingRow, bool) {
	if varbit, ok := questSettings[settingID]; ok {
		return settingRow{varbit: varbit, hasVarbit: true}, true
	}
	row, ok := settingRows[settingID]
	return row, ok
}

// allRows iterates every merged row (settings.json + quest rows).
func allRows(fn func(settingID int, row settingRow)) {
	for id, row := range settingRows {
		fn(id, row)
	}
	for id, varbit := range questSettings {
		fn(id, settingRow{varbit: varbit, hasVarbit: true})
	}
}

const (
	rootInterface  = 161
	mainModalUID   = (rootInterface << 16) | 16
	orbsPaneUID    = (rootInterface << 16) | 33
	xpDropsOverlay = (rootInterface << 16) | 9

	allSettingsInterfaceID   = 134
	allSettingsSideButton    = (116 << 16) | 32
	allSettingsCloseButton   = (allSettingsInterfaceID << 16) | 4
	allSettingsCategories    = (allSettingsInterfaceID << 16) | 24
	allSettingsSettings      = (allSettingsInterfaceID << 16) | 20
	allSettingsDropdown      = (allSettingsInterfaceID << 16) | 29
	allSettingsSearchBar     = (allSettingsInterfaceID << 16) | 11
	allSettingsDropdownClose = (allSettingsInterfaceID << 16) | 26
	questListSettingsButton  = (399 << 16) | 11

	floaterIsSearchingVarbit       = 16073
	floaterSearchKeyboardVarbit    = 16074
	chatdefaultStopinputScript     = 4020
	chatdefaultRestoreinputScript  = 2158
	settingsCategoryVarbit         = 9656
	settingsSelectedSettingVarbit  = 9657
	selectedSettingAttribute       = "settings:selected"
	settingsViewAttribute          = "settings-view"
	searchView                     = -1
	mouseoverTextDisabledVarbit    = 10035
	transmitOp1                    = 1 << 1
	transmitTrigger                = 1 << 23
	allSettingsLastSlot            = 511
	allSettingsLastRow             = 538
	settingTypeToggle              = 0
	settingTypeDropdown            = 2
	searchCategoriesEnum           = 422
	paramCategoryID                = 743
	paramCategorySettings          = 745
	paramSettingID                 = 1077
	paramSettingType               = 1078
	paramSettingOptions            = 1091
	paramSettingLockable           = 1115
	paramSettingLockedText         = 1116
	gameframeLayoutEnum            = 3509
	questListShowMigratedAttribute = "settings:quest-list-show-242"
	gravestoneMigratedAttribute    = "settings:gravestone-confirm-192"
	gravestoneConfirmKey           = "varbit:13113"
)

// questListShowVarbits are QUEST_LIST_SHOW_VARBITS.
var questListShowVarbits = []int{13775, 13777}

// SettingsValuesAttribute is SETTINGS_VALUES_ATTRIBUTE.
const SettingsValuesAttribute = "settings:values"

// Varp ids for rows 55/56 (kept exported from the attack slice).
const (
	PlayerAttackOptionsVarp = 1107
	NPCAttackOptionsVarp    = 1306
)

// sender is the session surface the plugin asserts (PacketSender).
type sender interface {
	SendVarp(id, value int)
	SendVarbit(id, value int)
	GetVarp(id int) int
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendPacket(packet []byte)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// --- cache injection -------------------------------------------------

var (
	cacheMu   sync.Mutex
	cacheDefs *cache.CacheDefinitions
	catalogMu sync.Mutex
	catalog   *settingsCatalog
)

// SetCacheDefinitions installs the cache definitions the catalog
// and varbit resolution read (called from cmd/server before Load).
func SetCacheDefinitions(defs *cache.CacheDefinitions) {
	cacheMu.Lock()
	cacheDefs = defs
	cacheMu.Unlock()
	catalogMu.Lock()
	catalog = nil
	catalogMu.Unlock()
	resetTransmittedRows()
	resetXpDropsVarps()
}

func defs() *cache.CacheDefinitions {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cacheDefs
}

// worldGameframe is world.json's forced layout ("" = player's).
var worldGameframe string

// SetWorldGameframe installs world.json's gameframe value.
func SetWorldGameframe(value string) { worldGameframe = value }

// pluginAPI is captured at Register for custom-event emits and the
// process cycle (pluginApi in TS).
var pluginAPI *plugins.Api

func emitCustom(name string, payload any) {
	if pluginAPI != nil {
		pluginAPI.EmitCustomEvent(name, payload)
	}
}

func processCycle() int64 {
	if pluginAPI != nil && pluginAPI.Core() != nil {
		return pluginAPI.Core().Cycle()
	}
	return 0
}

// --- catalog ---------------------------------------------------------

type catalogSetting struct {
	category    int
	typ         int
	optionCount int
	lockedText  string
	hasLocked   bool
}

type settingsCatalog struct {
	byCategory map[int][]int
	all        []int
	settings   map[int]catalogSetting
}

// catalogFor builds (once) the settings catalog from the cache:
// enum 422 categories in order, each category's param 745 enum of
// setting structs in row order (catalog() in TS).
func catalogFor() *settingsCatalog {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	if catalog != nil {
		return catalog
	}
	cat := &settingsCatalog{byCategory: map[int][]int{}, settings: map[int]catalogSetting{}}
	d := defs()
	if d != nil {
		categories, _ := d.GetEnumValues(searchCategoriesEnum)
		for _, structID := range sortedEnumValues(categories) {
			category, _ := d.GetStructParams(structID)
			categoryID := paramInt(category, paramCategoryID)
			rows := []int{}
			settingStructs, _ := d.GetEnumValues(paramInt(category, paramCategorySettings))
			for _, settingStruct := range sortedEnumValues(settingStructs) {
				params, _ := d.GetStructParams(settingStruct)
				settingID := paramInt(params, paramSettingID)
				typ := settingTypeToggle
				if _, ok := params[paramSettingType]; ok {
					typ = paramInt(params, paramSettingType)
				}
				optionCount := 0
				if options, ok := params[paramSettingOptions]; ok {
					if paramIntValue(options) == gameframeLayoutEnum {
						optionCount = len(gameframeLayoutRoots)
					} else {
						values, _ := d.GetEnumValues(paramIntValue(options))
						optionCount = len(values)
					}
				}
				entry := catalogSetting{category: categoryID, typ: typ, optionCount: optionCount}
				if paramInt(params, paramSettingLockable) == 1 {
					if text, ok := params[paramSettingLockedText].(string); ok {
						entry.lockedText = text
						entry.hasLocked = true
					}
				}
				rows = append(rows, settingID)
				cat.settings[settingID] = entry
			}
			cat.byCategory[categoryID] = rows
			cat.all = append(cat.all, rows...)
		}
	}
	catalog = cat
	return cat
}

// sortedEnumValues returns enum values in key order (TS sorts
// entries by key; values are struct ids).
func sortedEnumValues(values cache.ParamsMap) []int {
	keys := make([]int, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]int, 0, len(keys))
	for _, k := range keys {
		out = append(out, paramIntValue(values[k]))
	}
	return out
}

func paramInt(params cache.ParamsMap, id int) int {
	return paramIntValue(params[id])
}

func paramIntValue(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// settingForRow is settingForRow: the setting a clicked row is.
func settingForRow(p *game.Player, slot int) int {
	view, isInt := attrInt(p.GetAttribute(settingsViewAttribute))
	cat := catalogFor()
	var rows []int
	if isInt && view == searchView {
		rows = cat.all
	} else {
		category := 0
		if isInt {
			category = view
		}
		rows = cat.byCategory[category]
	}
	if slot < 0 || slot >= len(rows) {
		return -1
	}
	return rows[slot]
}

// attrInt reads an attribute as an integer (JSON float64 or int).
func attrInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case float64:
		if v == float64(int(v)) {
			return int(v), true
		}
	case int64:
		return int(v), true
	}
	return 0, false
}

func selectSetting(p *game.Player, settingID int) {
	p.SetAttribute(selectedSettingAttribute, settingID)
	if s := senderOf(p); s != nil {
		s.SendVarbit(settingsSelectedSettingVarbit, settingID)
	}
}

// showCategory is showCategory.
func showCategory(p *game.Player, category int) {
	view, isInt := attrInt(p.GetAttribute(settingsViewAttribute))
	searching := isInt && view == searchView
	s := senderOf(p)
	if searching && s != nil {
		s.SendVarbit(floaterIsSearchingVarbit, 0)
		s.SendVarbit(floaterSearchKeyboardVarbit, 0)
	}
	p.SetAttribute(settingsViewAttribute, category)
	setSettingVar(p, fmt.Sprintf("varbit:%d", settingsCategoryVarbit), category)
	selectSetting(p, 0)
	if searching && s != nil {
		s.SendClientScript(chatdefaultRestoreinputScript)
	}
}

// --- setting vars ----------------------------------------------------

func varKey(row settingRow) string {
	if row.hasVarp {
		return fmt.Sprintf("varp:%d", row.varp)
	}
	return fmt.Sprintf("varbit:%d", row.varbit)
}

func savedSettings(p *game.Player) map[string]any {
	if saved, ok := p.GetAttribute(SettingsValuesAttribute).(map[string]any); ok && saved != nil {
		return saved
	}
	return map[string]any{}
}

// sendSettingVar sends without remembering.
func sendSettingVar(p *game.Player, key string, value int) {
	kind, idText, _ := strings.Cut(key, ":")
	id, _ := strconv.Atoi(idText)
	s := senderOf(p)
	if kind == "varp" {
		p.SendVarp(id, value)
	} else if s != nil {
		s.SendVarbit(id, value)
	} else {
		game.SendVarbit(p, id, value)
	}
}

// setSettingVar sends and remembers.
func setSettingVar(p *game.Player, key string, value int) {
	sendSettingVar(p, key, value)
	next := make(map[string]any, len(savedSettings(p))+1)
	for k, v := range savedSettings(p) {
		next[k] = v
	}
	next[key] = value
	p.SetAttribute(SettingsValuesAttribute, next)
}

func getSettingVar(p *game.Player, row settingRow) int {
	s := senderOf(p)
	if s == nil {
		return 0
	}
	if row.hasVarp {
		return s.GetVarp(row.varp)
	}
	return s.GetVarbit(row.varbit)
}

// toggleSetting flips a toggle row's var (and runs its script).
func toggleSetting(p *game.Player, settingID int) bool {
	row, ok := rowFor(settingID)
	if !ok {
		return false
	}
	entry, ok := catalogFor().settings[settingID]
	if !ok || entry.typ != settingTypeToggle {
		return false
	}
	if consumeTransmittedSettingVarp(p, row) {
		return true
	}
	value := 1
	if getSettingVar(p, row) != 0 {
		value = 0
	}
	setSettingVar(p, varKey(row), value)
	if row.hasScript {
		if s := senderOf(p); s != nil {
			s.SendClientScript(row.script)
		}
	}
	return true
}

// setSettingValue is the settings:set listener.
func setSettingValue(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	settingID, okID := attrInt(m["settingId"])
	value, okValue := attrInt(m["value"])
	if p == nil || !okID || !okValue {
		return
	}
	row, ok := rowFor(settingID)
	if !ok || row.options != nil {
		return
	}
	setSettingVar(p, varKey(row), value)
	if row.hasScript {
		if s := senderOf(p); s != nil {
			s.SendClientScript(row.script)
		}
	}
}

// chooseSettingOption applies a dropdown choice.
func chooseSettingOption(p *game.Player, settingID, option int) bool {
	entry, ok := catalogFor().settings[settingID]
	if !ok || entry.typ != settingTypeDropdown || option < 0 || option >= entry.optionCount {
		return false
	}
	if refuseLockedSetting(p, settingID) {
		return true
	}
	request := map[string]any{"player": p, "settingId": settingID, "option": option, "handled": false}
	emitCustom("settings:option-chosen", request)
	if request["handled"] == true {
		return true
	}
	row, ok := rowFor(settingID)
	if !ok {
		return false
	}
	if row.options == nil {
		setSettingVar(p, varKey(row), option)
		if row.hasScript {
			if s := senderOf(p); s != nil {
				s.SendClientScript(row.script)
			}
		}
		return true
	}
	if option >= len(row.options) {
		return false
	}
	chosen := row.options[option]
	for _, id := range sortedKeys(chosen.varbits) {
		setSettingVar(p, fmt.Sprintf("varbit:%d", id), chosen.varbits[id])
	}
	for _, id := range sortedKeys(chosen.varps) {
		setSettingVar(p, fmt.Sprintf("varp:%d", id), chosen.varps[id])
	}
	return true
}

func sortedKeys(m map[int]int) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

// --- row locks -------------------------------------------------------

// answered asks another plugin; true when it answered field true.
// Payloads are maps, the shape Go askers/answerers share.
func answered(event string, request map[string]any, field string) bool {
	emitCustom(event, request)
	return request[field] == true
}

var diaryTiers = []string{"easy", "medium", "hard", "elite"}

// rowUnlocked is ROW_UNLOCKS. Unanswered = locked (fail closed).
func rowUnlocked(p *game.Player, settingID int) (locked bool, known bool) {
	switch settingID {
	case 296:
		for _, tier := range diaryTiers {
			if answered("diary:is-complete", map[string]any{
				"player": p, "diary": "wilderness", "tier": tier, "complete": false,
			}, "complete") {
				return false, true
			}
		}
		return true, true
	case 302:
		// The quests runtime answers *game.QuestStateRequest (and
		// map payloads); secrets_of_the_north is unregistered, so
		// this stays locked until that quest lands.
		request := &game.QuestStateRequest{Player: p, Key: "secrets_of_the_north"}
		emitCustom("quest:is-complete", request)
		return !request.Complete, true
	case 373:
		return !answered("herblore:unlocked", map[string]any{
			"player": p, "unlock": "barbarian_herblore", "allowed": nil,
		}, "allowed"), true
	}
	return false, false
}

// refuseLockedSetting is refuseLockedSetting.
func refuseLockedSetting(p *game.Player, settingID int) bool {
	entry, ok := catalogFor().settings[settingID]
	if !ok || !entry.hasLocked {
		return false
	}
	locked, known := rowUnlocked(p, settingID)
	if !known || !locked {
		return false
	}
	p.SendMessage(entry.lockedText)
	if row, ok := rowFor(settingID); ok && row.options == nil {
		sendSettingVar(p, varKey(row), getSettingVar(p, row))
	}
	return true
}

// --- login restore ---------------------------------------------------

func migrateQuestListShowSettings(p *game.Player) {
	if p.GetAttribute(questListShowMigratedAttribute) == true {
		return
	}
	p.SetAttribute(questListShowMigratedAttribute, true)
	saved := savedSettings(p)
	next := map[string]any{}
	removed := false
	for k, v := range saved {
		next[k] = v
	}
	for _, id := range questListShowVarbits {
		key := fmt.Sprintf("varbit:%d", id)
		if _, ok := next[key]; ok {
			delete(next, key)
			removed = true
		}
	}
	if removed {
		p.SetAttribute(SettingsValuesAttribute, next)
	}
}

func migrateGravestoneConfirmSetting(p *game.Player) {
	if p.GetAttribute(gravestoneMigratedAttribute) == true {
		return
	}
	p.SetAttribute(gravestoneMigratedAttribute, true)
	saved := savedSettings(p)
	if _, ok := saved[gravestoneConfirmKey]; !ok {
		return
	}
	next := map[string]any{}
	for k, v := range saved {
		next[k] = v
	}
	delete(next, gravestoneConfirmKey)
	p.SetAttribute(SettingsValuesAttribute, next)
}

// restoreSettings re-sends saved vars + non-zero defaults.
func restoreSettings(p *game.Player) {
	migrateQuestListShowSettings(p)
	migrateGravestoneConfirmSetting(p)
	saved := savedSettings(p)
	keys := make([]string, 0, len(saved))
	for k := range saved {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value, ok := attrInt(saved[key]); ok {
			setSettingVar(p, key, value)
		}
	}
	ids := []int{}
	allRows(func(id int, row settingRow) {
		if row.hasDefault {
			if _, chosen := saved[varKey(row)]; !chosen {
				ids = append(ids, id)
			}
		}
	})
	sort.Ints(ids)
	for _, id := range ids {
		row, _ := rowFor(id)
		sendSettingVar(p, varKey(row), row.defaultValue)
	}
}

func sendMouseoverText(p *game.Player) {
	key := fmt.Sprintf("varbit:%d", mouseoverTextDisabledVarbit)
	value, _ := attrInt(savedSettings(p)[key])
	sendSettingVar(p, key, value)
}

// --- All Settings browser --------------------------------------------

func openAllSettings(p *game.Player) bool {
	p.SetInterfaceId(allSettingsInterfaceID)
	s := senderOf(p)
	if s == nil {
		return true
	}
	s.SendSubInterface(mainModalUID, allSettingsInterfaceID, 0)
	s.SendInterfaceFlagsRange(allSettingsCategories, 0, 15, transmitOp1)
	s.SendInterfaceFlagsRange(allSettingsSettings, 0, allSettingsLastRow, transmitOp1|transmitTrigger)
	s.SendInterfaceFlagsRange(allSettingsDropdown, 0, allSettingsLastSlot, transmitOp1)
	p.SetAttribute(settingsViewAttribute, s.GetVarbit(settingsCategoryVarbit))
	return true
}

func openQuestSettings(p *game.Player) bool {
	showCategory(p, 6)
	return openAllSettings(p)
}

// clickSetting is clickSetting (row click / volume trigger).
func clickSetting(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	if e.ScriptTrigger {
		return releaseAllSettingsVolume(p, e.ArgsData)
	}
	if !e.HasSlot {
		return false
	}
	settingID := settingForRow(p, e.Slot)
	if settingID < 0 {
		return false
	}
	selectSetting(p, settingID)
	if refuseLockedSetting(p, settingID) {
		return true
	}
	if _, ok := colourSettings[settingID]; ok {
		return openColour(p, settingID)
	}
	if resets, ok := colourResets[settingID]; ok {
		for _, id := range resets {
			setSettingVar(p, fmt.Sprintf("varp:%d", id), 0)
		}
		return true
	}
	if view, isInt := attrInt(p.GetAttribute(settingsViewAttribute)); isInt && view == searchView {
		setSettingVar(p, fmt.Sprintf("varbit:%d", settingsCategoryVarbit),
			catalogFor().settings[settingID].category)
	}
	request := map[string]any{"player": p, "settingId": settingID, "handled": false}
	emitCustom("settings:setting-clicked", request)
	if request["handled"] == true {
		return true
	}
	return toggleSetting(p, settingID)
}

// clickDropdownOption is clickDropdownOption.
func clickDropdownOption(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	settingID, ok := attrInt(p.GetAttribute(selectedSettingAttribute))
	if !ok || !e.HasSlot {
		return false
	}
	option := e.Slot / 3
	var applied bool
	if varbit, isKeybind := keybindVarbitBySetting[settingID]; isKeybind {
		applied = option >= keyNone && option <= maxKeyValue && applyKeybind(p, varbit, option)
	} else {
		applied = chooseSettingOption(p, settingID, option)
	}
	if applied {
		selectSetting(p, 0)
	}
	return applied
}

func startSettingsSearch(p *game.Player) bool {
	p.SetAttribute(settingsViewAttribute, searchView)
	if s := senderOf(p); s != nil {
		s.SendVarbit(floaterIsSearchingVarbit, 1)
		s.SendVarbit(floaterSearchKeyboardVarbit, 1)
		s.SendClientScript(chatdefaultStopinputScript)
	}
	return false
}

// endSettingsSearch is the interface:closed listener.
func endSettingsSearch(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		return
	}
	p := event.Player
	if p == nil {
		return
	}
	if event.InterfaceID == allSettingsInterfaceID || event.InterfaceID == colourInterfaceID {
		action := takePendingColour(p)
		if action != nil && p.GetEnteredAmountAction() == action {
			p.SetEnteredAmountAction(nil)
		}
		if action != nil {
			if s := senderOf(p); s != nil {
				s.SendVarbit(colourModalOpenedVarbit, 0)
			}
		}
	}
	if event.InterfaceID != allSettingsInterfaceID {
		return
	}
	if s := senderOf(p); s != nil {
		s.SendVarbit(floaterIsSearchingVarbit, 0)
		s.SendVarbit(floaterSearchKeyboardVarbit, 0)
		s.SendClientScript(chatdefaultRestoreinputScript)
	}
}

// settingClickedHandler adapts a {player, settingId, handled} map
// listener (the internal settings:setting-clicked handlers).
func settingClickedHandler(fn func(p *game.Player, settingID int) bool) func(any) {
	return func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok || m["handled"] == true {
			return
		}
		p, _ := m["player"].(*game.Player)
		settingID, ok := attrInt(m["settingId"])
		if p == nil || !ok {
			return
		}
		if fn(p, settingID) {
			m["handled"] = true
		}
	}
}

var _ = protocol.AttackPriorityPlayerButtonsUID
