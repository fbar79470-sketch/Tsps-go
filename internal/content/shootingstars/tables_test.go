// Shooting Stars table tests: the transcribed rows
// round-trip through Load, resolve against the real
// rev-242 cache, and fail closed on a missing gameval.
package shootingstars

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id, with a separate range per kind
// (the ralosrise fixture precedent), plus the cache
// display names the glory check and the named hooks read.
type fixtureResolver struct {
	objs     map[string]int
	locs     map[string]int
	npcs     map[string]int
	seqs     map[string]int
	varbits  map[string]int
	names    map[int]string // item id → cache display name
	objNames map[int]string // item id → gameval (for test lookups)
}

// fixtureItemNames are the cache display names of the
// fixture items (the names the named hooks register
// under), keyed by gameval.
var fixtureItemNames = map[string]string{
	"star_dust":                "Stardust",
	"uncut_sapphire":           "Uncut sapphire",
	"uncut_emerald":            "Uncut emerald",
	"uncut_ruby":               "Uncut ruby",
	"uncut_diamond":            "Uncut diamond",
	"celestial_ring":           "Celestial ring (uncharged)",
	"celestial_ring_charged":   "Celestial ring",
	"celestial_signet":         "Celestial signet (uncharged)",
	"celestial_signet_charged": "Celestial signet",
	"elven_signet":             "Elven signet",
	"prif_crystal_shard":       "Crystal shard",
	"amulet_of_glory_4":        "Amulet of glory(4)",
	"amulet_of_glory":          "Amulet of glory",
	"amulet_of_eternal_glory":  "Amulet of eternal glory",
	"cert_elven_signet":        "Elven signet",
	"rune_pickaxe":             "Rune pickaxe",
	"prospector_helmet":        "Prospector helmet",
	"prospector_jacket":        "Prospector jacket",
	"prospector_legs":          "Prospector legs",
	"prospector_boots":         "Prospector boots",
}

func newFixtureResolver() *fixtureResolver {
	r := &fixtureResolver{
		objs:     make(map[string]int),
		locs:     make(map[string]int),
		npcs:     make(map[string]int),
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
	obj(stardustGameval)
	for _, row := range gemRollRows {
		if row.ItemGameval != "" {
			obj(row.ItemGameval)
		}
	}
	obj(ringUnchargedGameval)
	obj(ringChargedGameval)
	obj(signetUnchargedGameval)
	obj(signetChargedGameval)
	obj(elvenSignetGameval)
	obj(crystalShardGameval)
	// Test-only objs: glories, the noted signet, a pickaxe,
	// the prospector kit.
	obj("amulet_of_glory_4")
	obj("amulet_of_glory")
	obj("amulet_of_eternal_glory")
	obj("cert_elven_signet")
	obj("rune_pickaxe")
	obj("prospector_helmet")
	obj("prospector_jacket")
	obj("prospector_legs")
	obj("prospector_boots")
	for name, display := range fixtureItemNames {
		if id, ok := r.objs[name]; ok {
			r.names[id] = display
		}
	}
	for i, row := range sizeRows {
		r.locs[row.LocGameval] = 5000 + i
	}
	r.locs[landingLocGameval] = 5100
	r.npcs[headbarNPCGameval] = 6000
	r.npcs[traderNPCGameval] = 6001
	r.npcs[dusuri1opGameval] = 6002
	r.npcs[dusuri2opGameval] = 6003
	r.seqs[despawnSeqGameval] = 7000
	r.seqs[singingSeqGameval] = 7001
	r.seqs["human_mining_infernal_pickaxe_noreachforward"] = 7002
	r.seqs["human_mining_rune_pickaxe_noreachforward"] = 7003
	r.varbits[minedVarbitGameval] = 8000
	r.varbits[traderMetVarbitGameval] = 8001
	r.varbits[bonusDustVarbitGameval] = 8002
	r.varbits[lastMinedSizeVarbitGameval] = 8003
	r.varbits[timeSinceLandedVarbitGameval] = 8004
	return r
}

func (r *fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}
func (r *fixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.locs[name]
	return id, ok, nil
}
func (r *fixtureResolver) NpcID(name string) (int, bool, error) {
	id, ok := r.npcs[name]
	return id, ok, nil
}
func (r *fixtureResolver) SeqID(name string) (int, bool, error) {
	id, ok := r.seqs[name]
	return id, ok, nil
}
func (r *fixtureResolver) VarbitID(name string) (int, bool, error) {
	id, ok := r.varbits[name]
	return id, ok, nil
}
func (r *fixtureResolver) ItemName(id int) (string, bool) {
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
		t.Fatalf("Load: %v", err)
	}
	return tables
}

// TestTablesRoundTrip: the transcribed rows resolve and
// round-trip (the TS data test: every size has its loc,
// every site is a tile, crash sizes are 6-9).
func TestTablesRoundTrip(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(tables.Sites) < 82 {
		t.Errorf("sites = %d, want at least 82", len(tables.Sites))
	}
	for _, site := range tables.Sites {
		if site.Name == "" || site.Region == "" {
			t.Errorf("site %+v missing name/region", site)
		}
	}
	var crash []int
	for _, row := range sizeRows {
		if tables.SizeLoc(row.Size) < 0 {
			t.Errorf("size %d loc unresolved", row.Size)
		}
		if got := tables.SizeOfLoc(tables.SizeLoc(row.Size)); got != row.Size {
			t.Errorf("SizeOfLoc(size %d loc) = %d", row.Size, got)
		}
		if row.CrashChance > 0 {
			crash = append(crash, row.Size)
		}
	}
	if len(crash) != 4 || crash[0] != 9 || crash[1] != 8 || crash[2] != 7 || crash[3] != 6 {
		t.Errorf("crash sizes = %v, want [9 8 7 6]", crash)
	}
	total := 0
	for _, row := range sizeRows {
		total += row.CrashChance
	}
	if total != 100 {
		t.Errorf("crash chances sum = %d, want 100", total)
	}
	// The Darkmeyer site is found by name.
	if tables.Sites[darkmeyerSiteIndex].Name != darkmeyerSiteName {
		t.Errorf("darkmeyer index %d = %q", darkmeyerSiteIndex, tables.Sites[darkmeyerSiteIndex].Name)
	}
	// The Varrock east bank site (the TS test's VARROCK).
	varrock := tables.Sites[varrockSiteIndex(t)]
	if varrock.X != 3258 || varrock.Y != 3408 || varrock.Region != "Misthalin" {
		t.Errorf("Varrock site = %+v", varrock)
	}
	// Gem rolls: weights and resolution.
	weight := 0
	for _, roll := range tables.GemRolls {
		weight += roll.Weight
	}
	if weight != 128 {
		t.Errorf("gem weights sum = %d, want 128", weight)
	}
	if tables.GemRolls[0].ItemID != 0 {
		t.Errorf("first gem roll item = %d, want the nothing row", tables.GemRolls[0].ItemID)
	}
	if tables.GemRolls[4].ItemID != fixtureID("uncut_diamond") {
		t.Errorf("diamond roll = %d", tables.GemRolls[4].ItemID)
	}
	// Dusuri ids: the trader and both forms.
	if len(tables.DusuriIDs) != 3 {
		t.Errorf("Dusuri ids = %v, want 3", tables.DusuriIDs)
	}
}

// varrockSiteIndex finds the Varrock east bank site.
func varrockSiteIndex(t *testing.T) int {
	t.Helper()
	for i, site := range siteRows {
		if site.Name == "Varrock (East bank)" {
			return i
		}
	}
	t.Fatal("Varrock site missing")
	return -1
}

// TestLoadFailsClosed: a missing gameval fails Load with
// the name listed.
func TestLoadFailsClosed(t *testing.T) {
	resolver := newFixtureResolver()
	delete(resolver.objs, stardustGameval)
	if _, err := Load(resolver); err == nil || !strings.Contains(err.Error(), "star_dust") {
		t.Errorf("Load error = %v, want the missing gameval named", err)
	}
	if _, err := Load(nil); err == nil {
		t.Error("Load(nil) succeeded")
	}
	if _, err := LoadFromCache(nil); err == nil {
		t.Error("LoadFromCache(nil) succeeded")
	}
}

// TestLoadFromCacheReal resolves the tables against the
// real rev-242 cache and checks the ids shooting-stars.json
// carries (the TS data test's cache half).
func TestLoadFromCacheReal(t *testing.T) {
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
	wantLocs := map[int]int{9: 41020, 8: 41021, 7: 41223, 6: 41224, 5: 41225, 4: 41226, 3: 41227, 2: 41228, 1: 41229}
	for size, want := range wantLocs {
		if got := tables.SizeLoc(size); got != want {
			t.Errorf("size %d loc = %d, want %d", size, got, want)
		}
		if object := defs.GetObject(want); object == nil || object.Name != "Crashed Star" {
			t.Errorf("loc %d name = %v, want Crashed Star", want, object)
		}
	}
	if tables.LandingLoc != 41019 {
		t.Errorf("landing loc = %d, want 41019", tables.LandingLoc)
	}
	if tables.HeadbarNPC != 10629 {
		t.Errorf("headbar npc = %d, want 10629", tables.HeadbarNPC)
	}
	for _, id := range []int{10630, 10631, 10633} {
		if !tables.DusuriIDs[id] {
			t.Errorf("Dusuri ids missing %d", id)
		}
	}
	if tables.DespawnSeq != 8865 {
		t.Errorf("despawn seq = %d, want 8865", tables.DespawnSeq)
	}
	if tables.StardustID != 25527 {
		t.Errorf("stardust = %d, want 25527", tables.StardustID)
	}
	if tables.RingUnchargedID != 25539 || tables.RingChargedID != 25541 ||
		tables.SignetUnchargedID != 25543 || tables.SignetChargedID != 25545 {
		t.Errorf("ring ids = %d/%d/%d/%d", tables.RingUnchargedID, tables.RingChargedID, tables.SignetUnchargedID, tables.SignetChargedID)
	}
	if tables.ElvenSignetID != 23943 || tables.CrystalShardID != 23962 {
		t.Errorf("signet inputs = %d/%d", tables.ElvenSignetID, tables.CrystalShardID)
	}
	if tables.MinedVarbit != 11886 || tables.TraderMetVarbit != 11887 || tables.BonusDustVarbit != 15351 ||
		tables.LastMinedSizeVarbit != 15353 || tables.TimeSinceLandedVarbit != 15354 {
		t.Errorf("varbits = %d/%d/%d/%d/%d", tables.MinedVarbit, tables.TraderMetVarbit, tables.BonusDustVarbit, tables.LastMinedSizeVarbit, tables.TimeSinceLandedVarbit)
	}
	if seq, ok := tables.SeqID("human_mining_infernal_pickaxe_noreachforward"); !ok || seq != 4483 {
		t.Errorf("infernal noreachforward = %d/%v, want 4483", seq, ok)
	}
	if seq, ok := tables.SeqID(singingSeqGameval); !ok || seq != 8459 {
		t.Errorf("singing seq = %d/%v, want 8459", seq, ok)
	}
}
