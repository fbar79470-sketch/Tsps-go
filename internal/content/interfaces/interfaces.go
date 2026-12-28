// Package interfaces is the Go port of the small interface
// plugins (Phase 88 batch 1, see PHASE88_PLAN.md): the settings
// number rows, timers, login screen/tips, and misc interface
// helpers from server/plugins/interface/*.plugin.js. One file
// per plugin; shared sender/prompt/value helpers here and in
// valuewarning.go (ValueWarning.js).
package interfaces

import (
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/socialbus"
)

// sender is the session surface these plugins send through
// (PacketSender in TS); *session.Session satisfies it.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	CloseInterface(groupID int)
	SendJingle(id, delay int)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendPacket(packet []byte)
	// Batch 2/3 sends (Phase 88).
	SendContentData(source string, datasets []protocol.ContentDataset)
	SendTab(id int)
	SendPlayerOption(slot int, option string, priority bool)
	ClearItemOnInterface(uid int)
	SendEnterAmountPrompt(title string)
	SendEnterInputPrompt(title string)
	SendChatboxInterface(groupID int, unclamp bool)
	IsChatboxInterface(groupID int) bool
	IsSubInterfaceOpen(groupID int) bool
	SendInterface(groupID int)
	SendInterfaceDisplayState(uid int, hidden bool)
	IsWorldMapOpen() bool
	GetWorldMapPosition() int
	SendWorldMapPosition(loc game.Location)
	SendSound(soundID, volume, delay int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendWidgetScript(scriptID int, args []protocol.ScriptArg)
	// Batch 4 sends (Phase 88).
	GetVarp(id int) int
	SendInterfaceColour(uid, colour int)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func getVarbit(p *game.Player, id int) int {
	if s := senderOf(p); s != nil {
		return s.GetVarbit(id)
	}
	return 0
}

func sendVarbit(p *game.Player, id, value int) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

// attrInt reads an int attribute/payload value in the shapes
// JSON saves and Go emitters produce.
func attrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case float32:
		return int(n), true
	}
	return 0, false
}

func clampInt(value, lo, hi int) int {
	if value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}

// state is the shared plugin state: the hub api (every plugin
// here registers on the same hub), cache definitions for
// component/varbit name resolution, and the injected world
// facts WelcomeScreen/StaffCrowns read.
type state struct {
	mu   sync.Mutex
	api  *plugins.Api
	defs *cache.CacheDefinitions

	worldName  string
	worldLabel string
	wilderness func(game.Location) bool
	rights     func(*game.Player) int

	// Batch 2/3 injected sources (seams.go).
	onlinePlayers          func() []*game.Player
	membersWorld           bool
	xpMultiplier           float64
	boatTile               func(*game.Player) (game.Location, bool)
	boatAfterTick          func(func())
	worldMapPositionLoaded bool
	wildernessLevel        func(game.Location) int
	wildernessMulti        func(game.Location) bool
	defaultLocation        *game.Location
	presetsEnabled         func() bool
	profileOf              func(*game.Player) string
	displayNames           *displayNameSource
	muted                  func(*game.Player) bool
	shopOpener             func(*game.Player, int)
	saveRequester          func(*game.Player, string)
	offlineProfile         func(string) (OfflineChannelProfile, bool)
	blockedWord            func(string) bool

	// Phase 180 cross-world social (crossworld.go); nil bus =
	// single-world, every cross leg inert.
	crossBus       socialbus.Bus
	crossWorldID   int
	crossWorlds    func() []HopWorld
	crossHop       func(p *game.Player, world HopWorld) bool
	crossCursor    string
	crossPresence  map[string]socialbus.Presence
	crossInbox     []crossInbox
	crossFetching  bool
	crossStarted   bool
	crossTickCount int

	// Batch 4 injected sources (seams.go).
	customShopList func() []CustomShopEntry
	customShopOpen func(p *game.Player, shopID, targetUID int) bool

	poisonStates    map[*game.Player][2]int
	freezeStates    map[*game.Player]freezeState
	freezeSpell     map[*game.Player]int
	vengeanceStates map[*game.Player][2]bool
	buffSent        map[*game.Player]*buffState
	runStates       map[*game.Player]runState
	notifyQueues    map[*game.Player]*notifyQueue
	highlightActive map[*game.Player]*highlightState
	welcomePending  map[*game.Player]bool
	welcomeVisible  map[*game.Player]bool
	// Batch 4 per-player state.
	bossHudStates     map[*game.Player]*bossHudState
	bossNpcIDs        map[int]bool
	bossWatchers      map[*game.NPC]map[*game.Player]bool
	buffTimerStates   map[*game.Player][]buffTimerValue
	buffEffectStates  map[*game.Player]map[string]int
	bankSpaceMenus    map[*game.Player][]func()
	priceCheckers     map[*game.Player]*priceChecker
	customShopSelect  map[*game.Player]int
	maxHitsSignatures map[*game.Player]string
	omnishopShops     map[int]*omnishopShop
	omnishopSource    omnishopSource
}

var shared = &state{
	worldLabel:        "REGULAR",
	poisonStates:      map[*game.Player][2]int{},
	freezeStates:      map[*game.Player]freezeState{},
	freezeSpell:       map[*game.Player]int{},
	vengeanceStates:   map[*game.Player][2]bool{},
	buffSent:          map[*game.Player]*buffState{},
	runStates:         map[*game.Player]runState{},
	notifyQueues:      map[*game.Player]*notifyQueue{},
	highlightActive:   map[*game.Player]*highlightState{},
	welcomePending:    map[*game.Player]bool{},
	welcomeVisible:    map[*game.Player]bool{},
	bossHudStates:     map[*game.Player]*bossHudState{},
	bossNpcIDs:        map[int]bool{},
	bossWatchers:      map[*game.NPC]map[*game.Player]bool{},
	buffTimerStates:   map[*game.Player][]buffTimerValue{},
	buffEffectStates:  map[*game.Player]map[string]int{},
	bankSpaceMenus:    map[*game.Player][]func(){},
	priceCheckers:     map[*game.Player]*priceChecker{},
	customShopSelect:  map[*game.Player]int{},
	maxHitsSignatures: map[*game.Player]string{},
	omnishopShops:     map[int]*omnishopShop{},
}

func (s *state) bind(api *plugins.Api) {
	s.mu.Lock()
	s.api = api
	s.mu.Unlock()
}

func (s *state) pluginAPI() *plugins.Api {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.api
}

func (s *state) emit(name string, payload any) {
	if api := s.pluginAPI(); api != nil {
		api.EmitCustomEvent(name, payload)
	}
}

func (s *state) cycle() int64 {
	if api := s.pluginAPI(); api != nil && api.Core() != nil {
		return api.Core().Cycle()
	}
	return 0
}

// SetCacheDefinitions installs the cache definitions component
// and varbit names resolve through, before hub Load (the
// settings/equipmentstats precedent). Nil leaves name lookups
// unresolved: AcceptAid's varbit send and WelcomeScreen's Esc
// leg stay inert, fail-closed.
func SetCacheDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	shared.defs = defs
	shared.mu.Unlock()
}

// SetWorld installs the world name and type label WelcomeScreen
// greets with (WorldDefinition name / GameConstants.WORLD_TYPE).
func SetWorld(name, label string) {
	shared.mu.Lock()
	shared.worldName = name
	if label != "" {
		shared.worldLabel = label
	}
	shared.mu.Unlock()
}

// SetWilderness installs the Wilderness location check
// WelcomeScreen's login gate reads (Wilderness.isInLocation).
func SetWilderness(w *game.Wilderness) {
	shared.mu.Lock()
	if w == nil {
		shared.wilderness = nil
	} else {
		shared.wilderness = w.IsInLocation
	}
	shared.mu.Unlock()
}

// SetRightsSource installs the rights-id source StaffCrowns
// reads (the carried-save source cmd/server wires for commands).
func SetRightsSource(fn func(*game.Player) int) {
	shared.mu.Lock()
	shared.rights = fn
	shared.mu.Unlock()
}

func (s *state) componentID(name string) (int, bool) {
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return 0, false
	}
	id, ok, err := defs.GetComponentId(name)
	return id, err == nil && ok
}

func (s *state) varpID(name string) (int, bool) {
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return 0, false
	}
	id, ok, err := defs.GetVarpId(name)
	return id, err == nil && ok
}

func (s *state) varbitID(name string) (int, bool) {
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return 0, false
	}
	id, ok, err := defs.GetVarbitId(name)
	return id, err == nil && ok
}

// settingClicked adapts a settings:setting-clicked handler:
// the {player, settingId, handled} map Settings emits. The
// handler sees the handled flag as it stands (only AntiDragDelay
// checks it in TS) and returns true to claim the click.
func settingClicked(fn func(p *game.Player, settingID int, handled bool) bool) func(any) {
	return func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		settingID, ok := attrInt(m["settingId"])
		if p == nil || !ok {
			return
		}
		if fn(p, settingID, m["handled"] == true) {
			m["handled"] = true
		}
	}
}

const (
	floaterChatboxVarbit = 16075
	busyVarbit           = 12393
	enterAmountScript    = 108
)

// promptNumber is the shared number-row prompt shape: floater +
// busy varbits, an acceptsZero entered-amount action, and the
// enter-amount prompt script. cancel may be nil (most rows have
// none in TS; AntiDragDelay clears the flags on cancel).
func promptNumber(p *game.Player, prompt string, execute func(amount int), cancel func()) {
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendVarbit(floaterChatboxVarbit, 1)
	s.SendVarbit(busyVarbit, 1)
	closed := func() {
		s.SendVarbit(floaterChatboxVarbit, 0)
		s.SendVarbit(busyVarbit, 0)
	}
	action := &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			execute(amount)
			closed()
		},
	}
	if cancel != nil {
		action.Cancel = func() {
			cancel()
			closed()
		}
	}
	p.SetEnteredAmountAction(action)
	s.SendClientScript(enterAmountScript, game.ClientScriptString(prompt))
}

// Plugins lists every batch-1/2/3/4 plugin in upstream
// file order (later batches append in their own order).
// DuelStaking is skipped: DuelArena is unported. VoiceChat
// is skipped: disabled upstream (enabled: false).
func Plugins() []plugins.Plugin {
	return []plugins.Plugin{
		IgnoreListPlugin, TradingPlugin, WasdCameraPlugin,
		AlchemyWarningThresholdPlugin, BossKillCountPlugin,
		CloseButtonsPlugin, LoginTipsPlugin, StaffCrownsPlugin,
		PoisonTimerPlugin, FreezeTimerPlugin, MaxHitThresholdPlugin,
		AntiDragDelayPlugin, VengeanceTimerPlugin, LootTrackerPlugin,
		CameraShakePlugin, AcceptAidPlugin, RunAutoEnablePlugin,
		TabFiltersPlugin, NotificationsPlugin, WelcomeScreenPlugin,
		BuffBarStartPlugin, SkillGuidePlugin, ValueWarningsPlugin,
		ScreenHighlightPlugin,
		// Batch 2.
		BankPinPlugin, CommandsPlugin, GroupingPlugin,
		FriendsListPlugin, SetSkillLevelPlugin, WorldMapPositionPlugin,
		HitpointsXpRatePlugin, WorldMapPlayersPlugin,
		// Batch 3.
		SideChannelsPlugin, ReportAbusePlugin, ItemsKeptOnDeathPlugin,
		DestroyItemPlugin, MinigameTeleportsPlugin, ActivityAdviserPlugin,
		TeleportInterfacePlugin, TeleportsPlugin, SkillLevelUpPlugin,
		// Batch 4.
		BossHudPlugin, BuffTimersPlugin, BankSpacePlugin,
		PriceCheckerPlugin, CustomShopsPlugin, MaxHitsInterfacePlugin,
		OmnishopPlugin,
	}
}

func init() {
	for _, plugin := range Plugins() {
		plugins.Register(plugin)
	}
}
