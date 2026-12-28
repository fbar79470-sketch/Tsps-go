package sailing

// A boat's anchor at sea (Anchor.Sailing.js): dropped,
// the boat doesn't move whatever the sails; setting sail
// with it down reminds the captain once a login. The
// anchor stays down with the boat.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// anchorKind is one anchor's raised and lowered locs and
// its animations (Anchor.Sailing.js:20-23).
type anchorKind struct {
	raised     int
	lowered    int
	playerDrop int
	playerPull int
	drop       int
	pull       int
}

var anchorKinds = []anchorKind{
	{59687, 59688, 13310, 13318, 13311, 13312},
	{59689, 59690, 13310, 13317, 13315, 13316},
}

const (
	anchorLimit        = "anchor" // Anchor.Sailing.js:25
	anchorLocShape     = 10
	anchorLoweredTicks = 4
	anchorRaisedTicks  = 3
	anchorInUseTicks   = 1
	anchorReminderTick = 10
	varbitAnchorRemind = 19119
	anchorRemindedAttr = "sailing:anchor-reminded"
	// Anchor.Sailing.js:26-32.

	anchorDroppedText  = "You drop the anchor, bringing the boat to a stop."
	anchorRaisedText   = "You raise the anchor, allowing the boat to move."
	anchorInUseText    = "That anchor is already in use!"
	anchorReminderText = "Trying to move the boat? Don't forget to weigh anchor!"
	// Anchor.Sailing.js:34-37.
)

func anchorKindOf(id int) (anchorKind, bool) {
	for _, kind := range anchorKinds {
		if kind.raised == id || kind.lowered == id {
			return kind, true
		}
	}
	return anchorKind{}, false
}

// deckAnchor is the anchor's deck loc at a clicked tile
// (Anchor.Sailing.js:58-62).
func (s *shared) deckAnchor(boat *game.Boat, location game.Location) (game.BoatDeckLoc, bool) {
	manager := s.boatManager()
	if manager == nil {
		return game.BoatDeckLoc{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return game.BoatDeckLoc{}, false
	}
	x, y := location.X-boat.DeckBaseX(), location.Y-boat.DeckBaseY()
	for _, loc := range spec.Locs {
		if loc.X == x && loc.Y == y && loc.Shape == anchorLocShape {
			if _, ok := anchorKindOf(loc.ID); ok {
				return loc, true
			}
		}
	}
	return game.BoatDeckLoc{}, false
}

// holdBoat holds the boat still while the anchor is
// down, and lets it go once it's up
// (Anchor.Sailing.js:65-72).
func holdBoat(boat *game.Boat, down bool) {
	if boat.SpeedLimits == nil {
		boat.SpeedLimits = map[string]int{}
	}
	if down {
		boat.SpeedLimits[anchorLimit] = 0
		boat.Velocity = 0
	} else {
		delete(boat.SpeedLimits, anchorLimit)
	}
}

// swapAnchorLoc swaps the anchor's loc once its
// animation is done, if the player is still aboard
// (Anchor.Sailing.js:75-83).
func (s *shared) swapAnchorLoc(p *game.Player, boat *game.Boat, loc game.BoatDeckLoc, id, ticks int) {
	s.helm().anchorSwapping[boat] = true
	s.later(p, ticks, func() {
		delete(s.helm().anchorSwapping, boat)
		core := s.sailingCore()
		if core == nil || core.InstanceAboard(p) != boat {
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
		for _, current := range spec.Locs {
			if current.X == loc.X && current.Y == loc.Y && current.Shape == loc.Shape {
				if _, ok := anchorKindOf(current.ID); ok {
					switched := current
					switched.ID = id
					manager.SetDeckLoc(boat, switched)
				}
				return
			}
		}
	})
}

// clickedAnchor is the clicked anchor on the player's
// own boat, turning the player to it: ours reports
// whether the click was the player's anchor at all, and
// inUse whether it answered "already in use"
// (Anchor.Sailing.js:89-100).
func (s *shared) clickedAnchor(event *plugins.ObjectInteractionEvent, down bool) (boat *game.Boat, owned *game.OwnedBoat, loc game.BoatDeckLoc, kind anchorKind, ours, inUse bool) {
	boat, owned = s.ownBoat(event.Player)
	if boat == nil {
		return nil, nil, loc, kind, false, false
	}
	loc, ok := s.deckAnchor(boat, event.Location)
	if !ok {
		return nil, nil, loc, kind, false, false
	}
	face := event.Location
	event.Player.SetPositionToFace(&face)
	if s.helm().anchorSwapping[boat] || owned.AnchorDown == down {
		s.later(event.Player, anchorInUseTicks, func() {
			event.Player.SendMessage(anchorInUseText)
		})
		return boat, owned, loc, kind, true, true
	}
	kind, _ = anchorKindOf(loc.ID)
	return boat, owned, loc, kind, true, false
}

func (s *shared) dropAnchor(event *plugins.ObjectInteractionEvent) bool {
	boat, owned, loc, kind, ours, inUse := s.clickedAnchor(event, true)
	if !ours {
		return false
	}
	if inUse {
		return true
	}
	p := event.Player
	owned.AnchorDown = true
	holdBoat(boat, true)
	p.SendMessage(anchorDroppedText)
	p.PerformAnimation(kind.playerDrop, 0)
	s.animateDeckLoc(p, boat, deckLocRow(loc), kind.drop)
	s.swapAnchorLoc(p, boat, loc, kind.lowered, anchorLoweredTicks)
	return true
}

func (s *shared) raiseAnchor(event *plugins.ObjectInteractionEvent) bool {
	boat, owned, loc, kind, ours, inUse := s.clickedAnchor(event, false)
	if !ours {
		return false
	}
	if inUse {
		return true
	}
	p := event.Player
	owned.AnchorDown = false
	holdBoat(boat, false)
	p.SendMessage(anchorRaisedText)
	p.PerformAnimation(kind.playerPull, 0)
	s.animateDeckLoc(p, boat, deckLocRow(loc), kind.pull)
	s.swapAnchorLoc(p, boat, loc, kind.raised, anchorRaisedTicks)
	return true
}

// deckLocRow views a spec deck loc as the content loc
// row animateDeckLoc reads.
func deckLocRow(loc game.BoatDeckLoc) BoatLocRow {
	return BoatLocRow{
		ID: loc.ID, X: loc.X, Y: loc.Y, Level: loc.Level,
		Shape: loc.Shape, Rotation: loc.Rotation,
	}
}

// remindToWeigh reminds the captain once a login when
// the sails are set with the anchor down
// (Anchor.Sailing.js:126-138).
func (s *shared) remindToWeigh(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := event["player"].(*game.Player)
	boat, _ := event["boat"].(*game.Boat)
	mode, _ := event["mode"].(string)
	if p == nil || boat == nil || mode == "stop" {
		return
	}
	if reminded, _ := p.GetAttribute(anchorRemindedAttr).(bool); reminded {
		return
	}
	aboard, owned := s.ownBoat(p)
	if aboard != boat || owned == nil || !owned.AnchorDown {
		return
	}
	s.later(p, anchorReminderTick, func() {
		now, nowOwned := s.ownBoat(p)
		if now != boat || nowOwned == nil || !nowOwned.AnchorDown {
			return
		}
		if reminded, _ := p.GetAttribute(anchorRemindedAttr).(bool); reminded {
			return
		}
		if boat.MoveMode == game.BoatMoveModeStopped {
			return
		}
		p.SetAttribute(anchorRemindedAttr, true)
		p.SendMessage(anchorReminderText)
		sendVarbit(p, varbitAnchorRemind, 1)
	})
}

// anchorBoarded holds a boat left at anchor where it is,
// as long as it still has an anchor
// (Anchor.Sailing.js:141-146).
func (s *shared) anchorBoarded(payload any) {
	var p *game.Player
	var boat *game.Boat
	var ownedCopy game.OwnedBoat
	switch boarded := payload.(type) {
	case game.SailingBoardedPayload:
		p, boat, ownedCopy = boarded.Player, boarded.Boat, boarded.Owned
	case *game.SailingBoardedPayload:
		if boarded == nil {
			return
		}
		p, boat, ownedCopy = boarded.Player, boarded.Boat, boarded.Owned
	default:
		return
	}
	if boat == nil {
		return
	}
	hasAnchor := false
	if manager := s.boatManager(); manager != nil {
		if spec, ok := manager.GetSpec(boat); ok {
			for _, loc := range spec.Locs {
				if loc.Shape == anchorLocShape {
					if _, ok := anchorKindOf(loc.ID); ok {
						hasAnchor = true
						break
					}
				}
			}
		}
	}
	owned := &ownedCopy
	if core := s.sailingCore(); core != nil && p != nil {
		if live := core.ActiveBoat(p); live != nil {
			owned = live
		}
	}
	if owned.AnchorDown && !hasAnchor {
		owned.AnchorDown = false
	}
	holdBoat(boat, owned.AnchorDown && hasAnchor)
}

// registerAnchor wires the anchor
// (Anchor.Sailing.js:150-155).
func (s *shared) registerAnchor() {
	s.api.OnObjectInteractionNamed("Anchor", map[string]plugins.ObjectInteractionHandler{
		"Drop":  s.dropAnchor,
		"Raise": s.raiseAnchor,
	})
	s.api.OnCustomEvent("sailing:boarded", s.anchorBoarded)
	s.api.OnCustomEvent("sailing:sail-mode-changed", s.remindToWeigh)
}
