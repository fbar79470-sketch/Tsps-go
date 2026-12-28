// Tables tests: load-proven resolution against the real rev-242
// cache, plus a round-trip diff of every transcribed row against
// herblore.json (the generator's output must match the source).
package herblore

import (
	"encoding/json"
	"os"
	"testing"

	"osrs-go-server/internal/cache"
)

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242 cache,
// skipping when the seed cache is absent (the prayer/firemaking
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
	if len(tables.Herbs) != 15 {
		t.Errorf("herbs: got %d, want 15", len(tables.Herbs))
	}
	if len(tables.Recipes) != 200 {
		t.Errorf("recipes: got %d, want 200", len(tables.Recipes))
	}
	if len(tables.Grinds) != 11 {
		t.Errorf("grinds: got %d, want 11", len(tables.Grinds))
	}
	if len(tables.HerbsByGrimy) != 15 {
		t.Errorf("herbs by grimy: got %d, want 15", len(tables.HerbsByGrimy))
	}
	if len(tables.GrindsByItem) != 11 {
		t.Errorf("grinds by item: got %d, want 11", len(tables.GrindsByItem))
	}
}

func TestCacheResolvedIDs(t *testing.T) {
	tables, defs := loadRealTables(t)
	// Guam: grimy + clean resolve to the cache's ids.
	guamGrimy, ok, _ := defs.GetObjId("unidentified_guam")
	if !ok {
		t.Fatalf("unidentified_guam does not resolve")
	}
	guam, found := tables.HerbsByGrimy[guamGrimy]
	if !found {
		t.Fatalf("no herb row for grimy guam id %d", guamGrimy)
	}
	guamClean, ok, _ := defs.GetObjId("guam_leaf")
	if !ok || guam.CleanID != guamClean {
		t.Errorf("guam clean id: got %d, want %d", guam.CleanID, guamClean)
	}
	if guam.Level != 3 || guam.XPTenths != 25 {
		t.Errorf("guam row: level %d xp-tenths %d, want 3 / 25", guam.Level, guam.XPTenths)
	}
	// Animations resolve to the probed seq ids.
	if tables.MixSeqID != 363 {
		t.Errorf("mix seq: got %d, want 363", tables.MixSeqID)
	}
	if tables.GrindSeqID != 364 {
		t.Errorf("grind seq: got %d, want 364", tables.GrindSeqID)
	}
	if tables.SilverSeqID != 1649 {
		t.Errorf("silver seq: got %d, want 1649", tables.SilverSeqID)
	}
	// The grinder locs are the cache's own ahoy_ names.
	if !tables.GrinderLocIDs[16650] || !tables.GrinderLocIDs[16654] {
		t.Errorf("grinder locs: got %v, want 16650 and 16654 present", tables.GrinderLocIDs)
	}
	if len(tables.GrinderLocIDs) != 2 {
		t.Errorf("grinder locs: got %d ids, want 2", len(tables.GrinderLocIDs))
	}
	// Silver dust resolves (the Ectofuntus grinder product).
	if _, ok, _ := defs.GetObjId("silver_dust"); !ok {
		t.Errorf("silver_dust does not resolve")
	} else if tables.SilverDustID == 0 {
		t.Errorf("silver dust id is 0")
	}
	// The unfinished index: guam leaf + vial of water -> guamvial.
	guamVial, ok, _ := defs.GetObjId("guamvial")
	if !ok {
		t.Fatalf("guamvial does not resolve")
	}
	byBase, found := tables.UnfinishedByHerb[guamClean]
	if !found {
		t.Fatalf("no unfinished index for guam leaf")
	}
	unf, found := byBase[tables.VialWaterID]
	if !found || unf.ProductID != guamVial {
		t.Errorf("unfinished guam: got %+v, want product %d", unf, guamVial)
	}
	// The coconut-milk unfinished potions are NOT in the index
	// (Common.Herblore.js:64-75: bases are water/blood only).
	toadflax, ok, _ := defs.GetObjId("toadflax")
	if !ok {
		t.Fatalf("toadflax does not resolve")
	}
	if byBase, found := tables.UnfinishedByHerb[toadflax]; found {
		if _, found := byBase[tables.VialCoconutMilkID]; found {
			t.Errorf("coconut-milk unfinished toadflax is indexed, want it absent")
		}
	}
}

func TestRecipesWith(t *testing.T) {
	tables, defs := loadRealTables(t)
	obj := func(name string) int {
		id, ok, err := defs.GetObjId(name)
		if err != nil || !ok {
			t.Fatalf("obj %s does not resolve (%v)", name, err)
		}
		return id
	}
	// Guam (unf) + eye of newt -> attack (3), the only recipe.
	attack := tables.RecipesWith(obj("guamvial"), obj("eye_of_newt"))
	if len(attack) != 1 {
		t.Fatalf("guamvial+newt recipes: got %d, want 1", len(attack))
	}
	if attack[0].Product != "3dose1attack" || attack[0].Level != 3 || attack[0].XPTenths != 250 {
		t.Errorf("attack recipe: %+v", attack[0])
	}
	// Same-item pairs need count >= 2: super combat needs 4-dose
	// super attack twice over? No — the combat potion takes two
	// different 4-dose potions; a pair of identical ids with a
	// count-1 row must not match.
	none := tables.RecipesWith(obj("eye_of_newt"), obj("eye_of_newt"))
	if len(none) != 0 {
		t.Errorf("eye+eye recipes: got %d, want 0", len(none))
	}
}

func TestRepeatMessage(t *testing.T) {
	tables, defs := loadRealTables(t)
	obj := func(name string) int {
		id, ok, err := defs.GetObjId(name)
		if err != nil || !ok {
			t.Fatalf("obj %s does not resolve (%v)", name, err)
		}
		return id
	}
	// Unicorn horn dust on a Sanfew step-1 product refuses.
	msg := tables.RepeatMessage(obj("unicorn_horn_dust"), obj("sanfew_salve_step_1_4_dose"))
	if msg != "I've already used this item in the mixture. I don't need to use it again." {
		t.Errorf("repeat message: got %q", msg)
	}
	// The other way round refuses too.
	msg = tables.RepeatMessage(obj("sanfew_salve_step_1_4_dose"), obj("unicorn_horn_dust"))
	if msg == "" {
		t.Errorf("repeat message reversed: got empty, want the refusal")
	}
	// An ordinary pair has no repeat message.
	if msg := tables.RepeatMessage(obj("guamvial"), obj("eye_of_newt")); msg != "" {
		t.Errorf("repeat message guamvial+newt: got %q, want empty", msg)
	}
}

// ---- round-trip: transcribed rows vs herblore.json ----

type jsonHerblore struct {
	Herbs []struct {
		Grimy string  `json:"grimy"`
		Clean string  `json:"clean"`
		Level int     `json:"level"`
		XP    float64 `json:"xp"`
	} `json:"herbs"`
	Recipes []struct {
		Product       string  `json:"product"`
		Level         int     `json:"level"`
		XP            float64 `json:"xp"`
		Ticks         int     `json:"ticks"`
		Ingredients   [][]any `json:"ingredients"`
		Returns       [][]any `json:"returns"`
		Message       string  `json:"message"`
		NonBoostable  bool    `json:"nonBoostable"`
		Manual        bool    `json:"manual"`
		Upgrade       bool    `json:"upgrade"`
		Menu          string  `json:"menu"`
		Quest         string  `json:"quest"`
		QuestKey      string  `json:"questKey"`
		QuestStage    *int    `json:"questStage"`
		Unlock        string  `json:"unlock"`
		RepeatMessage string  `json:"repeatMessage"`
	} `json:"recipes"`
	Grinding []struct {
		Item           string   `json:"item"`
		Product        string   `json:"product"`
		Amount         []int    `json:"amount"`
		DiaryBonus     []string `json:"diaryBonus"`
		QuantityPrompt string   `json:"quantityPrompt"`
		PartialMessage string   `json:"partialMessage"`
		Message        string   `json:"message"`
		AlternateTool  string   `json:"alternateTool"`
	} `json:"grinding"`
}

func loadJSON(t *testing.T) *jsonHerblore {
	t.Helper()
	raw, err := os.ReadFile("/home/hatch/tsps-bfd81e3/server/plugins/skills/data/herblore.json")
	if err != nil {
		t.Skipf("herblore.json absent (%v)", err)
	}
	var data jsonHerblore
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse herblore.json: %v", err)
	}
	return &data
}

func TestRoundTripHerbs(t *testing.T) {
	data := loadJSON(t)
	if len(herbRows) != len(data.Herbs) {
		t.Fatalf("herb rows: got %d, want %d", len(herbRows), len(data.Herbs))
	}
	for i, want := range data.Herbs {
		got := herbRows[i]
		if got.Grimy != want.Grimy || got.Clean != want.Clean || got.Level != want.Level ||
			got.XPTenths != int(want.XP*10+0.5) {
			t.Errorf("herb %d: got %+v, want grimy=%s clean=%s level=%d xp=%v",
				i, got, want.Grimy, want.Clean, want.Level, want.XP)
		}
	}
}

func TestRoundTripRecipes(t *testing.T) {
	data := loadJSON(t)
	if len(recipeRows) != len(data.Recipes) {
		t.Fatalf("recipe rows: got %d, want %d", len(recipeRows), len(data.Recipes))
	}
	ingName := func(v any) (string, int) {
		pair, ok := v.([]any)
		if !ok || len(pair) != 2 {
			return "", 0
		}
		name, _ := pair[0].(string)
		count, _ := pair[1].(float64)
		return name, int(count)
	}
	for i, want := range data.Recipes {
		got := recipeRows[i]
		if got.Product != want.Product || got.Level != want.Level ||
			got.XPTenths != int(want.XP*10+0.5) || got.Ticks != want.Ticks ||
			got.Message != want.Message || got.NonBoostable != want.NonBoostable ||
			got.Manual != want.Manual || got.Upgrade != want.Upgrade ||
			got.Menu != want.Menu || got.Quest != want.Quest ||
			got.QuestKey != want.QuestKey || got.Unlock != want.Unlock ||
			got.RepeatMessage != want.RepeatMessage {
			t.Errorf("recipe %d (%s): got %+v, want %+v", i, want.Product, got, want)
			continue
		}
		if want.QuestStage == nil {
			if got.HasQuestStage {
				t.Errorf("recipe %d (%s): HasQuestStage true, want false", i, want.Product)
			}
		} else if !got.HasQuestStage || got.QuestStage != *want.QuestStage {
			t.Errorf("recipe %d (%s): quest stage got %d/%v, want %d",
				i, want.Product, got.QuestStage, got.HasQuestStage, *want.QuestStage)
		}
		if len(got.Ingredients) != len(want.Ingredients) {
			t.Errorf("recipe %d (%s): %d ingredients, want %d",
				i, want.Product, len(got.Ingredients), len(want.Ingredients))
			continue
		}
		for j, w := range want.Ingredients {
			name, count := ingName(w)
			if got.Ingredients[j].Obj != name || got.Ingredients[j].Count != count {
				t.Errorf("recipe %d (%s) ingredient %d: got %+v, want %s x%d",
					i, want.Product, j, got.Ingredients[j], name, count)
			}
		}
		if len(got.Returns) != len(want.Returns) {
			t.Errorf("recipe %d (%s): %d returns, want %d",
				i, want.Product, len(got.Returns), len(want.Returns))
			continue
		}
		for j, w := range want.Returns {
			name, count := ingName(w)
			if got.Returns[j].Obj != name || got.Returns[j].Count != count {
				t.Errorf("recipe %d (%s) return %d: got %+v, want %s x%d",
					i, want.Product, j, got.Returns[j], name, count)
			}
		}
	}
}

func TestRoundTripGrinding(t *testing.T) {
	data := loadJSON(t)
	if len(grindRows) != len(data.Grinding) {
		t.Fatalf("grind rows: got %d, want %d", len(grindRows), len(data.Grinding))
	}
	for i, want := range data.Grinding {
		got := grindRows[i]
		amt := [2]int{1, 1}
		if len(want.Amount) == 2 {
			amt = [2]int{want.Amount[0], want.Amount[1]}
		}
		diary := ""
		if len(want.DiaryBonus) == 2 {
			diary = want.DiaryBonus[0] + ":" + want.DiaryBonus[1]
		}
		if got.Item != want.Item || got.Product != want.Product ||
			got.Amount != amt || got.DiaryBonus != diary ||
			got.QuantityPrompt != want.QuantityPrompt ||
			got.PartialMessage != want.PartialMessage ||
			got.Message != want.Message ||
			got.AlternateTool != want.AlternateTool {
			t.Errorf("grind %d (%s): got %+v, want %+v", i, want.Item, got, want)
		}
	}
}
