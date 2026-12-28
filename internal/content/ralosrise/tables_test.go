// Ralos' Rise table tests: the transcribed rows round-trip
// through Load, resolve against the real rev-242 cache,
// and the bowl multiloc flips its options on the charge
// varbit through the definition Store (the production
// ObjectForPlayer path).
package ralosrise

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"
const seedDefinitionsPath = "../../../data/definitions"

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id, with a separate range per kind
// (the prayer fixture precedent), plus the cache display
// names the breakable derivation reads.
type fixtureResolver struct {
	objs     map[string]int
	locs     map[string]int
	seqs     map[string]int
	varbits  map[string]int
	names    map[int]string // item id → cache display name
	objNames map[int]string // item id → gameval (for name lookups in tests)
}

// fixtureItemNames are the cache display names of the
// breakable items (the names the chisel hooks register
// under), including the collisions: plain and blessed
// dagannoth bones share "Dagannoth bones", and the three
// statuettes share "Blessed bone statuette".
var fixtureItemNames = map[string]string{
	"blessed_bones":                 "Blessed bones",
	"blessed_bat_bones":             "Blessed bat bones",
	"blessed_alan_bones":            "Alan's blessed bones",
	"blessed_big_bones":             "Blessed big bones",
	"blessed_zogre_bones":           "Blessed zogre bones",
	"blessed_babywyrm_bones":        "Blessed baby wyrm bones",
	"blessed_babydragon_bones":      "Blessed baby dragon bones",
	"blessed_wyrm_bones":            "Blessed wyrm bones",
	"blessed_strykewyrm_bones":      "Blessed strykewyrm bones",
	"blessed_dragon_bones":          "Blessed dragon bones",
	"blessed_wyvern_bones":          "Blessed wyvern bones",
	"blessed_drake_bones":           "Blessed drake bones",
	"blessed_fayrg_bones":           "Blessed fayrg bones",
	"blessed_lava_dragon_bones":     "Blessed lava dragon bones",
	"blessed_raurg_bones":           "Blessed raurg bones",
	"blessed_frost_dragon_bones":    "Blessed frost dragon bones",
	"blessed_hydra_bones":           "Blessed hydra bones",
	"blessed_dagannoth_bones":       "Dagannoth bones",
	"blessed_ourg_bones":            "Blessed ourg bones",
	"blessed_dragon_bones_superior": "Blessed superior dragon bones",
	"sun_kissed_bone":               "Sun-kissed bones",
	"varlamore_bone_statuette01":    "Blessed bone statuette",
	"varlamore_bone_statuette02":    "Blessed bone statuette",
	"varlamore_bone_statuette03":    "Blessed bone statuette",
	"chisel":                        "Chisel",
	"dagannoth_king_bones":          "Dagannoth bones",
	"blessed_bone_shard":            "Blessed bone shards",
	"league_soul_shard":             "Soul shard",
	"jug_wine_blessed":              "Jug of blessed wine",
	"jug_sunfire_wine_blessed":      "Jug of blessed sunfire wine",
	"dragon_bones_noted":            "Dragon bones",
}

func newFixtureResolver() fixtureResolver {
	r := fixtureResolver{
		objs:     make(map[string]int),
		locs:     make(map[string]int),
		seqs:     make(map[string]int),
		varbits:  make(map[string]int),
		names:    make(map[int]string),
		objNames: make(map[int]string),
	}
	next := 1000
	obj := func(name string) {
		if _, ok := r.objs[name]; !ok {
			r.objs[name] = next
			r.objNames[next] = name
			next++
		}
	}
	for _, row := range blessedBoneRows {
		obj(row.Obj)
		obj(row.Blessed)
	}
	for _, wine := range altarWineRows {
		obj(wine.Obj)
		obj(wine.Blessed)
	}
	for _, row := range breakdownExtraRows {
		obj(row.Obj)
	}
	for _, wine := range bowlWineRows {
		obj(wine.Obj)
	}
	for _, name := range zealotPieceGamevals {
		obj(name)
	}
	obj(shardGameval)
	obj(soulShardGameval)
	obj(chiselGameval)
	obj(emptyJugGameval)
	// Test-only objs: unblessable bones and a noted stack.
	obj("wolf_bones")
	obj("bones_burnt")
	obj("dragon_bones_noted")
	for name, display := range fixtureItemNames {
		if id, ok := r.objs[name]; ok {
			r.names[id] = display
		}
	}
	for i, name := range bowlLocGamevals {
		r.locs[name] = 5000 + i
	}
	r.seqs[seqBlessGameval] = 6001
	r.seqs[seqBreakdownGameval] = 6002
	r.seqs[seqFillGameval] = 6003
	r.seqs[seqSacrificeGameval] = 6004
	r.varbits[chargeVarbitGameval] = 7001
	r.varbits[wineTypeVarbitGameval] = 7002
	return r
}

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}

func (r fixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.locs[name]
	return id, ok, nil
}

func (r fixtureResolver) SeqID(name string) (int, bool, error) {
	id, ok := r.seqs[name]
	return id, ok, nil
}

func (r fixtureResolver) VarbitID(name string) (int, bool, error) {
	id, ok := r.varbits[name]
	return id, ok, nil
}

func (r fixtureResolver) ItemName(id int) (string, bool) {
	name, ok := r.names[id]
	return name, ok
}

// fixtureID returns the fixture id for an obj gameval.
func fixtureID(obj string) int { return newFixtureResolver().objs[obj] }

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

// TestTablesRoundTrip: the transcribed rows survive Load
// intact — every blessable maps to its blessed form with
// its level, every blessed form breaks into its shards,
// and the derived names dedupe the statuettes.
func TestTablesRoundTrip(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(blessedBoneRows) != 20 {
		t.Errorf("blessed rows = %d, want 20 (bones.json blessed rows)", len(blessedBoneRows))
	}
	if len(tables.Blessable) != 22 {
		t.Errorf("blessable = %d, want 22 (20 bones + 2 wines)", len(tables.Blessable))
	}
	if len(tables.Shards) != 24 {
		t.Errorf("breakable = %d, want 24 (20 blessed + 4 extras)", len(tables.Shards))
	}
	for _, row := range blessedBoneRows {
		bless, ok := tables.BlessableFor(fixtureID(row.Obj))
		if !ok || bless.Blessed != fixtureID(row.Blessed) || bless.Level != row.Level || bless.Wine {
			t.Errorf("BlessableFor(%q) = %+v, %v; want blessed %q level %d", row.Obj, bless, ok, row.Blessed, row.Level)
		}
		shards, ok := tables.ShardsFor(fixtureID(row.Blessed))
		if !ok || shards.Shards != row.Shards || shards.Level != row.Level {
			t.Errorf("ShardsFor(%q) = %+v, %v; want %d shards level %d", row.Blessed, shards, ok, row.Shards, row.Level)
		}
	}
	// Only superior dragon bones carry a level.
	for _, row := range blessedBoneRows {
		if row.Obj != "dragon_bones_superior" && row.Level != 0 {
			t.Errorf("%q level = %d, want 0 (only superior carries 70)", row.Obj, row.Level)
		}
	}
	if row := blessedBoneRows[len(blessedBoneRows)-1]; row.Obj != "dragon_bones_superior" || row.Level != 70 || row.Shards != 121 {
		t.Errorf("superior row = %+v, want level 70 / 121 shards", row)
	}
	for _, wine := range altarWineRows {
		bless, ok := tables.BlessableFor(fixtureID(wine.Obj))
		if !ok || bless.Blessed != fixtureID(wine.Blessed) || !bless.Wine || bless.Level != 0 {
			t.Errorf("BlessableFor(%q) = %+v, %v; want wine → %q", wine.Obj, bless, ok, wine.Blessed)
		}
	}
	for _, row := range breakdownExtraRows {
		shards, ok := tables.ShardsFor(fixtureID(row.Obj))
		if !ok || shards.Shards != row.Shards {
			t.Errorf("ShardsFor(%q) = %+v, %v; want %d", row.Obj, shards, ok, row.Shards)
		}
		if _, blessable := tables.BlessableFor(fixtureID(row.Obj)); blessable {
			t.Errorf("extra %q is blessable, want already-blessed only", row.Obj)
		}
	}
	// Unblessable bones (Wiki: burnt, wolf, jogre, monkey,
	// shaikahan, long/curved) never enter either map.
	for _, name := range []string{"wolf_bones", "bones_burnt"} {
		if _, ok := tables.BlessableFor(fixtureID(name)); ok {
			t.Errorf("%q blessable, want unblessable", name)
		}
	}
	if len(tables.BowlWines) != 2 || tables.BowlWines[0].Type != 0 || tables.BowlWines[0].XPPerShard != 5 ||
		tables.BowlWines[1].Type != 1 || tables.BowlWines[1].XPPerShard != 6 {
		t.Errorf("bowl wines = %+v, want type0/5xp + type1/6xp", tables.BowlWines)
	}
	if len(tables.BowlLocIDs) != 3 || len(tables.BowlLocs) != 3 {
		t.Errorf("bowl locs = %v, want 3", tables.BowlLocIDs)
	}
	if len(tables.ZealotIDs) != 4 {
		t.Errorf("zealot pieces = %v, want 4", tables.ZealotIDs)
	}
	// Names: 24 breakable ids, the statuettes dedupe to one
	// name → 22 names.
	if len(tables.BreakableNames) != 22 {
		t.Errorf("breakable names = %d (%v), want 22", len(tables.BreakableNames), tables.BreakableNames)
	}
	for _, want := range []string{"Blessed bones", "Blessed superior dragon bones", "Sun-kissed bones", "Blessed bone statuette", "Alan's blessed bones", "Dagannoth bones"} {
		found := false
		for _, name := range tables.BreakableNames {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Errorf("breakable names missing %q", want)
		}
	}
}

// TestMessagesRoundTrip: all 16 messages are transcribed
// and their placeholders fill.
func TestMessagesRoundTrip(t *testing.T) {
	if len(messages) != 16 {
		t.Errorf("messages = %d, want 16 (ralos-rise.json:51-66)", len(messages))
	}
	checks := []struct {
		key    string
		values map[string]any
		want   string
	}{
		{"blessWine", map[string]any{"count": 3}, "You bless 3 jugs of wine on the altar."},
		{"blessBones", map[string]any{"count": 2}, "You bless 2 bones on the altar."},
		{"altarLevel", map[string]any{"level": 30}, "You need a Prayer level of 30 to bless anything on this altar."},
		{"superiorLevel", map[string]any{"level": 70}, "You need a Prayer level of 70 to bless these bones."},
		{"breakdownLevel", map[string]any{"level": 70}, "You need a Prayer level of 70 to break down these bones."},
		{"bowlLevel", map[string]any{"level": 30}, "You need a Prayer level of 30 to sacrifice at the libation bowl."},
		{"check", map[string]any{"wine": "blessed sunfire wine", "count": 237}, "The libation bowl has enough blessed sunfire wine left to sacrifice 237 more blessed bone shards."},
		{"nothingToBless", nil, "You don't have anything suitable to bless on this altar. You'll either<br>need to bring bones or wines to bless."},
		{"noShards", nil, "You don't have any blessed bone shards to sacrifice into the libation<br>bowl."},
		{"noPrayer", nil, "You need at least two prayer points to sacrifice blessed bone shards<br>into the libation bowl."},
		{"noPrayerToContinue", nil, "You need at least two prayer points to continue sacrificing blessed<br>bone shards into the libation bowl."},
		{"outOfWine", nil, "You don't have enough blessed wine to sacrifice any more shards<br>into the libation bowl."},
		{"noWineToFill", nil, "You don't have any blessed wine to fill the libation bowl with."},
		{"noChisel", nil, "You need a chisel to break down the bones."},
		{"refill", nil, "You pour some more blessed wine into the libation bowl."},
		{"noSoulShards", nil, "You don't have any soul shards to sacrifice into the libation bowl."},
	}
	for _, check := range checks {
		if got := text(check.key, check.values); got != check.want {
			t.Errorf("text(%q) = %q, want %q", check.key, got, check.want)
		}
	}
}

// TestLoadFailsClosed: an unknown gameval fails Load with
// the name listed.
func TestLoadFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.objs, "blessed_bones")
	if _, err := Load(r); err == nil || !strings.Contains(err.Error(), "blessed_bones") {
		t.Errorf("Load(missing blessed_bones) = %v, want failure naming it", err)
	}
	r = newFixtureResolver()
	delete(r.varbits, chargeVarbitGameval)
	if _, err := Load(r); err == nil || !strings.Contains(err.Error(), chargeVarbitGameval) {
		t.Errorf("Load(missing charge varbit) = %v, want failure naming it", err)
	}
}

// loadRealDefs loads the real rev-242 cache definitions,
// skipping when the seed cache is absent.
func loadRealDefs(t *testing.T) *cache.CacheDefinitions {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	return defs
}

// TestLoadFromCacheReal: every gameval resolves in rev 242
// and the coordinator's probed ids land where expected.
func TestLoadFromCacheReal(t *testing.T) {
	defs := loadRealDefs(t)
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	if len(tables.Blessable) != 22 || len(tables.Shards) != 24 {
		t.Errorf("blessable %d breakable %d, want 22/24", len(tables.Blessable), len(tables.Shards))
	}
	ids := []struct {
		name string
		got  int
		want int
	}{
		{"blessed_bone_shard", tables.ShardID, 29381},
		{"league_soul_shard", tables.SoulShardID, 33231},
		{"chisel", tables.ChiselID, 1755},
		{"jug_empty", tables.EmptyJugID, 1935},
		{"charge varbit", tables.ChargeVarbit, 9945},
		{"wine-type varbit", tables.WineTypeVarbit, 9946},
		{"seq bless", tables.SeqBless, 537},
		{"seq breakdown", tables.SeqBreakdown, 11099},
		{"seq fill", tables.SeqFill, 832},
		{"seq sacrifice", tables.SeqSacrifice, 11102},
	}
	for _, check := range ids {
		if check.got != check.want {
			t.Errorf("%s = %d, want %d (coordinator probe)", check.name, check.got, check.want)
		}
	}
	wantLocs := []int{53018, 52797, 53016}
	for i, want := range wantLocs {
		if tables.BowlLocIDs[i] != want {
			t.Errorf("bowl loc %d = %d, want %d", i, tables.BowlLocIDs[i], want)
		}
	}
	if tables.BowlWines[0].ID != 29386 || tables.BowlWines[1].ID != 29384 {
		t.Errorf("bowl wine ids = %d/%d, want 29386/29384", tables.BowlWines[0].ID, tables.BowlWines[1].ID)
	}
	// The real breakable names carry the collisions.
	names := make(map[string]bool)
	for _, name := range tables.BreakableNames {
		names[name] = true
	}
	for _, want := range []string{"Blessed bones", "Blessed superior dragon bones", "Sun-kissed bones", "Blessed bone statuette", "Alan's blessed bones"} {
		if !names[want] {
			t.Errorf("real breakable names missing %q (have %v)", want, tables.BreakableNames)
		}
	}
}

// varReader is a cache.VarReader over a varbit map (the
// definition object_test shape).
type varReader struct{ varbits map[int]int }

func (v varReader) GetVarp(id int) int   { return 0 }
func (v varReader) GetVarbit(id int) int { return v.varbits[id] }

// TestBowlMultilocFlip: through the definition Store's
// ObjectForPlayer (the production option-routing path),
// the bowl shows Fill at charge 0 and Sacrifice/Check
// from 1 to 400 (the TS multiloc test).
func TestBowlMultilocFlip(t *testing.T) {
	defs := loadRealDefs(t)
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	store, err := definition.Load(seedDefinitionsPath, definition.LoadOptions{Cache: defs})
	if err != nil {
		t.Skipf("definition store unavailable (%v)", err)
	}
	base := tables.BowlLocIDs[0]
	actions := func(charge int) []string {
		def, ok := store.ObjectForPlayer(base, varReader{varbits: map[int]int{tables.ChargeVarbit: charge}})
		if !ok {
			t.Fatalf("ObjectForPlayer(charge %d) = not ok", charge)
		}
		var out []string
		for _, action := range def.Interactions() {
			if action != "" {
				out = append(out, action)
			}
		}
		return out
	}
	if got := actions(0); len(got) != 1 || got[0] != "Fill" {
		t.Errorf("charge 0 actions = %v, want [Fill]", got)
	}
	for _, charge := range []int{1, 100, 400} {
		got := actions(charge)
		if len(got) != 2 || got[0] != "Sacrifice" || got[1] != "Check" {
			t.Errorf("charge %d actions = %v, want [Sacrifice Check]", charge, got)
		}
	}
}
