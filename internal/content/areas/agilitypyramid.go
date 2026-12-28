package areas

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AgilityPyramid.plugin.js: the moving blocks (course itself
// is agility/courses). Each block NPC slides out one tile a
// tick for two ticks, waits, slides back; floor 1 (5788,
// home 3372,2847,1, east) every 15 ticks, floor 3 (5787,
// home 3366,2845,3, north) every 13. Area sound 1395 r5 at
// home as it starts out. A block moving onto a player pushes
// them down a floor, two tiles on, for 8 damage (Wiki; push
// animation/landing are upstream's guesses). Gap: no
// blocks-players flag in Go, so blocks do not stop pathing.
type pyramidBlock struct {
	npc    int
	home   game.Location
	dx, dy int
	period int64
}

var pyramidBlocks = []pyramidBlock{
	{npc: 5788, home: game.Location{X: 3372, Y: 2847, Z: 1}, dx: 1, period: 15},
	{npc: 5787, home: game.Location{X: 3366, Y: 2845, Z: 3}, dy: 1, period: 13},
}

// slideOffsets: how far out by tick of cycle (tick 0 first slide).
var slideOffsets = []int{1, 2, 2, 2, 1}

const (
	pyramidBlockSize   = 2
	pyramidSlideSound  = 1395
	pyramidSoundRadius = 5
	pyramidPushDamage  = 8
	pyramidPushDist    = 2
	pyramidFallAnim    = 768
	pyramidLevelVarbit = 1550
)

func pyramidOffsetAt(block pyramidBlock, tick int64) int {
	index := tick % block.period
	if index < 0 {
		index += block.period
	}
	if index < int64(len(slideOffsets)) {
		return slideOffsets[index]
	}
	return 0
}

func (s *state) findPyramidBlock(block pyramidBlock) *game.NPC {
	for _, npc := range s.npcsNear(block.home, len(slideOffsets)) {
		if npc.ID == block.npc {
			return npc
		}
	}
	return nil
}

func (s *state) footprintPlayers(loc game.Location) []*game.Player {
	var found []*game.Player
	for _, p := range s.allPlayers() {
		if p == nil {
			continue
		}
		at := p.Location()
		if at.Z == loc.Z && at.X >= loc.X && at.X < loc.X+pyramidBlockSize &&
			at.Y >= loc.Y && at.Y < loc.Y+pyramidBlockSize {
			found = append(found, p)
		}
	}
	return found
}

func (s *state) pushPyramidPlayer(p *game.Player, block pyramidBlock) {
	at := p.Location()
	below := game.Location{
		X: at.X + block.dx*pyramidPushDist,
		Y: at.Y + block.dy*pyramidPushDist,
		Z: at.Z - 1,
	}
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	p.PerformAnimation(pyramidFallAnim, 0)
	game.MovePlayerTo(p, below)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(pyramidLevelVarbit, below.Z)
	}
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(pyramidPushDamage, game.HitMaskRed),
		})
	}
}

func (s *state) slidePyramidBlock(block pyramidBlock, tick int64) {
	npc := s.findPyramidBlock(block)
	if npc == nil {
		return
	}
	if q := npc.MovementQueue(); q != nil {
		q.SetIgnoreClipping(true)
	}
	offset := pyramidOffsetAt(block, tick)
	target := game.Location{
		X: block.home.X + block.dx*offset,
		Y: block.home.Y + block.dy*offset,
		Z: block.home.Z,
	}
	if npc.Location() == target {
		return
	}
	outward := offset > pyramidOffsetAt(block, tick+block.period-1)
	if outward && offset == 1 {
		game.PlayAreaSound(game.PlayAreaSoundOptions{
			SoundID: pyramidSlideSound, X: block.home.X, Y: block.home.Y,
			Level: block.home.Z, Radius: pyramidSoundRadius,
		})
	}
	if q := npc.MovementQueue(); q != nil {
		q.Reset(true)
		q.AddSteps(target)
	}
	if outward {
		for _, p := range s.footprintPlayers(target) {
			s.pushPyramidPlayer(p, block)
		}
	}
}

func (s *state) slidePyramidBlocks() {
	var tick int64
	if s.api != nil && s.api.Core() != nil {
		tick = s.api.Core().Cycle()
	}
	for _, block := range pyramidBlocks {
		s.slidePyramidBlock(block, tick)
	}
}

// AgilityPyramidPlugin is the registered plugin value.
var AgilityPyramidPlugin = plugins.Plugin{
	Name:        "AgilityPyramid",
	Description: "Moves the Agility Pyramid's sliding blocks on floors 1 and 3, which push players down a floor for 8 damage. The course itself is a separate plugin.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			if shared.pyramidOn {
				return
			}
			shared.pyramidOn = true
			shared.everyTick(shared.slidePyramidBlocks)
		})
	},
}
