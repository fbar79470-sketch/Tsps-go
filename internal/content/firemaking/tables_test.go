// Firemaking table tests: the transcribed rows resolve
// against the real rev-242 cache, and the fixture tables
// carry the spec values (XP tenths, levels, campfire ticks).
package firemaking

import (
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

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id, with a separate range per kind (the
// prayer fixture precedent). No live cache is involved.
type fixtureResolver struct {
	objs map[string]int
	locs map[string]int
	npcs map[string]int
}

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}

func (r fixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.locs[name]
	return id, ok, nil
}

func (r fixtureResolver) NpcID(name string) (int, bool, error) {
	id, ok := r.npcs[name]
	return id, ok, nil
}

func newFixtureResolver() fixtureResolver {
	objs := make(map[string]int)
	locs := make(map[string]int)
	npcs := make(map[string]int)
	for i, row := range logRows {
		objs[row.Obj] = 1000 + i
		locs[row.FireLoc] = 21000
	}
	for i, row := range colouredLogRows {
		objs[row.Obj] = 1100 + i
		objs[row.LighterObj] = 1200 + i
		locs[row.FireLoc] = 21100 + i
	}
	for j, anim := range tendingAnimationRows {
		if _, ok := objs[anim.Obj]; !ok {
			objs[anim.Obj] = 1400 + j
		}
	}
	for i, piece := range pyromancerRows {
		for j, obj := range piece.Objs {
			objs[obj] = 1300 + i*2 + j
		}
	}
	for i, pair := range campfireByFireRows {
		if _, ok := locs[pair.Fire]; !ok {
			locs[pair.Fire] = 21200 + i
		}
		locs[pair.Campfire] = 22000 + i
	}
	objs["tinderbox"] = 590
	objs["ashes"] = 592
	objs["cave_goblin_mining_helmet_lit"] = 5013
	objs["cave_goblin_mining_helmet_unlit"] = 5014
	locs["fire"] = 21000
	locs["forestry_fire"] = 22000
	// BarbarianPyres ids at their real rev-242 values, so
	// the pyre tests read like the upstream ones. The pyre
	// log rows share the logRows gamevals above.
	locs["brut_burned_ground"] = 25286
	locs["brut_funeral_pyre3"] = 25265
	locs["brut_funeral_pyre3_bones"] = 25266
	locs["brut_funeral_pyre3_fire"] = 25267
	locs["brut_pyre_boat_station_launched"] = 25293
	objs["brut_barbarian_bones"] = 11338
	objs["brut_barbarian_bones_bad"] = 11337
	npcs["brut_angry_spirit_bad"] = 5566
	return fixtureResolver{objs: objs, locs: locs, npcs: npcs}
}

// fixtureID returns the fixture id for an obj gameval.
func fixtureID(obj string) int {
	return newFixtureResolver().objs[obj]
}

// fixtureLocID returns the fixture id for a loc gameval.
func fixtureLocID(loc string) int {
	return newFixtureResolver().locs[loc]
}

// loadFixtureTables loads the tables over the fixture
// resolver.
func loadFixtureTables(t *testing.T) *Tables {
	t.Helper()
	tables, err := Load(newFixtureResolver())
	if err != nil {
		t.Fatalf("Load(fixture) = %v", err)
	}
	return tables
}

func TestLogRowCount(t *testing.T) {
	if len(logRows) != 17 {
		t.Errorf("log rows = %d, want 17 (Logs.Firemaking.js:1061-1077)", len(logRows))
	}
	if len(colouredLogRows) != 5 {
		t.Errorf("coloured rows = %d, want 5 (Logs.Firemaking.js:1145-1149)", len(colouredLogRows))
	}
	if len(tendingAnimationRows) != 17 {
		t.Errorf("tending animations = %d, want 17 (Logs.Firemaking.js:1097-1108)", len(tendingAnimationRows))
	}
	if len(pyromancerRows) != 4 {
		t.Errorf("pyromancer rows = %d, want 4 (Logs.Firemaking.js:1111-1114)", len(pyromancerRows))
	}
	if len(campfireByFireRows) != 6 {
		t.Errorf("campfire mappings = %d, want 6 (Logs.Firemaking.js:1155-1160)", len(campfireByFireRows))
	}
}

func TestLoadFromCacheReal(t *testing.T) {
	tables, defs := loadRealTables(t)
	if len(tables.Logs) != 17 {
		t.Errorf("logs = %d, want 17", len(tables.Logs))
	}
	if len(tables.Coloured) != 5 {
		t.Errorf("coloured = %d, want 5", len(tables.Coloured))
	}
	if len(tables.ByID) != 22 {
		t.Errorf("ByID = %d, want 22", len(tables.ByID))
	}
	// Spot values against the TS table: ids resolve to the
	// known rev-242 ids, XP is in tenths, levels match.
	checks := []struct {
		obj   string
		id    int
		xp    int
		level int
		dur   int
		burn  int
	}{
		{"logs", 1511, 400, 1, 102, 3},
		{"oak_logs", 1521, 600, 15, 109, 10},
		{"willow_logs", 1519, 900, 30, 116, 17},
		{"magic_logs", 1513, 3038, 75, 137, 38},
		{"redwood_logs", 19669, 3500, 90, 144, 45},
	}
	for _, c := range checks {
		id, ok, err := defs.GetObjId(c.obj)
		if err != nil || !ok {
			t.Fatalf("GetObjId(%q) = %d, %v, %v", c.obj, id, ok, err)
		}
		if id != c.id {
			t.Errorf("GetObjId(%q) = %d, want %d", c.obj, id, c.id)
		}
		row := tables.LogByID(id)
		if row == nil {
			t.Fatalf("LogByID(%d %q) = nil", id, c.obj)
		}
		if row.XPTenths != c.xp || row.RequiredLevel != c.level ||
			row.CampfireDurationTicks != c.dur || row.CampfireBurnTicks != c.burn {
			t.Errorf("row %q = xp %d level %d dur %d burn %d, want %d/%d/%d/%d",
				c.obj, row.XPTenths, row.RequiredLevel, row.CampfireDurationTicks,
				row.CampfireBurnTicks, c.xp, c.level, c.dur, c.burn)
		}
	}
	// Kindling has NO cache gameval (itemIDConstants): the
	// resolved row id must be 20799 and the cache item must
	// read "Kindling" (ItemIdentifiers.ts:19146).
	kindling := tables.LogByID(20799)
	if kindling == nil || kindling.Name != "kindling" ||
		kindling.XPTenths != 480 || kindling.RequiredLevel != 1 {
		t.Errorf("kindling row = %+v, want id 20799 xp 480 level 1", kindling)
	}
	if it := defs.GetItem(20799); it == nil || it.Name != "Kindling" {
		t.Errorf("GetItem(20799) = %+v, want \"Kindling\"", it)
	}
	// Coloured logs: 50 XP (500 tenths), level 1, members
	// branches; firelighters map to their coloured row.
	for _, c := range []struct {
		obj, lighter, fire    string
		id, lighterID, fireID int
	}{
		{"red_logs", "gnomish_firelighter_red", "red_fire", 7404, 7329, 26186},
		{"green_logs", "gnomish_firelighter_green", "green_fire", 7405, 7330, 26575},
		{"blue_logs", "gnomish_firelighter_blue", "blue_fire", 7406, 7331, 26576},
		{"white_logs", "trail_gnomish_firelighter_white", "trail_white_fire", 10328, 10327, 20000},
		{"purple_logs", "trail_gnomish_firelighter_purple", "trail_purple_fire", 10329, 10326, 20001},
	} {
		row := tables.LogByID(c.id)
		if row == nil {
			t.Fatalf("LogByID(%d %q) = nil", c.id, c.obj)
		}
		if row.XPTenths != 500 || row.RequiredLevel != 1 || row.Colour == "" {
			t.Errorf("coloured row %q = xp %d level %d colour %q, want 500/1/non-empty",
				c.obj, row.XPTenths, row.RequiredLevel, row.Colour)
		}
		if row.FireID != c.fireID {
			t.Errorf("coloured row %q FireID = %d, want %d", c.obj, row.FireID, c.fireID)
		}
		if got := tables.Firelighter[c.lighterID]; got != row {
			t.Errorf("Firelighter[%d] = %v, want the %q row", c.lighterID, got, c.obj)
		}
	}
	if tables.TinderboxID != 590 {
		t.Errorf("TinderboxID = %d, want 590", tables.TinderboxID)
	}
	if tables.AshesID != 592 {
		t.Errorf("AshesID = %d, want 592", tables.AshesID)
	}
	if tables.MiningHelmetID != 5013 || tables.MiningHelmetUnlitID != 5014 {
		t.Errorf("mining helmet ids = %d/%d, want 5013/5014",
			tables.MiningHelmetID, tables.MiningHelmetUnlitID)
	}
	if tables.FireID != 26185 {
		t.Errorf("FireID = %d, want 26185 (TS FIRE_23, gameval fire)", tables.FireID)
	}
	if tables.CampfireID != 49927 {
		t.Errorf("CampfireID = %d, want 49927", tables.CampfireID)
	}
	if got := tables.CampfireForFire(26186); got != 49928 {
		t.Errorf("CampfireForFire(red_fire) = %d, want 49928", got)
	}
	if len(tables.AllLogIDs()) != 22 {
		t.Errorf("AllLogIDs = %d, want 22", len(tables.AllLogIDs()))
	}
	// Pyromancer pieces resolve to the known ids.
	for _, c := range []struct {
		obj string
		id  int
	}{
		{"pyromancer_hood", 20708}, {"placeholder_pyromancer_hood", 20709},
		{"pyromancer_top", 20704}, {"placeholder_pyromancer_top", 20705},
		{"pyromancer_bottom", 20706}, {"placeholder_pyromancer_bottom", 20707},
		{"pyromancer_boots", 20710}, {"placeholder_pyromancer_boots", 20711},
	} {
		id, ok, err := defs.GetObjId(c.obj)
		if err != nil || !ok || id != c.id {
			t.Fatalf("GetObjId(%q) = %d, %v, %v, want %d", c.obj, id, ok, err, c.id)
		}
	}
	// Tending animations resolve per log.
	for _, c := range []struct {
		obj string
		seq int
	}{
		{"logs", 10565}, {"willow_logs", 10572}, {"magic_logs", 10566},
		{"jatoba_logs", 13666}, {"rosewood_logs", 13669},
	} {
		id, _, _ := defs.GetObjId(c.obj)
		if got := tables.TendingAnimations[id]; got != c.seq {
			t.Errorf("TendingAnimations[%q] = %d, want %d", c.obj, got, c.seq)
		}
	}
}

func TestLoadFixtureTables(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(tables.Logs) != 17 || len(tables.ByID) != 22 {
		t.Fatalf("fixture tables: logs=%d ByID=%d, want 17/22", len(tables.Logs), len(tables.ByID))
	}
	if tables.LogsID() != fixtureID("logs") {
		t.Errorf("LogsID = %d, want %d", tables.LogsID(), fixtureID("logs"))
	}
	if tables.TinderboxID != 590 || tables.AshesID != 592 {
		t.Errorf("tinderbox/ashes = %d/%d, want 590/592", tables.TinderboxID, tables.AshesID)
	}
	if !tables.IsFireOrCampfire(fixtureLocID("fire")) ||
		!tables.IsFireOrCampfire(fixtureLocID("forestry_fire_green")) ||
		tables.IsFireOrCampfire(999999) {
		t.Errorf("IsFireOrCampfire mismatch: fire=%v campfire=%v other=%v",
			tables.IsFireOrCampfire(fixtureLocID("fire")),
			tables.IsFireOrCampfire(fixtureLocID("forestry_fire_green")),
			tables.IsFireOrCampfire(999999))
	}
	if got := tables.CampfireForFire(fixtureLocID("green_fire")); got != fixtureLocID("forestry_fire_green") {
		t.Errorf("CampfireForFire(green_fire) = %d, want %d", got, fixtureLocID("forestry_fire_green"))
	}
	if got := tables.CampfireForFire(999999); got != fixtureLocID("forestry_fire") {
		t.Errorf("CampfireForFire(unknown) = %d, want the ordinary campfire %d", got, fixtureLocID("forestry_fire"))
	}
}

func TestLoadMissingGamevalFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.objs, "magic_logs")
	delete(r.locs, "red_fire")
	if _, err := Load(r); err == nil {
		t.Fatal("Load with missing gamevals must fail")
	} else {
		t.Logf("Load error (expected): %v", err)
	}
}

func TestSuccessChanceCurve(t *testing.T) {
	cases := []struct {
		level int
		want  int
	}{
		{1, 65}, {2, 70}, {10, 106}, {20, 152}, {42, 252}, {43, 256}, {50, 256}, {99, 256},
	}
	for _, c := range cases {
		if got := lightingSuccessNumerator(c.level); got != c.want {
			t.Errorf("lightingSuccessNumerator(%d) = %d, want %d", c.level, got, c.want)
		}
	}
	// The pre-cap curve at 99 is 513/256 (TS :133-137).
	if got := int(65 + (99-1)*448/98); got != 513 {
		t.Errorf("pre-cap successes at 99 = %d, want 513", got)
	}
	if got := lightingSuccessChance(1); got != 65.0/256 {
		t.Errorf("lightingSuccessChance(1) = %v, want 65/256", got)
	}
	if got := lightingSuccessChance(43); got != 1 {
		t.Errorf("lightingSuccessChance(43) = %v, want 1", got)
	}
}

func TestLightingLevelBowCap(t *testing.T) {
	tables := loadFixtureTables(t)
	log := tables.LogByID(fixtureID("magic_logs"))
	if got := lightingLevel(log, false); got != 75 {
		t.Errorf("lightingLevel(magic, tinderbox) = %d, want 75", got)
	}
	if got := lightingLevel(log, true); got != 95 {
		t.Errorf("lightingLevel(magic, bow) = %d, want 95", got)
	}
	redwood := tables.LogByID(fixtureID("redwood_logs"))
	if got := lightingLevel(redwood, true); got != 99 {
		t.Errorf("lightingLevel(redwood, bow) = %d, want 99 (cap)", got)
	}
	if got := lightingLevel(nil, true); got != 0 {
		t.Errorf("lightingLevel(nil) = %d, want 0", got)
	}
}

func TestCampfireTickMath(t *testing.T) {
	tables := loadFixtureTables(t)
	logs := tables.LogByID(fixtureID("logs"))
	if got := createCampfireTicks(logs); got != 102 {
		t.Errorf("createCampfireTicks(logs) = %d, want 102", got)
	}
	if got := extendCampfireTicks(290, logs); got != 293 {
		t.Errorf("extendCampfireTicks(290, logs) = %d, want 293", got)
	}
	if got := extendCampfireTicks(299, logs); got != 300 {
		t.Errorf("extendCampfireTicks(299, logs) = %d, want 300 (cap)", got)
	}
	if got := extendCampfireTicks(300, logs); got != 300 {
		t.Errorf("extendCampfireTicks(300, logs) = %d, want 300", got)
	}
	magic := tables.LogByID(fixtureID("magic_logs"))
	if got := createCampfireTicks(magic); got != 137 {
		t.Errorf("createCampfireTicks(magic) = %d, want 137", got)
	}
	if got := createCampfireTicks(nil); got != 0 {
		t.Errorf("createCampfireTicks(nil) = %d, want 0", got)
	}
}

func TestCampfireCheckTierMessages(t *testing.T) {
	cases := []struct {
		ticks int
		want  string
	}{
		{0, "The embers glow softly."},
		{58, "The embers glow softly."},
		{59, "The flames flicker gently."},
		{118, "The flames flicker gently."},
		{119, "The fire burns steadily."},
		{178, "The fire burns steadily."},
		{179, "The fire burns brightly."},
		{238, "The fire burns brightly."},
		{239, "The roaring fire crackles invitingly."},
		{300, "The roaring fire crackles invitingly."},
	}
	for _, c := range cases {
		if got := campfireCheckMessage(c.ticks); got != c.want {
			t.Errorf("campfireCheckMessage(%d) = %q, want %q", c.ticks, got, c.want)
		}
	}
}
