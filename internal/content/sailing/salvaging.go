package sailing

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/fishing"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Salvaging (Salvaging.Sailing.js): a boat's salvaging hook
// (Deploy) reels salvage in from a raised wreck nearby for
// Sailing XP, and a salvaging station sorts it into loot
// for more. Wrecks live in shipwrecks.go.
//
// Degradations (§1.6): no pet system exists in Go, so the
// sailing:success pet chance (Soup) is emitted but never
// awarded; the treasure-trails and combat-achievements
// producers are absent, so can-receive goes unanswered
// (salvage clues never drop) and the achievements discount
// never applies; collection-log:obtain is emit-only. The
// npc-drops roll-shared query has no Go answerer yet (see
// rollShared).

// salvageState is the slice state: the wrecks, their tick
// counter, and the per-player sessions.
type salvageState struct {
	wrecks   []*wreck
	tick     int64
	started  bool
	sessions map[*game.Player]*salvageSession
}

// Salvaging constants (Salvaging.Sailing.js:23-92).
const (
	seqSortSalvage    = 13599
	soundSorted       = 10860
	varbitAtFacility0 = 19193 // + hotspot, hotspots 0-10
	atFacilitySpots   = 11
	hookRange         = 8
	wreckInspectReach = 32
	settleTicks       = 3
	rollTicks         = 4
	hookResetTicks    = 2
	sortTicks         = 3
)

var soundsSort = []int{10864, 10865, 10866}

// Salvaging messages (Salvaging.Sailing.js:71-92).
const (
	msgNoWreck       = "There are no shipwrecks within range of the salvaging hook."
	msgPlundered     = "This shipwreck has already been plundered. Perhaps there's another one nearby?"
	msgCast          = "You cast out your salvaging hook towards the shipwreck..."
	msgReeled        = "You reel in some salvage."
	msgSunk          = "You salvage all you can from the shipwreck before it is reclaimed by the sea."
	msgSortBegin     = "You begin sorting through your salvage..."
	msgNothingToSort = "You do not have any salvage to sort through."
	msgNoMoreToSort  = "You have no more salvage to sort."
	msgLevelTooLow   = "You do not have a high enough Sailing level to sort through any more salvage."
)

// clueTiers are the salvage clue tiers (Salvaging.Sailing.js
// CLUE_TIERS): beginner has no combat-achievements
// discount. The scroll id is resolved by cache name.
var clueTiers = map[string]bool{
	"beginner": false,
	"easy":     true,
	"medium":   true,
	"hard":     true,
}

// clueScrollIDs are the fallback clue scroll ids when the
// cache name lookup fails (hunter catching.go citations).
var clueScrollIDs = map[string]int{
	"beginner": 23182,
	"easy":     2677,
	"medium":   2801,
	"hard":     2722,
	"elite":    12073,
}

// salvageSharedTables maps a shared-table salvage line's
// name to its NpcDrops table and empty slot. The generated
// tables dropped the table/empty fields of these lines
// (tables_data.go carries them as Item 0 with the display
// name), so the four opulent-salvage lines are transcribed
// here (sailing-salvage.json, salvage 32861).
var salvageSharedTables = map[string]struct {
	table string
	empty *salvageEmpty
}{
	"Rare seed drop table":   {table: "rareSeed"},
	"Useful herb drop table": {table: "usefulHerb"},
	"Combat herb drop table": {table: "combatHerb"},
	"Gem drop table":         {table: "gem", empty: &salvageEmpty{item: 995, amount: 1}},
}

// salvageCollectionLogLines are the weighted lines the
// generated tables dropped collectionLog from
// (sailing-salvage.json, salvage 32861: Dragon cannonball).
var salvageCollectionLogLines = map[[2]int]bool{
	{32861, 31916}: true,
}

// salvageEmpty is a shared line's empty slot.
type salvageEmpty struct {
	item, amount int
}

// salvageSession is one player's salvaging or sorting
// (Salvaging.Sailing.js sessions): a new action replaces
// the old. hotspot is -1 when the hook's hotspot is
// unknown or beyond the sidepanel's eleven.
type salvageSession struct {
	task       *game.Task
	boat       *game.Boat
	hook       game.BoatDeckLoc
	wreck      *wreck
	tier       int
	anims      hookAnimSet
	generation int
	ticks      int
	hotspot    int
	full       bool
	sorting    bool
}

// hookAnimSet is a hook loc's animations
// (Salvaging.Sailing.js hookAnims).
type hookAnimSet struct {
	locDrop, locIdle, locReset int
	drop, idle, reset          int
	crewDrop                   int
}

// hookCrewDrops maps a hook idle sequence to the crew's
// cast (Salvaging.Sailing.js HOOK_ANIMS).
var hookCrewDrops = map[int]int{13565: 1179, 13572: 1180, 13579: 1181}

const defaultHookIdle = 13572

var hookNamePattern = regexp.MustCompile(`^(\w+) salvaging hook$`)

// hookTierOf is a hook's tier (0 bronze … 6 dragon) from
// its name, or -1 (Salvaging.Sailing.js hookTierOf).
func (s *shared) hookTierOf(name string) int {
	match := hookNamePattern.FindStringSubmatch(name)
	if match == nil || !s.ready() {
		return -1
	}
	for tier, tierName := range s.tables.Salvage.HookTiers {
		if tierName == match[1] {
			return tier
		}
	}
	return -1
}

// successChance is the standard OSRS skilling chance: low
// at level 1 to high at 99, out of 256
// (Salvaging.Sailing.js successChance).
func successChance(low, high, level int) float64 {
	clamped := min(99, max(1, level))
	return float64(1+int(math.Floor(float64(low*(99-clamped))/98+float64(high*(clamped-1))/98+0.5))) / 256
}

// hookAnims are a hook loc's animations from its own idle
// sequence (Salvaging.Sailing.js hookAnims).
func (s *shared) hookAnims(locID int) hookAnimSet {
	idle := 0
	if s.ready() && s.tables.defs != nil {
		if obj := s.tables.defs.GetObject(locID); obj != nil {
			idle = obj.SeqId
		}
	}
	base := idle
	if _, ok := hookCrewDrops[base]; !ok {
		base = defaultHookIdle
	}
	return hookAnimSet{
		locDrop: base + 1, locIdle: base + 2, locReset: base + 3,
		drop: base + 4, idle: base + 5, reset: base + 6,
		crewDrop: hookCrewDrops[base],
	}
}

// hasFreeSlot reports whether the inventory has room.
func hasFreeSlot(p *game.Player) bool {
	return p.Inventory().GetFreeSlots() > 0
}

// salvageMessageBox shows a statement dialogue
// (Salvaging.Sailing.js messageBox).
func salvageMessageBox(p *game.Player, text string) {
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// inventoryFull is the full-inventory message box naming
// the salvage.
func inventoryFull(p *game.Player, row WreckRow) {
	salvageMessageBox(p, fmt.Sprintf("Your inventory is too full to hold any more %s.", strings.ToLower(row.SalvageName)))
}

// stopSalvageSession ends the player's session; animation
// replaces theirs unless -1 (Salvaging.Sailing.js stop).
func (s *shared) stopSalvageSession(p *game.Player, animation int) {
	session := s.salvageState.sessions[p]
	if session == nil {
		return
	}
	delete(s.salvageState.sessions, p)
	if session.task != nil {
		session.task.Stop()
	}
	if session.hotspot >= 0 {
		sendVarbit(p, varbitAtFacility0+session.hotspot, 0)
	}
	if animation >= 0 {
		p.PerformAnimation(animation, 0)
	}
}

// stopSalvaging ends a salvage and winds the hook back in:
// at once when the wreck sinks, otherwise a moment later
// (Salvaging.Sailing.js stopSalvaging).
func (s *shared) stopSalvaging(p *game.Player, session *salvageSession, sunk bool) {
	if sunk {
		s.stopSalvageSession(p, session.anims.reset)
		s.animateDeckLoc(p, session.boat, deckLocRow(session.hook), session.anims.locReset)
		return
	}
	s.stopSalvageSession(p, game.ResetAnimationID)
	s.windInLater(p, session)
}

// windInLater resets the hook after hookResetTicks, unless
// someone is working it again by then.
func (s *shared) windInLater(p *game.Player, session *salvageSession) {
	s.later(p, hookResetTicks, func() {
		if !p.IsRegistered() || s.hookInUse(session.boat, session.hook) {
			return
		}
		s.animateDeckLoc(p, session.boat, deckLocRow(session.hook), session.anims.locReset)
	})
}

// hookInUse reports whether any session works this hook.
func (s *shared) hookInUse(boat *game.Boat, hook game.BoatDeckLoc) bool {
	for _, session := range s.salvageState.sessions {
		if session.boat == boat && session.hook.X == hook.X && session.hook.Y == hook.Y && session.hook.ID == hook.ID {
			return true
		}
	}
	return false
}

// beginSalvage starts a session, ending the player's last
// one; a hook they were working winds back in
// (Salvaging.Sailing.js begin).
func (s *shared) beginSalvage(p *game.Player, session *salvageSession, tick func()) {
	previous := s.salvageState.sessions[p]
	s.stopSalvageSession(p, -1)
	if previous != nil && previous.boat != nil {
		s.windInLater(p, previous)
	}
	session.task = game.NewTask(1, func(cycle int64) bool {
		if s.salvageState.sessions[p] != session {
			return true
		}
		tick()
		return s.salvageState.sessions[p] != session
	})
	s.salvageState.sessions[p] = session
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(session.task)
	}
}

// salvageMoved reports whether the player moved, left, or
// died (Salvaging.Sailing.js moved).
func salvageMoved(p *game.Player) bool {
	return p.MovementQueue().Size() > 0 || !p.IsRegistered() || hitpointsOf(p) <= 0
}

// hookTile is where a hook on a deck is in the world
// (Salvaging.Sailing.js hookTile).
func hookTile(boat *game.Boat, hook game.BoatDeckLoc) (x, y, level int) {
	x, y = boat.DeckTileToWorld(boat.DeckBaseX()+hook.X, boat.DeckBaseY()+hook.Y)
	return x, y, boat.Level
}

// outwardFrom is where a player faces to work a hook: out
// over its side of the boat, or the hook itself when its
// side isn't known (Salvaging.Sailing.js outwardFrom).
func (s *shared) outwardFrom(boat *game.Boat, hook game.BoatDeckLoc, owned *game.OwnedBoat, hotspot int) game.Location {
	dx := 0
	if owned != nil && hotspot >= 0 {
		if hotspots := s.tables.hotspotsOf(owned.Type); hotspot < len(hotspots) {
			switch hotspots[hotspot].Side {
			case 1:
				dx = -1
			case 3:
				dx = 1
			}
		}
	}
	return game.Location{X: boat.DeckBaseX() + hook.X + dx, Y: boat.DeckBaseY() + hook.Y, Z: 0}
}

// inspectWreck is a raised wreck's Inspect: a message box
// naming it, and the level it needs when the player is
// below it (Salvaging.Sailing.js inspectWreck).
func (s *shared) inspectWreck(event *plugins.ObjectInteractionEvent) {
	if event.ClickType != 1 || !s.ready() {
		return
	}
	at := event.Location
	w := s.raisedWreckAt(at.X, at.Y, at.Z)
	if w == nil {
		return
	}
	row := s.wreckRow(w)
	if row.Active != event.ObjectID {
		return
	}
	event.Handled = true
	p := event.Player
	text := fmt.Sprintf("It's a %s shipwreck. You might be able to salvage something from the wreckage using a salvaging hook.", row.InspectName)
	if sailingLevel(p) < row.Level {
		text += fmt.Sprintf(" However, you'll first need a Sailing level of %d to do so.", row.Level)
	}
	salvageMessageBox(p, text)
}

// deployHook is a salvaging hook's Deploy: cast it towards
// the nearest raised wreck in range
// (Salvaging.Sailing.js deployHook).
func (s *shared) deployHook(event *plugins.ObjectInteractionEvent) {
	if event.ClickType != 1 || event.Definition == nil || !s.ready() {
		return
	}
	interactions := event.Definition.Interactions()
	if len(interactions) == 0 || interactions[0] != "Deploy" {
		return
	}
	tier := s.hookTierOf(event.Definition.Name())
	p := event.Player
	manager := s.boatManager()
	if tier < 0 || manager == nil {
		return
	}
	boat := manager.GetBoatAboard(&p.Mobile)
	if boat == nil {
		return
	}
	event.Handled = true
	x := event.Location.X - boat.DeckBaseX()
	y := event.Location.Y - boat.DeckBaseY()
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return
	}
	var hook *game.BoatDeckLoc
	for i := range spec.Locs {
		if spec.Locs[i].X == x && spec.Locs[i].Y == y && spec.Locs[i].Shape == 10 {
			hook = &spec.Locs[i]
			break
		}
	}
	if hook == nil {
		return
	}
	atX, atY, atLevel := hookTile(boat, *hook)
	w := s.raisedWreckNear(atX, atY, atLevel, hookRange)
	if w == nil {
		if s.sunkenWreckNear(atX, atY, atLevel, hookRange) != nil {
			salvageMessageBox(p, msgPlundered)
		} else {
			p.SendMessage(msgNoWreck)
		}
		return
	}
	row := s.wreckRow(w)
	if sailingLevel(p) < row.Level {
		p.SendMessage(fmt.Sprintf("You need a Sailing level of at least %d to salvage this shipwreck.", row.Level))
		return
	}
	if !hasFreeSlot(p) {
		inventoryFull(p, row)
		return
	}
	var owned *game.OwnedBoat
	if core := s.sailingCore(); core != nil && core.InstanceAboard(p) == boat {
		owned = core.ActiveBoat(p)
	}
	hotspot := -1
	if owned != nil {
		hotspot = s.tables.hotspotAt(owned, x, y)
	}
	anims := s.hookAnims(hook.ID)
	session := &salvageSession{
		boat: boat, hook: *hook, wreck: w, tier: tier, anims: anims,
		generation: w.generation, hotspot: -1,
	}
	if hotspot >= 0 && hotspot < atFacilitySpots {
		session.hotspot = hotspot
	}
	// A crewmate working this hook leaves it to the captain.
	if hotspot >= 0 {
		s.emitEvent("sailing:hook-taken", crewFacilityTakenEvent{Player: p, Boat: boat, Hotspot: hotspot})
	}
	p.SendMessage(msgCast)
	face := s.outwardFrom(boat, *hook, owned, hotspot)
	p.SetPositionToFace(&face)
	p.PerformAnimation(anims.drop, 0)
	s.animateDeckLoc(p, boat, deckLocRow(*hook), anims.locDrop)
	s.wreckStartDespawn(w)
	s.beginSalvage(p, session, func() { s.salvageTick(p, session) })
}

// salvageTick is one tick of a salvage
// (Salvaging.Sailing.js salvageTick).
func (s *shared) salvageTick(p *game.Player, session *salvageSession) {
	manager := s.boatManager()
	if salvageMoved(p) || manager == nil || manager.GetBoatAboard(&p.Mobile) != session.boat {
		s.stopSalvaging(p, session, false)
		return
	}
	w := session.wreck
	if w.generation != session.generation {
		p.SendMessage(msgSunk)
		s.stopSalvaging(p, session, true)
		return
	}
	row := s.wreckRow(w)
	// The reel-in that fills the inventory ends the salvage
	// on the next tick.
	if session.full {
		session.full = false
		if !hasFreeSlot(p) {
			inventoryFull(p, row)
			s.stopSalvaging(p, session, false)
			return
		}
	}
	atX, atY, atLevel := hookTile(session.boat, session.hook)
	if s.wreckDistanceTo(w, atX, atY) > hookRange || w.z != atLevel {
		s.stopSalvaging(p, session, false)
		return
	}
	session.ticks++
	if session.ticks == settleTicks && session.hotspot >= 0 {
		sendVarbit(p, varbitAtFacility0+session.hotspot, 1)
	}
	if session.ticks >= settleTicks {
		p.PerformAnimation(session.anims.idle, 0)
		s.animateDeckLoc(p, session.boat, deckLocRow(session.hook), session.anims.locIdle)
	}
	if session.ticks < settleTicks || (session.ticks-settleTicks)%rollTicks != 0 {
		return
	}
	if session.tier < 0 || session.tier >= len(row.Success) {
		return
	}
	low, high := row.Success[session.tier][0], row.Success[session.tier][1]
	if mathRandFloat64() >= successChance(low, high, sailingLevel(p)) {
		return
	}
	if !hasFreeSlot(p) {
		inventoryFull(p, row)
		s.stopSalvaging(p, session, false)
		return
	}
	p.Inventory().AddItem(game.NewItem(row.Salvage, 1))
	spam(p, msgReeled)
	session.full = !hasFreeSlot(p)
	grantSailingXP(p, row.XP)
	if row.PetChance > 0 {
		// Soup's chance is per wreck type, not level-scaled.
		// No pet system exists in Go yet: the event is
		// emitted, the pet never awarded (§1.6).
		s.emitEvent("sailing:success", sailingSuccessEvent{Player: p, Skill: game.SkillSailing, PetChance: row.PetChance})
	}
}

// sailingSuccessEvent is "sailing:success" {player, skill,
// petChance}: a successful Sailing action's pet roll.
type sailingSuccessEvent struct {
	Player    *game.Player
	Skill     int
	PetChance float64
}

// salvageLoot is one rollLoot result: a clue, a shared
// table to roll, or a find. Nil is nothing.
type salvageLoot struct {
	clue          bool
	table         string
	empty         *salvageEmpty
	item, amount  int
	collectionLog bool
}

// rollLoot rolls a salvage's loot: a pre-roll clue first
// (one in clueOneIn, 0 for none), then its pre-rolls, then
// its main table (Salvaging.Sailing.js rollLoot). owns
// says whether the player owns any of a pre-roll's
// unlessOwned items, which skips that pre-roll.
func rollLoot(salvageID int, salvage SalvageRow, random func() float64, owns func([]int) bool, clueOneIn int) *salvageLoot {
	find := func(item, min, max int, collectionLog bool) *salvageLoot {
		return &salvageLoot{
			item:          item,
			amount:        min + int(random()*float64(max-min+1)),
			collectionLog: collectionLog,
		}
	}
	if clueOneIn > 0 && random()*float64(clueOneIn) < 1 {
		return &salvageLoot{clue: true}
	}
	for _, line := range salvage.PreRolls {
		if len(line.UnlessOwned) > 0 && owns != nil && owns(line.UnlessOwned) {
			continue
		}
		if random() < 1/float64(line.OneIn) {
			return find(line.Item, line.Min, line.Max, line.CollectionLog)
		}
	}
	roll := int(random() * float64(salvage.Total))
	for _, line := range salvage.Table {
		if roll < line.Weight {
			if line.Item == 0 {
				if shared, ok := salvageSharedTables[line.Name]; ok {
					return &salvageLoot{table: shared.table, empty: shared.empty}
				}
				return nil
			}
			return find(line.Item, line.Min, line.Max, salvageCollectionLogLines[[2]int{salvageID, line.Item}])
		}
		roll -= line.Weight
	}
	return nil
}

// rollSharedRequest is "npc-drops:roll-shared" {player,
// table, drops, ringOfWealth}: one roll of a shared drop
// table; its empty slot gives the loot's empty, if any.
type rollSharedRequest struct {
	Player       *game.Player
	Table        string
	Drops        []npcdrops.Drop
	RingOfWealth bool
}

// rollShared rolls a shared drop table through NpcDrops
// (Salvaging.Sailing.js rollShared). No Go answerer exists
// for npc-drops:roll-shared yet, so shared lines fall back
// to their empty slot (or nothing) until npcdrops answers
// it — a degradation the coordinator can close by adding
// the answerer beside Roller.RollSharedTable.
func (s *shared) rollShared(p *game.Player, loot *salvageLoot) *salvageLoot {
	request := &rollSharedRequest{Player: p, Table: loot.table}
	s.emitEvent("npc-drops:roll-shared", request)
	if len(request.Drops) > 0 {
		drop := request.Drops[0]
		return &salvageLoot{item: drop.ItemID, amount: drop.Amount}
	}
	if loot.empty != nil {
		return &salvageLoot{item: loot.empty.item, amount: loot.empty.amount}
	}
	return nil
}

// ownsAny reports whether the player has any of ids
// carried, worn or banked (Salvaging.Sailing.js ownsAny).
func ownsAny(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if p.Inventory().GetAmount(id) > 0 || p.Equipment().GetAmount(id) > 0 {
			return true
		}
		for tab := 0; tab < p.BankCount(); tab++ {
			if bank := p.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
				return true
			}
		}
	}
	return false
}

// clueOneIn is a salvage clue's chance, one in this: 95%
// of it with the tier's combat achievements; 0 for none
// (Salvaging.Sailing.js clueOneIn). The achievements
// producer is absent in Go, so the discount never applies
// (§1.6).
func (s *shared) clueOneIn(p *game.Player, clue *SalvageClueRow) int {
	if clue == nil {
		return 0
	}
	achievements, known := clueTiers[clue.Tier]
	if !known {
		return 0
	}
	if !achievements {
		return clue.OneIn
	}
	request := &fishing.CombatAchievementsTierRequest{Player: p, Tier: clue.Tier}
	s.emitEvent("combat-achievements:tier", request)
	if request.CurrentThresholdMet {
		return clue.OneIn * 95 / 100
	}
	return clue.OneIn
}

// canReceiveClue reports whether the player can hold
// another clue of the tier (Salvaging.Sailing.js
// canReceiveClue): only an answered true allows it. The
// treasure-trails producer is absent in Go, so this is
// false until it lands (§1.6).
func (s *shared) canReceiveClue(p *game.Player, clue *SalvageClueRow) bool {
	request := &fishing.CanReceiveClueRequest{Player: p, Tier: clue.Tier}
	s.emitEvent("treasure-trails:can-receive", request)
	return request.Allowed != nil && *request.Allowed
}

// clueItem is the clue item to give: the tier's scroll, or
// its scroll box after X Marks the Spot
// (Salvaging.Sailing.js clueItem).
func (s *shared) clueItem(p *game.Player, tier string) int {
	itemID := -1
	if s.ready() {
		itemID = s.tables.itemIDByName("Clue scroll (" + tier + ")")
	}
	if itemID <= 0 {
		itemID = clueScrollIDs[tier]
	}
	request := &fishing.ClueItemRequest{Player: p, ItemID: itemID}
	s.emitEvent("treasure-trails:clue-item", request)
	return request.ItemID
}

// rollClue is a salvage's tertiary clue, through the
// shared clue services (Salvaging.Sailing.js rollClue).
func (s *shared) rollClue(p *game.Player, clue *SalvageClueRow) {
	oneIn := s.clueOneIn(p, clue)
	if oneIn <= 0 || mathRandFloat64()*float64(oneIn) >= 1 {
		return
	}
	if !s.canReceiveClue(p, clue) {
		s.emitEvent("treasure-trails:missed-clue", fishing.MissedClueEvent{Player: p, Tier: clue.Tier})
		return
	}
	forceAdd(p, s.clueItem(p, clue.Tier), 1)
}

// forceAdd adds an item, dropping the overflow under the
// player (the thieving precedent for TS forceAdd).
func forceAdd(p *game.Player, itemID, amount int) {
	if itemID <= 0 || amount <= 0 {
		return
	}
	item := game.NewItem(itemID, amount)
	addable := p.Inventory().GetAddableAmount(item)
	if addable > 0 {
		p.Inventory().AddItem(game.NewItem(itemID, addable))
	}
	if addable < amount && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount-addable), p.Location(), p)
	}
}

// nextSalvageResult is nextSalvage's answer: a salvage to
// sort, or tooLow when all of it is above the player's
// level.
type nextSalvageResult struct {
	id     int
	data   SalvageRow
	tooLow bool
}

// nextSalvage is the first salvage in the inventory the
// player has the level to sort, in the data's order
// (Salvaging.Sailing.js nextSalvage: JS integer keys
// iterate ascending, so the ids sort numerically).
func (s *shared) nextSalvage(p *game.Player) *nextSalvageResult {
	level := sailingLevel(p)
	var ids []int
	for key := range s.tables.Salvage.Salvage {
		if id, err := strconv.Atoi(key); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	var tooLow *nextSalvageResult
	for _, id := range ids {
		if p.Inventory().GetAmount(id) <= 0 {
			continue
		}
		data := s.tables.Salvage.Salvage[strconv.Itoa(id)]
		if level >= data.Level {
			return &nextSalvageResult{id: id, data: data}
		}
		tooLow = &nextSalvageResult{tooLow: true}
	}
	return tooLow
}

// findLine is a sort's find line (Salvaging.Sailing.js
// findLine).
func (s *shared) findLine(salvageName string, loot *salvageLoot) string {
	if loot == nil {
		return fmt.Sprintf("You sort through the %s and find nothing.", salvageName)
	}
	itemName := "something"
	if s.ready() && s.tables.defs != nil {
		if item := s.tables.defs.GetItem(loot.item); item != nil && item.Name != "" {
			itemName = item.Name
		}
	}
	return fmt.Sprintf("You sort through the %s and find: %s x %s.", salvageName, formatThousands(loot.amount), itemName)
}

// formatThousands renders an amount with en-US thousands
// separators.
func formatThousands(amount int) string {
	text := strconv.Itoa(amount)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	out := strings.Join(parts, ",")
	if negative {
		out = "-" + out
	}
	return out
}

// sortSalvage is a salvaging station's Sort-salvage: sorts
// every salvage in the inventory, one each 3 ticks
// (Salvaging.Sailing.js sortSalvage).
func (s *shared) sortSalvage(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	next := s.nextSalvage(p)
	if next == nil {
		salvageMessageBox(p, msgNothingToSort)
		return true
	}
	if next.tooLow {
		p.SendMessage(msgLevelTooLow)
		return true
	}
	p.SendMessage(msgSortBegin)
	p.PerformAnimation(seqSortSalvage, 0)
	playSortSound(p)
	session := &salvageSession{sorting: true, hotspot: -1}
	s.beginSalvage(p, session, func() { s.sortTick(p, session) })
	return true
}

// sortTick is one tick of sorting (Salvaging.Sailing.js
// sortTick).
func (s *shared) sortTick(p *game.Player, session *salvageSession) {
	if salvageMoved(p) {
		s.stopSalvageSession(p, game.ResetAnimationID)
		return
	}
	session.ticks++
	if session.ticks%sortTicks != 0 {
		return
	}
	next := s.nextSalvage(p)
	if next == nil {
		s.stopSalvageSession(p, game.ResetAnimationID)
		return
	}
	if next.tooLow {
		p.SendMessage(msgLevelTooLow)
		s.stopSalvageSession(p, game.ResetAnimationID)
		return
	}
	p.Inventory().DeleteNumber(next.id, 1)
	clue := next.data.Clue
	// A pre-roll clue replaces the sort's loot; it isn't
	// rolled while the player can't hold one.
	preRollClue := 0
	if clue != nil && clue.PreRoll && s.canReceiveClue(p, clue) {
		preRollClue = s.clueOneIn(p, clue)
	}
	loot := rollLoot(next.id, next.data, mathRandFloat64, func(ids []int) bool { return ownsAny(p, ids) }, preRollClue)
	if loot != nil && loot.clue {
		loot = &salvageLoot{item: s.clueItem(p, clue.Tier), amount: 1}
	}
	if loot != nil && loot.table != "" {
		loot = s.rollShared(p, loot)
	}
	salvageName := strings.ToLower(next.data.Name)
	if loot != nil {
		before := p.Inventory().GetAmount(loot.item)
		p.Inventory().AddItem(game.NewItem(loot.item, loot.amount))
		credited := max(0, p.Inventory().GetAmount(loot.item)-before)
		if credited > 0 {
			s.emitEvent("collection-log:obtain", map[string]any{"player": p, "itemId": loot.item, "amount": credited})
		}
	}
	// A collection log find is a game message; every other
	// find, and nothing, is spam.
	if loot != nil && loot.collectionLog {
		p.SendMessage(s.findLine(salvageName, loot))
	} else {
		spam(p, s.findLine(salvageName, loot))
	}
	grantSailingXP(p, next.data.XP)
	if clue == nil || !clue.PreRoll {
		s.rollClue(p, clue)
	}
	// Soup can also come from sorting, at one chance for
	// every salvage.
	s.emitEvent("sailing:success", sailingSuccessEvent{Player: p, Skill: game.SkillSailing, PetChance: s.tables.Salvage.SortPetChance})
	playSound(p, soundSorted, 0)
	after := s.nextSalvage(p)
	if after == nil {
		p.SendMessage(msgNoMoreToSort)
		s.stopSalvageSession(p, game.ResetAnimationID)
		return
	}
	if after.tooLow {
		p.SendMessage(msgLevelTooLow)
		s.stopSalvageSession(p, game.ResetAnimationID)
		return
	}
	p.PerformAnimation(seqSortSalvage, 0)
	playSortSound(p)
}

// playSortSound plays one of the three sort sounds.
func playSortSound(p *game.Player) {
	playSound(p, soundsSort[int(mathRandFloat64()*float64(len(soundsSort)))], 0)
}

// registerSalvaging wires Salvaging.Sailing.js register.
func (s *shared) registerSalvaging() {
	if s.salvageState.sessions == nil {
		s.salvageState.sessions = map[*game.Player]*salvageSession{}
	}
	s.wireWreckSeams()
	s.api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		s.startWrecks()
	})
	s.api.OnObjectInteraction(s.deployHook)
	s.api.OnObjectInteraction(s.inspectWreck)
	// Raised wrecks are inspected from the boat's deck, the
	// helm included, as far off as they are drawn.
	if s.ready() {
		var active []int
		for _, row := range s.tables.Salvage.Wrecks {
			active = append(active, row.Active)
		}
		s.api.SetDeckReach(active, wreckInspectReach)
	}
	s.api.OnObjectInteractionNamed("Salvaging station", map[string]plugins.ObjectInteractionHandler{
		"Sort-salvage": s.sortSalvage,
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			s.stopSalvageSession(event.Player, game.ResetAnimationID)
		}
	})
}
