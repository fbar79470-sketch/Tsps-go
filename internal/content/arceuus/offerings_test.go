// Arceuus offerings tests: the transcribed tables and the
// offer behaviour (ArceuusOfferings.ts).
package arceuus

import (
	"testing"

	"osrs-go-server/internal/game"
)

// TestOfferingTablesRoundTrip pins every transcribed row
// against ArceuusOfferings.ts BONE_XP (:9-17) and ASH_XP
// (:28-31): id (ItemIdentifiers.ts) -> XP tenths.
func TestOfferingTablesRoundTrip(t *testing.T) {
	wantBones := map[int]int{
		526: 45, 2859: 45, 3183: 50, 530: 53, 532: 150, 3125: 150,
		28899: 210, 4812: 225, 3123: 250, 534: 300, 22780: 500,
		31726: 600, 536: 720, 6812: 720, 22783: 800, 4830: 840,
		11943: 850, 4832: 960, 31729: 1000, 22786: 1100, 6729: 1250,
		4834: 1400, 22124: 1500,
	}
	if len(boneXP) != len(wantBones) {
		t.Fatalf("boneXP = %d rows, want %d", len(boneXP), len(wantBones))
	}
	for id, tenths := range wantBones {
		if boneXP[id] != tenths {
			t.Errorf("boneXP[%d] = %d, want %d", id, boneXP[id], tenths)
		}
	}
	wantAshes := map[int]int{
		25766: 100, 25769: 250, 25772: 650, 25775: 850, 25778: 1100,
	}
	if len(ashXP) != len(wantAshes) {
		t.Fatalf("ashXP = %d rows, want %d", len(ashXP), len(wantAshes))
	}
	for id, tenths := range wantAshes {
		if ashXP[id] != tenths {
			t.Errorf("ashXP[%d] = %d, want %d", id, ashXP[id], tenths)
		}
	}
	// TWO_POINT_BONES (:20-22).
	for _, id := range []int{itemOurgBones, itemDagannothBones, itemHydraBones, itemSuperiorDragonBones} {
		if !twoPointBones[id] {
			t.Errorf("twoPointBones[%d] = false, want true", id)
		}
	}
	if len(twoPointBones) != 4 {
		t.Errorf("twoPointBones = %d rows, want 4", len(twoPointBones))
	}
}

func TestSinisterOfferingThreeItemCapAndXP(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("sinister")
	setCurrent(p, game.SkillPrayer, 10)
	for i := 0; i < 5; i++ {
		give(p, itemDragonBones, 1)
	}
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 100, "sinister offering")
	if got := p.Inventory().GetAmount(itemDragonBones); got != 2 {
		t.Errorf("dragon bones left = %d, want 2 (3 offered)", got)
	}
	// XP: 3 x 720 tenths x 3 = 6480 tenths = 648 XP.
	if got := p.Skills().Experience(game.SkillPrayer); got != 648 {
		t.Errorf("Prayer XP = %d, want 648", got)
	}
	// Dragon bones restore 1 each: 10 + 3.
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 13 {
		t.Errorf("Prayer = %d, want 13", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got != 180 {
		t.Errorf("Magic XP = %d, want 180", got)
	}
}

func TestOfferingPrayerRestoreCap(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("restorecap")
	setLevel(p, game.SkillPrayer, 70)
	setCurrent(p, game.SkillPrayer, 69)
	give(p, itemOurgBones, 1) // two-point bone
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 100, "sinister offering")
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 70 {
		t.Errorf("Prayer = %d, want 70 (capped at max)", got)
	}
	// At full Prayer nothing restores.
	give(p, itemOurgBones, 1)
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 109, "sinister offering")
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 70 {
		t.Errorf("Prayer = %d, want 70 (already full)", got)
	}
}

func TestSinisterSuperiorExclusion(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("superior")
	setLevel(p, game.SkillPrayer, 60) // below 70
	setCurrent(p, game.SkillPrayer, 10)
	give(p, itemSuperiorDragonBones, 1)
	give(p, itemBones, 1)
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 100, "sinister offering")
	// The superior bones are excluded; the plain bones offer.
	if got := p.Inventory().GetAmount(itemSuperiorDragonBones); got != 1 {
		t.Errorf("superior dragon bones = %d, want 1 (excluded below 70 Prayer)", got)
	}
	if got := p.Inventory().GetAmount(itemBones); got != 0 {
		t.Errorf("bones = %d, want 0 (offered)", got)
	}
	// XP: 45 x 3 = 135 tenths = 13 XP (TS 13.5, truncated).
	if got := p.Skills().Experience(game.SkillPrayer); got != 13 {
		t.Errorf("Prayer XP = %d, want 13", got)
	}
	// At 70 Prayer the superior bones offer for 2 points.
	setLevel(p, game.SkillPrayer, 70)
	setCurrent(p, game.SkillPrayer, 10)
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 109, "sinister offering")
	if got := p.Inventory().GetAmount(itemSuperiorDragonBones); got != 0 {
		t.Errorf("superior dragon bones = %d, want 0 (offered at 70 Prayer)", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 12 {
		t.Errorf("Prayer = %d, want 12 (two-point bone)", got)
	}
}

func TestDemonicOfferingAshes(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("demonic")
	setCurrent(p, game.SkillPrayer, 10)
	// Bones do not satisfy Demonic Offering (it offers ashes).
	give(p, itemDragonBones, 1)
	giveRunes(p, spellFor("demonic offering"))
	castAt(a, p, 100, "demonic offering")
	if !hasMessage(sess, noRemainsMessage) {
		t.Errorf("remains refusal missing for bones-only Demonic; messages %v", sess.messages)
	}
	give(p, itemInfernalAshes, 1)
	give(p, itemFiendishAshes, 1)
	castAt(a, p, 101, "demonic offering")
	if got := p.Inventory().GetAmount(itemInfernalAshes); got != 0 {
		t.Errorf("infernal ashes = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(itemDragonBones); got != 1 {
		t.Errorf("dragon bones = %d, want 1 (untouched)", got)
	}
	// XP: (1100 + 100) x 3 = 3600 tenths = 360 XP; restore 2+1.
	if got := p.Skills().Experience(game.SkillPrayer); got != 360 {
		t.Errorf("Prayer XP = %d, want 360", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 13 {
		t.Errorf("Prayer = %d, want 13", got)
	}
}

func TestOfferingSharedCooldown(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("offeringcd")
	give(p, itemInfernalAshes, 2)
	give(p, itemDragonBones, 1)
	giveRunes(p, spellFor("demonic offering"))
	castAt(a, p, 100, "demonic offering")
	// Sinister shares the 9-tick offering cooldown.
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 105, "sinister offering")
	if got := p.Inventory().GetAmount(itemDragonBones); got != 1 {
		t.Error("sinister offered inside the shared cooldown")
	}
	castAt(a, p, 109, "sinister offering")
	if got := p.Inventory().GetAmount(itemDragonBones); got != 0 {
		t.Error("sinister did not offer after the shared cooldown")
	}
}

func TestOfferingFirstThreeEntries(t *testing.T) {
	// TS offers the first three valid inventory ENTRIES the
	// table prices, in inventory order: non-matching items
	// are skipped, the fourth match stays.
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("entries")
	give(p, itemBones, 1)
	give(p, 995, 10) // coins: not priced
	give(p, itemDragonBones, 1)
	give(p, itemBones, 1)
	give(p, itemDragonBones, 1) // the fourth match: stays
	giveRunes(p, spellFor("sinister offering"))
	castAt(a, p, 100, "sinister offering")
	if got := p.Inventory().GetAmount(itemDragonBones); got != 1 {
		t.Errorf("dragon bones = %d, want 1 (the fourth match stays)", got)
	}
	if got := p.Inventory().GetAmount(itemBones); got != 0 {
		t.Errorf("bones = %d, want 0 (both offered)", got)
	}
	if got := p.Inventory().GetAmount(995); got != 10 {
		t.Errorf("coins = %d, want 10 (untouched)", got)
	}
	// XP: (45 + 720 + 45) x 3 = 2430 tenths = 243 XP.
	if got := p.Skills().Experience(game.SkillPrayer); got != 243 {
		t.Errorf("Prayer XP = %d, want 243", got)
	}
}
