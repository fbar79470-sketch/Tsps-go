// Tables tests: load-proven resolution against the real rev-242
// cache, plus a round-trip diff of every transcribed row against
// pickpocketing.json (the generator's output must match the source)
// and sum checks on the hand-transcribed tables.
package thieving

import (
	"encoding/json"
	"os"
	"testing"

	"osrs-go-server/internal/cache"
)

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242 cache,
// skipping when the seed cache is absent (the herblore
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
	if len(tables.Targets) != 26 {
		t.Errorf("targets: got %d, want 26", len(tables.Targets))
	}
	loot := 0
	for _, rows := range tables.LootByTarget {
		loot += len(rows)
	}
	if loot != 183 {
		t.Errorf("loot rows: got %d, want 183", loot)
	}
	withPouch := 0
	for _, target := range tables.Targets {
		if target.CoinPouchID > 0 {
			withPouch++
		}
	}
	if withPouch != 23 {
		t.Errorf("coin-pouch targets: got %d, want 23", withPouch)
	}
	// PouchCoins is keyed by pouch item id: 21 distinct ids,
	// because the two knight rows share 22531 and the two elf
	// rows share 22538.
	if len(tables.PouchCoins) != 21 {
		t.Errorf("coin pouches: got %d, want 21 distinct ids", len(tables.PouchCoins))
	}
	if len(tables.Stalls) != 30 {
		t.Errorf("stalls: got %d, want 30 (14 mainland + 5 Ape Atoll + 9 Port Roberts + 2 Mor Ul Rek)", len(tables.Stalls))
	}
	if len(tables.StallsByLoc) != 11 {
		t.Errorf("loc-keyed stalls: got %d, want 11", len(tables.StallsByLoc))
	}
	if len(tables.SoulLoot) != 20 {
		t.Errorf("soul loot: got %d, want 20", len(tables.SoulLoot))
	}
	if tables.SoulLootTotal != 200 {
		t.Errorf("soul loot total: got %d, want 200", tables.SoulLootTotal)
	}
	if len(tables.DorgeshLoot) != 15 {
		t.Errorf("dorgesh loot: got %d, want 15", len(tables.DorgeshLoot))
	}
	if len(tables.SupportedBandits) != 6 {
		t.Errorf("supported bandits: got %d, want 6", len(tables.SupportedBandits))
	}
	for id := range tables.SupportedBandits {
		if id <= 0 {
			t.Errorf("supported bandit id unresolved (0 in map)")
		}
	}
	if tables.Door283ID <= 0 {
		t.Errorf("door_283 unresolved")
	}
	if tables.BusyVarbitID <= 0 {
		t.Errorf("busy varbit unresolved")
	}
	if tables.SoulChestID <= 0 || tables.DorgeshChestID <= 0 {
		t.Errorf("chest locs unresolved (soul %d, dorgesh %d)", tables.SoulChestID, tables.DorgeshChestID)
	}
}

// ---- round-trip: generated rows vs pickpocketing.json ----

type jsonLootEntry struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	Amount         any    `json:"amount"`
	Rate           string `json:"rate"`
	Clue           string `json:"clue"`
	Steal          any    `json:"steal"`
	StealName      string `json:"stealName"`
	RateAfterQuest string `json:"rateAfterQuest"`
	FarmingRate    *struct {
		Base     float64 `json:"base"`
		PerLevel float64 `json:"perLevel"`
	} `json:"farmingRate"`
}

type jsonTarget struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	NPCs       []string `json:"npcs"`
	IDs        []int    `json:"ids"`
	Level      int      `json:"level"`
	XP         float64  `json:"xp"`
	Low        int      `json:"low"`
	High       int      `json:"high"`
	StunDamage any      `json:"stunDamage"`
	PetBase    int      `json:"petBase"`
	CoinPouch  *struct {
		ID    int `json:"id"`
		Coins any `json:"coins"`
	} `json:"coinPouch"`
	Quest *struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"quest"`
	LootQuest *struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"lootQuest"`
	Requirement  string            `json:"requirement"`
	Option       string            `json:"option"`
	Channel      string            `json:"channel"`
	SuccessTicks int               `json:"successTicks"`
	MessageName  string            `json:"messageName"`
	MessageNames map[string]string `json:"messageNames"`
	ProperNames  bool              `json:"properNames"`
	LootLines    string            `json:"lootLines"`
	CatchLine    string            `json:"catchLine"`
	CatchLines   map[string]string `json:"catchLines"`
	AttemptLine  string            `json:"attemptLine"`
	SuccessLine  string            `json:"successLine"`
	Always       []jsonLootEntry   `json:"always"`
	First        []jsonLootEntry   `json:"first"`
	Table        []jsonLootEntry   `json:"table"`
}

func amountPair(v any) [2]int {
	switch a := v.(type) {
	case float64:
		return [2]int{int(a), int(a)}
	case []any:
		return [2]int{int(a[0].(float64)), int(a[1].(float64))}
	default:
		return [2]int{0, 0}
	}
}

func TestRoundTripPickpocketing(t *testing.T) {
	raw, err := os.ReadFile("/home/hatch/tsps-bfd81e3/server/plugins/skills/data/pickpocketing.json")
	if err != nil {
		t.Skipf("upstream pickpocketing.json absent (%v)", err)
	}
	var data struct {
		Targets []jsonTarget `json:"targets"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse pickpocketing.json: %v", err)
	}
	if len(data.Targets) != len(targetRows) {
		t.Fatalf("targets: json %d, generated %d", len(data.Targets), len(targetRows))
	}
	for i, jt := range data.Targets {
		row := targetRows[i]
		if row.Key != jt.Key || row.Name != jt.Name || row.Level != jt.Level ||
			row.Low != jt.Low || row.High != jt.High || row.PetBase != jt.PetBase ||
			row.StunDamage != amountPair(jt.StunDamage) {
			t.Errorf("target %d (%s): row %+v != json %+v", i, jt.Key, row, jt)
		}
		if int(row.XPTenths) != int(jt.XP*10) {
			t.Errorf("target %s: xp tenths %d != json %v", jt.Key, row.XPTenths, jt.XP)
		}
		if len(row.NPCs) != len(jt.NPCs) {
			t.Errorf("target %s: npcs %v != json %v", jt.Key, row.NPCs, jt.NPCs)
		}
		if row.CoinPouchID != 0 && jt.CoinPouch == nil {
			t.Errorf("target %s: pouch id %d but json has none", jt.Key, row.CoinPouchID)
		}
		if jt.CoinPouch != nil {
			if row.CoinPouchID != jt.CoinPouch.ID || row.PouchCoins != amountPair(jt.CoinPouch.Coins) {
				t.Errorf("target %s: pouch %d %v != json %v %v", jt.Key, row.CoinPouchID, row.PouchCoins, jt.CoinPouch.ID, jt.CoinPouch.Coins)
			}
		}
	}
	// Loot rows, in target order then section order.
	want := 0
	for _, jt := range data.Targets {
		want += len(jt.Always) + len(jt.First) + len(jt.Table)
	}
	if want != len(lootRows) {
		t.Fatalf("loot rows: json %d, generated %d", want, len(lootRows))
	}
	n := 0
	for _, jt := range data.Targets {
		for _, section := range []struct {
			name    string
			entries []jsonLootEntry
		}{{"always", jt.Always}, {"first", jt.First}, {"table", jt.Table}} {
			for _, e := range section.entries {
				row := lootRows[n]
				n++
				if row.TargetKey != jt.Key || row.Section != section.name || row.ID != e.ID ||
					row.Rate != e.Rate || row.Name != e.Name ||
					row.Clue != e.Clue || row.StealName != e.StealName || row.RateAfterQuest != e.RateAfterQuest {
					t.Errorf("loot %d (%s/%s): row %+v != json %+v", n, jt.Key, section.name, row, e)
				}
				// Clue rows carry no amount in JSON; the
				// generator's implicit [1,1] is the only
				// amount they can have.
				if e.Amount != nil && row.Amount != amountPair(e.Amount) {
					t.Errorf("loot %d (%s/%s): amount %v != json %v", n, jt.Key, section.name, row.Amount, e.Amount)
				}
				if e.FarmingRate != nil {
					if row.FarmingRateBase != e.FarmingRate.Base || row.FarmingRatePerLevel != e.FarmingRate.PerLevel {
						t.Errorf("loot %d (%s): farming rate %v/%v != json %v", n, jt.Key, row.FarmingRateBase, row.FarmingRatePerLevel, e.FarmingRate)
					}
				}
			}
		}
	}
}

// ---- hand-transcribed table checks ----

func TestStallRewardWeights(t *testing.T) {
	// Spot-checks against Stalls.Thieving.js: the bakery's cake
	// weights (13/5/2) and the gem stall's (105/17/5/1).
	byName := map[string]*stallRow{}
	for i := range stallRows {
		byName[stallRows[i].Name] = &stallRows[i]
	}
	bakery := byName["Bakery stall"]
	if bakery == nil || len(bakery.Rewards) != 3 || bakery.Rewards[0].Weight != 13 || bakery.Rewards[1].Weight != 5 || bakery.Rewards[2].Weight != 2 {
		t.Errorf("bakery rewards: %+v", bakery)
	}
	gem := byName["Gem stall"]
	if gem == nil || len(gem.Rewards) != 4 || gem.Rewards[0].Weight != 105 || gem.Rewards[3].Weight != 1 {
		t.Errorf("gem rewards: %+v", gem)
	}
	// Every stall reward weight is positive; every stall has at
	// least one reward.
	for _, row := range stallRows {
		if len(row.Rewards) == 0 {
			t.Errorf("stall %q has no rewards", row.Name)
		}
		for _, rw := range row.Rewards {
			if rw.Weight <= 0 || rw.Amount <= 0 {
				t.Errorf("stall %q reward %+v has non-positive weight/amount", row.Name, rw)
			}
		}
	}
}

func TestTargetFor(t *testing.T) {
	tables, _ := loadRealTables(t)
	// Desert bandit ids win over the Pollnivneach name target.
	if row := tables.targetFor("Bandit", 695); row == nil || row.Key != "desert_bandit" {
		t.Errorf("targetFor Bandit 695: %+v, want desert_bandit", row)
	}
	if row := tables.targetFor("Bandit", 734); row == nil || row.Key != "pollnivnian_bandit" {
		t.Errorf("targetFor Bandit 734: %+v, want pollnivnian_bandit", row)
	}
	// No Bandit target lacks an ids listing, so an unknown id
	// falls through to null (targetFor, Pickpocket.Thieving.js:122-125).
	if row := tables.targetFor("Bandit", 999999); row != nil {
		t.Errorf("targetFor Bandit unknown id: %+v, want nil", row)
	}
	if row := tables.targetFor("Man", 0); row == nil || row.Key != "man" {
		t.Errorf("targetFor Man: %+v, want man", row)
	}
	if row := tables.targetFor("Nobody", 0); row != nil {
		t.Errorf("targetFor Nobody: %+v, want nil", row)
	}
}
