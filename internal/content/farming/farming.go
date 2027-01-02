package farming

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Farming is the Go port of the upstream Farming entry plugin
// (Farming.plugin.js, 13 lines, members: true) and its 16 unit
// files (5,489 lines): Core (9), Data (237), Model (268), Patches
// (1,419), Services (792), Spells (101), Geomancy (241), Tithe
// (242), Guild (512), Hespori (383), Rewards (261), SeedBox (164),
// Tools (170), Vault (528), Bologa (61), Redwood (58).
//
// Tables are transcribed into Go source with round-trip tests
// (the Phase 33 precedent) — farming-data.json,
// geomancy-panels.json and the crop ROWS of Data.Farming.js are
// NEVER copied into the repo as assets.
//
// The farm state ("farming:state", TS's plain JS object) is a
// map[string]any, never a Go struct: the persist layer rejects
// structs (persist/attributes.go: validateAttributeValue) and
// decodes loaded saves as map[string]any with float64 numbers.
// Numbers are stored as int/int64 in memory and read back
// through the num helpers, which tolerate both shapes.
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same no-definitions degradation as the
// rest of the server.

// mathRandFloat64 is the live random source (Math.random in TS);
// tests replace it with a seeded function.
var mathRandFloat64 = rand.Float64

// farmAttribute is the persistent farm-state attribute key
// (Core.Farming.js FARM_ATTRIBUTE).
const farmAttribute = "farming:state"

// dialogueOptionActionFunc adapts a plain function to
// game.DialogueOptionAction (no func adapter exists in the
// game package — only DialogueActionFunc for ActionDialogue).
type dialogueOptionActionFunc func(game.DialogueOption)

// ExecuteOption runs the function.
func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}

// shared is the package singleton: the tables, the members flag,
// the world seams installed by cmd/server, and the per-player
// state TS keeps in WeakMaps.
type shared struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	tables *Tables
	// members is the members-world flag (world.MembersWorld).
	members bool
	// tasks is the installed TaskManager fallback (the api's
	// GetTaskManager wins when the hub is loaded; the herblore
	// taskManager precedent).
	tasks *game.TaskManager
	// cycleFunc answers the world process cycle (world.ProcessCycle).
	cycleFunc func() int64
	// playersFunc answers the online players (world.Players().All()).
	playersFunc func() []*game.Player
	// npcsFunc answers the online NPCs (world.NPCs().All()).
	npcsFunc func() []*game.NPC
	// deregisterGroundItem removes a ground item stack (the
	// prayer SetDeregisterGroundItem precedent): claiming a
	// pickup with Handled set leaves the stack in place, so
	// sack/box handlers deregister the stack themselves.
	deregisterGroundItem func(item *game.ItemOnGround)
	// nowFunc answers the wall clock (time.Now in production);
	// tests replace it with a fake clock.
	nowFunc func() time.Time
	// work is the running WORK queue per player (Patches WORK):
	// rake/harvest/clear/bin steps run on the farming tick.
	work map[*game.Player]*farmWork
	// pending is the running PENDING queue per player (Patches
	// PENDING): plant/compost/pot steps, flushed at once on logout.
	pending map[*game.Player][]pendingEntry
	// tick is the farming task's counter (the WORK/PENDING step
	// clock; Patches.Farming.js tick).
	tick int64
	// tracked is the set of online players whose growth is
	// advanced (Patches tracked): added on login, removed on
	// logout.
	tracked map[*game.Player]bool
	// dirty is the set of tracked players whose patches changed
	// and need their next growth rescheduled (Patches dirty).
	dirty map[*game.Player]bool
	// rendered is the last varbit value sent per player per
	// patch key (Patches RENDERED): an unchanged patch sends
	// nothing.
	rendered map[*game.Player]map[string]int
	// regionPatches is the PATCHES_BY_REGION index, built
	// lazily at first use.
	regionPatches map[string][]*Patch
	// lastTile is the last map-square tile key per tracked
	// player (Patches nearPatches): a changed tile re-syncs
	// the nearby patches.
	lastTile map[*game.Player]int64
	// nextRefresh is the next wall-clock refresh due per
	// tracked player (the Go form of dueByMinute).
	nextRefresh map[*game.Player]int64
	// seedlingDue is the next watered-seedling growth due per
	// player (Patches seedlingDue).
	seedlingDue map[*game.Player]int64
	// hespori is the per-player Hespori fight state (the cave
	// area's in-memory fight; the plant itself lives in the farm).
	hespori map[*game.Player]*hesporiFight
	// npcFights indexes fights by their boss/flower NPC (the
	// TS NPC_FIGHTS WeakMap): combat hooks look the fight up
	// from the NPC, not the player.
	npcFights map[*game.NPC]*hesporiFight
	// hesporiAreas indexes created Hespori cave areas by their
	// *Area (startFight reuses the player's cave area when it
	// is one of these, else it creates one).
	hesporiAreas map[*game.Area]*game.PrivateArea
	// hesporiEntries is the pending harvest entry per player
	// (the TS ENTRIES WeakMap): the 1-tick deferred fight
	// start only fires while the entry is still current.
	hesporiEntries map[*game.Player]*hesporiEntry
	// addNPC/removeNPC queue NPC adds/removes with the world
	// (world.QueueAddNPC / QueueRemoveNPC, installed by
	// SetNpcSpawnSeams).
	addNPC    func(*game.NPC)
	removeNPC func(*game.NPC)
	// tithe is the per-player Tithe Farm state (plants, score,
	// overlay): the plants are session state, the points live in
	// the farm map.
	tithe map[*game.Player]*titheState
	// rewardsNPC is the per-player Tithe reward-shop session
	// NPC (Rewards SESSION): the Gricoller the shop was
	// opened at; purchases re-check proximity to it.
	rewardsNPC map[*game.Player]*game.NPC
	// seedBoxSessions is the per-player open seed box
	// (SeedBox SESSIONS): the box item and its inventory
	// slot; the window re-checks the slot still holds it.
	seedBoxSessions map[*game.Player]*seedBoxSession
	// toolSessions is the per-player open tool storage
	// (Tools SESSIONS): the leprechaun, the selected
	// quantity mode and the entered X amount.
	toolSessions map[*game.Player]*toolsSession
	// vaultSessions is the per-player open seed vault
	// (Vault SESSIONS): the farm, the vault loc (guild
	// case), the anywhere flag and the lock popup.
	vaultSessions map[*game.Player]*vaultSession
	// geomancy is the per-player farming_view state (open panel
	// + last snapshot).
	geomancy map[*game.Player]*geomancyState
}

func newShared(tables *Tables) *shared {
	return &shared{
		tables:          tables,
		work:            map[*game.Player]*farmWork{},
		pending:         map[*game.Player][]pendingEntry{},
		hespori:         map[*game.Player]*hesporiFight{},
		npcFights:       map[*game.NPC]*hesporiFight{},
		hesporiAreas:    map[*game.Area]*game.PrivateArea{},
		hesporiEntries:  map[*game.Player]*hesporiEntry{},
		tithe:           map[*game.Player]*titheState{},
		rewardsNPC:      map[*game.Player]*game.NPC{},
		seedBoxSessions: map[*game.Player]*seedBoxSession{},
		toolSessions:    map[*game.Player]*toolsSession{},
		vaultSessions:   map[*game.Player]*vaultSession{},
		geomancy:        map[*game.Player]*geomancyState{},
		tracked:         map[*game.Player]bool{},
		dirty:           map[*game.Player]bool{},
		rendered:        map[*game.Player]map[string]int{},
		lastTile:        map[*game.Player]int64{},
		nextRefresh:     map[*game.Player]int64{},
		seedlingDue:     map[*game.Player]int64{},
		nowFunc:         time.Now,
	}
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load.
var plugin = newShared(nil)

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Farming plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Farming",
		Description: "Farming: patches, growth, compost, sacks and baskets, tool storage, the Farming Guild, Tithe Farm, Hespori, the seed vault and the seed box.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installFarmingTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams on the package plugin
// (the Slayer SetWilderness / SetNpcSlayerLevel precedent).
// All of them may be nil: the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, players func() []*game.Player, npcs func() []*game.NPC) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
	plugin.playersFunc = players
	plugin.npcsFunc = npcs
}

// SetDeregisterGroundItem installs the ground-item deregister
// seam (the prayer SetDeregisterGroundItem precedent in
// cmd/server/server.go).
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	if plugin != nil {
		plugin.deregisterGroundItem = fn
	}
}

// SetNpcSpawnSeams installs the runtime NPC add/remove seams
// (Hespori boss/flower spawns): the wiring passes
// world.QueueAddNPC and a QueueRemoveNPC closure.
func SetNpcSpawnSeams(add, remove func(*game.NPC)) {
	if plugin != nil {
		plugin.addNPC = add
		plugin.removeNPC = remove
	}
}

// taskManager returns the TaskManager to schedule on: the
// hub's first (the herblore taskManager precedent), else the
// installed fallback. Nil schedules nothing.
func (s *shared) taskManager() *game.TaskManager {
	if s == nil {
		return nil
	}
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// cycle returns the world process cycle (world.ProcessCycle),
// or 0 without the seam.
func (s *shared) cycle() int64 {
	if s == nil || s.cycleFunc == nil {
		return 0
	}
	return s.cycleFunc()
}

// now returns the wall clock in Unix milliseconds.
func (s *shared) now() int64 {
	if s == nil || s.nowFunc == nil {
		return time.Now().UnixMilli()
	}
	return s.nowFunc().UnixMilli()
}

// players returns the online players, or nil without the seam.
func (s *shared) players() []*game.Player {
	if s == nil || s.playersFunc == nil {
		return nil
	}
	return s.playersFunc()
}

// ask emits a custom event and returns whether any handler
// answered (the Slayer ask precedent).
func (s *shared) ask(name string, payload any) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit(name, payload)
}

// ---------------------------------------------------------------------------
// Farm-state accessors (the farm is a map[string]any, TS shape)
// ---------------------------------------------------------------------------

// farmFor returns the player's farm map, creating it (with its
// per-player growth offset) when absent. The offset is
// floor(random * 31) minutes (Core.Farming.js newFarm).
func (s *shared) farmFor(p *game.Player) map[string]any {
	if p == nil {
		return nil
	}
	if raw := p.GetAttribute(farmAttribute); raw != nil {
		if farm, ok := raw.(map[string]any); ok && farm != nil {
			return farm
		}
	}
	farm := map[string]any{
		"offset":  int64(math.Floor(mathRandFloat64()*31)) * minuteMillis,
		"patches": map[string]any{},
		"tools":   map[string]any{},
	}
	p.SetAttribute(farmAttribute, farm)
	return farm
}

// farmOffset returns the farm's growth offset in milliseconds.
func farmOffset(farm map[string]any) int64 {
	return stInt64(farm, "offset")
}

// farmPatches returns the farm's patches map (patchKey ->
// patch state), creating it when absent.
func farmPatches(farm map[string]any) map[string]any {
	if farm == nil {
		return nil
	}
	if raw, ok := farm["patches"]; ok {
		if patches, ok := raw.(map[string]any); ok && patches != nil {
			return patches
		}
	}
	patches := map[string]any{}
	farm["patches"] = patches
	return patches
}

// farmTools returns the farm's stored-tools map (decimal item
// id -> count), creating it when absent.
func farmTools(farm map[string]any) map[string]any {
	if farm == nil {
		return nil
	}
	if raw, ok := farm["tools"]; ok {
		if tools, ok := raw.(map[string]any); ok && tools != nil {
			return tools
		}
	}
	tools := map[string]any{}
	farm["tools"] = tools
	return tools
}

// farmVault returns the farm's seed-vault map (decimal item id
// -> count), creating it when absent.
func farmVault(farm map[string]any) map[string]any {
	if farm == nil {
		return nil
	}
	if raw, ok := farm["vault"]; ok {
		if vault, ok := raw.(map[string]any); ok && vault != nil {
			return vault
		}
	}
	vault := map[string]any{}
	farm["vault"] = vault
	return vault
}

// stateFor returns a patch's state map, or nil when the patch
// has no state yet (an untouched patch has no state; TS
// farm.patches has no entry for it).
func stateFor(farm map[string]any, patch *Patch) map[string]any {
	if farm == nil || patch == nil {
		return nil
	}
	raw, ok := farmPatches(farm)[patch.Key()]
	if !ok {
		return nil
	}
	state, _ := raw.(map[string]any)
	return state
}

// ensureState returns a patch's state map, creating an empty
// one (weeds 0) when absent.
func ensureState(farm map[string]any, patch *Patch, now int64) map[string]any {
	if farm == nil || patch == nil {
		return nil
	}
	if state := stateFor(farm, patch); state != nil {
		return state
	}
	state := emptyPatch(now, farm, 0)
	farmPatches(farm)[patch.Key()] = state
	return state
}

// stInt reads an integer field from a state map, tolerating
// the float64 shape a loaded save decodes to.
func stInt(m map[string]any, key string) int {
	return numInt(m[key])
}

// stInt64 reads an int64 field from a state map.
func stInt64(m map[string]any, key string) int64 {
	return numInt64(m[key])
}

// stBool reads a boolean field from a state map.
func stBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

// stString reads a string field from a state map.
func stString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	str, _ := m[key].(string)
	return str
}

// numInt converts a JSON number (float64 from a loaded save,
// int/int64 in memory) or a cache param (int32) to int.
func numInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

// numInt64 converts a JSON number or a cache param (int32) to
// int64.
func numInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

// ---------------------------------------------------------------------------
// Session sender interfaces (the Slayer varbitSender precedent)
// ---------------------------------------------------------------------------

type varpSender interface{ SendVarp(id, value int) }
type varbitSender interface{ SendVarbit(id, value int) }
type varbitGetter interface {
	GetVarbit(id int) int
	GetVarp(id int) int
}
type soundSender interface{ SendSound(id, loops, delay int) }
type messageSender interface {
	SendMessage(text string)
	SendTypedGameMessage(text string, kind int)
}
type inventorySender interface {
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
}
type interfaceSender interface {
	SendInterface(id int)
	// SendSubInterface mounts groupID at targetUID (the
	// Session.SendSubInterface adapter over
	// MountSubInterface).
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	IsSubInterfaceOpen(groupID int) bool
	SendInterfaceFlagsRange(uid, from, to, setting int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
}
type packetSender interface {
	SendPacket(packet []byte)
}

// sendVarbit sends a varbit when the session supports it.
func sendVarbit(p *game.Player, id, value int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// sendVarp sends a varp when the session supports it (there is
// no SendConfig in Go — SendVarp is the form).
func sendVarp(p *game.Player, id, value int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

// getVarbit reads a varbit, or 0 without the seam.
func getVarbit(p *game.Player, id int) int {
	if p == nil || id < 0 {
		return 0
	}
	if w, ok := p.Session.(varbitGetter); ok {
		return w.GetVarbit(id)
	}
	return 0
}

// getVarp reads a varp, or 0 without the seam.
func getVarp(p *game.Player, id int) int {
	if p == nil || id < 0 {
		return 0
	}
	if w, ok := p.Session.(varbitGetter); ok {
		return w.GetVarp(id)
	}
	return 0
}

// sendMessage sends a plain game message.
func sendMessage(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.SendMessage(text)
}

// ---------------------------------------------------------------------------
// Shared helpers (Core.Farming.js)
// ---------------------------------------------------------------------------

// award grants Farming XP in tenths, truncated to whole XP
// with the Phase 53 epsilon (floor(tenths * multiplier / 10 +
// 1e-6)); the Farmer's outfit multiplies the tenths (+0.4% /
// +0.8% / +0.6% / +0.2% per piece, +0.5% for the full set, via
// enum 3047 text 19 — the equipment:effects answerer), and the
// Falador diary +10% never applies (no Go diary answerer).
// The Tangleroot / Hespori-seed rolls are NOT here: they run on
// harvest success (Services.cropRewards), not on every grant.
func (s *shared) award(p *game.Player, tenths int, crop *Crop) {
	if p == nil || tenths <= 0 {
		return
	}
	mult := 1.0
	if s != nil {
		mult = s.outfitMultiplier(p)
	}
	xp := int(math.Floor(float64(tenths)*mult/10 + 1e-6))
	if xp <= 0 {
		return
	}
	p.Skills().AddExperience(game.SkillFarming, xp)
}

// outfitMultiplier returns the Farmer's outfit XP multiplier
// (1.0 + the worn pieces' percentages + the full-set bonus).
func (s *shared) outfitMultiplier(p *game.Player) float64 {
	if p == nil || s == nil || s.tables == nil {
		return 1.0
	}
	mult := 1.0
	eq := p.Equipment()
	if eq == nil {
		return mult
	}
	// Farmer's outfit pieces (by display name; the ids resolve
	// from the cache at load): strawhat 0.4%, jacket 0.8%,
	// boro trousers 0.6%, boots 0.2%, full set +0.5%.
	pieces := []struct {
		slot int
		name string
		pct  float64
	}{
		{game.HeadSlot, "Farmer's strawhat", 0.004},
		{game.BodySlot, "Farmer's jacket", 0.008},
		{game.LegSlot, "Farmer's boro trousers", 0.006},
		{game.FeetSlot, "Farmer's boots", 0.002},
	}
	worn := 0
	for _, piece := range pieces {
		id := s.tables.ItemID(piece.name)
		if id < 0 {
			continue
		}
		if slot := eq.ForSlot(piece.slot); slot.ID() == id {
			mult += piece.pct
			worn++
		}
	}
	if worn == len(pieces) {
		mult += 0.005
	}
	return mult
}

// give adds an item to the inventory, dropping to the ground
// when full (the TS addItem-then-drop fallback).
func (s *shared) give(p *game.Player, itemID, amount int) bool {
	if p == nil || itemID < 0 || amount <= 0 {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	if inv.GetAddableAmount(game.NewItem(itemID, amount)) >= amount {
		inv.AddItem(game.NewItem(itemID, amount))
		inv.RefreshItems()
		return true
	}
	added := inv.GetAddableAmount(game.NewItem(itemID, amount))
	if added > 0 {
		inv.AddItem(game.NewItem(itemID, added))
		inv.RefreshItems()
	}
	// The remainder drops at the player's feet (TS drops the
	// whole stack when the inventory cannot take it; the Go
	// ground-item seam is not installed here, so the remainder
	// is lost only when there is no room at all — see gap 40).
	_ = amount - added
	return added > 0
}

// gate checks the Farming level for a crop and messages when
// too low (the TS level gate on planting).
func (s *shared) gate(p *game.Player, level int) bool {
	if p == nil {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillFarming) >= level {
		return true
	}
	p.SendMessage(fmt.Sprintf("You need a Farming level of %d to do that.", level))
	return false
}

// syncPatch sends a patch's current render value to the player
// (Patches.Farming.js syncPatch): the varbit write plus the
// per-player map-object removal/re-add for the patch's
// transform. Implemented in patches.go as syncPatchFull.
func (s *shared) syncPatch(p *game.Player, patch *Patch) {
	s.syncPatchFull(p, patch)
}

// syncFarm sends every tracked patch's render value to the
// player (the login + near-patch sync).
func (s *shared) syncFarm(p *game.Player) {
	if s == nil || s.tables == nil || p == nil {
		return
	}
	farm := s.farmFor(p)
	for _, entry := range patchStates(s.tables, farm) {
		s.syncPatchFull(p, entry.patch)
	}
}

// tablesOK reports whether the tables are installed.
func (s *shared) tablesOK() bool {
	return s != nil && s.tables != nil
}

// memberOK reports whether the world is a members world (the
// entry plugin is members: true, as TS).
func (s *shared) memberOK() bool {
	return s != nil && s.members
}

// register wires every hook (Core.Farming.js register —
// attach-only, one line per hook, wired to named functions).
func (s *shared) register() {
	api := s.api
	if api == nil {
		return
	}
	api.PersistAttribute(farmAttribute)
	api.OnServerStartup(s.onServerStartup)
	api.OnPlayerLogin(s.onPlayerLogin)
	api.OnPlayerLogout(s.onPlayerLogout)
	api.OnPlayerDisconnect(s.onPlayerDisconnect)
	api.OnObjectInteraction(s.onObjectInteraction)
	api.OnItemOnObject(s.onItemOnObject, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	// TS passes no filter to onItemOnItem: the handler itself
	// rejects noted items except for bottomless filling
	// (Services farmingItemPair).
	api.OnItemOnItem(s.onItemOnItem, nil)
	// NPC clicks reach Farming through the any-NPC hook (the
	// name-keyed OnNpcInteraction is for one NPC at a time;
	// Farming dispatches by NPC name inside onNpcInteraction).
	// The actions are the ones Farming NPCs carry: Talk-to for
	// gardeners, leprechauns, the Tithe farmer and the Guild
	// staff, Trade for the seed merchants.
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.npcAction,
		"Trade":   s.npcAction,
		"Buy":     s.npcAction,
		"Check":   s.npcAction,
		"Collect": s.npcAction,
	})
	api.OnItemOnNpc(s.onItemOnNpc, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnItemAction(s.onItemAction)
	api.OnSpellOnObject(s.onSpellOnObject)
	api.OnButtonClick(s.onButtonClick)
	api.OnInterfaceActionClick(s.onInterfaceActionClick)
	api.OnGroundItemPickup(s.onGroundItemPickup)
	api.OnNpcDeath(s.onNpcDeath)
	api.OnCombatHitRoll(s.onCombatHitRoll)
	api.OnCombatHitDamage(s.onCombatHitDamage)
	api.OnCombatHitResolved(s.onCombatHitResolved)
	api.OnPlayerDeathItemDrop(s.onPlayerDeathItemDrop)
	api.OnPlayerDeath(s.onPlayerDeath)
	api.OnCanShop(s.onCanShop)
	api.OnCustomEvent("farming:use-water", s.onUseWater)
	api.OnCustomEvent("farming:check-health", s.onCheckHealth)
	api.OnCustomEvent("farming:harvest", s.onHarvestEvent)
	api.OnCustomEvent("farming:open-seed-vault", s.onOpenSeedVault)
	api.OnCustomEvent("woodcutting:validate-tree", s.onValidateTree)
	api.OnCustomEvent("woodcutting:deplete-tree", s.onDepleteTree)
	api.OnCustomEvent("spirit-trees:grown", s.onSpiritTreesGrown)
	api.OnCustomEvent("seed-box:gather", s.onSeedBoxGather)
	api.OnCustomEvent("herb-sack:gather", s.onHerbSackGather)
	api.OnCustomEvent("equipment:effects", s.onEquipmentEffects)
	api.OnCustomEvent("magic:water-containers", s.onWaterContainers)
	api.OnCustomEvent("magic:humidified", s.onHumidified)
	api.OnCustomEvent("level-up:popup-opened", s.onLevelUpPopup)
	api.OnCustomEvent("player:world-input", s.onWorldInput)
	api.OnCustomEvent("player:widget-action", s.onWidgetAction)
	api.OnCustomEvent("interface:closed", s.onInterfaceClosed)
	api.OnCustomEvent("interface:changed", s.onInterfaceChanged)
	api.OnCustomEvent("npc-drops:generated", s.onNpcDropsGenerated)
	api.OnCustomEvent("door:toggle", s.onDoorToggle)
	api.OnCustomEvent("npc-dialogue:action", s.onNpcDialogueAction)
	api.OnCustomEvent("agent:advance-time", s.onAdvanceTime)
	// The omnishop events (Rewards currency/describe/can-buy/
	// purchase) and the death-container + bank-storage-op
	// hooks are in rewards.go / guild.go.
	api.OnCustomEvent("omnishop:currency", s.onOmnishopCurrency)
	api.OnCustomEvent("omnishop:describe", s.onOmnishopDescribe)
	api.OnCustomEvent("omnishop:can-buy", s.onOmnishopCanBuy)
	api.OnCustomEvent("omnishop:purchase", s.onOmnishopPurchase)
	api.OnCustomEvent("storage:death-containers", s.onDeathContainers)
	api.OnCustomEvent(game.BankInventoryOpEventName, s.onBankStorageOp)
	// Hespori quest events (Hespori challenge/process/
	// can-attack/leave).
	api.OnCustomEvent("hespori:quest-challenge", s.onHesporiChallenge)
	api.OnCustomEvent("hespori:quest-process", s.onHesporiProcess)
	api.OnCustomEvent("hespori:quest-can-attack", s.onHesporiCanAttack)
	api.OnCustomEvent("hespori:quest-leave", s.onHesporiLeave)
	// Not registered (no Go equivalent / no Go emitter):
	// "settings:setting-clicked" (no Go settings system),
	// "item-retrieval:items" (no Go item-retrieval emitter),
	// "onPlayerMapSquareChange" (near-patch sync is a tile
	// check on the farming tick instead). See the plan §3.
	s.registerHesporiCombat()
	s.registerGuild()
	s.registerTithe()
	s.registerScoreboard244(api)
}

// itemName returns the cache display name for an item id.
func (s *shared) itemName(id int) string {
	if s == nil || s.tables == nil {
		return ""
	}
	return cacheItemName(s.tables, id)
}

// cacheItemName resolves an item id to its display name via the
// tables' index (set at load by the wiring installer).
func cacheItemName(t *Tables, id int) string {
	if t == nil || t.defs == nil {
		return ""
	}
	if obj := t.defs.GetItem(id); obj != nil {
		return obj.Name
	}
	return ""
}

// lower returns the lower-cased form of a string.
func lower(str string) string { return strings.ToLower(str) }
