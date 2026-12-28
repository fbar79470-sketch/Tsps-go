package sailing

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shared slice-C test helpers.

func processTicks(n int) {
	for i := 0; i < n; i++ {
		plugin.tasks.Process(int64(i + 1))
	}
}

func hasMessage(session *fakeSession, text string) bool {
	for _, message := range session.messages {
		if message == text {
			return true
		}
	}
	return false
}

func hasMessageContaining(session *fakeSession, part string) bool {
	for _, message := range session.messages {
		if strings.Contains(message, part) {
			return true
		}
	}
	return false
}

func installPlayers(players ...*game.Player) func() {
	plugin.playersFunc = func() []*game.Player { return players }
	return func() { plugin.playersFunc = nil }
}

func boardOwnBoat(t *testing.T, s *shared, core *game.Sailing, p *game.Player, boatType, dockID string) *game.Boat {
	t.Helper()
	if _, ok := core.GiveBoat(p, boatType, dockID, s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := core.Board(p, dockID, nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		t.Fatal("not aboard after Board")
	}
	return boat
}

func gangplankTile(t *testing.T, s *shared, dockID string) game.Location {
	t.Helper()
	dock := s.dockByID(dockID)
	if dock == nil || dock.Gangplank == nil {
		t.Fatalf("dock %s has no gangplank", dockID)
	}
	return game.Location{X: dock.Gangplank.X, Y: dock.Gangplank.Y, Z: dock.Gangplank.Z}
}

func otherDock(t *testing.T, s *shared) *PortRow {
	t.Helper()
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		if dock.ID != "the_pandemonium" && dock.Gangplank != nil && dock.Landing != nil {
			return dock
		}
	}
	t.Fatal("no other dock with a gangplank")
	return nil
}

func facilityRowByLoc(t *testing.T, s *shared, locID int) int {
	t.Helper()
	rows, err := s.tables.defs.GetDbTableRows(facilitiesTable)
	if err != nil {
		t.Fatalf("facilities table: %v", err)
	}
	for _, row := range rows {
		if loc, ok := colIntAt(row, facilityLocCol, 0); ok && loc == locID {
			return row.ID()
		}
	}
	t.Fatalf("no facility row with loc %d", locID)
	return 0
}

// buildFacilityBoat gives the player a boat with the
// facility built and boards it at the Pandemonium.
func buildFacilityBoat(t *testing.T, s *shared, core *game.Sailing, p *game.Player, facilityRow int) (*game.Boat, *game.OwnedBoat, int) {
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
			given, ok := core.GiveBoat(p, boatType, "the_pandemonium", s.randomBoatName())
			if !ok {
				t.Fatal("GiveBoat refused")
			}
			owned := boatBySlot(p, given.Slot)
			s.tables.setFacility(owned, spot.ID, facilityRow)
			if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
				t.Fatalf("Board refused: %s", refusal)
			}
			return core.InstanceAboard(p), owned, spot.ID
		}
	}
	t.Fatalf("no boat type allows facility row %d", facilityRow)
	return nil, nil, 0
}

func specLoc(t *testing.T, s *shared, boat *game.Boat, locID int) game.BoatDeckLoc {
	t.Helper()
	spec, ok := s.boatManager().GetSpec(boat)
	if !ok {
		t.Fatal("no boat spec")
	}
	for _, loc := range spec.Locs {
		if loc.ID == locID {
			return loc
		}
	}
	t.Fatalf("boat has no loc %d", locID)
	return game.BoatDeckLoc{}
}

func deckTileOf(boat *game.Boat, loc game.BoatDeckLoc) game.Location {
	return game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: loc.Level}
}

func TestBoardBoatAtGangplank(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("boarder2")
	if _, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	tile := gangplankTile(t, s, "the_pandemonium")
	p.SetLocation(tile)
	event := &plugins.ObjectInteractionEvent{Player: p, Location: tile}
	if !s.boardBoat(event) {
		t.Fatal("boardBoat fell through at a port gangplank")
	}
	processTicks(3)
	if core.InstanceAboard(p) == nil {
		t.Fatal("not aboard after boarding")
	}
	if !hasMessage(session, "You board your boat.") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestBoardRefusedBoatElsewhere(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("refused")
	dock := otherDock(t, s)
	if _, ok := core.GiveBoat(p, "raft", dock.ID, s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	tile := gangplankTile(t, s, "the_pandemonium")
	p.SetLocation(tile)
	event := &plugins.ObjectInteractionEvent{Player: p, Location: tile}
	if !s.boardBoat(event) {
		t.Fatal("boardBoat fell through")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("boarding refusal did not open a message box")
	}
	processTicks(3)
	if core.InstanceAboard(p) != nil {
		t.Fatal("boarded a boat moored elsewhere")
	}
}

func TestDisembarkDocked(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("leaver")
	boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	tile := gangplankTile(t, s, "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: p, Location: tile}
	if !s.disembarkBoat(event) {
		t.Fatal("disembarkBoat fell through aboard")
	}
	processTicks(3)
	if core.InstanceAboard(p) != nil {
		t.Fatal("still aboard after disembarking")
	}
	if !hasMessageContaining(session, "You disembark at ") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestDisembarkNotDockedDocksAndLeaves(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("docker")
	p.Skills().SetMaxLevel(game.SkillSailing, 99)
	p.Skills().SetCurrentLevel(game.SkillSailing, 99, true)
	boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	// Docked elsewhere on paper; the boat still sits at
	// the Pandemonium, so disembarking here docks it.
	if refusal := core.Dock(p, otherDock(t, s).ID); refusal != "" {
		t.Fatalf("Dock refused: %s", refusal)
	}
	tile := gangplankTile(t, s, "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: p, Location: tile}
	if !s.disembarkBoat(event) {
		t.Fatal("disembarkBoat fell through")
	}
	processTicks(3)
	if core.InstanceAboard(p) != nil {
		t.Fatal("still aboard after disembarking")
	}
	if !hasMessageContaining(session, "and disembark.") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestDisembarkTooFar(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("faraway")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.boatManager().Teleport(boat, game.BoatTeleportTarget{
		FineX: boat.FineX + 200*game.FineUnitsPerTile,
		FineY: boat.FineY,
	})
	tile := gangplankTile(t, s, "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: p, Location: tile}
	if !s.disembarkBoat(event) {
		t.Fatal("disembarkBoat fell through")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("too-far refusal did not open a message box")
	}
	processTicks(3)
	if core.InstanceAboard(p) == nil {
		t.Fatal("disembarked from far away")
	}
}

func TestGuestBoardAndDisembark(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	owner, _ := newSailingTestPlayer("captain")
	guest, guestSession := newSailingTestPlayer("visitor")
	defer installPlayers(owner, guest)()
	boardOwnBoat(t, s, core, owner, "raft", "the_pandemonium")
	dock := s.dockByID("the_pandemonium")
	guest.SetLocation(gangplankTile(t, s, "the_pandemonium"))
	s.boardBoatOf(guest, dock, owner.Username)
	processTicks(3)
	if core.GuestBoat(guest) == nil {
		t.Fatalf("guest not aboard; messages = %v", guestSession.messages)
	}
	tile := gangplankTile(t, s, "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: guest, Location: tile}
	if !s.disembarkBoat(event) {
		t.Fatal("guest disembark fell through")
	}
	processTicks(3)
	if core.GuestBoat(guest) != nil {
		t.Fatal("guest still aboard after disembarking")
	}
	if !hasMessageContaining(guestSession, "You disembark at ") {
		t.Fatalf("guest messages = %v", guestSession.messages)
	}
}

func TestGuestBoardOffline(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	guest, session := newSailingTestPlayer("visitor2")
	defer installPlayers(guest)()
	dock := s.dockByID("the_pandemonium")
	guest.SetLocation(gangplankTile(t, s, "the_pandemonium"))
	s.boardBoatOf(guest, dock, "no such captain")
	if !hasMessage(session, friendOffline) {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestLevelRefusal(t *testing.T) {
	_, _, _ = newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("novice")
	dock := &PortRow{Level: 10}
	if got := levelRefusal(p, dock, "disembark"); got != "You need a Sailing level of 10 to disembark here." {
		t.Fatalf("levelRefusal = %q", got)
	}
	// A boost counts at a port, not at a mooring point.
	p.Skills().SetMaxLevel(game.SkillSailing, 5)
	p.Skills().SetCurrentLevel(game.SkillSailing, 10, true)
	if got := levelRefusal(p, dock, "dock"); got != "" {
		t.Fatalf("boosted port refusal = %q", got)
	}
	mooring := &PortRow{Level: 10, MooringPoint: true}
	if got := levelRefusal(p, mooring, "dock"); got != "You need a Sailing level of 10 to dock here." {
		t.Fatalf("mooring refusal = %q", got)
	}
}

func TestDockAtBuoy(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("buoydocker")
	p.Skills().SetMaxLevel(game.SkillSailing, 99)
	p.Skills().SetCurrentLevel(game.SkillSailing, 99, true)
	boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	var buoyDock *PortRow
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		if dock.ID != "the_pandemonium" && dock.Buoy != nil {
			buoyDock = dock
			break
		}
	}
	if buoyDock == nil {
		t.Skip("no dock with a buoy in the tables")
	}
	event := &plugins.ObjectInteractionEvent{
		Player:   p,
		Location: game.Location{X: buoyDock.Buoy.X, Y: buoyDock.Buoy.Y, Z: buoyDock.Buoy.Z},
	}
	if !s.dockAtBuoyOp(event) {
		t.Fatal("dockAtBuoyOp fell through aboard")
	}
	if !hasMessageContaining(session, "You dock the boat at ") {
		t.Fatalf("messages = %v", session.messages)
	}
	owned := core.ActiveBoat(p)
	if core.LastPortOf(*owned) != buoyDock.ID {
		t.Fatalf("last port = %q, want %q", core.LastPortOf(*owned), buoyDock.ID)
	}
}
