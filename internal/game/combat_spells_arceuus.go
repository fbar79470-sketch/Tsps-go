package game

// Arceuus combat spells (Phase 63, Slice A).
//
// The port of CombatArceuusSpell / CombatArceuusEffectSpell /
// DarkLureSpell and their statics in upstream CombatSpells.ts
// (commit bfd81e3): the classes at :82-185, the helpers at
// :204-231, and the spell statics at :1475-1609 — the three
// grasps, the three demonbanes, and Dark Lure. The three
// combat-target Mark/corruption statics at :1547-1591 are NOT
// ported (PHASE63_PLAN.md §1.1: the self-cast versions are
// canonical); the self-cast spells themselves are Slice C
// content. The table below is the CombatNormalSpellOptions /
// CombatEffectSpell options flattened, in TS declaration
// order.
//
// CombatArceuusSpell (CombatSpells.ts:82-164) is a
// CombatNormalSpell on the ARCEUUS book with attack speed 4
// and a fixed hit delay (grasps 1 tick, demonbanes 2, at any
// distance). CombatArceuusEffectSpell (:166-174) is the
// CombatEffectSpell twin (ARCEUUS, speed 4, distance hit
// delay); DarkLureSpell (:176-182) adds its 10.2s cooldown.
// Every Arceuus spell is members (Spell.ts:78: non-Normal
// books are members-only; the flag is recorded, not enforced
// by CanCast, exactly as in TS).
//
// Grasps (CombatSpells.ts:97-123): an accurate hit rolls its
// bind in onHitCalc — chance 10%/25%/50%, doubled while the
// caster has Mark of Darkness — and sends the bound/unbound
// graphic on the target with a 30-cycle delay
// (GRASP_IMPACT_DELAY, :231); the roll queues FIFO per target
// (the pendingBinds WeakMap, :80) and finishCast pops it when
// the hit lands: a bound target freezes for 2/3/4 ticks
// (freeze(ticks * 0.6), :122), 1 tick against a player with
// Ward of Arceuus. The bind roll runs after super.onHitCalc,
// so a magic:hit-effects veto does not stop it (TS order).
// Grasps have no end graphic and no projectile (castProjectile
// and endGraphic are null in every grasp static).
//
// Demonbanes (CombatSpells.ts:125-164): canCastOnTarget
// refuses anything but a demon NPC with "This spell only
// affects demons." The accuracy multiplier is 1.2, or 1.4
// with Mark of Darkness, or 1.8 with Mark and a purging
// staff; the damage multiplier is 1, or 1.25 with Mark, or
// 1.5 with Mark and a purging staff. Both scale by the
// target's combat:demonbane-vulnerability attribute when it
// is > 0 (scaledDemonbane, :216-220: 1 + (mult-1) * vuln).
// The formulas consume them through the optional interfaces
// below (attackMagicRoll and GetMagicHitBounds in
// combat_formulas.go), mirroring TS's
// demonbaneAccuracyMultiplier?.() /
// demonbaneDamageMultiplier?.() calls, with scaleSpecial
// rounding (DamageFormulas.ts:51-53).
//
// Dark Lure (CombatSpells.ts:1594-1609): an effect spell
// (maximumHit -1, the CombatEffectSpell default — the static
// declares none, so the bounds fall through to the spell-less
// player max hit of 1 exactly as in TS,
// DamageFormulas.ts:207-218). On an accurate hit its effect
// (NPC targets only) resets the target's movement queue,
// stamps arceuus:dark-lure-until = cycle + 102 (61.2s), and
// makes the target attack the caster; shouldRetreat
// (combat.go) refuses to retreat while the stamp is live
// (Combat.ts:822).
//
// Presentation: cast animations 8972 (grasps), 8977
// (demonbanes), 8974 (Dark Lure) — GRASP_ANIMATION /
// DEMONBANE_ANIMATION, CombatSpells.ts:227-228, and the Dark
// Lure static's own 8974. Start graphics are bare
// `new Graphic(id)` (height LOW, Graphic.ts defaults) for all
// seven; demonbane end graphics are bare too (LOW), Dark
// Lure's end graphic is HIGH. TS plays the end graphic from
// MagicCombatMethod.handleAfterHitEffects through
// spell.endGraphic(); Go's shared spellEndGraphic lookup
// (combat_spells_ancient.go) knows only the standard and
// Ancient tables, so the Arceuus end graphic plays from
// FinishCast instead — same tick, same order relative to the
// spell effect (graphic first, then the effect), and the
// splash graphic still comes from the impact presentation on
// a miss. Cast/impact sounds come from the existing tables
// by spell id (combat_sounds.go), as for the other books.
//
// XP is the TS float, verbatim; BaseExperience and
// SplashExperience pay the same (CombatSpell.splashExperience
// defaults to baseExperience, CombatSpell.ts:119-121; no
// Arceuus static overrides it). The Go int-XP rounding gap
// applies as for the other books (see spellXP,
// combat_spells.go).

// Arceuus attribute keys. The mark/ward stamps are written by
// the Slice C self-cast spells; the engine reads them here
// (grasp bind doubling and ward freeze, demonbane
// multipliers, the Ward damage reduction in RollHitDamage).
const (
	// ArceuusMarkUntilAttribute is ARCEUUS_MARK_UNTIL
	// ("arceuus:mark-until", CombatSpells.ts:204;
	// ArceuusSpells.MARK_UNTIL, ArceuusSpells.ts:165): the
	// cycle Mark of Darkness runs to on its caster.
	ArceuusMarkUntilAttribute = "arceuus:mark-until"
	// ArceuusWardUntilAttribute is ArceuusSpells.WARD_UNTIL
	// ("arceuus:ward-until", ArceuusSpells.ts:161): the cycle
	// Ward of Arceuus runs to on its caster.
	ArceuusWardUntilAttribute = "arceuus:ward-until"
	// ArceuusShadowVeilUntilAttribute is
	// ArceuusSpells.SHADOW_VEIL_UNTIL
	// ("arceuus:shadow-veil-until", ArceuusSpells.ts:164):
	// the cycle Shadow Veil runs to on its caster. Written
	// by the Slice C self-cast; read by Thieving's
	// pickpocket avoid roll (ArceuusSpells.hasShadowVeil,
	// ArceuusSpells.ts:322-324), which cannot import the
	// arceuus content package.
	ArceuusShadowVeilUntilAttribute = "arceuus:shadow-veil-until"
	// ArceuusDarkLureUntilAttribute is the Dark Lure stamp
	// on its target ("arceuus:dark-lure-until",
	// CombatSpells.ts:1605): the cycle the lure runs to.
	ArceuusDarkLureUntilAttribute = "arceuus:dark-lure-until"
	// ArceuusDarkLureCooldownAttribute is DarkLureSpell's
	// cooldown attribute ("arceuus:dark-lure-cooldown",
	// CombatSpells.ts:180).
	ArceuusDarkLureCooldownAttribute = "arceuus:dark-lure-cooldown"
	// DemonbaneVulnerabilityAttribute is
	// DEMONBANE_VULNERABILITY_ATTRIBUTE
	// ("combat:demonbane-vulnerability",
	// CombatSpells.ts:214): a demon's demonbane bonus scale
	// (Yama 1.2, his void flares 2), set by the content that
	// spawns it. No content writes it yet (PHASE63_PLAN.md
	// §6); the multipliers read it when present.
	DemonbaneVulnerabilityAttribute = "combat:demonbane-vulnerability"
	// arceuusPendingBindsAttribute holds a target's queued
	// grasp bind rolls (the pendingBinds WeakMap,
	// CombatSpells.ts:80) as a []bool, oldest first. It is
	// an unregistered attribute, so snapshots drop it: the
	// queue is runtime-only and never persists (the
	// spellCastContextAttribute precedent,
	// combat_spells.go).
	arceuusPendingBindsAttribute = "arceuus:pending-binds"
)

// graspImpactDelay is GRASP_IMPACT_DELAY (CombatSpells.ts:231):
// the client-cycle delay on a grasp's bound/unbound target
// graphic, sent with the cast so it lands with the hit.
const graspImpactDelay = 30

// darkLureTicks is Dark Lure's active duration in ticks
// (CombatSpells.ts:1604-1605: 61.2 seconds, 102 ticks).
const darkLureTicks = 102

// darkLureCooldownTicks is DarkLureSpell's cooldown in ticks
// (CombatSpells.ts:179-181: 10_200 ms / 600).
const darkLureCooldownTicks = 17

// purgingStaffs is PURGING_STAFFS (CombatSpells.ts:222): the
// purging staff and its (i) variant, by item id.
var purgingStaffs = map[int]bool{
	29594: true,
	29595: true,
}

// arceuusAttributeCycle reads a cycle-valued attribute off a
// Mobile as an int64: 0 when absent or of another shape (TS:
// Number(target.getAttribute(key) ?? 0),
// CombatSpells.ts:206-209). Mobile-based rather than
// attributeTick's Player form because the demonbane
// vulnerability and the dark-lure stamp live on NPCs.
func arceuusAttributeCycle(m *Mobile, key string) int64 {
	if m == nil {
		return 0
	}
	switch v := m.GetAttribute(key).(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// arceuusAttributeFloat reads a numeric attribute off a
// Mobile as a float64: 0 when absent or of another shape
// (TS scaledDemonbane reads Number(...) and tests > 0, so a
// missing or non-numeric value reads as no scaling,
// CombatSpells.ts:216-220).
func arceuusAttributeFloat(m *Mobile, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m.GetAttribute(key).(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	default:
		return 0
	}
}

// HasArceuusMark is hasArceuusMark (CombatSpells.ts:206-207;
// ArceuusSpells.hasMark, ArceuusSpells.ts:326-328): Mark of
// Darkness is live on the mobile. Only players ever carry
// the stamp.
func HasArceuusMark(m *Mobile) bool {
	return arceuusAttributeCycle(m, ArceuusMarkUntilAttribute) > combatCycle()
}

// HasArceuusWard is hasArceuusWard (CombatSpells.ts:208-209;
// ArceuusSpells.hasWard, ArceuusSpells.ts:314-316): Ward of
// Arceuus is live on the mobile.
func HasArceuusWard(m *Mobile) bool {
	return arceuusAttributeCycle(m, ArceuusWardUntilAttribute) > combatCycle()
}

// WieldsPurgingStaff is wieldsPurgingStaff
// (CombatSpells.ts:223-224): the player's weapon slot holds
// a purging staff (29594/29595).
func WieldsPurgingStaff(player *Player) bool {
	if player == nil {
		return false
	}
	eq := player.Equipment()
	if eq == nil {
		return false
	}
	return purgingStaffs[eq.GetWeapon().ID()]
}

// scaledDemonbane is scaledDemonbane (CombatSpells.ts:216-220):
// a demonbane multiplier scaled by the target's
// combat:demonbane-vulnerability attribute when it is > 0
// (1 + (mult-1) * vuln), else the multiplier itself. TS
// reads the target off the caster's combat; the Go form
// takes it as a parameter (the formulas already hold it).
// A nil or non-NPC target carries no vulnerability attribute
// and reads as unscaled, as TS's NaN comparison does.
func scaledDemonbane(target Combatant, multiplier float64) float64 {
	if target == nil {
		return multiplier
	}
	vulnerability := arceuusAttributeFloat(target.Mobile(), DemonbaneVulnerabilityAttribute)
	if vulnerability > 0 {
		return 1 + (multiplier-1)*vulnerability
	}
	return multiplier
}

// demonbaneAccuracySpell is the optional interface
// attackMagicRoll consults for the demonbane accuracy
// multiplier (AccuracyFormulasDpsCalc.ts:727-730:
// (spell as any)?.demonbaneAccuracyMultiplier?.(entity)).
// The target rides along so the vulnerability scaling reads
// the actual victim; TS reaches it through the caster's
// combat instead (scaledDemonbane).
type demonbaneAccuracySpell interface {
	DemonbaneAccuracyMultiplier(attacker, target Combatant) float64
}

// demonbaneDamageSpell is the optional interface
// GetMagicHitBounds consults for the demonbane damage
// multiplier (DamageFormulas.ts:232-235:
// (spell as any)?.demonbaneDamageMultiplier?.(c)).
type demonbaneDamageSpell interface {
	DemonbaneDamageMultiplier(attacker, target Combatant) float64
}

// arceuusSpellKind names an Arceuus spell's family: the
// CombatArceuusSpell constructor's demonbane flag and grasp
// parameter (CombatSpells.ts:83-87), or the effect-spell
// class Dark Lure extends (:166-182).
type arceuusSpellKind string

const (
	arceuusKindGrasp     arceuusSpellKind = "grasp"
	arceuusKindDemonbane arceuusSpellKind = "demonbane"
	arceuusKindDarkLure  arceuusSpellKind = "dark-lure"
)

// arceuusSpellDef is one Arceuus static, flattened: the
// options object plus the CombatArceuusSpell constructor
// arguments. bindChance/bindTicks/boundGraphic/unboundGraphic
// are the GraspBind parameter (CombatSpells.ts:77, grasps
// only); endGraphic -1 means the spell has none (the grasps);
// projectile -1 means none (everything but Dark Lure).
type arceuusSpellDef struct {
	name         string
	kind         arceuusSpellKind
	id, level    int
	maxHit       int
	baseXP       float64
	runes        []spellRune
	castAnim     int
	startGraphic int
	endGraphic   int
	// endGraphicHeight is the end graphic's height (HIGH
	// only for Dark Lure's 1884; the demonbane end graphics
	// are bare `new Graphic(id)`, LOW).
	endGraphicHeight int
	projectile       int
	// hitDelay is the fixed hit delay in ticks: grasps 1,
	// demonbanes 2 (CombatSpells.ts:91-94); Dark Lure keeps
	// the distance delay (-1).
	hitDelay       int
	bindChance     int
	bindTicks      int
	boundGraphic   int
	unboundGraphic int
}

// arceuusSpellDefs is every Arceuus combat static in upstream
// declaration order (CombatSpells.ts:1475-1609), minus the
// three combat-target Mark/corruption duplicates
// (:1547-1591, not ported). Rune ids: 554 fire, 556 air,
// 557 earth, 560 death, 561 nature, 562 chaos, 565 blood,
// 566 soul.
var arceuusSpellDefs = []arceuusSpellDef{
	{
		// GHOSTLY_GRASP (CombatSpells.ts:1475-1485).
		name: "GHOSTLY_GRASP", kind: arceuusKindGrasp, id: 21826, level: 35, maxHit: 12,
		baseXP: 22.5, runes: []spellRune{{556, 4}, {562, 1}},
		castAnim: 8972, startGraphic: 1856, endGraphic: -1, endGraphicHeight: -1, projectile: -1,
		hitDelay: 1, bindChance: 10, bindTicks: 2, boundGraphic: 1857, unboundGraphic: 1858,
	},
	{
		// INFERIOR_DEMONBANE (CombatSpells.ts:1487-1497).
		name: "INFERIOR_DEMONBANE", kind: arceuusKindDemonbane, id: 20398, level: 44, maxHit: 16,
		baseXP: 27, runes: []spellRune{{554, 3}, {562, 1}},
		castAnim: 8977, startGraphic: 1865, endGraphic: 1866, endGraphicHeight: graphicHeightLow, projectile: -1,
		hitDelay: 2,
	},
	{
		// SKELETAL_GRASP (CombatSpells.ts:1499-1509).
		name: "SKELETAL_GRASP", kind: arceuusKindGrasp, id: 21829, level: 56, maxHit: 17,
		baseXP: 33, runes: []spellRune{{557, 8}, {560, 1}},
		castAnim: 8972, startGraphic: 1859, endGraphic: -1, endGraphicHeight: -1, projectile: -1,
		hitDelay: 1, bindChance: 25, bindTicks: 3, boundGraphic: 1860, unboundGraphic: 1861,
	},
	{
		// SUPERIOR_DEMONBANE (CombatSpells.ts:1511-1521).
		name: "SUPERIOR_DEMONBANE", kind: arceuusKindDemonbane, id: 20399, level: 62, maxHit: 23,
		baseXP: 36, runes: []spellRune{{554, 5}, {566, 1}},
		castAnim: 8977, startGraphic: 1867, endGraphic: 1868, endGraphicHeight: graphicHeightLow, projectile: -1,
		hitDelay: 2,
	},
	{
		// UNDEAD_GRASP (CombatSpells.ts:1523-1533).
		name: "UNDEAD_GRASP", kind: arceuusKindGrasp, id: 21832, level: 79, maxHit: 24,
		baseXP: 46.5, runes: []spellRune{{554, 12}, {565, 1}},
		castAnim: 8972, startGraphic: 1862, endGraphic: -1, endGraphicHeight: -1, projectile: -1,
		hitDelay: 1, bindChance: 50, bindTicks: 4, boundGraphic: 1863, unboundGraphic: 1864,
	},
	{
		// DARK_DEMONBANE (CombatSpells.ts:1535-1545).
		name: "DARK_DEMONBANE", kind: arceuusKindDemonbane, id: 20400, level: 82, maxHit: 30,
		baseXP: 43.5, runes: []spellRune{{554, 7}, {566, 2}},
		castAnim: 8977, startGraphic: 1869, endGraphic: 1870, endGraphicHeight: graphicHeightLow, projectile: -1,
		hitDelay: 2,
	},
	{
		// DARK_LURE (CombatSpells.ts:1594-1609). maximumHit
		// -1: the static declares none, so
		// CombatEffectSpell.maximumHit answers -1
		// (CombatEffectSpell.ts:48-50).
		name: "DARK_LURE", kind: arceuusKindDarkLure, id: 15303, level: 50, maxHit: -1,
		baseXP: 60, runes: []spellRune{{560, 1}, {561, 1}},
		castAnim: 8974, startGraphic: 1882, endGraphic: 1884, endGraphicHeight: graphicHeightHigh, projectile: 1883,
		hitDelay: -1,
	},
}

// arceuusSpell is CombatArceuusSpell / DarkLureSpell behind
// the CombatSpell interface: one type for the whole table,
// the def's kind carrying the family differences (the TS
// classes differ only in hitDelay, canCastOnTarget, the
// multiplier methods, and Dark Lure's cooldown + effect).
type arceuusSpell struct {
	base *spellBase
	def  *arceuusSpellDef
}

func (s *arceuusSpell) SpellID() int          { return s.base.id }
func (s *arceuusSpell) MaximumHit() int       { return s.def.maxHit }
func (s *arceuusSpell) BaseExperience() int   { return spellXP(s.def.baseXP) }
func (s *arceuusSpell) SplashExperience() int { return spellXP(s.def.baseXP) }

// AttackSpeed is CombatArceuusSpell.getAttackSpeed /
// CombatArceuusEffectSpell.getAttackSpeed
// (CombatSpells.ts:128-130, 171-173): 4 for every Arceuus
// combat spell.
func (s *arceuusSpell) AttackSpeed() int { return 4 }

// HitDelay is CombatArceuusSpell.hitDelay
// (CombatSpells.ts:91-94): demonbanes 2 ticks, grasps 1, at
// any distance. Dark Lure overrides nothing, so it keeps
// the CombatSpell distance delay (-1 here).
func (s *arceuusSpell) HitDelay() int { return s.def.hitDelay }

// CanCast is Spell.canCast through the shared base (the
// ARCEUUS book, the level, the rune cost, and Dark Lure's
// cooldown attribute).
func (s *arceuusSpell) CanCast(caster *Player, consume bool) bool {
	return canCastSpell(caster, s.base, s, consume)
}

// CanCastOnTarget is CombatArceuusSpell.canCastOnTarget
// (CombatSpells.ts:147-164): a demonbane cast lands only on
// a demon NPC — a player target, a non-demon NPC, or an NPC
// whose definition carries no demon flag is refused with
// "This spell only affects demons." Grasps and Dark Lure
// accept any target (CombatSpell.canCastOnTarget,
// CombatSpell.ts:31-33).
func (s *arceuusSpell) CanCastOnTarget(caster *Player, target *Mobile) bool {
	if s.def.kind != arceuusKindDemonbane {
		return true
	}
	if def := combatantFor(target).NPCDef(); def != nil && def.IsDemon() {
		return true
	}
	if caster != nil {
		caster.SendMessage("This spell only affects demons.")
	}
	return false
}

// Spellbook is CombatArceuusSpell.getSpellbook /
// CombatArceuusEffectSpell.getSpellbook
// (CombatSpells.ts:124-126, 167-169): ARCEUUS.
// spellbookOfSpell reads it (autocasting.go), which also
// keeps the queued impact visual off: TS queues one only
// for the NORMAL book (CombatSpell.ts startCast).
func (s *arceuusSpell) Spellbook() Spellbook { return SpellbookArceuus }

// DemonbaneAccuracyMultiplier is
// CombatArceuusSpell.demonbaneAccuracyMultiplier
// (CombatSpells.ts:141-145): 1 for a grasp, Dark Lure, or a
// non-player caster; else 1.2 without Mark of Darkness, 1.4
// with Mark, 1.8 with Mark and a purging staff — scaled by
// the target's demonbane vulnerability.
func (s *arceuusSpell) DemonbaneAccuracyMultiplier(attacker, target Combatant) float64 {
	if s.def.kind != arceuusKindDemonbane || attacker == nil || !attacker.IsPlayer() {
		return 1
	}
	player := attacker.Player()
	if player == nil {
		return 1
	}
	if !HasArceuusMark(&player.Mobile) {
		return scaledDemonbane(target, 1.2)
	}
	if WieldsPurgingStaff(player) {
		return scaledDemonbane(target, 1.8)
	}
	return scaledDemonbane(target, 1.4)
}

// DemonbaneDamageMultiplier is
// CombatArceuusSpell.demonbaneDamageMultiplier
// (CombatSpells.ts:136-139): 1 without Mark of Darkness
// (and for grasps, Dark Lure, and non-player casters); 1.25
// with Mark, 1.5 with Mark and a purging staff — scaled by
// the target's demonbane vulnerability.
func (s *arceuusSpell) DemonbaneDamageMultiplier(attacker, target Combatant) float64 {
	if s.def.kind != arceuusKindDemonbane || attacker == nil || !attacker.IsPlayer() {
		return 1
	}
	player := attacker.Player()
	if player == nil || !HasArceuusMark(&player.Mobile) {
		return 1
	}
	if WieldsPurgingStaff(player) {
		return scaledDemonbane(target, 1.5)
	}
	return scaledDemonbane(target, 1.25)
}

// StartCast is CombatSpell.startCast (CombatSpell.ts:50-101)
// for an Arceuus spell: the cast animation (with its staff
// variant — 8972/8977/8974 have none, so the base anim
// plays), the start graphic (bare `new Graphic(id)`, height
// LOW), and Dark Lure's projectile (1883, delay 0, speed 20,
// heights 43/31 — the legacy-magic shape the static passes,
// CombatSpells.ts:1597). Grasps and demonbanes have no
// projectile. No impact visual is queued: TS queues one
// only for the NORMAL book.
func (s *arceuusSpell) StartCast(caster *Mobile, target *Mobile) {
	if caster == nil || target == nil {
		return
	}
	if anim := castAnimationFor(caster, s.def.castAnim); anim >= 0 {
		caster.PerformAnimation(anim, 0)
	}
	if s.def.startGraphic >= 0 && !npcSkipsStartGraphic(caster) {
		caster.PerformGraphic(s.def.startGraphic, graphicHeightLow, 0)
	}
	if s.def.projectile < 0 {
		return
	}
	source := projectileMobile(caster)
	victim := projectileMobile(target)
	if source == nil || victim == nil {
		return
	}
	CreateProjectile(source, victim, s.def.projectile, 0, 20, 43, 31).SendProjectile()
}

// OnHitCalc is CombatSpell.onHitCalc (CombatSpell.ts:126-134)
// plus CombatArceuusSpell's grasp roll
// (CombatSpells.ts:97-111): the shared hit-effects events
// first (emitHitEffects), then — for a grasp on an accurate
// hit — the bind roll: Math.random() * 100 < chance, the
// chance doubled while the caster has Mark of Darkness. The
// bound or unbound graphic goes out on the target with the
// 30-cycle grasp delay, and the roll queues FIFO on the
// target for FinishCast. The roll runs even when a
// magic:hit-effects hook vetoed the effect, as in TS (the
// veto returns from super.onHitCalc, not from the grasp
// roll after it). Demonbanes and Dark Lure roll nothing
// here.
func (s *arceuusSpell) OnHitCalc(hit *PendingHit) {
	emitHitEffects(s, hit)
	if s.def.kind != arceuusKindGrasp || hit == nil || !hit.IsAccurate() {
		return
	}
	caster := hit.Attacker()
	target := hit.Target()
	if target == nil {
		return
	}
	chance := s.def.bindChance
	if caster != nil && combatantFor(caster).IsPlayer() && HasArceuusMark(caster) {
		chance *= 2
	}
	binds := randomFloat()*100 < float64(chance)
	graphic := s.def.unboundGraphic
	if binds {
		graphic = s.def.boundGraphic
	}
	target.PerformGraphic(graphic, graphicHeightLow, graspImpactDelay)
	queueGraspBind(target, binds)
}

// FinishCast runs the spell's impact half:
//   - Grasp (CombatSpells.ts:113-123): on an accurate hit,
//     pop the oldest queued bind roll; a bound target
//     freezes for the grasp's ticks (freeze(ticks * 0.6)),
//     1 tick against a player with Ward of Arceuus. The
//     CombatNormalSpell.finishCast damage gate
//     (CombatNormalSpell.ts:71-77) does not gate the bind:
//     TS runs it after super.finishCast returns, so an
//     accurate 0-damage hit still binds.
//   - Demonbane: the end graphic on an accurate hit (the
//     impact presentation's spellEndGraphic lookup does not
//     know the Arceuus table; see the file header).
//   - Dark Lure (CombatEffectSpell.finishCast,
//     CombatEffectSpell.ts:49-53): the end graphic, then
//     spellEffect on an accurate hit.
func (s *arceuusSpell) FinishCast(attacker, target *Mobile, accurate bool, damage int) {
	if target == nil || !accurate {
		return
	}
	switch s.def.kind {
	case arceuusKindGrasp:
		if !shiftGraspBind(target) {
			return
		}
		ticks := s.def.bindTicks
		if combatantFor(target).IsPlayer() && HasArceuusWard(target) {
			ticks = 1
		}
		// freeze(castOn, ticks * 0.6) (CombatSpells.ts:122):
		// the default "You have been frozen!" message and a
		// null kind (CombatFactory.ts:1616-1618), so the
		// Freezes consumer sends no red line or thaw warning
		// for a grasp — only its PvP 10-tile release watch
		// applies, which the Go consumer keys on the
		// ice/bind kinds and so does not run for a grasp
		// (a consumer-side gap for the phase residuals). The
		// combat:frozen event still emits on a landed
		// freeze, with the ticks actually applied, as TS's
		// freezeTicks emits it (CombatFactory.ts:1665).
		hadFreeze := target.GetTimers().Has(TimerKeyFreeze)
		Freeze(target, float64(ticks)*0.6, "You have been frozen!", attacker)
		if !hadFreeze && target.GetTimers().Has(TimerKeyFreeze) {
			emitFrozen(attacker, target, target.GetTimers().Left(TimerKeyFreeze), "")
		}
	case arceuusKindDemonbane:
		target.PerformGraphic(s.def.endGraphic, s.def.endGraphicHeight, 0)
	case arceuusKindDarkLure:
		target.PerformGraphic(s.def.endGraphic, s.def.endGraphicHeight, 0)
		s.darkLureEffect(attacker, target)
	}
}

// darkLureEffect is CombatEffectSpell.spellEffect
// (CombatEffectSpell.ts:54-61) with Dark Lure's own effect
// (CombatSpells.ts:1601-1608): the
// magic:utility-effect-check / magic:utility-effect events
// first (a plugin may veto or handle it, the
// combatEffectSpell.spellEffect shape), then — for an NPC
// target only — the movement queue resets, the lure stamp
// lands (cycle + 102), and the target attacks the caster.
func (s *arceuusSpell) darkLureEffect(cast, target *Mobile) {
	var ctx *SpellCastContext
	if cast != nil {
		if p := combatantFor(cast).Player(); p != nil {
			ctx = spellCastContext(p, s)
		}
	}
	event := &MagicUtilityEffectPayload{
		Attacker: cast, Target: target, Spell: s, Context: ctx,
		Allowed: true, Handled: false,
	}
	emitCustomEvent(cast, target, "magic:utility-effect-check", event)
	if !event.Allowed {
		return
	}
	emitCustomEvent(cast, target, "magic:utility-effect", event)
	if event.Handled {
		return
	}
	if combatantFor(target).NPC() == nil {
		return
	}
	if queue := combatantFor(target).MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	target.SetAttribute(ArceuusDarkLureUntilAttribute, combatCycle()+darkLureTicks)
	target.GetCombat().Attack(cast)
}

// SpellRadius is 0: no Arceuus combat spell is an area spell
// (CombatArceuusSpell declares no spellRadius; the
// CombatSpell default is 0).
func (s *arceuusSpell) SpellRadius() int { return 0 }

// queueGraspBind appends one bind roll to the target's FIFO
// queue (CombatSpells.ts:108-110: pendingBinds.get(target)
// ?? [], push, set).
func queueGraspBind(target *Mobile, binds bool) {
	if target == nil {
		return
	}
	queue, _ := target.GetAttribute(arceuusPendingBindsAttribute).([]bool)
	target.SetAttribute(arceuusPendingBindsAttribute, append(queue, binds))
}

// shiftGraspBind pops the oldest queued bind roll
// (CombatSpells.ts:117: pendingBinds.get(castOn)?.shift()
// ?? false): false when the queue is empty or absent. An
// emptied queue clears the attribute, so a target carries no
// stale queue between casts.
func shiftGraspBind(target *Mobile) bool {
	if target == nil {
		return false
	}
	queue, _ := target.GetAttribute(arceuusPendingBindsAttribute).([]bool)
	if len(queue) == 0 {
		return false
	}
	binds := queue[0]
	if len(queue) == 1 {
		target.SetAttribute(arceuusPendingBindsAttribute, nil)
	} else {
		target.SetAttribute(arceuusPendingBindsAttribute, queue[1:])
	}
	return binds
}

// ---- Table -> spells ----

// newArceuusSpellFromDef builds the CombatSpell for one
// table entry (the CombatArceuusSpell / DarkLureSpell
// options, CombatSpells.ts:1475-1609). The spellbook is
// ARCEUUS for every Arceuus spell (CombatSpells.ts:124-126,
// 167-169); Arceuus spells never require equipment
// (CombatNormalSpell/CombatEffectSpell equipmentRequired
// answer null for these statics). Dark Lure carries its
// cooldown attribute (CombatSpells.ts:179-181).
func newArceuusSpellFromDef(def *arceuusSpellDef) CombatSpell {
	base := &spellBase{
		id:                def.id,
		level:             def.level,
		runes:             runesToItems(def.runes),
		equipmentRequired: nil,
		spellbook:         SpellbookArceuus,
		members:           true,
		sharedDelay:       true,
		offensive:         true,
	}
	if def.kind == arceuusKindDarkLure {
		base.cooldownAttr = ArceuusDarkLureCooldownAttribute
		base.cooldownTicks = darkLureCooldownTicks
	}
	return &arceuusSpell{base: base, def: def}
}

// arceuusCombatSpells are the 7 Arceuus combat spells,
// singletons built once from the table in declaration order.
// The registry holds these same pointers, so identity
// comparisons (autocasting.go: autocastSpellIndex) see the
// table's spells.
var arceuusCombatSpells = func() []CombatSpell {
	out := make([]CombatSpell, 0, len(arceuusSpellDefs))
	for i := range arceuusSpellDefs {
		out = append(out, newArceuusSpellFromDef(&arceuusSpellDefs[i]))
	}
	return out
}()

// InstallArceuusSpells registers the Arceuus combat spells
// with the resolvers (spell_resolve.go:
// RegisterCombatSpellNamed). Call once at boot, before
// ticking starts — the cmd/server wiring calls it next to
// InstallAncientSpells. Re-registering the same singletons
// is a no-op in effect. Registering lights up the autocast
// slots 53-58, which already map to the demonbane/grasp ids
// (autocasting.go:113-118). Dark Lure registers by id and
// name like the rest (CombatSpells.getCombatSpell /
// getCombatSpellByName, CombatSpells.ts:2068-2116); it has
// no autocast slot (effect spells do not autocast).
func InstallArceuusSpells() {
	for _, spell := range arceuusCombatSpells {
		s, ok := spell.(*arceuusSpell)
		if !ok || s.def == nil {
			continue
		}
		RegisterCombatSpellNamed(s.def.id, s.def.name, spell)
	}
}

// uninstallArceuusSpells removes every Arceuus registration
// InstallArceuusSpells made. The registry is process-global,
// so a test that installs the table must unregister it on
// cleanup — otherwise a later test that expects an empty
// registry (TestCombatSpellRegistry, the Ancient autocast
// test's nil Arceuus slots) sees the real spells and fails.
func uninstallArceuusSpells() {
	for _, def := range arceuusSpellDefs {
		UnregisterCombatSpell(def.id)
	}
}
