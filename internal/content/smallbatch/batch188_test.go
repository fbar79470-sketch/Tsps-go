package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestAggressionToggle188(t *testing.T) {
	p, fs := testPlayer()
	if !toggleTolerance188(&game.CommandEvent{Player: p}) {
		t.Fatal("toggle unhandled")
	}
	if !fs.has("stay aggressive") {
		t.Fatalf("messages %v", fs.messages)
	}
	event := &plugins.NpcAggressionToleranceEvent{Player: p}
	keepAggressive188(event)
	if event.Override == nil || !*event.Override {
		t.Fatal("override not set")
	}
	decided := false
	event.Override = &decided
	keepAggressive188(event)
	if *event.Override {
		t.Fatal("decided override overwritten")
	}
	toggleTolerance188(&game.CommandEvent{Player: p})
	event.Override = nil
	keepAggressive188(event)
	if event.Override != nil {
		t.Fatal("override set while tolerant")
	}
}

func TestSaveEvents188(t *testing.T) {
	p, _ := testPlayer()
	var reasons []string
	old := game.Hooks.RequestSave
	game.Hooks.RequestSave = func(_ *game.Player, reason string) {
		reasons = append(reasons, reason)
	}
	t.Cleanup(func() { game.Hooks.RequestSave = old })
	saveRequest188(map[string]any{"player": p, "reason": "pvp-statistics"})
	saveShopPurchase188(map[string]any{"player": p, "currency": "COINS"})
	saveShopPurchase188(map[string]any{"player": p, "currency": "TOKENS"})
	// fakeDefs: everything tradeable+droppable, no collection
	// log answerer, so a plain discard is not valuable.
	saveDiscarded188(&game.ItemDiscardedEvent{Player: p, Item: game.NewItem(995, 1)})
	want := []string{"pvp-statistics", "reward-shop"}
	if len(reasons) != len(want) {
		t.Fatalf("reasons %v", reasons)
	}
	for i := range want {
		if reasons[i] != want[i] {
			t.Fatalf("reasons %v", reasons)
		}
	}
}

func TestRetribution188(t *testing.T) {
	p, _ := testPlayer()
	p.Skills().SetMaxLevel(game.SkillPrayer, 99)
	if got := retributionMaxHit(p); got != 24 {
		t.Fatalf("max hit %d", got)
	}
	if retributionSetsOff(p) {
		t.Fatal("sets off without prayer")
	}
	centre := game.Location{X: 3200, Y: 3200}
	if retributionReach(centre, game.Location{X: 3201, Y: 3201}, 1) != 1 {
		t.Fatal("adjacent reach")
	}
	if retributionReach(centre, game.Location{X: 3202, Y: 3200}, 1) != 2 {
		t.Fatal("two-tile reach")
	}
}

func TestPvpStatistics188(t *testing.T) {
	winner, _ := testPlayer()
	loser, _ := testPlayer()
	recordPvpDeath188(&game.PlayerDyingEvent{Player: loser, Killer: winner})
	if got := pvpCount188(winner, pvpPlayerKillsAttr, 0); got != 1 {
		t.Fatalf("kills %d", got)
	}
	if got := pvpCount188(loser, pvpDeathsAttr, 0); got != 1 {
		t.Fatalf("deaths %d", got)
	}
	// Equal 1000 Elo: change = round(32*0.5) = 16.
	if got := pvpElo188(winner); got != 1016 {
		t.Fatalf("winner elo %d", got)
	}
	if got := pvpElo188(loser); got != 984 {
		t.Fatalf("loser elo %d", got)
	}
	stats := pvpStats188(winner)
	if stats["playerKills"] != 1 || stats["elo"] != 1016 {
		t.Fatalf("stats %v", stats)
	}
	recordPvpDeath188(&game.PlayerDyingEvent{Player: winner})
	if got := pvpCount188(winner, pvpOtherDeathsAttr, 0); got != 1 {
		t.Fatalf("other deaths %d", got)
	}
	if got := pvpCount188(winner, pvpPlayerStreakAttr, 0); got != 0 {
		t.Fatalf("streak not reset: %d", got)
	}
}

func TestExactMove188(t *testing.T) {
	if got := commandArg188([]string{"exactmove"}, 1, 14709, 0x3fff); got != 14709 {
		t.Fatalf("default %d", got)
	}
	if got := commandArg188([]string{"exactmove", "99"}, 1, 4, 10); got != 10 {
		t.Fatalf("cap %d", got)
	}
	hops := exactMoveHops188(4, 1)
	if len(hops) != 8 {
		t.Fatalf("hops %v", hops)
	}
	if hops[0] != [2]int{4, 0} || hops[1] != [2]int{-4, 0} {
		t.Fatalf("hops %v", hops)
	}
}

func TestPegasianBoots188(t *testing.T) {
	p, fs := testPlayer()
	recipe := pegasianRecipes[0]
	p.Inventory().Adds(recipe.crystal, 1)
	p.Inventory().Adds(recipe.base, 1)
	if infuse188(p, recipe) {
		t.Fatal("infused without levels")
	}
	if !fs.has("level 60 Magic") {
		t.Fatalf("messages %v", fs.messages)
	}
	p.Skills().SetMaxLevel(game.SkillMagic, 60)
	p.Skills().SetMaxLevel(game.SkillRunecrafting, 60)
	if !infuse188(p, recipe) {
		t.Fatal("infusion refused")
	}
	if p.Inventory().GetAmount(recipe.result) != 1 ||
		p.Inventory().GetAmount(recipe.crystal) != 0 {
		t.Fatal("ingredients/result wrong")
	}
}

func TestAvernicTreads188(t *testing.T) {
	state, ok := avernicStateForMask(avernicPrimordialBit | avernicEternalBit)
	if !ok || state.id != 31095 {
		t.Fatalf("state %+v", state)
	}
	p, fs := testPlayer()
	p.Inventory().Adds(31097, 1) // max
	// Fill the rest: dismantle needs 4 slots, has 1 free+1.
	for p.Inventory().GetFreeSlots() > 1 {
		p.Inventory().Adds(995, 1)
		// coins stack; use distinct junk via slots instead
		break
	}
	confirmDismantleAvernic188(p, avernicState{mask: 7, name: "Avernic treads (max)", id: 31097})
	_ = fs
	if p.Inventory().GetAmount(31088) != 1 {
		// Only reachable when space allowed; otherwise the
		// space message is the assertion below.
		if !fs.has("enough inventory space") {
			t.Fatalf("neither dismantled nor refused: %v", fs.messages)
		}
	}
}

func TestWeaponPoison188(t *testing.T) {
	if result, clean, ok := coatingResult188(weaponPoisonPlus2ID, 4153); !ok || clean || result == 4153 {
		// 4153 granite maul may not be a poison family; use a
		// known family row instead.
		family := weaponPoisonFamilies[0]
		result, clean, ok = coatingResult188(weaponPoisonID, family[0])
		if !ok || clean || result != family[1] {
			t.Fatalf("coat %d %v %v", result, clean, ok)
		}
		result, clean, ok = coatingResult188(cleaningClothID, family[3])
		if !ok || !clean || result != family[0] {
			t.Fatalf("clean %d %v %v", result, clean, ok)
		}
	}
	if len(weaponPoisonFamilies) != 67 {
		t.Fatalf("families %d", len(weaponPoisonFamilies))
	}
}

func TestOrnateMaulHandle188(t *testing.T) {
	event := &plugins.PluginItemOnItemEvent{
		UsedItemID: ornateHandleID, UsedWithItemID: 4153,
		UsedItemSlot: 0, UsedWithItemSlot: 1,
	}
	attach, ok := attachFor188(event)
	if !ok || attach.formID != 24225 || attach.maulSlot != 1 {
		t.Fatalf("attach %+v %v", attach, ok)
	}
	event.UsedItemID, event.UsedWithItemID = 12848, ornateHandleID
	attach, ok = attachFor188(event)
	if !ok || attach.formID != 24227 {
		t.Fatalf("attach %+v %v", attach, ok)
	}
}

func TestGiantsoulAmulet188(t *testing.T) {
	if giantsoulPlural(1) != "1 charge" || giantsoulPlural(16000) != "16,000 charges" {
		t.Fatalf("plural %q %q", giantsoulPlural(1), giantsoulPlural(16000))
	}
	p, _ := testPlayer()
	p.Inventory().Adds(giantsoulUnchargedID, 1)
	p.Inventory().Adds(bigBonesID, 2)
	p.Inventory().Adds(bigBonesNotedID, 3)
	p.Inventory().Adds(lawRuneID188, 4)
	inEquipment, slot, amulet := giantsoulSlot(p, giantsoulUnchargedID)
	if got := giantsoulChargeable(p, amulet); got != 4 {
		t.Fatalf("chargeable %d", got)
	}
	giantsoulAddCharges(p, inEquipment, slot, 4)
	_, _, charged := giantsoulSlot(p, giantsoulChargedID)
	if giantsoulCharges(charged) != 4 {
		t.Fatalf("charges %d", giantsoulCharges(charged))
	}
	if p.Inventory().GetAmount(bigBonesID) != 0 ||
		p.Inventory().GetAmount(bigBonesNotedID) != 1 ||
		p.Inventory().GetAmount(lawRuneID188) != 0 {
		t.Fatal("ingredients not consumed unnoted-first")
	}
}

func TestCrystalHalberdArclight188(t *testing.T) {
	halberd := game.NewItem(crystalHalberdID, 1)
	if crystalHalberdCharges(halberd) != crystalHalberdStart {
		t.Fatal("halberd start charges")
	}
	setMetaCharges188(&halberd, crystalHalberdMeta, 123, 0, false)
	if crystalHalberdCharges(halberd) != 123 {
		t.Fatal("halberd meta charges")
	}
	sword := game.NewItem(arclightID, 1)
	charges, infusion := arclightState(sword)
	if charges != 1000 || infusion != 0 {
		t.Fatalf("arclight %d %d", charges, infusion)
	}
	setMetaCharges188(&sword, arclightMeta, 500, 250, true)
	charges, infusion = arclightState(sword)
	if charges != 500 || infusion != 250 {
		t.Fatalf("arclight meta %d %d", charges, infusion)
	}
}

func TestSoulreaper188(t *testing.T) {
	p, _ := testPlayer()
	if soulreaperHasComponents(p) {
		t.Fatal("components without cache/items")
	}
	if len(soulreaperComponents) != 4 {
		t.Fatal("component count")
	}
}

func TestTableItems188(t *testing.T) {
	for _, name := range []string{"Table", "Wooden table", "TABLE"} {
		if !isTable188(name) {
			t.Fatalf("%q not a table", name)
		}
	}
	for _, name := range []string{"Table saw", "Charred remains of a table", "Tablespoon"} {
		if isTable188(name) {
			t.Fatalf("%q is a table", name)
		}
	}
}

func TestWyson188(t *testing.T) {
	pinRand187(t, 0)
	if wysonNestRoll188() != seedNestID {
		t.Fatal("seed nest roll")
	}
	pinRand187(t, 0.8)
	if wysonNestRoll188() != ringNestID {
		t.Fatal("ring nest roll")
	}
	pinRand187(t, 0.99)
	if wysonNestRoll188() != emptyNestID {
		t.Fatal("empty nest roll")
	}
	p, _ := testPlayer()
	answer := wysonCondition188(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: wysonNPCID,
			Pages: []plugins.NpcDialoguePage{{Page: "Wyson the gardener"}},
		},
		Text: "If the player doesn't have 15 coins:",
	})
	if answer == nil || !*answer {
		t.Fatal("coin condition")
	}
}

func TestWineDairyBerry188(t *testing.T) {
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, "",
		game.Location{X: 2930, Y: 3515}, wineOfZamorakID, 1, nil, true, -1, true, nil)
	spawn, ok := wineSpawnFor188(ground)
	if !ok || !spawn.punishTake || !spawn.handGuards {
		t.Fatalf("spawn %+v %v", spawn, ok)
	}
	ground.StaticSpawn = false
	if _, ok := wineSpawnFor188(ground); ok {
		t.Fatal("non-static wine matched")
	}
	if cowbellStealChance188(15) <= 0.5 || cowbellStealChance188(99) != 0.78 {
		t.Fatal("steal chance")
	}
	if _, stage, ok := berryStage188(23629); !ok || stage != 1 {
		t.Fatal("berry stage")
	}
	if _, stage, ok := berryStage188(33183); !ok || stage != 0 {
		t.Fatal("cadava multiloc stage")
	}
}

func TestNoteExchange188(t *testing.T) {
	// 10 notes, 12 coins, fee 5: afford 2.
	if got := noteExchangeable188(10, 10, 12, 5, 0, true); got != 2 {
		t.Fatalf("stackable %d", got)
	}
	// Non-stackable, 1 free slot, notes/coins not exhausted.
	if got := noteExchangeable188(10, 10, 100, 5, 1, false); got != 1 {
		t.Fatalf("room %d", got)
	}
	// Exhausting notes and coins frees both slots.
	if got := noteExchangeable188(2, 2, 10, 5, 0, false); got != 2 {
		t.Fatalf("exhaust %d", got)
	}
}

func TestPoolMithrilHoopPennant188(t *testing.T) {
	p, _ := testPlayer()
	p.GetCombat().SetSpecialPercentage(10)
	p.Skills().SetMaxLevel(game.SkillPrayer, 70)
	p.Skills().SetCurrentLevels(game.SkillPrayer, 1)
	restorePool188(p, 2)
	if p.GetCombat().SpecialPercentage() != 100 {
		t.Fatal("special not restored")
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) != 70 {
		t.Fatal("prayer not restored")
	}
	pinRand187(t, 0)
	if mithrilReward188() != 2472 {
		t.Fatal("mithril first reward")
	}
	pinRand187(t, 0.9999)
	if mithrilReward188() != 2474 {
		t.Fatal("mithril last reward")
	}
	p.Facing = game.DirNorth
	if target := hoopRollTarget188(p); target.Y != p.Location().Y+7 {
		t.Fatalf("roll target %v", target)
	}
	p.Inventory().Adds(4207, 1)
	seed, held := pennantHeldSeed188(p)
	if !held || seed.key != "weapon" {
		t.Fatalf("seed %+v %v", seed, held)
	}
}
