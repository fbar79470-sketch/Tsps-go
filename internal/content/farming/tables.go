package farming

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Farming is the Go port of the upstream Farming entry plugin
// (Farming.plugin.js, 13 lines, members: true) and its 16 unit
// files (5,489 lines): Core (9), Data (237), Model (268), Patches
// (1,419), Services (792), Spells (101), Geomancy (241), Tithe
// (242), Guild (512), Hespori (383), Rewards (261), SeedBox (164),
// Tools (170), Vault (528), Bologa (61), Redwood (58).
//
// Tables are transcribed into Go source with round-trip tests
// (the Phase 33 precedent) — farming-data.json,
// geomancy-panels.json and the crop ROWS of Data.Farming.js are
// NEVER copied into the repo as assets, and the generated JSON
// is never hand-modified (upstream AGENTS.md: fix the dumper
// and regenerate). Ids resolve from the rev-242 cache at load,
// never hardcoded.
//
// The farm state ("farming:state", TS's plain JS object) is a
// map[string]any, never a Go struct: the persist layer rejects
// structs (persist/attributes.go: validateAttributeValue) and
// decodes loaded saves as map[string]any with float64 numbers.
// Numbers are stored as int/int64 in memory and read back
// through the num helpers, which tolerate both shapes.

// ---------------------------------------------------------------------------
// Generated-data row types (tables_data.go is generated; these are the
// shapes its literals take).
// ---------------------------------------------------------------------------

// timingRow is one farming-data.json timing row: crop key, display
// name, patch type, cycle minutes, stage count, regrow minutes,
// lives.
type timingRow struct {
	Key     string
	Name    string
	Type    string
	Minutes int
	Stages  int
	Regrow  int
	Lives   int
}

// paymentRow is one gardener payment [item name, count] from a
// crop ROW (Data.Farming.js).
type paymentRow struct {
	Name  string
	Count int
}

// cropRow is one Data.Farming.js ROW: crop key, seed display name,
// produce display name, planting level, planting XP (tenths),
// harvest XP (tenths), health-check XP (tenths), gardener payment,
// seeds per plant. The destructuring defaults (Data.Farming.js:133)
// are check=0, payment=[], seedCount=1.
type cropRow struct {
	Key         string
	SeedName    string
	ProduceName string
	Level       int
	PlantXP     int
	HarvestXP   int
	CheckXP     int
	Payment     []paymentRow
	SeedCount   int
}

// patchRow is one farming-data.json patch: cache loc id, patch
// type, varbit, x, y, z, maxX, maxY.
type patchRow struct {
	ID     int
	Type   string
	Varbit int
	X      int
	Y      int
	Z      int
	MaxX   int
	MaxY   int
}

// stateTable is one farming-data.json state row: patch type, crop
// key (or WEEDS / SCARECROW / ANYHERB), state name, render values
// per stage; -1 is the JSON null (no render value for that stage).
type stateTable struct {
	Type   string
	Crop   string
	State  string
	Values []int
}

// sceneryRow is one farming-data.json Tithe scenery row: cache
// loc id, x, y, z, shape, face.
type sceneryRow struct {
	LocID int
	X     int
	Y     int
	Z     int
	Type  int
	Face  int
}

// geomancyPanel is one geomancy-panels.json panel: panel name and
// its patch origin tile.
type geomancyPanel struct {
	Name string
	X    int
	Y    int
	Z    int
}

// contractRow is one Guild CONTRACTS row: minimum level, reward
// tier, eligible crop keys.
type contractRow struct {
	Level int
	Count int
	Crops []string
}

// seedPackRow is one Guild seed-pack drop-table row: item display
// name, minimum count, maximum count, weight.
type seedPackRow struct {
	Name   string
	Min    int
	Max    int
	Weight int
}

// ---------------------------------------------------------------------------
// Resolved tables
// ---------------------------------------------------------------------------

// Crop is one resolved crop: the timing row joined to its ROW.
// XP is in tenths (TS stores fractional XP; the Go grant truncates
// to whole XP with the firemaking +1e-6 epsilon — see award in
// farming.go). Item ids are -1 when the name does not resolve
// (produce is -1 for the anima plants and Hespori, whose produce
// is "" in the ROWS).
type Crop struct {
	Key     string
	Name    string
	Type    string
	Minutes int
	Stages  int
	Regrow  int
	Lives   int
	// Seed is the seed (or seedling-source) item id; Produce the
	// harvested item id (-1 when the ROW has no produce).
	Seed    int
	Produce int
	// Sapling / Seedling / WateredSeedling are set for the tree
	// types (TREE, FRUIT_TREE, HARDWOOD_TREE, CALQUAT,
	// SPIRIT_TREE, CELASTRUS, REDWOOD, CRYSTAL_TREE); -1 else.
	Sapling         int
	Seedling        int
	WateredSeedling int
	Level           int
	PlantXP         int
	HarvestXP       int
	CheckXP         int
	// Payment is the gardener payment as [item id, count] pairs.
	Payment   [][2]int
	SeedCount int
}

// Patch is one resolved patch: the farming-data.json patch row.
// Key is the TS patchKey: "id:x:y:z" (Data.Farming.js).
type Patch struct {
	ID     int
	Type   string
	Varbit int
	X      int
	Y      int
	Z      int
	MaxX   int
	MaxY   int
}

// Key is the patch's state-map key (Data.Farming.js patchKey).
func (p *Patch) Key() string {
	return fmt.Sprintf("%d:%d:%d:%d", p.ID, p.X, p.Y, p.Z)
}

// Scenery is one resolved Tithe scenery row.
type Scenery struct {
	LocID int
	X     int
	Y     int
	Z     int
	Type  int
	Face  int
}

// Panel is one resolved Geomancy panel: the geomancy-panels.json
// row joined to its patch, its enum-1235 index and its
// farming_view:<name>_pic component id.
type Panel struct {
	Name    string
	Patch   *Patch
	Index   int
	Picture int
}

// TitheStock is one Tithe reward-shop stock row from
// omnishop_stock_data: the item id, the alternate (female outfit)
// item id, the points cost (cost column index 1), whether it is
// sold noted, and the transaction multiplier.
type TitheStock struct {
	Obj          int
	AlternateObj int
	Cost         int
	SoldNoted    int
	Multiplier   int
}

// SeedPack is one resolved seed-pack drop-table row.
type SeedPack struct {
	ItemID int
	Min    int
	Max    int
	Weight int
}

// Tables is the resolved Farming data: the transcribed tables
// joined to the rev-242 cache. A nil Tables degrades every
// handler to a no-op (NoCache mode), the same degradation as
// the rest of the server.
type Tables struct {
	Crops            map[string]*Crop
	Seeds            map[int]*Crop
	WateredSeedlings map[int]*Crop
	Patches          []*Patch
	PatchByKey       map[string]*Patch
	// States is type -> crop key -> state name -> render values.
	States map[string]map[string]map[string][]int
	// Scenery is the Tithe scenery (loc 27383 rows).
	Scenery []Scenery
	Panels  []Panel
	// BelladonnaHandwear is the resolved protective-handwear
	// item ids (BELLADONNA_HANDWEAR_NAMES, hands slot only).
	BelladonnaHandwear map[int]bool
	Contracts          [][]contractRow
	SeedPackLow        []SeedPack
	SeedPackMedium     []SeedPack
	SeedPackHigh       []SeedPack
	SeedPackHerbs      []SeedPack
	// TitheShop is stock-row name -> stock (tithe_shop_* rows).
	TitheShop map[string]TitheStock
	// defs is the cache the tables resolved from (kept for
	// display-name lookups); nil in NoCache mode.
	defs *cache.CacheDefinitions
	// itemsByName is the display-name index: first non-note,
	// non-placeholder match scanning id order
	// (Data.Farming.js initializeFarmingData).
	itemsByName map[string]int
	// ids holds the resolved gameval ids.
	ids ids
}

// ids is the resolved gameval surface: every name the port
// looks up by name instead of hardcoding an id.
type ids struct {
	// Sequences (numeric ids from the probe; names resolve here).
	seq map[string]int
	// NPC ids by gameval name.
	npc map[string]int
	// Loc ids by gameval name.
	loc map[string]int
	// Interfaces by name.
	iface map[string]int
	// Components by "group:child" name.
	component map[string]int
	// Varbits / varps by name.
	varbit map[string]int
	varp   map[string]int
	// Inventories by name.
	inventory map[string]int
	// Db rows by name, and the omnishop_stock_data table + columns.
	dbRow    map[string]int
	dbTable  int
	dbColumn map[string]int
	// Spells by lowercase name: widget id + item id.
	spell map[string]cache.SpellRef
	// Watering-can enum 136 values (enum key -> item id).
	wateringCans []int
	// Item params: god-affiliation params 40/41/42, seed-vault
	// category param 709, contract-type param 895.
}

// ItemID resolves a display name to its item id, or -1 when the
// name does not resolve (Data.Farming.js itemId throws in TS;
// Go returns -1 and the caller treats the item as absent).
func (t *Tables) ItemID(name string) int {
	if t == nil || name == "" {
		return -1
	}
	if id, ok := t.itemsByName[strings.ToLower(name)]; ok {
		return id
	}
	return -1
}

// SeqID resolves a sequence gameval name, or -1.
func (t *Tables) SeqID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.seq[name]; ok {
		return id
	}
	return -1
}

// NpcID resolves an NPC gameval name, or -1.
func (t *Tables) NpcID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.npc[name]; ok {
		return id
	}
	return -1
}

// LocID resolves a loc gameval name, or -1.
func (t *Tables) LocID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.loc[name]; ok {
		return id
	}
	return -1
}

// InterfaceID resolves an interface name, or -1.
func (t *Tables) InterfaceID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.iface[name]; ok {
		return id
	}
	return -1
}

// ComponentID resolves a "group:child" component name, or -1.
func (t *Tables) ComponentID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.component[name]; ok {
		return id
	}
	return -1
}

// ObjID resolves an object name to its cache id, or -1.
func (t *Tables) ObjID(name string) int {
	if t == nil || t.defs == nil {
		return -1
	}
	if id, ok, _ := t.defs.GetObjId(name); ok {
		return id
	}
	return -1
}

// VarbitID resolves a varbit name, or -1.
func (t *Tables) VarbitID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.varbit[name]; ok {
		return id
	}
	return -1
}

// VarpID resolves a varp name, or -1.
func (t *Tables) VarpID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.varp[name]; ok {
		return id
	}
	return -1
}

// InventoryID resolves an inventory name, or -1.
func (t *Tables) InventoryID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.inventory[name]; ok {
		return id
	}
	return -1
}

// DbRowID resolves a db row name, or -1.
func (t *Tables) DbRowID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.ids.dbRow[name]; ok {
		return id
	}
	return -1
}

// SpellRef resolves a lowercase spell name, or false.
func (t *Tables) SpellRef(name string) (cache.SpellRef, bool) {
	if t == nil {
		return cache.SpellRef{}, false
	}
	ref, ok := t.ids.spell[strings.ToLower(name)]
	return ref, ok
}

// CropBySeed returns the crop planted by a seed/sapling id.
// The Seeds map holds saplings (tree crops) and seeds
// (other crops); tree SEEDS are not in it (they plant only
// via a pot), so a miss falls back to scanning crops by
// their Seed field — the TS pot lookup, which finds a crop
// by c.seed directly (Services 291).
func (t *Tables) CropBySeed(id int) *Crop {
	if t == nil {
		return nil
	}
	if crop := t.Seeds[id]; crop != nil {
		return crop
	}
	for _, crop := range t.Crops {
		if crop != nil && crop.Seed == id {
			return crop
		}
	}
	return nil
}

// CropBySeedling returns the crop whose seedling is id, or
// nil.
func (t *Tables) CropBySeedling(id int) *Crop {
	if t == nil {
		return nil
	}
	for _, crop := range t.Crops {
		if crop != nil && crop.Seedling == id {
			return crop
		}
	}
	return nil
}

// CropByWateredSeedling returns the crop whose watered
// seedling is id, or nil.
func (t *Tables) CropByWateredSeedling(id int) *Crop {
	if t == nil {
		return nil
	}
	for _, crop := range t.Crops {
		if crop != nil && crop.WateredSeedling == id {
			return crop
		}
	}
	return nil
}

// CropByProduce returns the crop whose produce is id, or
// whose grimy herb matches id's name (Services binAction:
// a herb is compostable by its produce id or by its grimy
// name).
func (t *Tables) CropByProduce(id int) *Crop {
	if t == nil {
		return nil
	}
	for _, crop := range t.Crops {
		if crop == nil {
			continue
		}
		if crop.Produce == id {
			return crop
		}
		if crop.Type == "HERB" {
			if name := cacheItemName(t, crop.Produce); strings.HasPrefix(name, "Grimy ") && cacheItemName(t, id) == strings.TrimPrefix(name, "Grimy ") {
				return crop
			}
		}
	}
	return nil
}

// PatchAt returns the patch covering a loc id at a location, or
// nil (Patches.Farming.js findPatch: the patch whose id matches
// and whose footprint contains the tile, plus the Redwood
// transform-varbit fallback).
func (t *Tables) PatchAt(locID int, loc game.Location) *Patch {
	if t == nil {
		return nil
	}
	for _, p := range t.Patches {
		if p.ID == locID && p.Z == loc.Z && loc.X >= p.X && loc.X <= p.MaxX && loc.Y >= p.Y && loc.Y <= p.MaxY {
			return p
		}
	}
	return nil
}

// PatchByVarbit returns the patch with a varbit, or nil.
func (t *Tables) PatchByVarbit(varbit int) *Patch {
	if t == nil {
		return nil
	}
	for _, p := range t.Patches {
		if p.Varbit == varbit {
			return p
		}
	}
	return nil
}

// StateValues returns a patch type's render values for a crop
// key and state name, or nil.
func (t *Tables) StateValues(patchType, cropKey, state string) []int {
	if t == nil {
		return nil
	}
	if byType, ok := t.States[patchType]; ok {
		if byCrop, ok := byType[cropKey]; ok {
			return byCrop[state]
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// LoadFromCache
// ---------------------------------------------------------------------------

// LoadFromCache resolves the Farming tables from the rev-242 cache
// (Data.Farming.js initializeFarmingData). Ids are resolved by name
// everywhere the cache names them; where the probe found the TS
// gameval name absent, the probe-resolved id is used with its
// name recorded here (see PHASE57_PLAN.md §1.7 for the full
// probe record). A nil cache returns an empty Tables (NoCache
// mode): every handler degrades to a no-op.
func LoadFromCache(defs *cache.CacheDefinitions) *Tables {
	t := &Tables{
		Crops:              make(map[string]*Crop),
		Seeds:              make(map[int]*Crop),
		WateredSeedlings:   make(map[int]*Crop),
		PatchByKey:         make(map[string]*Patch),
		States:             make(map[string]map[string]map[string][]int),
		BelladonnaHandwear: make(map[int]bool),
		TitheShop:          make(map[string]TitheStock),
		itemsByName:        make(map[string]int),
		defs:               defs,
	}
	if defs == nil {
		return t
	}
	t.ids = ids{
		seq:       make(map[string]int),
		npc:       make(map[string]int),
		loc:       make(map[string]int),
		iface:     make(map[string]int),
		component: make(map[string]int),
		varbit:    make(map[string]int),
		varp:      make(map[string]int),
		inventory: make(map[string]int),
		dbRow:     make(map[string]int),
		dbColumn:  make(map[string]int),
		spell:     make(map[string]cache.SpellRef),
	}
	buildItemIndex(defs, t)
	resolveGamevals(defs, t)
	buildCrops(defs, t)
	buildPatches(t)
	buildStates(t)
	buildScenery(t)
	buildPanels(t)
	buildHandwear(t)
	buildContracts(t)
	buildSeedPacks(t)
	buildTitheShop(defs, t)
	return t
}

// buildItemIndex indexes display names to item ids: the first
// non-note, non-placeholder match scanning id order
// (Data.Farming.js initializeFarmingData: only the note and
// placeholder TEMPLATES are skipped — an item with a noted
// form still indexes under its own name).
func buildItemIndex(defs *cache.CacheDefinitions, t *Tables) {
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
}

// resolveGamevals resolves every named gameval the port needs.
// The names below are the real rev-242 cache names, verified by
// the Phase 57 probe (cmd/server/probe57_test.go, 265 OK / 27
// MISS; the misses are the TS *Identifiers.ts names that do not
// exist in rev 242, resolved by numeric id in resolveNumericIds
// instead — see PHASE57_PLAN.md §1.7).
func resolveGamevals(defs *cache.CacheDefinitions, t *Tables) {
	// Sequences: all 14 named seqs resolve.
	for _, name := range []string{
		"farming_raking", "farming_seed_dibbing",
		"farming_seed_dibbing_nodib", "human_dig",
		"farming_trowel_shortdig", "farming_watering",
		"picking_low", "picking_high", "farming_pick_mushroom",
		"farming_pour_water", "farming_plant_cure",
		"pruning_mid_high", "human_pickuptable", "human_push",
	} {
		if id, ok, _ := defs.GetSeqId(name); ok {
			t.ids.seq[name] = id
		}
	}
	// NPCs by cache name.
	for _, name := range []string{
		"brut_otto", "hosidius_evilgrapegirl",
		"fossil_mermaid_fishing",
		"farming_gardener_farmguild_redwood",
		"farming_guild_master_1op",
		"farming_guild_hespori_farmer", "hosidius_tithe_farmer",
		"hespori", "hespori_healer_active",
		"hespori_healer_inactive", "tobquest_hespori",
		"tobquest_hespori_healer_active",
		"tobquest_hespori_healer_inactive",
	} {
		if id, ok, _ := defs.GetNpcId(name); ok {
			t.ids.npc[name] = id
		}
	}
	// Locs by cache name.
	for _, name := range []string{
		"farming_redwood_tree_patch_1_2",
		"farming_redwood_tree_patch_1_4",
		"farming_redwood_tree_patch_1_6",
		"farming_redwood_tree_patch_1_8",
		"kebos_farming_guild_door_left_closed",
		"kebos_farming_guild_door_right_closed",
		"hosidius_tithe_empty", "hosidius_tithe_a_1_dry",
		"hosidius_tithe_b_1_dry", "hosidius_tithe_c_1_dry",
		"tithe_plant_seed_table", "tithe_sack_of_fruit_empty",
		"tithe_sack_of_fruit", "hosidius_tithe_farm_door",
		"brew_water_pump_fire", "brew_water_pump_damaged",
		"kebos_farming_guild_seed_vault",
		"hespori_patch", "hespori_patch_seed",
		"hespori_patch_weeded", "hespori_patch_weeds_1",
		"hespori_patch_weeds_2", "hespori_patch_weeds_3",
		"hespori_plant_1", "hespori_plant_2",
		"hespori_plant_dead", "hespori_plant_fullygrown",
		"kebos_farming_guild_hespori_entrance",
		"kebos_farming_guild_hespori_grown",
		"kebos_farming_guild_hespori_indicator",
		"kebos_farming_guild_hespori_notgrown",
	} {
		if id, ok, _ := defs.GetLocId(name); ok {
			t.ids.loc[name] = id
		}
	}
	// Interfaces by name.
	for _, name := range []string{
		"farming_view", "farming_tools", "farming_tools_side",
		"hosidius_seedbox", "hosidius_strip_farming",
		"omnishop_main", "seed_vault", "seed_vault_deposit",
		"bank_side_locks", "toplevel_osrs_stretch",
	} {
		if id, ok, _ := defs.GetInterfaceId(name); ok {
			t.ids.iface[name] = id
		}
	}
	// Components by "group:child" name.
	for _, name := range []string{
		"farming_view:tabs", "farming_view:allotment_1_back",
		"farming_view:allotment_1_pic", "farming_view:herb_1_back",
		"farming_view:redwood_pic", "farming_view:compost_guild_back",
		"farming_tools:quantity_1", "farming_tools:quantity_5",
		"farming_tools:quantity_all", "farming_tools:quantity_x",
		"farming_tools:deposit_all", "farming_tools:rake",
		"farming_tools:dibber", "farming_tools:spade",
		"farming_tools:secateurs", "farming_tools:wateringcan",
		"farming_tools:trowel", "farming_tools:plantcure",
		"farming_tools:bottomless_bucket", "farming_tools:bucket",
		"farming_tools:compost", "farming_tools:supercompost",
		"farming_tools:ultracompost", "farming_tools_side:rake",
		"hosidius_seedbox:seed_layer",
		"hosidius_seedbox:close_button",
		"toplevel_osrs_stretch:sidemodal",
		"toplevel_osrs_stretch:overlay_hud",
		"seed_vault:obj_list", "seed_vault:text_list",
		"seed_vault:category_list", "seed_vault:deposit_all",
		"seed_vault:lock_menu", "seed_vault:x1", "seed_vault:x5",
		"seed_vault:x10", "seed_vault:xall", "seed_vault:xx",
		"seed_vault:search", "seed_vault:popup",
		"seed_vault_deposit:inv", "bank_side_locks:slots",
		"bank_side_locks:ignorelocks",
		"bank_side_locks:extraoptions", "bank_side_locks:done",
	} {
		if id, ok, _ := defs.GetComponentId(name); ok {
			t.ids.component[name] = id
		}
	}
	// Varbits by name. (farming_tools_bottomless_bucket and
	// farming_tools_bucket do not exist — TS never uses them;
	// see PHASE57_PLAN.md §1.7.)
	for _, name := range []string{
		"farming_view_tab", "farming_blockweeds",
		"hosidius_tithe_rewardpoints", "busy",
		"farmguild_contract_type", "farmguild_contract_complete",
		"bank_side_slot_overview", "bank_side_slot_ignoreinvlocks",
		"bank_side_slot_showop", "emptyondeath_herbsack",
		"emptyondeath_seedbox", "farming_tools_rake",
		"farming_tools_extrarakes", "farming_tools_dibber",
		"farming_tools_extradibbers", "farming_tools_spade",
		"farming_tools_extraspades", "farming_tools_secateurs",
		"farming_tools_extrasecateurs",
		"farming_tools_fairysecateurs", "farming_tools_wateringcan",
		"farming_tools_trowel", "farming_tools_extratrowels",
		"farming_tools_plantcure",
		"farming_tools_bottomless_bucket_type",
		"farming_tools_bottomless_bucket_quantity",
		"farming_tools_buckets", "farming_tools_extrabuckets",
		"farming_tools_extra2buckets", "farming_tools_compost",
		"farming_tools_extracompost", "farming_tools_supercompost",
		"farming_tools_extrasupercompost",
		"farming_tools_ultracompost",
		"farming_tools_selectedquantity", "seed_vault_category",
		"seed_vault_fave1", "seed_vault_fave2", "seed_vault_fave3",
		"seed_vault_fave4", "seed_vault_fave5", "seed_vault_fave6",
		"seed_vault_fave7", "seed_vault_fave8",
	} {
		if id, ok, _ := defs.GetVarbitId(name); ok {
			t.ids.varbit[name] = id
		}
	}
	// Varps by name.
	for _, name := range []string{
		"seed_vault_selected_qty", "seed_vault_requested_qty",
	} {
		if id, ok, _ := defs.GetVarpId(name); ok {
			t.ids.varp[name] = id
		}
	}
	// Db rows: the Tithe currency row + all 15 tithe_shop_* rows.
	for _, name := range []string{
		"omnishop_currency_tithe_points", "tithe_shop_data",
		"tithe_shop_farmers_hat", "tithe_shop_farmers_torso",
		"tithe_shop_farmers_legs", "tithe_shop_farmers_feet",
		"tithe_shop_compost", "tithe_shop_supercompost",
		"tithe_shop_grape_seed", "tithe_shop_grape_blessing",
		"tithe_shop_herb_box", "tithe_shop_seed_pack",
		"tithe_shop_seed_box", "tithe_shop_herb_sack",
		"tithe_shop_watering_can",
		"tithe_shop_watering_can_recharge", "tithe_shop_autoweed",
		"tithe_shop_autoweed_toggle",
	} {
		if id, ok, _ := defs.GetDbRowId(name); ok {
			t.ids.dbRow[name] = id
		}
	}
	if id, ok, _ := defs.GetDbTableId("omnishop_stock_data"); ok {
		t.ids.dbTable = id
		for _, col := range []string{
			"omnishop_stock_obj", "omnishop_stock_alternateobj",
			"omnishop_stock_cost", "omnishop_stock_sold_noted",
			"omnishop_stock_transaction_multiplier",
		} {
			if c, ok, _ := defs.GetDbColumn(id, col); ok {
				t.ids.dbColumn[col] = c
			}
		}
	}
	// Inventories by name.
	for _, name := range []string{"seed_box", "seed_vault"} {
		if id, ok, _ := defs.GetInventoryId(name); ok {
			t.ids.inventory[name] = id
		}
	}
	// Spells by name (lowercase).
	for _, name := range []string{
		"cure plant", "fertile soil", "resurrect crops", "geomancy",
	} {
		if ref, ok := defs.GetSpellByName(name); ok {
			t.ids.spell[name] = ref
		}
	}
	// Watering-can enum 136 values (enum key -> item id).
	if vals, err := defs.GetEnumValues(136); err == nil {
		for _, v := range vals {
			if id, ok := v.(int); ok {
				t.ids.wateringCans = append(t.ids.wateringCans, id)
			}
		}
	}
	resolveNumericIds(defs, t)
}

// resolveNumericIds pins the ids whose TS *Identifiers.ts names
// do not exist in the rev-242 cache, by the numeric id the probe
// verified (PHASE57_PLAN.md §1.7). These are the cache's own ids
// for the same entities, reached under their real rev-242 names.
func resolveNumericIds(defs *cache.CacheDefinitions, t *Tables) {
	// NPCs: TS name -> real rev-242 cache name.
	npcNames := map[string]string{
		"otto_godblessed":  "brut_otto",
		"bologa":           "hosidius_evilgrapegirl",
		"ceto":             "fossil_mermaid_fishing",
		"alexandra":        "farming_gardener_farmguild_redwood",
		"guildmaster_jane": "farming_guild_master_1op",
		"arno":             "farming_guild_hespori_farmer",
		"farmer_gricoller": "hosidius_tithe_farmer",
		"hespori_2":        "tobquest_hespori",
		"flower":           "hespori_healer_active",
		"flower_2":         "tobquest_hespori_healer_active",
	}
	for tsName, cacheName := range npcNames {
		if id, ok, _ := defs.GetNpcId(cacheName); ok {
			t.ids.npc[tsName] = id
		}
	}
	// Locs: TS name -> real rev-242 cache name.
	locNames := map[string]string{
		"golovanova_seedling":          "hosidius_tithe_a_1_dry",
		"bologano_seedling":            "hosidius_tithe_b_1_dry",
		"logavano_seedling":            "hosidius_tithe_c_1_dry",
		"blighted_golovanova_seedling": "hosidius_tithe_a_1_dead",
		"tithe_patch":                  "hosidius_tithe_empty",
		"farm_door":                    "hosidius_tithe_farm_door",
		"seed_table":                   "tithe_plant_seed_table",
		"sack_16":                      "tithe_sack_of_fruit_empty",
		"sack_17":                      "tithe_sack_of_fruit",
		"water_pump_2":                 "brew_water_pump_fire",
		"water_pump_3":                 "brew_water_pump_damaged",
		"door_578":                     "kebos_farming_guild_door_left_closed",
		"door_579":                     "kebos_farming_guild_door_right_closed",
		// No compost_bin entry: bins are patches of type COMPOST
		// (Patches.Farming.js:895 routes them to Services.binAction).
		"seed_vault": "kebos_farming_guild_seed_vault",
	}
	for tsName, cacheName := range locNames {
		if id, ok, _ := defs.GetLocId(cacheName); ok {
			t.ids.loc[tsName] = id
		}
	}
}

// ---------------------------------------------------------------------------
// Table builders (transcribed rows joined to the cache)
// ---------------------------------------------------------------------------

// treeTypes are the types whose seed is a sapling
// (Data.Farming.js initializeFarmingData).
var treeTypes = map[string]bool{
	"TREE": true, "FRUIT_TREE": true, "HARDWOOD_TREE": true,
	"CALQUAT": true, "SPIRIT_TREE": true, "CELASTRUS": true,
	"REDWOOD": true, "CRYSTAL_TREE": true,
}

// buildCrops joins timingRows to cropRows and resolves item ids
// (Data.Farming.js initializeFarmingData). The sapling/seedling
// prefix is "Spirit" for SPIRIT_TREE, "Crystal" for CRYSTAL_TREE,
// else the timing display name.
func buildCrops(defs *cache.CacheDefinitions, t *Tables) {
	timing := make(map[string]timingRow, len(timingRows))
	for _, row := range timingRows {
		timing[row.Key] = row
	}
	for _, row := range cropRows {
		tm, ok := timing[row.Key]
		if !ok {
			continue
		}
		crop := &Crop{
			Key: row.Key, Name: tm.Name, Type: tm.Type,
			Minutes: tm.Minutes, Stages: tm.Stages,
			Regrow: tm.Regrow, Lives: tm.Lives,
			Seed:    t.ItemID(row.SeedName),
			Produce: t.ItemID(row.ProduceName),
			Sapling: -1, Seedling: -1, WateredSeedling: -1,
			Level: row.Level, PlantXP: row.PlantXP,
			HarvestXP: row.HarvestXP, CheckXP: row.CheckXP,
			SeedCount: row.SeedCount,
		}
		for _, pay := range row.Payment {
			crop.Payment = append(crop.Payment, [2]int{t.ItemID(pay.Name), pay.Count})
		}
		if treeTypes[crop.Type] {
			prefix := tm.Name
			switch row.Key {
			case "SPIRIT_TREE":
				prefix = "Spirit"
			case "CRYSTAL_TREE":
				prefix = "Crystal"
			}
			crop.Sapling = t.ItemID(prefix + " sapling")
			crop.Seedling = t.ItemID(prefix + " seedling")
			crop.WateredSeedling = t.ItemID(prefix + " seedling (w)")
			t.Seeds[crop.Sapling] = crop
			t.WateredSeedlings[crop.WateredSeedling] = crop
		} else {
			t.Seeds[crop.Seed] = crop
		}
		t.Crops[row.Key] = crop
	}
}

// buildPatches resolves the farming-data.json patches.
func buildPatches(t *Tables) {
	for _, row := range patchRows {
		p := &Patch{
			ID: row.ID, Type: row.Type, Varbit: row.Varbit,
			X: row.X, Y: row.Y, Z: row.Z, MaxX: row.MaxX, MaxY: row.MaxY,
		}
		t.Patches = append(t.Patches, p)
		t.PatchByKey[p.Key()] = p
	}
}

// buildStates builds the states[type][crop][status] varbit-value
// table from the farming-data.json state rows.
func buildStates(t *Tables) {
	for _, row := range stateTables {
		byType, ok := t.States[row.Type]
		if !ok {
			byType = make(map[string]map[string][]int)
			t.States[row.Type] = byType
		}
		byCrop, ok := byType[row.Crop]
		if !ok {
			byCrop = make(map[string][]int)
			byType[row.Crop] = byCrop
		}
		byCrop[row.State] = append([]int(nil), row.Values...)
	}
}

// buildScenery resolves the Tithe scenery rows.
func buildScenery(t *Tables) {
	for _, row := range sceneryRows {
		t.Scenery = append(t.Scenery, Scenery{
			LocID: row.LocID, X: row.X, Y: row.Y, Z: row.Z,
			Type: row.Type, Face: row.Face,
		})
	}
}

// buildPanels joins the geomancy-panels.json rows to their patch
// (by origin tile), their enum-1235 index and their
// farming_view:<name>_pic component id (Geomancy layout):
// the index is the enum KEY for the panel's _back component
// uid — the enum keys are sparse (0..187 for 107 panels), so
// the row position is not the index. Both component ids
// resolve directly from the cache: the pre-resolved component
// map holds only a few farming_view entries.
func buildPanels(t *Tables) {
	byBack := map[int]int{}
	if t.defs != nil {
		if rows, err := t.defs.GetEnumValues(geomancyPanelEnum); err == nil {
			for key, value := range rows {
				byBack[numInt(value)] = key
			}
		}
	}
	patchByTile := make(map[string]*Patch)
	for _, p := range t.Patches {
		patchByTile[fmt.Sprintf("%d:%d:%d", p.X, p.Y, p.Z)] = p
	}
	for _, row := range geomancyPanels {
		back, pic := -1, -1
		if t.defs != nil {
			if id, ok, _ := t.defs.GetComponentId("farming_view:" + row.Name + "_back"); ok {
				back = id
			}
			if id, ok, _ := t.defs.GetComponentId("farming_view:" + row.Name + "_pic"); ok {
				pic = id
			}
		}
		index, ok := byBack[back]
		if !ok {
			index = -1
		}
		panel := Panel{
			Name:    row.Name,
			Patch:   patchByTile[fmt.Sprintf("%d:%d:%d", row.X, row.Y, row.Z)],
			Index:   index,
			Picture: pic,
		}
		t.Panels = append(t.Panels, panel)
	}
}

// buildHandwear resolves the belladonna protective-handwear item
// ids (hands slot only, Data.Farming.js initializeFarmingData).
func buildHandwear(t *Tables) {
	for _, name := range belladonnaHandwearNames {
		if id := t.ItemID(name); id >= 0 {
			t.BelladonnaHandwear[id] = true
		}
	}
}

// buildContracts copies the Guild CONTRACTS tiers.
func buildContracts(t *Tables) {
	t.Contracts = contractTiers
}

// buildSeedPacks resolves the Guild seed-pack drop-table rows.
func buildSeedPacks(t *Tables) {
	resolve := func(rows []seedPackRow) []SeedPack {
		out := make([]SeedPack, 0, len(rows))
		for _, row := range rows {
			out = append(out, SeedPack{
				ItemID: t.ItemID(row.Name),
				Min:    row.Min, Max: row.Max, Weight: row.Weight,
			})
		}
		return out
	}
	t.SeedPackLow = resolve(seedPackLow)
	t.SeedPackMedium = resolve(seedPackMedium)
	t.SeedPackHigh = resolve(seedPackHigh)
	t.SeedPackHerbs = resolve(seedPackHerbs)
}

// buildTitheShop resolves the Tithe reward-shop stock rows from
// the omnishop_stock_data db table (Rewards.Farming.js
// stockRow/stockInt): each tithe_shop_* db row IS the stock row;
// the cost column is [currency-row, cost], so costs[1] is the
// points price (outfitRefund reads the same column).
func buildTitheShop(defs *cache.CacheDefinitions, t *Tables) {
	if t.ids.dbTable == 0 {
		return
	}
	objCol, okObj := t.ids.dbColumn["omnishop_stock_obj"]
	altCol, okAlt := t.ids.dbColumn["omnishop_stock_alternateobj"]
	costCol, okCost := t.ids.dbColumn["omnishop_stock_cost"]
	notedCol, okNoted := t.ids.dbColumn["omnishop_stock_sold_noted"]
	multCol, okMult := t.ids.dbColumn["omnishop_stock_transaction_multiplier"]
	if !okObj || !okAlt || !okCost || !okNoted || !okMult {
		return
	}
	for name, dbRowID := range t.ids.dbRow {
		if !strings.HasPrefix(name, "tithe_shop_") {
			continue
		}
		row, err := defs.GetDbRow(dbRowID)
		if err != nil || row == nil {
			continue
		}
		stock := TitheStock{
			Obj:          row.Int(objCol, -1),
			AlternateObj: row.Int(altCol, -1),
			SoldNoted:    row.Int(notedCol, 0),
			Multiplier:   row.Int(multCol, 1),
		}
		if costs := row.Column(costCol); len(costs) > 1 {
			if n, ok := dbNumber(costs[1]); ok {
				stock.Cost = n
			}
		}
		t.TitheShop[name] = stock
	}
}

// dbNumber converts a db column value to an int.
func dbNumber(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Hand-transcribed constants (Data.Farming.js:161-236)
// ---------------------------------------------------------------------------

// WATERABLE patch types (Data.Farming.js WATERABLE).
var waterableTypes = map[string]bool{
	"ALLOTMENT": true, "FLOWER": true, "HOPS": true,
}

// COMPOSTABLE_YIELD patch types: compost boosts yield
// (Data.Farming.js COMPOSTABLE_YIELD).
var compostableYieldTypes = map[string]bool{
	"ALLOTMENT": true, "HOPS": true, "HERB": true,
	"SEAWEED": true, "CELASTRUS": true,
}

// WOOD_TREES patch types (Data.Farming.js WOOD_TREES).
var woodTreeTypes = map[string]bool{
	"TREE": true, "HARDWOOD_TREE": true, "REDWOOD": true,
}

// Disease numerators per crop key/type (FORMULAS.disease.perCrop;
// the numerator includes the roll of zero — herbs are 27/128).
// Unpublished crops use 16 (FORMULAS.disease.unpublished).
var diseaseNumerators = map[string]int{
	"HERB": 27, "FRUIT_TREE": 18, "MAPLE": 13, "MAGIC": 9, "CORAL": 8,
}

const (
	diseaseUnpublishedNumerator = 16
	diseaseDenominator          = 128
	// Compost multipliers: none / compost / super / ultra
	// (FORMULAS.disease.compostMultipliers, rounded down to 1/128).
	// Iasor reduces the chance to 20%; watering halves it.
	iasorMultiplier   = 0.2
	wateredMultiplier = 0.5
)

// diseaseNumerator returns the published per-cycle disease
// numerator for a crop, or the explicit unpublished estimate
// (Data.Farming.js diseaseNumerator).
func diseaseNumerator(crop *Crop) int {
	if crop == nil {
		return diseaseUnpublishedNumerator
	}
	if n, ok := diseaseNumerators[crop.Key]; ok {
		return n
	}
	if n, ok := diseaseNumerators[crop.Type]; ok {
		return n
	}
	return diseaseUnpublishedNumerator
}

const (
	yieldDenominator         = 256
	secateursYieldBonus      = 0.10
	farmingCapeYieldBonus    = 0.05
	attasYieldBonus          = 0.05
	kronosStageSkipChance    = 0.1
	kronosMaxStageSkips      = 12
	barbarianPlantFailChance = 0.5
	pruneFailureChance       = 0.25
	amuletOfBountySaveChance = 0.25
	belladonnaBase           = 6
	belladonnaLevelStep      = 8
	growthTickMinutes        = 5
)

// stageMinutes returns how long the current growth stage lasts:
// a yew's first stage is 5 minutes, every later stage uses the
// crop's normal cycle (Data.Farming.js stageMinutes).
func stageMinutes(crop *Crop, stage int) int {
	if crop == nil {
		return growthTickMinutes
	}
	if stage == 0 && crop.Key == "YEW" {
		return 5
	}
	return crop.Minutes
}

// diseasedMinutes returns the next-slowest growth cycle for a
// diseased crop (Data.Farming.js diseasedMinutes).
func diseasedMinutes(crop *Crop) int {
	if crop == nil {
		return growthTickMinutes
	}
	for _, minutes := range []int{5, 10, 20, 40, 80, 160, 320, 640} {
		if minutes > crop.Minutes {
			return minutes
		}
	}
	return crop.Minutes
}

// petRates is the Tangleroot base denominators, before level
// adjustment (Data.Farming.js PET_RATES).
var petRates = map[string]int{
	"HERB": 98364, "CORAL": 98364, "FLOWER": 281040,
	"ALLOTMENT": 281040, "FRUIT_TREE": 9000, "HARDWOOD_TREE": 5000,
	"SWEETCORN": 224832, "STRAWBERRY": 187360,
	"WATERMELON": 160594, "SNAPE_GRASS": 173977,
	"BARLEY": 112416, "HAMMERSTONE": 112416, "ASGARNIAN": 89933,
	"JUTE": 89933, "YANILLIAN": 74944, "FLAX": 89933,
	"KRANDORIAN": 64238, "WILDBLOOD": 56208, "HEMP": 56208,
	"COTTON": 56208, "REDBERRIES": 44966, "CADAVABERRIES": 37472,
	"DWELLBERRIES": 32119, "JANGERBERRIES": 28104,
	"WHITEBERRIES": 28104, "POISON_IVY": 28104,
	"OAK": 22483, "WILLOW": 16059, "MAPLE": 14052, "YEW": 11242,
	"MAGIC": 9368, "SEAWEED": 7500, "MUSHROOM": 7500,
	"BELLADONNA": 8000, "CACTUS": 7000, "POTATO_CACTUS": 160594,
	"GRAPE": 385426, "CALQUAT": 6000, "SPIRIT_TREE": 5000,
	"REDWOOD": 5000, "CELASTRUS": 9000, "CRYSTAL_TREE": 9000,
	"HESPORI": 7000,
}

// petRate returns the Tangleroot base denominator for a crop
// (Data.Farming.js petRate).
func petRate(crop *Crop) int {
	if crop == nil {
		return 0
	}
	if rate, ok := petRates[crop.Key]; ok {
		return rate
	}
	return petRates[crop.Type]
}
