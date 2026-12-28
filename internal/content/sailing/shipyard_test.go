package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// tickSailingTasks processes the plugin task manager for n
// ticks starting after cycle.
func tickSailingTasks(s *shared, cycle *int64, n int) {
	for i := 0; i < n; i++ {
		*cycle++
		s.tasks.Process(*cycle)
	}
}

// answerQuests installs a quest:is-complete answerer for
// the named quests.
func answerQuests(hub *plugins.Hub, complete map[string]bool) {
	hub.SubscribeCustomEvent("quest:is-complete", func(payload any) {
		if request, ok := payload.(*chartQuestRequest); ok {
			request.Complete = complete[request.Key]
		}
	})
}

// shipyardTestDock returns a dock with a shipwright and a
// shipyard return.
func shipyardTestDock(t *testing.T, s *shared) *PortRow {
	t.Helper()
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		if dock.Shipwright != "" && dock.ShipyardReturn != nil {
			return dock
		}
	}
	t.Fatal("no dock with a shipwright and a shipyard return")
	return nil
}

func giveTestBoat(t *testing.T, s *shared, core *game.Sailing, p *game.Player, boatType, dockID string) *game.OwnedBoat {
	t.Helper()
	p.NeedsPlacement = false
	p.SetItemDefinitions(portTestDefs{s: s})
	boat, ok := core.GiveBoat(p, boatType, dockID, s.randomBoatName())
	if !ok {
		t.Fatalf("GiveBoat(%s at %s) refused", boatType, dockID)
	}
	return ownedBoatAt(p, boat.Slot)
}

func setTestLevels(p *game.Player, sailing, construction int) {
	p.Skills().SetMaxLevel(game.SkillSailing, sailing)
	p.Skills().SetCurrentLevel(game.SkillSailing, sailing, true)
	p.Skills().SetMaxLevel(game.SkillConstruction, construction)
	p.Skills().SetCurrentLevel(game.SkillConstruction, construction, true)
}

func zigzagEncode(value int) []byte {
	encoded := uint32((value << 1) ^ (value >> 31))
	var out []byte
	for {
		b := byte(encoded & 0x7f)
		encoded >>= 7
		if encoded == 0 {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

func enterTestShipyard(t *testing.T, s *shared, p *game.Player, dock *PortRow, slot int, cycle *int64) *shipyardVisit {
	t.Helper()
	s.enterShipyard(p, dock, slot)
	tickSailingTasks(s, cycle, 2)
	// The world tick places the player after the move; the
	// test world has no placement pass.
	p.NeedsPlacement = false
	visit := s.shipyardVisitOf(p)
	if visit == nil {
		t.Fatal("no shipyard visit after entering")
	}
	return visit
}

func TestShipyardVisitFlow(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("visitor")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "raft", dock.ID)
	p.SetLocation(game.Location{X: dock.ShipyardReturn.X, Y: dock.ShipyardReturn.Y, Z: 0})

	ended := 0
	hub.SubscribeCustomEvent("sailing:shipyard-visit-ended", func(payload any) { ended++ })

	var cycle int64
	visit := enterTestShipyard(t, s, p, dock, boat.Slot, &cycle)
	if p.Location() != shipyardArrival {
		t.Fatalf("player at %v, want the shipyard arrival %v", p.Location(), shipyardArrival)
	}
	if visit.shown == nil {
		t.Fatal("no boat shown in the shipyard")
	}
	if session.varbits[varbitShipyardMode] != 1 || session.varbits[varbitShipyardBoatAngle] != 1536 {
		t.Fatalf("shipyard varbits = %d/%d, want 1/1536",
			session.varbits[varbitShipyardMode], session.varbits[varbitShipyardBoatAngle])
	}
	if session.varbits[varbitSailingIntro] != 50 {
		t.Fatalf("sailing intro = %d, want 50 for the visit", session.varbits[varbitSailingIntro])
	}

	// Board at the gangplank, then disembark.
	if !s.boardShipyardBoat(p, game.Location{X: shipyardGangplankX, Y: shipyardGangplankY, Z: 0}) {
		t.Fatal("boarding the shown boat refused")
	}
	if !visit.aboard {
		t.Fatal("visit not aboard after boarding")
	}
	if aboard := s.boatManager().GetBoatAboard(&p.Mobile); aboard != visit.shown {
		t.Fatalf("boat aboard = %v, want the shown boat", aboard)
	}
	if !visit.shown.ContainsDeckTile(p.Location().X, p.Location().Y) {
		t.Fatalf("player at %v, not on the shown boat's deck", p.Location())
	}
	if !s.disembarkShipyardBoat(p, game.Location{X: shipyardGangplankX, Y: shipyardGangplankY, Z: 0}) {
		t.Fatal("disembarking refused")
	}
	if visit.aboard || p.Location() != shipyardLanding {
		t.Fatalf("after disembark aboard=%v at %v", visit.aboard, p.Location())
	}

	// Exit through the portal: back beside the shipwright.
	s.exitShipyard(&plugins.ObjectInteractionEvent{Player: p})
	tickSailingTasks(s, &cycle, 3)
	if s.shipyardVisitOf(p) != nil {
		t.Fatal("visit still open after exiting")
	}
	if inShipyard(p.Location()) {
		t.Fatalf("player still in the shipyard at %v", p.Location())
	}
	if ended != 1 {
		t.Fatalf("shipyard-visit-ended fired %d times, want 1", ended)
	}
	if session.varbits[varbitShipyardMode] != 0 {
		t.Fatalf("shipyard mode = %d after exit, want 0", session.varbits[varbitShipyardMode])
	}
}

func TestShipyardPartBuild(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("builder")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "raft", dock.ID)
	setTestLevels(p, 99, 99)

	// A hull option the raft doesn't have yet.
	var optionRow int
	var option boatOption
	for _, row := range s.tables.partOptions("raft", "hull") {
		if candidate, ok := s.tables.optionFor(boat, row); ok && !hasBuilt(boat, candidate) {
			optionRow, option = row, candidate
			break
		}
	}
	if optionRow == 0 {
		t.Fatal("no unbuilt hull option for the raft")
	}
	requirements := s.tables.requirementsOf("hull", optionRow)

	var cycle int64
	visit := enterTestShipyard(t, s, p, dock, boat.Slot, &cycle)
	s.openCustomisation(p, visit, nil, partOptionSlots)
	if p.GetInterfaceId() != customisationGroup {
		t.Fatalf("interface = %d, want %d", p.GetInterfaceId(), customisationGroup)
	}

	click := func() {
		s.clickCustomisation(&plugins.InterfaceActionClickEvent{
			Player: p, GroupID: customisationGroup, ChildID: customisationOptions,
			ScriptTrigger: true, ArgsData: zigzagEncode(optionRow),
		})
	}

	// Without the materials the build is refused.
	click()
	refused := false
	for _, message := range session.messages {
		if message == "You don't have the materials needed to build that." {
			refused = true
		}
	}
	if !refused {
		t.Fatalf("messages = %v, want the materials refusal", session.messages)
	}
	if hasBuilt(boat, option) {
		t.Fatal("the refused build changed the boat")
	}

	// With the materials it builds and pays Construction XP.
	for _, material := range requirements.Materials {
		p.Inventory().Adds(material[0], material[1])
	}
	xpBefore := p.Skills().Experience(game.SkillConstruction)
	click()
	if !hasBuilt(boat, option) {
		t.Fatal("the build did not change the boat's hull")
	}
	for _, material := range requirements.Materials {
		if keptMaterials[material[0]] {
			continue
		}
		if held := p.Inventory().GetAmount(material[0]); held != 0 {
			t.Fatalf("material %d held = %d after the build, want 0", material[0], held)
		}
	}
	tickSailingTasks(s, &cycle, rebuildFadeTicks+2)
	if got := p.Skills().Experience(game.SkillConstruction); got <= xpBefore {
		t.Fatalf("construction XP = %d, want more than %d after the swap", got, xpBefore)
	}

	// Building the same option again is refused.
	s.openCustomisation(p, visit, nil, partOptionSlots)
	click()
	already := false
	for _, message := range session.messages {
		if message == "Your boat already has that." {
			already = true
		}
	}
	if !already {
		t.Fatalf("messages = %v, want the already-built refusal", session.messages)
	}
}

func TestShipyardFacilityBuildAndRemove(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("fitter")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "skiff", dock.ID)
	setTestLevels(p, 99, 99)

	spots := s.tables.hotspotsOf("skiff")
	if len(spots) == 0 {
		t.Fatal("the skiff has no hotspots")
	}
	spot := spots[0]
	if len(spot.Allowed) == 0 {
		t.Fatal("the skiff's first hotspot allows nothing")
	}
	facility := spot.Allowed[0]
	if s.tables.facilityAt(boat, spot.ID) == facility {
		if len(spot.Allowed) < 2 {
			t.Skip("the hotspot's only facility is already built")
		}
		facility = spot.Allowed[1]
	}
	requirements := s.tables.facilityRequirements(facility)

	var cycle int64
	visit := enterTestShipyard(t, s, p, dock, boat.Slot, &cycle)
	if !s.boardShipyardBoat(p, game.Location{X: shipyardGangplankX, Y: shipyardGangplankY, Z: 0}) {
		t.Fatal("boarding refused")
	}

	// Without the tools the build is refused with the item box.
	if !s.buildOnHotspot(p, visit, spot.ID, facility) {
		t.Fatal("the tools refusal should claim the build")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("the tools refusal showed no dialogue")
	}
	p.GetDialogueManager().Reset()
	if s.tables.facilityAt(boat, spot.ID) == facility {
		t.Fatal("the facility built without tools")
	}

	// With tools and materials it builds and pays XP.
	saws, hammers := s.shipyardTools()
	if len(saws) == 0 || len(hammers) == 0 {
		t.Fatal("saw/hammer ids unresolved")
	}
	p.Inventory().Adds(saws[0], 1)
	p.Inventory().Adds(hammers[0], 1)
	for _, material := range requirements.Materials {
		p.Inventory().Adds(material[0], material[1])
	}
	xpBefore := p.Skills().Experience(game.SkillConstruction)
	s.openCustomisation(p, visit, &spot.ID, s.tables.optionSlots(boat, spot.ID))
	s.clickFacilityBuild(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: customisationGroup, ChildID: customisationOptions,
		ScriptTrigger: true, ArgsData: zigzagEncode(facility),
	})
	if got := s.tables.facilityAt(boat, spot.ID); got != facility {
		t.Fatalf("facility at hotspot = %d, want %d", got, facility)
	}
	if got := p.Skills().Experience(game.SkillConstruction); got <= xpBefore {
		t.Fatalf("construction XP = %d, want more than %d", got, xpBefore)
	}

	// Removing it empties the hotspot.
	s.removeFacility(p, visit, spot.ID)
	if got := s.tables.facilityAt(boat, spot.ID); got != 0 {
		t.Fatalf("facility after removal = %d, want 0", got)
	}
}
