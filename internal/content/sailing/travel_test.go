package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// giveFocusBoat gives the player an unboarded boat with a
// teleport focus facility at the dock.
func giveFocusBoat(t *testing.T, s *shared, core *game.Sailing, p *game.Player, facilityRow int, dockID string) *game.OwnedBoat {
	t.Helper()
	for _, boatType := range []string{"sloop", "skiff", "raft"} {
		for _, spot := range s.tables.hotspotsOf(boatType) {
			allowed := false
			for _, candidate := range spot.Allowed {
				if candidate == facilityRow {
					allowed = true
				}
			}
			if !allowed {
				continue
			}
			given, ok := core.GiveBoat(p, boatType, dockID, s.randomBoatName())
			if !ok {
				t.Fatal("GiveBoat refused")
			}
			owned := boatBySlot(p, given.Slot)
			s.tables.setFacility(owned, spot.ID, facilityRow)
			return owned
		}
	}
	t.Fatalf("no boat type allows facility row %d", facilityRow)
	return nil
}

func chooseSelectionBoat(t *testing.T, s *shared, p *game.Player, slot int) {
	t.Helper()
	s.chooseBoat(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: selectionGroup, ChildID: selectionBoats, Action: slot + 1,
	})
}

func TestBoatSpellsFailClosedWithoutPandemonium(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("spellcaster")
	event := &plugins.SpellCastEvent{Player: p, SpellName: teleportSpellName}
	s.castTeleportSpell(event)
	if !event.Handled {
		t.Fatal("teleport spell not handled")
	}
	if !hasMessage(session, noPandemoniumText) {
		t.Fatalf("messages = %v", session.messages)
	}
	event = &plugins.SpellCastEvent{Player: p, SpellName: summonSpellName}
	s.castSummonSpell(event)
	if !event.Handled {
		t.Fatal("summon spell not handled")
	}
	// Both spells refused with the same message.
	count := 0
	for _, message := range session.messages {
		if message == noPandemoniumText {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("pandemonium refusals = %d", count)
	}
}

func TestTabletTeleportToBoat(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("tabber")
	dock := otherDock(t, s)
	giveFocusBoat(t, s, core, p, s.tables.facilityNamed("Greater teleport focus"), dock.ID)
	p.Inventory().Add(game.NewItem(999001, 1), true)
	game.SetTeleportTaskSubmit(plugin.tasks.Schedule)
	defer game.SetTeleportTaskSubmit(nil)
	event := &plugins.PluginItemActionEvent{Player: p, ItemID: 999001}
	if !s.breakTeleportTablet(event) {
		t.Fatal("tablet handler fell through")
	}
	if session.varbits[varbitSelectionMode] != selectionTeleportToBoat {
		t.Fatalf("selection mode = %d", session.varbits[varbitSelectionMode])
	}
	if session.varbits[varbitBusy] != 1 {
		t.Fatal("busy not set by selection")
	}
	chooseSelectionBoat(t, s, p, 0)
	processTicks(30)
	landing := game.Location{X: dock.Landing.X, Y: dock.Landing.Y, Z: dock.Landing.Z}
	if p.Location() != landing {
		t.Fatalf("location = %v, want %v", p.Location(), landing)
	}
	if p.Inventory().GetAmount(999001) != 0 {
		t.Fatal("tablet not consumed")
	}
	if session.varbits[varbitBusy] != 0 {
		t.Fatal("busy not cleared on arrival")
	}
}

func TestTabletTeleportAboardRefused(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("aboardtab")
	boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.breakTeleportTablet(&plugins.PluginItemActionEvent{Player: p, ItemID: 999001})
	if !hasMessage(session, "You're already on a boat.") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestSummonTablet(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("summoner")
	dock := otherDock(t, s)
	owned := giveFocusBoat(t, s, core, p, s.tables.facilityNamed("Teleport focus"), dock.ID)
	p.SetLocation(gangplankTile(t, s, "the_pandemonium"))
	p.Inventory().Add(game.NewItem(999002, 1), true)
	s.breakSummonTablet(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	if session.varbits[varbitSelectionMode] != selectionSummon {
		t.Fatalf("selection mode = %d", session.varbits[varbitSelectionMode])
	}
	chooseSelectionBoat(t, s, p, owned.Slot)
	if owned.Location.Kind != game.BoatLocationDocked || owned.Location.Dock != "the_pandemonium" {
		t.Fatalf("boat location = %+v", owned.Location)
	}
	if p.Inventory().GetAmount(999002) != 0 {
		t.Fatal("tablet not consumed")
	}
	processTicks(castTicks)
	if !hasMessageContaining(session, "Your boat has been summoned to ") {
		t.Fatalf("messages = %v", session.messages)
	}
	processTicks(busyTicks - castTicks)
	if session.varbits[varbitBusy] != 0 {
		t.Fatal("busy not cleared after summoning")
	}
}

func TestSummonCargoWarning(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("cargosummon")
	dock := otherDock(t, s)
	owned := giveFocusBoat(t, s, core, p, s.tables.facilityNamed("Teleport focus"), dock.ID)
	var lostID int
	for id := range s.tables.CargoItemCategory {
		probe := &game.OwnedBoat{Cargo: []*game.CargoSlot{{ID: id, Amount: 1}}}
		if s.holdsLostOnRecovery(probe) {
			lostID = id
			break
		}
	}
	if lostID == 0 {
		t.Skip("no lost-on-recovery cargo item in the tables")
	}
	owned.Cargo = []*game.CargoSlot{{ID: lostID, Amount: 1}}
	p.SetLocation(gangplankTile(t, s, "the_pandemonium"))
	p.Inventory().Add(game.NewItem(999002, 1), true)
	prompts := hub.MultiChatboxPrompt()
	s.breakSummonTablet(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	chooseSelectionBoat(t, s, p, owned.Slot)
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("cargo warning did not open")
	}
	p.GetDialogueManager().Advance()
	// No: keep the cargo.
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("cargo prompt did not consume No")
	}
	if owned.Location.Dock != dock.ID {
		t.Fatal("boat summoned despite No")
	}
	if p.Inventory().GetAmount(999002) != 1 {
		t.Fatal("tablet consumed despite No")
	}
	// Yes: summon without cargo.
	s.breakSummonTablet(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	chooseSelectionBoat(t, s, p, owned.Slot)
	p.GetDialogueManager().Advance()
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("cargo prompt did not consume Yes")
	}
	if owned.Location.Dock != "the_pandemonium" {
		t.Fatal("boat not summoned after Yes")
	}
	if owned.Cargo[0] != nil {
		t.Fatal("lost cargo not dropped on summon")
	}
}

func TestSummonLastBoat(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("lastsummon")
	s.lastSummonBoat(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	if !hasMessage(session, "You haven't summoned a boat yet.") {
		t.Fatalf("messages = %v", session.messages)
	}
	dock := otherDock(t, s)
	owned := giveFocusBoat(t, s, core, p, s.tables.facilityNamed("Teleport focus"), dock.ID)
	p.SetLocation(gangplankTile(t, s, "the_pandemonium"))
	p.Inventory().Add(game.NewItem(999002, 1), true)
	s.breakSummonTablet(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	chooseSelectionBoat(t, s, p, owned.Slot)
	processTicks(busyTicks)
	// Move it back and summon the last boat again (the
	// first summon consumed the tablet).
	if refusal := core.Recover(p, owned.Slot, dock.ID); refusal != "" {
		t.Fatalf("Recover refused: %s", refusal)
	}
	p.Inventory().Add(game.NewItem(999002, 1), true)
	s.lastSummonBoat(&plugins.PluginItemActionEvent{Player: p, ItemID: 999002})
	if owned.Location.Dock != "the_pandemonium" {
		t.Fatal("last boat not summoned")
	}
	if p.Inventory().GetAmount(999002) != 0 {
		t.Fatal("tablet not consumed by last-boat summon")
	}
}

func TestCapeTeleportBoatToPandemonium(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("capeboat")
	dock := otherDock(t, s)
	given, ok := core.GiveBoat(p, "raft", dock.ID, s.randomBoatName())
	if !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := boatBySlot(p, given.Slot)
	request := &capeTeleportRequest{Player: p, Target: "boat to pandemonium"}
	s.capeTeleport(request)
	if !request.Handled {
		t.Fatal("cape teleport not handled")
	}
	if owned.Location.Dock != "the_pandemonium" {
		t.Fatal("boat not teleported to the Pandemonium")
	}
	if !hasMessageContaining(session, "Your boat has been teleported to ") {
		t.Fatalf("messages = %v", session.messages)
	}
	s.capeTeleport(&capeTeleportRequest{Player: p, Target: "boat to pandemonium"})
	if !hasMessage(session, "That boat is already at the Pandemonium.") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestCapeRenameBoat(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("renamer")
	words := s.tables.BoatNames.Words
	if len(words) < 3 || len(words[1]) == 0 || len(words[2]) == 0 {
		t.Skip("boat name words not loaded")
	}
	name, ok := s.parseBoatName(words[1][0] + " " + words[2][0])
	if !ok || name != (game.BoatName{0, 1, 1}) {
		t.Fatalf("parseBoatName = %v, %v", name, ok)
	}
	if _, ok := s.parseBoatName("bogus words here"); ok {
		t.Fatal("bogus name parsed")
	}
	given, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName())
	if !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := boatBySlot(p, given.Slot)
	request := &capeRenameBoatRequest{Player: p}
	s.capeRenameBoat(request)
	if !request.Handled {
		t.Fatal("cape rename not handled")
	}
	action := p.GetEnteredSyntaxAction()
	if action == nil {
		t.Fatal("rename prompt not armed")
	}
	action.Execute(words[1][0] + " " + words[2][0])
	if owned.Name != (game.BoatName{0, 1, 1}) {
		t.Fatalf("boat name = %v", owned.Name)
	}
	if !hasMessageContaining(session, "Your boat is now called ") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestCapeTeleportLastBoat(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("capelast")
	dock := otherDock(t, s)
	giveFocusBoat(t, s, core, p, s.tables.facilityNamed("Greater teleport focus"), dock.ID)
	state := p.GetSailing()
	state.LastDock = &dock.ID
	game.SetTeleportTaskSubmit(plugin.tasks.Schedule)
	defer game.SetTeleportTaskSubmit(nil)
	s.capeTeleport(&capeTeleportRequest{Player: p, Target: "last-boat"})
	processTicks(30)
	landing := game.Location{X: dock.Landing.X, Y: dock.Landing.Y, Z: dock.Landing.Z}
	if p.Location() != landing {
		t.Fatalf("location = %v, want %v", p.Location(), landing)
	}
}

func TestCanCastBoatSpell(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("caster")
	spell := s.boatSpellFor(teleportSpellName)
	if s.canCastBoatSpell(p, spell, false) {
		t.Fatal("cast below the Magic level")
	}
	if !hasMessage(session, "You need a Magic level of 67 to cast this spell.") {
		t.Fatalf("messages = %v", session.messages)
	}
	p.Skills().SetMaxLevel(game.SkillMagic, 99)
	p.Skills().SetCurrentLevel(game.SkillMagic, 99, true)
	if s.canCastBoatSpell(p, spell, false) {
		t.Fatal("cast without runes")
	}
	if !hasMessageContaining(session, "Runes to cast this spell.") {
		t.Fatalf("messages = %v", session.messages)
	}
	inv := p.Inventory()
	inv.Add(game.NewItem(563, 2), true)
	inv.Add(game.NewItem(557, 2), true)
	inv.Add(game.NewItem(555, 2), true)
	if !s.canCastBoatSpell(p, spell, false) {
		t.Fatal("dry cast refused with runes")
	}
	if inv.GetAmount(563) != 2 {
		t.Fatal("dry cast consumed runes")
	}
	if !s.canCastBoatSpell(p, spell, true) {
		t.Fatal("paid cast refused with runes")
	}
	if inv.GetAmount(563) != 0 || inv.GetAmount(557) != 0 || inv.GetAmount(555) != 0 {
		t.Fatal("paid cast did not consume the runes")
	}
}
