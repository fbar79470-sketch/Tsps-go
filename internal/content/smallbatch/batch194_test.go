package smallbatch

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

func TestDisplayName194(t *testing.T) {
	p, _ := testPlayer()
	p.Username = "tester194"
	if problem := changeDisplayName194(p, "New Name", 1000); problem != "" {
		t.Fatalf("change refused: %s", problem)
	}
	if p.GetDisplayName() != "New Name" {
		t.Fatalf("display name = %q", p.GetDisplayName())
	}
	if problem := changeDisplayName194(p, "Other", 2000); problem == "" {
		t.Fatal("cooldown not enforced")
	}
	if problem := displayNameProblem194(p, "Mod Tyler", 999999999999); problem == "" {
		t.Fatal("mod name accepted")
	}
	if problem := displayNameProblem194(p, "ThirteenChars", 999999999999); problem == "" {
		t.Fatal("long name accepted")
	}
	if cleanDisplayName194("a__b  c") != "a b c" {
		t.Fatal("clean wrong")
	}
}

func TestBonds194(t *testing.T) {
	p, _ := testPlayer()
	p.Inventory().Adds(untradeableBond194, 2)
	now := time.Now().UnixMilli()
	total, ok := redeemBonds194(p, 2, 29, now)
	if !ok || total != 29 {
		t.Fatalf("redeem = %d/%v", total, ok)
	}
	if bondTotal194(p) != 0 {
		t.Fatalf("bonds left = %d", bondTotal194(p))
	}
	if _, ok := redeemBonds194(p, 1, 14, now); ok {
		t.Fatal("redeem without bonds accepted")
	}
	if len(bondRedeemPackages194) != 4 {
		t.Fatal("packages wrong")
	}
}

func TestIronmanMode194(t *testing.T) {
	p, _ := testPlayer()
	if ironmanMode194(p) != "none" {
		t.Fatal("default mode not none")
	}
	setIronmanMode194(p, "hardcore")
	if ironmanMode194(p) != "hardcore" {
		t.Fatal("mode not set")
	}
	req := map[string]any{"player": p, "mode": "none"}
	// The answerer body: mode reads back through the attribute.
	req["mode"] = ironmanMode194(p)
	if req["mode"] != "hardcore" {
		t.Fatal("asker answer wrong")
	}
	setIronmanMode194(p, "bogus")
	if ironmanMode194(p) != "none" {
		t.Fatal("bogus mode accepted")
	}
}

func TestMakeoverColour194(t *testing.T) {
	p, _ := testPlayer()
	// Skin row skips locked Halloween colours 8-11.
	p.Appearance().SetLook(12, 7)
	if got := cycleColour194(p, 4, 1); got != 12 {
		t.Fatalf("skin cycle = %d, want 12", got)
	}
	p.SetAttribute(halloweenSkinsAttr194, true)
	p.Appearance().SetLook(12, 7)
	if got := cycleColour194(p, 4, 1); got != 8 {
		t.Fatalf("unlocked skin cycle = %d, want 8", got)
	}
}

func TestCreatureCreation194(t *testing.T) {
	if len(altars194) != 6 {
		t.Fatal("altars wrong")
	}
	altar := altarAt194(game.Location{X: 3012, Y: 4380, Z: 0})
	if altar == nil || altar.creature != "Swordchick" {
		t.Fatalf("altar = %+v", altar)
	}
	p, _ := testPlayer()
	if altarPrimed194(p, altar) {
		t.Fatal("primed without ingredients")
	}
	p.SetAttribute("creature-creation:swordchick", 371)
	p.SetAttribute("creature-creation:swordchick-second", 2138)
	if !altarPrimed194(p, altar) {
		t.Fatal("not primed with both ingredients")
	}
}

func TestGorillaAndBoulder194(t *testing.T) {
	if gorillaMissesPerSwitch194(7144) != 3 || gorillaMissesPerSwitch194(7150) != 4 {
		t.Fatal("misses per switch wrong")
	}
	if boulderDamage194(99) != 33 || boulderDamage194(2) != 0 {
		t.Fatal("boulder damage wrong")
	}
}

func TestIntelligence194(t *testing.T) {
	// Half-hour boundary: meeting active for five minutes.
	at := time.Unix(30*60*10+60, 0)
	if active, _ := meetingStatus194(at); !active {
		t.Fatal("meeting should be active")
	}
	at = time.Unix(30*60*10+10*60, 0)
	if active, minutes := meetingStatus194(at); active || minutes != 20 {
		t.Fatalf("status = %v/%d", active, minutes)
	}
}

func TestStealing194(t *testing.T) {
	if len(stealingHouses194) != 6 || len(artefactIDs194) != 5 {
		t.Fatal("houses/artefacts wrong")
	}
	if stealingReward194(0) != 500 || stealingReward194(0.999) > 1000 {
		t.Fatal("reward range wrong")
	}
}

func TestCanoes194(t *testing.T) {
	p, _ := testPlayer()
	p.SetLocation(game.Location{X: 3241, Y: 3235, Z: 0})
	station := canoeStationNear194(p)
	if station == nil || station.name != "Lumbridge" {
		t.Fatalf("station = %+v", station)
	}
	if got := canoeDestinations194(station, 1); len(got) != 1 {
		t.Fatalf("log reach = %d", len(got))
	}
	if got := canoeDestinations194(station, 5); len(got) != 5 {
		t.Fatalf("waka reach = %d", len(got))
	}
	if attrBool194(p, canoeStoredAxeAttr194) {
		t.Fatal("axe stored by default")
	}
	p.SetAttribute(canoeStoredAxeAttr194, true)
	if !attrBool194(p, canoeStoredAxeAttr194) {
		t.Fatal("stored axe not recorded")
	}
}

func TestFerries194(t *testing.T) {
	if len(ferryRoutes194) < 60 {
		t.Fatalf("routes = %d", len(ferryRoutes194))
	}
	p, _ := testPlayer()
	if ferryTravel194(p, "no-such-route") {
		t.Fatal("unknown route claimed")
	}
	// No task manager in tests: lands immediately.
	if !ferryTravel194(p, "sea-slug-island") {
		t.Fatal("known route refused")
	}
	if p.Location() != (game.Location{X: 2800, Y: 3320, Z: 0}) {
		t.Fatalf("landed at %v", p.Location())
	}
	type typed struct {
		Player  *game.Player
		Route   string
		Handled bool
	}
	request := &typed{Player: p, Route: "entrana-back"}
	ferryTyped194(request)
	if !request.Handled {
		t.Fatal("typed payload not claimed")
	}
}

func TestCrystal194(t *testing.T) {
	p, _ := testPlayer()
	if singCanMake194(p, singRecipes194[0]) {
		t.Fatal("sing without materials/levels")
	}
	wear(p, game.HeadSlot, 23971)
	wear(p, game.BodySlot, 23975)
	wear(p, game.LegSlot, 23979)
	accuracy, damage, pieces := crystalBonus194(p)
	if pieces != 3 || accuracy < 0.34 || damage < 0.17 {
		t.Fatalf("bonus = %v/%v/%d", accuracy, damage, pieces)
	}
	item := game.NewItem(23971, 1)
	if crystalCharges194(item) != crystalArmourStart194 {
		t.Fatal("start charges wrong")
	}
	setMetaInt188(&item, crystalArmourMeta194, 99999)
	if crystalCharges194(item) != crystalArmourMax194 {
		t.Fatal("charges not clamped")
	}
}

func TestKeyChestsAndQuiverScythe194(t *testing.T) {
	if len(keyChests194) != 8 {
		t.Fatal("chests wrong")
	}
	if keyChestLoot194(keyChests194[0], 0) != 1000 {
		t.Fatal("loot floor wrong")
	}
	p, _ := testPlayer()
	setDizanaAmmo194(p, 892, 100)
	if id, amount := dizanaAmmo194(p); id != 892 || amount != 100 {
		t.Fatalf("quiver ammo = %d/%d", id, amount)
	}
	if scytheHits194(1) != 1 || scytheHits194(5) != 3 {
		t.Fatal("scythe hits wrong")
	}
	if !isRat194("Scurrius") || isRat194("Mouse") {
		t.Fatal("rat names wrong")
	}
}
