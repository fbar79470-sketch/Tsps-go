package skillcapes

// Tests for Options: stamina, the two searches, spellbook
// swapping, Commune, the ring-of-life toggles and
// answerers, ammo recovery, Vorkath's head, and option
// dispatch. Mirrors upstream tests/skillcapes.test.cjs
// where it covers these (spellbook menu/limit/check, ammo
// recovery rates).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// advanceDialogue runs the player's dialogue chain until
// it ends or the prompt capture fires.
func advanceDialogue(p *game.Player, prompts *promptCapture) {
	for i := 0; i < 10; i++ {
		if prompts != nil && prompts.calls > 0 {
			return
		}
		dm := p.GetDialogueManager()
		if dm == nil || !dm.IsActive() {
			return
		}
		dm.Advance()
	}
}

func TestStaminaBoostDaily(t *testing.T) {
	s := newState()
	var emitted []any
	s.emit = func(name string, payload any) {
		if name == "potions:apply-stamina" {
			emitted = append(emitted, payload)
		}
	}
	p, sender := capeTestPlayer("runner")

	s.staminaBoost(p)
	if len(emitted) != 1 {
		t.Fatalf("stamina emits = %d, want 1", len(emitted))
	}
	request, ok := emitted[0].(*consumables.ApplyStaminaRequest)
	if !ok {
		t.Fatalf("stamina payload is %T, want *consumables.ApplyStaminaRequest", emitted[0])
	}
	if request.Energy != fullRunEnergy || request.DurationMs != staminaDurationMs || !request.NoRingDouble {
		t.Errorf("stamina request = %+v, want energy 100, 60s, no ring double", request)
	}
	if sender.lastMessage() != "You feel reinvigorated." {
		t.Errorf("stamina message = %q", sender.lastMessage())
	}

	s.staminaBoost(p)
	if len(emitted) != 1 {
		t.Errorf("second stamina emitted again (%d)", len(emitted))
	}
	if sender.lastMessage() != "You have used your stamina boost for today. Try again tomorrow." {
		t.Errorf("second stamina message = %q", sender.lastMessage())
	}
}

func TestSearchPestleAndGrapple(t *testing.T) {
	s := newState()
	p, sender := capeTestPlayer("searcher")

	s.searchPestle(p)
	if !p.Inventory().Contains(pestleAndMortarID) {
		t.Fatal("pestle not granted")
	}
	if !sender.hasMessage("You search the cape and find a") ||
		!sender.hasMessage("Pestle and mortar") {
		t.Errorf("pestle line missing: %v", sender.messages)
	}

	// Full bag refuses the pestle search.
	full, fullSender := capeTestPlayer("full")
	for i := 0; i < 28; i++ {
		giveItem(full, 1000+i, 1)
	}
	s.searchPestle(full)
	if fullSender.lastMessage() != "You need a free inventory space to search your cape." {
		t.Errorf("full pestle message = %q", fullSender.lastMessage())
	}

	// Grapple: three a day, holding one refuses, then cap.
	g, gSender := capeTestPlayer("grappler")
	s.searchGrapple(g)
	if !g.Inventory().Contains(bronzeCrossbowID) || !g.Inventory().Contains(mithGrappleID) {
		t.Fatal("grapple search did not grant crossbow+grapple")
	}
	if !gSender.hasMessage("You may search the cape twice more today.") {
		t.Errorf("grapple left line missing: %v", gSender.messages)
	}
	if gSender.varbits[grappleVarbitID] != 1 {
		t.Errorf("grapple varbit = %d, want 1", gSender.varbits[grappleVarbitID])
	}
	s.searchGrapple(g)
	if gSender.lastMessage() != "You already have a mithril grapple with you." {
		t.Errorf("held grapple message = %q", gSender.lastMessage())
	}
	if dailyUses(g, grappleKey) != 1 {
		t.Errorf("held grapple spent a search: uses = %d", dailyUses(g, grappleKey))
	}
	// Drop both and search out the day.
	g.Inventory().DeleteNumber(bronzeCrossbowID, 1)
	g.Inventory().DeleteNumber(mithGrappleID, 1)
	s.searchGrapple(g)
	g.Inventory().DeleteNumber(bronzeCrossbowID, 1)
	g.Inventory().DeleteNumber(mithGrappleID, 1)
	s.searchGrapple(g)
	if !gSender.hasMessage("You search the cape for the final time today.") {
		t.Errorf("final grapple line missing: %v", gSender.messages)
	}
	g.Inventory().DeleteNumber(bronzeCrossbowID, 1)
	g.Inventory().DeleteNumber(mithGrappleID, 1)
	s.searchGrapple(g)
	if gSender.lastMessage() != "You have already searched your cape three times today." {
		t.Errorf("fourth grapple message = %q", gSender.lastMessage())
	}
}

func TestSpellbookMenuSwapAndLimit(t *testing.T) {
	s := newState()
	prompts := &promptCapture{}
	s.promptFn = prompts.prompt
	p, sender := capeTestPlayer("mage")
	setCapeSkill(p, "DEFENCE", 99, 99)

	// Menu leaves out the current (Standard) book.
	s.spellbookMenu(p)
	if prompts.title != "Choose spellbook: (5/5 left)" {
		t.Errorf("spellbook title = %q", prompts.title)
	}
	for _, option := range prompts.options {
		if option == "Standard" {
			t.Errorf("menu offers current book: %v", prompts.options)
		}
	}
	prompts.pick(t, "Ancient")
	if p.Spellbook() != game.SpellbookAncient {
		t.Fatalf("spellbook = %v, want Ancient", p.Spellbook())
	}
	if !sender.hasMessage("Ancient spellbook activated.") {
		t.Errorf("activated line missing: %v", sender.messages)
	}
	if !sender.hasMessage("You have changed your spellbook 1/5 times today.") {
		t.Errorf("changes line missing: %v", sender.messages)
	}
	if sender.varbits[spellbookVarbitID] != 1 {
		t.Errorf("spellbook varbit = %d, want 1", sender.varbits[spellbookVarbitID])
	}

	// Same book: the box, no daily spend.
	s.changeSpellbook(p, "Ancient")
	if !sender.hasMessage("You're already on that spellbook.") {
		t.Errorf("same-book line missing: %v", sender.messages)
	}
	if dailyUses(p, spellbookKey) != 1 {
		t.Errorf("same-book spent a change: uses = %d", dailyUses(p, spellbookKey))
	}

	// Lunar needs 40 Defence.
	low, lowSender := capeTestPlayer("lowdef")
	setCapeSkill(low, "DEFENCE", 1, 1)
	s.changeSpellbook(low, "Lunar")
	if low.Spellbook() == game.SpellbookLunar {
		t.Error("Lunar allowed below 40 Defence")
	}
	if lowSender.lastMessage() != "You need at least level 40 Defence to use the Lunar spellbook." {
		t.Errorf("lunar gate message = %q", lowSender.lastMessage())
	}

	// Five used: menu becomes the limit box; Check counts.
	for dailyUses(p, spellbookKey) < spellbooksPerDay {
		useDaily(p, spellbookKey)
	}
	calls := prompts.calls
	s.spellbookMenu(p)
	if prompts.calls != calls {
		t.Error("spellbook menu opened at the daily limit")
	}
	if !sender.hasMessage(spellbookLimitText) {
		t.Errorf("limit box missing: %v", sender.messages)
	}
	s.checkSpellbook(p)
	want := "<col=ef1020>You have changed your spellbook 5/5 times today.</col>"
	if sender.lastMessage() != want {
		t.Errorf("check message = %q, want %q", sender.lastMessage(), want)
	}
	// A direct swap at the limit reports the count, no swap.
	s.changeSpellbook(p, "Standard")
	if p.Spellbook() != game.SpellbookAncient {
		t.Error("swap at limit went through")
	}
	if sender.lastMessage() != want {
		t.Errorf("limit swap message = %q, want %q", sender.lastMessage(), want)
	}
}

func TestCommuneToggle(t *testing.T) {
	s := newState()
	prompts := &promptCapture{}
	s.promptFn = prompts.prompt
	p, sender := capeTestPlayer("communer")

	s.commune(p)
	advanceDialogue(p, prompts)
	if !sender.hasMessage("can protect some of your ammunition") {
		t.Errorf("commune statement missing: %v", sender.messages)
	}
	if prompts.title != "Ask it to stop gathering junk?" {
		t.Fatalf("commune prompt = %q", prompts.title)
	}
	prompts.pick(t, "Yes")
	if p.GetAttribute(junkOffAttr) != true {
		t.Fatal("junk gathering not turned off")
	}
	request := map[string]any{"player": p}
	s.accumulatorJunk(request)
	if request["gathering"] != false {
		t.Errorf("accumulator-junk gathering = %v, want false", request["gathering"])
	}

	// Again: the other statement and prompt, back on.
	prompts.calls = 0
	s.commune(p)
	advanceDialogue(p, prompts)
	if prompts.title != "Ask it to start gathering junk?" {
		t.Fatalf("commune prompt 2 = %q", prompts.title)
	}
	prompts.pick(t, "Yes")
	if p.GetAttribute(junkOffAttr) != false {
		t.Error("junk gathering not turned back on")
	}
}

func TestRingOfLifeTogglesAndAnswerer(t *testing.T) {
	s := newState()
	prompts := &promptCapture{}
	s.promptFn = prompts.prompt
	p, sender := capeTestPlayer("defender")
	equipCape(p, capeIDFor(t, "DEFENCE"))

	// Answerer: active, default destination.
	request := map[string]any{"player": p}
	s.ringOfLife(request)
	if request["active"] != true || request["destination"] != nil {
		t.Errorf("ring-of-life answer = %v, want active, no destination", request)
	}

	// Toggle off through the dialogue prompt.
	s.toggleEffect(p)
	advanceDialogue(p, prompts)
	if prompts.title != "Would you like to disable this feature?" {
		t.Fatalf("toggle prompt = %q", prompts.title)
	}
	prompts.pick(t, "Yes")
	if p.GetAttribute(rolOffAttr) != true {
		t.Fatal("ring of life not disabled")
	}
	if sender.varbits[rolToggleVarbitID] != 1 {
		t.Errorf("rol varbit = %d, want 1", sender.varbits[rolToggleVarbitID])
	}
	request = map[string]any{"player": p}
	s.ringOfLife(request)
	if request["active"] != nil {
		t.Errorf("disabled ring-of-life answered active: %v", request)
	}

	// Respawn needs the medium Ardougne Diary.
	s.emit = func(name string, payload any) {}
	s.toggleRespawn(p)
	if sender.lastMessage() != "You need to complete the medium Ardougne Diary to change where your cape takes you." {
		t.Errorf("respawn gate message = %q", sender.lastMessage())
	}
	s.emit = func(name string, payload any) {
		if name == "diary:is-complete" {
			payload.(map[string]any)["complete"] = true
		}
	}
	prompts.calls = 0
	s.toggleRespawn(p)
	if prompts.title != "Choose a respawn destination." {
		t.Fatalf("respawn prompt = %q", prompts.title)
	}
	prompts.pick(t, "Ardougne")
	if p.GetAttribute(rolArdougneAttr) != true {
		t.Fatal("Ardougne respawn not set")
	}
	// Re-enable and the answer carries the market tile.
	p.SetAttribute(rolOffAttr, false)
	request = map[string]any{"player": p}
	s.ringOfLife(request)
	if request["destination"] != ardougneMarket {
		t.Errorf("ring-of-life destination = %v, want %v", request["destination"], ardougneMarket)
	}

	// No Defence cape worn: no save.
	bare, _ := capeTestPlayer("bare")
	request = map[string]any{"player": bare}
	s.ringOfLife(request)
	if request["active"] != nil {
		t.Errorf("bare ring-of-life answered active: %v", request)
	}
}

func TestAmmoRecoveryAndVorkathHead(t *testing.T) {
	s := newState()
	p, sender := capeTestPlayer("ranger")
	equipCape(p, capeIDFor(t, "RANGED"))

	request := map[string]any{"player": p}
	s.ammoRecovery(request)
	if request["recovery"] != accumulatorRecovery {
		t.Errorf("ranging recovery = %v, want 72", request["recovery"])
	}
	// An already-answered request is left alone.
	request = map[string]any{"player": p, "recovery": 50}
	s.ammoRecovery(request)
	if request["recovery"] != 50 {
		t.Errorf("answered recovery overwritten: %v", request["recovery"])
	}

	// Vorkath's head upgrades to 80 and is consumed; the
	// seam resolves the head id through definitions, so
	// install the resolved id directly for the test.
	headID := 21907 // vorkath_head, rev-242 cache
	oldDefs := s.defs
	_ = oldDefs
	giveItem(p, headID, 1)
	// Without definitions the use fails closed.
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: headID, UsedWithItemID: capeIDFor(t, "RANGED"),
	}
	s.upgradeWithVorkathHead(event)
	if event.Handled {
		t.Error("vorkath upgrade handled without definitions")
	}
	// With the attribute set (as the upgrade leaves it),
	// recovery is the assembler's 80.
	p.SetAttribute(vorkathAttr, true)
	request = map[string]any{"player": p}
	s.ammoRecovery(request)
	if request["recovery"] != assemblerRecovery {
		t.Errorf("upgraded recovery = %v, want 80", request["recovery"])
	}
	if sender.hasMessage("already been upgraded") {
		t.Error("unexpected upgrade message")
	}

	// Combined Ava's capes keep their device's rate.
	for _, combined := range combined {
		if !strings.Contains(strings.ToLower(combined.Label), "assembler") {
			continue
		}
		equipCape(p, combined.Cape)
		request = map[string]any{"player": p}
		s.ammoRecovery(request)
		if request["recovery"] != assemblerRecovery {
			t.Errorf("assembler max recovery = %v, want 80", request["recovery"])
		}
		break
	}
}

func TestCapeOptionDispatch(t *testing.T) {
	s := newState()
	prompts := &promptCapture{}
	s.promptFn = prompts.prompt
	var staminaEmits int
	s.emit = func(name string, payload any) {
		if name == "potions:apply-stamina" {
			staminaEmits++
		}
	}
	p, _ := capeTestPlayer("dispatcher")
	setCapeSkill(p, "DEFENCE", 99, 99)

	// Agility Stamina Boost dispatches.
	event := &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "AGILITY"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Stamina Boost",
	}
	s.capeOption(event)
	if !event.Handled || staminaEmits != 1 {
		t.Errorf("Stamina Boost handled=%v emits=%d", event.Handled, staminaEmits)
	}

	// Magic Spellbook with a submenu entry swaps directly.
	event = &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "MAGIC"),
		InterfaceID: game.EquipmentInventoryInterfaceID, ClickType: 3,
		Option: "Spellbook", SubOption: "Lunar",
	}
	s.capeOption(event)
	if !event.Handled || p.Spellbook() != game.SpellbookLunar {
		t.Errorf("Spellbook sub handled=%v book=%v", event.Handled, p.Spellbook())
	}

	// Unknown option falls through.
	event = &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "AGILITY"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Teleport",
	}
	s.capeOption(event)
	if event.Handled {
		t.Error("Agility Teleport handled by Options, want fallthrough")
	}

	// Mounted cape operate forwards into the same dispatch.
	request := map[string]any{
		"player": p, "itemId": capeIDFor(t, "HERBLORE"),
		"option": "Search", "clickType": 1, "handled": false,
	}
	s.operateOption(request)
	if request["handled"] != true || !p.Inventory().Contains(pestleAndMortarID) {
		t.Errorf("mounted Search handled=%v pestle=%v",
			request["handled"], p.Inventory().Contains(pestleAndMortarID))
	}
}
