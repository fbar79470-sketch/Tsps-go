package hunter

import (
	"testing"
)

// ---- Worker D name resolution (all slices) ----

func TestWorkerDResolution(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs

	itemKeys := []string{
		"BIRD_HOUSE", "OAK_BIRD_HOUSE", "WILLOW_BIRD_HOUSE", "TEAK_BIRD_HOUSE",
		"MAPLE_BIRD_HOUSE", "MAHOGANY_BIRD_HOUSE", "YEW_BIRD_HOUSE",
		"MAGIC_BIRD_HOUSE", "REDWOOD_BIRD_HOUSE",
		"CLOCKWORK", "BARLEY_SEED", "HAMMERSTONE_SEED",
		"ASGARNIAN_SEED", "YANILLIAN_SEED", "KRANDORIAN_SEED", "WILDBLOOD_SEED",
		"CORMORANTS_GLOVE", "GOLDEN_TENCH", "RAW_ANGLERFISH",
		"DRIFT_NET", "NUMULITE",
		"PLANK", "BUCKET", "BRONZE_NAILS", "SAW",
		"FISH_OFFCUTS", "FINE_FISH_OFFCUTS",
		"RED_CRAB_2", "BLUE_CRAB", "RAINBOW_CRAB",
		"RAW_RED_CRAB_MEAT", "RAW_BLUE_CRAB_MEAT", "RAW_RAINBOW_CRAB_MEAT",
		"CRAB_PASTE", "RAINBOW_CRAB_PASTE", "PESTLE_AND_MORTAR",
		"MAGIC_SECATEURS", "GRIMY_GUAM_LEAF", "GRIMY_RANARR_WEED",
		"HUNTERS_LOOT_SACK_BASIC_", "HUNTERS_LOOT_SACK_ADEPT_",
		"HUNTERS_LOOT_SACK_EXPERT_", "HUNTERS_LOOT_SACK_MASTER_",
		"BASIC_QUETZAL_WHISTLE", "ENHANCED_QUETZAL_WHISTLE",
		"PERFECTED_QUETZAL_WHISTLE", "PERFECTED_QUETZAL_WHISTLE_I_",
		"ENHANCED_QUETZAL_WHISTLE_BLUEPRINT", "PERFECTED_QUETZAL_WHISTLE_BLUEPRINT",
		"HUNTSMANS_KIT", "GUILD_HUNTER_HEADWEAR", "GUILD_HUNTER_TOP",
		"GUILD_HUNTER_LEGS", "GUILD_HUNTER_BOOTS",
		"MAGIC_LOGS", "YEW_LOGS", "MAHOGANY_LOGS", "MAPLE_LOGS", "TEAK_LOGS",
	}
	for _, key := range itemKeys {
		if id := s.resolveItemIDD(key); id <= 0 {
			t.Errorf("item %s did not resolve", key)
		}
	}
	npcKeys := []string{
		"ALRY_THE_ANGLER", "ANNETTE", "CETO", "FISH_SHOAL",
		"FISHING_SPOT_12", "HERBIBOAR", "QUETZIN",
		"RED_CRAB", "BLUE_CRAB", "RAINBOW_CRAB",
		"HUNTMASTER_GILMAN_NOVICE_", "GUILD_HUNTER_CERVUS_ADEPT_",
		"GUILD_HUNTER_ORNUS_ADEPT_", "GUILD_HUNTER_ACO_EXPERT_",
		"GUILD_HUNTER_TECO_EXPERT_", "GUILD_HUNTER_WOLF_MASTER_",
		"GUILD_SCRIBE_VERITY",
	}
	for _, key := range npcKeys {
		if id := s.resolveNPCIDD(key); id <= 0 {
			t.Errorf("npc %s did not resolve", key)
		}
	}
	locKeys := []string{
		"SPACE", "CRAB_TRAP_EMPTY_", "CRAB_TRAP_FULL_",
		"CRAB_TRAP_FULL__2", "CRAB_TRAP_FULL__3",
		"DRIFT_NET_ANCHORS", "TUNNEL_47",
	}
	for _, key := range locKeys {
		if id := s.resolveLocIDD(key); id <= 0 {
			t.Errorf("loc %s did not resolve", key)
		}
	}
	// Ceto's tunnel is the TS-hardcoded 30958 (Ceto.Hunter.js:11);
	// in the rev-242 cache that object is null — the id does not
	// resolve to a Tunnel here, so the tunnel handlers fail
	// closed. Recorded, not worked around.
	if def := defs.GetObject(cetoTunnelLoc); def == nil || def.Name != "null" {
		name := ""
		if def != nil {
			name = def.Name
		}
		t.Errorf("ceto tunnel loc %d: got %q, want the null placeholder", cetoTunnelLoc, name)
	}
}

// ---- Birdhouses ----

func TestBirdhouseBaseScan(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	s.ensureBirdhouseBases()
	if len(s.birdhouseState.bases) == 0 {
		t.Fatal("no birdhouse bases found")
	}
	spaceID := s.resolveLocIDD("SPACE")
	for id, varp := range s.birdhouseState.bases {
		def := defs.GetObject(id)
		if def == nil {
			t.Errorf("base %d has no def", id)
			continue
		}
		if len(def.Transforms) == 0 || def.Transforms[0] != spaceID {
			t.Errorf("base %d first transform is not SPACE", id)
		}
		if def.TransformVarp != varp {
			t.Errorf("base %d varp mismatch", id)
		}
	}
	s.ensureBirdhouseSeeds()
	if len(s.birdhouseState.seedLow) == 0 || len(s.birdhouseState.seedHigh) == 0 {
		t.Error("seedLow/seedHigh not populated by the seed scan")
	}
}

func TestBirdhouseRows(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.Birdhouses) == 0 {
		t.Fatal("no birdhouse rows")
	}
	for _, row := range tables.Birdhouses {
		if row.Item <= 0 || row.Level < 5 || row.Level > 90 {
			t.Errorf("birdhouse row %+v looks wrong", row)
		}
		if _, ok := tables.BirdhouseByItem[row.Item]; !ok {
			t.Errorf("birdhouse item %d missing from BirdhouseByItem", row.Item)
		}
	}
}

func TestParseAdvanceTimeMap(t *testing.T) {
	p := newTestPlayer("adv")
	payload := map[string]any{"player": p, "ms": int64(3000000)}
	player, ms, mark := parseAdvanceTime(payload)
	if player != p || ms != 3000000 {
		t.Fatalf("parseAdvanceTime map: got (%v, %d), want (player, 3000000)", player != nil, ms)
	}
	// The map form has no HandledBy to mark; mark is nil by
	// design (only the struct form carries it).
	_ = mark
}

func TestBirdhouseAdvanceTimeGrowth(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("bh")
	setHunterLevel(p, 99)
	s.ensureBirdhouseBases()
	// Plant a seeded birdhouse in the attribute state, then
	// advance 50 minutes of wall-clock time: the ready time
	// must move 50 minutes earlier.
	var baseID int
	for id := range s.birdhouseState.bases {
		baseID = id
		break
	}
	houses := attrMap(p, birdhouseAttribute)
	filled := s.nowFunc().UnixMilli() + 50*60*1000
	houses[itoa(baseID)] = map[string]any{"tier": 0, "seeds": birdhouseSeeds, "filled": filled}
	s.birdhouseAdvanceTime(map[string]any{"player": p, "ms": int64(50 * 60 * 1000)})
	house := birdhouseHouse(houses, baseID)
	if house == nil {
		t.Fatal("birdhouse state vanished after advance-time")
	}
	if got := attrInt64(house["filled"]); got != filled-50*60*1000 {
		t.Errorf("birdhouse filled moved to %d, want %d", got, filled-50*60*1000)
	}
}
