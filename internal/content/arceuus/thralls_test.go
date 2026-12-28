// Resurrect thrall tests (Slice D2): the nine rows, the
// handleSpell gates, the summon through the engine, the
// shared cooldown and the shared cast delay.
package arceuus

import (
	"testing"

	"osrs-go-server/internal/game"
)

// installThrallWiring installs a recording thrall wiring
// for one test: added thralls register at once (the world
// add queue drains them), removals are recorded. Restored
// on cleanup.
func installThrallWiring(t *testing.T) (added, removed *[]*game.NPC) {
	t.Helper()
	added = &[]*game.NPC{}
	removed = &[]*game.NPC{}
	game.SetThrallWiring(game.NewTaskManager(),
		func(n *game.NPC) {
			n.SetRegistered(true)
			*added = append(*added, n)
		},
		func(n *game.NPC) { *removed = append(*removed, n) },
		nil, nil)
	t.Cleanup(func() { game.SetThrallWiring(nil, nil, nil, nil, nil) })
	return added, removed
}

// wearBook puts the Book of the dead in the shield slot.
func wearBook(p *game.Player) {
	p.Equipment().Set(game.ShieldSlot, game.NewItem(bookOfTheDeadID, 1))
}

func TestThrallRows(t *testing.T) {
	want := []struct {
		name    string
		spellID int
		spec    game.ThrallSpec
	}{
		{"resurrect lesser ghost", 25511, game.ThrallSpec{NpcID: 10878, PrayerCost: 2, MaxHit: 1, AttackDistance: 6, RiseAnim: 13683, ImpactGraphic: 1903}},
		{"resurrect superior ghost", 25506, game.ThrallSpec{NpcID: 10879, PrayerCost: 4, MaxHit: 2, AttackDistance: 6, RiseAnim: 13683, ImpactGraphic: 1903}},
		{"resurrect greater ghost", 25507, game.ThrallSpec{NpcID: 10880, PrayerCost: 6, MaxHit: 3, AttackDistance: 6, RiseAnim: 13683, ImpactGraphic: 1903}},
		{"resurrect lesser skeleton", 25509, game.ThrallSpec{NpcID: 10881, PrayerCost: 2, MaxHit: 1, AttackDistance: 6, RiseAnim: 13684, ImpactGraphic: 1904}},
		{"resurrect superior skeleton", 25512, game.ThrallSpec{NpcID: 10882, PrayerCost: 4, MaxHit: 2, AttackDistance: 6, RiseAnim: 13684, ImpactGraphic: 1904}},
		{"resurrect greater skeleton", 25510, game.ThrallSpec{NpcID: 10883, PrayerCost: 6, MaxHit: 3, AttackDistance: 6, RiseAnim: 13684, ImpactGraphic: 1904}},
		{"resurrect lesser zombie", 25508, game.ThrallSpec{NpcID: 10884, PrayerCost: 2, MaxHit: 1, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}},
		{"resurrect superior zombie", 25513, game.ThrallSpec{NpcID: 10885, PrayerCost: 4, MaxHit: 2, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}},
		{"resurrect greater zombie", 25514, game.ThrallSpec{NpcID: 10886, PrayerCost: 6, MaxHit: 3, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}},
	}
	for _, w := range want {
		spell := spellFor(w.name)
		if spell == nil {
			t.Fatalf("%s did not resolve", w.name)
		}
		if spell.spellID != w.spellID {
			t.Errorf("%s spellID = %d, want %d", w.name, spell.spellID, w.spellID)
		}
		if spell.thrall == nil || *spell.thrall != w.spec {
			t.Errorf("%s spec = %+v, want %+v", w.name, spell.thrall, w.spec)
		}
		if !spell.castDelay {
			t.Errorf("%s castDelay = false, want true (TS castDelay: true)", w.name)
		}
		if spell.cooldown != thrallCooldownAttribute || spell.cooldownAt != 17 || spell.cooldownMsg != nil {
			t.Errorf("%s cooldown = %q/%d/msg %v, want %q/17/nil (10s shared, silent)", w.name, spell.cooldown, spell.cooldownAt, spell.cooldownMsg != nil, thrallCooldownAttribute)
		}
		if spell.animation != resurrectAnimation {
			t.Errorf("%s animation = %d, want %d", w.name, spell.animation, resurrectAnimation)
		}
	}
	// No utility row carries a thrall spec or the shared delay.
	for i := range arceuusSpells {
		spell := &arceuusSpells[i]
		if spell.thrall == nil && spell.castDelay {
			t.Errorf("%s: castDelay set without a thrall spec", spell.name)
		}
	}
}

func TestThrallSummon(t *testing.T) {
	a, _ := newTestArceuus(t)
	added, removed := installThrallWiring(t)
	p, _ := newTestPlayer("thraller")
	wearBook(p)
	spell := spellFor("resurrect greater ghost")
	giveRunes(p, spell)
	if !castAt(a, p, 100, "resurrect greater ghost") {
		t.Fatal("thrall cast not claimed")
	}
	thrall := game.CurrentThrall(p)
	if thrall == nil {
		t.Fatal("no thrall after the cast")
	}
	if thrall.ID != 10880 {
		t.Errorf("thrall id = %d, want 10880", thrall.ID)
	}
	if len(*added) != 1 || (*added)[0] != thrall {
		t.Errorf("added = %v, want the summoned thrall", *added)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 93 {
		t.Errorf("Prayer = %d, want 93 (99-6)", got)
	}
	if got := attrCycle(p, thrallCooldownAttribute); got != 117 {
		t.Errorf("thrall-until = %d, want 117 (100+17)", got)
	}
	if got := attrCycle(p, sharedCastAttribute); got != 101 {
		t.Errorf("magic:next-cast-at = %d, want 101 (100+1)", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 88 {
		t.Errorf("Magic XP = %d, want 88", got)
	}
	if runesOf(p, spell) != 0 {
		t.Error("runes not spent")
	}
	if anim := p.Animation(); anim == nil || anim.ID != resurrectAnimation {
		t.Errorf("cast animation = %v, want %d", anim, resurrectAnimation)
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != ghostCastGraphic {
		t.Errorf("cast graphic = %v, want %d", gfx, ghostCastGraphic)
	}
	// Inside the shared cooldown the recast refuses
	// silently: no message, no spend, no new thrall.
	giveRunes(p, spellFor("resurrect lesser zombie"))
	before := *added
	castAt(a, p, 101, "resurrect lesser zombie")
	if len(*added) != len(before) {
		t.Error("thrall summoned inside the shared cooldown")
	}
	if runesOf(p, spellFor("resurrect lesser zombie")) == 0 {
		t.Error("runes spent inside the shared cooldown")
	}
	// At 117 the cooldown ends: the zombie replaces the
	// ghost (the engine removes the previous thrall).
	castAt(a, p, 117, "resurrect lesser zombie")
	zombie := game.CurrentThrall(p)
	if zombie == nil || zombie.ID != 10884 {
		t.Fatalf("thrall after recast = %v, want the 10884 zombie", zombie)
	}
	if len(*removed) != 1 || (*removed)[0] != thrall {
		t.Errorf("removed = %v, want the replaced ghost", *removed)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 91 {
		t.Errorf("Prayer = %d, want 91 (93-2)", got)
	}
	if gfx := p.Graphic(); gfx == nil || gfx.ID != zombieCastGraphic {
		t.Errorf("zombie cast graphic = %v, want %d", gfx, zombieCastGraphic)
	}
}

func TestThrallSharedCastDelayGate(t *testing.T) {
	a, _ := newTestArceuus(t)
	installThrallWiring(t)
	p, sess := newTestPlayer("delay")
	wearBook(p)
	spell := spellFor("resurrect lesser ghost")
	giveRunes(p, spell)
	// A shared delay stamped by an earlier cast (a combat
	// spell's, say) blocks the pay silently: the check
	// passes, the pay refuses, nothing is spent.
	p.SetAttribute(sharedCastAttribute, int64(105))
	castAt(a, p, 100, "resurrect lesser ghost")
	if game.CurrentThrall(p) != nil {
		t.Error("thrall summoned inside the shared cast delay")
	}
	if runesOf(p, spell) == 0 {
		t.Error("runes spent inside the shared cast delay")
	}
	if len(sess.messages) != 0 {
		t.Errorf("shared-delay refusal sent a message; messages %v", sess.messages)
	}
	// At the stamped cycle the cast pays.
	castAt(a, p, 105, "resurrect lesser ghost")
	if game.CurrentThrall(p) == nil {
		t.Error("no thrall at the shared-delay expiry")
	}
	// A non-delay spell ignores the stamp: Ward casts
	// inside a fresh shared delay (only castDelay rows
	// read it).
	p.SetAttribute(sharedCastAttribute, int64(200))
	giveRunes(p, spellFor("ward of arceuus"))
	castAt(a, p, 106, "ward of arceuus")
	if attrCycle(p, game.ArceuusWardUntilAttribute) == 0 {
		t.Error("Ward blocked by the shared cast delay")
	}
	if got := attrCycle(p, sharedCastAttribute); got != 200 {
		t.Errorf("magic:next-cast-at = %d, want 200 (Ward does not stamp it)", got)
	}
}

func TestThrallPvPGate(t *testing.T) {
	a, _ := newTestArceuus(t)
	installThrallWiring(t)
	p, sess := newTestPlayer("pvp")
	wearBook(p)
	spell := spellFor("resurrect lesser ghost")
	giveRunes(p, spell)
	other, _ := newTestPlayer("opponent")
	other.GetCombat() // binds the player identity IsPlayer reads
	// Target is a player.
	p.GetCombat().Attack(&other.Mobile)
	castAt(a, p, 100, "resurrect lesser ghost")
	if !hasMessage(sess, thrallPvPMessage) {
		t.Errorf("PvP refusal (target) missing; messages %v", sess.messages)
	}
	if game.CurrentThrall(p) != nil || runesOf(p, spell) == 0 {
		t.Error("thrall cast paid through the PvP gate")
	}
	// Being attacked by a player.
	p.GetCombat().Reset()
	p.GetCombat().SetUnderAttack(&other.Mobile)
	castAt(a, p, 101, "resurrect lesser ghost")
	if countMessage(sess, thrallPvPMessage) != 2 {
		t.Errorf("PvP refusal (attacker) missing; messages %v", sess.messages)
	}
	// The gate runs before the cooldown: inside a running
	// thrall cooldown the PvP line still speaks (TS
	// handleSpell order).
	p.GetCombat().SetUnderAttack(nil)
	castAt(a, p, 102, "resurrect lesser ghost") // pays, cooldown to 119
	if game.CurrentThrall(p) == nil {
		t.Fatal("thrall not summoned once PvP cleared")
	}
	p.GetCombat().SetUnderAttack(&other.Mobile)
	castAt(a, p, 103, "resurrect lesser ghost")
	if countMessage(sess, thrallPvPMessage) != 3 {
		t.Errorf("PvP refusal inside the cooldown missing; messages %v", sess.messages)
	}
	// An NPC target is not PvP combat.
	p.GetCombat().SetUnderAttack(nil)
	npc := game.NewNPC(3036, game.Location{X: 3205, Y: 3200, Z: 0})
	npc.SetRegistered(true)
	p.GetCombat().Attack(&npc.Mobile)
	giveRunes(p, spell)
	castAt(a, p, 119, "resurrect lesser ghost")
	if countMessage(sess, thrallPvPMessage) != 3 {
		t.Error("PvP refusal sent for an NPC target")
	}
	if thrall := game.CurrentThrall(p); thrall == nil || thrall.ID != 10878 {
		t.Errorf("thrall = %v, want the 10878 ghost", thrall)
	}
}

func TestThrallBookAndPrayerGate(t *testing.T) {
	a, _ := newTestArceuus(t)
	installThrallWiring(t)
	p, sess := newTestPlayer("bookgate")
	spell := spellFor("resurrect greater ghost")
	giveRunes(p, spell)
	// No book worn.
	castAt(a, p, 100, "resurrect greater ghost")
	if !hasMessage(sess, thrallBookMessage) {
		t.Errorf("book refusal missing; messages %v", sess.messages)
	}
	// The book carried, not worn, does not count.
	give(p, bookOfTheDeadID, 1)
	castAt(a, p, 101, "resurrect greater ghost")
	if countMessage(sess, thrallBookMessage) != 2 {
		t.Errorf("book refusal for a carried book missing; messages %v", sess.messages)
	}
	if game.CurrentThrall(p) != nil || runesOf(p, spell) == 0 {
		t.Error("thrall cast paid without the worn book")
	}
	// Worn, but Prayer below the greater tier's 6.
	wearBook(p)
	setCurrent(p, game.SkillPrayer, 5)
	castAt(a, p, 102, "resurrect greater ghost")
	if countMessage(sess, thrallBookMessage) != 3 {
		t.Errorf("prayer refusal missing; messages %v", sess.messages)
	}
	// The lesser tier costs 2: the same 5 Prayer pays it,
	// and the summon deducts to 3.
	giveRunes(p, spellFor("resurrect lesser ghost"))
	castAt(a, p, 103, "resurrect lesser ghost")
	if thrall := game.CurrentThrall(p); thrall == nil || thrall.ID != 10878 {
		t.Fatalf("thrall = %v, want the 10878 ghost", thrall)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 3 {
		t.Errorf("Prayer = %d, want 3 (5-2)", got)
	}
	// The gate runs before the rune check: bookless and
	// runeless reads the book line, not the rune line.
	p2, sess2 := newTestPlayer("bookgate2")
	castAt(a, p2, 100, "resurrect lesser ghost")
	if !hasMessage(sess2, thrallBookMessage) || hasMessage(sess2, "You do not have enough") {
		t.Errorf("gate order wrong; messages %v", sess2.messages)
	}
}
