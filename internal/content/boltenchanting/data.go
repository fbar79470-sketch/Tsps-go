// BoltEnchanting data: data/bolt-enchanting.json at
// upstream commit bfd81e3, transcribed with per-row
// citations. The JSON file is not copied into the repo.
// Item ids are the ItemIdentifiers.ts values the JSON's
// ItemIds names resolve to (verified against that file and
// against the real rev-242 cache's item names, probe run
// 2026-12-06: every id below carries the display name its
// comment gives). The spell widget id is the cache's
// (CacheDefinitions.getSpellByName("Crossbow Bolt
// Enchantments").widgetId, Cast.BoltEnchanting.js:70),
// probe-verified the same way.
package boltenchanting

// spellName is DATA.spell (bolt-enchanting.json:3): the
// spellbook entry the onSpellCast hook claims.
const spellName = "Crossbow Bolt Enchantments"

// spellWidgetID is the cache spell widget id every gem's
// BoltSpell reports as its spellId (Cast.BoltEnchanting.js:
// 41-58, 70): getSpellByName(DATA.spell).widgetId.
const spellWidgetID = 14286861

// boltsPerCast is DATA.boltsPerCast (bolt-enchanting.json:4):
// one cast enchants up to ten bolts.
const boltsPerCast = 10

// Menu and cast constants (Cast.BoltEnchanting.js:14-25).
const (
	// noBoltsMessage is NO_BOLTS_MESSAGE (line 14).
	noBoltsMessage = "You have no bolts to enchant."
	// successMessage is SUCCESS_MESSAGE (line 15), sent as
	// a spam (filterable) line.
	successMessage = "The magic of the runes coaxes out the true nature of the gem tips."
	// menuTitle is MENU_TITLE (line 16).
	menuTitle = "How many sets of bolts to enchant?"
	// menuMode is MENU_MODE (line 18): clientscript 2046's
	// first argument for this menu.
	menuMode = 3
	// maxSets is MAX_SETS (line 19): the most sets the
	// menu offers, and the startEnchanting clamp.
	maxSets = 10
	// castAnimation is CAST_ANIMATION (line 20).
	castAnimation = 4462
	// castGraphic is CAST_GRAPHIC (line 21), played at the
	// Graphic default height (no height argument in TS).
	castGraphic = 759
	// castSound is CAST_SOUND (line 22).
	castSound = 2921
	// secondCastTicks is SECOND_CAST_TICKS (line 24): the
	// second cast follows 2 ticks after the first.
	secondCastTicks = 2
	// castTicks is CAST_TICKS (line 25): then one cast
	// every 3 ticks.
	castTicks = 3
	// spamChatType is ChatType.SPAM (105), the typed
	// message the success line rides on
	// (Cast.BoltEnchanting.js:105).
	spamChatType = 105
	// inventorySpaceMessage is castOnce's room refusal
	// (Cast.BoltEnchanting.js:94).
	inventorySpaceMessage = "You don't have enough inventory space."
)

// rune ids (ItemIdentifiers.ts).
const (
	runeFire   = 554
	runeWater  = 555
	runeAir    = 556
	runeEarth  = 557
	runeMind   = 558
	runeDeath  = 560
	runeNature = 561
	runeLaw    = 563
	runeCosmic = 564
	runeBlood  = 565
	runeSoul   = 566
)

// gemRow is one bolt-enchanting.json gems row: the gem
// name, the Magic level, the base XP per cast, the rune
// cost per cast, and the bolt pairs it enchants
// ([input, output] item ids).
type gemRow struct {
	gem   string
	level int
	xp    float64
	runes [][2]int
	bolts [][2]int
}

// gemRows is the transcribed gems array
// (bolt-enchanting.json:5-25), in file order.
var gemRows = []gemRow{
	// bolt-enchanting.json:6-7 — Opal, level 4, 9 XP.
	{gem: "Opal", level: 4, xp: 9,
		runes: [][2]int{{runeAir, 2}, {runeCosmic, 1}},
		bolts: [][2]int{{879, 9236}, {21955, 21932}}}, // OPAL_BOLTS -> OPAL_BOLTS_E_, OPAL_DRAGON_BOLTS -> OPAL_DRAGON_BOLTS_E_
	// bolt-enchanting.json:8-9 — Sapphire, level 7, 17.5 XP.
	{gem: "Sapphire", level: 7, xp: 17.5,
		runes: [][2]int{{runeWater, 1}, {runeCosmic, 1}, {runeMind, 1}},
		bolts: [][2]int{{9337, 9240}, {21963, 21940}}}, // SAPPHIRE_BOLTS -> SAPPHIRE_BOLTS_E_, SAPPHIRE_DRAGON_BOLTS -> SAPPHIRE_DRAGON_BOLTS_E_
	// bolt-enchanting.json:10-11 — Jade, level 14, 19 XP.
	{gem: "Jade", level: 14, xp: 19,
		runes: [][2]int{{runeEarth, 2}, {runeCosmic, 1}},
		bolts: [][2]int{{9335, 9237}, {21957, 21934}}}, // JADE_BOLTS -> JADE_BOLTS_E_, JADE_DRAGON_BOLTS -> JADE_DRAGON_BOLTS_E_
	// bolt-enchanting.json:12-13 — Pearl, level 24, 29.5 XP.
	{gem: "Pearl", level: 24, xp: 29.5,
		runes: [][2]int{{runeWater, 2}, {runeCosmic, 1}},
		bolts: [][2]int{{880, 9238}, {21959, 21936}}}, // PEARL_BOLTS -> PEARL_BOLTS_E_, PEARL_DRAGON_BOLTS -> PEARL_DRAGON_BOLTS_E_
	// bolt-enchanting.json:14-15 — Emerald, level 27, 37 XP.
	{gem: "Emerald", level: 27, xp: 37,
		runes: [][2]int{{runeAir, 3}, {runeCosmic, 1}, {runeNature, 1}},
		bolts: [][2]int{{9338, 9241}, {21965, 21942}}}, // EMERALD_BOLTS -> EMERALD_BOLTS_E_, EMERALD_DRAGON_BOLTS -> EMERALD_DRAGON_BOLTS_E_
	// bolt-enchanting.json:16-17 — Red Topaz, level 29, 33 XP.
	{gem: "Red Topaz", level: 29, xp: 33,
		runes: [][2]int{{runeFire, 2}, {runeCosmic, 1}},
		bolts: [][2]int{{9336, 9239}, {21961, 21938}}}, // TOPAZ_BOLTS -> TOPAZ_BOLTS_E_, TOPAZ_DRAGON_BOLTS -> TOPAZ_DRAGON_BOLTS_E_
	// bolt-enchanting.json:18-19 — Ruby, level 49, 59 XP.
	{gem: "Ruby", level: 49, xp: 59,
		runes: [][2]int{{runeFire, 5}, {runeBlood, 1}, {runeCosmic, 1}},
		bolts: [][2]int{{9339, 9242}, {21967, 21944}}}, // RUBY_BOLTS -> RUBY_BOLTS_E_, RUBY_DRAGON_BOLTS -> RUBY_DRAGON_BOLTS_E_
	// bolt-enchanting.json:20-21 — Diamond, level 57, 67 XP.
	{gem: "Diamond", level: 57, xp: 67,
		runes: [][2]int{{runeEarth, 10}, {runeCosmic, 1}, {runeLaw, 2}},
		bolts: [][2]int{{9340, 9243}, {21969, 21946}, {34690, 34696}}}, // DIAMOND_BOLTS -> DIAMOND_BOLTS_E_, DIAMOND_DRAGON_BOLTS -> DIAMOND_DRAGON_BOLTS_E_, DIAMOND_ASCENSION_BOLTS -> DIAMOND_ASCENSION_BOLTS_E_
	// bolt-enchanting.json:22-23 — Dragonstone, level 68, 78 XP.
	{gem: "Dragonstone", level: 68, xp: 78,
		runes: [][2]int{{runeEarth, 15}, {runeCosmic, 1}, {runeSoul, 1}},
		bolts: [][2]int{{9341, 9244}, {21971, 21948}}}, // DRAGONSTONE_BOLTS -> DRAGONSTONE_BOLTS_E_, DRAGONSTONE_DRAGON_BOLTS -> DRAGONSTONE_DRAGON_BOLTS_E_
	// bolt-enchanting.json:24-25 — Onyx, level 87, 97 XP.
	{gem: "Onyx", level: 87, xp: 97,
		runes: [][2]int{{runeFire, 20}, {runeCosmic, 1}, {runeDeath, 1}},
		bolts: [][2]int{{9342, 9245}, {21973, 21950}, {34702, 34708}}}, // ONYX_BOLTS -> ONYX_BOLTS_E_, ONYX_DRAGON_BOLTS -> ONYX_DRAGON_BOLTS_E_, ONYX_ASCENSION_BOLTS -> ONYX_ASCENSION_BOLTS_E_
}

// boltRecipe is one flattened recipe (Cast.BoltEnchanting.js
// loadRecipes, lines 41-62): one per gem and bolt kind —
// the gem's spell row, the level, the input bolt id and
// the output bolt id.
type boltRecipe struct {
	gem      *gemRow
	level    int
	inputID  int
	outputID int
}

// boltRecipes is the flattened recipe list, in gem order
// then bolt order (TS loadRecipes pushes in that order).
var boltRecipes = func() []*boltRecipe {
	var out []*boltRecipe
	for i := range gemRows {
		gem := &gemRows[i]
		for _, pair := range gem.bolts {
			out = append(out, &boltRecipe{gem: gem, level: gem.level, inputID: pair[0], outputID: pair[1]})
		}
	}
	return out
}()

// outputRecipes maps an enchanted bolt id back to its
// recipe (Cast.BoltEnchanting.js:71 outputRecipes).
var outputRecipes = func() map[int]*boltRecipe {
	out := make(map[int]*boltRecipe, len(boltRecipes))
	for _, recipe := range boltRecipes {
		out[recipe.outputID] = recipe
	}
	return out
}()

// recipeForOutput resolves a menu choice's output id to
// its recipe, or nil (TS outputRecipes.get).
func recipeForOutput(outputID int) *boltRecipe {
	return outputRecipes[outputID]
}
