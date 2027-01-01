package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestQuetzalsAndDiary197(t *testing.T) {
	if len(quetzalSites197) != 12 {
		t.Fatal("quetzal sites wrong")
	}
	site, ok := quetzalSiteByKey197("civitas")
	if !ok || !site.built {
		t.Fatal("civitas should be built")
	}
	p, _ := testPlayer()
	if quetzalUnlocked197(p) {
		t.Fatal("unlocked by default")
	}
	p.SetAttribute("quetzals:unlocked", true)
	if !quetzalFly197(nil, p, "civitas") ||
		p.Location().X != site.loc.X {
		t.Fatal("flight failed")
	}
	if diaryTier197("Ardougne cloak 3") != 2 ||
		diaryTier197("Ardougne cloak") != 0 {
		t.Fatal("diary tier wrong")
	}
	if !dailyUse197(p, "test:daily", 1) ||
		dailyUse197(p, "test:daily", 1) ||
		!dailyUse197(p, "test:unlimited", -1) ||
		dailyUse197(p, "test:never", 0) {
		t.Fatal("daily limits wrong")
	}
}

func TestArceuusLibraryGapFix197(t *testing.T) {
	if len(libraryBooks197) != 30 {
		t.Fatal("library books wrong")
	}
	book := libraryBookFor197("Sam", 20000)
	if book.id < 13524 || book.id > 13553 {
		t.Fatalf("book = %+v", book)
	}
	if libraryBookFor197("Sam", 20000) != book {
		t.Fatal("book not stable for the day")
	}
	if !inArceuusLibrary197(game.Location{X: 1635, Y: 3810}) ||
		inArceuusLibrary197(game.Location{X: 3200, Y: 3200}) {
		t.Fatal("library bounds wrong")
	}
}

func TestStorageGapFix197(t *testing.T) {
	p, _ := testPlayer()
	// No container held: nothing stores.
	if storageStore197(p, 453, 5) != 0 {
		t.Fatal("stored without a container")
	}
	// Fake defs name only a few items; use the name table
	// through a held coal bag id the fake defs don't know,
	// so exercise the contents round-trip directly.
	setStorageContents197(p, "Coal bag",
		[]graveItem196{{453, 30}})
	if storageAmount197(p, 453) != 30 {
		t.Fatal("storage amount wrong")
	}
	if taken := storageTake197(p, 453, 10); taken != 10 ||
		storageAmount197(p, 453) != 20 {
		t.Fatal("storage take wrong")
	}
	if storageTotal197(storageContents197(p, "Coal bag")) != 20 {
		t.Fatal("storage total wrong")
	}
}

func TestChuggingBarrel197(t *testing.T) {
	p, _ := testPlayer()
	if added := chuggingAdd197(p, "Super combat potion", 4); added != 4 {
		t.Fatalf("added = %d", added)
	}
	if added := chuggingAdd197(p, "Super combat potion", 200); added != 96 {
		t.Fatalf("capacity added = %d", added)
	}
	for _, family := range []string{
		"Prayer potion", "Super restore", "Anti-venom", "Divine ranging potion"} {
		chuggingAdd197(p, family, 4)
	}
	if chuggingAdd197(p, "Sixth potion", 4) != 0 {
		t.Fatal("sixth family accepted")
	}
	drunk := chuggingDrink197(p)
	if len(drunk) != 5 {
		t.Fatalf("drunk = %v", drunk)
	}
	if chuggingDoses197(p)["Super combat potion"] != 99 {
		t.Fatal("dose not spent")
	}
}

func TestPetsGapFix197(t *testing.T) {
	if len(petDefs197) < 40 {
		t.Fatal("pet catalogue too small")
	}
	def, ok := petByItem197(21992)
	if !ok || def.enumName != "VORKI" {
		t.Fatal("vorki lookup wrong")
	}
	heron, ok := petBySkill197(game.SkillFishing)
	if !ok || heron.enumName != "HERON" {
		t.Fatal("heron lookup wrong")
	}
	p, _ := testPlayer()
	if petOwned197(p, 21992) {
		t.Fatal("owned by default")
	}
	if !petAward197(p, 21992) || !petOwned197(p, 21992) {
		t.Fatal("award failed")
	}
	if petAward197(p, 21992) {
		t.Fatal("duplicate award accepted")
	}
	// Skilling roll: guaranteed at roll 0 for a fresh pet,
	// never at roll 1.
	p2, _ := testPlayer()
	if !petSkillingRoll197(p2, game.SkillFishing, 0, 0) {
		t.Fatal("skilling roll at 0 failed")
	}
	p3, _ := testPlayer()
	if petSkillingRoll197(p3, game.SkillFishing, 0, 1) {
		t.Fatal("skilling roll at 1 succeeded")
	}
	// Typed payload reflection (mining/woodcutting shape).
	type roll struct {
		Player  *game.Player
		Skill   int
		PetBase int
		Handled bool
	}
	req := &roll{Player: p3, Skill: game.SkillMining, PetBase: 100}
	if payloadPlayer197(req) != p3 ||
		payloadFieldInt197(req, "PetBase") != 100 {
		t.Fatal("typed payload read wrong")
	}
	setPayloadField197(req, "Handled", true)
	if !req.Handled {
		t.Fatal("typed payload write wrong")
	}
}

func TestMinigameHelpers197(t *testing.T) {
	if trekRewardCount197(325, 50, 660) != 50 ||
		trekRewardCount197(8000, 50, 660) != 660 ||
		trekToken197("hard") != 10935 {
		t.Fatal("trek rewards wrong")
	}
	if !inBrimhavenArena197(game.Location{X: 2800, Y: 9560, Z: 3}) ||
		inBrimhavenArena197(game.Location{X: 2800, Y: 9560, Z: 0}) {
		t.Fatal("arena bounds wrong")
	}
	potion, ok := mixologyPotionByCode197("MAL")
	if !ok || potion.xp != 365 {
		t.Fatal("mixalot wrong")
	}
	if orders := mixologyOrders197(20000); len(orders) != 3 {
		t.Fatal("mixology orders wrong")
	}
	if baWavePoints197(1) != 7 || baWavePoints197(10) != 25 ||
		baWavePoints197(0) != 0 {
		t.Fatal("BA points wrong")
	}
	if hallowedFloorFor197(92) != 5 || hallowedFloorFor197(51) != 0 ||
		hallowedMarks197(5, true) != 15 {
		t.Fatal("hallowed floors wrong")
	}
	if temporossPoints197(10, 10) != 250 ||
		temporossReward197(0, 0.001) != "Tackle box" {
		t.Fatal("tempoross helpers wrong")
	}
	if gauntletPrepTicks197(true) != 750 ||
		gauntletTier197(60) != 3 || gauntletTier197(9) != 0 {
		t.Fatal("gauntlet helpers wrong")
	}
}

func TestBossHelpers197(t *testing.T) {
	if whispererPhase197(0.9) != "phase-one" ||
		whispererPhase197(0.1) != "enraged" {
		t.Fatal("whisperer phases wrong")
	}
	if muspahForm197(0.9) != "melee" || muspahForm197(0.1) != "final" {
		t.Fatal("muspah forms wrong")
	}
	if vorkathSpecial197(5) != "" || vorkathSpecial197(6) != "acid" ||
		vorkathSpecial197(12) != "spawn" {
		t.Fatal("vorkath specials wrong")
	}
	if gemstoneMine197(0) != 0 || gemstoneMine197(10) != 1 ||
		gemstoneGem197(0.01) != "Uncut dragonstone" {
		t.Fatal("gemstone crab helpers wrong")
	}
	if yamaPhase197(0.9) != 1 || yamaPhase197(0.1) != 3 {
		t.Fatal("yama phases wrong")
	}
	if boss, ok := wildyBossByName197("Scorpia"); !ok ||
		boss.petItem != 13181 {
		t.Fatal("wildy boss lookup wrong")
	}
	if !hueycoatlShield197(1250) || hueycoatlShield197(1251) ||
		hueycoatlTotalHP197 != 4050 {
		t.Fatal("hueycoatl shield wrong")
	}
	if !araxxorEnraged197(0.25) || araxxorEnraged197(0.26) {
		t.Fatal("araxxor enrage wrong")
	}
	if !titanWeakness197("Branda", "water") ||
		titanWeakness197("Branda", "fire") ||
		!titanWeakness197("Eldric", "fire") {
		t.Fatal("titan weakness wrong")
	}
	if nightmarePhase197(0.9, false) != "phase-one" ||
		nightmarePhase197(0.2, true) != "phase-three" ||
		nightmarePhase197(0.2, false) != "final" {
		t.Fatal("nightmare phases wrong")
	}
	if doomDelve197(0) != 0 || doomDelve197(3) != 9000 {
		t.Fatal("doom delve wrong")
	}
}
