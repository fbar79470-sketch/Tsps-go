package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func boxedSchematic(t *testing.T, s *shared) schematicResolved {
	t.Helper()
	for _, resolved := range s.resolveSchematics() {
		if resolved.boxClosed >= 0 && resolved.keyItemID >= 0 && resolved.row.ItemID >= 0 {
			return resolved
		}
	}
	t.Fatal("no schematic with a resolved lockbox")
	return schematicResolved{}
}

func TestSchematicReadAndCanBuild(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("reader")
	resolved := boxedSchematic(t, s)
	if len(resolved.buildRowIDs) == 0 {
		t.Skip("the boxed schematic gates no build rows")
	}

	// Unread: the build is refused.
	request := &schematicCanBuildEvent{Player: p, Row: resolved.buildRowIDs[0]}
	s.schematicCanBuild(request)
	if request.Allow == nil || *request.Allow {
		t.Fatal("an unread schematic allowed the build")
	}
	found := false
	for _, message := range session.messages {
		if message == schematicNeededText {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the schematic refusal", session.messages)
	}

	// Reading learns it and discards the item.
	p.Inventory().Adds(resolved.row.ItemID, 1)
	s.readSchematic(resolved)(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: inventoryInterface, ItemID: resolved.row.ItemID, Slot: 0, ClickType: 1, Option: "Read",
	})
	if !schematicLearned(p, resolved.row) {
		t.Fatal("the schematic was not learned")
	}
	if held := p.Inventory().GetAmount(resolved.row.ItemID); held != 0 {
		t.Fatalf("schematic held = %d after reading, want 0", held)
	}
	if resolved.learnedVB >= 0 && session.varbits[resolved.learnedVB] != 1 {
		t.Fatalf("learned varbit = %d, want 1", session.varbits[resolved.learnedVB])
	}

	// Learned: the build is allowed.
	request = &schematicCanBuildEvent{Player: p, Row: resolved.buildRowIDs[0]}
	s.schematicCanBuild(request)
	if request.Allow != nil && !*request.Allow {
		t.Fatal("a learned schematic still refused the build")
	}

	// Reading again says it's known.
	p.Inventory().Adds(resolved.row.ItemID, 1)
	s.readSchematic(resolved)(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: inventoryInterface, ItemID: resolved.row.ItemID, Slot: 0, ClickType: 1, Option: "Read",
	})
	known := false
	for _, message := range session.messages {
		if message == "You already know everything this schematic can teach you." {
			known = true
		}
	}
	if !known {
		t.Fatalf("messages = %v, want the already-known line", session.messages)
	}
}

func TestSchematicLockbox(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("digger")
	resolved := boxedSchematic(t, s)
	dig := resolved.row.Box.Dig
	p.SetLocation(game.Location{X: dig[0], Y: dig[1], Z: dig[2]})

	// Digging elsewhere falls through.
	p.Inventory().Adds(952, 1)
	away := &plugins.PluginItemActionEvent{Player: p, InterfaceID: inventoryInterface, ItemID: 952, Slot: 0, Option: "Dig"}
	p.SetLocation(game.Location{X: dig[0] + 5, Y: dig[1], Z: dig[2]})
	if s.digSchematicKey(away) {
		t.Fatal("digging away from the box claimed the click")
	}
	p.SetLocation(game.Location{X: dig[0], Y: dig[1], Z: dig[2]})

	// Digging at the box gives its key.
	if !s.digSchematicKey(away) {
		t.Fatal("digging at the box fell through")
	}
	if held := p.Inventory().GetAmount(resolved.keyItemID); held != 1 {
		t.Fatalf("key held = %d, want 1", held)
	}
	p.GetDialogueManager().Reset()

	// Opening the box with the key gives the schematic.
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: resolved.boxClosed,
		Location: game.Location{X: dig[0], Y: dig[1], Z: dig[2]},
	}
	if !s.openLockbox(event) {
		t.Fatal("opening the lockbox fell through")
	}
	var cycle int64
	tickSailingTasks(s, &cycle, 6)
	if held := p.Inventory().GetAmount(resolved.row.ItemID); held != 1 {
		t.Fatalf("schematic held = %d after opening, want 1", held)
	}
	if !schematicOpened(p, resolved.row) {
		t.Fatal("the box was not marked opened")
	}
	if held := p.Inventory().GetAmount(resolved.keyItemID); held != 0 {
		t.Fatalf("key held = %d after opening, want 0", held)
	}
}
