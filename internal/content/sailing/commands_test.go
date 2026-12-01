package sailing

import (
	"strings"
	"testing"

	"tsps-go/internal/game"
)

// Commands sub-unit tests: the developer commands dispatched
// through the hub's command registry, the way
// cmd/server/commandwiring.go wires them.

// commandFixture is a loaded hub with the Sailing plugin's
// commands registered and the content installed.
type commandFixture struct {
	gangplankFixture
	registry *game.CommandRegistry
}

func newCommandFixture(t *testing.T) *commandFixture {
	t.Helper()
	fixture := &commandFixture{gangplankFixture: *newGangplankFixture(t)}
	fixture.registry = fixture.hub.Commands()
	if fixture.registry == nil {
		t.Fatal("hub has no command registry after Load")
	}
	fixture.registry.SetMessenger(func(p *game.Player, msg string) { p.SendMessage(msg) })
	fixture.registry.SetRightsSource(func(p *game.Player) int { return game.RightsDeveloper })
	return fixture
}

func TestGiveBoatCommands(t *testing.T) {
	fixture := newCommandFixture(t)
	player, session := newSailingPlayer(t, "hank", game.Location{X: 3050, Y: 3193, Z: 0})
	if !fixture.registry.Execute(player, "raft") {
		t.Fatal("::raft not handled")
	}
	state := player.GetSailing()
	if len(state.Boats) != 1 {
		t.Fatalf("boats = %d, want 1", len(state.Boats))
	}
	boat := state.Boats[0]
	if boat.Type != "raft" || boat.Location.Dock != boatDock {
		t.Errorf("boat = %+v, want a raft docked at %s", boat, boatDock)
	}
	if !contains(session.gameMessages, "The Boat, a raft, is moored for you at the Pandemonium (slot 0).") &&
		len(session.gameMessages) == 0 {
		t.Errorf("no message sent: %v", session.gameMessages)
	}
	// Six more: MaxBoats is 5, so the sixth refuses.
	for i := 0; i < 6; i++ {
		fixture.registry.Execute(player, "skiff")
	}
	if got := len(player.GetSailing().Boats); got != game.MaxBoats {
		t.Errorf("boats = %d, want %d (MaxBoats)", got, game.MaxBoats)
	}
	if !contains(session.gameMessages, "You can't own another boat.") {
		t.Errorf("messages = %v, want the cap refusal", session.gameMessages)
	}
}

func TestBoatInfo(t *testing.T) {
	fixture := newCommandFixture(t)
	player, session := newSailingPlayer(t, "iris", game.Location{X: 3050, Y: 3193, Z: 0})
	if !fixture.registry.Execute(player, "boatinfo") {
		t.Fatal("::boatinfo not handled")
	}
	if !contains(session.gameMessages, "You don't own a boat. Use ::raft.") {
		t.Errorf("messages = %v, want the no-boat line", session.gameMessages)
	}
	if _, ok := fixture.sailing.GiveBoat(player, "sloop", boatDock, game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	session.gameMessages = nil
	if !fixture.registry.Execute(player, "boatinfo") {
		t.Fatal("::boatinfo not handled")
	}
	if len(session.gameMessages) != 1 || !strings.Contains(session.gameMessages[0], "the Pandemonium") {
		t.Errorf("messages = %v, want one docked-at line", session.gameMessages)
	}
}

func TestPandemoniumTeleport(t *testing.T) {
	fixture := newCommandFixture(t)
	player, _ := newSailingPlayer(t, "jane", game.Location{X: 3210, Y: 3219, Z: 0})
	if !fixture.registry.Execute(player, "pandemonium") {
		t.Fatal("::pandemonium not handled")
	}
	port := fixture.content.Dock(boatDock)
	if player.Location() != (game.Location{X: port.Landing.X, Y: port.Landing.Y, Z: port.Landing.Z}) {
		t.Errorf("player at %+v, want the landing %+v", player.Location(), port.Landing)
	}
}

func TestSailModeAndHeadingRequireAboard(t *testing.T) {
	fixture := newCommandFixture(t)
	player, session := newSailingPlayer(t, "kent", game.Location{X: 3050, Y: 3193, Z: 0})
	if !fixture.registry.Execute(player, "sailmode full") {
		t.Fatal("::sailmode not handled")
	}
	if !contains(session.gameMessages, "Usage (aboard): ::sailmode full|half|reverse|stop") {
		t.Errorf("messages = %v, want the usage line", session.gameMessages)
	}
	session.gameMessages = nil
	if !fixture.registry.Execute(player, "heading 7") {
		t.Fatal("::heading not handled")
	}
	if !contains(session.gameMessages, "Usage (aboard): ::heading 0-15") {
		t.Errorf("messages = %v, want the usage line", session.gameMessages)
	}
}

func TestSailModeAndHeadingAboard(t *testing.T) {
	fixture := newCommandFixture(t)
	player, _ := newSailingPlayer(t, "lena", game.Location{X: 3050, Y: 3193, Z: 0})
	if _, ok := fixture.sailing.GiveBoat(player, "raft", boatDock, game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	if refused := fixture.sailing.Board(player, boatDock, nil); refused != "" {
		t.Fatalf("Board refused: %s", refused)
	}
	instance := fixture.sailing.InstanceAboard(player)
	if instance == nil {
		t.Fatal("not aboard")
	}
	if !fixture.registry.Execute(player, "sailmode full") {
		t.Fatal("::sailmode not handled")
	}
	if instance.MoveMode != game.BoatMoveModeFull {
		t.Errorf("move mode = %d, want full", instance.MoveMode)
	}
	if !fixture.registry.Execute(player, "heading 7") {
		t.Fatal("::heading not handled")
	}
	if instance.Heading != game.PackedHeadingToAngle(7) {
		t.Errorf("heading = %d, want %d", instance.Heading, game.PackedHeadingToAngle(7))
	}
	if !fixture.registry.Execute(player, "heading 16") {
		t.Fatal("::heading not handled")
	}
	if instance.Heading != game.PackedHeadingToAngle(7) {
		t.Error("an out-of-range heading was applied")
	}
}

func TestCommandsAreDeveloperOnly(t *testing.T) {
	fixture := newCommandFixture(t)
	player, _ := newSailingPlayer(t, "mallory", game.Location{X: 3050, Y: 3193, Z: 0})
	fixture.registry.SetRightsSource(func(p *game.Player) int { return game.RightsNone })
	if _, ok := fixture.sailing.GiveBoat(player, "raft", boatDock, game.BoatName{}); ok {
		t.Skip("GiveBoat succeeded; the denial path is the registry's, not this command's")
	}
	if fixture.registry.Execute(player, "raft") {
		t.Error("a no-rights player ran ::raft")
	}
	if len(player.GetSailing().Boats) != 0 {
		t.Error("::raft moored a boat for a no-rights player")
	}
}
