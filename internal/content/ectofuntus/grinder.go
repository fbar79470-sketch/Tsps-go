// The bone grinder upstairs in the Ectofuntus
// (Grinder.Ectofuntus.js): bones go into the loader's
// hopper, the handle grinds them into the bin, and a pot
// takes them out as bonemeal. Using bones on the loader
// runs the whole round and starts the next bone after each
// pot, until bones or pots run out or the player walks
// off. The hopper and bin keep their bones between visits
// (ahoy_grinder_status).
//
// As captured upstream (rsprox recordings 376, 377, rev
// 231), each part from the player's tile south of it, the
// first use two ticks after the player arrives: load
// (ahoy_bone_dump + synth 1133, both delay 5), three ticks
// later the step west, two after that the wind
// (ahoy_bone_grind + 1131, delay 10), the pour three ticks
// after the wind, three more to the step west, two after
// that the fill (ahoy_fillbucket_bonedust + 1136, delay
// 5), five ticks later the run back to the loader and the
// next load two after that.
//
// The named "Bone grinder" registration covers the silver
// grinder (ahoy_grinder, 16650) by name+action too, as
// TS's does: Wind/Status there run this round (its Empty
// option falls through — TS registers Empty only on
// "Bin"). Herblore's silver-on-grinder claim
// (GuthixBalance) is disjoint: silver is not a grindable
// bone, and bones on the silver grinder claim nothing
// here (only the Loader starts a round), so the two fall
// through to each other both ways.
package ectofuntus

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// grinderLevel is the grinder floor (Grinder LEVEL).
	grinderLevel = 1
	// loadSound / windSound / fillSound are the stage
	// synths (Grinder LOAD_SOUND / WIND_SOUND /
	// FILL_SOUND).
	loadSound = 1133
	windSound = 1131
	fillSound = 1136
	// pourTicks is the wind-to-pour delay (POUR_TICKS).
	pourTicks = 3
	// firstUseTicks is the arrival-to-use delay of each
	// part, and of the Status/Empty answers
	// (FIRST_USE_TICKS).
	firstUseTicks = 2
	// loadDelay / windDelay / fillDelay are the
	// client-side delays the seq and synth of each part
	// carry (LOAD_DELAY / WIND_DELAY / FILL_DELAY).
	loadDelay = 5
	windDelay = 10
	fillDelay = 5
)

// grinderTiles are where the player stands for each part,
// all facing north (Grinder TILES).
var grinderTiles = map[string]game.Location{
	"load": {X: 3660, Y: 3524, Z: grinderLevel},
	"wind": {X: 3659, Y: 3524, Z: grinderLevel},
	"fill": {X: 3658, Y: 3524, Z: grinderLevel},
}

// grinderStages is each part's next part and the ticks
// until the player steps to it and uses it (Grinder
// STAGES).
var grinderStages = map[string]struct {
	next string
	walk int
	use  int
}{
	"load": {next: "wind", walk: 3, use: 5},
	"wind": {next: "fill", walk: 6, use: 8},
	"fill": {next: "load", walk: 5, use: 7},
}

// registerGrinder wires the grinder hooks
// (Grinder.Ectofuntus.js attachGrinder).
func (e *ectofuntus) registerGrinder(api *plugins.Api) {
	noted := false
	api.OnItemOnObject(e.useOnLoader, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteractionNamed("Bone grinder", map[string]plugins.ObjectInteractionHandler{
		"Wind":   e.windHandle,
		"Status": e.grinderStatusClick,
	})
	api.OnObjectInteractionNamed("Bin", map[string]plugins.ObjectInteractionHandler{
		"Empty": e.emptyBinClick,
	})
	api.OnItemOnObjectNamed("Pot", "Bin", e.emptyBinUse, nil)
}

// faceNorth turns the player to the part north of its
// stage tile (Grinder faceNorth).
func faceNorth(player *game.Player, stage string) {
	tile := grinderTiles[stage]
	player.SetPositionToFace(&game.Location{X: tile.X, Y: tile.Y + 1, Z: grinderLevel})
}

// nextBone is the bone the hopper takes next: preferred if
// carried, else the first carried bone that grinds
// (Grinder nextBone). 0 when none.
func (e *ectofuntus) nextBone(player *game.Player, preferred int, hasPreferred bool) int {
	inv := player.Inventory()
	if inv == nil {
		return 0
	}
	if hasPreferred && inv.Contains(preferred) && e.tables.BonemealFor(preferred) != 0 {
		return preferred
	}
	for _, item := range inv.Items() {
		if item.IsValid() && item.Amount() > 0 && e.tables.BonemealFor(item.ID()) != 0 {
			return item.ID()
		}
	}
	return 0
}

// loadBone is the load stage (Grinder load): false ends
// the round.
func (e *ectofuntus) loadBone(s *session) bool {
	player := s.player
	if e.grinderStatus(player) == GrinderBin {
		player.SendMessage("You need to empty the grinder's bin before you put more bones in it.")
		return false
	}
	boneID := e.nextBone(player, s.bone, s.hasBone)
	if boneID == 0 {
		return false
	}
	s.bone, s.hasBone = boneID, true
	player.Inventory().DeleteNumber(boneID, 1)
	faceNorth(player, "load")
	e.animate(player, e.tables.SeqBoneDump, loadDelay)
	e.sound(player, loadSound, loadDelay)
	e.spam(player, fmt.Sprintf("You put some %s in the grinder's hopper.", boneName(player, boneID)))
	e.setGrinder(player, GrinderHopper, boneID)
	return true
}

// windGrinder is the wind stage (Grinder wind): the
// handle turns even when the grinder is empty; the pour
// is scheduled only over a loaded hopper.
func (e *ectofuntus) windGrinder(s *session, tick int) bool {
	player := s.player
	faceNorth(player, "wind")
	e.animate(player, e.tables.SeqBoneGrind, windDelay)
	e.sound(player, windSound, windDelay)
	e.spam(player, "You wind the grinder handle.")
	if e.grinderStatus(player) != GrinderHopper {
		return false
	}
	s.pourAt = tick + pourTicks
	return true
}

// pourCrushed is the pour (Grinder pour).
func (e *ectofuntus) pourCrushed(player *game.Player) {
	boneID := e.grinderBone(player)
	e.spam(player, fmt.Sprintf("Some crushed %s pour into the bin.", boneName(player, boneID)))
	e.setGrinder(player, GrinderBin, boneID)
}

// fillPot is the fill stage (Grinder fill): the pot is
// deleted and the bonemeal added (not swapped in place);
// false ends the round — with no pot, the crushed bones
// stay in the bin. The round continues only while another
// grindable bone is carried.
func (e *ectofuntus) fillPot(s *session) bool {
	player := s.player
	if e.grinderStatus(player) != GrinderBin {
		return false
	}
	boneID := e.grinderBone(player)
	inv := player.Inventory()
	if inv == nil || !inv.Contains(PotID) {
		player.SendMessage(fmt.Sprintf("You need an empty pot to put the crushed %s into.", boneName(player, boneID)))
		return false
	}
	faceNorth(player, "fill")
	inv.DeleteNumber(PotID, 1)
	inv.Adds(e.tables.BonemealFor(boneID), 1)
	e.animate(player, e.tables.SeqFillBonedust, fillDelay)
	e.sound(player, fillSound, fillDelay)
	e.spam(player, fmt.Sprintf("You fill a pot with crushed %s.", boneName(player, boneID)))
	e.setGrinder(player, GrinderEmpty, 0)
	if !s.hasBone {
		s.bone, s.hasBone = boneID, true
	}
	return e.nextBone(player, s.bone, s.hasBone) != 0
}

// walkToStage steps the player to a stage tile (Grinder
// walkTo): already there, nothing is queued. The session
// records the tile as its own destination so the step
// does not read as a foreign walk; already standing on
// it, any stale route is dropped so its old destination
// does not read as one either (TS's queue drains as the
// player steps; a route that never drained — a frozen
// player — still leaves the round running there).
func (e *ectofuntus) walkToStage(s *session, stage string) {
	tile := grinderTiles[stage]
	s.expectedDest = tile
	player := s.player
	queue := player.MovementQueue()
	if player.Location().Equals(tile) {
		if queue != nil {
			queue.Reset(true)
		}
		return
	}
	if queue != nil {
		queue.RequestWalk(tile, nil)
	}
}

// grind starts a round from stage, using it two ticks
// after the click (Grinder grind). bone is the preferred
// bone (hasBone false for none).
func (e *ectofuntus) grind(player *game.Player, stage string, bone int, hasBone bool) {
	faceNorth(player, stage)
	e.startSession(&session{
		player:       player,
		kind:         sessionGrinder,
		expectedDest: grinderTiles[stage],
		stage:        stage,
		bone:         bone,
		hasBone:      hasBone,
		useAt:        firstUseTicks,
		walkAt:       -1,
		pourAt:       -1,
	})
}

// stepGrinder advances a round one tick (the Grinder
// grind step closure).
func (e *ectofuntus) stepGrinder(s *session, tick int) {
	if tick == s.pourAt {
		e.pourCrushed(s.player)
	}
	if tick == s.walkAt {
		e.walkToStage(s, s.stage)
	}
	if tick != s.useAt {
		return
	}
	current := grinderStages[s.stage]
	var ok bool
	switch s.stage {
	case "load":
		ok = e.loadBone(s)
	case "wind":
		ok = e.windGrinder(s, tick)
	case "fill":
		ok = e.fillPot(s)
	}
	if !ok {
		// The round ends, unless a pour is still pending
		// (Grinder: return round.pourAt > tick).
		if s.pourAt <= tick {
			e.stopSession(s)
		}
		return
	}
	s.stage = current.next
	s.walkAt = tick + current.walk
	s.useAt = tick + current.use
}

// useOnLoader handles bones used on the Loader (Grinder
// useOnLoader): only the Loader loc and a grindable bone
// claim the use; a loaded hopper winds instead of
// loading.
func (e *ectofuntus) useOnLoader(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || e.tables == nil {
		return
	}
	if event.ObjectID != e.tables.LocLoader || e.tables.BonemealFor(event.ItemID) == 0 {
		return
	}
	event.Handled = true
	if e.grinderStatus(event.Player) == GrinderHopper {
		e.grind(event.Player, "wind", 0, false)
	} else {
		e.grind(event.Player, "load", event.ItemID, true)
	}
}

// windHandle is the Bone grinder Wind option (Grinder
// windHandle).
func (e *ectofuntus) windHandle(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	e.grind(event.Player, "wind", 0, false)
	return true
}

// answer starts a Status/Empty reply two ticks later
// (Grinder answer), cancellable like the round.
func (e *ectofuntus) answer(player *game.Player, respond func()) {
	e.startSession(&session{
		player:       player,
		kind:         sessionAnswer,
		expectedDest: player.Location(),
		respond:      respond,
	})
}

// grinderStatusClick is the Bone grinder Status option
// (Grinder status).
func (e *ectofuntus) grinderStatusClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	player := event.Player
	e.answer(player, func() { e.statusMessage(player) })
	return true
}

// statusMessage answers a Status click (Grinder
// statusMessage), reading the state at answer time.
func (e *ectofuntus) statusMessage(player *game.Player) {
	boneID := e.grinderBone(player)
	switch e.grinderStatus(player) {
	case GrinderHopper:
		player.SendMessage(fmt.Sprintf("There are some %s in the hopper.", boneName(player, boneID)))
	case GrinderBin:
		player.SendMessage(fmt.Sprintf("There are some crushed %s in the bin.", boneName(player, boneID)))
	default:
		player.SendMessage("The grinder is empty.")
	}
}

// emptyBin is the Bin Empty behaviour (Grinder emptyBin):
// only the Bin loc (ahoy_grinder_chute) answers; other
// "Bin" locs fall through.
func (e *ectofuntus) emptyBin(player *game.Player, objectID int) bool {
	if objectID != e.tables.LocBin {
		return false
	}
	boneID := e.grinderBone(player)
	switch e.grinderStatus(player) {
	case GrinderHopper:
		// The bone is captured at click time (Grinder
		// emptyBin reads it before the switch).
		e.answer(player, func() {
			player.SendMessage(fmt.Sprintf("You need to wind the handle to grind the %s.", boneName(player, boneID)))
		})
	case GrinderBin:
		e.grind(player, "fill", 0, false)
	default:
		e.answer(player, func() {
			player.SendMessage("The grinder is already empty.")
		})
	}
	return true
}

// emptyBinClick is the Bin Empty option.
func (e *ectofuntus) emptyBinClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	return e.emptyBin(event.Player, event.ObjectID)
}

// emptyBinUse is a Pot used on the Bin (Grinder
// onItemOnObject "Pot" "Bin").
func (e *ectofuntus) emptyBinUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	return e.emptyBin(event.Player, event.ObjectID)
}
