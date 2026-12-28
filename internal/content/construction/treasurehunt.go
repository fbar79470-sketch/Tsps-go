package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Treasure hunt — the games-room treasure hunt
// (TreasureHunt.Construction.js, 128 lines).
//
// Activate on the fairy house ("You cannot summon the fairy
// while in building mode.") hides the treasure fairy somewhere
// in the house (sound 1930 and a smokepuff by the house) and
// gives "You take a magic stone that can lead you to the
// treasure." (a treasure stone). Feeling the stone says
// "Cold.", "Colder...", "Warmer...", "Hot!" or "Very hot!";
// feeling it on her tile finds her ("You've found the fairy!",
// emote_dance) and wins. With no hunt on, "The stone is inert.
// No fairy is hidden in the house." The distances behind each
// message, and where she can hide (any free floor tile on the
// fairy house's floor), are this server's
// (TreasureHunt.Construction.js:1-18).
//
// GAP: the hiding place needs a free floor tile in a room on
// the fairy house's floor — the room corners come from Slice
// B's instance mapping, which does not exist yet. Activate
// therefore fails closed ("There is nowhere in the house for
// the fairy to hide.") until that seam lands. The feel/found
// state machine is ported in full and unit-tested with an
// injected tile.

// treasureHideSound is the hide sound
// (TreasureHunt.Construction.js:11, HIDE_SOUND = 1930).
const treasureHideSound = 1930

// treasureFairyTicks is how long the found fairy stays
// (TreasureHunt.Construction.js:14, FAIRY_TICKS = 10).
const treasureFairyTicks = 10

// treasureHunt is one house's hunt
// (TreasureHunt.Construction.js:16: house -> { tile,
// furniture, last }).
type treasureHunt struct {
	tile      game.Location
	furniture string
	last      map[*game.Player]int
}

var (
	treasureMu    sync.Mutex
	treasureHunts = map[*House]*treasureHunt{}
)

// treasureFeelMessage is the Feel answer
// (TreasureHunt.Construction.js feel:56-71): on her tile she
// is found; within 2 tiles "Very hot!", within 4 "Hot!";
// otherwise "Cold." on the first feel, on no change, or past
// 12 tiles — else "Warmer..." when closer than last time,
// "Colder..." when further. last is -1 when the player has
// never felt.
func treasureFeelMessage(here, tile game.Location, last int) string {
	if here.Z != tile.Z {
		return "Cold."
	}
	distance := distanceChebyshev(here, tile)
	if distance == 0 {
		return ""
	}
	if distance <= 2 {
		return "Very hot!"
	}
	if distance <= 4 {
		return "Hot!"
	}
	if last < 0 || last == distance || distance > 12 {
		return "Cold."
	}
	if distance < last {
		return "Warmer..."
	}
	return "Colder..."
}

// activateTreasureHunt is TreasureHunt.activate
// (TreasureHunt.Construction.js:18-27).
func activateTreasureHunt(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	if buildableKeyForObjectID(ev.ObjectID) != "TREASURE_HUNT" {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot summon the fairy while in building mode.")
		return true
	}
	treasureMu.Lock()
	_, active := treasureHunts[h]
	treasureMu.Unlock()
	if active {
		giveTreasureStone(p)
		return true
	}
	offerPrize(p, h, "treasure", func() { hideTreasureFairy(p, h, ev.Location) }, nil, nil)
	return true
}

// hideTreasureFairy is TreasureHunt.hide
// (TreasureHunt.Construction.js:29-41).
func hideTreasureFairy(p *game.Player, h *House, at game.Location) {
	treasureMu.Lock()
	if _, active := treasureHunts[h]; active {
		treasureMu.Unlock()
		return
	}
	if houseFor(p) != h || h.BuildingMode {
		treasureMu.Unlock()
		return
	}
	treasureMu.Unlock()
	tile, ok := treasureHidingPlace(h, at.Z)
	if !ok {
		p.SendMessage("There is nowhere in the house for the fairy to hide.")
		return
	}
	treasureMu.Lock()
	treasureHunts[h] = &treasureHunt{tile: tile, furniture: "TREASURE_HUNT", last: map[*game.Player]int{}}
	treasureMu.Unlock()
	for _, occupant := range occupantsOf(h) {
		sendC2SoundEffect(occupant, treasureHideSound)
	}
	giveTreasureStone(p)
}

// treasureHidingPlace is TreasureHunt.hidingPlace
// (TreasureHunt.Construction.js:48-59): a random free tile in
// a room on the given floor. It fails closed — the room
// corners and the blocked-tile check need Slice B's instance
// mapping (see the header).
func treasureHidingPlace(h *House, plane int) (game.Location, bool) {
	return game.Location{}, false
}

// giveTreasureStone is TreasureHunt.giveStone
// (TreasureHunt.Construction.js:43-47).
func giveTreasureStone(p *game.Player) {
	ids := c2ids()
	if ids == nil || ids.treasureStone < 0 {
		return
	}
	inv := p.Inventory()
	if inv.Contains(ids.treasureStone) {
		return
	}
	if inv.GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	inv.Adds(ids.treasureStone, 1)
	inv.RefreshItems()
	p.SendMessage("You take a magic stone that can lead you to the treasure.")
}

// feelTreasureStone is TreasureHunt.feel
// (TreasureHunt.Construction.js:61-76).
func feelTreasureStone(ev *plugins.PluginItemActionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		p.SendMessage("The stone is inert. No fairy is hidden in the house.")
		return true
	}
	treasureMu.Lock()
	hunt, active := treasureHunts[h]
	treasureMu.Unlock()
	if !active {
		p.SendMessage("The stone is inert. No fairy is hidden in the house.")
		return true
	}
	here := p.Location()
	treasureMu.Lock()
	last, hadLast := hunt.last[p]
	treasureMu.Unlock()
	if !hadLast {
		last = -1
	}
	message := treasureFeelMessage(here, hunt.tile, last)
	if message == "" {
		treasureMu.Lock()
		delete(treasureHunts, h)
		treasureMu.Unlock()
		foundTreasureFairy(p, h, hunt)
		return true
	}
	treasureMu.Lock()
	hunt.last[p] = distanceChebyshev(here, hunt.tile)
	treasureMu.Unlock()
	p.SendMessage(message)
	return true
}

// foundTreasureFairy is TreasureHunt.found
// (TreasureHunt.Construction.js:78-94).
func foundTreasureFairy(p *game.Player, h *House, hunt *treasureHunt) {
	ids := c2ids()
	if ids != nil {
		p.PerformAnimation(ids.treasureDanceSeq, 0)
	}
	p.SendMessage("You've found the fairy!")
	if ids != nil && ids.treasureFairy >= 0 {
		fairy := spawnC2NPC(ids.treasureFairy, hunt.tile, p)
		if fairy != nil {
			scheduleC2(treasureFairyTicks, "construction:treasure-fairy", func(cycle int64) bool {
				removeC2NPC(fairy)
				return true
			})
		}
	}
	for _, occupant := range occupantsOf(h) {
		if occupant != p {
			occupant.SendMessage(p.GetDisplayName() + " has found the treasure fairy!")
		}
		if ids != nil && ids.treasureStone >= 0 {
			if amount := occupant.Inventory().GetAmount(ids.treasureStone); amount > 0 {
				occupant.Inventory().Delete(ids.treasureStone, amount)
				occupant.Inventory().RefreshItems()
			}
		}
	}
	awardPrize(h, "treasure", p, nil)
}

// leftHunt is TreasureHunt.leftHunt
// (TreasureHunt.Construction.js:97-100): the stone only works
// in the house it came from.
func leftHunt(p *game.Player) {
	ids := c2ids()
	if ids == nil || ids.treasureStone < 0 {
		return
	}
	if amount := p.Inventory().GetAmount(ids.treasureStone); amount > 0 {
		p.Inventory().Delete(ids.treasureStone, amount)
		p.Inventory().RefreshItems()
	}
}

// resetHunt calls the hunt off in building mode
// (TreasureHunt.Construction.js resetHunt:103-106).
func resetHunt(h *House) {
	treasureMu.Lock()
	_, active := treasureHunts[h]
	building := h != nil && h.BuildingMode
	if active && building {
		delete(treasureHunts, h)
	}
	treasureMu.Unlock()
	if active && building {
		withdrawPrize(h, "treasure", nil)
	}
}

// registerTreasureHunt wires the treasure hunt
// (TreasureHunt.Construction.js attachTreasureHunt:108-111).
func (s *shared) registerTreasureHunt(api *plugins.Api) {
	api.OnObjectInteractionNamed("Treasure Hunt Fairy House", map[string]plugins.ObjectInteractionHandler{"Activate": activateTreasureHunt})
	api.OnItemActionNamed("Treasure stone", map[string]plugins.ItemActionHandler{"Feel": feelTreasureStone}, nil)
}
