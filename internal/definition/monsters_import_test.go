package definition

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"osrs-go-server/internal/cache"
)

// Phase 65: the monsters-complete.json verbatim import (Tyler
// approved 2026-12-05). The loader machinery predates the
// import (fromMonsterDump + the name-guarded application loop
// in npc.go); these tests pin the real file against the real
// rev-242 seed cache: the approved hash, the application
// counts, and the three consumers the import unblocks (the
// demon flag for Arceuus demonbane/Ward, Slayer levels, and
// the ferocious barbarian spirit 5566's combat stats).

const monstersCompleteSHA256 = "407c1ea40294f90abe40738773c65a6fcbd975a02e2356b9b993adca843d0cff"

// TestMonstersCompleteImportHash pins the imported asset to
// the exact bytes Tyler approved. A future re-import needs a
// new approval and a new hash here.
func TestMonstersCompleteImportHash(t *testing.T) {
	raw, err := os.ReadFile("../../data/definitions/monsters-complete.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != monstersCompleteSHA256 {
		t.Fatalf("monsters-complete.json SHA-256 = %s, want approved %s", got, monstersCompleteSHA256)
	}
	if len(raw) != 4187897 {
		t.Fatalf("monsters-complete.json size = %d, want 4187897", len(raw))
	}
}

func loadRealDefinitions(t *testing.T) (*Store, *logCapture) {
	t.Helper()
	const seedCache = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"
	cacheStore, err := cache.OpenStore(seedCache)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { cacheStore.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03T00:00:00Z",
	}, cacheStore)
	if err != nil {
		t.Fatal(err)
	}
	logs := &logCapture{}
	store, err := Load("../../data/definitions", LoadOptions{Cache: defs, Logf: logs.logf})
	if err != nil {
		t.Fatal(err)
	}
	return store, logs
}

// TestMonstersCompleteAppliedRealCache: every one of the
// dump's 3,947 entries name-matches the rev-242 cache, so the
// application loop applies all of them and drops none.
func TestMonstersCompleteAppliedRealCache(t *testing.T) {
	_, logs := loadRealDefinitions(t)
	if !logs.contains("configured stats applied=3947, mismatched=0") {
		t.Fatalf("want applied=3947, mismatched=0; logs:\n%s", logs.joined())
	}
	if logs.contains("monsters-complete.json missing") {
		t.Fatal("the imported file must not read as missing")
	}
}

// TestMonstersCompleteDemonFlag: the demon flag (dump
// attributes includes "demon", NpcDefinitionLoader.ts:230)
// reaches production definitions — Imp 3134 and 5007 are
// demons, the goblin is not. This is what Arceuus demonbane's
// CanCastOnTarget and the Ward of Arceuus reduction read.
func TestMonstersCompleteDemonFlag(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	for _, id := range []int{3134, 5007} {
		if def := store.NPC(id); !def.IsDemon() {
			t.Fatalf("NPC(%d) %q: IsDemon = false, want true (dump attributes [demon])", id, def.Name())
		}
	}
	if def := store.NPC(3036); def.IsDemon() {
		t.Fatalf("goblin 3036: IsDemon = true, want false")
	}
	// 204 of the dump's entries carry the demon attribute.
	demons := 0
	for id := range dumpEntries(t) {
		if store.NPC(id).IsDemon() {
			demons++
		}
	}
	if demons != 204 {
		t.Fatalf("demon-flagged definitions = %d, want 204", demons)
	}
}

// TestMonstersCompleteSpirit5566: the ferocious barbarian
// spirit has no npc-combat-defs row; the dump gives it real
// combat stats (gap 47(d)).
func TestMonstersCompleteSpirit5566(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	def := store.NPC(5566)
	if def.Name() != "Ferocious barbarian spirit" {
		t.Fatalf("NPC(5566) name = %q", def.Name())
	}
	if def.Hitpoints() != 190 || def.MaxHit() != 18 || def.AttackSpeed() != 4 {
		t.Fatalf("spirit stats hp=%d maxHit=%d speed=%d, want 190/18/4",
			def.Hitpoints(), def.MaxHit(), def.AttackSpeed())
	}
	if def.AttackType() != CombatTypeMelee || def.AttackStyle() != "crush" || !def.IsAggressive() {
		t.Fatalf("spirit type=%v style=%q aggressive=%v, want melee/crush/true",
			def.AttackType(), def.AttackStyle(), def.IsAggressive())
	}
	if !def.HasAttribute("spectral") {
		t.Fatalf("spirit attributes = %v, want [spectral]", def.Attributes())
	}
}

// TestMonstersCompleteSlayerLevels: the store now sources
// Slayer levels from the dump. Every level>1 dump row reads
// back identically through NPC(id).SlayerLevel() — the set
// Phase 54 transcribed into slayer/levels.go (317 rows,
// diffed identical to the dump), so the combat gate's
// behavior is unchanged while its source moves to the file.
func TestMonstersCompleteSlayerLevels(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	if got := store.NPC(414).SlayerLevel(); got != 15 {
		t.Fatalf("banshee 414 SlayerLevel = %d, want 15", got)
	}
	rows := 0
	for id, entry := range dumpEntries(t) {
		if !entry.SlayerMonster || entry.SlayerLevel == nil || *entry.SlayerLevel <= 1 {
			continue
		}
		rows++
		if got := store.NPC(id).SlayerLevel(); got != *entry.SlayerLevel {
			t.Fatalf("NPC(%d) %q SlayerLevel = %d, want dump %d", id, entry.Name, got, *entry.SlayerLevel)
		}
	}
	if rows != 315 {
		t.Fatalf("dump level>1 slayer rows = %d, want 315 (refreshed dump, Phase 162)", rows)
	}
}

// TestMonstersCompleteCombatStats: dump stats replace the
// defaults broadly (TS parity): the goblin reads its dump
// hitpoints/maxHit, and pure-ranged/magic NPCs resolve to
// ranged/magic attack types (ResolveAttackType).
func TestMonstersCompleteCombatStats(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	goblin := store.NPC(3036)
	if goblin.Hitpoints() != 5 || goblin.MaxHit() != 1 {
		t.Fatalf("goblin hp=%d maxHit=%d, want dump 5/1", goblin.Hitpoints(), goblin.MaxHit())
	}
	ranged, magic := 0, 0
	for id := range dumpEntries(t) {
		switch store.NPC(id).AttackType() {
		case CombatTypeRanged:
			ranged++
		case CombatTypeMagic:
			magic++
		}
	}
	if ranged != 327 || magic != 229 {
		t.Fatalf("ranged=%d magic=%d, want 327/229", ranged, magic)
	}
}

type dumpEntry struct {
	Name          string `json:"name"`
	SlayerMonster bool   `json:"slayer_monster"`
	SlayerLevel   *int   `json:"slayer_level"`
}

func dumpEntries(t *testing.T) map[int]dumpEntry {
	t.Helper()
	raw, err := os.ReadFile("../../data/definitions/monsters-complete.json")
	if err != nil {
		t.Fatal(err)
	}
	var byKey map[string]dumpEntry
	if err := json.Unmarshal(raw, &byKey); err != nil {
		t.Fatal(err)
	}
	out := make(map[int]dumpEntry, len(byKey))
	for key, entry := range byKey {
		var id int
		if _, err := fmt.Sscanf(key, "%d", &id); err != nil {
			t.Fatalf("dump key %q: %v", key, err)
		}
		out[id] = entry
	}
	return out
}
