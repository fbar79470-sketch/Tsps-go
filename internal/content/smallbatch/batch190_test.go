package smallbatch

import (
	"testing"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func pinRand190(t *testing.T, value float64) {
	t.Helper()
	old := randFloat190
	randFloat190 = func() float64 { return value }
	t.Cleanup(func() { randFloat190 = old })
}

func TestBatch190StallRowAndRecurveRestore(t *testing.T) {
	p, _ := testPlayer()
	stallByAnimation190[4242] = stallRow190{kind: "full", ticks: 3, hasTicks: true}
	t.Cleanup(func() { delete(stallByAnimation190, 4242) })
	event := &game.AnimationStallEvent{Player: p, AnimationID: 4242, Kind: "partial", Ticks: 1, HoldsHits: true}
	applyStall190(event)
	if event.Kind != "full" || event.Ticks != 3 {
		t.Fatalf("stall row not applied: %+v", event)
	}
	setHP(p, 99, 50)
	recurveRestore190(p, game.SkillHitpoints, 5, 99)
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got != 55 {
		t.Fatalf("recurve restore hp = %d, want 55", got)
	}
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 120)
	recurveRestore190(p, game.SkillHitpoints, 5, 99)
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got != 120 {
		t.Fatalf("above-cap lowered to %d", got)
	}
}

func TestBatch190EclipseFrostSets(t *testing.T) {
	p, _ := testPlayer()
	wear(p, game.WeaponSlot, 29000)
	wear(p, game.HeadSlot, 29010)
	wear(p, game.BodySlot, 29004)
	if eclipseFullSet190(p) {
		t.Fatal("partial eclipse set read full")
	}
	wear(p, game.LegSlot, 29007)
	if !eclipseFullSet190(p) {
		t.Fatal("full eclipse set not read")
	}
	wear(p, game.HeadSlot, 29019)
	wear(p, game.BodySlot, 29013)
	wear(p, game.LegSlot, 29016)
	wear(p, game.WeaponSlot, 28988)
	if !frostWearsSet190(p) {
		t.Fatal("blue moon set not read")
	}
}

func TestBatch190VsHelmCostPhases(t *testing.T) {
	p, _ := testPlayer()
	p.SetAttribute(vsHelmFreeAttr190, 1000000)
	check := map[string]any{"player": p, "phase": "check"}
	vsHelmCost190(check)
	if check["cost"] != 0 || !vsHelmStored190(p) {
		t.Fatalf("check cost = %v stored=%v", check["cost"], vsHelmStored190(p))
	}
	drain := map[string]any{"player": p, "phase": "drain"}
	vsHelmCost190(drain)
	if drain["cost"] != 0 || vsHelmStored190(p) {
		t.Fatalf("drain cost = %v stored=%v", drain["cost"], vsHelmStored190(p))
	}
}

func TestBatch190DrygoreChanceAndKingsSkills(t *testing.T) {
	single := drygoreHitChance190(100, 100, 1)
	double := drygoreHitChance190(100, 100, 2)
	if !(double > single && single > 0 && double < 1) {
		t.Fatalf("drygore chances single=%f double=%f", single, double)
	}
	if drygoreHitChance190(0, 0, 1) != 0 || drygoreHitChance190(10, 0, 1) <= 0.9 {
		t.Fatalf("drygore edge chances %f %f",
			drygoreHitChance190(0, 0, 1), drygoreHitChance190(10, 0, 1))
	}
	p, _ := testPlayer()
	skills := kingsIceSkills190(p)
	for _, skill := range skills {
		if skill == game.SkillRanged {
			t.Fatalf("ice skills kept ranged: %v", skills)
		}
	}
}

func TestBatch190SufferingAndSalamander(t *testing.T) {
	item := game.NewItem(20655, 1)
	sufferingSetCharges190(&item, 1234)
	if sufferingCharges190(item) != 1234 {
		t.Fatalf("suffering charges = %d", sufferingCharges190(item))
	}
	legacy := game.NewItem(20655, 1)
	setMetaInt188(&legacy, sufferingLegacyMeta190, 40)
	if sufferingCharges190(legacy) != 40 {
		t.Fatalf("legacy suffering charges = %d", sufferingCharges190(legacy))
	}
	if got := salamanderBlazeMax190(99, 92); got != 24 {
		t.Fatalf("blaze max = %d, want 24", got)
	}
	p, _ := testPlayer()
	wear(p, game.WeaponSlot, 10148)
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(10145, 2))
	if !salamanderDecrement190(p, p.Location(), 1) ||
		p.Equipment().ItemAt(game.AmmunitionSlot).Amount() != 1 {
		t.Fatal("tar not decremented")
	}
}

func TestBatch190SerpentineEnduranceBloodFury(t *testing.T) {
	helm := game.NewItem(12931, 1)
	setMetaInt188(&helm, serpentineMeta190, 99999)
	if serpentineCharges190(helm) != serpentineMax190 {
		t.Fatalf("serpentine clamp = %d", serpentineCharges190(helm))
	}
	p, _ := testPlayer()
	ring := game.NewItem(24736, 1)
	setMetaInt188(&ring, enduranceMeta190, 600)
	p.Equipment().Set(game.RingSlot, ring)
	if got := enduranceDrain190(p, 100); got != 85 {
		t.Fatalf("endurance drain = %v, want 85", got)
	}
	req := &consumables.PotionsStaminaEffectRequest{
		Player: p, Energy: 10, DurationMs: 1000, Charges: 2, RingDoubles: true,
	}
	enduranceDouble190(req)
	if req.Energy != 20 || req.DurationMs != 2000 {
		t.Fatalf("stamina not doubled: %+v", req)
	}
	if got := enduranceCharges190(p.Equipment().ItemAt(game.RingSlot)); got != 598 {
		t.Fatalf("endurance charges after double = %d, want 598", got)
	}
	amulet := game.NewItem(bloodFuryID190, 1)
	if bloodFuryCharges190(amulet) != bloodFuryPerShard {
		t.Fatalf("blood fury default = %d", bloodFuryCharges190(amulet))
	}
	bloodFurySet190(&amulet, 0)
	if amulet.ID() != amuletOfFuryID190 {
		t.Fatalf("blood fury revert id = %d", amulet.ID())
	}
}

func TestBatch190EggSac(t *testing.T) {
	p, fs := testPlayer()
	p.Inventory().SetItem(0, game.NewItem(eggSacFullID190, 1))
	eggSacCut190(p, 0) // no knife, no bank answerer
	if !fs.has("knife") {
		t.Fatalf("cut without knife messages = %v", fs.messages)
	}
	open := game.NewItem(eggSacOpenID190, 1)
	setMetaInt188(&open, eggSacMeta190, 5)
	p.Inventory().SetItem(0, open)
	if !eggSacRemove190(&plugins.PluginItemActionEvent{Player: p, Slot: 0}) {
		t.Fatal("remove-eggs refused")
	}
	if p.Inventory().GetAmount(redSpidersEgg190) != 5 {
		t.Fatalf("eggs given = %d, want 5", p.Inventory().GetAmount(redSpidersEgg190))
	}
}

func TestBatch190WorldHelpers(t *testing.T) {
	if druidMagicDelay190(0) != 2 || druidMagicDelay190(5) != 4 {
		t.Fatalf("druid delays %d %d", druidMagicDelay190(0), druidMagicDelay190(5))
	}
	if wyvernChoice190(true, 1, 0.1) != wyvernMelee190 ||
		wyvernChoice190(true, 1, 0.6) != wyvernIceball190 ||
		wyvernChoice190(true, 1, 0.9) != wyvernBreath190 ||
		wyvernChoice190(false, 6, 0.1) != wyvernIceball190 ||
		wyvernChoice190(false, 5, 0.9) != wyvernBreath190 {
		t.Fatal("wyvern choice bands wrong")
	}
	p, _ := testPlayer()
	if wyvernBreathMax190(p) != 50 {
		t.Fatalf("breath max unprotected = %d", wyvernBreathMax190(p))
	}
	p.SetItemDefinitions(fakeDefs{names: map[int]string{5: "Ancient wyvern shield"}})
	wear(p, game.ShieldSlot, 5)
	if wyvernBreathMax190(p) != 10 {
		t.Fatalf("breath max shielded = %d", wyvernBreathMax190(p))
	}
	if shiloFare190(0) != 10 || shiloFare190(1000) != 50 || shiloFare190(100000) != 200 {
		t.Fatal("shilo fare clamp wrong")
	}
}

func TestBatch190VyvinReniteeHitSounds(t *testing.T) {
	p, fs := testPlayer()
	vyvinAddScore190(p, 100, true)
	if vyvinRankIndex190(vyvinScoreOf190(p)) != 0 || !fs.has("Novice") {
		t.Fatalf("vyvin promotion score=%d messages=%v", vyvinScoreOf190(p), fs.messages)
	}
	vyvinAddScore190(p, 5000, false)
	if vyvinScoreOf190(p) != vyvinMaxScore190 {
		t.Fatalf("vyvin cap = %d", vyvinScoreOf190(p))
	}
	if reniteeCostOf190("Money") != 500000 || reniteeCostOf190("Dragon") != 5000 {
		t.Fatal("renitee costs wrong")
	}
	p.Inventory().Adds(coinsID189, 5000)
	if !reniteeChange190(p, "Dragon") ||
		p.GetAttribute(reniteeCrest190) != "Dragon" ||
		p.Inventory().GetAmount(coinsID189) != 0 {
		t.Fatal("renitee change failed")
	}
	pinRand190(t, 0)
	if hitSoundsType190(p) != 0 || hitSoundsVoice190(p) != 518 {
		t.Fatalf("hit sounds type/voice = %d/%d", hitSoundsType190(p), hitSoundsVoice190(p))
	}
	p.SetAttribute(hitSoundsAttr190, 1)
	if hitSoundsVoice190(p) != 509 {
		t.Fatalf("type B voice = %d", hitSoundsVoice190(p))
	}
}

func TestBatch190GapEventShapes(t *testing.T) {
	// Keris reads the captured weapon, PvpStatistics carries
	// the NPC killer: shapes compile and carry values.
	death := &plugins.NpcDeathEvent{LastDamagerWeaponID: 12345}
	if death.LastDamagerWeaponID != 12345 {
		t.Fatal("weapon id not carried")
	}
	dying := &game.PlayerDyingEvent{}
	if dying.KillerNPC != nil {
		t.Fatal("killer npc default not nil")
	}
}
