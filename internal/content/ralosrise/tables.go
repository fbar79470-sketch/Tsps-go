// Package ralosrise holds the Ralos' Rise tables: the
// blessed-bone rows of server/plugins/skills/data/bones.json
// (the 20 rows carrying "blessed"/"shards"), the altar wines,
// breakdown extras, bowl wines, constants and messages of
// data/ralos-rise.json, and the Zealot's robes rows of
// data/bone-altars.json, at upstream commit bfd81e3,
// transcribed with per-row citations and resolved against the
// cache at load time (Common.RalosRise.js resolved()).
//
// Values are transcribed, not imported verbatim: the JSON
// files are not copied into the repo. Ids are never
// hardcoded: every Obj/Loc/Seq/Varbit gameval resolves
// through an IDResolver — LoadFromCache adapts
// *cache.CacheDefinitions, so a name the cache does not know
// fails Load with the exact name listed (the prayer tables
// precedent). The breakable item names the chisel hooks
// register under are derived from the cache item definitions
// at Load (BlessedBones.RalosRise.js breakableNames), so the
// resolver also answers item display names.
package ralosrise

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
)

// Constants (ralos-rise.json altar/breakdown/bowl blocks;
// bone-altars.json zealot block).
const (
	// AltarLevel is the Prayer level the exposed altar
	// needs (ralos-rise.json:5 altar.level).
	AltarLevel = 30
	// AltarSound is the Bless sound (ralos-rise.json:7
	// altar.sound).
	AltarSound = 2674
	// BreakdownXP is the Crafting XP per broken bone
	// (ralos-rise.json:20 breakdown.xp).
	BreakdownXP = 5
	// BreakdownSound is the break-down sound
	// (ralos-rise.json:22 breakdown.sound).
	BreakdownSound = 2586
	// BreakdownIntervalTicks is the ticks between
	// break-downs (ralos-rise.json:23
	// breakdown.intervalTicks).
	BreakdownIntervalTicks = 4
	// BowlLevel is the Prayer level the libation bowl
	// needs (ralos-rise.json:36 bowl.level).
	BowlLevel = 30
	// ChargePerJug is the bowl charges one blessed jug
	// gives (ralos-rise.json:40 bowl.chargePerJug).
	ChargePerJug = 400
	// ShardsPerAction caps the shards one sacrifice takes
	// (ralos-rise.json:41 bowl.shardsPerAction).
	ShardsPerAction = 100
	// PrayerPerAction is the Prayer points one sacrifice
	// spends (ralos-rise.json:42 bowl.prayerPerAction).
	PrayerPerAction = 2
	// BowlIntervalTicks is the ticks between sacrifices
	// (ralos-rise.json:43 bowl.intervalTicks).
	BowlIntervalTicks = 4
	// FillSound is the Fill sound (ralos-rise.json:49
	// bowl.fill.sound).
	FillSound = 2401
	// SacrificeSound is the sacrifice sound
	// (ralos-rise.json:50 bowl.sacrifice.sound).
	SacrificeSound = 958
	// RefillSound is the auto-refill sound
	// (ralos-rise.json:51 bowl.refillSound).
	RefillSound = 2401
	// SoulXPPerShardTenths is the soul-shard XP in tenths
	// (ralos-rise.json:52 bowl.soulShards.xpPerShard 5.5).
	// Go grants whole XP, truncating the fraction
	// (count*55/10 — the Phase 32 XP-integer-truncation
	// precedent).
	SoulXPPerShardTenths = 55
	// ZealotChancePerPiece is the per-piece shard-save
	// chance (bone-altars.json zealot.chancePerPiece).
	ZealotChancePerPiece = 0.0125
)

// Gamevals resolved at Load (ralos-rise.json; the seq and
// varbit names are the data's seq/chargeVarbit/wineVarbit
// fields).
const (
	seqBlessGameval     = "human_lockedchest"                 // ralos-rise.json:6 altar.seq
	seqBreakdownGameval = "human_cutting_restart"             // ralos-rise.json:21 breakdown.seq
	seqFillGameval      = "human_pickuptable"                 // ralos-rise.json:49 bowl.fill.seq
	seqSacrificeGameval = "human_pray_blessed_bone_shards_01" // ralos-rise.json:50 bowl.sacrifice.seq

	chargeVarbitGameval   = "varlamore_prayer_winequant" // ralos-rise.json:37 bowl.chargeVarbit
	wineTypeVarbitGameval = "varlamore_prayer_winetype"  // ralos-rise.json:38 bowl.wineVarbit

	shardGameval     = "blessed_bone_shard" // ralos-rise.json:19 breakdown.shard
	soulShardGameval = "league_soul_shard"  // ralos-rise.json:52 bowl.soulShards.obj
	chiselGameval    = "chisel"             // ralos-rise.json:18 breakdown.tool
	emptyJugGameval  = "jug_empty"          // ralos-rise.json:45 bowl.emptyJug
)

// bowlLocGamevals are the bowl's locs (ralos-rise.json:39
// bowl.locs): the multiloc base and its empty/full variants.
var bowlLocGamevals = []string{
	"varlamore_libation_bowl",
	"varlamore_libation_bowl_empty",
	"varlamore_libation_bowl_full",
}

// BlessedBoneRow is one bones.json row carrying a blessed
// form: the obj gameval, its blessed obj gameval, the
// shards the blessed form breaks into, and the Prayer level
// blessing/breaking it needs (0 when any level may; only
// superior dragon bones carry one).
type BlessedBoneRow struct {
	Obj     string
	Blessed string
	Shards  int
	Level   int
}

// blessedBoneRows is the transcribed bones.json blessed
// rows, in file order (the 20 rows with "blessed"/"shards"
// fields, Common.RalosRise.js resolved()).
var blessedBoneRows = []BlessedBoneRow{
	// bones.json:4 — bones → blessed_bones, 4 shards.
	{Obj: "bones", Blessed: "blessed_bones", Shards: 4},
	// bones.json:9 — bat_bones → blessed_bat_bones, 5 shards.
	{Obj: "bat_bones", Blessed: "blessed_bat_bones", Shards: 5},
	// bones.json:10 — alan_bones → blessed_alan_bones, 5 shards.
	{Obj: "alan_bones", Blessed: "blessed_alan_bones", Shards: 5},
	// bones.json:19 — big_bones → blessed_big_bones, 12 shards.
	{Obj: "big_bones", Blessed: "blessed_big_bones", Shards: 12},
	// bones.json:24 — zogre_bones → blessed_zogre_bones, 18 shards.
	{Obj: "zogre_bones", Blessed: "blessed_zogre_bones", Shards: 18},
	// bones.json:26 — babywyrm_bones → blessed_babywyrm_bones, 21 shards.
	{Obj: "babywyrm_bones", Blessed: "blessed_babywyrm_bones", Shards: 21},
	// bones.json:27 — babydragon_bones → blessed_babydragon_bones, 24 shards.
	{Obj: "babydragon_bones", Blessed: "blessed_babydragon_bones", Shards: 24},
	// bones.json:28 — wyrm_bones → blessed_wyrm_bones, 42 shards.
	{Obj: "wyrm_bones", Blessed: "blessed_wyrm_bones", Shards: 42},
	// bones.json:29 — strykewyrm_bones → blessed_strykewyrm_bones, 37 shards.
	{Obj: "strykewyrm_bones", Blessed: "blessed_strykewyrm_bones", Shards: 37},
	// bones.json:30 — dragon_bones → blessed_dragon_bones, 58 shards.
	{Obj: "dragon_bones", Blessed: "blessed_dragon_bones", Shards: 58},
	// bones.json:31 — wyvern_bones → blessed_wyvern_bones, 58 shards.
	{Obj: "wyvern_bones", Blessed: "blessed_wyvern_bones", Shards: 58},
	// bones.json:32 — drake_bones → blessed_drake_bones, 67 shards.
	{Obj: "drake_bones", Blessed: "blessed_drake_bones", Shards: 67},
	// bones.json:33 — zogre_ancestral_bones_fayg → blessed_fayrg_bones, 67 shards.
	{Obj: "zogre_ancestral_bones_fayg", Blessed: "blessed_fayrg_bones", Shards: 67},
	// bones.json:34 — lava_dragon_bones → blessed_lava_dragon_bones, 68 shards.
	{Obj: "lava_dragon_bones", Blessed: "blessed_lava_dragon_bones", Shards: 68},
	// bones.json:35 — zogre_ancestral_bones_raurg → blessed_raurg_bones, 77 shards.
	{Obj: "zogre_ancestral_bones_raurg", Blessed: "blessed_raurg_bones", Shards: 77},
	// bones.json:36 — frost_dragon_bones → blessed_frost_dragon_bones, 84 shards.
	{Obj: "frost_dragon_bones", Blessed: "blessed_frost_dragon_bones", Shards: 84},
	// bones.json:37 — hydra_bones → blessed_hydra_bones, 93 shards.
	{Obj: "hydra_bones", Blessed: "blessed_hydra_bones", Shards: 93},
	// bones.json:38 — dagannoth_king_bones → blessed_dagannoth_bones, 100 shards.
	{Obj: "dagannoth_king_bones", Blessed: "blessed_dagannoth_bones", Shards: 100},
	// bones.json:39 — zogre_ancestral_bones_ourg → blessed_ourg_bones, 112 shards.
	{Obj: "zogre_ancestral_bones_ourg", Blessed: "blessed_ourg_bones", Shards: 112},
	// bones.json:40 — dragon_bones_superior → blessed_dragon_bones_superior, 121 shards, level 70.
	{Obj: "dragon_bones_superior", Blessed: "blessed_dragon_bones_superior", Shards: 121, Level: 70},
}

// AltarWineRow is one altar wine (ralos-rise.json:11-14
// altar.wines): the jug obj and its blessed obj.
type AltarWineRow struct {
	Obj     string
	Blessed string
}

// altarWineRows is the transcribed altar.wines array.
var altarWineRows = []AltarWineRow{
	// ralos-rise.json:12 — jug_wine → jug_wine_blessed.
	{Obj: "jug_wine", Blessed: "jug_wine_blessed"},
	// ralos-rise.json:13 — jug_sunfire_wine → jug_sunfire_wine_blessed.
	{Obj: "jug_sunfire_wine", Blessed: "jug_sunfire_wine_blessed"},
}

// BreakdownExtraRow is one already-blessed breakable
// (ralos-rise.json:24-29 breakdown.extra): the obj gameval
// and its shard count (level 0 — none of the extras carry
// one).
type BreakdownExtraRow struct {
	Obj    string
	Shards int
	Level  int
}

// breakdownExtraRows is the transcribed breakdown.extra
// array.
var breakdownExtraRows = []BreakdownExtraRow{
	// ralos-rise.json:25 — sun_kissed_bone, 45 shards.
	{Obj: "sun_kissed_bone", Shards: 45},
	// ralos-rise.json:26 — varlamore_bone_statuette01, 125 shards.
	{Obj: "varlamore_bone_statuette01", Shards: 125},
	// ralos-rise.json:27 — varlamore_bone_statuette02, 125 shards.
	{Obj: "varlamore_bone_statuette02", Shards: 125},
	// ralos-rise.json:28 — varlamore_bone_statuette03, 125 shards.
	{Obj: "varlamore_bone_statuette03", Shards: 125},
}

// BowlWineRow is one bowl wine (ralos-rise.json:45-48
// bowl.wines): the blessed jug obj, its wine type (the
// varlamore_prayer_winetype value), the Prayer XP per
// shard, the Fill item-box text, and the name Check uses.
type BowlWineRow struct {
	Obj        string
	Type       int
	XPPerShard int
	Fill       string
	Name       string
}

// bowlWineRows is the transcribed bowl.wines array.
var bowlWineRows = []BowlWineRow{
	// ralos-rise.json:46 — jug_wine_blessed, type 0, 5 XP/shard.
	{Obj: "jug_wine_blessed", Type: 0, XPPerShard: 5, Fill: "You pour some regular blessed wine into the libation<br>bowl.", Name: "blessed wine"},
	// ralos-rise.json:47 — jug_sunfire_wine_blessed, type 1, 6 XP/shard.
	{Obj: "jug_sunfire_wine_blessed", Type: 1, XPPerShard: 6, Fill: "You pour some blessed sunfire wine into the libation<br>bowl.", Name: "blessed sunfire wine"},
}

// zealotPieceGamevals are the Zealot's robes pieces
// (bone-altars.json zealot.pieces), resolved here
// independently of any other plugin's tables.
var zealotPieceGamevals = []string{
	"shades_prayer_helm",
	"shades_prayer_top",
	"shades_prayer_bottom",
	"shades_prayer_boots",
}

// messages is the transcribed ralos-rise.json messages
// block (lines 51-66), verbatim, <br> included: the box
// shows it as-is and the chat log strips the breaks
// (sendBoxChatLine). {placeholders} fill through text.
var messages = map[string]string{
	"blessWine":          "You bless {count} jugs of wine on the altar.",                                                                     // ralos-rise.json:52
	"blessBones":         "You bless {count} bones on the altar.",                                                                            // ralos-rise.json:53
	"nothingToBless":     "You don't have anything suitable to bless on this altar. You'll either<br>need to bring bones or wines to bless.", // ralos-rise.json:54
	"altarLevel":         "You need a Prayer level of {level} to bless anything on this altar.",                                              // ralos-rise.json:55
	"superiorLevel":      "You need a Prayer level of {level} to bless these bones.",                                                         // ralos-rise.json:56
	"breakdownLevel":     "You need a Prayer level of {level} to break down these bones.",                                                    // ralos-rise.json:57
	"noChisel":           "You need a chisel to break down the bones.",                                                                       // ralos-rise.json:58
	"noWineToFill":       "You don't have any blessed wine to fill the libation bowl with.",                                                  // ralos-rise.json:59
	"noShards":           "You don't have any blessed bone shards to sacrifice into the libation<br>bowl.",                                   // ralos-rise.json:60
	"noPrayer":           "You need at least two prayer points to sacrifice blessed bone shards<br>into the libation bowl.",                  // ralos-rise.json:61
	"noPrayerToContinue": "You need at least two prayer points to continue sacrificing blessed<br>bone shards into the libation bowl.",       // ralos-rise.json:62
	"outOfWine":          "You don't have enough blessed wine to sacrifice any more shards<br>into the libation bowl.",                       // ralos-rise.json:63
	"refill":             "You pour some more blessed wine into the libation bowl.",                                                          // ralos-rise.json:64
	"bowlLevel":          "You need a Prayer level of {level} to sacrifice at the libation bowl.",                                            // ralos-rise.json:65
	"check":              "The libation bowl has enough {wine} left to sacrifice {count} more blessed bone shards.",                          // ralos-rise.json:66
	"noSoulShards":       "You don't have any soul shards to sacrifice into the libation bowl.",                                              // ralos-rise.json:67
}

var placeholderPattern = regexp.MustCompile(`\{(\w+)\}`)

// text renders a data message with its {placeholders}
// filled (Common.RalosRise.js text). An unknown key renders
// empty; a missing value renders "<undefined>"-free as the
// empty string is never expected — every caller supplies
// its placeholders.
func text(key string, values map[string]any) string {
	return placeholderPattern.ReplaceAllStringFunc(messages[key], func(match string) string {
		name := match[1 : len(match)-1]
		if value, ok := values[name]; ok {
			return fmt.Sprint(value)
		}
		return match
	})
}

// IDResolver resolves the gamevals and item names the
// tables need, the Go form of the CacheDefinitions lookups
// Common.RalosRise.js resolved() makes (getObjId, getLocId,
// getSeqId, getVarbitId, ItemDefinition.forId().getName()).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
	// ItemName answers the cache display name of an item id.
	ItemName(id int) (string, bool)
}

// cacheResolver adapts *cache.CacheDefinitions to
// IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error)    { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error)    { return r.defs.GetLocId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error)    { return r.defs.GetSeqId(name) }
func (r cacheResolver) VarbitID(name string) (int, bool, error) { return r.defs.GetVarbitId(name) }

func (r cacheResolver) ItemName(id int) (string, bool) {
	item := r.defs.GetItem(id)
	if item == nil || item.Name == "" {
		return "", false
	}
	return item.Name, true
}

// BlessRow is one resolved blessable entry (TS blessable
// map value): the blessed item id it swaps to, the Prayer
// level it needs, and whether it is a wine.
type BlessRow struct {
	Blessed int
	Level   int
	Wine    bool
}

// ShardRow is one resolved breakable entry (TS shards map
// value): the shards one break-down gives and the Prayer
// level breaking it needs.
type ShardRow struct {
	Shards int
	Level  int
}

// BowlWine is one resolved bowl wine (TS bowlWines entry).
type BowlWine struct {
	ID         int
	Type       int
	XPPerShard int
	Fill       string
	Name       string
}

// Tables is the loaded Ralos' Rise data (TS resolved()):
// the blessable and breakable maps keyed by resolved item
// id, the single ids, the bowl loc membership set, the
// bowl wines in data order, the Zealot's piece ids, the
// sequence and varbit ids, and the breakable display names
// the chisel hooks register under. Read-only after Load.
type Tables struct {
	Blessable map[int]BlessRow
	Shards    map[int]ShardRow

	ShardID     int
	SoulShardID int
	ChiselID    int
	EmptyJugID  int

	// BowlLocs is the bowl loc membership set (TS bowlLocs).
	BowlLocs map[int]bool
	// BowlLocIDs is the resolved bowl loc ids in data order.
	BowlLocIDs []int

	BowlWines []BowlWine
	ZealotIDs []int

	SeqBless     int
	SeqBreakdown int
	SeqFill      int
	SeqSacrifice int

	ChargeVarbit   int
	WineTypeVarbit int

	// BreakableNames is the deduplicated cache display
	// names of every breakable item, in table order (TS
	// breakableNames).
	BreakableNames []string
}

// BlessableFor returns the blessable row for item id
// (noted ids are distinct ids and never appear, exactly as
// TS's map lookup leaves noted bones alone).
func (t *Tables) BlessableFor(itemID int) (BlessRow, bool) {
	if t == nil {
		return BlessRow{}, false
	}
	row, ok := t.Blessable[itemID]
	return row, ok
}

// ShardsFor returns the breakable row for item id.
func (t *Tables) ShardsFor(itemID int) (ShardRow, bool) {
	if t == nil {
		return ShardRow{}, false
	}
	row, ok := t.Shards[itemID]
	return row, ok
}

// WineForType returns the bowl wine of the given type,
// falling back to the first wine (TS: find(type) ?? wines[0]).
func (t *Tables) WineForType(wineType int) *BowlWine {
	if t == nil || len(t.BowlWines) == 0 {
		return nil
	}
	for i := range t.BowlWines {
		if t.BowlWines[i].Type == wineType {
			return &t.BowlWines[i]
		}
	}
	return &t.BowlWines[0]
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the prayer LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("ralosrise: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval through r and
// returns the tables, failing closed with every missing
// name listed (Common.RalosRise.js gameval throws on the
// first; the Go resolver shape lists them all).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("ralosrise: nil id resolver")
	}
	var missing []string
	obj := func(name string) int {
		id, ok, err := r.ObjID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("obj %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("obj %q: unknown gameval", name))
			return -1
		}
		return id
	}
	loc := func(name string) int {
		id, ok, err := r.LocID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("loc %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("loc %q: unknown gameval", name))
			return -1
		}
		return id
	}
	seq := func(name string) int {
		id, ok, err := r.SeqID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("seq %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("seq %q: unknown gameval", name))
			return -1
		}
		return id
	}
	varbit := func(name string) int {
		id, ok, err := r.VarbitID(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("varbit %q: %v", name, err))
			return -1
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("varbit %q: unknown gameval", name))
			return -1
		}
		return id
	}

	t := &Tables{
		Blessable: make(map[int]BlessRow, len(blessedBoneRows)+len(altarWineRows)),
		Shards:    make(map[int]ShardRow, len(blessedBoneRows)+len(breakdownExtraRows)),
		BowlLocs:  make(map[int]bool, len(bowlLocGamevals)),
	}
	// Breakable ids in table order, for the name derivation:
	// the blessed forms in bones.json order, then the extras
	// (the TS shards Map's insertion order).
	var breakableIDs []int
	for _, row := range blessedBoneRows {
		blessed := obj(row.Blessed)
		t.Blessable[obj(row.Obj)] = BlessRow{Blessed: blessed, Level: row.Level, Wine: false}
		t.Shards[blessed] = ShardRow{Shards: row.Shards, Level: row.Level}
		breakableIDs = append(breakableIDs, blessed)
	}
	for _, wine := range altarWineRows {
		t.Blessable[obj(wine.Obj)] = BlessRow{Blessed: obj(wine.Blessed), Level: 0, Wine: true}
	}
	for _, row := range breakdownExtraRows {
		id := obj(row.Obj)
		t.Shards[id] = ShardRow{Shards: row.Shards, Level: row.Level}
		breakableIDs = append(breakableIDs, id)
	}
	t.ShardID = obj(shardGameval)
	t.SoulShardID = obj(soulShardGameval)
	for _, name := range bowlLocGamevals {
		id := loc(name)
		t.BowlLocs[id] = true
		t.BowlLocIDs = append(t.BowlLocIDs, id)
	}
	t.ChiselID = obj(chiselGameval)
	t.EmptyJugID = obj(emptyJugGameval)
	for _, wine := range bowlWineRows {
		t.BowlWines = append(t.BowlWines, BowlWine{
			ID: obj(wine.Obj), Type: wine.Type, XPPerShard: wine.XPPerShard, Fill: wine.Fill, Name: wine.Name,
		})
	}
	for _, name := range zealotPieceGamevals {
		t.ZealotIDs = append(t.ZealotIDs, obj(name))
	}
	t.SeqBless = seq(seqBlessGameval)
	t.SeqBreakdown = seq(seqBreakdownGameval)
	t.SeqFill = seq(seqFillGameval)
	t.SeqSacrifice = seq(seqSacrificeGameval)
	t.ChargeVarbit = varbit(chargeVarbitGameval)
	t.WineTypeVarbit = varbit(wineTypeVarbitGameval)

	// The breakable names (TS breakableNames): the cache
	// display name of every breakable id, deduplicated. A
	// breakable id with no cache name fails the load: its
	// hooks could never register.
	seen := make(map[string]bool, len(breakableIDs))
	for _, id := range breakableIDs {
		name, ok := r.ItemName(id)
		if !ok {
			missing = append(missing, fmt.Sprintf("obj id %d: no cache item name", id))
			continue
		}
		if !seen[name] {
			seen[name] = true
			t.BreakableNames = append(t.BreakableNames, name)
		}
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("ralosrise: unresolved gamevals: %s", strings.Join(missing, "; "))
	}
	return t, nil
}
