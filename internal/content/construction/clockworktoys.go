package construction

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Clockwork toys — the workshop's clockwork toys
// (ClockworkToys.Construction.js, 233 lines).
//
// Wind turns the toy into its wound form: "You wind up the
// soldier." (doll, mouse), synth 989. Release, in building
// mode: "You cannot release clockwork toys while in building
// mode." and the toy stays. Otherwise the wound toy leaves the
// inventory and walks off as an NPC: area sound 941 (range 5)
// at the player, varbit poh_clockwork_recentdrop 0 -> 1,
// cleared 78 ticks after the last release. The soldier and
// doll start on the tile the player faces, the mouse on the
// player's own tile. The soldier and doll step every tick (941
// at the tile left), the doll turning now and then; the mouse
// waits 10 ticks, then runs diagonally with no sound.
// Stopping: the soldier plays poh_toy_soldier_fallover (sound
// 988) and is gone a tick later; the doll just stops. Either
// way the unwound toy lies on that tile for its owner for 99
// ticks. Captured walks lasted 3 to 75 ticks. The varbit shows
// its owner the poh_toy_*_1op form, whose Pick-up takes the toy
// straight back (unwound, area sound 941 at the toy); everyone
// else sees the 0op form with no options
// (ClockworkToys.Construction.js:1-27).
//
// GAPS:
//   - Collision: the walk's canStep needs RegionManager
//     (RegionManager.canMovestart), which content cannot
//     reach. Toys walk blind: a blocked step picks another
//     open direction by chance, with no way to tell blocked
//     from open, so a toy may walk into walls. The walk
//     length, turn and pause behaviour is this server's, as
//     in TS.
//   - Ground items: settling has no Go ground-item spawn seam
//     for content, so the unwound toy goes straight back to
//     its owner's inventory instead of lying on the tile for
//     99 ticks (TS itself returns the toy to the inventory
//     when the owner logs out or leaves — the same outcome,
//     sooner).

// clockwork sounds (ClockworkToys.Construction.js:55-58).
const (
	clockworkWindSound  = 989
	clockworkStepSound  = 941
	clockworkFallSound  = 988
	clockworkSoundRange = 5
)

// clockworkRecentDropTicks is the varbit clear delay
// (ClockworkToys.Construction.js:54, RECENT_DROP_TICKS = 78).
const clockworkRecentDropTicks = 78

// clockworkGroundTicks is the ground time
// (ClockworkToys.Construction.js:59, GROUND_TICKS = 99).
const clockworkGroundTicks = 99

// clockworkMinWalkTicks / clockworkMaxWalkTicks bound the walk
// length (ClockworkToys.Construction.js:60-61, 3..75).
const (
	clockworkMinWalkTicks = 3
	clockworkMaxWalkTicks = 75
)

// clockworkToy is one toy's definition
// (ClockworkToys.Construction.js:29-40).
type clockworkToy struct {
	kind        string
	stepSound   bool
	startDelay  int
	ahead       bool
	diagonal    bool
	turnChance  float64
	pauseChance float64
	fall        bool
}

// clockworkToys is the toy table
// (ClockworkToys.Construction.js:29-40).
var clockworkToys = map[string]*clockworkToy{
	"soldier": {kind: "soldier", stepSound: true, startDelay: 0, ahead: true, diagonal: false, turnChance: 0, pauseChance: 0, fall: true},
	"doll":    {kind: "doll", stepSound: true, startDelay: 0, ahead: true, diagonal: true, turnChance: 0.15, pauseChance: 0.15, fall: false},
	"mouse":   {kind: "mouse", stepSound: false, startDelay: 10, ahead: false, diagonal: true, turnChance: 0.2, pauseChance: 0, fall: false},
}

// clockworkToyNames maps the unwound item's display name to
// its kind (ClockworkToys.Construction.js attach:222-224).
var clockworkToyNames = map[string]string{
	"Toy soldier": "soldier",
	"Toy doll":    "doll",
	"Toy mouse":   "mouse",
}

// clockworkReleased is one released toy
// (ClockworkToys.Construction.js:63-65: npc -> { toy, owner,
// task }).
type clockworkReleased struct {
	toy   *clockworkToy
	owner *game.Player
	task  *game.Task
}

var (
	clockworkMu            sync.Mutex
	clockworkReleasedByNPC = map[*game.NPC]*clockworkReleased{}
	clockworkLastDrop      = map[*game.Player]int64{}
)

// clockworkToyIDs resolves a toy kind's three ids, or -1s for
// an unknown kind.
func clockworkToyIDs(kind string) (unwound, wound, npcID int) {
	ids := c2ids()
	if ids == nil {
		return -1, -1, -1
	}
	u, ok := ids.toyUnwound[kind]
	if !ok {
		return -1, -1, -1
	}
	return u, ids.toyWound[kind], ids.toyNPC[kind]
}

// windClockworkToy is ClockworkToys.wind
// (ClockworkToys.Construction.js:67-78).
func windClockworkToy(kind string) plugins.ItemActionHandler {
	return func(ev *plugins.PluginItemActionEvent) bool {
		unwound, wound, _ := clockworkToyIDs(kind)
		if unwound < 0 || wound < 0 || ev.ItemID != unwound {
			return false
		}
		p := ev.Player
		inv := p.Inventory()
		slot := clockworkSlotOf(inv, unwound, ev.Slot)
		if slot < 0 {
			return true
		}
		inv.SetItem(slot, game.NewItem(wound, 1))
		inv.RefreshItems()
		// ChatType.SPAM is 105 (the agility/cooking
		// spamChatType precedent).
		p.SendTypedMessage(105, "You wind up the "+kind+".", "")
		sendC2SoundEffect(p, clockworkWindSound)
		return true
	}
}

// clockworkSlotOf is ClockworkToys.slotOf
// (ClockworkToys.Construction.js:132-134): the clicked slot
// when it still holds the item, else the item's first slot.
func clockworkSlotOf(inv *game.Inventory, itemID, slot int) int {
	if slot >= 0 && slot < game.InventoryCapacity && inv.ItemAt(slot).ID() == itemID {
		return slot
	}
	return inv.GetSlotForItemID(itemID)
}

// releaseClockworkToy is ClockworkToys.release
// (ClockworkToys.Construction.js:80-109).
func releaseClockworkToy(kind string) plugins.ItemActionHandler {
	return func(ev *plugins.PluginItemActionEvent) bool {
		unwound, wound, npcID := clockworkToyIDs(kind)
		_ = unwound
		if wound < 0 || npcID < 0 || ev.ItemID != wound {
			return false
		}
		p := ev.Player
		if h := houseFor(p); h != nil && h.BuildingMode {
			p.SendMessage("You cannot release clockwork toys while in building mode.")
			return true
		}
		toy := clockworkToys[kind]
		inv := p.Inventory()
		slot := clockworkSlotOf(inv, wound, ev.Slot)
		if slot < 0 {
			return true
		}
		here := p.Location()
		heading := clockworkStartHeading(p, toy)
		start := here
		if toy.ahead {
			stepped := game.Location{X: here.X + heading[0], Y: here.Y + heading[1], Z: here.Z}
			start = stepped
		}
		npc := spawnC2NPC(npcID, start, p)
		if npc == nil {
			return true
		}
		npc.SetScriptedMovement(true)
		inv.SetItem(slot, game.NewItem(-1, 0))
		inv.RefreshItems()
		markClockworkRecentDrop(p)
		sendC2SoundEffect(p, clockworkStepSound)
		walk := clockworkNewWalk(npc, toy, p, heading)
		clockworkMu.Lock()
		clockworkReleasedByNPC[npc] = &clockworkReleased{toy: toy, owner: p, task: walk.task}
		clockworkMu.Unlock()
		if tm := plugin.taskManager(); tm != nil {
			tm.Schedule(walk.task)
		}
		return true
	}
}

// markClockworkRecentDrop is ClockworkToys.markRecentDrop
// (ClockworkToys.Construction.js:112-121): the varbit that
// gives the owner the Pick-up form, cleared 78 ticks after
// the last release.
func markClockworkRecentDrop(p *game.Player) {
	ids := c2ids()
	if ids == nil || ids.clockworkRecentVarbit < 0 {
		return
	}
	token := plugin.cycle()
	clockworkMu.Lock()
	clockworkLastDrop[p] = token
	clockworkMu.Unlock()
	sendC2Varbit(p, ids.clockworkRecentVarbit, 1)
	scheduleC2(clockworkRecentDropTicks, "construction:clockwork-recent", func(cycle int64) bool {
		clockworkMu.Lock()
		if clockworkLastDrop[p] != token {
			clockworkMu.Unlock()
			return true
		}
		delete(clockworkLastDrop, p)
		clockworkMu.Unlock()
		sendC2Varbit(p, ids.clockworkRecentVarbit, 0)
		return true
	})
}

// clockworkStartHeading is ClockworkToys.startHeading
// (ClockworkToys.Construction.js:123-129): the tile the player
// faces for the soldier/doll, a random diagonal for the mouse.
func clockworkStartHeading(p *game.Player, toy *clockworkToy) [2]int {
	if !toy.ahead {
		return clockworkRandomFrom([][2]int{{1, 1}, {1, -1}, {-1, -1}, {-1, 1}})
	}
	dx, dy := p.Facing.Dx(), p.Facing.Dy()
	if dx == 0 && dy == 0 {
		return [2]int{0, -1}
	}
	if toy.diagonal || dx == 0 || dy == 0 {
		return [2]int{dx, dy}
	}
	return [2]int{dx, 0}
}

func clockworkRandomFrom(list [][2]int) [2]int {
	return list[rand.Intn(len(list))]
}

// clockworkWalk is the ToyWalk task
// (ClockworkToys.Construction.js:143-190).
type clockworkWalk struct {
	npc     *game.NPC
	toy     *clockworkToy
	owner   *game.Player
	heading [2]int
	ticks   int
	lasts   int
	falling bool
	task    *game.Task
}

// clockworkNewWalk builds a walk task lasting a uniform 3..75
// ticks (ClockworkToys.Construction.js:146-152).
func clockworkNewWalk(npc *game.NPC, toy *clockworkToy, owner *game.Player, heading [2]int) *clockworkWalk {
	w := &clockworkWalk{
		npc: npc, toy: toy, owner: owner, heading: heading,
		lasts: clockworkMinWalkTicks + rand.Intn(clockworkMaxWalkTicks-clockworkMinWalkTicks+1),
	}
	w.task = game.NewTask(1, func(cycle int64) bool { return w.tick() })
	w.task.Name = "construction:clockwork-walk"
	return w
}

// tick is ToyWalk.execute
// (ClockworkToys.Construction.js:154-188).
func (w *clockworkWalk) tick() bool {
	clockworkMu.Lock()
	entry, ok := clockworkReleasedByNPC[w.npc]
	clockworkMu.Unlock()
	if !ok || entry.task != w.task {
		return true
	}
	if !w.npc.IsRegistered() {
		clockworkReturnToOwner(w.npc)
		return true
	}
	if w.owner == nil || w.npc.PrivateArea() != w.owner.PrivateArea() {
		clockworkReturnToOwner(w.npc)
		return true
	}
	w.ticks++
	if w.falling {
		clockworkSettle(w.npc, w)
		return true
	}
	if w.ticks >= w.lasts {
		if !w.toy.fall {
			clockworkSettle(w.npc, w)
			return true
		}
		w.falling = true
		w.npc.MovementQueue().Reset(true)
		ids := c2ids()
		if ids != nil && ids.toyFallSeq >= 0 {
			w.npc.PerformAnimation(ids.toyFallSeq, 0)
		}
		game.SendSound(w.npc, game.NewSound(clockworkFallSound, 1, 0, 0))
		return false
	}
	if w.ticks <= w.toy.startDelay || rand.Float64() < w.toy.pauseChance {
		return false
	}
	w.step()
	return false
}

// step is ToyWalk.step (ClockworkToys.Construction.js:191-206).
// Without a collision seam the step is blind (see the header):
// the toy turns to a random heading when it would turn anyway,
// and steps on.
func (w *clockworkWalk) step() {
	choices := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	if w.toy.diagonal {
		choices = append(choices, [2]int{1, 1}, [2]int{1, -1}, [2]int{-1, -1}, [2]int{-1, 1})
	}
	if rand.Float64() < w.toy.turnChance {
		w.heading = clockworkRandomFrom(choices)
	}
	from := w.npc.Location()
	to := game.Location{X: from.X + w.heading[0], Y: from.Y + w.heading[1], Z: from.Z}
	w.npc.MovementQueue().RequestWalk(to, nil)
	if w.toy.stepSound {
		game.SendSound(w.npc, game.NewSound(clockworkStepSound, 1, 0, 0))
	}
}

// clockworkForget drops a released toy's record and stops its
// task (ClockworkToys.Construction.js forget:209-216).
func clockworkForget(npc *game.NPC) *clockworkReleased {
	clockworkMu.Lock()
	entry := clockworkReleasedByNPC[npc]
	delete(clockworkReleasedByNPC, npc)
	clockworkMu.Unlock()
	if entry != nil && entry.task != nil {
		entry.task.Stop()
	}
	removeC2NPC(npc)
	return entry
}

// clockworkSettle is ClockworkToys.settle
// (ClockworkToys.Construction.js:219-224): the walk ends and
// the unwound toy goes back to its owner (the ground-item
// form has no Go seam — see the header).
func clockworkSettle(npc *game.NPC, w *clockworkWalk) {
	entry := clockworkForget(npc)
	if entry == nil && w != nil {
		entry = &clockworkReleased{toy: w.toy, owner: w.owner}
	}
	if entry == nil {
		return
	}
	clockworkReturnUnwound(entry)
}

// clockworkReturnToOwner is ClockworkToys.returnToOwner
// (ClockworkToys.Construction.js:227-233): an owner who logs
// out or leaves gets the toy back in their inventory.
func clockworkReturnToOwner(npc *game.NPC) {
	entry := clockworkForget(npc)
	if entry == nil {
		return
	}
	clockworkReturnUnwound(entry)
}

// clockworkReturnUnwound gives the unwound toy back to its
// owner (inventory when there is room, else the ground —
// which has no Go seam, so the toy is held until there is
// room: the owner's inventory is the only store).
func clockworkReturnUnwound(entry *clockworkReleased) {
	if entry == nil || entry.owner == nil {
		return
	}
	unwound, _, _ := clockworkToyIDs(entry.toy.kind)
	if unwound < 0 {
		return
	}
	if entry.owner.Inventory().GetFreeSlots() > 0 {
		entry.owner.Inventory().Adds(unwound, 1)
		entry.owner.Inventory().RefreshItems()
	}
}

// pickUpClockworkToy is ClockworkToys.pickUp
// (ClockworkToys.Construction.js:235-247).
func pickUpClockworkToy(ev *plugins.NpcInteractionEvent) bool {
	clockworkMu.Lock()
	entry := clockworkReleasedByNPC[ev.NPC]
	clockworkMu.Unlock()
	if entry == nil || entry.owner != ev.Player {
		return false
	}
	if ev.Player.Inventory().GetFreeSlots() <= 0 {
		ev.Player.SendMessage("You don't have enough inventory space.")
		return true
	}
	clockworkForget(ev.NPC)
	unwound, _, _ := clockworkToyIDs(entry.toy.kind)
	if unwound >= 0 {
		ev.Player.Inventory().Adds(unwound, 1)
		ev.Player.Inventory().RefreshItems()
	}
	game.SendSound(ev.NPC, game.NewSound(clockworkStepSound, 1, 0, 0))
	return true
}

// clockworkOwnerLogout is ClockworkToys.ownerLogout
// (ClockworkToys.Construction.js:249-251).
func clockworkOwnerLogout(ev *plugins.PlayerLogoutEvent) {
	clockworkMu.Lock()
	var owned []*game.NPC
	for npc, entry := range clockworkReleasedByNPC {
		if entry.owner == ev.Player {
			owned = append(owned, npc)
		}
	}
	clockworkMu.Unlock()
	for _, npc := range owned {
		clockworkReturnToOwner(npc)
	}
}

// registerClockworkToys wires the clockwork toys
// (ClockworkToys.Construction.js attachClockworkToys:253-258).
func (s *shared) registerClockworkToys(api *plugins.Api) {
	for name, kind := range clockworkToyNames {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{"Wind": windClockworkToy(kind)}, nil)
		api.OnItemActionNamed(name+" (wound)", map[string]plugins.ItemActionHandler{"Release": releaseClockworkToy(kind)}, nil)
	}
	api.OnNpcInteraction("Toy Soldier", map[string]plugins.NpcInteractionHandler{"Pick-up": pickUpClockworkToy})
	api.OnNpcInteraction("Toy Doll", map[string]plugins.NpcInteractionHandler{"Pick-up": pickUpClockworkToy})
	api.OnNpcInteraction("Toy Mouse", map[string]plugins.NpcInteractionHandler{"Pick-up": pickUpClockworkToy})
	api.OnPlayerLogout(clockworkOwnerLogout)
}
