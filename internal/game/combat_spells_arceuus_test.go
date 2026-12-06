package game

import (
	"testing"
)

// Arceuus combat spells (Phase 63, Slice A): table
// verification against CombatSpells.ts:1475-1609,
// registration/resolution, autocast slots, CanCast (incl.
// Dark Lure's cooldown), grasp binds, demonbane target rules
// and multipliers (direct and through the formulas), the
// Ward damage reduction, Dark Lure's effect and no-retreat
// consumer, and the OnAccuratePlayerHit corruption seam.
// Hand-built fixtures only: no cache, no network, no JSON
// data.

// installArceuusSpells installs the Arceuus combat table for
// one test and unregisters it when the test ends, so no
// spell leaks into another test's registry.
func installArceuusSpells(t *testing.T) {
	t.Helper()
	InstallArceuusSpells()
	t.Cleanup(uninstallArceuusSpells)
}

// arceuusHit builds a PendingHit with the given accuracy and
// damage, through the same structural assertion the magic
// method uses (combat_magic.go:85): OnHitCalc is not on the
// CombatSpell interface.
func arceuusHit(t *testing.T, attacker *Player, target *Mobile, accurate bool, damage int) *PendingHit {
	t.Helper()
	hit := NewPendingHitConfig(&attacker.Mobile, target, MagicMethod, PendingHitConfig{})
	hit.accurate = accurate
	hit.totalDamage = damage
	return hit
}

// arceuusOnHitCalc runs a spell's OnHitCalc on a hit built by
// arceuusHit.
func arceuusOnHitCalc(t *testing.T, spell CombatSpell, hit *PendingHit) {
	t.Helper()
	spellOnHitCalc(t, spell, hit)
}

// arceuusDefOf returns the table row behind a spell id.
func arceuusDefOf(t *testing.T, id int) *arceuusSpellDef {
	t.Helper()
	for i := range arceuusSpellDefs {
		if arceuusSpellDefs[i].id == id {
			return &arceuusSpellDefs[i]
		}
	}
	t.Fatalf("no arceuus def for id %d", id)
	return nil
}

func TestArceuusSpellTableCounts(t *testing.T) {
	if len(arceuusSpellDefs) != 7 {
		t.Fatalf("arceuus spell defs = %d, want 7", len(arceuusSpellDefs))
	}
	ids := map[int]bool{}
	kinds := map[arceuusSpellKind]int{}
	for _, def := range arceuusSpellDefs {
		if def.id <= 0 || ids[def.id] {
			t.Fatalf("bad or duplicate spell id %d (%s)", def.id, def.name)
		}
		ids[def.id] = true
		if def.level < 1 || def.baseXP <= 0 || len(def.runes) == 0 || def.castAnim <= 0 || def.startGraphic < 0 {
			t.Fatalf("%s: incomplete def %+v", def.name, def)
		}
		kinds[def.kind]++
		switch def.kind {
		case arceuusKindGrasp:
			if def.maxHit < 1 || def.hitDelay != 1 || def.endGraphic != -1 || def.projectile != -1 {
				t.Fatalf("%s: grasp shape wrong: %+v", def.name, def)
			}
			if def.bindChance <= 0 || def.bindTicks <= 0 || def.boundGraphic < 0 || def.unboundGraphic < 0 {
				t.Fatalf("%s: grasp bind incomplete: %+v", def.name, def)
			}
		case arceuusKindDemonbane:
			if def.maxHit < 1 || def.hitDelay != 2 || def.endGraphic < 0 || def.projectile != -1 {
				t.Fatalf("%s: demonbane shape wrong: %+v", def.name, def)
			}
		case arceuusKindDarkLure:
			if def.maxHit != -1 || def.hitDelay != -1 || def.endGraphic < 0 || def.projectile < 0 {
				t.Fatalf("%s: dark lure shape wrong: %+v", def.name, def)
			}
		default:
			t.Fatalf("%s: unknown kind %q", def.name, def.kind)
		}
	}
	if kinds[arceuusKindGrasp] != 3 || kinds[arceuusKindDemonbane] != 3 || kinds[arceuusKindDarkLure] != 1 {
		t.Fatalf("kinds = %v, want 3 grasps / 3 demonbanes / 1 dark lure", kinds)
	}
}

// TestArceuusSpellTableRows verifies every table row verbatim
// against CombatSpells.ts:1475-1609: id, level, max hit, base
// XP (spellXP-rounded, splash paying the same), rune cost in
// TS order, cast anim, start graphic, end graphic + height,
// projectile, hit delay, and the grasp bind parameters.
func TestArceuusSpellTableRows(t *testing.T) {
	installArceuusSpells(t)
	rows := []struct {
		name                   string
		id, level, maxHit      int
		baseXP                 int
		runes                  []int
		anim, start, end       int
		endHeight, proj, delay int
		bindChance, bindTicks  int
		bound, unbound         int
	}{
		{"GHOSTLY_GRASP", 21826, 35, 12, 23, []int{556, 4, 562, 1}, 8972, 1856, -1, -1, -1, 1, 10, 2, 1857, 1858},
		{"INFERIOR_DEMONBANE", 20398, 44, 16, 27, []int{554, 3, 562, 1}, 8977, 1865, 1866, graphicHeightLow, -1, 2, 0, 0, 0, 0},
		{"SKELETAL_GRASP", 21829, 56, 17, 33, []int{557, 8, 560, 1}, 8972, 1859, -1, -1, -1, 1, 25, 3, 1860, 1861},
		{"SUPERIOR_DEMONBANE", 20399, 62, 23, 36, []int{554, 5, 566, 1}, 8977, 1867, 1868, graphicHeightLow, -1, 2, 0, 0, 0, 0},
		{"UNDEAD_GRASP", 21832, 79, 24, 47, []int{554, 12, 565, 1}, 8972, 1862, -1, -1, -1, 1, 50, 4, 1863, 1864},
		{"DARK_DEMONBANE", 20400, 82, 30, 44, []int{554, 7, 566, 2}, 8977, 1869, 1870, graphicHeightLow, -1, 2, 0, 0, 0, 0},
		{"DARK_LURE", 15303, 50, -1, 60, []int{560, 1, 561, 1}, 8974, 1882, 1884, graphicHeightHigh, 1883, -1, 0, 0, 0, 0},
	}
	for _, row := range rows {
		spell := GetCombatSpell(row.id)
		if spell == nil {
			t.Fatalf("%s (%d): not registered", row.name, row.id)
		}
		if spell.SpellID() != row.id || spell.MaximumHit() != row.maxHit ||
			spell.BaseExperience() != row.baseXP || spell.SplashExperience() != row.baseXP {
			t.Fatalf("%s: got id=%d maxHit=%d baseXP=%d splashXP=%d, want id=%d maxHit=%d baseXP=%d splashXP=%d",
				row.name, spell.SpellID(), spell.MaximumHit(), spell.BaseExperience(),
				spell.SplashExperience(), row.id, row.maxHit, row.baseXP, row.baseXP)
		}
		if got := spell.AttackSpeed(); got != 4 {
			t.Fatalf("%s: attack speed %d, want 4", row.name, got)
		}
		if got := spell.HitDelay(); got != row.delay {
			t.Fatalf("%s: hit delay %d, want %d", row.name, got, row.delay)
		}
		if got := spell.SpellRadius(); got != 0 {
			t.Fatalf("%s: radius %d, want 0", row.name, got)
		}
		def := arceuusDefOf(t, row.id)
		if def.name != row.name {
			t.Fatalf("id %d: def name %q, want %q", row.id, def.name, row.name)
		}
		if def.level != row.level || def.castAnim != row.anim || def.startGraphic != row.start ||
			def.endGraphic != row.end || def.endGraphicHeight != row.endHeight || def.projectile != row.proj {
			t.Fatalf("%s: table def = level %d anim %d start %d end %d/%d proj %d, want level %d anim %d start %d end %d/%d proj %d",
				row.name, def.level, def.castAnim, def.startGraphic, def.endGraphic, def.endGraphicHeight, def.projectile,
				row.level, row.anim, row.start, row.end, row.endHeight, row.proj)
		}
		if def.bindChance != row.bindChance || def.bindTicks != row.bindTicks ||
			def.boundGraphic != row.bound || def.unboundGraphic != row.unbound {
			t.Fatalf("%s: bind = %d%%/%d ticks/%d/%d, want %d%%/%d/%d/%d",
				row.name, def.bindChance, def.bindTicks, def.boundGraphic, def.unboundGraphic,
				row.bindChance, row.bindTicks, row.bound, row.unbound)
		}
		if len(def.runes) != len(row.runes)/2 {
			t.Fatalf("%s: %d runes, want %d", row.name, len(def.runes), len(row.runes)/2)
		}
		for i, r := range def.runes {
			if r.id != row.runes[2*i] || r.amount != row.runes[2*i+1] {
				t.Fatalf("%s: rune %d = %d x%d, want %d x%d", row.name, i, r.id, r.amount, row.runes[2*i], row.runes[2*i+1])
			}
		}
		// The spellbook is ARCEUUS, through the spell's own
		// answer and through spellbookOfSpell.
		if s, ok := spell.(interface{ Spellbook() Spellbook }); !ok || s.Spellbook() != SpellbookArceuus {
			t.Fatalf("%s: Spellbook() is not Arceuus", row.name)
		}
		if got := spellbookOfSpell(spell); got != SpellbookArceuus {
			t.Fatalf("%s: spellbookOfSpell = %v, want Arceuus", row.name, got)
		}
		// The base is members with the shared cast delay; Dark
		// Lure alone carries a cooldown.
		s, ok := spell.(*arceuusSpell)
		if !ok {
			t.Fatalf("%s: spell type %T, want *arceuusSpell", row.name, spell)
		}
		if !s.base.members || !s.base.sharedDelay || !s.base.offensive || s.base.spellbook != SpellbookArceuus {
			t.Fatalf("%s: base = %+v, want members/shared-delay/offensive/Arceuus", row.name, s.base)
		}
		if row.id == 15303 {
			if s.base.cooldownAttr != ArceuusDarkLureCooldownAttribute || s.base.cooldownTicks != 17 {
				t.Fatalf("DARK_LURE: cooldown = %q/%d ticks, want %q/17", s.base.cooldownAttr, s.base.cooldownTicks, ArceuusDarkLureCooldownAttribute)
			}
		} else if s.base.cooldownAttr != "" {
			t.Fatalf("%s: cooldown attr %q, want none", row.name, s.base.cooldownAttr)
		}
	}
}

func TestArceuusSpellByName(t *testing.T) {
	installArceuusSpells(t)
	cases := []struct {
		name string
		id   int
	}{
		{"Ghostly Grasp", 21826},
		{"GHOSTLY_GRASP", 21826},
		{"inferior demonbane", 20398},
		{"Skeletal Grasp", 21829},
		{"Superior Demonbane", 20399},
		{"Undead Grasp", 21832},
		{"Dark Demonbane", 20400},
		{"Dark Lure", 15303},
	}
	for _, c := range cases {
		spell := GetCombatSpellByName(c.name)
		if spell == nil || spell.SpellID() != c.id {
			t.Fatalf("GetCombatSpellByName(%q) = %v, want id %d", c.name, spell, c.id)
		}
	}
	// The combat-target Mark duplicate is not ported.
	if spell := GetCombatSpellByName("Mark of Darkness"); spell != nil {
		t.Fatalf("GetCombatSpellByName(Mark of Darkness) = %v, want nil (self-cast canonical, Slice C)", spell.SpellID())
	}
}

func TestArceuusAutocastSlots(t *testing.T) {
	installArceuusSpells(t)
	// Slots 53-58 already mapped in autocasting.go and
	// resolve nil until the spells register; registration
	// lights them up.
	slots := map[int]int{
		53: 20398, 54: 20399, 55: 20400,
		56: 21826, 57: 21829, 58: 21832,
	}
	for slot, want := range slots {
		spell := AutocastSpell(slot)
		if spell == nil || spell.SpellID() != want {
			t.Fatalf("AutocastSpell(%d) = %v, want id %d", slot, spell, want)
		}
		if got := spellbookOfSpell(spell); got != SpellbookArceuus {
			t.Fatalf("AutocastSpell(%d): spellbook %v, want Arceuus", slot, got)
		}
	}
	// Dark Lure has no autocast slot.
	for slot := 1; slot <= 58; slot++ {
		if spell := AutocastSpell(slot); spell != nil && spell.SpellID() == 15303 {
			t.Fatalf("AutocastSpell(%d) = Dark Lure, want no slot", slot)
		}
	}
}

func TestArceuusSpellCanCast(t *testing.T) {
	installArceuusSpells(t)
	resetCombatHooks(t)
	advance := setCombatCycle(t, 100)
	// Level refusal: Magic 34 cannot cast Ghostly Grasp (35).
	p := spellTestPlayer(t, 34)
	p.SetSpellbook(SpellbookArceuus)
	ghostly := GetCombatSpell(21826)
	if ghostly.CanCast(p, false) {
		t.Fatalf("level-34 player may cast Ghostly Grasp")
	}
	// Wrong book refusal: level 99 on the Normal book.
	p = spellTestPlayer(t, 99)
	p.SetSpellbook(SpellbookNormal)
	if ghostly.CanCast(p, false) {
		t.Fatalf("Ghostly Grasp castable on the Normal book")
	}
	// Right book + runes: castable, and consume spends the
	// exact rune cost (air 4, chaos 1).
	p.SetSpellbook(SpellbookArceuus)
	giveRunes(t, p, 556, 4, 562, 1)
	if !ghostly.CanCast(p, false) {
		t.Fatalf("Ghostly Grasp refused with level + book + runes")
	}
	if !ghostly.CanCast(p, true) {
		t.Fatalf("Ghostly Grasp refused on consume")
	}
	for _, id := range []int{556, 562} {
		if got := p.Inventory().GetAmount(id); got != 0 {
			t.Fatalf("rune %d left %d after consume, want 0", id, got)
		}
	}
	// Dark Lure's cooldown: a paid cast stamps the cooldown
	// attribute 17 ticks out; once the 1-tick shared delay
	// passes the cooldown still refuses, and after 17 ticks
	// the spell casts again.
	p = spellTestPlayer(t, 99)
	p.SetSpellbook(SpellbookArceuus)
	giveRunes(t, p, 560, 3, 561, 3)
	lure := GetCombatSpell(15303)
	if !lure.CanCast(p, true) {
		t.Fatalf("Dark Lure refused on first consume")
	}
	if got := attributeTick(p, ArceuusDarkLureCooldownAttribute); got != 117 {
		t.Fatalf("dark lure cooldown stamp = %d, want 117 (100+17)", got)
	}
	advance(102) // shared delay (101) passed, cooldown (117) live
	if lure.CanCast(p, true) {
		t.Fatalf("Dark Lure castable inside its cooldown")
	}
	// A refused consume spends nothing.
	if got := p.Inventory().GetAmount(560); got != 2 {
		t.Fatalf("death runes after refused consume = %d, want 2", got)
	}
	advance(117) // cooldown expiry cycle: stamp > now is false
	if !lure.CanCast(p, true) {
		t.Fatalf("Dark Lure refused after its cooldown expired")
	}
}

func TestArceuusStartCastPresentation(t *testing.T) {
	installArceuusSpells(t)
	caster := spellTestPlayer(t, 99)
	target := spellTestNPC(t, false, true)
	// Ghostly Grasp: anim 8972, start graphic 1856 at LOW.
	GetCombatSpell(21826).StartCast(&caster.Mobile, &target.Mobile)
	if anim := caster.Mobile.Animation(); anim == nil || anim.ID != 8972 {
		t.Fatalf("Ghostly Grasp cast anim = %+v, want 8972", anim)
	}
	if gfx := caster.Mobile.Graphic(); gfx == nil || gfx.ID != 1856 || gfx.Height != graphicHeightLow || gfx.Delay != 0 {
		t.Fatalf("Ghostly Grasp start graphic = %+v, want 1856/LOW/0", gfx)
	}
	// Dark Demonbane: anim 8977, start graphic 1869.
	GetCombatSpell(20400).StartCast(&caster.Mobile, &target.Mobile)
	if anim := caster.Mobile.Animation(); anim == nil || anim.ID != 8977 {
		t.Fatalf("Dark Demonbane cast anim = %+v, want 8977", anim)
	}
	if gfx := caster.Mobile.Graphic(); gfx == nil || gfx.ID != 1869 {
		t.Fatalf("Dark Demonbane start graphic = %+v, want 1869", gfx)
	}
	// Dark Lure: anim 8974, start graphic 1882.
	GetCombatSpell(15303).StartCast(&caster.Mobile, &target.Mobile)
	if anim := caster.Mobile.Animation(); anim == nil || anim.ID != 8974 {
		t.Fatalf("Dark Lure cast anim = %+v, want 8974", anim)
	}
	if gfx := caster.Mobile.Graphic(); gfx == nil || gfx.ID != 1882 {
		t.Fatalf("Dark Lure start graphic = %+v, want 1882", gfx)
	}
}

func TestArceuusGraspBind(t *testing.T) {
	installArceuusSpells(t)
	setCombatCycle(t, 100)
	attacker := spellTestPlayer(t, 99)
	ghostly := GetCombatSpell(21826) // 10%, 2 ticks, 1857/1858

	// A binding roll (5 < 10): bound graphic at delay 30,
	// then FinishCast freezes 2 ticks (+5 immunity).
	setFixedRandom(t, func(max int) int { return 0 }, 0.05)
	target, fs := combatTestPlayer(t, "bound", 3200, 3200)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target.Mobile, true, 5))
	if gfx := target.Mobile.Graphic(); gfx == nil || gfx.ID != 1857 || gfx.Delay != graspImpactDelay || gfx.Height != graphicHeightLow {
		t.Fatalf("bound graphic = %+v, want 1857/LOW/%d", gfx, graspImpactDelay)
	}
	ghostly.FinishCast(&attacker.Mobile, &target.Mobile, true, 5)
	if got := target.GetTimers().Left(TimerKeyFreeze); got != 2 {
		t.Fatalf("Ghostly Grasp freeze = %d ticks, want 2", got)
	}
	if got := target.GetTimers().Left(TimerKeyFreezeImmunity); got != 7 {
		t.Fatalf("Ghostly Grasp freeze immunity = %d, want 7", got)
	}
	// The freeze's default message goes out (TS freeze()
	// default, CombatFactory.ts:1616).
	found := false
	for _, m := range fs.messages {
		if m == "You have been frozen!" {
			found = true
		}
	}
	if !found {
		t.Fatalf("frozen player messages = %v, want the freeze line", fs.messages)
	}

	// A missing roll (50 >= 10): unbound graphic, no freeze.
	setFixedRandom(t, func(max int) int { return 0 }, 0.5)
	target2, _ := combatTestPlayer(t, "unbound", 3200, 3200)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target2.Mobile, true, 5))
	if gfx := target2.Mobile.Graphic(); gfx == nil || gfx.ID != 1858 || gfx.Delay != graspImpactDelay {
		t.Fatalf("unbound graphic = %+v, want 1858/%d", gfx, graspImpactDelay)
	}
	ghostly.FinishCast(&attacker.Mobile, &target2.Mobile, true, 5)
	if target2.GetTimers().Has(TimerKeyFreeze) {
		t.Fatalf("unbound Ghostly Grasp froze the target")
	}

	// A splash rolls nothing and freezes nothing.
	target3, _ := combatTestPlayer(t, "splashed", 3200, 3200)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target3.Mobile, false, 0))
	if gfx := target3.Mobile.Graphic(); gfx != nil {
		t.Fatalf("splash graphic = %+v, want none", gfx)
	}
	ghostly.FinishCast(&attacker.Mobile, &target3.Mobile, false, 0)
	if target3.GetTimers().Has(TimerKeyFreeze) {
		t.Fatalf("splashed Ghostly Grasp froze the target")
	}

	// An accurate 0-damage hit still binds (TS runs the bind
	// after super.finishCast's damage gate).
	setFixedRandom(t, func(max int) int { return 0 }, 0.05)
	target4, _ := combatTestPlayer(t, "zerohit", 3200, 3200)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target4.Mobile, true, 0))
	ghostly.FinishCast(&attacker.Mobile, &target4.Mobile, true, 0)
	if got := target4.GetTimers().Left(TimerKeyFreeze); got != 2 {
		t.Fatalf("0-damage Ghostly Grasp freeze = %d ticks, want 2", got)
	}

	// The queue is FIFO: a miss queued before a bind resolves
	// first (no freeze), then the bind (freeze).
	target5, _ := combatTestPlayer(t, "fifo", 3200, 3200)
	setFixedRandom(t, func(max int) int { return 0 }, 0.9)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target5.Mobile, true, 5))
	setFixedRandom(t, func(max int) int { return 0 }, 0.0)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target5.Mobile, true, 5))
	ghostly.FinishCast(&attacker.Mobile, &target5.Mobile, true, 5)
	if target5.GetTimers().Has(TimerKeyFreeze) {
		t.Fatalf("FIFO: first FinishCast froze, want the queued miss first")
	}
	ghostly.FinishCast(&attacker.Mobile, &target5.Mobile, true, 5)
	if got := target5.GetTimers().Left(TimerKeyFreeze); got != 2 {
		t.Fatalf("FIFO: second FinishCast freeze = %d ticks, want 2", got)
	}

	// A magic:hit-effects veto does not stop the bind roll
	// (TS: the veto returns from super.onHitCalc, the grasp
	// roll after it still runs).
	attacker.EmitCustomEvent = func(name string, payload any) {
		if name == "magic:hit-effects" {
			payload.(*MagicHitEffectsPayload).Allowed = false
		}
	}
	target6, _ := combatTestPlayer(t, "vetoed", 3200, 3200)
	arceuusOnHitCalc(t, ghostly, arceuusHit(t, attacker, &target6.Mobile, true, 5))
	ghostly.FinishCast(&attacker.Mobile, &target6.Mobile, true, 5)
	if got := target6.GetTimers().Left(TimerKeyFreeze); got != 2 {
		t.Fatalf("vetoed Ghostly Grasp freeze = %d ticks, want 2 (bind survives the veto)", got)
	}
	attacker.EmitCustomEvent = nil
}

func TestArceuusGraspBindDurationsAndWard(t *testing.T) {
	installArceuusSpells(t)
	setCombatCycle(t, 100)
	attacker := spellTestPlayer(t, 99)
	recorded := captureEvents(attacker)
	// Every grasp binds on a 0 roll: 2/3/4 ticks, and a
	// landed freeze emits combat:frozen with the ticks
	// applied and the null ("") kind.
	setFixedRandom(t, func(max int) int { return 0 }, 0.0)
	cases := []struct {
		id    int
		ticks int
	}{
		{21826, 2}, // GHOSTLY_GRASP
		{21829, 3}, // SKELETAL_GRASP
		{21832, 4}, // UNDEAD_GRASP
	}
	for _, c := range cases {
		target, _ := combatTestPlayer(t, "frozen", 3200, 3200)
		spell := GetCombatSpell(c.id)
		before := len(*recorded)
		arceuusOnHitCalc(t, spell, arceuusHit(t, attacker, &target.Mobile, true, 5))
		spell.FinishCast(&attacker.Mobile, &target.Mobile, true, 5)
		if got := target.GetTimers().Left(TimerKeyFreeze); got != c.ticks {
			t.Fatalf("grasp %d: freeze = %d ticks, want %d", c.id, got, c.ticks)
		}
		frozen := false
		for _, e := range (*recorded)[before:] {
			if e[0] == CombatFrozenEventName {
				frozen = true
				p, ok := e[1].(*CombatFrozenPayload)
				if !ok || p.Ticks != c.ticks || p.Kind != "" || p.Target != &target.Mobile || p.Source != &attacker.Mobile {
					t.Fatalf("grasp %d: combat:frozen payload = %+v, want ticks %d, kind \"\"", c.id, e[1], c.ticks)
				}
			}
		}
		if !frozen {
			t.Fatalf("grasp %d: no combat:frozen emitted", c.id)
		}
	}
	// Ward of Arceuus cuts a grasp bind on a player to 1 tick.
	warded, _ := combatTestPlayer(t, "warded", 3200, 3200)
	warded.SetAttribute(ArceuusWardUntilAttribute, int64(200))
	undead := GetCombatSpell(21832)
	arceuusOnHitCalc(t, undead, arceuusHit(t, attacker, &warded.Mobile, true, 5))
	undead.FinishCast(&attacker.Mobile, &warded.Mobile, true, 5)
	if got := warded.GetTimers().Left(TimerKeyFreeze); got != 1 {
		t.Fatalf("warded Undead Grasp freeze = %d ticks, want 1", got)
	}
	// An expired ward does not shorten the bind.
	expired, _ := combatTestPlayer(t, "expiredward", 3200, 3200)
	expired.SetAttribute(ArceuusWardUntilAttribute, int64(100)) // > cycle is false at 100
	arceuusOnHitCalc(t, undead, arceuusHit(t, attacker, &expired.Mobile, true, 5))
	undead.FinishCast(&attacker.Mobile, &expired.Mobile, true, 5)
	if got := expired.GetTimers().Left(TimerKeyFreeze); got != 4 {
		t.Fatalf("expired-ward Undead Grasp freeze = %d ticks, want 4", got)
	}
	// The ward shortening is player-only: an NPC target with
	// a (hypothetical) ward stamp still takes the full bind.
	npc := combatTestNPC(t, 1, 3200, 3200, nil)
	npc.SetAttribute(ArceuusWardUntilAttribute, int64(200))
	arceuusOnHitCalc(t, undead, arceuusHit(t, attacker, &npc.Mobile, true, 5))
	undead.FinishCast(&attacker.Mobile, &npc.Mobile, true, 5)
	if got := npc.GetTimers().Left(TimerKeyFreeze); got != 4 {
		t.Fatalf("NPC Undead Grasp freeze = %d ticks, want 4", got)
	}
}

func TestArceuusGraspMarkDoubling(t *testing.T) {
	installArceuusSpells(t)
	setCombatCycle(t, 100)
	attacker := spellTestPlayer(t, 99)
	skeletal := GetCombatSpell(21829) // 25% -> 50% with Mark
	// A 30 roll misses the plain 25% chance.
	setFixedRandom(t, func(max int) int { return 0 }, 0.30)
	target, _ := combatTestPlayer(t, "unmarked", 3200, 3200)
	arceuusOnHitCalc(t, skeletal, arceuusHit(t, attacker, &target.Mobile, true, 5))
	if gfx := target.Mobile.Graphic(); gfx == nil || gfx.ID != 1861 {
		t.Fatalf("unmarked Skeletal Grasp graphic = %+v, want unbound 1861", gfx)
	}
	// With Mark of Darkness live the same 30 roll binds
	// (30 < 50), and the bind lasts 3 ticks.
	attacker.SetAttribute(ArceuusMarkUntilAttribute, int64(200))
	target2, _ := combatTestPlayer(t, "marked", 3200, 3200)
	arceuusOnHitCalc(t, skeletal, arceuusHit(t, attacker, &target2.Mobile, true, 5))
	if gfx := target2.Mobile.Graphic(); gfx == nil || gfx.ID != 1860 {
		t.Fatalf("marked Skeletal Grasp graphic = %+v, want bound 1860", gfx)
	}
	skeletal.FinishCast(&attacker.Mobile, &target2.Mobile, true, 5)
	if got := target2.GetTimers().Left(TimerKeyFreeze); got != 3 {
		t.Fatalf("marked Skeletal Grasp freeze = %d ticks, want 3", got)
	}
	// An expired mark does not double.
	attacker.SetAttribute(ArceuusMarkUntilAttribute, int64(100))
	target3, _ := combatTestPlayer(t, "expiredmark", 3200, 3200)
	arceuusOnHitCalc(t, skeletal, arceuusHit(t, attacker, &target3.Mobile, true, 5))
	if gfx := target3.Mobile.Graphic(); gfx == nil || gfx.ID != 1861 {
		t.Fatalf("expired-mark Skeletal Grasp graphic = %+v, want unbound 1861", gfx)
	}
}

func TestArceuusDemonbaneTargetRule(t *testing.T) {
	installArceuusSpells(t)
	caster, fs := combatTestPlayer(t, "caster", 3200, 3200)
	demonbane := GetCombatSpell(20398)
	// A non-demon NPC is refused with the demonbane line.
	man := combatTestNPC(t, 1, 3200, 3200, nil)
	if demonbane.CanCastOnTarget(caster, &man.Mobile) {
		t.Fatalf("Inferior Demonbane accepted a non-demon NPC")
	}
	if len(fs.messages) != 1 || fs.messages[0] != "This spell only affects demons." {
		t.Fatalf("refusal messages = %v, want the demonbane line", fs.messages)
	}
	// A demon NPC is accepted, silently.
	def := newCombatFakeDef()
	def.demon = true
	demon := combatTestNPC(t, 2, 3200, 3200, def)
	if !demonbane.CanCastOnTarget(caster, &demon.Mobile) {
		t.Fatalf("Inferior Demonbane refused a demon NPC")
	}
	if len(fs.messages) != 1 {
		t.Fatalf("demon acceptance sent messages: %v", fs.messages)
	}
	// A player target is refused by the same path.
	victim, _ := combatTestPlayer(t, "victim", 3200, 3200)
	if demonbane.CanCastOnTarget(caster, &victim.Mobile) {
		t.Fatalf("Inferior Demonbane accepted a player target")
	}
	if len(fs.messages) != 2 || fs.messages[1] != "This spell only affects demons." {
		t.Fatalf("player refusal messages = %v, want the demonbane line again", fs.messages)
	}
	// Grasps and Dark Lure accept any target.
	if !GetCombatSpell(21826).CanCastOnTarget(caster, &man.Mobile) {
		t.Fatalf("Ghostly Grasp refused a non-demon NPC")
	}
	if !GetCombatSpell(21826).CanCastOnTarget(caster, &victim.Mobile) {
		t.Fatalf("Ghostly Grasp refused a player target")
	}
	if !GetCombatSpell(15303).CanCastOnTarget(caster, &victim.Mobile) {
		t.Fatalf("Dark Lure refused a player target")
	}
	// The end graphic plays on an accurate demonbane hit.
	demonbane.FinishCast(&caster.Mobile, &demon.Mobile, true, 10)
	if gfx := demon.Mobile.Graphic(); gfx == nil || gfx.ID != 1866 || gfx.Height != graphicHeightLow {
		t.Fatalf("Inferior Demonbane end graphic = %+v, want 1866/LOW", gfx)
	}
}

func TestArceuusDemonbaneMultipliers(t *testing.T) {
	installArceuusSpells(t)
	setCombatCycle(t, 100)
	caster := spellTestPlayer(t, 99)
	def := newCombatFakeDef()
	def.demon = true
	demon := combatTestNPC(t, 2, 3200, 3200, def)
	attacker := combatantFor(&caster.Mobile)
	target := combatantFor(&demon.Mobile)
	spell := GetCombatSpell(20400).(demonbaneAccuracySpell)
	damageSpell := GetCombatSpell(20400).(demonbaneDamageSpell)

	check := func(wantAcc, wantDmg float64, what string) {
		t.Helper()
		if got := spell.DemonbaneAccuracyMultiplier(attacker, target); got != wantAcc {
			t.Fatalf("%s: accuracy multiplier = %v, want %v", what, got, wantAcc)
		}
		if got := damageSpell.DemonbaneDamageMultiplier(attacker, target); got != wantDmg {
			t.Fatalf("%s: damage multiplier = %v, want %v", what, got, wantDmg)
		}
	}
	// No Mark: accuracy 1.2, damage 1.
	check(1.2, 1, "no mark")
	// A purging staff without Mark changes nothing.
	caster.Equipment().Set(WeaponSlot, NewItem(29594, 1))
	check(1.2, 1, "purging staff, no mark")
	// Mark: 1.4 / 1.25 without the staff...
	caster.Equipment().Set(WeaponSlot, NewItem(-1, 0))
	caster.SetAttribute(ArceuusMarkUntilAttribute, int64(200))
	check(1.4, 1.25, "mark")
	// ...1.8 / 1.5 with it (both staff ids).
	caster.Equipment().Set(WeaponSlot, NewItem(29595, 1))
	check(1.8, 1.5, "mark + purging staff (i)")
	caster.Equipment().Set(WeaponSlot, NewItem(29594, 1))
	check(1.8, 1.5, "mark + purging staff")
	// Vulnerability scales the bonus: 1 + (mult-1) * vuln.
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, 2.0)
	check(2.6, 2.0, "mark + purging, vulnerability 2")
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, 0.5)
	check(1.4, 1.25, "mark + purging, vulnerability 0.5")
	// No Mark at vulnerability 2: accuracy 1.4, damage stays
	// 1 (no bonus to scale).
	caster.SetAttribute(ArceuusMarkUntilAttribute, nil)
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, 2.0)
	check(1.4, 1, "no mark, vulnerability 2")
	// A vulnerability of 0 (or absent) reads as unscaled.
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, 0.0)
	check(1.2, 1, "no mark, vulnerability 0")
	// A nil target reads as unscaled.
	caster.SetAttribute(ArceuusMarkUntilAttribute, int64(200))
	if got := spell.DemonbaneAccuracyMultiplier(attacker, nil); got != 1.8 {
		t.Fatalf("nil target: accuracy multiplier = %v, want 1.8", got)
	}
	// Grasps and Dark Lure answer 1 through both interfaces.
	grasp := GetCombatSpell(21832)
	if got := grasp.(demonbaneAccuracySpell).DemonbaneAccuracyMultiplier(attacker, target); got != 1 {
		t.Fatalf("Undead Grasp accuracy multiplier = %v, want 1", got)
	}
	if got := grasp.(demonbaneDamageSpell).DemonbaneDamageMultiplier(attacker, target); got != 1 {
		t.Fatalf("Undead Grasp damage multiplier = %v, want 1", got)
	}
	// An NPC caster answers 1 (demonbanes are player spells).
	npcAttacker := combatantFor(&demon.Mobile)
	if got := spell.DemonbaneAccuracyMultiplier(npcAttacker, target); got != 1 {
		t.Fatalf("NPC caster accuracy multiplier = %v, want 1", got)
	}
	if got := damageSpell.DemonbaneDamageMultiplier(npcAttacker, target); got != 1 {
		t.Fatalf("NPC caster damage multiplier = %v, want 1", got)
	}
}

func TestArceuusDemonbaneFormulaSeams(t *testing.T) {
	installArceuusSpells(t)
	resetCombatHooks(t)
	setCombatCycle(t, 100)
	caster := spellTestPlayer(t, 99)
	attacker := combatantFor(&caster.Mobile)
	def := newCombatFakeDef()
	def.demon = true
	demon := combatTestNPC(t, 2, 3200, 3200, def)
	target := combatantFor(&demon.Mobile)
	inferior := GetCombatSpell(20398)

	// Damage bounds: Inferior's 16 through the magic damage
	// bonus (0 here) and the demonbane multiplier.
	if _, max := GetMagicHitBounds(attacker, inferior, target); max != 16 {
		t.Fatalf("no mark: Inferior max hit = %d, want 16", max)
	}
	caster.SetAttribute(ArceuusMarkUntilAttribute, int64(200))
	if _, max := GetMagicHitBounds(attacker, inferior, target); max != 20 {
		t.Fatalf("mark: Inferior max hit = %d, want 20 (16 x1.25)", max)
	}
	caster.Equipment().Set(WeaponSlot, NewItem(29594, 1))
	if _, max := GetMagicHitBounds(attacker, inferior, target); max != 24 {
		t.Fatalf("mark + purging: Inferior max hit = %d, want 24 (16 x1.5)", max)
	}
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, 2.0)
	if _, max := GetMagicHitBounds(attacker, inferior, target); max != 32 {
		t.Fatalf("mark + purging, vuln 2: Inferior max hit = %d, want 32 (16 x2)", max)
	}
	demon.SetAttribute(DemonbaneVulnerabilityAttribute, nil)
	// A grasp's bounds ignore Mark (multiplier 1).
	if _, max := GetMagicHitBounds(attacker, GetCombatSpell(21826), target); max != 12 {
		t.Fatalf("mark: Ghostly Grasp max hit = %d, want 12", max)
	}
	// Dark Lure's -1 declared maximum falls through to the
	// spell-less player max hit of 1, as in TS.
	if _, max := GetMagicHitBounds(attacker, GetCombatSpell(15303), target); max != 1 {
		t.Fatalf("Dark Lure max hit = %d, want 1 (declared -1 fallthrough)", max)
	}

	// Accuracy roll: the demonbane multiplier scales the
	// post-traits roll through scaleSpecial.
	caster.SetAttribute(ArceuusMarkUntilAttribute, nil)
	caster.Equipment().Set(WeaponSlot, NewItem(-1, 0))
	caster.GetCombat().SetCastSpell(inferior)
	base := attackMagicRoll(attacker)
	// Recompute the unscaled roll with no spell selected.
	caster.GetCombat().SetCastSpell(nil)
	unscaled := attackMagicRoll(attacker)
	if want := scaleSpecial(unscaled, 1.2); base != want {
		t.Fatalf("no mark: demonbane attack roll = %d, want scaleSpecial(%d, 1.2) = %d", base, unscaled, want)
	}
	caster.GetCombat().SetCastSpell(inferior)
	caster.SetAttribute(ArceuusMarkUntilAttribute, int64(200))
	if got, want := attackMagicRoll(attacker), scaleSpecial(unscaled, 1.4); got != want {
		t.Fatalf("mark: demonbane attack roll = %d, want %d", got, want)
	}
	caster.Equipment().Set(WeaponSlot, NewItem(29594, 1))
	if got, want := attackMagicRoll(attacker), scaleSpecial(unscaled, 1.8); got != want {
		t.Fatalf("mark + purging: demonbane attack roll = %d, want %d", got, want)
	}
	// A grasp selected: the roll is the unscaled roll.
	caster.GetCombat().SetCastSpell(GetCombatSpell(21826))
	if got := attackMagicRoll(attacker); got != unscaled {
		t.Fatalf("grasp attack roll = %d, want unscaled %d", got, unscaled)
	}
}

func TestArceuusWardReduction(t *testing.T) {
	resetCombatHooks(t)
	setCombatCycle(t, 100)
	// Force the rolled damage through the hit-rolled hook so
	// the ward step is the only variable.
	forced := 0
	Hooks.OnCombatHitRolled = func(e *CombatHitRolledEvent) { e.Damage = forced }
	def := newCombatFakeDef()
	def.demon = true
	demon := combatTestNPC(t, 2, 3200, 3200, def)
	man := combatTestNPC(t, 1, 3200, 3200, nil)
	victim, _ := combatTestPlayer(t, "warded", 3200, 3200)
	victim.SetAttribute(ArceuusWardUntilAttribute, int64(200))

	roll := func(attacker *Mobile, damage int) int {
		forced = damage
		return RollHitDamage(attacker, &victim.Mobile, CombatTypeMelee, false, nil, false, false).Damage()
	}
	// A demon's 25 against the ward: 25 - 2 = 23.
	if got := roll(&demon.Mobile, 25); got != 23 {
		t.Fatalf("warded demon hit 25 -> %d, want 23", got)
	}
	// The tenth floors: 9 -> 9, 10 -> 9, 19 -> 18.
	if got := roll(&demon.Mobile, 9); got != 9 {
		t.Fatalf("warded demon hit 9 -> %d, want 9", got)
	}
	if got := roll(&demon.Mobile, 10); got != 9 {
		t.Fatalf("warded demon hit 10 -> %d, want 9", got)
	}
	if got := roll(&demon.Mobile, 19); got != 18 {
		t.Fatalf("warded demon hit 19 -> %d, want 18", got)
	}
	// A non-demon NPC ignores the ward.
	if got := roll(&man.Mobile, 25); got != 25 {
		t.Fatalf("warded non-demon hit 25 -> %d, want 25", got)
	}
	// A player attacker ignores the ward (NPC attackers only).
	other, _ := combatTestPlayer(t, "attacker", 3200, 3200)
	if got := roll(&other.Mobile, 25); got != 25 {
		t.Fatalf("warded player hit 25 -> %d, want 25", got)
	}
	// An expired ward reduces nothing.
	victim.SetAttribute(ArceuusWardUntilAttribute, int64(100))
	if got := roll(&demon.Mobile, 25); got != 25 {
		t.Fatalf("expired-ward demon hit 25 -> %d, want 25", got)
	}
	// The ward protects players only: a demon hitting a
	// warded NPC loses nothing.
	victim.SetAttribute(ArceuusWardUntilAttribute, int64(200))
	npcVictim := combatTestNPC(t, 3, 3200, 3200, nil)
	npcVictim.SetAttribute(ArceuusWardUntilAttribute, int64(200))
	forced = 25
	if got := RollHitDamage(&demon.Mobile, &npcVictim.Mobile, CombatTypeMelee, false, nil, false, false).Damage(); got != 25 {
		t.Fatalf("warded NPC demon hit 25 -> %d, want 25", got)
	}
}

func TestArceuusDarkLureEffect(t *testing.T) {
	installArceuusSpells(t)
	resetCombatHooks(t)
	setCombatCycle(t, 100)
	caster := spellTestPlayer(t, 99)
	lure := GetCombatSpell(15303)

	// An accurate hit on an NPC: queue reset, stamp at
	// cycle+102, target attacks the caster, end graphic HIGH.
	npc := combatTestNPC(t, 1, 3200, 3200, nil)
	queue := combatantFor(&npc.Mobile).MovementQueue()
	if queue == nil {
		t.Fatalf("NPC has no movement queue")
	}
	queue.AddCheckpoint(Location{X: 3201, Y: 3200, Z: 0})
	lure.FinishCast(&caster.Mobile, &npc.Mobile, true, 1)
	if got := arceuusAttributeCycle(&npc.Mobile, ArceuusDarkLureUntilAttribute); got != 202 {
		t.Fatalf("dark lure stamp = %d, want 202 (100+102)", got)
	}
	if got := npc.GetCombat().Target(); got != &caster.Mobile {
		t.Fatalf("lured NPC target = %v, want the caster", got)
	}
	if len(queue.points) != 0 {
		t.Fatalf("lured NPC queue points = %d, want 0 (reset)", len(queue.points))
	}
	if gfx := npc.Mobile.Graphic(); gfx == nil || gfx.ID != 1884 || gfx.Height != graphicHeightHigh {
		t.Fatalf("Dark Lure end graphic = %+v, want 1884/HIGH", gfx)
	}

	// A splash applies nothing.
	npc2 := combatTestNPC(t, 2, 3200, 3200, nil)
	lure.FinishCast(&caster.Mobile, &npc2.Mobile, false, 0)
	if got := arceuusAttributeCycle(&npc2.Mobile, ArceuusDarkLureUntilAttribute); got != 0 {
		t.Fatalf("splashed Dark Lure stamp = %d, want 0", got)
	}
	if npc2.GetCombat().Target() != nil {
		t.Fatalf("splashed Dark Lure set a target")
	}

	// A player target: the graphic plays, the effect does not
	// (NPC only).
	victim, _ := combatTestPlayer(t, "victim", 3200, 3200)
	lure.FinishCast(&caster.Mobile, &victim.Mobile, true, 1)
	if got := arceuusAttributeCycle(&victim.Mobile, ArceuusDarkLureUntilAttribute); got != 0 {
		t.Fatalf("player Dark Lure stamp = %d, want 0", got)
	}
	if gfx := victim.Mobile.Graphic(); gfx == nil || gfx.ID != 1884 {
		t.Fatalf("player Dark Lure end graphic = %+v, want 1884", gfx)
	}

	// The utility-effect events fire around the effect, and a
	// veto stops it.
	recorded := captureEvents(caster)
	npc3 := combatTestNPC(t, 3, 3200, 3200, nil)
	lure.FinishCast(&caster.Mobile, &npc3.Mobile, true, 1)
	names := eventNames(recorded)
	if len(names) != 2 || names[0] != "magic:utility-effect-check" || names[1] != "magic:utility-effect" {
		t.Fatalf("dark lure events = %v, want [magic:utility-effect-check magic:utility-effect]", names)
	}
	caster.EmitCustomEvent = func(name string, payload any) {
		if name == "magic:utility-effect-check" {
			payload.(*MagicUtilityEffectPayload).Allowed = false
		}
	}
	npc4 := combatTestNPC(t, 4, 3200, 3200, nil)
	lure.FinishCast(&caster.Mobile, &npc4.Mobile, true, 1)
	if got := arceuusAttributeCycle(&npc4.Mobile, ArceuusDarkLureUntilAttribute); got != 0 {
		t.Fatalf("vetoed Dark Lure stamp = %d, want 0", got)
	}
	// A handled effect skips the spell's own.
	caster.EmitCustomEvent = func(name string, payload any) {
		if name == "magic:utility-effect" {
			payload.(*MagicUtilityEffectPayload).Handled = true
		}
	}
	npc5 := combatTestNPC(t, 5, 3200, 3200, nil)
	lure.FinishCast(&caster.Mobile, &npc5.Mobile, true, 1)
	if got := arceuusAttributeCycle(&npc5.Mobile, ArceuusDarkLureUntilAttribute); got != 0 {
		t.Fatalf("handled Dark Lure stamp = %d, want 0", got)
	}
	caster.EmitCustomEvent = nil
}

func TestArceuusDarkLureNoRetreat(t *testing.T) {
	setCombatCycle(t, 100)
	// A retreating NPC dragged 10 tiles from spawn (follow
	// distance 7) retreats — unless a Dark Lure stamp is live.
	def := newCombatFakeDef()
	def.retreat = true
	npc := combatTestNPC(t, 1, 3200, 3200, def)
	npc.SetLocation(Location{X: 3210, Y: 3200, Z: 0})
	npc.SetAttribute(ArceuusDarkLureUntilAttribute, int64(202))
	if npc.GetCombat().shouldRetreat(MeleeMethod) {
		t.Fatalf("lured NPC retreats, want no retreat while the lure is live")
	}
	// Once the stamp expires the retreat rule fires again.
	npc.SetAttribute(ArceuusDarkLureUntilAttribute, int64(100))
	if !npc.GetCombat().shouldRetreat(MeleeMethod) {
		t.Fatalf("expired-lure NPC does not retreat, want retreat")
	}
	// No stamp at all: retreats.
	npc2 := combatTestNPC(t, 2, 3200, 3200, def)
	npc2.SetLocation(Location{X: 3210, Y: 3200, Z: 0})
	if !npc2.GetCombat().shouldRetreat(MeleeMethod) {
		t.Fatalf("unstamped NPC does not retreat, want retreat")
	}
}

func TestArceuusCorruptionSeam(t *testing.T) {
	resetCombatHooks(t)
	setCombatCycle(t, 100)
	type call struct{ attacker, target *Player }
	var calls []call
	Hooks.OnAccuratePlayerHit = func(attacker, target *Player) {
		calls = append(calls, call{attacker, target})
	}
	attacker, _ := combatTestPlayer(t, "attacker", 3200, 3200)
	victim, _ := combatTestPlayer(t, "victim", 3200, 3200)
	noAccuracy := false
	fixed := 5

	// An accurate PvP hit fires the seam once, with the two
	// players.
	hit := NewPendingHitConfig(&attacker.Mobile, &victim.Mobile, MeleeMethod, PendingHitConfig{
		Damage: &fixed, RollAccuracy: &noAccuracy,
	})
	if !hit.IsAccurate() {
		t.Fatalf("fixed PvP hit is not accurate")
	}
	if len(calls) != 1 || calls[0].attacker != attacker || calls[0].target != victim {
		t.Fatalf("corruption seam calls = %+v, want one (attacker, victim)", calls)
	}

	// An inaccurate PvP hit does not fire it.
	calls = nil
	Hooks.ModifyAccuracyOutcome = func(a, t *Mobile, accurate bool) *bool {
		no := false
		return &no
	}
	hit = NewPendingHitConfig(&attacker.Mobile, &victim.Mobile, MeleeMethod, PendingHitConfig{})
	if hit.IsAccurate() {
		t.Fatalf("forced-miss PvP hit is accurate")
	}
	if len(calls) != 0 {
		t.Fatalf("corruption seam fired on a miss: %+v", calls)
	}
	Hooks.ModifyAccuracyOutcome = nil

	// An accurate hit on an NPC does not fire it.
	calls = nil
	npc := combatTestNPC(t, 1, 3200, 3200, nil)
	NewPendingHitConfig(&attacker.Mobile, &npc.Mobile, MeleeMethod, PendingHitConfig{
		Damage: &fixed, RollAccuracy: &noAccuracy,
	})
	if len(calls) != 0 {
		t.Fatalf("corruption seam fired on a PvE hit: %+v", calls)
	}
	// An accurate NPC hit on a player does not fire it.
	NewPendingHitConfig(&npc.Mobile, &victim.Mobile, MeleeMethod, PendingHitConfig{
		Damage: &fixed, RollAccuracy: &noAccuracy,
	})
	if len(calls) != 0 {
		t.Fatalf("corruption seam fired on an EvP hit: %+v", calls)
	}

	// A multi-splat accurate PvP hit fires once per splat.
	calls = nil
	hit = NewPendingHitConfig(&attacker.Mobile, &victim.Mobile, MeleeMethod, PendingHitConfig{
		HitAmount: 2, RollAccuracy: &noAccuracy,
	})
	if !hit.IsAccurate() {
		t.Fatalf("multi-splat PvP hit is not accurate")
	}
	if len(calls) != 2 {
		t.Fatalf("corruption seam calls = %d, want 2 (one per splat)", len(calls))
	}
	for _, c := range calls {
		if c.attacker != attacker || c.target != victim {
			t.Fatalf("corruption seam call = %+v, want (attacker, victim)", c)
		}
	}

	// An unwired seam is inert (no panic, no calls).
	Hooks.OnAccuratePlayerHit = nil
	NewPendingHitConfig(&attacker.Mobile, &victim.Mobile, MeleeMethod, PendingHitConfig{
		Damage: &fixed, RollAccuracy: &noAccuracy,
	})
}
