package agility

import (
	"osrs-go-server/internal/game"
)

// steps.go — the step-builder helpers, ported from
// Steps.Agility.js (84 lines). Each builder returns a []step the
// runner executes one per tick. Nil entries in the TS originals
// (windup/aim/settle/face omitted) are simply not emitted here.

// jumpDownSound is the thud of a jump down onto a lower roof
// (Steps.Agility.js:5; rsprox captures: every rooftop gap).
const jumpDownSound = 2462

// wallJumpSound is the scrape of a jump up a wall to grab its ledge
// (Steps.Agility.js:7; rsprox captures).
const wallJumpSound = 2468

// hurtSounds is a rooftop fall's hurt (human_hit_1-4), one of the
// four each time, 20 cycles in (Steps.Agility.js:9-10).
var hurtSounds = []int{518, 519, 520, 521}

// hurt returns the hurt sound of a fall, chosen per attempt (call it
// inside a steps function — Steps.Agility.js:13-15).
func hurt() step {
	return step{kind: stepSound, soundID: hurtSounds[randIntn(len(hurtSounds))], soundDelay: 20}
}

// climb climbs (wall, net, tree) onto another plane: animate, then
// land a tick later (Steps.Agility.js:18-20).
func climb(destination game.Location, animation, ticks int) []step {
	return []step{
		{kind: stepAnim, animID: animation},
		{kind: stepWait, waitTicks: ticks},
		{kind: stepTele, teleTo: destination},
	}
}

// leapOpts are the leap options (Steps.Agility.js:28).
type leapOpts struct {
	// Face is the tile to face before jumping (nil = no face step).
	Face *game.Location
	// Jump / Land are the jump and land animations (Land 0 = none;
	// pass Anim["LAND"] for the default).
	Jump, Land int
	// Windup ticks pass before the face; Aim ticks between the
	// face and the jump; Settle ticks pass after the landing.
	Windup, Aim, Settle int
}

// leap leaps across a gap in one tick and lands on destination
// (Steps.Agility.js:28-42). A rooftop gap in the captures is
// windup: 1, aim: 1, settle: 1: the player turns the tick after
// arriving, jumps (2586, sound 2462, both 15 cycles in) a tick
// later, lands (2588) on the next and gets the XP a tick after that.
func leap(destination game.Location, o leapOpts) []step {
	jump := o.Jump
	if jump == 0 {
		jump = Anim["LEAP"]
	}
	steps := []step{}
	if o.Windup > 0 {
		steps = append(steps, step{kind: stepWait, waitTicks: o.Windup})
	}
	if o.Face != nil {
		steps = append(steps, step{kind: stepFace, faceTo: *o.Face})
	}
	if o.Aim > 0 {
		steps = append(steps, step{kind: stepWait, waitTicks: o.Aim})
	}
	steps = append(steps,
		step{kind: stepAnim, animID: jump, animDelay: 15},
		step{kind: stepSound, soundID: jumpDownSound, soundDelay: 15},
		step{kind: stepWait, waitTicks: 1},
		step{kind: stepTele, teleTo: destination},
	)
	if o.Land != 0 {
		steps = append(steps, step{kind: stepAnim, animID: o.Land})
	}
	if o.Settle > 0 {
		steps = append(steps, step{kind: stepWait, waitTicks: o.Settle})
	}
	return steps
}

// gapJump is a rooftop gap as captured: leap with windup 1, aim 1,
// settle 1 by default (Steps.Agility.js:45-47). A few give the XP
// two ticks after landing (settle: 2).
func gapJump(destination game.Location, face *game.Location, land, settle int) []step {
	if land == 0 {
		land = Anim["LAND"]
	}
	return leap(destination, leapOpts{Face: face, Land: land, Windup: 1, Aim: 1, Settle: settle})
}

// wallScramble is a jump up a wall that grabs its ledge, then a pull
// up onto it (Steps.Agility.js:56-68; rsprox captures: Varrock's,
// Draynor's and Canifis' wall gaps). The tick after arriving: the
// jump (2583, 20 cycles in) to grab with sound 2468; the grab
// (2585) a tick later; the pull up to top the tick after that,
// landing a tick later, when the obstacle ends.
func wallScramble(grab, top game.Location, dir int) []step {
	return []step{
		{kind: stepWait, waitTicks: 1},
		// The sound goes with the jump (rsprox 90, 1723, 3154);
		// after the move it would land with the grab.
		{kind: stepSound, soundID: wallJumpSound, soundDelay: 20},
		{kind: stepMove, moveTo: grab, moveAnim: Anim["JUMP_SHORT"], moveAnimDelay: 20, moveSpeed: [2]int{25, 30}, moveDir: dir, moveTicks: -1},
		{kind: stepAnim, animID: Anim["GRAB_LEDGE"]},
		{kind: stepWait, waitTicks: 1},
		{kind: stepMove, moveTo: top, moveSpeed: [2]int{17, 26}, moveDir: dir, moveTicks: -1},
	}
}

// lastWallShape is the highest wall/wall-decoration shape
// (Steps.Agility.js:71). Shapes 0-9 sit on an edge of their tile.
const lastWallShape = 9

// wallFacing is the tile across a wall's edge, by rotation:
// 0 west, 1 north, 2 east, 3 south (Steps.Agility.js:73).
var wallFacing = [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

// faceLoc faces a loc: its tile, or for a wall or wall decoration
// (climbed from the tile it sits on, like Ardougne's wooden beams)
// across the edge it's on (Steps.Agility.js:79-84).
func faceLoc(objX, objY, objType, objFace int) step {
	if objType < 0 || objType > lastWallShape {
		return step{kind: stepFace, faceTo: game.Location{X: objX, Y: objY}}
	}
	d := wallFacing[objFace&3]
	return step{kind: stepFace, faceTo: game.Location{X: objX + d[0], Y: objY + d[1]}}
}

// balance walks a tightrope/log/plank path; pair with
// render: Anim.BALANCE_WALK (Steps.Agility.js:87-89).
func balance(path ...game.Location) []step {
	return []step{{kind: stepWalk, walk: path}}
}
