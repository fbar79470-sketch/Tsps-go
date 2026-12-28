// The shipyard's facility builds (ShipyardFacilities.
// Sailing.js): from the shown boat's deck, an empty hotspot
// is built on through the customisation interface and a
// built facility is removed or replaced. Facilities are
// built by hand: a saw and a hammer, the facility's
// materials and its Construction XP, at once (no task).
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// capturedWindMote is a kept material, as in a part
	// build: required, never consumed
	// (ShipyardFacilities.Sailing.js:14, keptMaterials).
	capturedWindMote    = 31745
	animFacilityBuild   = 3676
	animFacilityRemove  = 3685
	soundFacilityBuild  = 938
	soundFacilityRemove = 10753
	emptyHoldFirst      = "You'll need to empty your cargo hold first."
	needToolsMessage    = "You need a saw and a hammer in order to build a<br>facility."
)

// facilityCostEvent is the "sailing:facility-cost" query:
// a provider (Pandemonium's crate) sets Provided to waive
// the materials and the XP (ShipyardFacilities.Sailing.js:113-118).
type facilityCostEvent struct {
	Player   *game.Player
	Boat     *game.OwnedBoat
	Hotspot  int
	Facility int
	Provided bool
}

// facilityBuiltEvent is the "sailing:facility-built" emit
// (ShipyardFacilities.Sailing.js:130).
type facilityBuiltEvent struct {
	Player   *game.Player
	Boat     *game.OwnedBoat
	Hotspot  int
	Facility int
	Provided bool
}

// cargoFitsAfter reports whether the boat's cargo fits
// with a facility changed (built: row, removed: 0); if
// not, the build is refused (ShipyardFacilities.Sailing.js:62-75).
func (s *shared) cargoFitsAfter(p *game.Player, boat *game.OwnedBoat, hotspot, row int) bool {
	temp := *boat
	temp.Facilities = s.tables.facilitiesOf(boat)
	temp.HotspotData = nil
	s.tables.setFacility(&temp, hotspot, row)
	if fitCargoInto(boat, s.tables.cargoCapacityOf(&temp)) {
		return true
	}
	p.SendMessage(emptyHoldFirst)
	return false
}

// hasFacilityTools reports whether the player has both a
// saw and a hammer (ShipyardFacilities.Sailing.js:78-80).
func (s *shared) hasFacilityTools(p *game.Player) bool {
	saws, hammers := s.shipyardTools()
	return hasTool(p, saws) && hasTool(p, hammers)
}

// checkTools refuses a facility build without the tools:
// 939 closes and an item box says what's needed, and the
// hotspot's options reopen behind it. True means refused
// (ShipyardFacilities.Sailing.js:83-102).
func (s *shared) checkTools(p *game.Player, visit *shipyardVisit, hotspot int) bool {
	if s.hasFacilityTools(p) {
		return false
	}
	s.closeCustomisation(p)
	s.shipyardTools()
	// The reopen only runs while its dialogue is still
	// current (TS compares the chain's current entry to the
	// action entry itself).
	var reopen game.Dialogue
	reopen = game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.later(p, 1, func() {
			// The chain ends here, and the box goes as 939
			// comes back.
			dialogues := p.GetDialogueManager()
			if dialogues.GetCurrent() != reopen {
				return
			}
			dialogues.Reset()
			sendInterfaceRemoval(p)
			if s.aboardVisit(p) == visit {
				s.openCustomisation(p, visit, &hotspot, s.tables.optionSlots(ownedBoatAt(p, visit.slot), hotspot))
			}
		})
	}))
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewDoubleItemStatementDialogue(0, s.shipyardState.sawID, s.shipyardState.hammerID, needToolsMessage)).
		Add(reopen))
	return true
}

// buildOnHotspot builds the chosen facility on the
// hotspot (ShipyardFacilities.Sailing.js:105-132). True
// means the customisation stays as it is (already built,
// or refused with 939 closed); false redraws it.
func (s *shared) buildOnHotspot(p *game.Player, visit *shipyardVisit, hotspot, row int) bool {
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil || s.tables == nil {
		return false
	}
	if !s.tables.allows(boat, hotspot, row) {
		return false
	}
	if s.checkTools(p, visit, hotspot) {
		return true
	}
	schematic := &schematicCanBuildEvent{Player: p, Row: row}
	s.emitEvent("sailing:schematic-can-build", schematic)
	if schematic.Allow != nil && !*schematic.Allow {
		return false
	}
	if s.tables.facilityAt(boat, hotspot) == row {
		p.SendMessage("Your boat already has that.")
		return false
	}
	requirements := s.tables.facilityRequirements(row)
	cost := &facilityCostEvent{Player: p, Boat: boat, Hotspot: hotspot, Facility: row}
	s.emitEvent("sailing:facility-cost", cost)
	// Another plugin may cover the materials (Pandemonium's
	// Junior Jim does for the raft's cargo hold); the levels
	// still apply.
	needs := requirements
	if cost.Provided {
		needs.Materials = nil
	}
	if refused := buildRefusal(p, needs); refused != "" {
		p.SendMessage(refused)
		return false
	}
	if !s.cargoFitsAfter(p, boat, hotspot, row) {
		return false
	}
	if !cost.Provided {
		for _, material := range requirements.Materials {
			if material[0] != capturedWindMote {
				p.Inventory().Delete(material[0], material[1])
			}
		}
	}
	s.tables.setFacility(boat, hotspot, row)
	s.closeCustomisation(p)
	if !cost.Provided {
		grantXP(p, game.SkillConstruction, s.tables.facilityXP(row))
	}
	p.PerformAnimation(animFacilityBuild, 0)
	playSound(p, soundFacilityBuild, 0)
	s.showHotspot(p, visit, hotspot)
	s.emitEvent("sailing:facility-built", &facilityBuiltEvent{
		Player: p, Boat: boat, Hotspot: hotspot, Facility: row, Provided: cost.Provided,
	})
	return true
}

// facilityXP is a facility's Construction XP: the parts
// data's facilityXp by the facility's name
// (ShipyardFacilities.Sailing.js:54-56).
func (t *Tables) facilityXP(row int) float64 {
	if t == nil {
		return 0
	}
	dbRow := t.dbRow(row)
	if dbRow == nil {
		return 0
	}
	return t.PartsXP.FacilityXP[dbRow.String(facilityNameCol)]
}

// showHotspot shows a hotspot's built facility on the
// shown boat and describes it (ShipyardFacilities.
// Sailing.js:135-145).
func (s *shared) showHotspot(p *game.Player, visit *shipyardVisit, hotspot int) {
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil || visit.shown == nil || s.tables == nil {
		return
	}
	// The shown loc is the at-sea loc (a retracted anchor
	// shows retracted) with the shipyard's op flags, or the
	// placeholder when empty.
	locs := s.shipyardLocs(boat, s.tables.hotspotLocs(boat, false))
	spot, ok := s.hotspotSpec(boat.Type, hotspot)
	if !ok {
		return
	}
	if manager := s.boatManager(); manager != nil {
		for _, loc := range locs {
			if loc.X == spot.X && loc.Y == spot.Y {
				manager.SetDeckLoc(visit.shown, loc)
				break
			}
		}
	}
	if hotspot >= 0 && hotspot < len(hotspotVarbits) {
		sendVarbit(p, hotspotVarbits[hotspot], s.tables.facilitiesOf(boat)[hotspot])
	}
	s.sendBoatVarbits(p)
}

// hotspotSpec returns a boat type's hotspot spec by id.
func (s *shared) hotspotSpec(boatType string, hotspotID int) (hotspot, bool) {
	if s.tables == nil {
		return hotspot{}, false
	}
	for _, spot := range s.tables.hotspotsOf(boatType) {
		if spot.ID == hotspotID {
			return spot, true
		}
	}
	return hotspot{}, false
}

// buildHotspot is the empty hotspot's Build: the
// customisation for what can go there
// (ShipyardFacilities.Sailing.js:148-153).
func (s *shared) buildHotspot(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	visit := s.aboardVisit(p)
	if visit == nil || s.tables == nil {
		return
	}
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil {
		return
	}
	spot := s.tables.hotspotAt(boat, event.Location.X-visit.shown.DeckBaseX(), event.Location.Y-visit.shown.DeckBaseY())
	if spot < 0 {
		return
	}
	event.Handled = true
	s.openCustomisation(p, visit, &spot, s.tables.optionSlots(boat, spot))
}

// modifyFacility is a built facility's Modify: remove it,
// or replace it through the customisation
// (ShipyardFacilities.Sailing.js:156-185).
func (s *shared) modifyFacility(event *plugins.ObjectInteractionEvent) {
	if event.ClickType != 5 || event.Definition == nil {
		return
	}
	interactions := event.Definition.Interactions()
	if len(interactions) <= 4 || interactions[4] != "Modify" {
		return
	}
	p := event.Player
	visit := s.aboardVisit(p)
	if visit == nil || s.tables == nil {
		return
	}
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil {
		return
	}
	spot := s.tables.hotspotAt(boat, event.Location.X-visit.shown.DeckBaseX(), event.Location.Y-visit.shown.DeckBaseY())
	if spot < 0 || s.tables.facilityAt(boat, spot) == 0 {
		return
	}
	event.Handled = true
	s.api.SendMultiChatboxPrompt(p, "How would you like to modify this facility?",
		"Completely remove it.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			if s.aboardVisit(player) != visit {
				return
			}
			s.api.SendMultiChatboxPrompt(player, "Really remove it?",
				"Yes.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
					if s.aboardVisit(player) == visit {
						s.removeFacility(player, visit, spot)
					}
				}),
				"No.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}))
		}),
		"Replace it.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			if s.aboardVisit(player) == visit {
				s.openCustomisation(player, visit, &spot, s.tables.optionSlots(ownedBoatAt(player, visit.slot), spot))
			}
		}),
		"Do nothing.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}))
}

// removeFacility removes a hotspot's facility: no
// materials back, no XP (ShipyardFacilities.Sailing.js:188-197).
func (s *shared) removeFacility(p *game.Player, visit *shipyardVisit, hotspot int) {
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil || s.tables == nil || s.tables.facilityAt(boat, hotspot) == 0 {
		return
	}
	if !s.cargoFitsAfter(p, boat, hotspot, 0) {
		return
	}
	s.tables.setFacility(boat, hotspot, 0)
	p.PerformAnimation(animFacilityRemove, 0)
	playSound(p, soundFacilityRemove, 0)
	s.showHotspot(p, visit, hotspot)
}

// clickFacilityBuild is a Build in a hotspot's
// customisation (ShipyardFacilities.Sailing.js:200-208).
func (s *shared) clickFacilityBuild(event *plugins.InterfaceActionClickEvent) {
	if !isBuildTrigger(event) {
		return
	}
	p := event.Player
	visit := s.aboardVisit(p)
	if visit == nil || visit.hotspot == nil {
		return
	}
	event.Handled = true
	optionRow, ok := readOptionRow(event.ArgsData)
	if !ok || !s.buildOnHotspot(p, visit, *visit.hotspot, optionRow) {
		s.refreshCustomisation(p)
	}
}

// registerShipyardFacilities wires the facility builds
// (ShipyardFacilities.Sailing.js register).
func (s *shared) registerShipyardFacilities() {
	s.api.OnObjectInteractionNamed("Facility hotspot", map[string]plugins.ObjectInteractionHandler{
		"Build": func(event *plugins.ObjectInteractionEvent) bool {
			s.buildHotspot(event)
			return event.Handled
		},
	})
	s.api.OnObjectInteraction(s.modifyFacility)
	s.api.OnInterfaceActionClick(s.clickFacilityBuild)
}
