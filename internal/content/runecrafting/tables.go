package runecrafting

//go:generate go run gen_tables.go

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables carries everything the Runecrafting port resolves from
// the rev-242 cache at load (Runecrafting.plugin.js's
// initialize, Runecrafting.plugin.js:143-284): the altar,
// talisman, ruins, portal, rift and obstacle tables, the
// Ourania roll data (transcribed from ourania-altar.json by
// gen_tables.go), and the item/varbit/varp ids the handlers
// need. Ids resolve from the cache — display names for items
// (the farming precedent), gameval names for varbits/varps and
// the pouch gamevals the TS code names — never hardcoded in
// the handlers; the load test pins every resolved id against
// the TS ItemIdentifiers/ObjectIdentifiers values.
//
// Two TS tables are transcribed as Go literals with line
// citations (the Phase 33 precedent): RUNES_BY_ALTAR_ID and
// TALISMANS (Runecrafting.plugin.js:180-224), EXIT_PORTALS
// (:257-275), RIFT_RUNES (:277-293) and ABYSS_OBSTACLES
// (:295-302). The ruins rows and Ourania data come from
// tables_data.go (generated, see gen_tables.go); no data file
// is imported verbatim.

// Tables is the loaded Runecrafting table set.
type Tables struct {
	defs *cache.CacheDefinitions

	itemsByName map[string]int

	// Essence and altar items, resolved by display name.
	RuneEssence     int
	PureEssence     int
	DaeyaltEssence  int
	GuardianEssence int
	DarkFragments   int
	DenseBlock      int
	DarkBlock       int

	// The two newly-made-crystal ids (Mourning's End Part II
	// Death Altar access); NEWLY_MADE_CRYSTAL_2 shares the
	// display name, so it resolves by gameval name.
	NewlyMadeCrystal  int
	NewlyMadeCrystal2 int

	// Tiara binding.
	Tiara             int
	ElementalTiara    int
	CatalyticTiara    int
	ElementalTalisman int
	CatalyticTalisman int

	// Abyss tools and protection.
	Tinderbox             int
	BindingNecklace       int
	AbyssalNeedle         int
	AbyssalLanternRedwood int
	AbyssalBracelets      []int

	// The busy varbit (gameval "busy", Runecrafting.plugin.js
	// talisman-hold).
	BusyVarbit int

	// Pouches, resolved at load (Pouches.Runecrafting.js:46-70).
	Pouches []PouchDef

	// Altars maps altar object id -> its row
	// (RUNES_BY_ALTAR_ID, Runecrafting.plugin.js:180-203).
	Altars map[int]*AltarRow
	// Talismans maps talisman item id -> its row (TALISMANS,
	// Runecrafting.plugin.js:205-224). Wrath has no row: the
	// TS map lists 12 talismans, no wrath.
	Talismans map[int]*TalismanRow
	// TiarasByTalisman maps talisman item id -> its tiara row
	// (TIARAS_BY_TALISMAN, Runecrafting.plugin.js:246-250):
	// all 13 ruins rows, Wrath included (runeId falls back
	// to the wrath rune there, as TS's ?? does).
	TiarasByTalisman map[int]*TiaraRow
	// Ruins is the resolved ruins list (RUINS,
	// Runecrafting.plugin.js:232-240): each row carries its
	// transform varbit from the cache and its destination
	// (the JSON's, else its talisman's altar tile).
	Ruins []*RuinsRow
	// RuinsByID maps every id a ruins click can carry to its
	// row (RUINS_BY_ID, Runecrafting.plugin.js:241-245): the
	// base id and every transform id.
	RuinsByID map[int]*RuinsRow
	// ExitPortals maps exit-portal object id -> its talisman
	// row (EXIT_PORTALS, Runecrafting.plugin.js:257-275).
	ExitPortals map[int]*TalismanRow
	// RiftRunes maps rift object id -> the rune it leads to
	// (RIFT_RUNES, Runecrafting.plugin.js:277-293).
	RiftRunes map[int]int
	// AbyssObstacles maps obstacle object id -> its row
	// (ABYSS_OBSTACLES, Runecrafting.plugin.js:295-302).
	AbyssObstacles map[int]*ObstacleRow

	// Ourania is the resolved Ourania roll table.
	Ourania *OuraniaTable
}

// AltarRow is one RUNES_BY_ALTAR_ID row
// (Runecrafting.plugin.js:181-202): the rune the altar crafts,
// the Runecraft level, the XP an essence pays, which essence
// it takes, the per-essence XP override by essence id (the
// Death altar's essenceXp, :193-196), and the multiplier
// ladder (level -> runes per essence).
type AltarRow struct {
	RuneID     int
	Level      int
	XP         float64
	EssenceIDs []int
	Missing    string
	Mesbox     bool
	EssenceXP  map[int]float64
	Multiplier [][2]int
}

// TalismanRow is one TALISMANS row
// (Runecrafting.plugin.js:206-223): the talisman's name, the
// rune it names, the altar tile it leads to (x, y) and the
// ruins tile outside (ruinX, ruinY), plus the Blood
// talisman's hold name and locate refusal.
type TalismanRow struct {
	TalismanID    int
	Name          string
	HoldName      string
	RuneID        int
	X, Y          int
	RuinX, RuinY  int
	LocateMessage string
}

// TiaraRow is one TIARAS_BY_TALISMAN row
// (Runecrafting.plugin.js:246-250).
type TiaraRow struct {
	TiaraID int
	RuneID  int
	XP      float64
}

// RuinsRow is one resolved ruins row (RUINS,
// Runecrafting.plugin.js:232-240): the transcribed JSON row
// plus the transform varbit from the cache and the
// destination (the JSON's destination, else the talisman's
// altar tile).
type RuinsRow struct {
	Name        string
	RuinsID     int
	TalismanID  int
	TiaraID     int
	Elemental   bool
	Varbit      int
	Destination [3]int
}

// ObstacleRow is one ABYSS_OBSTACLES row
// (Runecrafting.plugin.js:296-301).
type ObstacleRow struct {
	ObjectID    int
	ObjectName  string
	Action      string
	Skill       int
	HasSkill    bool
	Tool        string // "pickaxe", "axe", "tinderbox", or ""
	ToolMessage string
	Fail        string
}

// OuraniaRune is one resolved ourania-altar.json rune row.
type OuraniaRune struct {
	RuneID      int
	XP          float64
	ExtraChance float64
}

// OuraniaTable is the resolved Ourania roll table.
type OuraniaTable struct {
	Rolls  int
	Runes  []OuraniaRune
	Levels []ouraniaLevel
}

// ruinsRow, ouraniaRune and ouraniaLevel are the raw
// transcribed rows in tables_data.go (generated by
// gen_tables.go from the two upstream JSONs): the ruins
// rows carry the JSON destination (nil when the
// destination derives from the talisman row) and the
// Ourania rune rows carry the ItemIdentifiers name,
// resolved to an id by buildOurania. They are distinct
// from the resolved RuinsRow and OuraniaRune above.
type ruinsRow struct {
	Name        string
	RuinsID     int
	TalismanID  int
	TiaraID     int
	Elemental   bool
	Destination []int
}

type ouraniaRune struct {
	Rune        string
	XP          float64
	ExtraChance float64
}

type ouraniaLevel struct {
	Level   int
	Weights []int
}

// The altar object ids (ObjectIdentifiers.ts, with the cache
// name in the comment). The altar locs are named "Altar" in
// the rev-242 cache (probe59, Revision 242); the Blood Altar
// is "Blood Altar", the Dark Altar "Dark Altar".
const (
	altarAir     = 34760 // ALTAR_33, Altar
	altarMind    = 34761 // ALTAR_34, Altar
	altarWater   = 34762 // ALTAR_35, Altar
	altarEarth   = 34763 // ALTAR_36, Altar
	altarFire    = 34764 // ALTAR_37, Altar
	altarBody    = 34765 // ALTAR_38, Altar
	altarCosmic  = 34766 // ALTAR_39, Altar
	altarLaw     = 34767 // ALTAR_40, Altar
	altarNature  = 34768 // ALTAR_46, Altar
	altarChaos   = 34769 // ALTAR_55, Altar
	altarDeath   = 34770 // ALTAR_56, Altar
	altarAstral  = 34771 // ALTAR_57, Altar
	altarWrath   = 34772 // ALTAR_58, Altar
	altarBlood   = 43479 // ALTAR_83, Altar (the true Blood Altar)
	bloodAltar   = 27978 // BLOOD_ALTAR, Blood Altar (Kourend)
	darkAltar    = 27979 // DARK_ALTAR, Dark Altar
	ouraniaAltar = 29631 // ALTAR_31, Altar (Ourania)
)

// The exit-portal object ids (ObjectIdentifiers.ts).
const (
	portalAir    = 34748 // PORTAL_39
	portalMind   = 34749 // PORTAL_40
	portalWater  = 34750 // PORTAL_41
	portalEarth  = 34751 // PORTAL_42
	portalFire   = 34752 // PORTAL_43
	portalBody   = 34753 // PORTAL_44
	portalCosmic = 34754 // PORTAL_45
	portalLaw    = 34755 // PORTAL_46
	portalNature = 34756 // PORTAL_47
	portalChaos  = 34757 // PORTAL_48
	portalDeath  = 34758 // PORTAL_49
	portalBlood  = 43478 // PORTAL_100
)

// The rift object ids (ObjectIdentifiers.ts).
const (
	riftAir    = 25378 // AIR_RIFT
	riftMind   = 25379 // MIND_RIFT
	riftWater  = 25376 // WATER_RIFT
	riftEarth  = 24972 // EARTH_RIFT
	riftFire   = 24971 // FIRE_RIFT
	riftBody   = 24973 // BODY_RIFT
	riftCosmic = 24974 // COSMIC_RIFT
	riftChaos  = 24976 // CHAOS_RIFT
	riftNature = 24975 // NATURE_RIFT
	riftLaw    = 25034 // LAW_RIFT
	riftDeath  = 25035 // DEATH_RIFT
	riftBlood  = 43824 // BLOOD_RIFT
	riftBlood2 = 43825 // BLOOD_RIFT_2 (twin; slots swapped)
)

// The Abyss obstacle object ids (ObjectIdentifiers.ts).
const (
	obstacleRock     = 25422 // ROCK_111
	obstacleTendrils = 25425 // TENDRILS_4
	obstacleBoil     = 25590 // BOIL
	obstacleEyes     = 26146 // EYES
	obstacleGap      = 25428 // GAP_42
	obstaclePassage  = 25381 // PASSAGE_4
)

// The essence-mine portal (Runecrafting.plugin.js:87).
const essenceMinePortal = 34825

// The Dark Mage's id (NpcIdentifiers.DARK_MAGE).
const darkMageNPC = 2583

// The abyssal bracelets, most charges first
// (Runecrafting.plugin.js:948, ABYSSAL_BRACELETS).
var abyssalBraceletIDs = []int{11095, 11097, 11099, 11101, 11103}

// tiaraXP is TIARA_XP (Runecrafting.plugin.js:114-117): the
// XP binding each tiara pays, by ruins name.
var tiaraXP = map[string]float64{
	"Air": 25, "Mind": 27.5, "Water": 30, "Earth": 32.5,
	"Fire": 35, "Body": 37.5, "Cosmic": 40, "Chaos": 42.5,
	"Nature": 45, "Law": 47.5, "Death": 50, "Blood": 52.5,
	"Wrath": 52.5,
}

// LoadFromCache resolves the Runecrafting tables against the
// cache. A nil defs loads an empty (unresolved) Tables: the
// wiring installs tables only when defs exist, and handlers
// fail closed on an unresolved table, as the other content
// packages do.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	t := &Tables{defs: defs}
	if defs == nil {
		return t, nil
	}
	t.itemsByName = make(map[string]int)
	counts := defs.GetCounts()
	for id := 0; id < counts.Items; id++ {
		obj := defs.GetItem(id)
		if obj == nil || obj.Name == "" {
			continue
		}
		key := strings.ToLower(obj.Name)
		if _, ok := t.itemsByName[key]; ok {
			continue
		}
		if obj.NoteTemplate != -1 || obj.PlaceholderTemplate != -1 {
			continue
		}
		t.itemsByName[key] = id
	}
	missing := []string{}
	item := func(name string, dst *int) {
		id, ok := t.itemsByName[strings.ToLower(name)]
		if !ok || id <= 0 {
			missing = append(missing, "item:"+name)
			return
		}
		*dst = id
	}
	// Essence and altar items, by display name
	// (ItemIdentifiers.ts values pinned in tables_test.go).
	item("Rune essence", &t.RuneEssence)
	item("Pure essence", &t.PureEssence)
	item("Daeyalt essence", &t.DaeyaltEssence)
	item("Guardian essence", &t.GuardianEssence)
	item("Dark essence fragments", &t.DarkFragments)
	item("Dense essence block", &t.DenseBlock)
	item("Dark essence block", &t.DarkBlock)
	// (The newly-made-crystal twins are resolved by gameval
	// name below — they share a display name.)
	item("Tiara", &t.Tiara)
	item("Elemental tiara", &t.ElementalTiara)
	item("Catalytic tiara", &t.CatalyticTiara)
	item("Elemental talisman", &t.ElementalTalisman)
	item("Catalytic talisman", &t.CatalyticTalisman)
	item("Tinderbox", &t.Tinderbox)
	item("Binding necklace", &t.BindingNecklace)
	item("Abyssal needle", &t.AbyssalNeedle)
	// The newly-made-crystal twins share the display name
	// "Newly made crystal", so both resolve by gameval name
	// (probe59crystal, rev-242 cache: 6651 is
	// mourning_crystal_new_sample, 6652 is
	// mourning_crystal_new_powered).
	if id, ok, _ := defs.GetObjId("mourning_crystal_new_sample"); ok && id > 0 {
		t.NewlyMadeCrystal = id
	} else {
		missing = append(missing, "obj:mourning_crystal_new_sample")
	}
	if id, ok, _ := defs.GetObjId("mourning_crystal_new_powered"); ok && id > 0 {
		t.NewlyMadeCrystal2 = id
	} else {
		missing = append(missing, "obj:mourning_crystal_new_powered")
	}
	// The redwood-lit abyssal lantern, by gameval name
	// (Pouches.Runecrafting.js:288-292).
	if id, ok, _ := defs.GetObjId("abyssal_lantern_redwood"); ok && id > 0 {
		t.AbyssalLanternRedwood = id
	} else {
		missing = append(missing, "obj:abyssal_lantern_redwood")
	}
	// The busy varbit (gameval "busy").
	if id, ok, _ := defs.GetVarbitId("busy"); ok && id > 0 {
		t.BusyVarbit = id
	} else {
		missing = append(missing, "varbit:busy")
	}
	t.AbyssalBracelets = append([]int(nil), abyssalBraceletIDs...)
	if err := t.buildPouches(defs, &missing); err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("runecrafting tables: unresolved: %s", strings.Join(missing, ", "))
	}
	if err := t.buildAltarTable(); err != nil {
		return nil, err
	}
	if err := t.buildRuins(); err != nil {
		return nil, err
	}
	if err := t.buildOurania(); err != nil {
		return nil, err
	}
	return t, nil
}

// runeByName resolves a rune display name ("Air rune") to its
// item id; 0 when the name is absent.
func (t *Tables) runeByName(name string) int {
	return t.itemsByName[strings.ToLower(name)]
}

// PouchDef is one row of the POUCHES table
// (Pouches.Runecrafting.js:46-70): the item and degraded
// ids, the Runecraft level, the capacity (or the
// capacity-by-level for the colossal pouch), the varbits
// the client reads, and the decay rule. Varbit/Varp ids
// are -1 when the row has none.
type PouchDef struct {
	Key             string
	ItemID          int
	DegradedID      int
	Level           int
	Capacity        int
	CapacityByLevel [][2]int
	NamesEssence    bool
	Varbit          int
	TypeVarbit      int
	DecayVarp       int
	DecayVarbit     int
	DecaysAfter     int
	DecayedCapacity int
}

// buildPouches resolves the POUCHES table
// (Pouches.Runecrafting.js:46-70): item ids by gameval
// name, varbits and decay varps by gameval name. The
// pinned numeric ids are asserted in tables_test.go.
func (t *Tables) buildPouches(defs *cache.CacheDefinitions, missing *[]string) error {
	obj := func(name string) int {
		id, ok, _ := defs.GetObjId(name)
		if !ok || id <= 0 {
			*missing = append(*missing, "obj:"+name)
			return 0
		}
		return id
	}
	varbit := func(name string) int {
		id, ok, _ := defs.GetVarbitId(name)
		if !ok || id <= 0 {
			*missing = append(*missing, "varbit:"+name)
			return -1
		}
		return id
	}
	varp := func(name string) int {
		id, ok, _ := defs.GetVarpId(name)
		if !ok || id <= 0 {
			*missing = append(*missing, "varp:"+name)
			return -1
		}
		return id
	}
	t.Pouches = []PouchDef{
		{Key: "small", ItemID: obj("rcu_pouch_small"), Level: 1, Capacity: 3,
			Varbit: varbit("small_essence_pouch"), TypeVarbit: varbit("small_essence_pouch_type"),
			DecayVarp: -1, DecayVarbit: -1},
		{Key: "medium", ItemID: obj("rcu_pouch_medium"), DegradedID: obj("rcu_pouch_medium_degrade"),
			Level: 25, Capacity: 6, Varbit: varbit("medium_essence_pouch"),
			TypeVarbit: varbit("medium_essence_pouch_type"),
			DecayVarp:  varp("rcu_pouch_degradation_med"), DecayVarbit: -1,
			DecaysAfter: 270, DecayedCapacity: 3},
		{Key: "large", ItemID: obj("rcu_pouch_large"), DegradedID: obj("rcu_pouch_large_degrade"),
			Level: 50, Capacity: 9, Varbit: varbit("large_essence_pouch"),
			TypeVarbit: varbit("large_essence_pouch_type"),
			DecayVarp:  varp("rcu_pouch_degradation_large"), DecayVarbit: -1,
			DecaysAfter: 261, DecayedCapacity: 7},
		{Key: "giant", ItemID: obj("rcu_pouch_giant"), DegradedID: obj("rcu_pouch_giant_degrade"),
			Level: 75, Capacity: 12, Varbit: varbit("giant_essence_pouch"),
			TypeVarbit: varbit("giant_essence_pouch_type"),
			DecayVarp:  varp("rcu_pouch_degradation_giant"), DecayVarbit: -1,
			DecaysAfter: 120, DecayedCapacity: 9},
		{Key: "colossal", ItemID: obj("rcu_pouch_colossal"), DegradedID: obj("rcu_pouch_colossal_degrade"),
			Level: 25, CapacityByLevel: [][2]int{{85, 40}, {75, 27}, {50, 16}, {25, 8}},
			NamesEssence: true, Varbit: varbit("colossal_essence_pouch"),
			TypeVarbit: varbit("colossal_essence_pouch_type"),
			DecayVarp:  -1, DecayVarbit: varbit("rcu_pouch_degradation_colossal"),
			DecaysAfter: 320, DecayedCapacity: 35},
	}
	return nil
}

// buildAltarTable transcribes RUNES_BY_ALTAR_ID, TALISMANS,
// EXIT_PORTALS, RIFT_RUNES and ABYSS_OBSTACLES
// (Runecrafting.plugin.js:180-302) into the Tables maps.
func (t *Tables) buildAltarTable() error {
	rune := func(name string) int { return t.runeByName(name + " rune") }
	talisman := func(name string) int { return t.runeByName(name + " talisman") }
	anyEssence := []int{t.RuneEssence, t.PureEssence}
	pureOnly := []int{t.PureEssence}
	deathEssence := []int{t.PureEssence, t.DaeyaltEssence}
	darkEssence := []int{t.DarkFragments}
	anyMissing := "You don't have any essence in your inventory."
	pureMissing := "You do not have any pure essences to bind."
	deathMissing := "You do not have any pure or daeyalt essences to bind."
	darkMissing := "You have nothing suitable to bind."
	mult := func(pairs ...[2]int) [][2]int { return pairs }
	t.Altars = map[int]*AltarRow{
		altarAir:    {RuneID: rune("Air"), Level: 1, XP: 5, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{11, 2}, [2]int{22, 3}, [2]int{33, 4}, [2]int{44, 5}, [2]int{55, 6}, [2]int{66, 7}, [2]int{77, 8}, [2]int{88, 9}, [2]int{99, 10})},
		altarMind:   {RuneID: rune("Mind"), Level: 2, XP: 5.5, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{14, 2}, [2]int{28, 3}, [2]int{42, 4}, [2]int{56, 5}, [2]int{70, 6}, [2]int{84, 7}, [2]int{98, 8})},
		altarWater:  {RuneID: rune("Water"), Level: 5, XP: 6, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{19, 2}, [2]int{38, 3}, [2]int{57, 4}, [2]int{76, 5}, [2]int{95, 6})},
		altarEarth:  {RuneID: rune("Earth"), Level: 9, XP: 6.5, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{26, 2}, [2]int{52, 3}, [2]int{78, 4}, [2]int{104, 5})},
		altarFire:   {RuneID: rune("Fire"), Level: 14, XP: 7, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{35, 2}, [2]int{70, 3})},
		altarBody:   {RuneID: rune("Body"), Level: 20, XP: 7.5, EssenceIDs: anyEssence, Missing: anyMissing, Multiplier: mult([2]int{46, 2}, [2]int{92, 3})},
		altarCosmic: {RuneID: rune("Cosmic"), Level: 27, XP: 8, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true, Multiplier: mult([2]int{59, 2})},
		altarChaos:  {RuneID: rune("Chaos"), Level: 35, XP: 8.5, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true, Multiplier: mult([2]int{74, 2})},
		altarAstral: {RuneID: rune("Astral"), Level: 40, XP: 8.7, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true, Multiplier: mult([2]int{82, 2})},
		altarNature: {RuneID: rune("Nature"), Level: 44, XP: 9, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true, Multiplier: mult([2]int{91, 2})},
		altarLaw:    {RuneID: rune("Law"), Level: 54, XP: 9.5, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true, Multiplier: mult([2]int{95, 2})},
		altarDeath: {RuneID: rune("Death"), Level: 65, XP: 10, EssenceIDs: deathEssence, Missing: deathMissing, Mesbox: true,
			EssenceXP: map[int]float64{t.PureEssence: 10, t.DaeyaltEssence: 15}, Multiplier: mult([2]int{99, 2})},
		// Wiki: 95 Runecraft, 8 XP an essence, no multiples.
		altarWrath: {RuneID: rune("Wrath"), Level: 95, XP: 8, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true},
		// Wiki: 77 Runecraft, 23.8 XP and one blood rune a
		// fragment (Kourend's Blood Altar).
		bloodAltar: {RuneID: rune("Blood"), Level: 77, XP: 23.8, EssenceIDs: darkEssence, Missing: darkMissing, Mesbox: true},
		// The true Blood Altar binds pure essence (Wiki: 77
		// Runecraft, 10.5 XP an essence).
		altarBlood: {RuneID: rune("Blood"), Level: 77, XP: 10.5, EssenceIDs: pureOnly, Missing: pureMissing, Mesbox: true},
	}
	for id, row := range t.Altars {
		if row.RuneID <= 0 {
			return fmt.Errorf("runecrafting tables: altar %d has no rune id", id)
		}
		for _, eid := range row.EssenceIDs {
			if eid <= 0 {
				return fmt.Errorf("runecrafting tables: altar %d has no essence id", id)
			}
		}
	}
	tal := func(name, holdName, locate string, x, y, ruinX, ruinY int) *TalismanRow {
		return &TalismanRow{TalismanID: talisman(name), Name: name + " talisman", HoldName: holdName, RuneID: rune(name), X: x, Y: y, RuinX: ruinX, RuinY: ruinY, LocateMessage: locate}
	}
	t.Talismans = map[int]*TalismanRow{}
	for _, row := range []*TalismanRow{
		tal("Air", "", "", 2841, 4829, 2983, 3288),
		tal("Mind", "", "", 2793, 4828, 2980, 3511),
		tal("Water", "", "", 2720, 4831, 3182, 3162),
		tal("Earth", "", "", 2655, 4830, 3302, 3477),
		tal("Fire", "", "", 2576, 4846, 3310, 3252),
		tal("Body", "", "", 2522, 4833, 3050, 3442),
		tal("Cosmic", "", "", 2162, 4833, 2405, 4381),
		tal("Chaos", "", "", 2281, 4837, 3060, 3585),
		tal("Nature", "", "", 2400, 4835, 2865, 3022),
		tal("Law", "", "", 2464, 4818, 2858, 3378),
		tal("Death", "", "", 2208, 4830, 1863, 4639),
		// The ruins say "Blood Talisman" when it's held to
		// them; the altar's exit portal leads beside the
		// ruins under Mort'ton (3559, 9780).
		tal("Blood", "Blood Talisman", "The talisman doesn't seem to work. Maybe the ruins are deep underground.", 1722, 3826, 3559, 9780),
	} {
		if row.TalismanID <= 0 || row.RuneID <= 0 {
			return fmt.Errorf("runecrafting tables: talisman %q unresolved", row.Name)
		}
		t.Talismans[row.TalismanID] = row
	}
	t.ExitPortals = map[int]*TalismanRow{
		portalAir: t.Talismans[talisman("Air")], portalMind: t.Talismans[talisman("Mind")],
		portalWater: t.Talismans[talisman("Water")], portalEarth: t.Talismans[talisman("Earth")],
		portalFire: t.Talismans[talisman("Fire")], portalBody: t.Talismans[talisman("Body")],
		portalCosmic: t.Talismans[talisman("Cosmic")], portalLaw: t.Talismans[talisman("Law")],
		portalNature: t.Talismans[talisman("Nature")], portalChaos: t.Talismans[talisman("Chaos")],
		portalDeath: t.Talismans[talisman("Death")], portalBlood: t.Talismans[talisman("Blood")],
	}
	t.RiftRunes = map[int]int{
		riftAir: rune("Air"), riftMind: rune("Mind"), riftWater: rune("Water"),
		riftEarth: rune("Earth"), riftFire: rune("Fire"), riftBody: rune("Body"),
		riftCosmic: rune("Cosmic"), riftChaos: rune("Chaos"), riftNature: rune("Nature"),
		riftLaw: rune("Law"), riftDeath: rune("Death"),
		riftBlood: rune("Blood"), riftBlood2: rune("Blood"),
	}
	t.AbyssObstacles = map[int]*ObstacleRow{
		obstacleRock:     {ObjectID: obstacleRock, ObjectName: "Rock", Action: "Mine", Skill: game.SkillMining, HasSkill: true, Tool: "pickaxe", ToolMessage: "You need a pickaxe to mine through the rock.", Fail: "You fail to mine through the rock."},
		obstacleTendrils: {ObjectID: obstacleTendrils, ObjectName: "Tendrils", Action: "Chop", Skill: game.SkillWoodcutting, HasSkill: true, Tool: "axe", ToolMessage: "You need an axe to chop through the tendrils.", Fail: "You fail to chop through the tendrils."},
		obstacleBoil:     {ObjectID: obstacleBoil, ObjectName: "Boil", Action: "Burn-down", Skill: game.SkillFiremaking, HasSkill: true, Tool: "tinderbox", ToolMessage: "You need a tinderbox to burn through the boil.", Fail: "You fail to burn through the boil."},
		obstacleEyes:     {ObjectID: obstacleEyes, ObjectName: "Eyes", Action: "Distract", Skill: game.SkillThieving, HasSkill: true, Fail: "You fail to distract the eyes."},
		obstacleGap:      {ObjectID: obstacleGap, ObjectName: "Gap", Action: "Squeeze-through", Skill: game.SkillAgility, HasSkill: true, Fail: "You fail to squeeze through the gap."},
		obstaclePassage:  {ObjectID: obstaclePassage, ObjectName: "Passage", Action: "Go-through"},
	}
	return nil
}

// buildRuins resolves the transcribed ruins rows
// (tables_data.go) against the cache: each row's transform
// varbit and its destination, and the RUINS_BY_ID map over
// the base id and every transform id
// (Runecrafting.plugin.js:232-245).
func (t *Tables) buildRuins() error {
	t.RuinsByID = make(map[int]*RuinsRow)
	for _, row := range ruinsRows {
		def := t.defs.GetObject(row.RuinsID)
		if def == nil {
			return fmt.Errorf("runecrafting tables: ruins %d has no definition", row.RuinsID)
		}
		dest := [3]int{}
		if row.Destination != nil {
			copy(dest[:], row.Destination)
		} else if tal, ok := t.Talismans[row.TalismanID]; ok {
			dest = [3]int{tal.X, tal.Y, 0}
		} else {
			// Wrath: no TALISMANS row, so the destination
			// must come from the JSON (it does).
			return fmt.Errorf("runecrafting tables: ruins %q has no destination", row.Name)
		}
		r := &RuinsRow{
			Name: row.Name, RuinsID: row.RuinsID, TalismanID: row.TalismanID,
			TiaraID: row.TiaraID, Elemental: row.Elemental,
			Varbit: def.TransformVarbit, Destination: dest,
		}
		t.Ruins = append(t.Ruins, r)
		t.RuinsByID[row.RuinsID] = r
		for _, id := range def.Transforms {
			if id != -1 {
				t.RuinsByID[id] = r
			}
		}
	}
	// TIARAS_BY_TALISMAN (Runecrafting.plugin.js:246-250):
	// every ruins row, Wrath included (its runeId falls
	// back to the wrath rune, as TS's ?? does).
	t.TiarasByTalisman = make(map[int]*TiaraRow)
	for _, r := range t.Ruins {
		runeID := t.runeByName("Wrath rune")
		if tal, ok := t.Talismans[r.TalismanID]; ok {
			runeID = tal.RuneID
		}
		t.TiarasByTalisman[r.TalismanID] = &TiaraRow{TiaraID: r.TiaraID, RuneID: runeID, XP: tiaraXP[r.Name]}
	}
	return nil
}

// buildOurania resolves the transcribed Ourania roll table
// (tables_data.go) against the cache: each rune's item id
// by its ItemIdentifiers name.
func (t *Tables) buildOurania() error {
	our := &OuraniaTable{Rolls: ouraniaRolls, Levels: ouraniaLevels}
	for _, r := range ouraniaRunes {
		// The JSON names the ItemIdentifiers constant
		// ("AIR_RUNE"); the display name is its words
		// title-cased ("Air rune").
		words := strings.Fields(strings.ToLower(strings.ReplaceAll(r.Rune, "_", " ")))
		for i, w := range words {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
		id := t.itemsByName[strings.ToLower(strings.Join(words, " "))]
		if id <= 0 {
			return fmt.Errorf("runecrafting tables: ourania rune %q unresolved", r.Rune)
		}
		our.Runes = append(our.Runes, OuraniaRune{RuneID: id, XP: r.XP, ExtraChance: r.ExtraChance})
	}
	t.Ourania = our
	return nil
}

// runeMultiplier is runeMultiplier
// (Runecrafting.plugin.js:290-298): the runes one essence
// makes at the player's level — the last ladder rung whose
// required level the player meets, else 1.
func runeMultiplier(level int, row *AltarRow) int {
	amount := 1
	for _, pair := range row.Multiplier {
		if level >= pair[0] {
			amount = pair[1]
		}
	}
	return amount
}

// grantRunecraftXP grants fractional Runecraft XP as whole
// XP: the float accumulates across the whole grant and is
// truncated ONCE, with the Phase 53 +1e-6 epsilon against
// float64's 409.999...-style reads (firemaking.go:744-748).
// The fractional remainder is lost in Go (the SkillManager
// stores whole XP), where TS keeps it — the Herblore gap-38
// class, documented in PHASE59_PLAN.md §4.3.
func grantRunecraftXP(p *game.Player, xp float64) {
	if p == nil || xp <= 0 {
		return
	}
	p.Skills().AddExperiences(game.SkillRunecrafting, int(xp+1e-6))
}
