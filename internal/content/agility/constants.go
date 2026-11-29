package agility

// constants.go — animation ids + hub constants, transcribed from
// Constants.Agility.js (Anim, Object.freeze) and the entry plugin.
// Ids are transcribed verbatim; nothing here is resolved against
// the cache (sequence ids are cache ids already).

// Anim is the animation-id table (Constants.Agility.js:2-52).
var Anim = map[string]int{
	"CLIMB_UP":                828,
	"CLIMB_DOWN":              827,
	"CLIMB_WALL":              737,
	"CLIMB_ROCKS":             740,
	"CLIMB_ROCKS_DOWN":        3063,
	"CLIMB_LOW_WALL":          839,
	"CLIMB_LOW_WALL_PYRAMID":  840,
	"JUMP":                    741,
	"JUMP_HURDLE":             1603,
	"JUMP_SHORT":              2583,
	"JUMP_ACROSS":             7133,
	"LEAP":                    2586,
	"LAND":                    2588,
	"GRAB_LEDGE":              2585,
	"RUN_UP":                  1995,
	"POLE_VAULT":              7132,
	"TABLE_LEAP":              4789,
	"ROPE_SWING":              751,
	"SQUEEZE_PIPE":            749,
	"CLIMB_TREE":              1765,
	"HANG":                    1118,
	"HANG_DROP":               1120,
	"HANG_SWING":              1122,
	"HANG_SWING_QUICK":        1124,
	"ZIPLINE_GRIP":            1601,
	"ZIPLINE_SLIDE":           1602,
	"MONKEY_BARS_JUMP":        742,
	"MONKEY_BARS_DROP":        743,
	"MONKEY_BARS_CROSS":       744,
	"LEDGE_TURN":              753,
	"LEDGE_TURN_BACK":         759,
	"LEDGE_STEP_OFF":          752,
	"BALANCE_WALK":            762,
	"BALANCE_STAND":           763,
	"BALANCE_FALL":            764,
	"LEDGE_WALK":              756,
	"LEDGE_WALK_BACK":         754,
	"ROPE_FALL":               770,
	"FREE_FALL":               768,
	"FAIL_JUMP":               769,
	"HIT_GROUND":              4367,
	"PYRAMID_GAP_START":       3057,
	"PYRAMID_GAP_SLIDE":       3060,
	"PYRAMID_GAP_FALL":        3056,
	"PYRAMID_GAP_FINISH":      3058,
	"PYRAMID_LEDGE_FALL":      3062,
	"PYRAMID_JUMP":            3067,
	"PYRAMID_JUMP_FALL":       3068,
	"PYRAMID_PLANK_FALL_BACK": 3069,
	"OBJECT_ROPE_SWING":       497,
}

const (
	// busyVarbit is the BUSY varbit set while a course obstacle
	// runs (ObstacleRunner.Agility.js lock()).
	busyVarbit = 12393
	// highlightVarbit is the lap-helper highlight varbit
	// (Agility.plugin.js completeLap).
	highlightVarbit = 13140
	// wyrmProgressVarbitBasic / wyrmProgressVarbitAdvanced track
	// Colossal Wyrm lap progress (11292 / 11293).
	wyrmProgressVarbitBasic    = 11292
	wyrmProgressVarbitAdvanced = 11293
	// pyramidTopVarbit / pyramidLevelVarbit track the Pyramid-top
	// item and the fall level (1556 / 1550).
	pyramidTopVarbit   = 1556
	pyramidLevelVarbit = 1550
	// helperScript5173 / helperScript5174 are the lap-helper
	// client scripts run on lap completion.
	helperScript5173 = 5173
	helperScript5174 = 5174
	// helperEnum is enum 3507 (course helper ids);
	// lootSourceEnum is enum 4976 (course loot sources).
	helperEnum     = 3507
	lootSourceEnum = 4976
	// lootTrackerCategory is the loot-tracker category for laps.
	lootTrackerCategory = 5
	// markDespawnTicks is the Mark of Grace ground-item lifetime.
	markDespawnTicks = 1000
	// markCooldownMinutes is the whole-clock-minute cooldown
	// between mark rolls.
	markCooldownMinutes = 3
	// markShortCooldownMinutes is the diary short cooldown.
	markShortCooldownMinutes = 2
)

// Persist-attribute keys (Agility.plugin.js register; kebab-case
// namespaced per the upstream server AGENTS.md rule 14).
const (
	attrProgress         = "agility.progress"             // {course,index}
	attrLaps             = "agility.laps"                 // map course->count
	attrLapCounterOff    = "agility.lap-counter-off"      // Grace toggle
	attrMarkCooldown     = "agility:mark-cooldown-minute" // default 0
	attrPyramidTop       = "agility.pyramid.top"          // default false
	attrPrifddinasPortal = "agility.prifddinas.portal"
	attrEnergyCarry      = "agility.energy-carry"   // rooftop +1.5% fractional carry
	attrCrossingUntil    = "agility:crossing-until" // holdAgilityCrossing window
	attrObstacle         = "agility.obstacle"       // running task (busy lock)
)
