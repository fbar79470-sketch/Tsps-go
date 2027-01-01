package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func pinRand187(t *testing.T, value float64) {
	t.Helper()
	old := randFloat187
	randFloat187 = func() float64 { return value }
	t.Cleanup(func() { randFloat187 = old })
}

func TestSpellRuneSaving187(t *testing.T) {
	pinRand187(t, 0)
	p, _ := testPlayer()
	event := &game.MagicRuneSavingPayload{Player: p, Offensive: true}
	saveRunes187(event)
	if event.Saved {
		t.Fatal("saved with no staff")
	}
	wear(p, game.WeaponSlot, 11791)
	saveRunes187(event)
	if !event.Saved || event.Message != staffOfTheDeadSavedMessage {
		t.Fatalf("staff of the dead: %+v", event)
	}
	event2 := &game.MagicRuneSavingPayload{Player: p, Offensive: false}
	saveRunes187(event2)
	if event2.Saved {
		t.Fatal("saved a non-offensive cast")
	}
}

func TestKillerwattMaximum187(t *testing.T) {
	if max, ok := killerwattMaximum(true, plugins.CombatTypeMelee); !ok || max != 6 {
		t.Fatalf("insulated melee = %d,%v", max, ok)
	}
	if _, ok := killerwattMaximum(true, plugins.CombatTypeMagic); ok {
		t.Fatal("insulated magic rerolled")
	}
	if max, ok := killerwattMaximum(false, plugins.CombatTypeMagic); !ok || max != 15 {
		t.Fatalf("uninsulated = %d,%v", max, ok)
	}
}

func TestForgeSetFor187(t *testing.T) {
	p, _ := testPlayer()
	inv := p.Inventory()
	if _, ok := forgeSetFor(11928, inv); ok {
		t.Fatal("incomplete set forged")
	}
	for _, shard := range []int{11928, 11929, 11930} {
		inv.Adds(shard, 1)
	}
	if ward, ok := forgeSetFor(11929, inv); !ok || ward != 11926 {
		t.Fatalf("odium set = %d,%v", ward, ok)
	}
	if _, ok := forgeSetFor(995, inv); ok {
		t.Fatal("coins forged")
	}
}

func TestNeverKept187(t *testing.T) {
	p, _ := testPlayer()
	p.SetItemDefinitions(fakeDefs{names: map[int]string{
		1: "Chronicle", 2: "Twisted dragon trophy", 3: "Coins",
	}})
	if !isNeverKept(p, game.NewItem(1, 1)) || !isNeverKept(p, game.NewItem(2, 1)) {
		t.Fatal("never-kept names missed")
	}
	if isNeverKept(p, game.NewItem(3, 1)) {
		t.Fatal("coins never kept")
	}
	event := &plugins.PlayerDeathItemDropEvent{
		Player: p, Item: game.NewItem(1, 1), ShouldDropItems: true,
	}
	neverKeptLost(event)
	if !event.Handled {
		t.Fatal("chronicle not destroyed")
	}
	event.Handled = false
	event.Kept = true
	neverKeptLost(event)
	if event.Handled {
		t.Fatal("kept chronicle destroyed")
	}
}

type untradeableDefs struct{ fakeDefs }

func (untradeableDefs) IsTradeable(int) bool { return false }

func TestQuestRewardDeathCoins187(t *testing.T) {
	p, _ := testPlayer()
	killer, _ := testPlayer()
	p.SetItemDefinitions(untradeableDefs{})
	event := &plugins.PlayerDeathItemDropEvent{
		Player: p, Killer: killer, Item: game.NewItem(7462, 1),
		ShouldDropItems: true,
	}
	questRewardToCoins(event)
	if !event.Handled || len(event.ExtraDrops) != 1 ||
		event.ExtraDrops[0].ID() != 995 || event.ExtraDrops[0].Amount() != 78000 {
		t.Fatalf("barrows gloves: %+v", event)
	}
	event2 := &plugins.PlayerDeathItemDropEvent{
		Player: p, Item: game.NewItem(10887, 1), ShouldDropItems: true,
	}
	questRewardToCoins(event2)
	if event2.Handled {
		t.Fatal("anchor converted with no killer")
	}
}

func TestEternalCrystal187(t *testing.T) {
	p, fs := testPlayer()
	if eternalDestination(p, 1) != "lletya" || eternalDestination(p, 2) != "prifddinas" {
		t.Fatal("default destinations wrong")
	}
	if !eternalToggle(&plugins.PluginItemActionEvent{Player: p}) {
		t.Fatal("toggle refused")
	}
	if eternalDestination(p, 1) != "prifddinas" {
		t.Fatal("toggled destination wrong")
	}
	if !fs.has("default to Prifddinas") {
		t.Fatalf("toggle message missing: %v", fs.messages)
	}
	pinRand187(t, 0.5)
	if tile := eternalTile("prifddinas"); tile != eternalPrifddinasTile {
		t.Fatalf("prif tile = %v", tile)
	}
}

func TestChronicle187(t *testing.T) {
	p, fs := testPlayer()
	p.Inventory().Adds(teleportCardID, 3)
	if !chronicleCharge(&plugins.PluginItemOnItemEvent{Player: p}) {
		t.Fatal("charge refused")
	}
	if chronicleCharges(p) != 3 || p.Inventory().GetAmount(teleportCardID) != 0 {
		t.Fatalf("charges = %d", chronicleCharges(p))
	}
	if !fs.has("add 3 charges") {
		t.Fatalf("charge message: %v", fs.messages)
	}
	chronicleCheck(&plugins.PluginItemActionEvent{Player: p})
	if !fs.has("3 charges left") {
		t.Fatalf("check message: %v", fs.messages)
	}
	if format187(1000) != "1,000" || chronicleLandingMessage(1) == "" {
		t.Fatal("formatting")
	}
}

func TestEmblems187(t *testing.T) {
	if id, ok := downgradedEmblem(12748); !ok || id != 12746 {
		t.Fatalf("tier2 = %d,%v", id, ok)
	}
	if id, ok := downgradedEmblem(12756); !ok || id != 12755 {
		t.Fatalf("tier10 = %d,%v", id, ok)
	}
	if _, ok := downgradedEmblem(12746); ok {
		t.Fatal("tier1 downgraded")
	}
	p, _ := testPlayer()
	killer, kfs := testPlayer()
	killer.SetItemDefinitions(fakeDefs{names: map[int]string{12755: "Mysterious emblem (tier 9)"}})
	event := &plugins.PlayerDeathItemDropEvent{
		Player: p, Killer: killer, Item: game.NewItem(12756, 1),
		ShouldDropItems: true,
	}
	emblemDeathDrop(event)
	if !event.Handled || len(event.ExtraDrops) != 1 || event.ExtraDrops[0].ID() != 12755 {
		t.Fatalf("emblem drop: %+v", event)
	}
	if !kfs.has("dropped a Mysterious emblem") {
		t.Fatalf("killer message: %v", kfs.messages)
	}
}

func TestBartenders187(t *testing.T) {
	p, _ := testPlayer()
	p.Inventory().Adds(coinsID187, 2)
	event := &game.NpcDialogueActionEvent{
		Player: p, StepID: "-P7usW", Action: "receive",
		Pages: []game.TranscriptPageRef{{Page: "Bartender (Blue Moon Inn)"}},
	}
	bartenderBuyDrink(event)
	if !event.Handled || p.Inventory().GetAmount(1917) != 1 ||
		p.Inventory().GetAmount(coinsID187) != 0 {
		t.Fatalf("beer purchase: handled=%v inv beer=%d coins=%d",
			event.Handled, p.Inventory().GetAmount(1917), p.Inventory().GetAmount(coinsID187))
	}
	condition := &plugins.NpcDialogueConditionEvent{
		Text: "If the player has at least two coins in their inventory:",
	}
	condition.Player = p
	condition.Pages = []plugins.NpcDialoguePage{{Page: "Bartender (Blue Moon Inn)"}}
	if answer := bartenderCoinsCondition(condition); answer == nil || *answer {
		t.Fatalf("coin condition = %v", answer)
	}
}

func TestSignposts187(t *testing.T) {
	if _, ok := signpostAt(3235, 3228, 0); !ok {
		t.Fatal("Lumbridge west post missing")
	}
	if _, ok := signpostAt(3200, 3200, 0); ok {
		t.Fatal("phantom post")
	}
}

func TestPlayerOnlineTimer187(t *testing.T) {
	p, _ := testPlayer()
	now := int64(1_000_000)
	old := nowMs187
	nowMs187 = func() int64 { return now }
	t.Cleanup(func() { nowMs187 = old })
	onlineStart(p)
	now += 90_500
	onlineFold(p)
	if got := attrNumber(p.GetAttribute(onlineLifetimeAttr)); got != 90 {
		t.Fatalf("lifetime = %d, want 90", got)
	}
	query := map[string]any{"player": p}
	answerLifetimeSeconds(query)
	if query["seconds"] != 90 {
		t.Fatalf("lifetime answer = %v", query["seconds"])
	}
	now += 2_000
	onlineEnd(p)
	if got := attrNumber(p.GetAttribute(onlineLifetimeAttr)); got != 92 {
		t.Fatalf("lifetime after logout = %d, want 92", got)
	}
}

func TestTyssCondition187(t *testing.T) {
	p, _ := testPlayer()
	event := &plugins.NpcDialogueConditionEvent{StepID: tyssNotOnStep}
	event.Player = p
	event.NpcID = tyssNPCID
	if answer := tyssCondition(event); answer == nil || !*answer {
		t.Fatalf("not-on condition = %v", answer)
	}
	event.StepID = "other"
	if answer := tyssCondition(event); answer != nil {
		t.Fatal("foreign step answered")
	}
}

func TestRuniteGolem187(t *testing.T) {
	npc := game.NewNPC(runiteGolemID, game.Location{X: 3100, Y: 3600})
	event := &plugins.NpcDeathEvent{NPC: npc}
	runiteGolemDied(event)
	if event.Remains == nil || event.Remains.Ticks != 100 ||
		event.Remains.RespawnTicks != 500 || npc.ContentID() != runiteRockID {
		t.Fatalf("remains = %+v content = %d", event.Remains, npc.ContentID())
	}
}

func TestHarmonisedDismantle187(t *testing.T) {
	p, fs := testPlayer()
	p.Inventory().SetItem(0, game.NewItem(harmonisedStaffID, 1))
	if !dismantleHarmonised(&plugins.PluginItemActionEvent{Player: p, Slot: 0}) {
		t.Fatal("dismantle refused")
	}
	if p.Inventory().ItemAt(0).ID() != nightmareStaffID ||
		p.Inventory().GetAmount(harmonisedOrbID) != 1 {
		t.Fatal("dismantle result wrong")
	}
	if !fs.has("remove the orb") {
		t.Fatalf("message: %v", fs.messages)
	}
}

func TestMonsterInspectSpell187(t *testing.T) {
	p, _ := testPlayer()
	spell := &monsterInspectSpell{level: 1, runes: []struct{ id, amount int }{{556, 1}}}
	if spell.CanCast(p, false) {
		t.Fatal("cast without runes")
	}
	p.Inventory().Adds(556, 1)
	if !spell.CanCast(p, true) || p.Inventory().GetAmount(556) != 0 {
		t.Fatal("consume failed")
	}
	if spell.BaseExperience() != 30 {
		t.Fatal("xp")
	}
}

func TestAvernicInspect187(t *testing.T) {
	p, fs := testPlayer()
	if !inspectAvernicHilt(&plugins.PluginItemActionEvent{Player: p}) ||
		!fs.has("parrying dagger") {
		t.Fatalf("inspect: %v", fs.messages)
	}
	p.Inventory().SetItem(3, game.NewItem(avernicHiltID, 1))
	if plainSlot187(p, avernicHiltID) != 3 {
		t.Fatal("plain slot")
	}
}
