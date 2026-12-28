package hunter

import "osrs-go-server/internal/protocol"

// Data.Hunter.js tables, transcribed into Go source with line
// citations (the Phase 33/54/59 precedent). Identifiers are
// carried as TS enum keys (items/NPCs) and `loc("...")` gameval
// names (trap stages, caught stages); LoadFromCache
// (tables.go) resolves them through the probed alias maps in
// aliases.go (most TS names are not rev-242 gamevals). A
// failed resolution fails the load, as TS does
// (Data.Hunter.js:121-141). No data file is imported verbatim.

// trapDef is one row of the traps table (Data.Hunter.js:12-49):
// the trap family's level, item, stage locs, timings, sounds
// and messages. Zero values mean "unset in TS" (e.g. no Item,
// no Bait, no Refusal). Stage locs are the `loc("...")`
// gameval names or the O.* enum keys (resolved via the loc
// alias map in aliases.go).
type trapDef struct {
	Key                      string
	Level                    int
	Item                     string
	LureRange                int
	Idle                     string
	Failing                  string
	Fail                     string
	Setting                  string
	Tree                     string
	IdleTree                 string
	Animation                int
	LayTicks                 int
	ResetLayTicks            int
	LureTicks                int
	LayMessage               string
	LaySound                 int
	LayAreaSound             bool
	Dismantle                int
	DismantleSound           int
	DismantleTicks           int
	DismantleSoundFirst      bool
	TrappingSound            int
	FullSound                int
	CatchSound               int
	SettingAnimation         int
	KeepsAnimation           bool
	ResetDelay               int
	ResetSettingLead         int
	CaughtDismantleAreaSound bool
	CaughtSuffix             string
	CollapseMessage          string
	CollapseChat             int // protocol.ChatTypeGame (0) or ChatTypeSpam (105)
	Knife                    bool
	Logs                     bool
	Max                      int
	Bait                     string
	NoBait                   bool
	NoSmoke                  bool
	Refusal                  string
	Inputs                   []trapInput
}

// trapInput is one [item, amount] input (the monkey trap's
// banana, Data.Hunter.js:47).
type trapInput struct {
	Item   string
	Amount int
}

// trapDefs is the traps table (Data.Hunter.js:12-49). BOX and
// NET are the shared spreads (:12-21); sapling colours build
// their six stage locs from the colour (:22-24).
var trapDefs = []trapDef{
	// bird (Data.Hunter.js:25-27).
	{Key: "bird", Level: 1, Item: "BIRD_SNARE", LureRange: 2,
		Idle: "hunting_ojibway_trap", Failing: "hunting_ojibway_trap_failing", Fail: "hunting_ojibway_trap_broken",
		Animation: 5208, LayTicks: 3, LayMessage: "You begin setting up the trap.", LaySound: 2646,
		Dismantle: 5207, TrappingSound: 2637, FullSound: 2625,
		CollapseMessage: "The bird snare that you laid has fallen over.", CollapseChat: protocol.ChatTypeGame},
	// box (Data.Hunter.js:28-29 + BOX :12-15).
	{Key: "box", Level: 27, Item: "BOX_TRAP",
		Idle: "hunting_boxtrap_empty", Failing: "hunting_boxtrap_failing", Fail: "hunting_boxtrap_failed",
		Animation: 5208, LayTicks: 2, ResetLayTicks: 3, LureTicks: 3, LureRange: 2,
		LayMessage: "You begin setting up the trap.", LaySound: 2636,
		Dismantle: 5212, CaughtDismantleAreaSound: true, TrappingSound: 2627, FullSound: 362,
		CollapseMessage: "The box trap that you laid has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// magic (Data.Hunter.js:30).
	{Key: "magic", Level: 71, Item: "MAGIC_BOX", LureRange: 2,
		Idle: "magic_box", Fail: "magic_box_failed", Animation: 5212},
	// deadfall (Data.Hunter.js:31-36).
	{Key: "deadfall", Level: 23,
		Idle: "hunting_deadfall_trap", Fail: "hunting_deadfall_boulder",
		Setting: "hunting_deadfall_setting", Failing: "hunting_deadfall_failing",
		Animation: 5212, Knife: true, Logs: true, Max: 2, LayTicks: 1, KeepsAnimation: true,
		LayMessage: "You begin setting up the trap.", LaySound: 2645,
		Dismantle: 5212, TrappingSound: 2631,
		Refusal:         "You need some logs and a knife to set a deadfall trap.",
		CollapseMessage: "The deadfall trap that you constructed has collapsed.", CollapseChat: protocol.ChatTypeGame},
	// pit (Data.Hunter.js:37-39).
	{Key: "pit", Level: 31, Idle: "spiked_pit", Fail: "collapsed_trap",
		Animation: 5212, Knife: true, Logs: true, LayTicks: 1, LaySound: 2639,
		Dismantle: 5212, DismantleTicks: 1, DismantleSound: 2649, CaughtSuffix: "!",
		Refusal:         "You need some logs and a knife to set a pitfall trap.",
		CollapseMessage: "The pitfall trap that you constructed has collapsed.", CollapseChat: protocol.ChatTypeGame},
	// orange (Data.Hunter.js:40 + sapling("orange") :22-24 + NET :16-21).
	{Key: "orange", Level: 47, Tree: "hunting_sapling_up_orange", Setting: "hunting_sapling_setting_orange",
		IdleTree: "hunting_sapling_set_orange", Idle: "hunting_sapling_net_set_orange",
		Failing: "hunting_sapling_failing_orange", Fail: "hunting_sapling_failed_orange",
		Bait: "MARRENTILL_TAR", Animation: 5215,
		LayTicks: 1, LayMessage: "You begin setting up the trap.", LaySound: 2644, LayAreaSound: true,
		Dismantle: 5207, DismantleSoundFirst: true, TrappingSound: 2652, CatchSound: 739,
		SettingAnimation: 5266, KeepsAnimation: true, ResetDelay: 4, ResetSettingLead: 1,
		Refusal:         "You need a net and rope to set a net trap.",
		CollapseMessage: "The net trap that you set has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// red (Data.Hunter.js:41).
	{Key: "red", Level: 59, Tree: "hunting_sapling_up_red", Setting: "hunting_sapling_setting_red",
		IdleTree: "hunting_sapling_set_red", Idle: "hunting_sapling_net_set_red",
		Failing: "hunting_sapling_failing_red", Fail: "hunting_sapling_failed_red",
		Bait: "TARROMIN_TAR", Animation: 5215,
		LayTicks: 1, LayMessage: "You begin setting up the trap.", LaySound: 2644, LayAreaSound: true,
		Dismantle: 5207, DismantleSoundFirst: true, TrappingSound: 2652, CatchSound: 739,
		SettingAnimation: 5266, KeepsAnimation: true, ResetDelay: 4, ResetSettingLead: 1,
		Refusal:         "You need a net and rope to set a net trap.",
		CollapseMessage: "The net trap that you set has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// black (Data.Hunter.js:42).
	{Key: "black", Level: 67, Tree: "hunting_sapling_up_black", Setting: "hunting_sapling_setting_black",
		IdleTree: "hunting_sapling_set_black", Idle: "hunting_sapling_net_set_black",
		Failing: "hunting_sapling_failing_black", Fail: "hunting_sapling_failed_black",
		Bait: "HARRALANDER_TAR", Animation: 5215,
		LayTicks: 1, LayMessage: "You begin setting up the trap.", LaySound: 2644, LayAreaSound: true,
		Dismantle: 5207, DismantleSoundFirst: true, TrappingSound: 2652, CatchSound: 739,
		SettingAnimation: 5266, KeepsAnimation: true, ResetDelay: 4, ResetSettingLead: 1,
		Refusal:         "You need a net and rope to set a net trap.",
		CollapseMessage: "The net trap that you set has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// swamp (Data.Hunter.js:43).
	{Key: "swamp", Level: 29, Tree: "hunting_sapling_up_swamp", Setting: "hunting_sapling_setting_swamp",
		IdleTree: "hunting_sapling_set_swamp", Idle: "hunting_sapling_net_set_swamp",
		Failing: "hunting_sapling_failing_swamp", Fail: "hunting_sapling_failed_swamp",
		Bait: "GUAM_TAR", Animation: 5215,
		LayTicks: 1, LayMessage: "You begin setting up the trap.", LaySound: 2644, LayAreaSound: true,
		Dismantle: 5207, DismantleSoundFirst: true, TrappingSound: 2652, CatchSound: 739,
		SettingAnimation: 5266, KeepsAnimation: true, ResetDelay: 4, ResetSettingLead: 1,
		Refusal:         "You need a net and rope to set a net trap.",
		CollapseMessage: "The net trap that you set has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// tecu (Data.Hunter.js:44-45): mountain sapling, no bait, no smoke.
	{Key: "tecu", Level: 79, Tree: "hunting_sapling_up_mountain", Setting: "hunting_sapling_setting_mountain",
		IdleTree: "hunting_sapling_set_mountain", Idle: "hunting_sapling_net_set_mountain",
		Failing: "hunting_sapling_failing_mountain", Fail: "hunting_sapling_failed_mountain",
		Animation: 5215, NoBait: true, NoSmoke: true,
		LayTicks: 1, LayMessage: "You begin setting up the trap.", LaySound: 2644, LayAreaSound: true,
		Dismantle: 5207, DismantleSoundFirst: true, TrappingSound: 2652, CatchSound: 739,
		SettingAnimation: 5266, KeepsAnimation: true, ResetDelay: 4, ResetSettingLead: 1,
		Refusal:         "You need a net and rope to set a net trap.",
		CollapseMessage: "The net trap that you set has collapsed.", CollapseChat: protocol.ChatTypeSpam},
	// monkey (Data.Hunter.js:46).
	{Key: "monkey", Level: 60, Idle: "large_boulder_2", Fail: "large_boulder",
		Animation: 7259, Max: 1, Inputs: []trapInput{{Item: "BANANA", Amount: 1}}},
	// rabbit (Data.Hunter.js:47).
	{Key: "rabbit", Level: 27, Item: "RABBIT_SNARE",
		Idle: "rabbit_snare", Fail: "rabbit_snare", Animation: 5208},
}

// creatureLoot is one [item, min, max] loot entry of a
// creature row (Data.Hunter.js:50-77): a two-element TS entry
// [id, 1] reads Min == Max == 1.
type creatureLoot struct {
	Item string
	Min  int
	Max  int
}

// creatureDef is one row of the creatures table
// (Data.Hunter.js:50-77): [npc, trap, level, xp, caught loc,
// level-1 / level-99 success thresholds, rewards]. NPC and
// caught are enum keys / gameval names; Loot items are enum
// keys.
type creatureDef struct {
	NPC    string
	Trap   string
	Level  int
	XP     float64
	Caught string
	Low    int
	High   int
	Loot   []creatureLoot
}

func creatureLootRows(items ...any) []creatureLoot {
	out := make([]creatureLoot, 0, len(items))
	for _, it := range items {
		row := it.([]any)
		entry := creatureLoot{Item: row[0].(string), Min: row[1].(int), Max: row[1].(int)}
		if len(row) > 2 {
			entry.Max = row[2].(int)
		}
		out = append(out, entry)
	}
	return out
}

var creatureDefs = []creatureDef{
	{NPC: "CRIMSON_SWIFT", Trap: "bird", Level: 1, XP: 34, Caught: "bird_snare_7", Low: 100, High: 420,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_BIRD_MEAT", 1}, []any{"RED_FEATHER", 5, 10})},
	{NPC: "GOLDEN_WARBLER", Trap: "bird", Level: 5, XP: 47, Caught: "bird_snare_11", Low: 92, High: 400,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_BIRD_MEAT", 1}, []any{"YELLOW_FEATHER", 5, 10})},
	{NPC: "COPPER_LONGTAIL", Trap: "bird", Level: 9, XP: 61.2, Caught: "bird_snare_13", Low: 85, High: 390,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_BIRD_MEAT", 1}, []any{"ORANGE_FEATHER", 5, 10})},
	{NPC: "CERULEAN_TWITCH", Trap: "bird", Level: 11, XP: 64.5, Caught: "bird_snare_9", Low: 82, High: 380,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_BIRD_MEAT", 1}, []any{"BLUE_FEATHER", 5, 10})},
	{NPC: "TROPICAL_WAGTAIL", Trap: "bird", Level: 19, XP: 95.2, Caught: "bird_snare_5", Low: 75, High: 370,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_BIRD_MEAT", 1}, []any{"STRIPY_FEATHER", 5, 10})},
	{NPC: "FERRET", Trap: "box", Level: 27, XP: 115, Caught: "shaking_box_4", Low: 100, High: 420,
		Loot: creatureLootRows([]any{"FERRET", 1})},
	{NPC: "CHINCHOMPA", Trap: "box", Level: 53, XP: 198.4, Caught: "shaking_box_2", Low: 6, High: 268,
		Loot: creatureLootRows([]any{"CHINCHOMPA_2", 1})},
	{NPC: "CARNIVOROUS_CHINCHOMPA", Trap: "box", Level: 63, XP: 265, Caught: "shaking_box_3", Low: -78, High: 228,
		Loot: creatureLootRows([]any{"RED_CHINCHOMPA_2", 1})},
	{NPC: "BLACK_CHINCHOMPA", Trap: "box", Level: 73, XP: 315, Caught: "shaking_box", Low: -78, High: 228,
		Loot: creatureLootRows([]any{"BLACK_CHINCHOMPA", 1})},
	{NPC: "WILD_KEBBIT", Trap: "deadfall", Level: 23, XP: 102.4, Caught: "boulder_19", Low: 29, High: 385,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"KEBBIT_CLAWS", 1})},
	{NPC: "BARB_TAILED_KEBBIT", Trap: "deadfall", Level: 33, XP: 134.4, Caught: "boulder_18", Low: -220, High: 1037,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"BARB_TAIL_HARPOON", 1})},
	{NPC: "PRICKLY_KEBBIT", Trap: "deadfall", Level: 37, XP: 147.2, Caught: "boulder_16", Low: -70, High: 331,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"KEBBIT_SPIKE", 1})},
	{NPC: "SABRE_TOOTHED_KEBBIT", Trap: "deadfall", Level: 51, XP: 160, Caught: "boulder_17", Low: -434, High: 820,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"KEBBIT_TEETH", 1})},
	{NPC: "SWAMP_LIZARD", Trap: "swamp", Level: 29, XP: 152, Caught: "net_trap_17", Low: 52, High: 360,
		Loot: creatureLootRows([]any{"SWAMP_LIZARD", 1})},
	{NPC: "ORANGE_SALAMANDER", Trap: "orange", Level: 47, XP: 224, Caught: "net_trap_2", Low: 16, High: 288,
		Loot: creatureLootRows([]any{"ORANGE_SALAMANDER", 1})},
	{NPC: "RED_SALAMANDER", Trap: "red", Level: 59, XP: 272, Caught: "net_trap_7", Low: 0, High: 240,
		Loot: creatureLootRows([]any{"RED_SALAMANDER", 1})},
	{NPC: "BLACK_SALAMANDER", Trap: "black", Level: 67, XP: 319.2, Caught: "net_trap_12", Low: 0, High: 212,
		Loot: creatureLootRows([]any{"BLACK_SALAMANDER", 1})},
	{NPC: "SPINED_LARUPIA", Trap: "pit", Level: 31, XP: 180, Caught: "collapsed_trap_4", Low: 40, High: 256,
		Loot: creatureLootRows([]any{"BIG_BONES", 1}, []any{"LARUPIA_FUR", 1})},
	{NPC: "HORNED_GRAAHK", Trap: "pit", Level: 41, XP: 240, Caught: "collapsed_trap_3", Low: 0, High: 256,
		Loot: creatureLootRows([]any{"BIG_BONES", 1}, []any{"GRAAHK_FUR", 1})},
	{NPC: "SABRE_TOOTHED_KYATT", Trap: "pit", Level: 55, XP: 300, Caught: "collapsed_trap_5", Low: -40, High: 256,
		Loot: creatureLootRows([]any{"BIG_BONES", 1}, []any{"KYATT_FUR", 1})},
	{NPC: "IMP", Trap: "magic", Level: 71, XP: 450, Caught: "magic_box_3", Low: 0, High: 197,
		Loot: creatureLootRows([]any{"IMP_IN_A_BOX_2_", 1})},
	{NPC: "EMBERTAILED_JERBOA", Trap: "box", Level: 39, XP: 137, Caught: "shaking_box_5", Low: 6, High: 268,
		Loot: creatureLootRows([]any{"JERBOA_TAIL", 1})},
	{NPC: "PYRE_FOX", Trap: "deadfall", Level: 57, XP: 177.6, Caught: "boulder_36", Low: -475, High: 750,
		Loot: creatureLootRows([]any{"BONES", 1}, []any{"RAW_PYRE_FOX", 1}, []any{"FOX_FUR", 1})},
	{NPC: "TECU_SALAMANDER", Trap: "tecu", Level: 79, XP: 344, Caught: "net_trap_22", Low: 1, High: 212,
		Loot: creatureLootRows([]any{"IMMATURE_TECU_SALAMANDER", 1})},
	{NPC: "SUNLIGHT_ANTELOPE", Trap: "pit", Level: 72, XP: 380, Caught: "collapsed_trap_9", Low: 255, High: 255,
		Loot: creatureLootRows([]any{"BIG_BONES", 1}, []any{"SUNLIGHT_ANTELOPE_ANTLER", 1}, []any{"SUNLIGHT_ANTELOPE_FUR", 1}, []any{"RAW_SUNLIGHT_ANTELOPE", 1}, []any{"SUNFIRE_SPLINTERS", 2, 6})},
	{NPC: "MOONLIGHT_ANTELOPE", Trap: "pit", Level: 91, XP: 450, Caught: "collapsed_trap_9", Low: 255, High: 255,
		Loot: creatureLootRows([]any{"BIG_BONES", 1}, []any{"MOONLIGHT_ANTELOPE_ANTLER", 1}, []any{"MOONLIGHT_ANTELOPE_FUR", 1}, []any{"RAW_MOONLIGHT_ANTELOPE", 1})},
	{NPC: "MANIACAL_MONKEY_3", Trap: "monkey", Level: 60, XP: 1000, Caught: "large_boulder_4", Low: -79, High: 227,
		Loot: creatureLootRows([]any{"DAMAGED_MONKEY_TAIL", 1})},
}

// butterflyDef is one row of the butterflies table
// (Data.Hunter.js:80-93): [npc, jar, level, xp, hands, handsXp,
// boost, kind]. The four butterflies share Low 20 / High 296
// (:84); the moths carry their own handsLow/handsHigh. Boost
// is a skill name ("Attack" etc.) or "restore" (sunlight
// moth); Release is the spotanim gameval name.
type butterflyDef struct {
	NPC       string
	Jar       string
	Level     int
	XP        float64
	Hands     int
	HandsXP   float64
	Boost     string
	Low       int
	High      int
	HandsLow  int
	HandsHigh int
	Release   string
}

var butterflyDefs = []butterflyDef{
	{NPC: "RUBY_HARVEST", Jar: "RUBY_HARVEST", Level: 15, XP: 24, Hands: 25, HandsXP: 44, Boost: "Attack", Low: 20, High: 296,
		Release: "hunting_butterfly_ruby_out_spot_anim"},
	{NPC: "SAPPHIRE_GLACIALIS", Jar: "SAPPHIRE_GLACIALIS", Level: 25, XP: 34, Hands: 35, HandsXP: 54, Boost: "Defence", Low: 20, High: 296,
		Release: "hunting_butterfly_glacialis_out_spot_anim"},
	{NPC: "SNOWY_KNIGHT", Jar: "SNOWY_KNIGHT", Level: 35, XP: 44, Hands: 45, HandsXP: 64, Boost: "Hitpoints", Low: 20, High: 296,
		Release: "hunting_butterfly_snowy_out_spot_anim"},
	{NPC: "BLACK_WARLOCK", Jar: "BLACK_WARLOCK", Level: 45, XP: 54, Hands: 55, HandsXP: 74, Boost: "Strength", Low: 20, High: 296,
		Release: "hunting_butterfly_warlock_out_spot_anim"},
	{NPC: "SUNLIGHT_MOTH", Jar: "SUNLIGHT_MOTH_2", Level: 65, XP: 74, Hands: 75, HandsXP: 94, Boost: "restore", Low: 20, High: 296, HandsLow: 20, HandsHigh: 296,
		Release: "hunting_moth_sunlight_out_spot_anim"},
	{NPC: "MOONLIGHT_MOTH", Jar: "MOONLIGHT_MOTH_2", Level: 75, XP: 84, Hands: 85, HandsXP: 104, Boost: "Prayer", Low: 0, High: 276, HandsLow: 20, HandsHigh: 286,
		Release: "hunting_moth_moonlight_out_spot_anim"},
}

// implingDef is one row of the implings table
// (Data.Hunter.js:94-105): [key, level, hands, xp, puroXp, low,
// high]. Jar is I[`${key}_IMPLING_JAR`]; PuroRespawn is 50 ticks
// for earth and essence, 7 for the rest (:99-100); NPCs are the
// species' variants, resolved from implingNPCGamevals
// (aliases.go) — the TS regex ^KEY_IMPLING(_\d+)?$ matches TS
// enum keys, not rev-242 gamevals.
type implingDef struct {
	Key    string
	Level  int
	Hands  int
	XP     float64
	PuroXP float64
	Low    int
	High   int
}

var implingDefs = []implingDef{
	{Key: "BABY", Level: 17, Hands: 27, XP: 20, PuroXP: 18, Low: 79, High: 402},
	{Key: "YOUNG", Level: 22, Hands: 32, XP: 22, PuroXP: 20, Low: 69, High: 351},
	{Key: "GOURMET", Level: 28, Hands: 38, XP: 24, PuroXP: 22, Low: 61, High: 325},
	{Key: "EARTH", Level: 36, Hands: 46, XP: 27, PuroXP: 25, Low: 51, High: 302},
	{Key: "ESSENCE", Level: 42, Hands: 52, XP: 29, PuroXP: 27, Low: 40, High: 275},
	{Key: "ECLECTIC", Level: 50, Hands: 60, XP: 32, PuroXP: 30, Low: 30, High: 250},
	{Key: "NATURE", Level: 58, Hands: 68, XP: 36, PuroXP: 34, Low: 20, High: 200},
	{Key: "MAGPIE", Level: 65, Hands: 75, XP: 216, PuroXP: 44, Low: 15, High: 177},
	{Key: "NINJA", Level: 74, Hands: 84, XP: 240, PuroXP: 50, Low: 10, High: 151},
	{Key: "DRAGON", Level: 83, Hands: 93, XP: 300, PuroXP: 65, Low: 5, High: 125},
	{Key: "CRYSTAL", Level: 80, Hands: 90, XP: 280, PuroXP: 280, Low: 8, High: 141},
	{Key: "LUCKY", Level: 89, Hands: 99, XP: 380, PuroXP: 80, Low: 3, High: 100},
}

// falconryDef is one row of the falconry table
// (Data.Hunter.js:106-111): [npc, level, xp, fur, falcon,
// meat|null]. Low/High are 26/310 for spotted, 0/253 for dark,
// 0/205 for dashing (:111).
type falconryDef struct {
	NPC    string
	Level  int
	XP     float64
	Fur    string
	Falcon string
	Meat   string // "" when null (spotted, dark)
}

var falconryDefs = []falconryDef{
	{NPC: "SPOTTED_KEBBIT", Level: 43, XP: 104, Fur: "SPOTTED_KEBBIT_FUR", Falcon: "GYR_FALCON"},
	{NPC: "DARK_KEBBIT", Level: 57, XP: 132, Fur: "DARK_KEBBIT_FUR", Falcon: "GYR_FALCON_2"},
	{NPC: "DASHING_KEBBIT", Level: 69, XP: 156, Fur: "DASHING_KEBBIT_FUR", Falcon: "GYR_FALCON_3", Meat: "RAW_DASHING_KEBBIT"},
}

// birdhouseDef is one row of the birdhouses table
// (Data.Hunter.js:112-116): [item, logs, crafting, level,
// craftXp, xp] plus its index in the table.
type birdhouseDef struct {
	Item     string
	Logs     string
	Crafting int
	Level    int
	CraftXP  float64
	XP       float64
	Index    int
}

var birdhouseDefs = []birdhouseDef{
	{Item: "BIRD_HOUSE", Logs: "LOGS", Crafting: 5, Level: 5, CraftXP: 15, XP: 112, Index: 0},
	{Item: "OAK_BIRD_HOUSE", Logs: "OAK_LOGS", Crafting: 15, Level: 14, CraftXP: 20, XP: 168, Index: 1},
	{Item: "WILLOW_BIRD_HOUSE", Logs: "WILLOW_LOGS", Crafting: 25, Level: 24, CraftXP: 25, XP: 224, Index: 2},
	{Item: "TEAK_BIRD_HOUSE", Logs: "TEAK_LOGS", Crafting: 35, Level: 34, CraftXP: 30, XP: 280, Index: 3},
	{Item: "MAPLE_BIRD_HOUSE", Logs: "MAPLE_LOGS", Crafting: 45, Level: 44, CraftXP: 35, XP: 369, Index: 4},
	{Item: "MAHOGANY_BIRD_HOUSE", Logs: "MAHOGANY_LOGS", Crafting: 50, Level: 49, CraftXP: 40, XP: 480, Index: 5},
	{Item: "YEW_BIRD_HOUSE", Logs: "YEW_LOGS", Crafting: 60, Level: 59, CraftXP: 45, XP: 612, Index: 6},
	{Item: "MAGIC_BIRD_HOUSE", Logs: "MAGIC_LOGS", Crafting: 75, Level: 74, CraftXP: 50, XP: 969, Index: 7},
	{Item: "REDWOOD_BIRD_HOUSE", Logs: "REDWOOD_LOGS", Crafting: 90, Level: 89, CraftXP: 55, XP: 1200, Index: 8},
}

// aerialFishDef is one row of the aerialFish table
// (Data.Hunter.js:117-120): [item, hunter, fishing, hunterXp,
// fishingXp, cookingXp].
type aerialFishDef struct {
	Item      string
	Hunter    int
	Fishing   int
	HunterXP  float64
	FishingXP float64
	CookingXP float64
}

var aerialFishDefs = []aerialFishDef{
	{Item: "BLUEGILL", Hunter: 35, Fishing: 43, HunterXP: 16.5, FishingXP: 11.5, CookingXP: 3.5},
	{Item: "COMMON_TENCH", Hunter: 51, Fishing: 56, HunterXP: 45, FishingXP: 40, CookingXP: 10},
	{Item: "MOTTLED_EEL", Hunter: 68, Fishing: 73, HunterXP: 90, FishingXP: 65, CookingXP: 20},
	{Item: "GREATER_SIREN", Hunter: 87, Fishing: 91, HunterXP: 130, FishingXP: 100, CookingXP: 25},
}

// catchLines are the non-default checked-catch lines
// (Data.Hunter.js:121-126, rsprox captures 1104, 1128, 1757),
// keyed by NPC enum key.
var catchLines = map[string][]string{
	"EMBERTAILED_JERBOA":  {"You dismantle the trap.", "You've caught an embertailed jerboa... or maybe not."},
	"TECU_SALAMANDER":     {"The salamander that pops out of the net doesn't look to be fully grown.", "You dismantle the trap."},
	"SABRE_TOOTHED_KYATT": {"You dismantle the trap.", "You've caught a sabretoothed kyatt!"},
}
