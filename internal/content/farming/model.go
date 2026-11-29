package farming

import (
	"math"
)

// The pure growth model (Model.Farming.js, 268 lines), operating
// on the farm map (map[string]any — the TS plain-object shape).
// Wall-clock timestamps are Unix milliseconds; the farming task
// only applies due growth, it never advances a clock.

const minuteMillis = 60_000

// epoch is day 1 of the Wiki's four-day growth schedule
// (Model.Farming.js EPOCH: Date.UTC(2025, 5, 9)).
const epochMillis = int64(1749427200000) // Date.UTC(2025, 5, 9)

// growthTickMillis is the five-minute growth tick
// (FORMULAS.growth.tickMinutes * MINUTE).
const growthTickMillis = int64(5 * minuteMillis)

// floorDiv is integer division rounding toward -inf (Go's /
// truncates toward zero; now is always after EPOCH in practice,
// but the model must stay correct before it too).
func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// nextGrowth is the next growth boundary after now on the fixed
// grid of `minutes`-minute periods from EPOCH, shifted by the
// player's per-player offset (Model.Farming.js nextGrowth).
func nextGrowth(now, minutes, offset int64) int64 {
	period := minutes * minuteMillis
	return epochMillis + (floorDiv(now-epochMillis+offset, period)+1)*period - offset
}

// tickIndex is the five-minute growth tick a timestamp belongs
// to, from the same epoch and player offset.
func tickIndex(at, offset int64) int64 {
	return floorDiv(at-epochMillis+offset, growthTickMillis)
}

// emptyPatch builds a fresh patch state (Model.Farming.js
// emptyPatch): stage 0, no compost, unwatered, growing,
// plantExperiencePending false (the TS literal; the HERB
// default is applied by plantExperiencePending below).
func emptyPatch(now int64, farm map[string]any, weeds int) map[string]any {
	return map[string]any{
		"stage": 0, "weeds": weeds, "compost": 0, "watered": false,
		"status": "growing", "checked": false, "protected": false,
		"lives": 0, "plantExperiencePending": false,
		"nextAt":    nextGrowth(now, growthTickMinutes, farmOffset(farm)),
		"plantedAt": now,
	}
}

// startingLives is the produce count a fresh crop starts with
// (Model.Farming.js startingLives).
func startingLives(crop *Crop, compost int) int {
	if crop == nil {
		return 1
	}
	if compostableYieldTypes[crop.Type] {
		return 3 + compost
	}
	if crop.Type == "CORAL" {
		return 6
	}
	if crop.Type == "GRAPES" {
		return 5
	}
	if crop.Lives < 1 {
		return 1
	}
	return crop.Lives
}

// diseaseChance is the per-growth-cycle disease probability
// (Model.Farming.js diseaseChance): the published numerator
// already includes the zero roll, so modifiers apply to the
// rolls above zero and the final +1 restores it.
func diseaseChance(crop *Crop, compost int, watered, iasor bool) float64 {
	rolls := diseaseNumerator(crop) - 1
	if watered {
		rolls = int(math.Floor(float64(rolls) * wateredMultiplier))
	}
	mult := []float64{1, 0.5, 0.2, 0.1}[clampInt(compost, 0, 3)]
	rolls = int(math.Floor(float64(rolls) * mult))
	if iasor {
		rolls = int(math.Floor(float64(rolls) * iasorMultiplier))
	}
	return float64(rolls+1) / float64(diseaseDenominator)
}

// Herb low life-save parameters (Model.Farming.js HERB_LOW).
var herbLow = map[string]int{
	"GUAM": 25, "MARRENTILL": 28, "TARROMIN": 31, "HARRALANDER": 36,
	"GOUTWEED": 39, "RANARR": 39, "TOADFLAX": 43, "IRIT": 46,
	"AVANTOE": 50, "KWUARM": 54, "SNAPDRAGON": 57, "HUASCA": 59,
	"CADANTINE": 60, "LANTADYME": 64, "DWARF_WEED": 67, "TORSTOL": 71,
}

// Textile-hop low/high life-save parameters (TEXTILE_HOP_CTS).
var textileHopCTS = map[string][2]int{
	"FLAX": {140, 194}, "HEMP": {120, 178}, "COTTON": {82, 142},
}

// Allotment/hop low life-save parameters (CROP_LOW).
var cropLow = map[string]int{
	"POTATO": 101, "ONION": 105, "CABBAGE": 107, "TOMATO": 112,
	"SWEETCORN": 88, "STRAWBERRY": 103, "BARLEY": 103,
	"HAMMERSTONE": 104, "ASGARNIAN": 108, "KRANDORIAN": 121,
	"WILDBLOOD": 128,
}

// Coral low/high life-save parameters (CORAL_CTS).
var coralCTS = map[string][2]int{
	"ELKHORN_CORAL": {85, 182}, "PILLAR_CORAL": {25, 180},
	"UMBRAL_CORAL": {-50, 178},
}

// saveLifeChance is the per-harvest life-save probability
// (Model.Farming.js saveLifeChance): the Wiki-published CTS
// endpoints, interpolated by Farming level and boosted by
// secateurs (+10% on the listed types), the Farming cape (+5%
// on herbs), the Falador diary (+N lives, never applies in Go —
// no diary answerer) and Attas (+5%).
func saveLifeChance(crop *Crop, level int, secateurs, cape bool, diary int, attas bool) float64 {
	if crop == nil {
		return 0
	}
	var low, high int
	switch {
	case crop.Type == "HERB":
		low, high = herbLow[crop.Key], 80
	case coralCTS[crop.Key] != [2]int{}:
		low, high = coralCTS[crop.Key][0], coralCTS[crop.Key][1]
	case crop.Type == "SEAWEED":
		low, high = 150, 210
	case crop.Key == "CACTUS":
		low, high = -76, 178
	case crop.Key == "GRAPE":
		low, high = -50, 180
	case crop.Key == "SNAPE_GRASS":
		low, high = 148, 195
	case crop.Key == "WATERMELON":
		low, high = 126, 180
	case crop.Key == "YANILLIAN":
		low, high = 116, 180
	case crop.Key == "JUTE":
		low, high = 113, 180
	case textileHopCTS[crop.Key] != [2]int{}:
		low, high = textileHopCTS[crop.Key][0], textileHopCTS[crop.Key][1]
	case cropLow[crop.Key] != 0:
		low, high = cropLow[crop.Key], 180
	default:
		// Unpublished CTS endpoints, estimated from Wiki yields;
		// not claimed as exact OSRS rates.
		switch {
		case crop.Type == "ALLOTMENT" || crop.Type == "HOPS":
			low, high = 100, 180
		case crop.Type == "BUSH" || crop.Key == "POTATO_CACTUS":
			low, high = 90, 190
		default:
			low, high = 25, 80
		}
	}
	items := 0.0
	if secateurs {
		switch crop.Type {
		case "ALLOTMENT", "HERB", "HOPS", "GRAPES", "BUSH", "CELASTRUS", "CORAL":
			items += secateursYieldBonus
		}
	}
	if cape && crop.Type == "HERB" {
		items += farmingCapeYieldBonus
	}
	boost := func(value int) int {
		v := int(math.Floor(float64(value) * (1 + items)))
		v += diary
		if attas {
			v = int(math.Floor(float64(v) * (1 + attasYieldBonus)))
		}
		return v
	}
	level = clampInt(level, 1, 99)
	chance := float64(1+int(math.Floor(float64(boost(low)*(99-level)+boost(high)*(level-1))/98+0.5))) / float64(yieldDenominator)
	if chance < 0 {
		return 0
	}
	if max := float64(yieldDenominator-1) / float64(yieldDenominator); chance > max {
		return max
	}
	return chance
}

// activeAnima returns the key of the anima plant currently
// active on the farm, or "" (Model.Farming.js activeAnima).
func activeAnima(t *Tables, farm map[string]any, at int64) string {
	for _, entry := range patchStates(t, farm) {
		state := entry.state
		cropKey := stString(state, "crop")
		if cropKey == "" {
			continue
		}
		crop := t.Crops[cropKey]
		if crop == nil || crop.Type != "ANIMA" {
			continue
		}
		plantedAt := stInt64(state, "plantedAt")
		nextAt := stInt64(state, "nextAt")
		stage := stInt(state, "stage")
		if at >= plantedAt && at < nextAt+int64(8-stage-1)*640*minuteMillis && stString(state, "status") != "dead" {
			return cropKey
		}
	}
	return ""
}

// kronosGrowth returns the number of growth stages a Kronos
// boost applies at this tick (1 normally; 1 + skips while Kronos
// is active). Skips are rolled once per (at, minutes) key and
// cached, so offline and online growth agree.
func kronosGrowth(t *Tables, farm map[string]any, at, minutes int64, random func() float64, skips map[string]int) int {
	if activeAnima(t, farm, at) != "KRONOS" {
		return 1
	}
	key := itoa64(at) + ":" + itoa64(minutes)
	extra, ok := skips[key]
	if !ok {
		extra = 0
		for extra < kronosMaxStageSkips && random() < kronosStageSkipChance {
			extra++
		}
		skips[key] = extra
	}
	return 1 + extra
}

// diseaseFree reports whether a planted crop cannot catch
// disease (Model.Farming.js diseaseFree): protected, cured,
// immune crops (Poison Ivy, Hespori, Crystal tree, all anima
// and grapes), the Troll Stronghold / Weiss herb patches, the
// Hosidius / Falador / Fortis / Harmony protections, and the
// flower-patch protections for allotments.
func diseaseFree(t *Tables, farm map[string]any, patch *Patch, state map[string]any, at int64) bool {
	crop := t.Crops[stString(state, "crop")]
	if crop == nil {
		return false
	}
	if stBool(state, "protected") || stBool(state, "diseaseFree") {
		return true
	}
	switch crop.Key {
	case "POISON_IVY", "HESPORI", "CRYSTAL_TREE":
		return true
	}
	if crop.Type == "ANIMA" || crop.Type == "GRAPES" {
		return true
	}
	// Troll Stronghold and Weiss use the same herb growth states,
	// with permanent immunity.
	if crop.Type == "HERB" && ((patch.X >= 2800 && patch.X <= 2840 && patch.Y >= 3670 && patch.Y <= 3710) ||
		(patch.X >= 2830 && patch.X <= 2870 && patch.Y >= 3920 && patch.Y <= 3950)) {
		return true
	}
	if stBool(farm, "hosidiusProtected") && patch.X >= 1720 && patch.X <= 1760 && patch.Y >= 3540 && patch.Y <= 3565 {
		return true
	}
	if stBool(farm, "faladorProtected") && patch.Type == "TREE" && patch.X == 3003 && patch.Y == 3372 {
		return true
	}
	if stBool(farm, "fortisProtected") && patch.Type == "HERB" && patch.X == 1581 && patch.Y == 3094 {
		return true
	}
	// Harmony Island's diary unlock grants a permanently
	// disease-free herb patch.
	if patch.Type == "HERB" && patch.X == 3789 && patch.Y == 2837 && patch.Z == 0 {
		return true
	}
	if crop.Type != "ALLOTMENT" {
		return false
	}
	for _, p := range t.Patches {
		if p.Type != "FLOWER" || p.Z != patch.Z || absInt(p.X-patch.X) >= 32 || absInt(p.Y-patch.Y) >= 32 {
			continue
		}
		s := farmPatches(farm)[p.Key()]
		flower, ok := s.(map[string]any)
		if !ok || flower == nil || stInt64(flower, "plantedAt") > at {
			continue
		}
		if stBool(flower, "scarecrow") && crop.Key == "SWEETCORN" {
			return true
		}
		if stString(flower, "status") != "grown" {
			continue
		}
		flowerCrop := stString(flower, "crop")
		if flowerCrop == "WHITE_LILY" ||
			(flowerCrop == "MARIGOLD" && (crop.Key == "POTATO" || crop.Key == "ONION" || crop.Key == "TOMATO")) ||
			(flowerCrop == "ROSEMARY" && crop.Key == "CABBAGE") ||
			(flowerCrop == "NASTURTIUM" && crop.Key == "WATERMELON") {
			return true
		}
	}
	return false
}

// patchEntry is one patch with state, from patchStates.
type patchEntry struct {
	patch *Patch
	state map[string]any
}

// patchStates yields the farm's patch states that resolve to a
// known patch, so a farm is walked by the patches it has state
// for rather than by every patch in the game.
func patchStates(t *Tables, farm map[string]any) []patchEntry {
	if t == nil || farm == nil {
		return nil
	}
	var out []patchEntry
	for key, raw := range farmPatches(farm) {
		patch := t.PatchByKey[key]
		if patch == nil {
			continue
		}
		state, ok := raw.(map[string]any)
		if !ok || state == nil {
			continue
		}
		out = append(out, patchEntry{patch: patch, state: state})
	}
	return out
}

// stageAt is the stage a healthy crop has reached `tick` growth
// ticks after `plantedTick` (Model.Farming.js stageAt). Unlike
// the live state this ignores disease, so it only describes the
// Wiki schedule.
func stageAt(crop *Crop, plantedTick, tick int64) int {
	if crop == nil {
		return 0
	}
	stage, at := 0, plantedTick
	for stage < crop.Stages && at < tick {
		// Growth ticks align to the cycle's own five-minute
		// grid, not counted from the previous stage, so a
		// yew's 5-minute first stage rejoins the 40-minute grid.
		cycle := int64(stageMinutes(crop, stage) / growthTickMinutes)
		next := (floorDiv(at, cycle) + 1) * cycle
		if next > tick {
			break
		}
		at = next
		stage++
	}
	return stage
}

// growing reports whether advanceFarm still has growth to apply
// to a planted state.
func growing(t *Tables, state map[string]any) bool {
	if state == nil {
		return false
	}
	cropKey := stString(state, "crop")
	if cropKey == "" {
		return false
	}
	// An undying crop's disease waits for a cure
	// ("farming:plant-rules").
	if stString(state, "status") == "dead" ||
		(stString(state, "status") == "diseased" && stBool(state, "undying")) {
		return false
	}
	if stString(state, "status") == "grown" {
		crop := t.Crops[cropKey]
		if crop == nil || (crop.Regrow == 0 && !stBool(state, "stump")) {
			return false
		}
	}
	return true
}

// weeding reports whether advanceFarm still regrows weeds on an
// unplanted state.
func weeding(farm map[string]any, patch *Patch, state map[string]any) bool {
	if state == nil || patch == nil {
		return false
	}
	return patch.Type != "GRAPES" && patch.Type != "CORAL" &&
		stString(state, "crop") == "" && !stBool(state, "scarecrow") &&
		state["bin"] == nil && !stBool(farm, "autoWeed") &&
		stInt(state, "weeds") < 3
}

// nextDue returns when advanceFarm next has something to do for
// this farm, or math.MaxInt64 when nothing is due.
func nextDue(t *Tables, farm map[string]any) int64 {
	due := int64(math.MaxInt64)
	for _, entry := range patchStates(t, farm) {
		if stString(entry.state, "crop") == "REDWOOD" {
			if d := redwoodNextDue(entry.state); d < due {
				due = d
			}
		}
		if growing(t, entry.state) || weeding(farm, entry.patch, entry.state) {
			if nextAt := stInt64(entry.state, "nextAt"); nextAt < due {
				due = nextAt
			}
		}
	}
	return due
}

// advanceTithe advances one Tithe plant to now: an unwatered
// plant dies at its next boundary; a watered one grows a stage
// and needs water again (fertilized plants grow every 30 s,
// others every 60 s).
func advanceTithe(plant map[string]any, now int64) {
	for !stBool(plant, "dead") && stInt(plant, "stage") < 3 && stInt64(plant, "nextAt") <= now {
		if !stBool(plant, "watered") {
			plant["dead"] = true
			break
		}
		plant["stage"] = stInt(plant, "stage") + 1
		plant["watered"] = false
		step := int64(minuteMillis)
		if stBool(plant, "fertilized") {
			step = 30_000
		}
		plant["nextAt"] = stInt64(plant, "nextAt") + step
	}
}

// titheDeposit computes a Tithe fruit deposit: at most 100 -
// score fruit count, harvestXp * 10 per fruit (x20 from 75),
// one point per third fruit, a harvestXp * 250 bonus at 75 and
// +2 points at 100. The score wraps mod 100.
func titheDeposit(score, amount, harvestXp int) (count, newScore, xp, bonus, points int) {
	count = amount
	if max := 100 - score; count > max {
		count = max
	}
	for i := score + 1; i <= score+count; i++ {
		mult := 10
		if i >= 75 {
			mult = 20
		}
		xp += harvestXp * mult
		if i%3 == 0 {
			points++
		}
		if i == 75 {
			bonus = harvestXp * 250
		}
		if i == 100 {
			points += 2
		}
	}
	return count, (score + count) % 100, xp, bonus, points
}

// advanceFarm applies all due growth to a farm, in time order,
// so offline flower/anima protection has the same lifetime as
// online. onMature, when non-nil, is called for each crop that
// matures, after all growth is applied (in time order).
func advanceFarm(t *Tables, farm map[string]any, now int64, random func() float64, onMature func(*Patch, map[string]any, int64)) {
	if t == nil || farm == nil {
		return
	}
	if random == nil {
		random = mathRandFloat64
	}
	for _, entry := range patchStates(t, farm) {
		if stString(entry.state, "crop") == "REDWOOD" {
			redwoodAdvance(entry.state, now)
		}
	}
	kronos := make(map[string]int)
	var planted []patchEntry
	for _, entry := range patchStates(t, farm) {
		if growing(t, entry.state) {
			planted = append(planted, entry)
		}
	}
	type maturedEntry struct {
		patch *Patch
		state map[string]any
		at    int64
	}
	var matured []maturedEntry
	for {
		var due *patchEntry
		for i := range planted {
			entry := &planted[i]
			state := entry.state
			crop := t.Crops[stString(state, "crop")]
			if crop == nil {
				continue
			}
			if stString(state, "status") == "dead" ||
				(stString(state, "status") == "diseased" && stBool(state, "undying")) ||
				(stString(state, "status") == "grown" && crop.Regrow == 0 && !stBool(state, "stump")) {
				continue
			}
			if stInt64(state, "nextAt") <= now && (due == nil || stInt64(state, "nextAt") < stInt64(due.state, "nextAt")) {
				due = entry
			}
		}
		if due == nil {
			break
		}
		patch, state := due.patch, due.state
		crop := t.Crops[stString(state, "crop")]
		at := stInt64(state, "nextAt")
		if stString(state, "status") == "grown" {
			if stBool(state, "stump") {
				state["stump"] = false
				continue
			}
			maximum := startingLives(crop, stInt(state, "compost"))
			// Partial patches need chronological rolls, including
			// anima planting and expiry. Once full, skip empty
			// work in bulk; at most the produce cap needs
			// individual ticks.
			ticks := 1
			if stInt(state, "lives") >= maximum {
				ticks = 1 + int((now-at)/int64(crop.Regrow*minuteMillis))
			}
			if stInt(state, "lives") < maximum {
				state["lives"] = minInt(maximum, stInt(state, "lives")+kronosGrowth(t, farm, at, int64(crop.Regrow), random, kronos))
			}
			state["nextAt"] = at + int64(ticks*crop.Regrow*minuteMillis)
			continue
		}
		if stString(state, "status") == "diseased" {
			state["status"] = "dead"
			continue
		}
		growth := 1
		if crop.Type != "ANIMA" {
			growth = kronosGrowth(t, farm, at, int64(crop.Minutes), random, kronos)
		}
		// Kronos skips still visit every stage and stop at the
		// first disease roll that succeeds.
		for step := 0; step < growth && stString(state, "status") == "growing"; step++ {
			state["stage"] = minInt(crop.Stages, stInt(state, "stage")+1)
			stage := stInt(state, "stage")
			if crop.Type == "ANIMA" {
				if stage >= crop.Stages {
					state["status"] = "dead"
				}
			} else if stage >= crop.Stages {
				state["status"] = "grown"
				state["lives"] = startingLives(crop, stInt(state, "compost"))
				if onMature != nil {
					matured = append(matured, maturedEntry{patch: patch, state: state, at: at})
				}
			} else if _, ok := diseasedStateValues(t, crop, stage); ok &&
				stage < crop.Stages-(boolToInt(crop.Type == "FRUIT_TREE")) &&
				!diseaseFree(t, farm, patch, state, at) &&
				random() < diseaseChance(crop, stInt(state, "compost"), stBool(state, "watered"), activeAnima(t, farm, at) == "IASOR") {
				state["status"] = "diseased"
			}
			state["watered"] = false
		}
		nextMinutes := stageMinutes(crop, stInt(state, "stage"))
		if stString(state, "status") == "diseased" {
			nextMinutes = diseasedMinutes(crop)
		} else if stString(state, "status") == "grown" && crop.Regrow != 0 {
			nextMinutes = crop.Regrow
		}
		state["nextAt"] = nextGrowth(at, int64(nextMinutes), farmOffset(farm))
	}
	for _, entry := range patchStates(t, farm) {
		patch, state := entry.patch, entry.state
		if patch.Type == "GRAPES" || patch.Type == "CORAL" {
			continue
		}
		if stString(state, "crop") != "" || stBool(state, "scarecrow") || state["bin"] != nil || stBool(farm, "autoWeed") {
			continue
		}
		if stInt64(state, "nextAt") <= now {
			elapsed := int((now - stInt64(state, "nextAt")) / growthTickMillis)
			state["weeds"] = minInt(3, stInt(state, "weeds")+1+elapsed)
			state["nextAt"] = nextGrowth(now, growthTickMinutes, farmOffset(farm))
		}
	}
	if onMature != nil {
		for _, entry := range matured {
			onMature(entry.patch, entry.state, entry.at)
		}
	}
}

// diseasedStateValues reports whether the states table has a
// non-null DISEASED render value for a crop at a stage
// (Model.Farming.js: CACHE.states[crop.type][crop.key].DISEASED?.
// [stage] != null).
func diseasedStateValues(t *Tables, crop *Crop, stage int) ([]int, bool) {
	values := t.StateValues(crop.Type, crop.Key, "DISEASED")
	if values == nil || stage < 0 || stage >= len(values) || values[stage] == -1 {
		return nil, false
	}
	return values, true
}

// patchValue returns the varbit render value for a patch state,
// or false when the states table has no value for it
// (Model.Farming.js patchValue).
func patchValue(t *Tables, patch *Patch, state map[string]any) (int, bool) {
	if t == nil || patch == nil || state == nil {
		return 0, false
	}
	states := t.States[patch.Type]
	if stBool(state, "scarecrow") {
		if v, ok := stateValue(states, "SCARECROW", "GROWING", 3); ok {
			return v, true
		}
		return 36, true
	}
	cropKey := stString(state, "crop")
	if cropKey == "" {
		if patch.Type == "GRAPES" {
			if stInt(state, "compost") != 0 {
				return 1, true
			}
			return 0, true
		}
		return stateValue(states, "WEEDS", "GROWING", stInt(state, "weeds"))
	}
	crop := t.Crops[cropKey]
	if crop == nil {
		return 0, false
	}
	visual := states[cropKey]
	if crop.Type == "HESPORI" && stString(state, "status") == "grown" {
		if state["hesporiLoot"] != nil {
			return 8, true
		}
		if stBool(state, "hesporiFight") {
			return 9, true
		}
		return 7, true
	}
	if crop.Type == "CELASTRUS" && stBool(state, "stump") {
		return 28, true
	}
	if crop.Type == "CELASTRUS" && stString(state, "status") == "grown" && stBool(state, "checked") && stInt(state, "lives") == 0 {
		return 17, true
	}
	// The cache distinguishes these actions even though RuneLite
	// coalesces their timer states.
	if crop.Type == "SPIRIT_TREE" && stString(state, "status") == "grown" {
		if stBool(state, "checked") {
			return 20, true
		}
		return 44, true
	}
	if crop.Type == "GRAPES" && stString(state, "status") == "grown" && stBool(state, "checked") {
		return 15 - clampInt(stInt(state, "lives"), 1, 5), true
	}
	if crop.Type == "REDWOOD" && stString(state, "status") == "grown" && stBool(state, "checked") {
		return redwoodValue(state), true
	}
	if stBool(state, "stump") {
		if v, ok := cropStateValue(visual, "STUMP", 0); ok {
			return v, true
		}
		return cropStateValue(visual, "HARVESTABLE", 0)
	}
	if crop.Type == "GRAPES" && stString(state, "status") == "dead" {
		return 15, true
	}
	if stString(state, "status") == "dead" {
		if v, ok := cropStateValue(visual, "DEAD", maxInt(1, stInt(state, "stage"))); ok {
			return v, true
		}
		if v, ok := anyherbDead(t, stInt(state, "stage")); ok {
			return v, true
		}
		return cropStateValue(visual, "GROWING", crop.Stages)
	}
	if stString(state, "status") == "diseased" {
		if v, ok := cropStateValue(visual, "DISEASED", stInt(state, "stage")); ok {
			return v, true
		}
		return cropStateValue(visual, "GROWING", stInt(state, "stage"))
	}
	if stString(state, "status") == "grown" {
		if crop.CheckXP != 0 && !stBool(state, "checked") {
			return cropStateValue(visual, "GROWING", crop.Stages)
		}
		harvest, ok := visual["HARVESTABLE"]
		if !ok || harvest == nil {
			return cropStateValue(visual, "GROWING", crop.Stages)
		}
		index := stInt(state, "lives")
		if crop.Regrow == 0 {
			index--
		}
		index = clampInt(index, 0, len(harvest)-1)
		if v := harvest[index]; v != -1 {
			return v, true
		}
		return harvest[0], true
	}
	if stBool(state, "watered") {
		if v, ok := cropStateValue(visual, "WATERED", stInt(state, "stage")); ok {
			return v, true
		}
	}
	return cropStateValue(visual, "GROWING", stInt(state, "stage"))
}

// stateValue reads states[cropKey][status][index] from a type's
// crop map (the SCARECROW / WEEDS lookups). A -1 entry is the
// JSON null: no value.
func stateValue(states map[string]map[string][]int, cropKey, status string, index int) (int, bool) {
	if states == nil {
		return 0, false
	}
	byCrop, ok := states[cropKey]
	if !ok {
		return 0, false
	}
	return cropStateValue(byCrop, status, index)
}

// cropStateValue reads visual[status][index] from one crop's
// status map. A -1 entry is the JSON null: no value.
func cropStateValue(visual map[string][]int, status string, index int) (int, bool) {
	if visual == nil {
		return 0, false
	}
	values, ok := visual[status]
	if !ok || index < 0 || index >= len(values) {
		return 0, false
	}
	if values[index] == -1 {
		return 0, false
	}
	return values[index], true
}

// anyherbDead returns the ANYHERB DEAD render value for a stage
// (the patchValue dead fallback: visual.DEAD ?? states.ANYHERB?.
// DEAD).
func anyherbDead(t *Tables, stage int) (int, bool) {
	if t == nil {
		return 0, false
	}
	byType, ok := t.States["HERB"]
	if !ok {
		return 0, false
	}
	byCrop, ok := byType["ANYHERB"]
	if !ok {
		return 0, false
	}
	dead, ok := byCrop["DEAD"]
	if !ok {
		return 0, false
	}
	index := maxInt(1, stage)
	if index < 0 || index >= len(dead) || dead[index] == -1 {
		return 0, false
	}
	return dead[index], true
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
