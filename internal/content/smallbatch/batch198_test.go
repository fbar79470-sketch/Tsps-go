package smallbatch

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

func TestSaveHistoryAndMinecarts198(t *testing.T) {
	if id, _, ok := parseSaveTarget198("#12"); !ok || id != 12 {
		t.Fatal("id target wrong")
	}
	if _, age, ok := parseSaveTarget198("2h"); !ok || age != 7200000 {
		t.Fatal("age target wrong")
	}
	if _, _, ok := parseSaveTarget198("soon"); ok {
		t.Fatal("bad target accepted")
	}
	if len(keldaRoutes198) != 4 || len(lovakStations198) != 12 {
		t.Fatal("minecart tables wrong")
	}
	p, _ := testPlayer()
	give194(p, 995, 1000)
	if !keldaBuy198(p, keldaRoutes198[0]) || coins194(p) != 850 {
		t.Fatal("ticket purchase wrong")
	}
	if held194(p, keldaRoutes198[0].fallbackID) != 1 {
		t.Fatal("ticket not given")
	}
}

func TestMiscellaniaGapFix198(t *testing.T) {
	pay, points := miscDailyPay198(750000, 75000, 100)
	if pay != 75000 || points != 900 {
		t.Fatalf("daily pay = %d/%d", pay, points)
	}
	if miscYield198(10, 98, 2048) != 980 {
		t.Fatal("coal yield wrong")
	}
	cofferMax, dailyMax, workers := miscCaps198(true)
	if cofferMax != 7500000 || dailyMax != 75000 || workers != 15 {
		t.Fatal("royal caps wrong")
	}
	p, _ := testPlayer()
	p.SetAttribute(miscWorkersAttr198, map[string]any{"mine": 10})
	p.SetAttribute(miscPointsAttr198, 2048)
	if !miscCollect198(nil, p) {
		t.Fatal("collect failed")
	}
	if p.Bank(0) == nil || p.Bank(0).GetAmount(453) != 980 {
		t.Fatalf("coal collected = %d", p.Bank(0).GetAmount(453))
	}
	if attrInt194(p, miscPointsAttr198) != 0 {
		t.Fatal("points not spent")
	}
}

func TestTutorsAndBooks198(t *testing.T) {
	p, _ := testPlayer()
	now := time.Unix(1_700_000_000, 0)
	gift := tutorGifts198()[2] // ranged, claim
	if !tutorClaim198(p, gift, now) || held194(p, 9706) != 25 {
		t.Fatal("ranged claim wrong")
	}
	// Shared cooldown blocks the magic claim.
	magic := tutorGifts198()[3]
	if !tutorClaim198(p, magic, now.Add(time.Minute)) ||
		held194(p, 558) != 0 {
		t.Fatal("cooldown not shared")
	}
	if len(readingBooks198) < 20 {
		t.Fatal("reading catalogue too small")
	}
}

func TestSeasonalAndChampions198(t *testing.T) {
	if seasonalActive198("anniversary-2026") {
		t.Fatal("event active by default")
	}
	if len(champions198) != 11 {
		t.Fatal("champions wrong")
	}
	if championByScroll198(6803).key != "imp" {
		t.Fatal("scroll lookup wrong")
	}
	p, _ := testPlayer()
	p.SetAttribute("champions-challenge:defeated:imp", true)
	if championsDefeatedCount198(p) != 1 {
		t.Fatal("defeated count wrong")
	}
	if colosseumGlory198(1, 0, true) != 200 ||
		colosseumTitle198(2000) != "Brawler" {
		t.Fatal("colosseum glory/title wrong")
	}
	if len(colosseumModifiers198) != 14 {
		t.Fatal("modifiers wrong")
	}
}

func TestCamdozaalRogueForestry198(t *testing.T) {
	p, _ := testPlayer()
	give194(p, camdozaalShardID198(), 10)
	p.SetAttribute("camdozaal:stored-shards", 140)
	if !camdozaalPay198(p, 120) ||
		attrInt194(p, "camdozaal:stored-shards") != 30 {
		t.Fatal("shard payment wrong")
	}
	if camdozaalPay198(p, 1000) {
		t.Fatal("overpayment accepted")
	}
	p.SetAttribute(rogueAttr198, rogueRunes198)
	if !rogueCheap198(p) {
		t.Fatal("cheap flights not unlocked")
	}
	if forestryBark198(99) != 59 || len(forestryEvents198) != 9 {
		t.Fatal("forestry table wrong")
	}
}

func TestKourendGapFix198(t *testing.T) {
	if len(memoirsPages198) != 5 || len(xericDests198) != 5 {
		t.Fatal("destinations wrong")
	}
	p, _ := testPlayer()
	p.SetAttribute(xericCharges198, 2)
	dest := xericDests198[3] // Heart
	if !kourendTeleport198(nil, p, xericCharges198, 1000, dest, "") {
		t.Fatal("teleport failed")
	}
	if p.Location().X != dest.tile.X || attrInt194(p, xericCharges198) != 1 {
		t.Fatal("teleport/charge wrong")
	}
	// Honour stays locked without the tablet.
	p.SetAttribute(xericCharges198, 5)
	kourendTeleport198(nil, p, xericCharges198, 1000, xericDests198[4], "")
	if p.Location().X == xericDests198[4].tile.X {
		t.Fatal("honour unlocked without tablet")
	}
}

func TestLootingBagGapFix198(t *testing.T) {
	p, _ := testPlayer()
	if lootingBagOwned198(p) {
		t.Fatal("owned by default")
	}
	if got := lootingBagStore198(p, []graveItem196{{453, 5}}, false); got != "no-bag" {
		t.Fatalf("store without bag = %s", got)
	}
	give194(p, lootingBagOpen198, 1)
	if !lootingBagOwned198(p) {
		t.Fatal("open bag not owned")
	}
	if got := lootingBagStore198(p, []graveItem196{{453, 5}}, true); got != "stored" {
		t.Fatalf("check = %s", got)
	}
	if len(lootingBagContents198(p)) != 0 {
		t.Fatal("check stored items")
	}
	if got := lootingBagStore198(p, []graveItem196{{453, 5}}, false); got != "stored" {
		t.Fatalf("store = %s", got)
	}
	if contentsAmount198(lootingBagContents198(p), 453) != 5 {
		t.Fatal("contents wrong")
	}
	// Typed payload conversion (agility dispenser shape).
	type loot struct{ ID, Amount int }
	items := lootItems198([]loot{{995, 100}})
	if len(items) != 1 || items[0].id != 995 {
		t.Fatal("typed loot conversion wrong")
	}
}

func TestBlastNmzMimicFoundryNex198(t *testing.T) {
	if len(blastRecipes198) != 9 || blastRecipes198[1].coal != 1 {
		t.Fatal("blast recipes wrong (steel = 1 coal)")
	}
	if nmzPrices198["rumble-hard"] != 6000 {
		t.Fatal("nmz prices wrong")
	}
	found := false
	for _, imbue := range nmzImbues198 {
		if imbue.baseID == 4081 && imbue.imbuedID == 12017 {
			found = true
		}
	}
	if !found {
		t.Fatal("salve imbue missing")
	}
	if foundryQuality198(5, 5, 50) != 199 ||
		foundryReputation198(199) != 99 {
		t.Fatal("foundry quality wrong")
	}
	if nexPhase198(0.9) != "Smoke" || nexPhase198(0.1) != "Zaros" {
		t.Fatal("nex phases wrong")
	}
	if len(nexKeyPieces198) != 4 {
		t.Fatal("key pieces wrong")
	}
	_ = game.Location{}
}
