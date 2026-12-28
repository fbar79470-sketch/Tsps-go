package interfaces

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/content/thieving"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// --- IgnoreList.plugin.js (12 lines) ---

// IgnoreListPlugin is the IgnoreList entry: reserved, nothing
// attached because the client does not send add/remove actions
// (upstream register is empty; kept so the plugin list and
// switches match).
var IgnoreListPlugin = plugins.Plugin{
	Name:        "IgnoreList",
	Description: "Reserved for the ignore list. Nothing is attached yet because the client does not send add or remove actions.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
	},
}

// --- Trading.plugin.js (19 lines) ---

const (
	tradeConfirmInterface   = 334
	tradeOfferInterface     = 335
	tradeInventoryInterface = 336
)

func tradingInterfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if ptr, isPtr := payload.(*game.InterfaceClosedEvent); isPtr && ptr != nil {
			event, ok = *ptr, true
		}
	}
	if !ok || event.Player == nil {
		return
	}
	// confirmScreen changes state before replacing the offer
	// interface.
	if event.InterfaceID == tradeOfferInterface &&
		event.Player.Trading().State() == game.TradeStateConfirmScreen {
		return
	}
	switch event.InterfaceID {
	case tradeOfferInterface, tradeConfirmInterface, tradeInventoryInterface:
		event.Player.Trading().CloseTrade()
	}
}

// TradingPlugin is the Trading entry.
var TradingPlugin = plugins.Plugin{
	Name:        "Trading",
	Description: "Closes a player-to-player trade when its offer, confirmation or inventory interface is closed.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("interface:closed", tradingInterfaceClosed)
	},
}

// --- CloseButtons.plugin.js (33 lines) ---

// closeButtons are CLOSE_BUTTONS with the cache ids upstream
// comments give (name resolution would need the cache at
// register time; the ids are the cache's).
var closeButtons = []int{
	(680 << 16) | 7,  // indexed_book:close_button
	(640 << 16) | 2,  // gauntlet_recipes:close
	(512 << 16) | 5,  // trailblazer_areas:close_button
	(410 << 16) | 3,  // warguild_defence:close
	(412 << 16) | 18, // warguild_dummy:close
}

// CloseButtonsPlugin is the CloseButtons entry.
var CloseButtonsPlugin = plugins.Plugin{
	Name:        "CloseButtons",
	Description: "Makes cache Close buttons that have no client script, such as the book and minigame panels, close their interface.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnInterfaceActionButton(closeButtons,
			func(e *plugins.InterfaceActionClickEvent) bool {
				if s := senderOf(e.Player); s != nil {
					s.CloseInterface(e.ButtonID >> 16)
				}
				return true
			})
	},
}

// --- LootTracker.plugin.js (59 lines) ---

const (
	lootTrackerNextKeyAttr = "loot-tracker:next-key"
	lootSourceAddScript    = 7197
	lootAddScript          = 7198
	lootNpcScript          = 7192
)

func lootNextKey(p *game.Player) int {
	key, ok := attrInt(p.GetAttribute(lootTrackerNextKeyAttr))
	if !ok {
		key = 1
	}
	p.SetAttribute(lootTrackerNextKeyAttr, key+1)
	return key
}

func lootTrackerAdd(payload any) {
	event, ok := payload.(*agility.LootTrackerAddEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	key := lootNextKey(event.Player)
	s := senderOf(event.Player)
	if s == nil {
		return
	}
	s.SendClientScript(lootSourceAddScript,
		game.ClientScriptInt(event.Source), game.ClientScriptInt(key),
		game.ClientScriptInt(event.Category), game.ClientScriptInt(-1))
	for _, item := range event.Items {
		if item[1] > 0 {
			s.SendClientScript(lootAddScript,
				game.ClientScriptInt(event.Source), game.ClientScriptInt(key),
				game.ClientScriptInt(item[0]), game.ClientScriptInt(item[1]))
		}
	}
}

func lootTrackerAddNpc(payload any) {
	event, ok := payload.(*thieving.LootTrackerAddRequest)
	if !ok || event == nil || event.Player == nil {
		return
	}
	found := [][2]int{}
	for _, item := range event.Items {
		if item[0] >= 0 && item[1] > 0 {
			found = append(found, item)
		}
	}
	if len(found) == 0 {
		return
	}
	key := lootNextKey(event.Player)
	s := senderOf(event.Player)
	if s == nil {
		return
	}
	for _, item := range found {
		s.SendClientScript(lootNpcScript,
			game.ClientScriptInt(event.NpcID), game.ClientScriptInt(key),
			game.ClientScriptInt(item[0]), game.ClientScriptInt(item[1]))
	}
}

// LootTrackerPlugin is the LootTracker entry (upstream carries
// no description).
var LootTrackerPlugin = plugins.Plugin{
	Name: "LootTracker",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(lootTrackerNextKeyAttr, 1)
		api.OnCustomEvent("loot-tracker:add", lootTrackerAdd)
		api.OnCustomEvent("loot-tracker:add-npc", lootTrackerAddNpc)
	},
}

// --- Notifications.plugin.js (99 lines) ---

const (
	notificationsUID     = (161 << 16) | 13
	notificationDisplay  = 660
	notificationOverlay  = 1
	notificationInit     = 3343
	notificationShown    = 13
	notificationGapTicks = 2
)

// NotificationRequest is the notification:show payload
// {player, title, text, colour?, jingle?, follow?}. Colour -1
// (the zero value here must be set explicitly; see
// ShowNotification) is the default title colour.
type NotificationRequest struct {
	Player *game.Player
	Title  string
	Text   string
	// Colour is the title RGB; HasColour distinguishes an
	// absent colour (default -1) from 0.
	Colour    int
	HasColour bool
	// JingleID/JingleLength: the jingle to play as the popup
	// opens; HasJingle gates it.
	JingleID     int
	JingleLength int
	HasJingle    bool
	// Follow: queued behind another popup, takes over the
	// same banner without closing it in between.
	Follow bool
}

type notifyQueue struct {
	waiting []*NotificationRequest
	showing bool
}

// ShowNotification queues a popup (the notification:show emit
// for Go content).
func (s *state) ShowNotification(request *NotificationRequest) {
	if request == nil || request.Player == nil {
		return
	}
	popup := *request
	if !popup.HasColour {
		popup.Colour = -1
	}
	s.mu.Lock()
	queue := s.notifyQueues[popup.Player]
	if queue == nil {
		queue = &notifyQueue{}
		s.notifyQueues[popup.Player] = queue
	}
	queue.waiting = append(queue.waiting, &popup)
	s.mu.Unlock()
	s.showNextNotification(popup.Player)
}

func (s *state) later(ticks int, action func()) {
	api := s.pluginAPI()
	if api == nil {
		return
	}
	if tm := api.GetTaskManager(); tm != nil {
		tm.Schedule(game.NewTask(ticks, func(int64) bool {
			action()
			return true
		}))
	}
}

func (s *state) showNextNotification(p *game.Player) {
	s.mu.Lock()
	queue := s.notifyQueues[p]
	if queue == nil || queue.showing || len(queue.waiting) == 0 {
		s.mu.Unlock()
		return
	}
	next := queue.waiting[0]
	queue.waiting = queue.waiting[1:]
	queue.showing = true
	s.mu.Unlock()
	if sender := senderOf(p); sender != nil {
		sender.SendSubInterface(notificationsUID, notificationDisplay, notificationOverlay)
	}
	s.displayNotification(p, queue, next)
}

func (s *state) displayNotification(p *game.Player, queue *notifyQueue, popup *NotificationRequest) {
	sender := senderOf(p)
	if sender != nil {
		sender.SendClientScript(notificationInit,
			game.ClientScriptString(popup.Title),
			game.ClientScriptString(popup.Text),
			game.ClientScriptInt(popup.Colour))
		if popup.HasJingle {
			sender.SendJingle(popup.JingleID, popup.JingleLength)
		}
	}
	s.later(notificationShown, func() {
		if !p.IsRegistered() {
			return
		}
		s.mu.Lock()
		follow := len(queue.waiting) > 0 && queue.waiting[0].Follow
		var next *NotificationRequest
		if follow {
			next = queue.waiting[0]
			queue.waiting = queue.waiting[1:]
		}
		s.mu.Unlock()
		if follow {
			s.displayNotification(p, queue, next)
			return
		}
		if sender != nil {
			sender.CloseSubInterface(notificationsUID)
		}
		s.later(notificationGapTicks, func() {
			s.mu.Lock()
			queue.showing = false
			s.mu.Unlock()
			if p.IsRegistered() {
				s.showNextNotification(p)
			}
		})
	})
}

func notificationShow(payload any) {
	switch request := payload.(type) {
	case *NotificationRequest:
		shared.ShowNotification(request)
	case map[string]any:
		p, _ := request["player"].(*game.Player)
		title, ok := request["title"].(string)
		if p == nil || !ok {
			return
		}
		text, _ := request["text"].(string)
		popup := &NotificationRequest{Player: p, Title: title, Text: text}
		if colour, ok := attrInt(request["colour"]); ok {
			popup.Colour, popup.HasColour = colour, true
		}
		if jingle, ok := request["jingle"].(map[string]any); ok {
			if id, ok := attrInt(jingle["id"]); ok {
				popup.JingleID, popup.HasJingle = id, true
				popup.JingleLength, _ = attrInt(jingle["length"])
			}
		}
		popup.Follow, _ = request["follow"].(bool)
		shared.ShowNotification(popup)
	}
}

// NotificationsPlugin is the Notifications entry.
var NotificationsPlugin = plugins.Plugin{
	Name:        "Notifications",
	Description: "Shows the pop-up banner at the top of the screen for collection log and Combat Achievements, queuing them one at a time.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("notification:show", notificationShow)
	},
}

// --- ScreenHighlight.plugin.js (147 lines) ---

const (
	highlightGroup       = 664
	highlightContinue    = 31
	highlightPrevious    = 32
	highlightPauseButton = 9
	highlightButtonSlot  = 9
	highlightFlagOp1     = 1 << 1
	highlightFlagPause   = 1 << 0
	highlightOverlay     = 1
	highlightScriptStart = 3408
	highlightScriptHide  = 3412
	highlightHintVarbit  = 10307
	highlightStepVarbit  = 10308
	highlightMaxVarbit   = 10309
)

// HighlightStep is one walkthrough step: the focus script and
// the text script with their arguments ("group:child" strings
// and booleans convert as upstream argument() does).
type HighlightStep struct {
	FocusScript int
	FocusArgs   []any
	TextScript  int
	Text        string
	Final       bool
	Extra       []any
}

// HighlightRequest is the screen-highlight:show payload
// {player, key, host, hint, colour, steps}.
type HighlightRequest struct {
	Player *game.Player
	Key    string
	Host   int
	Hint   int
	Colour int
	Steps  []HighlightStep
}

type highlightState struct {
	key    string
	host   int
	colour int
	steps  []HighlightStep
	step   int
}

func highlightArg(value any) game.ClientScriptArg {
	switch v := value.(type) {
	case bool:
		return game.ClientScriptInt(boolInt(v))
	case string:
		var group, child int
		if _, err := fmt.Sscanf(v, "%d:%d", &group, &child); err == nil &&
			strings.Count(v, ":") == 1 {
			return game.ClientScriptInt((group << 16) | child)
		}
		return game.ClientScriptString(v)
	case int:
		return game.ClientScriptInt(v)
	case int64:
		return game.ClientScriptInt(int(v))
	case float64:
		return game.ClientScriptInt(int(v))
	}
	return game.ClientScriptInt(0)
}

func highlightArgs(values []any) []game.ClientScriptArg {
	args := make([]game.ClientScriptArg, len(values))
	for i, value := range values {
		args[i] = highlightArg(value)
	}
	return args
}

func renderHighlight(p *game.Player, active *highlightState) {
	step := active.steps[active.step]
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendVarbit(highlightStepVarbit, active.step)
	focus := append([]game.ClientScriptArg{game.ClientScriptInt(active.host)},
		highlightArgs(step.FocusArgs)...)
	s.SendClientScript(step.FocusScript, focus...)
	text := []game.ClientScriptArg{
		game.ClientScriptString(step.Text),
		game.ClientScriptInt(active.colour),
		game.ClientScriptInt(boolInt(step.Final)),
		game.ClientScriptInt(0),
		game.ClientScriptInt(active.host),
	}
	text = append(text, highlightArgs(step.Extra)...)
	s.SendClientScript(step.TextScript, text...)
}

func (s *state) closeHighlight(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	active := s.highlightActive[p]
	delete(s.highlightActive, p)
	s.mu.Unlock()
	if active == nil {
		return
	}
	if sender := senderOf(p); sender != nil {
		sender.CloseSubInterface(active.host)
		sender.SendClientScript(highlightScriptHide, game.ClientScriptInt(active.host))
	}
}

func (s *state) showHighlight(request *HighlightRequest) {
	if request == nil || request.Player == nil || len(request.Steps) == 0 {
		return
	}
	p := request.Player
	s.mu.Lock()
	_, active := s.highlightActive[p]
	s.mu.Unlock()
	if active {
		s.closeHighlight(p)
	}
	state := &highlightState{
		key: request.Key, host: request.Host,
		colour: request.Colour, steps: request.Steps,
	}
	s.mu.Lock()
	s.highlightActive[p] = state
	s.mu.Unlock()
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sender.SendSubInterface(state.host, highlightGroup, highlightOverlay)
	sender.SendInterfaceFlagsRange((highlightGroup<<16)|highlightContinue,
		highlightButtonSlot, highlightButtonSlot, highlightFlagOp1)
	sender.SendInterfaceFlagsRange((highlightGroup<<16)|highlightPrevious,
		highlightButtonSlot, highlightButtonSlot, highlightFlagOp1)
	sender.SendInterfaceFlagsRange((highlightGroup<<16)|highlightPauseButton,
		-1, -1, highlightFlagPause)
	sender.SendVarbit(highlightHintVarbit, request.Hint)
	sender.SendVarbit(highlightMaxVarbit, len(request.Steps))
	sender.SendClientScript(highlightScriptStart, game.ClientScriptInt(state.host))
	renderHighlight(p, state)
}

func (s *state) nextHighlight(p *game.Player, slot int) bool {
	s.mu.Lock()
	active := s.highlightActive[p]
	s.mu.Unlock()
	if active == nil || slot != highlightButtonSlot {
		return false
	}
	if active.step+1 < len(active.steps) {
		active.step++
		renderHighlight(p, active)
		return true
	}
	sendVarbit(p, highlightStepVarbit, len(active.steps))
	key := active.key
	s.closeHighlight(p)
	s.emit("screen-highlight:finished", map[string]any{"player": p, "key": key})
	return true
}

func (s *state) previousHighlight(p *game.Player, slot int) bool {
	s.mu.Lock()
	active := s.highlightActive[p]
	s.mu.Unlock()
	if active == nil || slot != highlightButtonSlot {
		return false
	}
	if active.step > 0 {
		active.step--
		renderHighlight(p, active)
	}
	return true
}

// ScreenHighlightPlugin is the ScreenHighlight entry.
var ScreenHighlightPlugin = plugins.Plugin{
	Name:        "ScreenHighlight",
	Description: "Step-by-step highlight walkthrough overlay with text and Continue button that other content, such as the league tutorial, can trigger.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("screen-highlight:show", func(payload any) {
			if request, ok := payload.(*HighlightRequest); ok {
				shared.showHighlight(request)
			}
		})
		api.OnCustomEvent("screen-highlight:close", func(payload any) {
			shared.closeHighlight(playerOf(payload))
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			event, ok := payload.(game.InterfaceClosedEvent)
			if !ok || event.Player == nil {
				return
			}
			shared.mu.Lock()
			if active := shared.highlightActive[event.Player]; active != nil &&
				active.host>>16 == event.InterfaceID {
				delete(shared.highlightActive, event.Player)
			}
			shared.mu.Unlock()
		})
		slotOf := func(e *plugins.InterfaceActionClickEvent) int {
			if e.HasSlot {
				return e.Slot
			}
			return -1
		}
		api.OnInterfaceActionButton([]int{(highlightGroup << 16) | highlightContinue},
			func(e *plugins.InterfaceActionClickEvent) bool {
				return shared.nextHighlight(e.Player, slotOf(e))
			})
		api.OnInterfaceActionButton([]int{(highlightGroup << 16) | highlightPrevious},
			func(e *plugins.InterfaceActionClickEvent) bool {
				return shared.previousHighlight(e.Player, slotOf(e))
			})
		// The pause button's resume (the last step's Finish)
		// counts as the Continue.
		api.OnInterfaceActionButton([]int{(highlightGroup << 16) | highlightPauseButton},
			func(e *plugins.InterfaceActionClickEvent) bool {
				shared.mu.Lock()
				active := shared.highlightActive[e.Player]
				shared.mu.Unlock()
				if active == nil || active.step+1 < len(active.steps) {
					return false
				}
				return shared.nextHighlight(e.Player, highlightButtonSlot)
			})
	},
}

// --- SkillGuide.plugin.js (141 lines) ---

const (
	statsGroup         = 320
	guideGroup         = 860
	guideFloaterUID    = (161 << 16) | 18
	guideOverlay       = 1
	viewGuideOp        = 2
	guideClose         = 4
	guideTabs          = 7
	guideQuestLink     = 17
	guideSkillLink     = 18
	guideList          = 21
	guideTabSlots      = 200
	guideOp1           = 1 << 1
	guideV2InitScript  = 1902
	oldGuideGroup      = 214
	oldGuideClose      = 30
	oldGuideIcons      = 32
	oldGuideInitScript = 9340
	newStyleGuideVarb  = 15321
)

// guideSkillByStat is GUIDE_SKILL_BY_STAT: Skills tab
// component -> the guide's number for that skill.
var guideSkillByStat = map[int]int{
	1: 1, 2: 2, 3: 5, 4: 3, 5: 7, 6: 4, 7: 12, 8: 22,
	9: 6, 10: 8, 11: 9, 12: 10, 13: 11, 14: 19, 15: 20, 16: 23,
	17: 13, 18: 14, 19: 15, 20: 16, 21: 17, 22: 18, 23: 21, 24: 24,
}

func openSkillGuide(p *game.Player, guideSkill int) {
	s := senderOf(p)
	if s == nil {
		return
	}
	if getVarbit(p, newStyleGuideVarb) == 0 {
		s.SendSubInterface(guideFloaterUID, oldGuideGroup, guideOverlay)
		s.SendClientScript(oldGuideInitScript,
			game.ClientScriptInt(guideSkill), game.ClientScriptInt(0),
			game.ClientScriptInt(0), game.ClientScriptInt(0))
		s.SendInterfaceFlagsRange((oldGuideGroup<<16)|oldGuideIcons, -1, -1, 0)
		return
	}
	s.SendSubInterface(guideFloaterUID, guideGroup, guideOverlay)
	s.SendInterfaceFlagsRange((guideGroup<<16)|guideList, -1, -1, 0)
	s.SendInterfaceFlagsRange((guideGroup<<16)|guideTabs, 0, guideTabSlots, guideOp1)
	s.SendClientScript(guideV2InitScript,
		game.ClientScriptInt(guideSkill), game.ClientScriptInt(0),
		game.ClientScriptInt(0), game.ClientScriptInt(0))
}

// readTriggerInt decodes if_triggeroplocal arguments: ints as
// zigzag varints; the first int, or false.
func readTriggerInt(argsData []byte) (int, bool) {
	if len(argsData) == 0 {
		return 0, false
	}
	value, shift := 0, uint(0)
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			return (value >> 1) ^ -(value & 1), true
		}
		shift += 7
	}
	return 0, false
}

func (s *state) skillGuideClick(e *plugins.InterfaceActionClickEvent) {
	groupID, childID := e.GroupID, e.ChildID
	if !e.HasGroupID {
		groupID = e.ButtonID >> 16
	}
	if !e.HasChildID {
		childID = e.ButtonID & 0xffff
	}
	switch {
	case groupID == statsGroup:
		guideSkill, ok := guideSkillByStat[childID]
		op := e.Action
		if e.HasOpID {
			op = e.OpID
		}
		if !ok || op != viewGuideOp {
			return
		}
		e.Handled = true
		offer := map[string]any{"player": e.Player, "childId": childID, "handled": false}
		s.emit("skills:stat-clicked", offer)
		if offer["handled"] != true {
			openSkillGuide(e.Player, guideSkill)
		}
	case groupID == guideGroup && childID == guideClose:
		e.Handled = true
		if sender := senderOf(e.Player); sender != nil {
			sender.CloseInterface(guideGroup)
		}
	case groupID == oldGuideGroup && childID == oldGuideClose:
		e.Handled = true
		if sender := senderOf(e.Player); sender != nil {
			sender.CloseInterface(oldGuideGroup)
		}
	case groupID == guideGroup && childID == guideSkillLink:
		if !e.ScriptTrigger {
			return
		}
		guideSkill, ok := readTriggerInt(e.ArgsData)
		if !ok {
			return
		}
		known := false
		for _, skill := range guideSkillByStat {
			if skill == guideSkill {
				known = true
			}
		}
		if !known {
			return
		}
		e.Handled = true
		openSkillGuide(e.Player, guideSkill)
	case groupID == guideGroup && childID == guideQuestLink:
		if !e.ScriptTrigger {
			return
		}
		questID, ok := readTriggerInt(e.ArgsData)
		if !ok || !quests.HasQuestJournal(questID) {
			return
		}
		e.Handled = true
		if sender := senderOf(e.Player); sender != nil {
			sender.CloseInterface(guideGroup)
		}
		quests.OpenQuestJournal(e.Player, questID)
	}
}

// SkillGuidePlugin is the SkillGuide entry.
var SkillGuidePlugin = plugins.Plugin{
	Name:        "SkillGuide",
	Description: "Opens the skill guide (new or old style, as All Settings chooses) when you pick View guide on a Skills tab stat, and opens a quest's journal from the Quest XP tab.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnInterfaceActionClick(shared.skillGuideClick)
	},
}

// --- ValueWarnings.plugin.js (142 lines) ---

const (
	lootOnVarbit           = 5399
	lootValueVarbit        = 5400
	lootUntradeablesVarbit = 5402
	dropWarningOnVarbit    = 5411
	dropWarningValueVarbit = 5412
	dropWarningName        = "value"
	alchValueVarbit        = 6091
	alchUntradeablesVarbit = 6092
	untradeableLootSetting = 40
	untradeableLootLocked  = "You must have loot drop notifications turned on to change this setting."
	lootColour             = "ef1020"
	valuableText           = "<col=7f0000>valuable</col>"
)

var valueWarningPrompts = map[int]struct {
	prompt string
	max    int
}{
	39:  {"Set value threshold for loot notifications:", 500000000},
	43:  {"Set value threshold for drop item warnings:", 500000000},
	249: {"Set the number of cannonballs for the low ammo notification:", 63},
	449: {"Set value threshold for birdhouse seed warnings:", 2147483647},
}

func (s *state) valueWarningSettingClicked(p *game.Player, settingID int, _ bool) bool {
	if settingID == untradeableLootSetting && getVarbit(p, lootOnVarbit) == 0 {
		p.SendMessage(untradeableLootLocked)
		return true
	}
	row, ok := valueWarningPrompts[settingID]
	if !ok {
		return false
	}
	s.promptSetting(p, settingID, row.prompt, row.max)
	return true
}

func valueDropWarning(payload any) {
	request, ok := payload.(*game.DropWarningRequest)
	if !ok || request == nil || request.Player == nil || request.Warned {
		return
	}
	for _, answered := range request.Answered {
		if answered == dropWarningName {
			return
		}
	}
	p := request.Player
	if getVarbit(p, dropWarningOnVarbit) == 0 {
		return
	}
	value := itemValue(p, request.Item.ID(), request.Item.Amount())
	if !reaches(value, getVarbit(p, dropWarningValueVarbit)) {
		return
	}
	request.Warned = true
	confirmWarning(p, request.Item.ID(),
		"The item you are trying to put down is considered<br>"+valuableText+". Are you absolutely sure you want to do that?",
		p.ItemName(request.Item.ID())+": Really put it down?",
		"Put it down.", "No, don't put it down.",
		func() {
			if request.Proceed != nil {
				request.Proceed(dropWarningName)
			}
		})
}

func valueAlchemyWarning(payload any) {
	request, ok := payload.(*listeners.AlchemyWarningEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	p := request.Player
	if !tradeable(p, request.ItemID) {
		if getVarbit(p, alchUntradeablesVarbit) == 0 {
			request.Text = ""
		}
		return
	}
	if reaches(itemValue(p, request.ItemID, 1), getVarbit(p, alchValueVarbit)) {
		request.Text = "That item is considered " + valuableText + "."
	}
}

// lootLine is ValueWarnings.lootLine.
func lootLine(p *game.Player, itemID, amount, threshold int, untradeables bool) string {
	if itemID <= 0 || amount <= 0 {
		return ""
	}
	name := p.ItemName(itemID)
	if name == "" {
		return ""
	}
	counted := name
	if amount > 1 {
		counted = fmt.Sprintf("%s x %s", formatThousands(amount), name)
	}
	if !tradeable(p, itemID) {
		if !untradeables {
			return ""
		}
		return "<col=" + lootColour + ">Untradeable drop: " + counted + "</col>"
	}
	value := itemValue(p, itemID, amount)
	if !reaches(value, threshold) {
		return ""
	}
	return fmt.Sprintf("<col=%s>Valuable drop: %s (%s coins)</col>",
		lootColour, counted, formatThousands(value))
}

// formatThousands is toLocaleString("en-GB") for integers.
func formatThousands(n int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits := fmt.Sprintf("%d", n)
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	return sign + strings.Join(parts, ",")
}

func notifyLoot(p *game.Player, drops []npcdrops.Drop) {
	if p == nil || getVarbit(p, lootOnVarbit) == 0 {
		return
	}
	threshold := getVarbit(p, lootValueVarbit)
	untradeables := getVarbit(p, lootUntradeablesVarbit) == 1
	for _, drop := range drops {
		if line := lootLine(p, drop.ItemID, drop.Amount, threshold, untradeables); line != "" {
			p.SendMessage(line)
		}
	}
}

// ValueWarningsPlugin is the ValueWarnings entry.
var ValueWarningsPlugin = plugins.Plugin{
	Name:        "ValueWarnings",
	Description: "All Settings value warnings (drop, Alchemy) and loot drop notifications, and their thresholds.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("settings:setting-clicked",
			settingClicked(shared.valueWarningSettingClicked))
		api.OnCustomEvent("item:drop-warning", valueDropWarning)
		api.OnCustomEvent("magic:alchemy-warning", valueAlchemyWarning)
		// An NPC's drop, read once the roll's other handlers
		// have edited it (TS queueMicrotask; Go handlers run
		// in registration order, so deferring to the next
		// tick would delay the line — the roll slice is read
		// back by the emitter after the emit, and this
		// handler is registered after npcdrops' own, so
		// reading it here sees the edited drops).
		api.OnCustomEvent("npc-drops:roll", func(payload any) {
			if event, ok := payload.(*npcdrops.RollEvent); ok && event != nil {
				notifyLoot(event.Killer, event.Drops)
			}
		})
		api.OnCustomEvent("drops:received", func(payload any) {
			if event, ok := payload.(map[string]any); ok {
				p, _ := event["player"].(*game.Player)
				drops, _ := event["drops"].([]npcdrops.Drop)
				notifyLoot(p, drops)
			}
		})
	},
}
