package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

func TestTwistedBowPercents189(t *testing.T) {
	// Scale 0: damage 250-0.14-196=53.86 -> 53; accuracy
	// 140-0.1-100=39.9 -> 39.
	if got := twistedDamagePercent189(0); got != 53 {
		t.Fatalf("damage%%(0) = %d, want 53", got)
	}
	if got := twistedAccuracyPercent189(0); got != 39 {
		t.Fatalf("accuracy%%(0) = %d, want 39", got)
	}
	// Scale 250 (the cap): 250+7.36-42.25=215.11 -> 215;
	// accuracy 140+7.4-6.25=141.15 -> clamped 140.
	if got := twistedDamagePercent189(250); got != 215 {
		t.Fatalf("damage%%(250) = %d, want 215", got)
	}
	if got := twistedAccuracyPercent189(250); got != 140 {
		t.Fatalf("accuracy%%(250) = %d, want 140", got)
	}
	if got := applyPercent189(100, 53); got != 53 {
		t.Fatalf("applyPercent = %d, want 53", got)
	}
}

func TestVoidSet189(t *testing.T) {
	p, _ := testPlayer()
	if voidSet189(p, "melee") != "" {
		t.Fatal("bare player in a void set")
	}
	wear(p, game.HeadSlot, 11665)
	wear(p, game.HandsSlot, 8842)
	wear(p, game.BodySlot, 8839)
	wear(p, game.LegSlot, 8840)
	if got := voidSet189(p, "melee"); got != "normal" {
		t.Fatalf("void set = %q, want normal", got)
	}
	if voidSet189(p, "ranged") != "" {
		t.Fatal("melee helm counted as ranged set")
	}
	wear(p, game.BodySlot, 13072)
	if got := voidSet189(p, "melee"); got != "normal" {
		t.Fatalf("half-elite = %q, want normal", got)
	}
	wear(p, game.LegSlot, 13073)
	if got := voidSet189(p, "melee"); got != "elite" {
		t.Fatalf("elite set = %q, want elite", got)
	}
	if line := voidEffectLine189("magic", "elite"); line != "Elite void (magic): +45% accuracy, +5% magic damage" {
		t.Fatalf("effect line = %q", line)
	}
}

func TestBurns189(t *testing.T) {
	attacker := game.NewNPC(1, game.Location{X: 3200, Y: 3200})
	attacker.SetRegistered(true)
	target := game.NewNPC(2, game.Location{X: 3201, Y: 3200})
	target.SetRegistered(true)
	target.SetHitpoints(100)
	event := &BurnEvent{Attacker: &attacker.Mobile, Target: &target.Mobile, Severity: "normal", Damage: 10}
	applyBurn189(event)
	if !event.Applied {
		t.Fatal("burn not applied")
	}
	remaining := &BurnEvent{Target: &target.Mobile}
	remainingBurn189(remaining)
	if remaining.Stacks != 1 || remaining.Remaining < 1 {
		t.Fatalf("remaining = %+v, want 1 stack", remaining)
	}
	// Map form answers in place.
	mapped := map[string]any{"target": target}
	remainingBurn189(mapped)
	if mapped["stacks"] != 1 {
		t.Fatalf("map stacks = %v, want 1", mapped["stacks"])
	}
	clearBurn189(&target.Mobile)
	remaining = &BurnEvent{Target: &target.Mobile}
	remainingBurn189(remaining)
	if remaining.Stacks != 0 {
		t.Fatalf("stacks after clear = %d, want 0", remaining.Stacks)
	}
}

func TestSlayersStaffCharges189(t *testing.T) {
	staff := game.NewItem(slayersStaffEnchanted, 1)
	if got := staffCharges189(staff, slayersStaffChargesKey, slayersStaffCapacity); got != 2500 {
		t.Fatalf("fresh charges = %d, want 2500", got)
	}
	setStaffCharges189(&staff, slayersStaffChargesKey, slayersStaffCapacity, 2499)
	if got := staffCharges189(staff, slayersStaffChargesKey, slayersStaffCapacity); got != 2499 {
		t.Fatalf("charges = %d, want 2499", got)
	}
	setStaffCharges189(&staff, slayersStaffChargesKey, slayersStaffCapacity, 2500)
	if _, ok := staff.GetMetaValue(slayersStaffChargesKey); ok {
		t.Fatal("full staff kept a meta count")
	}
}

func TestIbansStaffSlot189(t *testing.T) {
	p, _ := testPlayer()
	if ibansStaffSlot189(p) != -1 {
		t.Fatal("staff found in empty inventory")
	}
	p.Inventory().SetItem(0, game.NewItem(12658, 1)) // upgraded, full
	ordinary := game.NewItem(1409, 1)
	setStaffCharges189(&ordinary, ibansStaffChargesKey, 120, 5)
	p.Inventory().SetItem(1, ordinary)
	if slot := ibansStaffSlot189(p); slot != 1 {
		t.Fatalf("rechargeable slot = %d, want ordinary at 1", slot)
	}
	if ibansRechargeCost189(1409) != 100000 || ibansRechargeCost189(12658) != 250000 {
		t.Fatal("recharge costs wrong")
	}
}

func TestBlightedSackCost189(t *testing.T) {
	p, _ := testPlayer()
	p.SetLocation(game.Location{X: 3200, Y: 3600}) // Wilderness strip
	if !allowsBlighted189(p) {
		t.Fatal("wilderness tile does not allow blighted items")
	}
	p.SetLocation(game.Location{X: 3200, Y: 3200})
	if allowsBlighted189(p) {
		t.Fatal("Lumbridge allows blighted items")
	}
}

func TestSurgeWaitText189(t *testing.T) {
	cases := map[int]string{1: "6 seconds", 4: "24 seconds", 5: "1 minute", 44: "4 minutes", 45: "5 minutes", 50: "5 minutes"}
	for value, want := range cases {
		if got := surgeWaitText189(value); got != want {
			t.Fatalf("waitText(%d) = %q, want %q", value, got, want)
		}
	}
	if surgeTimerValue189(500) != 50 || surgeTimerValue189(491) != 50 || surgeTimerValue189(490) != 49 {
		t.Fatal("timer value steps wrong")
	}
}

func TestCureVenom189(t *testing.T) {
	p, _ := testPlayer()
	p.SetVenomed(true)
	p.SetPoisonDamage(12)
	p.SetLastVenomDamage(10)
	cure189(p)
	if p.IsVenomed() {
		t.Fatal("still venomed after cure")
	}
	if got := p.PoisonDamage(); got != 46 {
		t.Fatalf("poison severity = %d, want 46 (10*5-4)", got)
	}
	p.SetPoisonDamage(6)
	cure189(p)
	if p.PoisonDamage() != 0 {
		t.Fatal("poison not cured")
	}
}

func TestCamuletCharges189(t *testing.T) {
	p, _ := testPlayer()
	if camuletCharges189(p) != 4 {
		t.Fatal("default charges not 4")
	}
	p.SetAttribute(camuletChargesAttr189, 0)
	if camuletCharges189(p) != 0 {
		t.Fatal("spent charges not 0")
	}
	p.SetAttribute(camuletUnlimitedAttr189, 1)
	if !camuletUnlimited189(p) {
		t.Fatal("unlimited attribute not read")
	}
}

func TestBottomlessMilk189(t *testing.T) {
	bucket := game.NewItem(bottomlessEmptyID189, 1)
	bottomlessSet189(&bucket, 3, 1927)
	if bucket.ID() != bottomlessFilledID189 {
		t.Fatal("filled bucket kept empty id")
	}
	uses, milkType := bottomlessContentsOf189(bucket)
	if uses != 3 || milkType != 1927 {
		t.Fatalf("contents = %d/%d, want 3/1927", uses, milkType)
	}
	bottomlessSet189(&bucket, 0, 1927)
	if bucket.ID() != bottomlessEmptyID189 {
		t.Fatal("emptied bucket kept filled id")
	}
	if plural189(1, "use") != "1 use" || plural189(10000, "use") != "10,000 uses" {
		t.Fatal("plural formatting wrong")
	}
}

func TestPendantCharges189(t *testing.T) {
	pendant := game.NewItem(pendantInertID189, 1)
	if pendantCharges189(pendant) != 0 {
		t.Fatal("inert pendant has charges")
	}
	pendantSetCharges189(&pendant, 5)
	if pendant.ID() != pendantChargedID189 || pendantCharges189(pendant) != 5 {
		t.Fatal("charged pendant wrong")
	}
	pendantSetCharges189(&pendant, 0)
	if pendant.ID() != pendantInertID189 {
		t.Fatal("spent pendant not inert")
	}
	if len(pendantDestinations189) != 6 {
		t.Fatal("destination count wrong")
	}
}

func TestMaxGearSets189(t *testing.T) {
	for style, set := range maxGearSets189 {
		if len(set) < 9 {
			t.Fatalf("%s set has %d pieces", style, len(set))
		}
	}
	if maxGearVoidHelms189["range"] != 11664 {
		t.Fatal("void ranger helm wrong")
	}
}

func TestBrutusOutfit189(t *testing.T) {
	p, _ := testPlayer()
	if wearsLegendOutfit189(p) {
		t.Fatal("bare player wears the outfit")
	}
}

func TestSilkSell189(t *testing.T) {
	p, _ := testPlayer()
	p.Inventory().SetItem(0, game.NewItem(950, 3))
	p.Inventory().SetItem(1, game.NewItem(951, 2))
	if sold := silkSell189(p, 60); sold != 3 {
		t.Fatalf("sold = %d, want 3", sold)
	}
	if p.Inventory().GetAmount(995) != 180 {
		t.Fatalf("coins = %d, want 180", p.Inventory().GetAmount(995))
	}
	if p.Inventory().GetAmount(951) != 2 {
		t.Fatal("noted silk was bought")
	}
}

func TestMushtreeDiscovery189(t *testing.T) {
	p, _ := testPlayer()
	if mushtreeAt189(game.Location{X: 3764, Y: 3880, Z: 1}) != 0 {
		t.Fatal("House on the Hill not found at its tree")
	}
	if mushtreeDiscovered189(p, 0) {
		t.Fatal("undiscovered tree reported discovered")
	}
	p.SetAttribute(mushtreeFoundAttr189, 1)
	if !mushtreeDiscovered189(p, 0) || mushtreeDiscovered189(p, 1) {
		t.Fatal("discovery bitmask wrong")
	}
}

func TestDepositQuantity189(t *testing.T) {
	p, _ := testPlayer()
	if depositQuantity189(p) != 1 {
		t.Fatal("default quantity not 1")
	}
	depositSetQuantity189(p, 5)
	if depositQuantity189(p) != 5 {
		t.Fatalf("quantity = %d, want 5", depositQuantity189(p))
	}
	depositSetQuantity189(p, 7)
	if depositQuantity189(p) != 7 {
		t.Fatalf("custom quantity = %d, want 7", depositQuantity189(p))
	}
}

func TestApothecaryAffordable189(t *testing.T) {
	p, _ := testPlayer()
	p.Inventory().SetItem(0, game.NewItem(223, 2))
	p.Inventory().SetItem(1, game.NewItem(225, 1))
	p.Inventory().SetItem(2, game.NewItem(995, 100))
	if got := apothecaryAffordable189(p, apothecaryPotions189[0]); got != 1 {
		t.Fatalf("strength affordable = %d, want 1", got)
	}
	if got := apothecaryAffordable189(p, apothecaryPotions189[1]); got != 0 {
		t.Fatalf("energy affordable = %d, want 0", got)
	}
}

func TestWineNoteTyped189(t *testing.T) {
	// Gap fix: the reward handler answers the typed event.
	p, _ := testPlayer()
	event := &listeners.GroundItemsRewardEvent{Player: p}
	noteWine188(event) // no ground item: no-op, no panic
	if event.Noted {
		t.Fatal("noted set without a wine spawn")
	}
	grab := &listeners.TelekineticGrabCastEvent{Player: p}
	grabWine188(grab) // no ground item: no-op, no panic
}

func TestWorldNPCsFallback189(t *testing.T) {
	p, _ := testPlayer()
	if got := worldNPCs189(nil, p); len(got) != 0 {
		t.Fatalf("fallback = %v, want empty", got)
	}
	var _ = plugins.Plugin{}
}
