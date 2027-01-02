package dwarfcannon

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Setting a cannon up, as captured (Setup.DwarfCannon.js):
// "Set-up" on the base marks the player busy; two ticks
// later the base lands centred on them and they run off
// it, then the stand, barrels and furnace follow 2, 3
// and 3 ticks apart, and the tick after the furnace it
// loads. Restrictions per Restrictions.DwarfCannon.js.

// Spam lines (rsprox captures).
var partMessages = [4]string{
	"You place the cannon base on the ground.",
	"You add the stand.",
	"You add the barrels.",
	"You add the furnace.",
}

// Ours upstream (not captured).
const (
	msgOneOnly = "You cannot construct more than one cannon at a time."
	msgParts   = "You need the base, stand, barrels and furnace to set up a cannon."
	msgSpace   = "There isn't enough space to set up a cannon here."
)

// Further than this from the cannon and the setup stops
// where it is (ours upstream).
const setupRange = 5

// Wall flags by the edge (or corner) they sit on.
const (
	wallN  = 0x2
	wallE  = 0x8
	wallS  = 0x20
	wallW  = 0x80
	wallNW = 0x1
	wallNE = 0x4
	wallSE = 0x10
	wallSW = 0x40
)

func footprint(sw game.Location) []game.Location {
	var tiles []game.Location
	for dx := 0; dx < 3; dx++ {
		for dy := 0; dy < 3; dy++ {
			tiles = append(tiles, sw.Transform(dx, dy))
		}
	}
	return tiles
}

// obstructed reports whether the 3x3 footprint from sw
// is solid anywhere or has a wall inside it; a wall
// along the footprint's outer edge still allows it. No
// region seam reads open ground (tests).
func obstructed(sw game.Location) bool {
	if seamRegions == nil {
		return false
	}
	for _, tile := range footprint(sw) {
		dx, dy := tile.X-sw.X, tile.Y-sw.Y
		n, e, s, w := dy < 2, dx < 2, dy > 0, dx > 0
		inner := int32(game.BlockedMask)
		if n {
			inner |= wallN
		}
		if e {
			inner |= wallE
		}
		if s {
			inner |= wallS
		}
		if w {
			inner |= wallW
		}
		if n && w {
			inner |= wallNW
		}
		if n && e {
			inner |= wallNE
		}
		if s && e {
			inner |= wallSE
		}
		if s && w {
			inner |= wallSW
		}
		if seamRegions.GetClipping(tile.X, tile.Y, tile.Z)&inner != 0 {
			return true
		}
	}
	return false
}

func hasAllParts(p *game.Player, k *kind) bool {
	for _, part := range k.parts {
		if !p.Inventory().Contains(part) {
			return false
		}
	}
	return true
}

// restrictionAt is the message refusing a cannon at loc,
// or "" where one may be set up. Instanced/private
// content refuses with the default.
func (s *shared) restrictionAt(p *game.Player, loc game.Location) string {
	if p != nil && p.PrivateArea() != nil {
		return restrictionDefault
	}
	for _, r := range restrictions {
		for _, area := range r.areas {
			if area.hasZ && area.z != loc.Z {
				continue
			}
			if !inPolygon(area.points, loc.X, loc.Y) {
				continue
			}
			if r.questKey != "" {
				req := &game.QuestStageRequest{Player: p, Key: r.questKey}
				if s.emit != nil {
					s.emit("quest:get-stage", req)
				}
				if req.Stage < r.questMin || req.Stage > r.questMax {
					continue
				}
			}
			return r.message
		}
	}
	return ""
}

// refusal is why a cannon can't go down here, or "".
func (s *shared) refusal(p *game.Player, k *kind) string {
	if s.cannonOf(p) != nil {
		return msgOneOnly
	}
	if !hasAllParts(p, k) {
		return msgParts
	}
	if seamBoat != nil && seamBoat(p) {
		return restrictionDefault
	}
	if restricted := s.restrictionAt(p, p.Location()); restricted != "" {
		return restricted
	}
	if obstructed(p.Location().Transform(-1, -1)) {
		return msgSpace
	}
	return ""
}

func (s *shared) setUpAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.setUp(event.Player, event.ItemID)
}

// setUp is "Set-up" on a cannon base (plain or ornament).
func (s *shared) setUp(p *game.Player, itemID int) bool {
	k := kindOfPart(itemID)
	if k == nil {
		return false
	}
	if refused := s.refusal(p, k); refused != "" {
		p.SendMessage(refused)
		return true
	}
	p.MovementQueue().Reset(true)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitBusy, 1)
	}
	centre := p.Location()
	s.later(setupTicks[0], func() { s.placeBase(p, k, centre) })
	return true
}

// runOff moves the player off the footprint: to the tile
// south of its south-west corner (captured), else the
// next unblocked exit.
func runOff(p *game.Player, sw game.Location) {
	exits := [][2]int{{0, -1}, {-1, 0}, {2, -1}, {3, 0}, {-1, 2}, {0, 3}, {3, 2}, {2, 3}}
	for _, exit := range exits {
		to := sw.Transform(exit[0], exit[1])
		if seamRegions != nil && seamRegions.Blocked(to) {
			continue
		}
		from := p.Location()
		via := game.Location{
			X: max(sw.X, min(sw.X+2, to.X)),
			Y: max(sw.Y, min(sw.Y+2, to.Y)),
			Z: sw.Z,
		}
		p.MovementQueue().Reset(true)
		p.SetLocation(to)
		p.SetWalkingDirection(game.DirectionFromDeltas(
			sign(via.X-from.X), sign(via.Y-from.Y)))
		p.SetRunningDirection(game.DirectionFromDeltas(
			sign(to.X-via.X), sign(to.Y-via.Y)))
		p.MovementQueue().HandleRegionChange()
		return
	}
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

func (s *shared) placeBase(p *game.Player, k *kind, centre game.Location) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitBusy, 0)
	}
	if !p.IsRegistered() || p.Location() != centre ||
		s.refusal(p, k) != "" {
		return
	}
	sw := centre.Transform(-1, -1)
	recovered := attrMap(p.GetAttribute(recoveredAttr))
	c := &cannon{
		owner: p.Username, player: p, kind: k, sw: sw, centre: centre,
		steel: attrInt(recovered["steel"]), granite: attrInt(recovered["granite"]),
	}
	p.SetAttribute(recoveredAttr, nil)
	s.cannons[c.owner] = c
	s.addPart(c)
	runOff(p, sw)
	s.startFiringTask(c)
	s.scheduleNextPart(c)
}

// addPart adds the next part from the owner's inventory
// (captured: message, anim, sound, loc, vars).
func (s *shared) addPart(c *cannon) {
	p := c.player
	part := c.kind.parts[c.stage]
	p.Inventory().Delete(part, 1)
	p.SendTypedMessage(105, partMessages[c.stage], "") // ChatType.SPAM
	c.stage++
	c.setupTime = s.cycle()
	s.setLoc(c, c.kind.locs[c.stage-1])
	centre := c.centre
	p.SetPositionToFace(&centre)
	p.PerformAnimation(setupAnimation, 0)
	areaSound(p.Location(), soundSetup)
	s.save(c)
	s.sendVars(c)
}

func (s *shared) nextPart(c *cannon) {
	p := c.player
	if c.gone || c.stage >= 4 || p == nil || !p.IsRegistered() ||
		s.cannonOf(p) != c {
		return
	}
	if !p.Location().IsWithinDistance(c.centre, setupRange) {
		return
	}
	if !p.Inventory().Contains(c.kind.parts[c.stage]) {
		return
	}
	s.addPart(c)
	if c.stage < 4 {
		s.scheduleNextPart(c)
		return
	}
	recordSetup249(p, c.kind)
	// "dwarf-cannon:set-up" { player }: the last part
	// on, the cannon standing whole.
	if s.emit != nil {
		s.emit("dwarf-cannon:set-up", map[string]any{"player": p})
	}
	s.later(1, func() { s.loadFromInventory(c, s.capacity(p)) })
}

// scheduleNextPart brings the next part SETUP_TICKS[stage]
// ticks from now, unless one is already on its way.
func (s *shared) scheduleNextPart(c *cannon) {
	if c.partPending {
		return
	}
	c.partPending = true
	s.later(setupTicks[c.stage], func() {
		c.partPending = false
		s.nextPart(c)
	})
}

// resumeAction: a part used on the owner's unfinished cannon
// (base, stand or barrels standing after the setup stopped)
// carries the setup on: the next part comes
// SETUP_TICKS[stage] ticks after the use, then the rest as in
// a whole setup. Any part of that cannon's kind does; uses
// while a part is already on its way change nothing. A part
// of the other kind falls through.
func (s *shared) resumeAction(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	c := s.cannonOf(event.Player)
	if c == nil {
		return false
	}
	// The clicked loc must be this cannon's own unfinished loc.
	if event.Object == nil || event.Object.Location() != c.sw {
		return false
	}
	if c.stage >= 4 || kindOfPart(event.ItemID) != c.kind {
		return false
	}
	s.scheduleNextPart(c)
	return true
}
