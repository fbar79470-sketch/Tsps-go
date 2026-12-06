package game

import (
	"fmt"
	"strings"
)

// Teleport spells: the port of SpellTeleports.ts (102
// lines), the teleport half of LunarSpells.ts
// (LunarTeleport + the TELEPORTS / GROUP_TELEPORTS
// tables, LunarSpells.ts:195-264) and the Arceuus
// teleports (ArceuusTeleportSpell + the TELEPORTS
// table, ArceuusSpells.ts:97-271) at commit bfd81e3 —
// the 46 in-scope teleport spells (11 standard + 8
// Ancient + 8 Lunar single + 7 Lunar group + 12
// Arceuus), their levels, XP, runes, destinations and
// quest gates, and the cast flows that spend the
// runes, run the teleport and grant the Magic XP.
//
// The standard and Ancient rows are transcribed
// verbatim from SpellTeleports.ts:63-102 (the table's
// rune() helper takes (id, amount = 1); the destination
// is the centre of the 5x5 square the spell lands in —
// the SpellTeleports plugin picks the tile).
//
// The Lunar rows' XP and destinations are transcribed
// verbatim from LunarSpells.ts:245-264; their levels
// and runes are NOT in TS (LunarSpell.
// cacheRequirements, LunarSpells.ts:168-176, reads them
// from the cache spell object) and are the rev-242
// cache values, verified against the live cache with
// CacheDefinitions.GetSpellRequirements on 2026-11-28
// (probe over
// /home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03;
// probe deleted after use):
//   - Moonclan 69: law 563, astral 9075x2, earth 557x2
//   - Ourania 71: law, astral x2, earth x6
//   - Waterbirth 72: law, astral x2, water 555
//   - Barbarian 75: law x2, astral x2, fire 554x3
//   - Khazard 78: law x2, astral x2, water x4
//   - Fishing Guild 85: law x3, astral x3, water x10
//   - Catherby 87: law x3, astral x3, water x10
//   - Ice Plateau 89: law x3, astral x3, water x8
//   - Tele Group Moonclan 70: law, astral x2, earth x4
//   - Tele Group Waterbirth 73: law, astral x2, water x5
//   - Tele Group Barbarian 76: law x2, astral x2, fire x6
//   - Tele Group Khazard 79: law x2, astral x2, water x8
//   - Tele Group Fishing Guild 86: law x3, astral x3,
//     water x14
//   - Tele Group Catherby 88: law x3, astral x3, water x15
//   - Tele Group Ice Plateau 90: law x3, astral x3,
//     water x16
//
// CORRECTION to PHASE51_PLAN.md §2.2: the plan's Lunar
// levels (Ourania 69, Waterbirth 71, Barbarian 76,
// Khazard 80, Fishing Guild 89, Catherby 92, Ice
// Plateau 96; groups 67, 72, 77, 81, 90, 93, 99) do
// NOT match the rev-242 cache — the cache values above
// are the ones the live client charges, and the table
// uses them. The plan's Lunar XP figures do match
// LunarSpells.ts and are used verbatim.
//
// The Arceuus rows are transcribed verbatim from
// ArceuusSpells.ts:257-270 (level, experience, runes,
// destination, quest); the map keys are the cache
// spell names lowercased (ArceuusSpells.handleSpell
// routes on the trimmed, lowercased cache name,
// ArceuusSpells.ts:295-312). Respawn's destination is
// GameConstants.DEFAULT_LOCATION (GameConstants.ts:35,
// = WORLD_SPAWN, the world definition's spawn): the
// row carries the world.json ground truth
// (DefaultRespawnLocation's default) and the cast
// resolves DefaultRespawnLocation live, so the
// coordinator's world-spawn override applies.
//
// The Arceuus Ape Atoll Teleport shares the standard
// one's name ("ape atoll teleport"): the lookup is
// book-aware (name + spellbook), so each book's click
// resolves to its own row. A click on a teleport of
// another book falls through unhandled, exactly as
// SpellTeleports.handleSelf returns false for another
// book's spell.

// teleportSpellDef is one teleport spell: the
// TeleportData of SpellTeleports.ts:7-13 (spellbook,
// level, experience, runes, destination) plus the
// Lunar group flag (GROUP_TELEPORTS rows teleport
// nearby players too) and the Arceuus quest gate
// (TeleportSpell.quest, ArceuusSpells.ts:24-31).
type teleportSpellDef struct {
	name        string
	spellbook   Spellbook
	level       int
	experience  float64
	runes       []Item
	destination Location
	// group is a Lunar group teleport
	// (LunarSpells.ts:256-264).
	group bool
	// questKey, questName and questMessage are the
	// Arceuus quest gate (ArceuusSpells.ts:30): the
	// "quest:is-complete" key, the quest's display name
	// for the default refusal line, and the spell's own
	// refusal line when it has one. An empty questKey is
	// ungated. Only Arceuus rows carry a quest; the
	// standard book's quest locks stay unenforced
	// (Phase 51 residual).
	questKey     string
	questName    string
	questMessage string
}

// priestInPerilTeleportMessage is PRIEST_IN_PERIL.
// message (ArceuusSpells.ts:143-147), the refusal line
// the Salve Graveyard, Fenkenstrain's Castle and
// Barrows teleports share.
const priestInPerilTeleportMessage = "You must have completed Priest in Peril and received Drezel's warning to cast this spell."

// teleportSpellDefs is every in-scope teleport spell,
// in upstream declaration order: standard 11, then
// Ancient 8 (SpellTeleports.ts:63-102), then Lunar
// single 8, then Lunar group 7
// (LunarSpells.ts:245-264), then Arceuus 12
// (ArceuusSpells.ts:257-270).
var teleportSpellDefs = []teleportSpellDef{
	// Standard (SpellTeleports.ts:64-74).
	{"varrock teleport", SpellbookNormal, 25, 35, []Item{NewItem(563, 1), NewItem(556, 3), NewItem(554, 1)}, Location{X: 3213, Y: 3424, Z: 0}, false, "", "", ""},                     // SpellTeleports.ts:64
	{"lumbridge teleport", SpellbookNormal, 31, 41, []Item{NewItem(563, 1), NewItem(556, 3), NewItem(557, 1)}, Location{X: 3221, Y: 3218, Z: 0}, false, "", "", ""},                   // SpellTeleports.ts:65
	{"falador teleport", SpellbookNormal, 37, 48, []Item{NewItem(563, 1), NewItem(556, 3), NewItem(555, 1)}, Location{X: 2965, Y: 3378, Z: 0}, false, "", "", ""},                     // SpellTeleports.ts:66
	{"teleport to house", SpellbookNormal, 40, 30, []Item{NewItem(563, 1), NewItem(556, 1), NewItem(557, 1)}, Location{X: 2953, Y: 3224, Z: 0}, false, "", "", ""},                    // SpellTeleports.ts:67
	{"camelot teleport", SpellbookNormal, 45, 55.5, []Item{NewItem(563, 1), NewItem(556, 5)}, Location{X: 2757, Y: 3478, Z: 0}, false, "", "", ""},                                    // SpellTeleports.ts:68
	{"kourend castle teleport", SpellbookNormal, 48, 58, []Item{NewItem(563, 2), NewItem(555, 1), NewItem(554, 1)}, Location{X: 1641, Y: 3673, Z: 0}, false, "", "", ""},              // SpellTeleports.ts:69
	{"ardougne teleport", SpellbookNormal, 51, 61, []Item{NewItem(563, 2), NewItem(555, 2)}, Location{X: 2661, Y: 3302, Z: 0}, false, "", "", ""},                                     // SpellTeleports.ts:70
	{"civitas illa fortis teleport", SpellbookNormal, 54, 64, []Item{NewItem(563, 2), NewItem(557, 1), NewItem(554, 1)}, Location{X: 1681, Y: 3133, Z: 0}, false, "", "", ""},         // SpellTeleports.ts:71
	{"watchtower teleport", SpellbookNormal, 58, 68, []Item{NewItem(563, 2), NewItem(557, 2)}, Location{X: 2549, Y: 3112, Z: 2}, false, "", "", ""},                                   // SpellTeleports.ts:72
	{"trollheim teleport", SpellbookNormal, 61, 68, []Item{NewItem(563, 2), NewItem(554, 2)}, Location{X: 2890, Y: 3679, Z: 0}, false, "", "", ""},                                    // SpellTeleports.ts:73
	{"ape atoll teleport", SpellbookNormal, 64, 74, []Item{NewItem(563, 2), NewItem(555, 2), NewItem(554, 2), NewItem(1963, 1)}, Location{X: 2796, Y: 2798, Z: 0}, false, "", "", ""}, // SpellTeleports.ts:74
	// Ancient (SpellTeleports.ts:75-82).
	{"paddewwa teleport", SpellbookAncient, 54, 64, []Item{NewItem(563, 2), NewItem(556, 1), NewItem(554, 1)}, Location{X: 3097, Y: 9880, Z: 0}, false, "", "", ""}, // SpellTeleports.ts:75
	{"senntisten teleport", SpellbookAncient, 60, 70, []Item{NewItem(563, 2), NewItem(566, 1)}, Location{X: 3320, Y: 3338, Z: 0}, false, "", "", ""},                // SpellTeleports.ts:76
	{"kharyrll teleport", SpellbookAncient, 66, 76, []Item{NewItem(563, 2), NewItem(565, 1)}, Location{X: 3492, Y: 3471, Z: 0}, false, "", "", ""},                  // SpellTeleports.ts:77
	{"lassar teleport", SpellbookAncient, 72, 82, []Item{NewItem(563, 2), NewItem(555, 4)}, Location{X: 3002, Y: 3470, Z: 0}, false, "", "", ""},                    // SpellTeleports.ts:78
	{"dareeyak teleport", SpellbookAncient, 78, 88, []Item{NewItem(563, 2), NewItem(556, 2), NewItem(554, 3)}, Location{X: 2966, Y: 3696, Z: 0}, false, "", "", ""}, // SpellTeleports.ts:79
	{"carrallanger teleport", SpellbookAncient, 84, 94, []Item{NewItem(563, 2), NewItem(566, 2)}, Location{X: 3156, Y: 3666, Z: 0}, false, "", "", ""},              // SpellTeleports.ts:80
	{"annakarl teleport", SpellbookAncient, 90, 100, []Item{NewItem(563, 2), NewItem(565, 2)}, Location{X: 3288, Y: 3886, Z: 0}, false, "", "", ""},                 // SpellTeleports.ts:81
	{"ghorrock teleport", SpellbookAncient, 96, 106, []Item{NewItem(563, 2), NewItem(555, 8)}, Location{X: 2977, Y: 3873, Z: 0}, false, "", "", ""},                 // SpellTeleports.ts:82
	// Lunar single (LunarSpells.ts:245-254; level/runes
	// are the rev-242 cache values — see the file
	// header).
	{"moonclan teleport", SpellbookLunar, 69, 66, []Item{NewItem(563, 1), NewItem(9075, 2), NewItem(557, 2)}, Location{X: 2114, Y: 3915, Z: 0}, false, "", "", ""},       // LunarSpells.ts:246
	{"ourania teleport", SpellbookLunar, 71, 69, []Item{NewItem(563, 1), NewItem(9075, 2), NewItem(557, 6)}, Location{X: 2468, Y: 3246, Z: 0}, false, "", "", ""},        // LunarSpells.ts:247
	{"waterbirth teleport", SpellbookLunar, 72, 71, []Item{NewItem(563, 1), NewItem(9075, 2), NewItem(555, 1)}, Location{X: 2546, Y: 3754, Z: 0}, false, "", "", ""},     // LunarSpells.ts:248
	{"barbarian teleport", SpellbookLunar, 75, 76, []Item{NewItem(563, 2), NewItem(9075, 2), NewItem(554, 3)}, Location{X: 2543, Y: 3569, Z: 0}, false, "", "", ""},      // LunarSpells.ts:249
	{"khazard teleport", SpellbookLunar, 78, 80, []Item{NewItem(563, 2), NewItem(9075, 2), NewItem(555, 4)}, Location{X: 2636, Y: 3167, Z: 0}, false, "", "", ""},        // LunarSpells.ts:250
	{"fishing guild teleport", SpellbookLunar, 85, 89, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 10)}, Location{X: 2613, Y: 3391, Z: 0}, false, "", "", ""}, // LunarSpells.ts:251
	{"catherby teleport", SpellbookLunar, 87, 92, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 10)}, Location{X: 2802, Y: 3449, Z: 0}, false, "", "", ""},      // LunarSpells.ts:252
	{"ice plateau teleport", SpellbookLunar, 89, 96, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 8)}, Location{X: 2975, Y: 3938, Z: 0}, false, "", "", ""},    // LunarSpells.ts:253
	// Lunar group (LunarSpells.ts:256-264).
	{"tele group moonclan", SpellbookLunar, 70, 67, []Item{NewItem(563, 1), NewItem(9075, 2), NewItem(557, 4)}, Location{X: 2110, Y: 3915, Z: 0}, true, "", "", ""},       // LunarSpells.ts:257
	{"tele group waterbirth", SpellbookLunar, 73, 72, []Item{NewItem(563, 1), NewItem(9075, 2), NewItem(555, 5)}, Location{X: 2546, Y: 3754, Z: 0}, true, "", "", ""},     // LunarSpells.ts:258
	{"tele group barbarian", SpellbookLunar, 76, 77, []Item{NewItem(563, 2), NewItem(9075, 2), NewItem(554, 6)}, Location{X: 2543, Y: 3569, Z: 0}, true, "", "", ""},      // LunarSpells.ts:259
	{"tele group khazard", SpellbookLunar, 79, 81, []Item{NewItem(563, 2), NewItem(9075, 2), NewItem(555, 8)}, Location{X: 2636, Y: 3167, Z: 0}, true, "", "", ""},        // LunarSpells.ts:260
	{"tele group fishing guild", SpellbookLunar, 86, 90, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 14)}, Location{X: 2613, Y: 3391, Z: 0}, true, "", "", ""}, // LunarSpells.ts:261
	{"tele group catherby", SpellbookLunar, 88, 93, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 15)}, Location{X: 2802, Y: 3449, Z: 0}, true, "", "", ""},      // LunarSpells.ts:262
	{"tele group ice plateau", SpellbookLunar, 90, 99, []Item{NewItem(563, 3), NewItem(9075, 3), NewItem(555, 16)}, Location{X: 2975, Y: 3938, Z: 0}, true, "", "", ""},   // LunarSpells.ts:263
	// Arceuus (ArceuusSpells.ts:257-270). Rune ids:
	// earth 557, water 555, fire 554, mind 558, law 563,
	// nature 561, blood 565, soul 566.
	{"arceuus library teleport", SpellbookArceuus, 6, 9.5, []Item{NewItem(557, 2), NewItem(563, 1)}, Location{X: 1632, Y: 3838, Z: 0}, false, "", "", ""},                                                                                // ArceuusSpells.ts:257
	{"draynor manor teleport", SpellbookArceuus, 17, 16, []Item{NewItem(557, 1), NewItem(555, 1), NewItem(563, 1)}, Location{X: 3108, Y: 3352, Z: 0}, false, "", "", ""},                                                                 // ArceuusSpells.ts:258
	{"battlefront teleport", SpellbookArceuus, 23, 19, []Item{NewItem(557, 1), NewItem(554, 1), NewItem(563, 1)}, Location{X: 1348, Y: 3739, Z: 0}, false, "", "", ""},                                                                   // ArceuusSpells.ts:259
	{"mind altar teleport", SpellbookArceuus, 28, 22, []Item{NewItem(558, 1), NewItem(563, 2)}, Location{X: 2980, Y: 3510, Z: 0}, false, "", "", ""},                                                                                     // ArceuusSpells.ts:260
	{"respawn teleport", SpellbookArceuus, 34, 27, []Item{NewItem(566, 1), NewItem(563, 1)}, Location{X: 3089, Y: 3524, Z: 0}, false, "", "", ""},                                                                                        // ArceuusSpells.ts:261 (GameConstants.DEFAULT_LOCATION; resolved live at cast)
	{"salve graveyard teleport", SpellbookArceuus, 40, 30, []Item{NewItem(566, 2), NewItem(563, 1)}, Location{X: 3432, Y: 3461, Z: 0}, false, "priest_in_peril", "Priest in Peril", priestInPerilTeleportMessage},                        // ArceuusSpells.ts:262
	{"fenkenstrain's castle teleport", SpellbookArceuus, 48, 50, []Item{NewItem(557, 1), NewItem(566, 1), NewItem(563, 1)}, Location{X: 3548, Y: 3528, Z: 0}, false, "priest_in_peril", "Priest in Peril", priestInPerilTeleportMessage}, // ArceuusSpells.ts:263
	{"west ardougne teleport", SpellbookArceuus, 61, 68, []Item{NewItem(566, 2), NewItem(563, 2)}, Location{X: 2500, Y: 3291, Z: 0}, false, "biohazard", "Biohazard", ""},                                                                // ArceuusSpells.ts:264
	{"harmony island teleport", SpellbookArceuus, 65, 74, []Item{NewItem(566, 1), NewItem(561, 1), NewItem(563, 1)}, Location{X: 3797, Y: 2866, Z: 0}, false, "great_brain_robbery", "The Great Brain Robbery", ""},                      // ArceuusSpells.ts:265
	{"cemetery teleport", SpellbookArceuus, 71, 82, []Item{NewItem(565, 1), NewItem(566, 1), NewItem(563, 1)}, Location{X: 2978, Y: 3763, Z: 0}, false, "", "", ""},                                                                      // ArceuusSpells.ts:266
	{"barrows teleport", SpellbookArceuus, 83, 90, []Item{NewItem(566, 2), NewItem(565, 1), NewItem(563, 2)}, Location{X: 3565, Y: 3315, Z: 0}, false, "priest_in_peril", "Priest in Peril", priestInPerilTeleportMessage},               // ArceuusSpells.ts:268
	{"ape atoll teleport", SpellbookArceuus, 90, 100, []Item{NewItem(566, 2), NewItem(565, 2), NewItem(563, 2)}, Location{X: 2770, Y: 9100, Z: 0}, false, "monkey_madness_i", "Monkey Madness I", ""},                                    // ArceuusSpells.ts:270
}

// TeleportSpellInfo is the exported view of one
// teleport spell, for content that reads the table
// (the spell:landing-tile handler's standard centres).
// Runes is a copy; mutating it never touches the
// table.
type TeleportSpellInfo struct {
	Name        string
	Spellbook   Spellbook
	Level       int
	Experience  float64
	Runes       []Item
	Destination Location
	Group       bool
}

// lookupTeleportSpell finds a teleport spell by name
// and spellbook (trimmed, case-insensitive — the TS
// Map key is the lowercased name,
// SpellTeleports.ts:93-94; each book's handleSelf
// routes only its own spells). The book matters for
// "ape atoll teleport", which the standard and
// Arceuus books share.
func lookupTeleportSpell(name string, book Spellbook) (teleportSpellDef, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, def := range teleportSpellDefs {
		if def.name == key && def.spellbook == book {
			return def, true
		}
	}
	return teleportSpellDef{}, false
}

// LookupTeleportSpell finds a teleport spell by name
// and returns its exported view, or false. The runes
// are copied out of the table. The name-only view
// returns the first row of that name in table order
// ("ape atoll teleport" resolves to the standard
// row); cast routing uses the book-aware lookup.
func LookupTeleportSpell(name string) (TeleportSpellInfo, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	var def teleportSpellDef
	ok := false
	for _, row := range teleportSpellDefs {
		if row.name == key {
			def, ok = row, true
			break
		}
	}
	if !ok {
		return TeleportSpellInfo{}, false
	}
	runes := make([]Item, len(def.runes))
	copy(runes, def.runes)
	return TeleportSpellInfo{
		Name:        def.name,
		Spellbook:   def.spellbook,
		Level:       def.level,
		Experience:  def.experience,
		Runes:       runes,
		Destination: def.destination,
		Group:       def.group,
	}, true
}

// teleportSpellBase is the spellBase a teleport cast
// checks and pays through (Spell.canCast, shared with
// Charge's base): id 0 (TeleportSpell.spellId,
// SpellTeleports.ts:18; ArceuusTeleportSpell.spellId,
// ArceuusSpells.ts:102), the table's level and runes,
// the table's book. Members follows TS: the Spell
// default is false (Spell.ts:79), LunarSpell sets
// true (LunarSpells.ts:162), and the non-Normal books
// are members-only (Spell.ts:78), so Arceuus rows are
// members too; canCastSpell does not enforce members
// either way.
func teleportSpellBase(def teleportSpellDef) *spellBase {
	return &spellBase{
		id:        0,
		level:     def.level,
		runes:     def.runes,
		spellbook: def.spellbook,
		members:   def.spellbook == SpellbookLunar || def.spellbook == SpellbookArceuus,
		// Teleports use the shared cast delay (Spell
		// base default, Spell.ts:239-241): a paid cast
		// stamps magic:next-cast-at.
		sharedDelay: true,
		offensive:   false,
	}
}

// teleportSpellBaseXP is the XP a teleport cast grants
// (SpellTeleports.ts:54, LunarSpells.ts:190): the
// table's float, rounded to the nearest integer — the
// spellXP rule (combat_spells.go), so Camelot's 55.5
// pays 56. The known integer-truncation gap is
// untouched; XP math is not changed.
func teleportSpellBaseXP(def teleportSpellDef) int {
	return spellXP(def.experience)
}

// grantTeleportXP grants the cast's Magic XP.
func grantTeleportXP(player *Player, def teleportSpellDef) {
	if player == nil || player.Skills() == nil {
		return
	}
	player.Skills().AddExperiences(SkillMagic, teleportSpellBaseXP(def))
}

// lunarDefenceGate is the Lunar 40-Defence gate
// (LunarSpell.castable, LunarSpells.ts:179-185): a
// Lunar spell needs at least 40 Defence. False sends the
// refusal line.
func lunarDefenceGate(player *Player) bool {
	if player == nil || player.Skills() == nil {
		return false
	}
	if player.Skills().MaxLevel(SkillDefence) < 40 {
		player.SendMessage("You need at least level 40 Defence to cast Lunar spells.")
		return false
	}
	return true
}

// teleportArrival emits "spell:teleport-arrival" for a
// cast (SpellTeleports.ts:52-53, LunarSpells.ts:204):
// the player, the spell name, and the spellbook option
// cast ("" when the cast had none).
func teleportArrival(player *Player, name, option string) func() {
	return func() {
		emitPlayerEvent(player, SpellTeleportArrivalEventName, &SpellTeleportArrivalPayload{
			Player: player,
			Name:   name,
			Option: option,
		})
	}
}

// landingTileFor asks where a standard spellbook
// teleport lands ("spell:landing-tile",
// SpellTeleports.plugin.js landingTile): the request
// starts at the spell's destination (the 5x5 centre)
// and a handler replaces it with a tile of the
// square. Without a handler the centre stands. Only
// the spell's own destination is asked about — an
// explicit destination (a picked tile, a house
// portal's) is already where the cast goes.
func landingTileFor(player *Player, def teleportSpellDef) Location {
	request := &SpellLandingTileRequest{Name: def.name, Tile: def.destination}
	emitPlayerEvent(player, SpellLandingTileEventName, request)
	return request.Tile
}

// HandleTeleportSelf is SpellTeleports.handleSelf
// (SpellTeleports.ts:91-102) for the standard and
// Ancient books, plus the Lunar teleport route
// (LunarSpells.handleSelf's teleport and group
// branches, LunarSpells.ts:280-322) and the Arceuus
// teleport route (ArceuusSpells.handleSpell's
// TELEPORTS branch, ArceuusSpells.ts:310-311): the
// self-cast route the widget-action dispatch calls
// after the onSpellCast emit
// (NetworkBuilder.ts:1060-1075). True when name is a
// teleport spell of the player's book — the cast is
// then attempted, refusals included. False for any
// other name, and for a teleport of another book (TS:
// "a spell of another book isn't this one's"): the
// caller tries the next self-cast route. The cast
// goes to the spell's own destination.
func HandleTeleportSelf(player *Player, name string) bool {
	return HandleTeleportSelfTo(player, name, nil, "")
}

// HandleTeleportSelfTo is HandleTeleportSelf with an
// explicit destination and spellbook option: the
// Varrock Grand Exchange option and Teleport to
// House's "outside" pass the destination they go to
// (SpellTeleports.ts:86-90); a nil destination uses
// the spell's own. The option names the spellbook
// option cast, for the arrival event.
func HandleTeleportSelfTo(player *Player, name string, destination *Location, option string) bool {
	if player == nil {
		return false
	}
	def, ok := lookupTeleportSpell(name, player.Spellbook())
	if !ok {
		return false
	}
	dest := def.destination
	if destination != nil {
		dest = *destination
	} else if def.spellbook == SpellbookNormal {
		// A standard spellbook teleport lands on a
		// tile of its 5x5 square (SpellTeleports.ts
		// table comment); the tile is picked before
		// the checks, as the plugin picks it before
		// handleSelf (SpellTeleports.plugin.js
		// castStandard).
		dest = landingTileFor(player, def)
	} else if def.name == "respawn teleport" {
		// Respawn goes to GameConstants.DEFAULT_LOCATION
		// (ArceuusSpells.ts:261), the world spawn the
		// coordinator installs as DefaultRespawnLocation;
		// resolve it at cast time so a world-spawn
		// override applies (the table row carries the
		// world.json ground truth).
		dest = DefaultRespawnLocation
	}
	if def.group {
		return castGroupTeleport(player, def, dest)
	}
	if def.spellbook == SpellbookLunar {
		return castLunarTeleport(player, def, dest, option)
	}
	if def.spellbook == SpellbookArceuus {
		return castArceuusTeleport(player, def, dest, option)
	}
	return castStandardTeleport(player, def, dest, option)
}

// castStandardTeleport is TeleportSpell.cast
// (SpellTeleports.ts:33-43): checkReqs + canCast
// (check), then the "spell:teleport-confirm" ask
// (a plugin may claim first; nothing is taken until
// it says go, when the checks run again), then the
// completion pays, teleports (ANCIENT for the Ancient
// book, else NORMAL) and grants the XP. Always true
// (the click is handled).
func castStandardTeleport(player *Player, def teleportSpellDef, destination Location, option string) bool {
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, def.name) || !canCastSpell(player, base, def, false) {
		return true
	}
	request := &SpellTeleportConfirmRequest{
		Player:      player,
		Name:        def.name,
		Destination: destination,
		Option:      option,
	}
	request.Proceed = func() *Task {
		return completeStandardTeleport(player, def, destination, option)
	}
	emitPlayerEvent(player, SpellTeleportConfirmEventName, request)
	if !request.Handled {
		request.Proceed()
	}
	return true
}

// completeStandardTeleport is TeleportSpell.complete
// (SpellTeleports.ts:45-54): the checks run again,
// then the runes are paid, the teleport starts and
// the Magic XP is granted. Nil when a re-check
// refuses, or when no task scheduler is installed
// (TeleportTaskSubmitInstalled — a paid cast that
// cannot land must never happen).
func completeStandardTeleport(player *Player, def teleportSpellDef, destination Location, option string) *Task {
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, def.name) ||
		!canCastSpell(player, base, def, false) ||
		!TeleportTaskSubmitInstalled() ||
		!canCastSpell(player, base, def, true) {
		return nil
	}
	task := Teleport(player, destination, TeleportTypeForSpellbook(def.spellbook), teleportArrival(player, def.name, option), nil)
	grantTeleportXP(player, def)
	return task
}

// arceuusQuestGate is the quest gate of
// ArceuusTeleportSpell.cast (ArceuusSpells.ts:112-122):
// a quest-gated teleport needs its quest complete
// before any other check or cost. The gate reads the
// Hooks.QuestGate seam (the coordinator wires it to
// the "quests:equipment-requirements" config plus the
// "quest:is-complete" emit, ArceuusSpells.ts:114-116);
// a nil seam is not satisfied, so the gate fails
// closed until a quest system answers. False sends
// the refusal line: the spell's own message when it
// has one, else "You need to complete <quest> to cast
// this spell." (ArceuusSpells.ts:118-119).
func arceuusQuestGate(player *Player, def teleportSpellDef) bool {
	if def.questKey == "" {
		return true
	}
	if Hooks.QuestGate != nil && Hooks.QuestGate(player, def.questKey) {
		return true
	}
	message := def.questMessage
	if message == "" {
		message = fmt.Sprintf("You need to complete %s to cast this spell.", def.questName)
	}
	player.SendMessage(message)
	return false
}

// castArceuusTeleport is ArceuusTeleportSpell.cast
// (ArceuusSpells.ts:111-130): the quest gate first,
// then checkReqs + canCast (check), then the
// "spell:teleport-confirm" ask (mirroring
// castStandardTeleport — no Arceuus destination is
// Wilderness, so the warning path is inert, and the
// event keeps plugin confirm behavior uniform), then
// the completion re-checks, pays, teleports (ARCEUUS)
// and grants the XP. Always true (the click is
// handled).
func castArceuusTeleport(player *Player, def teleportSpellDef, destination Location, option string) bool {
	if !arceuusQuestGate(player, def) {
		return true
	}
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, def.name) || !canCastSpell(player, base, def, false) {
		return true
	}
	request := &SpellTeleportConfirmRequest{
		Player:      player,
		Name:        def.name,
		Destination: destination,
		Option:      option,
	}
	request.Proceed = func() *Task {
		return completeArceuusTeleport(player, def, destination, option)
	}
	emitPlayerEvent(player, SpellTeleportConfirmEventName, request)
	if !request.Handled {
		request.Proceed()
	}
	return true
}

// completeArceuusTeleport is the confirm completion
// of ArceuusTeleportSpell.cast
// (ArceuusSpells.ts:124-128), shaped like
// completeStandardTeleport: the checks run again,
// then the runes are paid, the ARCEUUS teleport
// starts and the Magic XP is granted. Nil when a
// re-check refuses, or when no task scheduler is
// installed (a paid cast that cannot land must never
// happen). The quest gate is not re-run: TS gates
// only at cast start (ArceuusSpells.ts:112-122).
func completeArceuusTeleport(player *Player, def teleportSpellDef, destination Location, option string) *Task {
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, def.name) ||
		!canCastSpell(player, base, def, false) ||
		!TeleportTaskSubmitInstalled() ||
		!canCastSpell(player, base, def, true) {
		return nil
	}
	task := Teleport(player, destination, TeleportTypeArceuus, teleportArrival(player, def.name, option), nil)
	grantTeleportXP(player, def)
	return task
}

// castLunarTeleport is LunarTeleport.castTeleport
// (LunarSpells.ts:199-208): checkReqs + castable
// (the 40-Defence gate, then canCast check), then
// TeleportHandler.confirm ("teleport:confirm" — the
// boat-at-sea warning), then the pay (runes + the
// cast, whose visuals are null for a teleport), the
// LUNAR teleport with the arrival event, and the XP.
// Always true (the click is handled).
func castLunarTeleport(player *Player, def teleportSpellDef, destination Location, option string) bool {
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, "") || !lunarDefenceGate(player) || !canCastSpell(player, base, def, false) {
		return true
	}
	ConfirmTeleport(player, destination, func(item *Item) {
		if !lunarDefenceGate(player) || !canCastSpell(player, base, def, false) ||
			!TeleportTaskSubmitInstalled() ||
			!canCastSpell(player, base, def, true) {
			return
		}
		Teleport(player, destination, TeleportTypeLunar, teleportArrival(player, def.name, option), nil)
		grantTeleportXP(player, def)
	}, DefaultWildernessLevelLimit, TeleportConfirmOptions{})
	return true
}

// castGroupTeleport is LunarSpells.castGroupTeleport
// (LunarSpells.ts:301-322): checkReqs + castable for
// the caster, then confirm, then the caster pays, is
// teleported (LUNAR, with the arrival event) and gains
// the XP — and the players nearby go too. A passenger
// is asked too (the boat-at-sea warning) before they
// go, pays nothing and gains no XP. Always true (the
// click is handled).
func castGroupTeleport(player *Player, def teleportSpellDef, destination Location) bool {
	base := teleportSpellBase(def)
	if !CheckTeleportReqs(player, destination, DefaultWildernessLevelLimit, "") || !lunarDefenceGate(player) || !canCastSpell(player, base, def, false) {
		return true
	}
	ConfirmTeleport(player, destination, func(item *Item) {
		if !lunarDefenceGate(player) || !canCastSpell(player, base, def, false) ||
			!TeleportTaskSubmitInstalled() ||
			!canCastSpell(player, base, def, true) {
			return
		}
		Teleport(player, destination, TeleportTypeLunar, teleportArrival(player, def.name, ""), nil)
		grantTeleportXP(player, def)
		teleportNearbyPlayers(player, destination)
	}, DefaultWildernessLevelLimit, TeleportConfirmOptions{})
	return true
}

// teleportNearbyPlayers is the group spread of
// castGroupTeleport (LunarSpells.ts:313-318): every
// nearby player (LunarSpells.forNearbyPlayers,
// LunarSpells.ts:778-786 — within 1 tile, accepting
// aid, alive, in the same instance, not in a duel)
// who passes checkReqs is asked too, then teleported.
// The caster's own teleport has already started when
// this runs (Teleport only schedules its task — the
// move lands ticks later), so "nearby" is still
// measured from the origin tile.
func teleportNearbyPlayers(player *Player, destination Location) {
	if player == nil {
		return
	}
	for _, target := range player.LocalPlayers() {
		if target == nil || target == player {
			continue
		}
		if !groupTeleportAccepts(target) {
			continue
		}
		if !target.Location().IsWithinDistance(player.Location(), 1) {
			continue
		}
		if target.PrivateArea() != player.PrivateArea() {
			continue
		}
		passenger := target
		if !CheckTeleportReqs(passenger, destination, DefaultWildernessLevelLimit, "") {
			continue
		}
		ConfirmTeleport(passenger, destination, func(item *Item) {
			Teleport(passenger, destination, TeleportTypeLunar, nil, nil)
		}, DefaultWildernessLevelLimit, TeleportConfirmOptions{})
	}
}

// groupTeleportAccepts is the accepts-aid / alive /
// not-in-a-duel part of LunarSpells.forNearbyPlayers
// (LunarSpells.ts:778-786): the "accept-aid"
// attribute is not false (absent accepts), the
// player is alive, and they are not in a duel.
func groupTeleportAccepts(target *Player) bool {
	if target == nil {
		return false
	}
	if target.GetAttribute("accept-aid") == false {
		return false
	}
	if target.Skills() == nil || target.Skills().CurrentLevel(SkillHitpoints) <= 0 {
		return false
	}
	if duelling := target.Dueling(); duelling != nil && duelling.InDuel() {
		return false
	}
	return true
}
