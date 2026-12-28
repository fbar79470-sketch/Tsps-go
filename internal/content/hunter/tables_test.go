package hunter

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"osrs-go-server/internal/cache"
)

// Tables tests: the transcribed tables round-tripped against
// the upstream sources (the Phase 33/54/59 precedent) —
// Data.Hunter.js rows plus all seven data JSONs — and
// load-proven resolution against the real rev-242 cache with
// ids pinned from the TS identifiers.

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	return "/home/hatch/tsps-bfd81e3/server/plugins/skills/data"
}

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the farming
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

func readJSON(t *testing.T, name string, dst any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir(), name))
	if err != nil {
		t.Skipf("upstream data absent (%v)", err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// ---- Data.Hunter.js round-trips ----

func TestTrapDefs(t *testing.T) {
	if got := len(trapDefs); got != 12 {
		t.Fatalf("trapDefs: got %d rows, want 12", got)
	}
	byKey := map[string]trapDef{}
	for _, d := range trapDefs {
		byKey[d.Key] = d
	}
	if d := byKey["bird"]; d.Level != 1 || d.Item != "BIRD_SNARE" || d.LayTicks != 3 {
		t.Errorf("bird trap: %+v", d)
	}
	if d := byKey["box"]; d.Level != 27 || d.LayTicks != 2 || d.ResetLayTicks != 3 || d.LureTicks != 3 {
		t.Errorf("box trap: %+v", d)
	}
	if d := byKey["magic"]; d.Level != 71 || d.Item != "MAGIC_BOX" || d.LureRange != 2 {
		t.Errorf("magic trap: %+v", d)
	}
	if d := byKey["deadfall"]; d.Level != 23 || !d.Knife || !d.Logs || d.Max != 2 {
		t.Errorf("deadfall trap: %+v", d)
	}
	if d := byKey["pit"]; d.Level != 31 || d.DismantleTicks != 1 || d.CaughtSuffix != "!" {
		t.Errorf("pit trap: %+v", d)
	}
	if d := byKey["orange"]; d.Bait != "MARRENTILL_TAR" || d.Tree != "hunting_sapling_up_orange" {
		t.Errorf("orange trap: %+v", d)
	}
	if d := byKey["tecu"]; d.Level != 79 || !d.NoBait || !d.NoSmoke {
		t.Errorf("tecu trap: %+v", d)
	}
	if d := byKey["monkey"]; d.Level != 60 || d.Max != 1 || len(d.Inputs) != 1 || d.Inputs[0].Item != "BANANA" {
		t.Errorf("monkey trap: %+v", d)
	}
	if d := byKey["rabbit"]; d.Level != 27 || d.Item != "RABBIT_SNARE" {
		t.Errorf("rabbit trap: %+v", d)
	}
}

func TestCreatureDefs(t *testing.T) {
	if got := len(creatureDefs); got != 27 {
		t.Fatalf("creatureDefs: got %d rows, want 27", got)
	}
	byNPC := map[string]creatureDef{}
	for _, d := range creatureDefs {
		byNPC[d.NPC] = d
	}
	if d := byNPC["CRIMSON_SWIFT"]; d.Level != 1 || d.XP != 34 || d.Low != 100 || d.High != 420 {
		t.Errorf("crimson swift: %+v", d)
	}
	if d := byNPC["BLACK_CHINCHOMPA"]; d.Level != 73 || d.XP != 315 || d.Low != -78 {
		t.Errorf("black chinchompa: %+v", d)
	}
	if d := byNPC["SABRE_TOOTHED_KEBBIT"]; d.Low != -434 || d.High != 820 {
		t.Errorf("sabre-toothed kebbit: %+v", d)
	}
	if d := byNPC["SUNLIGHT_ANTELOPE"]; len(d.Loot) != 5 || d.Loot[4].Min != 2 || d.Loot[4].Max != 6 {
		t.Errorf("sunlight antelope loot: %+v", d.Loot)
	}
	if d := byNPC["MANIACAL_MONKEY_3"]; d.XP != 1000 || d.Trap != "monkey" {
		t.Errorf("maniacal monkey: %+v", d)
	}
}

func TestButterflyDefs(t *testing.T) {
	if got := len(butterflyDefs); got != 6 {
		t.Fatalf("butterflyDefs: got %d rows, want 6", got)
	}
	byNPC := map[string]butterflyDef{}
	for _, d := range butterflyDefs {
		byNPC[d.NPC] = d
	}
	if d := byNPC["RUBY_HARVEST"]; d.Level != 15 || d.Hands != 25 || d.Boost != "Attack" {
		t.Errorf("ruby harvest: %+v", d)
	}
	if d := byNPC["SUNLIGHT_MOTH"]; d.Boost != "restore" || d.HandsLow != 20 || d.HandsHigh != 296 {
		t.Errorf("sunlight moth: %+v", d)
	}
	if d := byNPC["MOONLIGHT_MOTH"]; d.Low != 0 || d.High != 276 || d.HandsHigh != 286 {
		t.Errorf("moonlight moth: %+v", d)
	}
}

func TestImplingDefs(t *testing.T) {
	if got := len(implingDefs); got != 12 {
		t.Fatalf("implingDefs: got %d rows, want 12", got)
	}
	byKey := map[string]implingDef{}
	for _, d := range implingDefs {
		byKey[d.Key] = d
	}
	if d := byKey["BABY"]; d.Level != 17 || d.XP != 20 {
		t.Errorf("baby impling: %+v", d)
	}
	if d := byKey["LUCKY"]; d.Level != 89 || d.Hands != 99 || d.XP != 380 {
		t.Errorf("lucky impling: %+v", d)
	}
	if d := byKey["CRYSTAL"]; d.Level != 80 || d.PuroXP != 280 {
		t.Errorf("crystal impling: %+v", d)
	}
}

func TestFalconryBirdhouseAerialDefs(t *testing.T) {
	if got := len(falconryDefs); got != 3 {
		t.Errorf("falconryDefs: got %d rows, want 3", got)
	}
	if d := falconryDefs[2]; d.NPC != "DASHING_KEBBIT" || d.Meat != "RAW_DASHING_KEBBIT" {
		t.Errorf("dashing kebbit: %+v", d)
	}
	if got := len(birdhouseDefs); got != 9 {
		t.Errorf("birdhouseDefs: got %d rows, want 9", got)
	}
	if d := birdhouseDefs[8]; d.Item != "REDWOOD_BIRD_HOUSE" || d.Level != 89 || d.XP != 1200 {
		t.Errorf("redwood birdhouse: %+v", d)
	}
	if got := len(aerialFishDefs); got != 4 {
		t.Errorf("aerialFishDefs: got %d rows, want 4", got)
	}
	if d := aerialFishDefs[3]; d.Item != "GREATER_SIREN" || d.Hunter != 87 || d.Fishing != 91 {
		t.Errorf("greater siren: %+v", d)
	}
	if len(catchLines) != 3 {
		t.Errorf("catchLines: got %d keys, want 3", len(catchLines))
	}
}

// ---- JSON round-trips ----

func TestHerbiboarRoundTrip(t *testing.T) {
	var doc struct {
		Starts [][2]int          `json:"starts"`
		Ends   [][2]int          `json:"ends"`
		Edges  []json.RawMessage `json:"edges"`
	}
	readJSON(t, "herbiboar-data.json", &doc)
	if len(herbiboarStarts) != len(doc.Starts) || len(herbiboarEnds) != len(doc.Ends) || len(herbiboarEdges) != len(doc.Edges) {
		t.Fatalf("herbiboar: generated starts/ends/edges %d/%d/%d, JSON %d/%d/%d",
			len(herbiboarStarts), len(herbiboarEnds), len(herbiboarEdges),
			len(doc.Starts), len(doc.Ends), len(doc.Edges))
	}
	if len(herbiboarStarts) != 5 || len(herbiboarEnds) != 9 || len(herbiboarEdges) != 24 {
		t.Errorf("herbiboar counts: starts %d, ends %d, edges %d (want 5/9/24)",
			len(herbiboarStarts), len(herbiboarEnds), len(herbiboarEdges))
	}
	for i, p := range doc.Starts {
		if herbiboarStarts[i] != p {
			t.Errorf("herbiboar start %d: got %v, want %v", i, herbiboarStarts[i], p)
		}
	}
}

func TestImplingLootRoundTrip(t *testing.T) {
	var doc map[string][]json.RawMessage
	readJSON(t, "impling-loot.json", &doc)
	if len(implingLootTables) != len(doc) {
		t.Fatalf("impling loot: generated %d tables, JSON %d", len(implingLootTables), len(doc))
	}
	byKey := map[string]lootTable{}
	for _, tb := range implingLootTables {
		byKey[tb.Key] = tb
	}
	for key, rows := range doc {
		if len(byKey[key].Rows) != len(rows) {
			t.Errorf("impling loot %s: generated %d rows, JSON %d", key, len(byKey[key].Rows), len(rows))
		}
	}
	if len(byKey) != 11 {
		t.Errorf("impling loot: %d species, want 11", len(byKey))
	}
	// The BABY table carries the one null (empty) row.
	empty := 0
	for _, r := range byKey["BABY"].Rows {
		if r.Item == "" {
			empty++
		}
	}
	if empty != 1 {
		t.Errorf("baby impling loot: %d empty rows, want 1", empty)
	}
	for _, key := range []string{"BABY", "DRAGON"} {
		if n := len(byKey[key].Rows); n < 18 || n > 20 {
			t.Errorf("impling loot %s: %d rows, want 18-20", key, n)
		}
	}
	// LUCKY has no impling-loot table: its loot is the
	// lucky-loot tiers (lucky-loot.json).
	if _, ok := byKey["LUCKY"]; ok {
		t.Errorf("impling loot has a LUCKY table, want none")
	}
}

func TestImplingSpawnsRoundTrip(t *testing.T) {
	var doc struct {
		Points     [][2]int                  `json:"points"`
		Prifddinas [2]int                    `json:"prifddinas"`
		Tables     map[string]map[string]int `json:"tables"`
	}
	readJSON(t, "impling-spawns.json", &doc)
	if len(implingSpawnPoints) != len(doc.Points) {
		t.Errorf("impling spawn points: generated %d, JSON %d", len(implingSpawnPoints), len(doc.Points))
	}
	if len(implingSpawnPoints) != 31 {
		t.Errorf("impling spawn points: %d, want 31", len(implingSpawnPoints))
	}
	if implingSpawnPrifddinas != doc.Prifddinas {
		t.Errorf("prifddinas: got %v, want %v", implingSpawnPrifddinas, doc.Prifddinas)
	}
	if len(implingSpawnTables) != len(doc.Tables) {
		t.Errorf("impling spawn tables: generated %d, JSON %d", len(implingSpawnTables), len(doc.Tables))
	}
	for _, key := range []string{"low", "mid", "high"} {
		weights := map[string]int{}
		for _, tb := range implingSpawnTables {
			if tb.Key == key {
				weights = tb.Weights
			}
		}
		if !maps.Equal(weights, doc.Tables[key]) {
			t.Errorf("impling spawn table %s mismatch", key)
		}
	}
}

func TestLuckyLootRoundTrip(t *testing.T) {
	var doc map[string][]json.RawMessage
	readJSON(t, "lucky-loot.json", &doc)
	want := map[string]int{"easy": 211, "medium": 192, "hard": 235, "elite": 182, "master": 173}
	byKey := map[string]lootTable{}
	for _, tb := range luckyLootTables {
		byKey[tb.Key] = tb
	}
	for key, n := range want {
		if len(byKey[key].Rows) != n || len(doc[key]) != n {
			t.Errorf("lucky loot %s: generated %d, JSON %d, want %d", key, len(byKey[key].Rows), len(doc[key]), n)
		}
	}
}

func TestSackLootRoundTrip(t *testing.T) {
	var doc map[string][]json.RawMessage
	readJSON(t, "sack-loot.json", &doc)
	want := map[string]int{"basic": 6, "adept": 10, "expert": 13, "master": 13}
	byKey := map[string]lootTable{}
	for _, tb := range sackLootTables {
		byKey[tb.Key] = tb
	}
	for key, n := range want {
		if len(byKey[key].Rows) != n || len(doc[key]) != n {
			t.Errorf("sack loot %s: generated %d, JSON %d, want %d", key, len(byKey[key].Rows), len(doc[key]), n)
		}
	}
}

func TestRumourRoundTrip(t *testing.T) {
	var doc []struct {
		Name    string `json:"name"`
		NPC     string `json:"npc"`
		Level   int    `json:"level"`
		Part    string `json:"part"`
		Masters []int  `json:"masters"`
	}
	readJSON(t, "rumour-data.json", &doc)
	if len(rumourTaskRows) != len(doc) {
		t.Fatalf("rumours: generated %d rows, JSON %d", len(rumourTaskRows), len(doc))
	}
	if len(doc) != 28 {
		t.Errorf("rumours: %d rows, want 28", len(doc))
	}
	for i, r := range doc {
		if got := rumourTaskRows[i]; got.Name != r.Name || got.NPC != r.NPC || got.Level != r.Level || got.Part != r.Part {
			t.Errorf("rumour %d: got %+v, want %+v", i, got, r)
		}
	}
}

func TestTrackingRoundTrip(t *testing.T) {
	var doc struct {
		Creatures map[string]struct {
			Level  int      `json:"level"`
			XP     float64  `json:"xp"`
			Loot   []string `json:"loot"`
			Limit  int      `json:"limit"`
			Finals [][3]int `json:"finals"`
		} `json:"creatures"`
		Segments []struct {
			Kebbit   string  `json:"kebbit"`
			Varbit   int     `json:"varbit"`
			Start    [3]int  `json:"start"`
			End      [3]int  `json:"end"`
			Burrow   bool    `json:"burrow"`
			Inverted bool    `json:"inverted"`
			Trigger  *[3]int `json:"trigger"`
			Tunnel   bool    `json:"tunnel"`
		} `json:"segments"`
	}
	readJSON(t, "tracking-data.json", &doc)
	if len(trackingCreatureRows) != len(doc.Creatures) {
		t.Fatalf("tracking creatures: generated %d, JSON %d", len(trackingCreatureRows), len(doc.Creatures))
	}
	if len(trackingCreatureRows) != 5 {
		t.Errorf("tracking creatures: %d, want 5", len(trackingCreatureRows))
	}
	if len(trackingSegmentRows) != len(doc.Segments) {
		t.Fatalf("tracking segments: generated %d, JSON %d", len(trackingSegmentRows), len(doc.Segments))
	}
	if len(doc.Segments) != 75 {
		t.Errorf("tracking segments: %d, want 75", len(doc.Segments))
	}
	tunnels, triggers := 0, 0
	for _, s := range doc.Segments {
		if s.Tunnel {
			tunnels++
		}
		if s.Trigger != nil {
			triggers++
		}
	}
	if tunnels != 5 || triggers != 8 {
		t.Errorf("tracking segments: %d tunnel / %d trigger, want 5/8", tunnels, triggers)
	}
	for i, s := range doc.Segments {
		got := trackingSegmentRows[i]
		if got.Kebbit != s.Kebbit || got.Varbit != s.Varbit || got.Start != s.Start || got.End != s.End ||
			got.Burrow != s.Burrow || got.Inverted != s.Inverted || got.Tunnel != s.Tunnel ||
			got.HasTrigger != (s.Trigger != nil) {
			t.Errorf("tracking segment %d: got %+v, want %+v", i, got, s)
		}
	}
}

// ---- load against the real cache ----

func TestLoadFromCacheReal(t *testing.T) {
	tables, defs := loadRealTables(t)
	if len(tables.Traps) != 12 {
		t.Errorf("traps: %d, want 12", len(tables.Traps))
	}
	if len(tables.Creatures) != 27 {
		t.Errorf("creatures: %d, want 27", len(tables.Creatures))
	}
	if len(tables.Butterflies) != 6 {
		t.Errorf("butterflies: %d, want 6", len(tables.Butterflies))
	}
	if len(tables.Implings) != 12 {
		t.Errorf("implings: %d, want 12", len(tables.Implings))
	}
	if len(tables.Falconry) != 3 {
		t.Errorf("falconry: %d, want 3", len(tables.Falconry))
	}
	if len(tables.Birdhouses) != 9 {
		t.Errorf("birdhouses: %d, want 9", len(tables.Birdhouses))
	}
	if len(tables.AerialFish) != 4 {
		t.Errorf("aerial fish: %d, want 4", len(tables.AerialFish))
	}
	if len(tables.HerbiboarEdges) != 24 {
		t.Errorf("herbiboar edges: %d, want 24", len(tables.HerbiboarEdges))
	}
	if len(tables.TrackingSegments) != 75 {
		t.Errorf("tracking segments: %d, want 75", len(tables.TrackingSegments))
	}
	if len(tables.RumourTasks) != 28 {
		t.Errorf("rumour tasks: %d, want 28", len(tables.RumourTasks))
	}
	// Pinned TS ids (NpcIdentifiers / ItemIdentifiers), resolved
	// through the alias map the loader uses — the lower-cased
	// TS name is not the rev-242 gameval (e.g.
	// guild_hunter_headwear -> hg_hunter_hood).
	pinObj := func(tsName string, want int) {
		t.Helper()
		gv, ok := itemGamevals[tsName]
		if !ok {
			gv = tsName
		}
		id, ok, _ := defs.GetObjId(gv)
		if !ok || id != want {
			t.Errorf("obj %s (%s): got %d (ok %v), want %d", tsName, gv, id, ok, want)
		}
	}
	pinObj("hammer", 2347)
	pinObj("knife", 946)
	pinObj("imcando_hammer", 25644)
	pinObj("guild_hunter_headwear", 29263)
	pinObj("guild_hunter_top", 29265)
	if gv, ok := npcGamevals["baby_impling"]; !ok {
		t.Errorf("no npc alias for baby_impling")
	} else if id, ok, _ := defs.GetNpcId(gv); !ok || id != 1635 {
		t.Errorf("npc baby_impling (%s): got %d (ok %v), want 1635", gv, id, ok)
	}
	// The baby impling row resolves both NPC variants.
	baby := tables.ImplingByKey["BABY"]
	if baby == nil {
		t.Fatalf("no BABY impling row")
	}
	found := map[int]bool{}
	for _, id := range baby.NPCs {
		found[id] = true
	}
	if !found[1635] || !found[1645] {
		t.Errorf("baby impling NPCs: %v, want 1635 and 1645", baby.NPCs)
	}
	// Earth/essence respawn 50 ticks, the rest 7.
	for _, row := range tables.Implings {
		want := 7
		if row.Key == "EARTH" || row.Key == "ESSENCE" {
			want = 50
		}
		if row.PuroRespawn != want {
			t.Errorf("impling %s puro respawn: got %d, want %d", row.Key, row.PuroRespawn, want)
		}
	}
	// The empty (null) impling-loot row resolves to item -1.
	empty := 0
	for _, r := range tables.ImplingLoot["BABY"] {
		if r.ItemID == -1 {
			empty++
		}
	}
	if empty != 1 {
		t.Errorf("baby impling loot: %d empty rows, want 1", empty)
	}
	// Tools and outfit resolve.
	for i, id := range tables.HammerIDs {
		if id <= 0 {
			t.Errorf("hammer id %d: %d", i, id)
		}
	}
	for i, id := range tables.KnifeIDs {
		if id <= 0 {
			t.Errorf("knife id %d: %d", i, id)
		}
	}
	if tables.GuildHunterHeadwear <= 0 || tables.GuildHunterTop <= 0 ||
		tables.GuildHunterLegs <= 0 || tables.GuildHunterBoots <= 0 {
		t.Errorf("guild hunter outfit ids: %d/%d/%d/%d",
			tables.GuildHunterHeadwear, tables.GuildHunterTop,
			tables.GuildHunterLegs, tables.GuildHunterBoots)
	}
	if tables.AerialFishingSpot <= 0 {
		t.Errorf("aerial fishing spot: %d", tables.AerialFishingSpot)
	}
	// Release lines: ferret, lizard, salamanders (incl. adult tecu).
	if len(tables.ReleaseLines) < 6 {
		t.Errorf("release lines: %d entries, want >= 6", len(tables.ReleaseLines))
	}
}

func TestLoadFromCacheNilDefs(t *testing.T) {
	tables, err := LoadFromCache(nil)
	if err != nil {
		t.Fatalf("nil defs: %v", err)
	}
	if tables == nil || len(tables.Traps) != 0 {
		t.Errorf("nil defs: expected empty tables, got %+v", tables)
	}
}
