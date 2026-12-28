package interfaces

import (
	"math/rand"
	"time"

	"osrs-go-server/internal/game"
)

// Home teleport cast (combat/HomeTeleportSequence.js),
// shared by MinigameTeleports and Teleports.

type homeCastStep struct {
	graphic   int
	hasGraph  bool
	height    int
	animation int
	sound     int
	hasSound  bool
}

type homeCast struct {
	steps    map[int]homeCastStep
	lockTick int
	landTick int
}

var defaultHomeCast = homeCast{
	steps: map[int]homeCastStep{
		1:  {graphic: 800, hasGraph: true, animation: 4847, sound: 193, hasSound: true},
		7:  {animation: 4850, sound: 196, hasSound: true},
		13: {graphic: 802, hasGraph: true, animation: 4853, sound: 194, hasSound: true},
		17: {graphic: 803, hasGraph: true, height: -10, animation: 4855, sound: 195, hasSound: true},
		21: {graphic: 804, hasGraph: true, animation: 4857},
	},
	lockTick: 21, landTick: 24,
}

var cosmeticHomeCasts = map[int]homeCast{
	5: { // Trailblazer
		steps: map[int]homeCastStep{
			1: {animation: 8798}, 4: {animation: 8799, graphic: 1819, hasGraph: true},
			7:  {animation: 8801, graphic: 1820, hasGraph: true},
			12: {animation: 8803, graphic: 1821, hasGraph: true},
			17: {animation: 8805, graphic: 1822, hasGraph: true},
			22: {animation: 8807, graphic: 1823, hasGraph: true},
		},
		lockTick: 22, landTick: 24,
	},
	6: { // Shattered Relics
		steps: map[int]homeCastStep{
			1:  {animation: 9209, graphic: 2025, hasGraph: true},
			4:  {animation: 9210, graphic: 2026, hasGraph: true},
			7:  {animation: 9211, graphic: 2027, hasGraph: true},
			10: {animation: 9212, graphic: 2028, hasGraph: true},
			13: {animation: 9213, graphic: 2029, hasGraph: true},
			16: {animation: 9214, graphic: 2030, hasGraph: true},
		},
		lockTick: 16, landTick: 19,
	},
}

func chosenHomeCast(p *game.Player) homeCast {
	mask := 1
	if value, ok := attrInt(p.GetAttribute("home-teleport:animation-toggles")); ok {
		mask = value
	}
	enabled := []int{}
	for bit := 0; bit < 11; bit++ {
		if mask&(1<<bit) != 0 {
			enabled = append(enabled, bit)
		}
	}
	if len(enabled) == 0 {
		return defaultHomeCast
	}
	bit := enabled[rand.Intn(len(enabled))]
	if cast, ok := cosmeticHomeCasts[bit]; ok {
		return cast
	}
	return defaultHomeCast
}

const resetAnimation = game.ResetAnimationID

func homeReset(p *game.Player) {
	p.PerformAnimation(resetAnimation, 0)
	p.PerformGraphic(-1, 0, 0)
}

// runningHomeCast is one player's cast in flight. One
// cast runs per player: casting again mid-cast starts
// the cast over (the previous cast stops, nothing of it
// plays after), and once the cast has locked a new one
// is refused and the teleport goes ahead.
type runningHomeCast struct {
	committed bool // locked and not yet landed
	stopped   bool
}

var runningHomeCasts = map[*game.Player]*runningHomeCast{}

// beginHomeCast claims the player's cast slot: it stops
// an uncommitted previous cast, and refuses (nil) when
// the previous cast is committed.
func beginHomeCast(p *game.Player) *runningHomeCast {
	if previous := runningHomeCasts[p]; previous != nil && !previous.stopped {
		if previous.committed {
			return nil
		}
		previous.stopped = true
	}
	cast := &runningHomeCast{}
	runningHomeCasts[p] = cast
	return cast
}

// endHomeCast releases the slot when cast still holds it.
func endHomeCast(p *game.Player, cast *runningHomeCast) {
	cast.stopped = true
	if runningHomeCasts[p] == cast {
		delete(runningHomeCasts, p)
	}
}

// startHomeTeleport plays the cast toward destination;
// onArrival runs on landing. A moving player never starts.
func startHomeTeleport(p *game.Player, destination game.Location, onArrival func()) {
	if queue := p.MovementQueue(); queue != nil && queue.Size() > 0 {
		sendVarbit(p, busyVarbit, 0)
		return
	}
	running := beginHomeCast(p)
	if running == nil {
		return
	}
	cast := chosenHomeCast(p)
	start := p.Location()
	homeReset(p)
	sendVarbit(p, busyVarbit, 0)
	tick := -1
	locked := false
	var step func()
	step = func() {
		if running.stopped {
			return
		}
		tick++
		if !p.IsRegistered() || p.Skills() == nil ||
			p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			if locked && tick < cast.landTick {
				p.SetTeleporting(false)
				if queue := p.MovementQueue(); queue != nil {
					queue.SetBlockMovement(false)
				}
				sendVarbit(p, busyVarbit, 0)
			}
			endHomeCast(p, running)
			return
		}
		if !locked && tick > 0 &&
			(p.Location() != start ||
				(p.MovementQueue() != nil && p.MovementQueue().Size() > 0) ||
				game.InCombat(&p.Mobile)) {
			homeReset(p)
			endHomeCast(p, running)
			return
		}
		if castStep, ok := cast.steps[tick]; ok {
			if castStep.hasGraph {
				p.PerformGraphic(castStep.graphic, castStep.height, 0)
			}
			p.PerformAnimation(castStep.animation, 0)
			if castStep.hasSound {
				at := p.Location()
				game.PlayAreaSound(game.PlayAreaSoundOptions{
					SoundID: castStep.sound, X: at.X, Y: at.Y, Level: at.Z, Radius: 4,
				})
			}
		}
		if tick == cast.lockTick {
			locked = true
			running.committed = true
			sendVarbit(p, busyVarbit, 1)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(true)
				queue.Reset(true)
			}
			p.SetTeleporting(true)
		}
		if tick == cast.landTick {
			running.committed = false
			sendVarbit(p, busyVarbit, 0)
			p.SetTeleporting(false)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
				queue.Reset(true)
			}
			from := p.Location()
			game.MovePlayerTo(p, destination)
			shared.emit("teleport:landed", &game.TeleportLandedPayload{
				Player: p, From: from, FromInstance: p.PrivateArea() != nil, To: destination,
			})
			homeReset(p)
			if onArrival != nil {
				onArrival()
			}
		}
		if tick == cast.landTick+1 {
			p.PerformAnimation(resetAnimation, 0)
			endHomeCast(p, running)
			return
		}
		shared.later(1, step)
	}
	shared.later(1, step)
}

func dateMinutes() int {
	return int(time.Now().UnixMilli() / 60000)
}
