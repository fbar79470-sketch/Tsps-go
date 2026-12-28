package consumables

// Potion tests: the seed-cache name round-trip for the
// generated ids, the drink flow (lines, doses, smash,
// refusal order), pour/divide/combine, the empty vessel,
// the health-orb cure, the Lunar share contract, the
// register seams, and effect spot checks.

import (
	"encoding/json"
	"os"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/content/lunar"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// TestPotionSeedCacheNames: every generated id's cache
// name matches the transcribed display name, and the
// registry loads whole.
func TestPotionSeedCacheNames(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent: %v", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	var mismatches []string
	for id, want := range potionItemNames {
		def := defs.GetItem(id)
		if def == nil {
			mismatches = append(mismatches, "missing")
			t.Errorf("id %d (%q): no cache definition", id, want)
			continue
		}
		if def.Name != want {
			mismatches = append(mismatches, want)
			t.Errorf("id %d: cache name %q, want %q", id, def.Name, want)
		}
	}
	tables, err := LoadFromCache(defs, false)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	t.Logf("potionEntries=%d potionGroups=%d", len(tables.potionByID), len(tables.potions))
	// The live-leg supplies resolve.
	for _, key := range []string{"SUPER_COMBAT_POTION_4_", "PRAYER_POTION_4_", "STAMINA_POTION_4_", "ANTIFIRE_POTION_4_", "SUPER_ANTIFIRE_POTION_4_"} {
		id := itemID(key)
		if tables.entryFor(id) == nil {
			t.Errorf("%s (%d) is not a registered potion", key, id)
		}
		t.Logf("%s = %d", key, id)
	}
	// Dose families: the enum family of super combat, and
	// the registered-chain fallback of Guthix rest.
	family := tables.doseFamilies[itemID("SUPER_COMBAT_POTION_4_")]
	if family == nil || family.doses != 4 || family.max != 4 || family.byDose[0] != itemID("VIAL") {
		t.Errorf("super combat family = %+v, want doses/max 4, empty vial", family)
	}
	guthix := tables.doseFamilies[itemID("GUTHIX_REST_4_")]
	if guthix == nil || guthix.byDose[0] != itemID("EMPTY_CUP") {
		t.Errorf("guthix rest family = %+v, want the chain fallback with EMPTY_CUP", guthix)
	}
	// Every registered dose item has a cache name in the
	// tables (the drink line reads it).
	for id := range tables.potionByID {
		if tables.nameByID[id] == "" {
			t.Errorf("potion id %d has no recorded cache name", id)
		}
	}
}

// TestDrinkLinesRoundTrip: the transcribed drink lines
// against the upstream JSON (hash-pinned).
func TestDrinkLinesRoundTrip(t *testing.T) {
	data, err := os.ReadFile(upstreamItems + "/data/potion-drink-lines.json")
	if err != nil {
		t.Skipf("upstream potion-drink-lines.json absent: %v", err)
	}
	var doc struct {
		Lines map[string]string `json:"lines"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decoding drink lines: %v", err)
	}
	lines := doc.Lines
	if len(lines) != 44 || len(drinkLines) != 44 {
		t.Fatalf("drink lines: upstream %d, table %d, want 44/44", len(lines), len(drinkLines))
	}
	for key, want := range lines {
		if drinkLines[key] != want {
			t.Errorf("drink line %q = %q, want %q", key, drinkLines[key], want)
		}
	}
}

// TestRegistryShape: the registry holds every TS
// registration family (spot checks by name).
func TestRegistryShape(t *testing.T) {
	h := newHarness(t)
	names := map[string]int{}
	for _, potion := range h.s.tables.potions {
		names[potion.name]++
	}
	for _, want := range []string{
		"Beer", "Cider", "Keg of beer", "Karamjan rum", "Vodka", "Barnacle blaster",
		"Blackbird red", "Cup of tea", "Moonlight mead", "Slayer's respite",
		"Attack potion", "Super combat potion", "Rank frothy potion", "Jar of congealed blood",
		"Prayer potion", "Prayer regeneration potion", "Super restore", "Saradomin brew",
		"Guthix rest", "Egniol potion", "Stamina potion", "Antipoison", "Sanfew serum",
		"Anti-venom+", "Antifire potion", "Super antifire", "Antipoison mix", "Stamina mix",
		"Moonlight potion", "Divine super combat potion", "Overload (+)", "Ancient brew",
		"Menaphite remedy", "Relicym's balm", "Attack mix", "Zamorak mix", "Ancient mix",
		"Elder (-)", "Elder", "Elder (+)", "Overload (+) (Chambers of Xeric)", "Antipoison potion",
	} {
		if names[want] == 0 {
			t.Errorf("registration %q missing", want)
		}
	}
	if names["House ale"] != 10 {
		t.Errorf("House ale registrations = %d, want 10", names["House ale"])
	}
	if names["Cup of tea"] != 3 {
		t.Errorf("Cup of tea registrations = %d, want 3", names["Cup of tea"])
	}
	t.Logf("potionGroups=%d potionEntries=%d", len(h.s.tables.potions), len(h.s.tables.potionByID))
}

// TestDrinkSuperCombat: the plain drink — line, boosts,
// replacement, doses-left, timers, the drunk event.
func TestDrinkSuperCombat(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, itemID("SUPER_COMBAT_POTION_4_"))
	if !h.drink(p, slot) {
		t.Fatal("drink not handled")
	}
	if !sess.hasSpam("You drink some of your super combat potion.") {
		t.Errorf("typed = %v, want the drink line", sess.typed)
	}
	if !sess.hasSpam("You have 3 doses of potion left.") {
		t.Errorf("typed = %v, want the doses-left line", sess.typed)
	}
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		if got := current(p, skill); got != 118 {
			t.Errorf("%s = %d, want 118 (99+5+floor(99*0.15))", skillName(skill), got)
		}
	}
	if got := itemAt(p, slot); got != itemID("SUPER_COMBAT_POTION_3_") {
		t.Errorf("replacement = %d, want (3) %d", got, itemID("SUPER_COMBAT_POTION_3_"))
	}
	if !p.GetTimers().Has(game.TimerKeyPotion) || !p.GetTimers().Has(game.TimerKeyFood) {
		t.Error("POTION/FOOD timers not registered")
	}
	if !sess.hasSound(2401) {
		t.Errorf("sounds = %v, want 2401", sess.sounds)
	}
	if anim := p.Animation(); anim == nil || anim.ID != drinkAnimation {
		t.Errorf("animation = %v, want %d", anim, drinkAnimation)
	}
	events := h.emittedFind("potions:drunk")
	if len(events) != 1 {
		t.Fatalf("potions:drunk = %d, want 1", len(events))
	}
	if ev := events[0].(*PotionsDrunkEvent); ev.Name != "Super combat potion" || ev.ItemID != itemID("SUPER_COMBAT_POTION_4_") {
		t.Errorf("potions:drunk = %+v", ev)
	}
	// The potion timer silently blocks a second drink.
	if !h.drink(p, slot) {
		t.Error("timer-blocked drink should claim the click")
	}
	if got := itemAt(p, slot); got != itemID("SUPER_COMBAT_POTION_3_") {
		t.Errorf("replacement after blocked drink = %d, want unchanged (3)", got)
	}
}

// TestDrinkLastDoseAndSmash: the finished line, the vial,
// and the barcrawl smash.
func TestDrinkLastDoseAndSmash(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, itemID("SUPER_COMBAT_POTION_1_"))
	h.drink(p, slot)
	if got := itemAt(p, slot); got != itemID("VIAL") {
		t.Errorf("replacement = %d, want vial %d", got, itemID("VIAL"))
	}
	if !sess.hasSpam("You have finished your potion.") {
		t.Errorf("typed = %v, want the finished line", sess.typed)
	}

	p2, sess2 := h.player("bob")
	maxed(p2)
	sess2.varbits[autoSmashVialsVarbit] = 1
	slot = give(t, p2, itemID("SUPER_COMBAT_POTION_1_"))
	h.drink(p2, slot)
	if got := itemAt(p2, slot); got != -1 {
		t.Errorf("replacement = %d, want empty (smashed)", got)
	}
	if !sess2.hasSpam("You quickly smash the empty vial using the trick a Barbarian taught you.") {
		t.Errorf("typed = %v, want the smash line", sess2.typed)
	}
}

// TestDrinkRefusalOrder: permission refusals in TS
// order, then timer, then canUse.
func TestDrinkRefusalOrder(t *testing.T) {
	// canDrink gate first.
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	deny := false
	h.canDrinkAnswer = &deny
	slot := give(t, p, itemID("SUPER_COMBAT_POTION_4_"))
	h.drink(p, slot)
	if !sess.hasMessage("You cannot use potions here.") {
		t.Errorf("messages = %v, want the gate refusal", sess.messages)
	}

	// Blighted potion outside the allowed places.
	h2 := newHarness(t)
	p2, sess2 := h2.player("bob")
	maxed(p2)
	slot = give(t, p2, itemID("BLIGHTED_SUPER_RESTORE_4_"))
	h2.drink(p2, slot)
	if !sess2.hasMessage("The blighted potion can be used only in the Wilderness.") {
		t.Errorf("messages = %v, want the blighted refusal", sess2.messages)
	}
	h2.s.tables.pvpWorld = true
	h2.drink(p2, slot)
	if got := itemAt(p2, slot); got != itemID("BLIGHTED_SUPER_RESTORE_3_") {
		t.Errorf("replacement = %d, want blighted (3)", got)
	}

	// Area: a gourd outside the raid.
	h3 := newHarness(t)
	p3, sess3 := h3.player("carol")
	maxed(p3)
	slot = give(t, p3, 20916) // Elder (-) (4)
	h3.drink(p3, slot)
	if !sess3.hasMessage("You can only sip this potion while inside the Chambers of Xeric.") {
		t.Errorf("messages = %v, want the raid refusal", sess3.messages)
	}
	h3.areaInside[raidArea] = true
	h3.drink(p3, slot)
	if got := current(p3, game.SkillAttack); got != 112 {
		t.Errorf("Attack = %d, want 112 (99+4+floor(99*0.1))", got)
	}

	// Food permission: Saradomin brew with canEat denied.
	h4 := newHarness(t)
	p4, sess4 := h4.player("dave")
	maxed(p4)
	h4.canEatAnswer = &deny
	slot = give(t, p4, itemID("SARADOMIN_BREW_4_"))
	h4.drink(p4, slot)
	if !sess4.hasMessage("You cannot eat here.") {
		t.Errorf("messages = %v, want the food-permission refusal", sess4.messages)
	}

	// validate-drink.
	h5 := newHarness(t)
	p5, sess5 := h5.player("erin")
	maxed(p5)
	h5.validateDrink = func(req *PotionsValidateDrinkRequest) {
		req.Allowed = false
		req.Message = "Not during the duel."
	}
	slot = give(t, p5, itemID("SUPER_COMBAT_POTION_4_"))
	h5.drink(p5, slot)
	if !sess5.hasMessage("Not during the duel.") {
		t.Errorf("messages = %v, want the validate refusal", sess5.messages)
	}

	// Stun beats canUse; canUse speaks last. (The plain
	// Overload (+) registration claims the CoX gourd ids
	// and is shadowed by the gourd registration, in TS
	// as here: outside the raid the area refusal wins.)
	h6 := newHarness(t)
	p6, sess6 := h6.player("frank")
	maxed(p6)
	setCurrent(p6, game.SkillHitpoints, 50)
	slot = give(t, p6, itemID("OVERLOAD_4__5"))
	h6.drink(p6, slot)
	if !sess6.hasMessage("You can only sip this potion while inside the Chambers of Xeric.") {
		t.Errorf("messages = %v, want the shadowing area refusal", sess6.messages)
	}
	h6.areaInside[raidArea] = true
	p6.GetTimers().Registers(game.TimerKeyStun, 5)
	h6.drink(p6, slot)
	if !sess6.hasMessage("You're currently stunned and cannot use potions.") {
		t.Errorf("messages = %v, want the stun refusal", sess6.messages)
	}
	p6.GetTimers().Cancel(game.TimerKeyStun)
	h6.drink(p6, slot)
	if !sess6.hasMessage("You need more than 50 Hitpoints to drink this potion.") {
		t.Errorf("messages = %v, want the canUse refusal", sess6.messages)
	}

	// Divine canUse has its own line.
	p7, sess7 := h6.player("grace")
	maxed(p7)
	setCurrent(p7, game.SkillHitpoints, 10)
	slot = give(t, p7, itemID("DIVINE_SUPER_ATTACK_POTION_4_"))
	h6.drink(p7, slot)
	if !sess7.hasMessage("You need more than 10 hitpoints to survive the power of a divine potion.") {
		t.Errorf("messages = %v, want the divine refusal", sess7.messages)
	}
}

// TestDrinkFromLaterOp: Karamjan rum drinks on its sixth
// op, not the first.
func TestDrinkFromLaterOp(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)
	slot := give(t, p, itemID("KARAMJAN_RUM"))
	ev := &plugins.PluginItemActionEvent{Player: p, ItemID: itemID("KARAMJAN_RUM"), Slot: slot, ClickType: 1}
	h.s.drinkFromLaterOp(ev)
	if ev.Handled || itemAt(p, slot) == -1 {
		t.Error("first op must not drink the rum")
	}
	ev.ClickType = 6
	h.s.drinkFromLaterOp(ev)
	if !ev.Handled {
		t.Fatal("sixth op did not drink the rum")
	}
	if got := current(p, game.SkillHitpoints); got != 55 {
		t.Errorf("HP = %d, want 55 (50+5)", got)
	}
	if !sess.hasSpam("You drink the rum. You feel slightly reinvigorated...") {
		t.Errorf("typed = %v, want the rum line", sess.typed)
	}
	if itemAt(p, slot) != -1 {
		t.Error("rum should leave nothing")
	}
}

// pourEvent builds an item-on-item event.
func pourEvent(p *game.Player, usedSlot, withSlot int) *plugins.PluginItemOnItemEvent {
	return &plugins.PluginItemOnItemEvent{
		Player:           p,
		UsedItemID:       itemAt(p, usedSlot),
		UsedWithItemID:   itemAt(p, withSlot),
		UsedItemSlot:     usedSlot,
		UsedWithItemSlot: withSlot,
	}
}

// TestPourDivideCombine: dividing into the empty vessel,
// combining, the full-target no-op, and preset refusals.
func TestPourDivideCombine(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	four := give(t, p, itemID("SUPER_COMBAT_POTION_4_"))
	vial := give(t, p, itemID("VIAL"))
	ev := pourEvent(p, four, vial)
	h.s.pourPotion(ev)
	if !ev.Handled {
		t.Fatal("divide not handled")
	}
	if itemAt(p, four) != itemID("SUPER_COMBAT_POTION_2_") || itemAt(p, vial) != itemID("SUPER_COMBAT_POTION_2_") {
		t.Errorf("divide = %d/%d, want (2)/(2)", itemAt(p, four), itemAt(p, vial))
	}
	if !sess.hasSpam("You divide the liquid between the vessels.") {
		t.Errorf("typed = %v, want the divide line", sess.typed)
	}
	if !sess.hasSound(2401) {
		t.Errorf("sounds = %v, want the pour sound", sess.sounds)
	}

	// Combine (2) into (2): both move to (4) + vial.
	ev = pourEvent(p, four, vial)
	h.s.pourPotion(ev)
	if itemAt(p, four) != itemID("VIAL") || itemAt(p, vial) != itemID("SUPER_COMBAT_POTION_4_") {
		t.Errorf("combine = %d/%d, want vial/(4)", itemAt(p, four), itemAt(p, vial))
	}
	if !sess.hasSpam("You have combined the liquid into four doses.") {
		t.Errorf("typed = %v, want the combine line", sess.typed)
	}

	// Divide (3): the larger half stays.
	p2, _ := h.player("bob")
	maxed(p2)
	three := give(t, p2, itemID("SUPER_COMBAT_POTION_3_"))
	vial = give(t, p2, itemID("VIAL"))
	h.s.pourPotion(pourEvent(p2, vial, three)) // empty on potion divides too
	if itemAt(p2, three) != itemID("SUPER_COMBAT_POTION_2_") || itemAt(p2, vial) != itemID("SUPER_COMBAT_POTION_1_") {
		t.Errorf("divide (3) = %d/%d, want (2)/(1)", itemAt(p2, three), itemAt(p2, vial))
	}

	// Full target: handled, nothing moves, no line.
	p3, sess3 := h.player("carol")
	maxed(p3)
	one := give(t, p3, itemID("SUPER_COMBAT_POTION_1_"))
	four = give(t, p3, itemID("SUPER_COMBAT_POTION_4_"))
	ev = pourEvent(p3, one, four)
	h.s.pourPotion(ev)
	if !ev.Handled {
		t.Error("full-target pour should claim the click")
	}
	if itemAt(p3, one) != itemID("SUPER_COMBAT_POTION_1_") || len(sess3.typed) != 0 {
		t.Errorf("full-target pour moved liquid or spoke: %d %v", itemAt(p3, one), sess3.typed)
	}

	// Preset marks: pouring marked into unmarked refuses.
	p4, sess4 := h.player("dave")
	maxed(p4)
	src := give(t, p4, itemID("SUPER_COMBAT_POTION_2_"))
	dst := give(t, p4, itemID("SUPER_COMBAT_POTION_1_"))
	p4.Inventory().SetItem(src, game.NewItemWithMeta(itemID("SUPER_COMBAT_POTION_2_"), 1,
		map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}))
	h.s.pourPotion(pourEvent(p4, src, dst))
	if !sess4.hasMessage(presetRefusal) {
		t.Errorf("messages = %v, want the preset refusal", sess4.messages)
	}
	if itemAt(p4, src) != itemID("SUPER_COMBAT_POTION_2_") {
		t.Error("preset-refused pour moved liquid")
	}
	// Dividing a preset potion into an unmarked vial is
	// allowed: both halves keep the marks.
	vial = give(t, p4, itemID("VIAL"))
	h.s.pourPotion(pourEvent(p4, src, vial))
	if itemAt(p4, src) != itemID("SUPER_COMBAT_POTION_1_") || itemAt(p4, vial) != itemID("SUPER_COMBAT_POTION_1_") {
		t.Errorf("preset divide = %d/%d, want (1)/(1)", itemAt(p4, src), itemAt(p4, vial))
	}
	if _, ok := p4.Inventory().Get(vial).GetMetaValue(game.ItemPresetMeta); !ok {
		t.Error("divided half lost the preset mark")
	}
}

// TestEmptyVessel: Empty on a potion and on a filled
// vial.
func TestEmptyVessel(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, itemID("SUPER_COMBAT_POTION_2_"))
	ev := &plugins.PluginItemActionEvent{Player: p, ItemID: itemID("SUPER_COMBAT_POTION_2_"), Slot: slot, ClickType: 2}
	h.s.emptyVessel(ev)
	if !ev.Handled || itemAt(p, slot) != itemID("VIAL") {
		t.Errorf("empty = handled %v item %d, want the vial", ev.Handled, itemAt(p, slot))
	}
	if !sess.hasSpam("You empty the vial.") {
		t.Errorf("typed = %v, want the empty line", sess.typed)
	}
	// A filled vial empties to a vial.
	water := -1
	for id := range h.s.tables.emptyableVials {
		water = id
		break
	}
	slot = give(t, p, water)
	ev = &plugins.PluginItemActionEvent{Player: p, ItemID: water, Slot: slot, ClickType: 1}
	h.s.emptyVessel(ev)
	if itemAt(p, slot) != itemID("VIAL") {
		t.Errorf("vial of water emptied to %d, want vial", itemAt(p, slot))
	}
}

// TestCureFromHealthOrb: strongest treatment, then the
// least-dosed vessel; the parasite priority; the fallback.
func TestCureFromHealthOrb(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	// Not poisoned: nothing happens.
	give(t, p, itemID("ANTIPOISON_4_"))
	h.s.cureFromHealthOrb(p)
	if len(sess.messages) != 0 {
		t.Errorf("messages = %v, want none", sess.messages)
	}
	// Poisoned: superantipoison (2) beats antipoison (1).
	p.SetPoisonDamage(20)
	superSlot := give(t, p, itemID("SUPERANTIPOISON_2_"))
	give(t, p, itemID("ANTIPOISON_4_"))
	give(t, p, itemID("ANTIPOISON_1_"))
	h.s.cureFromHealthOrb(p)
	if itemAt(p, superSlot) != itemID("SUPERANTIPOISON_1_") {
		t.Errorf("superantipoison slot = %d, want (1) after the cure drink", itemAt(p, superSlot))
	}
	if p.IsPoisoned() {
		t.Error("still poisoned after the cure")
	}
	// No cure carried: the fallback line.
	p2, sess2 := h.player("bob")
	maxed(p2)
	p2.SetPoisonDamage(20)
	h.s.cureFromHealthOrb(p2)
	if !sess2.hasMessage("You haven't got anything capable of curing your poison.") {
		t.Errorf("messages = %v, want the fallback line", sess2.messages)
	}
	// Parasite: balm first, then Sanfew.
	h.parasiteActive = true
	p3, _ := h.player("carol")
	maxed(p3)
	sanfew := give(t, p3, itemID("SANFEW_SERUM_4_"))
	balm := give(t, p3, itemID("RELICYMS_BALM_2_"))
	h.s.cureFromHealthOrb(p3)
	if itemAt(p3, balm) != itemID("RELICYMS_BALM_1_") {
		t.Errorf("balm slot = %d, want (1) (balm first)", itemAt(p3, balm))
	}
	if itemAt(p3, sanfew) != itemID("SANFEW_SERUM_4_") {
		t.Error("sanfew drunk despite the balm")
	}
}

// TestPotionShare: the Lunar share contract.
func TestPotionShare(t *testing.T) {
	h := newHarness(t)
	caster, _ := h.player("alice")
	maxed(caster)
	target1, sess1 := h.player("bob")
	maxed(target1)
	target2, _ := h.player("carol")
	maxed(target2)
	slot := give(t, caster, itemID("SUPER_COMBAT_POTION_4_"))
	request := &lunar.PotionShareRequest{
		Player: caster, Slot: slot, Kind: "boost",
		Targets: []*game.Player{target1, target2},
	}
	h.hub.EmitCustomEvent("potions:share", request)
	if !request.Valid || request.Apply == nil {
		t.Fatalf("share invalid: %+v", request)
	}
	request.Apply()
	if got := current(target1, game.SkillAttack); got != 118 {
		t.Errorf("target1 Attack = %d, want 118", got)
	}
	if !sess1.hasMessage("alice shares a dose of Super combat potion with you.") {
		t.Errorf("messages = %v, want the share line", sess1.messages)
	}
	if got := current(caster, game.SkillAttack); got != 118 {
		t.Errorf("caster Attack = %d, want 118 (free dose)", got)
	}
	// Two doses went to the targets; the caster's is free.
	if got := itemAt(caster, slot); got != itemID("SUPER_COMBAT_POTION_2_") {
		t.Errorf("caster potion = %d, want (2)", got)
	}
	// Wrong kind: a prayer potion on a boost share.
	slot = give(t, caster, itemID("PRAYER_POTION_4_"))
	request = &lunar.PotionShareRequest{Player: caster, Slot: slot, Kind: "boost", Targets: []*game.Player{target1}}
	h.hub.EmitCustomEvent("potions:share", request)
	if request.Valid || request.Message != "This spell can only be cast on stat-boosting potions." {
		t.Errorf("wrong-kind share = %+v", request)
	}
	// Nobody eligible.
	request = &lunar.PotionShareRequest{Player: caster, Slot: slot, Kind: "restore", Targets: nil}
	h.hub.EmitCustomEvent("potions:share", request)
	if request.Valid || request.Message != "There is nobody nearby to share your potion with." {
		t.Errorf("empty share = %+v", request)
	}
}

// TestRegisterSeams: register-copy, register, and the
// dose-family answer.
func TestRegisterSeams(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)

	copyReq := &RegisterCopyRequest{Name: "Super combat potion", Chain: []int{880001, 880002}}
	h.hub.EmitCustomEvent("potions:register-copy", copyReq)
	if !copyReq.Registered {
		t.Fatal("register-copy not registered")
	}
	h.s.tables.nameByID[880001] = "Super combat potion(2)"
	h.s.tables.nameByID[880002] = "Super combat potion(1)"
	slot := give(t, p, 880001)
	if !h.drink(p, slot) {
		t.Fatal("copy drink not handled")
	}
	if got := itemAt(p, slot); got != 880002 {
		t.Errorf("copy replacement = %d, want 880002", got)
	}
	// A second copy over a taken id refuses.
	copyReq2 := &RegisterCopyRequest{Name: "Super combat potion", Chain: []int{880001}}
	h.hub.EmitCustomEvent("potions:register-copy", copyReq2)
	if copyReq2.Registered {
		t.Error("register-copy over a taken id registered")
	}

	regReq := &RegisterRequest{
		Name:   "Test tonic",
		Chains: [][]int{{880010, 880011}},
		Effect: func(player *game.Player) { heal(player, 5, 0) },
	}
	h.hub.EmitCustomEvent("potions:register", regReq)
	if !regReq.Registered {
		t.Fatal("register not registered")
	}
	for i := 0; i < 3; i++ {
		h.tick(p)
	}
	setCurrent(p, game.SkillHitpoints, 50)
	slot = give(t, p, 880010)
	h.drink(p, slot)
	if got := current(p, game.SkillHitpoints); got != 55 {
		t.Errorf("HP = %d, want 55 (content potion heal)", got)
	}

	familyReq := &DoseFamilyRequest{ItemID: itemID("SUPER_COMBAT_POTION_3_")}
	h.hub.EmitCustomEvent("potions:dose-family", familyReq)
	if familyReq.Family == nil || familyReq.Family.Doses != 3 || familyReq.Family.Max != 4 {
		t.Errorf("dose family = %+v, want doses 3 max 4", familyReq.Family)
	}
	emptyReq := &DoseFamilyRequest{ItemID: itemID("VIAL")}
	h.hub.EmitCustomEvent("potions:dose-family", emptyReq)
	if emptyReq.Family != nil {
		t.Error("the empty vial answered a dose family")
	}
}

// TestEffectSpotChecks: prayer restores and the bonus,
// brews, antipoison conversion, antifire, beer, the keg,
// tea, and the moonlight potion.
func TestEffectSpotChecks(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillPrayer, 10)
	slot := give(t, p, itemID("PRAYER_POTION_4_"))
	h.drink(p, slot)
	if got := current(p, game.SkillPrayer); got != 41 {
		t.Errorf("Prayer = %d, want 41 (10+7+floor(99*0.25))", got)
	}
	// Holy wrench: 27%.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillPrayer, 10)
	give(t, p2, itemID("HOLY_WRENCH"))
	slot = give(t, p2, itemID("PRAYER_POTION_4_"))
	h.drink(p2, slot)
	if got := current(p2, game.SkillPrayer); got != 43 {
		t.Errorf("Prayer = %d, want 43 (10+7+floor(99*0.27))", got)
	}
	// Super restore: prayer 8+25%, stats restored.
	p3, _ := h.player("carol")
	maxed(p3)
	setCurrent(p3, game.SkillPrayer, 10)
	setCurrent(p3, game.SkillAttack, 50)
	slot = give(t, p3, itemID("SUPER_RESTORE_4_"))
	h.drink(p3, slot)
	if got := current(p3, game.SkillPrayer); got != 42 {
		t.Errorf("Prayer = %d, want 42 (10+8+24)", got)
	}
	if got := current(p3, game.SkillAttack); got != 82 {
		t.Errorf("Attack = %d, want 82 (50+8+floor(99*0.25))", got)
	}

	// Saradomin brew.
	p4, _ := h.player("dave")
	maxed(p4)
	setCurrent(p4, game.SkillHitpoints, 90)
	slot = give(t, p4, itemID("SARADOMIN_BREW_4_"))
	h.drink(p4, slot)
	if got := current(p4, game.SkillHitpoints); got != 106 {
		t.Errorf("HP = %d, want 106 (90+16, overheal cap 115)", got)
	}
	if got := current(p4, game.SkillDefence); got != 120 {
		t.Errorf("Defence = %d, want 120 (99+2+floor(99*0.2))", got)
	}
	if got := current(p4, game.SkillAttack); got != 88 {
		t.Errorf("Attack = %d, want 88 (99-2-floor(99*0.1))", got)
	}

	// Zamorak brew: damage floor(50*0.12)=6, prayer +9.
	p5, _ := h.player("erin")
	maxed(p5)
	setCurrent(p5, game.SkillHitpoints, 50)
	setCurrent(p5, game.SkillPrayer, 50)
	slot = give(t, p5, itemID("ZAMORAK_BREW_4_"))
	h.drink(p5, slot)
	if got := current(p5, game.SkillHitpoints); got != 44 {
		t.Errorf("HP = %d, want 44", got)
	}
	if got := current(p5, game.SkillPrayer); got != 59 {
		t.Errorf("Prayer = %d, want 59 (50+floor(99*0.1))", got)
	}

	// Antipoison on venom: conversion to severity
	// 5*lastHit-4, no immunity, no line.
	p6, sess6 := h.player("frank")
	maxed(p6)
	p6.SetPoisonDamage(12)
	p6.SetVenomed(true)
	p6.SetLastVenomDamage(12)
	slot = give(t, p6, itemID("ANTIPOISON_4_"))
	h.drink(p6, slot)
	if p6.IsVenomed() || !p6.IsPoisoned() {
		t.Errorf("venomed=%v poisoned=%v, want converted to poison", p6.IsVenomed(), p6.IsPoisoned())
	}
	if got := p6.PoisonDamage(); got != 56 {
		t.Errorf("poison severity = %d, want 56 (5*12-4)", got)
	}
	if sess6.hasSpam("It grants you immunity from poison.") {
		t.Error("conversion sent an immunity line")
	}
	// Anti-venom cures venom with its line.
	for i := 0; i < 3; i++ {
		h.tick(p6)
	}
	p6.SetVenomed(true)
	slot = give(t, p6, itemID("ANTI_VENOM_4_"))
	h.drink(p6, slot)
	if p6.IsVenomed() || p6.IsPoisoned() {
		t.Error("anti-venom did not cure")
	}
	if !sess6.hasSpam("It cures your venom.") {
		t.Errorf("typed = %v, want the venom cure line", sess6.typed)
	}

	// Antifire: tier + fire timer.
	p7, _ := h.player("grace")
	maxed(p7)
	slot = give(t, p7, itemID("ANTIFIRE_POTION_4_"))
	h.drink(p7, slot)
	if got := dragonfire.Tier(p7); got != dragonfire.TierAntifire {
		t.Errorf("dragonfire tier = %d, want %d", got, dragonfire.TierAntifire)
	}
	if got := p7.GetCombat().FireImmunityTimer().SecondsRemaining(); got <= 350 || got > 360 {
		t.Errorf("fire timer = %d, want (350,360]", got)
	}

	// Beer: heal, boost, drain, glass, lines.
	p8, sess8 := h.player("heidi")
	maxed(p8)
	setCurrent(p8, game.SkillHitpoints, 50)
	slot = give(t, p8, itemID("BEER"))
	h.drink(p8, slot)
	if got := current(p8, game.SkillHitpoints); got != 51 {
		t.Errorf("HP = %d, want 51", got)
	}
	if got := current(p8, game.SkillStrength); got != 101 {
		t.Errorf("Strength = %d, want 101", got)
	}
	if got := current(p8, game.SkillAttack); got != 93 {
		t.Errorf("Attack = %d, want 93 (99-1-floor(99*0.06))", got)
	}
	if got := itemAt(p8, slot); got != itemID("BEER_GLASS") {
		t.Errorf("leftover = %d, want beer glass", got)
	}
	if !sess8.hasSpam("You drink the beer. You feel slightly reinvigorated...") {
		t.Errorf("typed = %v, want the beer line", sess8.typed)
	}

	// Keg of beer: animation, shake, reset 50 ticks on;
	// the atmospheric varbit gates the shake.
	p9, sess9 := h.player("ivan")
	maxed(p9)
	setCurrent(p9, game.SkillHitpoints, 50)
	slot = give(t, p9, itemID("KEG_OF_BEER_2"))
	h.drink(p9, slot)
	if anim := p9.Animation(); anim == nil || anim.ID != 1330 {
		t.Errorf("animation = %v, want 1330", anim)
	}
	if len(sess9.shakes) != 1 || sess9.shakes[0] != (cameraShake{3, 0, 20, 2}) {
		t.Errorf("shakes = %v, want [{3 0 20 2}]", sess9.shakes)
	}
	if got := current(p9, game.SkillAttack); got != 45 {
		t.Errorf("Attack = %d, want 45 (99-5-floor(99*0.5))", got)
	}
	for i := 0; i < 50; i++ {
		h.tasks.Process(h.cycle + int64(i) + 1)
	}
	if sess9.resets != 1 {
		t.Errorf("camera resets = %d, want 1 after 50 ticks", sess9.resets)
	}
	p10, sess10 := h.player("judy")
	maxed(p10)
	sess10.varbits[atmosphericShakeVarbit] = 1
	slot = give(t, p10, itemID("KEG_OF_BEER_2"))
	h.drink(p10, slot)
	if len(sess10.shakes) != 0 {
		t.Errorf("shakes = %v, want none with atmospherics disabled", sess10.shakes)
	}

	// POH tea: game line then spam line, Construction +1.
	p11, sess11 := h.player("karl")
	maxed(p11)
	setLevel(p11, game.SkillConstruction, 50)
	teaID := itemID("CUP_OF_TEA_9")
	slot = give(t, p11, teaID)
	h.drink(p11, slot)
	if !sess11.hasMessage("You drink the cup of tea.") {
		t.Errorf("messages = %v, want the game tea line", sess11.messages)
	}
	if !sess11.hasSpam("You feel refreshed and ready for more building.") {
		t.Errorf("typed = %v, want the spam line", sess11.typed)
	}
	if got := current(p11, game.SkillConstruction); got != 51 {
		t.Errorf("Construction = %d, want 51", got)
	}
	if anim := p11.Animation(); anim == nil || anim.ID != 3702 {
		t.Errorf("animation = %v, want 3702", anim)
	}

	// Moonlight potion at 99 Herblore.
	p12, _ := h.player("lena")
	maxed(p12)
	setCurrent(p12, game.SkillPrayer, 10)
	slot = give(t, p12, itemID("MOONLIGHT_POTION_4_"))
	h.drink(p12, slot)
	if got := current(p12, game.SkillPrayer); got != 46 {
		t.Errorf("Prayer = %d, want 46 (10+max(24,29)+7)", got)
	}
	if got := current(p12, game.SkillAttack); got != 118 {
		t.Errorf("Attack = %d, want 118", got)
	}
	if got := current(p12, game.SkillDefence); got != 125 {
		t.Errorf("Defence = %d, want 125 (99+7+floor(99*0.2))", got)
	}
	if attrMap(p12, attrDivineState) == nil {
		t.Error("moonlight Defence was not divine-pinned at 70+ Herblore")
	}
	h.applyHits(p12)
	if got := current(p12, game.SkillHitpoints); got != 99 {
		t.Errorf("HP = %d, want 99 (no divine shock)", got)
	}
}

// TestGourdFinishedLine: the gourd's finished line is a
// game message.
func TestGourdFinishedLine(t *testing.T) {
	h := newHarness(t)
	h.areaInside[raidArea] = true
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, 20913) // Elder (-) (1)
	h.drink(p, slot)
	if !sess.hasMessage("You have finished your potion. The gourd vial disintegrates.") {
		t.Errorf("messages = %v, want the gourd line", sess.messages)
	}
	if itemAt(p, slot) != -1 {
		t.Error("gourd left something behind")
	}
}

// TestVampyriumSingleLine: the vampyrium potions send
// their one line and no doses-left line.
func TestVampyriumSingleLine(t *testing.T) {
	h := newHarness(t)
	h.areaInside["vampyrium"] = true
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, itemID("RANK_FROTHY_POTION_4_"))
	h.drink(p, slot)
	if !sess.hasSpam("You drink the rank frothy potion. You feel oddly powerful.") {
		t.Errorf("typed = %v, want the vampyrium line", sess.typed)
	}
	for _, m := range sess.typed {
		if m.message == "You have 3 doses of potion left." {
			t.Error("vampyrium potion sent a doses-left line")
		}
	}
	if got := current(p, game.SkillAttack); got != 118 {
		t.Errorf("Attack = %d, want 118", got)
	}
}
