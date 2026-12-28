// The crashed star itself (Star.ShootingStars.js):
// landing, its layers and its end. The star is one loc per
// size with an invisible headbar NPC on its south-west
// tile whose headbar shows the layer left. While anyone
// mines it a layer drops 1% every 7 ticks; at 100% the loc
// becomes the next size down, and after size 1 the star
// disintegrates, the loc going two ticks later. The
// landing loc stands for LandingTicks before the star
// appears.
package shootingstars

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// starState is the world's star (Star.land's star object).
// While it lands landingTicks counts down on the landing
// loc; after that object is the crashed star of size and
// percent is the current layer's progress.
type starState struct {
	siteIndex    int
	site         Site
	x, y, z      int
	size         int
	percent      int
	percentTicks int
	landingTicks int
	landedAt     int64 // unix ms (TS landedAt: Date.now())
	landedTick   int64
	discoveredBy string
	discovered   bool
	object       plugins.GameObject
	headbarNPC   *game.NPC
	headbarFill  int
	headbarSet   bool // headbarFill holds a sent fill (TS headbarFill !== null)
	pokedTick    int64
	gone         bool
	despawnTicks int
}

// sizeEntry is the size row for size, or nil
// (Common.sizeEntry).
func sizeEntry(size int) *SizeRow {
	for i := range sizeRows {
		if sizeRows[i].Size == size {
			return &sizeRows[i]
		}
	}
	return nil
}

// placeLoc registers locID as the star's object, replacing
// the standing one (Star.placeLoc): a type-10 loc on the
// star's tile.
func (s *stars) placeLoc(star *starState, locID int) {
	om := s.objectManager()
	if star.object != nil && om != nil {
		om.Deregister(star.object, true)
	}
	object := game.NewGameObject(locID, game.Location{X: star.x, Y: star.y, Z: star.z}, 10, 0, nil)
	star.object = object
	if om != nil {
		om.Register(object, true)
	}
}

// removeLoc takes the star's object out of the world
// (Star.removeLoc).
func (s *stars) removeLoc(star *starState) {
	if star.object != nil {
		if om := s.objectManager(); om != nil {
			om.Deregister(star.object, true)
		}
	}
	star.object = nil
}

// headbarFill is the headbar's fill at percent mined
// (Star.headbarFill): the bar loses one pixel per 2%.
func headbarFill(percent int) int {
	fill := HeadbarWidth - (percent*HeadbarWidth+99)/100
	if fill < 0 {
		return 0
	}
	return fill
}

// showHeadbar sends the layer bar (Star.showHeadbar). Go's
// NPC sync carries no headbar state yet (residual (a) in
// the package doc), so the fill is tracked but no bar is
// sent; the NPC itself stands on the tile.
func (s *stars) showHeadbar(star *starState) {
	fill := headbarFill(star.percent)
	if star.headbarNPC == nil || (star.headbarSet && fill == star.headbarFill) {
		return
	}
	star.headbarFill = fill
	star.headbarSet = true
}

// spawnHeadbarNPC puts the invisible headbar NPC on the
// star's tile (Star.spawnHeadbarNpc).
func (s *stars) spawnHeadbarNPC(star *starState) {
	if s.api == nil || !s.tablesOK() {
		return
	}
	npc := s.api.SpawnNpc(s.tables.HeadbarNPC, game.Location{X: star.x, Y: star.y, Z: star.z}, nil)
	star.headbarNPC = npc
	if npc != nil {
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
	star.headbarSet = false
	s.showHeadbar(star)
}

// removeHeadbarNPC takes the headbar NPC away
// (Star.removeHeadbarNpc).
func (s *stars) removeHeadbarNPC(star *starState) {
	if star.headbarNPC != nil && s.api != nil {
		s.api.RemoveNpc(star.headbarNPC)
	}
	star.headbarNPC = nil
}

// land starts a star landing at site (Star.land): the
// landing loc first, the crashed star of size once it has
// stood for LandingTicks. A star still standing is
// replaced. A bad site or size lands nothing.
func (s *stars) land(site *Site, size, siteIndex int) *starState {
	if site == nil || sizeEntry(size) == nil || !s.tablesOK() {
		return nil
	}
	if s.star != nil {
		s.removeStar(s.star)
	}
	star := &starState{
		siteIndex:    siteIndex,
		site:         *site,
		x:            site.X,
		y:            site.Y,
		z:            site.Z,
		size:         size,
		landingTicks: LandingTicks,
		landedAt:     s.nowMs(),
		landedTick:   s.tick,
		pokedTick:    -1,
	}
	s.star = star
	if siteIndex >= 0 {
		s.lastSiteIndex = siteIndex
	}
	s.placeLoc(star, s.tables.LandingLoc)
	s.emitEvent("shooting-stars:landed", &landedEvent{star: star})
	return star
}

// crash lands the star: the landing loc has stood long
// enough and the crashed star appears (Star.crash).
func (s *stars) crash(star *starState) {
	s.placeLoc(star, s.tables.SizeLoc(star.size))
	s.spawnHeadbarNPC(star)
}

// isLanded reports whether the star is down and mineable
// (Star.isLanded).
func isLanded(star *starState) bool {
	return star != nil && !star.gone && star.landingTicks <= 0
}

// nextLayer drops the star to its next size down, or
// disintegrates it after size 1 (Star.nextLayer). The
// miners stop either way; a new layer's bar goes up the
// tick after the old one came down.
func (s *stars) nextLayer(star *starState) {
	mining := s.playersOf(star)
	s.stopAllMiners(star, false)
	if star.size <= 1 {
		s.disintegrate(star, mining)
		return
	}
	star.size--
	star.percent = 0
	star.percentTicks = 0
	s.placeLoc(star, s.tables.SizeLoc(star.size))
	areaSound(star, LayerSound, 10)
	star.headbarSet = false
}

// disintegrate ends the star (Star.disintegrate): the
// message and the despawn animation/sound, the loc going
// DespawnDelayTicks later.
func (s *stars) disintegrate(star *starState, mining []*game.Player) {
	seen := make(map[*game.Player]bool)
	notify := func(player *game.Player) {
		if player == nil || seen[player] {
			return
		}
		seen[player] = true
		player.SendMessage("The star disintegrates into dust.")
	}
	for _, player := range mining {
		notify(player)
	}
	near := s.playersNear(star, 15)
	for _, player := range near {
		notify(player)
	}
	if star.object != nil {
		for _, player := range near {
			sendObjectAnimation(player, star.object, s.tables.DespawnSeq)
		}
	}
	areaSound(star, DespawnSound, 15)
	s.removeHeadbarNPC(star)
	star.gone = true
	star.despawnTicks = DespawnDelayTicks
}

// removeStar takes the star out of the world at once: a
// new star landing replaces it (Star.remove).
func (s *stars) removeStar(star *starState) {
	s.stopAllMiners(star, true)
	s.removeHeadbarNPC(star)
	s.removeLoc(star)
	star.gone = true
	if s.star == star {
		s.star = nil
	}
}

// starTick runs one tick of the star (Star.tick): the
// landing countdown, then the layer timer. The timer only
// runs while someone mines (or poked the star this tick:
// the timer is checked before the level check).
func (s *stars) starTick(star *starState) {
	if star.gone {
		star.despawnTicks--
		if star.despawnTicks <= 0 {
			s.removeLoc(star)
			if s.star == star {
				s.star = nil
			}
		}
		return
	}
	if star.landingTicks > 0 {
		star.landingTicks--
		if star.landingTicks == 0 {
			s.crash(star)
		}
		return
	}
	if !star.headbarSet {
		s.showHeadbar(star)
	}
	if !s.isMined(star) && star.pokedTick != s.tick {
		return
	}
	star.percentTicks++
	if star.percentTicks < LayerPercentTicks {
		return
	}
	star.percentTicks = 0
	star.percent++
	if star.percent >= 100 {
		s.nextLayer(star)
		return
	}
	s.showHeadbar(star)
}
