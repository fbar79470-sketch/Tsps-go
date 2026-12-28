package agility

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// types.go — the shared step model + table shapes for the Agility
// port (PHASE58_PLAN.md §4.1). These types are FIXED: the course,
// shortcut, and runner workers build against them. Do not rename
// fields or change their meaning; if a TS shape does not fit, report
// it to the coordinator instead of reshaping a type — the
// coordinator adjusts this file centrally.
//
// The step model mirrors ObstacleRunner.Agility.js (~:3-38, the step
// objects) and applyStep (~:280, the step kinds). Coordinates are
// absolute; an omitted plane means the player's current plane (the
// runner fills it in at execution time).

// stepKind is one ObstacleRunner step kind.
type stepKind int

const (
	stepAnim stepKind = iota
	stepRender
	stepWalk
	stepMove
	stepTele
	stepWait
	stepFace
	stepFaceDir
	stepHit
	stepMsg
	stepSay
	stepVarbit
	stepSound
	stepAreaSound
	stepGfx
	stepObjAnim
	stepMerge
	stepComplete
	stepRun
)

// msgKind is the message flavour of a stepMsg step
// (ObstacleRunner.Agility.js sendMessage).
type msgKind int

const (
	msgSpam    msgKind = iota // player.spamMessage
	msgMesbox                 // mesbox dialogue
	msgItembox                // itembox dialogue
)

// hitKind selects which fields of a stepHit step apply
// ({hit: n | [min,max] | {percent, plus, max?}}).
type hitKind int

const (
	hitNone hitKind = iota
	hitFlat
	hitRange
	hitPercent
)

// step is one step in an obstacle/shortcut run.
type step struct {
	kind stepKind
	// anim: the sequence id and client-cycle delay.
	animID, animDelay int
	// render: the walk/stand override sequence id; nil restores.
	renderID *int
	// walk: the forced-walk path (1 tile/tick ignoring clipping),
	// tiles per tick (0 = 1), and the on-arrival hook (runs the
	// following steps on the arrival tick when set).
	walk             []game.Location
	walkTilesPerTick int
	walkOnArrive     func(*stepContext)
	// move: the ForceMovement exact-move destination, animation,
	// speed [cycles], direction (0-3 north/east/south/west), and
	// ticks before landing. moveTicks -1 = default 1 tick;
	// moveTicks 0 = no landing step (landing left to a later tele).
	moveTo        game.Location
	moveAnim      int
	moveAnimDelay int
	moveSpeed     [2]int
	moveDir       int
	moveTicks     int
	// tele: the destination tile.
	teleTo game.Location
	// wait: the ticks to pause.
	waitTicks int
	// face: the tile to face; faceDir: the direction 0-3.
	faceTo  game.Location
	faceDir int
	// hit: the damage form (see hitKind).
	hitKind         hitKind
	hitFlat         int
	hitMin, hitMax  int
	hitPercent      int
	hitPlus, hitCap int
	// msg: the line + flavour; msgItem is the itembox item id.
	msg     string
	msgKind msgKind
	msgItem int
	// varbit: the varbit id and value.
	varbitID, varbitValue int
	// sound: the sound id, loop count, and client-cycle delay.
	soundID, soundLoops, soundDelay int
	// areaSound: the sound id, the tile it plays at, and the radius.
	areaSoundID     int
	areaSoundAt     game.Location
	areaSoundRadius int
	// gfx: the spotanim id, client-cycle delay, and height.
	gfxID, gfxDelay, gfxHeight int
	// objAnim: the object animation id.
	objAnimID int
	// merge: the legacy merge packet bounds. start/end are
	// CLIENT CYCLES (Player.ts:1111 mergeObject(object, start,
	// end, bounds)), not tiles — the shortcut compiler used to
	// encode them in a Location's X; they are plain ints now.
	mergeStartCycle, mergeEndCycle             int
	mergeMinX, mergeMinZ, mergeMaxX, mergeMaxZ int
	// run: the escape-hatch behaviour, run with the context.
	run func(*stepContext)
}

// stepContext is the run context a step receives
// (ObstacleRunner.Agility.js run(context, ...)): the player, the
// object the run plays on, and the course/obstacle it belongs to
// (nil for a pure shortcut run).
type stepContext struct {
	Player   *game.Player
	Object   plugins.GameObject
	Course   *course
	Obstacle *obstacleEntry
	Shortcut *shortcutEntry
}

// obstacleMessage is one start/end line of an obstacle
// (Agility.plugin.js attemptObstacle/finishObstacle): the text
// plus its flavour — plain (a game message), spam, or mesbox.
// TS start/end are string | {spam} | {mesbox} | {itembox};
// no course start/end is an itembox, so no item id is carried.
type obstacleMessage struct {
	Text string
	Kind msgKind // msgPlain (zero) is a plain game message
}

// skillReq is one skill level in a requires alternative.
type skillReq struct {
	Skill string // TS Skill name, e.g. "Agility"
	Level int
}

// itemReq is one item (id + amount) in a requires alternative.
// Message is the refusal when the player carries none of the
// ids (TS `items` entries carry their own message).
type itemReq struct {
	ItemID  int
	Amount  int
	Message string
}

// equippedCheck is one equipped requirement (ShortcutData
// .Agility.js requirementsOf / Agility.plugin.js unmet): the
// slot, the ids that satisfy it (any one), or a name the worn
// item's name must contain — and the refusal message. The
// grapple alternatives check a crossbow by name in the weapon
// slot plus the mithril grapple 9419 in the ammunition slot.
type equippedCheck struct {
	Slot         string // TS slot name: "weapon", "ammunition", "feet", ...
	ItemIDs      []int
	NameContains string
	Message      string
}

// questReq is one quest gate in a requires alternative: the
// quest key, whether "started" (not "complete") is enough, and
// the refusal message.
type questReq struct {
	Key     string
	Started bool
	Message string
}

// diaryReq is the diary gate in a requires alternative: the
// diary key + tier, whether it is enforced, and the refusal
// message. All transcribed diary entries have Enforce false,
// so the gate never blocks in Go — but the data is kept.
type diaryReq struct {
	Key     string
	Tier    string
	Message string
	Enforce bool
}

// requireAlt is one alternative of a `requires` list
// (ShortcutData.Agility.js requirementsOf): the first met
// alternative wins and may swap in its own steps/method/start/end.
type requireAlt struct {
	Method string
	Skills []skillReq
	// Equipped checks, in order (TS checks each in turn).
	Equipped []equippedCheck
	Items    []itemReq
	// Quest gates, in order (all must pass).
	Quests []questReq
	// Diary gate (nil = none).
	Diary *diaryReq
	// SlayerTask, when true, requires a current Slayer task
	// whose name contains one of the (single) task names in
	// TS; SlayerTaskMessage is its refusal.
	SlayerTask        bool
	SlayerTaskMessage string
	// Steps/StepsFn replace the entry's own steps when this
	// alternative is the one met.
	Steps   []step
	StepsFn func(*stepContext) []step
	Cross   bool
	Params  map[string]string
	Start   *game.Location
	End     *game.Location
}

// failBranch is the failure branch of an obstacle/shortcut
// (failOf): either the OSRS skilling roll (Low/High) or the linear
// form (BaseChance -> 100% at NeverFailLevel, default req+20).
type failBranch struct {
	Low, High      int
	BaseChance     float64
	NeverFailLevel int
	FromLevel      int
	XPTenths       int
	Steps          []step
	StepsFn        func(*stepContext) []step
	// Cross + Hit: a failed attempt still crosses, taking damage.
	Cross      bool
	HitKind    hitKind
	HitFlat    int
	HitMin     int
	HitMax     int
	HitPercent int
	HitPlus    int
	HitCap     int
	// StartMsg/EndMsg are the failure's start/end lines
	// (Agility.plugin.js attemptObstacle/finishObstacle:
	// startMessage = fail?.start ?? obstacle.start, endMessage
	// = fail?.end). The shortcut compiler folds fail end
	// messages into compiledFail.EndMsg; course fails carry
	// them here.
	StartMsg obstacleMessage
	EndMsg   obstacleMessage
	// RenderID is the render while the fail steps run (TS
	// fail.render; the Wilderness log fail walks the log).
	RenderID *int
}

// giveTake is one item grant/take (gives/takes). Message is
// the line sent with the grant (Prifddinas's crystal shard);
// takes never carry one. Amount 0 on a take means take all
// (TS takeAll).
type giveTake struct {
	ItemID  int
	Amount  int
	Message string
}

// diaryChance is one diary-tier second chance for a mark roll:
// the diary + tier that must be complete, and the chance as an
// exact fraction (e.g. 0.15 = 3/20). TS lists the best tier
// first; diaryBonusChance takes the first complete one.
type diaryChance struct {
	Diary    string
	Tier     string
	Num, Den int
}

// marksSpec is a course's marks-of-grace block.
type marksSpec struct {
	// ChanceNum/ChanceDen is the base roll (default 2/6).
	ChanceNum, ChanceDen int
	Tiles                []game.Location
	// OverlevelPenalty true unless the course sets it false
	// (Canifis: documented game bug, no penalty).
	OverlevelPenalty bool
	Rerolls          []diaryChance
	ShortCooldown    []diaryChance
}

// obstacleEntry is one indexed obstacle of a course
// (Agility.plugin.js buildIndex: OBSTACLES_BY_OBJECT).
type obstacleEntry struct {
	ObjectIDs []int
	// At disambiguates entries sharing an object id.
	At *game.Location
	// NPCName is set for NPC-triggered entries (Werewolf stick
	// hand-in); ObjectIDs is empty then.
	NPCName  string
	Index    int
	Level    int
	XPtenths int
	// Steps is the literal step list; StepsFn is the
	// context-dependent form (TS: a function of context returning
	// steps). StepsFn wins when set.
	Steps    []step
	StepsFn  func(*stepContext) []step
	Start    *game.Location
	End      *game.Location
	Option   string
	Route    []game.Location
	Fail     *failBranch
	Requires []requireAlt
	// Precondition is the extra gate before the roll (nil =
	// pass): it returns "" when the attempt may proceed, else
	// the refusal message (Agility.plugin.js attemptObstacle:
	// `blocked = obstacle.precondition?.(context)`).
	Precondition func(*stepContext) string
	// ForceFail always fails the attempt (Ape Atoll humans):
	// the forced branch is Fail itself (Agility.plugin.js:
	// `forced ?? obstacle.fail`, where forceFail returns the
	// human-slip branch). The monkey-fall branch is
	// unreachable without the greegree system (gap 41).
	ForceFail bool
	OnSuccess func(*stepContext)
	Gives     []giveTake
	Takes     []giveTake
	// SkipTo jumps the lap ahead (Prifddinas portal).
	SkipTo int
	// StartsLap marks an entry that begins a lap. nil means
	// the TS default (index 1); a non-nil value is explicit
	// (the Pyramid low wall sets false — it is index 1 but
	// never starts a lap). StartsLapFn wins when set (the
	// Pyramid stairs: up from the ground floor only).
	StartsLap   *bool
	StartsLapFn func(*stepContext) bool
	// KeepAnimation lets a successful delayed pose finish
	// after movement unlocks (Falador hand holds + edge,
	// Wilderness ropeswing).
	KeepAnimation bool
	// XPFn pays per-player XP (the Pyramid doorway:
	// min(1000, 300+8*maxLevel)); nil means XPtenths.
	XPFn func(*stepContext) int
	// StartMsg/EndMsg are the obstacle's start/end lines
	// (Agility.plugin.js attemptObstacle/finishObstacle).
	StartMsg      obstacleMessage
	EndMsg        obstacleMessage
	DiaryXPtenths int
	RenderID      *int
}

// course is one Agility course (Courses.Agility.js:3-22).
type course struct {
	Key  string
	Name string
	// Level is the course's entry level (the first obstacle's).
	Level int
	// LapXPtenths is the published lap total; LapBonus =
	// LapXPtenths - sum(obstacle XPtenths, incl. sharesWith).
	LapXPtenths int
	Helper      int // enum 3507 id
	LootSource  int // enum 4976 id
	PetBase     int // giant squirrel pet roll base; 0 = none (Wyrm)
	Marks       *marksSpec
	DiaryTask   string
	// ProgressVarbit tracks lap progress (0 = none).
	ProgressVarbit int
	// SharesWith names the course whose obstacles continue this
	// course's lap (Shayzien Advanced shares Basic 1-3); SharesThrough
	// is the last shared index, SharesProgress whether the shared
	// course's progress varbit follows them too (Wyrm Advanced).
	SharesWith     string
	SharesThrough  int
	SharesProgress bool
	// LapBonusTenths is the lap bonus, computed in LoadFromCache
	// with the TS per-index-MAX rule (Agility.plugin.js:96-115):
	// max(0, LapXPtenths - sum of the max obstacle XP per
	// index, incl. shared obstacles through SharesThrough).
	LapBonusTenths int
	// AnyOrder needs only a begun lap (Pyramid).
	AnyOrder bool
	// LapSkillXPtenths pays another skill on lap completion
	// (Barbarian: Strength 41.3).
	LapSkillXPtenths int
	LapSkill         string
	Obstacles        []*obstacleEntry
}

// betweenSpec is a shortcut's `between` form: two ends, an optional
// via tile, and the crossing steps (one list, or directional
// forward/back lists).
type betweenSpec struct {
	Ends [2]game.Location
	Via  *game.Location
	// Cross is the single crossing list; Forward/Back are the
	// directional lists (HasDirectionalCross selects them).
	Cross               []step
	Forward, Back       []step
	HasDirectionalCross bool
}

// stileSpec is a shortcut's `stile` form.
type stileSpec struct {
	Axis          string // "x" or "y"
	Before, After game.Location
	AnimID        int
}

// shortcutEntry is one row of data/agility-shortcuts.json
// (ShortcutData.Agility.js ENTRY_KEYS :57-60), transcribed into Go.
type shortcutEntry struct {
	Name      string
	ObjectIDs []int
	At        *game.Location
	// AtTiles is the full `at` list (TS build() flatMaps it
	// into one built entry per tile, 413 rows; this table
	// keeps one row per JSON entry). An entry matches a click
	// when AtTiles is empty or holds the clicked tile; At is
	// the first tile (the round-trip test pins it).
	AtTiles       []game.Location
	Level         int
	LevelMessage  string
	XPtenths      int
	Option        string
	Start         *game.Location
	End           *game.Location
	RenderID      *int
	Route         []game.Location
	Refuse        string
	KeepAnimation bool
	// Steps / Between / Stile / Script are mutually exclusive
	// forms (Script dispatches to a named region function).
	Steps        []step
	Between      *betweenSpec
	Stile        *stileSpec
	Script       string
	ScriptParams map[string]string
	Fail         *failBranch
	Requires     []requireAlt
	// Unverified is transcribed as data: TS itself carries the
	// entry unverified (103 rows).
	Unverified bool
	Note       string
}

// Tables is the resolved Agility content: courses + shortcuts with
// every gameval id resolved against the cache at load. Unresolvable
// names stay -1 and the handlers degrade (the Phase 33 precedent);
// LoadFromCache never fails.
type Tables struct {
	Courses   []*course
	Shortcuts []*shortcutEntry
	// ByObject indexes course obstacles by object id (the
	// OBSTACLES_BY_OBJECT map); ByTile indexes Pyramid stone
	// blocks by tile; ByNPC indexes NPC-triggered entries by name.
	ByObject map[int][]*obstacleEntry
	ByTile   map[game.Location][]*obstacleEntry
	ByNPC    map[string][]*obstacleEntry
	// ByShortcutObject indexes shortcuts by object id.
	ByShortcutObject map[int][]*shortcutEntry
	// Resolved ids (from the §1.7 probe; -1 when unresolvable).
	MarkOfGraceItem    int
	PyramidTopItem     int
	CrystalShardItem   int
	MithrilGrappleItem int
	StickItem          int
	GraceNPC           int
	TrainerNPC         int
	// ObjectNames maps indexed loc ids to their cache names, for
	// option interactions (Api.OnObjectInteractionNamed matches
	// by name). Nil in NoCache mode.
	ObjectNames map[int]string
	// defs is the cache definitions facade the tables were
	// resolved against (the farming precedent): item display
	// names for NameContains equipped checks. Nil in NoCache
	// mode and in tests, where such checks read as unmet.
	defs *cache.CacheDefinitions
	// CompiledShortcuts caches the compiled form of every
	// shortcut entry, by entry pointer. ShortcutCompileErr
	// records a strict-load failure (LoadFromCache never fails;
	// the attempt flow treats a missing compiled form as no
	// obstacle).
	CompiledShortcuts  map[*shortcutEntry]*compiledShortcut
	ShortcutCompileErr error
	// resolveErr lists gameval names that failed to resolve at
	// load (nil when all resolved).
	resolveErr []string
}
