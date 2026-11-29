package farming

import (
	"math"
	"testing"
)

// Model tests: the pure growth model (Model.Farming.js) on a
// hand-built minimal tables — no cache, no player, no clock.

// testModelTables builds a minimal tables with one allotment
// crop (POTATO: 10 minutes, 4 stages, 2 lives) on one patch.
func testModelTables() (*Tables, *Patch) {
	patch := &Patch{ID: 1, Type: "ALLOTMENT", Varbit: 1, X: 3000, Y: 3000, Z: 0, MaxX: 3000, MaxY: 3000}
	tables := &Tables{
		Crops: map[string]*Crop{
			"POTATO": {Key: "POTATO", Name: "Potato", Type: "ALLOTMENT", Minutes: 10, Stages: 4, Lives: 2},
		},
		Patches:    []*Patch{patch},
		PatchByKey: map[string]*Patch{patch.Key(): patch},
		States: map[string]map[string]map[string][]int{
			"ALLOTMENT": {"POTATO": {
				"GROWING":     {0, 1, 2, 3},
				"DISEASED":    {0, 1, 2, 3},
				"HARVESTABLE": {4},
			}},
		},
	}
	return tables, patch
}

// plantedState builds a just-planted POTATO state at `at`.
func plantedState(at int64) map[string]any {
	return map[string]any{
		"crop": "POTATO", "stage": 0, "status": "growing",
		"compost": 0, "watered": false, "checked": false,
		"protected": false, "lives": 0, "weeds": 0,
		"plantedAt": at, "plantedTick": tickIndex(at, 0),
		"nextAt": nextGrowth(at, 10, 0),
	}
}

func TestNextGrowthGrid(t *testing.T) {
	now := epochMillis + 123456789
	for _, minutes := range []int64{5, 10, 20, 40, 80} {
		next := nextGrowth(now, minutes, 0)
		if next <= now {
			t.Errorf("nextGrowth(%d min): got %d, want after now", minutes, next)
		}
		if (next-epochMillis)%(minutes*minuteMillis) != 0 {
			t.Errorf("nextGrowth(%d min): %d not on the epoch grid", minutes, next)
		}
		if next-now > minutes*minuteMillis {
			t.Errorf("nextGrowth(%d min): %d more than one period out", minutes, next-now)
		}
	}
	// A per-player offset shifts the grid by exactly that offset:
	// the two next-growth times differ by the offset mod period.
	off := int64(7 * minuteMillis)
	a, b := nextGrowth(now, 10, 0), nextGrowth(now, 10, off)
	if (a-b-off)%(10*minuteMillis) != 0 {
		t.Errorf("offset grid: %d vs %d with offset %d", a, b, off)
	}
}

func TestTickIndex(t *testing.T) {
	if got := tickIndex(epochMillis, 0); got != 0 {
		t.Errorf("tickIndex(epoch): got %d, want 0", got)
	}
	if got := tickIndex(epochMillis+5*minuteMillis, 0); got != 1 {
		t.Errorf("tickIndex(epoch+5m): got %d, want 1", got)
	}
	if got := tickIndex(epochMillis+7*minuteMillis, 0); got != 1 {
		t.Errorf("tickIndex(epoch+7m): got %d, want 1", got)
	}
}

func TestStageAt(t *testing.T) {
	crop := &Crop{Key: "POTATO", Minutes: 10, Stages: 4}
	planted := int64(100)
	// One stage per two 5-minute ticks.
	for tick, want := range map[int64]int{100: 0, 101: 0, 102: 1, 104: 2, 106: 3, 108: 4, 200: 4} {
		if got := stageAt(crop, planted, tick); got != want {
			t.Errorf("stageAt(tick %d): got %d, want %d", tick, got, want)
		}
	}
}

func TestStartingLives(t *testing.T) {
	if got := startingLives(&Crop{Key: "POTATO", Type: "ALLOTMENT", Lives: 2}, 0); got != 3 {
		t.Errorf("POTATO no compost: got %d, want 3", got)
	}
	if got := startingLives(&Crop{Key: "POTATO", Type: "ALLOTMENT", Lives: 2}, 3); got != 6 {
		t.Errorf("POTATO ultracompost: got %d, want 6", got)
	}
	if got := startingLives(&Crop{Key: "ELKHORN_CORAL", Type: "CORAL"}, 0); got != 6 {
		t.Errorf("CORAL: got %d, want 6", got)
	}
	if got := startingLives(&Crop{Key: "GRAPES", Type: "GRAPES"}, 0); got != 5 {
		t.Errorf("GRAPES: got %d, want 5", got)
	}
	if got := startingLives(nil, 0); got != 1 {
		t.Errorf("nil crop: got %d, want 1", got)
	}
}

func TestDiseaseChance(t *testing.T) {
	crop := &Crop{Key: "POTATO", Type: "ALLOTMENT"}
	plain := diseaseChance(crop, 0, false, false)
	if plain <= 0 || plain > 1 {
		t.Errorf("diseaseChance: got %v, want (0,1]", plain)
	}
	if got := diseaseChance(crop, 0, true, false); got >= plain {
		t.Errorf("watered disease chance %v not below plain %v", got, plain)
	}
	if got := diseaseChance(crop, 3, false, false); got >= plain {
		t.Errorf("ultracompost disease chance %v not below plain %v", got, plain)
	}
	if got := diseaseChance(crop, 0, false, true); got >= plain {
		t.Errorf("iasor disease chance %v not below plain %v", got, plain)
	}
}

func TestSaveLifeChance(t *testing.T) {
	crop := &Crop{Key: "POTATO", Type: "ALLOTMENT"}
	low := saveLifeChance(crop, 1, false, false, 0, false)
	high := saveLifeChance(crop, 99, false, false, 0, false)
	if low < 0 || low > 1 || high < 0 || high > 1 {
		t.Errorf("saveLifeChance out of range: level 1 %v, level 99 %v", low, high)
	}
	if high <= low {
		t.Errorf("saveLifeChance: level 99 %v not above level 1 %v", high, low)
	}
	if got := saveLifeChance(crop, 99, true, false, 0, false); got < high {
		t.Errorf("secateurs did not raise saveLifeChance: %v < %v", got, high)
	}
	if got := saveLifeChance(nil, 99, false, false, 0, false); got != 0 {
		t.Errorf("nil crop saveLifeChance: got %v, want 0", got)
	}
}

// TestAdvanceFarmGrowth plants a potato and advances it to
// grown: one stage per 10-minute cycle, 2 lives at the end,
// no disease when the random source never rolls low.
func TestAdvanceFarmGrowth(t *testing.T) {
	tables, patch := testModelTables()
	plantedAt := epochMillis + 60*minuteMillis
	farm := map[string]any{"offset": int64(0), "patches": map[string]any{}}
	state := plantedState(plantedAt)
	farmPatches(farm)[patch.Key()] = state
	never := func() float64 { return 1.0 }
	var matured int
	onMature := func(*Patch, map[string]any, int64) { matured++ }
	for step := 1; step <= 4; step++ {
		advanceFarm(tables, farm, plantedAt+int64(step)*10*minuteMillis, never, onMature)
		if got := stInt(state, "stage"); got != step {
			t.Fatalf("after %d cycles: stage %d, want %d", step, got, step)
		}
		if got := stString(state, "status"); step < 4 && got != "growing" {
			t.Fatalf("after %d cycles: status %q, want growing", step, got)
		}
	}
	if got := stString(state, "status"); got != "grown" {
		t.Errorf("final status: got %q, want grown", got)
	}
	if got := stInt(state, "lives"); got != 3 {
		t.Errorf("final lives: got %d, want 3", got)
	}
	if matured != 1 {
		t.Errorf("onMature calls: got %d, want 1", matured)
	}
}

// TestAdvanceFarmDisease kills a potato when the random
// source always rolls low: the crop ends diseased, never
// grown.
func TestAdvanceFarmDisease(t *testing.T) {
	tables, patch := testModelTables()
	plantedAt := epochMillis + 60*minuteMillis
	farm := map[string]any{"offset": int64(0), "patches": map[string]any{}}
	state := plantedState(plantedAt)
	farmPatches(farm)[patch.Key()] = state
	always := func() float64 { return 0.0 }
	advanceFarm(tables, farm, plantedAt+10*minuteMillis, always, nil)
	if got := stString(state, "status"); got != "diseased" {
		t.Errorf("status: got %q, want diseased", got)
	}
}

func TestWeedsRegrow(t *testing.T) {
	tables, patch := testModelTables()
	farm := map[string]any{"offset": int64(0), "patches": map[string]any{}}
	state := emptyPatch(epochMillis, farm, 0)
	farmPatches(farm)[patch.Key()] = state
	advanceFarm(tables, farm, epochMillis+5*minuteMillis, func() float64 { return 1.0 }, nil)
	if got := stInt(state, "weeds"); got != 1 {
		t.Errorf("weeds after 5 min: got %d, want 1", got)
	}
	advanceFarm(tables, farm, epochMillis+20*minuteMillis, func() float64 { return 1.0 }, nil)
	if got := stInt(state, "weeds"); got != 3 {
		t.Errorf("weeds after 20 min: got %d, want 3", got)
	}
}

func TestTitheDeposit(t *testing.T) {
	// Deposit 10 fruit at score 0 with 10 harvest XP each:
	// XP 10*10 per fruit, 3 points (fruits 3, 6, 9), no bonus.
	count, score, xp, bonus, points := titheDeposit(0, 10, 10)
	if count != 10 || score != 10 || xp != 1000 || bonus != 0 || points != 3 {
		t.Errorf("titheDeposit(0,10,10): got %d/%d/%d/%d/%d, want 10/10/1000/0/3", count, score, xp, bonus, points)
	}
	// Capped at 100: score 95 + 10 deposits only 5.
	count, score, xp, bonus, points = titheDeposit(95, 10, 10)
	if count != 5 || score != 0 || xp != 1000 || bonus != 0 || points != 4 {
		t.Errorf("titheDeposit(95,10,10): got %d/%d/%d/%d/%d, want 5/0/1000/0/4", count, score, xp, bonus, points)
	}
	// Fruit 75 pays the 250x bonus; fruit 100 pays +2 points.
	_, _, _, bonus, _ = titheDeposit(74, 1, 10)
	if bonus != 2500 {
		t.Errorf("fruit 75 bonus: got %d, want 2500", bonus)
	}
	_, _, _, _, points = titheDeposit(99, 1, 10)
	if points != 2 {
		t.Errorf("fruit 100 points: got %d, want 2", points)
	}
	// Past 75 the XP multiplier doubles.
	_, _, xp, _, _ = titheDeposit(74, 2, 10)
	if xp != 400 {
		t.Errorf("xp across 75: got %d, want 400 (10*20 + 10*20)", xp)
	}
}

func TestRedwoodValue(t *testing.T) {
	if got := redwoodValue(nil); got != 18 {
		t.Errorf("redwoodValue(nil): got %d, want 18", got)
	}
	state := map[string]any{"redwoodBranches": []any{int64(0), int64(0), int64(0), int64(0)}}
	if got := redwoodValue(state); got != 18 {
		t.Errorf("redwoodValue(healthy): got %d, want 18", got)
	}
	now := int64(1000000)
	redwoodCutBranch(state, 1, now)
	if got := redwoodValue(state); got != 40+2 {
		t.Errorf("redwoodValue(one cut): got %d, want 42", got)
	}
	if got := redwoodNextDue(state); got != now+int64(redwoodRegrowTicks*600) {
		t.Errorf("redwoodNextDue: got %d, want %d", got, now+int64(redwoodRegrowTicks*600))
	}
	redwoodAdvance(state, now+int64(redwoodRegrowTicks*600)+1)
	if got := redwoodValue(state); got != 18 {
		t.Errorf("redwoodValue(after regrow): got %d, want 18", got)
	}
	if got := redwoodNextDue(state); got != math.MaxInt64 {
		t.Errorf("redwoodNextDue(healthy): got %d, want MaxInt64", got)
	}
}

func TestFloorDiv(t *testing.T) {
	if got := floorDiv(-1, 5); got != -1 {
		t.Errorf("floorDiv(-1,5): got %d, want -1", got)
	}
	if got := floorDiv(-5, 5); got != -1 {
		t.Errorf("floorDiv(-5,5): got %d, want -1", got)
	}
	if got := floorDiv(7, 5); got != 1 {
		t.Errorf("floorDiv(7,5): got %d, want 1", got)
	}
}
