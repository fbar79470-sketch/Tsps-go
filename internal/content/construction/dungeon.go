package construction

import (
	"math/rand"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The house dungeon, oubliette and treasure room
// (Dungeon.Construction.js, 364 lines). Guard, guardian and
// trap levels, the treasure chest limits and the door odds are
// the OSRS Wiki's; the trap and hazard damage and the
// locked-door messages are not on the Wiki or in captures and
// are this server's (Dungeon.Construction.js:1-7).
//
// GAPS:
//   - Monster placement: TS spawns each monster furniture's
//     NPC at the furniture's tile on rebuild
//     (refreshMonsters). The furniture's world tile needs
//     Slice B's instance mapping, so refreshMonsters here
//     only tracks the dead set and spawns nothing until Slice
//     B calls it with positions — the function is exported
//     for Slice B (same package) and documents the seam.
//   - Door visuals: TS swings the door leaves out to open
//     locs (openDoor) and hides the furniture; the
//     hide/addExtraObject seams have no Go form, so doors
//     open logically (recorded in state) without a visual
//     swap.
//   - Challenge mode is set by the throne room lever (Slice
//     C1, not this slice): setChallengeMode / inChallengeMode
//     are the cross-slice functions for it.

// dungeonGuardians are the treasure-room guardian monsters
// (Dungeon.Construction.js:17).
var dungeonGuardians = map[string]bool{
	"DEMON": true, "KALPHITE_SOLDIER": true, "TOK_XIL": true,
	"DAGANNOTH": true, "STEEL_DRAGON": true, "RUNE_DRAGON": true,
}

// dungeonGuardReach is the challenge-mode guard aggro range
// (Dungeon.Construction.js:18, GUARD_REACH = 4).
const dungeonGuardReach = 4

// dungeonDoors maps a door buildable key to its open locs'
// wood and its pick/force odds and XP
// (Dungeon.Construction.js:27-36).
type dungeonDoorSpec struct {
	wood     string
	pick     [2]float64
	lockpick [2]float64
	xp       int
}

var dungeonDoors = map[string]dungeonDoorSpec{
	"OAK_DOOR":          {wood: "oak", pick: [2]float64{4, 98}, lockpick: [2]float64{24, 98}, xp: 10},
	"STEEL_PLATED_DOOR": {wood: "steel", pick: [2]float64{2.3, 49.2}, lockpick: [2]float64{21.9, 49.2}, xp: 15},
	"MARBLE_DOOR":       {wood: "marble", pick: [2]float64{1.17, 19.92}, lockpick: [2]float64{20.7, 19.92}, xp: 20},
}

// dungeonCages maps a cage buildable key to its open loc kind
// and the door it picks like
// (Dungeon.Construction.js:38-43).
var dungeonCages = map[string]struct {
	open string
	door string
}{
	"OAK_CAGE":           {open: "oak", door: "OAK_DOOR"},
	"OAK_AND_STEEL_CAGE": {open: "oak+steel", door: "STEEL_PLATED_DOOR"},
	"STEEL_CAGE":         {open: "steel", door: "STEEL_PLATED_DOOR"},
	"SPIKED_CAGE":        {open: "steel+spikes", door: "MARBLE_DOOR"},
	"BONE_CAGE":          {open: "bones", door: "MARBLE_DOOR"},
}

// dungeonTraps are the trap buildable keys
// (Dungeon.Construction.js:46).
var dungeonTraps = map[string]bool{
	"SPIKE_TRAP": true, "MAN_TRAP": true, "TANGLE_VINE": true,
	"MARBLE_TRAP": true, "TELEPORT_TRAP": true,
}

// dungeonTangleTicks is the vine bind duration
// (Dungeon.Construction.js:47, TANGLE_TICKS = 8).
const dungeonTangleTicks = 8

// dungeonOublietteFloors maps an oubliette floor key to its
// hazard damage range (Dungeon.Construction.js:48).
var dungeonOublietteFloors = map[string][2]int{
	"SPIKES":        {1, 5},
	"TENTACLE_POOL": {1, 3},
	"FLAME_PIT":     {2, 8},
}

// dungeonHazardInterval is the oubliette hazard roll
// (Dungeon.Construction.js:49, HAZARD_INTERVAL = 4 — a 1-in-4
// roll per occupant tick).
const dungeonHazardInterval = 4

// dungeonChestLimits maps a treasure chest key to its coins
// cap (Dungeon.Construction.js:52-53).
var dungeonChestLimits = map[string]int{
	"WOODEN_CRATE":   10000,
	"OAK_CHEST":      20000,
	"TEAK_CHEST":     50000,
	"MAHOGANY_CHEST": 75000,
	"MAGIC_CHEST":    100000,
}

// dungeonTreasureCooldownMs is the chest refill cooldown
// (Dungeon.Construction.js:54, 5 minutes).
const dungeonTreasureCooldownMs = 5 * 60 * 1000

// dungeonMonster is one spawned guard.
type dungeonMonster struct {
	key      string
	cell     furnitureCell
	location game.Location
}

// dungeonState is one house's dungeon state
// (Dungeon.Construction.js:57: house -> { monsters, dead,
// openDoors, challenge, trapped }).
type dungeonState struct {
	monsters  map[*game.NPC]*dungeonMonster
	dead      map[string]bool // furniture key at "floor:x:y"
	openDoors map[string]bool // room + hotspot key
	challenge bool
	lastTile  map[*game.Player]game.Location
}

var (
	dungeonMu     sync.Mutex
	dungeonStates = map[*House]*dungeonState{}
)

// dungeonStateOf returns a house's dungeon state, creating it.
func dungeonStateOf(h *House) *dungeonState {
	dungeonMu.Lock()
	defer dungeonMu.Unlock()
	st, ok := dungeonStates[h]
	if !ok {
		st = &dungeonState{
			monsters:  map[*game.NPC]*dungeonMonster{},
			dead:      map[string]bool{},
			openDoors: map[string]bool{},
			lastTile:  map[*game.Player]game.Location{},
		}
		dungeonStates[h] = st
	}
	return st
}

// isDungeonGuest reports whether the player is a guest in the
// house (Dungeon.Construction.js isGuest:72-74).
func isDungeonGuest(h *House, p *game.Player) bool {
	return h != nil && h.Owner != p
}

// setChallengeMode sets a house's challenge mode — called by
// the throne room lever (Slice C1;
// Dungeon.Construction.js setChallengeMode:110-112).
func setChallengeMode(h *House, on bool) {
	if h == nil {
		return
	}
	dungeonStateOf(h).challenge = on
}

// inChallengeMode reports a house's challenge mode
// (Dungeon.Construction.js inChallengeMode:114-116).
func inChallengeMode(h *House) bool {
	if h == nil {
		return false
	}
	dungeonMu.Lock()
	defer dungeonMu.Unlock()
	st := dungeonStates[h]
	return st != nil && st.challenge
}

// refreshMonsters is Dungeon.refreshMonsters
// (Dungeon.Construction.js:79-96): monsters stand in for
// their furniture outside building mode. Without Slice B's
// instance mapping the furniture's world tile is unknown, so
// this only clears the dead set in building mode and spawns
// nothing — the spawn loop waits for the Slice B seam (the
// file header). Slice B calls this on rebuild.
func refreshMonsters(h *House) {
	if h == nil {
		return
	}
	st := dungeonStateOf(h)
	if h.BuildingMode {
		dungeonMu.Lock()
		for npc := range st.monsters {
			removeC2NPC(npc)
			delete(st.monsters, npc)
		}
		st.dead = map[string]bool{}
		dungeonMu.Unlock()
		return
	}
	// No spawn positions without the instance mapping (see
	// the header): the guards arrive when Slice B lands.
}

// monsterDied is Dungeon.monsterDied
// (Dungeon.Construction.js:105-112): a slain guard's
// furniture stays dead until the next rebuild.
func monsterDied(ev *plugins.NpcDeathEvent) {
	if ev == nil || ev.NPC == nil {
		return
	}
	dungeonMu.Lock()
	defer dungeonMu.Unlock()
	for _, st := range dungeonStates {
		if m, ok := st.monsters[ev.NPC]; ok {
			delete(st.monsters, ev.NPC)
			st.dead[dungeonDeadKey(m)] = true
			return
		}
	}
}

// dungeonDeadKey identifies a dead monster's furniture cell.
func dungeonDeadKey(m *dungeonMonster) string {
	return m.key + "@" + itoa(m.cell.floor) + ":" + itoa(m.cell.x) + ":" + itoa(m.cell.y)
}

// guardianAlive reports whether a guardian monster is alive
// in a room cell (Dungeon.Construction.js guardianAlive:114-119).
// The room position is the save-grid cell (floor, x, y).
func guardianAlive(h *House, floor, x, y int) bool {
	st := dungeonStateOf(h)
	dungeonMu.Lock()
	defer dungeonMu.Unlock()
	for _, m := range st.monsters {
		if dungeonGuardians[m.key] && m.cell.floor == floor && m.cell.x == x && m.cell.y == y {
			return true
		}
	}
	return false
}

// processDungeonOccupant is Dungeon.processOccupant
// (Dungeon.Construction.js:121-143): per occupant tick in
// challenge mode, guards attack guests in reach, traps spring
// on a new tile, and oubliette floors hazard the unwary. It
// runs from the player-process hook.
func processDungeonOccupant(p *game.Player) {
	h := houseFor(p)
	if h == nil || h.BuildingMode || !isDungeonGuest(h, p) {
		return
	}
	st := dungeonStateOf(h)
	if !st.challenge {
		return
	}
	at := p.Location()
	dungeonMu.Lock()
	var attackers []*game.NPC
	for npc := range st.monsters {
		if npc.Location().Z == at.Z && distanceChebyshev(npc.Location(), at) <= dungeonGuardReach {
			attackers = append(attackers, npc)
		}
	}
	last, hadLast := st.lastTile[p]
	st.lastTile[p] = at
	dungeonMu.Unlock()
	for _, npc := range attackers {
		npc.GetCombat().Attack(&p.Mobile)
	}
	if !hadLast || last != at {
		if trap := dungeonTrapAt(h, at); trap != "" {
			springTrap(p, h, trap, hadLast, last)
		}
	}
	if rand.Intn(dungeonHazardInterval) == 0 {
		if floor := dungeonFloorAt(h, at); floor != "" {
			hurtDungeonPlayer(p, dungeonOublietteFloors[floor])
		}
	}
}

// dungeonTrapAt finds a trap furniture key at a tile —
// without furniture positions only the save grid is known,
// so this is the rebuild-time trap check's tile form and
// returns "" until Slice B maps tiles. (The trap check needs
// the furniture's world tile; the save grid has none.)
func dungeonTrapAt(h *House, at game.Location) string {
	return ""
}

// dungeonFloorAt is dungeonTrapAt's oubliette-floor twin.
func dungeonFloorAt(h *House, at game.Location) string {
	return ""
}

// hurtDungeonPlayer deals [min, max] damage through the hit
// queue (Dungeon.Construction.js hurt:150-152).
func hurtDungeonPlayer(p *game.Player, rng [2]int) {
	if rng[1] <= rng[0] {
		return
	}
	damage := rng[0] + rand.Intn(rng[1]-rng[0]+1)
	p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

// springTrap is Dungeon.springTrap
// (Dungeon.Construction.js:156-191): higher Agility dodges
// more often (Wiki); the odds are this server's.
func springTrap(p *game.Player, h *House, trap string, hadFrom bool, from game.Location) {
	if rand.Intn(200) < p.Skills().CurrentLevel(game.SkillAgility) {
		p.SendMessage("You avoid the trap.")
		return
	}
	switch trap {
	case "SPIKE_TRAP":
		hurtDungeonPlayer(p, [2]int{2, 6})
		if hadFrom {
			p.MovementQueue().RequestWalk(from, nil)
		}
		p.SendMessage("Spikes shoot out of the floor!")
	case "MAN_TRAP":
		hurtDungeonPlayer(p, [2]int{9, 12})
		p.SendMessage("A trap snaps shut on your leg!")
	case "TANGLE_VINE":
		if q := p.MovementQueue(); q != nil {
			q.SetBlockMovement(true)
			q.Reset(true)
		}
		scheduleC2(dungeonTangleTicks, "construction:tangle", func(cycle int64) bool {
			if q := p.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
			return true
		})
		p.SendMessage("Vines tangle around your legs!")
	case "MARBLE_TRAP":
		current := p.Skills().CurrentLevel(game.SkillAgility)
		drained := current - 3
		if drained < 0 {
			drained = 0
		}
		p.Skills().SetCurrentLevel(game.SkillAgility, drained, true)
		p.SendMessage("A marble block falls on you, leaving you bruised.")
	case "TELEPORT_TRAP":
		cells := furnitureCells(h.Save, "OUBLIETTE")
		_ = cells
		p.SendMessage("You are teleported into the oubliette!")
	}
}

// dungeonDoorChance interpolates the pick/force odds from
// level 1 to 99 (Dungeon.Construction.js chance:239-241).
func dungeonDoorChance(odds [2]float64, level int) float64 {
	if level > 99 {
		level = 99
	}
	if level < 1 {
		level = 1
	}
	return (odds[0] + (odds[1]-odds[0])*float64(level-1)/98) / 100
}

// doorSpecAt resolves a door or cage door from the clicked
// furniture (Dungeon.Construction.js doorAt:194-200).
func doorSpecAt(ev *plugins.ObjectInteractionEvent) (h *House, spec dungeonDoorSpec, key string, ok bool) {
	p := ev.Player
	h = houseFor(p)
	if h == nil {
		return nil, spec, "", false
	}
	key = buildableKeyForObjectID(ev.ObjectID)
	if s, isDoor := dungeonDoors[key]; isDoor {
		return h, s, key, true
	}
	if cage, isCage := dungeonCages[key]; isCage {
		return h, dungeonDoors[cage.door], key, true
	}
	return nil, spec, "", false
}

// useDungeonDoor is Dungeon.useDoor
// (Dungeon.Construction.js:226-233): locked in challenge
// mode for guests, otherwise the door opens (logically — see
// the header).
func useDungeonDoor(ev *plugins.ObjectInteractionEvent) bool {
	h, _, key, ok := doorSpecAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if inChallengeMode(h) && isDungeonGuest(h, p) {
		p.SendMessage("The door is locked.")
		return true
	}
	st := dungeonStateOf(h)
	dungeonMu.Lock()
	st.openDoors[key] = true
	dungeonMu.Unlock()
	return true
}

// closeDungeonDoor is Dungeon.closeDoor
// (Dungeon.Construction.js:216-224): closing a recorded-open
// door.
func closeDungeonDoor(ev *plugins.ObjectInteractionEvent) bool {
	h := houseFor(ev.Player)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	st := dungeonStateOf(h)
	dungeonMu.Lock()
	defer dungeonMu.Unlock()
	if st.openDoors[key] {
		delete(st.openDoors, key)
		return true
	}
	return false
}

// breakInDungeonDoor is Dungeon.breakIn
// (Dungeon.Construction.js:243-261): pick or force a locked
// door in challenge mode.
func breakInDungeonDoor(ev *plugins.ObjectInteractionEvent, skill int) bool {
	h, spec, key, ok := doorSpecAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if !inChallengeMode(h) || !isDungeonGuest(h, p) {
		p.SendMessage("The door is not locked.")
		st := dungeonStateOf(h)
		dungeonMu.Lock()
		st.openDoors[key] = true
		dungeonMu.Unlock()
		return true
	}
	level := p.Skills().CurrentLevel(skill)
	odds := spec.pick
	if skill == game.SkillThieving {
		ids := c2ids()
		if ids != nil && ids.lockpick >= 0 && p.Inventory().Contains(ids.lockpick) {
			odds = spec.lockpick
		}
	}
	if rand.Float64() >= dungeonDoorChance(odds, level) {
		if skill == game.SkillThieving {
			p.SendMessage("You fail to pick the lock.")
		} else {
			p.SendMessage("You fail to force the door open.")
		}
		return true
	}
	p.Skills().AddExperience(skill, spec.xp)
	if skill == game.SkillThieving {
		p.SendMessage("You pick the lock.")
	} else {
		p.SendMessage("You force the door open.")
	}
	st := dungeonStateOf(h)
	dungeonMu.Lock()
	st.openDoors[key] = true
	dungeonMu.Unlock()
	return true
}

// dungeonTreasure reads the house save's treasure
// (Dungeon.Construction.js treasureOf:266-268).
func dungeonTreasure(h *House) map[string]any {
	if h == nil || h.Save == nil {
		return map[string]any{"coins": 0, "addedAt": 0}
	}
	treasure, _ := h.Save["treasure"].(map[string]any)
	if treasure == nil {
		treasure = map[string]any{"coins": 0, "addedAt": 0}
		h.Save["treasure"] = treasure
	}
	return treasure
}

// dungeonChestLimit is the best chest's cap
// (Dungeon.Construction.js chestLimit:270-272).
func dungeonChestLimit(h *House) int {
	if h == nil {
		return 0
	}
	best := 0
	for key, limit := range dungeonChestLimits {
		if houseHasFurniture(h.Save, func(k string) bool { return k == key }) && limit > best {
			best = limit
		}
	}
	return best
}

// openTreasureChest is Dungeon.openChest
// (Dungeon.Construction.js:280-305).
func openTreasureChest(ev *plugins.ObjectInteractionEvent) bool {
	h, key, ok := dungeonChestFor(ev.Player, ev.ObjectID)
	if !ok {
		return false
	}
	_ = key
	p := ev.Player
	treasure := dungeonTreasure(h)
	coins := numInt(treasure["coins"])
	if !isDungeonGuest(h, p) {
		if inChallengeMode(h) {
			p.SendMessage("Only guests can open the chest when the house is in challenge mode.")
		} else {
			sayC2(p, "Amount of treasure: <col=ff0000>"+itoa(coins)+"</col>")
		}
		return true
	}
	if !inChallengeMode(h) {
		p.SendMessage("The chest is locked.")
		return true
	}
	cells := furnitureCells(h.Save, key)
	floor, x, y := 1, 0, 0
	if len(cells) > 0 {
		floor, x, y = cells[0].floor, cells[0].x, cells[0].y
	}
	if guardianAlive(h, floor, x, y) {
		p.SendMessage("You must defeat the guardian first.")
		return true
	}
	if coins <= 0 {
		sayC2(p, "The chest is empty.")
		return true
	}
	coinsID := 0
	if t := c2Tables(); t != nil {
		coinsID = t.CoinsID
	}
	if coinsID <= 0 {
		return true
	}
	inv := p.Inventory()
	take := coins
	if !inv.Contains(coinsID) && inv.GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	treasure["coins"] = coins - take
	inv.Adds(coinsID, take)
	inv.RefreshItems()
	p.SendMessage("You find " + itoa(take) + " coins in the chest!")
	if h.Owner != nil {
		h.Owner.SendMessage(p.GetDisplayName() + " has won " + itoa(take) + " coins from your treasure chest.")
	}
	return true
}

// dungeonChestFor resolves a clicked treasure chest
// (Dungeon.Construction.js isChest:274-278).
func dungeonChestFor(p *game.Player, objectID int) (*House, string, bool) {
	h := houseFor(p)
	if h == nil {
		return nil, "", false
	}
	key := buildableKeyForObjectID(objectID)
	if _, ok := dungeonChestLimits[key]; !ok {
		return nil, "", false
	}
	return h, key, true
}

// coinsOnTreasureChest is Dungeon.coinsOnChest
// (Dungeon.Construction.js:307-325): the owner fills the
// chest, up to its cap, once every 5 minutes.
func coinsOnTreasureChest(ev *plugins.ItemOnObjectEvent) {
	h, _, ok := dungeonChestFor(ev.Player, ev.ObjectID)
	if !ok {
		return
	}
	coinsID := 0
	if t := c2Tables(); t != nil {
		coinsID = t.CoinsID
	}
	if ev.ItemID != coinsID || coinsID <= 0 {
		return
	}
	ev.Handled = true
	p := ev.Player
	if isDungeonGuest(h, p) {
		p.SendMessage("Only the house owner can add treasure.")
		return
	}
	treasure := dungeonTreasure(h)
	// addedAt is a wall-clock millisecond timestamp in the
	// save (numbers load back as float64 — numInt64 tolerates
	// both shapes).
	wait := numInt64(treasure["addedAt"]) + dungeonTreasureCooldownMs - time.Now().UnixMilli()
	if wait > 0 {
		minutes := (wait + 59999) / 60000
		p.SendMessage("You can add more treasure in " + itoa(int(minutes)) + " minutes.")
		return
	}
	space := dungeonChestLimit(h) - numInt(treasure["coins"])
	amount := space
	if held := p.Inventory().GetAmount(coinsID); held < amount {
		amount = held
	}
	if amount <= 0 {
		p.SendMessage("Your treasure chests can't hold any more coins.")
		return
	}
	p.Inventory().Delete(coinsID, amount)
	p.Inventory().RefreshItems()
	treasure["coins"] = numInt(treasure["coins"]) + amount
	treasure["addedAt"] = time.Now().UnixMilli()
	p.SendMessage("You add " + itoa(amount) + " coins to your treasure.")
}

// registerDungeon wires the dungeon
// (Dungeon.Construction.js attachDungeon:327-332).
func (s *shared) registerDungeon(api *plugins.Api) {
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Open":      useDungeonDoor,
		"Close":     closeDungeonDoor,
		"Pick-lock": func(ev *plugins.ObjectInteractionEvent) bool { return breakInDungeonDoor(ev, game.SkillThieving) },
		"Force":     func(ev *plugins.ObjectInteractionEvent) bool { return breakInDungeonDoor(ev, game.SkillStrength) },
	})
	for _, name := range []string{"Wooden crate", "Oak chest", "Teak chest", "Mahogany chest", "Magic chest"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{"Open": openTreasureChest})
	}
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) { coinsOnTreasureChest(ev) }, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnNpcDeath(monsterDied)
	api.OnPlayerProcess(func(ev *plugins.PlayerProcessEvent) { processDungeonOccupant(ev.Player) })
}
