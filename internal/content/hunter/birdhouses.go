package hunter

import (
	"reflect"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Birdhouses.Hunter.js — the 9 birdhouse tiers (craft, build,
// seed, 50-min wall-clock growth, empty/reset, nest/ring/egg/
// clue rewards). Citations are line numbers in
// Birdhouses.Hunter.js.
//
// This file also holds the Worker D shared helpers: the local
// TS-key -> rev-242-gameval alias maps (Worker A generated
// aliases.go from the keys the tables use; these keys are only
// used by this slice, so the maps live here instead of
// touching aliases.go), the varp/graphic/varbit getters, the
// attribute helpers, and the agent:advance-time payload reader.

// workerDItemGamevals maps lower-cased TS item enum keys to
// their rev-242 gameval names where they differ (probed from
// the TS numeric ids through the seed cache, the probe_test.go
// method: TS id -> cache gameval + display name). Keys whose
// lower-cased form IS the gameval need no entry.
var workerDItemGamevals = map[string]string{
	"clockwork": "poh_clockwork_mechanism", "saw": "poh_saw",
	"plank": "woodplank", "bucket": "bucket_empty",
	"bronze_nails": "nails_bronze", "iron_nails": "nails_iron",
	"steel_nails": "nails", "black_nails": "nails_black",
	"mithril_nails": "nails_mithril", "adamantite_nails": "nails_adamant",
	"rune_nails":         "nails_rune",
	"fish_offcuts":       "brut_fish_cuts",
	"fine_fish_offcuts":  "sailing_fine_fish_offcuts",
	"molch_pearl":        "aerial_fishing_pearl",
	"cormorants_glove":   "aerial_fishing_gloves_no_bird",
	"cormorants_glove_2": "aerial_fishing_gloves_bird",
	"radas_blessing_1":   "zeah_blessing_easy",
	"radas_blessing_2":   "zeah_blessing_medium",
	"radas_blessing_3":   "zeah_blessing_hard",
	"radas_blessing_4":   "zeah_blessing_elite",
	"bird_nest":          "bird_nest_egg_red", "bird_nest_2": "bird_nest_egg_green",
	"bird_nest_3": "bird_nest_egg_blue", "bird_nest_4": "bird_nest_seeds",
	"bird_nest_5": "bird_nest_ring", "bird_nest_6": "bird_nest_empty",
	"clue_nest_beginner_":   "wc_clue_nest_beginner",
	"clue_nest_easy_":       "wc_clue_nest_easy",
	"clue_nest_medium_":     "wc_clue_nest_medium",
	"clue_nest_hard_":       "wc_clue_nest_hard",
	"clue_nest_elite_":      "wc_clue_nest_elite",
	"scroll_box_beginner_":  "league_clue_box_beginner",
	"scroll_box_easy_":      "league_clue_box_easy",
	"scroll_box_medium_":    "league_clue_box_medium",
	"scroll_box_hard_":      "league_clue_box_hard",
	"scroll_box_elite_":     "league_clue_box_elite",
	"clue_bottle_beginner_": "fishing_clue_bottle_beginner",
	"clue_bottle_easy_":     "fishing_clue_bottle_easy",
	"clue_bottle_medium_":   "fishing_clue_bottle_medium",
	"clue_bottle_hard_":     "fishing_clue_bottle_hard",
	"clue_bottle_elite_":    "fishing_clue_bottle_elite",
	"raw_bird_meat":         "spit_raw_bird_meat",
	"drift_net":             "fossil_drift_net", "numulite": "fossil_numulite",
	"unidentified_small_fossil":  "fossil_small_unid",
	"unidentified_medium_fossil": "fossil_medium_unid",
	"unidentified_large_fossil":  "fossil_large_unid",
	"unidentified_rare_fossil":   "fossil_rare_unid",
	"oyster":                     "oystershell", "pufferfish": "fossil_puffer_fish",
	"raw_sea_turtle": "raw_seaturtle", "raw_manta_ray": "raw_mantaray",
	"trident_of_the_seas":  "tots_charged",
	"trident_of_the_swamp": "toxic_tots_charged",
	"red_crab_2":           "red_crab",
	"rainbow_crab":         "rainbow_crab_a", "rainbow_crab_4": "rainbow_crab_b",
	"rainbow_crab_7":                           "rainbow_crab_c",
	"grimy_guam_leaf":                          "unidentified_guam",
	"grimy_marrentill":                         "unidentified_marentill",
	"grimy_tarromin":                           "unidentified_tarromin",
	"grimy_harralander":                        "unidentified_harralander",
	"grimy_ranarr_weed":                        "unidentified_ranarr",
	"grimy_irit_leaf":                          "unidentified_irit",
	"grimy_avantoe":                            "unidentified_avantoe",
	"grimy_kwuarm":                             "unidentified_kwuarm",
	"grimy_cadantine":                          "unidentified_cadantine",
	"grimy_lantadyme":                          "unidentified_lantadyme",
	"grimy_dwarf_weed":                         "unidentified_dwarf_weed",
	"grimy_snapdragon":                         "unidentified_snapdragon",
	"grimy_torstol":                            "unidentified_torstol",
	"magic_secateurs":                          "fairy_enchanted_secateurs",
	"strung_rabbit_foot":                       "hunting_strung_rabbit_foot",
	"hunters_loot_sack_basic_":                 "hg_lootsack_t0",
	"hunters_loot_sack_adept_":                 "hg_lootsack_t1",
	"hunters_loot_sack_expert_":                "hg_lootsack_t2",
	"hunters_loot_sack_master_":                "hg_lootsack_t3",
	"basic_quetzal_whistle":                    "hg_quetzalwhistle_basic",
	"enhanced_quetzal_whistle":                 "hg_quetzalwhistle_enhanced",
	"perfected_quetzal_whistle":                "hg_quetzalwhistle_perfected",
	"enhanced_quetzal_whistle_blueprint":       "hg_whistle_blueprint_2",
	"perfected_quetzal_whistle_blueprint":      "hg_whistle_blueprint_3",
	"torn_enhanced_quetzal_whistle_blueprint":  "hg_whistle_blueprint_2_torn",
	"torn_perfected_quetzal_whistle_blueprint": "hg_whistle_blueprint_3_torn",
	"guild_hunter_headwear":                    "hg_hunter_hood",
	"guild_hunter_top":                         "hg_hunter_top",
	"guild_hunter_legs":                        "hg_hunter_legs",
	"guild_hunter_boots":                       "hg_hunter_boots",
	"hammerstone_seed":                         "hammerstone_hop_seed",
	"asgarnian_seed":                           "asgarnian_hop_seed",
	"yanillian_seed":                           "yanillian_hop_seed",
	"krandorian_seed":                          "krandorian_hop_seed",
	"wildblood_seed":                           "wildblood_hop_seed",
	"redberry_seed":                            "redberry_bush_seed",
	"cadavaberry_seed":                         "cadavaberry_bush_seed",
	"dwellberry_seed":                          "dwellberry_bush_seed",
	"jangerberry_seed":                         "jangerberry_bush_seed",
	"whiteberry_seed":                          "whiteberry_bush_seed",
	"poison_ivy_seed":                          "poisonivy_bush_seed",
	"imcando_hammer_off_hand_":                 "imcando_hammer_offhand",
}

// workerDNPCGamevals maps lower-cased TS NPC enum keys to
// their rev-242 gameval names where they differ (same probe).
var workerDNPCGamevals = map[string]string{
	"alry_the_angler":            "fishing_npc_angler",
	"annette":                    "fossil_mermaid_driftnets",
	"ceto":                       "fossil_mermaid_fishing",
	"fish_shoal":                 "fossil_fish_shoal",
	"fishing_spot_12":            "fishing_spot_aerial",
	"herbiboar":                  "fossil_herbiboar_visible",
	"quetzin":                    "poh_quetzal_pet",
	"huntmaster_gilman_novice_":  "hg_gilman",
	"guild_hunter_cervus_adept_": "hg_cervus",
	"guild_hunter_ornus_adept_":  "hg_ornus",
	"guild_hunter_aco_expert_":   "hg_aco",
	"guild_hunter_teco_expert_":  "hg_teco",
	"guild_hunter_wolf_master_":  "hg_wolf",
	"guild_scribe_verity":        "hg_verity",
}

// workerDLocGamevals maps lower-cased TS object enum keys to
// their rev-242 gameval names where they differ (same probe).
var workerDLocGamevals = map[string]string{
	"space":             "birdhouse_not_built",
	"crab_trap_empty_":  "crab_trap_built",
	"crab_trap_full_":   "crab_trap_full_red",
	"crab_trap_full__2": "crab_trap_full_blue",
	"crab_trap_full__3": "crab_trap_full_rainbow_a",
	"drift_net_anchors": "fossil_drift_net_none",
	"tunnel_47":         "hunting_trail_end_fossil",
}

// workerDItemIDs maps lower-cased TS item enum keys to
// their rev-242 numeric ids where no gameval resolves them
// (the catchingItemIDs precedent): the perfected quetzal
// whistle(i) is 33120 in the cache (name scan, probe_d5).
var workerDItemIDs = map[string]int{
	"perfected_quetzal_whistle_i_": 33120,
}

// workerDNPCIDs maps lower-cased TS NPC enum keys to their
// rev-242 numeric ids where no gameval resolves them (same
// precedent): the rainbow crab is 15091 in the cache (name
// scan, probe_d5; 15092/15093 are further variants).
var workerDNPCIDs = map[string]int{
	"rainbow_crab": 15091,
}

// resolveItemIDD resolves a TS item enum key through the local
// Worker D alias map first, then the shared resolver
// (traps.go resolveItemID: direct name, then aliases.go).
func (s *shared) resolveItemIDD(key string) int {
	if !s.tablesOK() || s.tables.defs == nil || key == "" {
		return -1
	}
	if gv, ok := workerDItemGamevals[strings.ToLower(key)]; ok {
		if id, ok, _ := s.tables.defs.GetObjId(gv); ok && id > 0 {
			return id
		}
	}
	if id, ok := workerDItemIDs[strings.ToLower(key)]; ok && id > 0 {
		return id
	}
	return s.resolveItemID(key)
}

// resolveNPCIDD resolves a TS NPC enum key through the local
// Worker D alias map first, then the shared resolver.
func (s *shared) resolveNPCIDD(key string) int {
	if !s.tablesOK() || s.tables.defs == nil || key == "" {
		return -1
	}
	if gv, ok := workerDNPCGamevals[strings.ToLower(key)]; ok {
		if id, ok, _ := s.tables.defs.GetNpcId(gv); ok && id > 0 {
			return id
		}
	}
	if id, ok := workerDNPCIDs[strings.ToLower(key)]; ok && id > 0 {
		return id
	}
	return s.resolveNPCID(key)
}

// resolveLocIDD resolves a TS object enum key through the local
// Worker D alias map first, then the shared resolver.
func (s *shared) resolveLocIDD(key string) int {
	if !s.tablesOK() || s.tables.defs == nil || key == "" {
		return -1
	}
	if gv, ok := workerDLocGamevals[strings.ToLower(key)]; ok {
		if id, ok, _ := s.tables.defs.GetLocId(gv); ok && id > 0 {
			return id
		}
	}
	return s.resolveLocID(key)
}

// minInt is the min helper (traps.go has maxInt).
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// hunterSendVarp sends a varp (config) when the session
// supports it (the farming sendVarp precedent).
func hunterSendVarp(p *game.Player, id, value int) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(interface{ SendVarp(id, value int) }); ok {
		w.SendVarp(id, value)
	}
}

// hunterGetVarbit reads a varbit, or 0 without the seam (the
// farming getVarbit precedent).
func hunterGetVarbit(p *game.Player, id int) int {
	if p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if w, ok := p.Session.(interface{ GetVarbit(id int) int }); ok {
		return w.GetVarbit(id)
	}
	return 0
}

// hunterGetVarp reads a varp, or 0 without the seam.
func hunterGetVarp(p *game.Player, id int) int {
	if p == nil || p.Session == nil || id < 0 {
		return 0
	}
	if w, ok := p.Session.(interface{ GetVarp(id int) int }); ok {
		return w.GetVarp(id)
	}
	return 0
}

// hunterSendGraphic plays a graphic on a tile for one player
// (the game.GlobalGraphicSender surface).
func hunterSendGraphic(p *game.Player, graphicID int, at game.Location) {
	if p == nil || p.Session == nil || graphicID <= 0 {
		return
	}
	if w, ok := p.Session.(game.GlobalGraphicSender); ok {
		w.SendGraphic(graphicID, 0, 0, at.X, at.Y, at.Z)
	}
}

// hunterInterfaceRemoval closes the player's open interface
// when the session supports it.
func hunterInterfaceRemoval(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
		w.SendInterfaceRemoval()
	}
}

// asGameObject narrows an event object to *game.GameObject;
// nil when the concrete type is not one (handlers fail closed).
func asGameObject(o plugins.GameObject) *game.GameObject {
	if o == nil {
		return nil
	}
	obj, _ := o.(*game.GameObject)
	return obj
}

// attrMap reads a persisted map attribute, allocating a fresh
// empty map (and storing it) when absent or malformed — the
// TS `houses(player)` / `state(player)` shape.
func attrMap(p *game.Player, key string) map[string]any {
	if p == nil {
		return map[string]any{}
	}
	if m, ok := p.GetAttribute(key).(map[string]any); ok && m != nil {
		return m
	}
	m := map[string]any{}
	p.SetAttribute(key, m)
	return m
}

// attrInt reads a persisted number as int (JSON round-trips
// numbers as float64; in-memory writes may be int/int64).
func attrInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	default:
		return 0
	}
}

// attrInt64 reads a persisted number as int64.
func attrInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	default:
		return 0
	}
}

// attrBool reads a persisted bool.
func attrBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// attrString reads a persisted string.
func attrString(v any) string {
	str, _ := v.(string)
	return str
}

// sayStatement shows a one-page statement dialogue (the
// Birdhouses statement helper, :53-55).
func sayStatement(p *game.Player, text string) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// parseAdvanceTime reads an "agent:advance-time" payload: the
// farming advanceTimeRequest shape ({Player, Ms, HandledBy})
// is a farming-package type Hunter cannot name, so the reader
// uses reflection over the exported fields (and accepts a
// map[string]any with the same keys, which tests use).
func parseAdvanceTime(payload any) (player *game.Player, ms int64, mark func()) {
	if payload == nil {
		return nil, 0, nil
	}
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		return p, attrInt64(m["ms"]), nil
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, 0, nil
	}
	if f := v.FieldByName("Player"); f.IsValid() {
		player, _ = f.Interface().(*game.Player)
	}
	if f := v.FieldByName("Ms"); f.IsValid() {
		ms = attrInt64(f.Interface())
	}
	if f := v.FieldByName("HandledBy"); f.IsValid() && f.CanAddr() {
		mark = func() {
			slice, _ := f.Addr().Interface().(*[]string)
			if slice != nil {
				*slice = append(*slice, "Hunter")
			}
		}
	}
	return player, ms, mark
}

// --- Birdhouses ---

// birdhouseDurationMs is Birdhouses.Hunter.js DURATION: 50
// minutes of wall-clock growth (:8).
const birdhouseDurationMs = 50 * 60 * 1000

// birdhouseSeeds is SEEDS (:9): 10 seeds fill a house.
const birdhouseSeeds = 10

// birdhouseBirds is BIRDS (:12): 10 raw bird meat per empty.
const birdhouseBirds = 10

// birdhouseFeathers are the feather rolls (:13).
var birdhouseFeathers = []int{30, 40, 50, 60}

// birdhousePickupSound / birdhouseMakeSound are
// PICKUP_SOUND / MAKE_SOUND (:14-15).
const (
	birdhousePickupSound = 2433
	birdhouseMakeSound   = 2605
)

// birdhouseSeedWarningVarbit / birdhouseSeedWarningValueVarp
// are the seed-value warning settings (:113-114). The
// ValueWarning evaluation itself has no Go equivalent (see
// birdhouseSeed), so the warning is skipped — recorded in the
// report as a deviation.
const (
	birdhouseSeedWarningVarbit    = 17869
	birdhouseSeedWarningValueVarp = 4850
)

// birdhouseTierNames are the object names the entry wires
// (Hunter.plugin.js:86-89): the 9 tiers, plain and " (empty)".
var birdhouseTierNames = []string{
	"Birdhouse", "Oak birdhouse", "Willow birdhouse", "Teak birdhouse",
	"Maple birdhouse", "Mahogany birdhouse", "Yew birdhouse",
	"Magic birdhouse", "Redwood birdhouse",
}

// birdhouseLowSeeds / birdhouseHighSeeds are the seed lists
// (Birdhouses.Hunter.js:73-84): low seeds are worth 1, high
// seeds 2 (seedValue).
var birdhouseLowSeeds = []string{
	"GUAM_SEED", "MARRENTILL_SEED", "TARROMIN_SEED", "HARRALANDER_SEED",
	"BARLEY_SEED", "HAMMERSTONE_SEED", "ASGARNIAN_SEED", "JUTE_SEED", "YANILLIAN_SEED", "KRANDORIAN_SEED",
	"POTATO_SEED", "ONION_SEED", "CABBAGE_SEED", "TOMATO_SEED", "SWEETCORN_SEED", "STRAWBERRY_SEED",
	"REDBERRY_SEED", "CADAVABERRY_SEED", "DWELLBERRY_SEED", "JANGERBERRY_SEED",
	"MARIGOLD_SEED", "ROSEMARY_SEED", "NASTURTIUM_SEED", "WOAD_SEED", "LIMPWURT_SEED", "WHITE_LILY_SEED",
	"WATERMELON_SEED", "SNAPE_GRASS_SEED", "WHITEBERRY_SEED", "POISON_IVY_SEED",
}

var birdhouseHighSeeds = []string{
	"RANARR_SEED", "TOADFLAX_SEED", "IRIT_SEED", "AVANTOE_SEED", "KWUARM_SEED",
	"SNAPDRAGON_SEED", "CADANTINE_SEED", "LANTADYME_SEED", "DWARF_WEED_SEED", "TORSTOL_SEED",
	"WILDBLOOD_SEED",
}

// birdhouseClueChances are the per-tier clue-nest roll chances
// (Birdhouses.Hunter.js loot, :269).
var birdhouseClueChances = []float64{0.1, 0.125, 0.128, 0.13, 0.14, 0.15, 0.16, 0.17, 0.175}

// birdhouseClueTiers are the clue tiers in loot roll order
// (Birdhouses.Hunter.js:276).
var birdhouseClueTiers = []struct {
	tier      string
	numerator int
}{
	{"ELITE", 1}, {"HARD", 2}, {"MEDIUM", 3}, {"EASY", 4}, {"BEGINNER", 30},
}

// ensureBirdhouseState allocates the Birdhouses slice state.
func (s *shared) ensureBirdhouseState() {
	if s.birdhouseState == nil {
		s.birdhouseState = &birdhouseState{}
	}
	if s.birdhouseState.lastConfigs == nil {
		s.birdhouseState.lastConfigs = map[*game.Player]map[int]int{}
	}
	if s.birdhouseState.seedLow == nil {
		s.birdhouseState.seedLow = map[int]bool{}
	}
	if s.birdhouseState.seedHigh == nil {
		s.birdhouseState.seedHigh = map[int]bool{}
	}
}

// ensureBirdhouseBases scans the cache for the birdhouse
// space bases (Birdhouses.Hunter.js initialize, :22-27):
// objects whose first transform is SPACE with a transform
// varp. It is lazy: register() runs before the tables are
// installed, so the first handler that needs bases builds
// them, and a tables-less world simply has none.
func (s *shared) ensureBirdhouseBases() {
	s.ensureBirdhouseState()
	if s.birdhouseState.bases != nil {
		return
	}
	s.birdhouseState.bases = map[int]int{}
	if !s.tablesOK() || s.tables.defs == nil {
		return
	}
	spaceID := s.resolveLocIDD("SPACE")
	if spaceID <= 0 {
		return
	}
	for id := 0; id < s.tables.defs.GetCounts().Objects; id++ {
		def := s.tables.defs.GetObject(id)
		if def == nil || len(def.Transforms) == 0 || def.Transforms[0] != spaceID || def.TransformVarp < 0 {
			continue
		}
		s.birdhouseState.bases[id] = def.TransformVarp
	}
}

// ensureBirdhouseSeeds resolves the low/high seed id sets
// (seedValue, :71-84).
func (s *shared) ensureBirdhouseSeeds() {
	s.ensureBirdhouseState()
	if len(s.birdhouseState.seedLow) > 0 || len(s.birdhouseState.seedHigh) > 0 {
		return
	}
	for _, key := range birdhouseLowSeeds {
		if id := s.resolveItemIDD(key); id > 0 {
			s.birdhouseState.seedLow[id] = true
		}
	}
	for _, key := range birdhouseHighSeeds {
		if id := s.resolveItemIDD(key); id > 0 {
			s.birdhouseState.seedHigh[id] = true
		}
	}
}

// birdhouseHouses is Birdhouses.Hunter.js houses (:29-33).
func (s *shared) birdhouseHouses(p *game.Player) map[string]any {
	return attrMap(p, birdhouseAttribute)
}

// birdhouseHouse reads one house's state map, or nil.
func birdhouseHouse(houses map[string]any, objectID int) map[string]any {
	if houses == nil {
		return nil
	}
	house, _ := houses[strconv.Itoa(objectID)].(map[string]any)
	return house
}

// birdhouseValid is Birdhouses.Hunter.js valid (:35-39).
func (s *shared) birdhouseValid(house map[string]any) bool {
	if house == nil || !s.tablesOK() {
		return false
	}
	tier := attrInt(house["tier"])
	seeds := attrInt(house["seeds"])
	filled := attrInt64(house["filled"])
	return tier >= 0 && tier < len(s.tables.Birdhouses) &&
		seeds >= 0 && seeds <= birdhouseSeeds && filled >= 0
}

// birdhouseStatus is Birdhouses.Hunter.js status (:43-45):
// 0 waiting for seed, 2 once full.
func birdhouseStatus(house map[string]any) int {
	if attrInt(house["seeds"]) < birdhouseSeeds {
		return 0
	}
	return 2
}

// birdhouseReady is Birdhouses.Hunter.js ready (:47-49).
func (s *shared) birdhouseReady(house map[string]any) bool {
	return attrInt(house["seeds"]) >= birdhouseSeeds &&
		s.nowFunc().UnixMilli() >= attrInt64(house["filled"])+birdhouseDurationMs
}

// birdhouseSeedLevel is Birdhouses.Hunter.js seedLevel
// (:53-56): one bird caught and one seed eaten per tenth of
// the wait.
func (s *shared) birdhouseSeedLevel(house map[string]any) int {
	seeds := attrInt(house["seeds"])
	if seeds < birdhouseSeeds {
		return seeds
	}
	elapsed := s.nowFunc().UnixMilli() - attrInt64(house["filled"])
	left := birdhouseSeeds - int(elapsed/(birdhouseDurationMs/birdhouseBirds))
	if left < 0 {
		left = 0
	}
	return left
}

// birdhousePickup is Birdhouses.Hunter.js pickup (:59-62).
func birdhousePickup(p *game.Player) {
	if p == nil {
		return
	}
	p.PerformAnimation(animPickup, 0)
	hunterSound(p, birdhousePickupSound, 0)
}

// birdhousePlace is Birdhouses.Hunter.js place (:76-84).
func (s *shared) birdhousePlace(p *game.Player, obj *game.GameObject, tier *BirdhouseRow) {
	if p == nil || obj == nil || tier == nil || !s.tablesOK() {
		return
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[obj.ID()]; !ok {
		return
	}
	if !s.nearbyObject(p, obj) || !requireLevel(p, tier.Level, game.SkillHunter) {
		return
	}
	houses := s.birdhouseHouses(p)
	if s.birdhouseValid(birdhouseHouse(houses, obj.ID())) {
		p.SendMessage("There is already a birdhouse here.")
		return
	}
	if playerBusy(p) || s.actions[p] != nil || !s.exchange(p, []itemAmount{{ID: tier.Item, Amount: 1}}, nil, true) {
		return
	}
	birdhousePickup(p)
	houses[strconv.Itoa(obj.ID())] = map[string]any{"tier": tier.Index, "seeds": 0, "filled": int64(0)}
	s.syncBirdhouses(p)
}

// birdhouseSeedValue is Birdhouses.Hunter.js seedValue
// (:71-84): high seeds 2, low seeds 1, anything else 0.
func (s *shared) birdhouseSeedValue(itemID int) int {
	s.ensureBirdhouseSeeds()
	if s.birdhouseState.seedHigh[itemID] {
		return 2
	}
	if s.birdhouseState.seedLow[itemID] {
		return 1
	}
	return 0
}

// birdhouseSeed is Birdhouses.Hunter.js seed (:125-153).
// DEVIATION: the valuable-seeds ValueWarning confirm step
// (:117-123) has no Go equivalent — there is no ValueWarning
// evaluation in Go — so valuable seeds go in without the
// confirm dialogue. The warning settings are still read (the
// varbit/varp exist) but cannot gate anything.
func (s *shared) birdhouseSeed(p *game.Player, obj *game.GameObject, itemID int) {
	if p == nil || obj == nil {
		return
	}
	houses := s.birdhouseHouses(p)
	house := birdhouseHouse(houses, obj.ID())
	value := s.birdhouseSeedValue(itemID)
	if !s.birdhouseValid(house) {
		p.SendMessage("Build a birdhouse here first.")
		return
	}
	if value == 0 {
		p.SendMessage("You need suitable hop, herb, allotment, flower or bush seeds.")
		return
	}
	if attrInt(house["seeds"]) >= birdhouseSeeds {
		p.SendMessage("This birdhouse is already full of seeds.")
		return
	}
	_ = hunterGetVarbit(p, birdhouseSeedWarningVarbit)
	_ = hunterGetVarp(p, birdhouseSeedWarningValueVarp)
	amount := (birdhouseSeeds - attrInt(house["seeds"]) + value - 1) / value
	if have := p.Inventory().GetAmount(itemID); amount > have {
		amount = have
	}
	if amount <= 0 || !s.exchange(p, []itemAmount{{ID: itemID, Amount: amount}}, nil, true) {
		return
	}
	house["seeds"] = minInt(birdhouseSeeds, attrInt(house["seeds"])+amount*value)
	if attrInt(house["seeds"]) == birdhouseSeeds {
		house["filled"] = s.nowFunc().UnixMilli()
	}
	birdhousePickup(p)
	s.syncBirdhouses(p)
	if attrInt(house["seeds"]) == birdhouseSeeds {
		full := "Your birdhouse trap is now full of seed and will start to catch birds."
		p.SendTypedMessage(protocol.ChatTypeSpam, full, "")
		sayStatement(p, full)
	} else {
		p.SendMessage("You add some seeds to the birdhouse.")
	}
}

// birdhouseLogTier is Birdhouses.Hunter.js logTier (:157-160):
// the best tier the player's logs, Hunter and Crafting levels
// allow.
func (s *shared) birdhouseLogTier(p *game.Player) *BirdhouseRow {
	if !s.tablesOK() {
		return nil
	}
	for i := len(s.tables.Birdhouses) - 1; i >= 0; i-- {
		t := s.tables.Birdhouses[i]
		if p.Inventory().Contains(t.Logs) && level(p, game.SkillHunter) >= t.Level &&
			level(p, game.SkillCrafting) >= t.Crafting {
			return t
		}
	}
	return nil
}

// birdhouseReturnClockwork is Birdhouses.Hunter.js
// returnClockwork (:163-167).
func (s *shared) birdhouseReturnClockwork(p *game.Player) {
	if id := s.resolveItemIDD("CLOCKWORK"); id > 0 {
		if !s.exchange(p, nil, []itemAmount{{ID: id, Amount: 1}}, true) {
			s.drop(p, []itemAmount{{ID: id, Amount: 1}}, p.Location(), nil)
		}
	}
}

// birdhouseMakeAnimation is Birdhouses.Hunter.js makeAnimation
// (:232-236).
func (s *shared) birdhouseMakeAnimation(p *game.Player) int {
	if p == nil {
		return animBirdhouse
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == s.resolveItemIDD("IMCANDO_HAMMER") ||
			item.ID() == s.resolveItemIDD("IMCANDO_HAMMER_OFF_HAND_") {
			return animBirdhouseImcando
		}
	}
	return animBirdhouse
}

// birdhouseMakeAndPlace is Birdhouses.Hunter.js makeAndPlace
// (:173-201).
func (s *shared) birdhouseMakeAndPlace(p *game.Player, obj *game.GameObject, delay int, heldClockwork bool) {
	if p == nil || obj == nil {
		return
	}
	var giveBack func()
	if heldClockwork {
		giveBack = func() { s.birdhouseReturnClockwork(p) }
	}
	hammerID := 0
	if s.tablesOK() && len(s.tables.HammerIDs) > 0 {
		hammerID = s.tables.HammerIDs[0]
	}
	chiselID := s.resolveItemIDD("CHISEL")
	clockworkID := s.resolveItemIDD("CLOCKWORK")
	making := func() {
		tier := s.birdhouseLogTier(p)
		fail := func(message string) {
			p.SendMessage(message)
			if giveBack != nil {
				giveBack()
			}
		}
		if tier == nil {
			fail("You need logs to make a birdhouse.")
			return
		}
		if !s.hasTool(p, hammerID) || !s.hasTool(p, chiselID) {
			fail("You need a hammer and a chisel.")
			return
		}
		inputs := []itemAmount{{ID: tier.Logs, Amount: 1}}
		if !heldClockwork {
			inputs = append(inputs, itemAmount{ID: clockworkID, Amount: 1})
		}
		if !s.exchange(p, inputs, []itemAmount{{ID: tier.Item, Amount: 1}}, true) {
			fail("You need a clockwork to make a birdhouse.")
			return
		}
		p.Skills().AddExperience(game.SkillCrafting, int(tier.CraftXP))
		s.begin(p, 1, -1, func() { s.birdhousePlace(p, obj, tier) }, nil)
	}
	make := func() {
		if !s.begin(p, 2, s.birdhouseMakeAnimation(p), making, nil) {
			return
		}
		hunterSound(p, birdhouseMakeSound, 0)
	}
	if delay > 0 {
		if !s.begin(p, delay, animPickup, making, giveBack) && giveBack != nil {
			giveBack()
		}
		return
	}
	make()
}

// birdhouseBuild is Birdhouses.Hunter.js build (:204-215).
func (s *shared) birdhouseBuild(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[event.ObjectID]; !ok {
		return false
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(event.Player, obj) {
		return true
	}
	p := event.Player
	if !s.tablesOK() {
		return true
	}
	var carried []*BirdhouseRow
	for _, t := range s.tables.Birdhouses {
		if p.Inventory().Contains(t.Item) {
			carried = append(carried, t)
		}
	}
	var tier *BirdhouseRow
	for i := len(carried) - 1; i >= 0; i-- {
		if level(p, game.SkillHunter) >= carried[i].Level {
			tier = carried[i]
			break
		}
	}
	if tier != nil {
		s.birdhousePlace(p, obj, tier)
	} else if len(carried) > 0 {
		p.SendMessage("You do not have a birdhouse with the required hunter level to build here.")
	} else {
		s.birdhouseMakeAndPlace(p, obj, 0, false)
	}
	return true
}

// birdhouseCraft is Birdhouses.Hunter.js craft (:238-261),
// the item-on-item step of the runtime itemUse dispatch.
func (s *shared) birdhouseCraft(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	clockworkID := s.resolveItemIDD("CLOCKWORK")
	chiselID := s.resolveItemIDD("CHISEL")
	hammerID := 0
	if len(s.tables.HammerIDs) > 0 {
		hammerID = s.tables.HammerIDs[0]
	}
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	var tier *BirdhouseRow
	for _, t := range s.tables.Birdhouses {
		if pair[0] == t.Logs || pair[1] == t.Logs {
			tier = t
			break
		}
	}
	if tier == nil {
		return false
	}
	other := false
	for _, id := range pair {
		if id == clockworkID || id == chiselID || id == hammerID {
			other = true
		}
	}
	if !other {
		return false
	}
	p := event.Player
	if !requireLevel(p, tier.Crafting, game.SkillCrafting) {
		return true
	}
	if !s.hasTool(p, hammerID) || !s.hasTool(p, chiselID) {
		p.SendMessage("You need a hammer and a chisel.")
		return true
	}
	inputs := []itemAmount{{ID: tier.Logs, Amount: 1}, {ID: clockworkID, Amount: 1}}
	outputs := []itemAmount{{ID: tier.Item, Amount: 1}}
	if !s.exchange(p, inputs, outputs, false) {
		p.SendMessage("You need logs and a clockwork, and room for the birdhouse.")
		return true
	}
	if !s.begin(p, 2, s.birdhouseMakeAnimation(p), func() {
		if !requireLevel(p, tier.Crafting, game.SkillCrafting) || !s.hasTool(p, hammerID) || !s.hasTool(p, chiselID) ||
			!s.exchange(p, inputs, outputs, true) {
			return
		}
		p.Skills().AddExperience(game.SkillCrafting, int(tier.CraftXP))
	}, nil) {
		return true
	}
	hunterSound(p, birdhouseMakeSound, 0)
	return true
}

// birdhouseUse is Birdhouses.Hunter.js use (:155-156), the
// item-on-object step of the runtime objectUse dispatch.
func (s *shared) birdhouseUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	if !s.tablesOK() {
		return true
	}
	if tier := s.tables.BirdhouseByItem[event.ItemID]; tier != nil {
		s.birdhousePlace(p, obj, tier)
	} else {
		s.birdhouseSeed(p, obj, event.ItemID)
	}
	return true
}

// birdhouseLoot is Birdhouses.Hunter.js loot (:263-311).
func (s *shared) birdhouseLoot(p *game.Player, house map[string]any) []itemAmount {
	if !s.tablesOK() {
		return nil
	}
	clockworkID := s.resolveItemIDD("CLOCKWORK")
	featherID := s.resolveItemIDD("FEATHER")
	tier := attrInt(house["tier"])
	result := []itemAmount{
		{ID: clockworkID, Amount: 1},
		{ID: featherID, Amount: birdhouseFeathers[roll(0, len(birdhouseFeathers)-1)]},
	}
	hunter := level(p, game.SkillHunter)
	if mathRandFloat64() < probability(0, 200, minInt(99, hunter)) {
		if id := s.resolveItemIDD("BIRD_NEST_4"); id > 0 {
			result = append(result, itemAmount{ID: id, Amount: 1})
		}
	}
	chance := 0.0
	if tier >= 0 && tier < len(birdhouseClueChances) {
		chance = birdhouseClueChances[tier]
	}
	if hunter <= 50 {
		chance *= 3 * 0.5
	} else {
		chance *= 3 * (0.5 + float64(hunter-50)/98)
	}
	clueGiven := false
	missed := map[string]bool{}
	for i := 0; i < 5; i++ {
		if mathRandFloat64() >= chance {
			continue
		}
		// ponytail: Wiki marks these clue-nest probabilities
		// as approximate (Birdhouses.Hunter.js:278).
		if !clueGiven {
			var clue string
			for _, ct := range birdhouseClueTiers {
				boost := map[string]any{"player": p, "vessel": "nest", "tier": strings.ToLower(ct.tier), "multiplier": 1}
				s.emitEvent("treasure-trails:vessel-chance", boost)
				if allowed, ok := boost["allowed"].(bool); ok && !allowed {
					continue
				}
				mult := 1.0
				if m, ok := boost["multiplier"].(float64); ok && m > 1 {
					mult = m
				} else if m, ok := boost["multiplier"].(int); ok && m > 1 {
					mult = float64(m)
				}
				if float64(roll(1, 1500)) > float64(ct.numerator)*mult {
					continue
				}
				if s.ownsClue(p, ct.tier) {
					if !missed[ct.tier] {
						s.emitEvent("treasure-trails:missed-clue", map[string]any{"player": p, "tier": strings.ToLower(ct.tier)})
					}
					missed[ct.tier] = true
					continue
				}
				clue = ct.tier
				break
			}
			if clue != "" {
				key := "CLUE_NEST_" + clue + "_"
				if s.questComplete(p, "x_marks_the_spot") {
					key = "SCROLL_BOX_" + clue + "_"
				}
				if id := s.resolveItemIDD(key); id > 0 {
					result = append(result, itemAmount{ID: id, Amount: 1})
				}
				if strings.HasPrefix(key, "SCROLL_BOX") {
					if id := s.resolveItemIDD("BIRD_NEST_6"); id > 0 {
						s.drop(p, []itemAmount{{ID: id, Amount: 1}}, p.Location(), nil)
					}
				}
				clueGiven = true
				continue
			}
		}
		foot := false
		for _, item := range p.Equipment().Items() {
			if item.ID() == s.resolveItemIDD("STRUNG_RABBIT_FOOT") {
				foot = true
			}
		}
		draw := roll(1, 95)
		if !foot {
			draw = roll(1, 100)
		}
		var nestID int
		threshold := 65
		if foot {
			threshold = 60
		}
		switch {
		case draw <= threshold:
			nestID = s.resolveItemIDD("BIRD_NEST_6")
		case draw <= 92 && foot || draw <= 97 && !foot:
			nestID = s.resolveItemIDD("BIRD_NEST_5")
		default:
			eggs := []string{"BIRD_NEST", "BIRD_NEST_2", "BIRD_NEST_3"}
			nestID = s.resolveItemIDD(eggs[roll(0, 2)])
		}
		if nestID > 0 {
			result = append(result, itemAmount{ID: nestID, Amount: 1})
		}
	}
	return result
}

// birdhouseNestCount is Birdhouses.Hunter.js nests (:313-316).
func (s *shared) birdhouseNestCount(items []itemAmount) int {
	count := 0
	for _, it := range items {
		name := s.tables.itemName(it.ID)
		if strings.HasPrefix(name, "Bird nest") || strings.HasPrefix(name, "Clue nest") {
			count++
		}
	}
	return count
}

// birdhouseCollect is Birdhouses.Hunter.js collect
// (:325-354): empty, reset (rebuild) and dismantle share it.
func (s *shared) birdhouseCollect(event *plugins.ObjectInteractionEvent, destroy, rebuild bool) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[event.ObjectID]; !ok {
		return false
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(event.Player, obj) {
		return true
	}
	p := event.Player
	houses := s.birdhouseHouses(p)
	house := birdhouseHouse(houses, event.ObjectID)
	if !s.birdhouseValid(house) {
		return true
	}
	if !destroy && !s.birdhouseReady(house) {
		if attrInt(house["seeds"]) < birdhouseSeeds {
			p.SendMessage("The birdhouse needs more seeds.")
		} else {
			mins := (attrInt64(house["filled"]) + birdhouseDurationMs - s.nowFunc().UnixMilli() + 59999) / 60000
			if mins < 1 {
				mins = 1
			}
			p.SendMessage("The birdhouse will be ready in " + strconv.FormatInt(mins, 10) + " minutes.")
		}
		return true
	}
	tier := attrInt(house["tier"])
	s.begin(p, 1, -1, func() {
		cur := birdhouseHouse(s.birdhouseHouses(p), event.ObjectID)
		if cur == nil || reflect.ValueOf(cur).Pointer() != reflect.ValueOf(house).Pointer() {
			return
		}
		birdhousePickup(p)
		clockworkID := s.resolveItemIDD("CLOCKWORK")
		var items []itemAmount
		if destroy {
			items = []itemAmount{{ID: clockworkID, Amount: 1}}
		} else {
			items = s.birdhouseLoot(p, house)
		}
		delete(s.birdhouseHouses(p), strconv.Itoa(event.ObjectID))
		held := false
		for _, item := range items {
			if s.exchange(p, nil, []itemAmount{item}, true) {
				continue
			}
			if rebuild && item.ID == clockworkID {
				held = true
			} else {
				s.drop(p, []itemAmount{item}, p.Location(), nil)
			}
		}
		s.syncBirdhouses(p)
		if destroy {
			p.SendMessage("You dismantle the birdhouse and recover the clockwork.")
			return
		}
		meatID := s.resolveItemIDD("RAW_BIRD_MEAT")
		if meatID > 0 {
			s.drop(p, []itemAmount{{ID: meatID, Amount: birdhouseBirds}}, p.Location(), nil)
		}
		hunterXP := 0.0
		if tier >= 0 && tier < len(s.tables.Birdhouses) {
			hunterXP = s.tables.Birdhouses[tier].XP
		}
		s.xp(p, hunterXP, "birdhouse", 0, nil)
		feathers := 0
		for _, item := range items {
			if item.ID == s.resolveItemIDD("FEATHER") {
				feathers = item.Amount
			}
		}
		nests := s.birdhouseNestCount(items)
		nestText := "a nest"
		if nests != 1 {
			nestText = strconv.Itoa(nests) + " nests"
		}
		p.SendMessage("You dismantle and discard the trap, retrieving " + nestText + ", " +
			strconv.Itoa(birdhouseBirds) + " dead birds, " + strconv.Itoa(feathers) + " feathers and " +
			strconv.Itoa(int(hunterXP)) + " Hunter XP.")
		if rebuild {
			s.birdhouseMakeAndPlace(p, obj, 2, held)
		}
	}, nil)
	return true
}

// birdhouseEmpty is Birdhouses.Hunter.js empty (:356).
func (s *shared) birdhouseEmpty(event *plugins.ObjectInteractionEvent) bool {
	return s.birdhouseCollect(event, false, false)
}

// birdhouseReset is Birdhouses.Hunter.js reset (:357).
func (s *shared) birdhouseReset(event *plugins.ObjectInteractionEvent) bool {
	return s.birdhouseCollect(event, false, true)
}

// birdhouseDismantle is Birdhouses.Hunter.js dismantle (:358).
func (s *shared) birdhouseDismantle(event *plugins.ObjectInteractionEvent) bool {
	return s.birdhouseCollect(event, true, false)
}

// birdhouseSeedsInfo is Birdhouses.Hunter.js seeds (:362-374).
func (s *shared) birdhouseSeedsInfo(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[event.ObjectID]; !ok {
		return false
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(event.Player, obj) {
		return true
	}
	p := event.Player
	house := birdhouseHouse(s.birdhouseHouses(p), event.ObjectID)
	if !s.birdhouseValid(house) {
		return true
	}
	if attrInt(house["seeds"]) < birdhouseSeeds {
		sayStatement(p, "Your birdhouse seed level is: "+strconv.Itoa(attrInt(house["seeds"]))+"/"+strconv.Itoa(birdhouseSeeds)+". <col=800000>It must be full of seed before it<br><col=800000>will start catching birds.</col>")
	} else {
		sayStatement(p, "Your birdhouse trap is set and consuming seed. Seed level is: "+strconv.Itoa(s.birdhouseSeedLevel(house))+"/"+strconv.Itoa(birdhouseSeeds)+".")
	}
	return true
}

// birdhouseInteract is Birdhouses.Hunter.js interact
// (:378-390): the captured menu on a full birdhouse.
func (s *shared) birdhouseInteract(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureBirdhouseBases()
	if _, ok := s.birdhouseState.bases[event.ObjectID]; !ok {
		return false
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(event.Player, obj) {
		return true
	}
	p := event.Player
	if !s.birdhouseValid(birdhouseHouse(s.birdhouseHouses(p), event.ObjectID)) {
		return true
	}
	nearby := func() bool { return s.nearbyObject(p, obj) }
	s.choose(p, []choiceEntry{
		{"Check seed levels.", func() { s.birdhouseSeedsInfo(event) }},
		{"Dismantle my trap.", func() { s.birdhouseEmpty(event) }},
		{"Dismantle and rebuild my trap.", func() { s.birdhouseReset(event) }},
		{"Do nothing.", func() {}},
	}, nearby)
	return true
}

// birdhouseAdvanceTime is Birdhouses.Hunter.js advanceTime
// (:394-403): the "agent:advance-time" test hook.
func (s *shared) birdhouseAdvanceTime(payload any) {
	p, ms, mark := parseAdvanceTime(payload)
	if p == nil || ms == 0 {
		return
	}
	moved := false
	for _, raw := range s.birdhouseHouses(p) {
		house, _ := raw.(map[string]any)
		if !s.birdhouseValid(house) || attrInt(house["seeds"]) != birdhouseSeeds {
			continue
		}
		house["filled"] = attrInt64(house["filled"]) - ms
		moved = true
	}
	if !moved {
		return
	}
	s.syncBirdhouses(p)
	if mark != nil {
		mark()
	}
}

// registerBirdhouses wires the Birdhouses hooks
// (Hunter.plugin.js:48, 85-90): the Space build, the 18
// birdhouse names, and the agent:advance-time test hook. The
// item-on-object / item-on-item steps ride the runtime
// dispatch (birdhouseUse / birdhouseCraft).
func (s *shared) registerBirdhouses(api *plugins.Api) {
	s.ensureBirdhouseState()
	s.ensureBirdhouseBases()
	api.OnObjectInteractionNamed("Space", map[string]plugins.ObjectInteractionHandler{
		"Build": s.birdhouseBuild,
	})
	actions := map[string]plugins.ObjectInteractionHandler{
		"Interact":  s.birdhouseInteract,
		"Empty":     s.birdhouseEmpty,
		"Reset":     s.birdhouseReset,
		"Seeds":     s.birdhouseSeedsInfo,
		"Dismantle": s.birdhouseDismantle,
	}
	for _, name := range birdhouseTierNames {
		api.OnObjectInteractionNamed(name, actions)
		api.OnObjectInteractionNamed(name+" (empty)", actions)
	}
	api.OnCustomEvent("agent:advance-time", s.birdhouseAdvanceTime)
}

// birdhouseLogin is Birdhouses.Hunter.js login (:70): a forced
// full sync.
func (s *shared) birdhouseLogin(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureBirdhouseBases()
	s.ensureBirdhouseState()
	s.birdhouseState.lastConfigs[p] = map[int]int{}
	s.syncBirdhouses(p)
}

// syncBirdhouses is Birdhouses.Hunter.js sync (:64-69): send
// the transform varp for every base whose config changed.
// The runtime calls it every 50 ticks for logged-in non-bot
// players (Runtime.Hunter.js tick).
func (s *shared) syncBirdhouses(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureBirdhouseBases()
	s.ensureBirdhouseState()
	houses := s.birdhouseHouses(p)
	previous := s.birdhouseState.lastConfigs[p]
	if previous == nil {
		previous = map[int]int{}
		s.birdhouseState.lastConfigs[p] = previous
	}
	for id, varp := range s.birdhouseState.bases {
		value := 0
		if house := birdhouseHouse(houses, id); s.birdhouseValid(house) {
			value = 1 + attrInt(house["tier"])*3 + birdhouseStatus(house)
		}
		if previous[id] != value {
			hunterSendVarp(p, varp, value)
			previous[id] = value
		}
	}
}
