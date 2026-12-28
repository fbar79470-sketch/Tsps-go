// Package firemaking holds the Firemaking skill tables: the
// lightable-log rows, coloured logs, firelighters, Pyromancer
// outfit, tending animations, and fire/campfire loc ids of
// server/plugins/skills/firemaking/Logs.Firemaking.js (1,206
// lines, upstream commit bfd81e3), plus the BarbarianPyres
// log rows and pyre state ids of BarbarianPyres.plugin.js
// (266 lines, same commit), transcribed with per-row
// citations and resolved against the cache at load time. Ids
// are never hardcoded: every Obj/Loc gameval resolves through
// an IDResolver — LoadFromCache adapts *cache.CacheDefinitions,
// so a name the cache does not know fails Load with the exact
// name listed (the woodcutting/prayer tables precedent).
// One name, kindling_2, has no cache gameval at all and
// resolves through itemIDConstants below (the cooking
// itemIDConstants precedent).
//
// NOTE on names. The TS load block reads ids through
// core.ItemIds / core.LocIds, whose UPPER_SNAKE names
// (FIRE_23, PYROMANCER_GARB, RED_FIRELIGHTER,
// FORESTERS_CAMPFIRE) are NOT the cache gamevals: the
// rev-242 cache names the same objects/locs differently
// (fire, pyromancer_top, gnomish_firelighter_red,
// forestry_fire). The Obj/FireLoc strings below are the
// real cache gamevals, verified against the rev-242 seed
// cache (probe, 2026-11-28); the per-row comments keep
// the TS identifier names for the citations.
//
// Values are transcribed, not imported verbatim (the Phase 33
// precedent). XP is stored in TENTHS (logs 40 XP -> 400):
// the TS table stores whole XP (Logs.Firemaking.js:1060-1173),
// and Go content keeps the tenths form in the table (the
// prayer tables precedent) and converts to the whole XP
// AddExperiences takes at grant time — see grantXP in
// lighting.go. AddExperiences takes WHOLE XP, not tenths:
// internal/game/skills.go computes the landed gain as
// floor(xp*rate*10)/10, i.e. its xp argument is whole XP, and
// passing tenths raw pays 10x (the Phase 52 Prayer bug).
// The firemaking:log-xp answerer likewise answers whole XP
// (XPTenths/10), because the woodcutting consumer halves the
// answer and passes it straight to AddExperiences
// (woodcutting/infernalaxe.go:200, whose test answers 40 and
// expects +20 XP).
package firemaking

import (
	"errors"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// LogRow is one lightable log row
// (Logs.Firemaking.js:1060-1173): the obj gameval, the
// Firemaking level needed, the XP in tenths, the campfire
// ticks a first log buys (duration) and each further log
// adds (burn), the colour for coloured logs ("" for plain
// logs), and the fire loc gameval the log lights to
// (fire for plain logs).
type LogRow struct {
	// Name is the TS row name ("oak logs").
	Name string
	// Obj is the obj gameval ("oak_logs").
	Obj string
	// XPTenths is the lighting XP in tenths (TS xpReward in
	// whole XP, x10).
	XPTenths int
	// RequiredLevel is the Firemaking level needed
	// (TS requiredLevel).
	RequiredLevel int
	// CampfireDurationTicks is the campfire lifetime a first
	// log buys (TS campfireDurationTicks).
	CampfireDurationTicks int
	// CampfireBurnTicks is the campfire lifetime each further
	// log adds (TS campfireBurnTicks).
	CampfireBurnTicks int
	// Colour is the coloured-log colour ("red"), or "" for a
	// plain log (TS colour; absent on plain rows).
	Colour string
	// FireLoc is the fire loc gameval ("fire" for plain
	// logs; red_fire/25/26/16/17 for coloured logs).
	FireLoc string
	// LighterObj is the firelighter obj gameval for a coloured
	// log, or "" for a plain log.
	LighterObj string
	// ID is the resolved item id, 0 until Load resolves it.
	ID int
	// FireID is the resolved fire loc id, 0 until Load
	// resolves it.
	FireID int
	// LighterID is the resolved firelighter item id, 0 for a
	// plain log or until Load resolves it.
	LighterID int
}

// logRows is the transcribed LIGHTABLE_LOGS table
// (Logs.Firemaking.js:1060-1076), in file order. XP is in
// tenths; campfire ticks are verbatim.
var logRows = []LogRow{
	// :1061 — kindling, xp 48, level 1, duration 102, burn 3.
	{Name: "kindling", Obj: "kindling_2", XPTenths: 480, RequiredLevel: 1, CampfireDurationTicks: 102, CampfireBurnTicks: 3, FireLoc: "fire"},
	// :1062 — logs, xp 40, level 1, duration 102, burn 3.
	{Name: "logs", Obj: "logs", XPTenths: 400, RequiredLevel: 1, CampfireDurationTicks: 102, CampfireBurnTicks: 3, FireLoc: "fire"},
	// :1063 — achey logs, xp 40, level 1, duration 102, burn 3.
	{Name: "achey logs", Obj: "achey_tree_logs", XPTenths: 400, RequiredLevel: 1, CampfireDurationTicks: 102, CampfireBurnTicks: 3, FireLoc: "fire"},
	// :1064 — oak logs, xp 60, level 15, duration 109, burn 10.
	{Name: "oak logs", Obj: "oak_logs", XPTenths: 600, RequiredLevel: 15, CampfireDurationTicks: 109, CampfireBurnTicks: 10, FireLoc: "fire"},
	// :1065 — willow logs, xp 90, level 30, duration 116, burn 17.
	{Name: "willow logs", Obj: "willow_logs", XPTenths: 900, RequiredLevel: 30, CampfireDurationTicks: 116, CampfireBurnTicks: 17, FireLoc: "fire"},
	// :1066 — teak logs, xp 105, level 35, duration 118, burn 19.
	{Name: "teak logs", Obj: "teak_logs", XPTenths: 1050, RequiredLevel: 35, CampfireDurationTicks: 118, CampfireBurnTicks: 19, FireLoc: "fire"},
	// :1067 — jatoba logs, xp 120, level 40, duration 121, burn 21.
	{Name: "jatoba logs", Obj: "jatoba_logs", XPTenths: 1200, RequiredLevel: 40, CampfireDurationTicks: 121, CampfireBurnTicks: 21, FireLoc: "fire"},
	// :1068 — arctic pine logs, xp 125, level 42, duration 121, burn 22.
	{Name: "arctic pine logs", Obj: "arctic_pine_log", XPTenths: 1250, RequiredLevel: 42, CampfireDurationTicks: 121, CampfireBurnTicks: 22, FireLoc: "fire"},
	// :1069 — maple logs, xp 135, level 45, duration 123, burn 24.
	{Name: "maple logs", Obj: "maple_logs", XPTenths: 1350, RequiredLevel: 45, CampfireDurationTicks: 123, CampfireBurnTicks: 24, FireLoc: "fire"},
	// :1070 — mahogany logs, xp 157.5, level 50, duration 125, burn 26.
	{Name: "mahogany logs", Obj: "mahogany_logs", XPTenths: 1575, RequiredLevel: 50, CampfireDurationTicks: 125, CampfireBurnTicks: 26, FireLoc: "fire"},
	// :1071 — yew logs, xp 202.5, level 60, duration 130, burn 31.
	{Name: "yew logs", Obj: "yew_logs", XPTenths: 2025, RequiredLevel: 60, CampfireDurationTicks: 130, CampfireBurnTicks: 31, FireLoc: "fire"},
	// :1072 — blisterwood logs, xp 96, level 62, duration 131, burn 32.
	{Name: "blisterwood logs", Obj: "blisterwood_logs", XPTenths: 960, RequiredLevel: 62, CampfireDurationTicks: 131, CampfireBurnTicks: 32, FireLoc: "fire"},
	// :1073 — camphor logs, xp 180, level 66, duration 133, burn 34.
	{Name: "camphor logs", Obj: "camphor_logs", XPTenths: 1800, RequiredLevel: 66, CampfireDurationTicks: 133, CampfireBurnTicks: 34, FireLoc: "fire"},
	// :1074 — magic logs, xp 303.8, level 75, duration 137, burn 38.
	{Name: "magic logs", Obj: "magic_logs", XPTenths: 3038, RequiredLevel: 75, CampfireDurationTicks: 137, CampfireBurnTicks: 38, FireLoc: "fire"},
	// :1075 — ironwood logs, xp 220.5, level 80, duration 140, burn 40.
	{Name: "ironwood logs", Obj: "ironwood_logs", XPTenths: 2205, RequiredLevel: 80, CampfireDurationTicks: 140, CampfireBurnTicks: 40, FireLoc: "fire"},
	// :1076 — redwood logs, xp 350, level 90, duration 144, burn 45.
	{Name: "redwood logs", Obj: "redwood_logs", XPTenths: 3500, RequiredLevel: 90, CampfireDurationTicks: 144, CampfireBurnTicks: 45, FireLoc: "fire"},
	// :1077 — rosewood logs, xp 268, level 92, duration 146, burn 46.
	{Name: "rosewood logs", Obj: "rosewood_logs", XPTenths: 2680, RequiredLevel: 92, CampfireDurationTicks: 146, CampfireBurnTicks: 46, FireLoc: "fire"},
}

// colouredLogRows is the transcribed COLOURED_LOGS table
// (Logs.Firemaking.js:1144-1150), in file order. TS assigns
// requiredLevel 1 and xpReward 50 to every coloured row
// (:1152-1153); it assigns NO campfireDurationTicks /
// campfireBurnTicks, so both stay 0 here — coloured logs
// cannot be selected for tending (selectTendingLog reads
// the plain rows only, :964-985), so the zeros are never
// read. Members-only (lighting gated on the members world,
// :367-370).
var colouredLogRows = []LogRow{
	// :1145 — red logs, red firelighter, red_fire.
	{Name: "red logs", Obj: "red_logs", XPTenths: 500, RequiredLevel: 1, Colour: "red", FireLoc: "red_fire", LighterObj: "gnomish_firelighter_red"},
	// :1146 — green logs, green firelighter, green_fire.
	{Name: "green logs", Obj: "green_logs", XPTenths: 500, RequiredLevel: 1, Colour: "green", FireLoc: "green_fire", LighterObj: "gnomish_firelighter_green"},
	// :1147 — blue logs, blue firelighter, blue_fire.
	{Name: "blue logs", Obj: "blue_logs", XPTenths: 500, RequiredLevel: 1, Colour: "blue", FireLoc: "blue_fire", LighterObj: "gnomish_firelighter_blue"},
	// :1148 — white logs, white firelighter, trail_white_fire.
	{Name: "white logs", Obj: "trail_logs_white", XPTenths: 500, RequiredLevel: 1, Colour: "white", FireLoc: "trail_white_fire", LighterObj: "trail_gnomish_firelighter_white"},
	// :1149 — purple logs, purple firelighter, trail_purple_fire.
	{Name: "purple logs", Obj: "trail_logs_purple", XPTenths: 500, RequiredLevel: 1, Colour: "purple", FireLoc: "trail_purple_fire", LighterObj: "trail_gnomish_firelighter_purple"},
}

// tendingAnimationRows is the transcribed TENDING_ANIMATIONS
// table (Logs.Firemaking.js:1097-1108): log obj gameval to
// tending sequence id.
var tendingAnimationRows = []struct {
	Obj string
	Seq int
}{
	{"kindling_2", 10561}, {"achey_tree_logs", 10562},
	{"arctic_pine_log", 10563}, {"blisterwood_logs", 10564},
	{"logs", 10565}, {"magic_logs", 10566},
	{"mahogany_logs", 10567}, {"maple_logs", 10568},
	{"oak_logs", 10569}, {"redwood_logs", 10570},
	{"teak_logs", 10571}, {"willow_logs", 10572},
	{"yew_logs", 10573}, {"jatoba_logs", 13666},
	{"camphor_logs", 13667}, {"ironwood_logs", 13668},
	{"rosewood_logs", 13669},
}

// pyromancerRows is the transcribed PYROMANCER_OUTFIT table
// (Logs.Firemaking.js:1110-1115): equipment slot, the two
// variant item gamevals, and the per-piece XP bonus (OSRS
// Wiki: hood 0.4%, garb 0.8%, robe 0.6%, boots 0.2%; full
// set +0.5% for 2.5% total).
type pyromancerRow struct {
	Slot    int
	Objs    [2]string
	Bonus   float64
	itemIDs [2]int
}

var pyromancerRows = []pyromancerRow{
	// :1111 — hood, head slot, 0.004.
	{Slot: game.HeadSlot, Objs: [2]string{"pyromancer_hood", "placeholder_pyromancer_hood"}, Bonus: 0.004},
	// :1112 — garb, body slot, 0.008.
	{Slot: game.BodySlot, Objs: [2]string{"pyromancer_top", "placeholder_pyromancer_top"}, Bonus: 0.008},
	// :1113 — robe, leg slot, 0.006.
	{Slot: game.LegSlot, Objs: [2]string{"pyromancer_bottom", "placeholder_pyromancer_bottom"}, Bonus: 0.006},
	// :1114 — boots, feet slot, 0.002.
	{Slot: game.FeetSlot, Objs: [2]string{"pyromancer_boots", "placeholder_pyromancer_boots"}, Bonus: 0.002},
}

// campfireByFireRows is the transcribed CAMPFIRES_BY_FIRE
// table (Logs.Firemaking.js:1155-1160): fire loc gameval to
// campfire loc gameval.
var campfireByFireRows = []struct {
	Fire, Campfire string
}{
	{"fire", "forestry_fire"},
	{"red_fire", "forestry_fire_red"},
	{"green_fire", "forestry_fire_green"},
	{"blue_fire", "forestry_fire_blue"},
	{"trail_white_fire", "forestry_fire_white"},
	{"trail_purple_fire", "forestry_fire_purple"},
}

// PyreLogRow is one BarbarianPyres log row
// (BarbarianPyres.plugin.js:31-46, PYRE_LOGS): the obj
// gameval, the Crafting and Firemaking levels the pyre
// needs, and both XP grants in tenths. The pyre levels and
// Crafting XP differ from the lighting rows above (oak
// lights at 15 but builds a pyre at 25), so the pyres keep
// their own transcription; the obj gamevals are the same
// ones logRows resolves, so both tables agree on item ids.
type PyreLogRow struct {
	// Name is the TS row comment ("logs", "achey tree").
	Name string
	// Obj is the obj gameval ("logs").
	Obj string
	// CraftLevel is the Crafting level needed to build
	// (TS craft).
	CraftLevel int
	// FiremakingLevel is the Firemaking level needed to
	// load bones and to light (TS firemaking).
	FiremakingLevel int
	// CraftXPTenths is the build XP in tenths (TS craftXp
	// in whole XP, x10).
	CraftXPTenths int
	// FiremakingXPTenths is the lighting XP in tenths
	// (TS firemakingXp in whole XP, x10).
	FiremakingXPTenths int
	// ID is the resolved item id, 0 until Load resolves it.
	ID int
}

// pyreLogRows is the transcribed PYRE_LOGS table
// (BarbarianPyres.plugin.js:32-45), in file order. The
// order matters: the Construct action builds from the
// first row in table order the player carries
// (carriedLog, :85-91), so plain logs win over magic logs
// when both are carried. XP is in tenths.
var pyreLogRows = []PyreLogRow{
	// :32 — logs, craft 11, firemaking 11, craftXp 10, firemakingXp 40.
	{Name: "logs", Obj: "logs", CraftLevel: 11, FiremakingLevel: 11, CraftXPTenths: 100, FiremakingXPTenths: 400},
	// :33 — achey tree, 11/11, 10/40.
	{Name: "achey tree", Obj: "achey_tree_logs", CraftLevel: 11, FiremakingLevel: 11, CraftXPTenths: 100, FiremakingXPTenths: 400},
	// :34 — oak, 25/25, 15/60.
	{Name: "oak", Obj: "oak_logs", CraftLevel: 25, FiremakingLevel: 25, CraftXPTenths: 150, FiremakingXPTenths: 600},
	// :35 — willow, 40/40, 22.5/90.
	{Name: "willow", Obj: "willow_logs", CraftLevel: 40, FiremakingLevel: 40, CraftXPTenths: 225, FiremakingXPTenths: 900},
	// :36 — teak, 45/45, 26.2/105.
	{Name: "teak", Obj: "teak_logs", CraftLevel: 45, FiremakingLevel: 45, CraftXPTenths: 262, FiremakingXPTenths: 1050},
	// :37 — arctic pine, 52/52, 31.2/125.
	{Name: "arctic pine", Obj: "arctic_pine_log", CraftLevel: 52, FiremakingLevel: 52, CraftXPTenths: 312, FiremakingXPTenths: 1250},
	// :38 — maple, 55/55, 33.7/135.
	{Name: "maple", Obj: "maple_logs", CraftLevel: 55, FiremakingLevel: 55, CraftXPTenths: 337, FiremakingXPTenths: 1350},
	// :39 — mahogany, 60/60, 39.3/157.5.
	{Name: "mahogany", Obj: "mahogany_logs", CraftLevel: 60, FiremakingLevel: 60, CraftXPTenths: 393, FiremakingXPTenths: 1575},
	// :40 — yew, 70/70, 50.6/202.5.
	{Name: "yew", Obj: "yew_logs", CraftLevel: 70, FiremakingLevel: 70, CraftXPTenths: 506, FiremakingXPTenths: 2025},
	// :41 — camphor, 76/76, 61.2/245.
	{Name: "camphor", Obj: "camphor_logs", CraftLevel: 76, FiremakingLevel: 76, CraftXPTenths: 612, FiremakingXPTenths: 2450},
	// :42 — magic, 85/85, 75.9/303.8.
	{Name: "magic", Obj: "magic_logs", CraftLevel: 85, FiremakingLevel: 85, CraftXPTenths: 759, FiremakingXPTenths: 3038},
	// :43 — ironwood, 90/90, 80/320.
	{Name: "ironwood", Obj: "ironwood_logs", CraftLevel: 90, FiremakingLevel: 90, CraftXPTenths: 800, FiremakingXPTenths: 3200},
	// :44 — redwood, 95/95, 87/350. Plain redwood logs
	// (19669); redwood pyre logs (19672) build nothing.
	{Name: "redwood", Obj: "redwood_logs", CraftLevel: 95, FiremakingLevel: 95, CraftXPTenths: 870, FiremakingXPTenths: 3500},
	// :45 — rosewood, 97/97, 105/420.
	{Name: "rosewood", Obj: "rosewood_logs", CraftLevel: 97, FiremakingLevel: 97, CraftXPTenths: 1050, FiremakingXPTenths: 4200},
}

// itemIDConstants maps the one TS ItemIds name the rev-242
// cache has no gameval for to its id (the cooking
// itemIDConstants precedent). KINDLING_2 has no gameval:
// GetObjId("kindling_2") answers not-found (probe,
// 2026-11-28, rev-242 seed cache) and no other
// "kindling"-named gameval is id 20799. The id is
// transcribed from ItemIdentifiers.ts:19146 and its display
// name was verified against the real cache ("Kindling").
// Load consults this table FIRST, before the gameval
// lookup, so a name in neither the table nor the cache
// still fails Load.
var itemIDConstants = map[string]int{
	"kindling_2": 20799, // Kindling
}

// IDResolver resolves obj, loc, and NPC gameval names to
// ids, the Go form of CacheDefinitions.getObjId /
// getLocId / getNpcId (the woodcutting IDResolver shape,
// extended with the NPC lookup BarbarianPyres' spirit
// needs).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	NpcID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error) { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error) { return r.defs.GetLocId(name) }
func (r cacheResolver) NpcID(name string) (int, bool, error) { return r.defs.GetNpcId(name) }

// Tables is the loaded Firemaking data: the log rows keyed by
// resolved item id, the firelighter mapping, the Pyromancer
// outfit, the tending animations, and the resolved fire /
// campfire / tinderbox / ashes / mining-helmet ids. Read-only
// after Load.
type Tables struct {
	// Logs is the 17 plain lightable rows, in table order.
	Logs []*LogRow
	// Coloured is the 5 coloured lightable rows, in table order.
	Coloured []*LogRow
	// ByID maps every lightable item id (17 plain + 5
	// coloured) to its row (TS LIGHTABLE_LOGS_BY_ID).
	ByID map[int]*LogRow
	// Firelighter maps a firelighter item id to its coloured
	// log row (TS FIRELIGHTERS).
	Firelighter map[int]*LogRow
	// CampfireByFire maps a fire loc id to its campfire loc
	// id (TS CAMPFIRES_BY_FIRE).
	CampfireByFire map[int]int
	// TendingAnimations maps a log item id to its tending
	// sequence id (TS TENDING_ANIMATIONS).
	TendingAnimations map[int]int
	// Pyromancer is the outfit rows with resolved item ids.
	Pyromancer []pyromancerRow
	// TinderboxID is the resolved tinderbox item id.
	TinderboxID int
	// AshesID is the resolved ashes item id.
	AshesID int
	// MiningHelmetID is the resolved lit mining helmet id
	// (5013); MiningHelmetUnlitID the unlit one (5014).
	MiningHelmetID      int
	MiningHelmetUnlitID int
	// FireID is the resolved ordinary fire loc id (fire);
	// CampfireID the ordinary campfire loc id.
	FireID     int
	CampfireID int
	// PyreLogs is the 14 BarbarianPyres log rows, in
	// PYRE_LOGS table order.
	PyreLogs []*PyreLogRow
	// PyreByID maps every pyre log item id to its row
	// (TS PYRE_LOGS, keyed by item id).
	PyreByID map[int]*PyreLogRow
	// PyreSiteID is the "Pyre site" loc id (25286,
	// gameval brut_burned_ground); PyreBoatID the pyre
	// boat (25265, brut_funeral_pyre3); PyreBoatBonesID
	// the boat with bones (25266,
	// brut_funeral_pyre3_bones); PyreLitID the lit pyre
	// (25267, brut_funeral_pyre3_fire); PyreFloatingID
	// the floating boat (25293,
	// brut_pyre_boat_station_launched).
	PyreSiteID      int
	PyreBoatID      int
	PyreBoatBonesID int
	PyreLitID       int
	PyreFloatingID  int
	// ChewedBonesID is the chewed bones item id (11338,
	// brut_barbarian_bones); MangledBonesID the mangled
	// bones (11337, brut_barbarian_bones_bad).
	ChewedBonesID  int
	MangledBonesID int
	// MagicLogsID is the magic logs item id (1513), the
	// diary-credit row's log.
	MagicLogsID int
	// FerociousSpiritID is the ferocious barbarian spirit
	// NPC id (5566, brut_angry_spirit_bad).
	FerociousSpiritID int
}

// LogByID returns the lightable row for item id, or nil (TS
// LIGHTABLE_LOGS_BY_ID.get). A nil Tables answers nil.
func (t *Tables) LogByID(itemID int) *LogRow {
	if t == nil {
		return nil
	}
	return t.ByID[itemID]
}

// PyreLogByID returns the pyre log row for item id, or nil
// (TS PYRE_LOGS.get). A nil Tables answers nil.
func (t *Tables) PyreLogByID(itemID int) *PyreLogRow {
	if t == nil {
		return nil
	}
	return t.PyreByID[itemID]
}

// LogsID returns the resolved plain-logs item id, or 0
// without tables (the firelighter pair check reads it:
// only plain LOGS combine with a firelighter,
// Logs.Firemaking.js:734-735).
func (t *Tables) LogsID() int {
	if t == nil || len(t.Logs) < 2 {
		return 0
	}
	return t.Logs[1].ID
}

// AllLogIDs returns every lightable item id (17 plain + 5
// coloured), in table order — the onGroundItemClick
// registration ids (Logs.Firemaking.js:1184-1188).
func (t *Tables) AllLogIDs() []int {
	if t == nil {
		return nil
	}
	ids := make([]int, 0, len(t.Logs)+len(t.Coloured))
	for _, row := range t.Logs {
		ids = append(ids, row.ID)
	}
	for _, row := range t.Coloured {
		ids = append(ids, row.ID)
	}
	return ids
}

// IsFireOrCampfire reports whether loc id is a fire or a
// campfire loc (TS handleItemOnObject, :909-911: the id is
// a CAMPFIRES_BY_FIRE key or value).
func (t *Tables) IsFireOrCampfire(id int) bool {
	if t == nil {
		return false
	}
	if _, ok := t.CampfireByFire[id]; ok {
		return true
	}
	for _, campfireID := range t.CampfireByFire {
		if campfireID == id {
			return true
		}
	}
	return false
}

// CampfireForFire returns the campfire loc id for a fire loc
// id (TS createCampfireObject, :208-215: the mapping, else
// the ordinary campfire).
func (t *Tables) CampfireForFire(fireID int) int {
	if t != nil {
		if id, ok := t.CampfireByFire[fireID]; ok {
			return id
		}
	}
	if t == nil {
		return 0
	}
	return t.CampfireID
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the woodcutting/prayer LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("firemaking: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval through r and
// returns the tables, failing closed with every missing name
// listed (the woodcutting/prayer resolver shape).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("firemaking: nil id resolver")
	}
	var missing []string
	resolveObj := func(name string) int {
		if id, ok := itemIDConstants[name]; ok {
			return id
		}
		id, ok, err := r.ObjID(name)
		if err != nil {
			missing = append(missing, "obj "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "obj "+name+": unknown gameval")
			return 0
		}
		return id
	}
	resolveLoc := func(name string) int {
		id, ok, err := r.LocID(name)
		if err != nil {
			missing = append(missing, "loc "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "loc "+name+": unknown gameval")
			return 0
		}
		return id
	}
	resolveNpc := func(name string) int {
		id, ok, err := r.NpcID(name)
		if err != nil {
			missing = append(missing, "npc "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "npc "+name+": unknown gameval")
			return 0
		}
		return id
	}
	t := &Tables{
		ByID:              make(map[int]*LogRow, len(logRows)+len(colouredLogRows)),
		Firelighter:       make(map[int]*LogRow, len(colouredLogRows)),
		CampfireByFire:    make(map[int]int, len(campfireByFireRows)),
		TendingAnimations: make(map[int]int, len(tendingAnimationRows)),
		PyreByID:          make(map[int]*PyreLogRow, len(pyreLogRows)),
	}
	for i := range logRows {
		row := logRows[i]
		row.ID = resolveObj(row.Obj)
		row.FireID = resolveLoc(row.FireLoc)
		t.Logs = append(t.Logs, &row)
		if row.ID != 0 {
			t.ByID[row.ID] = &row
		}
	}
	for i := range colouredLogRows {
		row := colouredLogRows[i]
		row.ID = resolveObj(row.Obj)
		row.FireID = resolveLoc(row.FireLoc)
		row.LighterID = resolveObj(row.LighterObj)
		t.Coloured = append(t.Coloured, &row)
		if row.ID != 0 {
			t.ByID[row.ID] = &row
		}
		if row.LighterID != 0 {
			t.Firelighter[row.LighterID] = &row
		}
	}
	for _, anim := range tendingAnimationRows {
		id := resolveObj(anim.Obj)
		if id != 0 {
			t.TendingAnimations[id] = anim.Seq
		}
	}
	for _, piece := range pyromancerRows {
		p := piece
		for i, obj := range p.Objs {
			p.itemIDs[i] = resolveObj(obj)
		}
		t.Pyromancer = append(t.Pyromancer, p)
	}
	for _, pair := range campfireByFireRows {
		fireID := resolveLoc(pair.Fire)
		campfireID := resolveLoc(pair.Campfire)
		if fireID != 0 && campfireID != 0 {
			t.CampfireByFire[fireID] = campfireID
		}
	}
	t.TinderboxID = resolveObj("tinderbox")
	t.AshesID = resolveObj("ashes")
	t.MiningHelmetID = resolveObj("cave_goblin_mining_helmet_lit")
	t.MiningHelmetUnlitID = resolveObj("cave_goblin_mining_helmet_unlit")
	t.FireID = resolveLoc("fire")
	t.CampfireID = resolveLoc("forestry_fire")
	// BarbarianPyres (BarbarianPyres.plugin.js:18-28): the
	// state locs, the two bones, and the spirit NPC. The
	// gamevals are the rev-242 cache names for the TS
	// numeric constants (probe, 2026-12-05): the site
	// brut_burned_ground, the boats brut_funeral_pyre3 /
	// _bones / _fire, the floating boat
	// brut_pyre_boat_station_launched, the bones
	// brut_barbarian_bones[_bad], the spirit
	// brut_angry_spirit_bad. The carved-log locs
	// (25263/25264, brut_funeral_pyre1/2) are never swapped
	// to upstream — the build goes site -> boat directly —
	// so they are not resolved.
	for i := range pyreLogRows {
		row := pyreLogRows[i]
		row.ID = resolveObj(row.Obj)
		t.PyreLogs = append(t.PyreLogs, &row)
		if row.ID != 0 {
			t.PyreByID[row.ID] = &row
		}
	}
	t.PyreSiteID = resolveLoc("brut_burned_ground")
	t.PyreBoatID = resolveLoc("brut_funeral_pyre3")
	t.PyreBoatBonesID = resolveLoc("brut_funeral_pyre3_bones")
	t.PyreLitID = resolveLoc("brut_funeral_pyre3_fire")
	t.PyreFloatingID = resolveLoc("brut_pyre_boat_station_launched")
	t.ChewedBonesID = resolveObj("brut_barbarian_bones")
	t.MangledBonesID = resolveObj("brut_barbarian_bones_bad")
	t.MagicLogsID = resolveObj("magic_logs")
	t.FerociousSpiritID = resolveNpc("brut_angry_spirit_bad")
	if len(missing) > 0 {
		return nil, errors.New("firemaking: unresolved gamevals: " + joinMissing(missing))
	}
	return t, nil
}

func joinMissing(missing []string) string {
	out := ""
	for i, m := range missing {
		if i > 0 {
			out += "; "
		}
		out += m
	}
	return out
}
