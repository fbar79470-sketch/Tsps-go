package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestFightCaves195(t *testing.T) {
	if got := fightCaveWave195(1); len(got) != 1 || got[0] != 3116 {
		t.Fatalf("wave 1 = %v", got)
	}
	if got := fightCaveWave195(6); len(got) != 2 || got[0] != 3118 {
		t.Fatalf("wave 6 = %v", got)
	}
	if got := fightCaveWave195(62); len(got) != 2 || got[1] != 3126 {
		t.Fatalf("wave 62 = %v", got)
	}
	if got := fightCaveWave195(63); len(got) != 1 || got[0] != 3127 {
		t.Fatalf("wave 63 = %v", got)
	}
	if fightCaveTokkul195(10, false) != 110 {
		t.Fatal("tokkul waves wrong")
	}
	if fightCaveTokkul195(63, true) != 63*64+4000 {
		t.Fatal("tokkul jad wrong")
	}
}

func TestCorpAndChests195(t *testing.T) {
	if corpDamageFactor195("Dragon spear") != 1 {
		t.Fatal("spear should be corp-bane")
	}
	if corpDamageFactor195("Abyssal whip") != 0.5 {
		t.Fatal("whip should be halved")
	}
	if id, _ := muddyRare195(0.99); id != 0 {
		t.Fatal("rare roll should miss")
	}
	if id, amount := muddyRare195(0); id != blightedRay195 || amount != 25 {
		t.Fatalf("rare roll = %d x%d", id, amount)
	}
	if roguesLoot195(0, false) != 1000 || roguesLoot195(0, true) != 2000 {
		t.Fatal("rogues loot wrong")
	}
	if partyBalloonChance195(0) != 0 || partyBalloonChance195(216) != 0.5 {
		t.Fatal("party chance wrong")
	}
	if shadeLevel195("Shade (level 4)") != 4 || shadeLevel195("Goblin") != 0 {
		t.Fatal("shade level wrong")
	}
}

func TestBalloonGapFixes195(t *testing.T) {
	p, _ := testPlayer()
	taverley := balloonStationByKey195("taverley")
	if balloonCanPay195(p, taverley, 10) {
		t.Fatal("can-pay without logs")
	}
	// Stored logs answer can-pay (gap fix 1).
	p.SetAttribute("balloon-transport:stored-normal", 10)
	if !balloonCanPay195(p, taverley, 10) {
		t.Fatal("stored logs should pay")
	}
	// A mix never pays.
	p.SetAttribute("balloon-transport:stored-normal", 5)
	p.Inventory().Adds(1511, 5)
	if balloonCanPay195(p, taverley, 10) {
		t.Fatal("mixed logs should not pay")
	}
	// Quest flight spends from storage and lands on Entrana
	// (gap fix 2).
	p.SetAttribute("balloon-transport:stored-normal", 10)
	p.Inventory().DeleteNumber(1511, 5)
	if !balloonPay195(p, taverley, 10, "storage") {
		t.Fatal("quest flight pay failed")
	}
	if balloonStored195(p, "normal") != 0 {
		t.Fatal("stored logs not spent")
	}
	balloonFly195(p, taverley, balloonStationByKey195("entrana"), false)
	if p.Location() != (game.Location{X: 2808, Y: 3354, Z: 0}) {
		t.Fatalf("landed at %v", p.Location())
	}
	if len(balloonStations195) != 6 {
		t.Fatal("stations wrong")
	}
}

func TestMessAndMinigames195(t *testing.T) {
	if messServeXP195(messDishes195[1], 1000) != 369 {
		t.Fatal("pizza XP wrong")
	}
	if messServeXP195(messDishes195[0], 500) != 80 {
		t.Fatal("pie XP scaling wrong")
	}
	messApplyServe195("pie")
	messAppreciation195.Lock()
	pie, pizza := messAppreciation195.bars["pie"], messAppreciation195.bars["pizza"]
	messAppreciation195.bars = map[string]int{"pie": 1000, "pizza": 1000, "stew": 1000}
	messAppreciation195.Unlock()
	if pie != 850 || pizza != 1000 {
		t.Fatalf("appreciation = %d/%d", pie, pizza)
	}
	if !troubleBrewReady195(1, 1, 5, 3, 1) || troubleBrewReady195(1, 1, 4, 3, 1) {
		t.Fatal("brew recipe wrong")
	}
	if troubleReward195(true, 2) != 200 || troubleReward195(false, 0) != 50 {
		t.Fatal("trouble reward wrong")
	}
	if wheatPushXP195(0) != 5 || adventureLampXP195(10) != 1000 {
		t.Fatal("xp helpers wrong")
	}
}

func TestBossHelpers195(t *testing.T) {
	if spawn, at66 := sarachnisSpawn195(0.6, false, false); !spawn || !at66 {
		t.Fatal("sarachnis 66 spawn wrong")
	}
	if spawn, at66 := sarachnisSpawn195(0.3, true, false); !spawn || at66 {
		t.Fatal("sarachnis 33 spawn wrong")
	}
	if ketRakReward195(6) != 7430 || ketRakReward195(0) != 0 ||
		ketRakReward195(99) != 7430 {
		t.Fatal("ket-rak reward wrong")
	}
	if madAngelSpecial195(6) != "sweep" || madAngelSpecial195(12) != "blast" ||
		madAngelSpecial195(5) != "" {
		t.Fatal("mad angel special wrong")
	}
	if grotesquePhase195(0.9) != 1 || grotesquePhase195(0.1) != 4 {
		t.Fatal("grotesque phase wrong")
	}
	if tormentedShieldFactor195(true) != 0.2 || tormentedShieldFactor195(false) != 1 {
		t.Fatal("tormented shield wrong")
	}
	if !krakenMagicOnly195(plugins.CombatTypeMagic) ||
		krakenMagicOnly195(plugins.CombatTypeMelee) {
		t.Fatal("kraken magic-only wrong")
	}
	if leviathanTier195(0.9) != 0 || leviathanTier195(0.1) != 3 {
		t.Fatal("leviathan tier wrong")
	}
	if revenantEtherDrop195(100, false) != 35 ||
		revenantEtherDrop195(100, true) != 52 {
		t.Fatal("ether drop wrong")
	}
	if !shellbaneKnockback195(39) || shellbaneKnockback195(40) {
		t.Fatal("knockback wrong")
	}
}

func TestRunePouch195(t *testing.T) {
	p, _ := testPlayer()
	if runePouchSlots195(p) != 0 {
		t.Fatal("slots without pouch")
	}
	p.Inventory().Adds(runePouchID195, 1)
	if runePouchSlots195(p) != 3 {
		t.Fatal("pouch slots wrong")
	}
	if stored := pouchAdd195(p, 556, 20000); stored != runePouchMax195 {
		t.Fatalf("stored = %d, want cap", stored)
	}
	pouchAdd195(p, 555, 10)
	pouchAdd195(p, 554, 10)
	if stored := pouchAdd195(p, 553, 10); stored != 0 {
		t.Fatal("fourth rune type stored in 3-slot pouch")
	}
	source := pouchSource195{}
	missing := []game.Item{game.NewItem(556, 100)}
	if !source.Check(p, missing) {
		t.Fatal("pouch source check failed")
	}
	source.Consume(p, missing)
	if pouchRunes195(p)[556] != runePouchMax195-100 {
		t.Fatal("pouch consume wrong")
	}
	p.Inventory().Adds(divinePouchID195, 1)
	if runePouchSlots195(p) != 4 {
		t.Fatal("divine slots wrong")
	}
}

func TestEquipmentEffects195(t *testing.T) {
	if dharokFactor195(99, 99) != 1 || dharokFactor195(1, 99) < 1.98 {
		t.Fatal("dharok factor wrong")
	}
	if gadderhammerFactor195(0.1) != 2 || gadderhammerFactor195(0.5) != 1 {
		t.Fatal("gadderhammer wrong")
	}
	if justiciarFactor195(3) != 0.95 || justiciarFactor195(0) != 1 {
		t.Fatal("justiciar wrong")
	}
	if !isUndead195("revenant knight") || isUndead195("goblin") {
		t.Fatal("undead check wrong")
	}
	p, _ := testPlayer()
	if factor := equipmentFactor195(p, "Goblin", plugins.CombatTypeMelee); factor != 1 {
		t.Fatalf("bare factor = %v", factor)
	}
}
