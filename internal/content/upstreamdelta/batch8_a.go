// Phase 147 upstream delta batch 8 (worker A): one
// entry transcribed from tsps-main
// server/plugins/modes/GroupIronman.plugin.js and its
// groupironman/ units (Armour, Chat, Commands, Common,
// Events, Hardcore, Houses, Leaving, Node, Pvm,
// Recruiting, Restrictions, Settings, Store, Tab,
// Unlocks, Unranked, Variants, Wealth, Wipe; 2,447 LOC
// upstream, no members flag, so both worlds). No
// verbatim imports or data dumps: the three data files
// (group-ironman.json, group-ironman-restricted.json,
// group-ironman-unlocks.json) are transcribed below as
// Go tables, the storage-unlock tasks themselves are
// read from the cache at runtime (enum 4216 and its
// structs, as upstream), and every id (loc, obj, npc,
// interface, component, varbit, varp) resolves by
// cache gameval through the definitions setter.
//
// Seam census (HEAD 524f448): no Go GroupIronman
// handling existed. Its three neighbours are in three
// different states, and this file talks to all of them
// only through their upstream custom events, with
// map payloads carrying the upstream field names (the
// Go Grouping precedent), plus reflection reads so a
// future typed payload is answered too:
//   - Ironman is unported: "ironman:mode" queries go
//     unanswered and read as "none" (the answer every
//     other Go consumer already assumes), so
//     isGroupIronman is false for everyone and the
//     whole plugin is inert until Ironman lands;
//     "ironman:set-mode", "ironman:change-mode",
//     "ironman:armour" and "ironman:mode-changed" are
//     wired exactly as upstream for that day.
//   - Grouping exists (interfaces/grouping.go) but
//     predates the upstream delta: its snapshot has no
//     ironman flag, name, stepDown, leaving/kicked
//     member flags, and "grouping:get" answers group
//     and role only (no member, no account), and it
//     emits none of can-join, leaving-period,
//     of-account, create, leave, rename, kick,
//     disband, promote, stay, unkick or
//     cancel-step-down. This file therefore derives
//     what it can (the account key is the lower-cased
//     username, the member entry is found in the
//     snapshot by account, a group with no ironman
//     flag counts as an Ironman group when a record
//     exists for it or a logged-in member plays a
//     Group Ironman mode) and otherwise fails
//     closed; the rest is Grouping's changed-entry
//     triage, outside this file.
//   - GroupStorage is unported (another worker's
//     entry): the "group-storage:*" answers below are
//     wired for it, inert until it lands.
//
// Seams that exist and are used: RegisterCommand,
// PersistAttribute, OnCustomEvent, OnSocialPacket,
// OnCanEquip, OnCanTrade, OnTradeCompleted,
// OnPlayerDeath (ItemsLost/HasItemsLost),
// OnPlayerLogin, OnInterfaceActionClick,
// OnObjectInteractionNamed, OnNpcInteraction,
// OnItemActionNamed, RegisterArea (PostEnter/
// PostLeave), OnServerStartup, SendMultiChatboxPrompt,
// the task manager, game.CheckTeleportReqs /
// ConfirmTeleport / Teleport, game.BankOpen, the
// dialogue chain builder, protocol.EncodeChatMessage /
// EncodeClanSettingsFull / EncodeClanChannelFull sent
// through the session's SendPacket (the duelarena
// precedent), and the cache facade's gameval, enum
// and struct readers.
//
// Wiring the coordinator must add:
//   - SetDefinitionsBatch8A(defs) before hub load
//     (pluginwiring beside the batch 7 setters):
//     resolves every gameval id and reads the unlock
//     enum/structs. Unwired, id-dependent legs fail
//     closed (armour, portals, tab, settings, leaving
//     interface, unlocks) while the record-keeping
//     legs still run.
//   - SetBatch8AOnlinePlayers(fn) before hub load
//     (the batch 6 online-players precedent):
//     Common.onlinePlayer, tellGroup, group chat and
//     the Unranked settle sweep need the logged-in
//     player list. Unwired, group messages reach
//     nobody and the settle sweep does nothing
//     (login still settles).
//   - "GroupIronman" in the plugin-list expectation
//     (cmd/server/pluginwiring_test.go) and the usual
//     PORT_STATUS/content-count update. Registration
//     itself is the init() below; upstreamdelta is
//     already imported by pluginwiring.
//
// Named gaps, fail-closed or degraded:
//   - Ironman unported (above): the plugin is inert
//     in practice until it lands; every leg is tested
//     with the mode/group queries answered.
//   - Grouping triage (above): no group can be
//     created, renamed, left or kicked through the
//     events this file emits yet, invitations carry
//     no can-join check, and the tab/settings rows
//     that read name/stepDown/leaving/kicked show the
//     defaults ("Group", no hand-over, nobody leaving)
//     until the snapshot grows those fields.
//   - "side-channels:gim-tab" has no Go emitter yet
//     (SideChannels predates it) and
//     "side-channels:refresh" no listener, so the tab
//     leg is inert until that triage; it is answered
//     here in the upstream shape.
//   - "combat-achievements:tier" is answered in Go
//     without allTasksDone, and
//     "collection-log:kill-count" has no answerer, so
//     those unlock/restriction conditions read false
//     (upstream's unanswered defaults) until their
//     triage. "diary:is-complete" is answered.
//   - Group chat's clean/allow step: FriendsChat's
//     helpers are package-private, so the clean half
//     is transcribed (trim, strip <>, 80 chars) and
//     the mute/filter half has no Go seam reachable
//     from here; a muted player's group line goes
//     through until FriendsChat exposes it.
//   - "tutorial-island:destination" and
//     "tutorial-island:leave" have no Go emitter or
//     listener yet, "teleports:group-house" no asker,
//     "ring-of-life:can-escape" no asker,
//     "account:banned" no emitter, and
//     "group-pvm:can-start"/"group-pvm:started" no
//     asker: all answered/emitted here as upstream,
//     inert until their content lands.
//   - The store file is data/saves/group-ironman.json
//     (OSRS_GROUP_IRONMAN_FILE overrides), written
//     whole at every change as upstream; a corrupt
//     file is never clobbered (the Go Grouping
//     precedent) where upstream throws.
package upstreamdelta

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- shared state (worker A batch 8; batch8a-prefixed) ---

type batch8aState struct {
	api           *plugins.Api
	emit          func(name string, payload any)
	prompt        func(player *game.Player, title string, pairs ...any) bool
	tasks         func() *game.TaskManager
	defs          *cache.CacheDefinitions
	onlinePlayers func() []*game.Player

	// Store (Store.GroupIronman.js).
	storePath string // test override; "" means env/default
	loaded    bool
	loadErr   error
	records   map[int]*batch8aRecord
	pending   map[string]bool

	// Variants' invitation warnings and confirmations.
	warnings  map[*game.Player]batch8aWarning
	confirmed map[string]string
	// Pvm's prestige warnings, by group id.
	pvmWarnings map[int]batch8aPvmWarning
	// Leaving's selected button, Unlocks' popup host,
	// Tab's name prompts and clan update counter,
	// Recruiting's inviting leaders.
	selected    map[*game.Player]string
	hosts       map[*game.Player]int
	namePrompts map[*game.EnteredSyntaxAction]bool
	updateNum   int
	inviting    map[*game.Player]bool
	// Unranked's settle sweep started flag.
	settleStarted bool
	// Wipe's tradeable-name set, built once.
	tradeableNames map[string]bool
	// Unlocks' cache task list, built once.
	unlockTasks []batch8aUnlockTask
	tasksBuilt  bool

	// Test seams; nil means the live route.
	nowFn            func() int64
	idFn             func(kind, name string) (int, bool)
	itemNameFn       func(id int) string
	geValueFn        func(id int) int
	npcNameFn        func(npc *game.NPC, id int) string
	teleportFn       func(player *game.Player, destination game.Location)
	bankFn           func(player *game.Player)
	unlockTasksFn    func() []batch8aUnlockTask
	tradeableNamesFn func() map[string]bool
}

type batch8aWarning struct {
	key   string
	until int64
}

type batch8aPvmWarning struct {
	activity string
	until    int64
}

func newBatch8aState() *batch8aState {
	return &batch8aState{
		records:     map[int]*batch8aRecord{},
		pending:     map[string]bool{},
		warnings:    map[*game.Player]batch8aWarning{},
		confirmed:   map[string]string{},
		pvmWarnings: map[int]batch8aPvmWarning{},
		selected:    map[*game.Player]string{},
		hosts:       map[*game.Player]int{},
		namePrompts: map[*game.EnteredSyntaxAction]bool{},
		inviting:    map[*game.Player]bool{},
	}
}

var batch8a = newBatch8aState()

func (s *batch8aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *batch8aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch8A installs the cache definitions
// Group Ironman resolves its ids and unlock tasks
// from. The coordinator wiring must call it before hub
// load (the SetDefinitionsBatch7A precedent).
func SetDefinitionsBatch8A(defs *cache.CacheDefinitions) {
	batch8a.defs = defs
	batch8a.unlockTasks = nil
	batch8a.tasksBuilt = false
	batch8a.tradeableNames = nil
}

// SetBatch8AOnlinePlayers installs the logged-in
// player list Common.onlinePlayer scans (the
// SetBatch6BOnlinePlayers precedent).
func SetBatch8AOnlinePlayers(fn func() []*game.Player) {
	batch8a.onlinePlayers = fn
}

func (s *batch8aState) now() int64 {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now().UnixMilli()
}

// batch8aID resolves one cache gameval id by kind
// ("obj", "loc", "npc", "interface", "component",
// "varbit", "varp"); unresolved reads not-ok and the
// caller fails closed.
func (s *batch8aState) batch8aID(kind, name string) (int, bool) {
	if s.idFn != nil {
		return s.idFn(kind, name)
	}
	if s.defs == nil {
		return 0, false
	}
	var (
		id  int
		ok  bool
		err error
	)
	switch kind {
	case "obj":
		id, ok, err = s.defs.GetObjId(name)
	case "loc":
		id, ok, err = s.defs.GetLocId(name)
	case "npc":
		id, ok, err = s.defs.GetNpcId(name)
	case "interface":
		id, ok, err = s.defs.GetInterfaceId(name)
	case "component":
		id, ok, err = s.defs.GetComponentId(name)
	case "varbit":
		id, ok, err = s.defs.GetVarbitId(name)
	case "varp":
		id, ok, err = s.defs.GetVarpId(name)
	}
	return id, err == nil && ok
}

func init() {
	plugins.Register(GroupIronmanPlugin)
}

// GroupIronmanPlugin is modes/GroupIronman.plugin.js:
// no members flag upstream, so both worlds.
var GroupIronmanPlugin = plugins.Plugin{
	Name:        "GroupIronman",
	Description: "Group Ironman's rules: The Node, the Group Ironman tab and group chat, storage unlocks, forming groups, Hardcore groups' shared lives, Unranked groups, what a leaver becomes, and new members' weekly wealth limits and item restrictions.",
	Register: func(api *plugins.Api) {
		batch8a.attach(api)
		api.PersistAttribute(batch8aExperiencedAttribute, false)
		api.PersistAttribute(batch8aUnrankedAtAttribute, 0)
		api.PersistAttribute(batch8aKillsAttribute, []any{})
		api.PersistAttribute(batch8aLastHouseAttribute, "")
		api.RegisterCommand("gim", batch8a.batch8aCommand, 0, "Group Ironman: ::gim info, ::gim form [noprestige]")
		api.OnCustomEvent("grouping:changed", batch8a.batch8aChanged)
		api.OnCustomEvent("grouping:changed", batch8a.batch8aTabChanged)
		api.OnCustomEvent("grouping:changed", batch8a.batch8aSettingsChanged)
		api.OnCustomEvent("grouping:changed", batch8a.batch8aInvited)
		api.OnCustomEvent("grouping:can-join", batch8a.batch8aCanJoin)
		api.OnCustomEvent("grouping:leaving-period", batch8a.batch8aLeavingPeriod)
		api.OnCustomEvent("account:banned", batch8a.batch8aMemberBanned)
		api.OnCustomEvent("side-channels:gim-tab", batch8a.batch8aGimTab)
		api.OnCustomEvent("ironman:mode-changed", batch8a.batch8aModeChanged)
		api.OnCustomEvent("ironman:change-mode", batch8a.batch8aChangeMode)
		api.OnCustomEvent("group-storage:limit", batch8a.batch8aStorageLimit)
		api.OnCustomEvent("group-storage:can-withdraw", batch8a.batch8aCanWithdraw)
		api.OnCustomEvent("group-storage:withdrawn", batch8a.batch8aWithdrawn)
		api.OnCustomEvent("group-storage:capacity", batch8a.batch8aCapacity)
		api.OnCustomEvent("group-storage:unlocks", batch8a.batch8aStorageButton)
		api.OnSocialPacket(batch8a.batch8aChat)
		api.OnCustomEvent("teleports:group-house", batch8a.batch8aGroupHouse)
		api.OnCustomEvent("magic:spell-on-player", batch8a.batch8aTargetInvite)
		api.OnCustomEvent("player:option-route", batch8a.batch8aApply)
		api.RegisterArea(batch8a.batch8aNodeArea())
		api.OnCustomEvent("npc-drops:roll", batch8a.batch8aKill)
		api.OnCustomEvent("group-pvm:can-start", batch8a.batch8aPvmCanStart)
		api.OnCustomEvent("group-pvm:started", batch8a.batch8aPvmStarted)
		api.OnCustomEvent("combat-achievements:team-size", batch8a.batch8aTeamSize)
		api.OnCanEquip(batch8a.batch8aCanEquipRestricted)
		api.OnCanTrade(batch8a.batch8aCanTrade)
		api.OnTradeCompleted(batch8a.batch8aTradeCompleted)
		api.OnPlayerDeath(batch8a.batch8aHardcoreDeath)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				batch8a.batch8aLogin(event.Player)
			}
		})
		api.OnInterfaceActionClick(batch8a.batch8aLeavingClick)
		api.OnInterfaceActionClick(batch8a.batch8aTabClick)
		api.OnInterfaceActionClick(batch8a.batch8aSettingsClick)
		api.OnInterfaceActionClick(batch8a.batch8aUnlocksClick)
		api.OnCustomEvent("tutorial-island:destination", batch8a.batch8aTutorialDestination)
		api.OnCustomEvent("npc-dialogue:choice", batch8a.batch8aNodeChoice)
		api.OnObjectInteractionNamed("Portal", map[string]plugins.ObjectInteractionHandler{
			"Enter": batch8a.batch8aPortal,
		})
		api.OnObjectInteractionNamed("Rowboat", map[string]plugins.ObjectInteractionHandler{
			"Travel": batch8a.batch8aRowboat,
		})
		api.OnObjectInteractionNamed("Armour crate", map[string]plugins.ObjectInteractionHandler{
			"Take": batch8a.batch8aCrate,
		})
		api.OnObjectInteractionNamed("Hardcore armour crate", map[string]plugins.ObjectInteractionHandler{
			"Take": batch8a.batch8aCrate,
		})
		api.OnNpcInteraction("Group Ironman tutor", map[string]plugins.NpcInteractionHandler{
			"Armour": batch8a.batch8aTonyArmour,
		})
		api.OnCanEquip(batch8a.batch8aCrumble)
		api.OnCustomEvent("ironman:armour", batch8a.batch8aAdamArmour)
		api.OnCustomEvent("ring-of-life:can-escape", batch8a.batch8aRingOfLifeEscape)
		api.OnNpcInteraction("Group Storage tutor", map[string]plugins.NpcInteractionHandler{
			"Bank": batch8a.batch8aMaggieBank,
		})
		api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
			"Bank": batch8a.batch8aChest,
		})
		api.OnItemActionNamed("Group ironman helm", map[string]plugins.ItemActionHandler{
			"Teleport": batch8a.batch8aHelmTeleport,
		}, nil)
		api.OnItemActionNamed("Hardcore group ironman helm", map[string]plugins.ItemActionHandler{
			"Teleport": batch8a.batch8aHelmTeleport,
		}, nil)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			batch8a.batch8aUnrankedStart()
		})
	},
}

// ---------------------------------------------------------------------------
// Common (groupironman/Common.GroupIronman.js) and the
// transcribed group-ironman.json rules.
// ---------------------------------------------------------------------------

const (
	batch8aExperiencedAttribute = "group-ironman:experienced"
	batch8aUnrankedAtAttribute  = "group-ironman:unranked-at"
	batch8aKillsAttribute       = "group-ironman:kills"
	batch8aLastHouseAttribute   = "group-ironman:last-house"

	batch8aGroupSizeMin       = 2
	batch8aGroupSizeMax       = 5
	batch8aUnrankedSwitchDays = 7
	batch8aRestrictedWeeks    = 5
	batch8aWeekMs             = 7 * 24 * 60 * 60 * 1000
	batch8aDayMs              = 24 * 60 * 60 * 1000
)

// batch8aVariants is data.variants: variant -> mode
// and label.
var batch8aVariants = map[string]struct{ mode, label string }{
	"ranked":   {"group", "Group Ironman"},
	"hardcore": {"group-hardcore", "Hardcore Group Ironman"},
	"unranked": {"group-unranked", "Unranked Group Ironman"},
}

// batch8aWealthCaps is data.wealthCaps.weeks.
var batch8aWealthCaps = []int64{1000000, 20000000, 50000000, 100000000}

// batch8aRingOfLifeAreas / batch8aHardcoreUnsafeAreas
// are the data plugin-name lists Hardcore matches the
// player's area against.
var (
	batch8aRingOfLifeAreas = []string{
		"TzhaarFightCaves", "Inferno", "MageTrainingArena", "Nightmare Zone", "PestControl",
	}
	batch8aHardcoreUnsafeAreas = []string{
		"BarbarianAssault", "ChambersOfXeric", "FishingTrawler", "Inferno", "MageTrainingArena",
		"Nightmare Zone", "PestControl", "TzhaarFightCaves", "RoguesDen", "RandomEvents", "Construction",
	}
)

// batch8aMessages is data.messages, transcribed.
var batch8aMessages = map[string]string{
	"formed":                   "Your group has been formed.",
	"formedPrestige":           "Your group has Group Prestige.",
	"formedNoPrestige":         "Your group was formed without Group Prestige.",
	"formTooSmall":             "A group needs at least two members to be formed.",
	"alreadyFormed":            "Your group has already been formed.",
	"notIronGroup":             "You aren't in a Group Ironman group.",
	"hardcoreNoNewMembers":     "A Hardcore group can't take new members.",
	"hardcoreNoUnranked":       "A Hardcore group can't take a player who has played before.",
	"unrankedOnly":             "An Unranked Group Ironman can only join an Unranked group.",
	"variantMismatch":          "That player can't join your group: they play a different Group Ironman mode.",
	"alreadyInGroup":           "{name} is already in a group.",
	"warnUnranked":             "{name} has played before: inviting them makes your group Unranked for good. Invite them again to confirm.",
	"warnPrestige":             "Inviting a new member will cost your group its Group Prestige. Invite them again to confirm.",
	"nowUnranked":              "Your group is now an Unranked group.",
	"youAreUnranked":           "You are now an Unranked Group Ironman.",
	"prestigeLost":             "Your group has lost its Group Prestige.",
	"lifeLost":                 "{name} has died. Your group has {lives} {livesWord} left.",
	"lifeLostLeaving":          "{name} has left the group. Your group has {lives} {livesWord} left.",
	"hardcoreLost":             "Your group has lost its Hardcore status. You are now a Group Ironman.",
	"chooseMode":               "You have left your group. Choose what you become.",
	"tradeablesDeleted":        "Your tradeable items have been deleted. You lead a new group.",
	"becameUnranked":           "You are now an Unranked Group Ironman, leading a new group.",
	"becameRegular":            "You are no longer an Ironman.",
	"unrankedSwitchPending":    "You will become an Unranked Group Ironman in {days} days. Choose it again to change your mind.",
	"unrankedSwitchCancelled":  "You will stay as you are.",
	"unrankedSwitchDone":       "You are now an Unranked Group Ironman.",
	"unrankedOnlyIron":         "Only Ironmen can become Unranked Group Ironmen.",
	"unrankedInGroup":          "Leave your group first.",
	"capReached":               "As a new member, you can only receive {left} coins' worth from your group this week.",
	"capTradeOther":            "{name} can't receive that much from the group this week.",
	"hardcoreOutsiders":        "{name} is in a Hardcore group, which can't take on {activity} with players outside the group until it loses its Hardcore status.",
	"hardcoreOutsidersYou":     "Your group is a Hardcore group: you can't take on {activity} with players outside it until it loses its Hardcore status.",
	"prestigeOutsidersConfirm": "A Group Ironman group here would lose its Group Prestige. Start again to go ahead.",
	"prestigeOutsidersWarning": "Taking on {activity} with players outside your group will cost your group its Group Prestige.",
	"storageUnlocked":          "Your group storage has gained {slots} spaces, {total} in all.",
	"restrictedItem":           "You need to have killed {source} before you can use that.",
}

var batch8aMessageValue = regexp.MustCompile(`\{(\w+)\}`)

// batch8aMessage is Common.message: {name} placeholders
// filled from values, unknown ones left as written.
func batch8aMessage(key string, values map[string]string) string {
	return batch8aMessageValue.ReplaceAllStringFunc(batch8aMessages[key], func(match string) string {
		name := batch8aMessageValue.FindStringSubmatch(match)[1]
		if value, ok := values[name]; ok {
			return value
		}
		return match
	})
}

// batch8aTell is Common.tell.
func (s *batch8aState) batch8aTell(player *game.Player, key string, values map[string]string) bool {
	if player != nil {
		player.SendMessage(batch8aMessage(key, values))
	}
	return false
}

// batch8aTellGroup is Common.tellGroup: every logged-in
// member of the snapshot, except one account.
func (s *batch8aState) batch8aTellGroup(group *batch8aGroup, key string, values map[string]string, except string) {
	if group == nil {
		return
	}
	for _, member := range group.members {
		if member.account != except && member.online {
			s.batch8aTell(s.batch8aOnlinePlayer(member.account), key, values)
		}
	}
}

// batch8aVariantOfMode is Common.variantOfMode.
func batch8aVariantOfMode(mode string) string {
	for variant, entry := range batch8aVariants {
		if entry.mode == mode {
			return variant
		}
	}
	return ""
}

// batch8aModeOfVariant is Common.modeOfVariant.
func batch8aModeOfVariant(variant string) string {
	if entry, ok := batch8aVariants[variant]; ok {
		return entry.mode
	}
	return ""
}

// batch8aModeOf is Common.modeOf: the Ironman plugin's
// answer, "none" without it.
func (s *batch8aState) batch8aModeOf(player *game.Player) string {
	if player == nil {
		return "none"
	}
	query := map[string]any{"player": player, "mode": "none"}
	s.emitEvent("ironman:mode", query)
	if mode, ok := query["mode"].(string); ok && mode != "" {
		return mode
	}
	return "none"
}

func (s *batch8aState) batch8aIsGroupIronman(player *game.Player) bool {
	return player != nil && batch8aVariantOfMode(s.batch8aModeOf(player)) != ""
}

// batch8aSetMode is Common.setMode.
func (s *batch8aState) batch8aSetMode(player *game.Player, mode string) {
	if player == nil || s.batch8aModeOf(player) == mode {
		return
	}
	s.emitEvent("ironman:set-mode", map[string]any{"player": player, "mode": mode})
}

// batch8aAccountKey is the account key Grouping uses:
// the lower-cased username with single spaces (the Go
// Grouping accountNameOf form).
func batch8aAccountKey(player *game.Player) string {
	if player == nil {
		return ""
	}
	return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(player.Username, "_", " ")), " "))
}

// batch8aMember / batch8aGroup are one parsed Grouping
// snapshot (Members.snapshot upstream; the Go snapshot
// carries a subset, the rest default).
type batch8aMember struct {
	account string
	name    string
	role    string
	online  bool
	joined  int64
	leaving bool
	kicked  bool
}

type batch8aGroup struct {
	id       int
	name     string
	ironman  bool
	hasIron  bool // the snapshot carried an ironman flag
	leader   string
	members  []batch8aMember
	stepDown string // successor account, "" when none
}

func (g *batch8aGroup) memberOf(account string) *batch8aMember {
	if g == nil {
		return nil
	}
	for i := range g.members {
		if g.members[i].account == account {
			return &g.members[i]
		}
	}
	return nil
}

// batch8aGroupOf is Common.groupOf: the player's group
// snapshot, their entry in it, their account key. The
// Go Grouping answer carries group and role only, so
// the account and member are derived (see header).
func (s *batch8aState) batch8aGroupOf(player *game.Player) (*batch8aGroup, *batch8aMember, string) {
	if player == nil {
		return nil, nil, ""
	}
	query := map[string]any{"player": player}
	s.emitEvent("grouping:get", query)
	account, _ := query["account"].(string)
	if account == "" {
		account = batch8aAccountKey(player)
	}
	group := s.batch8aParseGroup(query["group"])
	if group == nil {
		return nil, nil, account
	}
	member := group.memberOf(account)
	if member == nil {
		if parsed := batch8aParseMember(query["member"]); parsed != nil {
			member = parsed
		}
	}
	return group, member, account
}

// batch8aParseGroup reads a snapshot in map or struct
// form. A group with no ironman flag counts as an
// Ironman group when its leader plays a Group Ironman
// mode (the Go snapshot derivation, see header).
func (s *batch8aState) batch8aParseGroup(payload any) *batch8aGroup {
	if payload == nil {
		return nil
	}
	group := &batch8aGroup{}
	group.id = batch8aIntField(payload, "id", "groupId", "groupID")
	group.name = batch8aStringField(payload, "name")
	if value, ok := batch8aField(payload, "ironman"); ok {
		group.hasIron = true
		group.ironman, _ = value.(bool)
	}
	group.leader = batch8aStringField(payload, "leader")
	if stepDown, ok := batch8aField(payload, "stepDown"); ok && stepDown != nil {
		group.stepDown = batch8aStringField(stepDown, "successor")
	}
	if members, ok := batch8aField(payload, "members"); ok {
		for _, entry := range batch8aList(members) {
			if member := batch8aParseMember(entry); member != nil {
				group.members = append(group.members, *member)
			}
		}
	}
	if group.id == 0 && len(group.members) == 0 {
		return nil
	}
	if !group.hasIron {
		// A record only exists for an Ironman group;
		// failing that, any logged-in member playing a
		// Group Ironman mode marks the group.
		group.ironman = s.batch8aStoreGet(group.id) != nil
		if !group.ironman {
			for _, member := range group.members {
				if member.online && s.batch8aIsGroupIronman(s.batch8aOnlinePlayer(member.account)) {
					group.ironman = true
					break
				}
			}
		}
	}
	return group
}

func batch8aParseMember(payload any) *batch8aMember {
	if payload == nil {
		return nil
	}
	member := &batch8aMember{
		account: batch8aStringField(payload, "account"),
		name:    batch8aStringField(payload, "name"),
		role:    batch8aStringField(payload, "role"),
		online:  batch8aBoolField(payload, "online"),
		joined:  int64(batch8aIntField(payload, "joined")),
		leaving: batch8aBoolField(payload, "leaving"),
		kicked:  batch8aBoolField(payload, "kicked"),
	}
	if member.account == "" && member.name == "" {
		return nil
	}
	return member
}

// batch8aOnlinePlayer is Common.onlinePlayer: the
// logged-in, non-bot player whose account key this is.
func (s *batch8aState) batch8aOnlinePlayer(account string) *game.Player {
	if account == "" || s.onlinePlayers == nil {
		return nil
	}
	for _, player := range s.onlinePlayers() {
		if player != nil && !player.IsPlayerBot() && batch8aAccountKey(player) == account {
			return player
		}
	}
	return nil
}

// --- payload field access (map or struct, either
// spelling) ---

func batch8aField(payload any, names ...string) (any, bool) {
	if payload == nil {
		return nil, false
	}
	if m, ok := payload.(map[string]any); ok {
		for _, name := range names {
			if value, present := m[name]; present {
				return value, true
			}
		}
		for key, value := range m {
			for _, name := range names {
				if strings.EqualFold(key, name) {
					return value, true
				}
			}
		}
		return nil, false
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, false
	}
	for _, name := range names {
		field := value.FieldByNameFunc(func(fieldName string) bool {
			return strings.EqualFold(fieldName, name)
		})
		if field.IsValid() && field.CanInterface() {
			return field.Interface(), true
		}
	}
	return nil, false
}

func batch8aSetField(payload any, name string, set any) {
	if m, ok := payload.(map[string]any); ok {
		for key := range m {
			if strings.EqualFold(key, name) {
				m[key] = set
				return
			}
		}
		m[name] = set
		return
	}
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return
	}
	value = value.Elem()
	if value.Kind() != reflect.Struct {
		return
	}
	field := value.FieldByNameFunc(func(fieldName string) bool {
		return strings.EqualFold(fieldName, name)
	})
	if field.IsValid() && field.CanSet() {
		replacement := reflect.ValueOf(set)
		if replacement.Type().AssignableTo(field.Type()) {
			field.Set(replacement)
		}
	}
}

func batch8aStringField(payload any, names ...string) string {
	value, _ := batch8aField(payload, names...)
	text, _ := value.(string)
	return text
}

func batch8aBoolField(payload any, names ...string) bool {
	value, _ := batch8aField(payload, names...)
	flag, _ := value.(bool)
	return flag
}

func batch8aIntField(payload any, names ...string) int {
	value, _ := batch8aField(payload, names...)
	return batch8aInt(value)
}

func batch8aInt(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int32:
		return int(number)
	case int64:
		return int(number)
	case float64:
		return int(number)
	case json.Number:
		parsed, _ := number.Int64()
		return int(parsed)
	}
	return 0
}

func batch8aPlayerField(payload any, names ...string) *game.Player {
	value, _ := batch8aField(payload, names...)
	player, _ := value.(*game.Player)
	return player
}

func batch8aList(value any) []any {
	if value == nil {
		return nil
	}
	if list, ok := value.([]any); ok {
		return list
	}
	reflected := reflect.ValueOf(value)
	if reflected.Kind() == reflect.Slice || reflected.Kind() == reflect.Array {
		out := make([]any, reflected.Len())
		for i := range out {
			out[i] = reflected.Index(i).Interface()
		}
		return out
	}
	return nil
}

func batch8aPlayerList(value any) []*game.Player {
	var out []*game.Player
	for _, entry := range batch8aList(value) {
		if player, ok := entry.(*game.Player); ok && player != nil {
			out = append(out, player)
		}
	}
	return out
}

// batch8aDisplayName is getDisplayName() ?? getUsername().
func batch8aDisplayName(player *game.Player) string {
	if player == nil {
		return ""
	}
	if name := player.GetDisplayName(); name != "" {
		return name
	}
	return player.Username
}

// batch8aGrouped is toLocaleString("en-GB").
func batch8aGrouped(value int64) string {
	text := strconv.FormatInt(value, 10)
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	if negative {
		return "-" + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",")
}

// batch8aSender is the session surface this file sends
// through; each leg asserts the subset it needs.
type batch8aSender interface {
	SendPacket(packet []byte)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceRemoval()
	SendEnterInputPrompt(title string)
	AbortInputPrompt()
	SendPlayerOption(slot int, option string, priority bool)
}

func batch8aSession(player *game.Player) batch8aSender {
	if player == nil || player.Session == nil {
		return nil
	}
	sender, _ := player.Session.(batch8aSender)
	return sender
}

// batch8aPrompt is api.sendMultiChatboxPrompt with
// label/callback pairs.
func (s *batch8aState) batch8aPrompt(player *game.Player, title string, options ...batch8aOption) {
	if s.prompt == nil {
		return
	}
	pairs := make([]any, 0, len(options)*2)
	for _, option := range options {
		callback := option.run
		pairs = append(pairs, option.label, plugins.PromptCallback(func(*game.Player, int, string) {
			if callback != nil {
				callback()
			}
		}))
	}
	s.prompt(player, title, pairs...)
}

type batch8aOption struct {
	label string
	run   func()
}

// ---------------------------------------------------------------------------
// Store (groupironman/Store.GroupIronman.js)
// ---------------------------------------------------------------------------

type batch8aReceived struct {
	Week  int   `json:"week"`
	Value int64 `json:"value"`
}

type batch8aRecord struct {
	GroupID   int                         `json:"groupId"`
	Variant   string                      `json:"variant"`
	Formed    int64                       `json:"formed"`
	Prestige  bool                        `json:"prestige"`
	Lives     int                         `json:"lives"`
	Originals []string                    `json:"originals"`
	Received  map[string]*batch8aReceived `json:"received"`
	Unlocks   []int                       `json:"unlocks"`
}

func (s *batch8aState) batch8aStoreFile() string {
	if s.storePath != "" {
		return s.storePath
	}
	if file := os.Getenv("OSRS_GROUP_IRONMAN_FILE"); file != "" {
		return file
	}
	return filepath.Join("data", "saves", "group-ironman.json")
}

// batch8aLoad is Store.load: once, a missing file is an
// empty store, a corrupt one is remembered so save
// never replaces it.
func (s *batch8aState) batch8aLoad() {
	if s.loaded {
		return
	}
	s.loaded = true
	raw, err := os.ReadFile(s.batch8aStoreFile())
	if err != nil {
		if !os.IsNotExist(err) {
			s.loadErr = err
		}
		return
	}
	var saved struct {
		Groups  []*batch8aRecord `json:"groups"`
		Pending []string         `json:"pending"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		s.loadErr = err
		return
	}
	for _, record := range saved.Groups {
		if record == nil {
			continue
		}
		if record.Variant == "" {
			record.Variant = "ranked"
		}
		if record.Originals == nil {
			record.Originals = []string{}
		}
		if record.Received == nil {
			record.Received = map[string]*batch8aReceived{}
		}
		if record.Unlocks == nil {
			record.Unlocks = []int{}
		}
		s.records[record.GroupID] = record
	}
	for _, account := range saved.Pending {
		s.pending[account] = true
	}
}

// batch8aSave is Store.save: whole file, tmp + rename.
func (s *batch8aState) batch8aSave() {
	s.batch8aLoad()
	if s.loadErr != nil {
		return
	}
	records := make([]*batch8aRecord, 0, len(s.records))
	for _, record := range s.records {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].GroupID < records[j].GroupID })
	pending := make([]string, 0, len(s.pending))
	for account := range s.pending {
		pending = append(pending, account)
	}
	sort.Strings(pending)
	raw, err := json.MarshalIndent(map[string]any{"groups": records, "pending": pending}, "", "  ")
	if err != nil {
		return
	}
	target := s.batch8aStoreFile()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return
	}
	temporary := target + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(temporary, target)
}

func (s *batch8aState) batch8aStoreGet(groupID int) *batch8aRecord {
	s.batch8aLoad()
	return s.records[groupID]
}

// batch8aStoreEnsure is Store.ensure.
func (s *batch8aState) batch8aStoreEnsure(groupID int, variant string) *batch8aRecord {
	s.batch8aLoad()
	record := s.records[groupID]
	if record == nil {
		record = &batch8aRecord{
			GroupID: groupID, Variant: variant,
			Originals: []string{}, Received: map[string]*batch8aReceived{}, Unlocks: []int{},
		}
		s.records[groupID] = record
		s.batch8aSave()
	}
	return record
}

// batch8aStoreUpdate is Store.update, with the
// onUpdate listener (Tab.recordChanged) after the save.
func (s *batch8aState) batch8aStoreUpdate(record *batch8aRecord) {
	s.batch8aLoad()
	s.records[record.GroupID] = record
	s.batch8aSave()
	s.batch8aRecordChanged(record)
}

func (s *batch8aState) batch8aStoreRemove(groupID int) {
	s.batch8aLoad()
	if _, present := s.records[groupID]; present {
		delete(s.records, groupID)
		s.batch8aSave()
	}
}

func (s *batch8aState) batch8aHasPendingChoice(account string) bool {
	s.batch8aLoad()
	return s.pending[account]
}

func (s *batch8aState) batch8aSetPendingChoice(account string, waiting bool) {
	s.batch8aLoad()
	if waiting == s.pending[account] {
		return
	}
	if waiting {
		s.pending[account] = true
	} else {
		delete(s.pending, account)
	}
	s.batch8aSave()
}

// ---------------------------------------------------------------------------
// Variants (groupironman/Variants.GroupIronman.js)
// ---------------------------------------------------------------------------

const batch8aConfirmMs = 2 * 60 * 1000
const batch8aLeaderOnly = "Only the group leader can do that."

func batch8aIsExperienced(player *game.Player) bool {
	return player != nil && player.GetAttribute(batch8aExperiencedAttribute) == true
}

// batch8aRecordFor is Variants.recordFor: the group's
// record, made from its leader's mode when it has none.
func (s *batch8aState) batch8aRecordFor(group *batch8aGroup, leader *game.Player) *batch8aRecord {
	if record := s.batch8aStoreGet(group.id); record != nil {
		return record
	}
	if leader == nil {
		leader = s.batch8aOnlinePlayer(group.leader)
	}
	variant := batch8aVariantOfMode(s.batch8aModeOf(leader))
	if variant == "" {
		variant = "ranked"
	}
	return s.batch8aStoreEnsure(group.id, variant)
}

// batch8aCreated is "grouping:changed" "created".
func (s *batch8aState) batch8aCreated(group *batch8aGroup) {
	if group != nil && group.ironman {
		s.batch8aRecordFor(group, nil)
	}
}

// batch8aConfirmedAfterWarning is
// Variants.confirmedAfterWarning: "" with true when
// this is the confirming second invitation, else the
// warning line.
func (s *batch8aState) batch8aConfirmedAfterWarning(inviter *game.Player, key, warningKey string, values map[string]string) (string, bool) {
	now := s.now()
	if warning, present := s.warnings[inviter]; present && warning.key == key && warning.until > now {
		delete(s.warnings, inviter)
		return "", true
	}
	s.warnings[inviter] = batch8aWarning{key: key, until: now + batch8aConfirmMs}
	return batch8aMessage(warningKey, values), false
}

func batch8aRefuse(request any, key string, values map[string]string) {
	batch8aSetField(request, "allowed", false)
	batch8aSetField(request, "reason", batch8aMessage(key, values))
}

// batch8aCanJoin is "grouping:can-join".
func (s *batch8aState) batch8aCanJoin(request any) {
	player := batch8aPlayerField(request, "player")
	inviter := batch8aPlayerField(request, "inviter")
	stage := batch8aStringField(request, "stage")
	if player == nil {
		return
	}
	theirs := batch8aVariantOfMode(s.batch8aModeOf(player))
	groupValue, _ := batch8aField(request, "group")
	group := s.batch8aParseGroup(groupValue)
	if theirs == "" || (group != nil && !group.ironman) {
		return
	}
	if stage == "invite" {
		if existing, _, _ := s.batch8aGroupOf(player); existing != nil {
			batch8aRefuse(request, "alreadyInGroup", map[string]string{"name": batch8aDisplayName(player)})
			return
		}
	}
	var record *batch8aRecord
	if group != nil {
		record = s.batch8aRecordFor(group, nil)
	} else {
		variant := batch8aVariantOfMode(s.batch8aModeOf(inviter))
		if variant == "" {
			variant = "ranked"
		}
		record = &batch8aRecord{Variant: variant}
	}
	_, _, account := s.batch8aGroupOf(player)
	leader := ""
	if group != nil {
		leader = group.leader
	} else if inviter != nil {
		_, _, leader = s.batch8aGroupOf(inviter)
	}
	slot := leader + "|" + account
	if record.Variant == "hardcore" {
		if record.Formed != 0 {
			batch8aRefuse(request, "hardcoreNoNewMembers", nil)
			return
		}
		if theirs != "hardcore" {
			key := "variantMismatch"
			if batch8aIsExperienced(player) {
				key = "hardcoreNoUnranked"
			}
			batch8aRefuse(request, key, nil)
			return
		}
		return
	}
	if record.Variant == "unranked" {
		return
	}
	if theirs == "hardcore" {
		batch8aRefuse(request, "variantMismatch", nil)
		return
	}
	converts := theirs == "unranked" || batch8aIsExperienced(player)
	costsPrestige := record.Formed != 0 && record.Prestige
	if !converts && !costsPrestige {
		return
	}
	if stage == "join" {
		if converts && s.confirmed[slot] != "unranked" {
			batch8aRefuse(request, "variantMismatch", nil)
		}
		return
	}
	kind, warningKey := "prestige", "warnPrestige"
	if converts {
		kind, warningKey = "unranked", "warnUnranked"
	}
	answer, confirmed := s.batch8aConfirmedAfterWarning(inviter, slot+"|"+kind, warningKey,
		map[string]string{"name": batch8aDisplayName(player)})
	if !confirmed {
		batch8aSetField(request, "allowed", false)
		batch8aSetField(request, "reason", answer)
		return
	}
	if converts {
		s.confirmed[slot] = "unranked"
	}
}

// batch8aMakeUnranked is Variants.makeUnranked.
func (s *batch8aState) batch8aMakeUnranked(record *batch8aRecord, group *batch8aGroup) {
	record.Variant = "unranked"
	record.Prestige = false
	record.Lives = 0
	s.batch8aStoreUpdate(record)
	for _, member := range group.members {
		var player *game.Player
		if member.online {
			player = s.batch8aOnlinePlayer(member.account)
		}
		if player != nil {
			s.batch8aSetMode(player, batch8aModeOfVariant("unranked"))
		}
	}
	s.batch8aTellGroup(group, "nowUnranked", nil, "")
}

// batch8aJoined is "grouping:changed" "joined".
func (s *batch8aState) batch8aJoined(group *batch8aGroup, target string) {
	if group == nil || !group.ironman {
		return
	}
	record := s.batch8aRecordFor(group, nil)
	joiner := s.batch8aOnlinePlayer(target)
	slot := group.leader + "|" + target
	conversion := s.confirmed[slot]
	delete(s.confirmed, slot)
	if record.Variant == "unranked" {
		if joiner != nil && s.batch8aModeOf(joiner) != batch8aModeOfVariant("unranked") {
			s.batch8aSetMode(joiner, batch8aModeOfVariant("unranked"))
			s.batch8aTell(joiner, "youAreUnranked", nil)
		}
		return
	}
	if conversion == "unranked" {
		s.batch8aMakeUnranked(record, group)
		return
	}
	if record.Formed != 0 && record.Prestige {
		record.Prestige = false
		s.batch8aStoreUpdate(record)
		s.batch8aTellGroup(group, "prestigeLost", nil, "")
	}
}

// batch8aForm is Variants.form (::gim form).
func (s *batch8aState) batch8aForm(player *game.Player, optOut bool) bool {
	group, member, _ := s.batch8aGroupOf(player)
	if group == nil || !group.ironman {
		return s.batch8aTell(player, "notIronGroup", nil)
	}
	if member == nil || member.role != "leader" {
		player.SendMessage(batch8aLeaderOnly)
		return false
	}
	record := s.batch8aRecordFor(group, player)
	if record.Formed != 0 {
		return s.batch8aTell(player, "alreadyFormed", nil)
	}
	if len(group.members) < batch8aGroupSizeMin {
		return s.batch8aTell(player, "formTooSmall", nil)
	}
	record.Formed = s.now()
	record.Originals = nil
	for _, entry := range group.members {
		record.Originals = append(record.Originals, entry.account)
	}
	record.Prestige = record.Variant == "hardcore" || (record.Variant == "ranked" && !optOut)
	if record.Variant == "hardcore" {
		record.Lives = len(group.members)
	}
	s.batch8aStoreUpdate(record)
	s.batch8aTellGroup(group, "formed", nil, "")
	key := "formedNoPrestige"
	if record.Prestige {
		key = "formedPrestige"
	}
	s.batch8aTellGroup(group, key, nil, "")
	return true
}

// batch8aMemberBanned is "account:banned".
func (s *batch8aState) batch8aMemberBanned(payload any) {
	query := map[string]any{"name": batch8aStringField(payload, "name"), "groups": []any{}}
	s.emitEvent("grouping:of-account", query)
	groups, _ := query["groups"].([]any)
	for _, entry := range groups {
		group := s.batch8aParseGroup(entry)
		if group == nil || !group.ironman {
			continue
		}
		record := s.batch8aStoreGet(group.id)
		if record == nil || record.Formed == 0 || !record.Prestige {
			continue
		}
		record.Prestige = false
		s.batch8aStoreUpdate(record)
		s.batch8aTellGroup(group, "prestigeLost", nil, "")
	}
}

// batch8aLeavingPeriod is "grouping:leaving-period".
func (s *batch8aState) batch8aLeavingPeriod(request any) {
	record := s.batch8aStoreGet(batch8aIntField(request, "groupId", "groupID"))
	if record == nil || record.Formed == 0 {
		batch8aSetField(request, "period", false)
	}
}

// batch8aVariantsLogin is Variants.login.
func (s *batch8aState) batch8aVariantsLogin(player *game.Player) {
	group, _, _ := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	current := batch8aVariantOfMode(s.batch8aModeOf(player))
	if record == nil || current == "" || current == record.Variant || current == "unranked" {
		return
	}
	if record.Variant == "ranked" && current != "hardcore" {
		return
	}
	s.batch8aSetMode(player, batch8aModeOfVariant(record.Variant))
	key := "hardcoreLost"
	if record.Variant == "unranked" {
		key = "youAreUnranked"
	}
	s.batch8aTell(player, key, nil)
}

// ---------------------------------------------------------------------------
// Hardcore (groupironman/Hardcore.GroupIronman.js)
// ---------------------------------------------------------------------------

func batch8aUnsafeArea(player *game.Player) bool {
	if player == nil || player.Area() == nil {
		return false
	}
	return batch8aContains(batch8aHardcoreUnsafeAreas, player.Area().PluginName())
}

func batch8aContains(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

// batch8aLoseLife is Hardcore.loseLife.
func (s *batch8aState) batch8aLoseLife(record *batch8aRecord, group *batch8aGroup, name, key string) {
	record.Lives--
	if record.Lives < 0 {
		record.Lives = 0
	}
	s.batch8aStoreUpdate(record)
	word := "lives"
	if record.Lives == 1 {
		word = "life"
	}
	s.batch8aTellGroup(group, key, map[string]string{
		"name": name, "lives": strconv.Itoa(record.Lives), "livesWord": word,
	}, "")
	if record.Lives > 0 {
		return
	}
	record.Variant = "ranked"
	s.batch8aStoreUpdate(record)
	for _, member := range group.members {
		var player *game.Player
		if member.online {
			player = s.batch8aOnlinePlayer(member.account)
		}
		if player != nil {
			s.batch8aSetMode(player, batch8aModeOfVariant("ranked"))
		}
	}
	s.batch8aTellGroup(group, "hardcoreLost", nil, "")
}

func (s *batch8aState) batch8aHardcoreRecord(group *batch8aGroup) *batch8aRecord {
	if group == nil || !group.ironman {
		return nil
	}
	record := s.batch8aStoreGet(group.id)
	if record != nil && record.Variant == "hardcore" && record.Formed != 0 {
		return record
	}
	return nil
}

// batch8aHardcoreDeath is onPlayerDeath.
func (s *batch8aState) batch8aHardcoreDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if s.batch8aModeOf(player) != batch8aModeOfVariant("hardcore") {
		return
	}
	if !(event.HasItemsLost && event.ItemsLost) && !batch8aUnsafeArea(player) {
		return
	}
	group, _, _ := s.batch8aGroupOf(player)
	if record := s.batch8aHardcoreRecord(group); record != nil {
		s.batch8aLoseLife(record, group, batch8aDisplayName(player), "lifeLost")
	}
}

// batch8aHardcoreDeparted is "grouping:changed"
// "left"/"kicked" for Hardcore.
func (s *batch8aState) batch8aHardcoreDeparted(group *batch8aGroup, target string) {
	record := s.batch8aHardcoreRecord(group)
	if record == nil {
		return
	}
	name := target
	if player := s.batch8aOnlinePlayer(target); player != nil {
		name = batch8aDisplayName(player)
	}
	s.batch8aLoseLife(record, group, name, "lifeLostLeaving")
}

// batch8aRingOfLifeEscape is "ring-of-life:can-escape".
func (s *batch8aState) batch8aRingOfLifeEscape(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil || s.batch8aModeOf(player) != batch8aModeOfVariant("hardcore") {
		return
	}
	if player.Area() != nil && batch8aContains(batch8aRingOfLifeAreas, player.Area().PluginName()) {
		batch8aSetField(request, "allowed", true)
	}
}

// ---------------------------------------------------------------------------
// Wipe (groupironman/Wipe.GroupIronman.js) and Leaving
// (groupironman/Leaving.GroupIronman.js)
// ---------------------------------------------------------------------------

var (
	batch8aRewardCasket = regexp.MustCompile(`(?i)^reward casket\b`)
	batch8aImbued       = regexp.MustCompile(`(?i) ?\(i\)$`)
	batch8aFormMarks    = []*regexp.Regexp{
		regexp.MustCompile(`(?i) ?\(or\)$`),
		regexp.MustCompile(` (100|75|50|25|0)$`),
	}
)

// batch8aItemName is ItemDefinition.forId(id).getName().
func (s *batch8aState) batch8aItemName(id int) string {
	if s.itemNameFn != nil {
		return s.itemNameFn(id)
	}
	if s.defs != nil {
		if item := s.defs.GetItem(id); item != nil {
			return item.Name
		}
	}
	return ""
}

// batch8aTradeableNames is Wipe.tradeable's name set:
// every tradeable item's lower-case name, built once
// from the cache (noted forms share the unnoted name,
// so the set is upstream's).
func (s *batch8aState) batch8aTradeableNameSet() map[string]bool {
	if s.tradeableNames != nil {
		return s.tradeableNames
	}
	if s.tradeableNamesFn != nil {
		s.tradeableNames = s.tradeableNamesFn()
		return s.tradeableNames
	}
	names := map[string]bool{}
	if s.defs != nil {
		for id := 0; id < s.defs.GetCounts().Items; id++ {
			if item := s.defs.GetItem(id); item != nil && item.IsTradable {
				names[strings.ToLower(item.Name)] = true
			}
		}
	}
	s.tradeableNames = names
	return names
}

// batch8aLost is Wipe.lost for one item of player.
func (s *batch8aState) batch8aLost(player *game.Player, item game.Item) bool {
	if item.ID() <= 0 || item.Amount() <= 0 {
		return false
	}
	if player != nil && item.IsTradeable(player.ItemDefinitions()) {
		return true
	}
	name := s.batch8aItemName(item.ID())
	if batch8aRewardCasket.MatchString(name) || batch8aImbued.MatchString(name) {
		return true
	}
	for _, mark := range batch8aFormMarks {
		if mark.MatchString(name) && s.batch8aTradeableNameSet()[strings.ToLower(mark.ReplaceAllString(name, ""))] {
			return true
		}
	}
	return false
}

const batch8aWipeEvent = "group-ironman:wipe-tradeables"

var batch8aLeavingChoices = map[string]string{
	"gim_competitive_button": "ranked",
	"gim_button":             "unranked",
	"main_button":            "regular",
}

// batch8aLeavingShow is Leaving.show.
func (s *batch8aState) batch8aLeavingShow(player *game.Player) {
	delete(s.selected, player)
	s.batch8aTell(player, "chooseMode", nil)
	if group, ok := s.batch8aID("interface", "gim_leaving"); ok {
		player.SendInterface(group)
	}
}

// batch8aLeavingDeparted is "grouping:changed"
// "left"/"kicked" for Leaving.
func (s *batch8aState) batch8aLeavingDeparted(group *batch8aGroup, groupID int, target string) {
	if group == nil || !group.ironman || target == "" {
		return
	}
	record := s.batch8aStoreGet(groupID)
	if record == nil || record.Formed == 0 {
		return
	}
	s.batch8aSetPendingChoice(target, true)
	if player := s.batch8aOnlinePlayer(target); player != nil {
		s.batch8aLeavingShow(player)
	}
}

func (s *batch8aState) batch8aLeavingLogin(player *game.Player) {
	_, _, account := s.batch8aGroupOf(player)
	if account != "" && s.batch8aHasPendingChoice(account) {
		s.batch8aLeavingShow(player)
	}
}

// batch8aWipeContainer deletes every lost item in one
// container; true when anything went. The Go Container
// surface deletes by slot through DeleteItemContainer
// with a nil destination only via the concrete type,
// so slots are cleared with SetItem where the
// container offers it (inventory, equipment and bank
// tabs all embed the same core).
func (s *batch8aState) batch8aWipeContainer(player *game.Player, container game.Container) bool {
	if container == nil {
		return false
	}
	setter, canSet := container.(interface {
		SetItem(slot int, item game.Item)
	})
	wiped := false
	for slot, item := range container.Items() {
		if s.batch8aLost(player, item) {
			if canSet {
				setter.SetItem(slot, game.NewItem(-1, 0))
			}
			wiped = true
		}
	}
	return wiped
}

// batch8aBanks is player.getBanks().
func batch8aBanks(player *game.Player) []game.Container {
	var banks []game.Container
	for tab := 0; tab < player.BankCount(); tab++ {
		if bank := player.Bank(tab); bank != nil {
			banks = append(banks, bank)
		}
	}
	return banks
}

// batch8aWipeTradeables is Leaving.wipeTradeables.
func (s *batch8aState) batch8aWipeTradeables(player *game.Player) {
	s.batch8aWipeContainer(player, player.Inventory())
	player.Inventory().RefreshItems()
	if s.batch8aWipeContainer(player, player.Equipment()) {
		player.Equipment().RefreshItems()
	}
	for _, bank := range batch8aBanks(player) {
		if s.batch8aWipeContainer(player, bank) {
			bank.SortItems()
		}
	}
	s.emitEvent(batch8aWipeEvent, map[string]any{
		"player": player,
		"lost": func(id, amount int) bool {
			if amount == 0 {
				amount = 1
			}
			return s.batch8aLost(player, game.NewItem(id, amount))
		},
	})
}

// batch8aChoose is Leaving.choose.
func (s *batch8aState) batch8aChoose(player *game.Player, choice string) {
	current, _, account := s.batch8aGroupOf(player)
	if current != nil || account == "" || !s.batch8aHasPendingChoice(account) {
		return
	}
	switch choice {
	case "ranked":
		s.batch8aWipeTradeables(player)
		player.SetAttribute(batch8aExperiencedAttribute, true)
		s.batch8aSetMode(player, batch8aModeOfVariant("ranked"))
	case "unranked":
		player.SetAttribute(batch8aExperiencedAttribute, true)
		s.batch8aSetMode(player, batch8aModeOfVariant("unranked"))
	default:
		s.batch8aSetMode(player, "none")
	}
	s.batch8aSetPendingChoice(account, false)
	if sender := batch8aSession(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if choice != "regular" {
		s.emitEvent("grouping:create", map[string]any{"player": player})
	}
	key := map[string]string{
		"ranked": "tradeablesDeleted", "unranked": "becameUnranked", "regular": "becameRegular",
	}[choice]
	s.batch8aTell(player, key, nil)
	s.emitEvent("persistence:save", map[string]any{"player": player, "reason": "group-ironman-leave"})
}

// batch8aLeavingClick is Leaving.click.
func (s *batch8aState) batch8aLeavingClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group, ok := s.batch8aID("interface", "gim_leaving")
	if !ok || event.ButtonID>>16 != group {
		return
	}
	event.Handled = true
	name := ""
	for component := range batch8aLeavingChoices {
		if uid, resolved := s.batch8aID("component", "gim_leaving:"+component); resolved && uid == event.ButtonID {
			name = component
		}
	}
	if name == "" {
		return
	}
	if name == "gim_competitive_button" && s.batch8aModeOf(event.Player) == batch8aModeOfVariant("unranked") {
		return
	}
	if s.selected[event.Player] != name {
		s.selected[event.Player] = name
		return
	}
	delete(s.selected, event.Player)
	s.batch8aChoose(event.Player, batch8aLeavingChoices[name])
}

// ---------------------------------------------------------------------------
// Unranked (groupironman/Unranked.GroupIronman.js)
// ---------------------------------------------------------------------------

const batch8aSettleTicks = 100

// batch8aChangeMode is "ironman:change-mode".
func (s *batch8aState) batch8aChangeMode(change any) {
	unranked := batch8aModeOfVariant("unranked")
	if batch8aStringField(change, "to") != unranked ||
		(batch8aFieldPresent(change, "allowed") && !batch8aBoolField(change, "allowed")) ||
		batch8aBoolField(change, "upgrades") {
		return
	}
	player := batch8aPlayerField(change, "player")
	if player == nil {
		return
	}
	batch8aSetField(change, "allowed", false)
	if batch8aStringField(change, "from") == "none" {
		batch8aSetField(change, "reason", batch8aMessage("unrankedOnlyIron", nil))
		return
	}
	if group, _, _ := s.batch8aGroupOf(player); group != nil {
		batch8aSetField(change, "reason", batch8aMessage("unrankedInGroup", nil))
		return
	}
	if batch8aAttrInt64(player, batch8aUnrankedAtAttribute) > 0 {
		player.SetAttribute(batch8aUnrankedAtAttribute, 0)
		batch8aSetField(change, "reason", batch8aMessage("unrankedSwitchCancelled", nil))
		return
	}
	player.SetAttribute(batch8aUnrankedAtAttribute, s.now()+batch8aUnrankedSwitchDays*batch8aDayMs)
	batch8aSetField(change, "reason", batch8aMessage("unrankedSwitchPending",
		map[string]string{"days": strconv.Itoa(batch8aUnrankedSwitchDays)}))
}

func batch8aFieldPresent(payload any, name string) bool {
	_, present := batch8aField(payload, name)
	return present
}

// batch8aAttrInt64 reads a numeric attribute in any of
// the shapes persistence restores.
func batch8aAttrInt64(player *game.Player, key string) int64 {
	switch value := player.GetAttribute(key).(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		return int64(value)
	case json.Number:
		parsed, _ := value.Int64()
		return parsed
	}
	return 0
}

// batch8aSettle is Unranked.settle.
func (s *batch8aState) batch8aSettle(player *game.Player) {
	if player == nil {
		return
	}
	at := batch8aAttrInt64(player, batch8aUnrankedAtAttribute)
	if at == 0 || at > s.now() {
		return
	}
	player.SetAttribute(batch8aUnrankedAtAttribute, 0)
	if group, _, _ := s.batch8aGroupOf(player); group != nil || s.batch8aModeOf(player) == "none" {
		return
	}
	s.batch8aSetMode(player, batch8aModeOfVariant("unranked"))
	s.batch8aTell(player, "unrankedSwitchDone", nil)
}

// batch8aUnrankedStart is Unranked.start: settle every
// logged-in player every SETTLE_TICKS from server start.
func (s *batch8aState) batch8aUnrankedStart() {
	if s.settleStarted {
		return
	}
	s.settleStarted = true
	if s.tasks == nil {
		return
	}
	manager := s.tasks()
	if manager == nil {
		return
	}
	remaining := batch8aSettleTicks
	manager.Schedule(game.NewTask(1, func(int64) bool {
		remaining--
		if remaining > 0 {
			return false
		}
		remaining = batch8aSettleTicks
		if s.onlinePlayers != nil {
			for _, player := range s.onlinePlayers() {
				if player != nil {
					s.batch8aSettle(player)
				}
			}
		}
		return false
	}))
}

// ---------------------------------------------------------------------------
// Commands (groupironman/Commands.GroupIronman.js) and
// Events (groupironman/Events.GroupIronman.js)
// ---------------------------------------------------------------------------

const batch8aGimUsage = "Use ::gim, ::gim info, ::gim form or ::gim form noprestige."

// batch8aDescribe is Commands.describe.
func (s *batch8aState) batch8aDescribe(player *game.Player) bool {
	group, member, _ := s.batch8aGroupOf(player)
	if group == nil || !group.ironman {
		return s.batch8aTell(player, "notIronGroup", nil)
	}
	record := s.batch8aRecordFor(group, nil)
	parts := []string{batch8aVariants[record.Variant].label}
	if record.Formed != 0 {
		parts = append(parts, "formed")
	} else {
		parts = append(parts, "forming (::gim form)")
	}
	if record.Prestige {
		parts = append(parts, "Group Prestige")
	} else {
		parts = append(parts, "no Group Prestige")
	}
	if record.Variant == "hardcore" && record.Formed != 0 {
		word := "lives"
		if record.Lives == 1 {
			word = "life"
		}
		parts = append(parts, fmt.Sprintf("%d %s left", record.Lives, word))
	}
	if record.Formed != 0 {
		account := ""
		if member != nil {
			account = member.account
		}
		if batch8aContains(record.Originals, account) {
			parts = append(parts, "you have Individual Prestige")
		} else {
			parts = append(parts, "you have no Individual Prestige")
		}
	}
	if left, limited := s.batch8aRemaining(player); limited {
		parts = append(parts, fmt.Sprintf("you may receive %s coins' worth more this week", batch8aGrouped(left)))
	}
	player.SendMessage(fmt.Sprintf("Group Ironman group: %s.", strings.Join(parts, ", ")))
	return true
}

// batch8aCommand is Commands.run.
func (s *batch8aState) batch8aCommand(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	word, option := "", ""
	if len(event.Parts) > 1 {
		word = strings.ToLower(event.Parts[1])
	}
	if len(event.Parts) > 2 {
		option = strings.ToLower(event.Parts[2])
	}
	switch word {
	case "", "info":
		s.batch8aDescribe(event.Player)
	case "form":
		s.batch8aForm(event.Player, option == "noprestige")
	default:
		event.Player.SendMessage(batch8aGimUsage)
	}
	return true
}

// batch8aChanged is Events.changed.
func (s *batch8aState) batch8aChanged(payload any) {
	groupValue, _ := batch8aField(payload, "group")
	group := s.batch8aParseGroup(groupValue)
	target := batch8aStringField(payload, "target")
	switch batch8aStringField(payload, "type") {
	case "created":
		s.batch8aCreated(group)
	case "joined":
		s.batch8aJoined(group, target)
	case "left", "kicked":
		s.batch8aHardcoreDeparted(group, target)
		s.batch8aLeavingDeparted(group, batch8aIntField(payload, "groupId", "groupID"), target)
	case "disbanded":
		s.batch8aStoreRemove(batch8aIntField(payload, "groupId", "groupID"))
	}
}

// batch8aLogin is Events.login.
func (s *batch8aState) batch8aLogin(player *game.Player) {
	s.batch8aSettle(player)
	s.batch8aVariantsLogin(player)
	s.batch8aLeavingLogin(player)
}

// ---------------------------------------------------------------------------
// Chat (groupironman/Chat.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aGimClan         = 1
	batch8aClanChatType    = 41 // chattype_clanchat
	batch8aGroupLineMark   = "|"
	batch8aMaxChatLength   = 80
	batch8aNotInGroup      = "You are not in a group."
	batch8aInviteForming   = 111
	batch8aInviteFormed    = 112
	batch8aApplyOptionSlot = 1
)

func batch8aChannelName(group *batch8aGroup) string {
	if group != nil && group.name != "" {
		return group.name
	}
	return "Group"
}

func batch8aLineText(text string) string {
	return batch8aGroupLineMark + text
}

// batch8aCleanMessage is FriendsChatManager.cleanMessage
// as the Go FriendsChat port transcribes it (the
// allowChat mute/filter half has no reachable seam,
// see header).
func batch8aCleanMessage(value string, maxLength int) string {
	cleaned := strings.TrimSpace(strings.NewReplacer("<", "", ">", "").Replace(value))
	if len(cleaned) > maxLength {
		cleaned = cleaned[:maxLength]
	}
	return cleaned
}

// batch8aChat is Chat.chat (onSocialPacket).
func (s *batch8aState) batch8aChat(event *plugins.SocialPacketEvent) {
	if event == nil || event.Player == nil {
		return
	}
	packet := event.Packet
	if packet.Kind != game.SocialPacketClanChat || packet.ClanType != batch8aGimClan {
		return
	}
	event.Handled = true
	player := event.Player
	group, _, _ := s.batch8aGroupOf(player)
	if group == nil || !group.ironman {
		player.SendMessage(batch8aNotInGroup)
		return
	}
	text := batch8aCleanMessage(packet.Text, batch8aMaxChatLength)
	if text == "" {
		return
	}
	line := protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindClan, Text: batch8aLineText(text),
		From: player.Username, Prefix: batch8aChannelName(group),
		PlayerID: player.GetIndex(), ChatType: batch8aClanChatType, HasChatType: true,
	})
	for _, member := range group.members {
		if !member.online {
			continue
		}
		listener := s.batch8aOnlinePlayer(member.account)
		if listener == nil || listener.Relations().HasIgnore(player.GetLongUsername()) {
			continue
		}
		if sender := batch8aSession(listener); sender != nil {
			sender.SendPacket(line)
		}
	}
}

// ---------------------------------------------------------------------------
// Wealth (groupironman/Wealth.GroupIronman.js)
// ---------------------------------------------------------------------------

type batch8aLimit struct {
	record  *batch8aRecord
	account string
	cap     int64
	week    int
}

// batch8aLimited is Wealth.limited.
func (s *batch8aState) batch8aLimited(player *game.Player) *batch8aLimit {
	group, member, account := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	if record == nil || record.Variant != "ranked" || record.Formed == 0 ||
		member == nil || batch8aContains(record.Originals, account) {
		return nil
	}
	joined := member.joined
	if joined == 0 {
		joined = s.now()
	}
	week := int((s.now() - joined) / batch8aWeekMs)
	if week < 0 || week >= len(batch8aWealthCaps) {
		return nil
	}
	return &batch8aLimit{record: record, account: account, cap: batch8aWealthCaps[week], week: week}
}

func batch8aReceivedIn(limit *batch8aLimit) int64 {
	if entry := limit.record.Received[limit.account]; entry != nil && entry.Week == limit.week {
		return entry.Value
	}
	return 0
}

// batch8aRemaining is Wealth.remaining: the second
// result reports whether a limit applies at all.
func (s *batch8aState) batch8aRemaining(player *game.Player) (int64, bool) {
	limit := s.batch8aLimited(player)
	if limit == nil {
		return 0, false
	}
	left := limit.cap - batch8aReceivedIn(limit)
	if left < 0 {
		left = 0
	}
	return left, true
}

// batch8aValueOf is Wealth.valueOf: Grand Exchange
// value of the items, noted counted as the item itself.
func (s *batch8aState) batch8aValueOf(player *game.Player, items []game.Item) int64 {
	var total int64
	for _, item := range items {
		if item.ID() <= 0 || item.Amount() <= 0 {
			continue
		}
		id := item.ID()
		if player != nil && player.ItemDefinitions() != nil {
			id = player.ItemDefinitions().UnNote(id)
		}
		value := 0
		if s.geValueFn != nil {
			value = s.geValueFn(id)
		} else if player != nil {
			if source, ok := player.ItemDefinitions().(interface{ GrandExchangeValue(int) int }); ok {
				value = source.GrandExchangeValue(id)
			}
		}
		if value > 0 {
			total += int64(value) * int64(item.Amount())
		}
	}
	return total
}

// batch8aItemsOf reads an items payload in []game.Item
// or [{id, amount}] map form.
func batch8aItemsOf(value any) []game.Item {
	if items, ok := value.([]game.Item); ok {
		return items
	}
	var out []game.Item
	for _, entry := range batch8aList(value) {
		if item, ok := entry.(game.Item); ok {
			out = append(out, item)
			continue
		}
		out = append(out, game.NewItem(
			batch8aIntField(entry, "id"), batch8aIntField(entry, "amount")))
	}
	return out
}

// batch8aCount is Wealth.count.
func (s *batch8aState) batch8aCount(player *game.Player, value int64) {
	limit := s.batch8aLimited(player)
	if limit == nil || value <= 0 {
		return
	}
	limit.record.Received[limit.account] = &batch8aReceived{
		Week: limit.week, Value: batch8aReceivedIn(limit) + value,
	}
	s.batch8aStoreUpdate(limit.record)
}

// batch8aGroupMates is Wealth.groupMates /
// Restrictions.groupMate / Pvm.groupMate. The Go
// Grouping answer carries same only; ironman is
// derived from the player's own group when absent.
func (s *batch8aState) batch8aGroupMates(player, other *game.Player) bool {
	query := map[string]any{"player": player, "other": other, "same": false, "ironman": false}
	s.emitEvent("grouping:same-group", query)
	if query["same"] != true {
		return false
	}
	if query["ironman"] == true {
		return true
	}
	group, _, _ := s.batch8aGroupOf(player)
	return group != nil && group.ironman
}

// batch8aOffered is Wealth.offered.
func batch8aOffered(player *game.Player) []game.Item {
	if player == nil || player.Trading() == nil || player.Trading().Container() == nil {
		return nil
	}
	container := player.Trading().Container()
	if valid, ok := container.(interface{ GetValidItems() []game.Item }); ok {
		return valid.GetValidItems()
	}
	return container.Items()
}

// batch8aCanTrade is Wealth.canTrade (onCanTrade).
func (s *batch8aState) batch8aCanTrade(event *plugins.CanTradeEvent) {
	if event == nil || event.Player == nil || event.Target == nil {
		return
	}
	if event.Allow != nil && !*event.Allow {
		return
	}
	player, target := event.Player, event.Target
	if !s.batch8aIsGroupIronman(player) || !s.batch8aGroupMates(player, target) {
		return
	}
	for _, pair := range [][2]*game.Player{{player, target}, {target, player}} {
		receiver, giver := pair[0], pair[1]
		left, limited := s.batch8aRemaining(receiver)
		if !limited || s.batch8aValueOf(receiver, batch8aOffered(giver)) <= left {
			continue
		}
		allow := false
		event.Allow = &allow
		s.batch8aTell(receiver, "capReached", map[string]string{"left": batch8aGrouped(left)})
		s.batch8aTell(giver, "capTradeOther", map[string]string{"name": batch8aDisplayName(receiver)})
		return
	}
}

// batch8aTradeCompleted is Wealth.tradeCompleted.
func (s *batch8aState) batch8aTradeCompleted(event *plugins.TradeCompletedEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s.batch8aIsGroupIronman(event.Player) && s.batch8aGroupMates(event.Player, event.Partner) {
		s.batch8aCount(event.Player, s.batch8aValueOf(event.Player, event.Received))
	}
}

// batch8aStorageLimit is "group-storage:limit".
func (s *batch8aState) batch8aStorageLimit(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	if left, limited := s.batch8aRemaining(player); limited {
		batch8aSetField(request, "remaining", left)
	} else {
		batch8aSetField(request, "remaining", nil)
	}
}

// batch8aCanWithdraw is "group-storage:can-withdraw".
func (s *batch8aState) batch8aCanWithdraw(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	left, limited := s.batch8aRemaining(player)
	itemsValue, _ := batch8aField(request, "items")
	if !limited || s.batch8aValueOf(player, batch8aItemsOf(itemsValue)) <= left {
		return
	}
	batch8aSetField(request, "allowed", false)
	batch8aSetField(request, "reason", batch8aMessage("capReached",
		map[string]string{"left": batch8aGrouped(left)}))
}

// batch8aWithdrawn is "group-storage:withdrawn".
func (s *batch8aState) batch8aWithdrawn(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	itemsValue, _ := batch8aField(request, "items")
	s.batch8aCount(player, s.batch8aValueOf(player, batch8aItemsOf(itemsValue)))
}

// ---------------------------------------------------------------------------
// Restrictions (groupironman/Restrictions.GroupIronman.js)
// and the transcribed group-ironman-restricted.json.
// ---------------------------------------------------------------------------

type batch8aRestrictedEntry struct {
	items      []string
	categories []string
	npcs       []string
}

var batch8aRestrictedExcept = []string{"(basic)", "(attuned)", "(perfected)"}

var batch8aPrestigeBosses = []string{
	"The Nightmare", "Phosani's Nightmare", "Nex",
	"Branda the Fire Queen", "Eldric the Ice King", "Yama",
}

var batch8aRestrictedEntries = []batch8aRestrictedEntry{
	{[]string{"Granite hammer", "Granite ring", "Granite gloves", "Guardian boots"}, []string{"Grotesque Guardians"}, nil},
	{[]string{"Trident of the seas"}, []string{"Kraken"}, []string{"Cave kraken"}},
	{[]string{"Abyssal whip"}, []string{"Abyssal Sire"}, []string{"Abyssal demon"}},
	{[]string{"Abyssal bludgeon"}, []string{"Abyssal Sire"}, nil},
	{[]string{"Primordial boots", "Pegasian boots", "Eternal boots"}, []string{"Cerberus"}, nil},
	{[]string{"Ferocious gloves", "Dragon hunter lance", "Brimstone ring", "Bonecrusher necklace"}, []string{"Alchemical Hydra"}, nil},
	{[]string{"Mystic smoke staff"}, []string{"Thermonuclear Smoke Devil"}, []string{"Smoke devil"}},
	{[]string{"Occult necklace"}, []string{"Thermonuclear Smoke Devil"}, []string{"Smoke devil"}},
	{[]string{"Ring of the gods"}, []string{"Vet'ion and Calvar'ion"}, nil},
	{[]string{"Treasonous ring"}, []string{"Venenatis and Spindel"}, nil},
	{[]string{"Tyrannical ring"}, []string{"Callisto and Artio"}, nil},
	{[]string{"Elder maul", "Kodai insignia", "Kodai wand", "Twisted bow", "Dragon claws", "Ancestral hat", "Ancestral robe top", "Ancestral robe bottom", "Dinh's bulwark", "Dragon hunter crossbow", "Twisted buckler"}, []string{"Chambers of Xeric"}, nil},
	{[]string{"Avernic defender", "Scythe of vitur", "Ghrazi rapier", "Sanguinesti staff", "Justiciar faceguard", "Justiciar chestguard", "Justiciar legguards"}, []string{"Theatre of Blood"}, nil},
	{[]string{"Blade of saeldor", "Bow of faerdhinen", "Crystal helm", "Crystal body", "Crystal legs"}, []string{"The Gauntlet"}, nil},
	{[]string{"Archers ring"}, []string{"Dagannoth Kings"}, nil},
	{[]string{"Berserker ring"}, []string{"Dagannoth Kings"}, nil},
	{[]string{"Seers ring"}, []string{"Dagannoth Kings"}, nil},
	{[]string{"Sarachnis cudgel"}, []string{"Sarachnis"}, nil},
	{[]string{"Armadyl chestplate", "Armadyl chainskirt", "Armadyl helmet", "Armadyl godsword"}, []string{"Kree'arra"}, nil},
	{[]string{"Armadyl crossbow", "Saradomin sword", "Saradomin godsword"}, []string{"Commander Zilyana"}, nil},
	{[]string{"Bandos tassets", "Bandos boots", "Bandos chestplate", "Bandos godsword"}, []string{"General Graardor"}, nil},
	{[]string{"Zamorakian spear", "Zamorakian hasta", "Staff of the dead", "Zamorak godsword"}, []string{"K'ril Tsutsaroth"}, nil},
	{[]string{"Trident of the swamp", "Serpentine helm", "Toxic blowpipe"}, []string{"Zulrah"}, nil},
	{[]string{"Dragonfire ward"}, []string{"Vorkath"}, nil},
	{[]string{"Arcane spirit shield", "Spectral spirit shield", "Elysian spirit shield"}, []string{"Corporeal Beast"}, nil},
	{[]string{"Inquisitor's great helm", "Inquisitor's hauberk", "Inquisitor's plateskirt", "Inquisitor's mace", "Nightmare staff"}, []string{"The Nightmare"}, nil},
	{[]string{"Neitiznot faceguard"}, nil, []string{"Basilisk Knight"}},
	{[]string{"Devout boots", "Boots of brimstone"}, nil, []string{"Drake"}},
	{[]string{"Dark bow"}, nil, []string{"Dark beast"}},
	{[]string{"Amulet of torture", "Zenyte bracelet", "Zenyte necklace", "Zenyte ring"}, nil, []string{"Demonic gorilla", "Tortured gorilla"}},
	{[]string{"Dragon boots"}, nil, []string{"Spiritual mage"}},
	{[]string{"Torva full helm", "Torva platebody", "Torva platelegs", "Zaryte crossbow", "Zaryte vambraces", "Ancient godsword"}, []string{"Nex"}, nil},
	{[]string{"Tumeken's shadow", "Elidinis' ward", "Osmumten's fang", "Masori mask", "Masori body", "Masori chaps", "Lightbearer"}, []string{"Tombs of Amascut"}, nil},
	{[]string{"Venator bow"}, []string{"Phantom Muspah"}, nil},
	{[]string{"Virtus mask", "Virtus robe top", "Virtus robe bottom", "Soulreaper axe"}, []string{"Duke Sucellus", "The Leviathan", "The Whisperer", "Vardorvis"}, nil},
	{[]string{"Ultor ring"}, []string{"Vardorvis"}, nil},
	{[]string{"Venator ring"}, []string{"The Leviathan"}, nil},
	{[]string{"Bellator ring"}, []string{"The Whisperer"}, nil},
	{[]string{"Magus ring"}, []string{"Duke Sucellus"}, nil},
	{[]string{"Tonalztics of ralos", "Echo boots"}, []string{"Fortis Colosseum"}, nil},
}

// batch8aRestrictedNow is Restrictions.restricted.
func (s *batch8aState) batch8aRestrictedNow(player *game.Player) bool {
	group, member, account := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	if record == nil || record.Variant != "ranked" || record.Formed == 0 ||
		member == nil || batch8aContains(record.Originals, account) {
		return false
	}
	joined := member.joined
	if joined == 0 {
		joined = s.now()
	}
	return s.now()-joined < batch8aRestrictedWeeks*batch8aWeekMs
}

// batch8aEntryFor is Restrictions.entryFor.
func (s *batch8aState) batch8aEntryFor(itemID int) *batch8aRestrictedEntry {
	name := strings.ToLower(s.batch8aItemName(itemID))
	if name == "" {
		return nil
	}
	for _, part := range batch8aRestrictedExcept {
		if strings.Contains(name, part) {
			return nil
		}
	}
	for i := range batch8aRestrictedEntries {
		for _, item := range batch8aRestrictedEntries[i].items {
			if strings.Contains(name, strings.ToLower(item)) {
				return &batch8aRestrictedEntries[i]
			}
		}
	}
	return nil
}

// batch8aKills is the KILLS_ATTRIBUTE list.
func batch8aKills(player *game.Player) []string {
	var kills []string
	for _, entry := range batch8aList(player.GetAttribute(batch8aKillsAttribute)) {
		if name, ok := entry.(string); ok {
			kills = append(kills, name)
		}
	}
	return kills
}

// batch8aKilled is Restrictions.killed.
func (s *batch8aState) batch8aKilled(player *game.Player, entry *batch8aRestrictedEntry) bool {
	for _, category := range entry.categories {
		query := map[string]any{"player": player, "category": category, "count": 0}
		s.emitEvent("collection-log:kill-count", query)
		if batch8aInt(query["count"]) > 0 {
			return true
		}
	}
	kills := batch8aKills(player)
	for _, npc := range entry.npcs {
		if batch8aContains(kills, strings.ToLower(npc)) {
			return true
		}
	}
	return false
}

// batch8aCanEquipRestricted is Restrictions.canEquip.
func (s *batch8aState) batch8aCanEquipRestricted(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Allow != nil && !*event.Allow {
		return
	}
	player := event.Player
	if !s.batch8aIsGroupIronman(player) || !s.batch8aRestrictedNow(player) {
		return
	}
	entry := s.batch8aEntryFor(event.Item.ID())
	if entry == nil || s.batch8aKilled(player, entry) {
		return
	}
	allow := false
	event.Allow = &allow
	source := ""
	if len(entry.categories) > 0 {
		source = entry.categories[0]
	} else if len(entry.npcs) > 0 {
		source = entry.npcs[0]
	}
	s.batch8aTell(player, "restrictedItem", map[string]string{"source": source})
}

// batch8aNpcName is Restrictions.npcName.
func (s *batch8aState) batch8aNpcName(npc *game.NPC, id int) string {
	if s.npcNameFn != nil {
		return s.npcNameFn(npc, id)
	}
	if id == 0 && npc != nil {
		id = npc.ContentID()
	}
	if s.defs != nil && id != 0 {
		if definition := s.defs.GetNpc(id); definition != nil {
			return definition.Name
		}
	}
	return ""
}

// batch8aKill is Restrictions.kill ("npc-drops:roll";
// the Go payload is npcdrops.RollEvent, read by field).
func (s *batch8aState) batch8aKill(payload any) {
	player := batch8aPlayerField(payload, "player", "killer")
	if player == nil || !s.batch8aIsGroupIronman(player) {
		return
	}
	npcValue, _ := batch8aField(payload, "npc")
	npc, _ := npcValue.(*game.NPC)
	name := s.batch8aNpcName(npc, batch8aIntField(payload, "npcId", "npcID"))
	lower := strings.ToLower(name)
	tracked := false
	for _, entry := range batch8aRestrictedEntries {
		for _, trackedNpc := range entry.npcs {
			if strings.ToLower(trackedNpc) == lower {
				tracked = true
			}
		}
	}
	if tracked {
		kills := batch8aKills(player)
		if !batch8aContains(kills, lower) {
			updated := make([]any, 0, len(kills)+1)
			for _, kill := range kills {
				updated = append(updated, kill)
			}
			player.SetAttribute(batch8aKillsAttribute, append(updated, lower))
		}
	}
	if !batch8aContains(batch8aPrestigeBosses, name) {
		return
	}
	damagersValue, _ := batch8aField(payload, "damagers")
	outsider := false
	for _, other := range batch8aPlayerList(damagersValue) {
		if other != player && !s.batch8aGroupMates(player, other) {
			outsider = true
		}
	}
	group, _, _ := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	if !outsider || record == nil || !record.Prestige {
		return
	}
	record.Prestige = false
	s.batch8aStoreUpdate(record)
	s.batch8aTellGroup(group, "prestigeLost", nil, "")
}

// ---------------------------------------------------------------------------
// Pvm (groupironman/Pvm.GroupIronman.js)
// ---------------------------------------------------------------------------

const batch8aPvmConfirmMs = 60 * 1000

func (s *batch8aState) batch8aPvmRecordOf(player *game.Player) (*batch8aGroup, *batch8aRecord) {
	group, _, _ := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	if record == nil || record.Formed == 0 {
		return nil, nil
	}
	return group, record
}

func (s *batch8aState) batch8aWithOutsiders(player *game.Player, players []*game.Player) bool {
	for _, other := range players {
		if other != nil && other != player && !s.batch8aGroupMates(player, other) {
			return true
		}
	}
	return false
}

// batch8aPvmCanStart is "group-pvm:can-start".
func (s *batch8aState) batch8aPvmCanStart(request any) {
	playersValue, _ := batch8aField(request, "players")
	players := batch8aPlayerList(playersValue)
	activity := batch8aStringField(request, "activity")
	type prestigeGroup struct {
		group  *batch8aGroup
		player *game.Player
	}
	prestige := map[int]prestigeGroup{}
	var prestigeOrder []int
	judged := players
	if entrant := batch8aPlayerField(request, "entrant"); entrant != nil {
		judged = []*game.Player{entrant}
	}
	for _, player := range judged {
		if !s.batch8aIsGroupIronman(player) {
			continue
		}
		group, record := s.batch8aPvmRecordOf(player)
		if group == nil || !s.batch8aWithOutsiders(player, players) {
			continue
		}
		if record.Variant == "hardcore" {
			batch8aSetField(request, "allowed", false)
			key := "hardcoreOutsiders"
			if batch8aPlayerField(request, "entrant") != nil {
				key = "hardcoreOutsidersYou"
			}
			batch8aSetField(request, "reason", batch8aMessage(key, map[string]string{
				"name": player.Username, "activity": activity,
			}))
			return
		}
		if record.Prestige {
			if _, present := prestige[group.id]; !present {
				prestige[group.id] = prestigeGroup{group, player}
				prestigeOrder = append(prestigeOrder, group.id)
			}
		}
	}
	if batch8aBoolField(request, "confirms") {
		for _, id := range prestigeOrder {
			entry := prestige[id]
			s.batch8aPvmWarn(id, activity)
			s.batch8aTell(entry.player, "prestigeOutsidersWarning", map[string]string{"activity": activity})
		}
		return
	}
	var unwarned []prestigeGroup
	for _, id := range prestigeOrder {
		if !s.batch8aPvmWarnedOf(id, activity) {
			unwarned = append(unwarned, prestige[id])
		}
	}
	if len(unwarned) == 0 {
		for _, id := range prestigeOrder {
			delete(s.pvmWarnings, id)
		}
		return
	}
	for _, id := range prestigeOrder {
		s.batch8aPvmWarn(id, activity)
	}
	for _, entry := range unwarned {
		s.batch8aTellGroup(entry.group, "prestigeOutsidersWarning", map[string]string{"activity": activity}, "")
	}
	batch8aSetField(request, "allowed", false)
	batch8aSetField(request, "reason", batch8aMessage("prestigeOutsidersConfirm",
		map[string]string{"activity": activity}))
}

func (s *batch8aState) batch8aPvmWarn(groupID int, activity string) {
	s.pvmWarnings[groupID] = batch8aPvmWarning{activity: activity, until: s.now() + batch8aPvmConfirmMs}
}

func (s *batch8aState) batch8aPvmWarnedOf(groupID int, activity string) bool {
	warning, present := s.pvmWarnings[groupID]
	return present && warning.activity == activity && warning.until >= s.now()
}

// batch8aPvmStarted is "group-pvm:started".
func (s *batch8aState) batch8aPvmStarted(payload any) {
	playersValue, _ := batch8aField(payload, "players")
	players := batch8aPlayerList(playersValue)
	done := map[int]bool{}
	for _, player := range players {
		if !s.batch8aIsGroupIronman(player) {
			continue
		}
		group, record := s.batch8aPvmRecordOf(player)
		if group == nil || done[group.id] || !record.Prestige || !s.batch8aWithOutsiders(player, players) {
			continue
		}
		done[group.id] = true
		record.Prestige = false
		s.batch8aStoreUpdate(record)
		s.batch8aTellGroup(group, "prestigeLost", nil, "")
	}
}

// batch8aTeamSize is "combat-achievements:team-size".
func (s *batch8aState) batch8aTeamSize(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil || !s.batch8aIsGroupIronman(player) {
		return
	}
	group, _, _ := s.batch8aGroupOf(player)
	if group != nil && group.ironman {
		batch8aSetField(request, "size", len(group.members))
	} else {
		batch8aSetField(request, "size", 1)
	}
}

// ---------------------------------------------------------------------------
// Unlocks (groupironman/Unlocks.GroupIronman.js) and
// the transcribed group-ironman-unlocks.json conditions.
// ---------------------------------------------------------------------------

const (
	batch8aUnlocksScript = 3127 // gim_shared_bank_unlocks
	batch8aBitsPerVarp   = 32
	batch8aUnlockEnum    = 4216
	batch8aUnlockBase    = 80
	batch8aUnlockMax     = 200
	batch8aEligibleWeeks = 5
)

var batch8aUnlockDiaries = []string{
	"ardougne", "desert", "falador", "fremennik", "kandarin", "karamja",
	"kourend", "lumbridge", "morytania", "varrock", "western", "wilderness",
}

type batch8aUnlockCondition struct {
	equipped   []string // obj gamevals
	level99Any []string // skill names
	questPts   int
	combatLvl  int
	totalLvl   int
	diaryTier  string
	caTier     string
}

// batch8aUnlockConditions is data.conditions by bit;
// equipped names are the cache gamevals of upstream's
// ItemIdentifiers constants.
var batch8aUnlockConditions = map[int]batch8aUnlockCondition{
	0:  {equipped: []string{"rune_platebody"}},
	1:  {equipped: []string{"fighting_boots", "fancy_boots", "fancier_boots"}},
	2:  {level99Any: []string{"Mining", "Fishing", "Woodcutting", "Hunter", "Farming"}},
	3:  {level99Any: []string{"Cooking", "Smithing", "Fletching", "Firemaking", "Herblore", "Crafting", "Runecrafting", "Construction"}},
	4:  {level99Any: []string{"Agility", "Thieving", "Slayer"}},
	5:  {level99Any: []string{"Attack", "Strength", "Defence", "Magic", "Ranged", "Prayer", "Hitpoints"}},
	6:  {level99Any: []string{"Attack"}},
	7:  {level99Any: []string{"Strength"}},
	8:  {level99Any: []string{"Defence"}},
	9:  {level99Any: []string{"Ranged"}},
	10: {level99Any: []string{"Prayer"}},
	11: {level99Any: []string{"Magic"}},
	12: {level99Any: []string{"Runecrafting"}},
	13: {level99Any: []string{"Hunter"}},
	14: {level99Any: []string{"Hitpoints"}},
	15: {level99Any: []string{"Agility"}},
	16: {level99Any: []string{"Herblore"}},
	17: {level99Any: []string{"Thieving"}},
	18: {level99Any: []string{"Crafting"}},
	19: {level99Any: []string{"Fletching"}},
	20: {level99Any: []string{"Slayer"}},
	21: {level99Any: []string{"Construction"}},
	22: {level99Any: []string{"Mining"}},
	23: {level99Any: []string{"Smithing"}},
	24: {level99Any: []string{"Fishing"}},
	25: {level99Any: []string{"Cooking"}},
	26: {level99Any: []string{"Firemaking"}},
	27: {level99Any: []string{"Woodcutting"}},
	28: {level99Any: []string{"Farming"}},
	29: {questPts: 50},
	30: {questPts: 100},
	31: {questPts: 150},
	32: {questPts: 200},
	33: {combatLvl: 50},
	34: {combatLvl: 100},
	35: {combatLvl: 126},
	36: {diaryTier: "easy"},
	37: {diaryTier: "medium"},
	38: {diaryTier: "hard"},
	39: {diaryTier: "elite"},
	40: {caTier: "Easy"},
	41: {caTier: "Medium"},
	42: {caTier: "Hard"},
	43: {caTier: "Elite"},
	44: {totalLvl: 500},
	45: {totalLvl: 750},
	46: {totalLvl: 1000},
	47: {totalLvl: 1500},
	48: {totalLvl: 2000},
}

type batch8aUnlockTask struct {
	bit       int
	slots     int
	text      string
	condition *batch8aUnlockCondition
}

// batch8aTaskList is Unlocks.taskList: the cache's
// tasks (enum 4216 structs; params bit 1289, text
// 1546, slots 1547), in enum-key order.
func (s *batch8aState) batch8aTaskList() []batch8aUnlockTask {
	if s.tasksBuilt {
		return s.unlockTasks
	}
	s.tasksBuilt = true
	if s.unlockTasksFn != nil {
		s.unlockTasks = s.unlockTasksFn()
		return s.unlockTasks
	}
	if s.defs == nil {
		return nil
	}
	values, err := s.defs.GetEnumValues(batch8aUnlockEnum)
	if err != nil {
		return nil
	}
	keys := make([]int, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	for _, key := range keys {
		params, err := s.defs.GetStructParams(batch8aInt(values[key]))
		if err != nil {
			continue
		}
		bitValue, present := params[1289]
		if !present {
			continue
		}
		bit := batch8aInt(bitValue)
		if bit < 0 {
			continue
		}
		task := batch8aUnlockTask{bit: bit, slots: batch8aInt(params[1547])}
		task.text, _ = params[1546].(string)
		if condition, ok := batch8aUnlockConditions[bit]; ok {
			condition := condition
			task.condition = &condition
		}
		s.unlockTasks = append(s.unlockTasks, task)
	}
	return s.unlockTasks
}

func batch8aSkillIndex(name string) int {
	for skill := 0; skill < game.SkillCount; skill++ {
		if game.SkillName(skill) == name {
			return skill
		}
	}
	return -1
}

// batch8aMet is Unlocks.met.
func (s *batch8aState) batch8aMet(player *game.Player, condition *batch8aUnlockCondition) bool {
	if condition == nil || player == nil {
		return false
	}
	switch {
	case len(condition.equipped) > 0:
		for _, name := range condition.equipped {
			if id, ok := s.batch8aID("obj", name); ok && player.Equipment().ContainsNumber(id) {
				return true
			}
		}
		return false
	case len(condition.level99Any) > 0:
		for _, name := range condition.level99Any {
			if skill := batch8aSkillIndex(name); skill >= 0 && player.Skills().MaxLevel(skill) >= 99 {
				return true
			}
		}
		return false
	case condition.questPts > 0:
		return batch8aAttrInt64(player, "quest.points") >= int64(condition.questPts)
	case condition.combatLvl > 0:
		return player.Skills().CombatLevel() >= condition.combatLvl
	case condition.totalLvl > 0:
		return player.Skills().TotalLevel() >= condition.totalLvl
	case condition.diaryTier != "":
		for _, diary := range batch8aUnlockDiaries {
			query := map[string]any{
				"player": player, "diary": diary, "tier": condition.diaryTier, "complete": false,
			}
			s.emitEvent("diary:is-complete", query)
			if query["complete"] != true {
				return false
			}
		}
		return true
	case condition.caTier != "":
		query := map[string]any{
			"player": player, "tier": condition.caTier, "allTasksDone": false,
		}
		s.emitEvent("combat-achievements:tier", query)
		return query["allTasksDone"] == true
	}
	return false
}

// batch8aWeeksToWait is Unlocks.weeksToWait.
func (s *batch8aState) batch8aWeeksToWait(record *batch8aRecord) int {
	if record == nil || record.Formed == 0 {
		return batch8aEligibleWeeks
	}
	remaining := float64(record.Formed+batch8aEligibleWeeks*batch8aWeekMs-s.now()) / batch8aWeekMs
	weeks := int(math.Ceil(remaining))
	if weeks < 0 {
		weeks = 0
	}
	return weeks
}

// batch8aSpaces is Unlocks.spaces.
func (s *batch8aState) batch8aSpaces(record *batch8aRecord) int {
	done := map[int]bool{}
	if record != nil {
		for _, bit := range record.Unlocks {
			done[bit] = true
		}
	}
	extra := 0
	for _, task := range s.batch8aTaskList() {
		if done[task.bit] {
			extra += task.slots
		}
	}
	spaces := batch8aUnlockBase + extra
	if spaces > batch8aUnlockMax {
		spaces = batch8aUnlockMax
	}
	return spaces
}

// batch8aUnlock is Unlocks.unlock.
func (s *batch8aState) batch8aUnlock(player *game.Player, record *batch8aRecord) int {
	if s.batch8aWeeksToWait(record) > 0 {
		return 0
	}
	done := map[int]bool{}
	for _, bit := range record.Unlocks {
		done[bit] = true
	}
	var fresh []batch8aUnlockTask
	for _, task := range s.batch8aTaskList() {
		if !done[task.bit] && s.batch8aMet(player, task.condition) {
			fresh = append(fresh, task)
		}
	}
	if len(fresh) == 0 {
		return 0
	}
	for _, task := range fresh {
		record.Unlocks = append(record.Unlocks, task.bit)
	}
	sort.Ints(record.Unlocks)
	s.batch8aStoreUpdate(record)
	slots := 0
	for _, task := range fresh {
		slots += task.slots
	}
	return slots
}

// batch8aCapacity is "group-storage:capacity".
func (s *batch8aState) batch8aCapacity(request any) {
	record := s.batch8aStoreGet(batch8aIntField(request, "groupId", "groupID"))
	if record == nil {
		return
	}
	player := batch8aPlayerField(request, "player")
	before := s.batch8aSpaces(record)
	if player != nil && s.batch8aUnlock(player, record) > 0 {
		group, _, _ := s.batch8aGroupOf(player)
		s.batch8aTellGroup(group, "storageUnlocked", map[string]string{
			"slots": strconv.Itoa(s.batch8aSpaces(record) - before),
			"total": strconv.Itoa(s.batch8aSpaces(record)),
		}, "")
	}
	batch8aSetField(request, "capacity", s.batch8aSpaces(record))
}

// batch8aBitWords is Unlocks.bitWords.
func batch8aBitWords(record *batch8aRecord) [2]int {
	var words [2]int
	if record != nil {
		for _, bit := range record.Unlocks {
			if bit >= 0 && bit < batch8aBitsPerVarp*2 {
				words[bit/batch8aBitsPerVarp] |= 1 << uint(bit%batch8aBitsPerVarp)
			}
		}
	}
	return words
}

// batch8aUnlocksShow is Unlocks.show.
func (s *batch8aState) batch8aUnlocksShow(player *game.Player, record *batch8aRecord, popup int) {
	sender := batch8aSession(player)
	if sender == nil {
		return
	}
	words := batch8aBitWords(record)
	values := map[string]int{
		"if1": words[0], "if2": words[1], "if3": s.batch8aSpaces(record),
		"if4": batch8aUnlockMax, "if5": s.batch8aWeeksToWait(record),
	}
	for _, name := range []string{"if1", "if2", "if3", "if4", "if5"} {
		if varp, ok := s.batch8aID("varp", name); ok {
			player.SendVarp(varp, values[name])
		}
	}
	if group, ok := s.batch8aID("interface", "gim_shared_bank_unlocks"); ok {
		sender.SendSubInterface(popup, group, 0)
	}
	if universe, ok := s.batch8aID("component", "gim_shared_bank_unlocks:universe"); ok {
		sender.SendClientScript(batch8aUnlocksScript,
			game.ClientScriptInt(universe), game.ClientScriptInt(popup), game.ClientScriptInt(0))
	}
	s.hosts[player] = popup
}

// batch8aStorageButton is "group-storage:unlocks".
func (s *batch8aState) batch8aStorageButton(request any) {
	record := s.batch8aStoreGet(batch8aIntField(request, "groupId", "groupID"))
	if record == nil {
		return
	}
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	batch8aSetField(request, "handled", true)
	s.batch8aUnlocksShow(player, record, batch8aIntField(request, "popup"))
}

// batch8aUnlocksFromSettings is Unlocks.fromSettings.
func (s *batch8aState) batch8aUnlocksFromSettings(player *game.Player) {
	group, _, _ := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aStoreGet(group.id)
	}
	if record == nil {
		return
	}
	if popup, ok := s.batch8aID("component", "gim_settings:popup"); ok {
		s.batch8aUnlocksShow(player, record, popup)
	}
}

// batch8aUnlocksClick is Unlocks.click.
func (s *batch8aState) batch8aUnlocksClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	group, ok := s.batch8aID("interface", "gim_shared_bank_unlocks")
	if !ok || event.ButtonID>>16 != group {
		return
	}
	event.Handled = true
	if exit, resolved := s.batch8aID("component", "gim_shared_bank_unlocks:exit"); !resolved || event.ButtonID != exit {
		return
	}
	popup, present := s.hosts[event.Player]
	if !present {
		return
	}
	delete(s.hosts, event.Player)
	if sender := batch8aSession(event.Player); sender != nil {
		sender.CloseSubInterface(popup)
	}
	if shared, resolved := s.batch8aID("component", "shared_bank:popup"); resolved && popup == shared {
		s.emitEvent("group-storage:popup-closed", map[string]any{"player": event.Player})
	}
}

// ---------------------------------------------------------------------------
// Houses (groupironman/Houses.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aHouseTitle           = "Whose house?"
	batch8aHouseNoneOnline      = "None of your group members are online."
	batch8aHouseNoPrevious      = "You haven't teleported to a group member's house yet."
	batch8aHousePreviousOffline = "That group member isn't online."
)

type batch8aMate struct {
	name    string
	account string
	player  *game.Player
}

func (s *batch8aState) batch8aMates(group *batch8aGroup, account string) []batch8aMate {
	var mates []batch8aMate
	for _, member := range group.members {
		if !member.online || member.account == account {
			continue
		}
		if player := s.batch8aOnlinePlayer(member.account); player != nil {
			mates = append(mates, batch8aMate{member.name, member.account, player})
		}
	}
	return mates
}

// batch8aGroupHouse is "teleports:group-house".
func (s *batch8aState) batch8aGroupHouse(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	group, _, account := s.batch8aGroupOf(player)
	if group == nil || !group.ironman || !s.batch8aIsGroupIronman(player) {
		return
	}
	batch8aSetField(request, "handled", true)
	pickValue, _ := batch8aField(request, "pick")
	pick, _ := pickValue.(func(*game.Player))
	goTo := func(mate batch8aMate) {
		player.SetAttribute(batch8aLastHouseAttribute, mate.account)
		if pick != nil {
			pick(mate.player)
		}
	}
	online := s.batch8aMates(group, account)
	if batch8aBoolField(request, "previous") {
		last, _ := player.GetAttribute(batch8aLastHouseAttribute).(string)
		if last == "" {
			player.SendMessage(batch8aHouseNoPrevious)
			return
		}
		for _, mate := range online {
			if mate.account == last {
				goTo(mate)
				return
			}
		}
		player.SendMessage(batch8aHousePreviousOffline)
		return
	}
	if len(online) == 0 {
		player.SendMessage(batch8aHouseNoneOnline)
		return
	}
	if len(online) > 5 {
		online = online[:5]
	}
	options := make([]batch8aOption, 0, len(online))
	for _, mate := range online {
		mate := mate
		options = append(options, batch8aOption{mate.name, func() { goTo(mate) }})
	}
	s.batch8aPrompt(player, batch8aHouseTitle, options...)
}

// ---------------------------------------------------------------------------
// Node (groupironman/Node.GroupIronman.js)
// ---------------------------------------------------------------------------

var (
	batch8aNodeArrival      = game.Location{X: 3095, Y: 3039, Z: 0}
	batch8aLumbridgeArrival = game.Location{X: 3217, Y: 3236, Z: 0}
)

const (
	batch8aTonyName        = "Group Ironman tutor"
	batch8aMaggieName      = "Group Storage tutor"
	batch8aBankRefused     = "This bank is for new adventurers only, you cannot access it as you've already started your Group Ironman journey."
	batch8aNotGroupIronman = "Only Group Ironmen can use this."
	batch8aBoatRefused     = "Only Group Ironmen can cross over to The Node. If you wish to become a Group Ironman, speak to the Ironman tutor north-east of here."
	batch8aArrived         = "Welcome to The Node. Form your group here before you set out."
	batch8aRenamePrompt    = "Enter your group's new name:"
	batch8aManageOption    = "I'd like to manage my group."
	batch8aOptionsTitle    = "Select an Option"
	batch8aCreateOption    = "Create a group."
	batch8aStepDownOption  = "Step down as leader."
	batch8aCancelStepDown  = "Cancel stepping down."
	batch8aRemoveOption    = "Remove or keep a member."
	batch8aStatusOption    = "Group status."
	batch8aRenameOption    = "Rename group."
	batch8aLeaveOption     = "I'd like to leave the group."
	batch8aLeaveSure       = "Are you sure you want to leave your group?"
	batch8aYesLeave        = "Yes, leave my group."
	batch8aNoLeave         = "No, I changed my mind."
	batch8aFineOption      = "I'm fine, thanks."
	batch8aChooseMode      = "You aren't in a group. Choose a game mode for the mainland."
	batch8aNotFormed       = "Your group hasn't been formed yet. Its leader forms it with Confirm on the group tab; to go without it, leave it first."
	batch8aFormedSince     = "Your group has been formed: use the portal again to leave as a Group Ironman."
	batch8aStayOption      = "Stay on The Node."
	batch8aBankOption      = "I'd like to access my bank account please."
)

var batch8aLeavingModes = [][2]string{
	{"Become an Ironman.", "ironman"},
	{"Become a Hardcore Ironman.", "hardcore"},
	{"Become an Ultimate Ironman.", "ultimate"},
	{"Play without Ironman mode.", "none"},
}

// batch8aTeleport is Node.teleport.
func (s *batch8aState) batch8aTeleport(player *game.Player, destination game.Location) {
	if s.teleportFn != nil {
		s.teleportFn(player, destination)
		return
	}
	if !game.CheckTeleportReqs(player, destination, 0, "") {
		return
	}
	game.ConfirmTeleport(player, destination, func(*game.Item) {
		game.Teleport(player, destination, game.TeleportTypeNormal, nil, nil)
	}, 0, game.TeleportConfirmOptions{})
}

// batch8aTutorialDestination is
// "tutorial-island:destination".
func (s *batch8aState) batch8aTutorialDestination(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil || !s.batch8aIsGroupIronman(player) {
		return
	}
	batch8aSetField(request, "location", batch8aNodeArrival)
	batch8aSetField(request, "welcome", batch8aArrived)
}

func (s *batch8aState) batch8aInFormedGroup(player *game.Player) bool {
	group, _, _ := s.batch8aGroupOf(player)
	if group == nil {
		return false
	}
	record := s.batch8aStoreGet(group.id)
	return record != nil && record.Formed != 0
}

// batch8aPortal is Node.portal ("Portal" Enter).
func (s *batch8aState) batch8aPortal(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	toNode := false
	for _, name := range []string{"gim_portal_lumbridge", "gim_portal_lumbridge_portal"} {
		if id, ok := s.batch8aID("loc", name); ok && event.ObjectID == id {
			toNode = true
		}
	}
	toMainland := false
	if id, ok := s.batch8aID("loc", "gim_portal"); ok && event.ObjectID == id {
		toMainland = true
	}
	if !toNode && !toMainland {
		return false
	}
	if !s.batch8aIsGroupIronman(player) {
		player.SendMessage(batch8aNotGroupIronman)
		return true
	}
	if toMainland && !s.batch8aInFormedGroup(player) {
		if group, _, _ := s.batch8aGroupOf(player); group != nil {
			player.SendMessage(batch8aNotFormed)
		} else {
			s.batch8aChooseLeavingMode(player)
		}
		return true
	}
	if toMainland {
		player.SetAttribute(batch8aExperiencedAttribute, true)
	}
	if toNode {
		s.batch8aTeleport(player, batch8aNodeArrival)
	} else {
		s.batch8aTeleport(player, batch8aLumbridgeArrival)
	}
	return true
}

// batch8aChooseLeavingMode is Node.chooseMode.
func (s *batch8aState) batch8aChooseLeavingMode(player *game.Player) {
	options := make([]batch8aOption, 0, len(batch8aLeavingModes)+1)
	for _, entry := range batch8aLeavingModes {
		mode := entry[1]
		options = append(options, batch8aOption{entry[0], func() { s.batch8aLeaveAs(player, mode) }})
	}
	options = append(options, batch8aOption{batch8aStayOption, func() {}})
	s.batch8aPrompt(player, batch8aChooseMode, options...)
}

// batch8aLeaveAs is Node.leaveAs.
func (s *batch8aState) batch8aLeaveAs(player *game.Player, mode string) {
	if !s.batch8aIsGroupIronman(player) {
		return
	}
	if group, _, _ := s.batch8aGroupOf(player); group != nil {
		if s.batch8aInFormedGroup(player) {
			player.SendMessage(batch8aFormedSince)
		} else {
			player.SendMessage(batch8aNotFormed)
		}
		return
	}
	s.batch8aSetMode(player, mode)
	if s.batch8aIsGroupIronman(player) {
		return
	}
	player.SetAttribute(batch8aExperiencedAttribute, true)
	s.batch8aTeleport(player, batch8aLumbridgeArrival)
}

// batch8aRowboat is Node.rowboat ("Rowboat" Travel).
func (s *batch8aState) batch8aRowboat(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if id, ok := s.batch8aID("loc", "gim_boat"); !ok || event.ObjectID != id {
		return false
	}
	player := event.Player
	if !s.batch8aIsGroupIronman(player) {
		player.SendMessage(batch8aBoatRefused)
		return true
	}
	leave := map[string]any{"player": player, "handled": false}
	s.emitEvent("tutorial-island:leave", leave)
	if leave["handled"] != true {
		s.batch8aTeleport(player, batch8aNodeArrival)
	}
	return true
}

// batch8aHelmTeleport is Node.helmTeleport.
func (s *batch8aState) batch8aHelmTeleport(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !s.batch8aIsGroupIronman(event.Player) {
		event.Player.SendMessage(batch8aNotGroupIronman)
		return true
	}
	s.batch8aTeleport(event.Player, batch8aNodeArrival)
	return true
}

// batch8aChest is Node.chest ("Chest" Bank).
func (s *batch8aState) batch8aChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if id, ok := s.batch8aID("loc", "gim_bank_chest"); !ok || event.ObjectID != id {
		return false
	}
	return s.batch8aBank(event.Player)
}

// batch8aMaggieBank is Node.bank on Maggie.
func (s *batch8aState) batch8aMaggieBank(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.batch8aBank(event.Player)
}

// batch8aBank is Node.bank.
func (s *batch8aState) batch8aBank(player *game.Player) bool {
	if batch8aIsExperienced(player) {
		player.SendMessage(batch8aBankRefused)
		return true
	}
	if s.bankFn != nil {
		s.bankFn(player)
	} else {
		game.BankOpen(player)
	}
	return true
}

// batch8aManage is Node.manage.
func (s *batch8aState) batch8aManage(player *game.Player, group *batch8aGroup) {
	if group == nil {
		s.batch8aPrompt(player, batch8aOptionsTitle,
			batch8aOption{batch8aCreateOption, func() {
				s.emitEvent("grouping:create", map[string]any{"player": player})
			}},
			batch8aOption{batch8aFineOption, func() {}})
		return
	}
	leave := func() {
		s.batch8aPrompt(player, batch8aLeaveSure,
			batch8aOption{batch8aYesLeave, func() {
				s.emitEvent("grouping:leave", map[string]any{"player": player})
			}},
			batch8aOption{batch8aNoLeave, func() {}})
	}
	stepDownLabel := batch8aStepDownOption
	if group.stepDown != "" {
		stepDownLabel = batch8aCancelStepDown
	}
	s.batch8aPrompt(player, batch8aOptionsTitle,
		batch8aOption{batch8aStatusOption, func() {
			s.batch8aPrompt(player, batch8aOptionsTitle,
				batch8aOption{batch8aLeaveOption, leave},
				batch8aOption{batch8aFineOption, func() {}})
		}},
		batch8aOption{batch8aRenameOption, func() { s.batch8aSettingsRename(player) }},
		batch8aOption{stepDownLabel, func() { s.batch8aSettingsStepDown(player) }},
		batch8aOption{batch8aRemoveOption, func() { s.batch8aSettingsManageMembers(player) }},
		batch8aOption{batch8aFineOption, func() {}})
}

// batch8aNodeChoice is Node.choice
// ("npc-dialogue:choice").
func (s *batch8aState) batch8aNodeChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, option := event.Player, event.Option
	if event.DefinitionName == batch8aTonyName && option == batch8aManageOption && s.batch8aIsGroupIronman(player) {
		group, member, _ := s.batch8aGroupOf(player)
		if group == nil || (member != nil && member.role == "leader") {
			event.End = true
			s.batch8aManage(player, group)
			return
		}
	}
	switch {
	case event.DefinitionName == batch8aTonyName && option == batch8aYesLeave:
		s.emitEvent("grouping:leave", map[string]any{"player": player})
	case event.DefinitionName == batch8aTonyName && option == batch8aRenameOption:
		_, member, _ := s.batch8aGroupOf(player)
		if member != nil && member.role == "leader" {
			event.End = true
			if sender := batch8aSession(player); sender != nil {
				sender.SendInterfaceRemoval()
			}
			player.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(name string) {
				s.emitEvent("grouping:rename", map[string]any{"player": player, "name": name})
			}})
			if sender := batch8aSession(player); sender != nil {
				sender.SendEnterInputPrompt(batch8aRenamePrompt)
			}
		}
	case event.DefinitionName == batch8aMaggieName && option == batch8aBankOption && !batch8aIsExperienced(player):
		event.End = true
		s.batch8aBank(player)
	}
}

// ---------------------------------------------------------------------------
// Armour (groupironman/Armour.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aArmourGiven     = "There you go. Wear it with pride."
	batch8aArmourAlready   = "I think you've already got the whole set."
	batch8aArmourMainland  = "You can only change your Group Iron mode if you haven't been to the mainland."
	batch8aArmourNoSpace   = "You don't have enough inventory space."
	batch8aArmourCrumbled  = "The platebody crumbles to dust as you attempt to equip it. You can get a new one from an Ironman tutor."
	batch8aArmourUnranked  = "An Unranked Group Ironman can't change their Group Iron mode."
	batch8aArmourOldArmour = "The armour of your old Group Iron mode crumbles to dust."
)

func batch8aArmourNames(variant string) func(string) string {
	prefix := "group_ironman"
	if variant == "hardcore" {
		prefix = "hardcore_group_ironman"
	}
	suffix := ""
	if variant == "unranked" {
		suffix = "_unranked"
	}
	return func(piece string) string { return prefix + "_" + piece + suffix }
}

// batch8aGroupSize is Armour.groupSize: 2 to 5.
func (s *batch8aState) batch8aGroupSize(player *game.Player) int {
	group, _, _ := s.batch8aGroupOf(player)
	size := 0
	if group != nil {
		size = len(group.members)
	}
	if size < 2 {
		size = 2
	}
	if size > 5 {
		size = 5
	}
	return size
}

// batch8aSetOf is Armour.setOf; unresolved pieces are
// dropped (fail closed, see header).
func (s *batch8aState) batch8aSetOf(variant string, size int) []int {
	name := batch8aArmourNames(variant)
	var ids []int
	for _, piece := range []string{"helm", fmt.Sprintf("platebody0%d", size), "platelegs", "gloves"} {
		if id, ok := s.batch8aID("obj", name(piece)); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *batch8aState) batch8aArmourFor(player *game.Player) []int {
	variant := batch8aVariantOfMode(s.batch8aModeOf(player))
	return s.batch8aSetOf(variant, s.batch8aGroupSize(player))
}

// batch8aPlatebodySize is Armour.platebodySize.
func (s *batch8aState) batch8aPlatebodySize(itemID int) (int, bool) {
	for _, variant := range []string{"ranked", "hardcore", "unranked"} {
		for _, size := range []int{2, 3, 4, 5} {
			if id, ok := s.batch8aID("obj", batch8aArmourNames(variant)(fmt.Sprintf("platebody0%d", size))); ok && id == itemID {
				return size, true
			}
		}
	}
	return 0, false
}

// batch8aGiveArmour is Armour.giveArmour.
func (s *batch8aState) batch8aGiveArmour(player *game.Player) string {
	if !s.batch8aIsGroupIronman(player) {
		return batch8aNotGroupIronman
	}
	var missing []int
	for _, id := range s.batch8aArmourFor(player) {
		if !player.Inventory().ContainsNumber(id) && !player.Equipment().ContainsNumber(id) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return batch8aArmourAlready
	}
	if player.Inventory().GetFreeSlots() < len(missing) {
		return batch8aArmourNoSpace
	}
	for _, id := range missing {
		player.Inventory().Add(game.NewItem(id, 1), true)
	}
	return batch8aArmourGiven
}

// batch8aTonySays is Armour.tonySays.
func (s *batch8aState) batch8aTonySays(player *game.Player, text string, npcID int) {
	if npcID == 0 {
		npcID, _ = s.batch8aID("npc", "ironman_tutor_node")
	}
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, npcID, text)))
	}
}

// batch8aTonyArmour is Armour.tonyArmour.
func (s *batch8aState) batch8aTonyArmour(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.batch8aTonySays(event.Player, s.batch8aGiveArmour(event.Player), event.NpcID)
	return true
}

// batch8aCrate is Armour.crate.
func (s *batch8aState) batch8aCrate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	say := func(text string) bool {
		player.SendMessage(text)
		return true
	}
	if !s.batch8aIsGroupIronman(player) {
		return say(batch8aNotGroupIronman)
	}
	crateVariant := "ranked"
	if id, ok := s.batch8aID("loc", "gim_armour_crate_hardcore"); ok && event.ObjectID == id {
		crateVariant = "hardcore"
	}
	variant := batch8aVariantOfMode(s.batch8aModeOf(player))
	if variant == crateVariant || (variant == "unranked" && crateVariant == "ranked") {
		return say(s.batch8aGiveArmour(player))
	}
	if variant == "unranked" {
		return say(batch8aArmourUnranked)
	}
	if batch8aIsExperienced(player) {
		s.batch8aTonySays(player, batch8aArmourMainland, 0)
		return true
	}
	if group, _, _ := s.batch8aGroupOf(player); group != nil {
		s.batch8aTell(player, "unrankedInGroup", nil)
		return true
	}
	label := batch8aVariants[crateVariant].label
	title := fmt.Sprintf("Become a %s?", label)
	if s.batch8aHoldsOtherArmour(player, crateVariant) {
		title += " Your old armour will crumble."
	}
	s.batch8aPrompt(player, title,
		batch8aOption{"Yes.", func() {
			s.batch8aSetMode(player, batch8aModeOfVariant(crateVariant))
			if s.batch8aDestroyOtherArmour(player, crateVariant) {
				player.SendMessage(batch8aArmourOldArmour)
			}
			player.SendMessage(s.batch8aGiveArmour(player))
		}},
		batch8aOption{"No.", func() {}})
	return true
}

func (s *batch8aState) batch8aOtherModesArmour(keep string) map[int]bool {
	ids := map[int]bool{}
	for _, variant := range []string{"ranked", "hardcore", "unranked"} {
		if variant == keep {
			continue
		}
		for _, size := range []int{2, 3, 4, 5} {
			for _, id := range s.batch8aSetOf(variant, size) {
				ids[id] = true
			}
		}
	}
	return ids
}

func (s *batch8aState) batch8aArmourContainers(player *game.Player) []game.Container {
	containers := []game.Container{player.Inventory(), player.Equipment()}
	return append(containers, batch8aBanks(player)...)
}

func (s *batch8aState) batch8aHoldsOtherArmour(player *game.Player, keep string) bool {
	ids := s.batch8aOtherModesArmour(keep)
	for _, container := range s.batch8aArmourContainers(player) {
		for _, item := range container.Items() {
			if ids[item.ID()] {
				return true
			}
		}
	}
	return false
}

func (s *batch8aState) batch8aDestroyOtherArmour(player *game.Player, keep string) bool {
	ids := s.batch8aOtherModesArmour(keep)
	strip := func(container game.Container) bool {
		setter, canSet := container.(interface {
			SetItem(slot int, item game.Item)
		})
		removed := false
		for slot, item := range container.Items() {
			if ids[item.ID()] {
				if canSet {
					setter.SetItem(slot, game.NewItem(-1, 0))
				}
				removed = true
			}
		}
		return removed
	}
	removed := false
	if strip(player.Inventory()) {
		removed = true
		player.Inventory().RefreshItems()
	}
	if strip(player.Equipment()) {
		removed = true
		player.Equipment().RefreshItems()
	}
	for _, bank := range batch8aBanks(player) {
		if strip(bank) {
			removed = true
			bank.SortItems()
		}
	}
	return removed
}

// batch8aCrumble is Armour.crumble (onCanEquip).
func (s *batch8aState) batch8aCrumble(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Allow != nil && !*event.Allow {
		return
	}
	player := event.Player
	if !s.batch8aIsGroupIronman(player) {
		return
	}
	size, isPlatebody := s.batch8aPlatebodySize(event.Item.ID())
	if !isPlatebody || size == s.batch8aGroupSize(player) {
		return
	}
	allow := false
	event.Allow = &allow
	player.Inventory().Delete(event.Item.ID(), 1)
	player.SendMessage(batch8aArmourCrumbled)
}

// batch8aAdamArmour is "ironman:armour".
func (s *batch8aState) batch8aAdamArmour(request any) {
	if items, present := batch8aField(request, "items"); present && items != nil {
		return
	}
	player := batch8aPlayerField(request, "player")
	if player != nil && s.batch8aIsGroupIronman(player) {
		batch8aSetField(request, "items", s.batch8aArmourFor(player))
	}
}

// ---------------------------------------------------------------------------
// Recruiting (groupironman/Recruiting.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aTargetPlayerFlag  = 1 << 14
	batch8aStatusNone        = 0
	batch8aStatusInviting    = 1
	batch8aStatusNotInviting = 2
	batch8aNodeMinX          = 3072
	batch8aNodeMinY          = 2995
	batch8aNodeMaxX          = 3135
	batch8aNodeMaxY          = 3071
	batch8aNotInviting       = "Turn on Inviting in your group's tab first."
	batch8aApplyLabel        = "Apply"
)

// batch8aStatusOf is Recruiting.statusOf.
func (s *batch8aState) batch8aStatusOf(player *game.Player, member *batch8aMember) int {
	if member == nil || member.role != "leader" {
		return batch8aStatusNone
	}
	if s.inviting[player] {
		return batch8aStatusInviting
	}
	return batch8aStatusNotInviting
}

// batch8aToggleInviting is Recruiting.toggle.
func (s *batch8aState) batch8aToggleInviting(player *game.Player) {
	_, member, _ := s.batch8aGroupOf(player)
	if member == nil || member.role != "leader" {
		player.SendMessage(batch8aLeaderOnly)
		return
	}
	if s.inviting[player] {
		delete(s.inviting, player)
	} else {
		s.inviting[player] = true
	}
	if varbit, ok := s.batch8aID("varbit", "gim_invitationstatus"); ok {
		game.SendVarbit(player, varbit, s.batch8aStatusOf(player, member))
	}
}

// batch8aTargetFlags is Recruiting.targetFlags.
func (s *batch8aState) batch8aTargetFlags(player *game.Player, member *batch8aMember) {
	if member == nil || member.role != "leader" {
		return
	}
	if sender := batch8aSession(player); sender != nil {
		if uid, ok := s.batch8aID("component", "gim_creation_sidepanel:invite"); ok {
			sender.SendInterfaceFlagsRange(uid, -1, -1, batch8aTargetPlayerFlag)
		}
	}
}

func (s *batch8aState) batch8aInvite(player, target *game.Player) {
	s.emitEvent("grouping:invite", map[string]any{"player": player, "target": target})
}

// batch8aTargetInvite is Recruiting.targetInvite
// ("magic:spell-on-player"; the Go payload is the
// listener's SpellOnPlayerEvent, read by field).
func (s *batch8aState) batch8aTargetInvite(payload any) {
	uid, ok := s.batch8aID("component", "gim_creation_sidepanel:invite")
	if !ok || batch8aIntField(payload, "spellWidget") != uid {
		return
	}
	batch8aSetField(payload, "handled", true)
	s.batch8aInvite(batch8aPlayerField(payload, "player"), batch8aPlayerField(payload, "target"))
}

// batch8aOnNode is Recruiting.onNode.
func batch8aOnNode(player *game.Player) bool {
	if player == nil {
		return false
	}
	at := player.Location()
	return at.Z == 0 && at.X >= batch8aNodeMinX && at.X <= batch8aNodeMaxX &&
		at.Y >= batch8aNodeMinY && at.Y <= batch8aNodeMaxY
}

// batch8aApply is Recruiting.apply
// ("player:option-route"; the Go payload is
// plugins.PlayerOptionRouteEvent).
func (s *batch8aState) batch8aApply(payload any) {
	player := batch8aPlayerField(payload, "player")
	target := batch8aPlayerField(payload, "target")
	if player == nil || batch8aIntField(payload, "option") != batch8aApplyOptionSlot ||
		!batch8aOnNode(player) || !s.batch8aIsGroupIronman(player) {
		return
	}
	group, member, _ := s.batch8aGroupOf(player)
	batch8aSetField(payload, "handled", true)
	if member != nil && member.role != "leader" {
		player.SendMessage(batch8aLeaderOnly)
		return
	}
	var formed int64
	if group != nil && group.ironman {
		if record := s.batch8aStoreGet(group.id); record != nil {
			formed = record.Formed
		}
	}
	if formed != 0 && !s.inviting[player] {
		player.SendMessage(batch8aNotInviting)
		return
	}
	s.batch8aInvite(player, target)
}

// batch8aInvited is Recruiting.invited
// ("grouping:changed" "invited").
func (s *batch8aState) batch8aInvited(payload any) {
	if batch8aStringField(payload, "type") != "invited" {
		return
	}
	groupValue, _ := batch8aField(payload, "group")
	group := s.batch8aParseGroup(groupValue)
	if group == nil || !group.ironman {
		return
	}
	invitee := s.batch8aOnlinePlayer(batch8aStringField(payload, "target"))
	inviter := group.memberOf(batch8aStringField(payload, "actor"))
	if invitee == nil || inviter == nil {
		return
	}
	var formed int64
	if record := s.batch8aStoreGet(group.id); record != nil {
		formed = record.Formed
	}
	text := fmt.Sprintf("%s wants to form a group with you.", inviter.name)
	chatType := batch8aInviteForming
	if formed != 0 {
		text = fmt.Sprintf("%s wants you to join their group.", inviter.name)
		chatType = batch8aInviteFormed
	}
	if sender := batch8aSession(invitee); sender != nil {
		sender.SendPacket(protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
			Kind: protocol.ChatKindGame, Text: "|" + text, From: inviter.name,
			PlayerID: -1, ChatType: chatType, HasChatType: true,
		}))
	}
}

func batch8aShowApply(player *game.Player, shown bool) {
	if player == nil || player.IsPlayerBot() {
		return
	}
	if sender := batch8aSession(player); sender != nil {
		option := ""
		if shown {
			option = batch8aApplyLabel
		}
		sender.SendPlayerOption(batch8aApplyOptionSlot, option, false)
	}
}

// batch8aNodeArea is Recruiting.nodeArea: Apply on
// players on The Node, for Group Ironmen.
func (s *batch8aState) batch8aNodeArea() *game.Area {
	area := game.NewArea("The Node", []game.Boundary{
		game.NewBoundary(batch8aNodeMinX, batch8aNodeMaxX, batch8aNodeMinY, batch8aNodeMaxY, 0),
	})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			if player := actor.AsPlayer(); player != nil && s.batch8aIsGroupIronman(player) {
				batch8aShowApply(player, true)
			}
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.IsPlayer() && !logout {
			if player := actor.AsPlayer(); player != nil {
				batch8aShowApply(player, false)
			}
		}
	}
	return area
}

// ---------------------------------------------------------------------------
// Tab (groupironman/Tab.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aNoSlot            = 0xffff
	batch8aOwnerRank         = 126
	batch8aMemberRank        = 0
	batch8aPrestigeBit       = 1 << 28
	batch8aWorld             = 1
	batch8aListPlayersScript = 4448
	batch8aNameButtonScript  = 4447
	batch8aCreateNameEnum    = 4053
	batch8aNameButtonLabel   = "<col=ff981f>Group name</col>"
	batch8aLimitedScript     = 5261
	batch8aNoGroupNode       = "Create a group here, then invite other Group Ironmen."
	batch8aNoGroup           = "You are not in a group. Groups are formed on The Node."
	batch8aTabNamePrompt     = "Enter your group's name:"
	batch8aInviteHelp        = "Use Invite on a player to invite them."
)

var batch8aRuneDayEpochMs = time.Date(2002, 2, 27, 0, 0, 0, 0, time.UTC).UnixMilli()

// batch8aTabValue is Tab.TAB_VALUE by mode.
var batch8aTabValue = map[string]int{
	"group": 4, "group-hardcore": 5, "group-unranked": 6,
}

func batch8aRuneDay(ms int64) int {
	day := int(math.Floor(float64(ms-batch8aRuneDayEpochMs) / float64(batch8aDayMs)))
	if day < 0 {
		day = 0
	}
	return day
}

// batch8aSettingsSnapshot is Tab.settingsSnapshot.
func (s *batch8aState) batch8aSettingsSnapshot(group *batch8aGroup, record *batch8aRecord) *protocol.ClanSettingsSnapshot {
	s.updateNum++
	ownerSlot := batch8aNoSlot
	members := make([]protocol.ClanSettingsMember, 0, len(group.members))
	for index, member := range group.members {
		rank := batch8aMemberRank
		if member.role == "leader" {
			rank = batch8aOwnerRank
			if ownerSlot == batch8aNoSlot {
				ownerSlot = index
			}
		}
		extraInfo := 0
		if record.Formed != 0 && batch8aContains(record.Originals, member.account) {
			extraInfo = batch8aPrestigeBit
		}
		joined := member.joined
		if joined == 0 {
			joined = s.now()
		}
		members = append(members, protocol.ClanSettingsMember{
			Name: member.name, Rank: rank, ExtraInfo: extraInfo,
			JoinRuneDay: batch8aRuneDay(joined),
		})
	}
	formed := record.Formed
	if formed == 0 {
		formed = s.now()
	}
	prestige, lives := 0, 0
	if record.Prestige {
		prestige = 1
	}
	if record.Variant == "hardcore" {
		lives = record.Lives
	}
	return &protocol.ClanSettingsSnapshot{
		UpdateNum: s.updateNum, CreationTime: batch8aRuneDay(formed),
		Name: batch8aChannelName(group), AllowGuests: false,
		TalkRank: 0, KickRank: batch8aOwnerRank,
		OwnerSlot: ownerSlot, ReplacementOwnerSlot: batch8aNoSlot,
		Members: members, Banned: []string{},
		Settings: []protocol.ClanSetting{
			{ID: 37, Value: len(group.members)},
			{ID: 39, Value: prestige},
			{ID: 40, Value: 0},
			{ID: 41, Value: lives},
		},
	}
}

// batch8aChannelSnapshot is Tab.channelSnapshot.
func (s *batch8aState) batch8aChannelSnapshot(group *batch8aGroup) *protocol.ClanChannelSnapshot {
	var users []protocol.ClanChannelUser
	for _, member := range group.members {
		if !member.online {
			continue
		}
		rank := batch8aMemberRank
		if member.role == "leader" {
			rank = batch8aOwnerRank
		}
		users = append(users, protocol.ClanChannelUser{
			Name: member.name, Rank: rank, World: batch8aWorld,
		})
	}
	return &protocol.ClanChannelSnapshot{
		Key: group.id, UpdateNum: s.updateNum, Name: batch8aChannelName(group),
		TalkRank: 0, KickRank: batch8aOwnerRank, Users: users,
	}
}

// batch8aSendRoles is Tab.sendRoles.
func (s *batch8aState) batch8aSendRoles(player *game.Player, member *batch8aMember) {
	leader, isMember, leaving := 0, 0, 0
	if member != nil {
		isMember = 1
		if member.role == "leader" {
			leader = 1
		}
		if member.leaving {
			leaving = 1
		}
	}
	for name, value := range map[string]int{
		"gim_i_am_leader": leader, "gim_i_am_member": isMember, "gim_pending_leave": leaving,
	} {
		if varbit, ok := s.batch8aID("varbit", name); ok {
			game.SendVarbit(player, varbit, value)
		}
	}
}

// batch8aSendGroup is Tab.sendGroup.
func (s *batch8aState) batch8aSendGroup(player *game.Player, group *batch8aGroup, member *batch8aMember, record *batch8aRecord) {
	s.batch8aSendRoles(player, member)
	if varbit, ok := s.batch8aID("varbit", "gim_affinitystatus"); ok {
		game.SendVarbit(player, varbit, 3)
	}
	if varbit, ok := s.batch8aID("varbit", "gim_invitationstatus"); ok {
		game.SendVarbit(player, varbit, s.batch8aStatusOf(player, member))
	}
	if sender := batch8aSession(player); sender != nil {
		sender.SendPacket(protocol.EncodeClanSettingsFull(batch8aGimClan, s.batch8aSettingsSnapshot(group, record)))
		sender.SendPacket(protocol.EncodeClanChannelFull(batch8aGimClan, s.batch8aChannelSnapshot(group)))
	}
}

// batch8aSendCreation is Tab.sendCreation.
func (s *batch8aState) batch8aSendCreation(player *game.Player, group *batch8aGroup, member *batch8aMember) {
	sender := batch8aSession(player)
	if sender == nil {
		return
	}
	names := make([]string, 0, 5)
	for _, entry := range group.members {
		names = append(names, entry.name)
	}
	for len(names) < 5 {
		names = append(names, "")
	}
	memberName := ""
	if member != nil {
		memberName = member.name
	}
	if contents, ok := s.batch8aID("component", "gim_creation_sidepanel:contents"); ok {
		args := []game.ClientScriptArg{game.ClientScriptInt(contents)}
		for _, name := range names[:5] {
			args = append(args, game.ClientScriptString(name))
		}
		args = append(args, game.ClientScriptString(memberName))
		sender.SendClientScript(batch8aListPlayersScript, args...)
	}
	if member != nil && member.role == "leader" {
		if universe, ok := s.batch8aID("component", "gim_creation_sidepanel:universe"); ok {
			if nameButton, resolved := s.batch8aID("component", "gim_creation_sidepanel:name"); resolved {
				label := group.name
				if label == "" {
					label = batch8aNameButtonLabel
				}
				sender.SendClientScript(batch8aNameButtonScript,
					game.ClientScriptInt(universe), game.ClientScriptInt(nameButton),
					game.ClientScriptInt(batch8aCreateNameEnum), game.ClientScriptString(label))
			}
		}
		if contents, ok := s.batch8aID("component", "gim_creation_sidepanel:contents"); ok {
			sender.SendInterfaceFlagsRange(contents, 0, 4, 1<<1)
		}
		s.batch8aTargetFlags(player, member)
	}
}

// batch8aSendLimited is Tab.sendLimited.
func (s *batch8aState) batch8aSendLimited(player *game.Player) {
	sender := batch8aSession(player)
	if sender == nil {
		return
	}
	sender.SendPacket(protocol.EncodeClanSettingsFull(batch8aGimClan, nil))
	sender.SendPacket(protocol.EncodeClanChannelFull(batch8aGimClan, nil))
	here := batch8aOnNode(player)
	hereValue, text := 0, batch8aNoGroup
	if here {
		hereValue, text = 1, batch8aNoGroupNode
	}
	button, buttonOK := s.batch8aID("component", "gim_limited_sidepanel:button")
	textUID, textOK := s.batch8aID("component", "gim_limited_sidepanel:text")
	if buttonOK && textOK {
		sender.SendClientScript(batch8aLimitedScript,
			game.ClientScriptInt(button), game.ClientScriptInt(hereValue),
			game.ClientScriptInt(textUID), game.ClientScriptString(text))
	}
}

// batch8aCloseNamePrompt is Tab.closeNamePrompt.
func (s *batch8aState) batch8aCloseNamePrompt(player *game.Player) {
	if action := player.GetEnteredSyntaxAction(); action != nil && s.namePrompts[action] {
		if sender := batch8aSession(player); sender != nil {
			sender.AbortInputPrompt()
		}
	}
}

// batch8aGimTab is "side-channels:gim-tab".
func (s *batch8aState) batch8aGimTab(request any) {
	player := batch8aPlayerField(request, "player")
	if player == nil {
		return
	}
	tab, isGroup := batch8aTabValue[s.batch8aModeOf(player)]
	if !isGroup {
		s.batch8aCloseNamePrompt(player)
		return
	}
	batch8aSetField(request, "tab", tab)
	group, member, _ := s.batch8aGroupOf(player)
	var record *batch8aRecord
	if group != nil && group.ironman {
		record = s.batch8aRecordFor(group, nil)
	}
	if record == nil || record.Formed != 0 || member == nil || member.role != "leader" {
		s.batch8aCloseNamePrompt(player)
	}
	switch {
	case record == nil:
		s.batch8aSendRoles(player, nil)
		if groupID, ok := s.batch8aID("interface", "gim_limited_sidepanel"); ok {
			batch8aSetField(request, "group", groupID)
		}
		batch8aSetField(request, "onMount", func() { s.batch8aSendLimited(player) })
	case record.Formed != 0:
		s.batch8aSendGroup(player, group, member, record)
		if groupID, ok := s.batch8aID("interface", "gim_sidepanel"); ok {
			batch8aSetField(request, "group", groupID)
		}
		batch8aSetField(request, "onMount", func() { s.batch8aSendGroup(player, group, member, record) })
	default:
		s.batch8aSendRoles(player, member)
		if groupID, ok := s.batch8aID("interface", "gim_creation_sidepanel"); ok {
			batch8aSetField(request, "group", groupID)
		}
		batch8aSetField(request, "onMount", func() { s.batch8aSendCreation(player, group, member) })
	}
}

func (s *batch8aState) batch8aRefreshTab(player *game.Player) {
	if player != nil {
		s.emitEvent("side-channels:refresh", map[string]any{"player": player})
	}
}

// batch8aTabChanged is Tab.changed.
func (s *batch8aState) batch8aTabChanged(payload any) {
	playersValue, _ := batch8aField(payload, "players")
	for _, player := range batch8aPlayerList(playersValue) {
		s.batch8aRefreshTab(player)
	}
}

// batch8aRecordChanged is Tab.recordChanged
// (Store.onUpdate).
func (s *batch8aState) batch8aRecordChanged(record *batch8aRecord) {
	if s.onlinePlayers == nil {
		return
	}
	for _, player := range s.onlinePlayers() {
		if player == nil || player.IsPlayerBot() {
			continue
		}
		if group, _, _ := s.batch8aGroupOf(player); group != nil && group.id == record.GroupID {
			s.batch8aRefreshTab(player)
		}
	}
}

// batch8aModeChanged is "ironman:mode-changed".
func (s *batch8aState) batch8aModeChanged(payload any) {
	s.batch8aRefreshTab(batch8aPlayerField(payload, "player"))
}

// batch8aTabClick is Tab.click.
func (s *batch8aState) batch8aTabClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	known := false
	for _, name := range []string{"gim_limited_sidepanel", "gim_creation_sidepanel", "gim_sidepanel"} {
		if groupID, ok := s.batch8aID("interface", name); ok && event.ButtonID>>16 == groupID {
			known = true
		}
	}
	if !known {
		return
	}
	event.Handled = true
	uid := func(name string) int {
		id, _ := s.batch8aID("component", name)
		return id
	}
	switch event.ButtonID {
	case uid("gim_limited_sidepanel:button"):
		if batch8aOnNode(player) {
			s.emitEvent("grouping:create", map[string]any{"player": player})
		}
	case uid("gim_creation_sidepanel:name"):
		_, member, _ := s.batch8aGroupOf(player)
		if member == nil || member.role != "leader" {
			return
		}
		prompt := &game.EnteredSyntaxAction{Execute: func(name string) {
			s.emitEvent("grouping:rename", map[string]any{"player": player, "name": name})
		}}
		s.namePrompts[prompt] = true
		player.SetEnteredSyntaxAction(prompt)
		if sender := batch8aSession(player); sender != nil {
			sender.SendEnterInputPrompt(batch8aTabNamePrompt)
		}
	case uid("gim_creation_sidepanel:confirm"):
		s.batch8aForm(player, false)
	case uid("gim_creation_sidepanel:cancel"):
		s.batch8aCloseNamePrompt(player)
		_, member, _ := s.batch8aGroupOf(player)
		eventName := "grouping:leave"
		if member != nil && member.role == "leader" {
			eventName = "grouping:disband"
		}
		s.emitEvent(eventName, map[string]any{"player": player})
	case uid("gim_creation_sidepanel:contents"):
		if event.HasSlot {
			group, _, _ := s.batch8aGroupOf(player)
			if group != nil && event.Slot >= 0 && event.Slot < len(group.members) {
				s.emitEvent("grouping:kick", map[string]any{
					"player": player, "target": group.members[event.Slot].name,
				})
			}
		}
	case uid("gim_sidepanel:invite"):
		s.batch8aToggleInviting(player)
	case uid("gim_creation_sidepanel:invite"):
		player.SendMessage(batch8aInviteHelp)
	case uid("gim_sidepanel:settings"):
		s.batch8aSettingsOpen(player)
	case uid("gim_sidepanel:refresh"), uid("gim_creation_sidepanel:refresh"):
		s.batch8aRefreshTab(player)
	}
}

// ---------------------------------------------------------------------------
// Settings (groupironman/Settings.GroupIronman.js)
// ---------------------------------------------------------------------------

const (
	batch8aStaticScript    = 5508 // gim_settings_static
	batch8aRowScript       = 5509 // gim_settings_editable
	batch8aMoreRows        = -1
	batch8aLastRow         = 0
	batch8aNotAvailable    = "That isn't available on this world."
	batch8aNotLeader       = "Only the group leader can do that."
	batch8aNoSuccessor     = "Nobody else in the group can lead it yet."
	batch8aNoMembers       = "There is nobody else in your group."
	batch8aWhoLeads        = "Who should lead the group?"
	batch8aWhichMember     = "Which member?"
	batch8aKeepOption      = "Yes, keep them."
	batch8aRemoveYesOption = "Yes, remove them."
	batch8aNoOption        = "No."
)

func (s *batch8aState) batch8aSettingsIsOpen(player *game.Player) bool {
	groupID, ok := s.batch8aID("interface", "gim_settings")
	return ok && player.GetInterfaceId() == groupID
}

// batch8aSettingsSendRows is Settings.sendRows.
func (s *batch8aState) batch8aSettingsSendRows(player *game.Player) {
	group, member, _ := s.batch8aGroupOf(player)
	if group == nil || !group.ironman {
		return
	}
	sender := batch8aSession(player)
	if sender == nil {
		return
	}
	record := s.batch8aStoreGet(group.id)
	leader := member != nil && member.role == "leader"
	others := len(group.members) > 1
	variant := "ranked"
	if record != nil {
		variant = record.Variant
	}
	label := batch8aVariants[variant].label
	if label == "" {
		label = "Group Ironman"
	}
	leaderName := ""
	for _, entry := range group.members {
		if entry.role == "leader" {
			leaderName = entry.name
		}
	}
	successor := ""
	if group.stepDown != "" {
		if entry := group.memberOf(group.stepDown); entry != nil {
			successor = entry.name
		}
	}
	var names []string
	for _, entry := range group.members {
		name := entry.name
		if entry.leaving {
			name += " (leaving)"
		}
		names = append(names, name)
	}
	mode := label
	if record == nil || record.Formed == 0 {
		mode = label + " (forming)"
	}
	sender.SendClientScript(batch8aStaticScript,
		game.ClientScriptString("Mode:"), game.ClientScriptString(mode))
	row := func(component string, live bool, last int, text string) {
		uid, ok := s.batch8aID("component", "gim_settings:"+component)
		if !ok {
			return
		}
		liveValue := 0
		if live {
			liveValue = 1
		}
		sender.SendClientScript(batch8aRowScript,
			game.ClientScriptInt(uid), game.ClientScriptInt(liveValue),
			game.ClientScriptInt(last), game.ClientScriptString(text))
	}
	groupName := group.name
	if groupName == "" {
		groupName = "Group"
	}
	row("name", leader, batch8aMoreRows, fmt.Sprintf("Name:|%s|Change", groupName))
	leaderRow := fmt.Sprintf("Leader:|%s|Step down", leaderName)
	if successor != "" {
		leaderRow = fmt.Sprintf("Leader:|%s, handing over to %s|Cancel", leaderName, successor)
	}
	row("abdication", leader && others, batch8aMoreRows, leaderRow)
	row("members", leader && others, batch8aLastRow,
		fmt.Sprintf("Members:|%s|Manage", strings.Join(names, ", ")))
}

func (s *batch8aState) batch8aSendPendingLeave(player *game.Player, member *batch8aMember) {
	value := 0
	if member != nil && member.leaving {
		value = 1
	}
	if varbit, ok := s.batch8aID("varbit", "gim_pending_leave"); ok {
		game.SendVarbit(player, varbit, value)
	}
}

// batch8aSettingsOpen is Settings.open.
func (s *batch8aState) batch8aSettingsOpen(player *game.Player) {
	_, member, _ := s.batch8aGroupOf(player)
	s.batch8aSendPendingLeave(player, member)
	if groupID, ok := s.batch8aID("interface", "gim_settings"); ok {
		player.SendInterface(groupID)
	}
	s.batch8aSettingsSendRows(player)
}

// batch8aSettingsChanged is Settings.changed.
func (s *batch8aState) batch8aSettingsChanged(payload any) {
	playersValue, _ := batch8aField(payload, "players")
	for _, player := range batch8aPlayerList(playersValue) {
		if !s.batch8aSettingsIsOpen(player) {
			continue
		}
		_, member, _ := s.batch8aGroupOf(player)
		s.batch8aSendPendingLeave(player, member)
		s.batch8aSettingsSendRows(player)
	}
}

// batch8aSettingsLeaveOrStay is Settings.leaveOrStay.
func (s *batch8aState) batch8aSettingsLeaveOrStay(player *game.Player) {
	_, member, _ := s.batch8aGroupOf(player)
	eventName := "grouping:leave"
	if member != nil && member.leaving {
		eventName = "grouping:stay"
	}
	s.emitEvent(eventName, map[string]any{"player": player})
	_, now, _ := s.batch8aGroupOf(player)
	s.batch8aSendPendingLeave(player, now)
}

// batch8aAsLeader is Settings.asLeader.
func (s *batch8aState) batch8aAsLeader(player *game.Player) (*batch8aGroup, *batch8aMember, string, bool) {
	group, member, account := s.batch8aGroupOf(player)
	if member != nil && member.role == "leader" {
		return group, member, account, true
	}
	player.SendMessage(batch8aNotLeader)
	return nil, nil, "", false
}

// batch8aSettingsRename is Settings.rename.
func (s *batch8aState) batch8aSettingsRename(player *game.Player) {
	if _, _, _, ok := s.batch8aAsLeader(player); !ok {
		return
	}
	player.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(name string) {
		s.emitEvent("grouping:rename", map[string]any{"player": player, "name": name})
	}})
	if sender := batch8aSession(player); sender != nil {
		sender.SendEnterInputPrompt(batch8aRenamePrompt)
	}
}

// batch8aSettingsStepDown is Settings.stepDown.
func (s *batch8aState) batch8aSettingsStepDown(player *game.Player) {
	group, _, account, ok := s.batch8aAsLeader(player)
	if !ok {
		return
	}
	if group.stepDown != "" {
		s.emitEvent("grouping:cancel-step-down", map[string]any{"player": player})
		return
	}
	var candidates []batch8aMember
	for _, entry := range group.members {
		if entry.account != account && !entry.leaving {
			candidates = append(candidates, entry)
		}
	}
	if len(candidates) > 4 {
		candidates = candidates[:4]
	}
	if len(candidates) == 0 {
		player.SendMessage(batch8aNoSuccessor)
		return
	}
	options := make([]batch8aOption, 0, len(candidates))
	for _, candidate := range candidates {
		name := candidate.name
		options = append(options, batch8aOption{name, func() {
			s.emitEvent("grouping:promote", map[string]any{"player": player, "target": name})
		}})
	}
	s.batch8aPrompt(player, batch8aWhoLeads, options...)
}

// batch8aSettingsManageMembers is Settings.manageMembers.
func (s *batch8aState) batch8aSettingsManageMembers(player *game.Player) {
	group, _, account, ok := s.batch8aAsLeader(player)
	if !ok {
		return
	}
	var others []batch8aMember
	for _, entry := range group.members {
		if entry.account != account {
			others = append(others, entry)
		}
	}
	if len(others) > 4 {
		others = others[:4]
	}
	if len(others) == 0 {
		player.SendMessage(batch8aNoMembers)
		return
	}
	choose := func(entry batch8aMember) {
		if entry.kicked {
			s.batch8aPrompt(player, fmt.Sprintf("Keep %s in the group?", entry.name),
				batch8aOption{batch8aKeepOption, func() {
					s.emitEvent("grouping:unkick", map[string]any{"player": player, "target": entry.name})
				}},
				batch8aOption{batch8aNoOption, func() {}})
		} else {
			s.batch8aPrompt(player, fmt.Sprintf("Remove %s from the group?", entry.name),
				batch8aOption{batch8aRemoveYesOption, func() {
					s.emitEvent("grouping:kick", map[string]any{"player": player, "target": entry.name})
				}},
				batch8aOption{batch8aNoOption, func() {}})
		}
	}
	options := make([]batch8aOption, 0, len(others))
	for _, entry := range others {
		entry := entry
		options = append(options, batch8aOption{entry.name, func() { choose(entry) }})
	}
	s.batch8aPrompt(player, batch8aWhichMember, options...)
}

// batch8aSettingsClick is Settings.click.
func (s *batch8aState) batch8aSettingsClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	groupID, ok := s.batch8aID("interface", "gim_settings")
	if !ok || event.ButtonID>>16 != groupID {
		return
	}
	event.Handled = true
	player := event.Player
	uid := func(name string) int {
		id, _ := s.batch8aID("component", "gim_settings:"+name)
		return id
	}
	switch event.ButtonID {
	case uid("close"):
		if sender := batch8aSession(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
	case uid("storage_unlocks"):
		s.batch8aUnlocksFromSettings(player)
	case uid("quit"):
		s.batch8aSettingsLeaveOrStay(player)
	case uid("name"):
		s.batch8aSettingsRename(player)
	case uid("abdication"):
		s.batch8aSettingsStepDown(player)
	case uid("members"):
		s.batch8aSettingsManageMembers(player)
	case uid("hiscores"), uid("options"), uid("raffle"):
		player.SendMessage(batch8aNotAvailable)
	}
}
