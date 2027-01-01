// The Arceuus self-cast spell table (ArceuusSpells.ts
// SELF_SPELLS, :170-254): the ten utility rows (:172-244)
// and the nine Resurrect thrall rows (:245-253, Slice D2).
// The twelve teleports are the engine's table (Slice B);
// the four reanimations are item spells (reanimation.go).
package arceuus

import (
	"strings"

	"osrs-go-server/internal/game"
)

// ---- rune ids (ArceuusSpells.ts rune() literals; PHASE63_PLAN.md §1.1) ----

const (
	runeAir    = 556
	runeEarth  = 557
	runeFire   = 554
	runeMind   = 558
	runeBody   = 559
	runeNature = 561
	runeDeath  = 560
	runeCosmic = 564
	runeBlood  = 565
	runeSoul   = 566
	runeWrath  = 21880
)

// cooldownTicks converts a TS cooldown duration in ms to
// ticks (Spell.ts:279-284: ceil(duration /
// GAME_ENGINE_PROCESSING_CYCLE_RATE), 600 ms per tick).
func cooldownTicks(durationMs int) int64 {
	return int64((durationMs + 599) / 600)
}

// arceuusSpell is one ArceuusSpells SELF_SPELLS row
// (ArceuusSpells.ts:33-41, SelfSpell): the cache spell name
// (the map key, lower case), the spell id the
// onSpellDisabled gate sees, the Magic level, the XP, the
// rune cost in TS order, the cast animation/graphic/message,
// the cooldown (attribute, ticks, message), the
// handleSpell-level pre-check (ArceuusSpells.ts:277-312:
// runs before the cast, so before the cooldown), the
// SelfSpell.blocked check (runs after the cooldown, before
// runes), and the effect. preCheck/blocked return the
// refusal message, or "" to proceed. castDelay is
// SelfSpell.castDelay (ArceuusSelfSpell.usesSharedCastDelay,
// ArceuusSpells.ts:73): only the nine Resurrect thrall rows
// set it (:245-253), so only they read and stamp the shared
// "magic:next-cast-at" delay in pay. thrall carries a
// Resurrect row's summon parameters (the ArceuusThralls.
// summon arguments, ArceuusSpells.ts:245-253); nil on every
// other row. The reanimation item spells (reanimation.go)
// reuse this shape for their checkOnly/pay pair, with
// thrall nil and castDelay false, as ReanimationSpell's
// base Spell does (ArceuusItemSpells.ts:10-20).
type arceuusSpell struct {
	name        string
	spellID     int
	level       int
	xp          int
	runes       [][2]int
	animation   int
	graphic     int
	message     string
	cooldown    string // attribute; "" for none
	cooldownAt  int64  // ticks
	cooldownMsg func(a *arceuus, player *game.Player) string
	castDelay   bool
	thrall      *game.ThrallSpec
	preCheck    func(a *arceuus, player *game.Player) string
	blocked     func(a *arceuus, player *game.Player) string
	effect      func(a *arceuus, player *game.Player)
}

// staticCooldownMsg builds a cooldown message func from a
// fixed line (SelfSpell.cooldown.message as a string).
func staticCooldownMsg(msg string) func(a *arceuus, player *game.Player) string {
	return func(a *arceuus, player *game.Player) string { return msg }
}

// ---- Resurrect thralls (ArceuusSpells.ts:148-157, 245-253) ----

// thrallCooldownAttribute is THRALL_COOLDOWN.attribute
// (ArceuusSpells.ts:148): the shared 10-second cooldown all
// nine Resurrect spells stamp. The TS cooldown carries no
// message, so a cast inside it refuses silently (the cast
// order in cast.go). 10_000 ms is 17 ticks
// (cooldownTicks: ceil(10000/600)).
const thrallCooldownAttribute = "arceuus:thrall-until"

// resurrectAnimation is RESURRECT (ArceuusSpells.ts:154):
// human_spellcast_resurrect, 8973.
const resurrectAnimation = 8973

// The thrall kinds' cast graphics, impact graphics and rise
// animations (ArceuusSpells.ts:155-157: GHOST, SKELETON,
// ZOMBIE — the *_raised spawn animations since revision 237).
const (
	ghostCastGraphic      = 1873
	ghostImpactGraphic    = 1903
	ghostRiseAnimation    = 13683
	skeletonCastGraphic   = 1874
	skeletonImpactGraphic = 1904
	skeletonRiseAnimation = 13684
	zombieCastGraphic     = 1875
	zombieImpactGraphic   = 1905
	zombieRiseAnimation   = 13685
)

// bookOfTheDeadID is the Book of the dead the handleSpell
// thrall gate requires equipped (ArceuusSpells.ts:304:
// getEquipment().contains(25818) — TS tests the whole worn
// container, not one slot; the book is a shield-slot item,
// so the readings agree on any wearable state).
const bookOfTheDeadID = 25818

// The handleSpell thrall refusals (ArceuusSpells.ts:300,
// 305), sent by the Resurrect rows' pre-check before the
// cooldown, as TS sends them before the cast.
const (
	thrallPvPMessage  = "You cannot summon a Thrall during PvP combat."
	thrallBookMessage = "You need the Book of the dead and enough Prayer points to summon that Thrall."
)

// thrallGate is the handleSpell thrall pre-check
// (ArceuusSpells.ts:297-307): PvP combat first — the
// player's combat target is a player, or the player is
// being attacked by a player (getTarget()?.isPlayer() ||
// getAttacker()?.isPlayer(), :298-299) — then the Book of
// the dead equipped with current Prayer at least the
// tier's cost (:303-304; TS derives the cost from the spell
// name's tier word, :297, the row carries it here). "" to
// proceed.
func thrallGate(player *game.Player, prayerCost int) string {
	if player == nil {
		return thrallBookMessage
	}
	if combat := player.GetCombat(); combat != nil {
		if target := combat.Target(); target != nil && target.IsPlayer() {
			return thrallPvPMessage
		}
		if attacker := combat.Attacker(); attacker != nil && attacker.IsPlayer() {
			return thrallPvPMessage
		}
	}
	if !wearsBookOfTheDead(player) || player.Skills() == nil ||
		player.Skills().CurrentLevel(game.SkillPrayer) < prayerCost {
		return thrallBookMessage
	}
	return ""
}

// wearsBookOfTheDead reports whether the Book of the dead
// is in the worn container (Equipment.contains,
// ArceuusSpells.ts:304).
func wearsBookOfTheDead(player *game.Player) bool {
	if player == nil {
		return false
	}
	eq := player.Equipment()
	if eq == nil {
		return false
	}
	for _, item := range eq.GetValidItems() {
		if item.ID() == bookOfTheDeadID {
			return true
		}
	}
	return false
}

// resurrectSpell builds one Resurrect thrall row
// (ArceuusSpells.ts:245-253): the shared 10-second cooldown
// with no message, castDelay set (the shared cast delay),
// the RESURRECT animation with the kind's cast graphic, the
// handleSpell thrall gate as the pre-check, and the summon
// as the effect (ArceuusThralls.summon, ArceuusThralls.ts:22
// — the engine's game.SummonThrall, which deducts the
// Prayer cost, replaces the previous thrall and plays the
// rise animation and impact graphic). The cast's Magic XP
// follows the effect in cast(), as TS grants it after the
// effect (ArceuusSpells.ts:100-101).
func resurrectSpell(name string, spellID, level, xp int, runes [][2]int, castGraphic int, spec game.ThrallSpec) arceuusSpell {
	s := spec
	return arceuusSpell{
		name: name, spellID: spellID, level: level, xp: xp,
		runes:     runes,
		animation: resurrectAnimation, graphic: castGraphic,
		cooldown: thrallCooldownAttribute, cooldownAt: cooldownTicks(10_000),
		castDelay: true,
		thrall:    &s,
		preCheck: func(a *arceuus, player *game.Player) string {
			// Content may refuse a thrall here (the
			// Prifddinas rabbit cave): ask before the
			// other gates, as upstream's handleSpell
			// asks magic:can-resurrect-thrall. Phase 187
			// gap fix (batch5_a header).
			query := map[string]any{"player": player, "refusal": ""}
			a.emitEvent("magic:can-resurrect-thrall", query)
			if refusal, _ := query["refusal"].(string); refusal != "" {
				return refusal
			}
			return thrallGate(player, s.PrayerCost)
		},
		effect: func(a *arceuus, player *game.Player) {
			game.SummonThrall(player, s)
		},
	}
}

// arceuusSpells is the SELF_SPELLS table in TS order
// (ArceuusSpells.ts:172-253): the ten Slice C utility rows,
// then the nine Resurrect thrall rows. Durations are the TS
// milliseconds converted by cooldownTicks at the row.
var arceuusSpells = []arceuusSpell{
	// ArceuusSpells.ts:172-177. Wiki: lasts a tick per
	// Magic level at casting (the CURRENT level, unlike
	// Shadow Veil's base level).
	{
		name: "ward of arceuus", spellID: 20763, level: 73, xp: 83,
		runes:     [][2]int{{runeSoul, 4}, {runeNature, 2}, {runeCosmic, 1}},
		animation: selfImbueAnimation, graphic: 1851,
		cooldown: "arceuus:ward-cooldown", cooldownAt: cooldownTicks(30_000),
		cooldownMsg: staticCooldownMsg("You can only cast Ward of Arceuus every 30 seconds."),
		effect: func(a *arceuus, player *game.Player) {
			player.SetAttribute(game.ArceuusWardUntilAttribute,
				a.now()+int64(player.Skills().CurrentLevel(game.SkillMagic)))
		},
	},
	// ArceuusSpells.ts:179-183. The cast message has no
	// trailing period (TS verbatim).
	{
		name: "mark of darkness", spellID: 20392, level: 59, xp: 70,
		runes:     [][2]int{{runeSoul, 1}, {runeCosmic, 1}},
		animation: selfImbueAnimation, graphic: 1852,
		message: "You have placed a Mark of Darkness upon yourself",
		effect:  func(a *arceuus, player *game.Player) { a.placeMark(player) },
	},
	// ArceuusSpells.ts:185-190. Wiki: one corruption spell
	// every 30 seconds; the Mark at casting makes it
	// certain and faster.
	{
		name: "lesser corruption", spellID: 10511, level: 64, xp: 75,
		runes:     [][2]int{{runeDeath, 1}, {runeSoul, 2}},
		animation: selfImbueAnimation, graphic: 1877,
		cooldown: "arceuus:corruption-cooldown", cooldownAt: cooldownTicks(30_000),
		cooldownMsg: staticCooldownMsg("You can only cast corruption spells every 30 seconds."),
		effect:      func(a *arceuus, player *game.Player) { a.primeCorruption(player, 6) },
	},
	// ArceuusSpells.ts:191-196.
	{
		name: "greater corruption", spellID: 20762, level: 85, xp: 95,
		runes:     [][2]int{{runeBlood, 1}, {runeSoul, 3}},
		animation: selfImbueAnimation, graphic: 1878,
		cooldown: "arceuus:corruption-cooldown", cooldownAt: cooldownTicks(30_000),
		cooldownMsg: staticCooldownMsg("You can only cast corruption spells every 30 seconds."),
		effect:      func(a *arceuus, player *game.Player) { a.primeCorruption(player, 12) },
	},
	// ArceuusSpells.ts:197-202. Demonic Offering offers
	// ASHES (ArceuusOfferings.demonic reads ASH_XP; the
	// handleSpell remains check is hasDemonicRemains,
	// ArceuusSpells.ts:279-281) — the plan table's
	// bones/ashes assignment is reversed against the TS.
	{
		name: "demonic offering", spellID: 15346, level: 84, xp: 175,
		runes:     [][2]int{{runeSoul, 1}, {runeWrath, 1}},
		animation: 8975, graphic: 1871,
		cooldown: "arceuus:offering-until", cooldownAt: cooldownTicks(5_400),
		preCheck: func(a *arceuus, player *game.Player) string {
			if !hasDemonicRemains(player) {
				return noRemainsMessage
			}
			return ""
		},
		effect: func(a *arceuus, player *game.Player) { demonicOffering(player) },
	},
	// ArceuusSpells.ts:203-209. Sinister Offering offers
	// BONES (ArceuusOfferings.sinister reads BONE_XP; the
	// handleSpell check is hasBones, ArceuusSpells.ts:
	// 279-281), with the superior-dragon-bones refusal as
	// its SelfSpell.blocked check.
	{
		name: "sinister offering", spellID: 8796, level: 92, xp: 180,
		runes:     [][2]int{{runeBlood, 1}, {runeWrath, 1}},
		animation: 8975, graphic: 1872,
		cooldown: "arceuus:offering-until", cooldownAt: cooldownTicks(5_400),
		preCheck: func(a *arceuus, player *game.Player) string {
			if !hasBones(player) {
				return noRemainsMessage
			}
			return ""
		},
		blocked: func(a *arceuus, player *game.Player) string { return sinisterRefusal(player) },
		effect:  func(a *arceuus, player *game.Player) { sinisterOffering(player) },
	},
	// ArceuusSpells.ts:211-219. Wiki: a minute to make one
	// kill, once every 60 seconds.
	{
		name: "death charge", spellID: 15309, level: 80, xp: 90,
		runes:     [][2]int{{runeDeath, 1}, {runeBlood, 1}, {runeSoul, 1}},
		animation: selfImbueAnimation, graphic: 1854,
		cooldown: "arceuus:death-charge-cooldown", cooldownAt: cooldownTicks(60_000),
		cooldownMsg: func(a *arceuus, player *game.Player) string {
			if a.hasDeathCharge(player) {
				return deathChargePendingMessage
			}
			return deathChargeCooldownMessage
		},
		effect: func(a *arceuus, player *game.Player) { a.startDeathCharge(player) },
	},
	// ArceuusSpells.ts:220-224. The no-herbs line is a TS
	// guess (ArceuusSpells.ts:284), ported as-is.
	{
		name: "degrime", spellID: 15345, level: 70, xp: 83,
		runes:     [][2]int{{runeEarth, 4}, {runeNature, 2}},
		animation: 8980, graphic: 1885,
		preCheck: func(a *arceuus, player *game.Player) string {
			if !a.hasGrimyHerbs(player) {
				return "You don't have any grimy herbs to clean."
			}
			return ""
		},
		effect: func(a *arceuus, player *game.Player) { a.degrime(player) },
	},
	// ArceuusSpells.ts:226-232. Wiki: lasts a tick per
	// BASE Magic level (getMaxLevel, unlike Ward's current
	// level).
	{
		name: "shadow veil", spellID: 15344, level: 47, xp: 58,
		runes:     [][2]int{{runeEarth, 5}, {runeFire, 5}, {runeCosmic, 5}},
		animation: 8979, graphic: 1881,
		cooldown: "arceuus:shadow-veil-cooldown", cooldownAt: cooldownTicks(30_000),
		cooldownMsg: staticCooldownMsg("You can only cast Shadow Veil every 30 seconds."),
		effect: func(a *arceuus, player *game.Player) {
			player.SetAttribute(game.ArceuusShadowVeilUntilAttribute,
				a.now()+int64(player.Skills().MaxLevel(game.SkillMagic)))
		},
	},
	// ArceuusSpells.ts:233-244. Wiki: Prayer to run energy
	// 1:1, only as much as fills it, once every 10.2
	// seconds (the message says 10, TS verbatim). The
	// pre-check lines are TS guesses (ArceuusSpells.ts:
	// 284), ported as-is.
	{
		name: "vile vigour", spellID: 15304, level: 66, xp: 76,
		runes:     [][2]int{{runeSoul, 1}, {runeAir, 3}},
		animation: 8978, graphic: 1876,
		cooldown: "arceuus:vile-vigour-cooldown", cooldownAt: cooldownTicks(10_200),
		cooldownMsg: staticCooldownMsg("You can only cast Vile Vigour every 10 seconds."),
		preCheck: func(a *arceuus, player *game.Player) string {
			if player.GetRunEnergyUnits() >= game.RunEnergyMaxUnits {
				return "You're already at maximum run energy."
			}
			if player.Skills() == nil || player.Skills().CurrentLevel(game.SkillPrayer) <= 0 {
				return "You don't have enough prayer points to cast that spell."
			}
			return ""
		},
		effect: func(a *arceuus, player *game.Player) { vileVigour(player) },
	},
	// ArceuusSpells.ts:245-253. The Resurrect thralls: three
	// kinds (ghost, skeleton, zombie) at three tiers (lesser
	// 38/55 XP/Prayer 2/maxHit 1, superior 57/70/4/2, greater
	// 76/88/6/3); ghosts and skeletons attack at distance 6,
	// zombies at 1. The spell ids are the cache ids the TS
	// rows carry (the SELF_SPELLS id fields).
	resurrectSpell("resurrect lesser ghost", 25511, 38, 55,
		[][2]int{{runeMind, 5}, {runeAir, 10}, {runeCosmic, 1}}, ghostCastGraphic,
		game.ThrallSpec{NpcID: 10878, PrayerCost: 2, MaxHit: 1, AttackDistance: 6, RiseAnim: ghostRiseAnimation, ImpactGraphic: ghostImpactGraphic}),
	resurrectSpell("resurrect superior ghost", 25506, 57, 70,
		[][2]int{{runeDeath, 5}, {runeEarth, 10}, {runeCosmic, 1}}, ghostCastGraphic,
		game.ThrallSpec{NpcID: 10879, PrayerCost: 4, MaxHit: 2, AttackDistance: 6, RiseAnim: ghostRiseAnimation, ImpactGraphic: ghostImpactGraphic}),
	resurrectSpell("resurrect greater ghost", 25507, 76, 88,
		[][2]int{{runeBlood, 5}, {runeFire, 10}, {runeCosmic, 1}}, ghostCastGraphic,
		game.ThrallSpec{NpcID: 10880, PrayerCost: 6, MaxHit: 3, AttackDistance: 6, RiseAnim: ghostRiseAnimation, ImpactGraphic: ghostImpactGraphic}),
	resurrectSpell("resurrect lesser skeleton", 25509, 38, 55,
		[][2]int{{runeMind, 5}, {runeAir, 10}, {runeCosmic, 1}}, skeletonCastGraphic,
		game.ThrallSpec{NpcID: 10881, PrayerCost: 2, MaxHit: 1, AttackDistance: 6, RiseAnim: skeletonRiseAnimation, ImpactGraphic: skeletonImpactGraphic}),
	resurrectSpell("resurrect superior skeleton", 25512, 57, 70,
		[][2]int{{runeDeath, 5}, {runeEarth, 10}, {runeCosmic, 1}}, skeletonCastGraphic,
		game.ThrallSpec{NpcID: 10882, PrayerCost: 4, MaxHit: 2, AttackDistance: 6, RiseAnim: skeletonRiseAnimation, ImpactGraphic: skeletonImpactGraphic}),
	resurrectSpell("resurrect greater skeleton", 25510, 76, 88,
		[][2]int{{runeBlood, 5}, {runeFire, 10}, {runeCosmic, 1}}, skeletonCastGraphic,
		game.ThrallSpec{NpcID: 10883, PrayerCost: 6, MaxHit: 3, AttackDistance: 6, RiseAnim: skeletonRiseAnimation, ImpactGraphic: skeletonImpactGraphic}),
	resurrectSpell("resurrect lesser zombie", 25508, 38, 55,
		[][2]int{{runeMind, 5}, {runeAir, 10}, {runeCosmic, 1}}, zombieCastGraphic,
		game.ThrallSpec{NpcID: 10884, PrayerCost: 2, MaxHit: 1, AttackDistance: 1, RiseAnim: zombieRiseAnimation, ImpactGraphic: zombieImpactGraphic}),
	resurrectSpell("resurrect superior zombie", 25513, 57, 70,
		[][2]int{{runeDeath, 5}, {runeEarth, 10}, {runeCosmic, 1}}, zombieCastGraphic,
		game.ThrallSpec{NpcID: 10885, PrayerCost: 4, MaxHit: 2, AttackDistance: 1, RiseAnim: zombieRiseAnimation, ImpactGraphic: zombieImpactGraphic}),
	resurrectSpell("resurrect greater zombie", 25514, 76, 88,
		[][2]int{{runeBlood, 5}, {runeFire, 10}, {runeCosmic, 1}}, zombieCastGraphic,
		game.ThrallSpec{NpcID: 10886, PrayerCost: 6, MaxHit: 3, AttackDistance: 1, RiseAnim: zombieRiseAnimation, ImpactGraphic: zombieImpactGraphic}),
}

// spellByName is the SELF_SPELLS map, keyed by the
// lower-cased spell name.
var spellByName = func() map[string]*arceuusSpell {
	out := make(map[string]*arceuusSpell, len(arceuusSpells))
	for i := range arceuusSpells {
		out[arceuusSpells[i].name] = &arceuusSpells[i]
	}
	return out
}()

// spellFor resolves a spell by its event name (TS
// handleSpell: name.trim().toLowerCase()), or nil when no
// Arceuus self-cast has that name. Teleport names resolve
// nil: the engine's teleport route claims them.
func spellFor(name string) *arceuusSpell {
	return spellByName[strings.ToLower(strings.TrimSpace(name))]
}

// noRemainsMessage is the handleSpell remains refusal
// (ArceuusSpells.ts:279-282), shared by both offerings.
const noRemainsMessage = "You do not have any suitable remains in your inventory."
