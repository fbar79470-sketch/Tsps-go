// Package grandexchange is the Go port of the GrandExchange
// plugin (server/plugins/interface/GrandExchange.plugin.js +
// the grandexchange/ units Prices and Sets; PHASE90_PLAN.md
// carries the census): offer setup on ge_offers (465) with
// simulated fills, buy limits, the 2% convenience fee, the
// collection box (402), trade history (383), item sets (451)
// and the pricing experts' lists (237).
//
// Offers, limits and history persist in the same player
// attributes and JSON shape as TS (grand-exchange-offers /
// -limits / -history), so saves move between servers.
package grandexchange

import (
	"math/rand"
	"sync"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Interface groups and shared constants (GrandExchange
// .plugin.js head). Cache: ge_offers 465, ge_offers_side 467,
// ge_history 383, ge_collect 402.
const (
	geInterface       = 465
	geHistory         = 383
	geCollect         = 402
	geSide            = 467
	mainModalUID      = (161 << 16) | 16
	sideModalUID      = (161 << 16) | 74
	selectedSlotVB    = 4439
	sellVB            = 4397
	quantityVB        = 4396
	taxRateVB         = 13139 // script 779 scales by 1000: 20 = 2%
	priceLongVarp     = 5753
	selectedItemVarp  = 1151
	marketBase        = 7900
	marketStride      = 7
	finishedState     = 5
	historyLimit      = 40
	limitWindowMs     = 4 * 60 * 60 * 1000
	offerMinDelayMs   = 5_000
	offerMaxDelayMs   = 60 * 60_000
	illiquidMinMs     = 60_000
	illiquidMaxMs     = 5 * 60_000
	guideDelayFactor  = 0.1
	priceSensitivity  = 50
	maxInt            = 0x7fffffff
	coinsID           = 995
	platinumTokenID   = 13204
	coinsPerToken     = 1000
	maxTrade          = int64(maxInt) + int64(maxInt)*coinsPerToken
	taxDivisor        = 50
	taxCap            = 5_000_000
	presetText        = "Preset items cannot be used for this."
	clerkName         = "Grand Exchange Clerk"
	boothName         = "Grand Exchange booth"
	exchangeTarget    = "Grand Exchange"
	collectionTarget  = "Grand Exchange collection box"
	maxTradeDelayKey  = "GrandExchange:maxTradeDelay"
	reminderCooldown  = 2 * 60_000
	soundOfferPlaced  = 3925
	soundCollectCoins = 3924
	soundCollectItems = 3928
	collectAllDelay   = 5
)

// Persisted attribute keys (TS OFFERS_ATTRIBUTE etc.).
const (
	offersAttr     = "grand-exchange-offers"
	limitsAttr     = "grand-exchange-limits"
	historyAttr    = "grand-exchange-history"
	remindersAttr  = "grand-exchange:collection-reminders"
	remindedAtAttr = "grand-exchange:collection-reminded-at"
)

// offerItems / collections are the per-slot varp and
// collection-inventory ids (OFFER_ITEMS / COLLECTIONS).
var offerItems = [8]int{3204, 3206, 3208, 3210, 3212, 3214, 3216, 3218}
var collections = [8]int{518, 519, 520, 521, 522, 523, 539, 540}

func uid(child int) int        { return (geInterface << 16) | child }
func collectUID(child int) int { return (geCollect << 16) | child }
func historyUID(child int) int { return (geHistory << 16) | child }

// state is the per-registration state (TS module-level
// WeakMaps/Sets plus injected seams).
type state struct {
	mu            sync.Mutex
	api           *plugins.Api
	defs          *cache.CacheDefinitions
	membersWorld  bool
	saveRequester func(p *game.Player, reason string)

	drafts      map[*game.Player]*offer
	viewing     map[*game.Player]int
	searching   map[*game.Player]bool
	historyOpen map[*game.Player]bool
	loaded      map[*game.Player]map[int]*offer
	timers      map[*game.Player]map[int]*time.Timer

	// Test seams.
	nowFn    func() int64
	randomFn func() float64
}

func newState() *state {
	return &state{
		drafts:      map[*game.Player]*offer{},
		viewing:     map[*game.Player]int{},
		searching:   map[*game.Player]bool{},
		historyOpen: map[*game.Player]bool{},
		loaded:      map[*game.Player]map[int]*offer{},
		timers:      map[*game.Player]map[int]*time.Timer{},
	}
}

var shared = newState()

// SetDefinitions installs the cache definitions facade
// (validItem / isMembers / enum reads); nil fails those
// closed to the player definition source.
func SetDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	shared.defs = defs
	shared.mu.Unlock()
}

// SetMembersWorld installs the members-world flag
// (WorldDefinition.isMembersWorld): 8 slots vs 3, members
// items buyable, members sets packable.
func SetMembersWorld(members bool) {
	shared.mu.Lock()
	shared.membersWorld = members
	shared.mu.Unlock()
}

// SetSaveRequester installs the persistence save request
// (PLAYER_PERSISTENCE.save(player, "grand-exchange")).
func SetSaveRequester(fn func(p *game.Player, reason string)) {
	shared.mu.Lock()
	shared.saveRequester = fn
	shared.mu.Unlock()
}

func (s *state) isMembersWorld() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.membersWorld
}

// usableSlots is 8 on a members world, else 3.
func (s *state) usableSlots() int {
	if s.isMembersWorld() {
		return 8
	}
	return 3
}

func (s *state) now() int64 {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now().UnixMilli()
}

func (s *state) random() float64 {
	if s.randomFn != nil {
		return s.randomFn()
	}
	return rand.Float64()
}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) saveOffers(p *game.Player) {
	s.mu.Lock()
	fn := s.saveRequester
	s.mu.Unlock()
	if fn != nil {
		fn(p, "grand-exchange")
	}
}

func init() { plugins.Register(Plugin) }

// Plugin is the registered GrandExchange plugin value.
var Plugin = shared.plugin()

func (s *state) plugin() plugins.Plugin {
	minDelay, maxDelay := float64(offerMinDelayMs), float64(maxInt)
	integer := true
	return plugins.Plugin{
		Name:        "GrandExchange",
		Description: "The Grand Exchange: offers, offer collection and the item-price resource it uses.",
		Config: map[string]plugins.ConfigDeclaration{
			maxTradeDelayKey: {
				Type: "number", Label: "Longest offer wait (ms)",
				Default: offerMaxDelayMs, HasDefault: true,
				Integer: &integer, Min: &minDelay, Max: &maxDelay,
				Help: "Upper limit, in milliseconds, on how long an offer takes to complete. Applies to newly placed offers.",
			},
		},
		Register: func(api *plugins.Api) {
			s.mu.Lock()
			s.api = api
			s.mu.Unlock()
			s.register(api)
		},
	}
}

// register wires the units in TS attach order: Sets, Prices,
// then the exchange itself (core.go / interface.go).
func (s *state) register(api *plugins.Api) {
	attachSets(s, api)
	attachPrices(s, api)
	attachCore(s, api)
	attachInterface(s, api)
	s.registerExchangeScoreboard247(api)
}

// sender is the session surface the exchange sends through
// (PacketSender in TS); *session.Session satisfies it.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendVarpLong(id int, value int64)
	SendPacket(packet []byte)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceDisplayState(uid int, hidden bool)
	SendSound(soundID, volume, delay int)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendEnterAmountPrompt(title string)
	AbortInputPrompt()
}

// mountSender is the tracked mount with initial state.
type mountSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// mountWithOptions mounts tracked with initial varps/varbits
// (sendSubInterface options); a sender without the leg gets
// the plain mount after the varps are sent.
func mountWithOptions(p *game.Player, targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) {
	if p == nil || p.Session == nil {
		return
	}
	if m, ok := p.Session.(mountSender); ok {
		m.MountSubInterfaceWithOptions(targetUID, groupID, typ, options)
		return
	}
	if s := senderOf(p); s != nil {
		for id, value := range options.Varps {
			s.SendVarp(id, value)
		}
		for id, value := range options.Varbits {
			s.SendVarbit(id, value)
		}
		s.SendSubInterface(targetUID, groupID, typ)
	}
}

// sendInterfaceScript is sendInterfaceScript(scriptId, args,
// varps, varbits, inventories): one WIDGET_RUN_SCRIPT packet.
func sendInterfaceScript(p *game.Player, scriptID int, args []protocol.ScriptArg, varps, varbits map[int]int, inventories map[int]protocol.ScriptInventorySnapshot) {
	if s := senderOf(p); s != nil {
		s.SendPacket(protocol.EncodeWidgetRunScript(scriptID, args, varps, varbits, inventories))
	}
}

// sendClientScript is sendClientScript(id, args...) with int
// args (RUN_CLIENT_SCRIPT).
func sendClientScript(p *game.Player, scriptID int, args ...int) {
	if s := senderOf(p); s != nil {
		translated := make([]protocol.ScriptArg, len(args))
		for i, arg := range args {
			translated[i] = protocol.ScriptArgInt(arg)
		}
		s.SendPacket(protocol.EncodeRunClientScript(scriptID, translated))
	}
}

func playSound(p *game.Player, id, delay int) {
	if s := senderOf(p); s != nil {
		s.SendSound(id, 1, delay)
	}
}
