// Package sidejournaldefaults is the Go port of
// SideJournalDefaults.plugin.js: the side journal's tabs
// (Character Summary / Quest List / Achievement Diaries), the
// account-summary rows, and play-time tracking. The custom
// Character Summary (sidejournaldefaults/{Layout,Summary},
// group 30015) attaches through the CustomCharacterSummary
// plugin entry, off unless enabled, as in TS; Go has no
// registerCustomInterface transport yet, so enabling it mounts
// a group the client has no definition for — the named
// Phase 75 deviation. The native summary (712) is the default.
package sidejournaldefaults

import (
	"reflect"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	sideJournalGroup     = 629
	tabContainerUID      = (sideJournalGroup << 16) | 43
	characterSummaryID   = 712
	questListID          = 399
	achievementDiaryID   = 259
	selectedTabVarbit    = 8168
	diaryTaskboxUID      = (achievementDiaryID << 16) | 2
	diaryCount           = 12
	questTabIconUID      = (161 << 16) | 61
	summaryContentsUID   = (characterSummaryID << 16) | 2
	summaryEntryListUID  = (characterSummaryID << 16) | 3
	rowQuests            = 3
	rowAchievements      = 4
	rowCombatTasks       = 5
	rowCollectionLog     = 6
	rowPlaytime          = 7
	flagsOp1             = 1 << 1
	flagsOp1To4          = (1 << 1) | (1 << 2) | (1 << 3) | (1 << 4)
	flagsOp1To2          = (1 << 1) | (1 << 2)
	scriptSetTime        = 3970
	displayPlaytimeVar   = 12933
	remindDisableVarbit  = 12962
	playTimeAttribute    = "account-summary:play-time"
	playDisplayAttribute = "account-summary:play-time-displayed"
	playRemindAttribute  = "account-summary:play-time-remind-disabled"
	playTimePrompt       = "Are you sure you want to display your time played?"
)

var defaultContentByTab = map[int]int{
	0: characterSummaryID,
	1: questListID,
	2: achievementDiaryID,
}

var journalTabButtons = []int{
	(sideJournalGroup << 16) | 2,
	(sideJournalGroup << 16) | 10,
	(sideJournalGroup << 16) | 18,
}

type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(id int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
	SendString(text string, uid int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfacePosition(uid, x, y int)
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	send, _ := p.Session.(sender)
	return send
}

type state struct {
	mu           sync.Mutex
	api          *plugins.Api
	sessionStart map[*game.Player]int64
	panels       map[*game.Player]*summaryPanel
	now          func() int64
}

var shared = &state{
	sessionStart: map[*game.Player]int64{},
	panels:       map[*game.Player]*summaryPanel{},
	now:          func() int64 { return time.Now().UnixMilli() },
}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// mountContent is mountSideJournalContent: resolve, mount,
// selected-tab varbit, flags, mounted emits.
func (s *state) mountContent(player *game.Player, groupID, tabIndex int) {
	content := map[string]any{"player": player, "groupId": groupID, "tabIndex": tabIndex}
	s.emit("side-journal:resolve-content", content)
	if resolved, ok := content["groupId"].(int); ok {
		groupID = resolved
	}
	send := senderOf(player)
	if send == nil {
		return
	}
	if groupID == characterSummaryID {
		s.sendPlayTime(player)
	}
	send.SendSubInterface(tabContainerUID, groupID, 1)
	send.SendVarbit(selectedTabVarbit, tabIndex)
	s.emit("journal:tab-mounted", map[string]any{
		"player": player, "groupId": groupID, "tabIndex": tabIndex,
	})
	if groupID == questListID {
		s.emit("quest:list-refresh", map[string]any{"player": player})
	}
	if groupID == achievementDiaryID {
		send.SendInterfaceFlagsRange(diaryTaskboxUID, 0, diaryCount-1, flagsOp1To2)
	}
	if groupID == characterSummaryID {
		send.SendInterfaceFlagsRange(summaryEntryListUID, rowQuests, rowAchievements, flagsOp1)
		send.SendInterfaceFlagsRange(summaryEntryListUID, rowCombatTasks, rowCombatTasks, flagsOp1To4)
		send.SendInterfaceFlagsRange(summaryEntryListUID, rowCollectionLog, rowCollectionLog, flagsOp1To2)
		send.SendInterfaceFlagsRange(summaryEntryListUID, rowPlaytime, rowPlaytime, flagsOp1)
	}
	s.emit("side-journal:mounted", map[string]any{
		"player": player, "groupId": groupID, "tabIndex": tabIndex,
	})
}

// mountRequested answers side-journal:mount.
func (s *state) mountRequested(payload any) {
	player := payloadPlayer(payload)
	groupID, groupOK := payloadInt(payload, "groupId")
	tabIndex, tabOK := payloadInt(payload, "tabIndex")
	if player == nil || !groupOK || groupID < 0 || groupID > 65535 ||
		!tabOK || tabIndex < 0 || tabIndex > 4 {
		return
	}
	s.mountContent(player, groupID, tabIndex)
	setPayloadField(payload, "mounted", true)
}

// restoreSelectedJournal remounts the selected tab.
func (s *state) restoreSelectedJournal(player *game.Player) {
	if player == nil || player.IsPlayerBot() {
		return
	}
	send := senderOf(player)
	if send == nil {
		return
	}
	tabIndex := send.GetVarbit(selectedTabVarbit)
	if groupID, ok := defaultContentByTab[tabIndex]; ok {
		s.mountContent(player, groupID, tabIndex)
	}
}

func (s *state) gameframeTabMounted(payload any) {
	group, ok := payloadInt(payload, "group")
	if ok && group == sideJournalGroup {
		s.restoreSelectedJournal(payloadPlayer(payload))
	}
}

// --- play time ---------------------------------------------------------

func attributeMillis(player *game.Player, key string) int64 {
	switch value := player.GetAttribute(key).(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		return int64(value)
	}
	return 0
}

func attributeBool(player *game.Player, key string) bool {
	value, _ := player.GetAttribute(key).(bool)
	return value
}

func (s *state) playTime(player *game.Player) int64 {
	saved := attributeMillis(player, playTimeAttribute)
	s.mu.Lock()
	start, ok := s.sessionStart[player]
	s.mu.Unlock()
	if !ok {
		return saved
	}
	elapsed := s.now() - start
	if elapsed < 0 {
		elapsed = 0
	}
	return saved + elapsed
}

func (s *state) flushPlayTime(player *game.Player) {
	s.mu.Lock()
	_, ok := s.sessionStart[player]
	s.mu.Unlock()
	if !ok {
		return
	}
	player.SetAttribute(playTimeAttribute, s.playTime(player))
	s.mu.Lock()
	s.sessionStart[player] = s.now()
	s.mu.Unlock()
}

func (s *state) sendPlayTime(player *game.Player) {
	s.flushPlayTime(player)
	if send := senderOf(player); send != nil {
		send.SendClientScript(scriptSetTime,
			game.ClientScriptInt(summaryContentsUID),
			game.ClientScriptInt(summaryEntryListUID),
			game.ClientScriptInt(int(s.playTime(player)/60000)))
	}
}

func (s *state) queryPlayTime(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	setPayloadField(payload, "milliseconds", s.playTime(player))
}

func (s *state) displayPlayTime(player *game.Player, displayed bool) {
	player.SetAttribute(playDisplayAttribute, displayed)
	if send := senderOf(player); send != nil {
		value := 0
		if displayed {
			value = 1
		}
		send.SendVarbit(displayPlaytimeVar, value)
	}
	s.sendPlayTime(player)
}

func (s *state) togglePlayTime(player *game.Player) {
	if attributeBool(player, playDisplayAttribute) {
		s.displayPlayTime(player, false)
		return
	}
	if attributeBool(player, playRemindAttribute) {
		s.displayPlayTime(player, true)
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewOptionDialogue(0, optionFunc(func(option game.DialogueOption) {
		if send := senderOf(player); send != nil {
			send.SendInterfaceRemoval()
		}
		choice := int(option)
		if choice == 2 {
			player.SetAttribute(playRemindAttribute, true)
			if send := senderOf(player); send != nil {
				send.SendVarbit(remindDisableVarbit, 1)
			}
		}
		if choice == 1 || choice == 2 {
			s.displayPlayTime(player, true)
		}
	}), "Yes", "Yes and don't ask me again", "No").SetTitle(playTimePrompt))
	player.GetDialogueManager().StartDialogues(chain)
}

func (s *state) startPlayTime(player *game.Player) {
	s.mu.Lock()
	s.sessionStart[player] = s.now()
	s.mu.Unlock()
	if send := senderOf(player); send != nil {
		displayed, remind := 0, 0
		if attributeBool(player, playDisplayAttribute) {
			displayed = 1
		}
		if attributeBool(player, playRemindAttribute) {
			remind = 1
		}
		send.SendVarbit(displayPlaytimeVar, displayed)
		send.SendVarbit(remindDisableVarbit, remind)
	}
	s.sendPlayTime(player)
}

func (s *state) stopPlayTime(player *game.Player) {
	s.flushPlayTime(player)
	s.mu.Lock()
	delete(s.sessionStart, player)
	s.mu.Unlock()
}

// --- clicks --------------------------------------------------------------

func (s *state) journalTabClicked(event *plugins.InterfaceActionClickEvent) bool {
	for tabIndex, button := range journalTabButtons {
		if event.ButtonID == button {
			s.mountContent(event.Player, defaultContentByTab[tabIndex], tabIndex)
			return true
		}
	}
	return false
}

func (s *state) journalMenuClicked(event *plugins.InterfaceActionClickEvent) bool {
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	for tabIndex, candidate := range []int{2, 3, 4} {
		if op == candidate {
			s.mountContent(event.Player, defaultContentByTab[tabIndex], tabIndex)
			return true
		}
	}
	return false
}

func (s *state) nativeSummaryClicked(event *plugins.InterfaceActionClickEvent) bool {
	switch event.Slot {
	case rowQuests:
		s.mountContent(event.Player, questListID, 1)
		return true
	case rowAchievements:
		s.mountContent(event.Player, achievementDiaryID, 2)
		return true
	case rowCollectionLog:
		s.emit("collection-log:open", map[string]any{"player": event.Player})
		return true
	case rowPlaytime:
		s.togglePlayTime(event.Player)
		return true
	case rowCombatTasks:
		s.emit("combat-achievements:open", map[string]any{"player": event.Player})
		return true
	}
	return false
}

// --- payload helpers (map or struct, as other content emits) ------------

func payloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		player, _ := m["player"].(*game.Player)
		return player
	}
	if player, ok := payload.(*game.Player); ok {
		return player
	}
	value := reflect.ValueOf(payload)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		field := value.FieldByName("Player")
		if field.IsValid() {
			player, _ := field.Interface().(*game.Player)
			return player
		}
	}
	return nil
}

func payloadInt(payload any, name string) (int, bool) {
	if m, ok := payload.(map[string]any); ok {
		for key, value := range m {
			if strings.EqualFold(key, name) {
				switch v := value.(type) {
				case int:
					return v, true
				case int64:
					return int(v), true
				case float64:
					return int(v), true
				}
				return 0, false
			}
		}
		return 0, false
	}
	value := reflect.ValueOf(payload)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return 0, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return 0, false
	}
	field := value.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if !field.IsValid() {
		return 0, false
	}
	switch field.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(field.Int()), true
	}
	return 0, false
}

func setPayloadField(payload any, name string, value any) {
	if m, ok := payload.(map[string]any); ok {
		m[name] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return
	}
	field := v.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if field.IsValid() && field.CanSet() {
		target := reflect.ValueOf(value)
		if target.Type().AssignableTo(field.Type()) {
			field.Set(target)
		} else if target.Type().ConvertibleTo(field.Type()) {
			field.Set(target.Convert(field.Type()))
		}
	}
}

// Plugin is the SideJournalDefaults entry.
var Plugin = plugins.Plugin{
	Name:        "SideJournalDefaults",
	Description: "The side journal's tabs and the custom Character Summary, with buttons that follow each player's commands.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnCustomEvent("side-journal:mount", shared.mountRequested)
		api.OnCustomEvent("gameframe:ready", func(payload any) {
			shared.restoreSelectedJournal(payloadPlayer(payload))
		})
		api.OnCustomEvent("gameframe:tab-mounted", shared.gameframeTabMounted)
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			shared.restoreSelectedJournal(payloadPlayer(payload))
		})
		api.OnCustomEvent("account:play-time", shared.queryPlayTime)
		api.PersistAttribute(playTimeAttribute, 0)
		api.PersistAttribute(playDisplayAttribute, false)
		api.PersistAttribute(playRemindAttribute, false)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) { shared.startPlayTime(event.Player) })
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) { shared.stopPlayTime(event.Player) })
		api.OnInterfaceActionButton(journalTabButtons, shared.journalTabClicked)
		api.OnInterfaceActionButton([]int{questTabIconUID}, shared.journalMenuClicked)
		api.OnInterfaceActionButton([]int{summaryEntryListUID}, shared.nativeSummaryClicked)
		// Summary.persistCombatXpChoice: keep the saved choice
		// across opt-outs without installing an invisible XP gate.
		api.PersistAttribute(combatXpLockedAttribute, false)
	},
}

func init() { plugins.Register(Plugin) }

// optionFunc adapts a function to game.DialogueOptionAction.
type optionFunc func(game.DialogueOption)

func (f optionFunc) ExecuteOption(option game.DialogueOption) { f(option) }
