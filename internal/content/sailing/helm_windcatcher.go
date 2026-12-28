package sailing

// The wind and gale catchers (WindCatcher.Helm.js):
// switched on, a trimmed gust is kept as a wind mote;
// releasing one pays a burst of speed and XP. The motes,
// the switch and the motes owed are kept with the boat.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// catcherKind is one catcher's locs, how many motes it
// holds and what a mote owed full XP pays
// (WindCatcher.Helm.js:38-41).
type catcherKind struct {
	off      int
	on       int
	capacity int
	fullXP   int
}

var catcherKinds = []catcherKind{
	{59684, 59683, 2, 40},
	{59685, 59686, 3, 70},
}

const (
	varbitCatcherEnabled      = 19124 // WindCatcher.Helm.js:42
	varbitCatcherOwed         = 19126
	varbitCatcherCharges      = 19178
	varbitCatcherPanelEnabled = 19179
	varbitCatcherMaxCharges   = 11629
	// All Settings 501 "Special Attack orb releases wind
	// motes": ticked while 0 (WindCatcher.Helm.js:48).
	varbitOrbDisabled = 11624

	maxOwed         = 3 // WindCatcher.Helm.js:51
	moteXP          = 10
	soundEnable     = 10899
	soundDisable    = 10239
	graphicStored   = 3535
	graphicReleased = 3536
	// WindCatcher.Helm.js:52-56.

	noMotesText  = "There are no wind motes in the wind catcher."
	releasedText = "You release the wind mote for a burst of speed!"
	owedText     = "For storing a wind mote, you'll receive full XP the next time you consume one."
	// WindCatcher.Helm.js:58-60.
)

var specialAttackOrbs = []string{
	"orbs:specbutton", "orbs_nomap:specbutton",
	"orbs_osm:specbutton", "orbs_osm_nomap:specbutton",
} // WindCatcher.Helm.js:49

// ownBoat is the player's own boat they're aboard, with
// its saved state (WindCatcher.Helm.js:71-75).
func (s *shared) ownBoat(p *game.Player) (*game.Boat, *game.OwnedBoat) {
	core := s.sailingCore()
	if core == nil {
		return nil, nil
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		return nil, nil
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		return nil, nil
	}
	return boat, owned
}

// catcherOf is the catcher on the boat's deck: its kind
// and its deck loc (WindCatcher.Helm.js:78-84).
func (s *shared) catcherOf(boat *game.Boat) (catcherKind, game.BoatDeckLoc, bool) {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return catcherKind{}, game.BoatDeckLoc{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return catcherKind{}, game.BoatDeckLoc{}, false
	}
	for _, loc := range spec.Locs {
		for _, kind := range catcherKinds {
			if kind.off == loc.ID || kind.on == loc.ID {
				return kind, loc, true
			}
		}
	}
	return catcherKind{}, game.BoatDeckLoc{}, false
}

func (s *shared) isCatcherLoc(id int) bool {
	for _, kind := range catcherKinds {
		if kind.off == id || kind.on == id {
			return true
		}
	}
	return false
}

func catcherTile(boat *game.Boat, loc game.BoatDeckLoc) game.Location {
	return game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: loc.Level}
}

// catcherMotes is a boat's held motes.
func catcherMotes(owned *game.OwnedBoat) float64 {
	if owned == nil || owned.WindMotes == nil {
		return 0
	}
	return *owned.WindMotes
}

// catcherOwed is a boat's motes owed full XP.
func catcherOwed(owned *game.OwnedBoat) float64 {
	if owned == nil || owned.WindMotesOwed == nil {
		return 0
	}
	return *owned.WindMotesOwed
}

func setCatcherMotes(owned *game.OwnedBoat, motes float64) {
	owned.WindMotes = &motes
}

func setCatcherOwed(owned *game.OwnedBoat, owed float64) {
	owned.WindMotesOwed = &owed
}

func sendCharges(p *game.Player, owned *game.OwnedBoat) {
	sendVarbit(p, varbitCatcherCharges, int(catcherMotes(owned)))
}

// setCatcherEnabled switches the catcher on or off: the
// message, the loc and its varbits
// (WindCatcher.Helm.js:100-114).
func (s *shared) setCatcherEnabled(p *game.Player, on bool) {
	boat, owned := s.ownBoat(p)
	if boat == nil {
		return
	}
	if _, _, ok := s.catcherOf(boat); !ok || owned.WindCatcherOn == on {
		return
	}
	s.later(p, 1, func() {
		current, _ := s.ownBoat(p)
		if current != boat {
			return
		}
		owned.WindCatcherOn = on
		word := "disabled"
		if on {
			word = "enabled"
		}
		p.SendMessage("The wind catcher is now " + word + ".")
		value := 0
		if on {
			value = 1
		}
		sendVarbit(p, varbitCatcherEnabled, value)
		if kind, loc, ok := s.catcherOf(boat); ok {
			switched := loc
			if on {
				switched.ID = kind.on
			} else {
				switched.ID = kind.off
			}
			if manager := s.boatManager(); manager != nil {
				manager.SetDeckLoc(boat, switched)
			}
		}
		sound := soundDisable
		if on {
			sound = soundEnable
		}
		playSound(p, sound, 0)
		s.later(p, 1, func() {
			sendVarbit(p, varbitCatcherPanelEnabled, value)
		})
	})
}

// addMote adds a mote if the catcher is on and has room:
// the charges the next tick (or now)
// (WindCatcher.Helm.js:117-130).
func (s *shared) addMote(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, owed bool, delay int) (catcherKind, game.BoatDeckLoc, bool) {
	kind, loc, ok := s.catcherOf(boat)
	if !ok || !owned.WindCatcherOn || catcherMotes(owned) >= float64(kind.capacity) {
		return catcherKind{}, game.BoatDeckLoc{}, false
	}
	setCatcherMotes(owned, catcherMotes(owned)+1)
	if owed {
		due := catcherOwed(owned) + 1
		if due > maxOwed {
			due = maxOwed
		}
		setCatcherOwed(owned, due)
		sendVarbit(p, varbitCatcherOwed, int(due))
	}
	if delay > 0 {
		s.later(p, delay, func() { sendCharges(p, owned) })
	} else {
		sendCharges(p, owned)
	}
	return kind, loc, true
}

// storeFromTrim keeps a trimmed gust as a mote and
// returns true, or false for an ordinary trim
// (WindCatcher.Helm.js:136-152).
func (s *shared) storeFromTrim(p *game.Player, boat *game.Boat, actor *game.Mobile, crew bool) bool {
	aboard, owned := s.ownBoat(p)
	if aboard == nil || aboard != boat {
		return false
	}
	_, loc, ok := s.addMote(p, boat, owned, !crew, 1)
	if !ok {
		return false
	}
	if crew {
		if actor != nil {
			actor.ForceChat("I've caught a wind mote!")
		}
	} else {
		where := "sails"
		if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
			where = "helm"
		}
		spam(p, "You trim the sails, catching the wind and storing a wind mote in your "+where+".")
		spam(p, owedText)
	}
	sendGraphic(p, graphicStored, catcherTile(boat, loc))
	return true
}

// addCrystalMote stores a crystal mote's wind mote if
// the catcher is on and has room
// (WindCatcher.Helm.js:158-161).
func (s *shared) addCrystalMote(p *game.Player) bool {
	boat, owned := s.ownBoat(p)
	if boat == nil {
		return false
	}
	_, _, ok := s.addMote(p, boat, owned, false, 0)
	return ok
}

// releaseWindMote releases a mote for a burst of speed
// (WindCatcher.Helm.js:164-184).
func (s *shared) releaseWindMote(p *game.Player) {
	boat, owned := s.ownBoat(p)
	if boat == nil {
		return
	}
	kind, loc, ok := s.catcherOf(boat)
	if !ok || !owned.WindCatcherOn {
		return
	}
	if catcherMotes(owned) <= 0 {
		p.SendMessage(noMotesText)
		return
	}
	setCatcherMotes(owned, catcherMotes(owned)-1)
	fullXP := catcherOwed(owned) > 0
	if fullXP {
		setCatcherOwed(owned, catcherOwed(owned)-1)
		sendVarbit(p, varbitCatcherOwed, int(catcherOwed(owned)))
	}
	sendCharges(p, owned)
	p.SendMessage(releasedText)
	sendGraphic(p, graphicReleased, catcherTile(boat, loc))
	s.releaseBurst(p, boat)
	xp := moteXP
	if fullXP {
		xp = kind.fullXP
	}
	grantSailingXP(p, float64(xp))
}

// emptyWindMotes empties the motes; the owed count stays
// (WindCatcher.Helm.js:187-192).
func (s *shared) emptyWindMotes(p *game.Player) {
	_, owned := s.ownBoat(p)
	if owned == nil || catcherMotes(owned) <= 0 {
		return
	}
	setCatcherMotes(owned, 0)
	sendCharges(p, owned)
}

// catcherLocClick is the catcher's loc clicks
// (WindCatcher.Helm.js:194-206).
func (s *shared) catcherLocClick(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !s.isCatcherLoc(event.ObjectID) {
		return
	}
	on := false
	for _, kind := range catcherKinds {
		if kind.on == event.ObjectID {
			on = true
		}
	}
	switch {
	case !on && event.ClickType == 1:
		event.Handled = true
		s.setCatcherEnabled(event.Player, true)
	case on && event.ClickType == 1:
		event.Handled = true
		s.releaseWindMote(event.Player)
	case on && event.ClickType == 2:
		event.Handled = true
		s.setCatcherEnabled(event.Player, false)
	}
}

// catcherPanelClick is the side panel's "Release wind
// mote": the first button of the catcher's hotspot row
// (WindCatcher.Helm.js:209-216).
func (s *shared) catcherPanelClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !event.HasGroupID || event.GroupID != sidepanelGroup ||
		!event.HasChildID || event.ChildID != sidepanelFacilitiesChild {
		return
	}
	boat, owned := s.ownBoat(event.Player)
	if boat == nil {
		return
	}
	_, loc, ok := s.catcherOf(boat)
	if !ok {
		return
	}
	hotspot := s.tables.hotspotAt(owned, loc.X, loc.Y)
	if hotspot < 0 || !event.HasSlot || event.Slot != facilityRowSlot(hotspot, 0) {
		return
	}
	event.Handled = true
	s.releaseWindMote(event.Player)
}

// isSpecialAttackOrb resolves the Special Attack orb
// buttons from the cache (WindCatcher.Helm.js:218-223).
func (s *shared) isSpecialAttackOrb(widgetID int) bool {
	state := s.helm()
	if len(state.orbIDs) == 0 && s.ready() && s.tables.defs != nil {
		state.orbIDs = map[int]bool{}
		for _, name := range specialAttackOrbs {
			if id, ok, err := s.tables.defs.GetComponentId(name); err == nil && ok {
				state.orbIDs[id] = true
			}
		}
		state.orbResolved = len(state.orbIDs) > 0
	}
	return state.orbIDs[widgetID]
}

// catcherOrbClick is the Special Attack orb's op1 at the
// helm: a release, not a special attack
// (WindCatcher.Helm.js:226-234).
func (s *shared) catcherOrbClick(payload any) {
	event, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	packet, ok := event.Packet.(protocol.WidgetAction)
	if !ok || !packet.HasButtonNum || packet.ButtonNum != 1 || !s.isSpecialAttackOrb(int(packet.WidgetID)) {
		return
	}
	p := event.Player
	boat, _ := s.ownBoat(p)
	if boat == nil || boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex() {
		return
	}
	if _, _, ok := s.catcherOf(boat); !ok {
		return
	}
	if getVarbit(p, varbitOrbDisabled) == 1 {
		return
	}
	event.Handled = true
	s.releaseWindMote(p)
}

// catcherBoarded sends the catcher's capacity at once
// and the panel's charges and switch a tick later
// (WindCatcher.Helm.js:237-245).
func (s *shared) catcherBoarded(payload any) {
	var p *game.Player
	var owned game.OwnedBoat
	switch boarded := payload.(type) {
	case game.SailingBoardedPayload:
		p, owned = boarded.Player, boarded.Owned
	case *game.SailingBoardedPayload:
		if boarded == nil {
			return
		}
		p, owned = boarded.Player, boarded.Owned
	default:
		return
	}
	if p == nil {
		return
	}
	if boat, _ := s.ownBoat(p); boat != nil {
		if kind, _, ok := s.catcherOf(boat); ok {
			sendVarbit(p, varbitCatcherMaxCharges, kind.capacity)
		}
	}
	s.later(p, 1, func() {
		sendCharges(p, &owned)
		value := 0
		if owned.WindCatcherOn {
			value = 1
		}
		sendVarbit(p, varbitCatcherPanelEnabled, value)
	})
}

// catcherLeft clears the panel's catcher varbits ashore
// (WindCatcher.Helm.js:247-250).
func (s *shared) catcherLeft(payload any) {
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
	if event.Reason == game.LeaveLogout || event.Player == nil {
		return
	}
	sendVarbit(event.Player, varbitCatcherCharges, 0)
	sendVarbit(event.Player, varbitCatcherPanelEnabled, 0)
	sendVarbit(event.Player, varbitCatcherMaxCharges, 0)
}

// catcherLogin sends the switch and the owed count
// (WindCatcher.Helm.js:252-257).
func (s *shared) catcherLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	var owned *game.OwnedBoat
	if core := s.sailingCore(); core != nil {
		owned = core.ActiveBoat(p)
	}
	enabled := 0
	if owned != nil && owned.WindCatcherOn {
		enabled = 1
	}
	sendVarbit(p, varbitCatcherEnabled, enabled)
	sendVarbit(p, varbitCatcherOwed, int(catcherOwed(owned)))
}

// registerWindCatcher wires the wind catcher
// (WindCatcher.Helm.js:259-266).
func (s *shared) registerWindCatcher() {
	s.api.OnObjectInteraction(s.catcherLocClick)
	s.api.OnInterfaceActionClick(s.catcherPanelClick)
	s.api.OnCustomEvent("player:widget-action", s.catcherOrbClick)
	s.api.OnCustomEvent("sailing:boarded", s.catcherBoarded)
	s.api.OnCustomEvent("sailing:left", s.catcherLeft)
	s.api.OnPlayerLogin(s.catcherLogin)
}
