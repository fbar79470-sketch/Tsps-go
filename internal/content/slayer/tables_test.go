package slayer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
)

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the prayer
// tables_test.go precedent).
func loadRealTables(t *testing.T) (*Tables, *cache.CacheDefinitions) {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	return tables, defs
}

func TestCacheTableRowCounts(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.Tasks) != 164 {
		t.Errorf("slayer_task rows = %d, want 164", len(tables.Tasks))
	}
	total := 0
	for _, rows := range tables.MasterTasks {
		total += len(rows)
	}
	if total != 361 {
		t.Errorf("slayer_master_task rows = %d, want 361", total)
	}
	if len(tables.Bosses) != 33 {
		t.Errorf("slayer_task_sublist rows = %d, want 33", len(tables.Bosses))
	}
	if len(tables.Areas) != 56 {
		t.Errorf("slayer_area rows = %d, want 56", len(tables.Areas))
	}
	if len(tables.Unlocks) != 67 {
		t.Errorf("slayer_unlock rows = %d, want 67", len(tables.Unlocks))
	}
	// slayer_modifiers has 6 raw rows, but the id-0 row is
	// the "none" modifier: TS skips it (Data.Slayer.js:160,
	// `if (id > 0)`), so 5 modifiers load (ids 1-5: points,
	// quantity, clues, superior uniques, XP).
	if len(tables.Modifiers) != 5 {
		t.Errorf("slayer_modifiers loaded = %d, want 5", len(tables.Modifiers))
	}
	for _, id := range []int{1, 2, 3, 4, 5} {
		if tables.Modifiers[id] == nil {
			t.Errorf("modifier %d missing", id)
		}
	}
	if tables.Modifiers[0] != nil {
		t.Errorf("modifier 0 should not load")
	}
	if len(tables.Masters) != 10 {
		t.Errorf("masters = %d, want 10", len(tables.Masters))
	}
}

func TestCacheGamevalResolution(t *testing.T) {
	tables, _ := loadRealTables(t)
	for _, name := range []string{"slayer_count", "slayer_target", "slayer_count_original", "slayer_area", "if1", "if2", "if3"} {
		if _, ok := tables.VarpID(name); !ok {
			t.Errorf("varp %q did not resolve", name)
		}
	}
	for _, name := range []string{"slayer_master", "slayer_points", "slayer_tasks_completed", "slayer_target_bossid", "slayer_choose_rolled_master", "slayer_choose_task_1", "slayer_toggleoff_superiormobs", "slayer_master_in_focus"} {
		if _, ok := tables.VarbitID(name); !ok {
			t.Errorf("varbit %q did not resolve", name)
		}
	}
	if id, ok := tables.VarpID("slayer_count"); !ok || id != 394 {
		t.Errorf("slayer_count varp = %d, ok %v, want 394", id, ok)
	}
	if id, ok := tables.VarbitID("slayer_master"); !ok || id != 4067 {
		t.Errorf("slayer_master varbit = %d, ok %v, want 4067", id, ok)
	}
	if id, ok := tables.ComponentIDs["slayer_task_choice:content"]; !ok || id != 15466499 {
		t.Errorf("slayer_task_choice:content = %d, ok %v, want 15466499", id, ok)
	}
	if id, ok := tables.ComponentIDs["slayer_task_choice:close_button"]; !ok || id != 15466500 {
		t.Errorf("slayer_task_choice:close_button = %d, ok %v, want 15466500", id, ok)
	}
	if id, ok := tables.NPCIDs["slayer_master_steve"]; !ok || id != 6798 {
		t.Errorf("slayer_master_steve = %d, ok %v, want 6798", id, ok)
	}
	// The cave horrors have no CAVE_HORROR gameval in rev 242;
	// they resolve by name scan to NPC ids 1047-1051.
	wantHorrors := []int{1047, 1048, 1049, 1050, 1051}
	if !reflect.DeepEqual(tables.CaveHorrorIDs, wantHorrors) {
		t.Errorf("CaveHorrorIDs = %v, want %v", tables.CaveHorrorIDs, wantHorrors)
	}
	// The Boss task row and the boss sublist agree on the
	// subtable id.
	if row := tables.TaskByID[bossTaskID]; row == nil {
		t.Errorf("boss task %d missing from TaskByID", bossTaskID)
	}
	// Konar's area rows resolve to areas with boxes.
	if konar := tables.Masters[konarID]; konar == nil {
		t.Errorf("Konar (master %d) missing", konarID)
	} else {
		areas := 0
		for _, entry := range konar.Tasks {
			areas += len(entry.AreaRows)
		}
		if areas == 0 {
			t.Errorf("Konar has no area rows")
		}
	}
}

func TestCacheBlockVarbits(t *testing.T) {
	tables, _ := loadRealTables(t)
	// Turael's block slots resolve 1-6 (17812-17817) plus
	// diary (17860) in the rev-242 cache.
	if id, ok := tables.VarbitID("slayer_blocked_turael_1"); !ok || id != 17812 {
		t.Errorf("slayer_blocked_turael_1 = (%d, %v), want (17812, true)", id, ok)
	}
	if id, ok := tables.VarbitID("slayer_blocked_turael_6"); !ok || id != 17817 {
		t.Errorf("slayer_blocked_turael_6 = (%d, %v), want (17817, true)", id, ok)
	}
	if id, ok := tables.VarbitID("slayer_blocked_turael_diary"); !ok || id != 17860 {
		t.Errorf("slayer_blocked_turael_diary = (%d, %v), want (17860, true)", id, ok)
	}
	// Mortimer has fewer block slots: only 1-2 exist, so 3
	// (and diary) must stay unresolved — skipped silently
	// at load, not a load error.
	if id, ok := tables.VarbitID("slayer_blocked_mortimer_1"); !ok {
		t.Errorf("slayer_blocked_mortimer_1 should resolve, got ok %v", ok)
	} else if id == 0 {
		t.Errorf("slayer_blocked_mortimer_1 resolved to 0")
	}
	if id, ok := tables.VarbitID("slayer_blocked_mortimer_3"); ok {
		t.Errorf("slayer_blocked_mortimer_3 should not resolve, got %d", id)
	}
	if _, ok := tables.VarbitID("slayer_blocked_mortimer_diary"); ok {
		t.Errorf("slayer_blocked_mortimer_diary should not resolve")
	}
	// 9 block sets x 7 slots = 63 names; Mortimer's 5
	// missing slots (3-6 + diary) leave 58 resolved.
	count := 0
	for name := range tables.VarbitIDs {
		if strings.HasPrefix(name, "slayer_blocked_") {
			count++
		}
	}
	if count != 58 {
		t.Errorf("resolved block varbits = %d, want 58", count)
	}
}

func TestCacheBuyEnums(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.EnumItems) == 0 {
		t.Errorf("enum 840 is empty")
	}
	if len(tables.EnumAmounts) == 0 {
		t.Errorf("enum 841 is empty")
	}
	if len(tables.EnumPrices) == 0 {
		t.Errorf("enum 842 is empty")
	}
	// Enum 840 maps buy-tab slots to item ids; enum 842 maps
	// item ids to prices (every 840 item has one). Enum 841
	// maps item ids to amounts, but only for the two items
	// sold in stacks (4160 and 11875, 250 each); the rest
	// sell one at a time, so their absence is the default.
	for slot, raw := range tables.EnumItems {
		item, ok := cache.ParamInt(tables.EnumItems, slot)
		if !ok {
			t.Errorf("enum 840 slot %d: value %v is not an int", slot, raw)
			continue
		}
		if _, ok := cache.ParamInt(tables.EnumPrices, item); !ok {
			t.Errorf("enum 842 has no price for item %d (slot %d)", item, slot)
		}
	}
	if amount, ok := cache.ParamInt(tables.EnumAmounts, 4160); !ok || amount != 250 {
		t.Errorf("enum 841 amount for item 4160 = %d, ok %v, want 250", amount, ok)
	}
	if amount, ok := cache.ParamInt(tables.EnumAmounts, 11875); !ok || amount != 250 {
		t.Errorf("enum 841 amount for item 11875 = %d, ok %v, want 250", amount, ok)
	}
	if len(tables.EnumAmounts) != 2 {
		t.Errorf("enum 841 has %d entries, want 2", len(tables.EnumAmounts))
	}
}

// ---- JSON round-trip (the transcribed tables vs the JSON) ----

const upstreamDataDir = "../../../../tsps-bfd81e3/server/plugins/skills/data"

func loadJSON(t *testing.T, name string, dst any) {
	t.Helper()
	path := filepath.Join(upstreamDataDir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("upstream JSON absent (%v)", err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("decoding %s: %v", name, err)
	}
}

func TestJSONRoundTripMasters(t *testing.T) {
	var doc struct {
		Masters map[string]struct {
			Names         []string `json:"names"`
			Blocks        string   `json:"blocks"`
			Combat        int      `json:"combat"`
			Slayer        int      `json:"slayer"`
			Points        int      `json:"points"`
			BlockCost     int      `json:"blockCost"`
			ReplacesTasks bool     `json:"replacesTasks"`
			Wilderness    bool     `json:"wilderness"`
			Locations     bool     `json:"locations"`
			Bosses        []int    `json:"bosses"`
		} `json:"masters"`
		Bosses     map[string][]string `json:"bosses"`
		TaskNPCs   map[string][]string `json:"taskNpcs"`
		TaskQuests map[string]struct {
			Any     []string `json:"any"`
			Started bool     `json:"started"`
		} `json:"taskQuests"`
		StreakMultipliers [][]int `json:"streakMultipliers"`
		FreeTasks         int     `json:"freeTasks"`
		CancelCost        int     `json:"cancelCost"`
	}
	loadJSON(t, "slayer-masters.json", &doc)
	if len(doc.Masters) != len(masterRows) {
		t.Fatalf("masters: JSON has %d, Go has %d", len(doc.Masters), len(masterRows))
	}
	for key, want := range doc.Masters {
		id, err := strconv.Atoi(key)
		if err != nil {
			t.Fatalf("master key %q is not an int: %v", key, err)
		}
		got, ok := masterRows[id]
		if !ok {
			t.Errorf("master %d missing from Go tables", id)
			continue
		}
		if !reflect.DeepEqual(got.Names, want.Names) || got.Blocks != want.Blocks || got.Combat != want.Combat ||
			got.Slayer != want.Slayer || got.Points != want.Points || got.BlockCost != want.BlockCost ||
			got.ReplacesTasks != want.ReplacesTasks || got.Wilderness != want.Wilderness ||
			got.Locations != want.Locations || !reflect.DeepEqual(got.Bosses, want.Bosses) {
			t.Errorf("master %d: Go %+v, JSON %+v", id, got, want)
		}
	}
	for key, want := range doc.Bosses {
		id, _ := strconv.Atoi(key)
		if !reflect.DeepEqual(bossNames[id], want) {
			t.Errorf("boss %d: Go %v, JSON %v", id, bossNames[id], want)
		}
	}
	if len(doc.Bosses) != len(bossNames) {
		t.Errorf("bosses: JSON has %d, Go has %d", len(doc.Bosses), len(bossNames))
	}
	for key, want := range doc.TaskNPCs {
		id, _ := strconv.Atoi(key)
		if !reflect.DeepEqual(namedTaskNPCs[id], want) {
			t.Errorf("taskNpcs %d: Go %v, JSON %v", id, namedTaskNPCs[id], want)
		}
	}
	if len(doc.TaskNPCs) != len(namedTaskNPCs) {
		t.Errorf("taskNpcs: JSON has %d, Go has %d", len(doc.TaskNPCs), len(namedTaskNPCs))
	}
	for key, want := range doc.TaskQuests {
		id, _ := strconv.Atoi(key)
		got, ok := taskQuests[id]
		if !ok {
			t.Errorf("taskQuests %d missing from Go tables", id)
			continue
		}
		if !reflect.DeepEqual(got.Any, want.Any) || got.Started != want.Started {
			t.Errorf("taskQuests %d: Go %+v, JSON %+v", id, got, want)
		}
	}
	if len(doc.TaskQuests) != len(taskQuests) {
		t.Errorf("taskQuests: JSON has %d, Go has %d", len(doc.TaskQuests), len(taskQuests))
	}
	if len(doc.StreakMultipliers) != len(streakMultipliers) {
		t.Fatalf("streakMultipliers: JSON has %d, Go has %d", len(doc.StreakMultipliers), len(streakMultipliers))
	}
	for i, want := range doc.StreakMultipliers {
		if len(want) != 2 || streakMultipliers[i][0] != want[0] || streakMultipliers[i][1] != want[1] {
			t.Errorf("streakMultipliers[%d]: Go %v, JSON %v", i, streakMultipliers[i], want)
		}
	}
	if doc.FreeTasks != freeTasks {
		t.Errorf("freeTasks: Go %d, JSON %d", freeTasks, doc.FreeTasks)
	}
	if doc.CancelCost != jsonCancelCost {
		t.Errorf("cancelCost: Go %d, JSON %d", jsonCancelCost, doc.CancelCost)
	}
}

func TestJSONRoundTripAreas(t *testing.T) {
	var doc struct {
		Areas map[string]struct {
			Name  string   `json:"name"`
			Boxes [][4]int `json:"boxes"`
		} `json:"areas"`
	}
	loadJSON(t, "slayer-areas.json", &doc)
	if len(doc.Areas) != len(areaBoxes) {
		t.Fatalf("areas: JSON has %d, Go has %d", len(doc.Areas), len(areaBoxes))
	}
	for key, want := range doc.Areas {
		id, _ := strconv.Atoi(key)
		got, ok := areaBoxes[id]
		if !ok {
			t.Errorf("area %d missing from Go tables", id)
			continue
		}
		if got.Name != want.Name || !reflect.DeepEqual(got.Boxes, want.Boxes) {
			t.Errorf("area %d: Go %+v, JSON %+v", id, got, want)
		}
	}
	// The Slayer Tower's first box is the diary geometry's
	// floor (diary.go inSlayerTower).
	if tower, ok := areaBoxes[9]; !ok || len(tower.Boxes) == 0 || tower.Boxes[0] != [4]int{3400, 3530, 3450, 3580} {
		t.Errorf("area 9 first box = %v, want [3400 3530 3450 3580]", tower.Boxes)
	}
}

func TestJSONRoundTripFinishers(t *testing.T) {
	var doc struct {
		Finishers []struct {
			Names       []string `json:"names"`
			Threshold   int      `json:"threshold"`
			UnlockBit   int      `json:"unlockBit"`
			Items       []int    `json:"items"`
			Consumed    []int    `json:"consumed"`
			Sprays      []int    `json:"sprays"`
			EmptySpray  *int     `json:"emptySpray"`
			Weapons     []int    `json:"weapons"`
			Animation   int      `json:"animation"`
			WastedEarly bool     `json:"wastedEarly"`
			Finished    string   `json:"finished"`
			TooStrong   string   `json:"tooStrong"`
			LastLegs    string   `json:"lastLegs"`
			Empty       string   `json:"empty"`
		} `json:"finishers"`
		Fungicide int `json:"fungicide"`
	}
	loadJSON(t, "slayer-finishers.json", &doc)
	if len(doc.Finishers) != len(finisherRows) {
		t.Fatalf("finishers: JSON has %d, Go has %d", len(doc.Finishers), len(finisherRows))
	}
	for i, want := range doc.Finishers {
		got := finisherRows[i]
		emptySpray := 0
		if want.EmptySpray != nil {
			emptySpray = *want.EmptySpray
		}
		if !reflect.DeepEqual(got.Names, want.Names) || got.Threshold != want.Threshold ||
			got.UnlockBit != want.UnlockBit || !reflect.DeepEqual(got.Items, want.Items) ||
			!reflect.DeepEqual(got.Consumed, want.Consumed) || !reflect.DeepEqual(got.Sprays, want.Sprays) ||
			got.EmptySpray != emptySpray || !reflect.DeepEqual(got.Weapons, want.Weapons) ||
			got.Animation != want.Animation || got.WastedEarly != want.WastedEarly ||
			got.Finished != want.Finished || got.TooStrong != want.TooStrong ||
			got.LastLegs != want.LastLegs || got.Empty != want.Empty {
			t.Errorf("finisher %d: Go %+v, JSON %+v", i, got, want)
		}
	}
	if doc.Fungicide != fungicideItemID {
		t.Errorf("fungicide: Go %d, JSON %d", fungicideItemID, doc.Fungicide)
	}
}

func TestJSONRoundTripGear(t *testing.T) {
	var doc struct {
		Monsters []struct {
			Names               []string          `json:"names"`
			Protection          []string          `json:"protection"`
			Hit                 int               `json:"hit"`
			HitRange            *[2]int           `json:"hitRange"`
			HitHitpointsPercent float64           `json:"hitHitpointsPercent"`
			BypassPrayer        bool              `json:"bypassPrayer"`
			Drain               []string          `json:"drain"`
			DrainPercent        float64           `json:"drainPercent"`
			DrainTo             map[string]string `json:"drainTo"`
			DrainOfCurrent      bool              `json:"drainOfCurrent"`
			ForceChat           string            `json:"forceChat"`
		} `json:"monsters"`
		Immune struct {
			Names   []string `json:"names"`
			Weapons []string `json:"weapons"`
			Ammo    []string `json:"ammo"`
			Spells  []string `json:"spells"`
		} `json:"immune"`
		NeedsWorn []struct {
			Names []string `json:"names"`
			Worn  []string `json:"worn"`
		} `json:"needsWorn"`
		ThrallImmune []string `json:"thrallImmune"`
	}
	loadJSON(t, "slayer-gear.json", &doc)
	if len(doc.Monsters) != len(gearMonsters) {
		t.Fatalf("gear monsters: JSON has %d, Go has %d", len(doc.Monsters), len(gearMonsters))
	}
	for i, want := range doc.Monsters {
		got := gearMonsters[i]
		hitRange := [2]int{}
		hasHitRange := false
		if want.HitRange != nil {
			hitRange = *want.HitRange
			hasHitRange = true
		}
		if !reflect.DeepEqual(got.Names, want.Names) || !reflect.DeepEqual(got.Protection, want.Protection) ||
			got.Hit != want.Hit || got.HitRange != hitRange || got.HasHitRange != hasHitRange ||
			got.HitHitpointsPercent != want.HitHitpointsPercent || got.BypassPrayer != want.BypassPrayer ||
			!reflect.DeepEqual(got.Drain, want.Drain) || got.DrainPercent != want.DrainPercent ||
			!reflect.DeepEqual(got.DrainTo, want.DrainTo) || got.DrainOfCurrent != want.DrainOfCurrent ||
			got.ForceChat != want.ForceChat {
			t.Errorf("gear monster %d: Go %+v, JSON %+v", i, got, want)
		}
	}
	if !reflect.DeepEqual(gearImmune.Names, doc.Immune.Names) || !reflect.DeepEqual(gearImmune.Weapons, doc.Immune.Weapons) ||
		!reflect.DeepEqual(gearImmune.Ammo, doc.Immune.Ammo) || !reflect.DeepEqual(gearImmune.Spells, doc.Immune.Spells) {
		t.Errorf("gear immune: Go %+v, JSON %+v", gearImmune, doc.Immune)
	}
	if len(doc.NeedsWorn) != len(gearNeedsWorn) {
		t.Fatalf("gear needsWorn: JSON has %d, Go has %d", len(doc.NeedsWorn), len(gearNeedsWorn))
	}
	for i, want := range doc.NeedsWorn {
		if !reflect.DeepEqual(gearNeedsWorn[i].Names, want.Names) || !reflect.DeepEqual(gearNeedsWorn[i].Worn, want.Worn) {
			t.Errorf("gear needsWorn %d: Go %+v, JSON %+v", i, gearNeedsWorn[i], want)
		}
	}
	if !reflect.DeepEqual(gearThrallImmune, doc.ThrallImmune) {
		t.Errorf("gear thrallImmune: Go %v, JSON %v", gearThrallImmune, doc.ThrallImmune)
	}
}

func TestJSONRoundTripSuperiors(t *testing.T) {
	var doc struct {
		Chance        int               `json:"chance"`
		UnlockBit     int               `json:"unlockBit"`
		XPPerHitpoint int               `json:"xpPerHitpoint"`
		Message       string            `json:"message"`
		Uniques       []map[string]int  `json:"uniques"`
		Superiors     map[string]string `json:"superiors"`
	}
	loadJSON(t, "slayer-superiors.json", &doc)
	if len(doc.Superiors) != len(superiorPairs) {
		t.Fatalf("superiors: JSON has %d, Go has %d", len(doc.Superiors), len(superiorPairs))
	}
	for k, v := range doc.Superiors {
		if superiorPairs[k] != v {
			t.Errorf("superior %q: Go %q, JSON %q", k, superiorPairs[k], v)
		}
	}
	if doc.Chance != superiorChance {
		t.Errorf("superior chance: Go %d, JSON %d", superiorChance, doc.Chance)
	}
	if doc.UnlockBit != superiorUnlockBit {
		t.Errorf("superior unlockBit: Go %d, JSON %d", superiorUnlockBit, doc.UnlockBit)
	}
	if doc.XPPerHitpoint != superiorXPPerHitpoint {
		t.Errorf("superior xpPerHitpoint: Go %d, JSON %d", superiorXPPerHitpoint, doc.XPPerHitpoint)
	}
	if doc.Message != superiorMessage {
		t.Errorf("superior message: Go %q, JSON %q", superiorMessage, doc.Message)
	}
	if len(doc.Uniques) != len(superiorUniques) {
		t.Fatalf("superior uniques: JSON has %d tables, Go has %d", len(doc.Uniques), len(superiorUniques))
	}
	for i, want := range doc.Uniques {
		got := superiorUniques[i]
		if len(got) != len(want) {
			t.Errorf("superior uniques table %d: Go has %d entries, JSON has %d", i, len(got), len(want))
			continue
		}
		weights := make(map[string]int, len(got))
		for _, entry := range got {
			weights[entry.Name] = entry.Weight
		}
		if !reflect.DeepEqual(weights, want) {
			t.Errorf("superior uniques table %d: Go %v, JSON %v", i, weights, want)
		}
	}
}

// TestSlayerLevelsTable spot-checks the transcribed Slayer
// levels (levels.go, from monsters-complete.json): the
// definition Store has no level for these monsters, so the
// table is what gates the combat gate and the task-level
// scan. The banshee is 15, not 5 — the Phase 54 plan said 5
// from the task list and was corrected live.
func TestSlayerLevelsTable(t *testing.T) {
	if len(slayerLevels) != 317 {
		t.Errorf("slayerLevels has %d rows, want 317", len(slayerLevels))
	}
	for _, want := range []struct {
		id, level int
	}{
		{414, 15}, {412, 75}, {1047, 58}, {11239, 85},
		{410, 70}, {426, 55}, {406, 10}, {11238, 65},
	} {
		if got := npcSlayerLevel(want.id); got != want.level {
			t.Errorf("npcSlayerLevel(%d) = %d, want %d", want.id, got, want.level)
		}
	}
	for id, level := range slayerLevels {
		if level < 2 || level > 99 {
			t.Errorf("slayerLevels[%d] = %d, want 2..99", id, level)
		}
	}
	// Unknown monsters read 1 (the TS default).
	if got := npcSlayerLevel(99999); got != 1 {
		t.Errorf("npcSlayerLevel(99999) = %d, want 1", got)
	}
}
