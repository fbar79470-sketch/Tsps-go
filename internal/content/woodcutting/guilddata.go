// Guild data for the Woodcutting Guild sub-units: every section
// of server/plugins/skills/data/woodcutting-guild.json (upstream
// commit bfd81e3), transcribed into Go tables with JSON line
// citations, exactly as Phase 32 transcribed the plugin.js tables
// into tables.go. The JSON file itself is NEVER copied into the
// repo (see PHASE33_PLAN.md, "Guild-data decision"): verbatim
// file imports need Tyler's approval, while ported values in Go
// source with citations are the normal porting method. The
// `ents` and `shrine` sections landed in Phase 33; the `gates`,
// `cave`, `vine`, `roots`, and `diary` sections landed with the
// Guild unit in Phase 66.
// Every id below was verified against the real rev-242 seed
// cache (see guilddata_test.go / the temporary probe, deleted
// after use).
//
// Line numbers cite woodcutting-guild.json unless another file
// is named. The tables are read-only after init; EntTrunk,
// Shrine, and the Guild unit consume them.
package woodcutting

import "osrs-go-server/internal/game"

// EntNPC is one Ent spawn (woodcutting-guild.json:25-26): where
// it stands, how many logs each success yields there, and how
// many ticks after its remains expire it respawns.
type EntNPC struct {
	// Where is the capture's location label ("Woodcutting
	// Guild" / "Wilderness"); it is also the `where` the
	// woodcutting:ent-logs emit carries.
	Where string
	// LogsPerSuccess is 1 in the guild, 2 in the Wilderness.
	LogsPerSuccess int
	// RespawnTicks is 50 in the guild, 15 in the Wilderness.
	RespawnTicks int
}

// EntLog is one log an Ent trunk can yield
// (woodcutting-guild.json:35-40): the id, the name the yield
// message prints, the base Woodcutting levels it is open to
// (MaxLevel 99 when the JSON omits it — the TS `?? 99`),
// and the roll weight, plus the per-axe-tier bonus weight
// (magic logs only).
type EntLog struct {
	ID               int
	Name             string
	MinLevel         int
	MaxLevel         int
	Weight           int
	WeightPerAxeTier int
}

// EntMessages are the Ent trunk's chat lines
// (woodcutting-guild.json:43-46).
type EntMessages struct {
	Swing string
	NoAxe string
	Full  string
	Yield string
}

// EntsTable is the `ents` section
// (woodcutting-guild.json:23-48).
type EntsTable struct {
	// NPCs maps the Ent NPC id to its spawn (7234 guild,
	// 6594 wilderness).
	NPCs map[int]EntNPC
	// TrunkID is the trunk NPC id (9474).
	TrunkID int
	// TransformTicks is 4: the Ent becomes a trunk four
	// ticks after it dies (two after the death event).
	TransformTicks int
	// TrunkTicks is 101: how long the trunk lasts.
	TrunkTicks int
	// ChopTicks is 3: one chop attempt per session every
	// three ticks.
	ChopTicks int
	// XP is 25 per success.
	XP int
	// CutChance is the eight-row success chart, one
	// [low, high] row per axe tier bronze..dragon.
	CutChance CutChart
	// Logs are the six yieldable logs, in JSON order.
	Logs []EntLog
	// Messages are the trunk's chat lines.
	Messages EntMessages
}

// Ents is the transcribed `ents` section
// (woodcutting-guild.json:23-48). The cutChance rows are
// [12, 37], [18, 56], [24, 75], [27, 84], [30, 94],
// [36, 112], [42, 131], [45, 140] (line 33).
var Ents = EntsTable{
	NPCs: map[int]EntNPC{
		7234: {Where: "Woodcutting Guild", LogsPerSuccess: 1, RespawnTicks: 50},
		6594: {Where: "Wilderness", LogsPerSuccess: 2, RespawnTicks: 15},
	},
	TrunkID:        9474,
	TransformTicks: 4,
	TrunkTicks:     101,
	ChopTicks:      3,
	XP:             25,
	CutChance: CutChart{
		{Low: 12, High: 37, Has: true},
		{Low: 18, High: 56, Has: true},
		{Low: 24, High: 75, Has: true},
		{Low: 27, High: 84, Has: true},
		{Low: 30, High: 94, Has: true},
		{Low: 36, High: 112, Has: true},
		{Low: 42, High: 131, Has: true},
		{Low: 45, High: 140, Has: true},
	},
	Logs: []EntLog{
		{ID: 1511, Name: "Logs", MinLevel: 1, MaxLevel: 44, Weight: 4},
		{ID: 1521, Name: "Oak logs", MinLevel: 15, MaxLevel: 99, Weight: 4},
		{ID: 1519, Name: "Willow logs", MinLevel: 30, MaxLevel: 99, Weight: 1},
		{ID: 1517, Name: "Maple logs", MinLevel: 45, MaxLevel: 99, Weight: 1},
		{ID: 1515, Name: "Yew logs", MinLevel: 61, MaxLevel: 99, Weight: 1},
		{ID: 1513, Name: "Magic logs", MinLevel: 75, MaxLevel: 99, Weight: 1, WeightPerAxeTier: 1},
	},
	Messages: EntMessages{
		Swing: "You swing your axe at the Ent trunk.",
		NoAxe: "You don't have an axe which you can use.",
		Full:  "Your inventory is too full to carry any more logs.",
		Yield: "The ent carcass yields: {amount} x {log}",
	},
}

// ShrineEgg is one bird's egg the shrine accepts
// (woodcutting-guild.json:57-59): its colour, the
// projectile id the offering flies, and the sound id.
type ShrineEgg struct {
	Colour     string
	Projectile int
	Sound      int
}

// ShrineProjectile is the offering's flight
// (woodcutting-guild.json:55): offsets from the shrine tile,
// the start/end cycles, the arc angle, and the heights.
type ShrineProjectile struct {
	FromX, FromY int
	ToX, ToY     int
	StartCycle   int
	EndCycle     int
	Angle        int
	StartHeight  int
	EndHeight    int
}

// ShrineMessages are the shrine's chat lines
// (woodcutting-guild.json:63-65). Count carries a {count}
// placeholder.
type ShrineMessages struct {
	Offer    string
	CountOne string
	Count    string
}

// ShrineTable is the `shrine` section
// (woodcutting-guild.json:49-67).
type ShrineTable struct {
	// ID is the shrine object id (29088).
	ID int
	// Anim is the offering animation (3705).
	Anim int
	// XP is the Prayer XP per offering (100).
	XP int
	// Nest is the seed-nest reward id (22798).
	Nest int
	// Projectile is the offering's flight.
	Projectile ShrineProjectile
	// Eggs maps the egg item id to its offering (5076 red,
	// 5077 blue, 5078 green).
	Eggs map[int]ShrineEgg
	// EvilChickenChance is 1200: each evil chicken piece
	// rolls 1/1200.
	EvilChickenChance int
	// EvilChickenPieces are the four evil chicken piece ids,
	// in JSON order.
	EvilChickenPieces []int
	// Messages are the shrine's chat lines.
	Messages ShrineMessages
}

// Shrine is the transcribed `shrine` section
// (woodcutting-guild.json:49-67). The `fullPrayer` line
// ("You already have full Prayer Points.", line 51) is NOT
// transcribed: Shrine.Woodcutting.js never reads it —
// offering at full Prayer still grants the XP (the Prayer
// cap is the SkillManager's) — so transcribing it would
// invent a use.
var Shrine = ShrineTable{
	ID:   29088,
	Anim: 3705,
	XP:   100,
	Nest: 22798,
	Projectile: ShrineProjectile{
		FromX: 1, FromY: 1, ToX: 2, ToY: 1,
		StartCycle: 0, EndCycle: 140, Angle: 50,
		StartHeight: 25, EndHeight: 112,
	},
	Eggs: map[int]ShrineEgg{
		5076: {Colour: "red", Projectile: 1308, Sound: 3047},
		5077: {Colour: "blue", Projectile: 1307, Sound: 1984},
		5078: {Colour: "green", Projectile: 1309, Sound: 1986},
	},
	EvilChickenChance: 1200,
	EvilChickenPieces: []int{20433, 20436, 20439, 20442},
	Messages: ShrineMessages{
		Offer:    "You offer your bird's egg to the shrine and receive a reward.",
		CountOne: "You have made <col=ff0000>one</col> offering.",
		Count:    "You have made <col=ff0000>{count}</col> offerings.",
	},
}

// GateHalf is one leaf of a guild gate pair
// (woodcutting-guild.json:16-17): the closed leaf's object id
// and the y it stands on (the pair's x is the pair's).
type GateHalf struct {
	ID int
	Y  int
}

// GatePair is one two-leaf guild gate
// (woodcutting-guild.json:16-17): the gate column x, its two
// halves, the x a player steps to inside the guild, the x a
// player steps to outside, and the x the open leaves stand on
// while the gate is open.
type GatePair struct {
	Name     string
	X        int
	Halves   []GateHalf
	InsideX  int
	OutsideX int
	OpenX    int
}

// GatesTable is the `gates` section
// (woodcutting-guild.json:5-19).
type GatesTable struct {
	// IDs are the closed gate leaf ids (28851, 28852).
	IDs []int
	// Open maps a closed leaf id to its open leaf id
	// (28851→28853, 28852→28854).
	Open map[int]int
	// OpenFace maps a closed leaf id to the face its open
	// leaf stands with (28851→1, 28852→3).
	OpenFace map[int]int
	// InvisibleWall is the wall id that replaces each closed
	// leaf's tile while the gate stands open (38848).
	InvisibleWall int
	// Face is the invisible wall's face (2).
	Face int
	// Sound is the gate swing sound (62).
	Sound int
	// ShutTicks is how many ticks after opening the gates
	// shut again (2).
	ShutTicks int
	// Guard is the east gate guard's NPC id (7235).
	Guard int
	// Welcome is the guard's greeting for a player coming in.
	Welcome string
	// Pairs are the two gates, east then west, in JSON order.
	Pairs []GatePair
}

// Gates is the transcribed `gates` section
// (woodcutting-guild.json:5-19).
var Gates = GatesTable{
	IDs:           []int{28851, 28852},
	Open:          map[int]int{28851: 28853, 28852: 28854},
	OpenFace:      map[int]int{28851: 1, 28852: 3},
	InvisibleWall: 38848,
	Face:          2,
	Sound:         62,
	ShutTicks:     2,
	Guard:         7235,
	Welcome:       "Welcome to the Woodcutting Guild, adventurer.",
	Pairs: []GatePair{
		{Name: "east", X: 1657, Halves: []GateHalf{{ID: 28852, Y: 3504}, {ID: 28851, Y: 3505}}, InsideX: 1657, OutsideX: 1658, OpenX: 1658},
		{Name: "west", X: 1562, Halves: []GateHalf{{ID: 28852, Y: 3487}, {ID: 28851, Y: 3488}}, InsideX: 1563, OutsideX: 1562, OpenX: 1563},
	},
}

// CaveTable is the `cave` section (woodcutting-guild.json:20):
// the cave entrance down to the Ent dungeon.
type CaveTable struct {
	// ID is the cave object id (28855).
	ID int
	// To is the dungeon tile the cave drops the player on.
	To game.Location
}

// Cave is the transcribed `cave` section
// (woodcutting-guild.json:20).
var Cave = CaveTable{ID: 28855, To: game.Location{X: 1596, Y: 9900, Z: 0}}

// VineTable is the `vine` section (woodcutting-guild.json:21):
// the dungeon vine that climbs back out to the guild grounds.
type VineTable struct {
	// ID is the vine object id (28856).
	ID int
	// Anim is the climb animation (828).
	Anim int
	// To is the guild-grounds tile the vine climbs to.
	To game.Location
}

// Vine is the transcribed `vine` section
// (woodcutting-guild.json:21).
var Vine = VineTable{ID: 28856, Anim: 828, To: game.Location{X: 1606, Y: 3508, Z: 0}}

// RootsTable is the `roots` section (woodcutting-guild.json:22):
// the Ent dungeon roots a player steps over.
type RootsTable struct {
	// IDs are the root object ids (26720, 26721).
	IDs []int
	// Anim is the step-over animation (1603).
	Anim int
	// Sound is the step-over sound (2461).
	Sound int
	// Cycles is the exact-move speed, [start, end] client
	// cycles ([15, 30]).
	Cycles [2]int
}

// Roots is the transcribed `roots` section
// (woodcutting-guild.json:22).
var Roots = RootsTable{IDs: []int{26720, 26721}, Anim: 1603, Sound: 2461, Cycles: [2]int{15, 30}}

// DiaryTaskRef is one diary task the guild completes
// (woodcutting-guild.json:69-70): the diary key and task key
// the "diary:task" emit carries.
type DiaryTaskRef struct {
	Diary string
	Task  string
}

// DiaryTable is the `diary` section
// (woodcutting-guild.json:68-71).
type DiaryTable struct {
	// Enter is the task going in through a gate completes
	// ("Enter the Woodcutting Guild").
	Enter DiaryTaskRef
	// Redwood is the task chopping a redwood log completes
	// ("Chop some Redwood logs"), and the log id that counts
	// (19669).
	Redwood    DiaryTaskRef
	RedwoodLog int
}

// Diary is the transcribed `diary` section
// (woodcutting-guild.json:68-71).
var Diary = DiaryTable{
	Enter:      DiaryTaskRef{Diary: "kourend", Task: "enter-the-woodcutting-guild"},
	Redwood:    DiaryTaskRef{Diary: "kourend", Task: "chop-some-redwood-logs"},
	RedwoodLog: 19669,
}

// DiaryTaskEventName is the "diary:task" custom event the
// Guild unit emits (Guild.Woodcutting.js: passGate,
// redwoodChopped). No consumer exists in Go yet; the emit is
// fire-and-forget, as in TS.
const DiaryTaskEventName = "diary:task"

// DiaryTaskEvent is the "diary:task" payload: the player, the
// diary key and the task key (the TS `{player, ...DATA.diary.
// enter}` spread). Each emitting package defines its own
// payload type for the event (the fletching/prayer precedent);
// the field shape is identical.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// ShrineOfferingsAttribute is the persisted offerings count
// (Shrine.Woodcutting.js:5, OFFERINGS_ATTRIBUTE):
// "woodcutting-guild:shrine-offerings", starting at 0.
const ShrineOfferingsAttribute = "woodcutting-guild:shrine-offerings"

// EntLogsEventName is the "woodcutting:ent-logs" emit
// (EntTrunk.Woodcutting.js: giveLogs).
const EntLogsEventName = "woodcutting:ent-logs"

// EntLogsEvent is the "woodcutting:ent-logs" payload: the
// player, the UNNOTED log id (the emit carries log.id, not
// the noted id the inventory received), and the Ent's
// location label ("Woodcutting Guild" / "Wilderness").
type EntLogsEvent struct {
	Player *game.Player
	ItemID int
	Where  string
}
