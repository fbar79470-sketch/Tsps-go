// Phase 140 upstream delta batch 2 (worker A): RottenPotato,
// ItemInspects, MeiyerditchTattyNote, CalcifiedMoth,
// ZurielsStaff, BurningClaws and TeleportSpheres, transcribed
// from tsps-main server/plugins/items/*.plugin.js (plus
// items/rottenpotato/*.js, items/data/item-inspects.json,
// items/data/teleport-spheres.json and
// combat/specials/BurningClaws.SpecialAttack.js). Item ids are
// transcribed from upstream ItemIdentifiers; sequence and
// spotanim ids are cache-read from the rev-242 cache (see the
// cache leg in batch2_a_test.go). No verbatim imports.
//
// Seam census (HEAD a52993e): none of the seven had Go
// handling. Nearest neighbours: autocasting lists Zuriel's
// staff ids as autocast-capable only, equipmentstats prices
// the Zuriel's robe set bonus, and the burning claws special
// sounds exist in the sound table with no special registered.
// Gaps this file works around or leaves fail-closed, named
// per entry below: no plugin-API onAttackSpeed or
// magic-accuracy-percent registration (the game.Hooks seam and
// the roll modifier stand in), no ChatTextLayout font metrics
// (the 53-character wrap stands in), no custom TeleportType
// (the sphere landing is a scheduled task), and no Go
// listeners yet for random-events:list/start,
// party-room:fill-chest, construction:random-house,
// cam-torum:arrived, adminpanel:teleport-destinations or
// combat:burn — those emits keep the upstream payload shape
// (typed, Batch2A-prefixed) and are fail-closed until the
// owning plugins land. World-player enumeration and region
// collision have no plugin-API accessor either; the exported
// SetBatch2AOnlinePlayers / SetBatch2ARegion setters are the
// coordinator wiring points, with degraded fallbacks (self
// only; movement-queue steps and object shapes) until wired.
package upstreamdelta

import (
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/content/teleportdest"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 2; batch2a-prefixed) ---

// Batch2ARegion is the region-collision surface the rotten
// potato's rares and free-tile checks read (upstream
// api.getRegionManager / core.RegionManager). The world's
// *game.RegionManager satisfies it directly.
type Batch2ARegion interface {
	BlockedInArea(pos game.Location, area *game.PrivateArea) bool
	CanMoveInArea(startX, startY, endX, endY, level, xLength, yLength int, area *game.PrivateArea) bool
	IsWater(pos game.Location) bool
}

type batch2aState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager

	// Test seams; nil means the live route.
	scheduleFn func(delay int, action func() bool) bool
	randomFn   func() float64

	onlinePlayers func() []*game.Player
	region        Batch2ARegion

	combining   map[*game.Player]bool
	setStatsGen map[*game.Player]int
	zurielOnce  sync.Once
	zurielSpeed bool
}

var batch2a = &batch2aState{
	combining:   map[*game.Player]bool{},
	setStatsGen: map[*game.Player]int{},
}

// SetBatch2AOnlinePlayers installs the online-player list the
// rotten potato reads (upstream core.World player lookups).
// The coordinator wiring must call it before hub load; until
// then teleport-to-player finds only the user and AMEs reach
// only the user.
func SetBatch2AOnlinePlayers(fn func() []*game.Player) {
	batch2a.onlinePlayers = fn
}

// SetBatch2ARegion installs the region-collision surface
// (upstream core.RegionManager). The coordinator wiring must
// call it before hub load; until then free-tile and rares
// placement fall back to movement-queue steps and object
// shapes, and water tiles are not excluded.
func SetBatch2ARegion(region Batch2ARegion) {
	batch2a.region = region
}

func (s *batch2aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch2aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// batch2aSchedule runs action every delay ticks until it
// returns true, through the task manager. False when no
// scheduler is available (fail closed: callers check before
// consuming anything).
func (s *batch2aState) batch2aSchedule(delay int, action func() bool) bool {
	if s.scheduleFn != nil {
		return s.scheduleFn(delay, action)
	}
	if s.tasks == nil {
		return false
	}
	manager := s.tasks()
	if manager == nil {
		return false
	}
	manager.Schedule(game.NewTask(delay, func(int64) bool { return action() }))
	return true
}

func (s *batch2aState) batch2aCanSchedule() bool {
	if s.scheduleFn != nil {
		return true
	}
	return s.tasks != nil && s.tasks() != nil
}

func (s *batch2aState) batch2aRandom() float64 {
	if s.randomFn != nil {
		return s.randomFn()
	}
	return rand.Float64()
}

// batch2aSlotHolds reports whether inventory slot holds id
// with a positive amount (the items_a precedent for
// upstream's reference-identity checks).
func batch2aSlotHolds(p *game.Player, slot, id int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	held := p.Inventory().ItemAt(slot)
	return held.ID() == id && held.Amount() > 0
}

func batch2aUnnoted() *plugins.ItemUseFilter {
	noted := false
	return &plugins.ItemUseFilter{Noted: &noted}
}

// batch2aItemBox opens the object box (193) beside itemID
// with text, the line also going to the chat (upstream
// ItemStatementDialogue through the dialogue manager).
func batch2aItemBox(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)))
		return
	}
	game.SendItemStatementDialogue(p, itemID, text)
}

func init() {
	plugins.Register(RottenPotatoPlugin)
	plugins.Register(ItemInspectsPlugin)
	plugins.Register(MeiyerditchTattyNotePlugin)
	plugins.Register(CalcifiedMothPlugin)
	plugins.Register(ZurielsStaffPlugin)
	plugins.Register(BurningClawsPlugin)
	plugins.Register(TeleportSpheresPlugin)
}

// --- RottenPotato --------------------------------------------------
//
// Upstream exports no members flag, so it loads on both world
// types; every option refuses below owner rights with
// "Nothing interesting happens." (the Uses hooks refuse
// quietly, falling through). Menus are chatbox option
// dialogues, four to a page with "More..." past five entries,
// as upstream (the cache gives the potato no subops).

const (
	batch2aPotatoID   = 5733 // Rotten potato
	batch2aPotatoName = "Rotten potato"
	batch2aRefusal    = "Nothing interesting happens."
	batch2aPageSize   = 4
	batch2aMore       = "More..."
	batch2aMaxOptions = 5
)

// Batch2ARandomEvent is one entry of the
// "random-events:list" answer ({ index, name } upstream).
type Batch2ARandomEvent struct {
	Index int
	Name  string
}

// Batch2ARandomEventsListRequest is the "random-events:list"
// query ({ events } upstream): a listener appends its events.
type Batch2ARandomEventsListRequest struct {
	Events []Batch2ARandomEvent
}

// Batch2ARandomEventStartRequest is the "random-events:start"
// command ({ player, index, forCommand, result } upstream):
// Result starts "unavailable" and a listener answers
// "started", "busy", "blocked" or "invalid".
type Batch2ARandomEventStartRequest struct {
	Player     *game.Player
	Index      int
	ForCommand bool
	Result     string
}

// Batch2APartyChestItem is one { id, amount } of the
// "party-room:fill-chest" request.
type Batch2APartyChestItem struct {
	ID     int
	Amount int
}

// Batch2APartyChestResult is the fill answer
// ({ ok, reason } upstream).
type Batch2APartyChestResult struct {
	OK     bool
	Reason string
}

// Batch2APartyChestRequest is the "party-room:fill-chest"
// command ({ objectId, items, handled, result } upstream).
type Batch2APartyChestRequest struct {
	ObjectID int
	Items    []Batch2APartyChestItem
	Handled  bool
	Result   *Batch2APartyChestResult
}

// Batch2AConstructionRandomHouseRequest is the
// "construction:random-house" command ({ player, handled }
// upstream).
type Batch2AConstructionRandomHouseRequest struct {
	Player  *game.Player
	Handled bool
}

// RottenPotatoPlugin is the RottenPotato entry.
var RottenPotatoPlugin = plugins.Plugin{
	Name:        "RottenPotato",
	Description: "The Rotten potato, the moderators' testing item: stats, inventory, house, teleports, random events, rares and transmogrification, for owners and developers.",
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		api.OnItemActionNamed(batch2aPotatoName, map[string]plugins.ItemActionHandler{
			"Eat":   batch2a.batch2aPotatoEat,
			"Slice": batch2a.batch2aPotatoSlice,
			"Peel":  batch2a.batch2aPotatoPeel,
			"Mash":  batch2a.batch2aPotatoMash,
		}, nil)
		api.OnItemOnItem(batch2a.batch2aPotatoItemOnItem, nil)
		api.OnItemOnObject(batch2a.batch2aPotatoOnObject, nil)
		api.OnItemOnPlayer(batch2a.batch2aPotatoOnPlayer, nil)
	},
}

// batch2aRights is the player's rights id through the wired
// rights source (game.TeleportRightsSource, the areas
// precedent); no source reads as no rights.
func batch2aRights(p *game.Player) int {
	if p == nil || game.TeleportRightsSource == nil {
		return 0
	}
	return game.TeleportRightsSource(p)
}

// batch2aPermitted is Common.permitted: owners and developers
// only, anyone else gets the refusal line.
func (s *batch2aState) batch2aPermitted(p *game.Player) bool {
	if batch2aRights(p) >= game.RightsOwner {
		return true
	}
	if p != nil {
		p.SendMessage(batch2aRefusal)
	}
	return false
}

// batch2aAllowedQuietly is Uses' allowedQuietly: the same
// gate with no refusal line.
func batch2aAllowedQuietly(p *game.Player) bool {
	return batch2aRights(p) >= game.RightsOwner
}

type batch2aMenuEntry struct {
	label   string
	handler func(*game.Player)
}

// batch2aOptionAction adapts a menu pick to the dialogue
// option action. The resume path delivers the 1-based child
// index (see game.DialogueOption), as upstream's
// Number(option) - 1 expects.
type batch2aOptionAction struct {
	pick func(index int)
}

func (a batch2aOptionAction) ExecuteOption(option game.DialogueOption) {
	if a.pick != nil {
		a.pick(int(option) - 1)
	}
}

// batch2aMenu is Common.menu: a chatbox menu of entries, paged
// four at a time with "More..." turning the page (and
// wrapping) when there are more than five.
func (s *batch2aState) batch2aMenu(p *game.Player, title string, entries []batch2aMenuEntry, page int) {
	if p == nil {
		return
	}
	paged := len(entries) > batch2aMaxOptions
	shown := entries
	if paged {
		start := page * batch2aPageSize
		if start > len(entries) {
			start = 0
			page = 0
		}
		end := start + batch2aPageSize
		if end > len(entries) {
			end = len(entries)
		}
		shown = entries[start:end]
	}
	labels := make([]string, 0, len(shown)+1)
	for _, entry := range shown {
		labels = append(labels, entry.label)
	}
	if paged {
		labels = append(labels, batch2aMore)
	}
	next := 0
	if (page+1)*batch2aPageSize < len(entries) {
		next = page + 1
	}
	action := batch2aOptionAction{pick: func(index int) {
		// Close the chatbox first, so an entry that opens
		// nothing frees the client's "Please wait..." too.
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok && p.Session != nil {
			sender.SendInterfaceRemoval()
		}
		if paged && index == len(shown) {
			s.batch2aMenu(p, title, entries, next)
			return
		}
		if index >= 0 && index < len(shown) && shown[index].handler != nil {
			shown[index].handler(p)
		}
	}}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewOptionDialogue(0, action, labels...).SetTitle(title)))
	}
}

// batch2aAskNumber is Common.askNumber: the enter-amount
// prompt; accept gets the whole number typed.
func batch2aAskNumber(p *game.Player, prompt string, accept func(int)) {
	if p == nil {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { accept(amount) },
	})
	if sender, ok := p.Session.(interface{ SendEnterAmountPrompt(string) }); ok && p.Session != nil {
		sender.SendEnterAmountPrompt(prompt)
	}
}

// batch2aAskText is Common.askText: the text prompt; accept
// gets the trimmed text typed.
func batch2aAskText(p *game.Player, prompt string, accept func(string)) {
	if p == nil {
		return
	}
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{
		Execute: func(text string) { accept(strings.TrimSpace(text)) },
	})
	if sender, ok := p.Session.(interface{ SendEnterInputPrompt(string) }); ok && p.Session != nil {
		sender.SendEnterInputPrompt(prompt)
	}
}

// batch2aNpcName is Common.npcName through the spawn-info
// resolver: the cache's name for an NPC id, or "" when the
// cache has no such NPC.
func (s *batch2aState) batch2aNpcName(p *game.Player, id int) string {
	if id < 0 || s.api == nil {
		return ""
	}
	name, _, ok := s.api.NpcSpawnInfo(id, p)
	if !ok || name == "" || name == "null" {
		return ""
	}
	return name
}

// batch2aOnlinePlayer is Common.onlinePlayer: an online
// player by name, underscores or spaces.
func (s *batch2aState) batch2aOnlinePlayer(self *game.Player, name string) *game.Player {
	if name == "" {
		return nil
	}
	players := []*game.Player{}
	if s.onlinePlayers != nil {
		players = s.onlinePlayers()
	} else if self != nil {
		players = []*game.Player{self}
	}
	underscored := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	for _, candidate := range players {
		if candidate == nil {
			continue
		}
		if strings.ToLower(candidate.Username) == underscored ||
			candidate.Username == name {
			return candidate
		}
	}
	return nil
}

// batch2aBlocked is RegionManager.blocked for a tile in the
// player's area; without the region seam it reads the object
// shapes standing there (solid shapes 9-21).
func (s *batch2aState) batch2aBlocked(p *game.Player, loc game.Location) bool {
	if s.region != nil {
		var area *game.PrivateArea
		if p != nil {
			area = p.PrivateArea()
		}
		return s.region.BlockedInArea(loc, area)
	}
	for _, object := range s.batch2aObjectsOn(loc) {
		if object != nil && object.Type() > 8 && object.Type() != 22 {
			return true
		}
	}
	return false
}

// batch2aCanStep is RegionManager.canMove for one tile step;
// without the region seam the player's movement queue answers.
func (s *batch2aState) batch2aCanStep(p *game.Player, from, to game.Location) bool {
	if s.region != nil {
		var area *game.PrivateArea
		if p != nil {
			area = p.PrivateArea()
		}
		return s.region.CanMoveInArea(from.X, from.Y, to.X, to.Y, from.Z, 1, 1, area)
	}
	if p != nil && p.MovementQueue() != nil {
		return p.MovementQueue().CanWalkTo(to, from)
	}
	return true
}

// batch2aFreeTilesAround is Common.freeTilesAround: the
// squares around the player an NPC or item may stand on,
// nearest first.
func (s *batch2aState) batch2aFreeTilesAround(p *game.Player) []game.Location {
	origin := p.Location()
	var tiles []game.Location
	for _, step := range [][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
	} {
		tile := game.Location{X: origin.X + step[0], Y: origin.Y + step[1], Z: origin.Z}
		if !s.batch2aBlocked(p, tile) {
			tiles = append(tiles, tile)
		}
	}
	return tiles
}

// batch2aChooseRandomEvent is Common.chooseRandomEvent: the
// events another plugin offers through "random-events:list",
// and a chooser over them. No Go plugin answers yet, so the
// menu is the refusal line until RandomEvents lands.
func (s *batch2aState) batch2aChooseRandomEvent(p *game.Player, title string, start func(*game.Player, int, string)) {
	request := &Batch2ARandomEventsListRequest{}
	s.emitEvent("random-events:list", request)
	if len(request.Events) == 0 {
		p.SendMessage("There are no random events to choose from.")
		return
	}
	entries := make([]batch2aMenuEntry, 0, len(request.Events))
	for _, event := range request.Events {
		event := event
		entries = append(entries, batch2aMenuEntry{
			label: event.Name,
			handler: func(chooser *game.Player) {
				start(chooser, event.Index, event.Name)
			},
		})
	}
	s.batch2aMenu(p, title, entries, 0)
}

// batch2aStartRandomEvent is Common.startRandomEvent: what
// "random-events:start" answered ("unavailable" unheard).
func (s *batch2aState) batch2aStartRandomEvent(target *game.Player, index int, forCommand bool) string {
	request := &Batch2ARandomEventStartRequest{
		Player: target, Index: index, ForCommand: forCommand,
		Result: "unavailable",
	}
	s.emitEvent("random-events:start", request)
	return request.Result
}

// --- RottenPotato > Eat --------------------------------------------

const (
	batch2aMaxLevel     = 99
	batch2aMinHitpoints = 10
)

// batch2aStatOrder is Eat's STAT_ORDER: one skill per tick in
// this order, Sailing last before Hitpoints.
var batch2aStatOrder = []int{
	game.SkillAttack, game.SkillStrength, game.SkillRanged,
	game.SkillMagic, game.SkillDefence, game.SkillPrayer,
	game.SkillAgility, game.SkillHerblore, game.SkillThieving,
	game.SkillCrafting, game.SkillRunecrafting, game.SkillMining,
	game.SkillSmithing, game.SkillFishing, game.SkillCooking,
	game.SkillFiremaking, game.SkillWoodcutting,
	game.SkillFletching, game.SkillSlayer, game.SkillFarming,
	game.SkillConstruction, game.SkillHunter, game.SkillSailing,
	game.SkillHitpoints,
}

func (s *batch2aState) batch2aPotatoEat(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !s.batch2aPermitted(p) {
		return true
	}
	s.batch2aMenu(p, "Eat", []batch2aMenuEntry{
		{"Set all stats", func(p *game.Player) {
			batch2aAskNumber(p, "Enter a level:", func(level int) {
				s.batch2aSetAllStats(p, level)
			})
		}},
		{"Wipe inventory", s.batch2aWipeInventory},
		{"Setup POH", s.batch2aSetupHouse},
		{"Teleport to player", func(p *game.Player) {
			batch2aAskText(p, "Enter name of player to teleport to:", func(name string) {
				s.batch2aTeleportToPlayer(p, name)
			})
		}},
		{"Spawn aggressive NPC", func(p *game.Player) {
			batch2aAskNumber(p, "Enter NPC id:", func(id int) {
				s.batch2aSpawnAggressiveNpc(p, id)
			})
		}},
	}, 0)
	return true
}

// batch2aSetAllStats is Eat.setAllStats: one skill a tick,
// each with its "setstat" line, then "... finished
// cheating." A fresh run cancels the player's previous one
// (the generation counter stands in for the named task).
func (s *batch2aState) batch2aSetAllStats(p *game.Player, level int) {
	if level < 1 || level > batch2aMaxLevel {
		p.SendMessage(fmt.Sprintf("Enter a level from 1 to %d.", batch2aMaxLevel))
		return
	}
	s.setStatsGen[p]++
	generation := s.setStatsGen[p]
	next := 0
	s.batch2aSchedule(1, func() bool {
		if s.setStatsGen[p] != generation {
			return true
		}
		if !p.IsRegistered() {
			return true
		}
		if next >= len(batch2aStatOrder) {
			p.SendMessage("... finished cheating.")
			return true
		}
		s.batch2aSetStat(p, batch2aStatOrder[next], level)
		next++
		return false
	})
}

func (s *batch2aState) batch2aSetStat(p *game.Player, skill, level int) {
	value := level
	if skill == game.SkillHitpoints && value < batch2aMinHitpoints {
		value = batch2aMinHitpoints
	}
	if skills := p.Skills(); skills != nil {
		skills.SetCurrentLevels(skill, value)
		skills.SetMaxLevel(skill, value)
		skills.SetExperience(skill, game.ExperienceForLevel(value))
	}
	game.AssignWeaponInterface(p)
	p.Flags = p.Flags.Set(game.FlagAppearance)
	p.SendMessage(fmt.Sprintf("setstat %s %d",
		strings.ToLower(game.SkillName(skill)), value))
}

// batch2aWipeInventory is Eat.wipeInventory: deletes every
// inventory item except the rotten potato, then saves.
func (s *batch2aState) batch2aWipeInventory(p *game.Player) {
	inventory := p.Inventory()
	if inventory == nil {
		return
	}
	for slot, item := range inventory.Items() {
		if item.ID() > 0 && item.ID() != batch2aPotatoID {
			inventory.DeleteAtSlot(slot, item.Amount(), false)
		}
	}
	inventory.RefreshItems()
	s.emitEvent("persistence:save", map[string]any{
		"player": p, "reason": "inventory-clear",
	})
}

// batch2aSetupHouse is Eat.setupHouse, through the
// Construction plugin's "construction:random-house" (no Go
// listener yet, so it refuses until that lands).
func (s *batch2aState) batch2aSetupHouse(p *game.Player) {
	request := &Batch2AConstructionRandomHouseRequest{Player: p}
	s.emitEvent("construction:random-house", request)
	if !request.Handled {
		p.SendMessage("Your house couldn't be set up.")
	}
}

func (s *batch2aState) batch2aTeleportToPlayer(p *game.Player, name string) {
	target := s.batch2aOnlinePlayer(p, name)
	if target == nil || target == p {
		if target != nil {
			p.SendMessage("You are already there.")
		} else {
			who := name
			if who == "" {
				who = "That player"
			}
			p.SendMessage(who + " is not online.")
		}
		return
	}
	game.MovePlayerTo(p, target.Location())
}

// batch2aSpawnAggressiveNpc is Eat.spawnAggressiveNpc: an NPC
// beside the player that attacks them at once. The can-fight
// check (an Attack option in the cache) reads the spawned
// NPC's definition — the spawn-info resolver carries no
// actions — so a non-fighter is removed again before the
// refusal; it never ticks.
func (s *batch2aState) batch2aSpawnAggressiveNpc(p *game.Player, id int) {
	name := s.batch2aNpcName(p, id)
	if name == "" {
		p.SendMessage(fmt.Sprintf("There is no NPC %d.", id))
		return
	}
	tiles := s.batch2aFreeTilesAround(p)
	if len(tiles) == 0 {
		p.SendMessage("There's no room beside you.")
		return
	}
	if s.api == nil {
		p.SendMessage(fmt.Sprintf("The %s couldn't be spawned.", name))
		return
	}
	npc := s.api.SpawnNpc(id, tiles[0], nil)
	if npc == nil {
		p.SendMessage(fmt.Sprintf("The %s couldn't be spawned.", name))
		return
	}
	if !batch2aNpcCanFight(npc) {
		s.api.RemoveNpc(npc)
		p.SendMessage(fmt.Sprintf("The %s can't fight.", name))
		return
	}
	// A one-off: once killed it is gone, not respawned.
	npc.SetSkipDefaultRespawn(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	if npc.CurrentHitpoints() <= 0 {
		npc.SetHitpoints(batch2aMinHitpoints)
	}
	if area := p.PrivateArea(); area != nil {
		area.Add(npc)
	}
	if combat := npc.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
}

// batch2aNpcCanFight is Common.canFight: the cache gives the
// NPC an Attack option.
func batch2aNpcCanFight(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	def, ok := npc.Definition().(interface{ Actions() []string })
	if !ok {
		return false
	}
	for _, action := range def.Actions() {
		if strings.EqualFold(action, "attack") {
			return true
		}
	}
	return false
}

// --- RottenPotato > Slice ------------------------------------------

// batch2aRandomEventResults is Slice.RESULT_MESSAGES.
func batch2aRandomEventResult(result, name string) string {
	switch result {
	case "started":
		return name + " has been summoned."
	case "busy":
		return "Random events cannot appear here or while you are busy."
	case "blocked":
		return "There's no room beside you for a random event."
	case "invalid":
		return "That random event no longer exists."
	default:
		return "Random events are not running on this world."
	}
}

func (s *batch2aState) batch2aPotatoSlice(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !s.batch2aPermitted(p) {
		return true
	}
	s.batch2aChooseRandomEvent(p, "Anti-macro events",
		func(p *game.Player, index int, name string) {
			result := s.batch2aStartRandomEvent(p, index, true)
			p.SendMessage(batch2aRandomEventResult(result, name))
		})
	return true
}

// --- RottenPotato > Peel -------------------------------------------

func (s *batch2aState) batch2aPotatoPeel(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !s.batch2aPermitted(p) {
		return true
	}
	s.batch2aPeelMenu(p)
	return true
}

func (s *batch2aState) batch2aPeelMenu(p *game.Player) {
	s.batch2aMenu(p, "Peel", []batch2aMenuEntry{
		{"Bank menu", func(p *game.Player) { game.BankOpen(p) }},
		{"AMEs for all!", func(p *game.Player) {
			s.batch2aChooseRandomEvent(p, "AMEs for all!", s.batch2aStartForAll)
		}},
		{"Teleport to RARE!", s.batch2aTeleportToRare},
		{"Spawn RARE!", func(p *game.Player) {
			s.batch2aSpawnRare(p)
			s.batch2aPeelMenu(p)
		}},
	}, 0)
}

// batch2aStartForAll is Peel.startForAll: the chosen event on
// every player who can see the potato's user, the user
// included; none for others in a duel (forCommand false).
// Without the online-players wiring only the user is nearby.
func (s *batch2aState) batch2aStartForAll(p *game.Player, index int, name string) {
	origin := p.Location()
	area := p.PrivateArea()
	players := []*game.Player{p}
	if s.onlinePlayers != nil {
		players = s.onlinePlayers()
	}
	started, nearby := 0, 0
	for _, other := range players {
		if other == nil || other.PrivateArea() != area ||
			!origin.IsViewableFrom(other.Location()) {
			continue
		}
		nearby++
		if s.batch2aStartRandomEvent(other, index, other == p) == "started" {
			started++
		}
	}
	if nearby == 0 {
		p.SendMessage(batch2aRandomEventResult("unavailable", name))
		return
	}
	plural := "s"
	if nearby == 1 {
		plural = ""
	}
	p.SendMessage(fmt.Sprintf(
		"%s has been summoned for %d of %d nearby player%s.",
		name, started, nearby, plural))
}

func (s *batch2aState) batch2aTeleportToRare(p *game.Player) {
	rare := s.batch2aGroundRare()
	if rare == nil {
		p.SendMessage("There are no rares on the ground.")
		return
	}
	game.MovePlayerTo(p, s.batch2aStandingTile(p, rare))
}

// --- RottenPotato rares (Rares.RottenPotato.js) --------------------

// batch2aRareIDs is RARE_NAMES resolved through upstream
// ItemIdentifiers: the discontinued holiday rares.
var batch2aRareIDs = []int{
	1038, // Red partyhat
	1040, // Yellow partyhat
	1042, // Blue partyhat
	1044, // Green partyhat
	1046, // Purple partyhat
	1048, // White partyhat
	1057, // Red halloween mask
	1053, // Green halloween mask
	1055, // Blue halloween mask
	1050, // Santa hat
	962,  // Christmas cracker
	1959, // Pumpkin
	1961, // Easter egg
	981,  // Disk of Returning
	1989, // Half full wine jug
}

const (
	batch2aRareSpawnRadius = 5
	batch2aLastWallShape   = 8
	batch2aGroundDecor     = 22
)

var batch2aTableName = regexp.MustCompile(`(?i)\btable\b`)

var batch2aSteps = [][2]int{
	{1, 0}, {-1, 0}, {0, 1}, {0, -1},
	{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
}

// batch2aObjectsOn is Rares.objectsOn: the map's and the
// server's own objects on a tile. The Go object surface has
// no private-area filter, so instance objects read as the
// shared map's (a named gap).
func (s *batch2aState) batch2aObjectsOn(loc game.Location) []plugins.GameObject {
	if s.api == nil {
		return nil
	}
	manager := s.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	objects := manager.MapObjectsAt(loc)
	return append(objects, manager.ObjectsAt(loc)...)
}

// batch2aReachableTiles is Rares.reachableTiles: every tile
// within the spawn radius the player can walk to, one
// collision-checked step at a time.
func (s *batch2aState) batch2aReachableTiles(p *game.Player) map[[2]int]bool {
	origin := p.Location()
	reached := map[[2]int]bool{{origin.X, origin.Y}: true}
	queue := [][2]int{{origin.X, origin.Y}}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, step := range batch2aSteps {
			next := [2]int{at[0] + step[0], at[1] + step[1]}
			if absBatch2a(next[0]-origin.X) > batch2aRareSpawnRadius ||
				absBatch2a(next[1]-origin.Y) > batch2aRareSpawnRadius ||
				reached[next] {
				continue
			}
			from := game.Location{X: at[0], Y: at[1], Z: origin.Z}
			to := game.Location{X: next[0], Y: next[1], Z: origin.Z}
			if !s.batch2aCanStep(p, from, to) {
				continue
			}
			reached[next] = true
			queue = append(queue, next)
		}
	}
	return reached
}

func absBatch2a(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// batch2aIsOpenFloor is Rares.isOpenFloor: not water, and
// nothing stands on it but wall edges and ground decoration.
// Water reads only through the region seam.
func (s *batch2aState) batch2aIsOpenFloor(loc game.Location) bool {
	if s.region != nil && s.region.IsWater(loc) {
		return false
	}
	for _, object := range s.batch2aObjectsOn(loc) {
		if object == nil {
			continue
		}
		if object.Type() > batch2aLastWallShape &&
			object.Type() != batch2aGroundDecor {
			return false
		}
	}
	return true
}

// batch2aTableTiles is Rares.tableTiles: table tiles within
// the spawn radius that a reached tile stands beside.
func (s *batch2aState) batch2aTableTiles(p *game.Player, reached map[[2]int]bool) [][2]int {
	origin := p.Location()
	tiles := map[[2]int]bool{}
	var ordered [][2]int
	for dx := -batch2aRareSpawnRadius; dx <= batch2aRareSpawnRadius; dx++ {
		for dy := -batch2aRareSpawnRadius; dy <= batch2aRareSpawnRadius; dy++ {
			at := game.Location{X: origin.X + dx, Y: origin.Y + dy, Z: origin.Z}
			for _, object := range s.batch2aObjectsOn(at) {
				if object == nil || object.Location() != at || s.api == nil {
					continue
				}
				def := s.api.ObjectDefinition(object.ID(), p)
				if def == nil || !batch2aTableName.MatchString(def.Name()) {
					continue
				}
				covered := batch2aFootprint(object, def)
				var within [][2]int
				beside := false
				for _, tile := range covered {
					if absBatch2a(tile[0]-origin.X) > batch2aRareSpawnRadius ||
						absBatch2a(tile[1]-origin.Y) > batch2aRareSpawnRadius {
						continue
					}
					within = append(within, tile)
					for _, step := range batch2aSteps[:4] {
						if reached[[2]int{tile[0] + step[0], tile[1] + step[1]}] {
							beside = true
						}
					}
				}
				if beside {
					for _, tile := range within {
						if !tiles[tile] {
							tiles[tile] = true
							ordered = append(ordered, tile)
						}
					}
				}
			}
		}
	}
	return ordered
}

// batch2aFootprint is Rares.footprint: the tiles an object
// covers, turned as it stands.
func batch2aFootprint(object plugins.GameObject, def plugins.ObjectDefinition) [][2]int {
	at := object.Location()
	turned := object.Face()&1 == 1
	width, length := def.SizeX(), def.SizeY()
	if turned {
		width, length = length, width
	}
	if width < 1 {
		width = 1
	}
	if length < 1 {
		length = 1
	}
	var tiles [][2]int
	for dx := 0; dx < width; dx++ {
		for dy := 0; dy < length; dy++ {
			tiles = append(tiles, [2]int{at.X + dx, at.Y + dy})
		}
	}
	return tiles
}

// batch2aSpawnTiles is Rares.spawnTiles: reached open floor
// (not the player's own tile) and reachable tables.
func (s *batch2aState) batch2aSpawnTiles(p *game.Player) []game.Location {
	origin := p.Location()
	reached := s.batch2aReachableTiles(p)
	var tiles []game.Location
	for tile := range reached {
		if tile[0] == origin.X && tile[1] == origin.Y {
			continue
		}
		loc := game.Location{X: tile[0], Y: tile[1], Z: origin.Z}
		if s.batch2aIsOpenFloor(loc) {
			tiles = append(tiles, loc)
		}
	}
	for _, tile := range s.batch2aTableTiles(p, reached) {
		tiles = append(tiles,
			game.Location{X: tile[0], Y: tile[1], Z: origin.Z})
	}
	return tiles
}

// batch2aSpawnRare is Rares.spawnRare: a random rare on a
// random spawn tile (the player's own when there is none),
// seen by everyone, never respawning. Without the ground-item
// manager installed it drops nothing.
func (s *batch2aState) batch2aSpawnRare(p *game.Player) *game.ItemOnGround {
	if s.api == nil {
		return nil
	}
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return nil
	}
	tiles := s.batch2aSpawnTiles(p)
	tile := p.Location()
	if len(tiles) > 0 {
		tile = tiles[int(s.batch2aRandom()*float64(len(tiles)))%len(tiles)]
	}
	id := batch2aRareIDs[int(s.batch2aRandom()*float64(len(batch2aRareIDs)))%len(batch2aRareIDs)]
	drop := game.NewItemOnGround(game.GroundItemSeenByEveryone, "",
		tile, id, 1, nil, false, -1, false, nil)
	manager.Register(drop)
	return drop
}

// batch2aGroundRare is Rares.groundRare: a rare on the ground
// anywhere, or nil.
func (s *batch2aState) batch2aGroundRare() *game.ItemOnGround {
	if s.api == nil {
		return nil
	}
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return nil
	}
	rares := map[int]bool{}
	for _, id := range batch2aRareIDs {
		rares[id] = true
	}
	for _, ground := range manager.Items() {
		if ground != nil && rares[ground.ItemID] {
			return ground
		}
	}
	return nil
}

// batch2aStandingTile is Rares.standingTile: the rare's tile,
// or the free tile beside it when it lies on a table.
func (s *batch2aState) batch2aStandingTile(p *game.Player, rare *game.ItemOnGround) game.Location {
	at := rare.Position
	if !s.batch2aBlocked(p, at) {
		return at
	}
	for _, step := range batch2aSteps {
		beside := game.Location{X: at.X + step[0], Y: at.Y + step[1], Z: at.Z}
		if !s.batch2aBlocked(p, beside) {
			return beside
		}
	}
	return at
}

// --- RottenPotato > Mash -------------------------------------------

func (s *batch2aState) batch2aPotatoMash(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !s.batch2aPermitted(p) {
		return true
	}
	s.batch2aMenu(p, "Mash", []batch2aMenuEntry{
		// No inactivity logout exists here either, so this
		// only says so, as upstream.
		{"Keep me logged in.", func(p *game.Player) {
			p.SendMessage("You will not be logged out for inactivity.")
		}},
		{"Kick me out.", func(p *game.Player) { p.RequestLogout() }},
		{"Kill me.", func(p *game.Player) {
			if skills := p.Skills(); skills != nil {
				skills.SetCurrentLevel(game.SkillHitpoints, 0, true)
			}
		}},
		{"Transmogrify me...", s.batch2aTransmogrifyMenu},
	}, 0)
	return true
}

func (s *batch2aState) batch2aTransmogrifyMenu(p *game.Player) {
	s.batch2aMenu(p, "Transmogrify me...", []batch2aMenuEntry{
		{"Into an NPC...", func(p *game.Player) {
			batch2aAskNumber(p, "Enter NPC id:", func(id int) {
				s.batch2aTransform(p, id)
			})
		}},
		{"Back to normal.", func(p *game.Player) {
			s.batch2aSetTransformation(p, -1)
		}},
	}, 0)
}

func (s *batch2aState) batch2aTransform(p *game.Player, id int) {
	if s.batch2aNpcName(p, id) == "" {
		p.SendMessage(fmt.Sprintf("There is no NPC %d.", id))
		return
	}
	s.batch2aSetTransformation(p, id)
}

func (s *batch2aState) batch2aSetTransformation(p *game.Player, id int) {
	p.PerformAnimation(game.ResetAnimationID, 0)
	p.SetNpcTransformationID(id)
}

// --- RottenPotato Uses ---------------------------------------------

// batch2aPartyhatIDs is Uses.PARTYHATS through upstream
// ItemIdentifiers.
var batch2aPartyhatIDs = []int{1038, 1040, 1042, 1044, 1046, 1048}

var batch2aChestRefusals = map[string]string{
	"full":        "The chest has no room for the hats.",
	"unavailable": "The chest can't be changed right now.",
	"write":       "The chest can't be changed right now.",
}

// batch2aPotatoItemOnItem is Uses.itemOnPotato: an item used
// with the potato (either way round) is deleted whole.
func (s *batch2aState) batch2aPotatoItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	usedPotato := event.UsedItemID == batch2aPotatoID
	withPotato := event.UsedWithItemID == batch2aPotatoID
	if usedPotato == withPotato || !batch2aAllowedQuietly(event.Player) {
		return
	}
	slot, itemID := event.UsedItemSlot, event.UsedItemID
	if usedPotato {
		slot, itemID = event.UsedWithItemSlot, event.UsedWithItemID
	}
	p := event.Player
	if !batch2aSlotHolds(p, slot, itemID) {
		return
	}
	event.Handled = true
	name := p.ItemName(itemID)
	if name == "" {
		name = "item"
	}
	amount := p.Inventory().ItemAt(slot).Amount()
	p.Inventory().DeleteAtSlot(slot, amount, true)
	p.SendMessage(fmt.Sprintf("Whee... %s All gone!", name))
}

// batch2aPotatoOnObject is Uses.potatoOnObject: the potato on
// the party chest fills it with one of each colour hat,
// through the PartyRoom plugin (no Go listener yet, so the
// use falls through unhandled until that lands).
func (s *batch2aState) batch2aPotatoOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ItemID != batch2aPotatoID ||
		!batch2aAllowedQuietly(event.Player) {
		return
	}
	request := &Batch2APartyChestRequest{ObjectID: event.ObjectID}
	for _, id := range batch2aPartyhatIDs {
		request.Items = append(request.Items,
			Batch2APartyChestItem{ID: id, Amount: 1})
	}
	s.emitEvent("party-room:fill-chest", request)
	if !request.Handled {
		return
	}
	event.Handled = true
	if request.Result != nil && request.Result.OK {
		event.Player.SendMessage("The chest fills with party hats.")
		return
	}
	reason := ""
	if request.Result != nil {
		reason = request.Result.Reason
	}
	message, ok := batch2aChestRefusals[reason]
	if !ok {
		message = batch2aChestRefusals["unavailable"]
	}
	event.Player.SendMessage(message)
}

// batch2aPotatoOnPlayer is Uses.potatoOnPlayer: the potato on
// a player shows that player's inventory as chat lines,
// counted by item in first-seen order.
func (s *batch2aState) batch2aPotatoOnPlayer(event *plugins.PluginItemOnPlayerEvent) {
	if event == nil || event.Handled || event.Player == nil ||
		event.Target == nil {
		return
	}
	if event.ItemID != batch2aPotatoID ||
		!batch2aAllowedQuietly(event.Player) {
		return
	}
	event.Handled = true
	p, target := event.Player, event.Target
	counts := map[int]int{}
	var order []int
	if target.Inventory() != nil {
		for _, item := range target.Inventory().Items() {
			if item.ID() <= 0 {
				continue
			}
			if counts[item.ID()] == 0 {
				order = append(order, item.ID())
			}
			counts[item.ID()] += item.Amount()
		}
	}
	if len(order) == 0 {
		p.SendMessage(target.GetDisplayName() + "'s inventory is empty.")
		return
	}
	p.SendMessage(target.GetDisplayName() + "'s inventory:")
	for _, id := range order {
		name := p.ItemName(id)
		if name == "" {
			name = fmt.Sprintf("item %d", id)
		}
		p.SendMessage(fmt.Sprintf("%s x %s",
			batch2aFormatAmount(counts[id]), name))
	}
}

// batch2aFormatAmount is toLocaleString("en-US").
func batch2aFormatAmount(amount int) string {
	digits := strconv.Itoa(amount)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	if negative {
		return "-" + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",")
}

// --- ItemInspects --------------------------------------------------
//
// Inspect lines transcribed from items/data/item-inspects.json
// (rsprox index recordings). The object box line is wrapped
// as live breaks it; Go has no ChatTextLayout font metrics,
// so the 53-character fallback wrap stands in (the same
// fallback upstream uses without a cache font).

var batch2aInspects = []struct {
	name string
	line string
}{
	{"Stormy key", "As you inspect the key, a tingling sensation shoots up your arm. You feel charged and ready to explore for the lock it opens."},
	{"Fetid key", "As you inspect the key, an acrid aroma fills the air. Hopefully it won't take too long to find what it opens."},
	{"Serrated key", "As you inspect the key you almost cut yourself on its sharp edges. Whoever created it clearly didn't intend for it to be used easily."},
	{"Barrel stand", "A collection of oak and steel of exquisite craftsmanship, built to withstand the harsh conditions at sea. It can be used to build a barrel stand on a boat."},
	{"Bottled storm", "The container shakes violently, thrumming with magical energy. You reckon it might be useful for shipbuilding."},
	{"Captured wind mote", "The jar thrums as the mote feverently tries to escape its container, almost slipping from your hand as you inspect it. It can be used to make a wind catcher on a boat."},
	{"Gurtob's fabric roll", "A fabulous roll of fabric awarded to those who have achieved the marlin rank at the Jubbly Jive Barracuda Trial. This would make a fine flag to showcase on a boat."},
	{"Gwyna's fabric roll", "An elegant roll of fabric awarded to those who have achieved the marlin rank at the Gwenith Glide Barracuda trial. This would make a fine flag to showcase on a boat."},
	{"Ralph's fabric roll", "An intricate roll of fabric awarded to those who have achieved the marlin rank at the Tempor Tantrum Barracuda Trial. This would make a fine flag to showcase on a boat."},
	{"Heart of Ithell", "The crystal crackles periodically at a rhythmic rate, reminscent of a slow heartbeat. It can be used to make a crystal extractor on a boat."},
	{"Vyre noble top (unscented)", "The top of a vyre noble disguise. It needs to be scented with vampyre blood before it can be used."},
	{"Vyre noble legs (unscented)", "The legs of a vyre noble disguise. They need to be scented with vampyre blood before they can be used."},
	{"Vyre noble shoes (unscented)", "The shoes of a vyre noble disguise. They need to be scented with vampyre blood before they can be used."},
	{"Vorkath's head", "Perhaps Ava would like to see this?"},
	{"Sailors' amulet (inert)", "The amulet is inert. A tiny inscription on its rim reads: 'Invoke the Law of the Sea.'"},
}

// ItemInspectsPlugin is the ItemInspects entry (members).
var ItemInspectsPlugin = plugins.Plugin{
	Name:        "ItemInspects",
	Description: "Inspect on the sailing keys and shipbuilding parts (stormy, fetid and serrated keys, barrel stand, bottled storm, captured wind mote, Heart of Ithell, the three Barracuda Trial fabric rolls), the unscented vyre noble disguise, Vorkath's head and the inert sailors' amulet shows the item's line in an object box.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		for _, inspect := range batch2aInspects {
			inspect := inspect
			api.OnItemActionNamed(inspect.name,
				map[string]plugins.ItemActionHandler{
					"Inspect": func(event *plugins.PluginItemActionEvent) bool {
						return batch2aInspect(event, inspect.line)
					},
				}, nil)
		}
	},
}

// batch2aInspect is upstream inspect: the item's object box,
// its line wrapped as live breaks it. Inspecting changes
// nothing. The name was matched by the registration, as
// upstream's name lookup answers the same line.
func batch2aInspect(event *plugins.PluginItemActionEvent, line string) bool {
	if event == nil || event.Player == nil || line == "" {
		return false
	}
	text := strings.Join(game.WrapDialogueText(line, 53), "<br>")
	batch2aItemBox(event.Player, event.ItemID, text)
	return true
}

// --- MeiyerditchTattyNote ------------------------------------------

const (
	batch2aSkeletonID      = 38091 // blood_altar_skeleton
	batch2aTattyNoteID     = 24684 // blood_altar_note "Tatty note"
	batch2aLongscroll      = 625
	batch2aLongscrollSetup = 418

	batch2aNoteFound   = "You find a note by the skeleton which you take."
	batch2aNoteNothing = "You search the skeleton, but find nothing of interest."
	// Ours upstream: no capture or Wiki line for a full backpack.
	batch2aNoteNoSpace = "You don't have enough inventory space."
)

// batch2aNoteText is NOTE_TEXT: the long scroll's paragraphs,
// "<br><br>" between them, under an empty title.
var batch2aNoteText = strings.Join([]string{
	"He stabbed me! He actually stabbed me! And now here I am, bleeding out on the floor. You'd think that living in Morytania I'd have prepared myself for death, but I find the idea of my impending end more terrifying then I would have ever thought possible. Still, that is not why I write this note. As it's likely that I'll have left this world before I'm found here, this is my only way to explain what happened here.",
	"First, some background. Along with a few of the others, I was recently reassigned to mine out some new caves north of the current laboratories. The vampyres wish to expand their research operations down here and more room is needed. After many weeks of mining, we ended up breaking through into another set of tunnels. Saradomin only knows how long they've been here, but it's clear they are not natural.",
	"Most of the others went back to report what we'd found. Jovan though, being the fool he is, decided he wanted to take a closer look. I should have gone back with the others, but I didn't want to leave him alone. Big mistake. We soon found ourselves in a large chamber full of coffins and gravestones. The same chamber where you'll have likely found this note.",
	"At one end of the chamber, there were some strange ruins giving out a weird light. On the floor before them sat a strange talisman and a dagger. As we got closer, I could swear I heard someone whispering to me. I looked around and saw no one though. I called out to Jovan and told him we should head back. At that point though, something terrible happened. He turned to face me but there was a dark look in his eyes, like his mind wasn't his own anymore. He picked up the talisman and the dagger and walked towards me. Before I could do anything, he stabbed me right in the chest. As he did, he leaned towards me and said, 'this blood will make things right'. As I fell to the floor, I saw him run out of the chamber and head off through the unexplored tunnels.",
	"Well, there you have it. Just a little story of how my end finally came for me. If you want my advice, which you probably don't, you should seal this place. There's a darkness here that should remain hidden.",
}, "<br><br>")

// MeiyerditchTattyNotePlugin is the MeiyerditchTattyNote
// entry (members).
var MeiyerditchTattyNotePlugin = plugins.Plugin{
	Name:        "MeiyerditchTattyNote",
	Description: "Searching the skeleton by the true Blood Altar ruins in the Meiyerditch Laboratories gives the tatty note, which can be read.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		api.OnObjectInteractionNamed("Skeleton",
			map[string]plugins.ObjectInteractionHandler{
				"Search": batch2a.batch2aSearchSkeleton,
			})
		api.OnItemActionNamed("Tatty note",
			map[string]plugins.ItemActionHandler{
				"Read": batch2a.batch2aReadNote,
			}, nil)
	},
}

// batch2aSearchSkeleton is upstream searchSkeleton: the note
// goes into the backpack with an object box of it; holding it
// already, the search finds nothing. A banked or dropped note
// does not stop another being found.
func (s *batch2aState) batch2aSearchSkeleton(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != batch2aSkeletonID {
		return false
	}
	p := event.Player
	inventory := p.Inventory()
	if inventory == nil {
		return false
	}
	if inventory.Contains(batch2aTattyNoteID) {
		p.SendMessage(batch2aNoteNothing)
		return true
	}
	if inventory.GetFreeSlots() < 1 {
		p.SendMessage(batch2aNoteNoSpace)
		return true
	}
	inventory.AddItem(game.NewItem(batch2aTattyNoteID, 1))
	batch2aItemBox(p, batch2aTattyNoteID, batch2aNoteFound)
	return true
}

// batch2aReadNote is upstream readNote: the long scroll opens
// on the click, with no animation or sound.
func (s *batch2aState) batch2aReadNote(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != batch2aTattyNoteID {
		return false
	}
	p := event.Player
	if sender, ok := p.Session.(interface {
		SendInterface(int)
		SendClientScript(int, ...game.ClientScriptArg)
	}); ok && p.Session != nil {
		sender.SendInterface(batch2aLongscroll)
		sender.SendClientScript(batch2aLongscrollSetup,
			game.ClientScriptString(""),
			game.ClientScriptString(batch2aNoteText))
	}
	return true
}

// --- CalcifiedMoth -------------------------------------------------

const (
	batch2aCalcifiedMothID = 29090 // Calcified moth
	// PerilousMoons STAGE_CITY_OPEN: the Sulphur Nagua is
	// dealt with and the city is open.
	batch2aCityOpenStage  = 5
	batch2aMothWilderness = 20
	batch2aCrushMessage   = "You crush the moth, releasing the energy inside..."
	// Ours upstream: no source gives this line.
	batch2aMothLocked = "You need to have been granted access to Cam Torum to use this."
)

var batch2aCamTorum = game.Location{X: 1439, Y: 9550, Z: 1}

// Batch2ACamTorumArrivedEvent is the "cam-torum:arrived"
// payload ({ player } upstream).
type Batch2ACamTorumArrivedEvent struct {
	Player *game.Player
}

// Batch2ATeleportDestination is one entry of the
// "adminpanel:teleport-destinations" answer. Phase 218:
// aliased to the leaf teleportdest package so the
// ::tele asker shares the type without importing this
// package (plugin registration order).
type Batch2ATeleportDestination = teleportdest.Destination

// Batch2ATeleportDestinationsRequest is the
// "adminpanel:teleport-destinations" query ({ list }
// upstream): a listener appends its destinations.
type Batch2ATeleportDestinationsRequest = teleportdest.Request

// CalcifiedMothPlugin is the CalcifiedMoth entry (members).
var CalcifiedMothPlugin = plugins.Plugin{
	Name:        "CalcifiedMoth",
	Description: "Crushing a calcified moth teleports to Cam Torum once Perilous Moons has opened the city.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		api.OnItemActionNamed("Calcified moth",
			map[string]plugins.ItemActionHandler{
				"Crush": batch2a.batch2aCrushMoth,
			}, nil)
		api.OnCustomEvent("adminpanel:teleport-destinations",
			batch2a.batch2aDescribeMothTeleport)
	},
}

// batch2aQuestStage is upstream questStage: the
// "quest:get-stage" query, 0 unanswered.
func (s *batch2aState) batch2aQuestStage(p *game.Player, key string) int {
	request := &game.QuestStageRequest{Player: p, Key: key}
	s.emitEvent("quest:get-stage", request)
	return request.Stage
}

// batch2aCrushMoth is upstream crush: a single-use teleport
// to Cam Torum, refused before Perilous Moons opens the city
// and beyond level 20 Wilderness. The moth is used up when
// the teleport starts; arriving emits "cam-torum:arrived".
// No capture shows a crush and the cache names no sequence
// for it, so it plays the standard teleport, as upstream.
func (s *batch2aState) batch2aCrushMoth(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, itemID := event.Player, event.ItemID
	if p.Inventory() == nil || !p.Inventory().Contains(itemID) {
		return false
	}
	if s.batch2aQuestStage(p, "perilous_moons") < batch2aCityOpenStage {
		p.SendMessage(batch2aMothLocked)
		return true
	}
	if !game.CheckTeleportReqs(p, batch2aCamTorum, batch2aMothWilderness, "") {
		return true
	}
	game.ConfirmTeleport(p, batch2aCamTorum, func(*game.Item) {
		if p.Inventory() == nil || !p.Inventory().Contains(itemID) {
			return
		}
		if !game.TeleportTaskSubmitInstalled() {
			return
		}
		p.Inventory().DeleteNumber(itemID, 1)
		p.SendMessage(batch2aCrushMessage)
		game.Teleport(p, batch2aCamTorum, game.TeleportTypeNormal,
			func() {
				s.emitEvent("cam-torum:arrived",
					&Batch2ACamTorumArrivedEvent{Player: p})
			}, nil)
	}, batch2aMothWilderness, game.TeleportConfirmOptions{Item: itemID})
	return true
}

func (s *batch2aState) batch2aDescribeMothTeleport(payload any) {
	request, ok := payload.(*Batch2ATeleportDestinationsRequest)
	if !ok || request == nil {
		return
	}
	request.List = append(request.List, Batch2ATeleportDestination{
		Path: []string{"Items", "Calcified moth"},
		Key:  "cam-torum",
		Name: "Cam Torum",
		Tile: batch2aCamTorum,
	})
}

// --- ZurielsStaff --------------------------------------------------
//
// Only the activated staff (27920) has the passive; the
// inactive one can't be wielded. The attack-speed hook has
// no plugin-API registration in Go, so Register chains
// game.Hooks.OnAttackSpeed once (preserving any previous
// hook), and the Ice accuracy percent rides the magic
// attack-roll modifier as a x1.10 roll scale — upstream adds
// it to the additive accuracy percentage, which Go does not
// model (a named deviation).

const (
	batch2aZurielsStaffID = 27920 // Zuriel's staff (bh)
	batch2aZurielSpeed    = 4
)

// batch2aAncientFamilies maps the Ancient Magicks combat
// spell ids to their family (CombatSpells ICE/BLOOD/SMOKE/
// SHADOW x RUSH/BURST/BLITZ/BARRAGE).
var batch2aAncientFamilies = map[int]string{
	12861: "ICE", 12881: "ICE", 12871: "ICE", 12891: "ICE",
	12901: "BLOOD", 12919: "BLOOD", 12911: "BLOOD", 12929: "BLOOD",
	12939: "SMOKE", 12963: "SMOKE", 12951: "SMOKE", 12975: "SMOKE",
	12987: "SHADOW", 13011: "SHADOW", 12999: "SHADOW", 13023: "SHADOW",
}

// batch2aZurielEffectMultipliers is EFFECT_MULTIPLIER: Blood
// heal +50%, Smoke poison and Shadow drain doubled. Ice's
// freeze is left alone.
var batch2aZurielEffectMultipliers = map[string]float64{
	"BLOOD": 1.5, "SMOKE": 2, "SHADOW": 2,
}

// ZurielsStaffPlugin is the ZurielsStaff entry (members).
var ZurielsStaffPlugin = plugins.Plugin{
	Name:        "ZurielsStaff",
	Description: "Zuriel's staff (bh): standard and Ancient offensive spells cast in 4 ticks; Ice spells +10% accuracy, Blood spells heal 50% more, Smoke poison and Shadow Attack drain doubled.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		batch2a.batch2aRegisterZurielHooks()
		api.OnCustomEvent("magic:hit-effects",
			batch2a.batch2aZurielAncientEffect)
	},
}

// batch2aRegisterZurielHooks installs the attack-speed and
// magic-accuracy hooks once, however often the plugin
// registers (hub reloads must not stack the +10%).
func (s *batch2aState) batch2aRegisterZurielHooks() {
	s.zurielOnce.Do(func() {
		previous := game.Hooks.OnAttackSpeed
		game.Hooks.OnAttackSpeed = func(event *game.AttackSpeedEvent) {
			if previous != nil {
				previous(event)
			}
			s.batch2aZurielAttackSpeed(event)
		}
		s.zurielSpeed = true
		game.RegisterMagicAccuracyModifier(s.batch2aZurielIceAccuracy)
	})
}

// batch2aWieldsZuriel is upstream wieldsStaff.
func batch2aWieldsZuriel(entity *game.Mobile) bool {
	if entity == nil {
		return false
	}
	p := entity.AsPlayer()
	if p == nil || p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.WeaponSlot).ID() ==
		batch2aZurielsStaffID
}

// batch2aAncientFamily is upstream ancientFamily, by spell id.
func batch2aAncientFamily(spell game.CombatSpell) string {
	if spell == nil {
		return ""
	}
	return batch2aAncientFamilies[spell.SpellID()]
}

// batch2aSpellBook is spell.getSpellbook(): the spell's own
// answer, else the standard book (the autocasting rule).
func batch2aSpellBook(spell game.CombatSpell) game.Spellbook {
	if spell == nil {
		return game.SpellbookNormal
	}
	if withBook, ok := spell.(interface{ Spellbook() game.Spellbook }); ok {
		return withBook.Spellbook()
	}
	return game.SpellbookNormal
}

// batch2aZurielAttackSpeed is upstream attackSpeed: standard
// and Ancient offensive spells cast in 4 ticks, hand casts
// included (no autocast-only rule).
func (s *batch2aState) batch2aZurielAttackSpeed(event *game.AttackSpeedEvent) {
	if event == nil || event.CombatType != game.CombatTypeMagic ||
		!batch2aWieldsZuriel(event.Attacker) {
		return
	}
	combat := event.Attacker.GetCombat()
	if combat == nil {
		return
	}
	spell := combat.CastSpell()
	if spell == nil {
		spell = combat.PreviousCast()
	}
	if spell == nil {
		return
	}
	book := batch2aSpellBook(spell)
	if book != game.SpellbookNormal && book != game.SpellbookAncient {
		return
	}
	if event.Speed > batch2aZurielSpeed {
		event.Speed = batch2aZurielSpeed
	}
}

// batch2aZurielIceAccuracy is upstream iceAccuracy as a roll
// scale: Ice spells +10% while wielding the staff. The
// modifier carries no spell, so the cast spell is read off
// the attacker's combat, as attackSpeed does.
func (s *batch2aState) batch2aZurielIceAccuracy(attacker *game.Mobile, roll int) int {
	if !batch2aWieldsZuriel(attacker) {
		return roll
	}
	combat := attacker.GetCombat()
	if combat == nil {
		return roll
	}
	spell := combat.CastSpell()
	if spell == nil {
		spell = combat.PreviousCast()
	}
	if batch2aAncientFamily(spell) != "ICE" {
		return roll
	}
	return roll * 110 / 100
}

// batch2aZurielAncientEffect is upstream ancientEffect: the
// Blood/Smoke/Shadow effect multiplier scales through
// "magic:hit-effects".
func (s *batch2aState) batch2aZurielAncientEffect(payload any) {
	event, ok := payload.(*game.MagicHitEffectsPayload)
	if !ok || event == nil || !event.Allowed ||
		!batch2aWieldsZuriel(event.Attacker) {
		return
	}
	if multiplier, ok := batch2aZurielEffectMultipliers[batch2aAncientFamily(event.Spell)]; ok {
		event.EffectMultiplier *= multiplier
	}
}

// --- BurningClaws --------------------------------------------------
//
// Creation (items/BurningClaws.plugin.js) plus the special
// attack (combat/specials/BurningClaws.SpecialAttack.js,
// upstream's TODO: ported from xrsps-typescript; untested).
// The editor-mechanics schema upstream carries as metadata
// has no Go consumer; the burn numbers are constants here.
// "combat:burn" has no Go listener yet (Burns is unported),
// so the burn emits are fail-closed.

const (
	batch2aBurningClawID  = 29574 // Burning claw
	batch2aBurningClawsID = 29577 // Burning claws

	// human_crafting_bone_claws, cache-read (see test leg).
	batch2aClawCombineSeq   = 11142
	batch2aClawCombineSound = 2694
	batch2aClawSoundDelay   = 8
	batch2aClawCombineText  = "You bring the two claws together and combine them."
	batch2aClawFollowUp     = "That was easy."
	// chathap1, the follow-up line's expression.
	batch2aClawFollowUpExpression = 567
	batch2aClawCombineTicks       = 4

	batch2aClawSpecialDrain = 35
	batch2aClawSpecialAnim  = 11140
	batch2aClawSpecialVFX   = 2814
	batch2aClawBurnDamage   = 10
)

// batch2aClawBurnChances is BURN_CHANCE_BY_ROLL: each hitsplat
// burns with the chance of the accuracy roll that landed.
var batch2aClawBurnChances = []float64{0.15, 0.30, 0.45}

// Batch2ACombatBurnEvent is the "combat:burn" payload
// ({ attacker, target, damage, severity } upstream).
type Batch2ACombatBurnEvent struct {
	Attacker *game.Mobile
	Target   *game.Mobile
	Damage   int
	Severity string
}

// BurningClawsPlugin is the BurningClaws entry (members).
var BurningClawsPlugin = plugins.Plugin{
	Name:        "BurningClaws",
	Description: "Burning claws: use one Burning claw on another to combine them after 4 ticks, with the captured animation, sound and item box.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		api.OnItemOnItemNamed("Burning claw", "Burning claw",
			batch2a.batch2aCombineClaws, batch2aUnnoted())
		batch2a.batch2aRegisterClawSpecial()
	},
}

// batch2aCombineClaws is upstream combine: the animation and
// sound on the click, the pair swapped for Burning claws 4
// ticks later if both claws are still in their slots. A claw
// used on its own slot does nothing; a second combine while
// one runs is ignored.
func (s *batch2aState) batch2aCombineClaws(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	usedSlot, withSlot := event.UsedItemSlot, event.UsedWithItemSlot
	if usedSlot == withSlot || s.combining[p] {
		return true
	}
	if !s.batch2aCanSchedule() {
		return true
	}
	if batch2aClawCombineSeq >= 0 {
		p.PerformAnimation(batch2aClawCombineSeq, 0)
	}
	game.SendSoundEffect(p, batch2aClawCombineSound, 1,
		batch2aClawSoundDelay, 255)
	s.combining[p] = true
	elapsed := 0
	s.batch2aSchedule(1, func() bool {
		elapsed++
		if elapsed < batch2aClawCombineTicks {
			return false
		}
		delete(s.combining, p)
		// A claw dropped, banked or moved in the meantime:
		// nothing is made.
		if !batch2aSlotHolds(p, usedSlot, batch2aBurningClawID) ||
			!batch2aSlotHolds(p, withSlot, batch2aBurningClawID) {
			return true
		}
		s.batch2aFinishClaws(p, usedSlot, withSlot)
		return true
	})
	return true
}

// batch2aFinishClaws is upstream finish: both claws gone, the
// claws land in the first free slot, then the item box and
// the player's "That was easy." line.
func (s *batch2aState) batch2aFinishClaws(p *game.Player, usedSlot, withSlot int) {
	inventory := p.Inventory()
	inventory.DeleteAtSlot(usedSlot, 1, false)
	inventory.DeleteAtSlot(withSlot, 1, false)
	inventory.Adds(batch2aBurningClawsID, 1)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0,
				batch2aBurningClawsID, batch2aClawCombineText)).
			Add(game.NewPlayerDialogue(1, batch2aClawFollowUp).
				WithExpression(game.DialogueExpression(batch2aClawFollowUpExpression))).
			Add(game.NewEndDialogue(2)))
	}
}

// batch2aClawMethod is BurningClawsCombatMethod: a melee
// method whose start drains, animates and plays the special
// sounds (through the definition's FireSounds), and whose
// after-hit effects roll the burn.
type batch2aClawMethod struct {
	game.BaseCombatMethod
	state *batch2aState
}

func (m *batch2aClawMethod) Type() game.CombatType {
	return game.CombatTypeMelee
}

func (m *batch2aClawMethod) Start(attacker, target *game.Mobile) {
	if attacker == nil {
		return
	}
	if combat := attacker.GetCombat(); combat != nil {
		combat.DrainSpecial(batch2aClawSpecialDrain)
	}
	attacker.PerformAnimation(batch2aClawSpecialAnim, 0)
	attacker.PerformGraphic(batch2aClawSpecialVFX, 0, 0)
	game.PlaySpecialFireSound(attacker)
}

func (m *batch2aClawMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 0)}
}

// HandleAfterHitEffects is upstream handleAfterHitEffects:
// each hitsplat burns with the chance of the accuracy roll
// that landed (1st, 2nd, 3rd); a full miss never burns.
func (m *batch2aClawMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil {
		return
	}
	index := -1
	if landed := hit.FirstSuccessfulRangeIndex(); landed != nil {
		index = *landed
	}
	if index < 0 {
		if !hit.IsAccurate() {
			return
		}
		index = 0
	}
	for range m.state.batch2aClawBurnRolls(index, len(hit.Hits())) {
		m.state.emitEvent("combat:burn", &Batch2ACombatBurnEvent{
			Attacker: hit.Attacker(),
			Target:   hit.Target(),
			Damage:   batch2aClawBurnDamage,
			Severity: "normal",
		})
	}
}

// batch2aClawBurnRolls rolls the burn once per hitsplat at
// the landed accuracy roll's chance, answering how many
// burns apply.
func (s *batch2aState) batch2aClawBurnRolls(index, hitsplats int) int {
	if index < 0 || index >= len(batch2aClawBurnChances) {
		return 0
	}
	burns := 0
	for i := 0; i < hitsplats; i++ {
		if s.batch2aRandom() < batch2aClawBurnChances[index] {
			burns++
		}
	}
	return burns
}

// batch2aRegisterClawSpecial registers the burning_claws
// special: 35% drain, 3 hits, 3 accuracy rolls, the
// first-successful-accuracy damage ranges verbatim.
func (s *batch2aState) batch2aRegisterClawSpecial() {
	hitCount, rolls := 3, 3
	strength, accuracy := 1.0, 1.0
	rangeOf := func(min, max float64, multipliers []float64, bonuses []int) game.FirstSuccessfulAccuracyRange {
		return game.FirstSuccessfulAccuracyRange{
			MinimumDamageMultiplier: &min,
			MaximumDamageMultiplier: &max,
			HitDamageMultipliers:    multipliers,
			HitDamageBonuses:        bonuses,
		}
	}
	game.RegisterCombatSpecial(&game.CombatSpecial{
		ID:                 "burning_claws",
		ItemIDs:            []int{batch2aBurningClawsID},
		DrainAmount:        batch2aClawSpecialDrain,
		StrengthMultiplier: &strength,
		AccuracyMultiplier: &accuracy,
		Method:             &batch2aClawMethod{state: s},
		FireSounds: []game.Sound{
			game.SoundBurningClawsSpecial1,
			game.SoundBurningClawsSpecial2,
		},
		Traits: &game.WeaponSpecialTraits{
			HitCount:          &hitCount,
			AccuracyRollCount: &rolls,
			FirstSuccessfulAccuracyDamageRanges: []game.FirstSuccessfulAccuracyRange{
				rangeOf(0.75, 1.75, []float64{0.25, 0.25, 0.5}, nil),
				rangeOf(0.5, 1.5, []float64{0.5, 0.5, 0}, []int{-1, -1, 2}),
				rangeOf(0.25, 1.25, []float64{0, 0, 1}, []int{1, 1, -2}),
			},
		},
	})
}

// --- TeleportSpheres -----------------------------------------------
//
// Oldak's moving-over-distance spheres. Go has no custom
// TeleportType, so the landing is a scheduled task carrying
// the captured presentation: sequence and spotanim with
// client delay 22, synth sound 3496 delay 22, land on the
// 11th tick with the animation reset, sent again the tick
// after. No busy varbit. Movement is not blocked, matching
// the capture where walking clicked meanwhile doesn't stop
// it. Another Slice of H.A.M. answers its own Goblin village
// sphere Break while its route is open; this registers as
// the fallback, as upstream.

const (
	batch2aSphereWilderness = 20
	batch2aSphereMessage    = "You break the sphere."
	// dorgesh_artifact_spell_human / dorgesh_artifact_spell_spot,
	// cache-read (see test leg).
	batch2aSphereSeq      = 6064
	batch2aSphereSpotanim = 1034
	batch2aSphereSound    = 3496
	batch2aSphereDelay    = 22 // client delay, captured
	batch2aSphereLandTick = 11
)

// batch2aSpheres is data/teleport-spheres.json: the captured
// landing tiles per sphere, one picked at random.
var batch2aSpheres = map[string][]game.Location{
	"Dorgesh-kaan sphere": {
		{X: 2729, Y: 5313, Z: 0},
		{X: 2700, Y: 5353, Z: 1},
		{X: 2701, Y: 5318, Z: 1},
	},
	"Goblin village sphere": {
		{X: 2954, Y: 3477, Z: 0},
		{X: 2957, Y: 3511, Z: 0},
	},
	"Plain of Mud sphere": {
		{X: 2606, Y: 9837, Z: 0},
	},
}

// TeleportSpheresPlugin is the TeleportSpheres entry
// (members).
var TeleportSpheresPlugin = plugins.Plugin{
	Name:        "TeleportSpheres",
	Description: "Breaking a Dorgesh-kaan, Goblin village or Plain of Mud sphere teleports to a random spot in its area.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch2a.attach(api)
		for name := range batch2aSpheres {
			name := name
			api.OnItemActionNamed(name,
				map[string]plugins.ItemActionHandler{
					"Break": func(event *plugins.PluginItemActionEvent) bool {
						return batch2a.batch2aBreakSphere(event, name)
					},
				}, &plugins.ItemActionOptions{Fallback: true})
		}
	},
}

// batch2aSphereLanding is upstream landing: one of the
// sphere's captured tiles, at random.
func (s *batch2aState) batch2aSphereLanding(name string) (game.Location, bool) {
	tiles := batch2aSpheres[name]
	if len(tiles) == 0 {
		return game.Location{}, false
	}
	return tiles[int(s.batch2aRandom()*float64(len(tiles)))%len(tiles)], true
}

// batch2aBreakSphere is upstream breakSphere: the sphere is
// used up on the click and the player lands 11 ticks later.
// No quest-completion check, as upstream.
func (s *batch2aState) batch2aBreakSphere(event *plugins.PluginItemActionEvent, name string) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, itemID := event.Player, event.ItemID
	destination, ok := s.batch2aSphereLanding(name)
	if !ok || p.Inventory() == nil || !p.Inventory().Contains(itemID) {
		return false
	}
	if !game.CheckTeleportReqs(p, destination, batch2aSphereWilderness, "") {
		return true
	}
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		if p.Inventory() == nil || !p.Inventory().Contains(itemID) {
			return
		}
		if !s.batch2aCanSchedule() {
			return
		}
		p.Inventory().DeleteNumber(itemID, 1)
		p.SendMessage(batch2aSphereMessage)
		if batch2aSphereSeq >= 0 {
			p.PerformAnimation(batch2aSphereSeq, batch2aSphereDelay)
		}
		if batch2aSphereSpotanim >= 0 {
			p.PerformGraphic(batch2aSphereSpotanim, 0, batch2aSphereDelay)
		}
		game.SendSoundEffect(p, batch2aSphereSound, 0, batch2aSphereDelay, 1)
		elapsed := 0
		s.batch2aSchedule(1, func() bool {
			elapsed++
			switch elapsed {
			case batch2aSphereLandTick:
				p.PerformAnimation(game.ResetAnimationID, 0)
				game.MovePlayerTo(p, destination)
				return false
			case batch2aSphereLandTick + 1:
				p.PerformAnimation(game.ResetAnimationID, 0)
				return true
			}
			return false
		})
	}, batch2aSphereWilderness, game.TeleportConfirmOptions{Item: itemID})
	return true
}
