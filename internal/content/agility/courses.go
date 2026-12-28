package agility

import (
	"osrs-go-server/internal/game"
)

// courses.go — the 20 course definitions (Courses.Agility.js:3-22,
// ascending level order), transcribed as Go literals with a TS
// file:line citation per obstacle. Step lists are hand-ported to
// the builders in steps.go (climb/leap/gapJump/wallScramble/
// balance/faceLoc/hurt) and the step literals below. The scalar
// fields are generator-extracted into courses_gen.go; the
// round-trip test diffs them against the TS course files.
//
// Conventions (from the runner's header, runner.go):
//   - A step Location with Z < 0 means "the player's current
//     plane" (the TS omitted-plane form); Z >= 0 is explicit.
//   - moveDir 0 derives from directionBetween; 1/2/3 are
//     east/south/west (forceDirections in runner.go). An explicit
//     TS "north" dir is written 0 (derive yields north on a
//     northward move).
//   - moveTicks -1 is the default 1 tick before landing; 0 leaves
//     landing to a later tele.
//   - A plain-string TS message is msgPlain (seams.go); {spam}
//     is the zero msgKind (msgSpam).
//   - resetAnimation (-1) is the animation reset.
//
// Shapes that do not fit types.go (see the report): obstacle
// start/end message strings (no field), keepAnimation (no field
// on obstacleEntry), fail-branch render, fail-branch end message,
// diaryXp's diary/tier gate (only the XP tenths are kept),
// sharesWith's `through` index, requires' equipped-by-name
// (crossbow) and slot, precondition failure messages (bool only),
// function-valued routes (left nil), the Pyramid doorway's
// level-dependent XP (XPtenths 0), and the Ape Atoll monkey fail
// branch (the human-slip branch is the Fail; see below).

// ---- step literal helpers (s* prefix: spam/message/animate/
// sound exist as player helpers in seams.go) ----

// arriveHook marks a walk step whose following steps run on the
// arrival tick (TS `arrive: true`); the runner treats a non-nil
// walkOnArrive as the arrive flag (runner.go advanceWalk).
var arriveHook = func(*stepContext) {}

func loc(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }

func locPtr(x, y, z int) *game.Location { l := loc(x, y, z); return &l }

// msgPlain/msgSpamMsg/msgMesbox build obstacle start/end lines
// (Agility.plugin.js attemptObstacle/finishObstacle: a plain
// string is a game message, {spam} is the filterable spam
// channel, {mesbox} is a message box).
func obstacleMsgPlain(text string) obstacleMessage { return obstacleMessage{Text: text} }
func obstacleMsgSpam(text string) obstacleMessage {
	return obstacleMessage{Text: text, Kind: msgSpam}
}
func obstacleMsgMesbox(text string) obstacleMessage {
	return obstacleMessage{Text: text, Kind: msgMesbox}
}

func sAnim(id, delay int) step { return step{kind: stepAnim, animID: id, animDelay: delay} }

func sWait(t int) step { return step{kind: stepWait, waitTicks: t} }

func sTele(x, y, z int) step { return step{kind: stepTele, teleTo: loc(x, y, z)} }

func sTeleLoc(l game.Location) step { return step{kind: stepTele, teleTo: l} }

func sFace(x, y int) step { return step{kind: stepFace, faceTo: loc(x, y, -1)} }

func sFaceLoc(l game.Location) step { return step{kind: stepFace, faceTo: l} }

func sFaceDir(name string) step {
	return step{kind: stepFaceDir, faceDir: forceDirections[name]}
}

func sSound(id, loops, delay int) step {
	return step{kind: stepSound, soundID: id, soundLoops: loops, soundDelay: delay}
}

func sAreaSound(id, x, y, z, radius int) step {
	return step{kind: stepAreaSound, areaSoundID: id, areaSoundAt: loc(x, y, z), areaSoundRadius: radius}
}

func sRender(id int) step { return step{kind: stepRender, renderID: intPtr(id)} }

func sRenderNil() step { return step{kind: stepRender} }

func sObjAnim(id int) step { return step{kind: stepObjAnim, objAnimID: id} }

func sComplete() step { return step{kind: stepComplete} }

func sVarbit(id, value int) step { return step{kind: stepVarbit, varbitID: id, varbitValue: value} }

func sMsgPlain(text string) step {
	return step{kind: stepMsg, msg: text, msgKind: msgPlain}
}

func sMsgSpam(text string) step { return step{kind: stepMsg, msg: text} }

func sMesbox(text string) step {
	return step{kind: stepMsg, msg: text, msgKind: msgMesbox}
}

func sSay(text string) step { return step{kind: stepSay, msg: text} }

func sWalk(path ...game.Location) step { return step{kind: stepWalk, walk: path} }

func sWalkArrive(path ...game.Location) step {
	return step{kind: stepWalk, walk: path, walkOnArrive: arriveHook}
}

func sWalkTPT(path []game.Location, tpt int) step {
	return step{kind: stepWalk, walk: path, walkTilesPerTick: tpt}
}

func sMove(to game.Location, anim, animDelay int, speed [2]int, dir string, ticks int) step {
	return step{kind: stepMove, moveTo: to, moveAnim: anim, moveAnimDelay: animDelay, moveSpeed: speed, moveDir: forceDirections[dir], moveTicks: ticks}
}

func sHitFlat(n int) step { return step{kind: stepHit, hitKind: hitFlat, hitFlat: n} }

func sHitRange(min, max int) step {
	return step{kind: stepHit, hitKind: hitRange, hitMin: min, hitMax: max}
}

func sHitPct(pct, plus, cap int) step {
	return step{kind: stepHit, hitKind: hitPercent, hitPercent: pct, hitPlus: plus, hitCap: cap}
}

func sRun(fn func(*stepContext)) step { return step{kind: stepRun, run: fn} }

// ctxPos is the player's tile (TS `pos` in step functions).
func ctxPos(ctx *stepContext) game.Location {
	if ctx == nil || ctx.Player == nil {
		return game.Location{}
	}
	return ctx.Player.Location()
}

// maxAgilityLevel is the player's unboosted Agility level
// (TS getMaxLevel(Skill.AGILITY) — the overlevel and doorway-XP
// checks read the max, not the current, level).
func maxAgilityLevel(ctx *stepContext) int {
	if ctx == nil || ctx.Player == nil || ctx.Player.Skills() == nil {
		return 1
	}
	return ctx.Player.Skills().MaxLevel(game.SkillAgility)
}

// ctxObjLoc is the obstacle object's tile (TS `obj` in step functions).
func ctxObjLoc(ctx *stepContext) game.Location {
	if ctx == nil || ctx.Object == nil {
		return game.Location{}
	}
	return ctx.Object.Location()
}

// ctxFaceLoc faces the obstacle object (Steps.Agility.js faceLoc).
func ctxFaceLoc(ctx *stepContext) step {
	if ctx == nil || ctx.Object == nil {
		return step{kind: stepFace, faceTo: game.Location{}}
	}
	o := ctx.Object
	return faceLoc(o.Location().X, o.Location().Y, o.Type(), o.Face())
}

// ---- Colossal Wyrm shared builders ----
// ColossalWyrmSteps.Agility.js: shared Wyrm step builders, Loc and
// WyrmAnim tables (rsprox 1106/1108).

// wyrmLoc is Loc (ColossalWyrmSteps.Agility.js:10-20).
var wyrmLoc = map[string]int{
	"START_LADDER":       55178,
	"ZIPLINE":            55179,
	"TIGHTROPE":          55180,
	"BASIC_TIGHTROPE":    55184,
	"BASIC_ROPE":         55186,
	"BASIC_LADDER":       55190,
	"ADVANCED_LADDER":    55191,
	"ADVANCED_EDGE":      55192,
	"ADVANCED_TIGHTROPE": 55194,
}

// wyrmAnim is WyrmAnim (ColossalWyrmSteps.Agility.js:23-36).
var wyrmAnim = map[string]int{
	"ZIPLINE_ON":        11650,
	"LEDGE_WALK":        11653,
	"LEDGE_READY":       11654,
	"LEDGE_ON":          11655,
	"LEDGE_OFF":         11656,
	"LONGJUMP":          11657,
	"ZIPLINE_CAPE_DRAG": 11659,
	"TIGHTROPE_WOBBLE":  11665,
	"ZIPLINE_JUMP":      11666,
	"KNOCKDOWN":         11667,
	"GET_UP":            534,
	"WALK_BACKWARDS":    820,
}

// joinSteps concatenates step lists (TS spread of builder results).
func joinSteps(lists ...[]step) []step {
	out := []step{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// wyrmPause is one ledge pause: the tile and its say lines.
type wyrmPause struct {
	Tile  game.Location
	Lines []string
}

var wyrmFirstPause = []string{"*sigh*", "Boy, my hands are tired.", "Nice view."}
var wyrmSecondPause = []string{"I wonder what I'll do next.", "I hope my next adventure is fun.", "Why can that anteater talk?"}

// wyrmTightrope is tightrope(wobbleAt, end)
// (ColossalWyrmSteps.Agility.js:48-56).
func wyrmTightrope(wobbleAt, end game.Location) []step {
	return []step{
		sSound(2495, 4, 0),
		sWalk(wobbleAt),
		sAnim(wyrmAnim["TIGHTROPE_WOBBLE"], 0),
		sSound(2495, 3, 0),
		sWalk(end),
	}
}

// wyrmHurdles is hurdles(tiles, {gap, speed, delay})
// (ColossalWyrmSteps.Agility.js:59-65).
func wyrmHurdles(tiles []game.Location, gap int, speed [2]int, delay int) []step {
	steps := []step{}
	for _, t := range tiles {
		steps = append(steps,
			sSound(1936, 0, delay),
			sMove(t, Anim["JUMP_HURDLE"], delay, speed, "", gap),
		)
	}
	return steps
}

// wyrmLedge is ledge(pauses, end) (ColossalWyrmSteps.Agility.js:71-80).
// Each pause says one of its lines, picked per attempt (pick()).
func wyrmLedge(pauses []wyrmPause, end game.Location) []step {
	steps := []step{
		sAnim(wyrmAnim["LEDGE_ON"], 0),
		sSound(2474, 0, 0),
		sSound(2470, 9, 0),
		sRender(wyrmAnim["LEDGE_WALK"]),
	}
	for _, p := range pauses {
		line := p.Lines[randIntn(len(p.Lines))]
		steps = append(steps,
			sWalk(p.Tile),
			sAnim(wyrmAnim["LEDGE_READY"], 0),
			sSay(line),
			sWait(2),
		)
	}
	steps = append(steps,
		sWalk(end),
		sRenderNil(),
		sAnim(wyrmAnim["LEDGE_OFF"], 0),
		sSound(2473, 0, 0),
	)
	return steps
}

// wyrmZipline is zipline() (ColossalWyrmSteps.Agility.js:83-102).
func wyrmZipline() []step {
	steps := []step{
		sFaceDir("east"),
		sAnim(wyrmAnim["ZIPLINE_ON"], 0),
		sSound(2474, 0, 0),
		sWait(1),
		sAnim(wyrmAnim["ZIPLINE_CAPE_DRAG"], 0),
		sSound(9702, 0, 0),
	}
	for x := 1628; x <= 1644; x += 2 {
		steps = append(steps, sMove(loc(x, 2933, 2), 0, 0, [2]int{0, 30}, "east", 1))
	}
	steps = append(steps,
		sAnim(wyrmAnim["ZIPLINE_JUMP"], 0),
		sSound(2473, 0, 0),
		sWait(1),
		sTele(1644, 2933, 0),
		sAnim(wyrmAnim["KNOCKDOWN"], 0),
		sWait(2),
		sMove(loc(1645, 2933, 0), wyrmAnim["GET_UP"], 0, [2]int{0, 30}, "", 1),
	)
	return steps
}

// wyrmZiplineObstacle is ziplineObstacle(index, level, xp)
// (ColossalWyrmSteps.Agility.js:105-107).
func wyrmZiplineObstacle(index, level, xpTenths int) *obstacleEntry {
	return &obstacleEntry{
		ObjectIDs: []int{wyrmLoc["ZIPLINE"]},
		Index:     index,
		Level:     level,
		XPtenths:  xpTenths,
		Route:     []game.Location{loc(1625, 2933, 2)},
		Steps:     wyrmZipline(),
	}
}

// ---- Gnome Stronghold ----
// GnomeStronghold.Agility.js. Obstacle XP and the 110.5 lap are the
// Wiki's since the 8 May 2024 rebalance (a 50 XP completion bonus).

// gnomePipe is obstaclePipe (GnomeStronghold.Agility.js:11-14):
// crawl north through the pipe in the two captured squeezes
// (pipe in Builders.Agility.js:125-129; PIPE_SOUND 2489).
func gnomePipe(ctx *stepContext) []step {
	pos := ctxPos(ctx)
	half := func(to game.Location) step {
		return sMove(to, Anim["SQUEEZE_PIPE"], 30, [2]int{30, 126}, "", 4)
	}
	return []step{
		half(loc(pos.X, pos.Y+3, -1)),
		sSound(2489, 0, 0),
		sWait(1),
		half(loc(pos.X, pos.Y+7, -1)),
		sSound(2489, 0, 0),
	}
}

var gnomeCourse = &course{
	// GnomeStronghold.Agility.js:21-31.
	Key: "gnome", Name: "Gnome Stronghold Agility", Level: 1, LapXPtenths: 1105,
	Helper: 1, LootSource: 66, PetBase: 35609,
	DiaryTask: "western:complete-a-lap-of-the-gnome-agility-course",
	Obstacles: []*obstacleEntry{
		{
			// GnomeStronghold.Agility.js:33-43.
			ObjectIDs: []int{23145}, Index: 1, Level: 1, XPtenths: 100,
			Route:    []game.Location{loc(2474, 3436, 0)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			StartMsg: obstacleMsgPlain("You walk carefully across the slippery log..."),
			EndMsg:   obstacleMsgPlain("...You make it safely to the other side."),
			Steps:    balance(loc(2474, 3429, -1)),
		},
		{
			// GnomeStronghold.Agility.js:44-52.
			ObjectIDs: []int{23134}, Index: 2, Level: 1, XPtenths: 100,
			StartMsg: obstacleMsgPlain("You climb the netting..."),
			StepsFn: func(ctx *stepContext) []step {
				return climb(loc(ctxPos(ctx).X, 3423, 1), Anim["CLIMB_UP"], 1)
			},
		},
		{
			// GnomeStronghold.Agility.js:53-61.
			ObjectIDs: []int{23559}, Index: 3, Level: 1, XPtenths: 65,
			StartMsg: obstacleMsgPlain("You climb the tree..."),
			EndMsg:   obstacleMsgPlain("...to the platform above."),
			Steps:    climb(loc(2473, 3420, 2), Anim["CLIMB_UP"], 1),
		},
		{
			// GnomeStronghold.Agility.js:62-72.
			ObjectIDs: []int{23557, 23558}, Index: 4, Level: 1, XPtenths: 100,
			Route:    []game.Location{loc(2477, 3420, 2)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			StartMsg: obstacleMsgPlain("You carefully cross the tightrope."),
			Steps:    balance(loc(2483, 3420, -1)),
		},
		{
			// GnomeStronghold.Agility.js:73-82.
			ObjectIDs: []int{23560, 23561}, Index: 5, Level: 1, XPtenths: 65,
			StartMsg: obstacleMsgPlain("You climb down the tree..."),
			EndMsg:   obstacleMsgPlain("You land on the ground."),
			Steps:    climb(loc(2487, 3420, 0), Anim["CLIMB_DOWN"], 1),
		},
		{
			// GnomeStronghold.Agility.js:83-91.
			ObjectIDs: []int{23135}, Index: 6, Level: 1, XPtenths: 100,
			StartMsg: obstacleMsgPlain("You climb the netting..."),
			StepsFn: func(ctx *stepContext) []step {
				return climb(loc(ctxPos(ctx).X, 3427, 0), Anim["CLIMB_UP"], 1)
			},
		},
		{
			// GnomeStronghold.Agility.js:92-101.
			ObjectIDs: []int{23138}, Index: 7, Level: 1, XPtenths: 75,
			Route:    []game.Location{loc(2484, 3430, 0)},
			StartMsg: obstacleMsgPlain("You pull yourself through the pipes..."),
			StepsFn:  gnomePipe,
		},
		{
			// GnomeStronghold.Agility.js:102-110.
			ObjectIDs: []int{23139}, Index: 7, Level: 1, XPtenths: 75,
			Route:    []game.Location{loc(2487, 3430, 0)},
			StartMsg: obstacleMsgPlain("You pull yourself through the pipes..."),
			StepsFn:  gnomePipe,
		},
	},
}

// ---- Shayzien Basic ----
// ShayzienBasic.Agility.js. The ladder, monkeybars and first
// tightrope are shared with the advanced course.

// shayzienMonkeybars is monkeybars(end, landing)
// (ShayzienBasic.Agility.js:28-42, rsprox 1632).
func shayzienMonkeybars(end, landing game.Location) []step {
	return []step{
		sWait(2),
		sAnim(Anim["MONKEY_BARS_JUMP"], 0),
		sSound(2474, 0, 0),
		sSound(2470, 9, 0),
		sRender(Anim["MONKEY_BARS_CROSS"]),
		sWalk(end),
		sRenderNil(),
		sAnim(Anim["MONKEY_BARS_DROP"], 0),
		sSound(2473, 0, 0),
		sWait(1),
		sTeleLoc(landing),
	}
}

var shayzienBasicCourse = &course{
	// ShayzienBasic.Agility.js:45-63.
	Key: "shayzien-basic", Name: "Shayzien Basic Agility Course", Level: 1, LapXPtenths: 1535,
	Helper: 21, LootSource: 62, PetBase: 31804, ProgressVarbit: 12334,
	DiaryTask: "kourend:do-a-lap-of-either-tier-of-the-shayzien-agility",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(1553, 3632, 3), loc(1539, 3633, 2), loc(1524, 3636, 2)},
	},
	Obstacles: []*obstacleEntry{
		{
			// ShayzienBasic.Agility.js:65-72.
			ObjectIDs: []int{42209}, Index: 1, Level: 1, XPtenths: 55,
			Route: []game.Location{loc(1554, 3630, 0)},
			Steps: append([]step{sFaceDir("north"), sWait(1)},
				climb(loc(1554, 3632, 3), Anim["CLIMB_UP"], 1)...),
		},
		{
			// ShayzienBasic.Agility.js:73-80.
			ObjectIDs: []int{42211}, Index: 2, Level: 1, XPtenths: 80,
			Route: []game.Location{loc(1553, 3633, 3)},
			Steps: shayzienMonkeybars(loc(1541, 3633, -1), loc(1541, 3633, 2)),
		},
		{
			// ShayzienBasic.Agility.js:81-97.
			ObjectIDs: []int{42212}, Index: 3, Level: 1, XPtenths: 90,
			Route:    []game.Location{loc(1537, 3633, 2)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: joinSteps(
				[]step{sWait(1)},
				balance(loc(1536, 3633, -1)),
				[]step{sSound(2495, 3, 0)},
				balance(loc(1533, 3633, -1)),
				[]step{sSound(2495, 4, 0)},
				balance(loc(1528, 3633, -1)),
			),
		},
		{
			// ShayzienBasic.Agility.js:98-117.
			ObjectIDs: []int{42213}, Index: 4, Level: 1, XPtenths: 70,
			Route: []game.Location{loc(1523, 3639, 2)},
			Steps: []step{
				sFaceDir("north"),
				sAnim(Anim["MONKEY_BARS_JUMP"], 0),
				sSound(2474, 0, 0),
				sWait(1),
				sTele(1523, 3640, 3),
				sRender(Anim["MONKEY_BARS_CROSS"]),
				sWalk(loc(1523, 3643, -1)),
				sRenderNil(),
				sAnim(Anim["MONKEY_BARS_DROP"], 0),
				sSound(2473, 0, 0),
			},
		},
		{
			// ShayzienBasic.Agility.js:118-126.
			ObjectIDs: []int{42214}, Index: 5, Level: 1, XPtenths: 90,
			Route:    []game.Location{loc(1524, 3644, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: joinSteps(
				[]step{sSound(2495, 3, 0)},
				balance(loc(1537, 3644, -1)),
				[]step{sTele(1538, 3644, 2)},
			),
		},
		{
			// ShayzienBasic.Agility.js:127-135.
			ObjectIDs: []int{42215}, Index: 6, Level: 1, XPtenths: 90,
			Route:    []game.Location{loc(1540, 3644, 2)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: joinSteps(
				[]step{sSound(2495, 3, 0)},
				balance(loc(1552, 3644, -1)),
			),
		},
		{
			// ShayzienBasic.Agility.js:136-143.
			ObjectIDs: []int{42216}, Index: 7, Level: 1, XPtenths: 1060,
			Route: []game.Location{loc(1554, 3642, 2)},
			Steps: []step{
				sFaceDir("south"),
				sAnim(Anim["LEAP"], 15),
				sWait(1),
				sTele(1554, 3639, 0),
				sAnim(Anim["LAND"], 0),
			},
		},
	},
}

// ---- Draynor Rooftop ----
// DraynorRooftop.Agility.js (rsprox 91, 1718, 1723; rev 241/242 laps).

var draynorCourse = &course{
	// DraynorRooftop.Agility.js:14-31.
	Key: "draynor", Name: "Draynor Village Rooftop", Level: 1, LapXPtenths: 1200,
	Helper: 3, LootSource: 22, PetBase: 33005,
	DiaryTask: "lumbridge:complete-a-lap-of-the-draynor-village-agility-co",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3098, 3281, 3), loc(3091, 3275, 3), loc(3093, 3266, 3), loc(3100, 3257, 3)},
	},
	Obstacles: []*obstacleEntry{
		{
			// DraynorRooftop.Agility.js:33-39.
			ObjectIDs: []int{11404}, Index: 1, Level: 1, XPtenths: 50,
			Steps: []step{
				sWait(1),
				sAnim(Anim["CLIMB_UP"], 15),
				sWait(2),
				sTele(3102, 3279, 3),
			},
		},
		{
			// DraynorRooftop.Agility.js:40-57.
			ObjectIDs: []int{11405}, Index: 2, Level: 1, XPtenths: 80,
			Route:    []game.Location{loc(3099, 3277, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sWait(1),
				sWalk(loc(3098, 3277, -1)),
				sSound(2495, 3, 0),
				sWalk(loc(3094, 3277, -1)),
				sSound(2495, 3, 0),
				sWalkArrive(loc(3090, 3277, -1), loc(3090, 3276, -1)),
			},
		},
		{
			// DraynorRooftop.Agility.js:58-71.
			ObjectIDs: []int{11406}, Index: 3, Level: 1, XPtenths: 70,
			Route:    []game.Location{loc(3091, 3276, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sWait(1),
				sWalk(loc(3092, 3276, -1)),
				sSound(2495, 7, 0),
				sWalkArrive(loc(3092, 3266, -1)),
			},
		},
		{
			// DraynorRooftop.Agility.js:72-87.
			ObjectIDs: []int{11430}, Index: 4, Level: 1, XPtenths: 70,
			Route:    []game.Location{loc(3089, 3265, 3)},
			RenderID: intPtr(Anim["LEDGE_WALK"]),
			Steps: []step{
				sWait(1),
				sAnim(Anim["LEDGE_TURN"], 0),
				sWalk(loc(3089, 3264, -1)),
				sSound(2451, 3, 0),
				sWalk(loc(3089, 3262, -1), loc(3088, 3261, -1)),
				sAnim(Anim["LEDGE_TURN_BACK"], 0),
			},
		},
		{
			// DraynorRooftop.Agility.js:88-95.
			ObjectIDs: []int{11630}, Index: 5, Level: 1, XPtenths: 100,
			Route: []game.Location{loc(3088, 3257, 3)},
			Steps: wallScramble(loc(3088, 3256, -1), loc(3088, 3255, -1), 2),
		},
		{
			// DraynorRooftop.Agility.js:96-103.
			ObjectIDs: []int{11631}, Index: 6, Level: 1, XPtenths: 40,
			Route: []game.Location{loc(3094, 3255, 3)},
			Steps: gapJump(loc(3096, 3256, 3), locPtr(3096, 3256, -1), 0, 1),
		},
		{
			// DraynorRooftop.Agility.js:104-120.
			ObjectIDs: []int{11632}, Index: 7, Level: 1, XPtenths: 790,
			Route: []game.Location{loc(3101, 3261, 3)},
			Steps: joinSteps(
				leap(loc(3102, 3261, 1), leapOpts{Windup: 1, Land: Anim["LAND"]}),
				[]step{sWait(1), sAnim(resetAnimation, 0)},
				leap(loc(3103, 3261, 0), leapOpts{Windup: 1, Land: Anim["LAND"]}),
				[]step{sComplete(), sWait(1)},
			),
		},
	},
}

// ---- Al Kharid Rooftop ----
// AlKharidRooftop.Agility.js (rsprox 1858). All XP is on the
// obstacles (no lap bonus).

// alKharidFallTo is fallTo(tile) (AlKharidRooftop.Agility.js:19-27).
func alKharidFallTo(tile game.Location) []step {
	return []step{
		sTeleLoc(tile),
		sAnim(1332, 0),
		sSound(2455, 0, 0),
		sSound(519, 0, 20),
		sHitRange(1, 5),
	}
}

// alKharidZipSlide is zipSlide() (AlKharidRooftop.Agility.js:30-36).
func alKharidZipSlide() []step {
	steps := []step{}
	for x := 3304; x <= 3314; x++ {
		anim := 0
		if x == 3304 {
			anim = Anim["ZIPLINE_SLIDE"]
		}
		speed := [2]int{0, 30}
		if x == 3314 {
			speed = [2]int{0, 15}
		}
		steps = append(steps, sMove(loc(x, 3163, -1), anim, 0, speed, "east", -1))
	}
	return steps
}

var alKharidCourse = &course{
	// AlKharidRooftop.Agility.js:38-54.
	Key: "alkharid", Name: "Al Kharid Rooftop", Level: 20, LapXPtenths: 2160,
	Helper: 4, LootSource: 23, PetBase: 26648,
	DiaryTask: "lumbridge:complete-a-lap-of-the-al-kharid-agility-course",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3275, 3186, 3), loc(3267, 3170, 3), loc(3290, 3162, 3), loc(3317, 3161, 1), loc(3303, 3189, 3)},
	},
	Obstacles: []*obstacleEntry{
		{
			// AlKharidRooftop.Agility.js:56-63.
			ObjectIDs: []int{11633}, Index: 1, Level: 20, XPtenths: 120,
			Steps: []step{
				sWait(1),
				sFaceDir("south"),
				sAnim(Anim["CLIMB_UP"], 15),
				sWait(2),
				sTele(3273, 3192, 3),
			},
		},
		{
			// AlKharidRooftop.Agility.js:64-81.
			ObjectIDs: []int{14398}, Index: 2, Level: 20, XPtenths: 360,
			Route:    []game.Location{loc(3272, 3182, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sFaceDir("south"),
				sWait(1),
				sWalk(loc(3272, 3181, -1)),
				sSound(2495, 6, 0),
				sWalkArrive(loc(3272, 3172, -1)),
			},
			Fail: &failBranch{XPTenths: 0, Steps: alKharidFallTo(loc(3272, 3177, 0))},
		},
		{
			// AlKharidRooftop.Agility.js:82-98.
			ObjectIDs: []int{14402}, Index: 3, Level: 20, XPtenths: 480,
			Route: []game.Location{loc(3266, 3166, 3)},
			Steps: []step{
				sFaceDir("east"),
				sWait(1),
				sMsgSpam("You begin an almighty run-up..."),
				sMove(loc(3269, 3166, -1), Anim["RUN_UP"], 0, [2]int{0, 30}, "east", -1),
				sMsgSpam("You gained enough momentum to swing to the other side!"),
				sComplete(),
				sMove(loc(3284, 3166, -1), Anim["ROPE_SWING"], 0, [2]int{0, 60}, "east", 2),
			},
		},
		{
			// AlKharidRooftop.Agility.js:99-122.
			ObjectIDs: []int{14403}, Index: 4, Level: 20, XPtenths: 480,
			Route: []game.Location{loc(3301, 3163, 3)},
			Steps: joinSteps(
				[]step{
					sFaceDir("east"),
					sWait(1),
					sAnim(Anim["LEAP"], 10),
					sWait(1),
					sTele(3303, 3163, 1),
					sAnim(Anim["ZIPLINE_GRIP"], 0),
					sSound(1933, 0, 0),
					sSound(1934, 0, 15),
					sWait(1),
				},
				alKharidZipSlide(),
				[]step{
					sAnim(resetAnimation, 0),
					sWalkArrive(loc(3315, 3163, -1)),
				},
			),
		},
		{
			// AlKharidRooftop.Agility.js:123-143.
			ObjectIDs: []int{14404}, Index: 5, Level: 20, XPtenths: 120,
			Route: []game.Location{loc(3318, 3165, 1)},
			Steps: []step{
				sSound(2468, 0, 10),
				sMove(loc(3318, 3169, -1), Anim["JUMP_SHORT"], 20, [2]int{35, 49}, "north", 2),
				sSound(2459, 0, 35),
				sMove(loc(3318, 3170, -1), Anim["HANG_SWING"], 0, [2]int{34, 42}, "east", 2),
				sSound(2459, 0, 35),
				sMove(loc(3317, 3174, -1), Anim["HANG_SWING_QUICK"], 0, [2]int{34, 52}, "north", 2),
				sTele(3317, 3174, 2),
				sAnim(Anim["LAND"], 0),
				sSound(2455, 0, 0),
				sWait(1),
			},
		},
		{
			// AlKharidRooftop.Agility.js:144-150.
			ObjectIDs: []int{11634}, Index: 6, Level: 20, XPtenths: 60,
			Steps: []step{
				sWait(1),
				sFaceDir("north"),
				sAnim(Anim["CLIMB_UP"], 15),
				sWait(2),
				sTele(3316, 3180, 3),
			},
		},
		{
			// AlKharidRooftop.Agility.js:151-167.
			ObjectIDs: []int{14409}, Index: 7, Level: 20, XPtenths: 180,
			Route:    []game.Location{loc(3313, 3185, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sWalk(loc(3313, 3186, -1)),
				sSound(2495, 6, 0),
				sWalkArrive(loc(3302, 3186, -1)),
			},
		},
		{
			// AlKharidRooftop.Agility.js:168-185.
			ObjectIDs: []int{14399}, Index: 8, Level: 20, XPtenths: 360,
			Route: []game.Location{loc(3300, 3192, 3)},
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sFace(3299, 3194),
				sAnim(Anim["LEAP"], 0),
				sSound(2462, 0, 15),
				sWait(1),
				sTele(3299, 3194, 0),
			},
		},
	},
}

// ---- Varrock Rooftop ----
// VarrockRooftop.Agility.js (rsprox 339, 3154; rev 241/242 laps).

// varrockWallStart is wallStart() (VarrockRooftop.Agility.js:29-35).
func varrockWallStart() []step {
	return []step{
		sMove(loc(3193, 3416, -1), Anim["RUN_UP"], 15, [2]int{15, 45}, "west", -1),
		sSound(2468, 0, 20),
		sMove(loc(3190, 3414, -1), Anim["JUMP_SHORT"], 20, [2]int{25, 30}, "west", -1),
	}
}

// varrockFallTo is fallTo(tile, hit) (VarrockRooftop.Agility.js:38-40).
func varrockFallTo(tile game.Location, hit step) []step {
	return []step{
		sTeleLoc(tile),
		sAnim(1332, 0),
		sSound(2455, 0, 0),
		hurt(),
		hit,
	}
}

var varrockWallHolds = []game.Location{
	loc(3190, 3413, -1), loc(3190, 3412, -1), loc(3190, 3411, -1), loc(3190, 3410, -1),
}

// varrockShimmy is shimmyAlongWall() (VarrockRooftop.Agility.js:46-69).
func varrockShimmy() []step {
	steps := varrockWallStart()
	for _, hold := range varrockWallHolds {
		steps = append(steps,
			sSound(2459, 0, 35),
			sMove(hold, Anim["HANG_SWING"], 0, [2]int{34, 52}, "west", 2),
		)
	}
	steps = append(steps,
		sSound(2459, 0, 35),
		sMove(loc(3190, 3409, -1), Anim["HANG_SWING_QUICK"], 0, [2]int{34, 52}, "west", 2),
		sAnim(Anim["LEDGE_TURN"], 0),
		sRender(Anim["LEDGE_WALK"]),
		sWait(1),
		sSound(2451, 2, 0),
		sWalk(loc(3190, 3408, -1)),
		sSound(2451, 2, 0),
		sWalk(loc(3190, 3407, -1)),
		sRenderNil(),
		sSound(2468, 0, 0),
		sMove(loc(3192, 3406, -1), Anim["JUMP"], 0, [2]int{5, 30}, "east", -1),
		sTele(3192, 3406, 3),
		sWait(1),
	)
	return steps
}

// varrockFallOffWall is fallOffWall() (VarrockRooftop.Agility.js:77-90).
func varrockFallOffWall() []step {
	steps := varrockWallStart()
	for _, hold := range varrockWallHolds[:3] {
		steps = append(steps,
			sSound(2459, 0, 35),
			sMove(hold, Anim["HANG_SWING"], 0, [2]int{34, 52}, "west", 2),
		)
	}
	steps = append(steps,
		sMove(varrockWallHolds[3], 1123, 0, [2]int{34, 52}, "west", 2),
		sTele(3190, 3410, 0),
		sSound(2455, 0, 0),
		hurt(),
		sHitPct(6, 2, 5),
	)
	return steps
}

var varrockCourse = &course{
	// VarrockRooftop.Agility.js:92-109.
	Key: "varrock", Name: "Varrock Rooftop", Level: 30, LapXPtenths: 2697,
	Helper: 7, LootSource: 24, PetBase: 24410,
	DiaryTask: "varrock:complete-a-lap-of-the-varrock-agility-course",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3186, 3395, 3), loc(3195, 3416, 1), loc(3193, 3395, 3), loc(3220, 3402, 3), loc(3238, 3408, 3)},
	},
	Obstacles: []*obstacleEntry{
		{
			// VarrockRooftop.Agility.js:111-127.
			ObjectIDs: []int{14412}, Index: 1, Level: 30, XPtenths: 135,
			StepsFn: func(ctx *stepContext) []step {
				return []step{
					ctxFaceLoc(ctx),
					sWait(1),
					sAnim(Anim["CLIMB_UP"], 15),
					sWait(2),
					sTele(3220, 3414, 3),
					sAnim(Anim["GRAB_LEDGE"], 0),
					sSound(2468, 0, 0),
					sWait(1),
					sMove(loc(3219, 3414, -1), 0, 0, [2]int{17, 26}, "west", -1),
				}
			},
		},
		{
			// VarrockRooftop.Agility.js:128-166.
			ObjectIDs: []int{14413}, Index: 2, Level: 30, XPtenths: 230,
			Steps: []step{
				sWait(1),
				sSound(2461, 0, 0),
				sMove(loc(3212, 3414, -1), Anim["JUMP"], 0, [2]int{15, 30}, "west", -1),
				sSound(2461, 0, 15),
				sMove(loc(3210, 3414, -1), Anim["JUMP"], 15, [2]int{30, 45}, "west", 0),
				sWait(1),
				sAreaSound(413, 3211, 3414, 3, 5),
				sWait(1),
				sTele(3210, 3414, 3),
				sSound(2461, 0, 0),
				sMove(loc(3208, 3414, -1), Anim["JUMP"], 0, [2]int{15, 30}, "west", 2),
			},
			Fail: &failBranch{
				XPTenths: 0, Low: 198, High: 322,
				StepsFn: func(ctx *stepContext) []step {
					return joinSteps(
						[]step{
							sWait(1),
							sSound(2461, 0, 0),
							sMove(loc(3212, 3414, -1), Anim["JUMP"], 0, [2]int{15, 30}, "west", -1),
							sAnim(Anim["BALANCE_FALL"], 0),
							sSound(2493, 10, 0),
							sWait(1),
						},
						varrockFallTo(loc(3212, 3414, 0), sHitPct(7, 3, 8)),
					)
				},
			},
		},
		{
			// VarrockRooftop.Agility.js:167-174.
			ObjectIDs: []int{14414}, Index: 3, Level: 30, XPtenths: 190,
			Route: []game.Location{loc(3201, 3416, 3)},
			Steps: gapJump(loc(3197, 3416, 1), locPtr(3197, 3416, -1), 0, 1),
		},
		{
			// VarrockRooftop.Agility.js:175-185.
			ObjectIDs: []int{14832}, Index: 4, Level: 30, XPtenths: 280,
			Route: []game.Location{loc(3194, 3416, 1)},
			Steps: varrockShimmy(),
			Fail:  &failBranch{XPTenths: 0, Low: 184, High: 338, Steps: varrockFallOffWall()},
		},
		{
			// VarrockRooftop.Agility.js:186-195.
			ObjectIDs: []int{14833}, Index: 5, Level: 30, XPtenths: 100,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return append([]step{sFace(pos.X, pos.Y-3)},
					wallScramble(loc(pos.X, pos.Y-3, 3), loc(pos.X, pos.Y-4, 3), 2)...)
			},
		},
		{
			// VarrockRooftop.Agility.js:196-214.
			ObjectIDs: []int{14834}, Index: 6, Level: 30, XPtenths: 245,
			Steps: []step{
				sWait(1),
				sFace(3215, 3399),
				sAnim(Anim["RUN_UP"], 0),
				sWait(1),
				sSound(2461, 0, 15),
				sMove(loc(3215, 3399, -1), Anim["TABLE_LEAP"], 15, [2]int{20, 50}, "east", 2),
				sSound(2468, 0, 0),
				sMove(loc(3217, 3399, -1), Anim["JUMP_SHORT"], 0, [2]int{5, 10}, "east", -1),
				sAnim(Anim["GRAB_LEDGE"], 0),
				sMove(loc(3218, 3399, -1), 0, 0, [2]int{18, 27}, "east", -1),
			},
		},
		{
			// VarrockRooftop.Agility.js:215-222.
			ObjectIDs: []int{14835}, Index: 7, Level: 30, XPtenths: 45,
			Route: []game.Location{loc(3232, 3402, 3)},
			Steps: gapJump(loc(3236, 3403, 3), locPtr(3236, 3403, -1), 0, 1),
		},
		{
			// VarrockRooftop.Agility.js:223-233.
			ObjectIDs: []int{14836}, Index: 8, Level: 30, XPtenths: 35,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return []step{
					sWait(1),
					sSound(1936, 0, 0),
					sMove(loc(pos.X, pos.Y+2, 3), Anim["JUMP_HURDLE"], 0, [2]int{8, 50}, "north", 2),
				}
			},
		},
		{
			// VarrockRooftop.Agility.js:234-254.
			ObjectIDs: []int{14841}, Index: 9, Level: 30, XPtenths: 1437,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return []step{
					sWait(1),
					sSound(2461, 0, 0),
					sMove(loc(pos.X, pos.Y+1, 3), Anim["JUMP"], 0, [2]int{15, 30}, "north", -1),
					sAnim(Anim["LEAP"], 15),
					sSound(2462, 0, 15),
					sWait(1),
					sTele(pos.X, pos.Y+2, 0),
					sAnim(Anim["LAND"], 0),
					sComplete(),
					sWait(1),
				}
			},
		},
	},
}

// ---- Agility Pyramid ----
// AgilityPyramid.Agility.js (rsprox 2932, 1757). lapXp 0: XP is
// per-obstacle plus the doorway completion min(1000, 300+8*level).

var pyramidRot = [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

func pyramidOnTopSquare(y int) bool { return y >= 4686 && y <= 4709 }

// pyramidHigher / pyramidLower are higherTile / lowerTile
// (AgilityPyramid.Agility.js:37-50).
func pyramidHigher(x, y, z int) game.Location {
	if z == 3 {
		return loc(x-320, y+1856, 2)
	}
	return loc(x, y, z+1)
}

func pyramidLower(x, y, z int) game.Location {
	if z == 2 && pyramidOnTopSquare(y) {
		return loc(x+320, y-1856, 3)
	}
	return loc(x, y, z-1)
}

// pyramidLevelOf is pyramidLevel (AgilityPyramid.Agility.js:53-55).
func pyramidLevelOf(l game.Location) int {
	if pyramidOnTopSquare(l.Y) {
		return l.Z + 2
	}
	return l.Z
}

func pyramidLevelStep(l game.Location) step {
	return sVarbit(pyramidLevelVarbit, pyramidLevelOf(l))
}

func pyramidTurned(face, quarterTurns int) [2]int {
	return pyramidRot[(face+quarterTurns)%4]
}

// pyramidToward is toward() (AgilityPyramid.Agility.js:70-84).
// NOTE: TS uses the object's size (sizeX/sizeY); the Go
// GameObject seam exposes no size, so 1x1 is assumed.
func pyramidToward(ctx *stepContext) [2]int {
	obj := ctxObjLoc(ctx)
	pos := ctxPos(ctx)
	if pos.X >= obj.X && pos.X < obj.X+1 {
		if pos.Y < obj.Y {
			return [2]int{0, 1}
		}
		return [2]int{0, -1}
	}
	if pos.Y >= obj.Y && pos.Y < obj.Y+1 {
		if pos.X < obj.X {
			return [2]int{1, 0}
		}
		return [2]int{-1, 0}
	}
	dx := signInt(obj.X - pos.X)
	dy := signInt(obj.Y - pos.Y)
	if absInt(obj.X-pos.X) >= absInt(obj.Y-pos.Y) {
		if dx == 0 {
			dx = 1
		}
		return [2]int{dx, 0}
	}
	if dy == 0 {
		dy = 1
	}
	return [2]int{0, dy}
}

func ctxObjFace(ctx *stepContext) int {
	if ctx == nil || ctx.Object == nil {
		return 0
	}
	return ctx.Object.Face()
}

// pyramidEdgeParams are an edgeCrossing's arguments
// (AgilityPyramid.Agility.js:97-150). startMsg/endMsg are the
// crossing's own start/end lines (the ledge has them; the wall
// gap says nothing).
type pyramidEdgeParams struct {
	startAnim, slideAnim, finishAnim, fallAnim int
	sound                                      step
	damage                                     int
	startMsg, endMsg                           obstacleMessage
}

func pyramidEdgeSteps(p pyramidEdgeParams) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		d := pyramidTurned(ctxObjFace(ctx), 1)
		pos := ctxPos(ctx)
		return []step{
			sFace(pos.X+d[0]*5, pos.Y+d[1]*5),
			sAnim(p.startAnim, 0),
			p.sound,
			sWait(1),
			sRender(p.slideAnim),
			sWalk(loc(pos.X+d[0]*5, pos.Y+d[1]*5, -1)),
			sRenderNil(),
			sAnim(p.finishAnim, 0),
		}
	}
}

func pyramidEdgeFail(p pyramidEdgeParams) *failBranch {
	return &failBranch{
		BaseChance: 75, NeverFailLevel: 70, XPTenths: 0,
		// AgilityPyramid.Agility.js:125 (edgeCrossing's fail
		// end, shared by the ledge and the wall gap).
		EndMsg: obstacleMsgPlain("You slip and fall to the level below."),
		StepsFn: func(ctx *stepContext) []step {
			face := ctxObjFace(ctx)
			d := pyramidTurned(face, 1)
			f := pyramidRot[face]
			pos := ctxPos(ctx)
			slipX, slipY := pos.X+d[0]*2, pos.Y+d[1]*2
			below := pyramidLower(slipX+f[0]*2, slipY+f[1]*2, pos.Z)
			return []step{
				sFace(pos.X+d[0]*5, pos.Y+d[1]*5),
				sAnim(p.startAnim, 0),
				p.sound,
				sWait(1),
				sRender(p.slideAnim),
				sWalk(loc(slipX, slipY, -1)),
				sRenderNil(),
				sAnim(p.fallAnim, 0),
				sWait(1),
				sMove(below, 0, 0, [2]int{0, 30}, "", -1),
				pyramidLevelStep(below),
				sHitFlat(p.damage),
			}
		},
	}
}

// pyramidPlankSteps / pyramidPlankFail are plankCrossing()
// (AgilityPyramid.Agility.js:152-194).
func pyramidPlankSteps(ctx *stepContext) []step {
	d := pyramidTurned(ctxObjFace(ctx), 2)
	pos := ctxPos(ctx)
	return []step{
		sSound(2470, 3, 0),
		sWalk(loc(pos.X+d[0]*5, pos.Y+d[1]*5, -1)),
	}
}

func pyramidPlankFail() *failBranch {
	return &failBranch{
		BaseChance: 75, NeverFailLevel: 70, XPTenths: 0,
		StepsFn: func(ctx *stepContext) []step {
			face := ctxObjFace(ctx)
			d := pyramidTurned(face, 2)
			f := pyramidTurned(face, 1)
			pos := ctxPos(ctx)
			slipX, slipY := pos.X+d[0]*2, pos.Y+d[1]*2
			below := loc(slipX+f[0]*2, slipY+f[1]*2, pos.Z-1)
			return []step{
				sSound(2470, 3, 0),
				sWalk(loc(slipX, slipY, -1)),
				sRenderNil(),
				sAnim(Anim["BALANCE_FALL"], 0),
				sWait(1),
				sMove(below, 0, 0, [2]int{0, 30}, "", -1),
				pyramidLevelStep(below),
				sHitFlat(10),
			}
		},
	}
}

// pyramidJumpStart is JUMP_START (AgilityPyramid.Agility.js:196).
var pyramidJumpStart = []step{
	sWait(1),
	sMsgSpam("You jump the gap..."),
	sSound(2465, 0, 20),
}

// pyramidJumpGapSteps / pyramidJumpGapFail are jumpGap()
// (AgilityPyramid.Agility.js:198-247).
func pyramidJumpGapSteps(ctx *stepContext) []step {
	d := pyramidToward(ctx)
	pos := ctxPos(ctx)
	return joinSteps(pyramidJumpStart,
		[]step{sMove(loc(pos.X+d[0]*3, pos.Y+d[1]*3, -1), Anim["PYRAMID_JUMP"], 20, [2]int{53, 85}, "", 3)})
}

func pyramidJumpGapFail() *failBranch {
	return &failBranch{
		BaseChance: 75, NeverFailLevel: 75, XPTenths: 0,
		// AgilityPyramid.Agility.js:217 (jumpGap's fail end).
		EndMsg: obstacleMsgPlain("... and miss your footing."),
		StepsFn: func(ctx *stepContext) []step {
			face := ctxObjFace(ctx)
			d := pyramidToward(ctx)
			f := pyramidRot[face]
			pos := ctxPos(ctx)
			below := pyramidLower(pos.X+d[0]+f[0]*2, pos.Y+d[1]+f[1]*2, pos.Z)
			return joinSteps(pyramidJumpStart,
				[]step{
					sAnim(Anim["PYRAMID_JUMP_FALL"], 0),
					sMove(loc(pos.X+d[0], pos.Y+d[1], -1), 0, 0, [2]int{0, 30}, "", -1),
					sWait(5),
					sAnim(resetAnimation, 0),
					sTeleLoc(below),
					pyramidLevelStep(below),
					sHitFlat(8),
				})
		},
	}
}

// pyramidTakeTop is takePyramidTop (AgilityPyramid.Agility.js:249-264).
// The diary:task emit comes first (TS line 240: it fires even when
// the top is already taken); the item, attribute, messages and top
// varbit are all done here. PYRAMID_TOP is ItemIdentifiers.PYRAMID_TOP = 6970.
func pyramidTakeTop(ctx *stepContext) {
	p := ctx.Player
	if p == nil {
		return
	}
	// Climbing up is the Desert diary's medium task (rsprox 1757).
	if plugin != nil && plugin.emit != nil {
		plugin.emit("diary:task", &DiaryTaskEvent{Player: p, Diary: "desert", Task: "climb-to-the-summit-of-the-agility-pyramid"})
	}
	if p.GetAttribute(attrPyramidTop) == true {
		message(p, "You find nothing on top of the pyramid.")
		return
	}
	if p.Inventory().IsFull() {
		message(p, "You don't have enough inventory space to pick up this item.")
		return
	}
	p.Inventory().Adds(6970, 1)
	p.SetAttribute(attrPyramidTop, true)
	if p.Session != nil {
		if w, ok := p.Session.(varbitSender); ok {
			w.SendVarbit(pyramidTopVarbit, 1)
		}
	}
	itembox(p, 6970, "You find a golden pyramid!")
}

// pyramidLeave is leavePyramid (AgilityPyramid.Agility.js:303-307):
// out through the doorway, the top can be taken again.
func pyramidLeave(ctx *stepContext) {
	if ctx == nil || ctx.Player == nil || plugin == nil {
		return
	}
	plugin.leavePyramid(ctx.Player)
}

// pyramidStairsLandings is STAIRS_UP_LANDINGS
// (AgilityPyramid.Agility.js:312-318).
var pyramidStairsLandings = map[game.Location]game.Location{
	loc(3354, 2831, 0): loc(3355, 2833, 1),
	loc(3356, 2833, 1): loc(3356, 2835, 2),
	loc(3358, 2835, 2): loc(3358, 2837, 3),
	loc(3360, 2837, 3): loc(3041, 4695, 2),
	loc(3042, 4695, 2): loc(3043, 4697, 3),
}

// pyramidStairsSteps is stairs() (AgilityPyramid.Agility.js:328-344).
func pyramidStairsSteps(up bool) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		pos := ctxPos(ctx)
		var tile game.Location
		if up {
			if l, ok := pyramidStairsLandings[ctxObjLoc(ctx)]; ok {
				tile = l
			} else {
				tile = pyramidHigher(pos.X, pos.Y+3, pos.Z)
			}
		} else {
			tile = pyramidLower(pos.X, pos.Y-3, pos.Z)
		}
		return []step{sTeleLoc(tile), pyramidLevelStep(tile)}
	}
}

// pyramidStoneEntries is stoneBlocks() (AgilityPyramid.Agility.js:380-415):
// one entry per tile of each 2-tile row (the TS ByTile index is
// per tile). The onward row throws the player two tiles on; the
// backward row always falls for 1 damage.
func pyramidStoneEntries(varbit, bx, by, bz, face, fallX, fallY, fallZ int) []*obstacleEntry {
	dx, dy := pyramidRot[face][0], pyramidRot[face][1]
	z := bz + 1
	tiles := [][2]int{{bx, by}, {bx + 1, by}, {bx, by + 1}, {bx + 1, by + 1}}
	depth := func(t [2]int) int { return (t[0]-bx)*dx + (t[1]-by)*dy }
	near := depth(tiles[0])
	for _, t := range tiles[1:] {
		if depth(t) < near {
			near = depth(t)
		}
	}
	fall := loc(fallX, fallY, fallZ)
	falls := func(damage int) []step {
		return []step{
			sVarbit(varbit, 1),
			sSound(1396, 0, 0),
			sAnim(Anim["FREE_FALL"], 0),
			sWait(1),
			sTeleLoc(fall),
			pyramidLevelStep(fall),
			sVarbit(varbit, 0),
			sHitFlat(damage),
		}
	}
	entries := []*obstacleEntry{}
	for _, t := range tiles {
		if depth(t) != near {
			continue
		}
		at := loc(t[0], t[1], z)
		entries = append(entries, &obstacleEntry{
			At: &at, Index: 0, Level: 30, XPtenths: 120,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return []step{
					sVarbit(varbit, 1),
					sSound(1396, 0, 0),
					sSound(2455, 0, 25),
					sMove(loc(pos.X+dx*2, pos.Y+dy*2, -1), 1115, 0, [2]int{10, 30}, "", 1),
					sVarbit(varbit, 0),
				}
			},
			Fail: &failBranch{BaseChance: 75, NeverFailLevel: 70, XPTenths: 0, Steps: falls(6)},
		})
	}
	for _, t := range tiles {
		if depth(t) != near+1 {
			continue
		}
		at := loc(t[0], t[1], z)
		entries = append(entries, &obstacleEntry{
			At: &at, Index: 0, Level: 30, XPtenths: 0, Steps: falls(1),
		})
	}
	return entries
}

var pyramidLedge = pyramidEdgeParams{
	startAnim: Anim["LEDGE_TURN"], slideAnim: Anim["LEDGE_WALK"],
	finishAnim: Anim["LEDGE_TURN_BACK"], fallAnim: Anim["PYRAMID_LEDGE_FALL"],
	sound:  sSound(2451, 5, 0),
	damage: 10,
	// AgilityPyramid.Agility.js:349-350.
	startMsg: obstacleMsgSpam("You put your foot on the ledge and try to edge across..."),
	endMsg:   obstacleMsgSpam("You skillfully edge across the gap."),
}

var pyramidWallGap = pyramidEdgeParams{
	startAnim: Anim["PYRAMID_GAP_START"], slideAnim: Anim["PYRAMID_GAP_SLIDE"],
	finishAnim: Anim["PYRAMID_GAP_FINISH"], fallAnim: Anim["PYRAMID_GAP_FALL"],
	sound:  sSound(2450, 0, 0),
	damage: 8,
}

// pyramidDoorwayXP is completionXp (AgilityPyramid.Agility.js:309-312):
// min(1000, 300+8*level) WHOLE XP. The doorway obstacle's
// XPtenths stays 0 (a per-player level function has no field);
// the doorway entries carry XPFn paying this in tenths.
func pyramidDoorwayXP(agilityLevel int) int {
	xp := 300 + 8*agilityLevel
	if xp > 1000 {
		return 1000
	}
	return xp
}

var pyramidCourse = &course{
	// AgilityPyramid.Agility.js:416-424.
	Key: "pyramid", Name: "Agility Pyramid", Level: 30, LapXPtenths: 0,
	Helper: 6, LootSource: 17, PetBase: 9901, AnyOrder: true,
	Obstacles: joinObstacles(
		[]*obstacleEntry{
			{
				// AgilityPyramid.Agility.js:426 (stairs up).
				// startsLap is context-dependent in TS (up from
				// the ground floor only, :333).
				ObjectIDs: []int{10857}, Index: 0, Level: 30, XPtenths: 0,
				StartsLapFn: func(ctx *stepContext) bool { return ctxPos(ctx).Z == 0 },
				StepsFn:     pyramidStairsSteps(true),
			},
			{
				// AgilityPyramid.Agility.js:427 (stairs down).
				ObjectIDs: []int{10858}, Index: 0, Level: 30, XPtenths: 0,
				StepsFn: pyramidStairsSteps(false),
			},
		},
		// AgilityPyramid.Agility.js:429-433 (stone blocks).
		pyramidStoneEntries(1551, 3354, 2841, 0, 1, 3353, 2842, 0),
		pyramidStoneEntries(1553, 3374, 2835, 0, 3, 3376, 2835, 0),
		pyramidStoneEntries(1552, 3368, 2849, 1, 2, 3368, 2851, 1),
		pyramidStoneEntries(1554, 3048, 4699, 1, 3, 3370, 2843, 3),
		pyramidStoneEntries(1555, 3044, 4699, 2, 2, 3044, 4701, 2),
		[]*obstacleEntry{
			{
				// AgilityPyramid.Agility.js:434-452 (low wall).
				// startsLap: false (:438) — it is index 1 but
				// never starts a lap (the lap starts on the stairs).
				ObjectIDs: []int{10865}, Index: 1, Level: 30, XPtenths: 80,
				StartsLap: boolPtr(false),
				// AgilityPyramid.Agility.js:441.
				EndMsg: obstacleMsgSpam("... and make it over."),
				StepsFn: func(ctx *stepContext) []step {
					d := pyramidToward(ctx)
					pos := ctxPos(ctx)
					return []step{
						sWait(1),
						sMsgSpam("You climb the low wall..."),
						sSound(2453, 0, 30),
						sMove(loc(pos.X+d[0]*2, pos.Y+d[1]*2, -1), Anim["CLIMB_LOW_WALL_PYRAMID"], 30, [2]int{30, 100}, "", 3),
					}
				},
			},
			// AgilityPyramid.Agility.js:454 (ledges, index 2).
			{ObjectIDs: []int{10860}, Index: 2, Level: 30, XPtenths: 520, StartMsg: pyramidLedge.startMsg, EndMsg: pyramidLedge.endMsg, StepsFn: pyramidEdgeSteps(pyramidLedge), Fail: pyramidEdgeFail(pyramidLedge)},
			{ObjectIDs: []int{10886}, Index: 2, Level: 30, XPtenths: 520, StartMsg: pyramidLedge.startMsg, EndMsg: pyramidLedge.endMsg, StepsFn: pyramidEdgeSteps(pyramidLedge), Fail: pyramidEdgeFail(pyramidLedge)},
			{ObjectIDs: []int{10888}, Index: 2, Level: 30, XPtenths: 520, StartMsg: pyramidLedge.startMsg, EndMsg: pyramidLedge.endMsg, StepsFn: pyramidEdgeSteps(pyramidLedge), Fail: pyramidEdgeFail(pyramidLedge)},
			// AgilityPyramid.Agility.js:455 (planks, index 3).
			// Start is the plank's spam line (:160).
			{ObjectIDs: []int{10867}, Index: 3, Level: 30, XPtenths: 564, RenderID: intPtr(Anim["BALANCE_WALK"]), StartMsg: obstacleMsgSpam("You walk carefully across the slippery plank..."), StepsFn: pyramidPlankSteps, Fail: pyramidPlankFail()},
			{ObjectIDs: []int{10868}, Index: 3, Level: 30, XPtenths: 564, RenderID: intPtr(Anim["BALANCE_WALK"]), StartMsg: obstacleMsgSpam("You walk carefully across the slippery plank..."), StepsFn: pyramidPlankSteps, Fail: pyramidPlankFail()},
			// AgilityPyramid.Agility.js:456 (wall gaps, index 4).
			{ObjectIDs: []int{10861}, Index: 4, Level: 30, XPtenths: 564, StepsFn: pyramidEdgeSteps(pyramidWallGap), Fail: pyramidEdgeFail(pyramidWallGap)},
			{ObjectIDs: []int{10882}, Index: 4, Level: 30, XPtenths: 564, StepsFn: pyramidEdgeSteps(pyramidWallGap), Fail: pyramidEdgeFail(pyramidWallGap)},
			{ObjectIDs: []int{10884}, Index: 4, Level: 30, XPtenths: 564, StepsFn: pyramidEdgeSteps(pyramidWallGap), Fail: pyramidEdgeFail(pyramidWallGap)},
			{
				// AgilityPyramid.Agility.js:457 + 198-247 (gap, index 5).
				ObjectIDs: []int{10859}, Index: 5, Level: 30, XPtenths: 220,
				StepsFn: pyramidJumpGapSteps, Fail: pyramidJumpGapFail(),
			},
			{
				// AgilityPyramid.Agility.js:458-464 (climbing rocks, index 6).
				ObjectIDs: []int{10851}, Index: 6, Level: 30, XPtenths: 0,
				Steps: []step{
					sAnim(Anim["CLIMB_ROCKS_DOWN"], 0),
					sSound(2454, 4, 0),
					sWait(1),
					sRun(pyramidTakeTop),
				},
			},
			// AgilityPyramid.Agility.js:465-473 (doorways, index 7).
			// xp is completionXp (a function of max level, :309-312);
			// end is the mesbox line (:470).
			{
				ObjectIDs: []int{10855}, Index: 7, Level: 30, XPtenths: 0,
				XPFn: func(ctx *stepContext) int {
					return pyramidDoorwayXP(maxAgilityLevel(ctx)) * 10
				},
				EndMsg:    obstacleMsgMesbox("You climb down the steep passage. It leads to the base of the pyramid."),
				Steps:     []step{sTele(3364, 2830, 0)},
				OnSuccess: pyramidLeave,
			},
			{
				ObjectIDs: []int{10856}, Index: 7, Level: 30, XPtenths: 0,
				XPFn: func(ctx *stepContext) int {
					return pyramidDoorwayXP(maxAgilityLevel(ctx)) * 10
				},
				EndMsg:    obstacleMsgMesbox("You climb down the steep passage. It leads to the base of the pyramid."),
				Steps:     []step{sTele(3364, 2830, 0)},
				OnSuccess: pyramidLeave,
			},
		},
	),
}

// joinObstacles concatenates obstacle lists (TS spread).
func joinObstacles(lists ...[]*obstacleEntry) []*obstacleEntry {
	out := []*obstacleEntry{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// ---- Barbarian Outpost ----
// BarbarianOutpost.Agility.js. No lootSource in the TS file (the
// course has none to transcribe); LootSource stays 0 — see report.

// barbarianCrumblingWall is crumblingWall(x, index)
// (BarbarianOutpost.Agility.js:6-18).
func barbarianCrumblingWall(x, index int) *obstacleEntry {
	return &obstacleEntry{
		ObjectIDs: []int{1948},
		At:        &game.Location{X: x, Y: 3553, Z: 0},
		Index:     index, Level: 35, XPtenths: 137,
		Route: []game.Location{loc(x-1, 3553, 0)},
		// BarbarianOutpost.Agility.js:15: the wall can only be
		// climbed from the west side.
		Precondition: func(ctx *stepContext) string {
			if ctxPos(ctx).X < x {
				return ""
			}
			return "You can't climb over the wall from here."
		},
		// BarbarianOutpost.Agility.js:14.
		StartMsg: obstacleMsgPlain("You climb the low wall..."),
		Steps: []step{
			sMove(loc(x+1, 3553, -1), Anim["CLIMB_LOW_WALL"], 15, [2]int{0, 60}, "east", 2),
		},
	}
}

var barbarianCourse = &course{
	// BarbarianOutpost.Agility.js:23-33.
	Key: "barbarian", Name: "Barbarian Outpost", Level: 35, LapXPtenths: 1533,
	Helper: 9, LootSource: 0, PetBase: 44376,
	LapSkillXPtenths: 413, LapSkill: "Strength",
	DiaryTask: "kandarin:complete-a-lap-of-the-barbarian-agility-course",
	Obstacles: []*obstacleEntry{
		{
			// BarbarianOutpost.Agility.js:35-45.
			ObjectIDs: []int{23131}, Index: 1, Level: 35, XPtenths: 220,
			Route: []game.Location{loc(2551, 3554, 0)},
			Steps: []step{
				sObjAnim(Anim["OBJECT_ROPE_SWING"]),
				sMove(loc(2551, 3549, -1), Anim["ROPE_SWING"], 0, [2]int{30, 60}, "south", 2),
			},
		},
		{
			// BarbarianOutpost.Agility.js:46-65.
			ObjectIDs: []int{23144}, Index: 2, Level: 35, XPtenths: 137,
			Route:    []game.Location{loc(2551, 3546, 0)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			StartMsg: obstacleMsgSpam("You walk carefully across the slippery log..."),
			EndMsg:   obstacleMsgPlain("...You make it safely to the other side."),
			Steps: []step{
				sWalk(loc(2550, 3546, -1)),
				sSound(2470, 4, 0),
				sWalk(loc(2545, 3546, -1)),
				sSound(2470, 2, 0),
				sWalk(loc(2541, 3546, -1)),
			},
		},
		{
			// BarbarianOutpost.Agility.js:66-75.
			ObjectIDs: []int{20211}, Index: 3, Level: 35, XPtenths: 82,
			StartMsg: obstacleMsgPlain("You climb the obstacle net..."),
			EndMsg:   obstacleMsgPlain("...to the platform above."),
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				if pos.Y <= 3545 {
					return climb(loc(2537, 3545, 1), Anim["CLIMB_UP"], 1)
				}
				return climb(loc(2537, 3546, 1), Anim["CLIMB_UP"], 1)
			},
		},
		{
			// BarbarianOutpost.Agility.js:76-85.
			ObjectIDs: []int{23547}, Index: 4, Level: 35, XPtenths: 220,
			Route:    []game.Location{loc(2536, 3547, 1)},
			RenderID: intPtr(Anim["LEDGE_WALK"]),
			StartMsg: obstacleMsgPlain("You put your foot on the ledge and try to edge across..."),
			EndMsg:   obstacleMsgPlain("You skillfully edge across the gap."),
			Steps:    balance(loc(2532, 3547, -1)),
		},
		// BarbarianOutpost.Agility.js:87-89.
		barbarianCrumblingWall(2536, 5),
		barbarianCrumblingWall(2539, 6),
		barbarianCrumblingWall(2542, 7),
	},
}

// ---- Canifis Rooftop ----
// CanifisRooftop.Agility.js (rsprox 90, 91, 1135). Marks 2/3 with
// NO overlevel penalty (a documented game bug).

var canifisCourse = &course{
	// CanifisRooftop.Agility.js:27-47.
	Key: "canifis", Name: "Canifis Rooftop", Level: 40, LapXPtenths: 2400,
	Helper: 10, LootSource: 25, PetBase: 36842,
	DiaryTask: "morytania:complete-a-lap-of-the-canifis-agility-course",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 3, OverlevelPenalty: false,
		Tiles: []game.Location{loc(3506, 3495, 2), loc(3501, 3505, 2), loc(3490, 3501, 2), loc(3476, 3494, 3), loc(3478, 3483, 2)},
	},
	Obstacles: []*obstacleEntry{
		{
			// CanifisRooftop.Agility.js:49-65.
			ObjectIDs: []int{14843}, Index: 1, Level: 40, XPtenths: 100,
			Route: []game.Location{loc(3508, 3488, 0)},
			Steps: []step{
				sWait(1),
				sAnim(Anim["CLIMB_TREE"], 60),
				sSound(1705, 0, 60),
				sMove(loc(3508, 3489, -1), 0, 0, [2]int{30, 60}, "north", 2),
				sMove(loc(3505, 3489, -1), 0, 0, [2]int{60, 115}, "east", 0),
				sWait(4),
				sTele(3506, 3492, 2),
			},
		},
		{
			// CanifisRooftop.Agility.js:66-82.
			ObjectIDs: []int{14844}, Index: 2, Level: 40, XPtenths: 80,
			Route: []game.Location{loc(3505, 3497, 2)},
			Steps: []step{
				sWait(1),
				sMove(loc(3505, 3498, -1), Anim["RUN_UP"], 20, [2]int{20, 40}, "north", -1),
				sAnim(Anim["LEAP"], 15),
				sSound(2462, 0, 15),
				sWait(1),
				sTele(3502, 3504, 2),
				sAnim(Anim["LAND"], 0),
				sWait(1),
			},
		},
		{
			// CanifisRooftop.Agility.js:84 (gap helper, index 3).
			ObjectIDs: []int{14845}, Index: 3, Level: 40, XPtenths: 80,
			Route: []game.Location{loc(3498, 3504, 2)},
			Steps: gapJump(loc(3493, 3504, 2), nil, 0, 2),
		},
		{
			// CanifisRooftop.Agility.js:85-115.
			ObjectIDs: []int{14848}, Index: 4, Level: 40, XPtenths: 100,
			Route: []game.Location{loc(3487, 3499, 2)},
			Steps: joinSteps(
				[]step{sFace(3479, 3499)},
				wallScramble(loc(3481, 3499, -1), loc(3479, 3499, -1), 3),
				[]step{sTele(3479, 3499, 3)},
			),
			Fail: &failBranch{
				XPTenths: 0, Low: 175, High: 300,
				Steps: []step{
					sFace(3479, 3499),
					sWait(1),
					sSound(2468, 0, 20),
					sMove(loc(3481, 3499, -1), Anim["JUMP_SHORT"], 20, [2]int{25, 30}, "west", -1),
					sTele(3482, 3499, 0),
					sAnim(1332, 0),
					sSound(2455, 0, 0),
					sSound(519, 0, 20),
					sHitRange(1, 8),
				},
			},
		},
		{
			// CanifisRooftop.Agility.js:117 (gap helper, index 5).
			ObjectIDs: []int{14846}, Index: 5, Level: 40, XPtenths: 80,
			Route: []game.Location{loc(3478, 3493, 3)},
			Steps: gapJump(loc(3478, 3486, 2), nil, 0, 1),
		},
		{
			// CanifisRooftop.Agility.js:118-137.
			ObjectIDs: []int{14894}, Index: 6, Level: 40, XPtenths: 100,
			Route: []game.Location{loc(3478, 3486, 2)},
			Steps: []step{
				sWait(1),
				sMove(loc(3478, 3485, -1), Anim["RUN_UP"], 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3482, 3481, -1), Anim["POLE_VAULT"], 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3483, 3480, -1), 0, 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3484, 3479, -1), 0, 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3485, 3478, -1), 0, 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3486, 3477, -1), 0, 0, [2]int{0, 30}, "east", -1),
				sMove(loc(3487, 3476, -1), 0, 0, [2]int{0, 28}, "east", -1),
				sTele(3489, 3476, 3),
				sAnim(Anim["LAND"], 0),
			},
		},
		{
			// CanifisRooftop.Agility.js:139 (gap helper, index 7).
			ObjectIDs: []int{14847}, Index: 7, Level: 40, XPtenths: 110,
			Route: []game.Location{loc(3502, 3476, 3)},
			Steps: gapJump(loc(3510, 3476, 2), nil, 0, 1),
		},
		{
			// CanifisRooftop.Agility.js:140 (gap helper, index 8).
			ObjectIDs: []int{14897}, Index: 8, Level: 40, XPtenths: 1750,
			Route: []game.Location{loc(3510, 3482, 2)},
			Steps: gapJump(loc(3510, 3485, 0), nil, 0, 1),
		},
	},
}

// ---- Shayzien Advanced ----
// ShayzienAdvanced.Agility.js. Shares Basic 1-3 (sharesWith
// through: 3, no progress varbit).

// shayzienGrapple is GRAPPLE (ShayzienAdvanced.Agility.js:26-33):
// Agility 45, crossbow equipped (by name), mithril grapple 9419
// ammunition.
var shayzienGrapple = requireAlt{
	Skills: []skillReq{{Skill: "Agility", Level: 45}},
	Equipped: []equippedCheck{
		{Slot: "weapon", NameContains: "crossbow", Message: "You need a crossbow equipped to do that."},
		{Slot: "ammunition", ItemIDs: []int{9419}, Message: "You need a mithril grapple tipped bolt with a rope to do that."},
	},
}

// shayzienSwing is swing(dir, landing) (ShayzienAdvanced.Agility.js:36-44).
func shayzienSwing(dir string, landing game.Location) []step {
	return []step{
		sFaceDir(dir),
		sAnim(6070, 0),
		sWait(1),
		sMove(landing, 0, 0, [2]int{15, 90}, dir, 3),
		sAnim(resetAnimation, 0),
	}
}

// shayzienJump is jump(landing) (ShayzienAdvanced.Agility.js:46-48).
func shayzienJump(landing game.Location) step {
	return sMove(landing, Anim["JUMP"], 0, [2]int{15, 35}, "", 1)
}

var shayzienAdvancedCourse = &course{
	// ShayzienAdvanced.Agility.js:50-62.
	Key: "shayzien-advanced", Name: "Shayzien Advanced Agility Course", Level: 45, LapXPtenths: 5075,
	Helper: 21, LootSource: 63, PetBase: 29738, SharesWith: "shayzien-basic", SharesThrough: 3,
	DiaryTask: "kourend:do-a-lap-of-either-tier-of-the-shayzien-agility",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(1553, 3632, 3), loc(1539, 3633, 2), loc(1524, 3636, 2)},
	},
	Obstacles: []*obstacleEntry{
		{
			// ShayzienAdvanced.Agility.js:64-72.
			ObjectIDs: []int{42217}, Index: 4, Level: 45, XPtenths: 230,
			Route:    []game.Location{loc(1521, 3637, 2)},
			Requires: []requireAlt{shayzienGrapple},
			Steps:    shayzienSwing("west", loc(1511, 3637, 2)),
		},
		{
			// ShayzienAdvanced.Agility.js:73-80.
			ObjectIDs: []int{42218}, Index: 5, Level: 45, XPtenths: 180,
			Route: []game.Location{loc(1510, 3635, 2)},
			Steps: []step{
				sFaceDir("south"),
				shayzienJump(loc(1510, 3630, 2)),
			},
		},
		{
			// ShayzienAdvanced.Agility.js:81-89.
			ObjectIDs: []int{42219}, Index: 6, Level: 45, XPtenths: 210,
			Route: []game.Location{loc(1510, 3628, 2)},
			Steps: []step{
				sFaceDir("south"),
				shayzienJump(loc(1510, 3625, 2)),
				sWait(1),
				shayzienJump(loc(1510, 3622, 2)),
				sWait(1),
				shayzienJump(loc(1510, 3620, 2)),
			},
		},
		{
			// ShayzienAdvanced.Agility.js:90-98.
			ObjectIDs: []int{42220}, Index: 7, Level: 45, XPtenths: 230,
			Route:    []game.Location{loc(1511, 3619, 2)},
			Requires: []requireAlt{shayzienGrapple},
			Steps:    shayzienSwing("east", loc(1521, 3619, 2)),
		},
		{
			// ShayzienAdvanced.Agility.js:99-112.
			ObjectIDs: []int{42221}, Index: 8, Level: 45, XPtenths: 4000,
			Route: []game.Location{loc(1522, 3620, 2)},
			Steps: []step{
				sFaceDir("north"),
				sAnim(Anim["ZIPLINE_GRIP"], 0),
				sWait(1),
				sAnim(Anim["ZIPLINE_SLIDE"], 0),
				sWait(3),
				sAnim(resetAnimation, 0),
				sTele(1522, 3626, 0),
			},
		},
	},
}

// ---- Ape Atoll ----
// ApeAtoll.Agility.js. Only agile monkeys pass (greegree:form);
// with no greegree answerer in Go every player reads as human,
// so every obstacle forceFails with its slip (plan §1.6). The
// monkey fail branch (monkeyFall, neverFailLevel 75) cannot be
// carried alongside the human-slip Fail — see the report.

const apeNotMonkeyEnough = "...you're not monkey enough to try this!"

// apeHumanSlip is humanSlip(message, landing) (ApeAtoll.Agility.js:88-99).
func apeHumanSlip(message string, landing *game.Location) []step {
	steps := []step{
		sMsgPlain(message),
		sAnim(846, 0),
		sWait(1),
	}
	if landing != nil {
		steps = append(steps, sTeleLoc(*landing))
	}
	return append(steps, sHitRange(1, 3))
}

// greegreeFormRequest is the `greegree:form` request payload
// (ApeAtoll.Agility.js:12-14): a handler fills Form with the
// player's current greegree form ("small-ninja-monkey",
// "medium-ninja-monkey", "kruk", ...); nil means human. No
// greegree system exists in Go, so no answerer is registered
// and Form stays nil.
type greegreeFormRequest struct {
	Player *game.Player
	Form   *string
}

// agileMonkeyOnly is the Ape Atoll precondition
// (ApeAtoll.Agility.js:12-14, 27): a boosted Agility level does
// not count (max < 48 refuses); an agile monkey form passes; a
// human passes the precondition and the forced slip branch then
// drops them (the monkeyFall path needs the greegree system).
func agileMonkeyOnly(ctx *stepContext) string {
	if ctx == nil || ctx.Player == nil {
		return ""
	}
	if maxAgilityLevel(ctx) < 48 {
		return "Your Agility boost won't help you here."
	}
	req := &greegreeFormRequest{Player: ctx.Player}
	if plugin != nil && plugin.emit != nil {
		plugin.emit("greegree:form", req)
	}
	if req.Form == nil {
		return ""
	}
	switch *req.Form {
	case "small-ninja-monkey", "medium-ninja-monkey", "kruk":
		return ""
	}
	return "Only the stealthiest and most agile monkey can use this!"
}

var apeEntrance = loc(2757, 2745, 0)
var apeStoneStart = loc(2755, 2742, 0)

// apeMonkeybars is monkeybars() (ApeAtoll.Agility.js:120-134).
func apeMonkeybars() []step {
	steps := []step{
		sFaceDir("west"),
		sAnim(3482, 0),
		sWait(1),
	}
	for _, x := range []int{2752, 2751, 2750, 2749, 2748} {
		steps = append(steps, sMove(loc(x, 2741, 2), 3483, 0, [2]int{0, 30}, "west", 1))
	}
	return append(steps,
		sMove(loc(2747, 2741, 2), 3484, 0, [2]int{0, 30}, "west", 1),
		sTele(2747, 2741, 0),
		sAnim(resetAnimation, 0),
	)
}

var apeAtollCourse = &course{
	// ApeAtoll.Agility.js:135-153.
	Key: "ape-atoll", Name: "Ape Atoll Agility", Level: 48, LapXPtenths: 5800,
	Helper: 11, LootSource: 20, PetBase: 37720,
	DiaryTask: "western:complete-a-lap-of-the-ape-atoll-agility-course",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 25, OverlevelPenalty: true,
		Tiles: []game.Location{loc(2744, 2738, 0), loc(2748, 2733, 0), loc(2760, 2748, 0)},
	},
	Obstacles: []*obstacleEntry{
		{
			// ApeAtoll.Agility.js:155-166.
			ObjectIDs: []int{15412}, Index: 1, Level: 48, XPtenths: 400,
			Route: []game.Location{loc(2755, 2742, 0)},
			Steps: []step{
				sFaceDir("west"),
				sMove(loc(2754, 2742, 0), 3480, 0, [2]int{12, 34}, "west", 1),
				sMove(loc(2753, 2742, 0), 3480, 0, [2]int{12, 34}, "west", 1),
			},
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("The rock is covered in slime and you slip into the water... "+apeNotMonkeyEnough, nil)},
		},
		{
			// ApeAtoll.Agility.js:167-181.
			ObjectIDs: []int{15414}, Index: 2, Level: 48, XPtenths: 400,
			Route: []game.Location{loc(2753, 2742, 0)},
			Steps: []step{
				sFace(2753, 2741),
				sAnim(3487, 0),
				sWait(3),
				sTele(2753, 2741, 2),
				sAnim(resetAnimation, 0),
			},
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("You reach for the tree trunk and lose your footing... "+apeNotMonkeyEnough, nil)},
		},
		{
			// ApeAtoll.Agility.js:182-191.
			ObjectIDs: []int{15417}, Index: 3, Level: 48, XPtenths: 400,
			Route:        []game.Location{loc(2753, 2741, 2)},
			Steps:        apeMonkeybars(),
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("Your hands slip from the rung... "+apeNotMonkeyEnough, &apeEntrance)},
		},
		{
			// ApeAtoll.Agility.js:192-205.
			ObjectIDs: []int{1747}, Index: 4, Level: 48, XPtenths: 600,
			Route: []game.Location{loc(2747, 2741, 0)},
			Steps: []step{
				sFaceDir("west"),
				sRender(3485),
				sWalk(loc(2746, 2741, -1), loc(2745, 2741, -1), loc(2744, 2741, -1), loc(2743, 2741, -1), loc(2742, 2741, -1)),
				sRenderNil(),
			},
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("The hand holds are too small to hold onto... "+apeNotMonkeyEnough, nil)},
		},
		{
			// ApeAtoll.Agility.js:206-219.
			ObjectIDs: []int{15487}, Index: 5, Level: 48, XPtenths: 1000,
			Route: []game.Location{loc(2751, 2731, 0)},
			Steps: []step{
				sFaceDir("east"),
				sMove(loc(2756, 2731, 0), 3488, 0, [2]int{15, 60}, "east", 2),
				sAnim(resetAnimation, 0),
			},
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("You lose your grip on the vine! "+apeNotMonkeyEnough, &apeStoneStart)},
		},
		{
			// ApeAtoll.Agility.js:220-235.
			ObjectIDs: []int{16062}, Index: 6, Level: 48, XPtenths: 0,
			Route: []game.Location{loc(2757, 2733, 0)},
			Steps: []step{
				sFace(2757, 2734),
				sAnim(3487, 0),
				sWait(3),
				sTele(2758, 2735, 1),
				sMove(loc(2770, 2747, 1), 3494, 0, [2]int{0, 90}, "north", 3),
				sTele(2770, 2747, 0),
				sAnim(resetAnimation, 0),
			},
			Precondition: agileMonkeyOnly,
			ForceFail:    true,
			Fail:         &failBranch{Steps: apeHumanSlip("You jump up to seize the vine... ...and lose your grip!", &apeEntrance)},
		},
	},
}

// ---- Falador Rooftop ----
// FaladorRooftop.Agility.js (rev 241/242 captures, ~330 laps).
// Obstacle XP adds up to the 586 lap with no bonus (the two
// index-11 ledges are alternates; one is taken per lap).

// faladorHandHoldJump is handHoldJump() (FaladorRooftop.Agility.js:35-41).
func faladorHandHoldJump() []step {
	return []step{
		sWait(1),
		sSound(2468, 0, 20),
		sMove(loc(3050, 3351, 3), Anim["JUMP_SHORT"], 20, [2]int{25, 30}, "north", -1),
	}
}

// faladorHandHolds is handHolds() (FaladorRooftop.Agility.js:48-77).
func faladorHandHolds() []step {
	steps := joinSteps(faladorHandHoldJump(),
		[]step{
			sTele(3050, 3351, 2),
			sAnim(Anim["HANG"], 0),
			sSound(2459, 0, 35),
			sWait(1),
			sMove(loc(3050, 3352, -1), 0, 0, [2]int{13, 22}, "west", 0),
			sWait(1),
			sTele(3051, 3352, 2),
		})
	for _, y := range []int{3353, 3354, 3355} {
		steps = append(steps,
			sSound(2459, 0, 35),
			sMove(loc(3051, y, -1), Anim["HANG"], 0, [2]int{34, 52}, "west", 2),
		)
	}
	return append(steps,
		sSound(2459, 0, 35),
		sMove(loc(3050, 3357, -1), Anim["HANG_DROP"], 0, [2]int{34, 60}, "west", 2),
		sTele(3050, 3357, 3),
	)
}

// faladorFallOffHandHolds is fallOffHandHolds()
// (FaladorRooftop.Agility.js:84-96).
func faladorFallOffHandHolds() []step {
	return joinSteps(faladorHandHoldJump(),
		[]step{
			sTele(3050, 3351, 0),
			sAnim(1332, 0),
			sSound(2455, 0, 0),
			hurt(),
			sHitPct(7, 2, 0),
		})
}

// faladorTightrope is tightrope(object, index, route, path, loops, xp)
// (FaladorRooftop.Agility.js:79-97).
func faladorTightrope(path []game.Location, loops int) []step {
	return []step{
		sWait(1),
		sWalk(path[0]),
		sSound(2495, loops, 0),
		sWalkArrive(path[1:]...),
	}
}

// faladorJumpSteps is jump(object, index, dx, dy, dir, xp)
// (FaladorRooftop.Agility.js:101-116).
func faladorJumpSteps(dx, dy int, dir string, anim int) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		pos := ctxPos(ctx)
		return []step{
			sWait(1),
			sSound(2461, 0, 0),
			sMove(loc(pos.X+dx, pos.Y+dy, 3), anim, 0, [2]int{15, 30}, dir, -1),
		}
	}
}

var faladorCourse = &course{
	// FaladorRooftop.Agility.js:117-132.
	Key: "falador", Name: "Falador Rooftop", Level: 50, LapXPtenths: 5860,
	Helper: 12, LootSource: 26, PetBase: 26806,
	DiaryTask: "falador:complete-a-lap-of-the-falador-rooftop-agility-co",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3045, 3345, 3), loc(3049, 3357, 3), loc(3019, 3345, 3), loc(3013, 3345, 3), loc(3015, 3333, 3)},
	},
	Obstacles: []*obstacleEntry{
		{
			// FaladorRooftop.Agility.js:134-148.
			ObjectIDs: []int{14898}, Index: 1, Level: 50, XPtenths: 107,
			Route: []game.Location{loc(3036, 3341, 0)},
			StepsFn: func(ctx *stepContext) []step {
				return []step{
					sWait(1),
					ctxFaceLoc(ctx),
					sAnim(Anim["CLIMB_UP"], 15),
					sWait(2),
					sTele(3036, 3342, 3),
				}
			},
		},
		{
			// FaladorRooftop.Agility.js:149 (tightrope helper, index 2).
			ObjectIDs: []int{14899}, Index: 2, Level: 50, XPtenths: 227,
			Route:    []game.Location{loc(3039, 3343, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: faladorTightrope(
				[]game.Location{loc(3040, 3343, -1), loc(3047, 3343, -1), loc(3047, 3344, -1)}, 5),
		},
		{
			// FaladorRooftop.Agility.js:150-160.
			// keepAnimation: true (:156).
			ObjectIDs: []int{14901}, Index: 3, Level: 50, XPtenths: 603,
			Route:         []game.Location{loc(3050, 3349, 3)},
			KeepAnimation: true,
			Steps:         faladorHandHolds(),
			Fail:          &failBranch{XPTenths: 0, Low: 198, High: 284, Steps: faladorFallOffHandHolds()},
		},
		{
			// FaladorRooftop.Agility.js:162 (jump helper, index 4).
			ObjectIDs: []int{14903}, Index: 4, Level: 50, XPtenths: 268,
			Route:   []game.Location{loc(3048, 3358, 3)},
			StepsFn: faladorJumpSteps(0, 3, "north", Anim["JUMP"]),
		},
		{
			// FaladorRooftop.Agility.js:163 (jump helper, index 5).
			ObjectIDs: []int{14904}, Index: 5, Level: 50, XPtenths: 268,
			Route:   []game.Location{loc(3045, 3361, 3)},
			StepsFn: faladorJumpSteps(-4, 0, "west", Anim["JUMP"]),
		},
		{
			// FaladorRooftop.Agility.js:165 (tightrope helper, index 6).
			ObjectIDs: []int{14905}, Index: 6, Level: 50, XPtenths: 603,
			Route:    []game.Location{loc(3035, 3361, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: faladorTightrope(
				[]game.Location{loc(3034, 3361, -1), loc(3033, 3361, -1), loc(3028, 3356, -1), loc(3028, 3354, -1)}, 4),
		},
		{
			// FaladorRooftop.Agility.js:166-182.
			ObjectIDs: []int{14911}, Index: 7, Level: 50, XPtenths: 536,
			Route: []game.Location{loc(3027, 3353, 3)},
			Steps: []step{
				sWait(1),
				sWalk(loc(3026, 3353, -1)),
				sSound(1934, 0, 5),
				sMove(loc(3021, 3353, -1), 7134, 0, [2]int{0, 89}, "west", 3),
				sAnim(resetAnimation, 0),
				sSound(2455, 0, 0),
				sWalkArrive(loc(3020, 3353, -1)),
			},
		},
		{
			// FaladorRooftop.Agility.js:184 (jump helper, index 8).
			ObjectIDs: []int{14919}, Index: 8, Level: 50, XPtenths: 300,
			Route:   []game.Location{loc(3018, 3353, 3)},
			StepsFn: faladorJumpSteps(0, -4, "south", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:185 (jump helper, index 9).
			ObjectIDs: []int{14920}, Index: 9, Level: 50, XPtenths: 134,
			StepsFn: faladorJumpSteps(-2, 0, "west", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:186 (jump helper, index 10).
			ObjectIDs: []int{14921}, Index: 10, Level: 50, XPtenths: 134,
			Route:   []game.Location{loc(3013, 3344, 3)},
			StepsFn: faladorJumpSteps(0, -2, "south", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:189 (jump helper, index 11).
			ObjectIDs: []int{14922}, Index: 11, Level: 50, XPtenths: 134,
			StepsFn: faladorJumpSteps(0, -2, "south", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:190 (jump helper, index 11).
			ObjectIDs: []int{14923}, Index: 11, Level: 50, XPtenths: 134,
			Route:   []game.Location{loc(3013, 3335, 3)},
			StepsFn: faladorJumpSteps(2, -1, "east", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:191 (jump helper, index 12).
			ObjectIDs: []int{14924}, Index: 12, Level: 50, XPtenths: 134,
			StepsFn: faladorJumpSteps(2, 0, "east", Anim["JUMP_HURDLE"]),
		},
		{
			// FaladorRooftop.Agility.js:192-213.
			// keepAnimation: true (:197).
			ObjectIDs: []int{14925}, Index: 13, Level: 50, XPtenths: 2412,
			KeepAnimation: true,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return []step{
					sWait(1),
					sSound(2461, 0, 0),
					sMove(loc(pos.X+3, pos.Y, 3), Anim["JUMP_HURDLE"], 0, [2]int{15, 30}, "east", -1),
					sAnim(Anim["LEAP"], 15),
					sSound(2462, 0, 15),
					sWait(1),
					sTele(pos.X+5, pos.Y, 0),
					sAnim(Anim["LAND"], 0),
					sComplete(),
					sWait(1),
				}
			},
		},
	},
}

// ---- Colossal Wyrm Basic ----
// ColossalWyrmBasic.Agility.js. No marks, no petBase (Wyrm pair).

var wyrmBasicCourse = &course{
	// ColossalWyrmBasic.Agility.js:12-20.
	Key: "wyrm-basic", Name: "Colossal Wyrm Agility Course (Basic)", Level: 50, LapXPtenths: 6016,
	Helper: 22, LootSource: 124, PetBase: 0, ProgressVarbit: 11292,
	Obstacles: []*obstacleEntry{
		{
			// ColossalWyrmBasic.Agility.js:22-29.
			ObjectIDs: []int{wyrmLoc["START_LADDER"]}, Index: 1, Level: 50, XPtenths: 372,
			Route: []game.Location{loc(1652, 2931, 0)},
			Steps: climb(loc(1653, 2931, 1), Anim["CLIMB_UP"], 1),
		},
		{
			// ColossalWyrmBasic.Agility.js:30-43.
			ObjectIDs: []int{wyrmLoc["TIGHTROPE"]}, Index: 2, Level: 50, XPtenths: 744,
			Route:    []game.Location{loc(1655, 2926, 1)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: joinSteps(
				wyrmTightrope(loc(1655, 2921, -1), loc(1655, 2918, -1)),
				[]step{sRenderNil()},
				[]step{sMove(loc(1655, 2916, 1), Anim["RUN_UP"], 15, [2]int{15, 60}, "", 2)},
				wyrmHurdles([]game.Location{
					loc(1655, 2914, 1), loc(1653, 2914, 1), loc(1653, 2912, 1),
					loc(1651, 2912, 1), loc(1651, 2910, 1), loc(1649, 2910, 1),
				}, 3, [2]int{20, 60}, 10),
			),
		},
		{
			// ColossalWyrmBasic.Agility.js:44-52.
			ObjectIDs: []int{wyrmLoc["BASIC_TIGHTROPE"]}, Index: 3, Level: 50, XPtenths: 372,
			Route:    []game.Location{loc(1647, 2910, 1)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps:    wyrmTightrope(loc(1641, 2910, -1), loc(1635, 2910, -1)),
		},
		{
			// ColossalWyrmBasic.Agility.js:53-69.
			ObjectIDs: []int{wyrmLoc["BASIC_ROPE"]}, Index: 4, Level: 50, XPtenths: 744,
			Route: []game.Location{loc(1632, 2910, 1)},
			StepsFn: func(ctx *stepContext) []step {
				return joinSteps(
					wyrmLedge([]wyrmPause{{Tile: loc(1629, 2912, -1), Lines: wyrmFirstPause}}, loc(1627, 2914, -1)),
					[]step{
						sMove(loc(1627, 2918, 1), Anim["RUN_UP"], 0, [2]int{10, 60}, "", 2),
						sSound(9700, 0, 0),
						sMove(loc(1627, 2923, 1), wyrmAnim["LONGJUMP"], 0, [2]int{0, 60}, "", 2),
						sMove(loc(1627, 2926, 1), Anim["RUN_UP"], 0, [2]int{0, 30}, "", 1),
						sSound(9700, 0, 0),
						sMove(loc(1627, 2931, 1), wyrmAnim["LONGJUMP"], 0, [2]int{0, 60}, "", 2),
						sAnim(resetAnimation, 0),
					},
				)
			},
		},
		{
			// ColossalWyrmBasic.Agility.js:70-76.
			ObjectIDs: []int{wyrmLoc["BASIC_LADDER"]}, Index: 5, Level: 50, XPtenths: 372,
			Steps: climb(loc(1625, 2932, 2), Anim["CLIMB_UP"], 1),
		},
		// ColossalWyrmBasic.Agility.js:77.
		wyrmZiplineObstacle(6, 50, 3412),
	},
}

// ---- Wilderness Course ----
// WildernessCourse.Agility.js (rsprox 449, 450). No marks. The
// course level is 49; the 52 gate is the entrance, not in this file.

// wildernessPipe is pipe(middle, to, resume) (Builders.Agility.js:125-129).
func wildernessPipe(middle, to, resume game.Location) []step {
	half := func(tile game.Location) step {
		return sMove(tile, Anim["SQUEEZE_PIPE"], 30, [2]int{30, 126}, "", 4)
	}
	return []step{
		half(middle),
		sSound(2489, 0, 0),
		sWait(1),
		sTeleLoc(resume),
		sWait(1),
		half(to),
		sSound(2489, 0, 0),
	}
}

// wildernessRopeSwing is ropeSwing(landing)
// (WildernessCourse.Agility.js:73-82).
func wildernessRopeSwing(landing game.Location) []step {
	return []step{
		sWait(1),
		sFaceDir("north"),
		sWait(1),
		sObjAnim(Anim["OBJECT_ROPE_SWING"]),
		sMove(landing, Anim["ROPE_SWING"], 20, [2]int{45, 70}, "north", 1),
	}
}

// wildernessFall is fall(message, landing, pct) — fall()
// (WildernessCourse.Agility.js:48-57). The TS damage is
// floor(HP*fraction)+1; the percent form is exact for 3/20 (15%)
// and 4/20 (20%).
func wildernessFall(message string, landing game.Location, pct int) []step {
	return []step{
		sAnim(Anim["BALANCE_FALL"], 0),
		sMsgSpam(message),
		sWait(2),
		sTeleLoc(landing),
		sHitPct(pct, 1, 0),
	}
}

// wildernessSteppingStones is steppingStones(hops)
// (WildernessCourse.Agility.js:62-72).
func wildernessSteppingStones(ctx *stepContext, hops int) []step {
	pos := ctxPos(ctx)
	steps := []step{
		sWait(2),
		sMsgSpam("You carefully start crossing the stepping stones..."),
	}
	for hop := 1; hop <= hops; hop++ {
		if hop > 1 {
			steps = append(steps, sWait(1))
		}
		steps = append(steps,
			sSound(2461, 0, 0),
			sMove(loc(pos.X-hop, pos.Y, -1), Anim["JUMP"], 0, [2]int{15, 30}, "west", -1),
		)
	}
	return steps
}

var wildernessCourse = &course{
	// WildernessCourse.Agility.js:82-93.
	Key: "wilderness", Name: "Wilderness Agility", Level: 49, LapXPtenths: 5714,
	Helper: 13, LootSource: 65, PetBase: 34666,
	DiaryTask: "wilderness:complete-a-lap-of-the-wilderness-agility-course",
	Obstacles: []*obstacleEntry{
		{
			// WildernessCourse.Agility.js:95-103.
			ObjectIDs: []int{23137}, Index: 1, Level: 49, XPtenths: 125,
			Route: []game.Location{loc(3004, 3937, 0)},
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return wildernessPipe(
					loc(pos.X, pos.Y+3, -1), loc(pos.X, pos.Y+13, -1), loc(pos.X, pos.Y+10, -1))
			},
		},
		{
			// WildernessCourse.Agility.js:104-123.
			// keepAnimation: true (:111).
			ObjectIDs: []int{23132}, Index: 2, Level: 1, XPtenths: 200,
			Route: []game.Location{loc(3005, 3953, 0)},
			// WildernessCourse.Agility.js:108.
			EndMsg:        obstacleMsgSpam("You skillfully swing across."),
			KeepAnimation: true,
			Steps:         append(wildernessRopeSwing(loc(3005, 3958, -1)), sSound(2494, 0, 0)),
			Fail: &failBranch{
				Low: 200, High: 250,
				StepsFn: func(ctx *stepContext) []step {
					return joinSteps(
						wildernessRopeSwing(loc(3005, 3956, -1)),
						wildernessFall("You slip and fall into the pit below.", loc(3005, 10357, 0), 15),
					)
				},
			},
		},
		{
			// WildernessCourse.Agility.js:124-151.
			ObjectIDs: []int{23556}, Index: 3, Level: 1, XPtenths: 200,
			Route: []game.Location{loc(3002, 3960, 0)},
			// WildernessCourse.Agility.js:134.
			EndMsg: obstacleMsgSpam("...You safely cross to the other side."),
			StepsFn: func(ctx *stepContext) []step {
				return wildernessSteppingStones(ctx, 6)
			},
			Fail: &failBranch{
				Low: 180, High: 250,
				StepsFn: func(ctx *stepContext) []step {
					return joinSteps(
						wildernessSteppingStones(ctx, 3),
						[]step{
							sWait(1),
							sAnim(Anim["BALANCE_FALL"], 0),
							sFaceDir("north"),
							sMsgSpam("...You lose your footing and fall into the lava."),
							sSound(2493, 10, 0),
							sWait(2),
							sTele(3002, 3963, 0),
							sHitPct(20, 1, 0),
							sSound(2412, 0, 0),
						},
					)
				},
			},
		},
		{
			// WildernessCourse.Agility.js:152-186.
			ObjectIDs: []int{23542}, Index: 4, Level: 1, XPtenths: 200,
			Route:    []game.Location{loc(3002, 3945, 0)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			// WildernessCourse.Agility.js:160.
			EndMsg: obstacleMsgSpam("You reach the top."),
			Steps: []step{
				sWait(1),
				sMsgSpam("You walk carefully across the slippery log..."),
				sSound(2470, 3, 0),
				sWalk(loc(2998, 3945, -1)),
				sSound(2470, 2, 0),
				sWalk(loc(2995, 3945, -1)),
				sSound(2470, 2, 0),
				sWalkArrive(loc(2994, 3945, -1)),
				sMsgSpam("You skillfully edge across the gap."),
				sWait(1),
			},
			Fail: &failBranch{
				Low: 200, High: 250,
				// WildernessCourse.Agility.js:175: the fail
				// branch keeps the BALANCE_WALK render.
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				StepsFn: func(ctx *stepContext) []step {
					return joinSteps(
						[]step{
							sWait(1),
							sMsgSpam("You walk carefully across the slippery log..."),
							sSound(2470, 3, 0),
							sWalk(loc(3000, 3945, -1)),
						},
						wildernessFall("You slip and fall onto the spikes below.", loc(3000, 10345, 0), 15),
					)
				},
			},
		},
		{
			// WildernessCourse.Agility.js:187-205.
			ObjectIDs: []int{23640}, Index: 5, Level: 1, XPtenths: 0,
			StepsFn: func(ctx *stepContext) []step {
				obj := ctxObjLoc(ctx)
				return []step{
					sWait(1),
					sFaceDir("south"),
					sWait(1),
					sRender(Anim["CLIMB_WALL"]),
					sSound(2454, 7, 0),
					sWalk(loc(obj.X, obj.Y-3, -1)),
				}
			},
		},
	},
}

// ---- Seers' Rooftop ----
// SeersRooftop.Agility.js (rev 241/242 captures, ~1,000 laps).

// seersTightrope is tightrope() (SeersRooftop.Agility.js:23-35).
func seersTightrope() []step {
	return []step{
		sWait(1),
		sWalk(loc(2710, 3489, -1)),
		sSound(2495, 3, 0),
		sWalkTPT([]game.Location{loc(2710, 3487, -1)}, 2),
		sWalk(loc(2710, 3484, -1)),
		sSound(2495, 2, 0),
		sWalkArrive(loc(2710, 3480, -1)),
	}
}

// seersFallOffTightrope is fallOffTightrope() (SeersRooftop.Agility.js:40-57).
func seersFallOffTightrope() []step {
	return []step{
		sWait(1),
		sWalk(loc(2710, 3489, -1)),
		sSound(2495, 3, 0),
		sWalkTPT([]game.Location{loc(2710, 3487, -1)}, 2),
		sWalk(loc(2710, 3484, -1)),
		sAnim(Anim["BALANCE_FALL"], 0),
		sSound(2493, 10, 0),
		sWait(1),
		sTele(2710, 3484, 0),
		sAnim(resetAnimation, 0),
		sSound(2455, 0, 0),
		hurt(),
		sHitPct(5, 3, 0),
	}
}

// seersFirstGapJump is firstGapJump() (SeersRooftop.Agility.js:59-61).
func seersFirstGapJump() []step {
	return leap(loc(2719, 3495, 2), leapOpts{
		Face: locPtr(2718, 3495, -1), Land: Anim["LAND"], Windup: 1, Aim: 1,
	})
}

var seersCourse = &course{
	// SeersRooftop.Agility.js:64-87.
	Key: "seers", Name: "Seers' Village Rooftop", Level: 60, LapXPtenths: 5700,
	Helper: 15, LootSource: 27, PetBase: 35205,
	DiaryTask: "kandarin:complete-a-lap-of-the-seers-village-agility-cour",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(2727, 3493, 3), loc(2706, 3493, 2), loc(2709, 3493, 2), loc(2712, 3481, 2), loc(2698, 3465, 2)},
		Rerolls: []diaryChance{
			{Diary: "kandarin", Tier: "hard", Num: 15, Den: 100},
			{Diary: "kandarin", Tier: "medium", Num: 10, Den: 100},
			{Diary: "kandarin", Tier: "easy", Num: 5, Den: 100},
		},
	},
	Obstacles: []*obstacleEntry{
		{
			// SeersRooftop.Agility.js:89-109.
			ObjectIDs: []int{14927}, Index: 1, Level: 60, XPtenths: 450,
			Steps: []step{
				sWait(1),
				sMsgSpam("You climb up the wall..."),
				sFace(2729, 3492),
				sAnim(Anim["CLIMB_WALL"], 15),
				sWait(2),
				sMsgSpam("...jump, and grab hold of the sign!"),
				sTele(2729, 3488, 1),
				sAnim(Anim["HANG"], 0),
				sWait(2),
				sAnim(resetAnimation, 0),
				sTele(2729, 3491, 3),
			},
		},
		{
			// SeersRooftop.Agility.js:110-133.
			ObjectIDs: []int{14928}, Index: 2, Level: 60, XPtenths: 200,
			Route: []game.Location{loc(2721, 3494, 3)},
			Steps: joinSteps(
				seersFirstGapJump(),
				leap(loc(2713, 3494, 2), leapOpts{Windup: 1, Settle: 1, Land: Anim["LAND"]}),
			),
			Fail: &failBranch{
				XPTenths: 0, Low: 182, High: 274,
				StepsFn: func(ctx *stepContext) []step {
					return joinSteps(
						seersFirstGapJump(),
						leap(loc(2715, 3494, 0), leapOpts{Windup: 1, Land: 1332}),
						[]step{
							sSound(2455, 0, 0),
							hurt(),
							sHitPct(7, 3, 0),
						},
					)
				},
			},
		},
		{
			// SeersRooftop.Agility.js:134-145.
			ObjectIDs: []int{14932}, Index: 3, Level: 60, XPtenths: 200,
			Route:    []game.Location{loc(2710, 3490, 2)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps:    seersTightrope(),
			Fail:     &failBranch{XPTenths: 0, Low: 114, High: 292, Steps: seersFallOffTightrope()},
		},
		{
			// SeersRooftop.Agility.js:146-155.
			ObjectIDs: []int{14929}, Index: 4, Level: 60, XPtenths: 350,
			StepsFn: func(ctx *stepContext) []step {
				pos := ctxPos(ctx)
				return wallScramble(loc(pos.X, pos.Y-3, 3), loc(pos.X, pos.Y-5, 3), 2)
			},
		},
		{
			// SeersRooftop.Agility.js:156-164.
			ObjectIDs: []int{14930}, Index: 5, Level: 60, XPtenths: 150,
			Route: []game.Location{loc(2702, 3470, 3)},
			Steps: joinSteps(
				leap(loc(2702, 3465, 2), leapOpts{
					Face: locPtr(2702, 3468, -1), Land: Anim["LAND"], Windup: 1, Aim: 1,
				}),
				[]step{sFace(2702, 3464), sWait(1)},
			),
		},
		{
			// SeersRooftop.Agility.js:165-173.
			ObjectIDs: []int{14931}, Index: 6, Level: 60, XPtenths: 4350,
			Route: []game.Location{loc(2702, 3464, 2)},
			Steps: gapJump(loc(2704, 3464, 0), locPtr(2706, 3464, -1), 0, 1),
		},
	},
}

// ---- Werewolf ----
// Werewolf.Agility.js (rsprox 1849, 1858). 730 XP with the stick's
// 380. The trapdoor, stick throw and skullball course are the
// WerewolfAgility area plugin (NOT in scope).

// werewolfStones is stone() x5 (Werewolf.Agility.js:32-54, 167).
func werewolfStones() []*obstacleEntry {
	stones := [][2]int{{3538, 9875}, {3538, 9877}, {3540, 9877}, {3540, 9879}, {3540, 9881}}
	start := [2]int{3538, 9873}
	out := []*obstacleEntry{}
	for i, s := range stones {
		from := start
		if i > 0 {
			from = stones[i-1]
		}
		x, y := s[0], s[1]
		out = append(out, &obstacleEntry{
			ObjectIDs: []int{11643},
			At:        &game.Location{X: x, Y: y, Z: 0},
			Index:     i + 1, Level: 60, XPtenths: 100,
			Route: []game.Location{loc(from[0], from[1], 0)},
			Steps: []step{
				sSound(2461, 0, 5),
				sMove(loc(x, y, 0), 1604, 0, [2]int{12, 34}, "", 1),
			},
		})
	}
	return out
}

// werewolfHurdles is hurdles() (Werewolf.Agility.js:56-68, 168).
func werewolfHurdles() []*obstacleEntry {
	out := []*obstacleEntry{}
	for i, row := range []int{9893, 9896, 9899} {
		for _, hx := range [][2]int{{11640, 3537}, {11638, 3539}, {11639, 3542}} {
			oid, x := hx[0], hx[1]
			out = append(out, &obstacleEntry{
				ObjectIDs: []int{oid},
				At:        &game.Location{X: x, Y: row, Z: 0},
				Index:     6 + i, Level: 60, XPtenths: 200,
				StepsFn: func(ctx *stepContext) []step {
					pos := ctxPos(ctx)
					return []step{
						sSound(1936, 0, 0),
						sMove(loc(pos.X, row+1, 0), Anim["JUMP_HURDLE"], 0, [2]int{8, 50}, "north", 2),
					}
				},
			})
		}
	}
	return out
}

// werewolfPipes is pipe() x3 (Werewolf.Agility.js:70-89, 169).
func werewolfPipes() []*obstacleEntry {
	out := []*obstacleEntry{}
	for _, x := range []int{3538, 3541, 3544} {
		out = append(out, &obstacleEntry{
			ObjectIDs: []int{11657},
			At:        &game.Location{X: x, Y: 9905, Z: 0},
			Index:     9, Level: 60, XPtenths: 150,
			Route: []game.Location{loc(x, 9904, 0)},
			Steps: []step{
				sMove(loc(x, 9907, 0), Anim["SQUEEZE_PIPE"], 20, [2]int{24, 120}, "north", 4),
				sSound(2489, 0, 7),
				sMove(loc(x, 9910, 0), Anim["SQUEEZE_PIPE"], 0, [2]int{0, 80}, "north", 3),
				sSound(2489, 0, 10),
			},
		})
	}
	return out
}

// werewolfDeathslide is deathslide() (Werewolf.Agility.js:92-113).
func werewolfDeathslide() []step {
	steps := []step{
		sFaceDir("south"),
		sAnim(Anim["ZIPLINE_GRIP"], 0),
		sSound(1933, 0, 0),
		sMsgSpam("You bravely cling on to the death slide by your teeth..."),
		sWait(2),
		sAnim(Anim["ZIPLINE_SLIDE"], 0),
		sSay("WAAAAAARRRGGGHHHH!!!!!!"),
		sSound(1934, 0, 15),
	}
	for y := 9905; y >= 9875; y -= 5 {
		steps = append(steps, sMove(loc(3528, y, 0), 0, 0, [2]int{0, 30}, "south", 1))
	}
	return append(steps,
		sSound(1935, 0, 0),
		sMove(loc(3528, 9873, 0), 0, 0, [2]int{0, 15}, "south", 1),
		sAnim(resetAnimation, 0),
	)
}

// werewolfDeathslideEntry is deathslideEntry(object)
// (Werewolf.Agility.js:119-151).
func werewolfDeathslideEntry(object int) *obstacleEntry {
	return &obstacleEntry{
		ObjectIDs: []int{object}, Index: 11, Level: 60, XPtenths: 2000,
		Route: []game.Location{loc(3528, 9910, 0)},
		// Werewolf.Agility.js:123-126 (helmetOff).
		Precondition: func(ctx *stepContext) string {
			if ctx == nil || ctx.Player == nil {
				return ""
			}
			if ctx.Player.Equipment().ItemAt(game.HeadSlot).ID() <= 0 {
				return ""
			}
			return "You need to take your headgear off before you try the Deathslide, otherwise you won't be able to get a good enough grip with your teeth."
		},
		// Werewolf.Agility.js:108.
		EndMsg: obstacleMsgSpam("... and land safely on your feet."),
		Steps:  werewolfDeathslide(),
		Fail: &failBranch{
			BaseChance: 70, NeverFailLevel: 80, XPTenths: 1600,
			Steps: []step{
				sAnim(Anim["ZIPLINE_GRIP"], 0),
				sSound(1933, 0, 0),
				sMsgSpam("You bravely cling on to the death slide by your teeth..."),
				sWait(2),
				sAnim(Anim["ZIPLINE_SLIDE"], 0),
				sSay("WAAAAAARRRGGGHHHH!!!!!!"),
				sMove(loc(3528, 9895, 0), 0, 0, [2]int{0, 90}, "south", 3),
				sAnim(Anim["FREE_FALL"], 0),
				sWait(1),
				sTele(3528, 9893, 0),
				sHitRange(10, 30),
			},
		},
	}
}

var werewolfCourse = &course{
	// Werewolf.Agility.js:153-165.
	Key: "werewolf", Name: "Werewolf Agility", Level: 60, LapXPtenths: 7300,
	Helper: 14, LootSource: 21, PetBase: 32597,
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3540, 9888, 0)},
	},
	Obstacles: joinObstacles(
		werewolfStones(),
		werewolfHurdles(),
		werewolfPipes(),
		[]*obstacleEntry{
			{
				// Werewolf.Agility.js:170-179 (skull slope, index 10).
				ObjectIDs: []int{11641}, Index: 10, Level: 60, XPtenths: 250,
				StepsFn: func(ctx *stepContext) []step {
					pos := ctxPos(ctx)
					return []step{
						sSound(2454, 4, 10),
						sMove(loc(3530, pos.Y, 0), Anim["CLIMB_ROCKS"], 0, [2]int{0, 90}, "west", 3),
						sAnim(resetAnimation, 0),
					}
				},
			},
			// Werewolf.Agility.js:181-183 (deathslide, index 11).
			werewolfDeathslideEntry(11644),
			werewolfDeathslideEntry(11645),
			werewolfDeathslideEntry(11646),
			{
				// Werewolf.Agility.js:184-195 (stick hand-in, index 12).
				// NPC id 5927 (STICK_TRAINER); the name is the
				// ByNPC key (onNpcInteraction "Agility Trainer").
				// Takes Amount 0 = take all (TS takeAll).
				NPCName: "Agility Trainer", Index: 12, Level: 60, XPtenths: 3800,
				Takes: []giveTake{{ItemID: 4179, Amount: 0}},
				// Werewolf.Agility.js:185-187: no stick, no bonus.
				Precondition: func(ctx *stepContext) string {
					if ctx == nil || ctx.Player == nil {
						return "Remember - no stick, no agility bonus!"
					}
					if ctx.Player.Inventory().GetAmount(4179) > 0 {
						return ""
					}
					return "Remember - no stick, no agility bonus!"
				},
				// Werewolf.Agility.js:192 (rsprox 1858).
				EndMsg: obstacleMsgSpam("You give the stick to the werewolf."),
			},
		},
	),
}

// ---- Colossal Wyrm Advanced ----
// ColossalWyrmAdvanced.Agility.js. Shares Basic 1-2 (sharesWith
// through: 2, progress: true — its progress varbit is 11293).

var wyrmAdvancedCourse = &course{
	// ColossalWyrmAdvanced.Agility.js:12-21.
	Key: "wyrm-advanced", Name: "Colossal Wyrm Agility Course (Advanced)", Level: 62, LapXPtenths: 10536,
	Helper: 22, LootSource: 124, PetBase: 0, ProgressVarbit: 11293, SharesWith: "wyrm-basic", SharesThrough: 2, SharesProgress: true,
	Obstacles: []*obstacleEntry{
		{
			// ColossalWyrmAdvanced.Agility.js:23-30.
			ObjectIDs: []int{wyrmLoc["ADVANCED_LADDER"]}, Index: 3, Level: 62, XPtenths: 700,
			Route: []game.Location{loc(1649, 2910, 1)},
			Steps: climb(loc(1648, 2908, 2), Anim["CLIMB_UP"], 1),
		},
		{
			// ColossalWyrmAdvanced.Agility.js:31-44.
			ObjectIDs: []int{wyrmLoc["ADVANCED_EDGE"]}, Index: 4, Level: 62, XPtenths: 700,
			Route: []game.Location{loc(1647, 2907, 2)},
			Steps: joinSteps(
				[]step{
					sMove(loc(1648, 2907, 2), wyrmAnim["WALK_BACKWARDS"], 0, [2]int{0, 30}, "west", 1),
					sMove(loc(1647, 2907, 2), Anim["RUN_UP"], 0, [2]int{0, 30}, "west", 1),
				},
				wyrmHurdles([]game.Location{loc(1643, 2907, 2)}, 2, [2]int{8, 50}, 0),
				wyrmHurdles([]game.Location{loc(1639, 2907, 2), loc(1635, 2907, 2)}, 2, [2]int{0, 50}, 0),
			),
		},
		{
			// ColossalWyrmAdvanced.Agility.js:45-58.
			ObjectIDs: []int{wyrmLoc["ADVANCED_TIGHTROPE"]}, Index: 5, Level: 62, XPtenths: 1400,
			Route: []game.Location{loc(1634, 2908, 2)},
			StepsFn: func(ctx *stepContext) []step {
				return joinSteps(
					[]step{sRender(Anim["BALANCE_WALK"])},
					wyrmTightrope(loc(1629, 2912, -1), loc(1625, 2916, -1)),
					[]step{
						sRenderNil(),
						sMove(loc(1624, 2918, 2), Anim["RUN_UP"], 15, [2]int{15, 60}, "", 2),
					},
					wyrmLedge([]wyrmPause{
						{Tile: loc(1624, 2923, -1), Lines: wyrmFirstPause},
						{Tile: loc(1624, 2927, -1), Lines: wyrmSecondPause},
					}, loc(1624, 2931, -1)),
				)
			},
		},
		// ColossalWyrmAdvanced.Agility.js:59.
		wyrmZiplineObstacle(6, 62, 6620),
	},
}

// ---- Pollnivneach Rooftop ----
// PollnivneachRooftop.Agility.js (rsprox 1788).

var pollnivneachCourse = &course{
	// PollnivneachRooftop.Agility.js:20-37.
	Key: "pollnivneach", Name: "Pollnivneach Rooftop", Level: 70, LapXPtenths: 8900,
	Helper: 17, LootSource: 28, PetBase: 33422,
	DiaryTask: "desert:complete-a-lap-of-the-pollnivneach-agility-cours",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 6, OverlevelPenalty: true,
		Tiles: []game.Location{loc(3347, 2969, 1), loc(3353, 2975, 1), loc(3359, 2983, 2), loc(3362, 2993, 2), loc(3357, 3002, 2)},
		// PollnivneachRooftop.Agility.js:31-32: desert hard diary
		// gives a 1/3 short cooldown.
		ShortCooldown: []diaryChance{{Diary: "desert", Tier: "hard", Num: 1, Den: 3}},
	},
	Obstacles: []*obstacleEntry{
		{
			// PollnivneachRooftop.Agility.js:39-58.
			ObjectIDs: []int{14935}, Index: 1, Level: 70, XPtenths: 100,
			Route: []game.Location{loc(3351, 2961, 0)},
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sSound(2468, 0, 20),
				sMove(loc(3351, 2962, 1), Anim["JUMP_SHORT"], 20, [2]int{25, 30}, "north", -1),
				sAnim(Anim["JUMP_SHORT"], 20),
				sSound(2468, 0, 20),
				sWait(1),
				sTele(3351, 2964, 1),
				sAnim(Anim["LAND"], 0),
				sWait(1),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:59-79.
			ObjectIDs: []int{14936}, Index: 2, Level: 70, XPtenths: 450,
			Route: []game.Location{loc(3350, 2968, 1)},
			Steps: []step{
				sMove(loc(3350, 2967, -1), Anim["RUN_UP"], 15, [2]int{15, 29}, "north", -1),
				sSound(1936, 0, 0),
				sMove(loc(3350, 2971, 2), Anim["JUMP_HURDLE"], 0, [2]int{8, 50}, "north", 2),
				sSound(2468, 0, 0),
				sMove(loc(3352, 2973, -1), Anim["JUMP_SHORT"], 0, [2]int{25, 59}, "north", 0),
				sWait(2),
				sTele(3352, 2973, 1),
				sAnim(Anim["LAND"], 0),
				sSound(2455, 0, 0),
				sWait(1),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:80-102.
			ObjectIDs: []int{14937}, Index: 3, Level: 70, XPtenths: 650,
			Route: []game.Location{loc(3354, 2976, 1)},
			Steps: []step{
				sAnim(Anim["RUN_UP"], 15),
				sFace(3355, 2977),
				sWait(1),
				sSound(2468, 0, 10),
				sMove(loc(3357, 2977, 2), Anim["JUMP_SHORT"], 10, [2]int{35, 59}, "north", 2),
				sSound(2459, 0, 35),
				sMove(loc(3360, 2977, 2), Anim["HANG"], 0, [2]int{34, 59}, "north", 0),
				sWait(2),
				sTele(3360, 2977, 1),
				sAnim(Anim["LAND"], 0),
				sSound(2455, 0, 0),
				sWait(1),
				sFace(3361, 2978),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:103-117.
			ObjectIDs: []int{14938}, Index: 4, Level: 70, XPtenths: 350,
			Route: []game.Location{loc(3362, 2977, 1)},
			Steps: []step{
				sFace(3365, 2976),
				sWait(1),
				sSound(2468, 0, 15),
				sMove(loc(3365, 2976, 2), Anim["JUMP_SHORT"], 15, [2]int{40, 49}, "east", 2),
				sMove(loc(3366, 2976, 1), Anim["GRAB_LEDGE"], 0, [2]int{25, 30}, "east", -1),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:118-141.
			ObjectIDs: []int{14939}, Index: 5, Level: 70, XPtenths: 750,
			Route: []game.Location{loc(3368, 2976, 1)},
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sSound(2468, 0, 10),
				sMove(loc(3368, 2978, 2), Anim["JUMP_SHORT"], 10, [2]int{35, 49}, "north", 2),
				sSound(2459, 0, 35),
				sMove(loc(3368, 2979, 2), Anim["HANG_SWING"], 0, [2]int{34, 52}, "east", 2),
				sSound(2459, 0, 35),
				sMove(loc(3368, 2982, 2), Anim["HANG_SWING_QUICK"], 0, [2]int{34, 52}, "east", 0),
				sWait(2),
				sTele(3368, 2982, 1),
				sAnim(Anim["LAND"], 0),
				sSound(2455, 0, 0),
				sWait(1),
				sFaceDir("north"),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:142-156.
			ObjectIDs: []int{14940}, Index: 6, Level: 70, XPtenths: 50,
			Steps: []step{
				sWait(1),
				sFaceDir("north"),
				sAnim(Anim["CLIMB_UP"], 15),
				sWait(2),
				sTele(3365, 2983, 2),
				sAnim(resetAnimation, 0),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:157-178.
			ObjectIDs: []int{14941}, Index: 7, Level: 70, XPtenths: 550,
			Route: []game.Location{loc(3358, 2984, 2)},
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sAnim(Anim["MONKEY_BARS_JUMP"], 0),
				sRender(Anim["MONKEY_BARS_CROSS"]),
				sSound(2474, 0, 0),
				sSound(2466, 13, 40),
				sWalk(loc(3358, 2991, -1)),
				sWait(1),
				sRenderNil(),
				sAnim(Anim["MONKEY_BARS_DROP"], 0),
				sSound(2473, 0, 0),
				sWait(1),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:179-197.
			ObjectIDs: []int{14944}, Index: 8, Level: 70, XPtenths: 600,
			Route: []game.Location{loc(3360, 2995, 2)},
			Steps: []step{
				sFaceDir("north"),
				sWait(1),
				sSound(1936, 0, 0),
				sMove(loc(3360, 2997, 3), Anim["JUMP_HURDLE"], 0, [2]int{8, 50}, "north", 2),
				sSound(1936, 0, 10),
				sMove(loc(3359, 3000, 3), Anim["JUMP_HURDLE"], 10, [2]int{18, 60}, "north", 0),
				sWait(2),
				sTele(3359, 3000, 2),
				sWait(1),
			},
		},
		{
			// PollnivneachRooftop.Agility.js:198-220.
			// diaryXp's diary/tier gate has no field (only the XP
			// tenths are kept) — see the report.
			ObjectIDs: []int{14945}, Index: 9, Level: 70, XPtenths: 5400, DiaryXPtenths: 6660,
			Route: []game.Location{loc(3362, 3002, 2)},
			Steps: []step{
				sFace(3363, 3000),
				sWait(1),
				sSound(2461, 0, 0),
				sMove(loc(3363, 3000, 3), Anim["JUMP"], 0, [2]int{15, 45}, "south", 2),
				sAnim(Anim["LEAP"], 15),
				sSound(2462, 0, 15),
				sWait(1),
				sTele(3363, 2998, 0),
				sAnim(Anim["LAND"], 0),
			},
		},
	},
}

// ---- Prifddinas Rooftop ----
// PrifddinasRooftop.Agility.js (rsprox 1149). No marks: the last
// dark hole's 1037.1 is the lap's bulk, paid as obstacle XP.

// prifPortalVarbit is PORTAL_VARBIT (PrifddinasRooftop.Agility.js:8).
const prifPortalVarbit = 9298

// prifPortal is one PORTALS row (PrifddinasRooftop.Agility.js:30-37).
type prifPortal struct {
	after  int
	at     game.Location
	exit   game.Location
	skipTo int
}

var prifPortals = []prifPortal{
	{after: 1, at: loc(3257, 6111, 2), exit: loc(3275, 6105, 2), skipTo: 2},
	{after: 4, at: loc(3270, 6116, 0), exit: loc(2268, 3389, 2), skipTo: 6},
	{after: 7, at: loc(2258, 3386, 2), exit: loc(2244, 3394, 2), skipTo: 8},
	{after: 8, at: loc(2243, 3395, 2), exit: loc(2247, 3405, 2), skipTo: 9},
	{after: 9, at: loc(2248, 3405, 2), exit: loc(2253, 3415, 2), skipTo: 10},
	{after: 10, at: loc(2249, 3419, 2), exit: loc(2262, 3426, 0), skipTo: 11},
}

// prifPortalLocs is PORTAL_LOCS (PrifddinasRooftop.Agility.js:13).
var prifPortalLocs = []int{36241, 36242, 36243, 36244, 36245, 36246}

// attrIntValue reads an int-valued player attribute (persisted
// attributes round-trip through JSON as float64).
func attrIntValue(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func prifddinasSendPortalVarbit(p *game.Player, value int) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(prifPortalVarbit, value)
	}
}

// prifddinasReveal is revealPortal(player, index)
// (PrifddinasRooftop.Agility.js:52-57).
func prifddinasReveal(ctx *stepContext, index int) {
	p := ctx.Player
	if p == nil {
		return
	}
	portal := attrIntValue(p, attrPrifddinasPortal)
	if portal > 0 && prifPortals[portal-1].after == index {
		prifddinasSendPortalVarbit(p, portal)
	}
}

// prifddinasChoosePortal is choosePortal (PrifddinasRooftop.Agility.js:46-50).
func prifddinasChoosePortal(ctx *stepContext) {
	p := ctx.Player
	if p == nil {
		return
	}
	p.SetAttribute(attrPrifddinasPortal, 1+randIntn(len(prifPortals)))
	prifddinasSendPortalVarbit(p, 0)
	prifddinasReveal(ctx, 1)
}

// prifddinasHidePortal is hidePortal (PrifddinasRooftop.Agility.js:59-61).
func prifddinasHidePortal(ctx *stepContext) {
	p := ctx.Player
	if p == nil {
		return
	}
	p.SetAttribute(attrPrifddinasPortal, 0)
	prifddinasSendPortalVarbit(p, 0)
}

// prifddinasSteps prepends the portal reveal run step to an
// indexed obstacle's steps (obstacle(), PrifddinasRooftop.Agility.js:64-73).
func prifddinasSteps(index int, rest []step) []step {
	if index == 1 {
		return joinSteps([]step{sRun(prifddinasChoosePortal)}, rest)
	}
	return joinSteps([]step{sRun(func(ctx *stepContext) { prifddinasReveal(ctx, index) })}, rest)
}

// prifddinasRopeFall is ropeFall(failTile, cry)
// (PrifddinasRooftop.Agility.js:76-96). The fail branch's render
// has no field — see the report.
func prifddinasRopeFall(failTile game.Location, cry string) *failBranch {
	return &failBranch{
		BaseChance: 75, NeverFailLevel: 91, XPTenths: 0,
		Steps: []step{
			sWalk(failTile),
			sRenderNil(),
			sAnim(Anim["ROPE_FALL"], 0),
			sWait(1),
			sTele(failTile.X, failTile.Y+1, 0),
			sAnim(Anim["HIT_GROUND"], 0),
			sWait(2),
			sHitRange(7, 9),
			sWait(1),
			sSay(cry),
		},
	}
}

// prifddinasDarkHole is darkHole(destination)
// (PrifddinasRooftop.Agility.js:98-100).
func prifddinasDarkHole(dest game.Location) []step {
	return []step{
		sAnim(Anim["CLIMB_DOWN"], 0),
		sWait(2),
		sTeleLoc(dest),
		sWait(3),
	}
}

// prifddinasPortalEntries builds the six portal entries
// (PrifddinasRooftop.Agility.js:180-198). The TS has one entry
// over PORTAL_LOCS with a context-dependent skipTo; Go splits it
// into one entry per loc with a static SkipTo.
func prifddinasPortalEntries() []*obstacleEntry {
	out := []*obstacleEntry{}
	for i, portal := range prifPortals {
		i, portal := i, portal
		out = append(out, &obstacleEntry{
			ObjectIDs: []int{prifPortalLocs[i]},
			At:        &portal.at,
			Level:     75, XPtenths: 819,
			// PrifddinasRooftop.Agility.js:82: only the portal
			// whose varbit is set is active.
			Precondition: func(ctx *stepContext) string {
				if ctx == nil || ctx.Player == nil {
					return "The portal is not active."
				}
				if attrIntValue(ctx.Player, attrPrifddinasPortal) == i+1 {
					return ""
				}
				return "The portal is not active."
			},
			StepsFn: func(ctx *stepContext) []step {
				return []step{
					sFace(portal.at.X, portal.at.Y),
					sWait(1),
					sWalk(portal.at),
					sTeleLoc(portal.exit),
				}
			},
			SkipTo:    portal.skipTo,
			OnSuccess: prifddinasHidePortal,
			// gives: crystal shard (ItemIdentifiers.CRYSTAL_SHARD
			// 23962) with its message (PrifddinasRooftop.Agility.js:91).
			Gives: []giveTake{{ItemID: 23962, Amount: 1, Message: "You find a crystal shard on your way through the portal."}},
		})
	}
	return out
}

var prifddinasCourse = &course{
	// PrifddinasRooftop.Agility.js:103-112.
	Key: "prifddinas", Name: "Prifddinas Agility Course", Level: 75, LapXPtenths: 12852,
	Helper: 18, LootSource: 18, PetBase: 25146,
	Obstacles: joinObstacles(
		[]*obstacleEntry{
			{
				// PrifddinasRooftop.Agility.js:114.
				ObjectIDs: []int{36221}, Index: 1, Level: 75, XPtenths: 115,
				Route: []game.Location{loc(3253, 6109, 0)},
				Steps: prifddinasSteps(1, climb(loc(3255, 6109, 2), Anim["CLIMB_UP"], 1)),
			},
			{
				// PrifddinasRooftop.Agility.js:115-118.
				ObjectIDs: []int{36225}, Index: 2, Level: 75, XPtenths: 307,
				Route:    []game.Location{loc(3257, 6105, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps:    prifddinasSteps(2, balance(loc(3272, 6105, -1))),
				Fail:     prifddinasRopeFall(loc(3263, 6105, -1), "Ouch!!"),
			},
			{
				// PrifddinasRooftop.Agility.js:119-151.
				ObjectIDs: []int{36227}, Index: 3, Level: 75, XPtenths: 281,
				Route: []game.Location{loc(3273, 6105, 2)},
				Steps: prifddinasSteps(3, []step{
					sFaceDir("north"),
					sAnim(Anim["GRAB_LEDGE"], 0),
					sTele(3273, 6106, 2),
					sWait(1),
					sTele(3273, 6107, 2),
					sFace(3269, 6112),
					sWait(1),
					sMove(loc(3269, 6112, -1), Anim["JUMP_HURDLE"], 0, [2]int{0, 60}, "west", 2),
				}),
				Fail: &failBranch{
					BaseChance: 75, NeverFailLevel: 91, XPTenths: 0,
					Steps: []step{
						sFaceDir("north"),
						sAnim(Anim["GRAB_LEDGE"], 0),
						sTele(3273, 6106, 2),
						sWait(1),
						sTele(3273, 6107, 2),
						sWait(1),
						sMove(loc(3272, 6108, -1), Anim["FAIL_JUMP"], 0, [2]int{0, 60}, "", 2),
						sTele(3272, 6108, 1),
						sAnim(Anim["FREE_FALL"], 0),
						sWait(1),
						sTele(3272, 6108, 0),
						sAnim(Anim["HIT_GROUND"], 0),
						sWait(2),
						sHitRange(7, 9),
						sWait(1),
						sSay("Ow!!"),
					},
				},
			},
			{
				// PrifddinasRooftop.Agility.js:153-157.
				ObjectIDs: []int{36228}, Index: 4, Level: 75, XPtenths: 230,
				Route: []game.Location{loc(3269, 6115, 2)},
				Steps: prifddinasSteps(4, []step{
					sAnim(Anim["LEAP"], 0),
					sWait(1),
					sAnim(Anim["LAND"], 0),
					sTele(3269, 6117, 0),
				}),
			},
			{
				// PrifddinasRooftop.Agility.js:159.
				ObjectIDs: []int{36229}, Index: 5, Level: 75, XPtenths: 115,
				Route: []game.Location{loc(3269, 6117, 0)},
				Steps: prifddinasSteps(5, prifddinasDarkHole(loc(2269, 3389, 0))),
			},
			{
				// PrifddinasRooftop.Agility.js:160.
				ObjectIDs: []int{36231}, Index: 6, Level: 75, XPtenths: 0,
				Route: []game.Location{loc(2271, 3393, 0)},
				Steps: prifddinasSteps(6, climb(loc(2269, 3393, 2), Anim["CLIMB_UP"], 2)),
			},
			{
				// PrifddinasRooftop.Agility.js:161-163.
				ObjectIDs: []int{36233}, Index: 7, Level: 75, XPtenths: 256,
				Route:    []game.Location{loc(2265, 3390, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps:    prifddinasSteps(7, balance(loc(2257, 3390, -1))),
			},
			{
				// PrifddinasRooftop.Agility.js:164-167.
				ObjectIDs: []int{36234}, Index: 8, Level: 75, XPtenths: 307,
				Route:    []game.Location{loc(2254, 3390, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps:    prifddinasSteps(8, balance(loc(2247, 3397, -1))),
				Fail:     prifddinasRopeFall(loc(2250, 3394, -1), "Gah!!!"),
			},
			{
				// PrifddinasRooftop.Agility.js:168-170.
				ObjectIDs: []int{36235}, Index: 9, Level: 75, XPtenths: 256,
				Route:    []game.Location{loc(2246, 3398, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps:    prifddinasSteps(9, balance(loc(2246, 3406, -1))),
			},
			{
				// PrifddinasRooftop.Agility.js:171-173.
				ObjectIDs: []int{36236}, Index: 10, Level: 75, XPtenths: 307,
				Route:    []game.Location{loc(2244, 3409, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps:    prifddinasSteps(10, balance(loc(2244, 3410, -1), loc(2250, 3416, -1))),
			},
			{
				// PrifddinasRooftop.Agility.js:174-176.
				ObjectIDs: []int{36237}, Index: 11, Level: 75, XPtenths: 307,
				Route:    []game.Location{loc(2253, 3418, 2)},
				RenderID: intPtr(Anim["BALANCE_WALK"]),
				Steps: prifddinasSteps(11, []step{
					sWalk(loc(2260, 3425, -1)),
					sTele(2260, 3425, 0),
				}),
			},
			{
				// PrifddinasRooftop.Agility.js:177-179.
				ObjectIDs: []int{36238}, Index: 12, Level: 75, XPtenths: 10371,
				Route:     []game.Location{loc(2258, 3431, 0)},
				Steps:     prifddinasSteps(12, prifddinasDarkHole(loc(3240, 6109, 0))),
				OnSuccess: prifddinasHidePortal,
			},
		},
		prifddinasPortalEntries(),
		[]*obstacleEntry{
			{
				// PrifddinasRooftop.Agility.js:200-205 (exit ladder).
				ObjectIDs: []int{36232}, Index: 0, Level: 75, XPtenths: 0,
				Route: []game.Location{loc(2243, 3392, 0)},
				Steps: climb(loc(2243, 3394, 2), Anim["CLIMB_UP"], 2),
			},
		},
	),
}

// ---- Rellekka Rooftop ----
// RellekkaRooftop.Agility.js (rsprox 1757, 1864, 1885).

// rellekkaRunningLeap is runningLeap(object, index, landing, xp)
// (RellekkaRooftop.Agility.js:16-31).
func rellekkaRunningLeap(landing game.Location) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		obj := ctxObjLoc(ctx)
		return []step{
			sFace(obj.X, obj.Y),
			sWait(1),
			sAnim(Anim["RUN_UP"], 15),
			sWait(1),
			sSound(1936, 0, 0),
			sMove(landing, Anim["JUMP_HURDLE"], 0, [2]int{8, 50}, "", 2),
		}
	}
}

var rellekkaCourse = &course{
	// RellekkaRooftop.Agility.js:34-53.
	Key: "rellekka", Name: "Rellekka Rooftop", Level: 80, LapXPtenths: 7800,
	Helper: 19, LootSource: 29, PetBase: 31063,
	DiaryTask: "fremennik:complete-a-lap-of-the-rellekka-agility-course",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 5, OverlevelPenalty: true,
		Tiles: []game.Location{loc(2623, 3675, 3), loc(2628, 3652, 3), loc(2629, 3653, 3), loc(2641, 3650, 3), loc(2642, 3651, 3)},
		// RellekkaRooftop.Agility.js:48-49: fremennik hard diary
		// gives a 1/3 short cooldown.
		ShortCooldown: []diaryChance{{Diary: "fremennik", Tier: "hard", Num: 1, Den: 3}},
	},
	Obstacles: []*obstacleEntry{
		{
			// RellekkaRooftop.Agility.js:55-60.
			ObjectIDs: []int{14946}, Index: 1, Level: 80, XPtenths: 200,
			Steps: []step{
				sWait(1),
				sAnim(Anim["CLIMB_UP"], 15),
				sWait(2),
				sTele(2625, 3676, 3),
				sAnim(resetAnimation, 0),
			},
		},
		{
			// RellekkaRooftop.Agility.js:62 (runningLeap, index 2).
			ObjectIDs: []int{14947}, Index: 2, Level: 80, XPtenths: 300,
			StepsFn: rellekkaRunningLeap(loc(2622, 3668, 3)),
		},
		{
			// RellekkaRooftop.Agility.js:63-89.
			ObjectIDs: []int{14987}, Index: 3, Level: 80, XPtenths: 400,
			Route:    []game.Location{loc(2622, 3658, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sWait(2),
				sSound(2495, 3, 0),
				sWalk(loc(2626, 3654, -1)),
			},
			Fail: &failBranch{
				NeverFailLevel: 85,
				StepsFn: func(ctx *stepContext) []step {
					// ceil(HP/10): the TS hit is computed from the
					// player's current Hitpoints at fail time.
					hp := 0
					if ctx != nil && ctx.Player != nil {
						hp = ctx.Player.Skills().CurrentLevel(game.SkillHitpoints)
					}
					damage := (hp + 9) / 10
					return []step{
						sWait(2),
						sSound(2495, 3, 0),
						sWalk(loc(2624, 3656, -1)),
						sAnim(Anim["BALANCE_FALL"], 0),
						sSound(2493, 10, 0),
						sWait(1),
						sTele(2624, 3656, 0),
						sHitFlat(damage),
						sSound(2455, 0, 0),
					}
				},
			},
		},
		{
			// RellekkaRooftop.Agility.js:90-114.
			ObjectIDs: []int{14990}, Index: 4, Level: 80, XPtenths: 850,
			Route: []game.Location{loc(2629, 3655, 3)},
			StepsFn: func(ctx *stepContext) []step {
				obj := ctxObjLoc(ctx)
				return []step{
					sFace(obj.X, obj.Y),
					sWait(1),
					sSound(2468, 0, 20),
					sMove(loc(2629, 3658, -1), Anim["JUMP_SHORT"], 20, [2]int{25, 30}, "north", -1),
					sAnim(Anim["LEDGE_STEP_OFF"], 0),
					sFaceDir("east"),
					sSound(2451, 4, 0),
					sRender(Anim["LEDGE_WALK_BACK"]),
					sWait(1),
					sWalk(loc(2633, 3658, -1)),
					sSound(2451, 2, 10),
					sWalk(loc(2635, 3658, -1)),
					sRender(Anim["BALANCE_WALK"]),
					sSound(2495, 4, 0),
					sWalk(loc(2639, 3654, -1), loc(2639, 3653, -1)),
					sWait(1),
				}
			},
		},
		{
			// RellekkaRooftop.Agility.js:116 (runningLeap, index 5).
			ObjectIDs: []int{14991}, Index: 5, Level: 80, XPtenths: 250,
			StepsFn: rellekkaRunningLeap(loc(2643, 3657, 3)),
		},
		{
			// RellekkaRooftop.Agility.js:117-132.
			ObjectIDs: []int{14992}, Index: 6, Level: 80, XPtenths: 1050,
			Route:    []game.Location{loc(2647, 3662, 3)},
			RenderID: intPtr(Anim["BALANCE_WALK"]),
			Steps: []step{
				sWait(1),
				sFace(2648, 3663),
				sWait(1),
				sSound(2495, 6, 0),
				sWalk(loc(2647, 3663, -1), loc(2654, 3670, -1), loc(2655, 3670, -1)),
				sWait(1),
			},
		},
		{
			// RellekkaRooftop.Agility.js:133-154.
			// diaryXp's diary/tier gate has no field (only the XP
			// tenths are kept) — see the report.
			ObjectIDs: []int{14994}, Index: 7, Level: 80, XPtenths: 4750, DiaryXPtenths: 6150,
			StepsFn: func(ctx *stepContext) []step {
				obj := ctxObjLoc(ctx)
				return []step{
					sFace(obj.X, obj.Y),
					sWait(1),
					sAnim(Anim["LEAP"], 15),
					sSound(2462, 0, 15),
					sWait(1),
					sTele(2653, 3676, 0),
					sAnim(Anim["LAND"], 0),
					sComplete(),
					sWait(1),
					sWalk(loc(2652, 3676, -1)),
				}
			},
		},
	},
}

// ---- Ardougne Rooftop ----
// ArdougneRooftop.Agility.js (rsprox 787, Grid Master rev 234).

// ardougneHop is hop(destination, jump) (ArdougneRooftop.Agility.js:19-27).
func ardougneHop(dest game.Location, jump int) []step {
	return []step{
		sAnim(jump, 15),
		sSound(2462, 0, 15),
		sWait(1),
		sTeleLoc(dest),
		sAnim(Anim["LAND"], 0),
	}
}

var ardougneCourse = &course{
	// ArdougneRooftop.Agility.js:26-46.
	Key: "ardougne", Name: "Ardougne Rooftop", Level: 90, LapXPtenths: 8890,
	Helper: 20, LootSource: 30, PetBase: 34440,
	DiaryTask: "ardougne:complete-a-lap-of-ardougne-s-rooftop-agility-cou",
	Marks: &marksSpec{
		ChanceNum: 2, ChanceDen: 3, OverlevelPenalty: true,
		Tiles: []game.Location{loc(2657, 3318, 3)},
		Rerolls: []diaryChance{
			{Diary: "ardougne", Tier: "elite", Num: 25, Den: 100},
		},
		// ArdougneRooftop.Agility.js:42-43: ardougne elite diary
		// gives a 50% short cooldown.
		ShortCooldown: []diaryChance{{Diary: "ardougne", Tier: "elite", Num: 1, Den: 2}},
	},
	Obstacles: []*obstacleEntry{
		{
			// ArdougneRooftop.Agility.js:48-69.
			ObjectIDs: []int{15608}, Index: 1, Level: 90, XPtenths: 430,
			StepsFn: func(ctx *stepContext) []step {
				return []step{
					ctxFaceLoc(ctx),
					sWait(1),
					sAnim(Anim["CLIMB_WALL"], 15),
					sWait(1),
					sTele(2673, 3298, 1),
					sAnim(Anim["CLIMB_WALL"], 0),
					sWait(1),
					sTele(2673, 3298, 2),
					sAnim(Anim["CLIMB_WALL"], 0),
					sWait(1),
					sTele(2671, 3299, 3),
					sAnim(Anim["LAND"], 0),
					sWait(1),
				}
			},
		},
		{
			// ArdougneRooftop.Agility.js:70-89.
			ObjectIDs: []int{15609}, Index: 2, Level: 90, XPtenths: 650,
			StepsFn: func(ctx *stepContext) []step {
				return joinSteps(
					[]step{
						ctxFaceLoc(ctx),
						sWait(1),
						sFace(2667, 3311),
						sWait(1),
					},
					ardougneHop(loc(2667, 3311, 1), Anim["LEAP"]),
					[]step{
						sFace(2665, 3315),
						sWait(1),
					},
					ardougneHop(loc(2665, 3315, 1), Anim["LEAP"]),
					[]step{sWait(1)},
					ardougneHop(loc(2665, 3318, 3), Anim["JUMP_SHORT"]),
					[]step{sWait(1)},
				)
			},
		},
		{
			// ArdougneRooftop.Agility.js:90-106.
			ObjectIDs: []int{26635}, Index: 3, Level: 90, XPtenths: 500,
			Route: []game.Location{loc(2662, 3318, 3)},
			Steps: []step{
				sFaceDir("west"),
				sWait(2),
				sRender(Anim["BALANCE_WALK"]),
				sSound(2495, 4, 0),
				sWalkArrive(loc(2656, 3318, -1)),
				sRenderNil(),
				sWait(1),
			},
		},
		{
			// ArdougneRooftop.Agility.js:107-120.
			ObjectIDs: []int{15610}, Index: 4, Level: 90, XPtenths: 210,
			Route: []game.Location{loc(2654, 3318, 3)},
			StepsFn: func(ctx *stepContext) []step {
				return joinSteps(
					[]step{
						ctxFaceLoc(ctx),
						sWait(1),
						sFace(2653, 3314),
					},
					ardougneHop(loc(2653, 3314, 3), Anim["LEAP"]),
					[]step{sWait(1)},
				)
			},
		},
		{
			// ArdougneRooftop.Agility.js:121-135.
			ObjectIDs: []int{15611}, Index: 5, Level: 90, XPtenths: 280,
			Route: []game.Location{loc(2653, 3310, 3)},
			StepsFn: func(ctx *stepContext) []step {
				return joinSteps(
					[]step{
						ctxFaceLoc(ctx),
						sWait(1),
						sFace(2651, 3309),
						sWait(1),
					},
					ardougneHop(loc(2651, 3309, 3), Anim["JUMP_ACROSS"]),
					[]step{sWait(1)},
				)
			},
		},
		{
			// ArdougneRooftop.Agility.js:136-156.
			ObjectIDs: []int{28912}, Index: 6, Level: 90, XPtenths: 570,
			Route: []game.Location{loc(2653, 3300, 3)},
			// ArdougneRooftop.Agility.js:139-141: the gap cannot
			// be crossed back from (2654, 3299).
			Precondition: func(ctx *stepContext) string {
				pos := ctxPos(ctx)
				if pos.X == 2654 && pos.Y == 3299 {
					return "You can't go back from here."
				}
				return ""
			},
			Steps: []step{
				sFaceDir("east"),
				sWait(1),
				sAnim(Anim["LEDGE_TURN"], 0),
				sRender(Anim["LEDGE_WALK"]),
				sWalk(loc(2654, 3299, -1)),
				sSound(2451, 3, 0),
				sWalk(loc(2656, 3297, -1)),
				sWait(1),
				sRenderNil(),
				sAnim(Anim["LEDGE_TURN_BACK"], 0),
			},
		},
		{
			// ArdougneRooftop.Agility.js:157-183.
			ObjectIDs: []int{15612}, Index: 7, Level: 90, XPtenths: 6250,
			Steps: joinSteps(
				[]step{sFaceDir("east")},
				ardougneHop(loc(2658, 3298, 1), Anim["LEAP"]),
				[]step{
					sWait(2),
					sWalk(loc(2661, 3298, -1)),
					sWait(2),
					sSound(2461, 0, 0),
					sMove(loc(2663, 3297, -1), Anim["JUMP"], 0, [2]int{15, 30}, "east", -1),
					sWalk(loc(2666, 3297, -1)),
					sWait(2),
					sSound(2461, 0, 0),
					sMove(loc(2667, 3297, -1), Anim["JUMP"], 0, [2]int{15, 30}, "east", -1),
					sAnim(Anim["LEAP"], 0),
					sSound(2462, 0, 0),
					sWait(1),
					sTele(2668, 3297, 0),
					sAnim(Anim["LAND"], 0),
					sWait(1),
				},
			),
		},
	},
}

// courseDefinitions is the transcribed course table
// (Courses.Agility.js:3-22, ascending level order).
var courseDefinitions = []*course{
	gnomeCourse,
	shayzienBasicCourse,
	draynorCourse,
	alKharidCourse,
	varrockCourse,
	pyramidCourse,
	barbarianCourse,
	canifisCourse,
	shayzienAdvancedCourse,
	apeAtollCourse,
	faladorCourse,
	wyrmBasicCourse,
	wildernessCourse,
	seersCourse,
	werewolfCourse,
	wyrmAdvancedCourse,
	pollnivneachCourse,
	prifddinasCourse,
	rellekkaCourse,
	ardougneCourse,
}
