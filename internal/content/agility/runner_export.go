package agility

// runner_export.go is the exported ObstacleRunner facade for
// content outside this package (God Wars crossings and the
// Little crack, Phase 91): upstream those units require
// ObstacleRunner.Agility directly and share its busy lock and
// step timings with the courses. The step constructors below
// cover exactly the step kinds those units use; the internal
// step model stays unexported.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ObstacleStep is one exported runner step, built by the
// constructors below.
type ObstacleStep struct{ inner step }

// WalkStep is {walk: [tiles]}: a forced walk, 1 tile a tick.
func WalkStep(tiles ...game.Location) ObstacleStep {
	return ObstacleStep{step{kind: stepWalk, walk: tiles}}
}

// FaceDirStep is {faceDir: "north"|"east"|"south"|"west"}.
func FaceDirStep(dir string) ObstacleStep {
	index := 0
	for i, name := range directionNames {
		if name == dir {
			index = i
		}
	}
	return ObstacleStep{step{kind: stepFaceDir, faceDir: index}}
}

// AnimStep is {anim: id, delay: cycles}.
func AnimStep(id, delay int) ObstacleStep {
	return ObstacleStep{step{kind: stepAnim, animID: id, animDelay: delay}}
}

// WaitStep is {wait: ticks}.
func WaitStep(ticks int) ObstacleStep {
	return ObstacleStep{step{kind: stepWait, waitTicks: ticks}}
}

// SoundStep is {sound: id, delay: cycles}.
func SoundStep(id, delay int) ObstacleStep {
	return ObstacleStep{step{kind: stepSound, soundID: id, soundDelay: delay}}
}

// SpamStep is {msg: {spam: text}}.
func SpamStep(text string) ObstacleStep {
	return ObstacleStep{step{kind: stepMsg, msg: text, msgKind: msgSpam}}
}

// MsgStep is {msg: text}: a plain game message.
func MsgStep(text string) ObstacleStep {
	return ObstacleStep{step{kind: stepMsg, msg: text, msgKind: msgPlain}}
}

// GfxStep is {gfx: id, delay: cycles, height: height}.
func GfxStep(id, delay, height int) ObstacleStep {
	return ObstacleStep{step{kind: stepGfx, gfxID: id, gfxDelay: delay, gfxHeight: height}}
}

// ObjAnimStep is {objAnim: id} on the run's object.
func ObjAnimStep(id int) ObstacleStep {
	return ObstacleStep{step{kind: stepObjAnim, objAnimID: id}}
}

// MoveStep is {move: tile, speed: [start, end] cycles,
// ticks: ticks}: an exact-move glide landing after ticks.
func MoveStep(to game.Location, speed [2]int, ticks int) ObstacleStep {
	return ObstacleStep{step{kind: stepMove, moveTo: to, moveSpeed: speed, moveTicks: ticks}}
}

// MoveAnimStep is {move: tile, anim: id, delay: cycles,
// speed: [start, end] cycles, ticks: ticks}: an exact-move
// glide playing an animation (the Mage Arena sparkling
// pool's jump, Phase 111).
func MoveAnimStep(to game.Location, animID, animDelay int, speed [2]int, ticks int) ObstacleStep {
	return ObstacleStep{step{kind: stepMove, moveTo: to, moveAnim: animID, moveAnimDelay: animDelay, moveSpeed: speed, moveTicks: ticks}}
}

// TeleStep is {tele: tile}.
func TeleStep(to game.Location) ObstacleStep {
	return ObstacleStep{step{kind: stepTele, teleTo: to}}
}

// RunStep is {run: fn}: the escape hatch, run with the player.
func RunStep(fn func(*game.Player)) ObstacleStep {
	return ObstacleStep{step{kind: stepRun, run: func(ctx *stepContext) {
		if fn != nil && ctx != nil {
			fn(ctx.Player)
		}
	}}}
}

// RunObstacle is ObstacleRunner.run({player, object}, steps,
// {agility}): plays the steps one a tick under the shared busy
// lock. object may be nil (objAnim steps then no-op).
func RunObstacle(player *game.Player, object plugins.GameObject, steps []ObstacleStep, agility bool) {
	inner := make([]step, len(steps))
	for i, s := range steps {
		inner[i] = s.inner
	}
	plugin.run(stepContext{Player: player, Object: object}, inner, runOptions{Agility: agility})
}

// IsBusy is ObstacleRunner.isBusy: the player is mid-run.
func IsBusy(player *game.Player) bool { return plugin.isBusy(player) }

// HoldAgilityCrossing is ObstacleRunner.holdAgilityCrossing:
// no run-energy recovery until the given process cycle.
func HoldAgilityCrossing(player *game.Player, untilCycle int64) {
	plugin.holdAgilityCrossing(player, untilCycle)
}

// FaceStep is {face: [x, y]}: turn toward a tile.
func FaceStep(to game.Location) ObstacleStep {
	return ObstacleStep{step{kind: stepFace, faceTo: to}}
}

// RunObstacleOnFinish is RunObstacle with an onFinish callback
// (ObstacleRunner.run's {onFinish}): fires once at the end, with
// false if the player died or left mid-run.
func RunObstacleOnFinish(player *game.Player, object plugins.GameObject, steps []ObstacleStep, agility bool, onFinish func(completed bool)) {
	inner := make([]step, len(steps))
	for i, s := range steps {
		inner[i] = s.inner
	}
	plugin.run(stepContext{Player: player, Object: object}, inner, runOptions{Agility: agility, OnFinish: onFinish})
}
