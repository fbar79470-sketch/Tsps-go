// Phase 147 upstream delta batch 8 (worker B): the
// GroupStorage entry only, transcribed from tsps-main
// server/plugins/interface/GroupStorage.plugin.js +
// interface/groupstorage/{Access,Buttons,Items,Session,
// Store,View}.GroupStorage.js (996 LOC). No verbatim
// imports or upstream files: messages, capacities, slot
// flags and script ids are transcribed below, and every
// interface/component/varp/varbit/inventory id is
// resolved from the cache gamevals through
// SetDefinitionsBatch8B (the batch7 precedent), with
// cache-read rev-242 values (shared_bank 724,
// shared_bank_side 725, %if1-%if4 varps 261-264,
// gim_shared_bank_hasedited varbit 4602, inv_group_temp
// 659 / inv_player_temp 660, and the component uids) as
// fallbacks.
//
// What it is: Group Ironman's shared group storage
// behind Grouping's "Group storage" chests and the
// bank's Group Storage button. 80 spaces per group (up
// to 200 as content unlocks them through
// "group-storage:capacity"), one member in it at a
// time, changes made on session copies of the storage
// and the backpack and kept only by Save (which checks
// both baselines, the deposit-only rule and
// "group-storage:can-withdraw", then writes storage and
// backpack together and asks for a player save),
// members' items fixed in place on free-to-play worlds,
// leavers deposit-only, and a group with stored items
// unable to end ("grouping:can-end"). The store is
// data/saves/group-storage.json
// (OSRS_GROUP_STORAGE_FILE overrides it), written whole
// atomically at each Save, in upstream's record shape;
// an ended group with items keeps its record, marked
// ended. Content hooks answered/emitted, as upstream:
// "grouping:storage" (the door), "grouping:can-end",
// "group-storage:amount", "group-storage:popup-closed",
// "grouping:changed", "interface:closed", the bank
// button and drags on "player:widget-action", interface
// clicks, logout; and emitted queries/notices
// "ironman:mode", "grouping:get",
// "group-storage:capacity", "group-storage:limit",
// "group-storage:can-withdraw",
// "group-storage:withdrawn", "group-storage:unlocks"
// and "persistence:save". Outgoing queries are
// map[string]any payloads (the Go "ironman:mode" /
// "grouping:get" convention); incoming payloads accept
// both the map shape Grouping already emits and the
// typed structs below.
//
// Seam census (HEAD 524f448): no Go GroupStorage or
// group-storage handling existed. The seams used all
// exist: custom events, OnInterfaceActionClick,
// OnPlayerLogout, the typed game.InterfaceClosedEvent,
// plugins.WidgetActionEvent carrying protocol.
// WidgetAction/WidgetDrag, the bank settings accessors
// (game.BankWithdrawAsNote/InsertMode/QuantityMode/
// CustomQuantity and setters, game.BankOpen for "Back to
// bank"), EnteredAmountAction + SendEnterAmountPrompt,
// game.ExamineItem through the player's installed
// ShopItemDefinitionSource, the item-definition source
// (IsTradeable/UnNote/IsStackable/IsNoted plus the
// optional ItemNoteIDSource/ItemNameSource), cache
// gameval reads and ObjType.IsMembers through the
// definitions setter, and the session sender surface
// (SendInventory/SendVarp/SendVarbit/SendClientScript/
// SendInterfaceScriptArgs/MountSubInterfaceWithOptions/
// SendInterfaceFlagsRange/SendInterfaceRemoval/
// IsSubInterfaceOpen), read off Player.Session by
// interface assertion as in batch6_a.
//
// Wiring the coordinator must add (pluginwiring
// newPluginHub, beside the batch 7 setters, before hub
// Load; the online-player setter beside the batch 6 one
// in installPluginWorldSeams):
//   - upstreamdelta.SetDefinitionsBatch8B(defs):
//     resolves the shared_bank/shared_bank_side groups,
//     their components, the bankmain buttons, the
//     toplevel modals, %if1-%if4, the bank setting
//     varbits, gim_shared_bank_hasedited and
//     inv_group_temp/inv_player_temp, and answers
//     members'-item reads. Unwired, the cache-read
//     fallback ids still open the interface, but
//     members' items read as non-members.
//   - upstreamdelta.SetBatch8BMembersWorld(
//     worldDef.MembersWorld): the default is a
//     free-to-play world (the batch2_b/batch5 precedent),
//     so unwired, members' items are fixed in place even
//     on a members world.
//   - upstreamdelta.SetBatch8BOnlinePlayers(func()
//     []*game.Player { return world.Players().All() }):
//     Session.holder's stale-holder check. Unwired, a
//     holder is taken as present (logout/interface-close
//     still end the session, so this only matters for a
//     holder who vanished without either).
//   - "GroupStorage" in the plugin-list expectation
//     (cmd/server/pluginwiring_test.go) and the usual
//     PORT_STATUS/content-count update. Registration
//     itself is the init() below; upstreamdelta is
//     already imported by pluginwiring.
//   - Grouping's snapshot (internal/content/interfaces
//     grouping.go groupSnapshot and the chest request in
//     groupingpanel.go) does not yet carry what upstream
//     Grouping hands this entry: group.ironman,
//     group.members[].leaving and the request's member
//     {name, leaving}; and nothing in Go emits
//     "grouping:can-end" before a group ends. This file
//     parses those fields when present and derives the
//     member from the snapshot by username when the
//     request omits it, but until Grouping adds
//     ironman/leaving, every open fails closed with
//     "Only Group Ironmen can use group storage." and a
//     group can still end with items stored (the record
//     is then kept, marked ended, as upstream keeps it).
//     That edit is outside this file's scope.
//
// Named gaps, fail-closed or degraded:
//   - Ironman itself is unported in Go: "ironman:mode"
//     has no answerer yet, so isGroupIronman is false
//     for everyone and the storage stays shut (upstream-
//     faithful fail-closed) until it lands; likewise the
//     Group Ironman content that would answer
//     capacity/limit/can-withdraw/unlocks does not exist
//     yet, so capacity stays 80, no wealth limit shows,
//     withdrawals are unlimited and Storage Unlocks says
//     unavailable, exactly as upstream behaves with no
//     such content.
//   - A store file that cannot be read or written makes
//     open/save/can-end fail closed with a log line
//     instead of upstream's throw; nothing is written
//     over a corrupt file, and a failed Save leaves the
//     session copies standing for another try.
//   - Player saves are written in the background, so a
//     crash between the storage file's write and the
//     player's next save could leave a deposit in both
//     (upstream's own caveat, kept).
//   - Sessions and locks are in-memory only, as
//     upstream (module Maps): a restart drops unsaved
//     copies, which is the Save contract.
package upstreamdelta

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// --- shared state (worker B batch 8; batch8b-prefixed) ---

const (
	batch8bCapacity    = 80  // Store.CAPACITY
	batch8bMaxCapacity = 200 // Store.MAX_CAPACITY
	batch8bMaxAmount   = 2147483647
	batch8bInvSize     = 28 // View.INVENTORY_SIZE

	batch8bAccessNone        = 0 // Session.ACCESS.NONE
	batch8bAccessDepositOnly = 1 // Session.ACCESS.DEPOSIT_ONLY
	batch8bAccessFull        = 2 // Session.ACCESS.FULL

	// View slot flags: storage ops 1-10, drag depth 1 and
	// drag target; side panel Deposit ops 1-7 and Examine.
	batch8bStorageSlotFlags = 0x7fe | (1 << 17) | (1 << 20)
	batch8bSideSlotFlags    = 0xfe | (1 << 10) | (1 << 17) | (1 << 20)
	batch8bBankSideScript   = 917  // Bank.open's first script
	batch8bDrawcapScript    = 5266 // shared_bank_drawcap
	batch8bSideModalType    = 3
	batch8bExamineOp        = 10
	batch8bQuantityXMode    = 3

	batch8bMsgNotIronman    = "Only Group Ironmen can use group storage."
	batch8bMsgNotEmpty      = "Empty the group storage first."
	batch8bMsgChanged       = "Your inventory or the group storage changed while it was open, so nothing was saved."
	batch8bMsgDepositOnly   = "You can't take items out of the group storage while you're leaving the group."
	batch8bMsgNoAccess      = "You no longer have access to the group storage."
	batch8bMsgNotMember     = "You need to be in a group to use group storage."
	batch8bMsgAllLeaving    = "Everyone in your group is leaving it, so the group storage is closed."
	batch8bMsgNotStorable   = "You can't put that in the group storage."
	batch8bMsgMembers       = "To use this item please login to a members' world."
	batch8bMsgFull          = "Your group storage is full."
	batch8bMsgInventoryFull = "You don't have enough inventory space."
	batch8bMsgUnlocks       = "Storage unlocks aren't available on this world: the group storage has its first 80 spaces."
	batch8bAmountPrompt     = "Enter amount:"
)

// batch8bGroupIronmanModes is the Ironman plugin's Group
// Ironman modes (Access.GROUP_IRONMAN_MODES).
var batch8bGroupIronmanModes = map[string]bool{
	"group": true, "group-hardcore": true, "group-unranked": true,
}

// batch8bQuantityButtons is bankmain's quantity buttons
// in order (Buttons.QUANTITY_BUTTONS).
var batch8bQuantityButtons = []string{
	"quantity1", "quantity5", "quantity10", "quantityx", "quantityall",
}

// batch8bButtons is every shared_bank component the
// click handler names (Buttons.BUTTONS).
var batch8bButtons = []string{
	"items", "depositinv", "compress", "save_button", "close",
	"main_bank", "storage_unlocks", "swap_insert", "note",
	"quantity1", "quantity5", "quantity10", "quantityx", "quantityall",
}

// GroupStorageItem is one stored stack ({id, amount}).
type GroupStorageItem struct {
	ID     int
	Amount int
}

// GroupStorageStorageEvent is "grouping:storage"
// {player, group, member, handled, fromBank?}: Group and
// Member are the Grouping snapshot maps (group {id,
// ironman, members[{name, leaving}]}, member {name,
// leaving}); Handled is answered true.
type GroupStorageStorageEvent struct {
	Player   *game.Player
	Group    map[string]any
	Member   map[string]any
	Handled  bool
	FromBank bool
}

// GroupStorageCanEndEvent is "grouping:can-end"
// {groupId, allowed, reason}: Allowed is answered false
// (with Reason) while the storage holds items.
type GroupStorageCanEndEvent struct {
	GroupID int
	Allowed bool
	Reason  string
}

// GroupStorageAmountEvent is "group-storage:amount"
// {player, itemId, amount}: Amount gains how many of
// ItemID the saved storage holds.
type GroupStorageAmountEvent struct {
	Player *game.Player
	ItemID int
	Amount int
}

// GroupStoragePopupClosedEvent is
// "group-storage:popup-closed" {player}.
type GroupStoragePopupClosedEvent struct {
	Player *game.Player
}

// GroupStorageChangedEvent is "grouping:changed"
// {type, groupId, ...}: Type "disbanded" closes and
// ends the storage; anything else re-checks access.
type GroupStorageChangedEvent struct {
	Type    string
	GroupID int
}

// batch8bIDs is every cache id View/Buttons resolve by
// gameval name. -1 is unresolved.
type batch8bIDs struct {
	main, side         int // shared_bank, shared_bank_side
	mainModal          int // toplevel_osrs_stretch:mainmodal
	sideModal          int // toplevel_osrs_stretch:sidemodal
	sideItems          int // shared_bank_side:items
	universe           int // shared_bank:universe
	popup              int // shared_bank:popup
	bankStorageButton  int // bankmain:gim_storage
	bankPopupButton    int // bankmain:popup_button_out
	components         map[string]int
	if1, if2, if3, if4 int
	noteVarbit         int // bank_withdrawnotes
	insertVarbit       int // bank_insertmode
	quantityVarbit     int // bank_quantity_type
	requestedVarbit    int // bank_requestedquantity
	editedVarbit       int // gim_shared_bank_hasedited
	groupInv           int // inv_group_temp
	playerInv          int // inv_player_temp
}

// batch8bFallbackIDs carries the literals upstream or
// the Go bank already names; the rest stay unresolved
// until definitions are installed.
func batch8bFallbackIDs() batch8bIDs {
	// Cache-read rev-242 values (TestBatch8BCacheLeg);
	// SetDefinitionsBatch8B re-resolves every one by
	// gameval name when wired.
	return batch8bIDs{
		main: 724, side: 725,
		mainModal: (161 << 16) | 16, sideModal: (161 << 16) | 74,
		sideItems: (725 << 16) | 0, universe: (724 << 16) | 1,
		popup:             (724 << 16) | 29,
		bankStorageButton: (12 << 16) | 125,
		bankPopupButton:   (12 << 16) | 52,
		components: map[string]int{
			"items": (724 << 16) | 10, "depositinv": (724 << 16) | 18,
			"compress": (724 << 16) | 14, "save_button": (724 << 16) | 27,
			"close": (724 << 16) | 3, "main_bank": (724 << 16) | 9,
			"storage_unlocks": (724 << 16) | 12,
			"swap_insert":     (724 << 16) | 21, "note": (724 << 16) | 23,
			"quantity1": (724 << 16) | 31, "quantity5": (724 << 16) | 33,
			"quantity10": (724 << 16) | 35, "quantityx": (724 << 16) | 37,
			"quantityall": (724 << 16) | 39,
		},
		if1: 261, if2: 262, if3: 263, if4: 264,
		noteVarbit:      3958,
		insertVarbit:    3959,
		quantityVarbit:  6590,
		requestedVarbit: game.BankRequestedQuantityVarbit,
		editedVarbit:    4602,
		groupInv:        659, playerInv: 660,
	}
}

// batch8bRecord is one group's stored row (Store): up to
// MAX_CAPACITY slots, ended the ms the group ended (0
// while it lasts).
type batch8bRecord struct {
	slots []*GroupStorageItem
	ended int64
}

// batch8bSession is Session's working copy set: the
// storage and backpack copies, their baselines, and the
// access/limit the interface shows.
type batch8bSession struct {
	player    *game.Player
	groupID   int
	name      string
	access    int
	fromBank  bool
	capacity  int
	limit     *int
	storage   []*GroupStorageItem
	inventory []*game.Item
	baseStore string
	baseInv   string
	edited    bool
}

type batch8bState struct {
	api  *plugins.Api
	emit func(name string, payload any)

	defs          *cache.CacheDefinitions
	ids           batch8bIDs
	membersWorld  bool
	onlinePlayers func() []*game.Player

	mu       sync.Mutex
	sessions map[*game.Player]*batch8bSession
	locks    map[int]*batch8bSession
	loaded   bool
	records  map[int]*batch8bRecord

	// Test seams; nil means the live route.
	fileFn        func() string
	membersItemFn func(id int) bool
	nowFn         func() int64
	logFn         func(format string, args ...any)
}

func newBatch8bState() *batch8bState {
	return &batch8bState{
		ids:      batch8bFallbackIDs(),
		sessions: map[*game.Player]*batch8bSession{},
		locks:    map[int]*batch8bSession{},
		records:  map[int]*batch8bRecord{},
	}
}

var batch8b = newBatch8bState()

func (s *batch8bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch8bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch8bState) logf(format string, args ...any) {
	if s.logFn != nil {
		s.logFn(format, args...)
		return
	}
	if s.api != nil && s.api.Core() != nil && s.api.Core().Logger() != nil {
		s.api.Core().Logger().Printf(format, args...)
	}
}

// SetDefinitionsBatch8B installs the cache definitions
// the shared_bank gamevals and members'-item reads
// resolve through. The coordinator wiring must call it
// before hub Load; unwired, the interface cannot open.
func SetDefinitionsBatch8B(defs *cache.CacheDefinitions) {
	batch8b.defs = defs
	batch8b.ids = batch8bFallbackIDs()
	if defs == nil {
		return
	}
	ids := &batch8b.ids
	if id, ok, err := defs.GetInterfaceId("shared_bank"); err == nil && ok {
		ids.main = id
	}
	if id, ok, err := defs.GetInterfaceId("shared_bank_side"); err == nil && ok {
		ids.side = id
	}
	component := func(name string, dst *int) {
		if id, ok, err := defs.GetComponentId(name); err == nil && ok {
			*dst = id
		}
	}
	component("toplevel_osrs_stretch:mainmodal", &ids.mainModal)
	component("toplevel_osrs_stretch:sidemodal", &ids.sideModal)
	component("shared_bank_side:items", &ids.sideItems)
	component("shared_bank:universe", &ids.universe)
	component("shared_bank:popup", &ids.popup)
	component("bankmain:gim_storage", &ids.bankStorageButton)
	component("bankmain:popup_button_out", &ids.bankPopupButton)
	for _, name := range batch8bButtons {
		var uid int
		component("shared_bank:"+name, &uid)
		if uid != 0 {
			ids.components[name] = uid
		}
	}
	varp := func(name string, dst *int) {
		if id, ok, err := defs.GetVarpId(name); err == nil && ok {
			*dst = id
		}
	}
	varp("if1", &ids.if1)
	varp("if2", &ids.if2)
	varp("if3", &ids.if3)
	varp("if4", &ids.if4)
	varbit := func(name string, dst *int) {
		if id, ok, err := defs.GetVarbitId(name); err == nil && ok {
			*dst = id
		}
	}
	varbit("bank_withdrawnotes", &ids.noteVarbit)
	varbit("bank_insertmode", &ids.insertVarbit)
	varbit("bank_quantity_type", &ids.quantityVarbit)
	varbit("bank_requestedquantity", &ids.requestedVarbit)
	varbit("gim_shared_bank_hasedited", &ids.editedVarbit)
	inventory := func(name string, dst *int) {
		if id, ok, err := defs.GetInventoryId(name); err == nil && ok {
			*dst = id
		}
	}
	inventory("inv_group_temp", &ids.groupInv)
	inventory("inv_player_temp", &ids.playerInv)
}

// SetBatch8BMembersWorld installs the members-world flag
// (upstream WorldDefinition.isMembersWorld()). The
// coordinator must call it before hub Load; the default
// is a free-to-play world.
func SetBatch8BMembersWorld(members bool) { batch8b.membersWorld = members }

// SetBatch8BOnlinePlayers installs the online-player
// list Session.holder checks a lock holder against
// (upstream World.getPlayers()). Optional: unwired, a
// holder is taken as present.
func SetBatch8BOnlinePlayers(fn func() []*game.Player) {
	batch8b.onlinePlayers = fn
}

func init() {
	plugins.Register(GroupStoragePlugin)
}

// GroupStoragePlugin is the GroupStorage entry: Group
// Ironman's shared group storage at the Group storage
// chests. Not members-gated upstream: the interface
// loads on free-to-play worlds, where members' items
// are fixed in place.
var GroupStoragePlugin = plugins.Plugin{
	Name:        "GroupStorage",
	Description: "Group Ironman's shared group storage at the Group storage chests: 80 spaces (up to 200 with unlocks), one member at a time, Save to keep changes, deposit-only for leavers, members' items fixed on free-to-play worlds.",
	Register: func(api *plugins.Api) {
		batch8b.attach(api)
		api.OnCustomEvent("grouping:storage", batch8b.batch8bOpenEvent)
		api.OnCustomEvent("grouping:can-end", batch8b.batch8bCanEndEvent)
		api.OnCustomEvent("group-storage:amount", batch8b.batch8bAnswerAmountEvent)
		api.OnCustomEvent("group-storage:popup-closed", batch8b.batch8bPopupClosedEvent)
		api.OnCustomEvent("grouping:changed", batch8b.batch8bGroupChangedEvent)
		api.OnCustomEvent("interface:closed", batch8b.batch8bInterfaceClosedEvent)
		api.OnCustomEvent("player:widget-action", batch8b.batch8bWidgetActionEvent)
		api.OnInterfaceActionClick(batch8b.batch8bClick)
		api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
			if ev != nil {
				batch8b.batch8bEndSession(ev.Player)
			}
		})
	},
}

// --- payload parsing -------------------------------------------------
//
// Incoming payloads arrive as map[string]any (Grouping's
// Go shape) or as the typed structs above; both parse to
// the same fields. Numbers accept the int/float shapes a
// map payload carries.

func batch8bNum(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return int(n), true
	case json.Number:
		if v, err := n.Int64(); err == nil {
			return int(v), true
		}
	}
	return 0, false
}

func batch8bMap(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

// batch8bGroup is the parsed Grouping snapshot this
// entry reads: id, ironman, and the members' leaving
// flags by name.
type batch8bGroup struct {
	id      int
	ironman bool
	members []batch8bMember
}

type batch8bMember struct {
	name    string
	leaving bool
}

func batch8bParseGroup(value any) *batch8bGroup {
	m := batch8bMap(value)
	if m == nil {
		return nil
	}
	id, ok := batch8bNum(m["id"])
	if !ok {
		return nil
	}
	group := &batch8bGroup{id: id, ironman: m["ironman"] == true}
	switch members := m["members"].(type) {
	case []map[string]any:
		for _, member := range members {
			group.members = append(group.members, batch8bParseMember(member))
		}
	case []any:
		for _, member := range members {
			group.members = append(group.members, batch8bParseMember(batch8bMap(member)))
		}
	}
	return group
}

func batch8bParseMember(m map[string]any) batch8bMember {
	if m == nil {
		return batch8bMember{}
	}
	name, _ := m["name"].(string)
	return batch8bMember{name: name, leaving: m["leaving"] == true}
}

// memberOf is the player's own member row: the request's
// member when carried, else the snapshot row with the
// player's username.
func (g *batch8bGroup) memberOf(p *game.Player, carried map[string]any) *batch8bMember {
	if carried != nil {
		member := batch8bParseMember(carried)
		return &member
	}
	if g == nil || p == nil {
		return nil
	}
	for i := range g.members {
		if strings.EqualFold(g.members[i].name, p.Username) {
			return &g.members[i]
		}
	}
	return nil
}

// allLeaving is Access.allLeaving: every member in their
// leaving period, so even a deposit is refused.
func (g *batch8bGroup) allLeaving() bool {
	if g == nil || len(g.members) == 0 {
		return false
	}
	for _, member := range g.members {
		if !member.leaving {
			return false
		}
	}
	return true
}

// --- Store -----------------------------------------------------------
//
// Every group's storage, written whole to
// data/saves/group-storage.json (OSRS_GROUP_STORAGE_FILE
// overrides it) at each save, atomically through a
// temporary file, in upstream's record shape. Nothing is
// thrown away: an ended group with items keeps its
// record, marked ended.

func (s *batch8bState) batch8bFile() string {
	if s.fileFn != nil {
		return s.fileFn()
	}
	if file := os.Getenv("OSRS_GROUP_STORAGE_FILE"); file != "" {
		return file
	}
	return filepath.Join("data", "saves", "group-storage.json")
}

func (s *batch8bState) batch8bNow() int64 {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now().UnixMilli()
}

func batch8bEmptySlots(length int) []*GroupStorageItem {
	return make([]*GroupStorageItem, length)
}

// batch8bLoadLocked reads the store once; a file that
// can't be read keeps failing, so save can't replace it
// (Store.load). Caller holds s.mu.
func (s *batch8bState) batch8bLoadLocked() error {
	if s.loaded {
		return nil
	}
	raw, err := os.ReadFile(s.batch8bFile())
	if err != nil {
		if os.IsNotExist(err) {
			s.loaded = true
			return nil
		}
		return err
	}
	var saved struct {
		Storages []struct {
			GroupID int      `json:"groupId"`
			Items   [][3]int `json:"items"`
			Ended   int64    `json:"ended"`
		} `json:"storages"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return err
	}
	loaded := map[int]*batch8bRecord{}
	for _, record := range saved.Storages {
		slots := batch8bEmptySlots(batch8bMaxCapacity)
		for _, entry := range record.Items {
			if len(entry) < 3 {
				continue
			}
			slot, id, amount := entry[0], entry[1], entry[2]
			if slot >= 0 && slot < batch8bMaxCapacity && id > 0 && amount > 0 {
				slots[slot] = &GroupStorageItem{ID: id, Amount: amount}
			}
		}
		loaded[record.GroupID] = &batch8bRecord{slots: slots, ended: record.Ended}
	}
	s.records = loaded
	s.loaded = true
	return nil
}

// batch8bSaveLocked writes the whole store atomically:
// empty storages drop out, the rest serialise in group
// id order. Caller holds s.mu.
func (s *batch8bState) batch8bSaveLocked() error {
	if err := s.batch8bLoadLocked(); err != nil {
		return err
	}
	type record struct {
		GroupID int      `json:"groupId"`
		Items   [][3]int `json:"items"`
		Ended   int64    `json:"ended,omitempty"`
	}
	ids := make([]int, 0, len(s.records))
	for id, rec := range s.records {
		for _, item := range rec.slots {
			if item != nil {
				ids = append(ids, id)
				break
			}
		}
	}
	sort.Ints(ids)
	records := []record{}
	for _, id := range ids {
		rec := s.records[id]
		out := record{GroupID: id, Items: [][3]int{}, Ended: rec.ended}
		for slot, item := range rec.slots {
			if item != nil {
				out.Items = append(out.Items, [3]int{slot, item.ID, item.Amount})
			}
		}
		records = append(records, out)
	}
	raw, err := json.MarshalIndent(map[string]any{"storages": records}, "", "  ")
	if err != nil {
		return err
	}
	target := s.batch8bFile()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	temporary := target + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

// batch8bSlotsOf is Store.slotsOf: a copy of the group's
// slots, size of them (CAPACITY at least), or more when
// items sit further on.
func (s *batch8bState) batch8bSlotsOf(groupID, size int) ([]*GroupStorageItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.batch8bLoadLocked(); err != nil {
		return nil, err
	}
	var stored []*GroupStorageItem
	if rec := s.records[groupID]; rec != nil {
		stored = rec.slots
	}
	last := -1
	for slot, item := range stored {
		if item != nil {
			last = slot
		}
	}
	length := size
	if length < batch8bCapacity {
		length = batch8bCapacity
	}
	if length < last+1 {
		length = last + 1
	}
	if length > batch8bMaxCapacity {
		length = batch8bMaxCapacity
	}
	out := batch8bEmptySlots(length)
	for slot := 0; slot < length && slot < len(stored); slot++ {
		if stored[slot] != nil {
			item := *stored[slot]
			out[slot] = &item
		}
	}
	return out, nil
}

func (s *batch8bState) batch8bIsEmpty(groupID int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.batch8bLoadLocked(); err != nil {
		return false, err
	}
	if rec := s.records[groupID]; rec != nil {
		for _, item := range rec.slots {
			if item != nil {
				return false, nil
			}
		}
	}
	return true, nil
}

// batch8bCommit is Store.commit: replaces the group's
// slots and saves.
func (s *batch8bState) batch8bCommit(groupID int, slots []*GroupStorageItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.batch8bLoadLocked(); err != nil {
		return err
	}
	kept := batch8bEmptySlots(batch8bMaxCapacity)
	for slot, item := range slots {
		if slot >= batch8bMaxCapacity {
			break
		}
		if item != nil && item.Amount > 0 {
			kept[slot] = &GroupStorageItem{ID: item.ID, Amount: item.Amount}
		}
	}
	s.records[groupID] = &batch8bRecord{slots: kept}
	return s.batch8bSaveLocked()
}

// batch8bEndStore is Store.end: an empty storage goes,
// one with items is kept and marked ended.
func (s *batch8bState) batch8bEndStore(groupID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.batch8bLoadLocked(); err != nil {
		s.logf("GroupStorage: store load failed: %v", err)
		return
	}
	rec := s.records[groupID]
	if rec == nil {
		return
	}
	held := false
	for _, item := range rec.slots {
		if item != nil {
			held = true
			break
		}
	}
	if held {
		rec.ended = s.batch8bNow()
	} else {
		delete(s.records, groupID)
	}
	if err := s.batch8bSaveLocked(); err != nil {
		s.logf("GroupStorage: store save failed: %v", err)
	}
}

// batch8bEndedAt is Store.endedAt (the _test surface).
func (s *batch8bState) batch8bEndedAt(groupID int) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.batch8bLoadLocked(); err != nil {
		return 0
	}
	if rec := s.records[groupID]; rec != nil {
		return rec.ended
	}
	return 0
}

// --- Session ---------------------------------------------------------
//
// Who has a group's storage open, and their working
// copies. One member at a time: the session is the lock.

func batch8bCopyItems(items []game.Item) []*game.Item {
	out := make([]*game.Item, len(items))
	for i, item := range items {
		if item.ID() > 0 && item.Amount() > 0 {
			clone := item.Clone()
			out[i] = &clone
		}
	}
	return out
}

// Fingerprints: every slot's id, amount and per-item
// data, to tell whether two copies are the same.
func batch8bFingerprintItems(items []game.Item) string {
	rows := make([]any, len(items))
	for i, item := range items {
		if item.ID() > 0 && item.Amount() > 0 {
			var meta any
			if m := item.Meta(); m != nil {
				meta = m
			}
			rows[i] = []any{item.ID(), item.Amount(), meta}
		}
	}
	raw, _ := json.Marshal(rows)
	return string(raw)
}

func batch8bFingerprintSlots(slots []*GroupStorageItem) string {
	rows := make([]any, len(slots))
	for i, item := range slots {
		if item != nil {
			rows[i] = []any{item.ID, item.Amount}
		}
	}
	raw, _ := json.Marshal(rows)
	return string(raw)
}

// batch8bRefill copies the saved storage and the
// backpack afresh, and takes their fingerprints.
func (s *batch8bState) batch8bRefill(sess *batch8bSession) error {
	storage, err := s.batch8bSlotsOf(sess.groupID, sess.capacity)
	if err != nil {
		return err
	}
	sess.storage = storage
	items := sess.player.Inventory().Items()
	sess.inventory = batch8bCopyItems(items)
	sess.baseStore = batch8bFingerprintSlots(sess.storage)
	sess.baseInv = batch8bFingerprintItems(items)
	sess.edited = false
	return nil
}

// batch8bHolder is Session.holder: the group's session,
// if its holder still has it open; a stale one is
// dropped.
func (s *batch8bState) batch8bHolder(groupID int) *batch8bSession {
	s.mu.Lock()
	sess := s.locks[groupID]
	current := sess != nil && s.sessions[sess.player] == sess
	s.mu.Unlock()
	if sess == nil {
		return nil
	}
	if current && s.batch8bIsOnline(sess.player) {
		return sess
	}
	s.batch8bEndSession(sess.player)
	return nil
}

func (s *batch8bState) batch8bIsOnline(p *game.Player) bool {
	if s.onlinePlayers == nil {
		return true
	}
	for _, other := range s.onlinePlayers() {
		if other == p {
			return true
		}
	}
	return false
}

// batch8bBegin is Session.begin.
func (s *batch8bState) batch8bBegin(p *game.Player, groupID int, name string,
	access int, fromBank bool, capacity int) (*batch8bSession, error) {
	s.batch8bEndSession(p)
	sess := &batch8bSession{
		player: p, groupID: groupID, name: name, access: access,
		fromBank: fromBank, capacity: capacity,
	}
	if err := s.batch8bRefill(sess); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.sessions[p] = sess
	s.locks[groupID] = sess
	s.mu.Unlock()
	return sess, nil
}

func (s *batch8bState) batch8bCurrent(p *game.Player) *batch8bSession {
	if p == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[p]
}

// batch8bEndSession is Session.end: ends the player's
// session, keeping nothing.
func (s *batch8bState) batch8bEndSession(p *game.Player) *batch8bSession {
	if p == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.sessions[p]
	if sess == nil {
		return nil
	}
	delete(s.sessions, p)
	if s.locks[sess.groupID] == sess {
		delete(s.locks, sess.groupID)
	}
	return sess
}

// --- Access ----------------------------------------------------------
//
// Who gets into a group's storage, and saving what they
// did there.

func (s *batch8bState) batch8bIsGroupIronman(p *game.Player) bool {
	query := map[string]any{"player": p, "mode": "none"}
	s.emitEvent("ironman:mode", query)
	mode, _ := query["mode"].(string)
	return batch8bGroupIronmanModes[mode]
}

// batch8bGroupingGet asks Grouping who the player is
// with now ("grouping:get").
func (s *batch8bState) batch8bGroupingGet(p *game.Player) (*batch8bGroup, map[string]any) {
	query := map[string]any{"player": p}
	s.emitEvent("grouping:get", query)
	return batch8bParseGroup(query["group"]), batch8bMap(query["member"])
}

// batch8bAccessOf is Access.accessOf: the access the
// store gives this player to group groupID now.
func (s *batch8bState) batch8bAccessOf(p *game.Player, groupID int) int {
	group, carried := s.batch8bGroupingGet(p)
	if group == nil || group.id != groupID || !group.ironman ||
		!s.batch8bIsGroupIronman(p) {
		return batch8bAccessNone
	}
	if group.allLeaving() {
		return batch8bAccessNone
	}
	if member := group.memberOf(p, carried); member != nil && member.leaving {
		return batch8bAccessDepositOnly
	}
	return batch8bAccessFull
}

// batch8bAnswerAmountEvent is "group-storage:amount".
func (s *batch8bState) batch8bAnswerAmountEvent(payload any) {
	switch ev := payload.(type) {
	case *GroupStorageAmountEvent:
		if ev != nil {
			ev.Amount += s.batch8bAmountHeld(ev.Player, ev.ItemID, true)
		}
	case map[string]any:
		p, _ := ev["player"].(*game.Player)
		itemID, ok := batch8bNum(ev["itemId"])
		if p == nil || !ok {
			return
		}
		amount, _ := batch8bNum(ev["amount"])
		ev["amount"] = amount + s.batch8bAmountHeld(p, itemID, true)
	}
}

// batch8bAmountHeld counts itemID in the saved storage
// of the player's Group Ironman group (what a Save last
// wrote, not an open session's copies).
func (s *batch8bState) batch8bAmountHeld(p *game.Player, itemID int, integer bool) int {
	if p == nil || !integer {
		return 0
	}
	group, _ := s.batch8bGroupingGet(p)
	if group == nil || !group.ironman {
		return 0
	}
	slots, err := s.batch8bSlotsOf(group.id, batch8bCapacity)
	if err != nil {
		s.logf("GroupStorage: store load failed: %v", err)
		return 0
	}
	held := 0
	for _, item := range slots {
		if item != nil && item.ID == itemID {
			held += item.Amount
		}
	}
	return held
}

// batch8bOpenEvent is "grouping:storage": opens the
// storage, or says why not.
func (s *batch8bState) batch8bOpenEvent(payload any) {
	switch ev := payload.(type) {
	case *GroupStorageStorageEvent:
		if ev == nil {
			return
		}
		ev.Handled = true
		s.batch8bOpen(ev.Player, batch8bParseGroup(ev.Group), ev.Member, ev.FromBank)
	case map[string]any:
		ev["handled"] = true
		p, _ := ev["player"].(*game.Player)
		s.batch8bOpen(p, batch8bParseGroup(ev["group"]),
			batch8bMap(ev["member"]), ev["fromBank"] == true)
	}
}

func (s *batch8bState) batch8bOpen(p *game.Player, group *batch8bGroup,
	carried map[string]any, fromBank bool) {
	if p == nil {
		return
	}
	if group == nil || !group.ironman || !s.batch8bIsGroupIronman(p) {
		p.SendMessage(batch8bMsgNotIronman)
		return
	}
	if group.allLeaving() {
		p.SendMessage(batch8bMsgAllLeaving)
		return
	}
	if holder := s.batch8bHolder(group.id); holder != nil && holder.player != p {
		p.SendMessage(fmt.Sprintf("%s is using the group storage.", holder.name))
		return
	}
	member := group.memberOf(p, carried)
	access := batch8bAccessFull
	name := p.Username
	if member != nil {
		if member.leaving {
			access = batch8bAccessDepositOnly
		}
		if member.name != "" {
			name = member.name
		}
	}
	capacity := s.batch8bCapacityOf(p, group.id)
	sess, err := s.batch8bBegin(p, group.id, name, access, fromBank, capacity)
	if err != nil {
		s.logf("GroupStorage: store load failed: %v", err)
		return
	}
	sess.limit = s.batch8bLimitOf(p, group.id)
	if !s.batch8bViewOpen(p, sess) {
		s.batch8bEndSession(p)
	}
}

// batch8bOpenFromBank is the bank's Group Storage
// button: the store says which group, as at a chest.
func (s *batch8bState) batch8bOpenFromBank(p *game.Player) {
	group, carried := s.batch8bGroupingGet(p)
	if group == nil {
		p.SendMessage(batch8bMsgNotMember)
		return
	}
	s.batch8bOpen(p, group, carried, true)
}

// batch8bBackToBank is "Back to bank": what was changed
// is saved, as by Save and Close, then the bank opens.
func (s *batch8bState) batch8bBackToBank(p *game.Player) {
	sess := s.batch8bCurrent(p)
	if sess == nil || !sess.fromBank || !s.batch8bSave(p, true) {
		return
	}
	game.BankOpen(p)
}

// batch8bLive is Access.live: the player's session while
// it may still be used; otherwise it ends and the
// interface closes.
func (s *batch8bState) batch8bLive(p *game.Player) *batch8bSession {
	sess := s.batch8bCurrent(p)
	if sess == nil {
		return nil
	}
	access := s.batch8bAccessOf(p, sess.groupID)
	if access == batch8bAccessNone || !s.batch8bViewIsOpen(p) {
		message := ""
		if access == batch8bAccessNone {
			message = batch8bMsgNoAccess
		}
		s.batch8bDiscard(p, message)
		return nil
	}
	if access != sess.access {
		sess.access = access
		s.batch8bViewSendAccess(p, sess)
	}
	return sess
}

func (s *batch8bState) batch8bDiscard(p *game.Player, message string) {
	if s.batch8bEndSession(p) == nil {
		return
	}
	if message != "" {
		p.SendMessage(message)
	}
	s.batch8bViewClose(p)
}

// batch8bCapacityOf asks content how many spaces the
// group has ("group-storage:capacity"), clamped to
// CAPACITY..MAX_CAPACITY.
func (s *batch8bState) batch8bCapacityOf(p *game.Player, groupID int) int {
	request := map[string]any{
		"player": p, "groupId": groupID, "capacity": batch8bCapacity,
	}
	s.emitEvent("group-storage:capacity", request)
	capacity, ok := batch8bNum(request["capacity"])
	if !ok {
		return batch8bCapacity
	}
	if capacity < batch8bCapacity {
		return batch8bCapacity
	}
	if capacity > batch8bMaxCapacity {
		return batch8bMaxCapacity
	}
	return capacity
}

// batch8bLimitOf asks content what the player may still
// take out, coins' worth ("group-storage:limit"), or
// nil for no limit.
func (s *batch8bState) batch8bLimitOf(p *game.Player, groupID int) *int {
	request := map[string]any{
		"player": p, "groupId": groupID, "remaining": nil,
	}
	s.emitEvent("group-storage:limit", request)
	remaining, ok := batch8bNum(request["remaining"])
	if !ok {
		return nil
	}
	return &remaining
}

// batch8bTakenOut is what the session takes out of
// storage, by item in first-seen slot order (moving
// slots isn't taking).
func (s *batch8bState) batch8bTakenOut(sess *batch8bSession) []GroupStorageItem {
	before, err := s.batch8bSlotsOf(sess.groupID, batch8bCapacity)
	if err != nil {
		return nil
	}
	totals := func(slots []*GroupStorageItem) (map[int]int, []int) {
		sums := map[int]int{}
		order := []int{}
		for _, item := range slots {
			if item == nil {
				continue
			}
			if _, seen := sums[item.ID]; !seen {
				order = append(order, item.ID)
			}
			sums[item.ID] += item.Amount
		}
		return sums, order
	}
	beforeSums, order := totals(before)
	afterSums, _ := totals(sess.storage)
	taken := []GroupStorageItem{}
	for _, id := range order {
		if afterSums[id] < beforeSums[id] {
			taken = append(taken, GroupStorageItem{
				ID: id, Amount: beforeSums[id] - afterSums[id],
			})
		}
	}
	return taken
}

// batch8bSave is Save / Save and Close: writes the
// copies if nothing changed behind them.
func (s *batch8bState) batch8bSave(p *game.Player, closeAfter bool) bool {
	sess := s.batch8bLive(p)
	if sess == nil {
		return false
	}
	if sess.edited {
		stored, err := s.batch8bSlotsOf(sess.groupID, sess.capacity)
		if err != nil {
			s.logf("GroupStorage: store load failed: %v", err)
			return false
		}
		backpack := batch8bFingerprintItems(p.Inventory().Items())
		if backpack != sess.baseInv ||
			batch8bFingerprintSlots(stored) != sess.baseStore {
			p.SendMessage(batch8bMsgChanged)
			s.batch8bRefillAndRefresh(p, sess)
			return false
		}
		taken := s.batch8bTakenOut(sess)
		if sess.access != batch8bAccessFull && len(taken) > 0 {
			p.SendMessage(batch8bMsgDepositOnly)
			s.batch8bRefillAndRefresh(p, sess)
			return false
		}
		if len(taken) > 0 {
			check := map[string]any{
				"player": p, "groupId": sess.groupID,
				"items": taken, "allowed": true, "reason": nil,
			}
			s.emitEvent("group-storage:can-withdraw", check)
			if check["allowed"] == false {
				if reason, _ := check["reason"].(string); reason != "" {
					p.SendMessage(reason)
				}
				s.batch8bRefillAndRefresh(p, sess)
				return false
			}
		}
		if err := s.batch8bCommit(sess.groupID, sess.storage); err != nil {
			s.logf("GroupStorage: store save failed: %v", err)
			return false
		}
		items := make([]game.Item, len(sess.inventory))
		for i, item := range sess.inventory {
			if item != nil {
				items[i] = item.Clone()
			} else {
				items[i] = game.NewItem(-1, 0)
			}
		}
		p.Inventory().SetItems(items)
		p.Inventory().RefreshItems()
		if len(taken) > 0 {
			s.emitEvent("group-storage:withdrawn", map[string]any{
				"player": p, "groupId": sess.groupID, "items": taken,
			})
		}
		s.emitEvent("persistence:save", map[string]any{
			"player": p, "reason": "group-storage",
		})
		if err := s.batch8bRefill(sess); err != nil {
			s.logf("GroupStorage: store load failed: %v", err)
			return false
		}
		sess.limit = s.batch8bLimitOf(p, sess.groupID)
		s.batch8bViewSendLimit(p, sess)
	}
	if closeAfter {
		s.batch8bDiscard(p, "")
	} else {
		s.batch8bViewRefresh(p, sess)
	}
	return true
}

func (s *batch8bState) batch8bRefillAndRefresh(p *game.Player, sess *batch8bSession) {
	if err := s.batch8bRefill(sess); err != nil {
		s.logf("GroupStorage: store load failed: %v", err)
		return
	}
	s.batch8bViewRefresh(p, sess)
}

// batch8bPopupClosedEvent is
// "group-storage:popup-closed": the storage's own varps
// again, under a closed popup.
func (s *batch8bState) batch8bPopupClosedEvent(payload any) {
	var p *game.Player
	switch ev := payload.(type) {
	case *GroupStoragePopupClosedEvent:
		if ev != nil {
			p = ev.Player
		}
	case map[string]any:
		p, _ = ev["player"].(*game.Player)
	}
	if sess := s.batch8bCurrent(p); sess != nil {
		s.batch8bViewSendScratchVarps(p, sess)
	}
}

// batch8bCanEndEvent is "grouping:can-end": a group
// whose storage holds items stays.
func (s *batch8bState) batch8bCanEndEvent(payload any) {
	switch ev := payload.(type) {
	case *GroupStorageCanEndEvent:
		if ev != nil && !s.batch8bCanEnd(ev.GroupID) {
			ev.Allowed = false
			ev.Reason = batch8bMsgNotEmpty
		}
	case map[string]any:
		groupID, ok := batch8bNum(ev["groupId"])
		if ok && !s.batch8bCanEnd(groupID) {
			ev["allowed"] = false
			ev["reason"] = batch8bMsgNotEmpty
		}
	}
}

func (s *batch8bState) batch8bCanEnd(groupID int) bool {
	empty, err := s.batch8bIsEmpty(groupID)
	if err != nil {
		s.logf("GroupStorage: store load failed: %v", err)
		return false
	}
	return empty
}

// batch8bGroupChangedEvent is "grouping:changed": an
// ended group's storage is closed and ended; a removed
// member is shut out.
func (s *batch8bState) batch8bGroupChangedEvent(payload any) {
	var changeType string
	var groupID int
	var ok bool
	switch ev := payload.(type) {
	case *GroupStorageChangedEvent:
		if ev == nil {
			return
		}
		changeType, groupID, ok = ev.Type, ev.GroupID, true
	case map[string]any:
		changeType, _ = ev["type"].(string)
		groupID, ok = batch8bNum(ev["groupId"])
	}
	if !ok {
		return
	}
	if sess := s.batch8bHolder(groupID); sess != nil {
		if changeType == "disbanded" {
			s.batch8bDiscard(sess.player, batch8bMsgNoAccess)
		} else {
			s.batch8bLive(sess.player)
		}
	}
	if changeType == "disbanded" {
		s.batch8bEndStore(groupID)
	}
}

// batch8bInterfaceClosedEvent is "interface:closed": the
// storage closed by any route; whatever wasn't saved is
// dropped.
func (s *batch8bState) batch8bInterfaceClosedEvent(payload any) {
	var p *game.Player
	var interfaceID int
	switch ev := payload.(type) {
	case game.InterfaceClosedEvent:
		p, interfaceID = ev.Player, ev.InterfaceID
	case *game.InterfaceClosedEvent:
		if ev != nil {
			p, interfaceID = ev.Player, ev.InterfaceID
		}
	case map[string]any:
		p, _ = ev["player"].(*game.Player)
		interfaceID, _ = batch8bNum(ev["interfaceId"])
	}
	if interfaceID == s.ids.main {
		s.batch8bEndSession(p)
	}
}

// --- Items -----------------------------------------------------------
//
// Moving items between the two working copies. As the
// bank: a noted item is stored unnoted, everything
// stacks in storage, and a withdrawal comes out noted
// when the bank's note mode is on and the item has a
// note. Unlike the bank, a withdrawn slot stays empty
// until "Shuffle items up". Tradeable items only, and
// none with per-item data; on a free-to-play world
// members' items can't move either way.

type batch8bMoveResult struct {
	moved   int
	message string
}

func (s *batch8bState) batch8bDefs(p *game.Player) game.ItemDefinitionSource {
	if p == nil {
		return nil
	}
	return p.ItemDefinitions()
}

func (s *batch8bState) batch8bUnNote(p *game.Player, id int) int {
	if defs := s.batch8bDefs(p); defs != nil {
		return defs.UnNote(id)
	}
	return id
}

func (s *batch8bState) batch8bIsMembersItem(id int) bool {
	if s.membersItemFn != nil {
		return s.membersItemFn(id)
	}
	if s.defs == nil || id < 0 || id >= s.defs.GetCounts().Items {
		return false
	}
	item := s.defs.GetItem(id)
	return item != nil && item.IsMembers
}

// batch8bRefusal is Items.refusal: why the item can't be
// moved in or out of storage here, or "".
func (s *batch8bState) batch8bRefusal(p *game.Player, item *game.Item) string {
	base := s.batch8bUnNote(p, item.ID())
	defs := s.batch8bDefs(p)
	if defs == nil || !defs.IsTradeable(base) || item.Meta() != nil {
		return batch8bMsgNotStorable
	}
	if !s.membersWorld && s.batch8bIsMembersItem(base) {
		return batch8bMsgMembers
	}
	return ""
}

// batch8bNotedOf is Items.notedOf: the noted id a
// withdrawal of id comes out as, when it has one.
func (s *batch8bState) batch8bNotedOf(p *game.Player, id int) int {
	defs := s.batch8bDefs(p)
	if defs == nil {
		return -1
	}
	notes, ok := defs.(game.ItemNoteIDSource)
	if !ok {
		return -1
	}
	noteID := notes.NoteID(id)
	if noteID < 0 || !defs.IsNoted(noteID) {
		return -1
	}
	if !strings.EqualFold(p.ItemName(noteID), p.ItemName(id)) {
		return -1
	}
	return noteID
}

func (s *batch8bState) batch8bStacks(p *game.Player, id int) bool {
	defs := s.batch8bDefs(p)
	return defs != nil && (defs.IsStackable(id) || defs.IsNoted(id))
}

// batch8bDeposit is Items.deposit.
func (s *batch8bState) batch8bDeposit(p *game.Player, sess *batch8bSession,
	slot, requested int) batch8bMoveResult {
	if slot < 0 || slot >= len(sess.inventory) {
		return batch8bMoveResult{}
	}
	item := sess.inventory[slot]
	if item == nil || requested <= 0 {
		return batch8bMoveResult{}
	}
	if message := s.batch8bRefusal(p, item); message != "" {
		return batch8bMoveResult{message: message}
	}
	id := item.ID()
	base := s.batch8bUnNote(p, id)
	target := -1
	for i, entry := range sess.storage {
		if entry != nil && entry.ID == base {
			target = i
			break
		}
	}
	if target < 0 {
		for i, entry := range sess.storage {
			if entry == nil {
				target = i
				break
			}
		}
	}
	if target < 0 {
		return batch8bMoveResult{message: batch8bMsgFull}
	}
	stored := 0
	if sess.storage[target] != nil {
		stored = sess.storage[target].Amount
	}
	// The clicked slot first, then the same item's other
	// slots (unstackables sit one to a slot).
	slots := []int{slot}
	for i := range sess.inventory {
		if i != slot {
			slots = append(slots, i)
		}
	}
	left := requested
	if room := batch8bMaxAmount - stored; left > room {
		left = room
	}
	moved := 0
	for _, index := range slots {
		if left <= 0 {
			break
		}
		held := sess.inventory[index]
		if held == nil || held.ID() != id || held.Meta() != nil {
			continue
		}
		count := left
		if count > held.Amount() {
			count = held.Amount()
		}
		if count >= held.Amount() {
			sess.inventory[index] = nil
		} else {
			held.SetAmount(held.Amount() - count)
		}
		left -= count
		moved += count
	}
	if moved > 0 {
		sess.storage[target] = &GroupStorageItem{ID: base, Amount: stored + moved}
		return batch8bMoveResult{moved: moved}
	}
	return batch8bMoveResult{message: batch8bMsgFull}
}

// batch8bDepositAll is Items.depositAll: every item that
// may go in; the first refusal is the one said.
func (s *batch8bState) batch8bDepositAll(p *game.Player, sess *batch8bSession) batch8bMoveResult {
	result := batch8bMoveResult{}
	for slot := range sess.inventory {
		if sess.inventory[slot] == nil {
			continue
		}
		one := s.batch8bDeposit(p, sess, slot, batch8bMaxAmount)
		result.moved += one.moved
		if result.message == "" {
			result.message = one.message
		}
	}
	return result
}

// batch8bWithdraw is Items.withdraw.
func (s *batch8bState) batch8bWithdraw(p *game.Player, sess *batch8bSession,
	slot, requested int, noted bool) batch8bMoveResult {
	if slot < 0 || slot >= len(sess.storage) {
		return batch8bMoveResult{}
	}
	entry := sess.storage[slot]
	if entry == nil || requested <= 0 {
		return batch8bMoveResult{}
	}
	if !s.membersWorld && s.batch8bIsMembersItem(entry.ID) {
		return batch8bMoveResult{message: batch8bMsgMembers}
	}
	id := entry.ID
	if noted {
		if notedID := s.batch8bNotedOf(p, entry.ID); notedID >= 0 {
			id = notedID
		}
	}
	wanted := requested
	if wanted > entry.Amount {
		wanted = entry.Amount
	}
	count := wanted
	if s.batch8bStacks(p, id) {
		index := -1
		for i, held := range sess.inventory {
			if held != nil && held.ID() == id && held.Meta() == nil {
				index = i
				break
			}
		}
		if index < 0 {
			for i, held := range sess.inventory {
				if held == nil {
					index = i
					break
				}
			}
		}
		if index < 0 {
			return batch8bMoveResult{message: batch8bMsgInventoryFull}
		}
		held := 0
		if sess.inventory[index] != nil {
			held = sess.inventory[index].Amount()
		}
		if room := batch8bMaxAmount - held; count > room {
			count = room
		}
		if count <= 0 {
			return batch8bMoveResult{message: batch8bMsgInventoryFull}
		}
		item := game.NewItem(id, held+count)
		sess.inventory[index] = &item
	} else {
		free := []int{}
		for i, held := range sess.inventory {
			if held == nil {
				free = append(free, i)
			}
		}
		if count > len(free) {
			count = len(free)
		}
		if count <= 0 {
			return batch8bMoveResult{message: batch8bMsgInventoryFull}
		}
		for _, index := range free[:count] {
			item := game.NewItem(id, 1)
			sess.inventory[index] = &item
		}
	}
	entry.Amount -= count
	if entry.Amount <= 0 {
		sess.storage[slot] = nil
	}
	result := batch8bMoveResult{moved: count}
	if count < wanted {
		result.message = batch8bMsgInventoryFull
	}
	return result
}

// batch8bCompress is Items.compress ("Shuffle items
// up"): the stored items close up, in order.
func batch8bCompress(sess *batch8bSession) {
	items := []*GroupStorageItem{}
	for _, item := range sess.storage {
		if item != nil {
			items = append(items, item)
		}
	}
	for i := range sess.storage {
		if i < len(items) {
			sess.storage[i] = items[i]
		} else {
			sess.storage[i] = nil
		}
	}
}

// batch8bMoveStored is Items.moveStored: a swap, or with
// insert mode a move that shifts the rest.
func batch8bMoveStored(sess *batch8bSession, from, to int, insert bool) bool {
	if from == to || sess.storage[from] == nil {
		return false
	}
	if !insert || sess.storage[to] == nil {
		sess.storage[from], sess.storage[to] = sess.storage[to], sess.storage[from]
		return true
	}
	item := sess.storage[from]
	if from < to {
		copy(sess.storage[from:to], sess.storage[from+1:to+1])
	} else {
		copy(sess.storage[to+1:from+1], sess.storage[to:from])
	}
	sess.storage[to] = item
	return true
}

// batch8bMoveHeld is Items.moveHeld: always a swap, as
// the backpack.
func batch8bMoveHeld(sess *batch8bSession, from, to int) bool {
	if from == to || sess.inventory[from] == nil {
		return false
	}
	sess.inventory[from], sess.inventory[to] = sess.inventory[to], sess.inventory[from]
	return true
}

// --- View ------------------------------------------------------------
//
// The cache's group storage interface: shared_bank in
// the main modal draws the storage from inv_group_temp,
// shared_bank_side in the side modal draws the backpack
// from inv_player_temp. Both copies are sent before the
// interfaces open because their onLoad scripts size
// themselves from them. %if1 is the wealth limit (-1
// hides it), %if2 the access, %if3 the slots drawn, %if4
// "Back to bank"; gim_shared_bank_hasedited turns Close
// into "Save and Close".

// batch8bSender is the session surface View/Buttons
// send through (the batch6_a precedent).
type batch8bSender interface {
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendVarp(id, value int)
	SendVarbit(id, value int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptArgs(scriptID int, args []int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int,
		options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceRemoval()
	IsSubInterfaceOpen(groupID int) bool
	SendEnterAmountPrompt(title string)
}

func batch8bSenderOf(p *game.Player) batch8bSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(batch8bSender)
	return sender
}

func (s *batch8bState) batch8bViewIsOpen(p *game.Player) bool {
	if p == nil || p.GetInterfaceId() != s.ids.main {
		return false
	}
	sender := batch8bSenderOf(p)
	return sender == nil || sender.IsSubInterfaceOpen(s.ids.main)
}

// batch8bSettingVarbits is View.settingVarbits: the
// bank settings the interface shares.
func (s *batch8bState) batch8bSettingVarbits(p *game.Player) map[int]int {
	boolInt := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	return map[int]int{
		s.ids.noteVarbit:      boolInt(game.BankWithdrawAsNote(p)),
		s.ids.insertVarbit:    boolInt(game.BankInsertMode(p)),
		s.ids.quantityVarbit:  game.BankQuantityMode(p),
		s.ids.requestedVarbit: game.BankCustomQuantity(p),
	}
}

// batch8bViewRefresh sends both working copies and
// whether there is anything to save.
func (s *batch8bState) batch8bViewRefresh(p *game.Player, sess *batch8bSession) {
	sender := batch8bSenderOf(p)
	if sender == nil {
		return
	}
	storage := make([]protocol.ItemSlot, len(sess.storage))
	for i, item := range sess.storage {
		storage[i] = protocol.ItemSlot{Slot: i, ItemID: -1}
		if item != nil {
			storage[i].ItemID = item.ID
			storage[i].Quantity = item.Amount
		}
	}
	sender.SendInventory(s.ids.groupInv, len(sess.storage), storage)
	held := make([]protocol.ItemSlot, batch8bInvSize)
	for i := range held {
		held[i] = protocol.ItemSlot{Slot: i, ItemID: -1}
		if i < len(sess.inventory) && sess.inventory[i] != nil {
			held[i].ItemID = sess.inventory[i].ID()
			held[i].Quantity = sess.inventory[i].Amount()
		}
	}
	sender.SendInventory(s.ids.playerInv, batch8bInvSize, held)
	edited := 0
	if sess.edited {
		edited = 1
	}
	sender.SendVarbit(s.ids.editedVarbit, edited)
}

// batch8bScratchVarps is shared_bank_init's inputs.
func (s *batch8bState) batch8bScratchVarps(sess *batch8bSession) map[int]int {
	limit := -1
	if sess.limit != nil {
		limit = *sess.limit
	}
	fromBank := 0
	if sess.fromBank {
		fromBank = 1
	}
	return map[int]int{
		s.ids.if1: limit, s.ids.if2: sess.access,
		s.ids.if3: len(sess.storage), s.ids.if4: fromBank,
	}
}

func (s *batch8bState) batch8bViewSendScratchVarps(p *game.Player, sess *batch8bSession) {
	sender := batch8bSenderOf(p)
	if sender == nil {
		return
	}
	varps := s.batch8bScratchVarps(sess)
	for _, id := range []int{s.ids.if1, s.ids.if2, s.ids.if3, s.ids.if4} {
		sender.SendVarp(id, varps[id])
	}
}

// batch8bViewOpen is View.open. It reports false when
// the cache ids are unresolved, so the caller drops the
// session instead of locking the group behind an
// interface that never opened.
func (s *batch8bState) batch8bViewOpen(p *game.Player, sess *batch8bSession) bool {
	ids := s.ids
	if ids.mainModal < 0 || ids.sideModal < 0 || ids.groupInv < 0 ||
		ids.playerInv < 0 || ids.components["items"] == 0 || ids.sideItems < 0 {
		s.logf("GroupStorage: cache ids unresolved (definitions not wired); storage not opened")
		return false
	}
	sender := batch8bSenderOf(p)
	varps := s.batch8bScratchVarps(sess)
	varbits := s.batch8bSettingVarbits(p)
	varbits[ids.editedVarbit] = 0
	if sender != nil {
		for _, id := range []int{ids.if1, ids.if2, ids.if3, ids.if4} {
			sender.SendVarp(id, varps[id])
		}
		for _, id := range []int{ids.noteVarbit, ids.insertVarbit,
			ids.quantityVarbit, ids.requestedVarbit, ids.editedVarbit} {
			sender.SendVarbit(id, varbits[id])
		}
	}
	s.batch8bViewRefresh(p, sess)
	p.SetEnteredAmountAction(nil)
	if sender != nil {
		sender.SendInterfaceScriptArgs(batch8bBankSideScript, []int{-1, -2})
		options := protocol.WidgetOpenSubOptions{Varps: varps, Varbits: varbits}
		sender.MountSubInterfaceWithOptions(ids.mainModal, ids.main, 0, options)
		sender.MountSubInterfaceWithOptions(ids.sideModal, ids.side, batch8bSideModalType, options)
		sender.SendInterfaceFlagsRange(ids.components["items"], 0,
			len(sess.storage)-1, batch8bStorageSlotFlags)
		sender.SendInterfaceFlagsRange(ids.sideItems, 0,
			batch8bInvSize-1, batch8bSideSlotFlags)
	}
	p.SetInterfaceId(ids.main)
	return true
}

// batch8bViewSendLimit is View.sendLimit
// (shared_bank_drawcap on shared_bank:universe).
func (s *batch8bState) batch8bViewSendLimit(p *game.Player, sess *batch8bSession) {
	sender := batch8bSenderOf(p)
	if sender == nil {
		return
	}
	limit := -1
	if sess.limit != nil {
		limit = *sess.limit
	}
	sender.SendClientScript(batch8bDrawcapScript,
		game.ClientScriptInt(s.ids.universe), game.ClientScriptInt(0),
		game.ClientScriptInt(1), game.ClientScriptInt(limit),
		game.ClientScriptInt(sess.access))
}

// batch8bViewSendAccess tells the client the access
// level changed.
func (s *batch8bState) batch8bViewSendAccess(p *game.Player, sess *batch8bSession) {
	if sender := batch8bSenderOf(p); sender != nil {
		sender.SendVarp(s.ids.if2, sess.access)
	}
	s.batch8bViewSendLimit(p, sess)
}

func (s *batch8bState) batch8bViewClose(p *game.Player) {
	if p != nil && p.GetInterfaceId() == s.ids.main {
		if sender := batch8bSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}

// --- Buttons ---------------------------------------------------------
//
// The storage interface's buttons and drags. Item ops
// are the cache's: 1 the default quantity, 2-4 one, five
// and ten, 5 the remembered X, 6 "-X" (asks), 7 All, 8
// "All-but-1" (withdraw only), 10 Examine. The default,
// X, note and insert mode are the bank's settings, set
// here as the bank sets them. Search is the client's
// own.

// batch8bAmountFor is Buttons.amountFor: the amount an
// op means, 0 for "ask".
func batch8bAmountFor(p *game.Player, op, held int) int {
	custom := game.BankCustomQuantity(p)
	preset := 1
	switch game.BankQuantityMode(p) {
	case 0:
		preset = 1
	case 1:
		preset = 5
	case 2:
		preset = 10
	case 3:
		preset = custom
	case 4:
		preset = batch8bMaxAmount
	}
	switch op {
	case 1:
		return preset
	case 2:
		return 1
	case 3:
		return 5
	case 4:
		return 10
	case 5:
		return custom
	case 7:
		return batch8bMaxAmount
	case 8:
		if held-1 > 0 {
			return held - 1
		}
		return 0
	}
	return 0
}

// batch8bApply runs a move on the copies, marks the
// session edited when something moved, and says any
// refusal.
func (s *batch8bState) batch8bApply(p *game.Player, sess *batch8bSession, result batch8bMoveResult) {
	if result.moved > 0 {
		sess.edited = true
	}
	if result.message != "" {
		p.SendMessage(result.message)
	}
	s.batch8bViewRefresh(p, sess)
}

func (s *batch8bState) batch8bWithdrawOp(p *game.Player, sess *batch8bSession, slot, amount int) {
	if sess.access != batch8bAccessFull {
		p.SendMessage(batch8bMsgDepositOnly)
		return
	}
	s.batch8bApply(p, sess, s.batch8bWithdraw(p, sess, slot, amount,
		game.BankWithdrawAsNote(p)))
}

func (s *batch8bState) batch8bDepositOp(p *game.Player, sess *batch8bSession, slot, amount int) {
	s.batch8bApply(p, sess, s.batch8bDeposit(p, sess, slot, amount))
}

// batch8bAskAmount asks for X, remembers it as the bank
// does, then runs then with it if the session still
// stands.
func (s *batch8bState) batch8bAskAmount(p *game.Player, sess *batch8bSession, then func(amount int)) {
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			if p.GetEnteredAmountAction() != action {
				return
			}
			p.SetEnteredAmountAction(nil)
			if s.batch8bLive(p) != sess || amount <= 0 {
				return
			}
			if amount > batch8bMaxAmount {
				amount = batch8bMaxAmount
			}
			game.BankSetCustomQuantity(p, amount)
			if sender := batch8bSenderOf(p); sender != nil {
				sender.SendVarbit(s.ids.requestedVarbit, game.BankCustomQuantity(p))
			}
			if then != nil {
				then(game.BankCustomQuantity(p))
			}
		},
	}
	p.SetEnteredAmountAction(action)
	if sender := batch8bSenderOf(p); sender != nil {
		sender.SendEnterAmountPrompt(batch8bAmountPrompt)
	}
}

func (s *batch8bState) batch8bItemOp(p *game.Player, sess *batch8bSession,
	slot, op int, stored bool) {
	var id, amount int
	if stored {
		if slot < 0 || slot >= len(sess.storage) || sess.storage[slot] == nil {
			return
		}
		id, amount = sess.storage[slot].ID, sess.storage[slot].Amount
	} else {
		if slot < 0 || slot >= len(sess.inventory) || sess.inventory[slot] == nil {
			return
		}
		id, amount = sess.inventory[slot].ID(), sess.inventory[slot].Amount()
	}
	if op == batch8bExamineOp {
		if src, ok := s.batch8bDefs(p).(game.ShopItemDefinitionSource); ok {
			game.ExamineItem(p, id, amount, src)
		}
		return
	}
	move := s.batch8bDepositOp
	if stored {
		move = s.batch8bWithdrawOp
	}
	if op == 6 {
		s.batch8bAskAmount(p, sess, func(asked int) { move(p, sess, slot, asked) })
		return
	}
	if amountFor := batch8bAmountFor(p, op, amount); amountFor > 0 {
		move(p, sess, slot, amountFor)
	} else if op == 1 || op == 5 {
		s.batch8bAskAmount(p, sess, func(asked int) { move(p, sess, slot, asked) })
	}
}

func (s *batch8bState) batch8bSetting(p *game.Player, name string, op int) {
	sender := batch8bSenderOf(p)
	sendVarbit := func(id, value int) {
		if sender != nil {
			sender.SendVarbit(id, value)
		}
	}
	boolInt := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	switch {
	case name == "swap_insert":
		game.BankSetInsertMode(p, !game.BankInsertMode(p))
		sendVarbit(s.ids.insertVarbit, boolInt(game.BankInsertMode(p)))
	case name == "note":
		game.BankSetNoteWithdrawal(p, !game.BankWithdrawAsNote(p))
		sendVarbit(s.ids.noteVarbit, boolInt(game.BankWithdrawAsNote(p)))
	case name == "quantityx" && op == 2:
		s.batch8bAskAmount(p, s.batch8bCurrent(p), nil)
	default:
		for i, button := range batch8bQuantityButtons {
			if button == name {
				game.BankSetQuantityMode(p, i)
				break
			}
		}
		sendVarbit(s.ids.quantityVarbit, game.BankQuantityMode(p))
		if name == "quantityx" && game.BankCustomQuantity(p) <= 0 {
			s.batch8bAskAmount(p, s.batch8bCurrent(p), nil)
		}
	}
}

// batch8bUnlocks is Storage Unlocks: content shows the
// group's tasks ("group-storage:unlocks"); without it,
// none exist here.
func (s *batch8bState) batch8bUnlocks(p *game.Player, sess *batch8bSession) {
	request := map[string]any{
		"player": p, "groupId": sess.groupID,
		"popup": s.ids.popup, "handled": false,
	}
	s.emitEvent("group-storage:unlocks", request)
	if request["handled"] != true {
		p.SendMessage(batch8bMsgUnlocks)
	}
}

// batch8bComponentName is Buttons.componentName.
func (s *batch8bState) batch8bComponentName(buttonID int) string {
	if buttonID>>16 == s.ids.side {
		if buttonID == s.ids.sideItems {
			return "items"
		}
		return ""
	}
	for _, name := range batch8bButtons {
		if uid, ok := s.ids.components[name]; ok && uid == buttonID {
			return name
		}
	}
	return ""
}

// batch8bClick is onInterfaceActionClick: everything on
// shared_bank and shared_bank_side.
func (s *batch8bState) batch8bClick(ev *plugins.InterfaceActionClickEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	p := ev.Player
	groupID := ev.ButtonID >> 16
	if groupID != s.ids.main && groupID != s.ids.side {
		return
	}
	ev.Handled = true
	sess := s.batch8bLive(p)
	if sess == nil {
		return
	}
	slot := -1
	if ev.HasSlot {
		slot = ev.Slot
	}
	name := s.batch8bComponentName(ev.ButtonID)
	if groupID == s.ids.side {
		if name == "items" {
			s.batch8bItemOp(p, sess, slot, ev.Action, false)
		}
		return
	}
	switch name {
	case "items":
		s.batch8bItemOp(p, sess, slot, ev.Action, true)
	case "depositinv":
		s.batch8bApply(p, sess, s.batch8bDepositAll(p, sess))
	case "compress":
		batch8bCompress(sess)
		sess.edited = true
		s.batch8bViewRefresh(p, sess)
	case "save_button":
		s.batch8bSave(p, false)
	case "main_bank":
		s.batch8bBackToBank(p)
	case "close":
		s.batch8bSave(p, true)
	case "storage_unlocks":
		s.batch8bUnlocks(p, sess)
	case "swap_insert", "note":
		s.batch8bSetting(p, name, ev.Action)
	default:
		for _, button := range batch8bQuantityButtons {
			if button == name {
				s.batch8bSetting(p, name, ev.Action)
			}
		}
	}
}

// batch8bBankButton is the bank's Group Storage button,
// for a Group Ironman; anyone else's click is the
// bank's.
func (s *batch8bState) batch8bBankButton(ev *plugins.WidgetActionEvent, packet protocol.WidgetAction) {
	p := ev.Player
	storage := int(packet.WidgetID) == s.ids.bankStorageButton && packet.ButtonNum == 1
	popup := int(packet.WidgetID) == s.ids.bankPopupButton && packet.ButtonNum == 2
	if !(storage || popup) || !s.batch8bIsGroupIronman(p) {
		return
	}
	ev.Handled = true
	s.batch8bOpenFromBank(p)
}

// batch8bWidgetActionEvent is "player:widget-action":
// the bank's button, and dragging within the storage or
// the side panel.
func (s *batch8bState) batch8bWidgetActionEvent(payload any) {
	ev, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	switch packet := ev.Packet.(type) {
	case protocol.WidgetAction:
		s.batch8bBankButton(ev, packet)
	case *protocol.WidgetAction:
		if packet != nil {
			s.batch8bBankButton(ev, *packet)
		}
	case protocol.WidgetDrag:
		s.batch8bDrag(ev, packet)
	case *protocol.WidgetDrag:
		if packet != nil {
			s.batch8bDrag(ev, *packet)
		}
	}
}

func (s *batch8bState) batch8bDrag(ev *plugins.WidgetActionEvent, packet protocol.WidgetDrag) {
	p := ev.Player
	source := int(packet.SourceWidgetID) >> 16
	if source != s.ids.main && source != s.ids.side {
		return
	}
	ev.Handled = true
	sess := s.batch8bLive(p)
	if sess == nil || packet.SourceWidgetID != packet.TargetWidgetID {
		return
	}
	stored := source == s.ids.main
	length := len(sess.inventory)
	if stored {
		length = len(sess.storage)
	}
	from, to := packet.SourceSlot, packet.TargetSlot
	if from < 0 || from >= length || to < 0 || to >= length {
		return
	}
	moved := false
	if stored {
		moved = batch8bMoveStored(sess, from, to, game.BankInsertMode(p))
	} else {
		moved = batch8bMoveHeld(sess, from, to)
	}
	if moved {
		sess.edited = true
	}
	s.batch8bViewRefresh(p, sess)
}

// batch8bResetForTest forgets sessions, locks and the
// loaded store, so a test can point the file seam at a
// temp file as a restart would (Store.reset).
func (s *batch8bState) batch8bResetForTest() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[*game.Player]*batch8bSession{}
	s.locks = map[int]*batch8bSession{}
	s.loaded = false
	s.records = map[int]*batch8bRecord{}
}
