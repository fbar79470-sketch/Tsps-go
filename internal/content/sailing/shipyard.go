// The shipyard (Shipyard.Sailing.js + ShipyardFacilities.
// Sailing.js) — slice B.
//
// A shipwright's Customise-boat takes the player to the
// shipyard with the chosen boat shown owner-only; the boat
// schematics (interface 939) swap its parts, the boat's own
// gangplank puts the player on its deck where facilities
// are built (shipyard_facilities.go), and the portal returns
// them to the dock. Every build costs the option's
// materials and gives Construction XP; the old part isn't
// refunded.
package sailing

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// shipyardState is the slice state: each player's shipyard
// visit, plus the lazily resolved tool and schematic cache
// ids the slice's units share.
type shipyardState struct {
	visits map[*game.Player]*shipyardVisit

	toolsResolved bool
	saws          []int
	hammers       []int
	sawID         int
	hammerID      int

	schematicsResolved bool
	schematics         []schematicResolved
	seqDig             int
	seqOpenChest       int
	inventoryItemsUID  int
}

// shipyardVisit is one player's shipyard visit
// (Shipyard.Sailing.js visits): the boat slot being
// customised, the dock the visit started from, where the
// player stood with the shipwright, the boat shown, whether
// they're aboard it, and the hotspot the customisation
// interface is building on (nil: the boat's parts).
type shipyardVisit struct {
	slot         int
	dockID       string
	from         game.Location
	shown        *game.Boat
	aboard       bool
	hotspot      *int
	sailingIntro int
	questVisit   bool
	pendingXP    float64
}

// Where the player and their boat stand in the shipyard
// (map square 32, 42), as captured (Shipyard.Sailing.js:27-36).
var (
	shipyardArrival  = game.Location{X: 2084, Y: 2730, Z: 0}
	shipyardBoatTile = game.BoatPlacement{FineX: 2091*128 + 64, FineY: 2724 * 128, Level: 0, Angle: 1536}
	shipyardLanding  = game.Location{X: 2086, Y: 2724, Z: 0}
)

const (
	shipyardGangplankX = 2087
	shipyardGangplankY = 2723
	shipyardGangplank  = 59719

	shipyardMinX = 2048
	shipyardMaxX = 2111
	shipyardMinY = 2688
	shipyardMaxY = 2751
)

// The customisation interface (Shipyard.Sailing.js:38-66).
const (
	varbitShipyardBoatAngle   = 19519
	varbitShipyardBoatOffset  = 19520
	varbitCustomisationType   = 19523
	varbitCustomisationSpot   = 19524
	varbitCustomisationSlot   = 19525
	customisationTypeFacility = 1
	partOptionSlots           = 50
	varpCustomisationBoat     = 5190
	customisationGroup        = 939
	customisationOptions      = 17
	scriptCustomisationInit   = 8809
	ifEventScriptTrigger      = 1 << 23
	rebuildFadeTicks          = 4
	soundSwap                 = 2104
	soundSwapAfter            = 2103
	soundSwapAfterDelay       = 15
	soundTakeTool             = 2582
)

// partNames is how each part is named when swapped
// (Shipyard.Sailing.js:60-63): "…the hull of your boat.",
// "…the helm on your boat."
var partNames = map[string]string{
	"hull": "hull of", "keel": "keel of", "trim": "trim of",
	"sails": "mast and sails on", "helm": "helm on", "flag": "flag on", "brazier": "brazier on",
}

// toolCrate is one of the yard's tool crates
// (Shipyard.Sailing.js:70-73).
type toolCrate struct {
	saw  bool
	name string
}

var toolCrates = map[string]toolCrate{
	"Crate of saws":    {saw: true, name: "saw"},
	"Crate of hammers": {saw: false, name: "hammer"},
}

// schematicCanBuildEvent is the "sailing:schematic-can-build"
// query (Shipyard.Sailing.js:276-278): the schematics slice
// answers Allow false for a row whose schematic is unread.
type schematicCanBuildEvent struct {
	Player *game.Player
	Row    int
	Allow  *bool
}

// shipyardVisitEndedEvent is the "sailing:shipyard-visit-ended"
// emit (Shipyard.Sailing.js:167).
type shipyardVisitEndedEvent struct {
	Player     *game.Player
	QuestVisit bool
}

// shipyardExitedEvent is the "sailing:shipyard-exited" emit
// (Shipyard.Sailing.js:434).
type shipyardExitedEvent struct {
	Player *game.Player
}

// bankPinGuardEvent is the "bank-pin:guard" query: a locked
// PIN answers Locked and later runs Resume. No Bank PIN
// content exists in Go, so the guard is unanswered and
// never locks (the construction bank-pin precedent).
type bankPinGuardEvent struct {
	Player  *game.Player
	Feature string
	Resume  func()
	Locked  bool
}

// bankPinLocked asks the bank-pin guard; true means the PIN
// is locked and the service must stop (it reopens through
// Resume once unlocked).
func (s *shared) bankPinLocked(p *game.Player, feature string, resume func()) bool {
	request := &bankPinGuardEvent{Player: p, Feature: feature, Resume: resume}
	s.emitEvent("bank-pin:guard", request)
	return request.Locked
}

// ownedBoatAt returns the player's owned boat in a slot
// (Shipyard.Sailing.js ownedBoat).
func ownedBoatAt(p *game.Player, slot int) *game.OwnedBoat {
	if p == nil {
		return nil
	}
	state := p.GetSailing()
	if state == nil {
		return nil
	}
	for i := range state.Boats {
		if state.Boats[i].Slot == slot {
			return &state.Boats[i]
		}
	}
	return nil
}

// visitedBoat returns the boat being customised in the
// shipyard (Shipyard.Sailing.js visitedBoat).
func (s *shared) visitedBoat(p *game.Player) *game.OwnedBoat {
	if s.shipyardState == nil {
		return nil
	}
	if visit := s.shipyardState.visits[p]; visit != nil {
		return ownedBoatAt(p, visit.slot)
	}
	return nil
}

// shipyardVisitOf returns the player's visit, or nil.
func (s *shared) shipyardVisitOf(p *game.Player) *shipyardVisit {
	if s == nil || s.shipyardState == nil {
		return nil
	}
	return s.shipyardState.visits[p]
}

// aboardVisit returns the visit of a player aboard the boat
// shown in the shipyard (Shipyard.Sailing.js aboardVisit).
func (s *shared) aboardVisit(p *game.Player) *shipyardVisit {
	visit := s.shipyardVisitOf(p)
	if visit != nil && visit.aboard && visit.shown != nil {
		return visit
	}
	return nil
}

func inShipyard(location game.Location) bool {
	return location.X >= shipyardMinX && location.X <= shipyardMaxX &&
		location.Y >= shipyardMinY && location.Y <= shipyardMaxY
}

func atShipyardGangplank(location game.Location) bool {
	return location.X == shipyardGangplankX && location.Y == shipyardGangplankY
}

// dockForShipwright returns the dock whose shipwright has a
// name (the resolved form's name: Junior Jim's spawned
// parent is nameless, its varbit form is Junior Jim).
func (s *shared) dockForShipwright(name string) *PortRow {
	if !s.ready() || name == "" {
		return nil
	}
	for i := range s.tables.Ports {
		if s.tables.Ports[i].Shipwright == name {
			return &s.tables.Ports[i]
		}
	}
	return nil
}

// shipwrightNames returns the unique shipwright names the
// docks name, in dock order.
func (s *shared) shipwrightNames() []string {
	if !s.ready() {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, dock := range s.tables.Ports {
		if dock.Shipwright != "" && !seen[dock.Shipwright] {
			seen[dock.Shipwright] = true
			names = append(names, dock.Shipwright)
		}
	}
	return names
}

// toolIdentifiers are the ItemIdentifiers ids the TS units
// name (ShipyardFacilities.Sailing.js SAWS/HAMMERS,
// ShipwrightsWorkbench.Sailing.js tools): the saw gamevals
// don't resolve in rev 242, so the ids are transcribed and
// verified against the cache item names.
var toolIdentifiers = map[string]struct {
	id   int
	name string
}{
	"SAW":                      {8794, "Saw"},
	"CRYSTAL_SAW":              {9625, "Crystal saw"},
	"AMYS_SAW":                 {24880, "Amy's saw"},
	"AMYS_SAW_OFF_HAND_":       {29774, "Amy's saw (off-hand)"},
	"HAMMER":                   {2347, "Hammer"},
	"IMCANDO_HAMMER":           {25644, "Imcando hammer"},
	"IMCANDO_HAMMER_OFF_HAND_": {29775, "Imcando hammer (off-hand)"},
}

// toolID resolves an ItemIdentifiers tool name to its item
// id, verified against the cache.
func (s *shared) toolID(name string) int {
	identifier, ok := toolIdentifiers[name]
	if !ok || s.tables == nil || s.tables.defs == nil {
		return -1
	}
	if item := s.tables.defs.GetItem(identifier.id); item != nil && item.Name == identifier.name {
		return identifier.id
	}
	return s.tables.itemIDByName(identifier.name)
}

// shipyardTools resolves the saw and hammer item ids the
// facility builds use (ShipyardFacilities.Sailing.js
// SAWS/HAMMERS). Unresolved ids are left out.
func (s *shared) shipyardTools() (saws, hammers []int) {
	st := s.shipyardState
	if st.toolsResolved {
		return st.saws, st.hammers
	}
	st.toolsResolved = true
	st.sawID = s.toolID("SAW")
	st.hammerID = s.toolID("HAMMER")
	for _, name := range []string{"SAW", "CRYSTAL_SAW", "AMYS_SAW", "AMYS_SAW_OFF_HAND_"} {
		if id := s.toolID(name); id >= 0 {
			st.saws = append(st.saws, id)
		}
	}
	for _, name := range []string{"HAMMER", "IMCANDO_HAMMER", "IMCANDO_HAMMER_OFF_HAND_"} {
		if id := s.toolID(name); id >= 0 {
			st.hammers = append(st.hammers, id)
		}
	}
	return st.saws, st.hammers
}

// hasTool reports whether the player carries a tool, or
// wields it in either hand (ShipyardFacilities.Sailing.js
// hasTool).
func hasTool(p *game.Player, toolIDs []int) bool {
	if p == nil {
		return false
	}
	inventory := p.Inventory()
	for _, id := range toolIDs {
		if id >= 0 && inventory != nil && inventory.GetAmount(id) > 0 {
			return true
		}
	}
	equipment := p.Equipment()
	if equipment == nil {
		return false
	}
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
		held := equipment.ItemAt(slot).ID()
		for _, id := range toolIDs {
			if held == id && id >= 0 {
				return true
			}
		}
	}
	return false
}

// playerBusy is Player.busy (Player.ts:831-845): an open
// interface, dead, awaiting placement, teleporting, in a
// modal status, or under a force movement (the farming
// playerBusy precedent). A nil player reads busy.
func playerBusy(p *game.Player) bool {
	if p == nil {
		return true
	}
	if p.GetInterfaceId() >= 0 {
		return true
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return true
	}
	if p.NeedsPlacement {
		return true
	}
	if p.Teleporting() {
		return true
	}
	if p.Status() != game.PlayerStatusNone {
		return true
	}
	return p.ForceMovement() != nil
}

// hasInterruptibleInterface reports whether a chatbox or a
// closable sub-interface is mounted
// (PacketSender.hasInterruptibleInterface).
func hasInterruptibleInterface(p *game.Player) bool {
	if p == nil {
		return false
	}
	sender, ok := p.Session.(game.InterfaceRuntimeSender)
	return ok && sender.HasInterruptibleInterface()
}

// present reports whether the player is still online
// (Shipwright.Sailing.js present).
func present(p *game.Player) bool {
	return p != nil && p.IsRegistered()
}

// sendSoundVol plays a sound at a volume and delay (the
// PacketSender.sendSound form the TS units call directly).
func sendSoundVol(p *game.Player, soundID, volume, delay int) {
	if p == nil || soundID < 0 {
		return
	}
	if w, ok := p.Session.(soundSender); ok {
		w.SendSound(soundID, volume, delay)
	}
}

// showBoat shows the boat in the shipyard, built from its
// parts, and describes it on the sidepanel
// (Shipyard.Sailing.js:111-122).
func (s *shared) showBoat(p *game.Player, visit *shipyardVisit) {
	manager := s.boatManager()
	if visit.shown != nil && manager != nil {
		manager.Dispose(visit.shown)
	}
	visit.shown = nil
	boat := ownedBoatAt(p, visit.slot)
	core := s.sailingCore()
	if boat != nil && core != nil && manager != nil {
		if spec, ok := core.SpecFor(*boat); ok {
			spec.Locs = s.shipyardLocs(boat, spec.Locs)
			visit.shown = manager.Spawn(p.GetIndex(), spec, shipyardBoatTile)
			if visit.shown != nil {
				visit.shown.OwnerOnly = true
			}
		}
	}
	s.describeVisit(p, visit)
}

// shipyardLocs adjusts a built spec's locs for the
// shipyard: its facilities show only Modify here (at sea
// they show everything else), and the empty hotspots show
// their placeholders (Shipyard.Sailing.js:115-119).
// Facility locs are the ones on hotspot tiles (the Go locs
// carry no hotspot id).
func (s *shared) shipyardLocs(boat *game.OwnedBoat, locs []game.BoatDeckLoc) []game.BoatDeckLoc {
	out := make([]game.BoatDeckLoc, 0, len(locs))
	if s.tables == nil {
		return append(out, locs...)
	}
	hotspotTiles := map[[2]int]bool{}
	for _, spot := range s.tables.hotspotsOf(boat.Type) {
		hotspotTiles[[2]int{spot.X, spot.Y}] = true
	}
	shipyardOps := facilityOpsShipyard
	for _, loc := range locs {
		if loc.OpFlags != nil && hotspotTiles[[2]int{loc.X, loc.Y}] {
			loc.OpFlags = &shipyardOps
		}
		out = append(out, loc)
	}
	placeholders := s.tables.hotspotLocs(boat, true)
	for _, spot := range s.tables.hotspotsOf(boat.Type) {
		if s.tables.facilityAt(boat, spot.ID) != 0 {
			continue
		}
		for _, loc := range placeholders {
			if loc.X == spot.X && loc.Y == spot.Y {
				out = append(out, loc)
				break
			}
		}
	}
	return out
}

// describeVisit describes the visited boat on the sidepanel
// (Shipyard.Sailing.js:125-143).
func (s *shared) describeVisit(p *game.Player, visit *shipyardVisit) {
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil {
		return
	}
	row, ok := s.boatType(boat.Type)
	if !ok {
		return
	}
	varbits := s.describeBoat(row, boat)
	varbits[varbitShipyardMode] = 1
	varbits[varbitShipyardBoatAngle] = shipyardBoatTile.Angle
	varbits[varbitShipyardBoatOffset] = 1
	varbits[varbitSidepanelVisible] = 1
	// The shipyard shows the boat's stats tab.
	varbits[varbitSidepanelTabs] = sidepanelTabStats
	varps := s.boatVarps(row, boat)
	for id, value := range varbits {
		sendVarbit(p, id, value)
	}
	for id, value := range varps {
		sendVarp(p, id, value)
	}
	s.openSidepanel(p, row, varbits, varps)
	s.sendBoatVarbits(p)
}

// endVisit ends a shipyard visit: the shown boat goes and
// the sidepanel stops describing it
// (Shipyard.Sailing.js:146-168).
func (s *shared) endVisit(p *game.Player) {
	visit := s.shipyardVisitOf(p)
	if visit == nil {
		return
	}
	delete(s.shipyardState.visits, p)
	s.awardPendingXP(p, visit)
	if visit.aboard {
		s.leaveShipyardDeck(p, visit)
	}
	if visit.shown != nil {
		if manager := s.boatManager(); manager != nil {
			manager.Dispose(visit.shown)
		}
	}
	for _, id := range descriptionVarbits {
		sendVarbit(p, id, 0)
	}
	sendVarbit(p, varbitShipyardMode, 0)
	sendVarbit(p, varbitShipyardBoatAngle, 0)
	sendVarbit(p, varbitShipyardBoatOffset, 0)
	sendVarbit(p, varbitSidepanelVisible, 0)
	// Back to what the tools unlock says; on a real save that
	// may be Pandemonium progress (varbit 18314 is that
	// quest's stage), so restore what we saved.
	if !visit.questVisit {
		sendVarbit(p, varbitSailingIntro, visit.sailingIntro)
	}
	s.sendToolUnlocks(p)
	s.clearBoatVarps(p)
	sendTabInterface(p, 0, 0)
	// The portal and any teleport out end the visit here (a
	// logout forgets it instead).
	s.emitEvent("sailing:shipyard-visit-ended", &shipyardVisitEndedEvent{Player: p, QuestVisit: visit.questVisit})
}

// enterShipyard takes the player to the shipyard with the
// boat in slot (Shipyard.Sailing.js:176-188).
func (s *shared) enterShipyard(p *game.Player, dock *PortRow, slot int) {
	boat := ownedBoatAt(p, slot)
	if boat == nil || boat.Location.Kind != game.BoatLocationDocked || boat.Location.Dock != dock.ID {
		p.SendMessage("You can't choose that boat at the moment.")
		return
	}
	// Where the player stood with the shipwright: the
	// portal's Exit brings them back beside it.
	from := p.Location()
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		s.beginVisit(p, dock, slot, from, false)
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
}

// beginVisit puts the player in the shipyard with the boat
// in slot shown (Shipyard.Sailing.js:191-204). A quest visit
// (Pandemonium's raft) keeps its sailing-intro stage.
func (s *shared) beginVisit(p *game.Player, dock *PortRow, slot int, from game.Location, questVisit bool) {
	game.MovePlayerTo(p, shipyardArrival)
	visit := &shipyardVisit{
		slot: slot, dockID: dock.ID, from: from,
		sailingIntro: getVarbit(p, varbitSailingIntro), questVisit: questVisit,
	}
	s.shipyardState.visits[p] = visit
	// Owning a boat means The Pandemonium is done; the
	// customisation refuses every build without it. Only for
	// the visit, so the tools stay behind ::sailingtools.
	if !questVisit {
		sendVarbit(p, varbitSailingIntro, 50)
	}
	s.showBoat(p, visit)
}

// customiseBoat is a shipwright's Customise-boat: choose
// the boat, then go to the shipyard with it
// (Shipyard.Sailing.js:207-218).
func (s *shared) customiseBoat(p *game.Player, npc *game.NPC, name string) bool {
	dock := s.dockForShipwright(name)
	if dock == nil {
		return false
	}
	// The Bank PIN guards this; a locked PIN asks first,
	// then reopens it.
	if s.bankPinLocked(p, "customise-boat", func() { s.customiseBoat(p, npc, name) }) {
		return true
	}
	s.openBoatSelection(p, selectionCustomise, dock, func(slot int) {
		s.enterShipyard(p, dock, slot)
	}, nil)
	return true
}

// openSchematics is the boat schematics' Modify: the
// customisation interface for the boat's parts
// (Shipyard.Sailing.js:224-228).
func (s *shared) openSchematics(event *plugins.ObjectInteractionEvent) bool {
	if visit := s.shipyardVisitOf(event.Player); visit != nil {
		s.openCustomisation(event.Player, visit, nil, partOptionSlots)
	}
	return true
}

// openCustomisation opens the customisation interface
// (939) for the visited boat: its parts, or with a hotspot
// (facility mode) what can be built there. The init script
// runs before and after the option events are set
// (Shipyard.Sailing.js:230-253).
func (s *shared) openCustomisation(p *game.Player, visit *shipyardVisit, hotspot *int, optionSlots int) {
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil {
		return
	}
	row, ok := s.boatType(boat.Type)
	if !ok {
		return
	}
	visit.hotspot = hotspot
	// The parts open sets no mode (live leaves it at 0), so
	// a facility mode still set would show the hotspot's
	// options instead of the parts.
	if hotspot == nil {
		s.clearFacilityMode(p)
	}
	if hotspot != nil {
		sendVarbit(p, varbitCustomisationSpot, *hotspot)
	}
	sendVarp(p, varpCustomisationBoat, row.SidepanelBoatType)
	if hotspot != nil {
		sendVarbit(p, varbitCustomisationType, customisationTypeFacility)
	}
	sendVarbit(p, varbitCustomisationSlot, visit.slot+1)
	sendClientScript(p, scriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-3))
	p.SetInterfaceId(customisationGroup)
	sendSubInterface(p, selectionMainModal, customisationGroup, 0)
	sendClientScript(p, scriptCustomisationInit)
	sendInterfaceFlags(p, (customisationGroup<<16)|customisationOptions, 0, optionSlots,
		ifEventOp1|ifEventScriptTrigger)
	sendClientScript(p, scriptCustomisationInit)
}

// closeCustomisation closes the customisation interface;
// customisationClosed resets what opening it set.
func (s *shared) closeCustomisation(p *game.Player) {
	sendInterfaceRemoval(p)
}

// customisationClosed resets the customisation state when
// 939 goes by any route (Shipyard.Sailing.js:260-270).
func (s *shared) customisationClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.Player == nil || event.InterfaceID != customisationGroup {
		return
	}
	p := event.Player
	s.clearFacilityMode(p)
	sendVarbit(p, varbitCustomisationSlot, 0)
	sendVarp(p, varpCustomisationBoat, -1)
	if visit := s.shipyardVisitOf(p); visit != nil {
		visit.hotspot = nil
	}
}

// clearFacilityMode takes the customisation out of
// facility mode (19523 and 19524), if a hotspot's open set
// it (Shipyard.Sailing.js:273-277).
func (s *shared) clearFacilityMode(p *game.Player) {
	if getVarbit(p, varbitCustomisationType) == 0 {
		return
	}
	sendVarbit(p, varbitCustomisationType, 0)
	sendVarbit(p, varbitCustomisationSpot, 0)
}

// readOptionRow reads the Build trigger's argument: the
// option's db row, as the client sends an int (zigzag
// varint) (Shipyard.Sailing.js:280-290).
func readOptionRow(argsData []byte) (int, bool) {
	if len(argsData) == 0 {
		return 0, false
	}
	value := 0
	shift := uint(0)
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			return (value >> 1) ^ -(value & 1), true
		}
		shift += 7
	}
	return 0, false
}

// buildRefusal is why a build can't go ahead: the levels,
// then the materials (Shipyard.Sailing.js:292-303).
func buildRefusal(p *game.Player, requirements buildRequirements) string {
	skills := p.Skills()
	if skills == nil || skills.MaxLevel(game.SkillSailing) < requirements.Sailing ||
		skills.MaxLevel(game.SkillConstruction) < requirements.Construction {
		return fmt.Sprintf("You need a Sailing level of %d and a Construction level of %d to build that.",
			requirements.Sailing, requirements.Construction)
	}
	inventory := p.Inventory()
	for _, material := range requirements.Materials {
		if inventory == nil || inventory.GetAmount(material[0]) < material[1] {
			return "You don't have the materials needed to build that."
		}
	}
	return ""
}

// buildPart builds the chosen option on the boat: its part
// becomes that tier. False if it's refused
// (Shipyard.Sailing.js:306-345).
func (s *shared) buildPart(p *game.Player, optionRow int) bool {
	visit := s.shipyardVisitOf(p)
	if visit == nil || s.tables == nil {
		return false
	}
	boat := ownedBoatAt(p, visit.slot)
	if boat == nil {
		return false
	}
	option, ok := s.tables.optionFor(boat, optionRow)
	if !ok {
		return false
	}
	schematic := &schematicCanBuildEvent{Player: p, Row: optionRow}
	s.emitEvent("sailing:schematic-can-build", schematic)
	if schematic.Allow != nil && !*schematic.Allow {
		return false
	}
	if hasBuilt(boat, option) {
		p.SendMessage("Your boat already has that.")
		return false
	}
	requirements := s.tables.requirementsOf(option.Part, optionRow)
	if refused := buildRefusal(p, requirements); refused != "" {
		p.SendMessage(refused)
		return false
	}
	for _, material := range requirements.Materials {
		if !keptMaterials[material[0]] {
			p.Inventory().Delete(material[0], material[1])
		}
	}
	boat.Parts = withOption(boat, option)
	xp := s.tables.constructionXp(boat.Type, option.Part, option.Tier)
	s.closeCustomisation(p)
	// As captured: the message shows while the screen fades
	// and the boat is rebuilt, and can be continued once it
	// fades back in, when the XP is given.
	message := fmt.Sprintf("With the help of some workers, you swap out the %s your boat.", partNames[option.Part])
	game.SendStatementDialogue(p, message, false)
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		if s.shipyardVisitOf(p) == visit {
			s.showBoat(p, visit)
		}
		playSound(p, soundSwap, 0)
		playSound(p, soundSwapAfter, soundSwapAfterDelay)
	})
	visit.pendingXP += xp
	s.later(p, rebuildFadeTicks, func() {
		s.fade(p, false, fadeCycles, true)
		s.awardPendingXP(p, visit)
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, message)).
			Add(game.NewEndDialogue(1)))
	})
	return true
}

// awardPendingXP gives the XP of a swap still fading in;
// also given if the player logs out first
// (Shipyard.Sailing.js:348-352).
func (s *shared) awardPendingXP(p *game.Player, visit *shipyardVisit) {
	xp := visit.pendingXP
	visit.pendingXP = 0
	if xp > 0 {
		grantXP(p, game.SkillConstruction, xp)
	}
}

// isBuildTrigger reports script 8834's Build trigger,
// while the customisation is still open. One that arrives
// after 939 closed builds nothing
// (Shipyard.Sailing.js:364-368).
func isBuildTrigger(event *plugins.InterfaceActionClickEvent) bool {
	return event != nil && event.GroupID == customisationGroup &&
		event.ChildID == customisationOptions && event.ScriptTrigger &&
		event.Player != nil && event.Player.GetInterfaceId() == customisationGroup
}

// refreshCustomisation redraws the open customisation
// after a refused Build (Shipyard.Sailing.js:374-376).
func (s *shared) refreshCustomisation(p *game.Player) {
	sendClientScript(p, scriptCustomisationInit)
}

// clickCustomisation is a Build in the parts
// customisation (facility builds are shipyard_facilities.go's)
// (Shipyard.Sailing.js:355-361).
func (s *shared) clickCustomisation(event *plugins.InterfaceActionClickEvent) {
	if !isBuildTrigger(event) {
		return
	}
	visit := s.shipyardVisitOf(event.Player)
	if visit == nil || visit.hotspot != nil {
		return
	}
	event.Handled = true
	optionRow, ok := readOptionRow(event.ArgsData)
	if !ok || !s.buildPart(event.Player, optionRow) {
		s.refreshCustomisation(event.Player)
	}
}

// boardShipyardBoat is the boat's gangplank: straight onto
// the deck, no fade (Shipyard.Sailing.js:384-393).
func (s *shared) boardShipyardBoat(p *game.Player, location game.Location) bool {
	visit := s.shipyardVisitOf(p)
	manager := s.boatManager()
	if visit == nil || visit.shown == nil || manager == nil || visit.aboard || !atShipyardGangplank(location) {
		return false
	}
	deck := manager.GetDeck(visit.shown)
	spec, ok := manager.GetSpec(visit.shown)
	if deck == nil || !ok {
		return false
	}
	visit.aboard = true
	deck.Enter(p)
	game.MovePlayerTo(p, game.Location{
		X: visit.shown.DeckBaseX() + spec.BoardingTile.X,
		Y: visit.shown.DeckBaseY() + spec.BoardingTile.Y,
		Z: 0,
	})
	owned := ownedBoatAt(p, visit.slot)
	payload := game.SailingBoardedPayload{Player: p, Boat: visit.shown}
	if owned != nil {
		payload.Owned = *owned
	}
	s.emitEvent("sailing:boarded", payload)
	return true
}

// boardForDeckClick is a loc on the shown boat's deck
// clicked from the yard: the player walks to the gangplank,
// boards, and the click is then made from the deck, where
// those options are answered (Shipyard.Sailing.js:399-420).
// The re-made click goes through the hub's object emit
// rather than the packet listener's walk-to, so it fires
// from the boarding tile instead of walking to the loc.
func (s *shared) boardForDeckClick(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	visit := s.shipyardVisitOf(p)
	if visit == nil || visit.shown == nil || visit.aboard {
		return
	}
	if !visit.shown.ContainsDeckTile(event.Location.X, event.Location.Y) {
		return
	}
	event.Handled = true
	fromDeck := func() {
		if s.shipyardVisitOf(p) != visit || visit.shown == nil {
			return
		}
		if !visit.aboard && !s.boardShipyardBoat(p, game.Location{X: shipyardGangplankX, Y: shipyardGangplankY, Z: 0}) {
			return
		}
		// Placed on the deck this tick, the player can act
		// from the next.
		s.later(p, 1, func() {
			if s.shipyardVisitOf(p) == visit && visit.aboard {
				s.api.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
					Player:     p,
					Object:     event.Object,
					Definition: event.Definition,
					ObjectID:   event.ObjectID,
					ClickType:  event.ClickType,
					Option:     event.Option,
					HasOption:  event.HasOption,
					Location:   event.Location,
				})
			}
		})
	}
	if target, ok := s.gangplankTarget(p); ok {
		p.MovementQueue().WalkToObject(target, fromDeck, 1, s.cycle(), game.WalkToObjectHooks{
			StillStands: func() bool {
				_, still := s.gangplankTarget(p)
				return still
			},
		})
		return
	}
	fromDeck()
}

// gangplankTarget resolves the shipyard gangplank loc as a
// walk target (MapObjects.get in TS).
func (s *shared) gangplankTarget(p *game.Player) (game.ObjectTarget, bool) {
	if s.api == nil {
		return game.ObjectTarget{}, false
	}
	manager := s.api.GetObjectManager()
	if manager == nil {
		return game.ObjectTarget{}, false
	}
	location := game.Location{X: shipyardGangplankX, Y: shipyardGangplankY, Z: 0}
	object := manager.Get(shipyardGangplank, location)
	if object == nil {
		return game.ObjectTarget{}, false
	}
	target := game.ObjectTarget{
		ID:       object.ID(),
		Location: object.Location(),
		Type:     object.Type(),
		Face:     object.Face(),
		SizeX:    1, SizeY: 1, BaseSizeX: 1, BaseSizeY: 1,
	}
	if definition := manager.Definition(object.ID(), p); definition != nil {
		target.SizeX = definition.SizeX()
		target.SizeY = definition.SizeY()
		target.BaseSizeX = definition.SizeX()
		target.BaseSizeY = definition.SizeY()
		target.BlockingMask = definition.BlockingMask()
		target.Name = definition.Name()
		target.Interactions = definition.Interactions()
	}
	return target, true
}

// disembarkShipyardBoat leaves the shown boat at its
// gangplank (Shipyard.Sailing.js:422-428).
func (s *shared) disembarkShipyardBoat(p *game.Player, location game.Location) bool {
	visit := s.shipyardVisitOf(p)
	if visit == nil || !visit.aboard || !atShipyardGangplank(location) {
		return false
	}
	s.leaveShipyardDeck(p, visit)
	game.MovePlayerTo(p, shipyardLanding)
	s.describeVisit(p, visit)
	return true
}

// leaveShipyardDeck takes the player off the shipyard
// boat's deck; the boat stays shown
// (Shipyard.Sailing.js:431-435).
func (s *shared) leaveShipyardDeck(p *game.Player, visit *shipyardVisit) {
	visit.aboard = false
	if visit.shown != nil {
		if manager := s.boatManager(); manager != nil {
			if deck := manager.GetDeck(visit.shown); deck != nil && deck.HasMember(p) {
				deck.Leave(p, false)
			}
		}
	}
	s.emitEvent("sailing:left", game.SailingLeftPayload{
		Player: p, Boat: visit.shown, Reason: game.LeaveDisembark,
	})
}

// exitShipyard is the Shipyard Portal's Exit: back to the
// dock the visit started from, on a random tile within one
// of where the player stood with its shipwright
// (Shipyard.Sailing.js:443-459).
func (s *shared) exitShipyard(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	visit := s.shipyardVisitOf(p)
	var from *game.Location
	if visit != nil {
		from = &visit.from
	}
	var fallback *game.Location
	if s.ready() {
		for i := range s.tables.Ports {
			if ret := s.tables.Ports[i].ShipyardReturn; ret != nil {
				spot := game.Location{X: ret.X, Y: ret.Y, Z: ret.Z}
				fallback = &spot
				break
			}
		}
	}
	if from == nil && fallback == nil {
		return true
	}
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		var spot game.Location
		if from != nil {
			spot = s.tileBeside(*from, nil, true)
		} else {
			spot = *fallback
		}
		s.endVisit(p)
		game.MovePlayerTo(p, spot)
		s.emitEvent("sailing:shipyard-exited", &shipyardExitedEvent{Player: p})
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
	return true
}

// leaveOnMove ends the visit on any move out of the
// shipyard (a teleport, the portal); its deck is part of
// it (Shipyard.Sailing.js:462-467).
func (s *shared) leaveOnMove(p *game.Player, target game.Location) {
	visit := s.shipyardVisitOf(p)
	if visit == nil {
		return
	}
	if visit.shown != nil && visit.shown.ContainsDeckTile(target.X, target.Y) {
		return
	}
	if !inShipyard(target) {
		s.endVisit(p)
	}
}

var shipyardTeleportOnce sync.Once

// takeTool is a tool crate's Take-from: a tick after
// reaching it, the tool and an item box. A full inventory
// is refused with the usual line; carrying one already
// doesn't stop another (Shipyard.Sailing.js:472-485).
func (s *shared) takeTool(event *plugins.ObjectInteractionEvent) bool {
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	crate, ok := toolCrates[name]
	if !ok || !inShipyard(event.Location) {
		return false
	}
	p := event.Player
	s.later(p, 1, func() {
		s.shipyardTools()
		itemID := s.shipyardState.hammerID
		if crate.saw {
			itemID = s.shipyardState.sawID
		}
		if itemID < 0 {
			return
		}
		inventory := p.Inventory()
		if inventory == nil {
			return
		}
		if inventory.GetFreeSlots() <= 0 {
			inventory.Full()
			return
		}
		inventory.Add(game.NewItem(itemID, 1), true)
		playSound(p, soundTakeTool, 0)
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, fmt.Sprintf("You take a %s from the crate.", crate.name))))
	})
	return true
}

// refreshShownBoat rebuilds the boat shown in the shipyard
// after it was changed elsewhere (::maxboat)
// (Shipyard.Sailing.js:488-491).
func (s *shared) refreshShownBoat(p *game.Player) {
	if visit := s.shipyardVisitOf(p); visit != nil && !visit.aboard {
		s.showBoat(p, visit)
	}
}

// forgetVisit drops the visit at logout: pending XP is
// given, and the player is saved back at the dock the
// visit started from (Shipyard.Sailing.js:498-506).
func (s *shared) forgetVisit(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	visit := s.shipyardVisitOf(p)
	if visit == nil {
		return
	}
	s.awardPendingXP(p, visit)
	p.SetLocation(visit.from)
	if visit.shown != nil {
		if manager := s.boatManager(); manager != nil {
			manager.Dispose(visit.shown)
		}
	}
	delete(s.shipyardState.visits, p)
}

// returnFromShipyard returns a player saved in the
// shipyard to the dock's return spot at login
// (Shipyard.Sailing.js:509-513).
func (s *shared) returnFromShipyard(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !inShipyard(p.Location()) || !s.ready() {
		return
	}
	for i := range s.tables.Ports {
		if ret := s.tables.Ports[i].ShipyardReturn; ret != nil {
			game.MovePlayerTo(p, game.Location{X: ret.X, Y: ret.Y, Z: ret.Z})
			return
		}
	}
}

// registerShipyard wires the shipyard (Shipyard.Sailing.js
// register + ShipyardFacilities.Sailing.js register).
func (s *shared) registerShipyard() {
	s.shipyardState.visits = map[*game.Player]*shipyardVisit{}
	s.shipyardState.toolsResolved = false
	s.shipyardState.schematicsResolved = false
	for _, shipwright := range s.shipwrightNames() {
		name := shipwright
		s.api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Customise-boat": func(event *plugins.NpcInteractionEvent) bool {
				return s.unlessBeforePandemonium(event, func() bool {
					return s.customiseBoat(event.Player, event.NPC, event.DefinitionName)
				})
			},
		})
	}
	s.api.OnObjectInteractionNamed("Boat schematics", map[string]plugins.ObjectInteractionHandler{
		"Modify": s.openSchematics,
	})
	s.api.OnObjectInteractionNamed("Shipyard Portal", map[string]plugins.ObjectInteractionHandler{
		"Exit": s.exitShipyard,
	})
	for name := range toolCrates {
		s.api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Take-from": s.takeTool,
		})
	}
	s.api.OnObjectInteractionNamed("Gangplank", map[string]plugins.ObjectInteractionHandler{
		"Board": func(event *plugins.ObjectInteractionEvent) bool {
			return s.boardShipyardBoat(event.Player, event.Location)
		},
		"Disembark": func(event *plugins.ObjectInteractionEvent) bool {
			return s.disembarkShipyardBoat(event.Player, event.Location)
		},
	})
	s.api.OnBeforeObjectInteraction(s.boardForDeckClick)
	s.api.OnInterfaceActionClick(s.clickCustomisation)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.customisationClosed)
	s.api.OnPlayerLogout(s.forgetVisit)
	s.api.OnPlayerLogin(s.returnFromShipyard)
	shipyardTeleportOnce.Do(func() {
		game.OnBeforeTeleport(func(p *game.Player, target game.Location) {
			plugin.leaveOnMove(p, target)
		})
	})
	s.registerShipyardFacilities()
}
