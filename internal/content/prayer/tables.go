// Package prayer holds the Prayer skill tables: the bone and
// demonic-ash rows of server/plugins/skills/data/bones.json
// (lines 4-40) and data/ashes.json (lines 4-8) at upstream
// commit bfd81e3, transcribed with per-row citations and
// resolved against the cache at load time. Ids are never
// hardcoded: every Obj gameval resolves through an IDResolver
// — LoadFromCache adapts *cache.CacheDefinitions, so a name
// the cache does not know fails Load with the exact name
// listed (the woodcutting tables precedent).
//
// Values are transcribed, not imported verbatim: the JSON
// files are not copied into the repo (no approval sought;
// transcription + cache resolution is the Phase 33
// precedent). The bonemeal rows (bones.json:44-74) are
// Ectofuntus data and are NOT transcribed here; the
// blessed/shards fields are Ralos' Rise data and are NOT
// carried either (only xp, restore, level, groundOnly and
// crush are Prayer behaviour).
//
// XP is stored in tenths (4.5 -> 45): Go's SkillManager
// stores experience in tenths (internal/game/skills.go,
// "the tenths step keeps tenths and drops the rest"), and
// the tables are consumed through AddExperiences, following
// the cooking/fletching tables.
package prayer

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/cache"
)

// BoneRow is one bone row of bones.json: the obj gameval, the
// burying XP in tenths, the Prayer points a
// prayer:bone-restore subscriber may give back (0 when the
// bone restores nothing), the Prayer level needed to bury it
// (0 when any level may), whether it is handled on the ground
// only, and whether the bonecrusher skips it (NoCrush, the
// JSON's "crush": false). Exported so the prayer:bone
// answerer (and BoneAltars, later) can read the row.
type BoneRow struct {
	Obj string
	// XPTenths is the burying XP in tenths (bones.json xp).
	XPTenths int
	// Restore is the Prayer points given back only when a
	// prayer:bone-restore subscriber answers (bones.json
	// restore). A plain burial restores nothing.
	Restore int
	// Level is the Prayer level needed to bury the bone, or 0.
	Level int
	// GroundOnly marks the bones handled on the ground but
	// never in inventory, at altars, or at the Ectofuntus.
	GroundOnly bool
	// NoCrush marks the bones the bonecrusher leaves
	// (bones.json "crush": false).
	NoCrush bool
}

// AshRow is one demonic-ash row of ashes.json: the obj
// gameval and the scattering XP in tenths. Ashes restore no
// Prayer and cannot be offered at altars.
type AshRow struct {
	Obj string
	// XPTenths is the scattering XP in tenths (ashes.json xp).
	XPTenths int
}

// boneRows is the transcribed bones.json "bones" array
// (lines 4-40), in file order. XP is in tenths; the
// bonemeal/blessed/shards fields are not Prayer behaviour
// and are not carried (see the package comment).
var boneRows = []BoneRow{
	// bones.json:4 — bones, xp 4.5, restore 1.
	{Obj: "bones", XPTenths: 45, Restore: 1},
	// bones.json:5 — bull_bones, xp 40, restore 0, groundOnly.
	{Obj: "bull_bones", XPTenths: 400, GroundOnly: true},
	// bones.json:6 — giant_bones, xp 150, restore 0, groundOnly.
	{Obj: "giant_bones", XPTenths: 1500, GroundOnly: true},
	// bones.json:7 — bones_burnt, xp 4.5, restore 1.
	{Obj: "bones_burnt", XPTenths: 45, Restore: 1},
	// bones.json:8 — wolf_bones, xp 4.5, restore 1.
	{Obj: "wolf_bones", XPTenths: 45, Restore: 1},
	// bones.json:9 — bat_bones, xp 5.3, restore 1.
	{Obj: "bat_bones", XPTenths: 53, Restore: 1},
	// bones.json:10 — alan_bones, xp 3, restore 1.
	{Obj: "alan_bones", XPTenths: 30, Restore: 1},
	// bones.json:11 — mm_normal_monkey_bones, xp 5, restore 1.
	{Obj: "mm_normal_monkey_bones", XPTenths: 50, Restore: 1},
	// bones.json:12 — mm_small_ninja_monkey_bones, xp 5, restore 2.
	{Obj: "mm_small_ninja_monkey_bones", XPTenths: 50, Restore: 2},
	// bones.json:13 — mm_medium_ninja_monkey_bones, xp 4.5, restore 0.
	{Obj: "mm_medium_ninja_monkey_bones", XPTenths: 45},
	// bones.json:14 — mm_normal_gorilla_monkey_bones, xp 18, restore 0.
	{Obj: "mm_normal_gorilla_monkey_bones", XPTenths: 180},
	// bones.json:15 — mm_bearded_gorilla_monkey_bones, xp 18, restore 0.
	{Obj: "mm_bearded_gorilla_monkey_bones", XPTenths: 180},
	// bones.json:16 — mm_small_zombie_monkey_bones, xp 5, restore 0.
	{Obj: "mm_small_zombie_monkey_bones", XPTenths: 50},
	// bones.json:17 — mm_large_zombie_monkey_bones, xp 4.5, restore 0.
	{Obj: "mm_large_zombie_monkey_bones", XPTenths: 45},
	// bones.json:18 — mm_skeleton_bones, xp 3, restore 0.
	{Obj: "mm_skeleton_bones", XPTenths: 30},
	// bones.json:19 — big_bones, xp 15, restore 2.
	{Obj: "big_bones", XPTenths: 150, Restore: 2},
	// bones.json:20 — dorgesh_construction_bone, xp 15.1, restore 0, crush false.
	{Obj: "dorgesh_construction_bone", XPTenths: 151, NoCrush: true},
	// bones.json:21 — dorgesh_construction_bone_curved, xp 15.1, restore 0, crush false.
	{Obj: "dorgesh_construction_bone_curved", XPTenths: 151, NoCrush: true},
	// bones.json:22 — tbwt_jogre_bones, xp 15, restore 2.
	{Obj: "tbwt_jogre_bones", XPTenths: 150, Restore: 2},
	// bones.json:23 — tbwt_burnt_jogre_bones, xp 16, restore 0.
	{Obj: "tbwt_burnt_jogre_bones", XPTenths: 160},
	// bones.json:24 — zogre_bones, xp 22.5, restore 2.
	{Obj: "zogre_bones", XPTenths: 225, Restore: 2},
	// bones.json:25 — tbwt_beast_bones, xp 25, restore 2.
	{Obj: "tbwt_beast_bones", XPTenths: 250, Restore: 2},
	// bones.json:26 — babywyrm_bones, xp 21, restore 2.
	{Obj: "babywyrm_bones", XPTenths: 210, Restore: 2},
	// bones.json:27 — babydragon_bones, xp 30, restore 3.
	{Obj: "babydragon_bones", XPTenths: 300, Restore: 3},
	// bones.json:28 — wyrm_bones, xp 50, restore 3.
	{Obj: "wyrm_bones", XPTenths: 500, Restore: 3},
	// bones.json:29 — strykewyrm_bones, xp 60, restore 3.
	{Obj: "strykewyrm_bones", XPTenths: 600, Restore: 3},
	// bones.json:30 — dragon_bones, xp 72, restore 4.
	{Obj: "dragon_bones", XPTenths: 720, Restore: 4},
	// bones.json:31 — wyvern_bones, xp 72, restore 4.
	{Obj: "wyvern_bones", XPTenths: 720, Restore: 4},
	// bones.json:32 — drake_bones, xp 80, restore 4.
	{Obj: "drake_bones", XPTenths: 800, Restore: 4},
	// bones.json:33 — zogre_ancestral_bones_fayg, xp 84, restore 4.
	{Obj: "zogre_ancestral_bones_fayg", XPTenths: 840, Restore: 4},
	// bones.json:34 — lava_dragon_bones, xp 85, restore 4.
	{Obj: "lava_dragon_bones", XPTenths: 850, Restore: 4},
	// bones.json:35 — zogre_ancestral_bones_raurg, xp 96, restore 4.
	{Obj: "zogre_ancestral_bones_raurg", XPTenths: 960, Restore: 4},
	// bones.json:36 — frost_dragon_bones, xp 100, restore 4.
	{Obj: "frost_dragon_bones", XPTenths: 1000, Restore: 4},
	// bones.json:37 — hydra_bones, xp 110, restore 4.
	{Obj: "hydra_bones", XPTenths: 1100, Restore: 4},
	// bones.json:38 — dagannoth_king_bones, xp 125, restore 4.
	{Obj: "dagannoth_king_bones", XPTenths: 1250, Restore: 4},
	// bones.json:39 — zogre_ancestral_bones_ourg, xp 140, restore 5.
	{Obj: "zogre_ancestral_bones_ourg", XPTenths: 1400, Restore: 5},
	// bones.json:40 — dragon_bones_superior, xp 150, restore 5, level 70.
	{Obj: "dragon_bones_superior", XPTenths: 1500, Restore: 5, Level: 70},
}

// ashRows is the transcribed ashes.json "ashes" array (lines
// 4-8), in file order. XP is in tenths.
var ashRows = []AshRow{
	// ashes.json:4 — fiendish_ashes, xp 10.
	{Obj: "fiendish_ashes", XPTenths: 100},
	// ashes.json:5 — vile_ashes, xp 25.
	{Obj: "vile_ashes", XPTenths: 250},
	// ashes.json:6 — malicious_ashes, xp 65.
	{Obj: "malicious_ashes", XPTenths: 650},
	// ashes.json:7 — abyssal_ashes, xp 85.
	{Obj: "abyssal_ashes", XPTenths: 850},
	// ashes.json:8 — infernal_ashes, xp 110.
	{Obj: "infernal_ashes", XPTenths: 1100},
}

// IDResolver resolves obj gameval names to item ids, the Go
// form of CacheDefinitions.getObjId (the woodcutting
// IDResolver shape, cut to the one lookup Prayer needs).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error) { return r.defs.GetObjId(name) }

// Tables is the loaded Prayer data: the bone and ash rows
// keyed by resolved item id (the Go form of TS rowsByItemId),
// plus the resolved ids of the ground-only bones (the ids
// the onGroundItemClick registration covers). Read-only
// after Load.
type Tables struct {
	Bones map[int]*BoneRow
	Ashes map[int]*AshRow
	// GroundOnlyIDs is the resolved ids of the ground-only
	// bone rows, in table order.
	GroundOnlyIDs []int
}

// BoneFor returns the bone row for item id, or nil (the Go
// form of TS boneFor). A nil Tables answers nil.
func (t *Tables) BoneFor(itemID int) *BoneRow {
	if t == nil {
		return nil
	}
	return t.Bones[itemID]
}

// AshFor returns the ash row for item id, or nil (TS ashFor).
// A nil Tables answers nil.
func (t *Tables) AshFor(itemID int) *AshRow {
	if t == nil {
		return nil
	}
	return t.Ashes[itemID]
}

// InventoryBoneFor returns the bone row for item id when the
// bone may be held in the inventory, or nil for a non-bone
// and for ground-only rows (TS inventoryBoneFor).
func (t *Tables) InventoryBoneFor(itemID int) *BoneRow {
	row := t.BoneFor(itemID)
	if row != nil && row.GroundOnly {
		return nil
	}
	return row
}

// GroundOnlyBoneIDs returns the resolved ids of the
// ground-only bone rows, in table order (the ids the
// onGroundItemClick registration covers).
func (t *Tables) GroundOnlyBoneIDs() []int {
	if t == nil {
		return nil
	}
	return t.GroundOnlyIDs
}

// LoadFromCache loads the tables over the loaded cache
// definitions (the woodcutting LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("prayer: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// Load resolves every transcribed Obj gameval through r and
// returns the tables, failing closed with every missing name
// listed (the woodcutting resolver shape).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("prayer: nil id resolver")
	}
	var missing []string
	t := &Tables{
		Bones: make(map[int]*BoneRow, len(boneRows)),
		Ashes: make(map[int]*AshRow, len(ashRows)),
	}
	for i := range boneRows {
		row := &boneRows[i]
		id, ok, err := r.ObjID(row.Obj)
		if err != nil {
			missing = append(missing, fmt.Sprintf("obj %q: %v", row.Obj, err))
			continue
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("obj %q: unknown gameval", row.Obj))
			continue
		}
		t.Bones[id] = row
		if row.GroundOnly {
			t.GroundOnlyIDs = append(t.GroundOnlyIDs, id)
		}
	}
	for i := range ashRows {
		row := &ashRows[i]
		id, ok, err := r.ObjID(row.Obj)
		if err != nil {
			missing = append(missing, fmt.Sprintf("obj %q: %v", row.Obj, err))
			continue
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("obj %q: unknown gameval", row.Obj))
			continue
		}
		t.Ashes[id] = row
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("prayer: unresolved gamevals: %v", missing)
	}
	return t, nil
}
