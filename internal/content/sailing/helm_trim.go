package sailing

// Gusts of wind and trimming the sails (Trim.Helm.js):
// while the sails are set a gust comes when the boat's
// gust timer runs out; Trim within 14 ticks catches it
// for a burst of speed and the sails' tier in XP; left
// alone the gust dies down. A crewmate at the helm trims
// each gust 3 ticks in.

import (
	"math"

	"osrs-go-server/internal/game"
)

const (
	gustTicks          = 14 // Trim.Helm.js:41
	firstGustDelay     = 49
	gustDelayAfterLull = 49
	gustDelayAfterTrim = 50
	trimLoopTicks      = 4
	defaultBoostTicks  = 20
	soundGust          = 10839
	soundRelease       = 10841
	soundCrewTrim      = 10841
	soundCrewTrimArea  = 10807
	crewTrimAreaRange  = 5
	crewTrimTicks      = 3
	storedTrimXPShare  = 0.75
	// Trim.Helm.js:42-61.

	gustMessage = "You feel a gust of wind."
	trimMessage = "You trim the sails, catching the wind for a burst of speed!"
	lullMessage = "The wind dies down and your sails with it."
	// Trim.Helm.js:63-65.
)

var (
	soundsTrim  = []int{10842, 10841} // Trim.Helm.js:48
	soundsStore = []int{10842, 10895} // Trim.Helm.js:50
)

// windState is one boat's wind: its clock (ticks since it
// was first set sailing) and the wind's state
// (Trim.Helm.js:67-68). gustEnds and boostEnds are -1
// while unset.
type windState struct {
	clock       int
	nextGust    int
	gustStarted int
	gustEnds    int
	boostEnds   int
	trimmedAt   int
	released    bool
}

func sailsUp(boat *game.Boat) bool {
	return boat.MoveMode == game.BoatMoveModeFull || boat.MoveMode == game.BoatMoveModeHalf
}

// boatSailState is the sails' state for the boat's move
// mode (Trim.Helm.js:74-78).
func boatSailState(boat *game.Boat) string {
	if boat.MoveMode == game.BoatMoveModeFull {
		return "full"
	}
	if boat.MoveMode == game.BoatMoveModeHalf {
		return "half"
	}
	return "down"
}

// helmOperator is who works the helm: the player at it,
// or a crewmate holding it for the captain. The player
// gets the messages and sends the boat's packets; the
// actor plays the helm's animations (Trim.Helm.js:84-92).
func (s *shared) helmOperator(boat *game.Boat) (player *game.Player, actor *game.Mobile, crew bool, ok bool) {
	if boat == nil {
		return nil, nil, false, false
	}
	if boat.HelmPlayerID != nil {
		for _, candidate := range s.players() {
			if candidate != nil && candidate.GetIndex() == *boat.HelmPlayerID && candidate.IsRegistered() {
				return candidate, &candidate.Mobile, false, true
			}
		}
	}
	if boat.HelmCrew == nil || !boat.HelmCrew.IsRegistered() {
		return nil, nil, false, false
	}
	core := s.sailingCore()
	if core == nil {
		return nil, nil, false, false
	}
	owner := core.OwnerOf(boat)
	if owner == nil || !owner.IsRegistered() {
		return nil, nil, false, false
	}
	return owner, boat.HelmCrew, true, true
}

// trimXP is a trim's XP: the built sails' tier, or none
// on a boat not the player's own (Trim.Helm.js:95-99).
func (s *shared) trimXP(p *game.Player, boat *game.Boat) float64 {
	core := s.sailingCore()
	if core == nil || !s.ready() || core.InstanceAboard(p) != boat {
		return 0
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		return 0
	}
	tier := tierOf(owned, "sails")
	if tier < 0 || tier >= len(s.tables.PartsXP.TrimXP) {
		return 0
	}
	return s.tables.PartsXP.TrimXP[tier]
}

// sendGraphic plays a graphic on a world tile for one
// player (PacketSender.sendGraphic).
func sendGraphic(p *game.Player, graphicID int, tile game.Location) {
	if p == nil || graphicID <= 0 {
		return
	}
	if w, ok := p.Session.(game.GlobalGraphicSender); ok {
		w.SendGraphic(graphicID, 0, 0, tile.X, tile.Y, tile.Z)
	}
}

// windOnSails plays a graphic on the sail cloth's tiles,
// for the player and everyone who sees them
// (Trim.Helm.js:102-110).
func (s *shared) windOnSails(p *game.Player, boat *game.Boat, graphicID int) {
	if p == nil || boat == nil || graphicID <= 0 {
		return
	}
	for _, loc := range s.deckLocRows(boat) {
		if !isSailClothLoc(loc) {
			continue
		}
		tile := game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: loc.Level}
		for _, viewer := range mutualViewers(p) {
			sendGraphic(viewer, graphicID, tile)
		}
	}
}

// canTrim reports whether a gust is waiting to be caught
// (Trim.Helm.js:113-116).
func (s *shared) canTrim(boat *game.Boat) bool {
	wind := s.helm().winds[boat]
	return wind != nil && wind.gustEnds >= 0 && sailsUp(boat)
}

// isTrimmed reports whether the sails are trimmed: the
// helm plays the trim's loop instead of its own
// (Trim.Helm.js:285-288).
func (s *shared) isTrimmed(boat *game.Boat) bool {
	wind := s.helm().winds[boat]
	return wind != nil && wind.boostEnds >= 0
}

func (s *shared) startGust(p *game.Player, boat *game.Boat, wind *windState) {
	wind.gustStarted = wind.clock
	wind.gustEnds = wind.clock + gustTicks
	p.SendMessage(gustMessage)
	s.setSailClothOps(p, boat, true, true)
	s.animateSails(p, boat, boatSailState(boat), boatSailState(boat), true)
	if anims, ok := s.boatAnims(boat); ok {
		s.windOnSails(p, boat, anims.Trim.Gust)
	}
	playSound(p, soundGust, 0)
	s.emitEvent("sailing:gust", map[string]any{"player": p, "boat": boat})
}

// lull is the wind dying down: after an untrimmed gust,
// or at the end of a trim's boost (Trim.Helm.js:130-146).
func (s *shared) lull(p *game.Player, actor *game.Mobile, boat *game.Boat, wind *windState) {
	trimmed := wind.boostEnds >= 0
	wind.gustEnds = -1
	wind.boostEnds = -1
	boat.BoostSpeed = nil
	if !trimmed {
		wind.nextGust = wind.clock + gustDelayAfterLull
	}
	p.SendMessage(lullMessage)
	s.emitEvent("sailing:lull", map[string]any{"player": p, "boat": boat, "trimmed": trimmed})
	if trimmed && !wind.released {
		if anims, ok := s.boatAnims(boat); ok {
			if actor != nil && anims.Trim.Player.End != 0 {
				actor.PerformAnimation(anims.Trim.Player.End, 0)
			}
			if anims.Trim.Helm.End != 0 {
				s.animateDeckLocs(p, boat, isHelmLoc, anims.Trim.Helm.End)
			}
		}
	}
	set := boat.MoveMode != game.BoatMoveModeStopped
	s.setSailClothOps(p, boat, set, false)
	if set {
		s.animateSails(p, boat, boatSailState(boat), boatSailState(boat), false)
	}
}

// boostDuration is the sails' boost duration, or the
// shortest boost for a hull without stats
// (Trim.Helm.js:161, 212).
func (s *shared) boostDuration(boat *game.Boat) int {
	if manager := s.boatManager(); manager != nil {
		if spec, ok := manager.GetSpec(boat); ok && spec.Stats.SpeedBoostDuration != nil {
			return *spec.Stats.SpeedBoostDuration
		}
	}
	return defaultBoostTicks
}

// playTrimAnims plays the trim's animations on the actor
// and the helm loc.
func (s *shared) playTrimAnims(p *game.Player, boat *game.Boat, actor *game.Mobile) {
	anims, ok := s.boatAnims(boat)
	if !ok {
		return
	}
	if actor != nil && anims.Trim.Player.Trim != 0 {
		actor.PerformAnimation(anims.Trim.Player.Trim, 0)
	}
	if anims.Trim.Helm.Trim != 0 {
		s.animateDeckLocs(p, boat, isHelmLoc, anims.Trim.Helm.Trim)
	}
}

// payTrimXP pays a trim's XP: a crewmate's trim goes
// through sailing:crew-trim for the captain's share.
func (s *shared) payTrimXP(p *game.Player, boat *game.Boat, actor *game.Mobile, crew bool, xp float64) {
	if crew {
		var npc *game.NPC
		if actor != nil {
			npc = actor.AsNPC()
		}
		s.emitEvent("sailing:crew-trim", crewTrimEvent{Player: p, NPC: npc, XP: xp})
		return
	}
	if xp > 0 {
		grantSailingXP(p, xp)
	}
}

// trimSails catches the waiting gust for whoever is at
// the helm; it returns false when there is no gust to
// catch (Trim.Helm.js:154-191).
func (s *shared) trimSails(p *game.Player, boat *game.Boat, actor *game.Mobile, crew bool) bool {
	wind := s.helm().winds[boat]
	if wind == nil || !s.canTrim(boat) {
		return false
	}
	if actor == nil {
		actor = &p.Mobile
	}
	// A wind or gale catcher switched on, with room,
	// keeps the gust as a wind mote instead.
	if s.storeFromTrim(p, boat, actor, crew) {
		s.storedTrim(p, boat, wind, actor, crew)
		return true
	}
	wind.gustEnds = -1
	wind.trimmedAt = wind.clock
	wind.boostEnds = wind.clock + s.boostDuration(boat)
	wind.nextGust = wind.clock + gustDelayAfterTrim
	wind.released = false
	// A trim adds a half-tile step to the sails, never
	// past the cap and a step.
	burst := game.BurstStep
	boat.BoostSpeed = &burst
	if !crew {
		spam(p, trimMessage)
	}
	s.emitEvent("sailing:trimmed", map[string]any{"player": p, "boat": boat, "crew": crew})
	s.playTrimAnims(p, boat, actor)
	s.setSailClothOps(p, boat, true, false)
	s.animateSails(p, boat, boatSailState(boat), boatSailState(boat), true)
	if anims, ok := s.boatAnims(boat); ok {
		s.windOnSails(p, boat, anims.Trim.Boost)
	}
	sounds := soundsTrim
	if crew {
		sounds = []int{soundCrewTrim}
	}
	for _, sound := range sounds {
		playSound(p, sound, 0)
	}
	if crew {
		for _, loc := range s.deckLocRows(boat) {
			if !isSailClothLoc(loc) {
				continue
			}
			game.PlayAreaSound(game.PlayAreaSoundOptions{
				SoundID: soundCrewTrimArea,
				X:       boat.DeckBaseX() + loc.X,
				Y:       boat.DeckBaseY() + loc.Y,
				Level:   loc.Level,
				Loops:   1,
				Radius:  crewTrimAreaRange,
				Source:  p,
			})
		}
	}
	s.payTrimXP(p, boat, actor, crew, s.trimXP(p, boat))
	return true
}

// storedTrim is a trim whose gust went into the wind
// catcher: the trim's animations and the gust's wind, no
// burst of speed (Trim.Helm.js:197-214).
func (s *shared) storedTrim(p *game.Player, boat *game.Boat, wind *windState, actor *game.Mobile, crew bool) {
	wind.gustEnds = -1
	wind.nextGust = wind.clock + gustDelayAfterTrim
	s.playTrimAnims(p, boat, actor)
	s.setSailClothOps(p, boat, true, false)
	s.animateSails(p, boat, boatSailState(boat), boatSailState(boat), true)
	if anims, ok := s.boatAnims(boat); ok {
		s.windOnSails(p, boat, anims.Trim.Gust)
	}
	for _, sound := range soundsStore {
		playSound(p, sound, 0)
	}
	xp := math.Round(s.trimXP(p, boat) * storedTrimXPShare)
	s.payTrimXP(p, boat, actor, crew, xp)
}

// releaseBurst is a wind mote released from the catcher:
// the same burst of speed as a trim, started over if one
// is up (Trim.Helm.js:220-234).
func (s *shared) releaseBurst(p *game.Player, boat *game.Boat) {
	wind := s.windFor(boat)
	wind.gustEnds = -1
	wind.released = true
	wind.trimmedAt = wind.clock
	wind.boostEnds = wind.clock + s.boostDuration(boat)
	wind.nextGust = wind.clock + gustDelayAfterLull
	burst := game.BurstStep
	boat.BoostSpeed = &burst
	s.setSailClothOps(p, boat, true, false)
	s.animateSails(p, boat, boatSailState(boat), boatSailState(boat), true)
	if anims, ok := s.boatAnims(boat); ok {
		s.windOnSails(p, boat, anims.Trim.Boost)
	}
	playSound(p, soundRelease, 0)
}

// tickWind advances one boat's wind a tick
// (Trim.Helm.js:236-272).
func (s *shared) tickWind(boat *game.Boat, wind *windState) {
	wind.clock++
	player, actor, crew, ok := s.helmOperator(boat)
	if !ok {
		// Nobody at the helm: the wind just passes.
		if wind.gustEnds >= 0 && wind.clock >= wind.gustEnds {
			wind.gustEnds = -1
			wind.nextGust = wind.clock + gustDelayAfterLull
		}
		if wind.boostEnds >= 0 && wind.clock >= wind.boostEnds {
			wind.boostEnds = -1
			boat.BoostSpeed = nil
		}
		return
	}
	anims, hasAnims := s.boatAnims(boat)
	if wind.boostEnds >= 0 {
		if wind.clock >= wind.boostEnds {
			s.lull(player, actor, boat, wind)
			return
		}
		if hasAnims {
			// The wind shows on set sails only.
			if sailsUp(boat) {
				s.windOnSails(player, boat, anims.Trim.Boost)
			}
			if !wind.released && (wind.clock-wind.trimmedAt)%trimLoopTicks == 0 {
				if actor != nil && anims.Trim.Player.Loop != 0 {
					actor.PerformAnimation(anims.Trim.Player.Loop, 0)
				}
				if anims.Trim.Helm.Loop != 0 {
					s.animateDeckLocs(player, boat, isHelmLoc, anims.Trim.Helm.Loop)
				}
			}
		}
		return
	}
	if wind.gustEnds >= 0 {
		if wind.clock >= wind.gustEnds {
			s.lull(player, actor, boat, wind)
			return
		}
		if crew && wind.clock-wind.gustStarted == crewTrimTicks {
			s.trimSails(player, boat, actor, true)
			return
		}
		if hasAnims && sailsUp(boat) {
			s.windOnSails(player, boat, anims.Trim.Gust)
		}
		return
	}
	if sailsUp(boat) && wind.clock >= wind.nextGust {
		s.startGust(player, boat, wind)
	}
}

// windFor sets the boat's wind going the first time its
// sails are set; it runs as long as the boat
// (Trim.Helm.js:275-291).
func (s *shared) windFor(boat *game.Boat) *windState {
	state := s.helm()
	if wind := state.winds[boat]; wind != nil {
		return wind
	}
	wind := &windState{nextGust: firstGustDelay, gustEnds: -1, boostEnds: -1}
	state.winds[boat] = wind
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(1, func(cycle int64) bool {
			manager := s.boatManager()
			if manager == nil {
				return true
			}
			if _, ok := manager.GetSpec(boat); !ok {
				delete(s.helm().winds, boat)
				return true
			}
			s.tickWind(boat, wind)
			return false
		}))
	}
	return wind
}
