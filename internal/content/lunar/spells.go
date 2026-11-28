// Lunar spellbook core: the spell table and the data tables
// (LunarSpells.ts, 855 lines, commit bfd81e3).
//
// Levels and runes are the CACHE's, not TS literals:
// LunarSpell.cacheRequirements() reads them from the cache
// spell object (LunarSpells.ts:168-176), and every row below
// was verified against the real rev-242 cache with
// cache.GetSpellRequirements / GetSpellByName (probe run
// 2026-11-28, then deleted; cache
// /home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03):
// every level and every rune row below agrees with the cache,
// including the rune order (the cache's param-pair order).
// XP is the Wiki's figure LunarSpells.ts carries per spell
// (SpellData.experience) — the cache spell object carries no
// XP. "NPC Contact" has no cache spell of its own: the cache
// name is "Astral Contact" (LunarSpells.ts:276 maps the alias).
//
// The 15 Lunar teleports (8 single + 7 group,
// LunarSpells.ts:245-264) are NOT here — Worker T owns them.
// The satellites are NOT here either (Cure Me/Other/Group,
// Farming spells, Lunar crafting spells — Phase 51 §2.3).
package lunar

import (
	"strings"
)

// ---- rune ids (ItemIdentifiers.ts) ----

const (
	runeFire   = 554
	runeWater  = 555
	runeAir    = 556
	runeEarth  = 557
	runeMind   = 558
	runeBody   = 559
	runeDeath  = 560
	runeNature = 561
	runeLaw    = 563
	runeCosmic = 564
	runeBlood  = 565
	runeAstral = 9075
)

// castVisuals is one cast's animation, graphic and sound on
// the caster (LunarSpells.ts:29-63, CastVisuals + CASTS +
// UNCAPTURED): the animation, the graphic id (0 for none) and
// its height, the single-player sound id (0 for none) and the
// area sound id (0 for none, heard nearby). Spells no capture
// shows yet play the summon animation (4413) with the Lunar
// teleport graphic (747) at height 92.
type castVisuals struct {
	animation     int
	graphic       int
	graphicHeight int
	sound         int
	areaSound     int
}

// uncapturedVisuals is UNCAPTURED (LunarSpells.ts:40).
var uncapturedVisuals = castVisuals{animation: 4413, graphic: 747, graphicHeight: 92}

// lunarSpell is one LunarSpells SELF / SPELLS / VENGEANCE_OTHER
// row: the cache spell name, the spell id the onSpellDisabled
// gate sees (LunarSpell.spellId(): the cache widget id, except
// Vengeance Other, whose spellId is EffectSpells'
// VENGEANCE_OTHER id 9135 by LunarSpells.ts:253-254, and
// Vengeance, which routes through EffectSpells id 9136),
// the Magic level, the XP, and the rune cost in cache order.
// kind is "self" or "target" (LunarSpells SELF vs SPELLS);
// targetKind refines the targeted spells: "player", "npc" or
// "item".
type lunarSpell struct {
	name       string
	spellID    int
	level      int
	xp         int
	runes      [][2]int
	kind       string
	targetKind string
	visuals    castVisuals
}

// self reports whether the spell is cast straight from the
// spellbook (LunarSpells SELF).
func (s *lunarSpell) self() bool { return s != nil && s.kind == "self" }

// lunarSpells is the 18 non-teleport Lunar entries
// (LunarSpells.ts:220-254, SELF + SPELLS + VENGEANCE_OTHER),
// in TS order: the 10 self-cast spells, then the 7 targeted
// spells, then Vengeance Other. Vengeance is listed with the
// self-cast spells, where TS lists it (SELF's first row).
var lunarSpells = []lunarSpell{
	// SELF (LunarSpells.ts:220-233).
	{name: "Vengeance", spellID: 9136, level: 94, xp: 112, runes: [][2]int{{runeAstral, 4}, {runeDeath, 2}, {runeEarth, 10}}, kind: "self", visuals: castVisuals{animation: 8316, graphic: 726, graphicHeight: 100}},
	{name: "Dream", spellID: 14286978, level: 79, xp: 82, runes: [][2]int{{runeAstral, 2}, {runeCosmic, 1}, {runeBody, 5}}, kind: "self", visuals: uncapturedVisuals},
	{name: "Heal Group", spellID: 14286996, level: 95, xp: 124, runes: [][2]int{{runeAstral, 4}, {runeLaw, 6}, {runeBlood, 3}}, kind: "self", visuals: uncapturedVisuals},
	{name: "Spellbook Swap", spellID: 14286997, level: 96, xp: 130, runes: [][2]int{{runeAstral, 3}, {runeCosmic, 2}, {runeLaw, 1}}, kind: "self", visuals: castVisuals{animation: 6299, graphic: 1062, graphicHeight: 10}},
	{name: "Bake Pie", spellID: 14286958, level: 65, xp: 60, runes: [][2]int{{runeAstral, 1}, {runeWater, 4}, {runeFire, 5}}, kind: "self", visuals: castVisuals{animation: 4413, graphic: 746}},
	{name: "Humidify", spellID: 14286963, level: 68, xp: 65, runes: [][2]int{{runeAstral, 1}, {runeWater, 3}, {runeFire, 1}}, kind: "self", visuals: castVisuals{animation: 6294, graphic: 1061, graphicHeight: 72, areaSound: 3614}},
	{name: "Hunter Kit", spellID: 14286967, level: 71, xp: 70, runes: [][2]int{{runeAstral, 2}, {runeEarth, 2}}, kind: "self", visuals: castVisuals{animation: 6303, graphic: 1074, graphicHeight: 62, sound: 3615}},
	{name: "Magic Imbue", spellID: 14286981, level: 82, xp: 86, runes: [][2]int{{runeAstral, 2}, {runeWater, 7}, {runeFire, 7}}, kind: "self", visuals: uncapturedVisuals},
	{name: "Astral Contact", spellID: 14286961, level: 67, xp: 63, runes: [][2]int{{runeAstral, 1}, {runeCosmic, 1}, {runeAir, 2}}, kind: "self", visuals: castVisuals{animation: 4413, graphic: 728, graphicHeight: 92, sound: 3618}},
	{name: "String Jewellery", spellID: 14286979, level: 80, xp: 83, runes: [][2]int{{runeAstral, 2}, {runeWater, 5}, {runeEarth, 10}}, kind: "self", visuals: castVisuals{animation: 4412, graphic: 730}},
	// SPELLS (LunarSpells.ts:235-243).
	{name: "Energy Transfer", spellID: 14286992, level: 91, xp: 100, runes: [][2]int{{runeAstral, 3}, {runeLaw, 2}, {runeNature, 1}}, kind: "target", targetKind: "player", visuals: uncapturedVisuals},
	{name: "Heal Other", spellID: 14286993, level: 92, xp: 101, runes: [][2]int{{runeAstral, 3}, {runeLaw, 3}, {runeBlood, 1}}, kind: "target", targetKind: "player", visuals: uncapturedVisuals},
	{name: "Stat Spy", spellID: 14286971, level: 75, xp: 76, runes: [][2]int{{runeAstral, 2}, {runeCosmic, 2}, {runeBody, 5}}, kind: "target", targetKind: "player", visuals: uncapturedVisuals},
	{name: "Monster Examine", spellID: 14286960, level: 66, xp: 61, runes: [][2]int{{runeAstral, 1}, {runeCosmic, 1}, {runeMind, 1}}, kind: "target", targetKind: "npc", visuals: castVisuals{animation: 6293, graphic: 1059, graphicHeight: 32, sound: 3620}},
	{name: "Plank Make", spellID: 14286986, level: 86, xp: 90, runes: [][2]int{{runeAstral, 2}, {runeNature, 1}, {runeEarth, 15}}, kind: "target", targetKind: "item", visuals: castVisuals{animation: 6298, graphic: 1063, graphicHeight: 60, sound: 3617}},
	{name: "Stat Restore Pot Share", spellID: 14286980, level: 81, xp: 84, runes: [][2]int{{runeAstral, 2}, {runeWater, 10}, {runeEarth, 10}}, kind: "target", targetKind: "item", visuals: uncapturedVisuals},
	{name: "Boost Potion Share", spellID: 14286983, level: 84, xp: 88, runes: [][2]int{{runeAstral, 3}, {runeWater, 10}, {runeEarth, 12}}, kind: "target", targetKind: "item", visuals: uncapturedVisuals},
	// VENGEANCE_OTHER (LunarSpells.ts:253-254).
	{name: "Vengeance Other", spellID: 9135, level: 93, xp: 108, runes: [][2]int{{runeAstral, 3}, {runeDeath, 2}, {runeEarth, 10}}, kind: "target", targetKind: "player", visuals: castVisuals{animation: 4411}},
}

// spellByName is the spells map (LunarSpells SELF + SPELLS +
// VENGEANCE_OTHER), keyed by the lower-cased spell name, plus
// the "npc contact" alias for Astral Contact
// (LunarSpells.ts:276).
var spellByName = func() map[string]*lunarSpell {
	out := make(map[string]*lunarSpell, len(lunarSpells)+1)
	for i := range lunarSpells {
		out[strings.ToLower(lunarSpells[i].name)] = &lunarSpells[i]
	}
	out["npc contact"] = out["astral contact"]
	return out
}()

// spellFor resolves a spell by its event name (TS
// handleSelf / handlePlayerTarget: name.trim().toLowerCase()),
// or nil when no Lunar spell has that name.
func spellFor(name string) *lunarSpell {
	return spellByName[strings.ToLower(strings.TrimSpace(name))]
}

// ---- data tables (LunarSpells.ts) ----

// pie is one PIES row (LunarSpells.ts:65-70): the uncooked pie
// id maps to the baked pie id, the Cooking level and the
// Cooking XP (Wiki: Bake Pie).
type pie struct {
	baked   int
	cookLvl int
	cookXP  int
}

// pies is PIES: uncooked pie -> baked pie, Cooking level,
// Cooking XP.
var pies = map[int]pie{
	2321: {2325, 10, 78}, 2319: {2327, 20, 110}, 7168: {7170, 29, 128}, 2317: {2323, 30, 130},
	7176: {7178, 34, 138}, 7186: {7188, 47, 164}, 19656: {19662, 52, 180}, 21684: {21690, 60, 200},
	7196: {7198, 70, 210}, 22789: {22795, 73, 220}, 7206: {7208, 85, 240}, 7216: {7218, 95, 260},
}

// waterContainers is WATER_CONTAINERS (LunarSpells.ts:72-75):
// empty vessel -> filled (Wiki: Humidify). Farming adds
// seedlings and part-filled watering cans through the
// "magic:water-containers" event.
var waterContainers = map[int]int{
	1925: 1929, 1923: 1921, 1935: 1937, 229: 227, 6667: 6668, 1980: 4458, 434: 1761,
	1825: 1823, 1827: 1823, 1829: 1823, 1831: 1823, 5331: 5340,
}

// unstrung is UNSTRUNG (LunarSpells.ts:77-80): unstrung amulet
// -> strung amulet (Wiki: String Jewellery); 4 Crafting XP
// each (STRING_CRAFTING_XP).
var unstrung = map[int]int{
	1673: 1692, 1675: 1694, 1677: 1696, 1679: 1698, 1681: 1700, 1683: 1702,
	21099: 21108, 21102: 21111, 21105: 21114, 4082: 4081, 4022: 4021, 1714: 1716, 1720: 1722,
}

// stringCraftingXP is STRING_CRAFTING_XP (LunarSpells.ts:81).
const stringCraftingXP = 4

// plank is one PLANKS row (LunarSpells.ts:83-86): the log maps
// to the plank id and the coin price, 70% of the sawmill's
// price (Wiki: Plank Make).
type plank struct {
	plankID int
	coins   int
}

// planks is PLANKS: log -> plank, coins.
var planks = map[int]plank{
	1511: {960, 70}, 1521: {8778, 175}, 6333: {8780, 350}, 6332: {8782, 1050},
	32904: {31432, 1750}, 32907: {31435, 3500}, 32910: {31438, 5250},
}

// plankConfirmVarbits is PLANK_CONFIRM_VARBITS
// (LunarSpells.ts:91-94): the Settings confirmations
// (420-423) by log — basic, oak, teak and mahogany. With one
// on, the spell asks before it takes coins for that log.
var plankConfirmVarbits = map[int]int{1511: 624, 1521: 2319, 6333: 2320, 6332: 3939}

// hunterKitID is HUNTER_KIT (LunarSpells.ts:95): the kit item.
const hunterKitID = 11159

// hunterKitContents is HUNTER_KIT_CONTENTS
// (LunarSpells.ts:97-98): the Hunter gear the kit opens into;
// a player holding all of them is refused (Wiki: Hunter Kit).
var hunterKitContents = []int{10150, 10010, 10006, 10031, 10029, 596, 11260, 10008, 34631}

// ---- repeat spacings (LunarSpells.ts:103-111) ----

// stringTicks is STRING_TICKS (3): String Jewellery repeats
// every 3 ticks.
const stringTicks = 3

// bakeTicks is BAKE_TICKS (3): Bake Pie repeats every 3 ticks.
const bakeTicks = 3

// plankTicks is PLANK_TICKS (6): Plank Make repeats every 6
// ticks after the first repeat.
const plankTicks = 6

// plankFirstRepeatTicks is PLANK_FIRST_REPEAT_TICKS (5): the
// first Plank Make repeat comes 5 ticks after the click.
const plankFirstRepeatTicks = 5

// ---- Monster Examine (LunarSpells.ts:113-117) ----

// monsterStatsInterface is MONSTER_STATS_INTERFACE (522):
// the interface Monster Examine mounts in the magic tab.
const monsterStatsInterface = 522

// monsterStatsClose is MONSTER_STATS_CLOSE (17): the child
// id that closes the Monster Examine stats.
const monsterStatsClose = 17

// monsterStatsScript is MONSTER_STATS_SCRIPT (1179): the
// client script the stats string is sent to.
const monsterStatsScript = 1179

// ---- timers (LunarSpells.ts:119-139) ----

// magicImbueTicks is MAGIC_IMBUE_TICKS (21): Magic Imbue
// lasts 21 ticks (12.6 s), its cooldown as long (Wiki).
const magicImbueTicks = 21

// healGroupCooldownTicks is HEAL_GROUP_COOLDOWN_TICKS (150):
// Heal Group's cooldown, 90 s (Wiki).
const healGroupCooldownTicks = 150

// dreamHealTicks is DREAM_HEAL_TICKS (33): Dream heals 1
// Hitpoint every 20 s on its own timer (Wiki).
const dreamHealTicks = 33

// energyTransferHitpoints is ENERGY_TRANSFER_HITPOINTS (10):
// Energy Transfer costs the caster 10 Hitpoints (Wiki).
const energyTransferHitpoints = 10

// ---- Vengeance (EffectSpells.ts:127-141) ----

// vengeanceCooldownTicks is VENGEANCE_COOLDOWN_SECONDS (30 s)
// in ticks: Vengeance and Vengeance Other share one 50-tick
// cooldown, on the caster (Wiki: Vengeance_Other).
const vengeanceCooldownTicks = 50

// spellbookSwapTicks is the Spellbook Swap duration (200
// ticks, 2 minutes, LunarSpells.ts swapTo).
const spellbookSwapTicks = 200
