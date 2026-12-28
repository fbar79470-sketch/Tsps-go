// Package ectofuntus holds the Ectofuntus tables: the
// bonemeal rows and bone-to-pot links of
// server/plugins/skills/data/bones.json (bonemeal rows
// :44-74, bone rows :4-40) at upstream commit bfd81e3,
// transcribed with per-row citations and resolved against
// the cache at load time. Ids are never hardcoded where TS
// resolves a gameval: bonemeal/bone/zealot obj names, the
// seqs, the spotanim, the varbits and the locs all resolve
// through an IDResolver — LoadFromCache adapts
// *cache.CacheDefinitions, so a name the cache does not
// know fails Load with the exact name listed (the prayer
// tables precedent). The fixed item ids TS reads through
// ItemIdentifiers (Pot, Bucket, ectophial, ...) stay cited
// constants in ectofuntus.go, exactly as TS reads them.
//
// Values are transcribed, not imported verbatim: the JSON
// file is not copied into the repo (transcription + cache
// resolution is the Phase 33 precedent). The ground-only
// bones (bull_bones bones.json:5, giant_bones :6) carry no
// bonemeal field and are excluded from the links, as
// Common.Ectofuntus.js index() skips groundOnly rows.
//
// XP is stored in tenths (21.2 -> 212): TS keeps fractional
// experience in tenths; Go's SkillManager stores whole XP,
// so worship truncates tenths/10 at grant time (the prayer
// award precedent — bat bonemeal grants 21, not 21.2; the
// residual is recorded in worship.go).
package ectofuntus

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/cache"
)

// BonemealRow is one bonemeal row of bones.json: the pot
// obj gameval, the worship XP in tenths, and the Prayer
// level needed to worship with it (0 when any level may;
// only superior dragon bonemeal carries one).
type BonemealRow struct {
	Obj string
	// XPTenths is the worship XP in tenths (bones.json xp).
	XPTenths int
	// Level is the Prayer level needed to worship with the
	// pot, or 0.
	Level int
}

// BoneLink is one grindable bone of bones.json: the bone
// obj gameval and the bonemeal pot obj gameval it grinds
// into. Three pots are many-to-one: pot_bonemeal_big
// (big_bones + both dorgesh bones), pot_bonemeal_babydragon
// (babywyrm + babydragon bones) and pot_bonemeal_wyrm
// (wyrm + strykewyrm bones).
type BoneLink struct {
	Obj      string
	Bonemeal string
}

// bonemealRows is the transcribed bones.json "bonemeal"
// array (lines 44-74), in file order. XP is in tenths.
var bonemealRows = []BonemealRow{
	// bones.json:44 — pot_bonemeal, xp 18.
	{Obj: "pot_bonemeal", XPTenths: 180},
	// bones.json:45 — pot_bonemeal_burnt, xp 18.
	{Obj: "pot_bonemeal_burnt", XPTenths: 180},
	// bones.json:46 — pot_bonemeal_wolf, xp 18.
	{Obj: "pot_bonemeal_wolf", XPTenths: 180},
	// bones.json:47 — pot_bonemeal_bat, xp 21.2.
	{Obj: "pot_bonemeal_bat", XPTenths: 212},
	// bones.json:48 — pot_bonemeal_alan, xp 12.
	{Obj: "pot_bonemeal_alan", XPTenths: 120},
	// bones.json:49 — pot_bonemeal_normal_monkey, xp 20.
	{Obj: "pot_bonemeal_normal_monkey", XPTenths: 200},
	// bones.json:50 — pot_bonemeal_small_ninja_monkey, xp 20.
	{Obj: "pot_bonemeal_small_ninja_monkey", XPTenths: 200},
	// bones.json:51 — pot_bonemeal_medium_ninja_monkey, xp 18.
	{Obj: "pot_bonemeal_medium_ninja_monkey", XPTenths: 180},
	// bones.json:52 — pot_bonemeal_normal_gorilla_monkey, xp 72.
	{Obj: "pot_bonemeal_normal_gorilla_monkey", XPTenths: 720},
	// bones.json:53 — pot_bonemeal_bearded_gorilla_monkey, xp 72.
	{Obj: "pot_bonemeal_bearded_gorilla_monkey", XPTenths: 720},
	// bones.json:54 — pot_bonemeal_small_zombie_monkey, xp 20.
	{Obj: "pot_bonemeal_small_zombie_monkey", XPTenths: 200},
	// bones.json:55 — pot_bonemeal_large_zombie_monkey, xp 18.
	{Obj: "pot_bonemeal_large_zombie_monkey", XPTenths: 180},
	// bones.json:56 — pot_bonemeal_skeleton, xp 12.
	{Obj: "pot_bonemeal_skeleton", XPTenths: 120},
	// bones.json:57 — pot_bonemeal_big, xp 60.
	{Obj: "pot_bonemeal_big", XPTenths: 600},
	// bones.json:58 — pot_bonemeal_jogre, xp 60.
	{Obj: "pot_bonemeal_jogre", XPTenths: 600},
	// bones.json:59 — pot_bonemeal_burnt_jogre, xp 64.
	{Obj: "pot_bonemeal_burnt_jogre", XPTenths: 640},
	// bones.json:60 — pot_bonemeal_zogre, xp 90.
	{Obj: "pot_bonemeal_zogre", XPTenths: 900},
	// bones.json:61 — pot_bonemeal_beast, xp 100.
	{Obj: "pot_bonemeal_beast", XPTenths: 1000},
	// bones.json:62 — pot_bonemeal_babydragon, xp 120.
	{Obj: "pot_bonemeal_babydragon", XPTenths: 1200},
	// bones.json:63 — pot_bonemeal_wyrm, xp 200.
	{Obj: "pot_bonemeal_wyrm", XPTenths: 2000},
	// bones.json:64 — pot_bonemeal_dragon, xp 288.
	{Obj: "pot_bonemeal_dragon", XPTenths: 2880},
	// bones.json:65 — pot_bonemeal_wyvern, xp 288.
	{Obj: "pot_bonemeal_wyvern", XPTenths: 2880},
	// bones.json:66 — pot_bonemeal_drake, xp 320.
	{Obj: "pot_bonemeal_drake", XPTenths: 3200},
	// bones.json:67 — pot_bonemeal_ancestral_fayg, xp 336.
	{Obj: "pot_bonemeal_ancestral_fayg", XPTenths: 3360},
	// bones.json:68 — pot_bonemeal_lavadragon, xp 340.
	{Obj: "pot_bonemeal_lavadragon", XPTenths: 3400},
	// bones.json:69 — pot_bonemeal_ancestral_raurg, xp 384.
	{Obj: "pot_bonemeal_ancestral_raurg", XPTenths: 3840},
	// bones.json:70 — pot_bonemeal_frost_dragon, xp 400.
	{Obj: "pot_bonemeal_frost_dragon", XPTenths: 4000},
	// bones.json:71 — pot_bonemeal_hydra, xp 440.
	{Obj: "pot_bonemeal_hydra", XPTenths: 4400},
	// bones.json:72 — pot_bonemeal_dagannoth, xp 500.
	{Obj: "pot_bonemeal_dagannoth", XPTenths: 5000},
	// bones.json:73 — pot_bonemeal_ancestral_ourg, xp 560.
	{Obj: "pot_bonemeal_ancestral_ourg", XPTenths: 5600},
	// bones.json:74 — pot_bonemeal_dragon_superior, xp 600, level 70.
	{Obj: "pot_bonemeal_dragon_superior", XPTenths: 6000, Level: 70},
}

// boneLinks is the transcribed bone-to-pot mapping of the
// bones.json "bones" array (lines 4-40): every row with a
// bonemeal field, in file order. The ground-only rows
// (bull_bones :5, giant_bones :6) have no bonemeal field
// and no link — Common.Ectofuntus.js index() skips them.
var boneLinks = []BoneLink{
	// bones.json:4 — bones -> pot_bonemeal.
	{Obj: "bones", Bonemeal: "pot_bonemeal"},
	// bones.json:7 — bones_burnt -> pot_bonemeal_burnt.
	{Obj: "bones_burnt", Bonemeal: "pot_bonemeal_burnt"},
	// bones.json:8 — wolf_bones -> pot_bonemeal_wolf.
	{Obj: "wolf_bones", Bonemeal: "pot_bonemeal_wolf"},
	// bones.json:9 — bat_bones -> pot_bonemeal_bat.
	{Obj: "bat_bones", Bonemeal: "pot_bonemeal_bat"},
	// bones.json:10 — alan_bones -> pot_bonemeal_alan.
	{Obj: "alan_bones", Bonemeal: "pot_bonemeal_alan"},
	// bones.json:11 — mm_normal_monkey_bones -> pot_bonemeal_normal_monkey.
	{Obj: "mm_normal_monkey_bones", Bonemeal: "pot_bonemeal_normal_monkey"},
	// bones.json:12 — mm_small_ninja_monkey_bones -> pot_bonemeal_small_ninja_monkey.
	{Obj: "mm_small_ninja_monkey_bones", Bonemeal: "pot_bonemeal_small_ninja_monkey"},
	// bones.json:13 — mm_medium_ninja_monkey_bones -> pot_bonemeal_medium_ninja_monkey.
	{Obj: "mm_medium_ninja_monkey_bones", Bonemeal: "pot_bonemeal_medium_ninja_monkey"},
	// bones.json:14 — mm_normal_gorilla_monkey_bones -> pot_bonemeal_normal_gorilla_monkey.
	{Obj: "mm_normal_gorilla_monkey_bones", Bonemeal: "pot_bonemeal_normal_gorilla_monkey"},
	// bones.json:15 — mm_bearded_gorilla_monkey_bones -> pot_bonemeal_bearded_gorilla_monkey.
	{Obj: "mm_bearded_gorilla_monkey_bones", Bonemeal: "pot_bonemeal_bearded_gorilla_monkey"},
	// bones.json:16 — mm_small_zombie_monkey_bones -> pot_bonemeal_small_zombie_monkey.
	{Obj: "mm_small_zombie_monkey_bones", Bonemeal: "pot_bonemeal_small_zombie_monkey"},
	// bones.json:17 — mm_large_zombie_monkey_bones -> pot_bonemeal_large_zombie_monkey.
	{Obj: "mm_large_zombie_monkey_bones", Bonemeal: "pot_bonemeal_large_zombie_monkey"},
	// bones.json:18 — mm_skeleton_bones -> pot_bonemeal_skeleton.
	{Obj: "mm_skeleton_bones", Bonemeal: "pot_bonemeal_skeleton"},
	// bones.json:19 — big_bones -> pot_bonemeal_big.
	{Obj: "big_bones", Bonemeal: "pot_bonemeal_big"},
	// bones.json:20 — dorgesh_construction_bone -> pot_bonemeal_big.
	{Obj: "dorgesh_construction_bone", Bonemeal: "pot_bonemeal_big"},
	// bones.json:21 — dorgesh_construction_bone_curved -> pot_bonemeal_big.
	{Obj: "dorgesh_construction_bone_curved", Bonemeal: "pot_bonemeal_big"},
	// bones.json:22 — tbwt_jogre_bones -> pot_bonemeal_jogre.
	{Obj: "tbwt_jogre_bones", Bonemeal: "pot_bonemeal_jogre"},
	// bones.json:23 — tbwt_burnt_jogre_bones -> pot_bonemeal_burnt_jogre.
	{Obj: "tbwt_burnt_jogre_bones", Bonemeal: "pot_bonemeal_burnt_jogre"},
	// bones.json:24 — zogre_bones -> pot_bonemeal_zogre.
	{Obj: "zogre_bones", Bonemeal: "pot_bonemeal_zogre"},
	// bones.json:25 — tbwt_beast_bones -> pot_bonemeal_beast.
	{Obj: "tbwt_beast_bones", Bonemeal: "pot_bonemeal_beast"},
	// bones.json:26 — babywyrm_bones -> pot_bonemeal_babydragon.
	{Obj: "babywyrm_bones", Bonemeal: "pot_bonemeal_babydragon"},
	// bones.json:27 — babydragon_bones -> pot_bonemeal_babydragon.
	{Obj: "babydragon_bones", Bonemeal: "pot_bonemeal_babydragon"},
	// bones.json:28 — wyrm_bones -> pot_bonemeal_wyrm.
	{Obj: "wyrm_bones", Bonemeal: "pot_bonemeal_wyrm"},
	// bones.json:29 — strykewyrm_bones -> pot_bonemeal_wyrm.
	{Obj: "strykewyrm_bones", Bonemeal: "pot_bonemeal_wyrm"},
	// bones.json:30 — dragon_bones -> pot_bonemeal_dragon.
	{Obj: "dragon_bones", Bonemeal: "pot_bonemeal_dragon"},
	// bones.json:31 — wyvern_bones -> pot_bonemeal_wyvern.
	{Obj: "wyvern_bones", Bonemeal: "pot_bonemeal_wyvern"},
	// bones.json:32 — drake_bones -> pot_bonemeal_drake.
	{Obj: "drake_bones", Bonemeal: "pot_bonemeal_drake"},
	// bones.json:33 — zogre_ancestral_bones_fayg -> pot_bonemeal_ancestral_fayg.
	{Obj: "zogre_ancestral_bones_fayg", Bonemeal: "pot_bonemeal_ancestral_fayg"},
	// bones.json:34 — lava_dragon_bones -> pot_bonemeal_lavadragon.
	{Obj: "lava_dragon_bones", Bonemeal: "pot_bonemeal_lavadragon"},
	// bones.json:35 — zogre_ancestral_bones_raurg -> pot_bonemeal_ancestral_raurg.
	{Obj: "zogre_ancestral_bones_raurg", Bonemeal: "pot_bonemeal_ancestral_raurg"},
	// bones.json:36 — frost_dragon_bones -> pot_bonemeal_frost_dragon.
	{Obj: "frost_dragon_bones", Bonemeal: "pot_bonemeal_frost_dragon"},
	// bones.json:37 — hydra_bones -> pot_bonemeal_hydra.
	{Obj: "hydra_bones", Bonemeal: "pot_bonemeal_hydra"},
	// bones.json:38 — dagannoth_king_bones -> pot_bonemeal_dagannoth.
	{Obj: "dagannoth_king_bones", Bonemeal: "pot_bonemeal_dagannoth"},
	// bones.json:39 — zogre_ancestral_bones_ourg -> pot_bonemeal_ancestral_ourg.
	{Obj: "zogre_ancestral_bones_ourg", Bonemeal: "pot_bonemeal_ancestral_ourg"},
	// bones.json:40 — dragon_bones_superior -> pot_bonemeal_dragon_superior.
	{Obj: "dragon_bones_superior", Bonemeal: "pot_bonemeal_dragon_superior"},
}

// zealotPieceGamevals are the Zealot's robes piece obj
// gamevals (Worship.Ectofuntus.js ZEALOT_PIECES), resolved
// at load as TS resolves them per roll.
var zealotPieceGamevals = []string{
	"shades_prayer_helm",
	"shades_prayer_top",
	"shades_prayer_bottom",
	"shades_prayer_boots",
}

// IDResolver resolves gameval names to ids, the Go form of
// Common.Ectofuntus.js gameval() over CacheDefinitions.
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
	SpotanimID(name string) (int, bool, error)
	VarbitID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error)      { return r.defs.GetObjId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error)      { return r.defs.GetSeqId(name) }
func (r cacheResolver) SpotanimID(name string) (int, bool, error) { return r.defs.GetSpotanimId(name) }
func (r cacheResolver) VarbitID(name string) (int, bool, error)   { return r.defs.GetVarbitId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error)      { return r.defs.GetLocId(name) }

// Tables is the loaded Ectofuntus data: the bonemeal rows
// and bone links keyed by resolved item id, plus the
// resolved seq/spotanim/varbit/loc ids and Zealot piece
// ids. Read-only after Load.
type Tables struct {
	// Bonemeal maps a bonemeal pot item id to its worship
	// row (Common bonemealById).
	Bonemeal map[int]*BonemealRow
	// BoneToPot maps a grindable bone item id to the
	// bonemeal pot item id it grinds into (Common
	// bonesById).
	BoneToPot map[int]int

	// Seqs (Common.gameval "seq").
	SeqBoneDump      int // ahoy_bone_dump
	SeqBoneGrind     int // ahoy_bone_grind
	SeqFillBonedust  int // ahoy_fillbucket_bonedust
	SeqPrayer        int // ahoy_prayer
	SeqEctoTeleport  int // ahoy_ecto_teleport
	SeqFillingBucket int // quest_ahoy_human_filling_bucket
	SeqPickupFloor   int // human_pickupfloor

	// SpotanimPour is ectophial_pour_spotanim.
	SpotanimPour int

	// Varbits (Common.gameval "varbit").
	VarbitTokensBase    int // ahoy_ectotokens_base
	VarbitTokensMore    int // ahoy_ectotokens_more
	VarbitGrinderStatus int // ahoy_grinder_status
	VarbitBusy          int // busy

	// Locs. The grinder's three parts sit on level 1 at
	// (3660/3659/3658, 3525); the silver grinder
	// (ahoy_grinder, 16650) is NOT one of them — it shares
	// only the "Bone grinder" name (see grinder.go).
	LocEctofuntus    int // ahoy_ectofuntus (16648)
	LocLoader        int // ahoy_grinder_loader (16654)
	LocGrinderHandle int // ahoy_grinder_handle (16655)
	LocBin           int // ahoy_grinder_chute (16656)

	// ZealotPieces are the resolved Zealot's robes piece
	// item ids, in zealotPieceGamevals order.
	ZealotPieces []int
}

// WorshipFor returns the worship row for a bonemeal pot
// item id, or nil (Common.worshipFor). A nil Tables
// answers nil.
func (t *Tables) WorshipFor(bonemealID int) *BonemealRow {
	if t == nil {
		return nil
	}
	return t.Bonemeal[bonemealID]
}

// BonemealFor returns the bonemeal pot item id a bone
// grinds into, or 0 (Common.bonemealFor). A nil Tables
// answers 0.
func (t *Tables) BonemealFor(boneID int) int {
	if t == nil {
		return 0
	}
	return t.BoneToPot[boneID]
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the prayer LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("ectofuntus: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed gameval through r and
// returns the tables, failing closed with every missing
// name listed (the prayer resolver shape).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("ectofuntus: nil id resolver")
	}
	var missing []string
	resolve := func(kind, name string, get func(string) (int, bool, error)) int {
		id, ok, err := get(name)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s %q: %v", kind, name, err))
			return 0
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("%s %q: unknown gameval", kind, name))
			return 0
		}
		return id
	}
	t := &Tables{
		Bonemeal:  make(map[int]*BonemealRow, len(bonemealRows)),
		BoneToPot: make(map[int]int, len(boneLinks)),
	}
	potIDs := make(map[string]int, len(bonemealRows))
	for i := range bonemealRows {
		row := &bonemealRows[i]
		id := resolve("obj", row.Obj, r.ObjID)
		if id == 0 {
			continue
		}
		potIDs[row.Obj] = id
		t.Bonemeal[id] = row
	}
	for _, link := range boneLinks {
		boneID := resolve("obj", link.Obj, r.ObjID)
		potID, ok := potIDs[link.Bonemeal]
		if !ok {
			// The pot row itself failed to resolve (already
			// listed); resolve it again so the link's miss
			// is named too.
			potID = resolve("obj", link.Bonemeal, r.ObjID)
		}
		if boneID == 0 || potID == 0 {
			continue
		}
		t.BoneToPot[boneID] = potID
	}
	for _, name := range zealotPieceGamevals {
		if id := resolve("obj", name, r.ObjID); id != 0 {
			t.ZealotPieces = append(t.ZealotPieces, id)
		}
	}
	t.SeqBoneDump = resolve("seq", "ahoy_bone_dump", r.SeqID)
	t.SeqBoneGrind = resolve("seq", "ahoy_bone_grind", r.SeqID)
	t.SeqFillBonedust = resolve("seq", "ahoy_fillbucket_bonedust", r.SeqID)
	t.SeqPrayer = resolve("seq", "ahoy_prayer", r.SeqID)
	t.SeqEctoTeleport = resolve("seq", "ahoy_ecto_teleport", r.SeqID)
	t.SeqFillingBucket = resolve("seq", "quest_ahoy_human_filling_bucket", r.SeqID)
	t.SeqPickupFloor = resolve("seq", "human_pickupfloor", r.SeqID)
	t.SpotanimPour = resolve("spotanim", "ectophial_pour_spotanim", r.SpotanimID)
	t.VarbitTokensBase = resolve("varbit", "ahoy_ectotokens_base", r.VarbitID)
	t.VarbitTokensMore = resolve("varbit", "ahoy_ectotokens_more", r.VarbitID)
	t.VarbitGrinderStatus = resolve("varbit", "ahoy_grinder_status", r.VarbitID)
	t.VarbitBusy = resolve("varbit", "busy", r.VarbitID)
	t.LocEctofuntus = resolve("loc", "ahoy_ectofuntus", r.LocID)
	t.LocLoader = resolve("loc", "ahoy_grinder_loader", r.LocID)
	t.LocGrinderHandle = resolve("loc", "ahoy_grinder_handle", r.LocID)
	t.LocBin = resolve("loc", "ahoy_grinder_chute", r.LocID)
	if len(missing) > 0 {
		return nil, fmt.Errorf("ectofuntus: unresolved gamevals: %v", missing)
	}
	return t, nil
}
