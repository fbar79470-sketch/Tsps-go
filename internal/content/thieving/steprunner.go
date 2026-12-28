package thieving

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// steprunner.go — the minimal step-runner seam (PHASE56_PLAN.md
// §1.6). SoulChest is the only Thieving unit that needs
// Agility's ObstacleRunner (474 lines), and it uses 9 of its
// ~20 step kinds (anim / sound / msg / wait / varbit / gfx /
// areaSound / tele / run) plus the busy lock and onFinish.
// The full runner (force-movement, crossing, Agility XP,
// render overrides) is Phase 58's engine work; this seam
// runs the SoulChest step list with the same tick timing as
// ObstacleTask.execute (ObstacleRunner.Agility.js:209-238):
// a task of delay 1, keyed by the player, that each tick
// runs steps until it hits a wait (which pauses exactly
// that many ticks), a walk, or the end — then finishes.
// Death or logout finishes it early (completed=false).
// Movement is blocked for the duration, the way the
// runner owns the player (ObstacleRunner.Agility.js:3-8).

// stepKind is one minimal step-runner step kind.
type stepKind int

const (
	stepAnim stepKind = iota
	stepSound
	stepMsg
	stepWait
	stepVarbit
	stepGfx
	stepAreaSound
	stepTele
	stepRunFn
)

// step is one step in a run (ObstacleRunner.Agility.js:3-38,
// the 9 kinds SoulChest uses).
type step struct {
	kind stepKind
	// anim: the sequence id and client-cycle delay.
	animID, animDelay int
	// sound: the sound id and client-cycle delay.
	soundID, soundDelay int
	// msg: the spam line.
	msg string
	// wait: the ticks to pause.
	wait int
	// varbit: the varbit id and value.
	varbitID, varbitValue int
	// gfx: the spotanim id, height, and client-cycle delay.
	gfxID, gfxHeight, gfxDelay int
	// areaSound: the sound id, the tile it plays at, and the radius.
	areaSoundID     int
	areaSoundAt     game.Location
	areaSoundRadius int
	// tele: the destination tile.
	tele game.Location
	// run: the one-off behaviour, run with the context.
	run func(*stepContext)
}

// stepContext is the run context a run step receives
// (ObstacleRunner.Agility.js run(context, ...)): the player
// and the object the run plays on.
type stepContext struct {
	Player *game.Player
	Object plugins.GameObject
}

// stepRun is one running step list (ObstacleTask).
type stepRun struct {
	shared    *shared
	player    *game.Player
	object    plugins.GameObject
	steps     []step
	index     int
	waitTicks int
	finished  bool
	onFinish  func(completed bool)
}

// runSteps starts a step list on a player (run,
// ObstacleRunner.Agility.js:424-435): the player is locked
// (movement blocked, the busy entry set) and the task is
// submitted with delay 1, keyed by the player. keepAnimation
// is accepted and ignored: the minimal runner has no render
// overrides to restore, and SoulChest's trap resets the
// animation with an explicit anim -1 step.
func (s *shared) runSteps(player *game.Player, object plugins.GameObject, steps []step, onFinish func(completed bool)) *stepRun {
	if player == nil || s == nil {
		return nil
	}
	run := &stepRun{shared: s, player: player, object: object, steps: steps, onFinish: onFinish}
	player.MovementQueue().SetBlockMovement(true)
	if s.stepBusy == nil {
		s.stepBusy = map[*game.Player]*stepRun{}
	}
	s.stepBusy[player] = run
	task := game.NewTask(1, func(cycle int64) bool {
		run.execute()
		return run.finished
	})
	task.Key = player
	task.OnStop = func() { run.finish(false) }
	s.schedule(task)
	return run
}

// isStepBusy answers whether the player is mid-run (isBusy,
// ObstacleRunner.Agility.js:91-93: the busy attribute is
// set; here the busy map entry is set).
func (s *shared) isStepBusy(player *game.Player) bool {
	if player == nil || s == nil {
		return false
	}
	return s.stepBusy[player] != nil
}

// execute runs one tick of the list (ObstacleTask.execute,
// ObstacleRunner.Agility.js:209-238).
func (r *stepRun) execute() {
	if r == nil || r.finished {
		return
	}
	player := r.player
	if player == nil || !player.IsRegistered() || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		r.finish(false)
		return
	}
	if r.waitTicks > 0 {
		r.waitTicks--
		if r.waitTicks > 0 {
			return
		}
	}
	for r.index < len(r.steps) {
		st := r.steps[r.index]
		r.index++
		r.applyStep(st)
		if r.waitTicks > 0 || r.finished {
			return
		}
	}
	r.finish(true)
}

// finish ends the run (ObstacleTask.finish): the movement
// block lifts, the busy entry clears, and onFinish runs.
// Idempotent: the task's own finish and an external stop
// both end here.
func (r *stepRun) finish(completed bool) {
	if r == nil || r.finished {
		return
	}
	r.finished = true
	r.player.MovementQueue().SetBlockMovement(false)
	if r.shared != nil {
		delete(r.shared.stepBusy, r.player)
	}
	if r.onFinish != nil {
		r.onFinish(completed)
	}
}

// applyStep applies one step (ObstacleTask.applyStep,
// ObstacleRunner.Agility.js:260-324, the 9 kinds only).
func (r *stepRun) applyStep(st step) {
	player := r.player
	switch st.kind {
	case stepAnim:
		animate(player, st.animID, st.animDelay)
	case stepSound:
		game.SendSound(player, game.NewSound(st.soundID, 1, st.soundDelay, 0))
	case stepMsg:
		spam(player, st.msg)
	case stepWait:
		r.waitTicks = st.wait
	case stepVarbit:
		if r.shared != nil {
			r.shared.setVarbit(player, st.varbitID, st.varbitValue)
		}
	case stepGfx:
		player.PerformGraphic(st.gfxID, st.gfxHeight, st.gfxDelay)
	case stepAreaSound:
		// The sound plays at the player's tile: movement is
		// blocked for the run, so the player is still on the
		// tile the step was built at.
		game.PlayAreaSoundAt(player, game.NewSound(st.areaSoundID, 1, 0, 0), st.areaSoundRadius)
	case stepTele:
		game.MovePlayerTo(player, st.tele)
	case stepRunFn:
		if st.run != nil {
			st.run(&stepContext{Player: player, Object: r.object})
		}
	}
}
