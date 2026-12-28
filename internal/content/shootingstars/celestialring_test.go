// Celestial ring and signet tests, ported from
// server/tests/shooting-stars.test.cjs: charge levels,
// the extra-ore spend, running out, the amount prompt,
// singing the signet, and the invisible boost.
package shootingstars

import (
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ringItem builds a ring item with charges in its meta.
func ringItem(id, charges int) game.Item {
	item := game.NewItem(id, 1)
	setChargesMeta(&item, charges)
	return item
}

// ringAction builds an item-action event for the ring at
// an inventory slot.
func ringAction(p *game.Player, itemID, slot int) *plugins.PluginItemActionEvent {
	return &plugins.PluginItemActionEvent{
		Player:      p,
		InterfaceID: game.InventoryInterfaceID,
		ItemID:      itemID,
		Slot:        slot,
		ClickType:   1,
	}
}

// TestRingChargeLevels: charge, spend on extra ores,
// uncharge (TS ring test).
func TestRingChargeLevels(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("ringer")
	uncharged := fixtureID("celestial_ring")
	charged := fixtureID("celestial_ring_charged")
	p.Inventory().SetItem(0, game.NewItem(uncharged, 1))
	give(p, "star_dust", 20)

	env.s.addCharges(p, ringRef{slot: 0, itemID: uncharged}, 15)
	ring := p.Inventory().ItemAt(0)
	if ring.ID() != charged {
		t.Errorf("ring id = %d, want the charged form", ring.ID())
	}
	if got := charges(ring); got != 15 {
		t.Errorf("charges = %d, want 15", got)
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 5 {
		t.Errorf("stardust left = %d, want 5", got)
	}
	if !session.hasMessage("You add 15 stardust to the ring. It has 15 charges.") {
		t.Errorf("messages = %v", session.messages)
	}

	// Wear it: an adamantite-level ore procs and spends.
	p.Equipment().SetItem(game.RingSlot, ring)
	env.randValue = 0.05
	request := &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.s.extraOre(request)
	if len(request.Bonuses) != 1 {
		t.Errorf("bonuses = %d, want 1", len(request.Bonuses))
	}
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 14 {
		t.Errorf("charges after proc = %d, want 14", got)
	}
	// Runite spends nothing.
	request = &mining.ExtraOreRequest{Player: p, RockLevel: 85}
	env.s.extraOre(request)
	if len(request.Bonuses) != 0 {
		t.Errorf("runite bonuses = %d, want 0", len(request.Bonuses))
	}
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 14 {
		t.Errorf("charges after runite = %d, want 14", got)
	}
	// A failed roll still spends.
	env.randValue = 0.5
	request = &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.s.extraOre(request)
	if len(request.Bonuses) != 0 {
		t.Errorf("bonuses = %d, want 0", len(request.Bonuses))
	}
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 13 {
		t.Errorf("charges after miss = %d, want 13", got)
	}

	// Uncharge returns every charge as stardust.
	p.Inventory().SetItem(0, p.Equipment().ItemAt(game.RingSlot))
	p.Equipment().SetItem(game.RingSlot, game.NewItem(-1, 0))
	if !env.s.uncharge(ringAction(p, charged, 0)) {
		t.Fatal("Uncharge not claimed")
	}
	ring = p.Inventory().ItemAt(0)
	if ring.ID() != uncharged || charges(ring) != 0 {
		t.Errorf("ring after uncharge = %d/%d charges", ring.ID(), charges(ring))
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 18 {
		t.Errorf("stardust after uncharge = %d, want 18 (5 + 13)", got)
	}
	if !session.hasMessage("You remove 13 stardust from the ring.") {
		t.Errorf("messages = %v", session.messages)
	}
}

// TestSignetRunOut: the last charge turns the signet
// uncharged (TS signet test).
func TestSignetRunOut(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("signeteer")
	p.Equipment().SetItem(game.RingSlot, ringItem(fixtureID("celestial_signet_charged"), 2))
	env.randValue = 0.05
	request := &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.s.extraOre(request)
	if len(request.Bonuses) != 1 || charges(p.Equipment().ItemAt(game.RingSlot)) != 1 {
		t.Errorf("first ore: bonuses %d charges %d", len(request.Bonuses), charges(p.Equipment().ItemAt(game.RingSlot)))
	}
	env.randValue = 0.5
	request = &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.s.extraOre(request)
	if len(request.Bonuses) != 0 {
		t.Errorf("second ore bonuses = %d, want 0", len(request.Bonuses))
	}
	signet := p.Equipment().ItemAt(game.RingSlot)
	if signet.ID() != fixtureID("celestial_signet") {
		t.Errorf("signet id = %d, want the uncharged form", signet.ID())
	}
	if charges(signet) != 0 {
		t.Errorf("signet charges = %d, want 0", charges(signet))
	}
	if !session.hasMessage("Your celestial signet has run out of charges.") {
		t.Errorf("messages = %v", session.messages)
	}
	// Uncharged: no more spends.
	request = &mining.ExtraOreRequest{Player: p, RockLevel: 30}
	env.s.extraOre(request)
	if len(request.Bonuses) != 0 {
		t.Error("uncharged signet procced")
	}
}

// TestRingCheckAndPrompt: Check, the amount prompt frame,
// full and empty refusals.
func TestRingCheckAndPrompt(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("checker")
	charged := fixtureID("celestial_ring_charged")
	p.Inventory().SetItem(0, ringItem(charged, 1234))
	if !env.s.check(ringAction(p, charged, 0)) {
		t.Fatal("Check not claimed")
	}
	if !session.hasMessage("Your celestial ring has 1,234 charges.") {
		t.Errorf("messages = %v", session.messages)
	}
	// Charge arms the prompt and sends script 108.
	if !env.s.charge(ringAction(p, charged, 0)) {
		t.Fatal("Charge not claimed")
	}
	if p.GetEnteredAmountAction() == nil {
		t.Fatal("prompt not armed")
	}
	found := false
	for _, script := range session.scripts {
		if script.id == 108 {
			found = true
		}
	}
	if !found {
		t.Errorf("scripts = %v, want 108", session.scripts)
	}
	// No stardust: the refusal.
	p.GetEnteredAmountAction().Execute(10)
	if !session.hasMessage("You need stardust to charge the celestial ring.") {
		t.Errorf("messages = %v", session.messages)
	}
	// Full: 10,000 charges refuse more.
	p.Inventory().SetItem(0, ringItem(charged, RingMaxCharges))
	give(p, "star_dust", 5)
	env.s.addCharges(p, ringRef{slot: 0, itemID: charged}, 5)
	if !session.hasMessage("Your celestial ring cannot hold any more charges.") {
		t.Errorf("messages = %v", session.messages)
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 5 {
		t.Errorf("stardust spent on a full ring = %d left, want 5", got)
	}
	// Over-asking caps at the room.
	p.Inventory().SetItem(0, ringItem(charged, RingMaxCharges-3))
	env.s.addCharges(p, ringRef{slot: 0, itemID: charged}, 100)
	if got := charges(p.Inventory().ItemAt(0)); got != RingMaxCharges {
		t.Errorf("charges = %d, want %d", got, RingMaxCharges)
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 2 {
		t.Errorf("stardust left = %d, want 2", got)
	}
}

// TestEquipWhilePromptOpen: equipping the ring out of its
// slot leaves the prompt with nothing to charge; charging
// the worn ring works (TS prompt test).
func TestEquipWhilePromptOpen(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player("equipper")
	uncharged := fixtureID("celestial_ring")
	ring := game.NewItem(uncharged, 1)
	p.Inventory().SetItem(0, ring)
	give(p, "star_dust", 20)
	if !env.s.charge(ringAction(p, uncharged, 0)) {
		t.Fatal("Charge not claimed")
	}
	// Equip it: the inventory slot empties.
	p.Equipment().SetItem(game.RingSlot, ring)
	p.Inventory().SetItem(0, game.NewItem(-1, 0))
	p.GetEnteredAmountAction().Execute(15)
	if got := amountOf(p, env.s.tables.StardustID); got != 20 {
		t.Errorf("stardust = %d, want 20 (nothing spent)", got)
	}
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 0 {
		t.Errorf("worn charges = %d, want 0", got)
	}
	// Charging the worn ring itself works.
	worn := &plugins.PluginItemActionEvent{
		Player:      p,
		InterfaceID: game.EquipmentInventoryInterfaceID,
		ItemID:      uncharged,
		Slot:        game.RingSlot,
		ClickType:   1,
	}
	if !env.s.charge(worn) {
		t.Fatal("worn Charge not claimed")
	}
	p.GetEnteredAmountAction().Execute(15)
	if got := charges(p.Equipment().ItemAt(game.RingSlot)); got != 15 {
		t.Errorf("worn charges = %d, want 15", got)
	}
	if p.Equipment().ItemAt(game.RingSlot).ID() != fixtureID("celestial_ring_charged") {
		t.Error("worn ring not charged form")
	}
}

// TestRingBoost: a worn ring, charged or not, boosts the
// Mining roll level by 4 (TS boost test).
func TestRingBoost(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player("boosted")
	setLevel(p, game.SkillMining, 80)
	if got := env.s.rollMiningLevel(p); got != 80 {
		t.Errorf("roll level = %d, want 80", got)
	}
	p.Equipment().SetItem(game.RingSlot, game.NewItem(fixtureID("celestial_ring"), 1))
	if got := env.s.rollMiningLevel(p); got != 84 {
		t.Errorf("roll level with uncharged ring = %d, want 84", got)
	}
	request := &mining.LevelBoostRequest{Player: p}
	env.s.addBoost(request)
	if request.Boost != 4 {
		t.Errorf("boost = %d, want 4", request.Boost)
	}
	p.Equipment().SetItem(game.RingSlot, game.NewItem(-1, 0))
	request = &mining.LevelBoostRequest{Player: p}
	env.s.addBoost(request)
	if request.Boost != 0 {
		t.Errorf("boost without ring = %d, want 0", request.Boost)
	}
}

// TestSingSignet: the singing bowl conversion (TS singing
// test).
func TestSingSignet(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("singer")
	stock := func() {
		p.Inventory().SetItem(0, game.NewItem(fixtureID("celestial_ring"), 1))
		give(p, "elven_signet", 1)
		give(p, "star_dust", 1000)
		give(p, "prif_crystal_shard", 100)
	}
	stock()
	setLevel(p, game.SkillSmithing, 69)
	setLevel(p, game.SkillCrafting, 99)
	if problem := env.s.signetProblem(p); problem != "You need at least level 70 Smithing and Crafting to sing a celestial signet." {
		t.Errorf("problem = %q", problem)
	}
	env.s.singSignet(p)
	if got := amountOf(p, fixtureID("celestial_signet")); got != 0 {
		t.Error("signet made under level")
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 1000 {
		t.Errorf("stardust consumed under level: %d left", got)
	}
	setLevel(p, game.SkillSmithing, 70)
	if problem := env.s.signetProblem(p); problem != "" {
		t.Fatalf("problem at 70 = %q", problem)
	}
	smithingBefore := xpOf(p, game.SkillSmithing)
	craftingBefore := xpOf(p, game.SkillCrafting)
	env.s.singSignet(p)
	if got := amountOf(p, fixtureID("celestial_signet")); got != 1 {
		t.Errorf("signets = %d, want 1", got)
	}
	if got := amountOf(p, fixtureID("celestial_ring")); got != 0 {
		t.Errorf("rings left = %d, want 0", got)
	}
	if got := amountOf(p, fixtureID("elven_signet")); got != 0 {
		t.Errorf("elven signets left = %d, want 0", got)
	}
	if got := amountOf(p, env.s.tables.StardustID); got != 0 {
		t.Errorf("stardust left = %d, want 0", got)
	}
	if got := amountOf(p, env.s.tables.CrystalShardID); got != 0 {
		t.Errorf("shards left = %d, want 0", got)
	}
	if got := xpOf(p, game.SkillSmithing) - smithingBefore; got != 5000 {
		t.Errorf("Smithing XP = %d, want 5000", got)
	}
	if got := xpOf(p, game.SkillCrafting) - craftingBefore; got != 5000 {
		t.Errorf("Crafting XP = %d, want 5000", got)
	}
	if !session.hasMessage("You sing the crystal into a celestial signet.") {
		t.Errorf("messages = %v", session.messages)
	}
	// A charged ring sings into a charged signet, charges kept.
	stock()
	p.Inventory().SetItem(0, ringItem(fixtureID("celestial_ring_charged"), 42))
	env.s.singSignet(p)
	signet := p.Inventory().ItemAt(0)
	if signet.ID() != fixtureID("celestial_signet_charged") || charges(signet) != 42 {
		t.Errorf("sung signet = %d/%d charges, want charged/42", signet.ID(), charges(signet))
	}
}

// TestSingingBowlFlow: the bowl use sings after 3 ticks;
// a noted elven signet does not count.
func TestSingingBowlFlow(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("bowler")
	setLevel(p, game.SkillSmithing, 70)
	setLevel(p, game.SkillCrafting, 70)
	p.Inventory().SetItem(0, game.NewItem(fixtureID("celestial_ring"), 1))
	give(p, "cert_elven_signet", 1) // noted: does not sing
	give(p, "star_dust", 1000)
	give(p, "prif_crystal_shard", 100)
	event := &plugins.ItemOnObjectEvent{Player: p, ItemID: fixtureID("celestial_ring"), ItemSlot: 0}
	if !env.s.useOnSingingBowl(event) {
		t.Fatal("bowl use not claimed")
	}
	if !session.hasMessage("You need a celestial ring and an elven signet to sing a celestial signet.") {
		t.Errorf("messages = %v", session.messages)
	}
	if len(env.s.pendingSings) != 0 {
		t.Error("singing started with a noted signet")
	}
	give(p, "elven_signet", 1)
	if !env.s.useOnSingingBowl(event) {
		t.Fatal("bowl use not claimed")
	}
	if !session.hasSound(SingingSound) {
		t.Errorf("sounds = %v, want %d", session.sounds, SingingSound)
	}
	env.runTicks(2)
	if got := amountOf(p, fixtureID("celestial_signet")); got != 0 {
		t.Error("signet sung before 3 ticks")
	}
	env.runTicks(1)
	if got := amountOf(p, fixtureID("celestial_signet")); got != 1 {
		t.Errorf("signets after 3 ticks = %d, want 1", got)
	}
	if attributeBool(p, singingAttribute) {
		t.Error("singing attribute still set")
	}
}
