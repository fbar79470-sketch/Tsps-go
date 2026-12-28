package sailing

// The helm: taking and leaving it, the sidepanel sail
// buttons, and Escape (Helm.Sailing.js). Trim and the wind
// catcher live in helm_trim.go and helm_windcatcher.go
// (Trim.Helm.js, WindCatcher.Helm.js), as upstream splits
// them.

import (
	"encoding/binary"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// helmState is the helm slice's state: supplied-helm
// records, per-boat wind, the wind catcher's orb buttons,
// and the anchor/crystal working sets their files keep
// here (shared has no fields of their own).
type helmState struct {
	supplied        map[*game.Player]*suppliedHelm
	winds           map[*game.Boat]*windState
	orbIDs          map[int]bool
	orbResolved     bool
	headingAttached bool
	anchorSwapping  map[*game.Boat]bool
	crystal         map[*game.Player]*crystalCharge
}

// helm returns the helm state with its maps ready
// (newShared constructs a bare helmState).
func (s *shared) helm() *helmState {
	if s.helmState == nil {
		s.helmState = &helmState{}
	}
	state := s.helmState
	if state.supplied == nil {
		state.supplied = map[*game.Player]*suppliedHelm{}
	}
	if state.winds == nil {
		state.winds = map[*game.Boat]*windState{}
	}
	if state.anchorSwapping == nil {
		state.anchorSwapping = map[*game.Boat]bool{}
	}
	if state.crystal == nil {
		state.crystal = map[*game.Player]*crystalCharge{}
	}
	return state
}

// suppliedHelm is a content-granted helm record on an
// owner-private physical ship (Helm.Sailing.js:64-67).
type suppliedHelm struct {
	boat *game.Boat
}

const (
	helmLockedIn    = 3  // Helm.Sailing.js:40
	helmStatusCrew  = 3  // Helm.Sailing.js:42
	helmLoopTicks   = 10 // Helm.Sailing.js:44
	soundSailsSet   = 10832
	soundSailsFull  = 11089
	soundSpeedRaise = 10836
	soundSpeedLower = 10834
	soundUnsetHalf  = 10835
	soundUnsetFull  = 10833
	// Helm.Sailing.js:52-57.

	// All Settings 461 "Stop the boat when leaving the
	// helm": ticked while 0 (Helm.Sailing.js:59).
	varbitStopWhenLeavingHelmDisabled = 18135
	// All Settings 462 sailing_start_boat_when_setting_heading:
	// First time only, Always, Never (Helm.Sailing.js:61-63).
	varbitStartBoatWhenSettingHeading = 18136
	startAlways                       = 1
	startNever                        = 2

	// Interaction modes (InteractionMode.ts:8-25).
	interactionWorldDefault = -2
	tileModeWalk            = 1
	tileModeHeading         = 2
	entityModeAll           = 1
)

// sailModes is SAIL_MODES: a mode name's sidepanel varbit
// and engine move mode (Helm.Sailing.js:69-74).
var sailModes = map[string]struct {
	varbit int
	boat   game.BoatMoveMode
}{
	"full":    {moveFull, game.BoatMoveModeFull},
	"half":    {moveHalf, game.BoatMoveModeHalf},
	"reverse": {moveReverse, game.BoatMoveModeReverse},
	"stop":    {moveStopped, game.BoatMoveModeStopped},
}

// sailButtonTransition is the helm facility's three
// sidepanel buttons: the mode a button sets from a move
// mode, or none (Helm.Sailing.js:90-108).
func sailButtonTransition(slot, moveMode int) (string, bool) {
	atRest := moveMode == moveStopped || moveMode == moveMoored
	switch slot {
	case 0:
		if atRest {
			return "full", true
		}
		return "stop", true
	case 1:
		if atRest {
			return "reverse", true
		}
		if moveMode == moveFull {
			return "half", true
		}
		if moveMode == moveHalf {
			return "stop", true
		}
		return "", false // already reversing
	case 2:
		if atRest {
			return "half", true
		}
		if moveMode == moveHalf {
			return "full", true
		}
		if moveMode == moveReverse {
			return "stop", true
		}
		return "", false // already at full speed
	}
	return "", false
}

// sailState is the sails' state for a move mode: full and
// half are up; stopped, moored and reversing are down
// (Helm.Sailing.js:115-119).
func sailState(moveMode int) string {
	if moveMode == moveFull {
		return "full"
	}
	if moveMode == moveHalf {
		return "half"
	}
	return "down"
}

// sailSound is the sound of a sail step from one move
// mode to another, or none for a silent one
// (Helm.Sailing.js:122-129).
func sailSound(from, to int) (int, bool) {
	if from == to {
		return 0, false
	}
	if to == moveFull {
		if from == moveHalf {
			return soundSpeedRaise, true
		}
		return soundSailsFull, true
	}
	if to == moveHalf {
		if from == moveFull {
			return soundSpeedLower, true
		}
		return soundSailsSet, true
	}
	if to == moveStopped && from == moveFull {
		return soundUnsetFull, true
	}
	if to == moveStopped && from == moveHalf {
		return soundUnsetHalf, true
	}
	return 0, false
}

// setSailMode sets the sails for whoever steers (the
// helmsman, or the captain while a crewmate holds the
// helm) (Helm.Sailing.js:132-144).
func (s *shared) setSailMode(p *game.Player, boat *game.Boat, mode string) {
	entry, ok := sailModes[mode]
	if p == nil || boat == nil || !ok {
		return
	}
	previous := getVarbit(p, varbitSidepanelBoatMoveMode)
	boat.MoveMode = entry.boat
	sendVarbit(p, varbitSidepanelBoatMoveMode, entry.varbit)
	toggled := 1
	if mode == "stop" {
		toggled = 0
	}
	sendVarbit(p, varbitSidepanelSailToggled, toggled)
	if mode == "full" || mode == "half" {
		s.windFor(boat)
	}
	s.setSailClothOps(p, boat, mode != "stop", s.canTrim(boat))
	s.animateSails(p, boat, sailState(previous), sailState(entry.varbit), true)
	if sound, ok := sailSound(previous, entry.varbit); ok {
		playSound(p, sound, 0)
	}
	s.emitEvent("sailing:sail-mode-changed", map[string]any{"player": p, "boat": boat, "mode": mode})
}

// playHelm plays one of the helm's animations on the actor
// and the helm loc; one not captured for this boat is
// skipped (Helm.Sailing.js:151-156).
func (s *shared) playHelm(p *game.Player, boat *game.Boat, name string, actor *game.Mobile) {
	anims, ok := s.boatAnims(boat)
	if !ok {
		return
	}
	var actorAnim, locAnim int
	switch name {
	case "active":
		actorAnim, locAnim = anims.Helm.Player.Active, anims.Helm.Active
	case "loop":
		actorAnim, locAnim = anims.Helm.Player.Loop, anims.Helm.Loop
	default:
		return
	}
	if actor != nil && actorAnim != 0 {
		actor.PerformAnimation(actorAnim, 0)
	}
	if locAnim != 0 {
		s.animateDeckLocs(p, boat, isHelmLoc, locAnim)
	}
}

// playHelmSound plays the helm's enter or exit sound
// (Helm.Sailing.js:163-166).
func (s *shared) playHelmSound(p *game.Player, boat *game.Boat, name string) {
	anims, ok := s.boatAnims(boat)
	if !ok {
		return
	}
	sound := 0
	switch name {
	case "enter":
		sound = anims.Helm.Sounds.Enter
	case "exit":
		sound = anims.Helm.Sounds.Exit
	}
	if sound != 0 {
		playSound(p, sound, 0)
	}
}

// loopHelm replays the helm's loop every 10 ticks while
// the player navigates, except while the sails are
// trimmed (Helm.Sailing.js:168-182).
func (s *shared) loopHelm(p *game.Player, boat *game.Boat, supplied *suppliedHelm) {
	tm := s.taskManager()
	if tm == nil || p == nil || boat == nil {
		return
	}
	ticks := 0
	tm.Schedule(game.NewTask(1, func(cycle int64) bool {
		aboard := false
		if supplied != nil {
			if manager := s.boatManager(); manager != nil {
				aboard = manager.GetBoatAboard(&p.Mobile) == boat && s.helm().supplied[p] == supplied
			}
		} else if core := s.sailingCore(); core != nil {
			aboard = core.InstanceAboard(p) == boat
		}
		specOK := false
		if manager := s.boatManager(); manager != nil {
			_, specOK = manager.GetSpec(boat)
		}
		if boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex() || !specOK || !aboard {
			if supplied != nil && s.helm().supplied[p] == supplied {
				s.releaseSuppliedHelm(p, supplied)
			}
			return true
		}
		ticks++
		if ticks%helmLoopTicks == 0 && !s.isTrimmed(boat) {
			s.playHelm(p, boat, "loop", &p.Mobile)
		}
		return false
	}))
}

// faceBow faces the helmsman toward the bow, three tiles
// ahead (Helm.Sailing.js:189-192).
func faceBow(actor *game.Mobile) {
	if actor == nil {
		return
	}
	at := actor.Location()
	face := game.Location{X: at.X, Y: at.Y - 3, Z: at.Z}
	if player := actor.AsPlayer(); player != nil {
		player.SetPositionToFace(&face)
		return
	}
	if npc := actor.AsNPC(); npc != nil {
		npc.SetPositionToFace(&face)
	}
}

// sendInteractionMode sets a world's tile/entity click
// modes (set_interaction_mode, opcode 145).
func sendInteractionMode(p *game.Player, worldID, tileMode, entityMode int) {
	if p == nil {
		return
	}
	payload := make([]byte, 4)
	binary.BigEndian.PutUint16(payload, uint16(worldID))
	payload[2] = byte(tileMode)
	payload[3] = byte(entityMode)
	packet, err := protocol.EncodePacket(protocol.ServerSetInteractionMode, payload)
	if err != nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(packet)
	}
}

// sendResetInteractionMode clears a world's click modes
// (reset_interaction_mode, opcode 146).
func sendResetInteractionMode(p *game.Player, worldID int) {
	if p == nil {
		return
	}
	payload := make([]byte, 2)
	binary.BigEndian.PutUint16(payload, uint16(worldID))
	packet, err := protocol.EncodePacket(protocol.ServerResetInteractionMode, payload)
	if err != nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(packet)
	}
}

// sendCameraTarget points the camera at a player or a
// world entity (cam_target).
func sendCameraTarget(p *game.Player, target protocol.CameraTarget) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(protocol.EncodeCameraTarget(target))
	}
}

// steerByClicks makes sea clicks steer: heading as the
// default tile mode, walk for the boat's own world, and
// the camera on the boat (Helm.Sailing.js:199-208).
func (s *shared) steerByClicks(p *game.Player, boat *game.Boat) {
	if previous := s.helm().supplied[p]; previous != nil && previous.boat != boat {
		s.releaseSuppliedHelm(p, previous)
	}
	sendInteractionMode(p, interactionWorldDefault, tileModeHeading, entityModeAll)
	sendInteractionMode(p, boat.EntityIndex, tileModeWalk, entityModeAll)
	sendCameraTarget(p, protocol.CameraTarget{Kind: protocol.CameraTargetWorldEntity, Index: boat.EntityIndex})
}

// walkByClicks puts clicks back to walking and the camera
// back on the player (Helm.Sailing.js:214-220).
func (s *shared) walkByClicks(p *game.Player, boat *game.Boat) {
	sendResetInteractionMode(p, boat.EntityIndex)
	sendInteractionMode(p, interactionWorldDefault, tileModeWalk, entityModeAll)
	sendCameraTarget(p, protocol.CameraTarget{Kind: protocol.CameraTargetPlayer, Index: p.GetIndex()})
}

// canUseHands asks sailing:can-use-hands whether the
// player's hands are free (Helm.Sailing.js:575-579); the
// port-tasks slice answers by clearing Allow.
func (s *shared) canUseHands(p *game.Player) bool {
	request := &canUseHandsEvent{Player: p, Allow: true}
	s.emitEvent("sailing:can-use-hands", request)
	return request.Allow
}

// takeHelm locks the player in at the helm
// (Helm.Sailing.js:222-246).
func (s *shared) takeHelm(p *game.Player, boat *game.Boat, supplied *suppliedHelm) bool {
	if p == nil || boat == nil {
		return false
	}
	if !s.canUseHands(p) {
		return false
	}
	state := s.helm()
	if previous := state.supplied[p]; previous != nil {
		s.releaseSuppliedHelm(p, previous)
	}
	if supplied != nil {
		state.supplied[p] = supplied
	}
	// A crewmate at the helm stands aside for the captain,
	// sails as they are.
	if boat.HelmCrew != nil {
		s.emitEvent("sailing:helm-taken", crewHelmTakenEvent{Player: p, Boat: boat})
	}
	index := p.GetIndex()
	boat.HelmPlayerID = &index
	boat.Heading = boat.Angle
	sendVarbit(p, varbitFacilityLockedIn, helmLockedIn)
	s.steerByClicks(p, boat)
	s.playHelm(p, boat, "active", &p.Mobile)
	faceBow(&p.Mobile)
	s.loopHelm(p, boat, supplied)
	sendClientScript(p, scriptSidebuttonSwitch, game.ClientScriptInt(0))
	s.playHelmSound(p, boat, "enter")
	if getVarbit(p, varbitSidepanelBoatMoveMode) == moveStopped {
		sendVarbit(p, varbitSidepanelBoatMoveMode, moveMoored)
	}
	sendVarbit(p, varbitSidepanelPlayerAtHelm, 1)
	sendVarbit(p, varbitSidepanelHelmStatus, helmNavigating)
	sendClientScript(p, scriptHelmUpdate,
		game.ClientScriptString(""), game.ClientScriptInt(0),
		game.ClientScriptString(p.GetDisplayName()), game.ClientScriptInt(1))
	return true
}

// takeHelmRequest is the sailing:take-helm query: content
// grants the helm of its owner-private ship; Accepted
// answers (Helm.Sailing.js:249-264).
type takeHelmRequest struct {
	Player   *game.Player
	Boat     *game.Boat
	Accepted bool
}

func (s *shared) takeSuppliedHelm(payload any) {
	var p *game.Player
	var boat *game.Boat
	setAccepted := func(bool) {}
	switch request := payload.(type) {
	case *takeHelmRequest:
		if request == nil {
			return
		}
		p, boat = request.Player, request.Boat
		setAccepted = func(v bool) { request.Accepted = v }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		boat, _ = request["boat"].(*game.Boat)
		setAccepted = func(v bool) { request["accepted"] = v }
	default:
		return
	}
	setAccepted(false)
	manager := s.boatManager()
	if p == nil || !p.IsRegistered() || hitpointsOf(p) <= 0 || p.IsDying() ||
		boat == nil || !boat.Static || !boat.OwnerOnly || boat.OwnerPlayerID != p.GetIndex() ||
		manager == nil || manager.GetBoat(boat.EntityIndex) != boat ||
		manager.GetBoatAboard(&p.Mobile) != boat {
		return
	}
	// Reapplying an earned control never starts another
	// loop or toggles it off.
	if current := s.helm().supplied[p]; current != nil && current.boat == boat &&
		boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
		setAccepted(true)
		return
	}
	setAccepted(s.takeHelm(p, boat, &suppliedHelm{boat: boat}))
}

// suppliedHelmAboard returns the supplied boat whose helm
// the player holds, or nil (Helm.Sailing.js:266-273).
func (s *shared) suppliedHelmAboard(p *game.Player) *game.Boat {
	if p == nil || !p.IsRegistered() || hitpointsOf(p) <= 0 || p.IsDying() {
		return nil
	}
	control := s.helm().supplied[p]
	if control == nil || control.boat == nil {
		return nil
	}
	boat := control.boat
	manager := s.boatManager()
	if manager == nil || manager.GetBoat(boat.EntityIndex) != boat ||
		manager.GetBoatAboard(&p.Mobile) != boat ||
		boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex() {
		return nil
	}
	return boat
}

// setSuppliedSailsRequest is the sailing:set-supplied-sails
// query (Helm.Sailing.js:276-282).
type setSuppliedSailsRequest struct {
	Player   *game.Player
	Boat     *game.Boat
	Mode     string
	Accepted bool
}

func (s *shared) setSuppliedSails(payload any) {
	var p *game.Player
	var boat *game.Boat
	var mode string
	setAccepted := func(bool) {}
	switch request := payload.(type) {
	case *setSuppliedSailsRequest:
		if request == nil {
			return
		}
		p, boat, mode = request.Player, request.Boat, request.Mode
		setAccepted = func(v bool) { request.Accepted = v }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		boat, _ = request["boat"].(*game.Boat)
		mode, _ = request["mode"].(string)
		setAccepted = func(v bool) { request["accepted"] = v }
	default:
		return
	}
	setAccepted(false)
	held := s.suppliedHelmAboard(p)
	if held == nil || held != boat {
		return
	}
	if _, ok := sailModes[mode]; !ok {
		return
	}
	s.setSailMode(p, held, mode)
	setAccepted(true)
}

// releaseSuppliedHelm gives up a supplied helm record
// (Helm.Sailing.js:284-289).
func (s *shared) releaseSuppliedHelm(p *game.Player, control *suppliedHelm) bool {
	if s.helm().supplied[p] != control {
		return false
	}
	delete(s.helm().supplied, p)
	s.helmLeave(p, control.boat)
	return true
}

// helmLeave lets go of the helm (Helm.Sailing.js:291-303
// leaveHelm; the charting slice's leaveHelm query helper
// owns that name in Go).
func (s *shared) helmLeave(p *game.Player, boat *game.Boat) {
	if p == nil || boat == nil {
		return
	}
	state := s.helm()
	supplied := state.supplied[p] != nil && state.supplied[p].boat == boat
	if supplied {
		delete(state.supplied, p)
	}
	boat.HelmPlayerID = nil
	sendVarbit(p, varbitFacilityLockedIn, 0)
	// "Stop the boat when leaving the helm" unticked, the
	// boat sails on as it was set; a boat at rest, or a
	// content scene's ship, stops as before.
	sailsOn := !supplied && boat.MoveMode != game.BoatMoveModeStopped &&
		getVarbit(p, varbitStopWhenLeavingHelmDisabled) == 1
	if sailsOn {
		s.releaseHelmUnderSail(p, boat)
	} else {
		s.stopNavigating(p, boat)
	}
	p.PerformAnimation(game.ResetAnimationID, 0)
	s.playHelmSound(p, boat, "exit")
	sendVarbit(p, varbitSidepanelPlayerAtHelm, 0)
}

// stopNavigating stops the boat when nobody steers any
// more: the sails come down and clicks walk again
// (Helm.Sailing.js:309-325).
func (s *shared) stopNavigating(p *game.Player, boat *game.Boat) {
	moveMode := getVarbit(p, varbitSidepanelBoatMoveMode)
	boat.MoveMode = game.BoatMoveModeStopped
	boat.Heading = boat.Angle
	s.walkByClicks(p, boat)
	inactive := 0
	if anims, ok := s.boatAnims(boat); ok {
		inactive = anims.Helm.Inactive
	}
	if inactive == 0 && s.suppliedBoatProfile(boat) != nil {
		inactive = game.ResetAnimationID
	}
	if inactive != 0 {
		s.animateDeckLocs(p, boat, isHelmLoc, inactive)
	}
	s.setSailClothOps(p, boat, false, false)
	s.animateSails(p, boat, sailState(moveMode), "down", true)
	sendVarbit(p, varbitSidepanelBoatMoveMode, moveStopped)
	sendVarbit(p, varbitSidepanelHelmStatus, helmFree)
	sendVarbit(p, varbitSidepanelSailToggled, 0)
	sendClientScript(p, scriptHelmUpdate,
		game.ClientScriptString(""), game.ClientScriptInt(0),
		game.ClientScriptString(""), game.ClientScriptInt(1))
}

// releaseHelmUnderSail lets go of the helm with the boat
// left under sail: the sails, move mode and heading stay
// (Helm.Sailing.js:331-339).
func (s *shared) releaseHelmUnderSail(p *game.Player, boat *game.Boat) {
	s.walkByClicks(p, boat)
	if anims, ok := s.boatAnims(boat); ok && anims.Helm.Inactive != 0 {
		s.animateDeckLocs(p, boat, isHelmLoc, anims.Helm.Inactive)
	}
	sendVarbit(p, varbitSidepanelHelmStatus, helmFree)
	sendClientScript(p, scriptHelmUpdate,
		game.ClientScriptString(""), game.ClientScriptInt(0),
		game.ClientScriptString(""), game.ClientScriptInt(1))
}

// crewTakesHelm gives the helm to a crewmate for the
// captain (Helm.Sailing.js:346-354).
func (s *shared) crewTakesHelm(p *game.Player, boat *game.Boat, npc *game.NPC) {
	if p == nil || boat == nil {
		return
	}
	if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
		s.helmLeave(p, boat)
	}
	if npc != nil {
		boat.HelmCrew = &npc.Mobile
	}
	boat.Heading = boat.Angle
	s.steerByClicks(p, boat)
	sendVarbit(p, varbitSidepanelHelmStatus, helmStatusCrew)
	sendClientScript(p, scriptHelmUpdate,
		game.ClientScriptString(""), game.ClientScriptInt(0),
		game.ClientScriptString(p.GetDisplayName()), game.ClientScriptInt(1))
}

// routeOption is the clicked option's text from the
// definition (event.definition?.getInteractions()).
func routeOption(event *plugins.ObjectRouteEvent) string {
	if event.Definition == nil {
		return ""
	}
	interactions := event.Definition.Interactions()
	at := event.ClickType - 1
	if at < 0 || at >= len(interactions) {
		return ""
	}
	return interactions[at]
}

func routeName(event *plugins.ObjectRouteEvent) string {
	if event.Definition == nil {
		return ""
	}
	return event.Definition.Name()
}

// routeToHelm routes a Navigate click to the boat type's
// helm stand tile (Helm.Sailing.js:361-376).
func (s *shared) routeToHelm(event *plugins.ObjectRouteEvent) {
	if routeName(event) != "Helm" || routeOption(event) != "Navigate" {
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(event.Player)
	if boat == nil {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return
	}
	row, ok := s.boatType(spec.Type)
	if !ok {
		return
	}
	helm := event.Object.Location()
	x, y := helm.X+row.HelmStand.X, helm.Y+row.HelmStand.Y
	walkable := false
	for _, tile := range row.WalkableDeck {
		if boat.DeckBaseX()+tile.X == x && boat.DeckBaseY()+tile.Y == y {
			walkable = true
			break
		}
	}
	if !walkable {
		return
	}
	destination := game.Location{X: x, Y: y, Z: helm.Z}
	event.Destination = &destination
}

// routeToSails routes a sail-cloth click to the nearest
// deck tile beside the cloth; whoever steers uses it from
// the helm (Helm.Sailing.js:383-402).
func (s *shared) routeToSails(event *plugins.ObjectRouteEvent) {
	if routeName(event) != "Sails" {
		return
	}
	switch routeOption(event) {
	case "Trim", "Set", "Un-set":
	default:
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(event.Player)
	if boat == nil {
		return
	}
	sails := event.Object.Location()
	if boat.HelmPlayerID != nil && *boat.HelmPlayerID == event.Player.GetIndex() {
		destination := event.SourceLocation
		event.Destination = &destination
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return
	}
	row, ok := s.boatType(spec.Type)
	if !ok {
		return
	}
	from := event.SourceLocation
	bestDistance := -1
	var best *game.Location
	for _, tile := range row.WalkableDeck {
		x, y := boat.DeckBaseX()+tile.X, boat.DeckBaseY()+tile.Y
		manhattan := absInt(x-sails.X) + absInt(y-sails.Y)
		if manhattan != 1 {
			continue
		}
		dx, dy := x-from.X, y-from.Y
		distance := dx*dx + dy*dy
		if bestDistance < 0 || distance < bestDistance {
			bestDistance = distance
			destination := game.Location{X: x, Y: y, Z: sails.Z}
			best = &destination
		}
	}
	if best != nil {
		event.Destination = best
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *shared) routeOnDeck(event *plugins.ObjectRouteEvent) {
	s.leaveHelmForOtherLoc(event)
	s.routeToHelm(event)
	s.routeToSails(event)
}

// leaveHelmForOtherLoc lets go of the helm when the
// helmsman clicks any other loc; the helm, the sail cloth
// and the wind catcher keep them there
// (Helm.Sailing.js:412-422).
func (s *shared) leaveHelmForOtherLoc(event *plugins.ObjectRouteEvent) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(event.Player)
	if boat == nil || boat.HelmPlayerID == nil || *boat.HelmPlayerID != event.Player.GetIndex() {
		return
	}
	name := routeName(event)
	if name == "Helm" || name == "Sails" {
		return
	}
	if s.isCatcherLoc(event.ObjectID) {
		return
	}
	s.helmLeave(event.Player, boat)
}

// leaveHelmBoatRequest is the boat-scoped form of the
// sailing:leave-helm query: an explicit boat never falls
// through to releasing a newer personal boat
// (Helm.Sailing.js:431-447). The plain form is charting's
// leaveHelmEvent.
type leaveHelmBoatRequest struct {
	Player *game.Player
	Boat   *game.Boat
	Left   bool
}

func (s *shared) leaveHelmFor(payload any) {
	var p *game.Player
	var boat *game.Boat
	setLeft := func(bool) {}
	switch request := payload.(type) {
	case *leaveHelmEvent:
		if request == nil {
			return
		}
		p = request.Player
		setLeft = func(v bool) { request.Left = v }
	case *leaveHelmBoatRequest:
		if request == nil {
			return
		}
		p, boat = request.Player, request.Boat
		setLeft = func(v bool) { request.Left = v }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		boat, _ = request["boat"].(*game.Boat)
		setLeft = func(v bool) { request["left"] = v }
	default:
		return
	}
	setLeft(false)
	if p == nil {
		return
	}
	supplied := s.helm().supplied[p]
	if boat != nil {
		if supplied != nil && supplied.boat == boat {
			setLeft(s.releaseSuppliedHelm(p, supplied))
		}
		return
	}
	if supplied != nil {
		setLeft(s.releaseSuppliedHelm(p, supplied))
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	own := core.InstanceAboard(p)
	if own == nil || own.HelmPlayerID == nil || *own.HelmPlayerID != p.GetIndex() {
		return
	}
	s.helmLeave(p, own)
	setLeft(true)
}

// toggleHelm is the helm's Navigate / Stop-navigating
// (Helm.Sailing.js:449-470).
func (s *shared) toggleHelm(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil {
		return true
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		boat = s.suppliedHelmAboard(p)
	}
	if boat == nil {
		return true
	}
	if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
		s.helmLeave(p, boat)
		// The reset goes first and the turn to the wheel a
		// tick later, so they don't spin round still
		// holding it.
		faceBow(&p.Mobile)
		wheel := event.Location
		s.later(p, 1, func() {
			if core.InstanceAboard(p) == boat &&
				(boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex()) {
				p.SetPositionToFace(&wheel)
			}
		})
	} else if boat.HelmPlayerID == nil {
		s.takeHelm(p, boat, nil)
	}
	return true
}

// walkAfterLeaving puts clicks back to walking when the
// player leaves the boat from the helm
// (Helm.Sailing.js:476-478).
func (s *shared) walkAfterLeaving(payload any) {
	var event game.SailingLeftPayload
	switch left := payload.(type) {
	case game.SailingLeftPayload:
		event = left
	case *game.SailingLeftPayload:
		if left == nil {
			return
		}
		event = *left
	default:
		return
	}
	if event.AtHelm && event.Reason != game.LeaveLogout && event.Player != nil && event.Boat != nil {
		s.walkByClicks(event.Player, event.Boat)
	}
}

// Escape's texts (Helm.Sailing.js:481-494).
const (
	escapeWarningBox = "Escaping your boat while out at sea will result in it being lost. If this<br>" +
		"happens, retrieving it will incur a gold fee and any cargo on board<br>will be lost."
	escapeQuestion = "Accept that your boat will be lost at sea?"
	escapeYes      = "Yes, escape from it."
	escapeNo       = "No, stay on the boat."
	abandoned      = "You abandon your boat, resulting in it becoming lost at sea."
	abandonedCargo = " The contents of your cargo hold are lost with it."
)

// escapeBoat is the helm's Escape: it warns first, then
// asks; the answer is checked again in case they left
// meanwhile (Helm.Sailing.js:500-515).
func (s *shared) escapeBoat(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil || core.InstanceAboard(p) == nil {
		return true
	}
	escape := func() {
		if core.InstanceAboard(p) == nil {
			return
		}
		owned := core.ActiveBoat(p)
		if owned == nil {
			return
		}
		cargoLost := s.holdsLostOnRecovery(owned)
		core.Escape(p)
		message := abandoned
		if cargoLost {
			message += abandonedCargo
		}
		p.SendMessage(message)
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, escapeWarningBox)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.api.SendMultiChatboxPrompt(p, escapeQuestion,
				escapeYes, plugins.PromptCallback(func(*game.Player, int, string) { escape() }),
				escapeNo, plugins.PromptCallback(func(*game.Player, int, string) {}))
		})))
	p.GetDialogueManager().StartDialogues(chain)
	return true
}

// clickSailButton is the sail row's three buttons
// (937:25 slots 0-2), for whoever steers
// (Helm.Sailing.js:518-533).
func (s *shared) clickSailButton(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !event.HasGroupID || event.GroupID != sidepanelGroup ||
		!event.HasChildID || event.ChildID != sidepanelFacilitiesChild {
		return
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	if slot > 2 {
		return
	}
	event.Handled = true
	p := event.Player
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		boat = s.suppliedHelmAboard(p)
	}
	manager := s.boatManager()
	if boat == nil || manager == nil || !manager.Steers(&p.Mobile, boat) {
		return
	}
	moveMode := getVarbit(p, varbitSidepanelBoatMoveMode)
	if mode, ok := sailButtonTransition(slot, moveMode); ok {
		s.setSailMode(p, boat, mode)
	} else if slot == 2 && moveMode == moveFull {
		p.SendMessage("The boat is already going as fast as it can.")
	} else if slot == 1 && moveMode == moveReverse {
		p.SendMessage("The boat is already reversing.")
	}
}

// adjustSails is the sail cloth's Set and Un-set, for
// whoever is at the helm (Helm.Sailing.js:540-553).
func (s *shared) adjustSails(mode string) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		p := event.Player
		core := s.sailingCore()
		if p == nil || core == nil {
			return true
		}
		boat := core.InstanceAboard(p)
		if boat == nil {
			boat = s.suppliedHelmAboard(p)
		}
		if boat == nil {
			return true
		}
		s.keepFacingBow(p, boat)
		var helmsman *game.Player
		if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
			helmsman = p
		} else if operator, _, _, ok := s.helmOperator(boat); ok {
			helmsman = operator
		}
		helmsmanBoat := (*game.Boat)(nil)
		if helmsman != nil {
			helmsmanBoat = core.InstanceAboard(helmsman)
			if helmsmanBoat == nil {
				helmsmanBoat = s.suppliedHelmAboard(helmsman)
			}
		}
		if helmsman == nil || helmsmanBoat != boat {
			p.SendMessage("You or a crewmate must be navigating at the helm to adjust the sails.")
			return true
		}
		moveMode := getVarbit(helmsman, varbitSidepanelBoatMoveMode)
		set := moveMode != moveStopped && moveMode != moveMoored
		if set != (mode == "stop") {
			return true
		}
		s.setSailMode(helmsman, boat, mode)
		return true
	}
}

// keepFacingBow keeps the helmsman facing the bow while
// using the sail cloth (Helm.Sailing.js:560-562).
func (s *shared) keepFacingBow(p *game.Player, boat *game.Boat) {
	if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
		faceBow(&p.Mobile)
	}
}

// helmTrimClick is the sail cloth's Trim
// (Helm.Sailing.js:565-573).
func (s *shared) helmTrimClick(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	core := s.sailingCore()
	if p == nil || core == nil {
		return true
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		return true
	}
	if !s.canUseHands(p) {
		return true
	}
	s.keepFacingBow(p, boat)
	operator, actor, crew, ok := s.helmOperator(boat)
	if !ok || core.InstanceAboard(operator) != boat {
		p.SendMessage("You or a crewmate must be navigating at the helm to adjust the sails.")
		return true
	}
	if !s.trimSails(operator, boat, actor, crew) {
		p.SendMessage("The sails are already catching the wind well.")
	}
	return true
}

// raiseSailForHeading is "Start the boat when setting a
// heading" (Helm.Sailing.js:588-596). The engine's
// heading listener hands over a Mobile; the player whose
// varbits decide is the helmsman, else the boat's owner.
func (s *shared) raiseSailForHeading(mobile *game.Mobile, boat *game.Boat) {
	p := s.headingPlayer(mobile, boat)
	if p == nil || boat == nil {
		return
	}
	moveMode := getVarbit(p, varbitSidepanelBoatMoveMode)
	option := getVarbit(p, varbitStartBoatWhenSettingHeading)
	start := false
	if option == startAlways {
		start = moveMode == moveMoored || moveMode == moveStopped
	} else {
		start = option != startNever && moveMode == moveMoored
	}
	if start {
		s.setSailMode(p, boat, "full")
	}
}

func (s *shared) headingPlayer(mobile *game.Mobile, boat *game.Boat) *game.Player {
	if boat != nil && boat.HelmPlayerID != nil {
		for _, player := range s.players() {
			if player != nil && player.GetIndex() == *boat.HelmPlayerID {
				return player
			}
		}
	}
	if mobile != nil {
		if player := mobile.AsPlayer(); player != nil &&
			(boat == nil || boat.HelmPlayerID == nil || player.GetIndex() == *boat.HelmPlayerID) {
			return player
		}
	}
	if core := s.sailingCore(); core != nil && boat != nil {
		return core.OwnerOf(boat)
	}
	return nil
}

// attachHeadingListener wires raiseSailForHeading to the
// boat manager once it exists (the core installs after
// plugin Load in production).
func (s *shared) attachHeadingListener() {
	state := s.helm()
	if state.headingAttached {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	manager.OnHeadingSet(s.raiseSailForHeading)
	state.headingAttached = true
}

// registerHelm wires the helm (Helm.Sailing.js:608-623).
func (s *shared) registerHelm() {
	s.helm()
	crewIsTrimmed = s.isTrimmed
	s.api.OnObjectInteractionNamed("Helm", map[string]plugins.ObjectInteractionHandler{
		"Navigate":        s.toggleHelm,
		"Stop-navigating": s.toggleHelm,
		"Escape":          s.escapeBoat,
	})
	s.api.OnObjectInteractionNamed("Sails", map[string]plugins.ObjectInteractionHandler{
		"Trim":   s.helmTrimClick,
		"Set":    s.adjustSails("full"),
		"Un-set": s.adjustSails("stop"),
	})
	s.api.OnObjectRoute(s.routeOnDeck)
	s.api.OnCustomEvent("sailing:left", s.walkAfterLeaving)
	s.api.OnCustomEvent("sailing:take-helm", s.takeSuppliedHelm)
	s.api.OnCustomEvent("sailing:set-supplied-sails", s.setSuppliedSails)
	s.api.OnCustomEvent("sailing:leave-helm", s.leaveHelmFor)
	s.api.OnInterfaceActionClick(s.clickSailButton)
	s.registerWindCatcher()
	s.attachHeadingListener()
	s.api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
		s.attachHeadingListener()
	})
}
