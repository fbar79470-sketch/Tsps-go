package sailing

import (
	"fmt"
	"math"

	"osrs-go-server/internal/content/fishing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The clue turtle, an ocean encounter (ClueTurtle.Sailing
// .js): while a player's own boat is moving with them
// aboard, a 120-tick timer (115 with a keg of kraken ink
// stout) counts down; at zero an encounter spawns on a
// 1/6 chance, rising with each failed roll. Only the clue
// turtle exists; the other encounters' share spawns
// nothing. Retrieve from the deck: the player lets go of
// the helm, walks to the deck tile nearest the turtle,
// and the turtle swims in with its bottle.
//
// The treasure-trails producer is absent in Go (§1.6):
// can-receive goes unanswered, and the turtle (unlike
// salvage) refuses only an answered false, so scrolls are
// given. The scroll box after X Marks the Spot waits on
// that producer's clue-item answer.

const (
	clueTurtleNPC       = 15124
	encounterTicks      = 120
	stoutEncounterTicks = 115
	disembarkTicks      = 20
	rollSides           = 6
	turtleLifetime      = 100
	spawnAheadMin       = 22
	spawnAheadMax       = 28
	spawnSideways       = 4
	turtleReach         = 8
	swimSteps           = 3
	turtleXP            = 50
	turtleMinLevel      = 5
	animPickUpAndWave   = 13078
	animDive            = 13552
	msgTurtleRefused    = "You can't take that clue scroll from this turtle."
)

// turtleEncounters are the ocean encounters by their
// share of spawns; only the turtle exists.
var turtleEncounters = []struct {
	key   string
	share float64
}{
	{"strong_winds", 60},
	{"mysterious_glow", 12},
	{"lost_crate", 12},
	{"castaway", 6},
	{"giant_clam", 6},
	{"clue_turtle", 2.5},
	{"ocean_man", 1.2},
	{"lost_casket", 0.1},
}

// turtleTiers are the clue tiers by Sailing level
// (ClueTurtle.Sailing.js TIERS), weights in roll order.
var turtleTiers = []struct {
	level   int
	weights []struct {
		tier   string
		weight int
	}
}{
	{70, []struct {
		tier   string
		weight int
	}{{"easy", 9}, {"medium", 6}, {"hard", 3}, {"elite", 2}}},
	{50, []struct {
		tier   string
		weight int
	}{{"easy", 9}, {"medium", 6}, {"hard", 5}}},
	{30, []struct {
		tier   string
		weight int
	}{{"easy", 8}, {"medium", 12}}},
	{turtleMinLevel, []struct {
		tier   string
		weight int
	}{{"easy", 1}}},
}

// turtleTimer is a player's encounter timer.
type turtleTimer struct {
	ticks    int
	failures int
}

// turtle is a spawned clue turtle.
type turtle struct {
	owner      *game.Player
	expiresAt  int64
	retrieving bool
	walking    *game.Player
}

// rollTurtleTier is the clue tier a turtle has for a
// Sailing level, or "" below level 5
// (ClueTurtle.Sailing.js rollTier).
func rollTurtleTier(level int, random func() float64) string {
	for _, row := range turtleTiers {
		if level < row.level {
			continue
		}
		total := 0
		for _, entry := range row.weights {
			total += entry.weight
		}
		roll := random() * float64(total)
		for _, entry := range row.weights {
			roll -= float64(entry.weight)
			if roll < 0 {
				return entry.tier
			}
		}
		return row.weights[len(row.weights)-1].tier
	}
	return ""
}

// rollEncounter is which encounter a successful roll
// spawns, by share (ClueTurtle.Sailing.js rollEncounter).
func rollEncounter(random func() float64) string {
	total := 0.0
	for _, encounter := range turtleEncounters {
		total += encounter.share
	}
	roll := random() * total
	for _, encounter := range turtleEncounters {
		roll -= encounter.share
		if roll < 0 {
			return encounter.key
		}
	}
	return turtleEncounters[len(turtleEncounters)-1].key
}

// turtleTimerOf is a player's encounter timer, started at
// the interval (ClueTurtle.Sailing.js timerOf).
func (s *shared) turtleTimerOf(p *game.Player, interval int) *turtleTimer {
	timer := s.seaState.turtleTimers[p]
	if timer == nil {
		timer = &turtleTimer{ticks: interval}
		s.seaState.turtleTimers[p] = timer
	}
	return timer
}

// turtleCountDown is one tick of a moving boat's encounter
// timer: true when an encounter spawns; the timer starts
// again either way, a failed roll raising the next one's
// chance (ClueTurtle.Sailing.js countDown).
func turtleCountDown(timer *turtleTimer, interval int, random func() float64) bool {
	timer.ticks = min(timer.ticks, interval) - 1
	if timer.ticks > 0 {
		return false
	}
	timer.ticks = interval
	if random()*rollSides < float64(timer.failures+1) {
		timer.failures = 0
		return true
	}
	timer.failures = min(rollSides-1, timer.failures+1)
	return false
}

// turtleInterval is a boat's encounter interval
// (ClueTurtle.Sailing.js intervalFor).
func turtleInterval(owned *game.OwnedBoat) int {
	if hasKegData(owned, kegDataKrakenInkStout) {
		return stoutEncounterTicks
	}
	return encounterTicks
}

// turtleSpawnTile is a sea tile ahead of the boat's bow
// for an encounter (ClueTurtle.Sailing.js spawnTile).
func (s *shared) turtleSpawnTile(boat *game.Boat) (game.Location, bool) {
	manager := s.boatManager()
	if manager == nil {
		return game.Location{}, false
	}
	radians := float64(boat.Angle) * math.Pi / 1024
	aheadX, aheadY := -math.Sin(radians), -math.Cos(radians)
	for attempt := 0; attempt < 8; attempt++ {
		distance := spawnAheadMin + mathRandFloat64()*(spawnAheadMax-spawnAheadMin)
		sideways := (mathRandFloat64()*2 - 1) * spawnSideways
		x := int(math.Round(float64(boat.TileX()) + aheadX*distance - aheadY*sideways))
		y := int(math.Round(float64(boat.TileY()) + aheadY*distance + aheadX*sideways))
		if manager.IsSailable(x, y, boat.Level) {
			return game.Location{X: x, Y: y, Z: boat.Level}, true
		}
	}
	return game.Location{}, false
}

// spawnTurtle spawns a clue turtle for a player ahead of
// their boat (ClueTurtle.Sailing.js spawnTurtle).
func (s *shared) spawnTurtle(p *game.Player, boat *game.Boat) *game.NPC {
	tile, ok := s.turtleSpawnTile(boat)
	if !ok {
		return nil
	}
	npc := s.api.SpawnNpc(clueTurtleNPC, tile, p)
	if npc == nil {
		return nil
	}
	npc.MovementCoordinator().SetRadius(0)
	s.seaState.turtles[npc] = &turtle{owner: p, expiresAt: s.seaState.turtleTick + turtleLifetime}
	return npc
}

// removeTurtle takes a turtle away
// (ClueTurtle.Sailing.js remove).
func (s *shared) removeTurtle(npc *game.NPC) {
	delete(s.seaState.turtles, npc)
	npc.SetScriptedMovement(false)
	npc.MovementQueue().SetIgnoreClipping(false)
	if npc.IsRegistered() && s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

// turtleTickNow is every moving boat's encounter timer,
// and turtles whose minute is up (ClueTurtle.Sailing.js
// onTick).
func (s *shared) turtleTickNow() {
	s.seaState.turtleTick++
	for npc, t := range s.seaState.turtles {
		if !npc.IsRegistered() {
			delete(s.seaState.turtles, npc)
		} else if !t.retrieving && s.seaState.turtleTick >= t.expiresAt {
			s.removeTurtle(npc)
		}
	}
	manager := s.boatManager()
	core := s.sailingCore()
	if manager == nil || core == nil {
		return
	}
	for _, boat := range manager.All() {
		if boat.Static || boat.MoveMode == game.BoatMoveModeStopped {
			continue
		}
		deck := manager.GetDeck(boat)
		if deck == nil {
			continue
		}
		var owner *game.Player
		for _, player := range deck.GetPlayers() {
			if player.GetIndex() == boat.OwnerPlayerID {
				owner = player
				break
			}
		}
		if owner == nil || core.InstanceAboard(owner) != boat {
			continue
		}
		interval := turtleInterval(core.ActiveBoat(owner))
		if !turtleCountDown(s.turtleTimerOf(owner, interval), interval, mathRandFloat64) {
			continue
		}
		if rollEncounter(mathRandFloat64) != "clue_turtle" {
			continue
		}
		if sailingLevel(owner) < turtleMinLevel {
			continue
		}
		s.spawnTurtle(owner, boat)
	}
}

// turtleLeft gives 20 ticks back on disembark; logging
// out starts the timer over (ClueTurtle.Sailing.js
// onLeft).
func (s *shared) turtleLeft(payload any) {
	event, ok := payload.(game.SailingLeftPayload)
	if !ok || event.Player == nil {
		return
	}
	if event.Reason == game.LeaveLogout {
		delete(s.seaState.turtleTimers, event.Player)
		return
	}
	if event.Reason != game.LeaveDisembark {
		return
	}
	if timer := s.seaState.turtleTimers[event.Player]; timer != nil {
		timer.ticks = min(encounterTicks, timer.ticks+disembarkTicks)
	}
}

// underTheBoat reports whether an NPC lies under the hull
// of the boat the player is aboard
// (ClueTurtle.Sailing.js underTheBoat).
func (s *shared) underTheBoat(p *game.Player, npc *game.NPC) bool {
	manager := s.boatManager()
	if manager == nil {
		return false
	}
	boat := manager.GetBoatAboard(&p.Mobile)
	return boat != nil && s.distanceToBoat(npc, boat) == 0
}

// turtleRoute reaches Retrieve from the deck
// (ClueTurtle.Sailing.js route).
func (s *shared) turtleRoute(event *plugins.NpcRouteEvent) {
	if event.NPC == nil || event.NPC.ContentID() != clueTurtleNPC || s.seaState.turtles[event.NPC] == nil {
		return
	}
	event.Range = turtleReach
	event.IgnoreProjectileClip = true
}

// retrieveTurtle is a turtle's Retrieve
// (ClueTurtle.Sailing.js retrieve).
func (s *shared) retrieveTurtle(event *plugins.NpcInteractionEvent) bool {
	p, npc := event.Player, event.NPC
	t := s.seaState.turtles[npc]
	if npc == nil || npc.ContentID() != clueTurtleNPC || t == nil {
		return false
	}
	if t.retrieving || t.walking == p {
		return true
	}
	manager := s.boatManager()
	if manager == nil || manager.GetBoatAboard(&p.Mobile) == nil {
		return true
	}
	s.leaveHelm(p)
	s.walkThenRetrieve(p, npc, t)
	return true
}

// walkThenRetrieve walks the player to the deck tile
// nearest the turtle, then takes the bottle
// (ClueTurtle.Sailing.js walkThenRetrieve).
func (s *shared) walkThenRetrieve(p *game.Player, npc *game.NPC, t *turtle) {
	manager := s.boatManager()
	if manager == nil {
		return
	}
	tile, ok := manager.DeckTileToward(&p.Mobile, npc.Location(), npc.Size())
	if !ok {
		s.arriveTurtle(p, npc, t)
		return
	}
	start := p.Location()
	t.walking = p
	p.MovementQueue().Reset(true)
	p.MovementQueue().RequestWalk(tile, nil)
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(1, func(cycle int64) bool {
		if s.seaState.turtles[npc] == nil || manager.GetBoatAboard(&p.Mobile) == nil {
			if t.walking == p {
				t.walking = nil
			}
			return true
		}
		if p.MovementQueue().IsMoving() || p.MovementQueue().Size() > 0 {
			return false
		}
		if t.walking == p {
			t.walking = nil
		}
		at := p.Location()
		// Walking elsewhere (a click on the deck) drops it.
		if (at.X == tile.X && at.Y == tile.Y) || (at.X == start.X && at.Y == start.Y) {
			s.arriveTurtle(p, npc, t)
		}
		return true
	}))
}

// arriveTurtle takes the bottle once the player stands at
// the turtle (ClueTurtle.Sailing.js arrive).
func (s *shared) arriveTurtle(p *game.Player, npc *game.NPC, t *turtle) {
	if s.seaState.turtles[npc] != t || t.retrieving {
		return
	}
	at := npc.Location()
	p.SetPositionToFace(&at)
	if s.underTheBoat(p, npc) {
		p.SendMessage(msgUnderBoat)
		return
	}
	tier := rollTurtleTier(sailingLevel(p), mathRandFloat64)
	refused := tier == ""
	if tier != "" {
		request := &fishing.CanReceiveClueRequest{Player: p, Tier: tier}
		s.emitEvent("treasure-trails:can-receive", request)
		// The turtle refuses only an answered false (the
		// treasure-trails producer is absent in Go, so an
		// unanswered query still gives the scroll).
		if request.Allowed != nil && !*request.Allowed {
			refused = true
		}
	}
	if t.owner != p {
		refused = true
	}
	if refused {
		if tier != "" {
			s.emitEvent("treasure-trails:missed-clue", fishing.MissedClueEvent{Player: p, Tier: tier})
		}
		p.SendMessage(msgTurtleRefused)
		return
	}
	t.retrieving = true
	npc.SetScriptedMovement(true)
	npc.MovementQueue().SetIgnoreClipping(true)
	for stroke := 1; stroke <= swimSteps; stroke++ {
		last := stroke == swimSteps
		s.seaLater(stroke, func() {
			if s.seaState.turtles[npc] != t {
				return
			}
			if manager := s.boatManager(); manager != nil {
				towards := manager.RootLocation(&p.Mobile)
				s.creatureStep(npc, towards.X, towards.Y, false)
			}
			if !last {
				return
			}
			at := npc.Location()
			p.SetPositionToFace(&at)
			p.PerformAnimation(animPickUpAndWave, 0)
			npc.PerformAnimation(animDive, 0)
		})
	}
	s.seaLater(swimSteps+1, func() { s.turtleReward(p, tier) })
	s.seaLater(swimSteps+2, func() { s.removeTurtle(npc) })
}

// turtleReward gives the bottle's clue: a scroll box once
// X Marks the Spot is done (ClueTurtle.Sailing.js reward).
func (s *shared) turtleReward(p *game.Player, tier string) {
	itemID := s.clueItem(p, tier)
	forceAdd(p, itemID, 1)
	grantSailingXP(p, turtleXP)
	article := "a"
	if tier == "easy" || tier == "elite" {
		article = "an"
	}
	text := fmt.Sprintf("You find a bottle attached to the turtle. It has %s %s clue scroll inside! You take the bottle and the turtle dives away. You give it a wave goodbye!", article, tier)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text)))
}

// clueturtleCommand is ::clueturtle: a clue turtle ahead
// of the boat you're aboard (ClueTurtle.Sailing.js
// command).
func (s *shared) clueturtleCommand(event *game.CommandEvent) bool {
	p := event.Player
	var boat *game.Boat
	if core := s.sailingCore(); core != nil {
		boat = core.InstanceAboard(p)
	}
	if boat == nil {
		if manager := s.boatManager(); manager != nil {
			boat = manager.GetBoatAboard(&p.Mobile)
		}
	}
	if boat == nil {
		p.SendMessage("Board a boat first.")
		return true
	}
	if s.spawnTurtle(p, boat) == nil {
		p.SendMessage("No open water ahead.")
	}
	return true
}

// startTurtleTicking starts the encounter timers and
// turtle lifetimes (ClueTurtle.Sailing.js startTicking).
func (s *shared) startTurtleTicking() {
	if s.seaState.turtleStarted {
		return
	}
	s.seaState.turtleStarted = true
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(cycle int64) bool {
			s.turtleTickNow()
			return false
		}))
	}
}

// registerClueTurtle wires ClueTurtle.Sailing.js register.
func (s *shared) registerClueTurtle() {
	if s.seaState.turtleTimers == nil {
		s.seaState.turtleTimers = map[*game.Player]*turtleTimer{}
		s.seaState.turtles = map[*game.NPC]*turtle{}
	}
	s.api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		s.startTurtleTicking()
	})
	s.api.OnNpcRoute(s.turtleRoute)
	s.api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Retrieve": s.retrieveTurtle,
	})
	s.api.OnCustomEvent("sailing:left", s.turtleLeft)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(s.seaState.turtleTimers, event.Player)
		}
	})
	s.api.RegisterCommand("clueturtle", s.clueturtleCommand, game.RightsDeveloper, "Spawn a clue turtle ahead of your boat")
}
