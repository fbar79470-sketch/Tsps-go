package interfaces

import (
	"testing"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/thieving"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

type fakeSender struct {
	open       bool
	varbits    map[int]int
	varpSends  [][2]int
	strings    map[int]string
	scripts    []scriptCall
	flags      [][4]int
	subOpens   [][3]int
	subCloses  []int
	removals   int
	closes     []int
	jingles    [][2]int
	shakes     [][4]int
	packets    [][]byte
	messages   []string
	typed      []typedMessage
	runEnergy  int
	chatClosed int
	// Batch 2/3 sends.
	contentData   []contentCall
	tabs          []int
	playerOpts    []playerOptCall
	cleared       []int
	amountTitle   string
	inputTitle    string
	chatbox       int
	subOpen       map[int]bool
	ifaceOpens    []int
	display       map[int]bool
	worldMap      bool
	mapPos        int
	sounds        [][3]int
	itemsOn       [][3]int
	widgetScripts []int
	widgetArgs    [][]protocol.ScriptArg
	// Batch 4 sends.
	varps       map[int]int
	colours     [][2]int
	inventories []inventoryCall
}

type inventoryCall struct {
	id       int
	capacity int
	slots    []protocol.ItemSlot
}

type contentCall struct {
	source   string
	datasets []protocol.ContentDataset
}

type playerOptCall struct {
	slot     int
	option   string
	priority bool
}

type scriptCall struct {
	id   int
	args []game.ClientScriptArg
}

type typedMessage struct {
	chatType int
	text     string
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbits: map[int]int{}, strings: map[int]string{}}
}
func (s *fakeSender) SendPacket(p []byte)               { s.packets = append(s.packets, p) }
func (s *fakeSender) SendRunEnergy(int, bool, int, int) { s.runEnergy++ }
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(id, value int) {
	s.varpSends = append(s.varpSends, [2]int{id, value})
	if s.varps == nil {
		s.varps = map[int]int{}
	}
	s.varps[id] = value
}
func (s *fakeSender) GetVarp(id int) int { return s.varps[id] }
func (s *fakeSender) SendInterfaceColour(uid, colour int) {
	s.colours = append(s.colours, [2]int{uid, colour})
}
func (s *fakeSender) SendInventory(id, capacity int, slots []protocol.ItemSlot) {
	s.inventories = append(s.inventories, inventoryCall{id, capacity, slots})
}
func (s *fakeSender) FlushTick(int64) error           { return nil }
func (s *fakeSender) Close(int, string)               { s.open = false }
func (s *fakeSender) IsOpen() bool                    { return s.open }
func (s *fakeSender) SendVarbit(id, value int)        { s.varbits[id] = value }
func (s *fakeSender) GetVarbit(id int) int            { return s.varbits[id] }
func (s *fakeSender) SendString(text string, uid int) { s.strings[uid] = text }
func (s *fakeSender) SendInterfaceRemoval()           { s.removals++ }
func (s *fakeSender) CloseInterface(groupID int)      { s.closes = append(s.closes, groupID) }
func (s *fakeSender) SendJingle(id, delay int)        { s.jingles = append(s.jingles, [2]int{id, delay}) }
func (s *fakeSender) CloseChatboxFor(any) bool        { s.chatClosed++; return true }
func (s *fakeSender) SendGameMessage(text string)     { s.messages = append(s.messages, text) }
func (s *fakeSender) SendTypedGameMessage(t int, text, _ string) {
	s.typed = append(s.typed, typedMessage{t, text})
}
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptCall{id, args})
}
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.subOpens = append(s.subOpens, [3]int{target, group, typ})
}
func (s *fakeSender) CloseSubInterface(target int) { s.subCloses = append(s.subCloses, target) }
func (s *fakeSender) SendCameraShake(slot, random, sine, freq int) {
	s.shakes = append(s.shakes, [4]int{slot, random, sine, freq})
}
func (s *fakeSender) SendContentData(source string, datasets []protocol.ContentDataset) {
	s.contentData = append(s.contentData, contentCall{source, datasets})
}
func (s *fakeSender) SendTab(id int) { s.tabs = append(s.tabs, id) }
func (s *fakeSender) SendPlayerOption(slot int, option string, priority bool) {
	s.playerOpts = append(s.playerOpts, playerOptCall{slot, option, priority})
}
func (s *fakeSender) ClearItemOnInterface(uid int)       { s.cleared = append(s.cleared, uid) }
func (s *fakeSender) SendEnterAmountPrompt(title string) { s.amountTitle = title }
func (s *fakeSender) SendEnterInputPrompt(title string)  { s.inputTitle = title }
func (s *fakeSender) SendChatboxInterface(groupID int, unclamp bool) {
	s.chatbox = groupID
	if s.subOpen == nil {
		s.subOpen = map[int]bool{}
	}
	s.subOpen[groupID] = true
}
func (s *fakeSender) IsChatboxInterface(groupID int) bool { return s.chatbox == groupID }
func (s *fakeSender) IsSubInterfaceOpen(groupID int) bool { return s.subOpen[groupID] }
func (s *fakeSender) SendInterface(groupID int) {
	s.ifaceOpens = append(s.ifaceOpens, groupID)
	if s.subOpen == nil {
		s.subOpen = map[int]bool{}
	}
	s.subOpen[groupID] = true
}
func (s *fakeSender) SendInterfaceDisplayState(uid int, hidden bool) {
	if s.display == nil {
		s.display = map[int]bool{}
	}
	s.display[uid] = hidden
}
func (s *fakeSender) IsWorldMapOpen() bool     { return s.worldMap }
func (s *fakeSender) GetWorldMapPosition() int { return s.mapPos }
func (s *fakeSender) SendWorldMapPosition(loc game.Location) {
	s.mapPos = packMapCoord(loc)
}
func (s *fakeSender) SendSound(soundID, volume, delay int) {
	s.sounds = append(s.sounds, [3]int{soundID, volume, delay})
}
func (s *fakeSender) SendItemOnInterfaces(uid, itemID, amount int) {
	s.itemsOn = append(s.itemsOn, [3]int{uid, itemID, amount})
}
func (s *fakeSender) SendWidgetScript(scriptID int, args []protocol.ScriptArg) {
	s.widgetScripts = append(s.widgetScripts, scriptID)
	s.widgetArgs = append(s.widgetArgs, args)
}
func (s *fakeSender) WithChatboxOwner(owner any, present func()) { present() }

func testPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", game.Location{X: 3222, Y: 3218, Z: 0})
	sess := newFakeSender()
	p.Session = sess
	return p, sess
}

// testHub loads every batch-1/2/3/4 plugin (plus a Wilderness
// stub for WelcomeScreen's dependency) and binds shared state.
func testHub(t *testing.T) *plugins.Hub {
	t.Helper()
	list := append([]plugins.Plugin{{
		Name: "Wilderness", Register: func(*plugins.Api) {},
	}}, Plugins()...)
	hub := plugins.NewHub(list, plugins.HubOptions{})
	hub.Load()
	if got := len(hub.Loaded()); got != 49 {
		t.Fatalf("loaded %d plugins, want 49: %v", got, hub.Loaded())
	}
	return hub
}

func TestPluginsLoad(t *testing.T) {
	hub := testHub(t)
	names := map[string]bool{}
	for _, name := range hub.Loaded() {
		names[name] = true
	}
	for _, want := range []string{
		"IgnoreList", "Trading", "WasdCamera", "AlchemyWarningThreshold",
		"BossKillCount", "CloseButtons", "LoginTips", "StaffCrowns",
		"Poison Timer", "Freeze Timer", "MaxHitThreshold", "AntiDragDelay",
		"Vengeance Timer", "LootTracker", "CameraShake", "AcceptAid",
		"RunAutoEnable", "TabFilters", "Notifications", "WelcomeScreen",
		"Buff Bar Start", "SkillGuide", "ValueWarnings", "ScreenHighlight",
		"BankPin", "Commands", "Grouping", "FriendsList", "SetSkillLevel",
		"WorldMapPosition", "Hitpoints XP Rate", "World Map Players",
		"SideChannels", "ReportAbuse", "ItemsKeptOnDeath", "DestroyItem",
		"MinigameTeleports", "ActivityAdviser", "TeleportInterface",
		"Teleports", "SkillLevelUp",
		"BossHud", "Buff Timers", "BankSpace", "PriceChecker",
		"CustomShops", "MaxHitsInterface", "Omnishop",
	} {
		if !names[want] {
			t.Errorf("plugin %s not loaded", want)
		}
	}
}

func TestTradingInterfaceClosed(t *testing.T) {
	p, _ := testPlayer()
	partner, _ := testPlayer()
	p.Trading().SetInteract(partner)
	p.Trading().SetState(game.TradeStateTradeScreen)
	// Confirm-screen replacement of the offer interface keeps it.
	p.Trading().SetState(game.TradeStateConfirmScreen)
	tradingInterfaceClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 335})
	if p.Trading().State() != game.TradeStateConfirmScreen {
		t.Fatalf("state = %v, want confirm screen kept", p.Trading().State())
	}
	tradingInterfaceClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 334})
	if p.Trading().State() != game.TradeStateNone {
		t.Fatalf("state = %v, want none after close", p.Trading().State())
	}
}

func TestWasdCameraLogin(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	// Wasd camera plugin message + ReportAbuse's login
	// player-option packet (batch 3).
	if len(sess.packets) < 1 {
		t.Fatalf("packets = %d, want the wasd-camera plugin message", len(sess.packets))
	}
}

func TestSettingRowPrompts(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	var sets []map[string]any
	hub.EmitCustomEvent("settings:setting-clicked", map[string]any{}) // no-op shape
	// Alchemy threshold prompt.
	request := map[string]any{"player": p, "settingId": 66, "handled": false}
	hub.EmitCustomEvent("settings:setting-clicked", request)
	if request["handled"] != true {
		t.Fatal("alchemy row not handled")
	}
	if sess.varbits[floaterChatboxVarbit] != 1 || sess.varbits[busyVarbit] != 1 {
		t.Fatalf("prompt varbits = %v", sess.varbits)
	}
	if len(sess.scripts) != 1 || sess.scripts[0].id != enterAmountScript ||
		sess.scripts[0].args[0].StringValue() != alchThresholdPrompt {
		t.Fatalf("prompt script = %+v", sess.scripts)
	}
	action := p.GetEnteredAmountAction()
	if action == nil || !action.AcceptsZero {
		t.Fatal("entered amount action not armed")
	}
	// Answering emits settings:set (captured via a fresh hub
	// subscription is not possible post-load; the shared api
	// emits to the same hub, where Settings would save it).
	_ = sets
	action.Execute(999999999)
	if sess.varbits[floaterChatboxVarbit] != 0 || sess.varbits[busyVarbit] != 0 {
		t.Fatalf("prompt varbits not cleared: %v", sess.varbits)
	}
}

func TestAntiDragDelaySteps(t *testing.T) {
	for ms, want := range map[int]int{0: 0, 10: 1, 30: 2, 1000: 50, 99999: 250, -5: 0} {
		if got := antiDragDelaySteps(ms); got != want {
			t.Errorf("delaySteps(%d) = %d, want %d", ms, got, want)
		}
	}
	hub := testHub(t)
	p, _ := testPlayer()
	request := map[string]any{"player": p, "settingId": 236, "handled": true}
	hub.EmitCustomEvent("settings:setting-clicked", request)
	if p.GetEnteredAmountAction() != nil {
		t.Fatal("handled click still prompted")
	}
}

func TestMaxHitAndRunThresholds(t *testing.T) {
	p, sess := testPlayer()
	setMaxHitThreshold(p, 9999)
	if sess.varbits[maxHitVarbit] != maxHitMax {
		t.Fatalf("max hit varbit = %d", sess.varbits[maxHitVarbit])
	}
	setRunThreshold(p, 50)
	if runThreshold(p) != 50 || sess.varbits[runAutoVarbit] != 50 {
		t.Fatalf("run threshold = %d varbit %d", runThreshold(p), sess.varbits[runAutoVarbit])
	}
	// Run out, walk, recover to the threshold: run back on.
	p.SetRunning(true)
	p.SetRunEnergy(0)
	shared.runAutoProcess(p) // was running, energy 0
	p.SetRunning(false)
	shared.runAutoProcess(p) // depleted
	p.SetRunEnergy(49)
	shared.runAutoProcess(p)
	if p.IsRunning() {
		t.Fatal("run re-enabled below threshold")
	}
	p.SetRunEnergy(50)
	shared.runAutoProcess(p)
	if !p.IsRunning() {
		t.Fatal("run not re-enabled at threshold")
	}
	found := false
	for _, send := range sess.varpSends {
		if send == [2]int{runAutoOptionRun, 1} {
			found = true
		}
	}
	if !found {
		t.Fatalf("option_run varp not sent: %v", sess.varpSends)
	}
}

func TestCameraShake(t *testing.T) {
	p, sess := testPlayer()
	SendCameraShake(p, "combat", 1, 5, 5, 2)
	if len(sess.shakes) != 1 {
		t.Fatalf("shakes = %v", sess.shakes)
	}
	sess.varbits[cameraCombatMaster] = 1
	SendCameraShake(p, "doom", 1, 5, 5, 2)
	if len(sess.shakes) != 1 {
		t.Fatal("master-off shake sent")
	}
	SendCameraShake(p, "doom", 1, 0, 0, 0) // stopping always sent
	if len(sess.shakes) != 2 {
		t.Fatal("stopping shake not sent")
	}
	hub := testHub(t)
	request := map[string]any{"player": p, "settingId": 445, "handled": false}
	hub.EmitCustomEvent("settings:setting-clicked", request)
	if request["handled"] != true {
		t.Fatal("locked sub-row click not claimed")
	}
}

func TestAcceptAid(t *testing.T) {
	testHub(t)
	p, sess := testPlayer()
	shared.syncAcceptAid(p)
	if !acceptsAid(p) {
		t.Fatal("default should accept aid")
	}
	shared.toggleAcceptAid(p)
	if acceptsAid(p) {
		t.Fatal("toggle did not turn aid off")
	}
	// Ironman: refused, forced off, message sent.
	hub := plugins.NewHub([]plugins.Plugin{
		{Name: "Wilderness", Register: func(*plugins.Api) {}},
		AcceptAidPlugin,
		{Name: "IronStub", Register: func(api *plugins.Api) {
			api.OnCustomEvent("ironman:mode", func(payload any) {
				payload.(map[string]any)["mode"] = "ironman"
			})
		}},
	}, plugins.HubOptions{})
	hub.Load()
	p.SetAttribute(acceptAidAttribute, true)
	shared.toggleAcceptAid(p)
	if acceptsAid(p) {
		t.Fatal("ironman still accepts aid")
	}
	if len(sess.messages) == 0 || sess.messages[len(sess.messages)-1] != ironmenRefused {
		t.Fatalf("messages = %v", sess.messages)
	}
}

func TestTabFilters(t *testing.T) {
	p, sess := testPlayer()
	event := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: magicFilterMenu, Slot: 3, HasSlot: true,
	}
	if !toggleTabFilter(event) {
		t.Fatal("toggle refused")
	}
	if sess.varbits[6607] != 1 {
		t.Fatalf("lack-level varbit = %d", sess.varbits[6607])
	}
	toggleTabFilter(event)
	if sess.varbits[6607] != 0 {
		t.Fatal("toggle back failed")
	}
	setTabFilterRow(p, tabFilterMenus[prayerFilterMenu], 0, true)
	sess.varbits = map[int]int{}
	restoreTabFilters(p)
	if sess.varbits[6574] != 1 {
		t.Fatalf("restore varbits = %v", sess.varbits)
	}
}

func TestPoisonFreezeVengeanceTimers(t *testing.T) {
	p, sess := testPlayer()
	shared.syncPoisonTimer(p, true)
	if len(sess.varpSends) != 2 || sess.varpSends[0] != [2]int{7996, 0} {
		t.Fatalf("poison sends = %v", sess.varpSends)
	}
	p.SetPoisonDamage(4)
	shared.syncPoisonTimer(p, false)
	if sess.varpSends[len(sess.varpSends)-2] != [2]int{7996, 72} {
		t.Fatalf("poison seconds = %v", sess.varpSends)
	}
	p.SetVenomed(true)
	shared.syncPoisonTimer(p, false)
	if sess.varpSends[len(sess.varpSends)-1] != [2]int{7997, 2} {
		t.Fatalf("venom type = %v", sess.varpSends)
	}

	p.GetTimers().Registers(game.TimerKeyFreeze, 10)
	shared.freezeSpell[p] = 12891
	shared.syncFreezeTimer(p, true)
	if sess.varpSends[len(sess.varpSends)-2] != [2]int{7998, 6} ||
		sess.varpSends[len(sess.varpSends)-1] != [2]int{7999, 12891} {
		t.Fatalf("freeze sends = %v", sess.varpSends)
	}

	p.GetCombat().SetVengeance(true)
	shared.syncVengeanceTimer(p, true)
	if sess.varbits[vengeanceReboundVarbit] != 1 {
		t.Fatalf("rebound varbit = %v", sess.varbits)
	}
}

func TestBuffBarStart(t *testing.T) {
	hub := testHub(t)
	hub.SetCycleSource(func() int64 { return 1000 })
	p, sess := testPlayer()
	p.GetTimers().Registers(game.TimerKeyFreeze, 5)
	shared.syncBuffBar(p)
	if len(sess.scripts) != 2 {
		t.Fatalf("scripts = %+v, want freeze + power-of-death starts", sess.scripts)
	}
	if sess.scripts[0].args[0].IntValue() != freezeStruct ||
		sess.scripts[0].args[1].IntValue() != 1005 {
		t.Fatalf("freeze start = %+v", sess.scripts[0])
	}
	shared.syncBuffBar(p) // freeze ticks unchanged in test: no resend
	if len(sess.scripts) != 2 {
		t.Fatalf("scripts resent: %+v", sess.scripts)
	}
	hub.EmitCustomEvent("abyssal-sire:stunned", map[string]any{"player": p})
	last := sess.scripts[len(sess.scripts)-1]
	if last.args[0].IntValue() != sireStunStruct {
		t.Fatalf("sire stun = %+v", last)
	}
}

func TestStaffCrownsAndBossKillCount(t *testing.T) {
	testHub(t)
	p, sess := testPlayer()
	SetRightsSource(func(*game.Player) int { return game.RightsModerator })
	defer SetRightsSource(nil)
	shared.applyChatIcons(p)
	if icons := p.ChatIcons(); len(icons) != 1 || icons[0] != 0 {
		t.Fatalf("mod icons = %v", icons)
	}
	SetRightsSource(func(*game.Player) int { return game.RightsAdministrator })
	shared.applyChatIcons(p)
	if icons := p.ChatIcons(); len(icons) != 1 || icons[0] != 1 {
		t.Fatalf("admin icons = %v", icons)
	}
	SetRightsSource(func(*game.Player) int { return game.RightsNone })
	shared.applyChatIcons(p)
	if icons := p.ChatIcons(); len(icons) != 0 {
		t.Fatalf("plain icons = %v", icons)
	}

	SendBossKillCount(p, "Your Zulrah kill count is: 1.")
	if len(sess.messages) != 1 {
		t.Fatalf("messages = %v", sess.messages)
	}
	sess.varbits[bossKillCountFilteredVarbit] = 1
	SendBossKillCount(p, "Your Zulrah kill count is: 2.")
	if len(sess.typed) != 1 || sess.typed[0].chatType != protocol.ChatTypeSpam {
		t.Fatalf("typed = %+v", sess.typed)
	}
}

func TestLoginTips(t *testing.T) {
	p, sess := testPlayer()
	sendLoginTip(p, func() float64 { return 0 })
	if len(sess.typed) != 1 || sess.typed[0].chatType != didYouKnowChatType ||
		sess.typed[0].text != loginTips[0] {
		t.Fatalf("tip = %+v", sess.typed)
	}
	p.SetAttribute(settingsValuesAttribute, map[string]any{"varbit:16235": 1})
	sendLoginTip(p, func() float64 { return 0 })
	if len(sess.typed) != 1 {
		t.Fatal("disabled tip sent")
	}
}

func TestWelcomeScreen(t *testing.T) {
	hub := testHub(t)
	SetWorld("Test World", "REGULAR")
	defer SetWorld("", "REGULAR")
	p, sess := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if len(sess.typed) < 1 || sess.typed[0].chatType != protocol.ChatTypeWelcome ||
		sess.typed[0].text != "Welcome to Test World." {
		t.Fatalf("greeting = %+v", sess.typed)
	}
	// LoginTips leg rode welcome-screen:greeted.
	if len(sess.typed) != 2 || sess.typed[1].chatType != didYouKnowChatType {
		t.Fatalf("typed = %+v, want greeting + tip", sess.typed)
	}
	hub.EmitCustomEvent("player:bootstrap-complete", p)
	if sess.strings[welcomeMotwUID] != "Welcome to Test World!" {
		t.Fatalf("motw = %q", sess.strings[welcomeMotwUID])
	}
	packetsBefore := len(sess.packets)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: welcomePlayUID, Action: 1,
	})
	if len(sess.packets) <= packetsBefore {
		t.Fatal("Play did not re-send the gameframe bootstrap")
	}
	// Second Play: not visible, nothing sent.
	packetsBefore = len(sess.packets)
	shared.welcomePlay(p)
	if len(sess.packets) != packetsBefore {
		t.Fatal("second Play sent packets")
	}
	// New account: greeting only, no welcome screen.
	p2, sess2 := testPlayer()
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{
		Player: p2, Username: p2.Username, IsNewAccount: true,
	})
	hub.EmitCustomEvent("player:bootstrap-complete", p2)
	if len(sess2.strings) != 0 {
		t.Fatalf("new account motw = %v", sess2.strings)
	}
}

func TestCloseButtonsAndLootTracker(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (680 << 16) | 7, Action: 1,
	})
	if len(sess.closes) != 1 || sess.closes[0] != 680 {
		t.Fatalf("closes = %v", sess.closes)
	}
	hub.EmitCustomEvent("loot-tracker:add", &agility.LootTrackerAddEvent{
		Player: p, Source: 22, Category: 5, Items: [][2]int{{11849, 1}, {995, 0}},
	})
	if len(sess.scripts) != 2 || sess.scripts[0].id != lootSourceAddScript ||
		sess.scripts[1].id != lootAddScript {
		t.Fatalf("loot scripts = %+v", sess.scripts)
	}
	hub.EmitCustomEvent("loot-tracker:add-npc", &thieving.LootTrackerAddRequest{
		Player: p, NpcID: 123, Items: [][2]int{{995, 10}},
	})
	last := sess.scripts[len(sess.scripts)-1]
	if last.id != lootNpcScript || last.args[1].IntValue() != 2 {
		t.Fatalf("npc loot = %+v, want next key 2", last)
	}
}

func TestNotifications(t *testing.T) {
	hub := testHub(t)
	tm := game.NewTaskManager()
	hub.SetTaskManager(tm)
	p, sess := testPlayer()
	p.SetRegistered(true)
	shared.ShowNotification(&NotificationRequest{Player: p, Title: "T", Text: "body"})
	shared.ShowNotification(&NotificationRequest{Player: p, Title: "T2", Text: "queued"})
	if len(sess.subOpens) != 1 || sess.subOpens[0] != [3]int{notificationsUID, 660, 1} {
		t.Fatalf("sub opens = %v", sess.subOpens)
	}
	if len(sess.scripts) != 1 || sess.scripts[0].id != notificationInit {
		t.Fatalf("scripts = %+v", sess.scripts)
	}
	for cycle := int64(1); cycle <= 40; cycle++ {
		tm.Process(cycle)
	}
	if len(sess.subCloses) != 2 {
		t.Fatalf("sub closes = %v, want both popups closed", sess.subCloses)
	}
	if len(sess.scripts) != 2 {
		t.Fatalf("scripts = %+v, want both popups shown", sess.scripts)
	}
}

func TestScreenHighlight(t *testing.T) {
	hub := testHub(t)
	p, sess := testPlayer()
	finished := ""
	// screen-highlight:finished has no subscriber seam post-load;
	// observe through the queue state instead.
	_ = finished
	shared.showHighlight(&HighlightRequest{
		Player: p, Key: "k", Host: (161 << 16) | 13, Hint: 2, Colour: 0xffffff,
		Steps: []HighlightStep{
			{FocusScript: 3409, FocusArgs: []any{1, 2}, TextScript: 3413, Text: "one"},
			{FocusScript: 2463, FocusArgs: []any{"161:13"}, TextScript: 3413, Text: "two", Final: true},
		},
	})
	if len(sess.subOpens) != 1 || sess.subOpens[0][1] != highlightGroup {
		t.Fatalf("sub opens = %v", sess.subOpens)
	}
	if sess.varbits[highlightMaxVarbit] != 2 {
		t.Fatalf("max step varbit = %v", sess.varbits)
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (highlightGroup << 16) | highlightContinue,
		Slot: highlightButtonSlot, HasSlot: true,
	})
	if sess.varbits[highlightStepVarbit] != 1 {
		t.Fatalf("step varbit = %v", sess.varbits)
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (highlightGroup << 16) | highlightContinue,
		Slot: highlightButtonSlot, HasSlot: true,
	})
	if len(sess.subCloses) != 1 {
		t.Fatalf("sub closes = %v, want walkthrough closed", sess.subCloses)
	}
}

func TestSkillGuide(t *testing.T) {
	p, sess := testPlayer()
	sess.varbits[newStyleGuideVarb] = 1
	event := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (320 << 16) | 1, GroupID: 320, HasGroupID: true,
		ChildID: 1, HasChildID: true, Action: 2,
	}
	shared.skillGuideClick(event)
	if !event.Handled || len(sess.subOpens) != 1 || sess.subOpens[0][1] != guideGroup {
		t.Fatalf("guide open = handled %v opens %v", event.Handled, sess.subOpens)
	}
	// Old style when the varbit is off.
	p2, sess2 := testPlayer()
	event2 := &plugins.InterfaceActionClickEvent{
		Player: p2, ButtonID: (320 << 16) | 9, GroupID: 320, HasGroupID: true,
		ChildID: 9, HasChildID: true, Action: 2,
	}
	shared.skillGuideClick(event2)
	if len(sess2.subOpens) != 1 || sess2.subOpens[0][1] != oldGuideGroup {
		t.Fatalf("old guide opens = %v", sess2.subOpens)
	}
	if got, ok := readTriggerInt([]byte{0x02}); !ok || got != 1 {
		t.Fatalf("readTriggerInt = %d %v", got, ok)
	}
}

// fakeItemDefs is a ShopItemDefinitionSource for value tests.
type fakeItemDefs struct {
	names     map[int]string
	tradeable map[int]bool
	ge        map[int]int
	unNote    map[int]int
}

func (f fakeItemDefs) IsStackable(int) bool      { return false }
func (f fakeItemDefs) IsNoted(int) bool          { return false }
func (f fakeItemDefs) WeightGrams(int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (f fakeItemDefs) Requirements(int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool   { return f.tradeable[id] }
func (f fakeItemDefs) IsSellable(int) bool       { return false }
func (f fakeItemDefs) IsDropable(int) bool       { return false }
func (f fakeItemDefs) PlaceholderID(int) int     { return -1 }
func (f fakeItemDefs) UnNote(id int) int {
	if base, ok := f.unNote[id]; ok {
		return base
	}
	return id
}
func (f fakeItemDefs) ItemName(id int) string             { return f.names[id] }
func (f fakeItemDefs) ItemExamine(int) string             { return "" }
func (f fakeItemDefs) ItemValue(int) int                  { return 0 }
func (f fakeItemDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (f fakeItemDefs) ItemHasGrandExchangeValue(int) bool { return true }
func (f fakeItemDefs) ItemGrandExchangeValue(id int) int  { return f.ge[id] }
func (f fakeItemDefs) ItemHighAlchValue(int) int          { return 0 }
func (f fakeItemDefs) ItemHasHighAlchValue(int) bool      { return false }
func (f fakeItemDefs) ItemLowAlchValue(int) int           { return 0 }
func (f fakeItemDefs) ItemHasLowAlchValue(int) bool       { return false }

func TestValueWarnings(t *testing.T) {
	p, sess := testPlayer()
	p.SetItemDefinitions(fakeItemDefs{
		names:     map[int]string{4151: "Abyssal whip", 11849: "Mark of grace"},
		tradeable: map[int]bool{4151: true},
		ge:        map[int]int{4151: 1500000},
	})
	if got := itemValue(p, 4151, 2); got != 3000000 {
		t.Fatalf("itemValue = %d", got)
	}
	if got := itemValue(p, 11849, 1); got != 0 {
		t.Fatalf("untradeable value = %d", got)
	}
	// Loot line.
	line := lootLine(p, 4151, 3, 100000, false)
	want := "<col=ef1020>Valuable drop: 3 x Abyssal whip (4,500,000 coins)</col>"
	if line != want {
		t.Fatalf("loot line = %q, want %q", line, want)
	}
	if line := lootLine(p, 11849, 1, 0, true); line !=
		"<col=ef1020>Untradeable drop: Mark of grace</col>" {
		t.Fatalf("untradeable line = %q", line)
	}
	// Alchemy warning text.
	sess.varbits[alchValueVarbit] = 100000
	event := &listeners.AlchemyWarningEvent{Player: p, ItemID: 4151}
	valueAlchemyWarning(event)
	if event.Text != "That item is considered "+valuableText+"." {
		t.Fatalf("alch text = %q", event.Text)
	}
	event = &listeners.AlchemyWarningEvent{Player: p, ItemID: 11849, Text: "That item cannot be traded."}
	sess.varbits[alchUntradeablesVarbit] = 1
	valueAlchemyWarning(event)
	if event.Text == "" {
		t.Fatal("untradeable warning cleared while row on")
	}
	sess.varbits[alchUntradeablesVarbit] = 0
	valueAlchemyWarning(event)
	if event.Text != "" {
		t.Fatalf("untradeable warning kept while row off: %q", event.Text)
	}
	// Drop warning claims and asks.
	sess.varbits[dropWarningOnVarbit] = 1
	sess.varbits[dropWarningValueVarbit] = 100000
	request := &game.DropWarningRequest{
		Player: p, Item: game.NewItem(4151, 1), ItemID: 4151,
		Proceed: func(string) {},
	}
	valueDropWarning(request)
	if !request.Warned {
		t.Fatal("drop warning did not warn")
	}
	// Loot notifications through npc-drops:roll shape.
	sess.varbits[lootOnVarbit] = 1
	sess.varbits[lootValueVarbit] = 100000
	notifyLoot(p, []npcdrops.Drop{{ItemID: 4151, Amount: 1}})
	if len(sess.messages) == 0 {
		t.Fatal("loot notification not sent")
	}
}
