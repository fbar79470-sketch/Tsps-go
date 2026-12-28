package skillcapes

// Tests for Teleports: destination labels, guild/portal
// tiles, the Hunter Guild gate, the chinchompa daily cap,
// the house menu interface, sailing forwards and
// Guildmaster Apatura's enhancement. Mirrors upstream
// tests/skillcapes.test.cjs where it covers these.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// installTeleportTasks wires the teleport task scheduler
// and returns a drive function that runs the cast out.
func installTeleportTasks(t *testing.T) func() {
	t.Helper()
	tm := game.NewTaskManager()
	game.SetTeleportTaskSubmit(tm.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })
	cycle := int64(0)
	return func() {
		for i := 0; i < 8; i++ {
			cycle++
			tm.Process(cycle)
		}
	}
}

func TestDestinationKey(t *testing.T) {
	cases := map[string]string{
		"Carnivorous chinchompas (Feldip Hills)": "carnivorous chinchompas",
		"Feldip Hills":                           "carnivorous chinchompas",
		"Black chinchompas (Wilderness)":         "black chinchompas",
		"Warriors' Guild":                        "warriors guild",
		"Warrior's Guild":                        "warriors guild",
		"Otto's Grotto":                          "ottos grotto",
		"The Pandemonium":                        "pandemonium",
		"Teleport to the Pandemonium":            "pandemonium",
		"Teleport boat to the Pandemonium":       "boat to pandemonium",
		"Teleport to a boat":                     "boat",
		"Teleport to a boat (last one)":          "last-boat",
		"Tele to POH":                            "home",
		"Rimmington":                             "rimmington",
		"Rename boat":                            "rename boat",
	}
	for label, want := range cases {
		if got := destinationKey(label); got != want {
			t.Errorf("destinationKey(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestGoToGuildAndPortalTiles(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	cases := []struct {
		label string
		want  game.Location
	}{
		{"Warriors' Guild", game.Location{X: 2865, Y: 3546, Z: 0}},
		{"Crafting Guild", game.Location{X: 2931, Y: 3286, Z: 0}},
		{"Farming Guild", game.Location{X: 1247, Y: 3726, Z: 0}},
		{"Fishing Guild", game.Location{X: 2604, Y: 3401, Z: 0}},
		{"Otto's Grotto", game.Location{X: 2504, Y: 3484, Z: 0}},
		{"Rimmington", game.Location{X: 2954, Y: 3224, Z: 0}},
		{"Prifddinas", game.Location{X: 3239, Y: 6076, Z: 0}},
	}
	for _, tc := range cases {
		p, _ := capeTestPlayer("traveller")
		if !s.goTo(p, tc.label) {
			t.Errorf("goTo(%q) = false, want true", tc.label)
			continue
		}
		drive()
		if p.Location() != tc.want {
			t.Errorf("goTo(%q) landed %v, want %v", tc.label, p.Location(), tc.want)
		}
	}

	p, _ := capeTestPlayer("traveller")
	if s.goTo(p, "Nowhere at all") {
		t.Error("goTo(unknown) = true, want false")
	}
}

func TestHunterGuildGateAndApatura(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	p, sender := capeTestPlayer("hunter")
	start := p.Location()

	// Locked: the enhancement line, no move.
	if !s.goTo(p, "Hunter Guild") {
		t.Fatal("goTo(Hunter Guild) = false, want true")
	}
	drive()
	if p.Location() != start {
		t.Errorf("locked Hunter Guild moved to %v", p.Location())
	}
	want := "Guildmaster Apatura at the Hunter Guild needs to enhance your cape first."
	if sender.lastMessage() != want {
		t.Errorf("locked message = %q, want %q", sender.lastMessage(), want)
	}

	// Apatura offers the variant only while carrying the
	// cape, and "Yes please." records the enhancement.
	def := macDefinition{name: apaturaName}
	ctx := &plugins.NpcDialogueContext{Player: p, Definition: def}
	if choice := s.apaturaVariant(ctx); choice != nil {
		t.Errorf("variant without cape = %v, want nil", choice)
	}
	giveItem(p, capeIDFor(t, "HUNTER"), 1)
	choice := s.apaturaVariant(ctx)
	if choice == nil || choice.Variant != apaturaUpgradeVariant {
		t.Fatalf("variant with cape = %v, want %q", choice, apaturaUpgradeVariant)
	}
	s.apaturaChoice(game.NpcDialogueChoiceEvent{
		Player: p, DefinitionName: apaturaName, Option: "No thanks.",
	})
	if hunterGuildUnlocked(p) {
		t.Error("unlocked after declining")
	}
	s.apaturaChoice(game.NpcDialogueChoiceEvent{
		Player: p, DefinitionName: apaturaName, Option: "Yes please.",
	})
	if !hunterGuildUnlocked(p) {
		t.Fatal("not unlocked after Yes please.")
	}
	if choice := s.apaturaVariant(ctx); choice != nil {
		t.Errorf("variant after unlock = %v, want nil", choice)
	}

	// Unlocked: the guild tile.
	if !s.goTo(p, "Hunter Guild") {
		t.Fatal("goTo(Hunter Guild) unlocked = false")
	}
	drive()
	if want := (game.Location{X: 1558, Y: 3046, Z: 0}); p.Location() != want {
		t.Errorf("Hunter Guild landed %v, want %v", p.Location(), want)
	}
}

func TestChinchompaDailyCap(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	p, sender := capeTestPlayer("chin")

	for i := 0; i < chinchompaPerDay; i++ {
		if !s.goTo(p, "Carnivorous chinchompas (Feldip Hills)") {
			t.Fatalf("chinchompa teleport %d not handled", i+1)
		}
		drive()
		if want := (game.Location{X: 2556, Y: 2916, Z: 0}); p.Location() != want {
			t.Fatalf("chinchompa %d landed %v, want %v", i+1, p.Location(), want)
		}
		// Walk back so the next cast is a fresh teleport
		// (placement clears on the rebuild in production).
		p.SetLocation(game.Location{X: 3222, Y: 3218, Z: 0})
		p.NeedsPlacement = false
	}
	if got := dailyUses(p, chinchompaKey); got != chinchompaPerDay {
		t.Errorf("daily uses = %d, want %d", got, chinchompaPerDay)
	}
	if !sender.hasMessage("You have 0 teleports remaining today.") {
		t.Errorf("no remaining-count line in %v", sender.messages)
	}
	if sender.varbits[chinchompaVarbitID] != chinchompaPerDay {
		t.Errorf("chinchompa varbit = %d, want %d",
			sender.varbits[chinchompaVarbitID], chinchompaPerDay)
	}

	// The sixth is refused and spends nothing.
	if !s.goTo(p, "Black chinchompas (Wilderness)") {
		t.Fatal("sixth chinchompa not handled")
	}
	drive()
	if sender.lastMessage() != "You have used all of your teleports for today." {
		t.Errorf("cap message = %q", sender.lastMessage())
	}
	if got := dailyUses(p, chinchompaKey); got != chinchompaPerDay {
		t.Errorf("daily uses after refusal = %d, want %d", got, chinchompaPerDay)
	}
}

func TestCapeTeleportOptionsDispatch(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	prompts := &promptCapture{}
	s.promptFn = prompts.prompt
	p, _ := capeTestPlayer("dispatcher")

	// Strength Teleport (inventory) goes to the Warriors' Guild.
	event := &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "STRENGTH"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Teleport",
	}
	s.capeTeleportAction(event)
	if !event.Handled {
		t.Fatal("Strength Teleport not handled")
	}
	drive()
	if want := (game.Location{X: 2865, Y: 3546, Z: 0}); p.Location() != want {
		t.Errorf("Strength Teleport landed %v, want %v", p.Location(), want)
	}

	// Hunter Teleport asks, and the pick teleports.
	p.SetLocation(game.Location{X: 3222, Y: 3218, Z: 0})
	p.NeedsPlacement = false
	event = &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "HUNTER"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Teleport",
	}
	s.capeTeleportAction(event)
	if !event.Handled || prompts.title != hunterPrompt {
		t.Fatalf("Hunter Teleport handled=%v title=%q", event.Handled, prompts.title)
	}
	prompts.pick(t, "Black chinchompas (Wilderness)")
	drive()
	if want := (game.Location{X: 3141, Y: 3776, Z: 0}); p.Location() != want {
		t.Errorf("black chinchompas landed %v, want %v", p.Location(), want)
	}

	// An option the cape does not have falls through.
	event = &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "STRENGTH"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Commune",
	}
	s.capeTeleportAction(event)
	if event.Handled {
		t.Error("Strength Commune handled, want fallthrough")
	}
}

func TestHouseMenuInterface(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	p, sender := capeTestPlayer("houser")

	// Construction Teleport opens the house portal menu.
	event := &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeIDFor(t, "CONSTRUCTION"),
		InterfaceID: game.InventoryInterfaceID, ClickType: 2, Option: "Teleport",
	}
	s.capeTeleportAction(event)
	if !event.Handled {
		t.Fatal("Construction Teleport not handled")
	}
	if len(sender.subs) != 1 || sender.subs[0] != [3]int{mainModalUID, menuInterface, 0} {
		t.Fatalf("menu subs = %v, want main modal 187", sender.subs)
	}
	if p.GetInterfaceId() != menuInterface {
		t.Errorf("interface id = %d, want %d", p.GetInterfaceId(), menuInterface)
	}

	// Picking Rimmington (index 1) closes and teleports.
	click := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (menuInterface << 16) | menuChoicesChild, Action: 1,
	}
	s.chooseMenu(click)
	if !click.Handled {
		t.Fatal("menu pick not handled")
	}
	drive()
	if want := (game.Location{X: 2954, Y: 3224, Z: 0}); p.Location() != want {
		t.Errorf("Rimmington pick landed %v, want %v", p.Location(), want)
	}
	if p.GetAttribute(menuAttr) != nil {
		t.Error("menu attribute not cleared after pick")
	}

	// Closing by another route drops the menu state.
	s.openMenu(p, houseMenuTitle, houseChoices, nil)
	s.menuClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: menuInterface})
	if p.GetAttribute(menuAttr) != nil {
		t.Error("menu attribute not cleared on close")
	}
}

func TestTeleportHomeAndSailingForwards(t *testing.T) {
	drive := installTeleportTasks(t)
	s := newState()
	p, sender := capeTestPlayer("sailor")

	// No Construction answerer: home fails closed.
	s.emit = func(name string, payload any) {}
	if !s.goTo(p, "Home") {
		t.Fatal("goTo(Home) = false")
	}
	drive()
	if want := (game.Location{X: 3222, Y: 3218, Z: 0}); p.Location() != want {
		t.Errorf("unanswered home moved to %v", p.Location())
	}

	// Answered: cast to the exit, enter on arrival.
	entered := false
	s.emit = func(name string, payload any) {
		if name != "construction:house-tablet" {
			return
		}
		request := payload.(map[string]any)
		request["destination"] = game.Location{X: 2954, Y: 3224, Z: 0}
		request["onArrival"] = func(outside, broken bool) { entered = true }
	}
	s.goTo(p, "Tele to POH")
	drive()
	if want := (game.Location{X: 2954, Y: 3224, Z: 0}); p.Location() != want {
		t.Errorf("home landed %v, want %v", p.Location(), want)
	}
	if !entered {
		t.Error("house entry onArrival not run")
	}

	// Sailing forwards carry the target; unhandled says so.
	var targets []string
	s.emit = func(name string, payload any) {
		request := payload.(map[string]any)
		if target, ok := request["target"].(string); ok {
			targets = append(targets, name+":"+target)
		} else {
			targets = append(targets, name)
		}
	}
	s.goTo(p, "Teleport to the Pandemonium")
	s.goTo(p, "Teleport to a boat (last one)")
	s.goTo(p, "Rename boat")
	want := []string{
		"sailing:cape-teleport:pandemonium",
		"sailing:cape-teleport:last-boat",
		"sailing:cape-rename-boat",
	}
	if len(targets) != len(want) {
		t.Fatalf("sailing emits = %v, want %v", targets, want)
	}
	for i := range want {
		if targets[i] != want[i] {
			t.Errorf("sailing emit %d = %q, want %q", i, targets[i], want[i])
		}
	}
	if !sender.hasMessage(notAvailableText) {
		t.Errorf("unhandled sailing did not say %q: %v", notAvailableText, sender.messages)
	}
}
