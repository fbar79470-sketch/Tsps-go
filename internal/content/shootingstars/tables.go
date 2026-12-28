// Shooting Stars tables: plugins/skills/data/shooting-stars.json
// at upstream commit bfd81e3, transcribed with per-row
// citations and resolved against the cache at load time
// (Common.ShootingStars.js DATA; the ralosrise tables
// precedent). Values are transcribed, not imported verbatim:
// the JSON file is not copied into the repo. Ids are never
// hardcoded: every Obj/Loc/Npc/Seq/Varbit gameval resolves
// through an IDResolver — LoadFromCache adapts
// *cache.CacheDefinitions, so a name the cache does not know
// fails Load with the exact name listed. The two sequences
// TS resolves lazily at use (the pickaxe noreachforward
// swings, the singing sequence) resolve through the same
// resolver at call time instead: a miss falls back exactly
// as TS's getSeqId null does.
package shootingstars

import (
	"errors"
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
)

// Schedule and layer constants (shooting-stars.json:4-9).
const (
	// DefaultIntervalMinutes is the base minutes between
	// stars (shooting-stars.json:4 intervalMinutes); the
	// ShootingStars:intervalMinutes config overrides it.
	DefaultIntervalMinutes = 90
	// IntervalJitterMinutes is the random minutes either
	// way on the interval (shooting-stars.json:5).
	IntervalJitterMinutes = 15
	// FirstLandingMinMinutes / FirstLandingMaxMinutes
	// bound the first star's landing after startup
	// (shooting-stars.json:6 firstLandingMinutes).
	FirstLandingMinMinutes = 20
	FirstLandingMaxMinutes = 50
	// LandingTicks is how long the landing loc stands
	// before the crashed star appears
	// (shooting-stars.json:7).
	LandingTicks = 4
	// LayerPercentTicks is the ticks per 1% of a layer
	// while mined (shooting-stars.json:8).
	LayerPercentTicks = 7
	// HeadbarID / HeadbarWidth are the star headbar's id
	// and pixel width (shooting-stars.json:9).
	HeadbarID    = 1
	HeadbarWidth = 50
)

// Sounds and the discovery jingle (shooting-stars.json:24-25).
const (
	ProspectSound   = 2661
	DustSound       = 3600
	LayerSound      = 4925
	DespawnSound    = 4923
	DiscoveryJingle = 287
)

// Noticeboard interface and components
// (shooting-stars.json:27-33).
const (
	NoticeboardInterface = 47
	NoticeboardSize      = 5
)

// NoticeboardLandingTimes / NoticeboardFinders /
// NoticeboardPersonalCount are the board's component ids
// (shooting-stars.json:29-31).
var (
	NoticeboardLandingTimes  = []int{6, 7, 8, 9, 10}
	NoticeboardFinders       = []int{11, 12, 13, 14, 15}
	NoticeboardPersonalCount = 16
)

// Mining constants (shooting-stars.json:34-41).
const (
	// MiningXP is the Mining XP per stardust on a members
	// world (shooting-stars.json:35).
	MiningXP = 32
	// FreeToPlayXP is the stardust XP on a free world
	// (shooting-stars.json:36).
	FreeToPlayXP = 16
	// ChanceAtLevel1 / ChanceAtLevel99 bound the stardust
	// chance in percent (shooting-stars.json:37-38).
	ChanceAtLevel1  = 29
	ChanceAtLevel99 = 46
	// BonusDust is the discovery bonus: doubled dust for
	// the next this many (shooting-stars.json:39).
	BonusDust = 300
	// BonusMessageEvery is the bonus countdown message
	// interval (shooting-stars.json:40).
	BonusMessageEvery = 50
	// PetBase is the rock golem / clue geode base
	// (shooting-stars.json:41).
	PetBase = 521550
)

// Gem table chances (shooting-stars.json:44-45): the roll
// hits when random*chance < 1.
const (
	GemChance      = 256.0
	GloryGemChance = 64.2
)

// Celestial ring constants (shooting-stars.json:54).
const (
	RingMaxCharges   = 10000
	RingBoost        = 4
	ExtraOreChance   = 10
	ExtraOreMaxLevel = 70
)

// Common constants (Common.ShootingStars.js).
const (
	// TicksPerMinute is TICKS_PER_MINUTE.
	TicksPerMinute = 100
	// RandomEventRadius is RANDOM_EVENT_RADIUS: the
	// random-event exclusion radius around a landed star.
	RandomEventRadius = 15
	// MaxTimeSinceLanded caps star_time_since_landed
	// (bits 14-31 of its varp).
	MaxTimeSinceLanded = (1 << 18) - 1
	// DespawnDelayTicks is DESPAWN_DELAY_TICKS
	// (Star.ShootingStars.js): the loc goes this many
	// ticks after the star disintegrates.
	DespawnDelayTicks = 2
)

// Celestial signet constants (CelestialRing.ShootingStars.js).
const (
	SignetLevel    = 70
	SignetXP       = 5000
	SignetStardust = 1000
	SignetShards   = 100
	SignetTicks    = 3
	SingingSound   = 8
)

// Gamevals resolved at Load (shooting-stars.json sizes,
// locs, npcs, anims, varbits; the obj gamevals are the
// cache's for the ItemIdentifiers the units read).
const (
	landingLocGameval            = "star_landing_star"        // shooting-stars.json:21 locs.landingGameval
	headbarNPCGameval            = "star_headbar_npc"         // shooting-stars.json:22 npcs.headbarGameval
	traderNPCGameval             = "star_trader"              // shooting-stars.json:22 npcs.traderGameval
	dusuri1opGameval             = "star_trader_1op"          // Dusuri.ShootingStars.js: star_trader_1op
	dusuri2opGameval             = "star_trader_2op"          // Dusuri.ShootingStars.js: star_trader_2op
	despawnSeqGameval            = "game_star_meteor_despawn" // shooting-stars.json:23 anims.despawnGameval
	stardustGameval              = "star_dust"                // ItemIdentifiers.STARDUST
	ringUnchargedGameval         = "celestial_ring"           // ItemIdentifiers.CELESTIAL_RING_UNCHARGED_
	ringChargedGameval           = "celestial_ring_charged"   // ItemIdentifiers.CELESTIAL_RING
	signetUnchargedGameval       = "celestial_signet"         // ItemIdentifiers.CELESTIAL_SIGNET_UNCHARGED_
	signetChargedGameval         = "celestial_signet_charged" // ItemIdentifiers.CELESTIAL_SIGNET
	elvenSignetGameval           = "elven_signet"             // ItemIdentifiers.ELVEN_SIGNET (23943)
	crystalShardGameval          = "prif_crystal_shard"       // ItemIdentifiers.CRYSTAL_SHARD (23962)
	minedVarbitGameval           = "star_mined"               // shooting-stars.json:26 varbits.mined
	traderMetVarbitGameval       = "star_trader_met"          // shooting-stars.json:26 varbits.traderMet
	bonusDustVarbitGameval       = "star_bonus_dust"          // shooting-stars.json:26 varbits.bonusDust
	lastMinedSizeVarbitGameval   = "star_last_mined_size"     // shooting-stars.json:26 varbits.lastMinedSize
	timeSinceLandedVarbitGameval = "star_time_since_landed"   // shooting-stars.json:26 varbits.timeSinceLanded
)

// singingSeqGameval is the singing sequence
// (CelestialRing.ShootingStars.js SINGING_SEQUENCE),
// resolved lazily at use.
const singingSeqGameval = "prif_crystal_singing"

// SizeRow is one shooting-stars.json sizes row: the star
// size, its cache loc gameval, and its crash chance (0
// when the size never crashes: sizes 5-1 only shrink).
type SizeRow struct {
	Size        int
	LocGameval  string
	CrashChance int
}

// sizeRows are the sizes (shooting-stars.json:11-19).
var sizeRows = []SizeRow{
	{Size: 9, LocGameval: "star_size_nine_star", CrashChance: 20},  // shooting-stars.json:11
	{Size: 8, LocGameval: "star_size_eight_star", CrashChance: 25}, // shooting-stars.json:12
	{Size: 7, LocGameval: "star_size_seven_star", CrashChance: 30}, // shooting-stars.json:13
	{Size: 6, LocGameval: "star_size_six_star", CrashChance: 25},   // shooting-stars.json:14
	{Size: 5, LocGameval: "star_size_five_star"},                   // shooting-stars.json:15
	{Size: 4, LocGameval: "star_size_four_star"},                   // shooting-stars.json:16
	{Size: 3, LocGameval: "star_size_three_star"},                  // shooting-stars.json:17
	{Size: 2, LocGameval: "star_size_two_star"},                    // shooting-stars.json:18
	{Size: 1, LocGameval: "star_size_one_star"},                    // shooting-stars.json:19
}

// GemRollRow is one gemTable.rolls row: the weight and the
// gem obj gameval ("" is the nothing row).
type GemRollRow struct {
	Weight      int
	ItemGameval string
}

// gemRollRows are the gem rolls (shooting-stars.json:46-52).
var gemRollRows = []GemRollRow{
	{Weight: 70}, // shooting-stars.json:47 (item null)
	{Weight: 32, ItemGameval: "uncut_sapphire"}, // shooting-stars.json:48
	{Weight: 16, ItemGameval: "uncut_emerald"},  // shooting-stars.json:49
	{Weight: 8, ItemGameval: "uncut_ruby"},      // shooting-stars.json:50
	{Weight: 2, ItemGameval: "uncut_diamond"},   // shooting-stars.json:51
}

// Site is one landing site (shooting-stars.json sites): the
// region a forecast/announcement names, the site's name,
// and the star's south-west tile.
type Site struct {
	Region string
	Name   string
	X      int
	Y      int
	Z      int
}

// siteRows are the landing sites (shooting-stars.json:56-138).
var siteRows = []Site{
	{Region: "Asgarnia", Name: "Dwarven Mine northern entrance", X: 3018, Y: 3444, Z: 0},                                  // shooting-stars.json:56
	{Region: "Asgarnia", Name: "Mining Guild entrance", X: 3030, Y: 3348, Z: 0},                                           // shooting-stars.json:57
	{Region: "Asgarnia", Name: "West Falador mine", X: 2906, Y: 3355, Z: 0},                                               // shooting-stars.json:58
	{Region: "Asgarnia", Name: "Taverley (White Wolf Tunnel entrance)", X: 2882, Y: 3474, Z: 0},                           // shooting-stars.json:59
	{Region: "Asgarnia", Name: "Crafting Guild", X: 2940, Y: 3280, Z: 0},                                                  // shooting-stars.json:60
	{Region: "Asgarnia", Name: "Rimmington mine", X: 2974, Y: 3241, Z: 0},                                                 // shooting-stars.json:61
	{Region: "Crandor and Karamja", Name: "South Crandor mine", X: 2822, Y: 3238, Z: 0},                                   // shooting-stars.json:62
	{Region: "Crandor and Karamja", Name: "North Crandor mine", X: 2835, Y: 3296, Z: 0},                                   // shooting-stars.json:63
	{Region: "Crandor and Karamja", Name: "North Brimhaven mine", X: 2736, Y: 3221, Z: 0},                                 // shooting-stars.json:64
	{Region: "Crandor and Karamja", Name: "South Brimhaven mine", X: 2742, Y: 3143, Z: 0},                                 // shooting-stars.json:65
	{Region: "Crandor and Karamja", Name: "Karamja Jungle mine (Nature Altar)", X: 2845, Y: 3037, Z: 0},                   // shooting-stars.json:66
	{Region: "Crandor and Karamja", Name: "Shilo Village mine", X: 2827, Y: 2999, Z: 0},                                   // shooting-stars.json:67
	{Region: "Feldip Hills and the Isle of Souls", Name: "Feldip Hunter area", X: 2571, Y: 2964, Z: 0},                    // shooting-stars.json:68
	{Region: "Feldip Hills and the Isle of Souls", Name: "Rantz's cave", X: 2630, Y: 2993, Z: 0},                          // shooting-stars.json:69
	{Region: "Feldip Hills and the Isle of Souls", Name: "Corsair Cove", X: 2567, Y: 2858, Z: 0},                          // shooting-stars.json:70
	{Region: "Feldip Hills and the Isle of Souls", Name: "Corsair Cove Resource Area", X: 2483, Y: 2886, Z: 0},            // shooting-stars.json:71
	{Region: "Feldip Hills and the Isle of Souls", Name: "Myths' Guild", X: 2468, Y: 2842, Z: 0},                          // shooting-stars.json:72
	{Region: "Feldip Hills and the Isle of Souls", Name: "Isle of Souls mine", X: 2200, Y: 2792, Z: 0},                    // shooting-stars.json:73
	{Region: "Fossil Island and Mos Le'Harmless", Name: "Fossil Island mine", X: 3774, Y: 3814, Z: 0},                     // shooting-stars.json:74
	{Region: "Fossil Island and Mos Le'Harmless", Name: "Volcanic Mine entrance", X: 3818, Y: 3801, Z: 0},                 // shooting-stars.json:75
	{Region: "Fossil Island and Mos Le'Harmless", Name: "Mos Le'Harmless", X: 3686, Y: 2969, Z: 0},                        // shooting-stars.json:76
	{Region: "Fremennik Lands and Lunar Isle", Name: "Rellekka mine", X: 2683, Y: 3699, Z: 0},                             // shooting-stars.json:77
	{Region: "Fremennik Lands and Lunar Isle", Name: "Keldagrim entrance mine", X: 2727, Y: 3683, Z: 0},                   // shooting-stars.json:78
	{Region: "Fremennik Lands and Lunar Isle", Name: "Miscellania mine", X: 2528, Y: 3887, Z: 0},                          // shooting-stars.json:79
	{Region: "Fremennik Lands and Lunar Isle", Name: "Jatizso mine entrance", X: 2393, Y: 3814, Z: 0},                     // shooting-stars.json:80
	{Region: "Fremennik Lands and Lunar Isle", Name: "Central Fremennik Isles mine", X: 2375, Y: 3832, Z: 0},              // shooting-stars.json:81
	{Region: "Fremennik Lands and Lunar Isle", Name: "Lunar Isle mine entrance", X: 2139, Y: 3938, Z: 0},                  // shooting-stars.json:82
	{Region: "Great Kourend", Name: "Hosidius mine", X: 1778, Y: 3493, Z: 0},                                              // shooting-stars.json:83
	{Region: "Great Kourend", Name: "Shayzien mine", X: 1597, Y: 3648, Z: 0},                                              // shooting-stars.json:84
	{Region: "Great Kourend", Name: "Port Piscarilius mine", X: 1769, Y: 3709, Z: 0},                                      // shooting-stars.json:85
	{Region: "Great Kourend", Name: "Dense essence mine", X: 1760, Y: 3853, Z: 0},                                         // shooting-stars.json:86
	{Region: "Great Kourend", Name: "Lovakite mine", X: 1437, Y: 3840, Z: 0},                                              // shooting-stars.json:87
	{Region: "Great Kourend", Name: "Lovakengj (bank)", X: 1534, Y: 3747, Z: 0},                                           // shooting-stars.json:88
	{Region: "Kandarin", Name: "Catherby bank", X: 2804, Y: 3434, Z: 0},                                                   // shooting-stars.json:89
	{Region: "Kandarin", Name: "Yanille bank", X: 2602, Y: 3086, Z: 0},                                                    // shooting-stars.json:90
	{Region: "Kandarin", Name: "Port Khazard mine", X: 2624, Y: 3141, Z: 0},                                               // shooting-stars.json:91
	{Region: "Kandarin", Name: "Legends' Guild mine", X: 2705, Y: 3333, Z: 0},                                             // shooting-stars.json:92
	{Region: "Kandarin", Name: "Coal Trucks", X: 2589, Y: 3478, Z: 0},                                                     // shooting-stars.json:93
	{Region: "Kandarin", Name: "South-east Ardougne mine (monastery)", X: 2608, Y: 3233, Z: 0},                            // shooting-stars.json:94
	{Region: "Kebos Lowlands", Name: "Kebos Lowlands mine (Kebos Swamp)", X: 1210, Y: 3651, Z: 0},                         // shooting-stars.json:95
	{Region: "Kebos Lowlands", Name: "Mount Karuulm mine", X: 1279, Y: 3817, Z: 0},                                        // shooting-stars.json:96
	{Region: "Kebos Lowlands", Name: "Mount Karuulm (bank)", X: 1322, Y: 3816, Z: 0},                                      // shooting-stars.json:97
	{Region: "Kebos Lowlands", Name: "Mount Quidamortem (bank)", X: 1258, Y: 3564, Z: 0},                                  // shooting-stars.json:98
	{Region: "Kharidian Desert", Name: "Al Kharid mine", X: 3296, Y: 3298, Z: 0},                                          // shooting-stars.json:99
	{Region: "Kharidian Desert", Name: "Al Kharid (bank)", X: 3276, Y: 3164, Z: 0},                                        // shooting-stars.json:100
	{Region: "Kharidian Desert", Name: "Uzer mine", X: 3424, Y: 3160, Z: 0},                                               // shooting-stars.json:101
	{Region: "Kharidian Desert", Name: "Desert quarry", X: 3171, Y: 2910, Z: 0},                                           // shooting-stars.json:102
	{Region: "Kharidian Desert", Name: "Agility Pyramid mine", X: 3316, Y: 2867, Z: 0},                                    // shooting-stars.json:103
	{Region: "Kharidian Desert", Name: "Nardah", X: 3434, Y: 2889, Z: 0},                                                  // shooting-stars.json:104
	{Region: "Kharidian Desert", Name: "Emir's Arena", X: 3351, Y: 3281, Z: 0},                                            // shooting-stars.json:105
	{Region: "Misthalin", Name: "East Lumbridge Swamp mine", X: 3230, Y: 3155, Z: 0},                                      // shooting-stars.json:106
	{Region: "Misthalin", Name: "West Lumbridge Swamp mine", X: 3153, Y: 3150, Z: 0},                                      // shooting-stars.json:107
	{Region: "Misthalin", Name: "Draynor Village", X: 3094, Y: 3235, Z: 0},                                                // shooting-stars.json:108
	{Region: "Misthalin", Name: "Varrock (East bank)", X: 3258, Y: 3408, Z: 0},                                            // shooting-stars.json:109
	{Region: "Misthalin", Name: "South-east Varrock mine", X: 3290, Y: 3353, Z: 0},                                        // shooting-stars.json:110
	{Region: "Misthalin", Name: "South-west Varrock mine", X: 3175, Y: 3362, Z: 0},                                        // shooting-stars.json:111
	{Region: "Morytania", Name: "Canifis (bank)", X: 3505, Y: 3485, Z: 0},                                                 // shooting-stars.json:112
	{Region: "Morytania", Name: "Burgh de Rott (bank)", X: 3500, Y: 3219, Z: 0},                                           // shooting-stars.json:113
	{Region: "Morytania", Name: "Abandoned Mine", X: 3451, Y: 3233, Z: 0},                                                 // shooting-stars.json:114
	{Region: "Morytania", Name: "Ver Sinhaza (bank)", X: 3650, Y: 3214, Z: 0},                                             // shooting-stars.json:115
	{Region: "Morytania", Name: "Daeyalt essence mine entrance", X: 3635, Y: 3340, Z: 0},                                  // shooting-stars.json:116
	{Region: "Piscatoris and the Gnome Stronghold", Name: "Piscatoris mine", X: 2341, Y: 3635, Z: 0},                      // shooting-stars.json:117
	{Region: "Piscatoris and the Gnome Stronghold", Name: "Grand Tree", X: 2444, Y: 3490, Z: 0},                           // shooting-stars.json:118
	{Region: "Piscatoris and the Gnome Stronghold", Name: "Tree Gnome Stronghold bank", X: 2448, Y: 3436, Z: 0},           // shooting-stars.json:119
	{Region: "Tirannwn", Name: "Isafdar mine", X: 2269, Y: 3158, Z: 0},                                                    // shooting-stars.json:120
	{Region: "Tirannwn", Name: "Arandar mine", X: 2318, Y: 3269, Z: 0},                                                    // shooting-stars.json:121
	{Region: "Tirannwn", Name: "Lletya", X: 2329, Y: 3163, Z: 0},                                                          // shooting-stars.json:122
	{Region: "Tirannwn", Name: "Trahaearn mine entrance (inside Prifddinas)", X: 3274, Y: 6055, Z: 0},                     // shooting-stars.json:123
	{Region: "Tirannwn", Name: "Trahaearn mine entrance (outside Prifddinas)", X: 2253, Y: 3299, Z: 0},                    // shooting-stars.json:124
	{Region: "Tirannwn", Name: "Mynydd mine", X: 2173, Y: 3409, Z: 0},                                                     // shooting-stars.json:125
	{Region: "Varlamore", Name: "Civitas illa Fortis", X: 1771, Y: 3102, Z: 0},                                            // shooting-stars.json:126
	{Region: "Varlamore", Name: "Stonecutter Outpost", X: 1742, Y: 2954, Z: 0},                                            // shooting-stars.json:127
	{Region: "Varlamore", Name: "Ralos' Rise mining site", X: 1486, Y: 3089, Z: 0},                                        // shooting-stars.json:128
	{Region: "Varlamore", Name: "Mistrock mine", X: 1422, Y: 2873, Z: 0},                                                  // shooting-stars.json:129
	{Region: "Varlamore", Name: "Salvager Overlook mine", X: 1625, Y: 3275, Z: 0},                                         // shooting-stars.json:130
	{Region: "Varlamore", Name: "Custodia Mountains mine", X: 1287, Y: 3413, Z: 0},                                        // shooting-stars.json:131
	{Region: "Wilderness", Name: "South Wilderness mine (Mage of Zamorak)", X: 3108, Y: 3569, Z: 0},                       // shooting-stars.json:132
	{Region: "Wilderness", Name: "South-west Wilderness mine (South of Dark Warriors' Fortress)", X: 3018, Y: 3593, Z: 0}, // shooting-stars.json:133
	{Region: "Wilderness", Name: "Bandit Camp mine (Hobgoblins)", X: 3093, Y: 3756, Z: 0},                                 // shooting-stars.json:134
	{Region: "Wilderness", Name: "Lava Maze runite mine", X: 3057, Y: 3887, Z: 0},                                         // shooting-stars.json:135
	{Region: "Wilderness", Name: "Resource Area", X: 3188, Y: 3932, Z: 0},                                                 // shooting-stars.json:136
	{Region: "Wilderness", Name: "Mage Arena", X: 3091, Y: 3962, Z: 0},                                                    // shooting-stars.json:137
	{Region: "Wilderness", Name: "Pirates' Hideout mine", X: 3049, Y: 3940, Z: 0},                                         // shooting-stars.json:138

}

// darkmeyerSiteName is the site regular rolls exclude and
// repeated rolls redirect to (Landing.ShootingStars.js).
const darkmeyerSiteName = "Daeyalt essence mine entrance"

// darkmeyerSiteIndex is DARKMEYER_SITE_INDEX: found by name
// at load; a missing site fails the load, exactly as the
// TS module throws.
var darkmeyerSiteIndex = func() int {
	for i, site := range siteRows {
		if site.Name == darkmeyerSiteName {
			return i
		}
	}
	panic("Shooting Stars: Darkmeyer landing site is missing.")
}()

// GemRoll is one resolved gem roll: the weight and the gem
// item id (0 is the nothing row).
type GemRoll struct {
	Weight int
	ItemID int
}

// Tables carries the resolved tables.
type Tables struct {
	// Sites are the landing sites, in data order.
	Sites []Site
	// SizeLocs maps a star size to its crashed-star loc id.
	SizeLocs map[int]int
	// LandingLoc is the landing loc id.
	LandingLoc int
	// HeadbarNPC is the invisible headbar NPC id.
	HeadbarNPC int
	// DusuriIDs is the Dusuri id set (the spawned
	// multinpc and its 1op/2op forms).
	DusuriIDs map[int]bool
	// DespawnSeq is the disintegration loc animation.
	DespawnSeq int
	// StardustID is the stardust item id.
	StardustID int
	// GemRolls are the resolved gem rolls.
	GemRolls []GemRoll
	// The celestial ring / signet item ids.
	RingUnchargedID   int
	RingChargedID     int
	SignetUnchargedID int
	SignetChargedID   int
	// ElvenSignetID / CrystalShardID are the signet's
	// singing inputs.
	ElvenSignetID  int
	CrystalShardID int
	// The varbit ids (shooting-stars.json:26).
	MinedVarbit           int
	TraderMetVarbit       int
	BonusDustVarbit       int
	LastMinedSizeVarbit   int
	TimeSinceLandedVarbit int

	itemName func(id int) (string, bool)
	seqID    func(name string) (int, bool)
}

// SizeLoc is the crashed-star loc id for size, or -1.
func (t *Tables) SizeLoc(size int) int {
	if t == nil {
		return -1
	}
	if id, ok := t.SizeLocs[size]; ok {
		return id
	}
	return -1
}

// SizeOfLoc is the star size locID stands for, or -1
// (Common.sizeOfLoc).
func (t *Tables) SizeOfLoc(locID int) int {
	if t == nil {
		return -1
	}
	for size, id := range t.SizeLocs {
		if id == locID {
			return size
		}
	}
	return -1
}

// ItemName is the cache display name of an item id.
func (t *Tables) ItemName(id int) (string, bool) {
	if t == nil || t.itemName == nil {
		return "", false
	}
	return t.itemName(id)
}

// SeqID resolves a sequence gameval lazily (TS
// CacheDefinitions.getSeqId at use).
func (t *Tables) SeqID(name string) (int, bool) {
	if t == nil || t.seqID == nil {
		return 0, false
	}
	return t.seqID(name)
}

// IDResolver resolves the transcribed gamevals (the
// ralosrise IDResolver shape, plus NPCs).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	NpcID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
	// ItemName answers the cache display name of an item id.
	ItemName(id int) (string, bool)
}

type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error)    { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error)    { return r.defs.GetLocId(name) }
func (r cacheResolver) NpcID(name string) (int, bool, error)    { return r.defs.GetNpcId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error)    { return r.defs.GetSeqId(name) }
func (r cacheResolver) VarbitID(name string) (int, bool, error) { return r.defs.GetVarbitId(name) }

func (r cacheResolver) ItemName(id int) (string, bool) {
	item := r.defs.GetItem(id)
	if item == nil || item.Name == "" {
		return "", false
	}
	return item.Name, true
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the ralosrise LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("shootingstars: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval through r and
// returns the tables, failing closed with every missing
// name listed (the ralosrise Load shape).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("shootingstars: nil id resolver")
	}
	var missing []string
	resolve := func(kind, name string, fn func(string) (int, bool, error)) int {
		id, ok, err := fn(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s %q: %v", kind, name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("%s %q: unknown gameval", kind, name))
			return -1
		}
		return id
	}
	obj := func(name string) int { return resolve("obj", name, r.ObjID) }
	loc := func(name string) int { return resolve("loc", name, r.LocID) }
	npc := func(name string) int { return resolve("npc", name, r.NpcID) }
	seq := func(name string) int { return resolve("seq", name, r.SeqID) }
	varbit := func(name string) int { return resolve("varbit", name, r.VarbitID) }

	t := &Tables{
		Sites:     append([]Site(nil), siteRows...),
		SizeLocs:  make(map[int]int, len(sizeRows)),
		DusuriIDs: make(map[int]bool, 3),
		itemName:  r.ItemName,
		seqID: func(name string) (int, bool) {
			id, ok, err := r.SeqID(name)
			return id, ok && err == nil
		},
	}
	for _, row := range sizeRows {
		t.SizeLocs[row.Size] = loc(row.LocGameval)
	}
	t.LandingLoc = loc(landingLocGameval)
	t.HeadbarNPC = npc(headbarNPCGameval)
	for _, name := range []string{traderNPCGameval, dusuri1opGameval, dusuri2opGameval} {
		t.DusuriIDs[npc(name)] = true
	}
	t.DespawnSeq = seq(despawnSeqGameval)
	t.StardustID = obj(stardustGameval)
	for _, row := range gemRollRows {
		roll := GemRoll{Weight: row.Weight}
		if row.ItemGameval != "" {
			roll.ItemID = obj(row.ItemGameval)
		}
		t.GemRolls = append(t.GemRolls, roll)
	}
	t.RingUnchargedID = obj(ringUnchargedGameval)
	t.RingChargedID = obj(ringChargedGameval)
	t.SignetUnchargedID = obj(signetUnchargedGameval)
	t.SignetChargedID = obj(signetChargedGameval)
	t.ElvenSignetID = obj(elvenSignetGameval)
	t.CrystalShardID = obj(crystalShardGameval)
	t.MinedVarbit = varbit(minedVarbitGameval)
	t.TraderMetVarbit = varbit(traderMetVarbitGameval)
	t.BonusDustVarbit = varbit(bonusDustVarbitGameval)
	t.LastMinedSizeVarbit = varbit(lastMinedSizeVarbitGameval)
	t.TimeSinceLandedVarbit = varbit(timeSinceLandedVarbitGameval)

	if len(missing) > 0 {
		return nil, fmt.Errorf("shootingstars: unresolved gamevals: %s", strings.Join(missing, "; "))
	}
	return t, nil
}
