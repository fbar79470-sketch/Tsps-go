package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestGnomeBallAndGarden196(t *testing.T) {
	if gnomeballGoalXPAt196(1) != 4 || gnomeballGoalXPAt196(5) != 30 ||
		gnomeballGoalXPAt196(9) != 30 {
		t.Fatal("goal XP wrong")
	}
	if !gnomeballShot196(0, 0.5) || gnomeballShot196(12, 0) {
		t.Fatal("shot odds wrong")
	}
	if !inGnomeballPitch196(game.Location{X: 2400, Y: 3490}) ||
		inGnomeballPitch196(game.Location{X: 3200, Y: 3200}) {
		t.Fatal("pitch bounds wrong")
	}
	if len(sorceressSeasons196) != 4 ||
		sorceressSeasons196[3].level != 65 ||
		sorceressSeasonByTree196(12943).name != "summer" {
		t.Fatal("seasons wrong")
	}
	if trawlerPoints196["chop"] != 10 || trawlerPoints196["bail"] != 2 {
		t.Fatal("trawler points wrong")
	}
	if gameval, _ := trawlerCatch196(15, 0.1); gameval == "" {
		t.Fatal("trawler catch empty")
	}
}

func TestGravestonesGapFix196(t *testing.T) {
	if graveFeeForValue196(99999) != 0 ||
		graveFeeForValue196(100000) != 1000 ||
		graveFeeForValue196(1000000) != 10000 ||
		graveFeeForValue196(10000000) != 100000 {
		t.Fatal("grave fee bands wrong")
	}
	if officeFeeForValue196(100000, false) != 5000 ||
		officeFeeForValue196(100000, true) != 2500 ||
		officeFeeForValue196(99999, false) != 0 {
		t.Fatal("office fee wrong")
	}
	p, _ := testPlayer()
	if !graveMakes196(p, nil) || graveMakes196(p, testPlayer2(t)) {
		t.Fatal("makes-grave wrong")
	}
	// Storage round-trip + expiry to the office.
	setGraveItems196(p, "gravestones:grave",
		[]graveItem196{{995, 100}, {4151, 1}})
	if got := graveItems196(p, "gravestones:grave"); len(got) != 2 {
		t.Fatalf("grave items = %v", got)
	}
	graveExpire196(p)
	if len(graveItems196(p, "gravestones:grave")) != 0 ||
		len(graveItems196(p, "gravestones:office")) != 2 {
		t.Fatal("expiry did not move grave to office")
	}
}

func testPlayer2(t *testing.T) *game.Player {
	t.Helper()
	p, _ := testPlayer()
	return p
}

func TestPyramidAndVolcanic196(t *testing.T) {
	if pyramidRoomFor196(20) != 0 || pyramidRoomFor196(21) != 1 ||
		pyramidRoomFor196(91) != 8 || pyramidRoomFor196(99) != 8 {
		t.Fatal("pyramid rooms wrong")
	}
	if len(pyramidRooms196) != 8 || pyramidRooms196[7].urnXP != 825 {
		t.Fatal("pyramid table wrong")
	}
	if volcanicRewardXP196(600, 99) != 990 ||
		volcanicRewardXP196(0, 99) != 0 {
		t.Fatal("volcanic reward wrong")
	}
	if rogueNextPiece196(0) != 0 || rogueNextPiece196(31) != -1 ||
		rogueNextPiece196(1) != 1 {
		t.Fatal("rogue pieces wrong")
	}
	p, _ := testPlayer()
	if mtaCanAfford196(p, mtaRewards196[0].costs) {
		t.Fatal("MTA afford without points")
	}
	mtaAddPoints196(p, "telekinetic", 200)
	mtaAddPoints196(p, "alchemist", 300)
	mtaAddPoints196(p, "enchantment", 2000)
	mtaAddPoints196(p, "graveyard", 600)
	if !mtaCanAfford196(p, mtaRewards196[0].costs) {
		t.Fatal("MTA afford with points")
	}
}

func TestTaiBwoGapFix196(t *testing.T) {
	if taiBwoPercentage196(0) != 0 || taiBwoPercentage196(1000) != 100 ||
		taiBwoPercentage196(5000) != 100 {
		t.Fatal("favour percentage wrong")
	}
	p, _ := testPlayer()
	if total := taiBwoGain196(p, 250); total != 250 {
		t.Fatalf("favour total = %d", total)
	}
	if total := taiBwoGain196(p, 900); total != 1000 {
		t.Fatalf("favour cap = %d", total)
	}
	if total := taiBwoGain196(p, -100); total != 900 {
		t.Fatalf("favour spend = %d", total)
	}
}

func TestInfernoAndKillStreaks196(t *testing.T) {
	if infernoWave196(69) != 1 || infernoWave196(1) != 3 {
		t.Fatal("inferno waves wrong")
	}
	if infernoTokkulFor196(69, true) != 16440 ||
		infernoTokkulFor196(0, false) != 0 ||
		infernoTokkulFor196(69, false) != 8220 {
		t.Fatal("inferno tokkul wrong")
	}
	if killStreakReward196(1) != 150 ||
		killStreakReward196(5) != 350 ||
		killStreakReward196(20) != 475 {
		t.Fatalf("killstreak reward wrong: %d %d %d",
			killStreakReward196(1), killStreakReward196(5),
			killStreakReward196(20))
	}
	if preset, _, label := killStreakTier196(3); preset != 1 || label != "Blood" {
		t.Fatal("killstreak tier wrong")
	}
	if preset, _, _ := killStreakTier196(30); preset != 6 {
		t.Fatal("infernal tier wrong")
	}
	if preset, _, _ := killStreakTier196(2); preset != 0 {
		t.Fatal("no-tier wrong")
	}
}

func TestBossHelpers196(t *testing.T) {
	if hydraPhase196(0.9) != 1 || hydraPhase196(0.1) != 4 {
		t.Fatal("hydra phases wrong")
	}
	if hydraNextPiece196(0) != "hydra_eye" || hydraNextPiece196(3) != "" {
		t.Fatal("hydra pieces wrong")
	}
	if zalcanoContribution196(2, 5) != 30 {
		t.Fatal("zalcano contribution wrong")
	}
	if vardorvisMaxHit196(false) != 43 || vardorvisMaxHit196(true) != 61 {
		t.Fatal("vardorvis max hit wrong")
	}
	if scurriusPhase196(0.9) != "phase-one" ||
		scurriusPhase196(0.5) != "feeding" ||
		scurriusPhase196(0.2) != "enraged" {
		t.Fatal("scurrius phases wrong")
	}
	if zulrahFormStyle196("green") != "ranged" ||
		zulrahFormStyle196("red") != "melee" ||
		zulrahFormStyle196("blue") != "magic" {
		t.Fatal("zulrah forms wrong")
	}
	if dukePreparation196(true, true) != 0.5 ||
		dukePreparation196(true, false) != 1 {
		t.Fatal("duke preparation wrong")
	}
	if sirePhase196(0.5, true) != "stunned" ||
		sirePhase196(0.1, false) != "apocalypse" {
		t.Fatal("sire phases wrong")
	}
	// Osten coloured-piece lookup from the ornament table.
	if ostenColoured196(11850, "Arceuus") != 13579 {
		t.Fatal("osten recolour lookup wrong")
	}
	if base, house := ostenBase196(13579); base != 11850 || house != "Arceuus" {
		t.Fatalf("osten base = %d %q", base, house)
	}
}
